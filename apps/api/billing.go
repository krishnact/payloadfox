// Billing subscription management and quota enforcement (PRD §12).
// Plans and quotas apply to the cloud edition (the managed payloadfox.com
// service) only: in the self-hosted OSS edition (the default) ingestion is
// unlimited and these endpoints degrade to a usage view. A nil quota always
// means unlimited.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/billing"
	"github.com/stacklab-cs/payloadfox/internal/metering"
	"github.com/stacklab-cs/payloadfox/internal/tenant"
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
			       quota_retention_days, price_cents,
			       COALESCE(stripe_price_id, ''), price_idr
			FROM plans WHERE active ORDER BY price_cents
		`)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var code, name, stripePrice string
			var qEvents *int64
			var qDests, qRet, price *int
			var priceIDR *int64
			if err := rows.Scan(&code, &name, &qEvents, &qDests, &qRet, &price, &stripePrice, &priceIDR); err != nil {
				continue
			}
			paid := price != nil && *price > 0
			out = append(out, map[string]any{
				"code": code, "name": name, "quota_events_per_month": qEvents,
				"quota_destinations": qDests, "quota_retention_days": qRet,
				"price_cents": price, "price_idr": priceIDR,
				// Per-provider purchasability: the dashboard only renders a
				// Subscribe button when the plan has a price on that rail.
				"stripe_available": paid && stripePrice != "",
				"doku_available":   priceIDR != nil && *priceIDR > 0,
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
			"provider": "stripe checkout + doku + manual switch",
			// Config flags only (never secrets): the dashboard renders a
			// provider button only when the rail is actually configured.
			"stripe_enabled": appCfg.StripeCheckoutEnabled(),
			"doku_enabled":   appCfg.DokuCheckoutEnabled(),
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
		status, known := stripeStatus(ch.Status)
		if !known {
			writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
			return
		}
		if typ == "checkout.session.completed" {
			// First payment for a new subscription: claim the pending row
			// created when the checkout started, or insert one from the
			// session metadata if that write was lost. Idempotent replays
			// of the same session report applied=true without side effects.
			applyCheckoutSession(w, r.Context(), pool, ch, status)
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

// dashboardBase is the primary dashboard origin used as the default checkout
// return destination. It is drawn from the CORS allowlist, so success_url /
// cancel_url never point at an unvetted host.
func dashboardBase() string {
	if len(appCfg.AllowedOrigins) == 0 {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(appCfg.AllowedOrigins[0]), "/")
}

// safeReturnURL keeps checkout redirects on approved origins: a caller-supplied
// URL is accepted only if its scheme://host equals an AllowedOrigins entry;
// anything else (or empty) falls back to the dashboard billing page.
func safeReturnURL(raw, fallback string) string {
	if raw != "" {
		if u, err := url.Parse(raw); err == nil {
			base := u.Scheme + "://" + u.Host
			for _, o := range appCfg.AllowedOrigins {
				ou, err := url.Parse(strings.TrimSpace(o))
				if err == nil && ou.Scheme != "" && ou.Scheme+"://"+ou.Host == base {
					return raw
				}
			}
		}
	}
	return fallback
}

// publicBase reconstructs the externally visible base URL of this API from
// proxy headers so provider return URLs are absolute and correct behind a
// load balancer.
func publicBase(r *http.Request) string {
	scheme := "http"
	if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
		scheme = p
	} else if r.TLS != nil {
		scheme = "https"
	}
	host := r.Host
	if h := r.Header.Get("X-Forwarded-Host"); h != "" {
		host = h
	}
	return scheme + "://" + host
}

// payerIdentity is the requesting user's email + display name, used to seed
// a Stripe/Doku customer. Empty strings are acceptable (both providers allow
// them; API-key-authenticated calls have no user).
func payerIdentity(ctx context.Context, pool *pgxpool.Pool, userID string) (email, name string) {
	if userID == "" {
		return "", ""
	}
	_ = pool.QueryRow(ctx, `SELECT email, name FROM users WHERE id = $1::uuid`, userID).Scan(&email, &name)
	return email, name
}

// newStripeClient builds a Stripe client, or writes the failure response and
// returns ok=false when the edition/config does not enable Stripe checkout.
func newStripeClient(w http.ResponseWriter) (*billing.Client, bool) {
	if !appCfg.StripeCheckoutEnabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "stripe checkout not configured"})
		return nil, false
	}
	return billing.NewClient(appCfg.StripeSecretKey), true
}

// ensureStripeCustomer returns the org's existing Stripe customer id, creating
// and remembering one when the org has never paid through Stripe. The customer
// id is persisted on a placeholder subscription row so retries reuse it.
func ensureStripeCustomer(ctx context.Context, pool *pgxpool.Pool, c *billing.Client, orgID, email string) (string, error) {
	var existing string
	err := pool.QueryRow(ctx, `
		SELECT external_customer_id FROM billing_subscriptions
		WHERE organization_id = $1::uuid AND external_customer_id IS NOT NULL
		ORDER BY created_at DESC LIMIT 1
	`, orgID).Scan(&existing)
	if err == nil && existing != "" {
		return existing, nil
	}
	return c.EnsureCustomer(ctx, email, orgID)
}

// stripeCheckout opens a Stripe-hosted subscription Checkout Session for a
// plan (cloud edition, authenticated). It ensures a Stripe customer for the
// org, then returns the stripe.com URL to redirect the payer to. No
// subscription row is written here — completion arrives (signed) on the
// existing /v1/billing/webhook as checkout.session.completed.
func stripeCheckout(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := newStripeClient(w)
		if !ok {
			return
		}
		var in struct {
			PlanCode   string `json:"plan_code"`
			SuccessURL string `json:"success_url"`
			CancelURL  string `json:"cancel_url"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err := json.Unmarshal(body, &in); err != nil || in.PlanCode == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "plan_code required"})
			return
		}
		var planID, priceID string
		err := pool.QueryRow(r.Context(), `
			SELECT id::text, COALESCE(stripe_price_id, '') FROM plans WHERE code = $1 AND active
		`, in.PlanCode).Scan(&planID, &priceID)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown plan"})
			return
		}
		if priceID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "price not configured for this plan"})
			return
		}
		org := orgID(r)
		email, _ := payerIdentity(r.Context(), pool, tenant.UserID(r.Context()))
		cust, err := ensureStripeCustomer(r.Context(), pool, c, org, email)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "customer provisioning failed"})
			return
		}
		base := dashboardBase()
		success := safeReturnURL(in.SuccessURL, base+"/billing?checkout=success")
		cancel := safeReturnURL(in.CancelURL, base+"/billing?checkout=cancelled")
		sessionID, u, err := c.CreateCheckoutSession(r.Context(), cust, priceID, org, in.PlanCode, success, cancel)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "checkout session creation failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"url": u, "checkout_session_id": sessionID, "provider": "stripe",
		})
	}
}

// applyCheckoutSession materializes a billing_subscriptions row from a signed
// checkout.session.completed event, using the org/plan ids we embedded as
// checkout metadata. It is idempotent: an existing subscription id is updated
// rather than duplicated. Period bounds are provisional (this month) and are
// corrected by the subsequent customer.subscription.* events.
func applyCheckoutSession(w http.ResponseWriter, ctx context.Context, pool *pgxpool.Pool, ch billing.SubscriptionChange, status string) {
	if ch.SubscriptionID == "" || ch.OrgID == "" || ch.PlanCode == "" {
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
		return
	}
	var planID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM plans WHERE code = $1 AND active`, ch.PlanCode).Scan(&planID); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
		return
	}
	start, end := metering.MonthBounds(time.Now())
	tag, err := pool.Exec(ctx, `
		UPDATE billing_subscriptions
		SET status = $2, external_customer_id = $3, current_period_start = $4, current_period_end = $5
		WHERE external_subscription_id = $1
	`, ch.SubscriptionID, status, ch.CustomerID, start, end)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "apply failed"})
		return
	}
	if tag.RowsAffected() > 0 {
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": true})
		return
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO billing_subscriptions
		  (organization_id, plan_id, status, provider, external_customer_id, external_subscription_id, current_period_start, current_period_end)
		VALUES ($1::uuid, $2::uuid, $3, 'stripe', $4, $5, $6, $7)
	`, ch.OrgID, planID, status, ch.CustomerID, ch.SubscriptionID, start, end)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "apply failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": true})
}

// newDokuClient builds a Doku client, or writes the failure response and
// returns ok=false when the edition/config does not enable Doku checkout.
func newDokuClient(w http.ResponseWriter) (*billing.DokuClient, bool) {
	if !appCfg.DokuCheckoutEnabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "doku checkout not configured"})
		return nil, false
	}
	return billing.NewDokuClient(appCfg.DokuMerchantCode, appCfg.DokuSecretKey), true
}

// newInvoiceID returns a DOKU-safe invoice reference: "pf" + 26 hex chars
// (28 total — alphanumeric and under DOKU's 30-char credit-card limit) from a
// crypto-random source.
func newInvoiceID() (string, error) {
	var b [13]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "pf" + hex.EncodeToString(b[:]), nil
}

// dokuCheckout creates a Doku Hosted-Payment intent for a plan (cloud
// edition, authenticated) priced in IDR, then returns the Doku payment page
// URL. A subscription row is written NOW in 'trialing' status keyed by the
// invoice id; because quota enforcement only counts 'active' plans, the plan
// does not take effect until the signed POST webhook flips it to 'active'.
func dokuCheckout(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, ok := newDokuClient(w)
		if !ok {
			return
		}
		var in struct {
			PlanCode string `json:"plan_code"`
		}
		body, _ := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err := json.Unmarshal(body, &in); err != nil || in.PlanCode == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "plan_code required"})
			return
		}
		var planID string
		var priceIDR *int64
		var planName string
		err := pool.QueryRow(r.Context(), `
			SELECT id::text, price_idr, name FROM plans WHERE code = $1 AND active
		`, in.PlanCode).Scan(&planID, &priceIDR, &planName)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown plan"})
			return
		}
		if priceIDR == nil || *priceIDR <= 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "price not configured for this plan"})
			return
		}
		invoice, err := newInvoiceID()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "invoice id failed"})
			return
		}
		org := orgID(r)
		email, name := payerIdentity(r.Context(), pool, tenant.UserID(r.Context()))
		returnURL := publicBase(r) + "/v1/billing/doku/webhook"
		paymentID, payURL, err := c.CreatePayment(r.Context(), billing.DokuPaymentParams{
			InvoiceID:       invoice,
			AmountIDR:       *priceIDR,
			Description:     fmt.Sprintf("PayloadFox %s plan (monthly)", planName),
			Email:           email,
			Name:            name,
			ReturnURL:       returnURL,
			NotificationURL: returnURL,
			LineItems: []billing.DokuLineItem{{
				ID:       "payloadfox-" + in.PlanCode + "-monthly",
				Name:     fmt.Sprintf("PayloadFox %s Plan (1 month)", planName),
				Quantity: 1,
				Price:    *priceIDR,
				SKU:      "pf-" + in.PlanCode + "-monthly",
				Category: "digital-content",
			}},
		})
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "doku payment intent failed"})
			return
		}
		// Provisional row: 'trialing' so no quota is granted until the paid
		// webhook arrives. external_subscription_id holds Doku's payment id.
		start, end := metering.MonthBounds(time.Now())
		_, err = pool.Exec(r.Context(), `
			INSERT INTO billing_subscriptions
			  (organization_id, plan_id, status, provider, external_invoice_id, external_subscription_id, current_period_start, current_period_end)
			VALUES ($1::uuid, $2::uuid, 'trialing', 'doku', $3, $4, $5, $6)
		`, org, planID, invoice, paymentID, start, end)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "subscription staging failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"url": payURL, "invoice_id": invoice, "provider": "doku"})
	}
}

// dokuWebhook handles Doku traffic on /v1/billing/doku/webhook.
//
//   - POST is the authoritative server-to-server payment notification. It is
//     unauthenticated by URL (no Bearer key, like the Stripe route), so the
//     HMAC-SHA256 signature header is the only trust anchor and MUST verify.
//     On a verified "success" we flip the matching trialing row to active.
//   - GET is the browser returnUrl landing. A redirect is trivially forgeable,
//     so GET never changes state; it renders a friendly confirmation page and
//     waits for the signed POST to activate the subscription.
func dokuWebhook(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if appCfg.DokuSecretKey == "" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "webhook not configured"})
			return
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `<!doctype html><meta charset="utf-8"><title>PayloadFox payment</title>`+
				`<p>Payment received &mdash; your plan activates as soon as Doku confirms it. You can close this window.</p>`)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		if err := billing.VerifyDokuSignature(raw, r.URL.Path, r.Header, appCfg.DokuSecretKey, time.Now(), 5*time.Minute); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad signature: " + err.Error()})
			return
		}
		p, err := billing.ParseDokuNotification(raw)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
			return
		}
		if p.Status != "success" {
			// pending/failed/expired are acked without activating.
			writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": false})
			return
		}
		start, end := metering.MonthBounds(time.Now())
		tag, err := pool.Exec(r.Context(), `
			UPDATE billing_subscriptions
			SET status = 'active', current_period_start = $2, current_period_end = $3
			WHERE external_invoice_id = $1 AND provider = 'doku'
		`, p.InvoiceID, start, end)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "apply failed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"received": true, "applied": tag.RowsAffected() > 0})
	}
}
