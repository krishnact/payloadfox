# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Backend / platform engineers at SaaS companies who need to receive, normalize, route, and reliably deliver webhook-style events (e.g. payment settlements) to multiple internal and external destinations. They care about delivery guarantees (at-least-once, retry, DLQ, replay), observability (event/delivery explorers, correlation IDs), and tenant isolation — not visual polish for its own sake.

## Product Purpose

PayloadFox is a universal event gateway: sources POST events in, PayloadFox durably persists and normalizes them (CloudEvents-style envelope), then fans them out through configurable routes to many destination types (HTTP, Slack, Kafka, Postgres, S3, tunnel, etc.) with retries, dead-lettering, and manual replay. Success is durable, idempotent, at-least-once delivery that survives restarts and partial destination failures without data loss.

## Positioning

The tunnel agent is the differentiator: an outbound-only mTLS gRPC stream from a user's private network lets PayloadFox deliver events to local/internal services with zero inbound ports opened and a strict service-alias allowlist (no arbitrary TCP). Competitors (Hookdeck, Svix, etc.) generally require the destination to be publicly reachable; PayloadFox reaches into private infrastructure instead.

## Operating Context

- Multi-tenant hierarchy: organization → project → environment → source/destination/route.
- Dashboard (SvelteKit) pages: overview, sources (CRUD + secret rotation), destinations (CRUD + test send), routes (CRUD + enable/disable + dry-run test), workflows (visual builder: draft/publish/rollback/test/versions/executions).
- Operators manage integrations largely through this dashboard and via API keys/SDKs; Stripe-based billing and per-org usage metering are visible in-product.
- Local dev stack: Go API/worker/scheduler + Postgres + Redis + MinIO via Docker; production target is Docker Swarm behind Traefik.

## Capabilities and Constraints

- Delivery is at-least-once; duplicate submissions return the original `event_id` (idempotency via `(source_id, external_event_id)` or `Idempotency-Key`).
- Connectors supported: HTTP, tunnel, Redis Streams, Slack, NATS, Postgres, Kafka, Email (SMTP), RabbitMQ, MySQL, MongoDB, MQTT, Discord, S3/MinIO; unknown destination types fail permanently.
- Retry: exponential backoff + jitter, max attempts/duration configurable; exhausted retries go to DLQ with manual replay (single/batch/time-range/filter).
- Private IPs are never dialed directly from the public worker — private targets must go through a registered tunnel agent.
- Retention is per-table and plan-governed; expired payloads cannot be replayed (dashboard must communicate this).
- Billing: Stripe-backed plans with monthly event quota enforced at ingest (429 when exceeded).
- MVP complete: retry executor + DLQ replay and tunnel mTLS transport are implemented and tested. Route fan-out modes `parallel` and `sequential` are implemented (sequential runs destinations in `execution_order` and cancels the tail on a permanent failure); `load_balanced` is not implemented — the API rejects it explicitly, and any legacy route using it produces visible dead-letter deliveries. Stripe Checkout and Doku hosted payments are implemented in the cloud edition (`EDITION=cloud`) behind signed webhooks; the OSS edition has no billing caps.

## Brand Commitments

Name "PayloadFox" and tagline "Connect everything, route anywhere" are established in the README. No other voice, logo, or visual identity has been confirmed — treat as open rather than inventing one.

## Evidence on Hand

None. This is a greenfield MVP with no real customers, testimonials, case studies, or production data yet. Future work must not fabricate any of these — use realistic placeholder/sample data only, clearly identifiable as such.

## Product Principles

- Durability over speed: never acknowledge or drop an event without a persisted, replayable record.
- Destinations fail independently: one broken destination must never block or delay delivery to others.
- Reach private infrastructure without exposing it: the tunnel agent is the trust boundary, not a convenience feature.
- Tenant isolation is non-negotiable: every query, job, and secret is scoped to organization/project/environment.
- Explain limits instead of hiding them: retention, quota, and replay constraints must be visible in the dashboard, not just enforced silently.

## Accessibility & Inclusion

No product-specific accessibility requirement has been confirmed yet; treat as undecided rather than assuming a standard.
