# Contributing to PayloadFox

Thanks for your interest in contributing! PayloadFox is an open-source
universal event gateway (Apache-2.0). Bugs, features, connectors, docs and
SDKs are all fair game.

## Getting oriented

- Read the [README](README.md) quickstart — `docker compose up -d --build`
  gives you a complete local stack in one command.
- The technical design lives in [docs/TDD-v1.0.md](docs/TDD-v1.0.md); the
  HTTP surface in [docs/api/openapi-v1.yaml](docs/api/openapi-v1.yaml).
- Architecture map in the README. Short version: `apps/api` (HTTP edge),
  `apps/worker` (delivery pipeline + tunnel gateway), `apps/scheduler`
  (retention), `apps/web` (dashboard), `internal/*` (libraries),
  `packages/sdk-*` (clients).

## Dev workflow

```bash
cp .env.example .env
docker compose up -d postgres redis
make migrate-up
make run-api & make run-worker & make run-scheduler
cd apps/web && npm install && npm run dev   # http://localhost:5173
```

Before opening a PR:

```bash
make build vet test     # Go
make test-web           # dashboard
bash scripts/smoke.sh   # end-to-end against a compose stack (optional but great)
```

`gofmt -l .` must print nothing; Go files are formatted with `make fmt`.

## Adding a destination connector

1. Create `internal/connector/<name>.go` implementing the `Connector`
   interface, and register it in the registry (`internal/connector/`).
2. Add a `destination_type` allow-entry if the check exists, and a unit
   test using a stub server; if a broker/DB can run in CI (like
   kafka/rabbit/mongo), gate the live test behind a `<NAME>_TEST_*` env var
   and add the service container in `.github/workflows/ci.yml`.
3. Document it in `docs/connectors.md` (or the README table).

## Conventions

- Go: standard library first; the codebase deliberately sticks to pgx for
  Postgres and raw SQL. Queries must always be tenant-scoped — every table
  access joins through `organization_id`/`environment_id`. Never widen a
  `WHERE` across tenants.
- Security: do not weaken the SSRF/private-IP guard (`internal/connector/policy.go`)
  or the CORS/session handling (`apps/api/main.go`) without discussing it in
  the PR. If you found a vulnerability, see [SECURITY.md](SECURITY.md).
- Migrations: append-only, numbered, with a matching `.down.sql`. Never edit
  an existing migration after it has shipped; add a new one.
- Tests: every new connector/feature needs a test that runs in CI without
  live cloud credentials (stubs, local containers, moto).

## Pull requests

- One concern per PR; describe the *what* and *why*, link issues.
- CI must be green (lint, vet, build, tests, migrations up/down, sdks,
  docker, selfhost-e2e).
- DCO: every commit must be signed off (`git commit -s`).
- We aim to review within a few days; ping on the PR if it goes stale.

## Ways to help beyond code

- Report deployments (self-host use cases) and rough edges in the tracker.
- Write connector docs or tutorials.
- Try the SDKs against real APIs and file reproducible issues.

## Community

Use GitHub Issues for bugs and features, and GitHub Discussions for
questions and Show & Tell. Be kind — this project follows the
[Contributor Covenant](CODE_OF_CONDUCT.md).
