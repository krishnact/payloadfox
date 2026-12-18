# Recipe: Kafka destination

One `ProduceSync` record per delivery, `AllIsr` acks, no compression.
Value = the delivery body (post-transform). Verified against
`internal/connector/kafka.go` (franz-go).

## Setup

```bash
curl -s -X POST http://127.0.0.1:8080/v1/destinations \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "events-kafka",
    "destination_type": "kafka",
    "target_config": {
      "brokers": "kafka-1:9092,kafka-2:9092",
      "topic": "pf.events.{{event_type}}"
    },
    "timeout_ms": 8000,
    "retry_policy": {"max_attempts": 6, "base_delay_ms": 1000, "max_delay_ms": 60000}
  }'
```

SASL: `"username"`, `"password"`, `"mechanism"` (`plain` default, also
`scram-sha-256` / `scram-sha-512`). An unknown mechanism is a permanent
config error, not a retry.

## Payload shaping

- Template variables in `topic` render per delivery from `event_type`, top-level
  string fields of the (transformed) payload — **and note**: `{{event_id}}`
  resolves to the **delivery id**, not the event id, in the messaging
  connectors (nats/kafka/rabbitmq call `SubjectVars` with `DeliveryID`).
  If you want the event id inside the record, put it in the payload with a
  transform `set` op; it arrives as `X-PayloadFox-Event-ID` in record
  headers either way.
- Destination `headers` become Kafka record headers; the executor also always
  adds `X-PayloadFox-Event-ID` and `X-PayloadFox-Delivery-ID`.
- Naming: one topic per event type (`pf.events.{{event_type}}`) keeps
  schema evolution per-type; a flat topic (`pf.events`) keeps partition
  ordering simple. Pick one convention per environment and stick to it —
  topic sprawl is the usual regret.
- Topic creation is the **broker's** problem: PayloadFox never administers.
  With `auto.create.topics.enable=false` (recommended in prod), create topics
  ahead of the event types you route.

## Retry tuning

- A produce failure always surfaces as **retryable** (franz-go errors are not
  classified). Authorization problems or a non-existent topic therefore burn
  your whole `max_attempts` before DLQing — keep Kafka's `max_attempts`
  smaller than the webhook default (6 is a sane start) so misconfigurations
  die fast and loudly in the DLQ.
- `AllIsr` means a single under-replicated partition stalls the produce until
  `timeout_ms`. For append-only analytics with a healthy cluster: 8 s
  timeout, base delay 1 s. For event-sourced streams behind the same LB:
  3–5 s so a dead broker costs the worker less wall-clock.
- The connection is cached for the process lifetime keyed on
  `brokers+username+mechanism` — changing the DSN list forces a new client,
  but see the password gotcha below.

## Gotchas

- **Password edits don't take effect live**: the client cache key excludes
  the SASL password. After rotating a Kafka password, restart the worker (or
  change the username/brokers too) or deliveries keep the stale client.
- `brokers` is a comma-separated seed list, not a bootstrap alias — DNS names
  must resolve **from the worker**, and private brokers need a tunnel or
  `PF_ALLOW_PRIVATE=true` (unlike `http`, Kafka does not run the SSRF guard;
  it's a direct broker dial).
- Produce is synchronous per delivery: Kafka throughput per worker tick caps
  at the 50-claim batch; don't point a firehose source at a high-`timeout_ms`
  destination.
- No `key` field: records are unkeyed, so per-partition ordering follows
  the broker's round-robin, not your entity ids. Key by entity if you need
  that today? Not supported yet — vote via an issue.
