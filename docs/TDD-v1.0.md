# Technical Design Document — PayloadFox v1.0

**Status:** Implementation draft derived from PRD v1.0
**Stack:** Go (API + worker + scheduler + agent), SvelteKit,
PostgreSQL 17, Redis Streams, S3/MinIO, mTLS tunnel (JSON-over-TLS protocol), Traefik, Docker Swarm
**Local development:** Uses the docker-compose stack (see README).
**Related documents:** `docs/api/openapi-v1.yaml`, `migrations/` (ordered SQL)

## 1. Architecture

Modular monolith in Go first; worker/scheduler can be split out as load dictates.
Ingestion and management API are stateless; PostgreSQL is the source of truth;
Redis Streams is only job transport, never the sole durable copy.

```
Source --> Traefik --> API (ingestion) --> PostgreSQL (events + outbox, 1 transaction)
                              | 202 after durable persist
Outbox dispatcher --> Redis Streams --> Event processor --> Routing
                                                           |--> Delivery workers --> HTTP / Tunnel / DLQ
                                                           |--> Retry scheduler --> Redis Streams (delayed)
Tunnel agent ==(outbound TLS 443, gRPC stream + mTLS)==> Tunnel control plane
Dashboard / SDK --> Management API (resource + tenant scoped)
```

Go modules (`internal/`): `identity`, `organization`, `project`, `source`,
`ingestion`, `event`, `normalization`, `schema`, `destination`, `routing`,
`transformation` (MVP: visual mapping/JSON only), `delivery`, `retry`,
`deadletter`, `tunnel`, `connector` (MVP: HTTP + tunnel), `observability`,
`metering`, `billing`, `notification`, `audit`.

## 2. Event lifecycle (PRD §7.5)

1. Source POSTs to `/v1/sources/{key}/events`.
2. Gateway: authenticate source → verify signature (over the intact raw body, unmodified).
3. Rate limit + size validation + idempotency lookup.
4. One DB transaction: insert `events` (raw + normalized envelope) + insert `outbox_events`.
5. Return `202 {success, event_id, status: accepted, received_at}`.
6. Outbox dispatcher publishes to Redis Streams, marks `published_at`.
7. Processor: resolve matching routes (dedupe per event-route-destination).
8. Create `deliveries` (one per event-route-destination) → workers send in parallel.
9. Every attempt is recorded in `delivery_attempts`; on failure → retry scheduler;
   retries exhausted → DLQ. Replay is always explicit and uses the original payload by default.

## 3. Queue & outbox design

- `outbox_events(aggregate_type, aggregate_id, event_type, payload, published_at)`.
  Dispatcher polls rows with `published_at IS NULL` (`FOR UPDATE SKIP LOCKED`), publishes
  to Redis Stream `pf:events`, then sets `published_at`. A crash before publish leaves
  the row unpublished → it gets republished; consumers must be idempotent.
- Streams: `pf:events` (processor), `pf:deliveries` (delivery workers),
  `pf:retries` (scheduler, delayed via time-based scores). One consumer group per role.
- Backpressure: bound worker prefetch, rate limit per destination, quota per tenant;
  queue depth + worker utilization are the scaling metrics.
- A worker restart must never lose jobs that have already been persisted (PRD acceptance).

## 4. Data model & ERD

```
organizations 1--* projects 1--* environments 1--* sources
                                              1--* destinations
                                              1--* routes 1--* route_destinations *--1 destinations
                                              1--* events 1--* deliveries 1--* delivery_attempts
events 1--* outbox_events (via aggregate_id)
organizations 1--* tunnel_agents 1--* tunnel_services
organizations 1--* api_keys | audit_logs | usage_records | billing_subscriptions
```

Key decisions:

- PK is `UUID` (`gen_random_uuid()` in the DB; UUIDv7 from the application when available).
  Public keys (`src_`, `dst_`, `evt_`, `agt_`) are separate columns, not PKs.
- `events`: `raw_payload JSONB` for small payloads + `raw_payload_reference TEXT`
  (MinIO/S3 URI) for large payloads; `normalized_payload JSONB` is a CloudEvents-style
  envelope + tenancy metadata (`tenantid`, `projectid`, `environment`).
- Idempotency: `UNIQUE(source_id, external_event_id)` when the provider supplies an ID;
  the `Idempotency-Key` header maps to `external_event_id`; payload fingerprint is only an
  optional fallback (two payments can be identical).
- `route_destinations(execution_order, is_enabled)` + dedupe via
  `UNIQUE(event_id, route_id, destination_id)` on `deliveries`.
- Composite tenant-time indexes: `(environment_id, received_at)`,
  `(destination_id, created_at)`, `(status, next_attempt_at)`.
- Per-table retention (event metadata, payload, attempts, response body, audit)
  follows the plan; expired payloads cannot be replayed — the dashboard explains this.
- Time partitioning for `events`/`delivery_attempts` at high volume (Growth phase).

## 5. Ingestion & normalization

- The raw body is stored intact before signature verification; normalization never alters
  the raw payload. Canonical envelope: `specversion, id, source, type, subject, time,
  datacontract, datacontenttype, tenantid, projectid, environment, data`.
- Provider presets (Midtrans for MVP, then Xendit/Stripe/etc.): signature verification,
  event type extraction, payload validation, sample payloads — without modifying the payload.
- Duplicates: check `(source_id, external_event_id)` first; fingerprint is only a
  configurable fallback. Duplicate responses still return `202` with the same `event_id`.
- Full API contract in `docs/api/openapi-v1.yaml`.

## 6. Routing & delivery

- MVP model: fan-out + conditional + filter; all matching routes are processed
  with dedupe. Fan-out modes (`routes.destination_mode`): `parallel` (default)
  and `sequential` are executed — sequential creates all deliveries but
  ClaimDue releases them one at a time in `route_destinations.execution_order`
  once earlier siblings succeeded, and a permanent failure (dead_letter)
  cancels the not-yet-run tail (`cancelled`). `load_balanced` is reserved by
  the schema but unimplemented: the API rejects it at create/patch, and legacy
  rows surface as visible dead_letter deliveries instead of being skipped.
  Operators: equals, not-equals, gt, lt, contains,
  startsWith, endsWith, exists, in, regex, AND/OR/NOT via JSONPath/expression.
- At-least-once delivery: `stable event_id + delivery_id + idempotency_key`.
  HTTP classification: 2xx success; 3xx failure by default (except with an explicit and
  re-validated redirect policy); 408/429/5xx retry (429 honors `Retry-After`); other 4xx
  permanent failure.
- Default retry: initial delay 5 s, exponential backoff + jitter, max 10 attempts /
  configurable duration. Retry state persists in `deliveries.next_attempt_at`.
- DLQ: retries exhausted → DLQ status, payload remains accessible per retention, manual
  replay per delivery / batch / time range / filter; original payload by default.
- Parallel mode: one failing destination does not block the others (independent deliveries).
  Sequential mode is deliberately ordered: later destinations wait for earlier successes and
  are cancelled when one fails permanently.

## 7. Tunnel agent (primary differentiator)

Flow: user creates a tunnel → one-time/short-lived registration token → agent
(`docker run -e PAYLOADFOX_AGENT_TOKEN=... payloadfox/agent`) opens an outbound
TLS 443 connection → authenticates → mTLS certificate/credentials issued → persistent
gRPC stream → heartbeat + auto-reconnect → receives scoped delivery commands → forwards
to the local service alias → returns status/response metadata.

- `tunnel_services(service_alias → target_address)` + `access_policy` allowlist.
  The agent may ONLY access registered aliases; arbitrary TCP is prohibited in the MVP.
- Per-tenant isolation; certificates can be revoked; revoked credentials = reconnect refused.
- Reverse connectivity: local app → agent → cloud → router (no inbound port).
- Limits: request size limit, bandwidth/transfer quota, agent version + logs observable.

## 8. Network security (SSRF & tenant)

- Public workers must NOT directly access loopback/link-local/metadata IPs;
  private targets are reachable only via registered tunnel agents.
- Validate URL → resolve DNS → validate the resolved IP; mitigate DNS rebinding;
  redirects disabled by default; TLS enabled by default; ports/protocols restricted by policy.
- Every query and job carries tenant context; resources are scoped per
  organization/project/environment; outbound secrets are encrypted at rest, shown
  only once at creation, and hashed for verification secrets.

## 9. Local deployment & Swarm

- Local: Postgres, Redis, and MinIO run via `docker-compose.yml` (the local development
  docker-compose stack; see README — provided in the Phase 0 scaffold).
- Swarm: `api`, `worker`, `scheduler`, `web` (SvelteKit), `postgres`, `redis`,
  `minio`, `traefik`, `prometheus/otel/loki`. The tunnel control plane is separated from
  the data plane so they scale independently.
- Observability: event explorer, delivery explorer, execution timeline,
  metrics (incoming, success rate, latency, retry/DLQ rate, tunnel uptime),
  end-to-end correlation ID.

## 10. MVP acceptance (summary)

Ingestion 202 durable + signature + raw preserved + idempotent; routing fan-out
independent per destination; delivery retry/DLQ/replay + restart-safe;
tunnel with no inbound port + revoke + tenant isolation; observability of raw/normalized/
attempts; SaaS isolation + API key revoke + usage/audit recorded.

## 11. Open decisions

1. PK uses `gen_random_uuid()` for now; UUIDv7 from the application is optional — OK for MVP.
2. Threshold between inline JSONB payload vs MinIO reference: proposed 256 KB, configurable.
3. Full visual workflows and non-HTTP connectors (Redis/NATS/Kafka/DB/storage/
   notifications) are out of MVP scope — the `workflows` schema follows in migration 000002.
