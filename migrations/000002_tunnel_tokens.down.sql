-- 000002_tunnel_tokens.down.sql — Rollback for 000002_tunnel_tokens.up.sql.
-- DESTRUCTIVE: deletes pending registration tokens. Only for rollback.

DROP TABLE IF EXISTS tunnel_registration_tokens;
