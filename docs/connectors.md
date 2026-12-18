# Destination connectors

Each destination has a `destination_type` and a `target_config` JSON object.
Credentials inside `target_config`, `auth_config` and `headers` (tokens, DSNs,
passwords, webhook URLs, service-account keys) are encrypted at rest with
AES-256-GCM (master key from `PF_ENCRYPTION_KEY` / `PF_ENCRYPTION_KEY_FILE`).
API responses mask saved secret fields as `••••••••`; sending the placeholder
or leaving a field blank on PATCH keeps the stored secret. Source auth/
signature secrets and organization SMTP passwords use the same encryption.

Templates: string values that support `{{...}}` templating are noted below.
Available variables include `{{event_type}}`, `{{event_id}}`, and top-level
string fields of the payload (e.g. an `{"order_id": "…","status":"paid"}`
body exposes `{{order_id}}` and `{{status}}`), rendered per delivery.

| Type | `target_config` | Semantics |
|---|---|---|
| `http` (default) | `url` (required); optional Bearer via `auth_config`: `{type: "bearer", token}` | POST JSON; custom headers from the destination; no redirects (blocked by policy); honors `Retry-After`; SSRF guard: private IPs require a tunnel. |
| `tunnel` | `service` — tunnel agent service alias | Sends through a registered agent's mTLS stream to a private HTTP service. Same status semantics as `http`. |
| `redis` | `addr`, `stream`, optional `username`, `password`, `db`, `maxlen` | `XADD` into a Redis Stream; `maxlen` applies `MAXLEN ~`. |
| `slack` | `webhook_url` | Incoming-webhook POST; event JSON in the payload. |
| `discord` | `webhook_url`, optional `content` (template), `username` | Webhook message; `content` template overrides raw JSON body. |
| `nats` | `url`, `subject` (template, e.g. `events.{{event_type}}`), optional `username`/`password`/`token` | One JetStream-less publish per delivery; subject templating per event type. |
| `kafka` | `brokers`, `topic` (template), optional `username`/`password`/`mechanism` (`plain`\|`scram`) | Producer send with `AllIsr` acks; topic templating per event type; SASL plain/scram. |
| `rabbitmq` | `url`, `exchange`, `routing_key` (template), optional `declare_queue` | Publish; auto-declares the queue/binding when enabled. |
| `mqtt` | `url`, `topic` (template), optional `auth`, `qos` (0/1/2, default 1), `retained` | QoS 1 default; retained off. |
| `postgres` | `conn` (DSN), `schema`, `table` | Fixed-schema row insert (`id`, `event_type`, `payload`, `received_at`). |
| `mysql` | `dsn`, `table` | Fixed-schema row insert; idempotent upsert on event id. |
| `mongo` | `uri`, `db`, `collection` | Upsert a document keyed by event id — replays stay idempotent. |
| `email` | `host`, `port`, `encryption` (`tls`\|`starttls`\|`none`), `from`, `to`, optional `username`/`password`, `subject` (template) | SMTP send; payload JSON in the body. |
| `s3` / `minio` | `endpoint` (optional for AWS), `bucket`, `access_key_id`, `secret_access_key`, `key` (template) | SigV4 `PUT Object`; object key templating. |
| `sqs` | `queue_url`, `access_key_id`, `secret_access_key`, optional `region`, `endpoint` (LocalStack etc.), `message_group_id` / `message_deduplication_id` (templates, FIFO queues) | SigV4-signed `SendMessage` Query API POST; the delivery JSON is the message body; SQS throttling/internal codes retry, others dead-letter. |
| `pubsub` | `project`, `topic` (template), `credentials_json` (service-account key) | REST `topics:publish`, message data base64; OAuth2 JWT-assertion auth (hand-rolled, no SDK); `PUBSUB_EMULATOR_HOST` switches to the plain-HTTP emulator. |

Unknown types fail permanently (never retried). Stranded `inflight`
deliveries are reaped back to retry after 5 minutes.

## Retriability

All connectors funnel HTTP-level results through a shared classifier:
`2xx` succeeds; `408`, `429`, `5xx` and network errors retry (honoring
`Retry-After` when present); other `4xx` fail permanently to the DLQ.

## Recipes

Copy-paste setup, payload shaping and retry tuning per connector — with the
footguns verified in code — live in [docs/recipes/](recipes/):
[http](recipes/http.md) · [kafka](recipes/kafka.md) · [nats](recipes/nats.md) ·
[rabbitmq](recipes/rabbitmq.md) · [slack](recipes/slack.md).

## Adding a connector

See [CONTRIBUTING.md](../CONTRIBUTING.md#adding-a-destination-connector).
