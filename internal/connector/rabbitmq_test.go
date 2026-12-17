package connector

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestRabbitValidation(t *testing.T) {
	s := rabbitSender{}
	if res := s.Send(context.Background(), Config{Target: map[string]any{}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing url/key must fail permanently: %+v", res)
	}
	if res := s.Send(context.Background(), Config{Target: map[string]any{"url": "amqp://x/", "routing_key": "pf.{{nope}}"}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("bad template must fail permanently: %+v", res)
	}
}

// TestRabbitLive round-trips a message through a local broker. Runs only when
// RABBITMQ_TEST_URL is set (local broker or CI service).
func TestRabbitLive(t *testing.T) {
	url := os.Getenv("RABBITMQ_TEST_URL")
	if url == "" {
		t.Skip("RABBITMQ_TEST_URL not set")
	}
	res := rabbitSender{}.Send(context.Background(), Config{
		Target: map[string]any{
			"url": url, "routing_key": "pf.live.e2e", "declare_queue": true,
		},
		Headers:    map[string]string{"X-Tenant": "acme"},
		Timeout:    10 * time.Second,
		EventID:    "evt_live",
		DeliveryID: "del_live",
		EventType:  "order.created",
	}, []byte(`{"order_id":"RB-1"}`))
	if !res.OK {
		t.Fatalf("send: %+v", res)
	}
}
