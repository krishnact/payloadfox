// Command api runs the PayloadFox management + ingestion HTTP server.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/db"
	"github.com/stacklab-cs/payloadfox/internal/ingestion"
	"github.com/stacklab-cs/payloadfox/internal/metering"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
	"github.com/stacklab-cs/payloadfox/internal/source"
	"github.com/stacklab-cs/payloadfox/internal/tenant"

	"github.com/jackc/pgx/v5/pgxpool"
)

const maxBodyBytes = 1 << 20 // 1 MiB default ingest limit (configurable per source later)

// appCfg is the process configuration, installed by newServer before any
// request is served (see server.go). The tunnel handlers (tunnel.go) and the
// edition checks (billing.go, ingest) read it.
var appCfg config.Config

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	if err := secrets.SetKey(cfg.EncryptionKey); err != nil {
		log.Fatalf("encryption key: %v", err)
	}
	if err := migrateSecretsAtRest(ctx, pool); err != nil {
		log.Printf("secret migration warning: %v", err)
	}

	// newServer installs cfg as appCfg and wires every route; integration
	// tests build the identical handler tree through it (see server.go).
	handler := newServer(cfg, pool)

	log.Printf("api listening on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, handler))
}

// ingestHandler implements TDD §2: authenticate source, validate, persist
// event + outbox in one transaction, then return 202. The route accepts every
// HTTP method (webhooks are not POST-only); an optional per-source
// allowed_methods list narrows it. auth_config is enforced before
// signature_config (HMAC / Midtrans), and empty bodies fall back to the
// URL query/form fields so GET/PUT-style notifications still persist JSON.
func ingestHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		var srcID, envID, orgID string
		var sigRaw, authRaw, allowedRaw []byte
		err := pool.QueryRow(r.Context(), `
			SELECT s.id::text, s.environment_id::text, p.organization_id::text,
			       s.signature_config, s.auth_config, s.allowed_methods
			FROM sources s
			JOIN environments e ON e.id = s.environment_id
			JOIN projects p ON p.id = e.project_id
			WHERE s.endpoint_key_hash = $1 AND s.status = 'enabled'
		`, secrets.KeyHash(key)).Scan(&srcID, &envID, &orgID, &sigRaw, &authRaw, &allowedRaw)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown source"})
			return
		}
		if sigRaw, err = secrets.DecryptJSONB(sigRaw, secrets.AADSourceSignature); err != nil {
			log.Printf("source %s signature decrypt: %v", key, err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "source configuration unavailable"})
			return
		}
		if authRaw, err = secrets.DecryptJSONB(authRaw, secrets.AADSourceAuth); err != nil {
			log.Printf("source %s auth decrypt: %v", key, err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "source configuration unavailable"})
			return
		}
		var allowed []string
		if len(allowedRaw) > 0 {
			_ = json.Unmarshal(allowedRaw, &allowed)
		}
		if len(allowed) > 0 {
			okMethod := false
			for _, m := range allowed {
				if strings.EqualFold(m, r.Method) {
					okMethod = true
					break
				}
			}
			if !okMethod {
				w.Header().Set("Allow", strings.Join(allowed, ", "))
				writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
					"error": "method not allowed for this source",
				})
				return
			}
		}
		var authCfg, sigCfg map[string]any
		if len(authRaw) > 0 {
			_ = json.Unmarshal(authRaw, &authCfg)
		}
		if len(sigRaw) > 0 {
			_ = json.Unmarshal(sigRaw, &sigCfg)
		}
		if err := source.VerifyAuth(r.Header.Get, authCfg); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
			return
		}
		rawBody, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "payload too large"})
			return
		}
		if err := source.Verify(rawBody, r.Header.Get, sigCfg); err != nil {
			log.Printf("signature reject for source %s: %v", key, err)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid signature"})
			return
		}
		body, err := normalizeIngestBody(r, rawBody)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		// Plan quotas are a managed-service (cloud) feature. Self-hosted OSS
		// installs are unlimited: the plans table is never enforced here.
		if appCfg.IsCloud() {
			if err := checkEventQuota(r.Context(), pool, orgID); err != nil {
				if errors.Is(err, errQuotaExceeded) {
					writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "monthly event quota exceeded"})
				} else {
					log.Printf("quota check: %v", err)
					writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "quota check failed"})
				}
				return
			}
		}
		eventType := strings.TrimSpace(r.Header.Get("X-PayloadFox-Event-Type"))
		if eventType == "" {
			eventType = strings.TrimSpace(r.URL.Query().Get("event_type"))
		}
		if eventType == "" {
			eventType = strings.TrimSpace(r.URL.Query().Get("type"))
		}
		if eventType == "" {
			var probe map[string]any
			if json.Unmarshal(body, &probe) == nil {
				for _, k := range []string{"event_type", "type"} {
					if v, ok := probe[k].(string); ok && strings.TrimSpace(v) != "" {
						eventType = strings.TrimSpace(v)
						break
					}
				}
			}
		}
		if eventType == "" {
			eventType = "unknown"
		}
		idemKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
		if idemKey == "" {
			idemKey = strings.TrimSpace(r.URL.Query().Get("idempotency_key"))
		}
		eventID, err := ingestion.PersistEvent(r.Context(), pool, srcID, envID, idemKey, eventType, body)
		if err != nil {
			if strings.Contains(err.Error(), "events_source_id_external_event_id_key") {
				// Idempotent replay: return the already-stored event id.
				var existing string
				_ = pool.QueryRow(r.Context(), `
					SELECT id::text FROM events WHERE source_id = $1::uuid AND external_event_id = $2
				`, srcID, idemKey).Scan(&existing)
				writeJSON(w, http.StatusAccepted, map[string]any{
					"success": true, "status": "duplicate", "event_id": existing,
					"received_at": time.Now().UTC().Format(time.RFC3339),
				})
				return
			}
			log.Printf("persist: %v", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "persist failed"})
			return
		}
		metering.RecordBestEffort(r.Context(), pool, orgID, envID, metering.IncomingEvents, 1)
		writeJSON(w, http.StatusAccepted, map[string]any{
			"success": true, "event_id": eventID, "status": "accepted",
			"received_at": time.Now().UTC().Format(time.RFC3339),
		})
	}
}

// normalizeIngestBody accepts JSON, form-encoded bodies, plain-text bodies
// (wrapped as {"raw": "..."}), and empty bodies via query parameters. It
// always returns a JSON object so downstream storage and matching are stable.
func normalizeIngestBody(r *http.Request, raw []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 {
		if json.Valid(trimmed) {
			return trimmed, nil
		}
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			vals, err := url.ParseQuery(string(trimmed))
			if err != nil {
				return nil, errors.New("invalid form body")
			}
			return valuesToJSON(vals)
		}
		if strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "application/cloudevents") {
			return nil, errors.New("invalid json")
		}
		out, _ := json.Marshal(map[string]any{"raw": string(raw), "content_type": ct})
		return out, nil
	}
	if len(r.URL.Query()) > 0 {
		return valuesToJSON(r.URL.Query())
	}
	return []byte("{}"), nil
}

func valuesToJSON(vals url.Values) ([]byte, error) {
	m := make(map[string]any, len(vals))
	for k, vs := range vals {
		if len(vs) == 1 {
			m[k] = vs[0]
		} else if len(vs) > 1 {
			m[k] = vs
		}
	}
	return json.Marshal(m)
}

// listSources proves tenant-scoped management reads (PRD §10.5). When the
// caller selected an environment, only that environment's sources are listed.
func listSources(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orgID := tenant.OrganizationID(r.Context())
		env := tenant.EnvironmentID(r.Context())
		rows, err := pool.Query(r.Context(), `
			SELECT s.id::text, s.name, s.source_type, s.public_key, s.endpoint_key, s.status,
			       s.allowed_methods, s.auth_config, s.signature_config,
			       COALESCE(e.name, ''), COALESCE(p.name, '')
			FROM sources s
			JOIN environments e ON e.id = s.environment_id
			JOIN projects p ON p.id = e.project_id
			WHERE p.organization_id::text = $1
			  AND ($2 = '' OR s.environment_id::text = $2)
			ORDER BY s.created_at DESC LIMIT 100
		`, orgID, env)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type src struct {
			ID            string   `json:"id"`
			Name          string   `json:"name"`
			Type          string   `json:"source_type"`
			PublicKey     string   `json:"public_key"`
			EndpointKey   string   `json:"endpoint_key"`
			Status        string   `json:"status"`
			Allowed       []string `json:"allowed_methods"`
			AuthType      string   `json:"auth_type"`
			SignatureType string   `json:"signature_type"`
			EnvName       string   `json:"environment_name"`
			ProjectName   string   `json:"project_name"`
		}
		var out []src
		for rows.Next() {
			var s src
			var allowedRaw, authRaw, sigRaw []byte
			if err := rows.Scan(&s.ID, &s.Name, &s.Type, &s.PublicKey, &s.EndpointKey, &s.Status,
				&allowedRaw, &authRaw, &sigRaw, &s.EnvName, &s.ProjectName); err != nil {
				continue
			}
			_ = json.Unmarshal(allowedRaw, &s.Allowed)
			if s.Allowed == nil {
				s.Allowed = []string{}
			}
			if dec, derr := secrets.Decrypt(s.EndpointKey, secrets.AADSourceEndpoint); derr == nil {
				s.EndpointKey = string(dec)
			}
			authRaw, _ = secrets.DecryptJSONB(authRaw, secrets.AADSourceAuth)
			sigRaw, _ = secrets.DecryptJSONB(sigRaw, secrets.AADSourceSignature)
			var m map[string]any
			_ = json.Unmarshal(authRaw, &m)
			if t, _ := m["type"].(string); t != "" {
				s.AuthType = t
			} else if _, ok := m["secret"].(string); ok {
				s.AuthType = "secret"
			} else {
				s.AuthType = "none"
			}
			m = nil
			_ = json.Unmarshal(sigRaw, &m)
			if t, _ := m["type"].(string); t != "" {
				s.SignatureType = t
			} else {
				s.SignatureType = "none"
			}
			out = append(out, s)
		}
		if out == nil {
			out = []src{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}
