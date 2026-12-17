// Package billing integrates a Stripe-compatible billing provider
// (PRD Phase 7): customer/subscription lifecycle, metered usage reporting,
// and inbound webhook verification. The client speaks plain HTTPS against a
// configurable base URL, so tests run against a local stub without Stripe
// keys; production points at https://api.stripe.com with a secret key.
package billing

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Provider is the billing backend. The API layer uses it for provisioning;
// usage metering records remain the reconciliation source of truth.
type Provider interface {
	EnsureCustomer(ctx context.Context, email, orgID string) (customerID string, err error)
	CreateSubscription(ctx context.Context, customerID, priceID string) (subID, status string, err error)
	CancelSubscription(ctx context.Context, subID string) error
	ReportUsage(ctx context.Context, subscriptionItemID string, quantity int64) error
}

// Error is a provider failure. Retryable covers 429/5xx and transport
// errors; 4xx (bad key, unknown price) fail permanently.
type Error struct {
	Status    int
	Message   string
	Retryable bool
}

func (e *Error) Error() string {
	return fmt.Sprintf("billing: provider http %d: %s", e.Status, e.Message)
}

// Client is a minimal Stripe REST client (form-encoded, secret-key Basic
// auth). No external SDK: four endpoints cover the SaaS flow.
type Client struct {
	BaseURL string
	APIKey  string
	HTTP    *http.Client
}

func NewClient(apiKey string) *Client {
	return &Client{BaseURL: "https://api.stripe.com", APIKey: apiKey, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) base() string {
	if c.BaseURL != "" {
		return strings.TrimSuffix(c.BaseURL, "/")
	}
	return "https://api.stripe.com"
}

func (c *Client) http() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// call POSTs (or DELETEs) one form and decodes the JSON envelope.
// Stripe errors arrive as 4xx with {"error":{"message":...}}.
func (c *Client) call(ctx context.Context, method, path string, form url.Values) (map[string]any, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+path, body)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.APIKey, "")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.http().Do(req)
	if err != nil {
		return nil, &Error{Status: 0, Message: err.Error(), Retryable: true}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	if resp.StatusCode >= 400 {
		msg := ""
		if e, ok := out["error"].(map[string]any); ok {
			msg, _ = e["message"].(string)
		}
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return nil, &Error{Status: resp.StatusCode, Message: msg, Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500}
	}
	return out, nil
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// EnsureCustomer creates a customer tagged with our organization id.
func (c *Client) EnsureCustomer(ctx context.Context, email, orgID string) (string, error) {
	form := url.Values{"email": {email}, "metadata[org_id]": {orgID}}
	out, err := c.call(ctx, "POST", "/v1/customers", form)
	if err != nil {
		return "", err
	}
	id := str(out, "id")
	if id == "" {
		return "", &Error{Status: 200, Message: "customer response missing id"}
	}
	return id, nil
}

// CreateSubscription starts a subscription for one price (plan).
func (c *Client) CreateSubscription(ctx context.Context, customerID, priceID string) (string, string, error) {
	form := url.Values{"customer": {customerID}, "items[0][price]": {priceID}}
	out, err := c.call(ctx, "POST", "/v1/subscriptions", form)
	if err != nil {
		return "", "", err
	}
	id := str(out, "id")
	if id == "" {
		return "", "", &Error{Status: 200, Message: "subscription response missing id"}
	}
	return id, str(out, "status"), nil
}

// CancelSubscription cancels at period end (Stripe default on DELETE is
// immediate; cancel_at_period_end preserves paid time).
func (c *Client) CancelSubscription(ctx context.Context, subID string) error {
	form := url.Values{"cancel_at_period_end": {"true"}}
	_, err := c.call(ctx, "DELETE", "/v1/subscriptions/"+subID, form)
	return err
}

// ReportUsage appends metered quantity to a subscription item. Stripe sums
// reported quantities per billing period; our usage_records stay the audit
// source and this call is best-effort (callers log and continue on error).
func (c *Client) ReportUsage(ctx context.Context, subscriptionItemID string, quantity int64) error {
	form := url.Values{"quantity": {fmt.Sprintf("%d", quantity)}, "action": {"increment"}}
	_, err := c.call(ctx, "POST", "/v1/subscription_items/"+subscriptionItemID+"/usage_records", form)
	return err
}

// CreateCheckoutSession opens a hosted Checkout Session (subscription mode)
// for one price. The customer pays on stripe.com; completion arrives via the
// checkout.session.completed webhook, which is where our billing_subscriptions
// row is written. orgID/planCode ride along as session metadata so the webhook
// can attribute the payment without a pre-created row. Returns the session id
// (cs_…) and the hosted url.
func (c *Client) CreateCheckoutSession(ctx context.Context, customerID, priceID, orgID, planCode, successURL, cancelURL string) (sessionID, checkoutURL string, err error) {
	form := url.Values{
		"mode":                    {"subscription"},
		"customer":                {customerID},
		"line_items[0][price]":    {priceID},
		"line_items[0][quantity]": {"1"},
		"success_url":             {successURL},
		"cancel_url":              {cancelURL},
		"client_reference_id":     {orgID},
		"metadata[org_id]":        {orgID},
		"metadata[plan_code]":     {planCode},
		// Copy our ids onto the subscription too, so later
		// customer.subscription.* events stay attributable on their own.
		"subscription_data[metadata][org_id]":    {orgID},
		"subscription_data[metadata][plan_code]": {planCode},
	}
	out, err := c.call(ctx, "POST", "/v1/checkout/sessions", form)
	if err != nil {
		return "", "", err
	}
	id, u := str(out, "id"), str(out, "url")
	if id == "" || u == "" {
		return "", "", &Error{Status: 200, Message: "checkout session response missing id/url"}
	}
	return id, u, nil
}
