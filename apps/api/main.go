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

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/db"
	"github.com/stacklab-cs/payloadfox/internal/ingestion"
	"github.com/stacklab-cs/payloadfox/internal/metering"
	"github.com/stacklab-cs/payloadfox/internal/source"
	"github.com/stacklab-cs/payloadfox/internal/tenant"

	"github.com/jackc/pgx/v5/pgxpool"
)

const maxBodyBytes = 1 << 20 // 1 MiB default ingest limit (configurable per source later)

// appCfg is the process configuration, set once in main before serving. The
// tunnel handlers (tunnel.go) read the CA dir / gateway address from it.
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
	appCfg = cfg
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "edition": appCfg.Edition})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "db unreachable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("POST /v1/sources/{key}/events", ingestHandler(pool))
	mux.Handle("GET /v1/sources", auth.Middleware(pool, http.HandlerFunc(listSources(pool))))
	mgmt := func(h http.HandlerFunc) http.Handler { return auth.Middleware(pool, h) }
	mux.Handle("GET /v1/events", mgmt(listEvents(pool)))
	mux.Handle("GET /v1/events/{event_id}", mgmt(getEvent(pool)))
	mux.Handle("GET /v1/events/{event_id}/deliveries", mgmt(listDeliveries(pool)))
	mux.Handle("GET /v1/deliveries", mgmt(listDeliveries(pool)))
	mux.Handle("GET /v1/deliveries/{delivery_id}", mgmt(deliveryDetail(pool, false)))
	mux.Handle("GET /v1/deliveries/{delivery_id}/attempts", mgmt(deliveryDetail(pool, true)))
	mux.Handle("POST /v1/deliveries/{delivery_id}/replay", mgmt(replayDelivery(pool)))
	mux.Handle("POST /v1/deliveries/replay", mgmt(replayBatch(pool)))
	mux.Handle("POST /v1/routes/{route_id}/test", mgmt(testRoute(pool)))
	mux.Handle("POST /v1/sources", envAuth(pool, createSource(pool)))
	mux.Handle("GET /v1/sources/{source_id}", envAuth(pool, getSource(pool)))
	mux.Handle("PATCH /v1/sources/{source_id}", envAuth(pool, patchSource(pool)))
	mux.Handle("DELETE /v1/sources/{source_id}", envAuth(pool, deleteSource(pool)))
	mux.Handle("POST /v1/sources/{source_id}/rotate-secret", envAuth(pool, rotateSourceSecret(pool)))
	mux.Handle("POST /v1/destinations", envAuth(pool, createDestination(pool)))
	mux.Handle("GET /v1/destinations", envAuth(pool, listDestinations(pool)))
	mux.Handle("GET /v1/destinations/{destination_id}", envAuth(pool, getDestination(pool)))
	mux.Handle("PATCH /v1/destinations/{destination_id}", envAuth(pool, patchDestination(pool)))
	mux.Handle("DELETE /v1/destinations/{destination_id}", envAuth(pool, deleteDestination(pool)))
	mux.Handle("POST /v1/destinations/{destination_id}/test", envAuth(pool, testDestination(pool)))
	mux.Handle("POST /v1/routes", envAuth(pool, createRoute(pool)))
	mux.Handle("GET /v1/routes", envAuth(pool, listRoutes(pool)))
	mux.Handle("GET /v1/routes/{route_id}", envAuth(pool, getRoute(pool)))
	mux.Handle("PATCH /v1/routes/{route_id}", envAuth(pool, patchRoute(pool)))
	mux.Handle("DELETE /v1/routes/{route_id}", envAuth(pool, deleteRoute(pool)))
	mux.Handle("POST /v1/routes/{route_id}/enable", envAuth(pool, setRouteStatus(pool, true)))
	mux.Handle("POST /v1/routes/{route_id}/disable", envAuth(pool, setRouteStatus(pool, false)))
	mux.Handle("POST /v1/workflows", envAuth(pool, createWorkflow(pool)))
	mux.Handle("GET /v1/workflows", envAuth(pool, listWorkflows(pool)))
	mux.Handle("GET /v1/workflows/{workflow_id}", envAuth(pool, getWorkflow(pool)))
	mux.Handle("POST /v1/workflows/{workflow_id}/draft", envAuth(pool, saveDraft(pool)))
	mux.Handle("POST /v1/workflows/{workflow_id}/validate", envAuth(pool, validateDefinition(pool)))
	mux.Handle("POST /v1/workflows/{workflow_id}/publish", envAuth(pool, publishVersion(pool, false)))
	mux.Handle("POST /v1/workflows/{workflow_id}/rollback", envAuth(pool, publishVersion(pool, true)))
	mux.Handle("POST /v1/workflows/{workflow_id}/test", envAuth(pool, testWorkflow(pool)))
	mux.Handle("GET /v1/workflows/{workflow_id}/versions", envAuth(pool, listVersions(pool)))
	mux.Handle("GET /v1/workflows/{workflow_id}/executions", envAuth(pool, listExecutions(pool)))
	mux.Handle("GET /v1/executions/{execution_id}", envAuth(pool, getExecution(pool)))
	mux.Handle("POST /v1/tunnels/agents/register", mgmt(registerAgent(pool)))
	mux.Handle("GET /v1/tunnels/agents", mgmt(listAgents(pool)))
	mux.Handle("GET /v1/tunnels/agents/{agent_id}", mgmt(getAgent(pool)))
	mux.Handle("POST /v1/tunnels/agents/{agent_id}/revoke", mgmt(revokeAgent(pool)))
	mux.Handle("POST /v1/tunnels/agents/{agent_id}/services", mgmt(registerService(pool)))
	mux.Handle("GET /v1/tunnels/agents/{agent_id}/services", mgmt(listServices(pool)))
	mux.Handle("DELETE /v1/tunnels/agents/{agent_id}/services/{service_id}", mgmt(deleteService(pool)))
	mux.HandleFunc("POST /v1/tunnels/bootstrap", bootstrapAgent(pool))
	mux.Handle("GET /v1/usage", auth.Middleware(pool, http.HandlerFunc(getUsage(pool))))
	mux.Handle("GET /v1/billing/plans", auth.Middleware(pool, http.HandlerFunc(listPlans(pool))))
	mux.Handle("GET /v1/billing/subscription", auth.Middleware(pool, http.HandlerFunc(getSubscription(pool))))
	mux.Handle("POST /v1/billing/subscription", auth.Middleware(pool, http.HandlerFunc(postSubscription(pool))))
	mux.HandleFunc("POST /v1/billing/webhook", billingWebhook(pool, cfg.StripeWebhookSecret))
	mux.Handle("POST /v1/api-keys", auth.Middleware(pool, http.HandlerFunc(createAPIKey(pool))))
	mux.Handle("GET /v1/api-keys", auth.Middleware(pool, http.HandlerFunc(listAPIKeys(pool))))
	mux.Handle("POST /v1/api-keys/{key_id}/rotate", auth.Middleware(pool, http.HandlerFunc(rotateAPIKey(pool))))
	mux.Handle("DELETE /v1/api-keys/{key_id}", auth.Middleware(pool, http.HandlerFunc(revokeAPIKey(pool))))

	mux.HandleFunc("POST /v1/auth/signup", signup(pool, cfg.CookieSecure))
	mux.HandleFunc("POST /v1/auth/login", login(pool, cfg.CookieSecure))
	mux.HandleFunc("POST /v1/auth/logout", logout(pool))
	mux.HandleFunc("POST /v1/auth/accept-invite", acceptInvite(pool, cfg.CookieSecure))
	mux.Handle("GET /v1/auth/me", mgmt(me(pool)))
	mux.Handle("POST /v1/auth/switch-org", mgmt(switchOrg(pool)))
	mux.Handle("GET /v1/projects", mgmt(listProjects(pool)))
	mux.Handle("POST /v1/projects", mgmt(createProject(pool)))
	mux.Handle("GET /v1/environments", mgmt(listEnvironments(pool)))
	mux.Handle("POST /v1/environments", mgmt(createEnvironment(pool)))
	mux.Handle("GET /v1/members", mgmt(listMembers(pool)))
	mux.Handle("POST /v1/invites", mgmt(createInvite(pool)))
	mux.Handle("DELETE /v1/members/{user_id}", mgmt(revokeMember(pool)))

	log.Printf("api listening on :%s", cfg.Port)
	log.Fatal(http.ListenAndServe(":"+cfg.Port, withCORS(cfg.AllowedOrigins, mux)))
}

// withCORS allows the dashboard (a different origin/port) to send
// credentialed requests (the session cookie). The session cookie is a
// bearer credential, so the origin is matched against an explicit
// allowlist, never reflected blindly or wildcarded — reflecting any
// Origin here would let any site ride a signed-in user's session.
func withCORS(allowed []string, next http.Handler) http.Handler {
	allow := make(map[string]bool, len(allowed))
	for _, o := range allowed {
		if o = strings.TrimSpace(o); o != "" {
			allow[o] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Vary", "Origin")
		if origin := r.Header.Get("Origin"); origin != "" && allow[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-PayloadFox-Environment")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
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
