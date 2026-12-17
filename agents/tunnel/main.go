// Command tunnel is the PayloadFox tunnel agent. It runs on the customer's
// server, exchanges its single-use registration token for an mTLS client
// certificate, then holds one outbound TLS connection to the gateway and
// forwards scoped delivery commands to provisioned local services.
// No inbound ports are ever opened (PRD §5.6, TDD §7).
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var errRedirect = errors.New("redirects disabled")

const version = "0.1.0"

type agentCreds struct {
	AgentID     string `json:"agent_id"`
	PublicID    string `json:"public_id"`
	GatewayAddr string `json:"gateway_addr"`
	Services    []svc  `json:"services"`
}

type svc struct {
	Alias  string `json:"alias"`
	Target string `json:"target"`
	Proto  string `json:"proto"`
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	token := flag.String("token", getenv("PAYLOADFOX_AGENT_TOKEN", ""), "registration token (first run)")
	server := flag.String("server", getenv("PAYLOADFOX_SERVER", "http://127.0.0.1:8080"), "cloud base URL for bootstrap")
	dir := flag.String("dir", getenv("PAYLOADFOX_AGENT_DIR", "./var/agent"), "credential + state dir")
	insecure := flag.Bool("insecure", getenv("PAYLOADFOX_INSECURE", "") == "true", "skip bootstrap TLS verify (local dev only)")
	flag.Parse()

	creds, tlsPair, caPool, err := ensureCreds(*dir, *server, *token, *insecure)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	log.Printf("agent %s (%d services) starting", creds.PublicID, len(creds.Services))
	backoff := 2 * time.Second
	for {
		if err := run(creds, tlsPair, caPool); err != nil {
			log.Printf("connection lost: %v (retry in %v)", err, backoff)
		}
		time.Sleep(backoff)
		if backoff < 60*time.Second {
			backoff *= 2
		}
	}
}

// ensureCreds loads saved credentials or bootstraps from a registration token.
func ensureCreds(dir, server, token string, insecure bool) (*agentCreds, tls.Certificate, *x509.CertPool, error) {
	var c agentCreds
	var pair tls.Certificate
	var pool *x509.CertPool
	credPath := filepath.Join(dir, "agent.json")
	if data, err := os.ReadFile(credPath); err == nil && token == "" {
		if err := json.Unmarshal(data, &c); err != nil {
			return nil, pair, nil, err
		}
		certPEM, err := os.ReadFile(filepath.Join(dir, "cert.pem"))
		if err != nil {
			return nil, pair, nil, err
		}
		keyPEM, err := os.ReadFile(filepath.Join(dir, "key.pem"))
		if err != nil {
			return nil, pair, nil, err
		}
		caPEM, err := os.ReadFile(filepath.Join(dir, "ca.pem"))
		if err != nil {
			return nil, pair, nil, err
		}
		if pair, err = tls.X509KeyPair(certPEM, keyPEM); err != nil {
			return nil, pair, nil, err
		}
		pool = x509.NewCertPool()
		pool.AppendCertsFromPEM(caPEM)
		return &c, pair, pool, nil
	}
	if token == "" {
		return nil, pair, nil, fmt.Errorf("no saved credentials and no token: start once with -token or PAYLOADFOX_AGENT_TOKEN")
	}
	c, certPEM, keyPEM, caPEM, err := bootstrap(server, token, insecure)
	if err != nil {
		return nil, pair, nil, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, pair, nil, err
	}
	if pair, err = tls.X509KeyPair(certPEM, keyPEM); err != nil {
		return nil, pair, nil, err
	}
	pool = x509.NewCertPool()
	pool.AppendCertsFromPEM(caPEM)
	data, _ := json.Marshal(c)
	if err := os.WriteFile(credPath, data, 0600); err != nil {
		return nil, pair, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "cert.pem"), certPEM, 0600); err != nil {
		return nil, pair, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "key.pem"), keyPEM, 0600); err != nil {
		return nil, pair, nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), caPEM, 0600); err != nil {
		return nil, pair, nil, err
	}
	log.Printf("bootstrap complete: credentials saved in %s", dir)
	return &c, pair, pool, nil
}

func bootstrap(server, token string, insecure bool) (agentCreds, []byte, []byte, []byte, error) {
	var c agentCreds
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: insecure} //nolint:gosec // dev flag only
	body, _ := json.Marshal(map[string]string{"token": token})
	resp, err := (&http.Client{Timeout: 15 * time.Second, Transport: tr}).Post(
		strings.TrimRight(server, "/")+"/v1/tunnels/bootstrap", "application/json", bytes.NewReader(body))
	if err != nil {
		return c, nil, nil, nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != 200 {
		return c, nil, nil, nil, fmt.Errorf("bootstrap %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		AgentID     string `json:"agent_id"`
		PublicID    string `json:"public_id"`
		CertPEM     string `json:"cert_pem"`
		KeyPEM      string `json:"key_pem"`
		CAPEM       string `json:"ca_pem"`
		GatewayAddr string `json:"gateway_addr"`
		Services    []svc  `json:"services"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return c, nil, nil, nil, err
	}
	c = agentCreds{AgentID: out.AgentID, PublicID: out.PublicID, GatewayAddr: out.GatewayAddr, Services: out.Services}
	return c, []byte(out.CertPEM), []byte(out.KeyPEM), []byte(out.CAPEM), nil
}

// run holds one gateway connection: hello, heartbeats, delivery forwarding.
func run(creds *agentCreds, pair tls.Certificate, pool *x509.CertPool) error {
	conn, err := tls.Dial("tcp", creds.GatewayAddr, &tls.Config{
		Certificates: []tls.Certificate{pair},
		RootCAs:      pool,
		MinVersion:   tls.VersionTLS12,
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	byAlias := map[string]svc{}
	for _, s := range creds.Services {
		byAlias[s.Alias] = s
	}

	var wmu sync.Mutex
	write := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		b = append(b, '\n')
		wmu.Lock()
		defer wmu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		_, err = conn.Write(b)
		return err
	}
	if err := write(map[string]any{"type": "hello", "agent_id": creds.AgentID, "version": version}); err != nil {
		return err
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tick.C:
				if err := write(map[string]any{"type": "heartbeat", "agent_id": creds.AgentID}); err != nil {
					return
				}
			}
		}
	}()

	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64<<10), 2<<20)
	for sc.Scan() {
		var msg struct {
			Type      string            `json:"type"`
			CmdID     string            `json:"cmd_id"`
			Service   string            `json:"service"`
			Headers   map[string]string `json:"headers"`
			BodyB64   string            `json:"body_b64"`
			TimeoutMs int               `json:"timeout_ms"`
		}
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		if msg.Type == "ping" {
			continue
		}
		if msg.Type != "delivery" {
			continue
		}
		go func(m struct {
			Type      string            `json:"type"`
			CmdID     string            `json:"cmd_id"`
			Service   string            `json:"service"`
			Headers   map[string]string `json:"headers"`
			BodyB64   string            `json:"body_b64"`
			TimeoutMs int               `json:"timeout_ms"`
		}) {
			res := forward(byAlias, m)
			res["type"] = "result"
			res["agent_id"] = creds.AgentID
			res["cmd_id"] = m.CmdID
			_ = write(res)
		}(msg)
	}
	return sc.Err()
}

// forward executes one delivery against a provisioned local service.
// The alias MUST be registered; anything else is refused, never dialed.
func forward(byAlias map[string]svc, m struct {
	Type      string            `json:"type"`
	CmdID     string            `json:"cmd_id"`
	Service   string            `json:"service"`
	Headers   map[string]string `json:"headers"`
	BodyB64   string            `json:"body_b64"`
	TimeoutMs int               `json:"timeout_ms"`
}) map[string]any {
	start := time.Now()
	fail := func(msg string) map[string]any {
		return map[string]any{"error": msg, "latency_ms": time.Since(start).Milliseconds()}
	}
	s, ok := byAlias[m.Service]
	if !ok {
		return fail("unknown service alias")
	}
	var body []byte
	if m.BodyB64 != "" {
		b, err := base64.StdEncoding.DecodeString(m.BodyB64)
		if err != nil || len(b) > 1<<20 {
			return fail("bad payload")
		}
		body = b
	}
	timeout := time.Duration(m.TimeoutMs) * time.Millisecond
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 10 * time.Second
	}
	scheme := s.Proto
	if scheme == "" {
		scheme = "http"
	}
	if scheme != "http" && scheme != "https" {
		return fail("unsupported protocol")
	}
	req, err := http.NewRequestWithContext(context.Background(), "POST", scheme+"://"+s.Target, bytes.NewReader(body))
	if err != nil {
		return fail("bad target: " + err.Error())
	}
	for k, v := range m.Headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return errRedirect
	}}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return fail(err.Error())
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return map[string]any{
		"status": resp.StatusCode, "body_b64": base64.StdEncoding.EncodeToString(raw),
		"latency_ms": time.Since(start).Milliseconds(),
	}
}
