package connector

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

func TestFormatDiscordMessage(t *testing.T) {
	m := FormatDiscordMessage("evt_1", "payment.settlement", []byte(`{"a":1}`))
	if !strings.Contains(m, "payment.settlement") || !strings.Contains(m, "evt_1") {
		t.Errorf("missing context: %q", m)
	}
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'x'
	}
	m = FormatDiscordMessage("e", "", long)
	if !strings.Contains(m, "truncated") || len(m) > 2000 {
		t.Error("long payload must be capped at Discord limit")
	}
	m = FormatDiscordMessage("e", "", []byte(`{}`))
	if !strings.Contains(m, "event") {
		t.Errorf("empty type defaults: %q", m)
	}
}

func discordCapture(t *testing.T, status int) (*httptest.Server, *string) {
	t.Helper()
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = string(raw)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestDiscordSendSuccess(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	srv, got := discordCapture(t, http.StatusNoContent)
	r := (discordSender{}).Send(context.Background(), Config{
		Target:    map[string]any{"webhook_url": srv.URL, "username": "Fox"},
		Timeout:   5 * time.Second,
		EventID:   "evt_d1",
		EventType: "order.paid",
	}, []byte(`{"order_id":"d-1"}`))
	if !r.OK || r.Status != http.StatusNoContent {
		t.Fatalf("expected success, got %+v", r)
	}
	var msg map[string]string
	if err := json.Unmarshal([]byte(*got), &msg); err != nil {
		t.Fatalf("body not JSON: %v", err)
	}
	if !strings.Contains(msg["content"], "order.paid") || msg["username"] != "Fox" {
		t.Errorf("bad payload: %q", *got)
	}
}

func TestDiscordSendTemplate(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	srv, got := discordCapture(t, http.StatusOK)
	r := (discordSender{}).Send(context.Background(), Config{
		Target: map[string]any{
			"webhook_url": srv.URL,
			"content":     "paid {{order_id}} ({{event_type}})",
		},
		Timeout:   5 * time.Second,
		EventID:   "evt_d2",
		EventType: "order.paid",
	}, []byte(`{"order_id":"d-2"}`))
	if !r.OK {
		t.Fatalf("expected success, got %+v", r)
	}
	var msg map[string]string
	_ = json.Unmarshal([]byte(*got), &msg)
	if msg["content"] != "paid d-2 (order.paid)" {
		t.Errorf("template not rendered: %q", msg["content"])
	}
	if _, hasUser := msg["username"]; hasUser {
		t.Errorf("username must be omitted when unset: %q", *got)
	}
}

func TestDiscordSendClassification(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	srv500, _ := discordCapture(t, http.StatusInternalServerError)
	if r := (discordSender{}).Send(context.Background(), Config{
		Target: map[string]any{"webhook_url": srv500.URL}, Timeout: 5 * time.Second,
	}, []byte(`{}`)); !r.Retry || r.OK {
		t.Errorf("5xx must be retryable, got %+v", r)
	}
	srv400, _ := discordCapture(t, http.StatusBadRequest)
	if r := (discordSender{}).Send(context.Background(), Config{
		Target: map[string]any{"webhook_url": srv400.URL}, Timeout: 5 * time.Second,
	}, []byte(`{}`)); r.OK || r.Retry {
		t.Errorf("4xx must fail permanently, got %+v", r)
	}
}

func TestDiscordSendFailsClosed(t *testing.T) {
	// Missing URL: permanent.
	if r := (discordSender{}).Send(context.Background(), Config{},
		[]byte(`{}`)); r.OK || r.Retry {
		t.Errorf("missing webhook_url must fail permanently, got %+v", r)
	}
	// SSRF guard blocks loopback without the escape hatch.
	t.Setenv("PF_ALLOW_PRIVATE", "")
	if r := (discordSender{}).Send(context.Background(), Config{
		Target: map[string]any{"webhook_url": "http://127.0.0.1:9/hook"},
	}, []byte(`{}`)); r.OK || r.Retry || !strings.Contains(r.ErrMsg, "ssrf") {
		t.Errorf("private target must be rejected permanently, got %+v", r)
	}
	// Unknown placeholder: permanent.
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	srv, _ := discordCapture(t, http.StatusNoContent)
	if r := (discordSender{}).Send(context.Background(), Config{
		Target:  map[string]any{"webhook_url": srv.URL, "content": "{{nope}}"},
		Timeout: 5 * time.Second,
	}, []byte(`{}`)); r.OK || r.Retry {
		t.Errorf("bad template must fail permanently, got %+v", r)
	}
}
