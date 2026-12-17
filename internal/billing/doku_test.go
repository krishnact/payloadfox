package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// basicAuth decodes a Basic header (the encoding produced by
// http.Request.SetBasicAuth for ASCII credentials).
func basicAuth(header string) (user, pass string, ok bool) {
	const prefix = "Basic "
	if !strings.HasPrefix(header, prefix) {
		return "", "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil {
		return "", "", false
	}
	user, pass, found := strings.Cut(string(raw), ":")
	return user, pass, found
}

// dokuStub records one Doku-like exchange: auth header, method, path and the
// decoded JSON body (Doku speaks JSON, unlike Stripe's form encoding).
func dokuStub(t *testing.T, code int, resp string, seen *struct {
	auth, method, path string
	body               map[string]any
}) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.auth = r.Header.Get("Authorization")
		seen.method = r.Method
		seen.path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		seen.body = map[string]any{}
		_ = json.Unmarshal(raw, &seen.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = io.WriteString(w, resp)
	}))
}

func testDokuClient(srv *httptest.Server) *DokuClient {
	return &DokuClient{BaseURL: srv.URL, MerchantCode: "MK", SecretKey: "sk_doku", HTTP: srv.Client()}
}

func TestDokuCreatePayment(t *testing.T) {
	var seen struct {
		auth, method, path string
		body               map[string]any
	}
	srv := dokuStub(t, 200, `{"id":"2022PAY1","url":"https://pay.doku.com/pgb/payment/2022PAY1","status":"pending"}`, &seen)
	defer srv.Close()
	id, u, err := testDokuClient(srv).CreatePayment(context.Background(), DokuPaymentParams{
		InvoiceID:   "pfabc123",
		AmountIDR:   315000,
		Description: "PayloadFox Starter plan (monthly)",
		Email:       "a@x.com",
		Name:        "Ada",
		ReturnURL:   "https://api.example.test/v1/billing/doku/webhook",
	})
	if err != nil || id != "2022PAY1" || !strings.HasPrefix(u, "https://pay.doku.com/") {
		t.Fatalf("got %q %q %v", id, u, err)
	}
	if seen.method != http.MethodPut || seen.path != "/payment/v1/payment-api/pfabc123" {
		t.Errorf("bad method/path %s %q", seen.method, seen.path)
	}
	if !strings.HasPrefix(seen.auth, "Basic ") {
		t.Errorf("missing basic auth: %q", seen.auth)
	}
	user, pass, ok := basicAuth(seen.auth)
	if !ok || user != "MK" || pass != "sk_doku" {
		t.Errorf("basic auth must be merchant_code:secret, got %q:%q (%v)", user, pass, ok)
	}
	amt, _ := seen.body["amount"].(map[string]any)
	if v, _ := amt["value"].(float64); int64(v) != 315000 {
		t.Errorf("bad amount %+v", seen.body["amount"])
	}
	if c, _ := amt["currency"].(string); c != "IDR" {
		t.Errorf("bad currency %q", c)
	}
	if str(seen.body, "returnUrl") != "https://api.example.test/v1/billing/doku/webhook" {
		t.Errorf("bad returnUrl %v", seen.body)
	}
	bill, _ := seen.body["billing"].(map[string]any)
	if str(bill, "email") != "a@x.com" {
		t.Errorf("bad billing email %v", seen.body["billing"])
	}
}

func TestDokuCreatePaymentErrors(t *testing.T) {
	var seen struct {
		auth, method, path string
		body               map[string]any
	}
	srv := dokuStub(t, 400, `{"errors":[{"code":"4111","detail":"invalid amount"}]}`, &seen)
	defer srv.Close()
	_, _, err := testDokuClient(srv).CreatePayment(context.Background(), DokuPaymentParams{InvoiceID: "i"})
	be, ok := err.(*Error)
	if !ok || be.Retryable || !strings.Contains(be.Message, "invalid amount") {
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
	srv3 := dokuStub(t, 200, `{"id":"x","status":"pending"}`, &seen)
	defer srv3.Close()
	if _, _, err := testDokuClient(srv3).CreatePayment(context.Background(), DokuPaymentParams{InvoiceID: "i"}); err == nil {
		t.Fatal("missing url must error")
	}
}

// dokuSign builds the documented v50-style signature:
// hex(HMAC-SHA256(secret, "<path>;<timestamp>;<body>")).
func dokuSign(secret, path, timestamp string, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s;%s;%s", path, timestamp, raw)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifyDokuSignature(t *testing.T) {
	raw := []byte(`{"merchant_bill_id":"pf1","status":"success"}`)
	path := "/v1/billing/doku/webhook"
	now := time.Unix(1794412800, 0)
	if err := VerifyDokuSignature(raw, path, "1794412800", dokuSign("sk_doku", path, "1794412800", raw), "sk_doku", now, 5*time.Minute); err != nil {
		t.Fatalf("valid: %v", err)
	}
	// Millisecond clocks are accepted too.
	ms := "1794412800000"
	if err := VerifyDokuSignature(raw, path, ms, dokuSign("sk_doku", path, ms, raw), "sk_doku", now, 5*time.Minute); err != nil {
		t.Fatalf("milli stamp: %v", err)
	}
	bad := dokuSign("sk_other", path, "1794412800", raw)
	if err := VerifyDokuSignature(raw, path, "1794412800", bad, "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("wrong secret must fail")
	}
	good := dokuSign("sk_doku", path, "1794412800", raw)
	if err := VerifyDokuSignature([]byte(`{"status":"success"}`), path, "1794412800", good, "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("tampered body must fail")
	}
	if err := VerifyDokuSignature(raw, "/other/path", "1794412800", good, "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("different path must fail")
	}
	old := "1794409000" // ~63 min behind
	if err := VerifyDokuSignature(raw, path, old, dokuSign("sk_doku", path, old, raw), "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("expired stamp must fail")
	}
	if err := VerifyDokuSignature(raw, path, "notanumber", good, "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("non-numeric timestamp must fail")
	}
	if err := VerifyDokuSignature(raw, path, "1794412800", "", "sk_doku", now, 5*time.Minute); err == nil {
		t.Error("missing signature must fail")
	}
	if err := VerifyDokuSignature(raw, path, "1794412800", good, "", now, 5*time.Minute); err == nil {
		t.Error("missing secret must fail")
	}
}

func TestParseDokuNotification(t *testing.T) {
	p, err := ParseDokuNotification([]byte(`{"merchant_bill_id":"pf1","status":"SUCCESS"}`))
	if err != nil || p.InvoiceID != "pf1" || p.Status != "success" {
		t.Fatalf("canonical: %+v %v", p, err)
	}
	// transaction.status fallback + invoice_id fallback.
	p2, err := ParseDokuNotification([]byte(`{"invoice_id":"pf2","transaction":{"status":"pending"}}`))
	if err != nil || p2.InvoiceID != "pf2" || p2.Status != "pending" {
		t.Fatalf("nested: %+v %v", p2, err)
	}
	// Bare id fallback (some products echo only id).
	if p3, err := ParseDokuNotification([]byte(`{"id":"pf3","status":"failed"}`)); err != nil || p3.InvoiceID != "pf3" || p3.Status != "failed" {
		t.Fatalf("id fallback: %+v %v", p3, err)
	}
	if _, err := ParseDokuNotification([]byte(`{"status":"success"}`)); err == nil {
		t.Error("missing invoice id must error")
	}
	if _, err := ParseDokuNotification([]byte(`{bad`)); err == nil {
		t.Error("invalid JSON must error")
	}
}
