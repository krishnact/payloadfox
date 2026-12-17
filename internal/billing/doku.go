package billing

// Doku (https://doku.com) is the Indonesian payment provider: card/VA/qris
// via a hosted redirect page, priced in whole rupiah. This file speaks the
// Hosted-Payment "Payment API" v1 shape:
//
//	PUT {base}/payment/v1/payment-api/{invoiceId}   JSON body, Basic auth
//	                                                 merchant_code:secret_key
//	→ {"id": …, "url": "https://pay.doku.com/…", "status": "pending"}
//
// and its payment-status notification webhook. Doku ships several products
// and the exact endpoints/fields differ per contract; this implements the
// documented Payment API variant and stays honest about it — no half-
// implemented redirect signing, no guessed endpoints.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DokuClient is a minimal Doku Payment API client. BaseURL is configurable
// so tests run against a local stub; production hits https://pay.doku.com/pgb.
type DokuClient struct {
	BaseURL      string
	MerchantCode string // Basic-auth user
	SecretKey    string // Basic-auth password AND webhook HMAC key
	HTTP         *http.Client
}

func NewDokuClient(merchantCode, secretKey string) *DokuClient {
	return &DokuClient{BaseURL: "https://pay.doku.com/pgb", MerchantCode: merchantCode, SecretKey: secretKey, HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (d *DokuClient) base() string {
	if d.BaseURL != "" {
		return strings.TrimSuffix(d.BaseURL, "/")
	}
	return "https://pay.doku.com/pgb"
}

func (d *DokuClient) http() *http.Client {
	if d.HTTP != nil {
		return d.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// DokuPaymentParams describes one IDR charge for a subscription plan.
type DokuPaymentParams struct {
	InvoiceID   string // ours (≤50 chars alnum); the webhook match key
	AmountIDR   int64  // whole rupiah, not cents
	Description string // what the payer sees on the hosted page
	Email       string
	Name        string
	ReturnURL   string // where the browser lands after paying
}

// CreatePayment creates a payment intent and returns Doku's payment id plus
// the hosted payment page URL to redirect the buyer to.
func (d *DokuClient) CreatePayment(ctx context.Context, p DokuPaymentParams) (paymentID, paymentURL string, err error) {
	body := map[string]any{
		"amount":    map[string]any{"value": p.AmountIDR, "currency": "IDR"},
		"billing":   map[string]any{"customerName": p.Name, "email": p.Email},
		"product":   map[string]any{"id": p.InvoiceID, "name": p.Description, "description": p.Description},
		"returnUrl": p.ReturnURL,
	}
	out, err := d.call(ctx, http.MethodPut, "/payment/v1/payment-api/"+p.InvoiceID, body)
	if err != nil {
		return "", "", err
	}
	u := str(out, "url")
	if u == "" {
		return "", "", &Error{Status: 200, Message: "doku payment response missing url"}
	}
	return str(out, "id"), u, nil
}

// call issues one JSON request with Basic auth and decodes the response.
// Doku errors arrive as {"errors":[{"code","detail"}]} or {"message":…}.
func (d *DokuClient) call(ctx context.Context, method, path string, body any) (map[string]any, error) {
	var rd io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.base()+path, rd)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(d.MerchantCode, d.SecretKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := d.http().Do(req)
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
		if errs, ok := out["errors"].([]any); ok && len(errs) > 0 {
			if first, ok := errs[0].(map[string]any); ok {
				msg = str(first, "detail")
				if msg == "" {
					msg = str(first, "code")
				}
			}
		}
		if msg == "" {
			msg = str(out, "message")
		}
		if msg == "" {
			msg = strings.TrimSpace(string(raw))
		}
		return nil, &Error{Status: resp.StatusCode, Message: msg, Retryable: resp.StatusCode == 429 || resp.StatusCode >= 500}
	}
	return out, nil
}

// VerifyDokuSignature authenticates a Doku payment-status webhook delivery.
// Doku signs notifications with its published HMAC scheme ("v50 style",
// docs.doku.com — Signature Verification):
//
//	stringToSign = "<url-path>;<timestamp>;<raw-json-body>"
//	Signature    = hex( HMAC-SHA256(secret_key, stringToSign ) )
//	headers      Signature-Type: SHA256
//	             Signature-Format: TEXT
//	             Timestamp: <unix time>
//	             Signature: <hex>
//
// The Timestamp header may arrive in seconds or milliseconds; both are
// accepted and bounded by tolerance to limit replay. Like Stripe's webhook,
// the route URL itself is public — this signature (not the URL) is the
// authentication. Note: Doku products differ slightly (some omit the path
// from stringToSign); this implements the documented Payment API variant.
func VerifyDokuSignature(raw []byte, path, timestamp, signature, secret string, now time.Time, tolerance time.Duration) error {
	if signature == "" || secret == "" {
		return fmt.Errorf("billing: missing signature or secret")
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(timestamp), 10, 64)
	if err != nil {
		return fmt.Errorf("billing: bad timestamp")
	}
	if ts >= 1e11 { // millisecond clock → normalize to seconds
		ts /= 1000
	}
	if dt := now.Unix() - ts; dt > int64(tolerance.Seconds()) || dt < -60 {
		return fmt.Errorf("billing: timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%s;%s;%s", path, timestamp, raw)
	want := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(strings.TrimSpace(signature)), []byte(want)) {
		return fmt.Errorf("billing: signature mismatch")
	}
	return nil
}

// DokuPayment normalizes a payment notification: our invoice id (match key
// for billing_subscriptions.external_invoice_id) and a lowercased status —
// Doku uses success | pending | failed | expired (contract variants add
// unpaid/cancelled; callers treat anything but success as not-paid).
type DokuPayment struct {
	InvoiceID string
	Status    string
}

// ParseDokuNotification extracts the invoice id and status from a verified
// notification body. Field names vary by product: the merchant invoice is
// `merchant_bill_id` (canonical), with `invoice_id`/`id` fallbacks; status
// may sit at top level or under `transaction`.
func ParseDokuNotification(raw []byte) (DokuPayment, error) {
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return DokuPayment{}, fmt.Errorf("billing: invalid doku notification: %w", err)
	}
	var p DokuPayment
	p.InvoiceID = firstStr(obj, "merchant_bill_id", "invoice_id", "id")
	p.Status = strings.ToLower(firstStr(obj, "status"))
	if p.Status == "" {
		if tx, ok := obj["transaction"].(map[string]any); ok {
			p.Status = strings.ToLower(firstStr(tx, "status"))
		}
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
