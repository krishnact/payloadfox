package billing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// VerifySignature authenticates a Stripe webhook delivery. Stripe sends
// "t=<unix>,v1=<hmac>,v1=<hmac>" where each v1 is HMAC-SHA256(secret,
// "<t>.<raw-body>"). Tolerances bound replay: stamps older than tolerance or
// more than 60s in the future are rejected.
func VerifySignature(raw []byte, header, secret string, now time.Time, tolerance time.Duration) error {
	if header == "" || secret == "" {
		return fmt.Errorf("billing: missing signature or secret")
	}
	var ts int64 = -1
	var sigs []string
	for _, part := range strings.Split(header, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if k == "t" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return fmt.Errorf("billing: bad timestamp")
			}
			ts = n
		} else if k == "v1" && v != "" {
			sigs = append(sigs, v)
		}
	}
	if ts < 0 {
		return fmt.Errorf("billing: missing timestamp")
	}
	if len(sigs) == 0 {
		return fmt.Errorf("billing: missing v1 signature")
	}
	if dt := now.Unix() - ts; dt > int64(tolerance.Seconds()) || dt < -60 {
		return fmt.Errorf("billing: timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", ts, raw)
	want := hex.EncodeToString(mac.Sum(nil))
	for _, s := range sigs {
		if hmac.Equal([]byte(s), []byte(want)) {
			return nil
		}
	}
	return fmt.Errorf("billing: signature mismatch")
}

// SubscriptionChange is the normalized content of a subscription webhook the
// API persists: which provider subscription changed, to what status, and the
// new billing period bounds (unix seconds, 0 when absent). OrgID/PlanCode are
// only populated for checkout sessions (and subscription events carrying the
// metadata we attached at session creation); they let the API create the
// billing_subscriptions row after a first successful checkout.
type SubscriptionChange struct {
	CustomerID     string
	SubscriptionID string
	Status         string
	PeriodStart    int64
	PeriodEnd      int64
	OrgID          string
	PlanCode       string
}

// ParseSubscriptionEvent extracts a SubscriptionChange from
// customer.subscription.{created,updated,deleted} and
// checkout.session.completed. Checkout sessions are translated into the
// subscription shape: customer/subscription ids come from the session object
// (across current and pre-basil API layouts) and Status maps from
// payment_status ("paid" → active, otherwise trialing). Unknown event types
// and malformed objects are errors; the caller decides whether to ack.
func ParseSubscriptionEvent(raw []byte) (string, SubscriptionChange, error) {
	var env struct {
		Type string `json:"type"`
		Data struct {
			Object map[string]any `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", SubscriptionChange{}, fmt.Errorf("billing: invalid event: %w", err)
	}
	var ch SubscriptionChange
	obj := env.Data.Object
	if obj == nil {
		return "", SubscriptionChange{}, fmt.Errorf("billing: event missing object")
	}
	ch.CustomerID, _ = obj["customer"].(string)
	ch.SubscriptionID, _ = obj["id"].(string)
	ch.Status, _ = obj["status"].(string)
	if items, ok := obj["items"].(map[string]any); ok {
		if arr, ok := items["data"].([]any); ok && len(arr) > 0 {
			if first, ok := arr[0].(map[string]any); ok {
				ch.PeriodStart = toInt(first["current_period_start"])
				ch.PeriodEnd = toInt(first["current_period_end"])
			}
		}
	}
	if meta, ok := obj["metadata"].(map[string]any); ok {
		ch.OrgID, _ = meta["org_id"].(string)
		ch.PlanCode, _ = meta["plan_code"].(string)
	}
	switch env.Type {
	case "customer.subscription.created", "customer.subscription.updated", "customer.subscription.deleted":
		if ch.SubscriptionID == "" {
			return "", SubscriptionChange{}, fmt.Errorf("billing: object missing id")
		}
		return env.Type, ch, nil
	case "checkout.session.completed":
		// The object id is the session (cs_…); the subscription lives in the
		// session payload and its layout depends on the API version.
		ch.SubscriptionID = checkoutSubscriptionID(obj)
		if ch.SubscriptionID == "" {
			return "", SubscriptionChange{}, fmt.Errorf("billing: checkout session has no subscription")
		}
		if ps, _ := obj["payment_status"].(string); ps == "paid" {
			ch.Status = "active"
		} else {
			ch.Status = "trialing"
		}
		return env.Type, ch, nil
	default:
		return "", SubscriptionChange{}, fmt.Errorf("billing: unhandled event %q", env.Type)
	}
}

// checkoutSubscriptionID digs the subscription id out of a Checkout Session
// object across Stripe API layouts: the pre-basil top-level `subscription`
// string, then `subscription_details.subscription`, then the first entry of
// the basil-era `subscriptions` list (id string or expanded object).
func checkoutSubscriptionID(obj map[string]any) string {
	if s, ok := obj["subscription"].(string); ok && s != "" {
		return s
	}
	if d, ok := obj["subscription_details"].(map[string]any); ok {
		if s, ok := d["subscription"].(string); ok && s != "" {
			return s
		}
	}
	if arr, ok := obj["subscriptions"].([]any); ok && len(arr) > 0 {
		switch v := arr[0].(type) {
		case string:
			return v
		case map[string]any:
			s, _ := v["id"].(string)
			return s
		}
	}
	return ""
}

func toInt(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}
