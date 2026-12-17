-- 000010_billing_providers.up.sql — real checkout providers (PRD §12):
-- Stripe Checkout Sessions and Doku (Indonesia) payment intents. Additive
-- only: plans gain per-provider price references (stripe_price_id, price_idr
-- in whole rupiah) and subscriptions gain a provider tag plus the Doku
-- invoice id the webhook matches on. Legacy/manual rows keep the default
-- 'manual' provider and stay valid. Safe re-run. Rollback: 000010.down.sql.

ALTER TABLE plans ADD COLUMN IF NOT EXISTS stripe_price_id VARCHAR(255);
ALTER TABLE plans ADD COLUMN IF NOT EXISTS price_idr BIGINT
  CHECK (price_idr IS NULL OR price_idr >= 0);

ALTER TABLE billing_subscriptions ADD COLUMN IF NOT EXISTS provider VARCHAR(20)
  NOT NULL DEFAULT 'manual';
ALTER TABLE billing_subscriptions ADD COLUMN IF NOT EXISTS external_invoice_id VARCHAR(64);

-- Doku webhook lookup key (one subscription row per invoice).
CREATE UNIQUE INDEX IF NOT EXISTS idx_billing_external_invoice
  ON billing_subscriptions (external_invoice_id)
  WHERE external_invoice_id IS NOT NULL;
-- Stripe webhook lookup (external_customer_id, external_subscription_id).
CREATE INDEX IF NOT EXISTS idx_billing_external_sub
  ON billing_subscriptions (external_customer_id, external_subscription_id);

-- Indicative IDR list prices (~Rp16,500/USD); the operator adjusts to the
-- commercial contract. Stripe price ids are account-specific, so those stay
-- NULL until configured per deployment.
UPDATE plans SET price_idr = CASE code
    WHEN 'starter'  THEN 315000
    WHEN 'growth'   THEN 1635000
    WHEN 'business' THEN 8235000
    ELSE price_idr
  END
  WHERE code IN ('starter','growth','business') AND price_idr IS NULL;
