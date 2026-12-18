# Recipe: RabbitMQ destination

AMQP 0-9-1 publish per delivery. The interesting parts are the default
exchange behavior and silent drops — verified against
`internal/connector/rabbitmq.go`.

## Setup

Default exchange, queue auto-created:

```bash
curl -s -X POST http://127.0.0.1:8080/v1/destinations \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "jobs-rabbit",
    "destination_type": "rabbitmq",
    "target_config": {
      "url": "amqp://pf:secret@rabbit.example.com:5672/",
      "exchange": "",
      "routing_key": "pf.events.{{event_type}}",
      "declare_queue": true
    },
    "timeout_ms": 5000,
    "retry_policy": {"max_attempts": 8, "base_delay_ms": 1000, "max_delay_ms": 300000}
  }'
```

## Payload shaping

- `routing_key` templates like other subjects: `{{event_type}}`,
  top-level payload strings, and — same messaging quirk — `{{event_id}}`
  renders the **delivery id**.
- With `exchange: ""` (default exchange) the AMQP spec routes by queue name:
  the rendered routing key **is the queue name**. Keep one naming convention
  (`pf.events.<type>`) and your topology self-documents.
- Destination headers + `X-PayloadFox-Event-ID` / `-Delivery-ID` ride in the
  AMQP headers table; the payload is the body with
  `content_type: application/json` and `delivery_mode: persistent` (both
  hardcoded).

## Retry tuning

- Dial has a fixed 10 s cap; publish respects `timeout_ms`. On a local
  broker: 2–5 s. Dial/declare/channel/publish errors are all retryable —
  unlike Kafka, a missing queue here is usually created on the next attempt,
  so a modest `max_attempts` (8) is plenty.
- `base_delay_ms: 1000` handles the typical broker-restart blip (a few
  seconds) without burning attempts.

## Gotchas

- **`declare_queue` only acts on the default exchange.** With a non-empty
  `exchange`, no queue/exchange/binding is ever declared — the code path
  skips declaration entirely. If your exchange lacks a binding for the
  routing key, RabbitMQ **silently drops the message** (publish uses
  `mandatory=false`, publisher confirms are off) and PayloadFox records the
  delivery as `succeeded`. With custom exchanges, manage the topology yourself
  and test with the destination "Send test" button.
- `declare_queue` defaults to **true** when the field is absent — a typo'd
  template creates a junk durable queue you then keep paying for. Set it
  explicitly.
- Declared queues are durable, non-exclusive, non-auto-delete; the code never
  deletes them. Replayed deliveries with a changed event_type write to a
  *different* queue by design (the key renders per delivery).
- The connection cache keys on the full `amqp://` URL — credential rotation
  naturally invalidates it here, but each distinct URL (per vhost, per user)
  is its own connection.
