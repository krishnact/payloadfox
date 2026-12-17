// Billing subscription management and quota enforcement (PRD §12).
// Plans and quotas apply to the cloud edition (the managed payloadfox.com
// service) only: in the self-hosted OSS edition (the default) ingestion is
// unlimited and these endpoints degrade to a usage view. A nil quota always
// means unlimited.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/billing"
	"github.com/stacklab-cs/payloadfox/internal/metering"
)

// errQuotaExceeded is returned when the org's monthly event quota is spent.
var errQuotaExceeded = errors.New("monthly event quota exceeded")

// activePlan resolves the org's effective plan: the active subscription's
// plan, or the free plan when unsubscribed. A nil quota means unlimited.
func activePlan(ctx context.Context, pool *pgxpool.Pool, orgID string) (planID, planCode string, quota *int64, err error) {
	err = pool.QueryRow(ctx, `
		SELECT p.id::text, p.code, p.quota_events_per_month
		FROM billing_subscriptions s
		JOIN plans p ON p.id = s.plan_id
		WHERE s.organization_id = $1::uuid AND s.status = 'active'
		ORDER BY s.created_at DESC LIMIT 1
	`, orgID).Scan(&planID, &planCode, &quota)
	if err == nil {
		return planID, planCode, quota, nil
	}
	err = pool.QueryRow(ctx, `
		SELECT id::text, code, quota_events_per_month FROM plans WHERE code = 'free' AND active
	`).Scan(&planID, &planCode, &quota)
	return planID, planCode, quota, err
}

// checkEventQuota enforces the monthly event quota before ingestion persists
// anything. Concurrent requests may overshoot by a small margin; billing
// reconciliation uses the usage records themselves, not this gate.
func checkEventQuota(ctx context.Context, pool *pgxpool.Pool, orgID string) error {
	_, _, quota, err := activePlan(ctx, pool, orgID)
	if err != nil {
		return err
	}
	if quota == nil {
		return nil
	}
	start, _ := metering.MonthBounds(time.Now())
	var used int64
	err = pool.QueryRow(ctx, `
		SELECT COALESCE(sum(quantity),0)::bigint FROM usage_records
		WHERE organization_id = $1::uuid AND metric = 'incoming_events' AND period_start >= $2
	`, orgID, start).Scan(&used)
	if err != nil {
		return err
	}
	if used >= *quota {
		return errQuotaExceeded
	}
	return nil
}

func listPlans(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !appCfg.IsCloud() {
			// Self-hosted edition: no plan catalogue, no quotas.
			writeJSON(w, http.StatusOK, map[string]any{"data": []map[string]any{}, "edition": appCfg.Edition})
			return
		}
		rows, err := pool.Query(r.Context(), `
			SELECT code, name, quota_events_per_month, quota_destinations,
			       quota_retention_days, price_cents
			FROM plans WHERE active ORDER BY price_cents
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var code, name string
			var qEvents *int64
			var qDests, qRet, price *int
			if err := rows.Scan(&code, &name, &qEvents, &qDests, &qRet, &price); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"code": code, "name": name, "quota_events_per_month": qEvents,
				"quota_destinations": qDests, "quota_retention_days": qRet,
				"price_cents": price,
			})
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out, "edition": appCfg.Edition})
	}
}

func getSubscription(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		org := orgID(r)
		// Usage metering runs in every edition; only the cloud edition has a
		// plan to resolve.
		start, _ := metering.MonthBounds(time.Now())
		var used int64
		_ = pool.QueryRow(r.Context(), `
			SELECT COALESCE(sum(quantity),0)::bigint FROM usage_records
			WHERE organization_id = $1::uuid AND metric = 'incoming_events' AND period_start >= $2
		`, org, start).Scan(&used)
		if !appCfg.IsCloud() {
			writeJSON(w, http.StatusOK, map[string]any{
				"edition": appCfg.Edition, "plan_code": "self-hosted",
				"quota_events_per_month": nil, "used_this_month": used,
				"remaining": nil, "provider": "self-hosted (unlimited)",
			})
			return
		}
		planID, code, quota, err := activePlan(r.Context(), pool, org)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "lookup failed"})
			return
		}
		var remaining *int64
		if quota != nil {
			left := *quota - used
			if left < 0 {
				left = 0
			}
			remaining = &left
		}
		_ = planID
		writeJSON(w, http.StatusOK, map[string]any{
			"edition":   appCfg.Edition,
			"plan_code": code, "quota_events_per_month": quota,
			"used_this_month": used, "remaining": remaining,
			"provider": "manual + stripe webhook",
		})
	}
}

// postSubscription switches the org to another plan (cloud edition). Provider
// checkout lives outside this call for now; this records intent and takes
// effect immediately.
func postSubscription(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !appCfg.IsCloud() {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "this self-hosted instance has no plan quotas — events are unlimited. Plan subscriptions apply to the cloud edition only",
			})
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			PlanCode string `json:"plan_code"`
		}
		if err := json.Unmarshal(body, &in); err != nil || in.PlanCode == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "plan_code required"})
			return
		}
		var planID string
		err = pool.QueryRow(r.Context(), `
			SELECT id::text FROM plans WHERE code = $1 AND active
		`, in.PlanCode).Scan(&planID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown plan"})
			return
		}
		start, end := metering.MonthBounds(time.Now())
		tx, err := pool.Begin(r.Context())
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "db failure"})
			return
		}
		defer tx.Rollback(r.Context())
		if _, err := tx.Exec(r.Context(), `
			UPDATE billing_subscriptions SET status = 'cancelled'
			WHERE organization_id = $1::uuid AND status = 'active'
		`, orgID(r)); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "cancel failed"})
			return
		}
		var subID string
		err = tx.QueryRow(r.Context(), `
			INSERT INTO billing_subscriptions
			  (organization_id, plan_id, status, current_period_start, current_period_end)
			VALUES ($1::uuid, $2::uuid, 'active', $3, $4)
			RETURNING id::text
		`, orgID(r), planID, start, end).Scan(&subID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "subscribe failed"})
			return
		}
		if err := tx.Commit(r.Context()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "commit failed"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": subID, "plan_code": in.PlanCode, "status": "active"})
	}
}

// stripeStatus maps Stripe subscription statuses onto our billing status
// domain. Unknown statuses are not failures: the event is acked without
// applying, so provider-side retries do not pile up.
func stripeStatus(s string) (string, bool) {
	switch s {
	case "trialing":
		return "trialing", true
	case "active":
		return "active", true
	case "past_due", "unpaid":
		return "past_due", true
	case "canceled":
		return "cancelled", true
	case "incomplete", "incomplete_expired":
		return "trialing", true
	default:
		return "", false
	}
}

// billingWebhook applies Stripe subscription events to the matching
// billing_subscriptions row (located by external ids). Authentication is the
// Stripe-Signature header, not a Bearer key, so this route carries no auth
// middleware; unknown subscriptions are acked without applying.
func billingWebhook(pool *pgxpool.Pool, secret string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if secret == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "webhook not configured"})
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		if err := billing.VerifySignature(raw, r.Header.Get("Stripe-Signature"), secret, time.Now(), 5*time.Minute); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad signature: " + err.Error()})
			return
		}
		typ, ch, err := billing.ParseSubscriptionEvent(raw)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
			return
		}
		_ = typ
		status, known := stripeStatus(ch.Status)
		if !known {
			writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
			return
		}
		var tag pgconn.CommandTag
		if ch.PeriodStart > 0 && ch.PeriodEnd > 0 {
			tag, err = pool.Exec(r.Context(), `
				UPDATE billing_subscriptions
				SET status = $3, current_period_start = to_timestamp($4), current_period_end = to_timestamp($5)
				WHERE external_customer_id = $1 AND external_subscription_id = $2
			`, ch.CustomerID, ch.SubscriptionID, status, ch.PeriodStart, ch.PeriodEnd)
		} else {
			tag, err = pool.Exec(r.Context(), `
				UPDATE billing_subscriptions SET status = $3
				WHERE external_customer_id = $1 AND external_subscription_id = $2
			`, ch.CustomerID, ch.SubscriptionID, status)
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "apply failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": tag.RowsAffected() > 0})
	}
}
