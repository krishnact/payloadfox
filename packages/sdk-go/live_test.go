package sdk

import (
	"context"
	"os"
	"testing"
)

// TestLivePublish exercises the SDK against a real API. It runs only when
// PAYLOADFOX_E2E_BASE, PAYLOADFOX_E2E_KEY (env-scoped management key), and
// PAYLOADFOX_E2E_SOURCE (endpoint key) are set.
func TestLivePublish(t *testing.T) {
	base := os.Getenv("PAYLOADFOX_E2E_BASE")
	key := os.Getenv("PAYLOADFOX_E2E_KEY")
	src := os.Getenv("PAYLOADFOX_E2E_SOURCE")
	if base == "" || key == "" || src == "" {
		t.Skip("live env not set")
	}
	c, err := New(Config{BaseURL: base, APIKey: key})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	acc, err := c.PublishEvent(ctx, src, Event{
		Type: "sdk.e2e", Data: map[string]any{"hello": "sdk"}, IdempotencyKey: "sdk-live-1",
	})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if acc.EventID == "" || !acc.Success {
		t.Fatalf("accepted: %+v", acc)
	}
	ev, err := c.GetEvent(ctx, acc.EventID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if ev["id"] != acc.EventID {
		t.Errorf("round trip: %v vs %s", ev["id"], acc.EventID)
	}
}
