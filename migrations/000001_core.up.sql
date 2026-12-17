-- 000001_core.up.sql — PayloadFox MVP core schema (PRD §8).
-- Forward path: creates SaaS + event pipeline tables. Safe re-run: IF NOT EXISTS + DO blocks.
-- Rollback: migrations/000001_core.down.sql (drops in reverse dependency order).

CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------- SaaS hierarchy ----------

CREATE TABLE IF NOT EXISTS organizations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name VARCHAR(255) NOT NULL,
  slug VARCHAR(100) NOT NULL UNIQUE,
  plan_id UUID,
  status VARCHAR(30) NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended','deleted')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS users (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  email VARCHAR(255) NOT NULL UNIQUE,
  name VARCHAR(255) NOT NULL,
  password_hash TEXT,
  status VARCHAR(30) NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended','deleted')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS memberships (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role VARCHAR(50) NOT NULL CHECK (role IN ('owner','admin','developer','viewer')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (organization_id, user_id)
);

CREATE TABLE IF NOT EXISTS projects (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  slug VARCHAR(100) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (organization_id, slug)
);

CREATE TABLE IF NOT EXISTS environments (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  name VARCHAR(50) NOT NULL,
  slug VARCHAR(50) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (project_id, slug)
);

-- ---------- Integration config ----------

CREATE TABLE IF NOT EXISTS sources (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  public_key VARCHAR(100) NOT NULL UNIQUE,
  source_type VARCHAR(50) NOT NULL DEFAULT 'webhook'
    CHECK (source_type IN ('webhook','rest','sdk','internal','scheduled','db_connector','broker_connector')),
  endpoint_key VARCHAR(100) NOT NULL UNIQUE,
  auth_config JSONB NOT NULL DEFAULT '{}',
  signature_config JSONB NOT NULL DEFAULT '{}',
  rate_limit_config JSONB NOT NULL DEFAULT '{}',
  status VARCHAR(30) NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS destinations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  public_key VARCHAR(100) NOT NULL UNIQUE,
  destination_type VARCHAR(50) NOT NULL DEFAULT 'http'
    CHECK (destination_type IN ('http','tunnel','redis','nats','kafka','rabbitmq','mqtt','postgres','mysql','s3','minio','slack','discord','email')),
  target_config JSONB NOT NULL DEFAULT '{}',
  auth_config JSONB NOT NULL DEFAULT '{}',
  headers JSONB NOT NULL DEFAULT '{}',
  retry_policy JSONB NOT NULL DEFAULT '{}',
  timeout_ms INTEGER NOT NULL DEFAULT 10000 CHECK (timeout_ms > 0),
  rate_limit_config JSONB NOT NULL DEFAULT '{}',
  status VARCHAR(30) NOT NULL DEFAULT 'enabled'
    CHECK (status IN ('enabled','disabled','degraded','unreachable','unknown')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS routes (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
  source_id UUID NOT NULL REFERENCES sources(id) ON DELETE RESTRICT,
  name VARCHAR(255) NOT NULL,
  public_key VARCHAR(100) NOT NULL UNIQUE,
  priority INTEGER NOT NULL DEFAULT 100,
  match_mode VARCHAR(30) NOT NULL DEFAULT 'all_matching'
    CHECK (match_mode IN ('all_matching','first_match','priority_order')),
  conditions JSONB NOT NULL DEFAULT '[]',
  destination_mode VARCHAR(30) NOT NULL DEFAULT 'parallel'
    CHECK (destination_mode IN ('parallel','sequential','load_balanced')),
  status VARCHAR(30) NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS route_destinations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  route_id UUID NOT NULL REFERENCES routes(id) ON DELETE CASCADE,
  destination_id UUID NOT NULL REFERENCES destinations(id) ON DELETE RESTRICT,
  execution_order INTEGER NOT NULL DEFAULT 0,
  is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
  UNIQUE (route_id, destination_id)
);

-- ---------- Event pipeline ----------

CREATE TABLE IF NOT EXISTS events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  public_key VARCHAR(100) NOT NULL UNIQUE,
  environment_id UUID NOT NULL REFERENCES environments(id) ON DELETE CASCADE,
  source_id UUID NOT NULL REFERENCES sources(id) ON DELETE RESTRICT,
  external_event_id VARCHAR(255),
  event_type VARCHAR(255) NOT NULL,
  subject VARCHAR(255),
  correlation_id VARCHAR(255),
  raw_payload JSONB,
  raw_payload_reference TEXT,
  normalized_payload JSONB NOT NULL DEFAULT '{}',
  payload_hash VARCHAR(128),
  received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  processing_status VARCHAR(30) NOT NULL DEFAULT 'received'
    CHECK (processing_status IN ('received','processing','routed','failed','expired')),
  CHECK (raw_payload IS NOT NULL OR raw_payload_reference IS NOT NULL),
  UNIQUE (source_id, external_event_id)
);
CREATE INDEX IF NOT EXISTS idx_events_env_time ON events (environment_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_source ON events (source_id, received_at DESC);
CREATE INDEX IF NOT EXISTS idx_events_corr ON events (correlation_id) WHERE correlation_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS deliveries (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
  destination_id UUID NOT NULL REFERENCES destinations(id) ON DELETE RESTRICT,
  route_id UUID NOT NULL REFERENCES routes(id) ON DELETE RESTRICT,
  status VARCHAR(30) NOT NULL DEFAULT 'pending'
    CHECK (status IN ('pending','inflight','succeeded','retrying','dead_letter','cancelled','expired')),
  attempt_count INTEGER NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  next_attempt_at TIMESTAMPTZ,
  delivered_at TIMESTAMPTZ,
  response_status INTEGER,
  response_body_reference TEXT,
  last_error TEXT,
  idempotency_key VARCHAR(255),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (event_id, route_id, destination_id)
);
CREATE INDEX IF NOT EXISTS idx_deliveries_retry ON deliveries (status, next_attempt_at)
  WHERE status IN ('pending','retrying');
CREATE INDEX IF NOT EXISTS idx_deliveries_dest ON deliveries (destination_id, created_at DESC);

CREATE TABLE IF NOT EXISTS delivery_attempts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  delivery_id UUID NOT NULL REFERENCES deliveries(id) ON DELETE CASCADE,
  attempt_number INTEGER NOT NULL CHECK (attempt_number > 0),
  started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  completed_at TIMESTAMPTZ,
  response_status INTEGER,
  latency_ms INTEGER CHECK (latency_ms IS NULL OR latency_ms >= 0),
  error_code VARCHAR(100),
  error_message TEXT,
  response_headers JSONB NOT NULL DEFAULT '{}',
  response_body_reference TEXT,
  UNIQUE (delivery_id, attempt_number)
);
CREATE INDEX IF NOT EXISTS idx_attempts_delivery ON delivery_attempts (delivery_id, attempt_number);

CREATE TABLE IF NOT EXISTS outbox_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  aggregate_type VARCHAR(100) NOT NULL,
  aggregate_id UUID NOT NULL,
  event_type VARCHAR(100) NOT NULL,
  payload JSONB NOT NULL DEFAULT '{}',
  published_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_outbox_unpublished ON outbox_events (created_at)
  WHERE published_at IS NULL;

-- ---------- Tunnel ----------

CREATE TABLE IF NOT EXISTS tunnel_agents (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  project_id UUID REFERENCES projects(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  public_id VARCHAR(100) NOT NULL UNIQUE,
  certificate_fingerprint VARCHAR(255),
  version VARCHAR(50),
  status VARCHAR(30) NOT NULL DEFAULT 'offline'
    CHECK (status IN ('online','offline','revoked')),
  last_heartbeat_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tunnel_services (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  agent_id UUID NOT NULL REFERENCES tunnel_agents(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  service_alias VARCHAR(100) NOT NULL,
  target_address VARCHAR(500) NOT NULL,
  target_protocol VARCHAR(20) NOT NULL DEFAULT 'http' CHECK (target_protocol IN ('http','https')),
  access_policy JSONB NOT NULL DEFAULT '{}',
  status VARCHAR(30) NOT NULL DEFAULT 'enabled' CHECK (status IN ('enabled','disabled')),
  UNIQUE (agent_id, service_alias)
);

-- ---------- API keys / audit / metering / billing ----------

CREATE TABLE IF NOT EXISTS api_keys (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  environment_id UUID REFERENCES environments(id) ON DELETE CASCADE,
  name VARCHAR(255) NOT NULL,
  key_prefix VARCHAR(30) NOT NULL,
  secret_hash TEXT NOT NULL,
  scopes JSONB NOT NULL DEFAULT '[]',
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS audit_logs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  user_id UUID REFERENCES users(id) ON DELETE SET NULL,
  action VARCHAR(100) NOT NULL,
  resource_type VARCHAR(100) NOT NULL,
  resource_id UUID,
  metadata JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_audit_org_time ON audit_logs (organization_id, created_at DESC);

CREATE TABLE IF NOT EXISTS usage_records (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  environment_id UUID REFERENCES environments(id) ON DELETE CASCADE,
  metric VARCHAR(100) NOT NULL,
  quantity BIGINT NOT NULL CHECK (quantity >= 0),
  period_start TIMESTAMPTZ NOT NULL,
  period_end TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (period_end > period_start)
);
CREATE INDEX IF NOT EXISTS idx_usage_org_metric ON usage_records (organization_id, metric, period_start);

CREATE TABLE IF NOT EXISTS billing_subscriptions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  plan_id UUID,
  status VARCHAR(30) NOT NULL DEFAULT 'active'
    CHECK (status IN ('active','past_due','cancelled','trialing')),
  external_customer_id VARCHAR(255),
  external_subscription_id VARCHAR(255),
  current_period_start TIMESTAMPTZ,
  current_period_end TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
