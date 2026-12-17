package connector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// DiscordSender posts event notifications to a Discord webhook
// (PRD §5.14 notifications). target_config:
// {"webhook_url":"https://discord.com/api/webhooks/...",
//
//	"username":"PayloadFox",                // optional, overrides webhook default
//	"content":"paid {{order_id}} …"}        // optional; {{placeholders}} resolve
//
// against the event context (event_id, event_type, delivery_id) plus
// top-level string fields of the payload. Without content the default
// FormatDiscordMessage body is used. The webhook URL is validated by the
// same SSRF guard as HTTP destinations.
type discordSender struct{}

func init() { Register("discord", discordSender{}) }

// FormatDiscordMessage renders the default notification text. Pure function
// so the format is unit-testable without network access. Discord caps
// content at 2000 characters.
func FormatDiscordMessage(eventID, eventType string, body []byte) string {
	text := string(body)
	if len(text) > 1800 {
		text = text[:1800] + "…(truncated)"
	}
	if eventType == "" {
		eventType = "event"
	}
	return "**PayloadFox** `" + eventType + "` `" + eventID + "`\n```json\n" + text + "\n```"
}

func (discordSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	hook, _ := cfg.Target["webhook_url"].(string)
	if hook == "" {
		return Result{ErrMsg: "discord destination needs webhook_url"}
	}
	if err := guardTarget(hook); err != nil {
		return Result{ErrMsg: "ssrf guard: " + err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	content := FormatDiscordMessage(cfg.EventID, cfg.EventType, body)
	if tmpl, _ := cfg.Target["content"].(string); strings.TrimSpace(tmpl) != "" {
		vars := map[string]string{
			"event_id":    cfg.EventID,
			"event_type":  cfg.EventType,
			"delivery_id": cfg.DeliveryID,
		}
		var payload map[string]any
		if json.Unmarshal(body, &payload) == nil {
			for k, v := range payload {
				if s, ok := v.(string); ok {
					vars[k] = s
				}
			}
		}
		rendered, err := RenderSubject(tmpl, vars)
		if err != nil {
			return Result{ErrMsg: "discord: " + err.Error()}
		}
		content = rendered
	}
	if len(content) > 2000 {
		content = content[:1997] + "…"
	}
	msg := map[string]string{"content": content}
	if u, _ := cfg.Target["username"].(string); strings.TrimSpace(u) != "" {
		msg["username"] = u
	}
	encoded, _ := json.Marshal(msg)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, "POST", hook, bytes.NewReader(encoded))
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
		r := Result{Status: resp.StatusCode, ErrMsg: "discord http " + itoa(resp.StatusCode)}
		if retry {
			r.Retry = true
			r.RetryAfter = ParseRetryAfter(resp.Header.Get("Retry-After"))
		}
		return r
	}
}
