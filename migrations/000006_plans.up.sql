-- 000006_plans.up.sql — subscription plans and org linkage (PRD §12).
-- Plans are reference data seeded here; quotas are enforced at ingestion
-- against monthly usage_records. Billing provider sync (e.g. Stripe) arrives
-- later; subscription rows are the system of record until then.
-- Safe re-run via IF NOT EXISTS. Rollback: 000006_plans.down.sql.

CREATE TABLE IF NOT EXISTS plans (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  code VARCHAR(50) NOT NULL UNIQUE,
  name VARCHAR(255) NOT NULL,
  quota_events_per_month BIGINT CHECK (quota_events_per_month IS NULL OR quota_events_per_month >= 0),
  quota_destinations INTEGER CHECK (quota_destinations IS NULL OR quota_destinations >= 0),
  quota_retention_days INTEGER CHECK (quota_retention_days IS NULL OR quota_retention_days >= 0),
  price_cents INTEGER NOT NULL DEFAULT 0 CHECK (price_cents >= 0),
  active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO plans (code, name, quota_events_per_month, quota_destinations, quota_retention_days, price_cents) VALUES
  ('free', 'Free', 1000, 3, 7, 0),
  ('starter', 'Starter', 100000, 10, 30, 1900),
  ('growth', 'Growth', 1000000, 50, 90, 9900),
  ('business', 'Business', NULL, NULL, 365, 49900)
ON CONFLICT (code) DO NOTHING;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'billing_subscriptions_plan_fk') THEN
    ALTER TABLE billing_subscriptions
      ADD CONSTRAINT billing_subscriptions_plan_fk
      FOREIGN KEY (plan_id) REFERENCES plans(id) ON DELETE RESTRICT;
  END IF;
END $$;
