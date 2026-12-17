package sdk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(srv *httptest.Server) *Client {
	c, err := New(Config{BaseURL: srv.URL, Timeout: 5 * time.Second, MaxRetries: 3})
	if err != nil {
		panic(err)
	}
	return c
}

func TestPublishSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/sources/src_1/events" {
			t.Errorf("path: %s", r.URL.Path)
		}
		if r.Header.Get("Idempotency-Key") != "k-1" || r.Header.Get("X-PayloadFox-Event-Type") != "order.created" {
			t.Error("missing headers")
		}
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"success":true,"event_id":"evt_1","status":"accepted","received_at":"2026-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()
	acc, err := testClient(srv).PublishEvent(context.Background(), "src_1", Event{
		Type: "order.created", Data: map[string]any{"order_id": "O-1"}, IdempotencyKey: "k-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if acc.EventID != "evt_1" || !acc.Success {
		t.Errorf("accepted: %+v", acc)
	}
}

func TestPublishDuplicate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"success":true,"event_id":"evt_1","status":"duplicate","received_at":"2026-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()
	acc, err := testClient(srv).PublishEvent(context.Background(), "src_1", Event{Data: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if acc.Status != "duplicate" {
		t.Errorf("expected duplicate, got %+v", acc)
	}
}

func TestPublishUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"invalid signature"}`))
	}))
	defer srv.Close()
	_, err := testClient(srv).PublishEvent(context.Background(), "src_1", Event{Data: map[string]any{}})
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.Retryable || apiErr.Status != 401 {
		t.Errorf("expected non-retryable 401, got %v", err)
	}
}

func TestPublishRetryThenSuccess(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&hits, 1) < 3 {
			w.WriteHeader(500)
			_, _ = w.Write([]byte(`{"error":"boom"}`))
			return
		}
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"success":true,"event_id":"evt_9","status":"accepted","received_at":"2026-01-01T00:00:00Z"}`))
	}))
	defer srv.Close()
	acc, err := testClient(srv).PublishEvent(context.Background(), "src_1", Event{Data: map[string]any{}})
	if err != nil || acc.EventID != "evt_9" {
		t.Fatalf("got %+v %v", acc, err)
	}
	if hits != 3 {
		t.Errorf("expected 3 attempts, got %d", hits)
	}
}

func TestPublishExhaustsRetries(t *testing.T) {
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(503)
		_, _ = w.Write([]byte(`{"error":"down"}`))
	}))
	defer srv.Close()
	c, _ := New(Config{BaseURL: srv.URL, MaxRetries: 2, Timeout: 5 * time.Second})
	_, err := c.PublishEvent(context.Background(), "src_1", Event{Data: map[string]any{}})
	apiErr, ok := err.(*APIError)
	if !ok || !apiErr.Retryable {
		t.Fatalf("expected retryable error, got %v", err)
	}
	if hits != 3 {
		t.Errorf("expected 1+2 attempts, got %d", hits)
	}
}

func TestGetEventAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k-secret" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"id":"evt_1","event_type":"order.created"}`))
	}))
	defer srv.Close()
	c, _ := New(Config{BaseURL: srv.URL, APIKey: "k-secret"})
	ev, err := c.GetEvent(context.Background(), "evt_1")
	if err != nil || ev["id"] != "evt_1" {
		t.Errorf("got %v %v", ev, err)
	}
	if _, err := testClient(srv).GetEvent(context.Background(), "evt_1"); err == nil {
		t.Error("missing key must fail")
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Error("empty BaseURL must fail")
	}
}
