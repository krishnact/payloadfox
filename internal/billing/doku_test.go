package billing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type dokuSeen struct {
	method, path string
	headers      http.Header
	body         map[string]any
	rawBody      []byte
}

// dokuStub records one DOKU-like exchange and replies with code + body.
func dokuStub(t *testing.T, code int, resp string, seen *dokuSeen) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.method = r.Method
		seen.path = r.URL.Path
		seen.headers = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		seen.rawBody = raw
		seen.body = map[string]any{}
		_ = json.Unmarshal(raw, &seen.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, resp)
	}))
}

func testDokuClient(srv *httptest.Server) *DokuClient {
	fixed := time.Date(2026, 12, 19, 3, 4, 5, 0, time.UTC)
	return &DokuClient{
		BaseURL:   srv.URL,
		ClientID:  "BRN-0000-1",
		SecretKey: "SK-test",
		HTTP:      srv.Client(),
		Now:       func() time.Time { return fixed },
	}
}

const dokuSuccessResp = `{
  "message": ["SUCCESS"],
  "response": {
    "order": {"amount": "315000", "invoice_number": "pfabc123", "currency": "IDR", "session_id": "sess-123"},
    "payment": {
      "payment_due_date": 60,
      "token_id": "tok-456",
      "url": "https://sandbox.doku.com/checkout-link-v2/tok-456",
      "expired_date": "20261219040405"
    }
  }
}`

func TestDokuCreatePayment(t *testing.T) {
	var seen dokuSeen
	srv := dokuStub(t, 200, dokuSuccessResp, &seen)
	defer srv.Close()
	id, u, err := testDokuClient(srv).CreatePayment(context.Background(), DokuPaymentParams{
		InvoiceID:       "pfabc123",
		AmountIDR:       315000,
		Description:     "PayloadFox Starter plan (monthly)",
		Email:           "a@x.com",
		Name:            "Ada",
		ReturnURL:       "https://api.example.test/v1/billing/doku/webhook",
		NotificationURL: "https://api.example.test/v1/billing/doku/webhook",
		LineItems: []DokuLineItem{{
			ID: "payloadfox-starter-monthly", Name: "PayloadFox Starter Plan (1 month)",
			Quantity: 1, Price: 315000, SKU: "pf-starter-monthly", Category: "digital-content",
		}},
	})
	if err != nil || id != "sess-123" || !strings.HasPrefix(u, "https://sandbox.doku.com/checkout-link-v2/") {
		t.Fatalf("got %q %q %v", id, u, err)
	}
	if seen.method != http.MethodPost || seen.path != "/checkout/v1/payment" {
		t.Errorf("bad method/path %s %q", seen.method, seen.path)
	}
	if seen.headers.Get("Client-Id") != "BRN-0000-1" {
		t.Errorf("bad Client-Id %q", seen.headers.Get("Client-Id"))
	}
	if seen.headers.Get("Request-Id") == "" || seen.headers.Get("Request-Timestamp") != "2026-12-19T03:04:05Z" {
		t.Errorf("bad request headers: %v", seen.headers)
	}
	// The Signature header must match the documented component recipe.
	want := dokuSign("SK-test", "BRN-0000-1", seen.headers.Get("Request-Id"), seen.headers.Get("Request-Timestamp"), "/checkout/v1/payment", seen.rawBody)
	if seen.headers.Get("Signature") != want {
		t.Errorf("signature mismatch: got %q want %q", seen.headers.Get("Signature"), want)
	}
	order, _ := seen.body["order"].(map[string]any)
	if v, _ := order["amount"].(float64); int64(v) != 315000 {
		t.Errorf("bad amount %+v", seen.body["order"])
	}
	if str(order, "invoice_number") != "pfabc123" {
		t.Errorf("bad invoice_number %v", order)
	}
	if str(order, "callback_url") != "https://api.example.test/v1/billing/doku/webhook" {
		t.Errorf("bad callback_url %v", order)
	}
	if order["auto_redirect"] != true {
		t.Errorf("auto_redirect must be true, got %v", order["auto_redirect"])
	}
	// line_items carry the item detail to DOKU Checkout (name, qty, price, sku).
	li, _ := order["line_items"].([]any)
	if len(li) != 1 {
		t.Fatalf("line_items = %v, want 1 item", order["line_items"])
	}
	item, _ := li[0].(map[string]any)
	if str(item, "id") != "payloadfox-starter-monthly" || str(item, "name") != "PayloadFox Starter Plan (1 month)" ||
		str(item, "sku") != "pf-starter-monthly" || str(item, "category") != "digital-content" {
		t.Errorf("bad line item %v", item)
	}
	if q, _ := item["quantity"].(float64); int(q) != 1 {
		t.Errorf("line item quantity = %v, want 1", item["quantity"])
	}
	if p, _ := item["price"].(float64); int64(p) != 315000 {
		t.Errorf("line item price = %v, want 315000", item["price"])
	}
	pay, _ := seen.body["payment"].(map[string]any)
	if v, _ := pay["payment_due_date"].(float64); int(v) != 60 {
		t.Errorf("bad payment_due_date %v", pay)
	}
	cust, _ := seen.body["customer"].(map[string]any)
	if str(cust, "email") != "a@x.com" || str(cust, "name") != "Ada" {
		t.Errorf("bad customer %v", cust)
	}
	add, _ := seen.body["additional_info"].(map[string]any)
	if str(add, "override_notification_url") != "https://api.example.test/v1/billing/doku/webhook" {
		t.Errorf("bad additional_info %v", add)
	}
}

func TestDokuCreatePaymentErrors(t *testing.T) {
	var seen dokuSeen
	srv := dokuStub(t, 400, `{"error_messages":["order.amount must greater than 0","order.invoice_number must be filled"]}`, &seen)
	defer srv.Close()
	_, _, err := testDokuClient(srv).CreatePayment(context.Background(), DokuPaymentParams{InvoiceID: "i"})
	be, ok := err.(*Error)
	if !ok || be.Retryable || !strings.Contains(be.Message, "order.amount") {
		t.Fatalf("400 must be permanent with detail, got %v", err)
	}
	srv2 := dokuStub(t, 502, `gateway boom`, &seen)
	defer srv2.Close()
	if _, _, err := testDokuClient(srv2).CreatePayment(context.Background(), DokuPaymentParams{InvoiceID: "i"}); err == nil {
		t.Fatal("502 must error")
	} else if be, ok := err.(*Error); !ok || !be.Retryable {
		t.Fatalf("502 must be retryable, got %v", err)
	}
	// 200 without a payment page url is a hard error, not a broken redirect.
	srv3 := dokuStub(t, 200, `{"message":["SUCCESS"],"response":{"order":{"session_id":"x"}}}`, &seen)
	defer srv3.Close()
	if _, _, err := testDokuClient(srv3).CreatePayment(context.Background(), DokuPaymentParams{InvoiceID: "i"}); err == nil {
		t.Fatal("missing url must error")
	}
}

func dokuNotifyHeaders(secret, clientID, requestID, ts, path string, raw []byte) http.Header {
	h := http.Header{}
	h.Set("Client-Id", clientID)
	h.Set("Request-Id", requestID)
	h.Set("Request-Timestamp", ts)
	h.Set("Signature", dokuSign(secret, clientID, requestID, ts, path, raw))
	return h
}

func TestVerifyDokuSignature(t *testing.T) {
	raw := []byte(`{"order":{"invoice_number":"pf1","amount":315000},"transaction":{"status":"SUCCESS"}}`)
	path := "/v1/billing/doku/webhook"
	now := time.Date(2026, 12, 19, 3, 4, 5, 0, time.UTC)
	ts := "2026-12-19T03:04:05Z"
	good := dokuNotifyHeaders("SK-test", "BRN-1", "req-1", ts, path, raw)
	if err := VerifyDokuSignature(raw, path, good, "SK-test", now, 5*time.Minute); err != nil {
		t.Fatalf("valid: %v", err)
	}
	bad := dokuNotifyHeaders("SK-other", "BRN-1", "req-1", ts, path, raw)
	if err := VerifyDokuSignature(raw, path, bad, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("wrong secret must fail")
	}
	if err := VerifyDokuSignature([]byte(`{"order":{"invoice_number":"pf1"},"transaction":{"status":"FAILED"}}`), path, good, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("tampered body must fail")
	}
	if err := VerifyDokuSignature(raw, "/other/path", good, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("different path must fail")
	}
	oldTS := "2026-12-19T01:00:00Z" // ~2h behind
	old := dokuNotifyHeaders("SK-test", "BRN-1", "req-1", oldTS, path, raw)
	if err := VerifyDokuSignature(raw, path, old, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("expired timestamp must fail")
	}
	badTS := dokuNotifyHeaders("SK-test", "BRN-1", "req-1", "not-a-time", path, raw)
	if err := VerifyDokuSignature(raw, path, badTS, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("non-ISO timestamp must fail")
	}
	noSig := dokuNotifyHeaders("SK-test", "BRN-1", "req-1", ts, path, raw)
	noSig.Del("Signature")
	if err := VerifyDokuSignature(raw, path, noSig, "SK-test", now, 5*time.Minute); err == nil {
		t.Error("missing signature must fail")
	}
	if err := VerifyDokuSignature(raw, path, good, "", now, 5*time.Minute); err == nil {
		t.Error("missing secret must fail")
	}
}

func TestParseDokuNotification(t *testing.T) {
	p, err := ParseDokuNotification([]byte(`{"service":{"id":"QRIS"},"order":{"invoice_number":"pf1","amount":315000},"transaction":{"status":"SUCCESS","date":"2026-12-19T03:04:05Z"}}`))
	if err != nil || p.InvoiceID != "pf1" || p.Status != "success" {
		t.Fatalf("checkout notification: %+v %v", p, err)
	}
	p2, err := ParseDokuNotification([]byte(`{"order":{"invoice_number":"pf2"},"transaction":{"status":"FAILED"}}`))
	if err != nil || p2.InvoiceID != "pf2" || p2.Status != "failed" {
		t.Fatalf("failed transaction: %+v %v", p2, err)
	}
	// Older flat fallbacks still parse.
	p3, err := ParseDokuNotification([]byte(`{"merchant_bill_id":"pf3","status":"SUCCESS"}`))
	if err != nil || p3.InvoiceID != "pf3" || p3.Status != "success" {
		t.Fatalf("flat fallback: %+v %v", p3, err)
	}
	if _, err := ParseDokuNotification([]byte(`{"transaction":{"status":"SUCCESS"}}`)); err == nil {
		t.Error("missing invoice id must error")
	}
	if _, err := ParseDokuNotification([]byte(`{bad`)); err == nil {
		t.Error("invalid JSON must error")
	}
}
