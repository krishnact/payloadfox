-- 000004_workflows.up.sql — workflow builder core (PRD §5.9, TDD roadmap Fase 5).
-- workflows hold the draft pointer; workflow_versions are immutable once
-- published; executions pin the exact version that ran.
-- deliveries.payload_override lets a workflow deliver a shaped payload while
-- route_id becomes nullable (workflow deliveries are not route deliveries).
-- Safe re-run via IF NOT EXISTS. Rollback: 000004_workflows.down.sql.

CREATE TABLE IF NOT EXISTS workflows (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  status VARCHAR(30) NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft','published','archived')),
  active_version INTEGER,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_workflows_env ON workflows (environment_id, status);

CREATE TABLE IF NOT EXISTS workflow_versions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
  version INTEGER NOT NULL CHECK (version > 0),
  definition JSONB NOT NULL DEFAULT '{}',
  published_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (workflow_id, version)
);

CREATE TABLE IF NOT EXISTS workflow_executions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
  workflow_version_id UUID NOT NULL REFERENCES workflow_versions(id) ON DELETE RESTRICT,
  event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
  status VARCHAR(30) NOT NULL DEFAULT 'running'
    CHECK (status IN ('running','succeeded','filtered','failed')),
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  completed_at TIMESTAMPTZ,
  execution_context JSONB NOT NULL DEFAULT '{}',
  UNIQUE (workflow_version_id, event_id)
);
CREATE INDEX IF NOT EXISTS idx_executions_workflow ON workflow_executions (workflow_id, started_at DESC);
CREATE INDEX IF NOT EXISTS idx_executions_event ON workflow_executions (event_id);

ALTER TABLE deliveries ALTER COLUMN route_id DROP NOT NULL;
ALTER TABLE deliveries ADD COLUMN IF NOT EXISTS payload_override JSONB;
