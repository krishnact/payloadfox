package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
)

// NATSSender publishes payloads to a NATS subject (core publish; works on
// JetStream-enabled servers too — PRD §5.14, §7.7).
// target_config: {"url":"nats://127.0.0.1:4222","subject":"pf.events.{{event_type}}",
// "headers":{"X-Tenant":"{{tenant}}"},"username":"","password":"","token":""}.
// Only url and subject are required; {{placeholders}} resolve against the
// event context and top-level string fields of the payload.
type natsSender struct{}

func init() { Register("nats", natsSender{}) }

var natsConns sync.Map // key -> *nats.Conn

var placeholder = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// RenderSubject expands {{placeholders}} from vars. Unknown placeholders are
// an error: silently publishing to a wrong subject would misroute events.
func RenderSubject(tmpl string, vars map[string]string) (string, error) {
	var sb strings.Builder
	rest := tmpl
	for {
		loc := placeholder.FindStringSubmatchIndex(rest)
		if loc == nil {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:loc[0]])
		key := rest[loc[2]:loc[3]]
		v, ok := vars[key]
		if !ok {
			return "", fmt.Errorf("unknown placeholder {{%s}}", key)
		}
		sb.WriteString(v)
		rest = rest[loc[1]:]
	}
	out := sb.String()
	if out == "" {
		return "", fmt.Errorf("empty subject")
	}
	return out, nil
}

// SubjectVars builds template vars from the event context plus top-level
// scalar fields of the payload.
func SubjectVars(eventType, eventID string, payload map[string]any) map[string]string {
	vars := map[string]string{"event_type": eventType, "event_id": eventID}
	for k, v := range payload {
		if s, ok := v.(string); ok {
			vars[k] = s
		}
	}
	return vars
}

func natsConnect(target map[string]any) (*nats.Conn, error) {
	urlStr, _ := target["url"].(string)
	if urlStr == "" {
		return nil, fmt.Errorf("nats destination needs url")
	}
	key := urlStr
	user, _ := target["username"].(string)
	pass, _ := target["password"].(string)
	tok, _ := target["token"].(string)
	if user != "" {
		key += "\x00" + user
	}
	opts := []nats.Option{
		nats.Name("payloadfox-delivery"),
		nats.Timeout(5 * time.Second),
		nats.MaxReconnects(2),
		nats.ReconnectWait(200 * time.Millisecond),
	}
	if tok != "" {
		opts = append(opts, nats.Token(tok))
	} else if user != "" {
		opts = append(opts, nats.UserInfo(user, pass))
	}
	if c, ok := natsConns.Load(key); ok {
		nc := c.(*nats.Conn)
		if nc.IsConnected() {
			return nc, nil
		}
		natsConns.Delete(key)
	}
	nc, err := nats.Connect(urlStr, opts...)
	if err != nil {
		return nil, err
	}
	actual, loaded := natsConns.LoadOrStore(key, nc)
	if loaded {
		nc.Close()
		return actual.(*nats.Conn), nil
	}
	return nc, nil
}

func (natsSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	tmpl, _ := cfg.Target["subject"].(string)
	if tmpl == "" {
		return Result{ErrMsg: "nats destination needs subject"}
	}
	var payloadDoc map[string]any
	_ = json.Unmarshal(body, &payloadDoc)
	if payloadDoc == nil {
		payloadDoc = map[string]any{}
	}
	subject, err := RenderSubject(tmpl, SubjectVars(cfg.EventType, cfg.DeliveryID, payloadDoc))
	if err != nil {
		return Result{ErrMsg: "nats subject: " + err.Error()}
	}
	nc, err := natsConnect(cfg.Target)
	if err != nil {
		return Result{Retry: true, ErrMsg: "nats connect: " + err.Error()}
	}
	msg := nats.NewMsg(subject)
	msg.Data = body
	for k, v := range cfg.Headers {
		msg.Header.Set(k, v)
	}
	msg.Header.Set("X-PayloadFox-Event-ID", cfg.EventID)
	msg.Header.Set("X-PayloadFox-Delivery-ID", cfg.DeliveryID)
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	// Bound the publish by the delivery timeout via context-aware flush.
	done := make(chan error, 1)
	go func() { done <- nc.PublishMsg(msg) }()
	select {
	case err := <-done:
		if err != nil {
			return Result{Retry: true, ErrMsg: "nats publish: " + err.Error()}
		}
		if err := nc.FlushTimeout(timeout); err != nil {
			return Result{Retry: true, ErrMsg: "nats flush: " + err.Error()}
		}
		return Result{OK: true}
	case <-ctx.Done():
		return Result{Retry: true, ErrMsg: "nats publish: " + ctx.Err().Error()}
	}
}
