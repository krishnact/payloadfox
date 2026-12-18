# Changelog

All notable changes to PayloadFox are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Credential encryption at rest: AES-256-GCM envelope encryption
  (`internal/secrets`) for destination `target_config`/`auth_config`/`headers`,
  source `auth_config`/`signature_config`/`endpoint_key` (blind-index hash
  lookup), and organization SMTP config; startup backfill migration encrypts
  legacy plaintext rows (migration `000015`). API responses mask saved secrets
  and PATCH preserves unchanged masked fields.

- Workflow live test trace: per-node input/output/status/detail from the dry-run
  API (`trace`, `active_edges`), animated node/edge flow on the canvas, node
  data peeks, Config/Data inspector tabs with copyable JSON, and a clickable
  trace strip below the canvas.
- Design-system dropdown (`SelectMenu`) replacing every native `<select>` in
  the dashboard and builder, alongside the existing searchable `SearchSelect`.

- Any-method webhook ingress (GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS) with
  optional per-source `allowed_methods`, query/form/plain-text body fallback,
  and enforced source `auth_config` (shared header secret, Bearer, Basic).
- Source config presets in the dashboard for Midtrans (`signature_key` SHA512,
  no header auth), open webhooks, and HMAC-signed webhooks.
- Interactive destination product picker and per-connector configuration forms
  (all 17 types) with headers, auth, retry, timeout, transform editor, and
  real test sends; tunnel destinations can now be created from the API/UI.
- Graph workflow builder: node/edge DAG execution (fan-out, fan-in, switch
  branches, filters, transforms, delays), drag-and-drop canvas with port
  connections, interactive node inspector, and legacy linear step support.
- Live routing board on Overview (sources → routes → destinations with hosts,
  expandable nodes and configure links) and searchable source/destination
  pickers with drag-to-reorder on Routes.
- Per-organization SMTP settings (`GET/PUT /v1/settings/email`,
  `POST /v1/settings/email/test`) and invite emails through that SMTP with
  shareable-link fallback.
- Tunnel agent install commands (dedicated `payloadfox-agent` image,
  `Dockerfile.agent`, release workflow publish) and `GET /v1/tunnels/services`.
- Light/dark theme toggle, full-width dashboard layout, icon set for all
  connectors/sources/workflow nodes, and mobile navigation menu.
- Cloud deployment wiring for Stripe/Doku/metrics secrets in compose + Swarm
  manifests, migrations `000013` and `000014`.

- `sqs` destination connector: SigV4-signed SendMessage via the Query API
  (shared signer extracted from `s3`), FIFO attributes, LocalStack endpoint
  override; migrations 000011.
- `pubsub` destination connector: REST publish with hand-rolled service
  account JWT auth (no new deps), `PUBSUB_EMULATOR_HOST` support;
  migration 000012.
- Prometheus `GET /metrics` on the API (deliveries by status, events
  ingested, outbox depth), gated behind `PF_METRICS_TOKEN`; 404 when unset.
- Marketing i18n (EN + ID) with cookie/Accept-Language locale resolution,
  SSR-correct `<html lang>`, language toggle, and key-parity tests.
- `docs/recipes/`: per-connector recipes (http, kafka, nats, rabbitmq,
  slack) with code-verified setup, shaping, retry tunes, and gotchas.

### Fixed

- `docs/connectors.md`: templating exposes top-level payload fields
  (`{{order_id}}`, no `payload.` prefix existed); http bearer auth is read
  from `auth_config`, not `target_config`.

## [0.1.1] - 2026-12-18

### Added

- PHP SDK is now installable via Composer (`stacklab/payloadfox`) — root
  `composer.json` package entry plus `export-ignore` rules so the dist ships
  only the PHP SDK from this monorepo.

### Changed

- Python SDK published to PyPI (`payloadfox`); workflow `pypi` job now uses
  `PYPI_TOKEN` (switch to trusted publishing after token rotation).

## [0.1.0] - 2026-12-18

Initial open-source release.

### Added

- Universal event gateway: durable, idempotent ingestion (outbox pattern),
  at-least-once delivery with per-destination isolation.
- 15 destination connectors: HTTP, tunnel, Redis Streams, Slack, NATS,
  Kafka, Postgres, MySQL, MongoDB, RabbitMQ, MQTT, Email (SMTP), Discord,
  S3/MinIO.
- Routing engine: condition matching, dry-run testing, enable/disable.
- Payload transformation: redact/rename/header mapping.
- Workflows: visual builder (filter/transform/delay/deliver), versions,
  draft/publish/rollback, executions.
- Retry with exponential backoff + jitter, dead-letter queue, replay
  (single/batch/time-range).
- Tunnel agent: outbound-only mTLS stream into private networks, private CA,
  single-use bootstrap tokens, service-alias allowlist, SSRF guard.
- Multi-tenancy (organization → project → environment), bcrypt user auth
  with dashboard sessions, scoped API keys (hashed, shown once), invites.
- SvelteKit dashboard: overview, sources, destinations, routes, workflows,
  events & deliveries explorer, tunnel agents, API keys, usage, settings.
- Usage metering, per-table retention enforcement with a scheduler service.
- SDKs: Go, Node, PHP, Python.
- Docker Compose full-stack deployment, Docker Swarm stack, CI (Go/web/SDK/
  migrations/docker/e2e smoke).

[Unreleased]: https://github.com/stacklab-cs/payloadfox/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/stacklab-cs/payloadfox/releases/tag/v0.1.1
[0.1.0]: https://github.com/stacklab-cs/payloadfox/releases/tag/v0.1.0
