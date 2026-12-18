// HTTP server assembly: every route of the management + ingestion API is
// wired here so main() and the integration tests build the exact same
// handler tree. Behavior is identical to the previous inline construction in
// main(): the mux is wrapped with the CORS allowlist before it is served.
package main

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/metrics"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

// newServer wires all routes against cfg + pool and returns the handler that
// main serves. It also installs cfg as the process-wide appCfg the handlers
// read (edition, tunnel settings) — tests build servers with different
// editions this way, so appCfg MUST be set here, not only in main().
func newServer(cfg config.Config, pool *pgxpool.Pool) http.Handler {
	appCfg = cfg
	if err := secrets.SetKey(cfg.EncryptionKey); err != nil {
		panic("encryption key: " + err.Error())
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "edition": appCfg.Edition})
	})
	mux.HandleFunc("GET /metrics", metricsHandler(cfg.MetricsToken, metrics.New(pool)))
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "db unreachable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/v1/sources/{key}/events", ingestHandler(pool))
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
	mux.Handle("GET /v1/tunnels/services", mgmt(listAllTunnelServices(pool)))
	mux.Handle("POST /v1/tunnels/agents/{agent_id}/services", mgmt(registerService(pool)))
	mux.Handle("GET /v1/tunnels/agents/{agent_id}/services", mgmt(listServices(pool)))
	mux.Handle("DELETE /v1/tunnels/agents/{agent_id}/services/{service_id}", mgmt(deleteService(pool)))
	mux.HandleFunc("POST /v1/tunnels/bootstrap", bootstrapAgent(pool))
	mux.Handle("GET /v1/usage", auth.Middleware(pool, http.HandlerFunc(getUsage(pool))))
	mux.Handle("GET /v1/billing/plans", auth.Middleware(pool, http.HandlerFunc(listPlans(pool))))
	mux.Handle("GET /v1/billing/subscription", auth.Middleware(pool, http.HandlerFunc(getSubscription(pool))))
	mux.Handle("POST /v1/billing/subscription", auth.Middleware(pool, http.HandlerFunc(postSubscription(pool))))
	// Provider checkouts (cloud edition): Stripe hosted Checkout and Doku
	// Hosted Payment (IDR). Both write nothing durable here — completion is
	// recorded by the signed webhooks below.
	mux.Handle("POST /v1/billing/checkout", auth.Middleware(pool, http.HandlerFunc(stripeCheckout(pool))))
	mux.Handle("POST /v1/billing/doku/checkout", auth.Middleware(pool, http.HandlerFunc(dokuCheckout(pool))))
	mux.HandleFunc("POST /v1/billing/webhook", billingWebhook(pool, cfg.StripeWebhookSecret))
	// Doku routes carry no auth middleware: the POST notification is
	// authenticated by its HMAC signature (URL is public, like Stripe's) and
	// the GET is a stateless browser landing page.
	mux.HandleFunc("GET /v1/billing/doku/webhook", dokuWebhook(pool))
	mux.HandleFunc("POST /v1/billing/doku/webhook", dokuWebhook(pool))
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
	mux.Handle("GET /v1/settings/email", mgmt(getEmailSettings(pool)))
	mux.Handle("PUT /v1/settings/email", mgmt(putEmailSettings(pool)))
	mux.Handle("POST /v1/settings/email/test", mgmt(testEmailSettings(pool)))
	mux.Handle("POST /v1/invites", mgmt(createInvite(pool)))
	mux.Handle("DELETE /v1/members/{user_id}", mgmt(revokeMember(pool)))

	return withCORS(cfg.AllowedOrigins, mux)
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
		if r.Method == http.MethodOptions && r.Header.Get("Origin") != "" {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-PayloadFox-Environment, X-PayloadFox-Event-Type, Idempotency-Key")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
