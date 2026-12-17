-- 000002_tunnel_tokens.up.sql — single-use agent registration tokens (TDD §7).
-- Forward path: creates table. Safe re-run via IF NOT EXISTS.
-- Rollback: migrations/000002_tunnel_tokens.down.sql.

CREATE TABLE IF NOT EXISTS tunnel_registration_tokens (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  agent_id UUID NOT NULL REFERENCES tunnel_agents(id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  used_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tunnel_tokens_agent ON tunnel_registration_tokens (agent_id);
