package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/metrics"
)

func TestMetricsRenderFormat(t *testing.T) {
	snap := metrics.Snapshot{
		Deliveries:      map[string]int64{"succeeded": 7, "weird_status": 1},
		EventsIngested:  42,
		OutboxPending:   3,
		OutboxPublished: 9,
	}
	var sb strings.Builder
	if err := snap.Render(&sb); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := sb.String()
	for _, st := range []string{"pending", "inflight", "succeeded", "retrying", "dead_letter", "cancelled", "expired", "weird_status"} {
		if !strings.Contains(body, `payloadfox_deliveries_total{status="`+st+`"}`) {
			t.Errorf("missing status sample %q", st)
		}
	}
	for _, want := range []string{
		"payloadfox_deliveries_total{status=\"succeeded\"} 7",
		"payloadfox_deliveries_total{status=\"pending\"} 0", // zero-filled
		"payloadfox_events_ingested_total 42",
		"payloadfox_outbox_queue_depth{state=\"pending\"} 3",
		"payloadfox_outbox_queue_depth{state=\"published\"} 9",
		"# TYPE payloadfox_deliveries_total gauge",
		"# TYPE payloadfox_events_ingested_total counter",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	assertParseable(t, body)
	if !strings.HasSuffix(body, "\n") {
		t.Error("exposition must end with a newline")
	}
}

// assertParseable walks the exposition text: comments are skipped, every
// sample line must be `name{labels} number` or `name number`.
func assertParseable(t *testing.T, body string) {
	t.Helper()
	for _, line := range strings.Split(strings.TrimSuffix(body, "\n"), "\n") {
		if line == "" || strings.HasPrefix(line, "# ") {
			continue
		}
		i := strings.LastIndex(line, " ")
		if i <= 0 {
			t.Errorf("unparseable sample line %q", line)
			continue
		}
		name, val := line[:i], line[i+1:]
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			t.Errorf("sample %q: value %q not an int", name, val)
		}
		if !strings.HasPrefix(name, "payloadfox_") {
			t.Errorf("metric %q missing payloadfox_ prefix", name)
		}
	}
}

func TestMetricsHandlerAuth(t *testing.T) {
	// Dead pool: passes auth but fails the scrape → proves the guard let it
	// through (500, not 401/404).
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dead, err := pgxpool.New(ctx, "postgres://pf:pf@127.0.0.1:1/pf?connect_timeout=1")
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer dead.Close()
	col := metrics.New(dead)

	get := func(want int, token, authz string) *http.Response {
		t.Helper()
		h := metricsHandler(token, col)
		req := httptest.NewRequest("GET", "/metrics", nil)
		if authz != "" {
			req.Header.Set("Authorization", authz)
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		if rec.Code != want {
			t.Fatalf("token=%q authz=%q: got %d, want %d (%s)", token, authz, rec.Code, want, rec.Body.String())
		}
		return rec.Result()
	}

	// No token configured → route does not exist.
	get(http.StatusNotFound, "", "")
	get(http.StatusNotFound, "", "Bearer whatever")
	// Token configured → bearer required, constant-time checked.
	get(http.StatusUnauthorized, "s3cret", "")
	get(http.StatusUnauthorized, "s3cret", "Bearer wrong")
	get(http.StatusUnauthorized, "s3cret", "Basic s3cret") // wrong scheme
	get(http.StatusUnauthorized, "s3cret", "Bearer")       // no value
	// Correct token reaches the collector; the dead pool surfaces as 500.
	get(http.StatusInternalServerError, "s3cret", "Bearer s3cret")
}

// TestMetricsEndpointIntegration drives the real router over the live test
// schema (skips without TEST_DATABASE_URL): 200 + valid exposition with the
// configured token, 404 on a server without one.
func TestMetricsEndpointIntegration(t *testing.T) {
	if testPool == nil {
		t.Skip("TEST_DATABASE_URL not set")
	}
	srv := httptest.NewServer(newServer(config.Config{MetricsToken: "scrape-token", DatabaseURL: os.Getenv("TEST_DATABASE_URL")}, testPool))
	defer srv.Close()
	req, _ := http.NewRequest("GET", srv.URL+"/metrics", nil)
	req.Header.Set("Authorization", "Bearer scrape-token")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("content-type %q", ct)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	for _, want := range []string{"payloadfox_deliveries_total", "payloadfox_events_ingested_total", "payloadfox_outbox_queue_depth"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("missing metric family %q:\n%s", want, body)
		}
	}
	assertParseable(t, string(body))

	// A server with no token configured never exposes the endpoint.
	off := httptest.NewServer(newServer(config.Config{DatabaseURL: os.Getenv("TEST_DATABASE_URL")}, testPool))
	defer off.Close()
	resp2, err := http.Get(off.URL + "/metrics")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("unconfigured /metrics: got %d, want 404", resp2.StatusCode)
	}
}
