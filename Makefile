DB ?= payloadfox
-include .env
export
PSQL ?= psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1

.PHONY: help tidy build fmt vet test test-integration test-web migrate-up migrate-down run-api run-worker run-scheduler compose-up compose-down compose-logs retention

help:
	@echo "tidy | build | fmt | vet | test | test-integration | test-web | migrate-up | migrate-down"
	@echo "run-api | run-worker | run-scheduler | compose-up | compose-down | compose-logs | retention"

tidy:
	go mod tidy

build:
	go build ./...

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

# Handler-level integration tests against a real Postgres. The tests wipe the
# public schema and re-apply migrations/*.up.sql themselves. Scratch DB:
#   docker run -d --name pfint-pg -e POSTGRES_PASSWORD=postgres -p 54321:5432 postgres:17-alpine
#   docker exec pfint-pg psql -U postgres -c 'CREATE DATABASE payloadfox'
#   make test-integration   # then: docker rm -f pfint-pg
TEST_DATABASE_URL ?= postgres://postgres:postgres@localhost:54321/payloadfox?sslmode=disable
test-integration:
	TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./apps/api/... -count=1 -v

test-web:
	npm test --prefix apps/web

# Apply every migrations/*.up.sql in version order.
migrate-up:
	@for f in $$(ls migrations/*.up.sql | sort); do \
		echo "==> $$f"; $(PSQL) -f $$f || exit 1; \
	done

# Roll back in reverse version order.
migrate-down:
	@for f in $$(ls migrations/*.down.sql | sort -r); do \
		echo "==> $$f"; $(PSQL) -f $$f || exit 1; \
	done

run-api:
	go run ./apps/api

run-worker:
	go run ./apps/worker

run-scheduler:
	go run ./apps/scheduler

# Full local stack: postgres + redis + minio + api + worker + scheduler + web.
compose-up:
	docker compose up -d --build

compose-down:
	docker compose down

compose-logs:
	docker compose logs -f --tail=100

# Manual retention pass (also run automatically by the scheduler service).
retention:
	$(PSQL) -v events_days=$(EVENTS_DAYS) -v attempts_days=$(ATTEMPTS_DAYS) -v outbox_days=$(OUTBOX_DAYS) -v audit_days=$(AUDIT_DAYS) -f deployments/retention/cleanup.sql
