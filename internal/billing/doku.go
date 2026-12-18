package billing

// Doku (https://doku.com) is the Indonesian payment provider: cards, virtual
// accounts, QRIS, e-wallets and convenience stores via DOKU Checkout, its
// hosted payment page, priced in whole rupiah.
//
// Hosted Checkout API (non-SNAP, Jokul v1):
//
//	POST {base}/checkout/v1/payment   JSON body, signed headers
//	  Client-Id: <client id>
//	  Request-Id: <uuid v4>
//	  Request-Timestamp: <ISO8601 UTC, e.g. 2020-08-11T08:45:42Z>
//	  Signature: HMACSHA256=<base64(HMAC-SHA256(secretKey, components))>
//	components (joined with "\n", no trailing newline):
//	  Client-Id:<id>
//	  Request-Id:<id>
//	  Request-Timestamp:<ts>
//	  Request-Target:<path, e.g. /checkout/v1/payment>
//	  Digest:<base64(sha256(rawBody))>          (present for POST)
//	→ {"message":["SUCCESS"], "response":{"order":{"session_id":…},
//	                                       "payment":{"url":…, "token_id":…}}}
//
// The same component recipe verifies the HTTP Notification DOKU POSTs to the
// merchant's notification URL: Request-Target is the path of that URL, the
// headers carry Client-Id / Request-Id / Request-Timestamp / Signature, and
// the body is the notification JSON (order.invoice_number, transaction.status).
//
// Base URL is https://api.doku.com (production) or https://api-sandbox.doku.com
// (sandbox, used by tests against a local stub).

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// DokuProductionBase is DOKU Checkout's production origin.
	DokuProductionBase = "https://api.doku.com"
	// DokuSandboxBase is DOKU Checkout's sandbox origin.
	DokuSandboxBase = "https://api-sandbox.doku.com"
)

// DokuClient is a minimal DOKU Checkout API client. BaseURL is configurable so
// tests run against a local stub; production hits DokuProductionBase.
type DokuClient struct {
	BaseURL   string
	ClientID  string // "Client-Id" header (e.g. BRN-0218-…)
	SecretKey string // HMAC-SHA256 key for request + notification signatures
	HTTP      *http.Client
	Now       func() time.Time
}

// NewDokuClient builds a production DOKU Checkout client.
func NewDokuClient(clientID, secretKey string) *DokuClient {
	return &DokuClient{
		BaseURL:   DokuProductionBase,
		ClientID:  clientID,
		SecretKey: secretKey,
		HTTP:      &http.Client{Timeout: 20 * time.Second},
		Now:       time.Now,
	}
}

func (d *DokuClient) base() string {
	if d.BaseURL != "" {
		return strings.TrimSuffix(d.BaseURL, "/")
	}
	return DokuProductionBase
}

func (d *DokuClient) http() *http.Client {
	if d.HTTP != nil {
		return d.HTTP
	}
	return &http.Client{Timeout: 20 * time.Second}
}

func (d *DokuClient) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// DokuLineItem is one order.line_items entry. DOKU Checkout shows these on the
// payment page and the receipt; price*quantity must equal order.amount. Some
// channels (Jenius, Kredivo, Indodana, KKI, Akulaku, Allobank) require them.
type DokuLineItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
	SKU      string `json:"sku,omitempty"`
	Category string `json:"category,omitempty"`
}

// DokuPaymentParams describes one IDR charge for a subscription plan.
type DokuPaymentParams struct {
	InvoiceID       string // ours; alphanumeric ≤30 chars (credit-card channel limit); webhook match key
	AmountIDR       int64  // whole rupiah, not cents
	Description     string // fallback line-item name when LineItems is empty
	Email           string
	Name            string
	ReturnURL       string // browser lands here after paying ("Back to Merchant")
	NotificationURL string // optional per-request override of the notification URL
	LineItems       []DokuLineItem
}

// DokuDigest returns base64(sha256(raw)) — the "Digest" signature component.
func DokuDigest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// dokuComponents builds the newline-joined string that is HMAC-signed.
func dokuComponents(clientID, requestID, timestamp, target string, raw []byte) string {
	parts := []string{
		"Client-Id:" + clientID,
		"Request-Id:" + requestID,
		"Request-Timestamp:" + timestamp,
		"Request-Target:" + target,
	}
	if raw != nil { // Digest applies to requests that carry a body (POST)
		parts = append(parts, "Digest:"+DokuDigest(raw))
	}
	return strings.Join(parts, "\n")
}

// dokuSign computes the Signature header value ("HMACSHA256=" + base64 MAC).
func dokuSign(secret, clientID, requestID, timestamp, target string, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(dokuComponents(clientID, requestID, timestamp, target, raw)))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

// dokuRequestID returns a random RFC-4122 v4 UUID for Request-Id.
func dokuRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]), hex.EncodeToString(b[4:6]), hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]), hex.EncodeToString(b[10:16]))
}

// dokuErrorMessage extracts a human message from a DOKU error response:
// {"error_messages":[…]}, {"message":["…"]} or {"message":"…"}.
func dokuErrorMessage(out map[string]any, raw []byte) string {
	for _, key := range []string{"error_messages", "message"} {
		if arr, ok := out[key].([]any); ok && len(arr) > 0 {
			var parts []string
			for _, v := range arr {
				if s, ok := v.(string); ok && s != "" && s != "SUCCESS" {
					parts = append(parts, s)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "; ")
			}
		}
		if s, ok := out[key].(string); ok && s != "" {
			return s
		}
	}
	if s := strings.TrimSpace(string(raw)); s != "" {
		if len(s) > 300 {
			s = s[:300]
		}
		return s
	}
	return "doku request failed"
}

// CreatePayment creates a DOKU Checkout payment and returns DOKU's session id
// plus the hosted payment page URL to redirect the buyer to.
func (d *DokuClient) CreatePayment(ctx context.Context, p DokuPaymentParams) (paymentID, paymentURL string, err error) {
	order := map[string]any{
		"amount":         p.AmountIDR,
		"invoice_number": p.InvoiceID,
		"auto_redirect":  true,
	}
	if p.ReturnURL != "" {
		order["callback_url"] = p.ReturnURL
	}
	// line_items: send the item detail so the hosted page and the receipt
	// show what was bought (not just a bare amount). Fall back to a single
	// item built from the description when the caller didn't provide any.
	items := p.LineItems
	if len(items) == 0 && p.Description != "" {
		items = []DokuLineItem{{ID: p.InvoiceID, Name: p.Description, Quantity: 1, Price: p.AmountIDR}}
	}
	if len(items) > 0 {
		order["line_items"] = items
	}
	body := map[string]any{
		"order":   order,
		"payment": map[string]any{"payment_due_date": 60},
	}
	if p.Name != "" || p.Email != "" {
		cust := map[string]any{}
		if p.Name != "" {
			cust["name"] = p.Name
		}
		if p.Email != "" {
			cust["email"] = p.Email
		}
		body["customer"] = cust
	}
	if p.NotificationURL != "" {
		body["additional_info"] = map[string]any{"override_notification_url": p.NotificationURL}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", "", err
	}

	const path = "/checkout/v1/payment"
	requestID := dokuRequestID()
	ts := d.now().UTC().Format("2006-01-02T15:04:05Z")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.base()+path, bytes.NewReader(raw))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Client-Id", d.ClientID)
	req.Header.Set("Request-Id", requestID)
	req.Header.Set("Request-Timestamp", ts)
	req.Header.Set("Signature", dokuSign(d.SecretKey, d.ClientID, requestID, ts, path, raw))

	resp, err := d.http().Do(req)
	if err != nil {
		return "", "", &Error{Status: 0, Message: err.Error(), Retryable: true}
	}
	defer resp.Body.Close()
	rawResp, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var out map[string]any
	_ = json.Unmarshal(rawResp, &out)
	if resp.StatusCode >= 400 {
		return "", "", &Error{
			Status:    resp.StatusCode,
			Message:   dokuErrorMessage(out, rawResp),
			Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500,
		}
	}
	respObj, _ := out["response"].(map[string]any)
	payObj, _ := respObj["payment"].(map[string]any)
	orderObj, _ := respObj["order"].(map[string]any)
	u, _ := payObj["url"].(string)
	if u == "" {
		return "", "", &Error{Status: resp.StatusCode, Message: "doku response missing payment url"}
	}
	paymentID, _ = orderObj["session_id"].(string)
	if paymentID == "" {
		paymentID, _ = payObj["token_id"].(string)
	}
	if paymentID == "" {
		paymentID = requestID
	}
	return paymentID, u, nil
}

// VerifyDokuSignature authenticates a DOKU Checkout HTTP notification (or API
// response): raw is the exact body bytes, target is the URL path of the
// notification endpoint (e.g. /v1/billing/doku/webhook), and headers carry
// Client-Id, Request-Id, Request-Timestamp and Signature ("HMACSHA256=…").
// The timestamp (ISO8601 UTC) is bounded by tolerance to limit replay.
func VerifyDokuSignature(raw []byte, target string, headers http.Header, secret string, now time.Time, tolerance time.Duration) error {
	if secret == "" {
		return fmt.Errorf("billing: missing secret")
	}
	sig := strings.TrimSpace(headers.Get("Signature"))
	if sig == "" {
		return fmt.Errorf("billing: missing signature")
	}
	clientID := headers.Get("Client-Id")
	requestID := headers.Get("Request-Id")
	ts := headers.Get("Request-Timestamp")
	if requestID == "" || ts == "" {
		return fmt.Errorf("billing: missing signature headers")
	}
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return fmt.Errorf("billing: bad timestamp")
	}
	if dt := now.Sub(t); dt > tolerance || dt < -tolerance {
		return fmt.Errorf("billing: timestamp outside tolerance")
	}
	want := dokuSign(secret, clientID, requestID, ts, target, raw)
	if !hmac.Equal([]byte(sig), []byte(want)) {
		return fmt.Errorf("billing: signature mismatch")
	}
	return nil
}

// DokuPayment normalizes a payment notification: our invoice id (match key
// for billing_subscriptions.external_invoice_id) and a lowercased status —
// DOKU Checkout sends transaction.status SUCCESS | FAILED | … (some channels
// add PENDING / REFUNDED / VOIDED; callers treat anything but success as
// not-paid).
type DokuPayment struct {
	InvoiceID string
	Status    string
}

// ParseDokuNotification extracts the invoice id and status from a verified
// DOKU Checkout notification. Canonical shape:
//
//	{"order":{"invoice_number":"pf…"},"transaction":{"status":"SUCCESS"}}
//
// Older/flat variants (merchant_bill_id / invoice_id / id and top-level
// status) are accepted as fallbacks. Parsing is deliberately non-strict:
// DOKU adds fields over time.
func ParseDokuNotification(raw []byte) (DokuPayment, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return DokuPayment{}, fmt.Errorf("billing: invalid doku notification: %w", err)
	}
	var p DokuPayment
	if order, ok := obj["order"].(map[string]any); ok {
		p.InvoiceID = firstStr(order, "invoice_number")
	}
	if p.InvoiceID == "" {
		p.InvoiceID = firstStr(obj, "merchant_bill_id", "invoice_id", "id")
	}
	if tx, ok := obj["transaction"].(map[string]any); ok {
		p.Status = strings.ToLower(firstStr(tx, "status"))
	}
	if p.Status == "" {
		p.Status = strings.ToLower(firstStr(obj, "status"))
	}
	if p.InvoiceID == "" {
		return DokuPayment{}, fmt.Errorf("billing: doku notification missing invoice id")
	}
	return p, nil
}

// firstStr returns the first non-empty string value among keys.
func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}
