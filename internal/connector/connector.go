// Package connector registry: destination types resolve to a Sender.
// Unknown types fail closed (permanent) rather than falling back to HTTP.
package connector

import (
	"context"
	"time"
)

// Config is everything a sender needs for one delivery.
type Config struct {
	Target     map[string]any
	Headers    map[string]string
	Auth       map[string]any
	Timeout    time.Duration
	EventID    string
	DeliveryID string
	EventType  string
}

// Result is one send attempt outcome.
type Result struct {
	OK         bool // clean completion (2xx / acknowledged)
	Retry      bool // retryable failure (timeouts, 5xx, 429, offline)
	Status     int  // HTTP status, or 0 for non-HTTP transports
	RetryAfter time.Duration
	ErrMsg     string
}

// Sender transmits one delivery body.
type Sender interface {
	Send(ctx context.Context, cfg Config, body []byte) Result
}

var senders = map[string]Sender{}

// Register adds a destination type sender. Called from init() in each
// transport file so the executor never hardcodes the type list.
func Register(name string, s Sender) {
	senders[name] = s
}

// Get resolves a destination type, defaulting empty to HTTP.
// Unknown types return ok=false and the executor fails them permanently.
func Get(destType string) (Sender, bool) {
	if destType == "" {
		destType = "http"
	}
	s, ok := senders[destType]
	if !ok {
		return nil, false
	}
	return s, true
}
