-- 000003_destination_transform.up.sql — per-destination transformation config (PRD §5.11).
-- transform_config is an ordered op list applied to the payload before send.
-- Safe re-run via IF EXISTS. Rollback: 000003_destination_transform.down.sql.

ALTER TABLE destinations ADD COLUMN IF NOT EXISTS transform_config JSONB NOT NULL DEFAULT '[]';
