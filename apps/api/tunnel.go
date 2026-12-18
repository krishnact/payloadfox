// Tunnel management API: agent registration, service allowlists, revocation,
// and the single-use token bootstrap that issues mTLS client certificates
// (PRD §5.6, OpenAPI §9.7, TDD §7).
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/tunnel"
)

func caDir() string {
	if d := appCfg.TunnelCADir; d != "" {
		return d
	}
	if d := os.Getenv("TUNNEL_CA_DIR"); d != "" {
		return d
	}
	return "./var/tunnel-ca"
}

func gatewayAddr() string {
	if a := appCfg.TunnelPublicAddr; a != "" {
		return a
	}
	if a := os.Getenv("TUNNEL_PUBLIC_ADDR"); a != "" {
		return a
	}
	if a := os.Getenv("TUNNEL_ADDR"); a != "" {
		return a
	}
	return "127.0.0.1:8443"
}

func newToken(prefix string) (string, error) {
	var b [18]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b[:]), nil
}

func hashToken(tok string) string {
	sum := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(sum[:])
}

// agentInOrg resolves an agent id while enforcing organization scope.
func agentInOrg(r *http.Request, pool *pgxpool.Pool, agentID string) (string, bool) {
	var id string
	err := pool.QueryRow(r.Context(), `
		SELECT a.id::text FROM tunnel_agents a
		JOIN projects p ON p.id = a.project_id
		WHERE a.id = $1::uuid AND p.organization_id::text = $2
	`, agentID, orgID(r)).Scan(&id)
	return id, err == nil
}

// registerAgent creates an agent row plus a single-use registration token.
// The token plaintext is returned once and never stored.
func registerAgent(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Name      string `json:"name"`
			ProjectID string `json:"project_id"`
		}
		if err := json.Unmarshal(body, &in); err != nil || in.Name == "" || in.ProjectID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "name and project_id required"})
			return
		}
		var projectOK bool
		err = pool.QueryRow(r.Context(), `
			SELECT true FROM projects WHERE id = $1::uuid AND organization_id::text = $2
		`, in.ProjectID, orgID(r)).Scan(&projectOK)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "project not found"})
			return
		}
		publicID, err := newToken("agt_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "token failure"})
			return
		}
		token, err := newToken("pft_")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "token failure"})
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		var agentID string
		err = tx.QueryRow(r.Context(), `
			INSERT INTO tunnel_agents (organization_id, project_id, name, public_id)
			SELECT $1::uuid, $2::uuid, $3, $4
			FROM projects WHERE id = $2::uuid AND organization_id = $1::uuid
			RETURNING id::text
		`, orgID(r), in.ProjectID, in.Name, publicID).Scan(&agentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "create failed"})
			return
		}
		_, err = tx.Exec(r.Context(), `
			INSERT INTO tunnel_registration_tokens (agent_id, token_hash, expires_at)
			VALUES ($1::uuid, $2, now() + interval '24 hours')
		`, agentID, hashToken(token))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "token store failed"})
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"agent_id": agentID, "public_id": publicID, "registration_token": token,
		})
	}
}

func listAgents(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT a.id::text, a.public_id, a.name, a.status, a.last_heartbeat_at, a.version
			FROM tunnel_agents a
			JOIN projects p ON p.id = a.project_id
			WHERE p.organization_id::text = $1
			ORDER BY a.created_at DESC LIMIT 100
		`, orgID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id, pub, name, status string
			var hb *time.Time
			var ver *string
			if err := rows.Scan(&id, &pub, &name, &status, &hb, &ver); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "public_id": pub, "name": name, "status": status,
				"last_heartbeat_at": hb, "version": ver,
			})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func getAgent(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := agentInOrg(r, pool, r.PathValue("agent_id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		var pub, name, status string
		var hb *time.Time
		var ver, fp *string
		err := pool.QueryRow(r.Context(), `
			SELECT public_id, name, status, last_heartbeat_at, version, certificate_fingerprint
			FROM tunnel_agents WHERE id = $1::uuid
		`, id).Scan(&pub, &name, &status, &hb, &ver, &fp)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		// Liveness comes from status + last_heartbeat_at: the connection registry
		// lives in the worker (data plane), not in this API process.
		writeJSON(w, http.StatusOK, map[string]any{
			"id": id, "public_id": pub, "name": name, "status": status,
			"last_heartbeat_at": hb, "version": ver,
			"certificate_fingerprint": fp,
		})
	}
}

// revokeAgent disables an agent: handshakes with its certificate are rejected
// and its stream is dropped if currently connected.
func revokeAgent(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := agentInOrg(r, pool, r.PathValue("agent_id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		if _, err := pool.Exec(r.Context(), `
			UPDATE tunnel_agents SET status = 'revoked' WHERE id = $1::uuid
		`, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "revoke failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "revoked"})
	}
}

func registerService(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := agentInOrg(r, pool, r.PathValue("agent_id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			ServiceAlias  string `json:"service_alias"`
			TargetAddress string `json:"target_address"`
			TargetProto   string `json:"target_protocol"`
		}
		if err := json.Unmarshal(body, &in); err != nil || in.ServiceAlias == "" || in.TargetAddress == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "service_alias and target_address required"})
			return
		}
		if in.TargetProto == "" {
			in.TargetProto = "http"
		}
		if in.TargetProto != "http" && in.TargetProto != "https" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "target_protocol must be http or https"})
			return
		}
		var name = in.ServiceAlias
		var id string
		err = pool.QueryRow(r.Context(), `
			INSERT INTO tunnel_services (agent_id, name, service_alias, target_address, target_protocol)
			VALUES ($1::uuid, $2, $3, $4, $5)
			ON CONFLICT (agent_id, service_alias) DO UPDATE SET target_address = EXCLUDED.target_address
			RETURNING id::text
		`, agentID, name, in.ServiceAlias, in.TargetAddress, in.TargetProto).Scan(&id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "register failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "service_alias": in.ServiceAlias})
	}
}

func listServices(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := agentInOrg(r, pool, r.PathValue("agent_id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		rows, err := pool.Query(r.Context(), `
			SELECT id::text, name, service_alias, target_address, target_protocol, status
			FROM tunnel_services WHERE agent_id = $1::uuid ORDER BY service_alias
		`, agentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id, name, alias, target, proto, status string
			if err := rows.Scan(&id, &name, &alias, &target, &proto, &status); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "service_alias": alias,
				"target_address": target, "target_protocol": proto, "status": status,
			})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}

func deleteService(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agentID, ok := agentInOrg(r, pool, r.PathValue("agent_id"))
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "agent not found"})
			return
		}
		tag, err := pool.Exec(r.Context(), `
			DELETE FROM tunnel_services WHERE id = $1::uuid AND agent_id = $2::uuid
		`, r.PathValue("service_id"), agentID)
		if err != nil || tag.RowsAffected() == 0 {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "service not found"})
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// bootstrap exchanges a single-use registration token for an mTLS client
// certificate plus the agent's provisioned service list. The token is marked
// used atomically; replays are rejected.
func bootstrapAgent(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(body, &in); err != nil || in.Token == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "token required"})
			return
		}
		ca, err := tunnel.LoadOrCreate(caDir())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "ca unavailable"})
			return
		}
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		var agentID, publicID, status string
		err = tx.QueryRow(r.Context(), `
			SELECT a.id::text, a.public_id, a.status
			FROM tunnel_registration_tokens t
			JOIN tunnel_agents a ON a.id = t.agent_id
			WHERE t.token_hash = $1 AND t.used_at IS NULL AND t.expires_at > now()
			FOR UPDATE OF t SKIP LOCKED
		`, hashToken(in.Token)).Scan(&agentID, &publicID, &status)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid or expired token"})
			return
		}
		if status == "revoked" {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "agent revoked"})
			return
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE tunnel_registration_tokens SET used_at = now() WHERE token_hash = $1
		`, hashToken(in.Token)); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "token update failed"})
			return
		}
		issued, err := ca.SignAgent(agentID, 365*24*time.Hour)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "cert issue failed"})
			return
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE tunnel_agents SET certificate_fingerprint = $2 WHERE id = $1::uuid
		`, agentID, issued.Fingerprint); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "fingerprint store failed"})
			return
		}
		rows, err := tx.Query(r.Context(), `
			SELECT service_alias, target_address, target_protocol FROM tunnel_services
			WHERE agent_id = $1::uuid AND status = 'enabled'
		`, agentID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "services failed"})
			return
		}
		var services []map[string]string
		for rows.Next() {
			var alias, target, proto string
			if err := rows.Scan(&alias, &target, &proto); err != nil {
				continue
			}
			services = append(services, map[string]string{
				"alias": alias, "target": target, "proto": proto,
			})
		}
		rows.Close()
		if services == nil {
			services = []map[string]string{}
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"agent_id": agentID, "public_id": publicID,
			"cert_pem": string(issued.CertPEM), "key_pem": string(issued.KeyPEM),
			"ca_pem": string(ca.CAPEM()), "gateway_addr": gatewayAddr(),
			"services": services,
		})
	}
}

// listAllTunnelServices returns every service alias across the org's agents.
// Used by the destination config form to pick a tunnel service by name.
func listAllTunnelServices(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rows, err := pool.Query(r.Context(), `
			SELECT s.id::text, s.agent_id::text, a.name, a.status,
			       s.service_alias, s.target_address, s.target_protocol, s.status
			FROM tunnel_services s
			JOIN tunnel_agents a ON a.id = s.agent_id
			JOIN projects p ON p.id = a.project_id
			WHERE p.organization_id::text = $1
			ORDER BY a.name, s.service_alias
		`, orgID(r))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		out := []map[string]any{}
		for rows.Next() {
			var id, agentID, agentName, agentStatus, alias, target, proto, status string
			if err := rows.Scan(&id, &agentID, &agentName, &agentStatus, &alias, &target, &proto, &status); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "agent_id": agentID, "agent_name": agentName, "agent_status": agentStatus,
				"service_alias": alias, "target_address": target, "target_protocol": proto, "status": status,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}
