package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// stub records one Stripe-like exchange: auth header, path, and form.
func stub(t *testing.T, code int, resp string, seen *struct {
	auth, path string
	form       url.Values
}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.auth = r.Header.Get("Authorization")
		seen.path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		seen.form, _ = url.ParseQuery(string(raw))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, resp)
	}))
}

func testClient(srv *httptest.Server) *Client {
	return &Client{BaseURL: srv.URL, APIKey: "sk_test_123", HTTP: srv.Client()}
}

func TestEnsureCustomer(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"cus_1","object":"customer"}`, &seen)
	defer srv.Close()
	id, err := testClient(srv).EnsureCustomer(context.Background(), "a@x.com", "org_1")
	if err != nil || id != "cus_1" {
		t.Fatalf("got %q %v", id, err)
	}
	if !strings.HasPrefix(seen.auth, "Basic ") {
		t.Errorf("missing basic auth: %q", seen.auth)
	}
	if seen.path != "/v1/customers" {
		t.Errorf("bad path %q", seen.path)
	}
	if seen.form.Get("email") != "a@x.com" || seen.form.Get("metadata[org_id]") != "org_1" {
		t.Errorf("bad form %v", seen.form)
	}
}

func TestCreateSubscription(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"sub_1","status":"trialing"}`, &seen)
	defer srv.Close()
	id, status, err := testClient(srv).CreateSubscription(context.Background(), "cus_1", "price_9")
	if err != nil || id != "sub_1" || status != "trialing" {
		t.Fatalf("got %q %q %v", id, status, err)
	}
	if seen.path != "/v1/subscriptions" || seen.form.Get("items[0][price]") != "price_9" {
		t.Errorf("bad path/form %q %v", seen.path, seen.form)
	}
}

func TestCancelSubscription(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"sub_1","cancel_at_period_end":true}`, &seen)
	defer srv.Close()
	if err := testClient(srv).CancelSubscription(context.Background(), "sub_1"); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if seen.path != "/v1/subscriptions/sub_1" || seen.form.Get("cancel_at_period_end") != "true" {
		t.Errorf("bad path/form %q %v", seen.path, seen.form)
	}
}

func TestReportUsage(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"mbur_1","quantity":42}`, &seen)
	defer srv.Close()
	if err := testClient(srv).ReportUsage(context.Background(), "si_1", 42); err != nil {
		t.Fatalf("usage: %v", err)
	}
	if seen.path != "/v1/subscription_items/si_1/usage_records" || seen.form.Get("quantity") != "42" {
		t.Errorf("bad path/form %q %v", seen.path, seen.form)
	}
}

func TestCreateCheckoutSession(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"cs_1","url":"https://checkout.stripe.com/c/pay/cs_1"}`, &seen)
	defer srv.Close()
	id, u, err := testClient(srv).CreateCheckoutSession(context.Background(),
		"cus_1", "price_9", "org-uuid", "starter",
		"https://app.example.test/billing?checkout=success",
		"https://app.example.test/billing?checkout=cancelled")
	if err != nil || id != "cs_1" || u != "https://checkout.stripe.com/c/pay/cs_1" {
		t.Fatalf("got %q %q %v", id, u, err)
	}
	if seen.path != "/v1/checkout/sessions" {
		t.Errorf("bad path %q", seen.path)
	}
	if seen.form.Get("mode") != "subscription" || seen.form.Get("customer") != "cus_1" ||
		seen.form.Get("line_items[0][price]") != "price_9" || seen.form.Get("line_items[0][quantity]") != "1" ||
		seen.form.Get("metadata[org_id]") != "org-uuid" || seen.form.Get("metadata[plan_code]") != "starter" ||
		seen.form.Get("subscription_data[metadata][org_id]") != "org-uuid" ||
		seen.form.Get("success_url") != "https://app.example.test/billing?checkout=success" ||
		seen.form.Get("cancel_url") != "https://app.example.test/billing?checkout=cancelled" {
		t.Errorf("bad form %v", seen.form)
	}
}

func TestCreateCheckoutSessionMissingURL(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 200, `{"id":"cs_1"}`, &seen)
	defer srv.Close()
	if _, _, err := testClient(srv).CreateCheckoutSession(context.Background(), "cus_1", "price_9", "o", "p", "s", "c"); err == nil {
		t.Fatal("session without url must error")
	}
}

func TestStripeErrorClassification(t *testing.T) {
	var seen struct {
		auth, path string
		form       url.Values
	}
	srv := stub(t, 402, `{"error":{"message":"card declined"}}`, &seen)
	defer srv.Close()
	_, err := testClient(srv).EnsureCustomer(context.Background(), "a@x.com", "o")
	be, ok := err.(*Error)
	if !ok || be.Retryable || !strings.Contains(be.Message, "card declined") {
		t.Fatalf("402 must be permanent with message, got %v", err)
	}
	srv2 := stub(t, 500, `oops`, &seen)
	defer srv2.Close()
	_, err = testClient(srv2).EnsureCustomer(context.Background(), "a@x.com", "o")
	if be, ok := err.(*Error); !ok || !be.Retryable {
		t.Fatalf("500 must be retryable, got %v", err)
	}
}

func signPayload(secret string, ts int64, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", ts, raw)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	raw := []byte(`{"id":"evt_1"}`)
	now := time.Unix(1794412800, 0)
	good := fmt.Sprintf("t=%d,v1=%s", now.Unix(), signPayload("whsec_x", now.Unix(), raw))
	if err := VerifySignature(raw, good, "whsec_x", now, 5*time.Minute); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := VerifySignature(raw, good, "whsec_y", now, 5*time.Minute); err == nil {
		t.Error("wrong secret must fail")
	}
	if err := VerifySignature([]byte(`{"id":"evt_2"}`), good, "whsec_x", now, 5*time.Minute); err == nil {
		t.Error("tampered body must fail")
	}
	old := fmt.Sprintf("t=%d,v1=%s", now.Add(-time.Hour).Unix(), signPayload("whsec_x", now.Add(-time.Hour).Unix(), raw))
	if err := VerifySignature(raw, old, "whsec_x", now, 5*time.Minute); err == nil {
		t.Error("expired stamp must fail")
	}
	if err := VerifySignature(raw, "t=123", "whsec_x", now, 5*time.Minute); err == nil {
		t.Error("missing v1 must fail")
	}
	if err := VerifySignature(raw, "", "whsec_x", now, 5*time.Minute); err == nil {
		t.Error("missing header must fail")
	}
}

func TestParseSubscriptionEvent(t *testing.T) {
	raw := []byte(`{"type":"customer.subscription.updated","data":{"object":{` +
		`"id":"sub_1","customer":"cus_1","status":"past_due",` +
		`"items":{"data":[{"current_period_start":1794412800,"current_period_end":1797004800}]}}}}`)
	typ, ch, err := ParseSubscriptionEvent(raw)
	if err != nil || typ != "customer.subscription.updated" {
		t.Fatalf("parse: %v", err)
	}
	if ch.SubscriptionID != "sub_1" || ch.CustomerID != "cus_1" || ch.Status != "past_due" {
		t.Errorf("bad change %+v", ch)
	}
	if ch.PeriodStart != 1794412800 || ch.PeriodEnd != 1797004800 {
		t.Errorf("bad period %+v", ch)
	}
	if _, _, err := ParseSubscriptionEvent([]byte(`{"type":"invoice.paid","data":{"object":{}}}`)); err == nil {
		t.Error("unhandled type must error")
	}
	if _, _, err := ParseSubscriptionEvent([]byte(`{bad`)); err == nil {
		t.Error("invalid JSON must error")
	}
}

func TestParseCheckoutEvent(t *testing.T) {
	// Pre-basil layout: top-level subscription string.
	raw := []byte(`{"type":"checkout.session.completed","data":{"object":{` +
		`"id":"cs_1","customer":"cus_1","subscription":"sub_1","payment_status":"paid",` +
		`"metadata":{"org_id":"org-uuid","plan_code":"starter"}}}}`)
	typ, ch, err := ParseSubscriptionEvent(raw)
	if err != nil || typ != "checkout.session.completed" {
		t.Fatalf("parse: %v", err)
	}
	if ch.SubscriptionID != "sub_1" || ch.CustomerID != "cus_1" || ch.Status != "active" {
		t.Errorf("bad change %+v", ch)
	}
	if ch.OrgID != "org-uuid" || ch.PlanCode != "starter" {
		t.Errorf("metadata not extracted: %+v", ch)
	}
	// Basil layout: subscription_details.
	raw2 := []byte(`{"type":"checkout.session.completed","data":{"object":{` +
		`"id":"cs_2","customer":"cus_1","payment_status":"unpaid",` +
		`"subscription_details":{"subscription":"sub_2"}}}}`)
	_, ch2, err := ParseSubscriptionEvent(raw2)
	if err != nil || ch2.SubscriptionID != "sub_2" || ch2.Status != "trialing" {
		t.Fatalf("basil layout: %+v %v", ch2, err)
	}
	// Basil layout: expanded subscriptions list (object form).
	raw3 := []byte(`{"type":"checkout.session.completed","data":{"object":{` +
		`"id":"cs_3","payment_status":"paid","subscriptions":[{"id":"sub_3"}]}}}`)
	_, ch3, err := ParseSubscriptionEvent(raw3)
	if err != nil || ch3.SubscriptionID != "sub_3" {
		t.Fatalf("subscriptions list: %+v %v", ch3, err)
	}
	// No subscription anywhere → error (nothing to record).
	raw4 := []byte(`{"type":"checkout.session.completed","data":{"object":{"id":"cs_4","payment_status":"paid"}}}`)
	if _, _, err := ParseSubscriptionEvent(raw4); err == nil {
		t.Error("session without subscription must error")
	}
}
