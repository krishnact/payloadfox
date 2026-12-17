-- 000010_billing_providers.down.sql — Rollback for 000010_billing_providers.
-- Drops only what 000010 added; provider data is unrecoverable, so export
-- it first if the deployment ever issued real checkout subscriptions.

DROP INDEX IF EXISTS idx_billing_external_sub;
DROP INDEX IF EXISTS idx_billing_external_invoice;
ALTER TABLE billing_subscriptions DROP COLUMN IF EXISTS external_invoice_id;
ALTER TABLE billing_subscriptions DROP COLUMN IF EXISTS provider;
ALTER TABLE plans DROP COLUMN IF EXISTS price_idr;
ALTER TABLE plans DROP COLUMN IF EXISTS stripe_price_id;
