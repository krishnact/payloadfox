package tunnel

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// agentConn is one live mTLS stream from an agent.
type agentConn struct {
	agentID  string
	conn     net.Conn
	wmu      sync.Mutex
	pending  sync.Map // cmdID -> chan FromAgent
	lastSeen time.Time
}

// Registry tracks connected agents and routes delivery commands to them.
type Registry struct {
	mu    sync.Mutex
	conns map[string]*agentConn // agent UUID -> conn
	pool  *pgxpool.Pool
}

// NewRegistry creates an empty registry backed by pool for identity checks.
func NewRegistry(pool *pgxpool.Pool) *Registry {
	return &Registry{conns: map[string]*agentConn{}, pool: pool}
}

// Default is the process-wide registry. The worker binary sets it when the
// gateway starts; the delivery executor uses it to reach connected agents.
// A nil registry means "tunnel gateway not running here": tunnel deliveries
// stay retryable instead of failing.
var Default *Registry

// Connected reports whether the agent currently holds a stream.
func (r *Registry) Connected(agentID string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.conns[agentID]
	return ok
}

// HeartbeatLoop marks agents offline when their stream goes silent, and drops
// streams whose agent was revoked since connecting (revocation is enforced
// cross-process here because the API and gateway share only the database).
// Lifecycle writes never overwrite 'revoked': that state is terminal and owned
// by the revoke API.
func (r *Registry) HeartbeatLoop(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			var dead []string
			r.mu.Lock()
			for id, c := range r.conns {
				if time.Since(c.lastSeen) > timeout {
					dead = append(dead, id)
				}
			}
			var ids []string
			for id := range r.conns {
				ids = append(ids, id)
			}
			r.mu.Unlock()
			for _, id := range dead {
				r.drop(id)
				_, _ = pool.Exec(ctx, `UPDATE tunnel_agents SET status='offline' WHERE id=$1::uuid AND status != 'revoked'`, id)
			}
			if len(ids) > 0 {
				rows, err := pool.Query(ctx, `SELECT id::text FROM tunnel_agents WHERE id::text = ANY($1) AND status = 'revoked'`, ids)
				if err == nil {
					var revoked []string
					for rows.Next() {
						var id string
						if err := rows.Scan(&id); err == nil {
							revoked = append(revoked, id)
						}
					}
					rows.Close()
					for _, id := range revoked {
						log.Printf("tunnel agent %s revoked: dropping stream", id)
						r.drop(id)
					}
				}
			}
		}
	}
}

func (r *Registry) add(id string, c *agentConn) {
	r.mu.Lock()
	if old, ok := r.conns[id]; ok {
		old.conn.Close()
	}
	r.conns[id] = c
	r.mu.Unlock()
}

func (r *Registry) drop(id string) {
	r.mu.Lock()
	if c, ok := r.conns[id]; ok {
		c.conn.Close()
		delete(r.conns, id)
	}
	r.mu.Unlock()
}

// sendCommand writes one delivery command and waits for the agent's result.
func (r *Registry) sendCommand(ctx context.Context, agentID, service string, headers map[string]string, body []byte, timeout time.Duration) (FromAgent, error) {
	r.mu.Lock()
	c, ok := r.conns[agentID]
	r.mu.Unlock()
	if !ok {
		return FromAgent{}, fmt.Errorf("agent offline")
	}
	bodyB64 := ""
	if len(body) > 0 {
		if len(body) > MaxBodyBytes {
			return FromAgent{}, fmt.Errorf("payload exceeds tunnel limit")
		}
		bodyB64 = b64(body)
	}
	cmdID := newCmdID()
	ch := make(chan FromAgent, 1)
	c.pending.Store(cmdID, ch)
	defer c.pending.Delete(cmdID)
	msg := ToAgent{Type: "delivery", CmdID: cmdID, Service: service, Headers: headers, BodyB64: bodyB64, TimeoutMs: int(timeout.Milliseconds())}
	if err := writeFrame(c, msg); err != nil {
		r.drop(agentID)
		return FromAgent{}, fmt.Errorf("agent unreachable: %w", err)
	}
	select {
	case res := <-ch:
		return res, nil
	case <-ctx.Done():
		return FromAgent{}, ctx.Err()
	case <-time.After(timeout + 5*time.Second):
		return FromAgent{}, fmt.Errorf("agent result timeout")
	}
}

func writeFrame(c *agentConn, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err = c.conn.Write(b)
	return err
}

// Gateway serves the mTLS tunnel endpoint. Only certificates whose fingerprint
// is bound to a non-revoked agent row complete the handshake.
type Gateway struct {
	pool     *pgxpool.Pool
	ca       *CA
	serverTL *tls.Certificate
	reg      *Registry
}

// NewGateway builds a gateway; call Listen to serve. serverHosts are extra
// SANs for the gateway certificate (the public host agents dial).
func NewGateway(pool *pgxpool.Pool, ca *CA, reg *Registry, serverHosts ...string) (*Gateway, error) {
	srv, err := ca.SignServer(365*24*time.Hour, serverHosts...)
	if err != nil {
		return nil, err
	}
	return &Gateway{pool: pool, ca: ca, serverTL: srv, reg: reg}, nil
}

// Listen serves the TLS endpoint until ctx ends.
func (g *Gateway) Listen(ctx context.Context, addr string) error {
	pool := x509.NewCertPool()
	pool.AddCert(g.ca.cert)
	cfg := &tls.Config{
		Certificates: []tls.Certificate{*g.serverTL},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS12,
		VerifyPeerCertificate: func(raw [][]byte, _ [][]*x509.Certificate) error {
			return g.authorizeAgent(ctx, raw)
		},
	}
	ln, err := tls.Listen("tcp", addr, cfg)
	if err != nil {
		return err
	}
	defer ln.Close()
	log.Printf("tunnel gateway listening on %s", addr)
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-ctx.Done():
				return nil
			default:
				continue
			}
		}
		go g.serve(conn)
	}
}

// authorizeAgent binds the presented client certificate to a live agent row.
func (g *Gateway) authorizeAgent(ctx context.Context, raw [][]byte) error {
	if len(raw) == 0 {
		return fmt.Errorf("no client certificate")
	}
	leaf, err := x509.ParseCertificate(raw[0])
	if err != nil {
		return err
	}
	var agentID, status string
	err = g.pool.QueryRow(ctx, `
		SELECT id::text, status FROM tunnel_agents WHERE certificate_fingerprint = $1
	`, Fingerprint(raw[0])).Scan(&agentID, &status)
	if err != nil {
		return fmt.Errorf("unknown agent certificate")
	}
	if status == "revoked" {
		return fmt.Errorf("agent revoked")
	}
	if leaf.Subject.CommonName != "" && leaf.Subject.CommonName != agentID {
		return fmt.Errorf("certificate/agent mismatch")
	}
	return nil
}

// serve runs the frame loop for one agent connection.
func (g *Gateway) serve(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64<<10), MaxFrameBytes)
	var bound *agentConn
	for sc.Scan() {
		var msg FromAgent
		if err := json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		switch msg.Type {
		case "hello":
			bound = &agentConn{agentID: msg.AgentID, conn: conn, lastSeen: time.Now()}
			g.reg.add(msg.AgentID, bound)
			_, _ = g.pool.Exec(context.Background(),
				`UPDATE tunnel_agents SET status='online', last_heartbeat_at=now(), version=$2 WHERE id=$1::uuid AND status != 'revoked'`,
				msg.AgentID, msg.Version)
			log.Printf("tunnel agent %s connected", msg.AgentID)
		case "heartbeat":
			if bound != nil {
				bound.lastSeen = time.Now()
			}
		case "result":
			if bound != nil {
				if ch, ok := bound.pending.Load(msg.CmdID); ok {
					ch.(chan FromAgent) <- msg
				}
			}
		}
	}
	if bound != nil {
		g.reg.drop(bound.agentID)
		_, _ = g.pool.Exec(context.Background(),
			`UPDATE tunnel_agents SET status='offline' WHERE id=$1::uuid AND status != 'revoked'`, bound.agentID)
		log.Printf("tunnel agent %s disconnected", bound.agentID)
	}
}
