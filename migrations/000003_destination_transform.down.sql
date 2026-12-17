-- 000003_destination_transform.down.sql — Rollback for 000003.
-- DESTRUCTIVE: drops per-destination transform configs. Only for rollback.

ALTER TABLE destinations DROP COLUMN IF EXISTS transform_config;
