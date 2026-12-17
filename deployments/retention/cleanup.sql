-- deployments/retention/cleanup.sql — PayloadFox retention enforcement (TDD §11).
-- Deletes only expired data that is no longer needed for delivery or replay:
-- live deliveries, unpublished outbox records, and fresh events are preserved.
--
-- Usage:
--   psql $DATABASE_URL -v events_days=90 -v attempts_days=30 \
--        -v outbox_days=7 -v audit_days=365 -f deployments/retention/cleanup.sql
-- Run on a schedule (cron / scheduler). Each step reports its deleted count.

-- 1. Old attempts of terminal deliveries (finer-grained than delivery rows).
WITH gone AS (
	DELETE FROM delivery_attempts a
	USING deliveries d
	WHERE a.delivery_id = d.id
	  AND d.status IN ('succeeded','dead_letter','cancelled','expired')
	  AND a.started_at < now() - make_interval(days => (:'attempts_days')::int)
	RETURNING a.id
)
SELECT 'delivery_attempts' AS table_name, count(*) AS deleted FROM gone;

-- 2. Old terminal deliveries (remaining attempts cascade).
WITH gone AS (
	DELETE FROM deliveries
	WHERE status IN ('succeeded','dead_letter','cancelled','expired')
	  AND created_at < now() - make_interval(days => (:'events_days')::int)
	RETURNING id
)
SELECT 'deliveries' AS table_name, count(*) AS deleted FROM gone;

-- 3. Published outbox records past their window (unpublished never touched).
WITH gone AS (
	DELETE FROM outbox_events
	WHERE published_at IS NOT NULL
	  AND created_at < now() - make_interval(days => (:'outbox_days')::int)
	RETURNING id
)
SELECT 'outbox_events' AS table_name, count(*) AS deleted FROM gone;

-- 4. Expired events with no live delivery and no unpublished outbox.
-- Live = pending, inflight, retrying. Anything replayable is already terminal.
WITH gone AS (
	DELETE FROM events e
	WHERE e.received_at < now() - make_interval(days => (:'events_days')::int)
	  AND NOT EXISTS (
		SELECT 1 FROM deliveries d
		WHERE d.event_id = e.id
		  AND d.status NOT IN ('succeeded','dead_letter','cancelled','expired')
	  )
	  AND NOT EXISTS (
		SELECT 1 FROM outbox_events o
		WHERE o.aggregate_id = e.id AND o.published_at IS NULL
	  )
	RETURNING e.id
)
SELECT 'events' AS table_name, count(*) AS deleted FROM gone;

-- 5. Old audit trail.
WITH gone AS (
	DELETE FROM audit_logs
	WHERE created_at < now() - make_interval(days => (:'audit_days')::int)
	RETURNING id
)
SELECT 'audit_logs' AS table_name, count(*) AS deleted FROM gone;
