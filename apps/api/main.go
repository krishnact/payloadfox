// Command api runs the PayloadFox management + ingestion HTTP server.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/db"
	"github.com/stacklab-cs/payloadfox/internal/ingestion"
	"github.com/stacklab-cs/payloadfox/internal/metering"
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

	// newServer installs cfg as appCfg and wires every route; integration
	// tests build the identical handler tree through it (see server.go).
	handler := newServer(cfg, pool)

	log.Printf("api listening on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, handler))
}

// ingestHandler implements TDD §2: authenticate source, validate, persist
// event + outbox in one transaction, then return 202. Signature verification
// (HMAC/provider presets) is the next increment; raw body is already preserved.
func ingestHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.PathValue("key")
		var srcID, envID, orgID string
		var sigRaw []byte
		err := pool.QueryRow(r.Context(), `
			SELECT s.id::text, s.environment_id::text, s.signature_config, p.organization_id::text
			FROM sources s
			JOIN environments e ON e.id = s.environment_id
			JOIN projects p ON p.id = e.project_id
			WHERE s.endpoint_key = $1 AND s.status = 'enabled'
		`, key).Scan(&srcID, &envID, &sigRaw, &orgID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown source"})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		if err != nil {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "payload too large"})
			return
		}
		if !json.Valid(body) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
			return
		}
		var sigCfg map[string]any
		if len(sigRaw) > 0 {
			_ = json.Unmarshal(sigRaw, &sigCfg)
		}
		if err := source.Verify(body, r.Header.Get, sigCfg); err != nil {
			log.Printf("signature reject for source %s: %v", key, err)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid signature"})
			return
		}
		// Plan quotas are a managed-service (cloud) feature. Self-hosted OSS
		// installs are unlimited: the plans table may exist but is never
		// enforced here.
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
		eventType := r.Header.Get("X-PayloadFox-Event-Type")
		if eventType == "" {
			eventType = "unknown"
		}
		eventID, err := ingestion.PersistEvent(r.Context(), pool, srcID, envID,
			r.Header.Get("Idempotency-Key"), eventType, body)
		if err != nil {
			if strings.Contains(err.Error(), "events_source_id_external_event_id_key") {
				// Idempotent replay: return the already-stored event id.
				var existing string
				extID := r.Header.Get("Idempotency-Key")
				_ = pool.QueryRow(r.Context(), `
					SELECT id::text FROM events WHERE source_id = $1::uuid AND external_event_id = $2
				`, srcID, extID).Scan(&existing)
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

// listSources proves tenant-scoped management reads (PRD §10.5).
func listSources(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		orgID := tenant.OrganizationID(r.Context())
		rows, err := pool.Query(r.Context(), `
			SELECT s.id::text, s.name, s.source_type, s.endpoint_key, s.status
			FROM sources s
			JOIN environments e ON e.id = s.environment_id
			JOIN projects p ON p.id = e.project_id
			WHERE p.organization_id::text = $1
			ORDER BY s.created_at DESC LIMIT 100
		`, orgID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		type src struct {
			ID, Name, Type, EndpointKey, Status string
		}
		var out []src
		for rows.Next() {
			var s src
			if err := rows.Scan(&s.ID, &s.Name, &s.Type, &s.EndpointKey, &s.Status); err != nil {
				continue
			}
			out = append(out, s)
		}
		if out == nil {
			out = []src{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}
