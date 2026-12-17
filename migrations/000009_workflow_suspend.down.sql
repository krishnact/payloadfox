-- 000006_workflow_suspend.down.sql — Rollback for 000006_workflow_suspend.
-- Fails if suspended executions exist; finish or delete them first.

ALTER TABLE workflow_executions DROP CONSTRAINT IF EXISTS workflow_executions_status_check;
ALTER TABLE workflow_executions ADD CONSTRAINT workflow_executions_status_check
  CHECK (status IN ('running','succeeded','filtered','failed'));
DROP INDEX IF EXISTS idx_executions_resume;
ALTER TABLE workflow_executions DROP COLUMN IF EXISTS resume_at;
