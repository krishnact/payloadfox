-- 000014_org_smtp.up.sql — per-organization SMTP config used for invite emails
-- and email tests. Password lives only in this jsonb and is never returned.
ALTER TABLE organizations ADD COLUMN IF NOT EXISTS smtp_config JSONB NOT NULL DEFAULT '{}';
