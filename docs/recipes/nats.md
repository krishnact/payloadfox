# Recipe: NATS destination

Core NATS publish (no JetStream): one message per delivery, subject rendered
per delivery. Verified against `internal/connector/nats.go`.

## Setup

```bash
curl -s -X POST http://127.0.0.1:8080/v1/destinations \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "ops-nats",
    "destination_type": "nats",
    "target_config": {
      "url": "nats://nats.example.com:4222",
      "subject": "events.{{event_type}}"
    },
    "timeout_ms": 5000,
    "retry_policy": {"max_attempts": 8, "base_delay_ms": 1000, "max_delay_ms": 300000}
  }'
```

Auth: `username`+`password` or a single `token` (token wins when both set).

## Payload shaping

- `subject` templating: `events.{{event_type}}` is the default style — one
  subject per type composes cleanly with wildcard subscriptions
  (`events.>`). Token fields: `{{event_type}}`, `{{event_id}}`
  (this is the **delivery id** in NATS/Kafka/Rabbit rendering — see the
  kafka recipe), and top-level payload strings (`{{tenant}}`).
- Destination `headers` go into the NATS message headers, plus the
  executor's `X-PayloadFox-Event-ID` / `X-PayloadFox-Delivery-ID`.
- Keep subjects free of `{.`: a rendered subject containing `.` fragments
  tokens your subscribers must know about; put structured ids in headers,
  hierarchy in the subject.

## Retry tuning

- The client is configured `Timeout(5s)`, `MaxReconnects(2)`,
  `ReconnectWait(200ms)` — fixed in code. After the cached connection drops
  and reconnect fails twice, publishes error as retryable until your
  `retry_policy` exhausts, then DLQ.
- Publish is `nc.PublishMsg` + `FlushTimeout(timeout_ms)`: the flush is what
  makes NATS failures observable, so `timeout_ms` under ~2 s on a WAN link
  mostly produces false retries. 5 s is a good floor.
- Sub-second base delay only makes sense in-cluster:
  `{"max_attempts":8,"base_delay_ms":500,"max_delay_ms":30000}`.

## Gotchas

- **Fire-and-forget at the edge**: core NATS does not persist or confirm
  beyond the flush. If no subscriber is listening at publish time, the
  message is gone — PayloadFox still records the delivery as succeeded.
  Persistence belongs to your JetStream layer; PayloadFox is the durable
  hop before it.
- Connection cache key is `url+username`: rotating only the password/token
  keeps the stale connection alive — restart the worker after credential
  rotation.
- Server down at the first publish: `natsConnect` errors are retryable
  (good), but each attempt waits for the dial — the worker's
  50-per-2 s claim loop is shared, so keep NATS `timeout_ms` tight.
- Subject length/whitespace: `RenderSubject` rejects empty output and unknown
  placeholders permanently; wildcards in templates (`events.*`) are literal
  characters, not globbing.
