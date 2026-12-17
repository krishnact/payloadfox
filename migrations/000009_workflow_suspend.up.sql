-- 000006_workflow_suspend.up.sql — delay-step suspend/resume (PRD §5.9).
-- Executions may pause mid-workflow: status 'suspended' plus the resume time.
-- The working document and next step live inside execution_context, so the
-- pinned version definition stays the only code that ever runs.
-- Safe re-run. Rollback: 000006_workflow_suspend.down.sql.

ALTER TABLE workflow_executions DROP CONSTRAINT IF EXISTS workflow_executions_status_check;
ALTER TABLE workflow_executions ADD CONSTRAINT workflow_executions_status_check
  CHECK (status IN ('running','succeeded','filtered','failed','suspended'));

ALTER TABLE workflow_executions ADD COLUMN IF NOT EXISTS resume_at TIMESTAMPTZ;
CREATE INDEX IF NOT EXISTS idx_executions_resume ON workflow_executions (status, resume_at)
  WHERE status = 'suspended';
