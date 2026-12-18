# Recipe: HTTP destination (webhooks)

The default connector: one signed-by-nothing `POST` of the delivery JSON per
event. Everything below holds for any webhook receiver; examples use a
payment gateway.

## Setup

```bash
curl -s -X POST http://127.0.0.1:8080/v1/destinations \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "payments-webhook",
    "destination_type": "http",
    "target_config": {"url": "https://hooks.example.com/payloadfox"},
    "headers": {"X-Partner": "acme"},
    "timeout_ms": 5000,
    "retry_policy": {"max_attempts": 12, "base_delay_ms": 2000, "max_delay_ms": 600000}
  }'
```

The response carries the destination's `dst_…` public key. Route events to it:

```bash
curl -s -X POST http://127.0.0.1:8080/v1/routes \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "name": "paid-to-webhook",
    "source": "orders",
    "destinations": ["dst_…"],
    "match_mode": "all_matching",
    "conditions": [{"field": "event_type", "operator": "equals", "value": "order.paid"}]
  }'
```

`source` accepts the endpoint key, the `src_…` public key, or the id;
`destinations` accepts ids or `dst_…` keys.

## What the receiver actually gets

Verified against `internal/connector/http.go` + `internal/delivery/execute.go`:

- Body: the stored raw payload, after the destination's `transform_config`
  (see below). Never the event envelope.
- `Content-Type: application/json` — a destination header named
  `Content-Type` overrides it (headers are applied after the default).
- Always present, added by the executor: `X-PayloadFox-Event-ID` and
  `X-PayloadFox-Delivery-ID`. Key on these for idempotency: PayloadFox is
  at-least-once, and a retry carries the **same delivery id**, while a batch
  replay reuses the delivery row.
- `auth_config: {"type":"bearer","token":"…"}` on the destination adds
  `Authorization: Bearer <token>` — the http sender reads the dedicated
  `auth_config` column, not `target_config`. No other auth is supported
  for `http`.
- Redirects are never followed: a 301/302 answer is a **permanent** failure,
  not a retry. Point the url at the final endpoint.

## Payload shaping

Two layers, both run before the send; transform output is what templating and
the body carry:

```bash
curl -s -X PATCH http://127.0.0.1:8080/v1/destinations/dst_… \
  -H "Authorization: Bearer $PF_KEY" -H 'Content-Type: application/json' \
  -d '{
    "transform_config": [
      {"op": "redact", "fields": ["card_number", "customer.email"]},
      {"op": "rename", "from": "order_id", "to": "reference"},
      {"op": "set", "field": "source", "value": "payloadfox"},
      {"op": "header", "name": "X-Order-Ref", "value": "{{order_id}}"}
    ]
  }'
```

- `redact` removes fields; `rename` moves one; `set` adds/overwrites;
  `header` maps a payload field (with `{{…}}` interpolation over top-level
  string fields) into a request header. Transform-mapped headers **overwrite**
  same-named destination headers.
- A failing op (missing `rename` source, invalid config) kills the delivery
  permanently — no half-shaped body is ever sent. Expect it in the DLQ with a
  `transform:` error.

## Retry tuning

`timeout_ms` is the first knob: the worker executes deliveries one at a
time, so a hung endpoint burns the whole timeout out of the pipeline. Webhook
receivers behind the same LB as you: 3–5 s. Anything you control that must
never be double-applied: 1–2 s.

Three verified-in-code shapes:

| Case | retry_policy | Why |
|---|---|---|
| Payment webhook (must arrive) | `{"max_attempts":12,"base_delay_ms":2000,"max_delay_ms":600000}` | ~11 minutes of aggressive retries before the long tail; honors `Retry-After` |
| Analytics sink (cheap, droppable) | `{"max_attempts":2,"base_delay_ms":500,"max_delay_ms":1000}` | fail fast to DLQ, replay later in batch |
| Third-party with quota | leave defaults `{"max_attempts":10}` | 5 s base doubling + ±20 % jitter spreads lockstep; `429` + `Retry-After` respected |

## Gotchas

- Private/reserved IPs (127/8, 10/8, 169.254/16, …) are refused by the SSRF
  guard **permanently** — not retried. For internal services create a
  `tunnel` destination and register an agent, or set `PF_ALLOW_PRIVATE=true`
  on the worker on networks you own.
- `401/403/404` are dead-letter, not retry: fix the url/token, then batch
  replay (`POST /v1/deliveries/replay`, `dead_letter` only).
- The receiver's response body is not stored; attempts record status code,
  latency and error text only.
- Per-destination isolation exists at resolution level (one bad destination
  DLQs its own deliveries) but a slow destination still consumes worker
  wall-clock; see the timeout advice above.
