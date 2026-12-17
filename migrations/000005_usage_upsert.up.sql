-- 000005_usage_upsert.up.sql — unique metering bucket key for atomic upserts.
-- One row per (org, env, metric, day); concurrent writers increment it with
-- INSERT ... ON CONFLICT DO UPDATE instead of inserting a row per event.
-- Safe re-run via IF NOT EXISTS. Rollback: 000005_usage_upsert.down.sql.

CREATE UNIQUE INDEX IF NOT EXISTS uq_usage_bucket
  ON usage_records (organization_id, environment_id, metric, period_start);
