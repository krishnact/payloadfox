-- 000004_workflows.down.sql — Rollback for 000004_workflows.up.sql.
-- DESTRUCTIVE: drops workflow tables and the delivery payload override.
-- Re-applies route_id NOT NULL, which fails if NULL route deliveries exist;
-- delete those rows first. Only for rollback of this migration.

ALTER TABLE deliveries DROP COLUMN IF EXISTS payload_override;
ALTER TABLE deliveries ALTER COLUMN route_id SET NOT NULL;
DROP TABLE IF EXISTS workflow_executions;
DROP TABLE IF EXISTS workflow_versions;
DROP TABLE IF EXISTS workflows;
