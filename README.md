# PayloadFox

**Connect everything, route anywhere.** PayloadFox is a universal event
gateway: receive webhooks and business events on durable, idempotent
ingestion endpoints, then fan them out to 15 destination types with retries,
dead-lettering, per-destination isolation, and full observability —
including events that have to reach **private networks**, via the
outbound-only tunnel agent.

Think Hookdeck / Svix / Kong-events — except PayloadFox delivers *into* your
VPC and homelab without a single inbound port, and you can run the whole
thing on your own hardware.

## Features

- **Durable ingestion** — every event is persisted (outbox pattern) before
  `202 Accepted`; idempotency via `Idempotency-Key` or `(source,
  external_event_id)`, duplicates return the original `event_id`.
- **17 destination connectors** — HTTP, tunnel, Redis Streams, Slack, NATS,
  Kafka, Postgres, MySQL, MongoDB, RabbitMQ, MQTT, Email (SMTP), Discord,
  S3/MinIO, Amazon SQS, Google Pub/Sub — configuration reference in
  [docs/connectors.md](docs/connectors.md), per-connector recipes in
  [docs/recipes/](docs/recipes/).
  Unknown types fail permanently, destinations fail independently.
- **At-least-once delivery** — exponential backoff + jitter retries,
  configurable max attempts/duration, dead-letter queue, and manual replay
  (single, batch, time-range, filter).
- **Routing & transformation** — condition-based routes (equals/regex/in/…),
  fan-out modes `parallel` and `sequential` (ordered, a permanent failure
  cancels the rest; `load_balanced` is not implemented and is rejected by the
  API), payload transforms (redact, rename, header mapping), dry-run testing.
- **Workflows** — visual builder with filter/transform/delay/deliver steps,
  draft → publish → version → rollback, execution history.
- **Tunnel agent** — bootstrap token → mTLS client cert from your instance's
  private CA → outbound-only stream; services are reachable only through an
  explicit alias allowlist. The worker never dials private IPs directly
  (SSRF guard).
- **Multi-tenant** — organization → project → environment → sources,
  destinations, routes. Every query and job is tenant-scoped.
- **Auth** — bcrypt users with dashboard sessions, scoped API keys
  (SHA-256 hashed, shown once), invite flow.
- **Observability** — events & deliveries explorers with per-attempt detail,
  correlation across the pipeline, usage metering.
- **Retention** — per-table, safe by construction: live deliveries and
  unpublished outbox rows are never deleted; the scheduler sweeps
  automatically.
- **Dashboard** — SvelteKit web app covering every operation above.
- **Billing** — the cloud edition supports Stripe (international, USD) and
  Doku (Indonesia, IDR) hosted checkouts, activated via signed webhooks.
- **SDKs** — Go, Node, PHP, Python.
- **No phone-home, no telemetry** — a self-hosted instance talks only to
  what you configure.

## Quickstart (Docker — everything included)

Prereqs: Docker with Compose v2.

```bash
git clone https://github.com/stacklab-cs/payloadfox && cd payloadfox
docker compose up -d --build
#  dashboard  →  http://localhost:3000   (sign up; an org + project + env are bootstrapped)
#  api        →  http://localhost:8080   (/healthz, /readyz)
#  tunnel     →  localhost:8443          (agents dial this)
```

Postgres, Redis, migrations, api, worker, scheduler and the dashboard all
come up together. Send your first event:

```bash
curl -X POST http://127.0.0.1:8080/v1/sources/<endpoint_key>/events \
  -H 'Content-Type: application/json' \
  -H 'X-PayloadFox-Event-Type: payment.settlement' \
  -H 'Idempotency-Key: pay-1' \
  -d '{"order_id":"ORDER-123"}'
# → 202 {"success":true,"event_id":"…","status":"accepted",…}
```

(`<endpoint_key>` comes from the dashboard: Sources → your source.)

## Quickstart (dev, no Docker for the app)

Prereqs: Go 1.27+, Node 24+, Docker (for infra).

```bash
cp .env.example .env          # defaults match the compose infra below
docker compose up -d postgres redis
make migrate-up               # applies migrations/*.up.sql in order
make run-api                  # :8080
make run-worker               # outbox → routes → deliveries → destinations
make run-scheduler            # retention sweeps (runs once at boot, then daily)
cd apps/web && npm install && npm run dev   # :5173
```

## Editions

| | **Self-hosted (this repo, default)** | **payloadfox.com (managed)** |
|---|---|---|
| Gateway, connectors, tunnel, workflows, dashboard | everything | everything |
| Event quotas / plan enforcement | **none — unlimited** | Stripe- and Doku-backed plans |
| Ops (scaling, backups, upgrades, support) | you | us |

`EDITION=oss` is the default and has no code-level caps, expiry, or
telemetry. `EDITION=cloud` (what payloadfox.com runs) enables monthly
event-quota enforcement at ingest (`429` when spent) and the
plan/subscription endpoints; a self-hosted operator can turn it on too,
e.g. to meter internal teams.

## Architecture

```
sources ─HTTP─▶ api ─▶ events+outbox (Postgres) ─▶ worker ─▶ Redis streams
                                                        │
                       destinations ◀── connectors ─────┘   (http, kafka,
                       ▲                                     slack, s3, …)
                       └── tunnel gateway (mTLS :8443) ◀── tunnel agent
                           (outbound stream into private networks)
```

- `apps/api` — management + ingestion HTTP server (also serves bootstrap
  tokens for agents)
- `apps/worker` — outbox dispatcher, delivery executor (retry/DLQ),
  workflow engine, tunnel mTLS gateway
- `apps/scheduler` — retention enforcement
- `apps/web` — SvelteKit dashboard
- `agents/tunnel` — the tunnel agent (run it inside the private network)
- `internal/` — ingestion, routing, delivery, connector, tunnel, workflow,
  transformation, auth, tenant, metering, billing, config, db
- `packages/sdk-{go,node,php,python}` — client SDKs
- `migrations/` — ordered SQL migrations (up/down, no ORM magic)
- `deployments/` — Dockerfiles, docker-compose, Swarm stack, retention SQL
- `docs/` — TDD (technical design), OpenAPI spec, connector config
  (`connectors.md`) and recipes (`recipes/`)

## Notes & guarantees

- Delivery is **at-least-once**; duplicates return the stored `event_id`.
- Observability: `GET /v1/events`, `GET /v1/deliveries`,
  `GET /v1/deliveries/{id}/attempts`; replay via
  `POST /v1/deliveries/{id}/replay` and `POST /v1/deliveries/replay`
  (terminal states only: `dead_letter`, `succeeded`).
- Monitoring: set `PF_METRICS_TOKEN` to expose a Prometheus scrape endpoint
  at `GET /metrics` (deliveries by status, events ingested, outbox depth);
  without the token the endpoint answers 404 and nothing is exposed.
- Retention windows are env-driven (`EVENTS_DAYS`, `ATTEMPTS_DAYS`,
  `OUTBOX_DAYS`, `AUDIT_DAYS`); live deliveries and unpublished outbox
  rows are never deleted.
- Secrets: API keys and source/destination credentials are hashed or
  encrypted at rest and shown once at creation.
- Private IPs are never dialed directly by the worker — private targets
  must go through a registered tunnel agent (`PF_ALLOW_PRIVATE=true` is an
  explicit escape hatch for trusted networks only).

## Development

```bash
make test        # go test ./...   (connector tests use stub servers; a few
                 # gate live brokers behind *_TEST_* env vars)
make test-web    # dashboard unit tests
make vet && gofmt -l .
```

Contribution guidelines: [CONTRIBUTING.md](CONTRIBUTING.md) ·
Security issues: [SECURITY.md](SECURITY.md) ·
Changelog: [CHANGELOG.md](CHANGELOG.md)

## SDKs

```bash
# Go
go get github.com/stacklab-cs/payloadfox/packages/sdk-go
# Node
npm install payloadfox
# Python
pip install payloadfox
# PHP
composer require stacklab/payloadfox
```

All four SDKs live in [`packages/`](packages/) with the same API surface.

## License

Apache License 2.0 — see [LICENSE](LICENSE). SDKs are licensed the same way.
