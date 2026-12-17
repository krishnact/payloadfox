// Edition behaviour at the handler boundary: the OSS build ingests without
// ever consulting plan quotas, while the cloud build gates ingestion on the
// org's effective plan. Quota seeding is done with direct SQL against the
// plans/billing_subscriptions tables (a 1-event custom plan) so the test
// proves the gate in two requests instead of 1000.
package main

import (
	"context"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/config"
)

// TestIntegrationOSSIngestUnlimited asserts the self-hosted default: 60
// consecutive ingests all 202, no 429 — quota tables exist (migrations seed
// them) but are never consulted when Edition is "oss".
func TestIntegrationOSSIngestUnlimited(t *testing.T) {
	e := integrationEnv(t, config.EditionOSS)
	su := e.signup()
	_, key := e.createSource(su.EnvID, "Bulk")

	for i := 0; i < 60; i++ {
		body := `{"n":` + strconv.Itoa(i) + `}`
		resp, m := e.ingest(key, "bulk-"+strconv.Itoa(i), body)
		if resp.StatusCode != http.StatusAccepted {
			t.Fatalf("oss ingest %d: got %d, want 202 (no quota gate in oss): %v", i, resp.StatusCode, m)
		}
	}

	// The same server reports unlimited self-hosted billing: no plan catalogue.
	resp, m := e.call("GET", "/v1/billing/plans", nil, nil)
	e.wantStatus(resp, "GET", "/v1/billing/plans", http.StatusOK, m)
	if str(m, "edition") != config.EditionOSS || len(jsonList(m, "data")) != 0 {
		t.Fatalf("oss /v1/billing/plans = %v, want empty data, edition oss", m)
	}
	resp, m = e.call("GET", "/v1/billing/subscription", nil, nil)
	e.wantStatus(resp, "GET", "/v1/billing/subscription", http.StatusOK, m)
	if str(m, "plan_code") != "self-hosted" || m["quota_events_per_month"] != nil {
		t.Fatalf("oss /v1/billing/subscription = %v, want self-hosted + nil quota", m)
	}
	if got, _ := m["used_this_month"].(float64); got != 60 {
		t.Fatalf("oss used_this_month = %v, want 60 (metering runs in every edition)", m["used_this_month"])
	}

	// Plan switching is a cloud-only concept.
	resp, m = e.call("POST", "/v1/billing/subscription", map[string]any{"plan_code": "growth"}, nil)
	e.wantStatus(resp, "POST", "/v1/billing/subscription", http.StatusBadRequest, m)
}

// TestIntegrationCloudQuotaExhausted asserts the managed-service gate: with
// an active subscription on a 1-event plan, the first ingest passes and the
// next one is a 429 before anything is persisted.
func TestIntegrationCloudQuotaExhausted(t *testing.T) {
	e := integrationEnv(t, config.EditionCloud)
	su := e.signup()
	_, key := e.createSource(su.EnvID, "Metered")

	// Seed a tiny custom plan + active subscription directly. The migration-
	// seeded free plan (1000 events) would need 1001 posts to prove the gate.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	code := "itest_micro_" + randHex(e.t, 4)
	var planID string
	if err := e.pool.QueryRow(ctx, `
		INSERT INTO plans (code, name, quota_events_per_month, price_cents)
		VALUES ($1, 'IT Micro', 1, 0) RETURNING id::text
	`, code).Scan(&planID); err != nil {
		t.Fatalf("seed plan: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `
		INSERT INTO billing_subscriptions
		  (organization_id, plan_id, status, current_period_start, current_period_end)
		VALUES ($1::uuid, $2::uuid, 'active', date_trunc('month', now()), date_trunc('month', now()) + interval '1 month')
	`, su.OrgID, planID); err != nil {
		t.Fatalf("seed subscription: %v", err)
	}

	// First event: within quota (used 0 < 1) → 202, and it meters the org.
	resp, m := e.ingest(key, "quota-1", `{"n":1}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusAccepted, m)
	if str(m, "status") != "accepted" {
		t.Fatalf("first ingest = %v, want accepted", m)
	}

	// Second event: quota spent → 429, nothing stored (event count stays 1).
	resp, m = e.ingest(key, "quota-2", `{"n":2}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusTooManyRequests, m)
	if str(m, "error") != "monthly event quota exceeded" {
		t.Fatalf("429 body = %v, want quota error", m)
	}
	resp, m = e.call("GET", "/v1/events", nil, nil)
	e.wantStatus(resp, "GET", "/v1/events", http.StatusOK, m)
	if events := jsonList(m, "data"); len(events) != 1 {
		t.Fatalf("events after 429 = %d, want 1 (blocked ingest must not persist)", len(events))
	}

	// Cloud edition serves the plan catalogue and a computed subscription view.
	resp, m = e.call("GET", "/v1/billing/plans", nil, nil)
	e.wantStatus(resp, "GET", "/v1/billing/plans", http.StatusOK, m)
	if str(m, "edition") != config.EditionCloud || len(jsonList(m, "data")) < 2 {
		t.Fatalf("cloud /v1/billing/plans = %v, want catalogue", m)
	}
	resp, m = e.call("GET", "/v1/billing/subscription", nil, nil)
	e.wantStatus(resp, "GET", "/v1/billing/subscription", http.StatusOK, m)
	quota, _ := m["quota_events_per_month"].(float64)
	used, _ := m["used_this_month"].(float64)
	if str(m, "plan_code") != code || quota != 1 || used != 1 {
		t.Fatalf("cloud /v1/billing/subscription = %v, want plan %s quota 1 used 1", m, code)
	}
	if remaining, _ := m["remaining"].(float64); remaining != 0 {
		t.Fatalf("remaining = %v, want 0", m["remaining"])
	}

	// And the same quota-exhausted server can switch plans: moving to the
	// seeded free plan (1000) unblocks ingestion again.
	resp, m = e.call("POST", "/v1/billing/subscription", map[string]any{"plan_code": "free"}, nil)
	e.wantStatus(resp, "POST", "/v1/billing/subscription", http.StatusCreated, m)
	resp, m = e.ingest(key, "quota-3", `{"n":3}`)
	e.wantStatus(resp, "POST", "ingest", http.StatusAccepted, m)
}
