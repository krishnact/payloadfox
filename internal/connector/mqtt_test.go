package connector

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

func TestMQTTTargetValidation(t *testing.T) {
	for name, target := range map[string]map[string]any{
		"missing url":   {"topic": "a"},
		"missing topic": {"url": "tcp://127.0.0.1:1883"},
		"bad scheme":    {"url": "ws://x:80", "topic": "a"},
		"qos high":      {"url": "tcp://x:1883", "topic": "a", "qos": 3},
		"qos negative":  {"url": "tcp://x:1883", "topic": "a", "qos": -1},
		"qos text":      {"url": "tcp://x:1883", "topic": "a", "qos": "high"},
	} {
		if _, err := parseMQTTTarget(target); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	c, err := parseMQTTTarget(map[string]any{
		"url": "mqtt://127.0.0.1:1883", "topic": "pf/{{event_type}}", "qos": "2",
	})
	if err != nil || c.qos != 2 || c.broker != "mqtt://127.0.0.1:1883" {
		t.Fatalf("valid target rejected: %+v %v", c, err)
	}
	d, err := parseMQTTTarget(map[string]any{"url": "tcp://x:1883", "topic": "t"})
	if err != nil || d.qos != 1 || d.retained {
		t.Fatalf("defaults wrong: %+v %v", d, err)
	}
}

// TestMQTTSendBadConfigFailsClosed: malformed topics fail permanently,
// never retried.
func TestMQTTSendBadConfigFailsClosed(t *testing.T) {
	r := (mqttSender{}).Send(context.Background(), Config{
		Target:  map[string]any{"url": "tcp://127.0.0.1:9", "topic": "{{nope}}"},
		Timeout: time.Second,
	}, []byte(`{}`))
	if r.OK || r.Retry {
		t.Fatalf("expected permanent failure, got %+v", r)
	}
}

// TestMQTTLiveRoundTrip publishes and receives one message. Gated on
// MQTT_TEST_BROKER (tcp://host:port), e.g. local Mosquitto.
func TestMQTTLiveRoundTrip(t *testing.T) {
	broker := os.Getenv("MQTT_TEST_BROKER")
	if broker == "" {
		t.Skip("MQTT_TEST_BROKER unset")
	}
	var sub paho.Client
	for i := 0; i < 30; i++ {
		sub = paho.NewClient(paho.NewClientOptions().AddBroker(broker).
			SetConnectTimeout(2 * time.Second))
		if tok := sub.Connect(); tok.WaitTimeout(3*time.Second) && tok.Error() == nil {
			break
		}
		sub = nil
		time.Sleep(2 * time.Second)
	}
	if sub == nil {
		t.Fatal("could not connect to test broker")
	}
	defer sub.Disconnect(250)
	topic := "pf/test/" + strings.ReplaceAll(t.Name(), "/", "_")
	got := make(chan []byte, 1)
	if tok := sub.Subscribe(topic, 1, func(_ paho.Client, m paho.Message) {
		got <- m.Payload()
	}); !tok.WaitTimeout(5*time.Second) || tok.Error() != nil {
		t.Fatalf("subscribe: %v", tok.Error())
	}
	r := (mqttSender{}).Send(context.Background(), Config{
		Target:    map[string]any{"url": broker, "topic": topic},
		Timeout:   10 * time.Second,
		EventID:   "evt_mqtt1",
		EventType: "order.paid",
	}, []byte(`{"order_id":"mqtt-1"}`))
	if !r.OK {
		t.Fatalf("send: %+v", r)
	}
	select {
	case p := <-got:
		if !strings.Contains(string(p), "mqtt-1") {
			t.Fatalf("wrong payload %q", p)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no message received")
	}
}
