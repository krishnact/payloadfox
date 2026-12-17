-- 000001_core.down.sql — Rollback for 000001_core.up.sql.
-- Drops tables in reverse dependency order. DESTRUCTIVE: deletes all data in
-- these tables. Only run for rollback of this migration (verified on scratch DB).

DROP TABLE IF EXISTS billing_subscriptions;
DROP TABLE IF EXISTS usage_records;
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS api_keys;
DROP TABLE IF EXISTS tunnel_services;
DROP TABLE IF EXISTS tunnel_agents;
DROP TABLE IF EXISTS outbox_events;
DROP TABLE IF EXISTS delivery_attempts;
DROP TABLE IF EXISTS deliveries;
DROP TABLE IF EXISTS events;
DROP TABLE IF EXISTS route_destinations;
DROP TABLE IF EXISTS routes;
DROP TABLE IF EXISTS destinations;
DROP TABLE IF EXISTS sources;
DROP TABLE IF EXISTS environments;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS memberships;
DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS organizations;
