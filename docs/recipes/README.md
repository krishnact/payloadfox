# Connector recipes

Copy-pasteable, end-to-end recipes per destination: how to create it, shape
payloads for it, tune its retries, and which footguns the code actually has.
Every claim here is verified against `internal/connector/`,
`internal/delivery/` and `apps/api/` as of the commit that added this page.

Shared assumptions for all recipes:

- API at `http://127.0.0.1:8080` (adjust for your install).
- Management calls authenticate with an environment-scoped key:
  `-H "Authorization: Bearer <api-key>"` (Settings → API Keys in the
  dashboard). Source keys ingest; they do not manage.
- Delivery is **at-least-once**. Replays reuse the stored delivery row.
- Worker loop (as of today): every 2 s it claims up to 50 due deliveries and
  executes them **one by one** per worker process. A destination's
  `timeout_ms` is your throughput brake: 10 s timeouts on a dead endpoint
  cost 10 s of pipeline each. Run more worker replicas to scale out.
- `rate_limit_config` on destinations is accepted and stored by the API but
  **not enforced anywhere in the delivery path yet**. Do not size plans
  around it. The real pacing levers are `timeout_ms`, `retry_policy`, and
  worker count.
- Retriability (all HTTP-ish connectors): `2xx` succeeds; `408`, `429`,
  `5xx` and network errors retry; every other status (including `3xx`) fails
  permanently to the DLQ. Stranded `inflight` rows reaper back after
  `StaleLease` = 5 minutes.
- Retry math: `base_delay_ms * 2^failures` capped at `max_delay_ms`, then
  jittered ±20 %; a `Retry-After` response overrides the computed delay
  (still capped at `max_delay_ms`). Defaults: 10 attempts, 5 s base, 1 h cap.

Index:

- [http](http.md) — webhooks and generic JSON sinks
- [kafka](kafka.md)
- [nats](nats.md)
- [rabbitmq](rabbitmq.md)
- [slack](slack.md)

To be added (same page shape, pick one up as a
[good first issue](https://github.com/stacklab-cs/payloadfox/issues?q=label%3A%22good+first+issue%22)):
redis, tunnel, mqtt, postgres, mysql, mongo, s3/minio, sqs, pubsub, discord,
email.
