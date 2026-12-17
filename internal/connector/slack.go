package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"time"
)

// SlackSender posts event notifications to a Slack incoming webhook
// (PRD §5.14). target_config: {"webhook_url":"https://hooks.slack.com/..."}.
// The webhook URL is validated by the same SSRF guard as HTTP destinations.
type slackSender struct{}

func init() { Register("slack", slackSender{}) }

// FormatSlackMessage renders the notification text. Pure function so the
// format is unit-testable without network access.
func FormatSlackMessage(eventID, eventType string, body []byte) string {
	text := string(body)
	if len(text) > 3000 {
		text = text[:3000] + "…(truncated)"
	}
	if eventType == "" {
		eventType = "event"
	}
	return "*PayloadFox* `" + eventType + "` `" + eventID + "`\n```" + text + "```"
}

func (slackSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	hook, _ := cfg.Target["webhook_url"].(string)
	if hook == "" {
		return Result{ErrMsg: "slack destination needs webhook_url"}
	}
	if err := guardTarget(hook); err != nil {
		return Result{ErrMsg: "ssrf guard: " + err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	msg, _ := json.Marshal(map[string]string{"text": FormatSlackMessage(cfg.EventID, cfg.EventType, body)})
	req, err := http.NewRequestWithContext(reqCtx, "POST", hook, bytes.NewReader(msg))
	if err != nil {
		return Result{ErrMsg: "bad request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Retry: true, ErrMsg: "network: " + err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	ok, retry := Classify(resp.StatusCode, false, false)
	switch {
	case ok:
		return Result{OK: true, Status: resp.StatusCode}
	default:
		r := Result{Status: resp.StatusCode, ErrMsg: "slack http " + itoa(resp.StatusCode)}
		if retry {
			r.Retry = true
			r.RetryAfter = ParseRetryAfter(resp.Header.Get("Retry-After"))
		}
		return r
	}
}
