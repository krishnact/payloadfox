# Changelog

All notable changes to PayloadFox are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
