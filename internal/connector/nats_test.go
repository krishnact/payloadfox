package connector

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

func TestRenderSubject(t *testing.T) {
	vars := map[string]string{"event_type": "payment.settlement", "tenant": "acme"}
	s, err := RenderSubject("pf.events.{{event_type}}.{{tenant}}", vars)
	if err != nil || s != "pf.events.payment.settlement.acme" {
		t.Errorf("got %q %v", s, err)
	}
	if _, err := RenderSubject("pf.{{nope}}", vars); err == nil {
		t.Error("unknown placeholder must fail")
	}
	if _, err := RenderSubject("", vars); err == nil {
		t.Error("empty subject must fail")
	}
}

func TestSubjectVars(t *testing.T) {
	vars := SubjectVars("order.created", "evt_1", map[string]any{"tenant": "acme", "n": 1.0})
	if vars["event_type"] != "order.created" || vars["event_id"] != "evt_1" || vars["tenant"] != "acme" {
		t.Errorf("vars: %v", vars)
	}
	if _, ok := vars["n"]; ok {
		t.Error("non-string payload fields must be skipped")
	}
}

// TestNATSLive publishes through the sender and reads the message back.
// It runs only when NATS_TEST_URL is set (local broker or CI service).
func TestNATSLive(t *testing.T) {
	url := os.Getenv("NATS_TEST_URL")
	if url == "" {
		t.Skip("NATS_TEST_URL not set")
	}
	nc, err := nats.Connect(url, nats.Timeout(5*time.Second))
	if err != nil {
		t.Fatalf("broker: %v", err)
	}
	defer nc.Close()
	sub, err := nc.SubscribeSync("pf.test.live")
	if err != nil {
		t.Fatal(err)
	}
	res := natsSender{}.Send(context.Background(), Config{
		Target:     map[string]any{"url": url, "subject": "pf.test.live"},
		Headers:    map[string]string{"X-Tenant": "acme"},
		Timeout:    5 * time.Second,
		EventID:    "evt_live",
		DeliveryID: "del_live",
		EventType:  "order.created",
	}, []byte(`{"order_id":"LIVE-1"}`))
	if !res.OK {
		t.Fatalf("send: %+v", res)
	}
	msg, err := sub.NextMsg(5 * time.Second)
	if err != nil {
		t.Fatalf("receive: %v", err)
	}
	if string(msg.Data) != `{"order_id":"LIVE-1"}` {
		t.Errorf("payload: %s", msg.Data)
	}
	if msg.Header.Get("X-Tenant") != "acme" || msg.Header.Get("X-PayloadFox-Delivery-ID") != "del_live" {
		t.Errorf("headers: %v", msg.Header)
	}
}
