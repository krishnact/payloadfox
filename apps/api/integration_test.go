// Handler-level integration tests: they boot the real router (newServer,
// the exact handler tree main() serves) against a live PostgreSQL and drive
// HTTP through httptest. They self-skip unless TEST_DATABASE_URL points at a
// scratch database; TestMain wipes the public schema and re-applies every
// migrations/*.up.sql once per package run (see .github/workflows/integration.yml).
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/auth"
	"github.com/stacklab-cs/payloadfox/internal/config"
)

// testPool is established by TestMain when TEST_DATABASE_URL is set;
// nil means "no database available" and every integration test skips.
var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		fmt.Fprintln(os.Stderr, "TEST_DATABASE_URL not set — integration tests will skip")
		os.Exit(m.Run())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		fmt.Fprintf(os.Stderr, "TEST_DATABASE_URL: parse: %v\n", err)
		os.Exit(1)
	}
	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "TEST_DATABASE_URL: connect: %v\n", err)
		os.Exit(1)
	}
	if err := resetSchema(ctx, pool); err != nil {
		fmt.Fprintf(os.Stderr, "integration schema setup: %v\n", err)
		pool.Close()
		os.Exit(1)
	}
	testPool = pool
	code := m.Run()
	pool.Close()
	os.Exit(code)
}

// resetSchema drops and recreates the public schema, then applies every
// migration in version order — one canonical, known-empty schema per run.
// Tests then isolate themselves with random emails/slugs/plan codes instead
// of paying for a re-migrate per test.
func resetSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		return fmt.Errorf("wipe public schema: %w", err)
	}
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "*.up.sql"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		wd, _ := os.Getwd()
		return fmt.Errorf("no migrations/*.up.sql found relative to %s", wd)
	}
	sort.Strings(files) // version prefix 0000NN_* makes lexical order correct
	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			return fmt.Errorf("apply %s: %w", filepath.Base(f), err)
		}
	}
	return nil
}

// itEnv is a per-test world: an httptest server built through newServer
// against the package database, plus the caller's session cookie.
type itEnv struct {
	t     *testing.T
	srv   *httptest.Server
	pool  *pgxpool.Pool
	token string // pf_session value; attached automatically by call()
}

// integrationEnv builds a server for one edition. newServer installs cfg as
// the process-wide appCfg the handlers read, so each test controls the
// edition of its own server (tests run sequentially within the package).
func integrationEnv(t *testing.T, edition string) *itEnv {
	t.Helper()
	if testPool == nil {
		t.Skip("integration tests require TEST_DATABASE_URL (see .github/workflows/integration.yml)")
	}
	cfg := config.Config{
		Edition:        edition,
		DatabaseURL:    os.Getenv("TEST_DATABASE_URL"),
		CookieSecure:   false,
		AllowedOrigins: []string{"http://127.0.0.1:5173"},
	}
	srv := httptest.NewServer(newServer(cfg, testPool))
	t.Cleanup(srv.Close)
	return &itEnv{t: t, srv: srv, pool: testPool}
}

const itestPassword = "integration-secret-123"
const itestEventType = "itest.order.created"

// randHex returns 2n random hex chars, used to make every test's emails,
// org slugs and plan codes unique within the shared package schema.
func randHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// send performs one request. body: nil | raw string (verbatim, so tests can
// post invalid JSON) | anything else JSON-encoded. Returns the response
// (headers intact, body already drained) plus the decoded JSON object.
func (e *itEnv) send(withSession bool, method, path string, body any, hdr map[string]string) (*http.Response, map[string]any) {
	e.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		r = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, r)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if withSession && e.token != "" {
		req.AddCookie(&http.Cookie{Name: auth.SessionCookie, Value: e.token})
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", method, path, err)
	}
	return resp, e.decode(resp)
}

// call sends with the session cookie; bare sends without it.
func (e *itEnv) call(method, path string, body any, hdr map[string]string) (*http.Response, map[string]any) {
	e.t.Helper()
	return e.send(true, method, path, body, hdr)
}

func (e *itEnv) bare(method, path string, body any, hdr map[string]string) (*http.Response, map[string]any) {
	e.t.Helper()
	return e.send(false, method, path, body, hdr)
}

func (e *itEnv) decode(resp *http.Response) map[string]any {
	e.t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		e.t.Fatalf("read body: %v", err)
	}
	if len(raw) == 0 {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		// Not fatal: several tests only assert on status codes; surface the
		// payload under _raw so failures still print something useful.
		return map[string]any{"_raw": string(raw)}
	}
	return m
}

func (e *itEnv) wantStatus(resp *http.Response, method, path string, code int, m map[string]any) {
	e.t.Helper()
	if resp.StatusCode != code {
		e.t.Fatalf("%s %s: got %d, want %d (body %v)", method, path, resp.StatusCode, code, m)
	}
}

// adoptSession captures the pf_session cookie from an auth response.
func (e *itEnv) adoptSession(resp *http.Response) string {
	e.t.Helper()
	e.token = ""
	for _, c := range resp.Cookies() {
		if c.Name == auth.SessionCookie && c.Value != "" {
			e.token = c.Value
		}
	}
	return e.token
}

type signupResult struct {
	UserID, OrgID, ProjectID, EnvID, Email string
}

// signup bootstraps a fresh account (user + org + default project +
// "production" environment) and adopts the returned session cookie.
func (e *itEnv) signup() signupResult {
	e.t.Helper()
	suffix := randHex(e.t, 5)
	email := "itest-" + suffix + "@example.com"
	resp, m := e.bare("POST", "/v1/auth/signup", map[string]any{
		"name": "Integration Tester", "email": email,
		"password": itestPassword, "org_name": "IT Org " + suffix,
	}, nil)
	e.wantStatus(resp, "POST", "/v1/auth/signup", http.StatusCreated, m)
	if e.adoptSession(resp) == "" {
		e.t.Fatal("signup did not set a session cookie")
	}
	return signupResult{
		UserID: str(m, "user_id"), OrgID: str(m, "organization_id"),
		ProjectID: str(m, "project_id"), EnvID: str(m, "environment_id"), Email: email,
	}
}

// createSource creates a webhook source in envID. envAuth demands an
// environment scope, so a session caller must name one via header.
func (e *itEnv) createSource(envID, name string) (id, endpointKey string) {
	e.t.Helper()
	resp, m := e.call("POST", "/v1/sources", map[string]any{"name": name, "source_type": "webhook"},
		map[string]string{auth.EnvironmentHeader: envID})
	e.wantStatus(resp, "POST", "/v1/sources", http.StatusCreated, m)
	return str(m, "id"), str(m, "endpoint_key")
}

// ingest posts to the public per-source endpoint (no management auth).
func (e *itEnv) ingest(endpointKey, idemKey, rawBody string) (*http.Response, map[string]any) {
	e.t.Helper()
	path := "/v1/sources/" + endpointKey + "/events"
	hdr := map[string]string{"X-PayloadFox-Event-Type": itestEventType}
	if idemKey != "" {
		hdr["Idempotency-Key"] = idemKey
	}
	return e.bare("POST", path, rawBody, hdr)
}

func str(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return s
}

func jsonList(m map[string]any, k string) []any {
	v, _ := m[k].([]any)
	return v
}

// ---------- tests ----------

// TestIntegrationAuthFlow covers signup → session cookie → /v1/auth/me,
// duplicate email rejection, login credential checks and logout invalidation.
func TestIntegrationAuthFlow(t *testing.T) {
	e := integrationEnv(t, config.EditionOSS)

	// The test server is the production handler tree, edition reported live.
	resp, m := e.bare("GET", "/healthz", nil, nil)
	e.wantStatus(resp, "GET", "/healthz", http.StatusOK, m)
	if str(m, "edition") != config.EditionOSS {
		t.Fatalf("healthz edition = %q, want %q", m["edition"], config.EditionOSS)
	}

	// Unauthenticated introspection is rejected.
	resp, m = e.bare("GET", "/v1/auth/me", nil, nil)
	e.wantStatus(resp, "GET", "/v1/auth/me", http.StatusUnauthorized, m)

	// Signup bootstraps user + org + project + environment and sets the cookie.
	su := e.signup()
	for _, f := range []struct {
		name, val string
	}{{"user_id", su.UserID}, {"organization_id", su.OrgID}, {"project_id", su.ProjectID}, {"environment_id", su.EnvID}} {
		if f.val == "" {
			t.Fatalf("signup response missing %s: %+v", f.name, su)
		}
	}

	// /v1/auth/me rides the session cookie: identity, owner membership,
	// and the active organization all line up with the signup response.
	resp, m = e.call("GET", "/v1/auth/me", nil, nil)
	e.wantStatus(resp, "GET", "/v1/auth/me", http.StatusOK, m)
	user, _ := m["user"].(map[string]any)
	if str(user, "email") != su.Email || str(user, "id") != su.UserID {
		t.Fatalf("me.user = %v, want email %s id %s", user, su.Email, su.UserID)
	}
	orgs := jsonList(m, "organizations")
	if len(orgs) != 1 {
		t.Fatalf("me.organizations = %v, want exactly one membership", orgs)
	}
	// me/listSources serialize Go structs directly, so keys are field names.
	if org, _ := orgs[0].(map[string]any); str(org, "ID") != su.OrgID || str(org, "Role") != "owner" {
		t.Fatalf("me.organizations[0] = %v, want owner of %s", orgs[0], su.OrgID)
	}
	if str(m, "active_organization") != su.OrgID {
		t.Fatalf("active_organization = %q, want %q", m["active_organization"], su.OrgID)
	}

	// Session-authenticated management reads work without any env header.
	resp, m = e.call("GET", "/v1/sources", nil, nil)
	e.wantStatus(resp, "GET", "/v1/sources", http.StatusOK, m)

	// Re-using the email conflicts.
	resp, m = e.bare("POST", "/v1/auth/signup", map[string]any{
		"name": "Copycat", "email": su.Email, "password": itestPassword, "org_name": "Other Org",
	}, nil)
	e.wantStatus(resp, "POST", "/v1/auth/signup", http.StatusConflict, m)

	// Login with the wrong password never issues a session.
	resp, m = e.bare("POST", "/v1/auth/login", map[string]any{"email": su.Email, "password": "wrong-password"}, nil)
	e.wantStatus(resp, "POST", "/v1/auth/login", http.StatusUnauthorized, m)

	// Correct credentials issue a fresh session cookie that works immediately.
	resp, m = e.bare("POST", "/v1/auth/login", map[string]any{"email": su.Email, "password": itestPassword}, nil)
	e.wantStatus(resp, "POST", "/v1/auth/login", http.StatusOK, m)
	if e.adoptSession(resp) == "" {
		t.Fatal("login did not set a session cookie")
	}
	resp, m = e.call("GET", "/v1/auth/me", nil, nil)
	e.wantStatus(resp, "GET", "/v1/auth/me", http.StatusOK, m)

	// Logout deletes the session server-side, not just the cookie: the same
	// token is dead for further /v1/auth/me calls.
	resp, m = e.call("POST", "/v1/auth/logout", nil, nil)
	e.wantStatus(resp, "POST", "/v1/auth/logout", http.StatusOK, m)
	resp, m = e.call("GET", "/v1/auth/me", nil, nil)
	e.wantStatus(resp, "GET", "/v1/auth/me", http.StatusUnauthorized, m)
}

// TestIntegrationSessionAndSourceLifecycle covers the dashboard path:
// create a source scoped through X-PayloadFox-Environment, ingest with an
// Idempotency-Key (202 accepted → 202 duplicate), and see exactly one event.
func TestIntegrationSessionAndSourceLifecycle(t *testing.T) {
	e := integrationEnv(t, config.EditionOSS)
	su := e.signup()

	// Management writes need an environment scope: header missing → 403.
	resp, m := e.call("POST", "/v1/sources", map[string]any{"name": "no-env"}, nil)
	e.wantStatus(resp, "POST", "/v1/sources", http.StatusForbidden, m)

	// With the header from the signup response, the source is created.
	srcID, key := e.createSource(su.EnvID, "Payments")
	if key == "" {
		t.Fatal("create source returned an empty endpoint_key")
	}

	// First delivery: 202 accepted.
	resp, m = e.ingest(key, "idem-1", `{"amount":100,"currency":"usd"}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusAccepted, m)
	if m["success"] != true || str(m, "status") != "accepted" || str(m, "event_id") == "" {
		t.Fatalf("first ingest = %v, want accepted with event_id", m)
	}
	firstID := str(m, "event_id")

	// Replay of the same Idempotency-Key: still 202, flagged duplicate,
	// and pointing at the very same event row.
	resp, m = e.ingest(key, "idem-1", `{"amount":100,"currency":"usd"}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusAccepted, m)
	if str(m, "status") != "duplicate" || str(m, "event_id") != firstID {
		t.Fatalf("replay ingest = %v, want duplicate of %s", m, firstID)
	}

	// Malformed payloads and unknown sources never reach persistence.
	resp, m = e.ingest(key, "idem-bad", `this is not json`)
	e.wantStatus(resp, "POST", "ingest", http.StatusBadRequest, m)
	resp, m = e.ingest("src_does_not_exist", "idem-x", `{"a":1}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusNotFound, m)

	// The organization sees exactly one event (the duplicate didn't store).
	resp, m = e.call("GET", "/v1/events", nil, nil)
	e.wantStatus(resp, "GET", "/v1/events", http.StatusOK, m)
	events := jsonList(m, "data")
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1 (idempotent replay must not store twice): %v", len(events), events)
	}
	ev, _ := events[0].(map[string]any)
	if str(ev, "id") != firstID || str(ev, "source_id") != srcID || str(ev, "event_type") != itestEventType {
		t.Fatalf("event row = %v, want id %s source %s type %s", ev, firstID, srcID, itestEventType)
	}

	// And the source shows up in the tenant-scoped listing.
	resp, m = e.call("GET", "/v1/sources", nil, nil)
	e.wantStatus(resp, "GET", "/v1/sources", http.StatusOK, m)
	sources := jsonList(m, "data")
	if len(sources) != 1 || str(sources[0].(map[string]any), "id") != srcID {
		t.Fatalf("sources = %v, want just %s", sources, srcID)
	}
}

// TestIntegrationAPIKeyBearerAccess creates an API key through the session
// and drives the Bearer path: /v1/events reads the ingested event, /v1/usage
// reflects the metered write, and revocation kills the key.
func TestIntegrationAPIKeyBearerAccess(t *testing.T) {
	e := integrationEnv(t, config.EditionOSS)
	su := e.signup()
	_, key := e.createSource(su.EnvID, "Orders")

	resp, m := e.ingest(key, "idem-k1", `{"ok":true}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusAccepted, m)

	// Create an org-wide key (no environment header) via the session.
	resp, m = e.call("POST", "/v1/api-keys", map[string]any{
		"name": "ci-key", "scopes": []string{"events:read"},
	}, nil)
	e.wantStatus(resp, "POST", "/v1/api-keys", http.StatusCreated, m)
	secret, keyID := str(m, "secret"), str(m, "id")
	if !strings.HasPrefix(secret, "pf_") || keyID == "" {
		t.Fatalf("api key response = %v, want pf_ secret and id", m)
	}
	bearer := map[string]string{"Authorization": "Bearer " + secret}

	// Bearer access to the events feed — tenant-scoped to the key's org.
	resp, m = e.bare("GET", "/v1/events", nil, bearer)
	e.wantStatus(resp, "GET", "/v1/events", http.StatusOK, m)
	events := jsonList(m, "data")
	if len(events) != 1 || str(events[0].(map[string]any), "event_type") != itestEventType {
		t.Fatalf("bearer /v1/events = %v, want one %s event", events, itestEventType)
	}

	// Metering wiring is visible through the same key.
	resp, m = e.bare("GET", "/v1/usage", nil, bearer)
	e.wantStatus(resp, "GET", "/v1/usage", http.StatusOK, m)
	usage, _ := m["data"].(map[string]any)
	if got, _ := usage["incoming_events"].(float64); got != 1 {
		t.Fatalf("usage incoming_events = %v, want 1", usage["incoming_events"])
	}

	// A fabricated key is rejected.
	resp, m = e.bare("GET", "/v1/events", nil, map[string]string{"Authorization": "***"})
	e.wantStatus(resp, "GET", "/v1/events", http.StatusUnauthorized, m)

	// Revoking the key takes effect immediately.
	resp, m = e.bare("DELETE", "/v1/api-keys/"+keyID, nil, bearer)
	e.wantStatus(resp, "DELETE", "api-keys", http.StatusNoContent, m)
	resp, m = e.bare("GET", "/v1/events", nil, bearer)
	e.wantStatus(resp, "GET", "/v1/events", http.StatusUnauthorized, m)
}
