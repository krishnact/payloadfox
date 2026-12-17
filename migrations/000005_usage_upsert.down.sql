-- 000005_usage_upsert.down.sql — Rollback for 000005_usage_upsert.up.sql.

DROP INDEX IF EXISTS uq_usage_bucket;
