# Recipe: Slack destination

Incoming-webhook notification, not a data sink. One formatted message per
delivery. Verified against `internal/connector/slack.go`.

## Setup

```bash
curl -s -X POST http://127.0.0.1:8080/v1/destinations \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "ops-alerts",
    "destination_type": "slack",
    "target_config": {"webhook_url": "https://hooks.slack.com/services/T0…/B0…/xxx"},
    "timeout_ms": 5000,
    "retry_policy": {"max_attempts": 5, "base_delay_ms": 30000, "max_delay_ms": 900000}
  }'
```

Route only what deserves an alert — the webhook URL is the whole access
control, and channel history is forever.

## The message you get

Fixed format, no templating (`FormatSlackMessage`):

```
*PayloadFox* `order.paid` `evt_…`
```{"order_id":"ORD-9",…}```
```

- Line 1: event type and **event id** (here `FormatSlackMessage` receives the
  real `cfg.EventID`, unlike the messaging connectors).
- Code block: the delivery body (post-`transform_config`) truncated to 3000
  characters with a `…(truncated)` marker. Shape it down with transform ops —
  `remove` noisy fields, `set` a human-readable summary — since there is no
  `content` template like Discord has.

## Retry tuning

- Slack `429`s rate-limits with a `Retry-After`; the shared classifier honors
  it. A long `base_delay_ms` (30 s+) keeps alert floods out of the channel:
  each retry that lands is another real message.
- `{"max_attempts": 5}` is right for notifications: if the webhook is dead,
  five pings spread over ~10 minutes are enough, then DLQ and move on.
- `timeout_ms` rarely matters here — hooks are fast — but the worker budget
  argument from the [http recipe](http.md) still applies.

## Gotchas

- Destination `headers` and `auth` are **ignored** by this connector (only
  `Content-Type: application/json` is sent). Slack-webhook headers belong on
  `http`-type destinations if you ever need them.
- Revoked/deactivated webhook → `404`/`410` → **permanent** dead-letter, not
  a retry. Rotate the URL in the destination's `target_config`, then batch
  replay.
- Truncation is byte-slice based: a payload full of multibyte UTF-8 can
  truncate mid-rune right before the marker; keep bodies under ~3 KB with a
  transform if the display matters.
- The URL is guarded like every HTTP call: it must resolve to a public IP
  (`hooks.slack.com` does). Slack's own egress-IP warnings apply — no proxy
  support inside the connector.
- One message per event — there is no batching, and retries of the same
  delivery can produce duplicates in-channel; that is the at-least-once
  contract surfacing in UI.
