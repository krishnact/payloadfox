// Package sdk is the Go client for PayloadFox (PRD §5.15): publish events,
// fetch them back, and survive transient failures with bounded retries.
// It speaks the same management/ingestion API the dashboard uses.
package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Event is a publishable PayloadFox event (OpenAPI PublishEvent).
type Event struct {
	Type           string         `json:"type"`
	Source         string         `json:"source,omitempty"`
	Subject        string         `json:"subject,omitempty"`
	Data           map[string]any `json:"data"`
	IdempotencyKey string         `json:"-"`
}

// Accepted is a 202 ingestion response.
type Accepted struct {
	Success    bool   `json:"success"`
	EventID    string `json:"event_id"`
	Status     string `json:"status"`
	ReceivedAt string `json:"received_at"`
}

// APIError is a non-2xx response. Retryable marks 429/5xx and network errors.
type APIError struct {
	Status    int
	Message   string
	Retryable bool
}

func (e *APIError) Error() string {
	return fmt.Sprintf("payloadfox: http %d: %s", e.Status, e.Message)
}

// Config tunes the client. BaseURL is the API root without /v1
// (e.g. https://api.payloadfox.com); APIKey authenticates management calls.
type Config struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	Timeout    time.Duration
	MaxRetries int
}

// Client publishes and reads events.
type Client struct {
	cfg Config
}

// New validates config and returns a client.
func New(cfg Config) (*Client, error) {
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("payloadfox: BaseURL required")
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: cfg.Timeout}
	}
	if cfg.MaxRetries < 0 {
		cfg.MaxRetries = 0
	}
	if cfg.MaxRetries == 0 {
		cfg.MaxRetries = 3
	}
	return &Client{cfg: cfg}, nil
}

func (c *Client) do(ctx context.Context, method, path string, key string, body []byte) (*http.Response, error) {
	var lastErr error
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		} else if c.cfg.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		}
		resp, err := c.cfg.HTTPClient.Do(req)
		if err != nil {
			lastErr = &APIError{Message: err.Error(), Retryable: true}
			if attempt >= c.cfg.MaxRetries {
				return nil, lastErr
			}
			if !sleepBackoff(ctx, attempt) {
				return nil, lastErr
			}
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			msg, ra := readError(resp)
			lastErr = &APIError{Status: resp.StatusCode, Message: msg, Retryable: true}
			_ = resp.Body.Close()
			if attempt >= c.cfg.MaxRetries {
				return nil, lastErr
			}
			if !sleepRetryAfter(ctx, attempt, ra) {
				return nil, lastErr
			}
			continue
		}
		if resp.StatusCode >= 300 {
			msg, _ := readError(resp)
			_ = resp.Body.Close()
			return nil, &APIError{Status: resp.StatusCode, Message: msg}
		}
		return resp, nil
	}
}

func readError(resp *http.Response) (string, string) {
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		if s, ok := m["error"].(string); ok {
			return s, resp.Header.Get("Retry-After")
		}
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		s = resp.Status
	}
	return s, resp.Header.Get("Retry-After")
}

func sleepBackoff(ctx context.Context, attempt int) bool {
	d := time.Duration(200<<attempt) * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	d = time.Duration(float64(d) * (0.8 + 0.4*rand.Float64()))
	t, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	<-t.Done()
	return ctx.Err() == nil
}

func sleepRetryAfter(ctx context.Context, attempt int, ra string) bool {
	if n, err := strconv.Atoi(strings.TrimSpace(ra)); err == nil && n > 0 && n <= 300 {
		t, cancel := context.WithTimeout(ctx, time.Duration(n)*time.Second)
		defer cancel()
		<-t.Done()
		return ctx.Err() == nil
	}
	return sleepBackoff(ctx, attempt)
}

// PublishEvent sends the event to a source ingestion endpoint and returns the
// accepted event id. A duplicate idempotency key returns the stored event id
// with Status "duplicate" and no error.
func (c *Client) PublishEvent(ctx context.Context, sourceKey string, e Event) (*Accepted, error) {
	body, err := json.Marshal(e.Data)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "POST", c.cfg.BaseURL+"/v1/sources/"+sourceKey+"/events", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		if e.IdempotencyKey != "" {
			req.Header.Set("Idempotency-Key", e.IdempotencyKey)
		}
		if e.Type != "" {
			req.Header.Set("X-PayloadFox-Event-Type", e.Type)
		}
		r, err := c.cfg.HTTPClient.Do(req)
		if err != nil {
			lastErr = &APIError{Message: err.Error(), Retryable: true}
		} else if r.StatusCode == http.StatusTooManyRequests || r.StatusCode >= 500 {
			msg, ra := readError(r)
			_ = r.Body.Close()
			lastErr = &APIError{Status: r.StatusCode, Message: msg, Retryable: true}
			if attempt < c.cfg.MaxRetries && sleepRetryAfter(ctx, attempt, ra) {
				continue
			}
			return nil, lastErr
		} else if r.StatusCode != http.StatusAccepted {
			msg, _ := readError(r)
			_ = r.Body.Close()
			return nil, &APIError{Status: r.StatusCode, Message: msg}
		} else {
			var acc Accepted
			decErr := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&acc)
			_ = r.Body.Close()
			if decErr != nil {
				return nil, decErr
			}
			return &acc, nil
		}
		if attempt >= c.cfg.MaxRetries {
			return nil, lastErr
		}
		if !sleepBackoff(ctx, attempt) {
			return nil, lastErr
		}
	}
}

// GetEvent fetches one event (requires a management API key).
func (c *Client) GetEvent(ctx context.Context, eventID string) (map[string]any, error) {
	resp, err := c.do(ctx, "GET", "/v1/events/"+eventID, "", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out map[string]any
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}
