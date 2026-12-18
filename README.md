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
  `202 Accepted`; the ingest endpoint accepts **any HTTP method** (restrictable
  per source), falls back to query/form fields for bodyless requests, checks
  optional caller auth (shared header secret, Bearer, Basic), and verifies
  provider signatures (HMAC-SHA256/512, **Midtrans** SHA512 `signature_key`)
  before parsing JSON. Idempotency via `Idempotency-Key` or `(source,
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
- **Workflows** — n8n-style node graph builder (drag nodes, drag ports to
  connect, fan-out and fan-in, switch branches, filter/transform/delay/deliver
  nodes, interactive forms) with draft → publish → version → rollback and
  execution history. Legacy linear step definitions remain supported.
- **Tunnel agent** — bootstrap token → mTLS client cert from your instance's
  private CA → outbound-only stream; services are reachable only through an
  explicit alias allowlist. The worker never dials private IPs directly
  (SSRF guard).
- **Multi-tenant** — organization → project → environment → sources,
  destinations, routes. Every query and job is tenant-scoped.
- **Interactive dashboard** — full-width Phone Exchange UI with light/dark
  themes, per-product destination forms (no raw JSON), searchable pickers,
  condition & transform builders, a live source → route → destination flow
  board, and an interactive per-destination payload transform editor.
- **Auth** — bcrypt users with dashboard sessions, scoped API keys
  (SHA-256 hashed, shown once), invite flow with shareable links and optional
  per-organization SMTP so invites are emailed automatically (configured in
  Settings → Email delivery, with a test-email button).
- **Observability** — events & deliveries explorers with per-attempt detail,
  correlation across the pipeline, usage metering.
- **Retention** — per-table, safe by construction: live deliveries and
  unpublished outbox rows are never deleted; the scheduler sweeps
  automatically.
- **Dashboard** — SvelteKit web app covering every operation above.
- **Billing** — the cloud edition supports Stripe (international, USD) and
  Doku (Indonesia, IDR) hosted checkouts, activated via signed webhooks.
- **SDKs** — Go, Node, PHP, Python.
- **Tunnel agent image** — `deployments/docker/Dockerfile.agent` builds a
  standalone agent image; release tags also publish
  `ghcr.io/stacklab-cs/payloadfox-agent`. The core image already bundles
  `/tunnel-agent` as an entrypoint. The Tunnel agents page generates copyable
  `docker run` commands with the right server URL and registration token.
- **Credential protection** — destination credentials (`target_config`,
  `auth_config`, `headers`), source auth/signature secrets, and SMTP passwords
  are encrypted at rest with AES-256-GCM (`PF_ENCRYPTION_KEY` or auto-created
  `PF_ENCRYPTION_KEY_FILE`; legacy plaintext rows are encrypted on startup).
  API responses mask saved secrets; source endpoint keys are encrypted with a
  SHA-256 blind index for URL lookup. Sessions, API keys, invites, and tunnel
  registration tokens are stored only as SHA-256 hashes.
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

### Cloud / managed deployment checklist

1. Apply migrations (`docker compose run --rm migrate` locally, or
   `make migrate-up` / a one-shot job on Swarm) — migrations `000013`
   (source methods) and `000014` (SMTP settings) are additive and idempotent.
2. Set `EDITION=cloud`, `COOKIE_SECURE=true`, production `ALLOWED_ORIGINS`
   (dashboard origin **first**), `PUBLIC_API_URL`, and `TUNNEL_PUBLIC_ADDR`.
3. Provide billing secrets: `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`,
   `DOKU_MERCHANT_CODE`, `DOKU_SECRET_KEY` (all wired through
   `docker-compose.yml`; Swarm stack uses `_FILE` secrets). Stripe price ids
   and Doku IDR prices live on `plans` rows.
4. Optional: `PF_METRICS_TOKEN` enables the Prometheus `GET /metrics` endpoint.
5. Back up the encryption master key (`pf-data:/pfdata/encryption.key` in
   compose, `/pfca/encryption.key` in Swarm, or your KMS/Vault secret); without
   it stored credentials cannot be decrypted.
6. Run behind a TLS reverse proxy that forwards `X-Forwarded-Proto`/`-Host`
   (used for billing webhook return URLs). The Swarm stack expects an external
   managed Postgres (`database_url` secret) and manual migrations.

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
