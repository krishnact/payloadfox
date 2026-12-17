package connector

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

func TestKafkaConfigValidation(t *testing.T) {
	s := kafkaSender{}
	if res := s.Send(context.Background(), Config{Target: map[string]any{}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing brokers/topic must fail permanently: %+v", res)
	}
	if res := s.Send(context.Background(), Config{Target: map[string]any{"brokers": "x", "topic": "pf.{{nope}}"}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("bad template must fail permanently: %+v", res)
	}
	if res := s.Send(context.Background(), Config{Target: map[string]any{"brokers": "x", "topic": "t", "username": "u", "mechanism": "bogus"}}, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("bad mechanism must fail permanently: %+v", res)
	}
}

// TestKafkaLive round-trips a message through a real broker. Runs only when
// KAFKA_TEST_BROKERS is set (local broker or CI service).
func TestKafkaLive(t *testing.T) {
	brokers := os.Getenv("KAFKA_TEST_BROKERS")
	if brokers == "" {
		t.Skip("KAFKA_TEST_BROKERS not set")
	}
	ctx := context.Background()
	admCl, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatalf("admin client: %v", err)
	}
	adm := kadm.NewClient(admCl)
	if _, err := adm.CreateTopics(ctx, 1, 1, nil, "pf.live.e2e"); err != nil {
		t.Fatalf("create topic: %v", err)
	}
	time.Sleep(2 * time.Second) // let metadata propagate
	adm.Close()
	admCl.Close()
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers),
		kgo.ConsumeTopics("pf.live.e2e"),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("consumer: %v", err)
	}
	defer cl.Close()
	res := kafkaSender{}.Send(ctx, Config{
		Target:     map[string]any{"brokers": brokers, "topic": "pf.live.e2e"},
		Headers:    map[string]string{"X-Tenant": "acme"},
		Timeout:    15 * time.Second,
		EventID:    "evt_live",
		DeliveryID: "del_live",
		EventType:  "order.created",
	}, []byte(`{"order_id":"KAFKA-1"}`))
	if !res.OK {
		t.Fatalf("send: %+v", res)
	}
	deadline := time.Now().Add(20 * time.Second)
	for {
		fetches := cl.PollFetches(ctx)
		if fetches.Empty() {
			if time.Now().After(deadline) {
				t.Fatal("no message received")
			}
			continue
		}
		found := false
		for iter := fetches.RecordIter(); !iter.Done(); {
			r := iter.Next()
			if string(r.Value) == `{"order_id":"KAFKA-1"}` && r.Topic == "pf.live.e2e" {
				found = true
				gotTenant := ""
				for _, h := range r.Headers {
					if h.Key == "X-Tenant" {
						gotTenant = string(h.Value)
					}
				}
				if gotTenant != "acme" {
					t.Fatalf("headers: %v", r.Headers)
				}
			}
		}
		if found {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("message not found")
		}
	}
}
