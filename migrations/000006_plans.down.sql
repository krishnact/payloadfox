-- 000006_plans.down.sql — Rollback for 000006_plans.
-- DESTRUCTIVE: drops plan reference data. Blocked while subscriptions exist.

ALTER TABLE billing_subscriptions DROP CONSTRAINT IF EXISTS billing_subscriptions_plan_fk;
DELETE FROM plans WHERE code IN ('free','starter','growth','business');
DROP TABLE IF EXISTS plans;
