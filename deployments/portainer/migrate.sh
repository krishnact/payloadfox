#!/bin/sh
# One-shot bootstrap: wait for the shared postgres, create the payloadfox
# database if missing, then apply migrations/*.up.sql exactly once each,
# tracked in a schema_migrations ledger. Safe to re-run on every redeploy.
set -eu

DB="${PF_DB_NAME:-payloadfox}"

echo "waiting for postgres at $PGHOST:$PGPORT ..."
until pg_isready -q; do sleep 2; done

# Create the database (idempotent).
if ! psql -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname = '$DB'" | grep -q 1; then
  echo "creating database $DB"
  psql -d postgres -c "CREATE DATABASE \"$DB\""
fi

psql -d "$DB" -c "CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())"

for f in /migrations/*.up.sql; do
  v=$(basename "$f" .up.sql)
  if psql -d "$DB" -tAc "SELECT 1 FROM schema_migrations WHERE version = '$v'" | grep -q 1; then
    echo "skip $v (already applied)"
    continue
  fi
  echo "applying $v"
  psql -d "$DB" -v ON_ERROR_STOP=1 -f "$f"
  psql -d "$DB" -c "INSERT INTO schema_migrations (version) VALUES ('$v')"
done

echo "migrations complete"
