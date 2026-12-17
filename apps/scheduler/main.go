// Command scheduler runs time-based background jobs: retention enforcement
// (TDD §11) on a fixed interval, using the same rules as
// deployments/retention/cleanup.sql. Retry scheduling lives in the worker's
// delivery executor; state survives restarts because it lives in PostgreSQL.
package main

import (
	"context"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/config"
	"github.com/stacklab-cs/payloadfox/internal/db"
)

// Retention queries mirror cleanup.sql 1:1 with psql variables replaced by
// bind parameters. Each deletes only expired, non-replayable-critical data:
// live deliveries, unpublished outbox rows, and fresh events are preserved.
var retentionSteps = []struct {
	Name    string
	SQL     string
	Days    string // env var for the window
	DefDays int    // default when the env var is unset
}{
	{"delivery_attempts", `
		DELETE FROM delivery_attempts a
		USING deliveries d
		WHERE a.delivery_id = d.id
		  AND d.status IN ('succeeded','dead_letter','cancelled','expired')
		  AND a.started_at < now() - make_interval(days => $1::int)`, "ATTEMPTS_DAYS", 30},
	{"deliveries", `
		DELETE FROM deliveries
		WHERE status IN ('succeeded','dead_letter','cancelled','expired')
		  AND created_at < now() - make_interval(days => $1::int)`, "EVENTS_DAYS", 90},
	{"outbox_events", `
		DELETE FROM outbox_events
		WHERE published_at IS NOT NULL
		  AND created_at < now() - make_interval(days => $1::int)`, "OUTBOX_DAYS", 7},
	{"events", `
		DELETE FROM events e
		WHERE e.received_at < now() - make_interval(days => $1::int)
		  AND NOT EXISTS (
			SELECT 1 FROM deliveries d
			WHERE d.event_id = e.id
			  AND d.status NOT IN ('succeeded','dead_letter','cancelled','expired')
		  )
		  AND NOT EXISTS (
			SELECT 1 FROM outbox_events o
			WHERE o.aggregate_id = e.id AND o.published_at IS NULL
		  )`, "EVENTS_DAYS", 90},
	{"audit_logs", `
		DELETE FROM audit_logs
		WHERE created_at < now() - make_interval(days => $1::int)`, "AUDIT_DAYS", 365},
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx := context.Background()
	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	interval := 24 * time.Hour
	if v := os.Getenv("RETENTION_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < time.Minute {
			log.Fatalf("RETENTION_INTERVAL must be a duration >= 1m, got %q", v)
		}
		interval = d
	}
	enabled := os.Getenv("RETENTION_ENABLED") != "false"

	log.Printf("scheduler started (retention_enabled=%v interval=%s)", enabled, interval)
	sweep := func() {
		for _, step := range retentionSteps {
			days := envInt(step.Days, step.DefDays)
			tag, err := pool.Exec(ctx, step.SQL, days)
			if err != nil {
				log.Printf("retention %s: %v", step.Name, err)
				continue
			}
			if n := tag.RowsAffected(); n > 0 {
				log.Printf("retention %s: deleted %d rows (> %d days)", step.Name, n, days)
			}
		}
	}
	if enabled {
		sweep() // run once at boot so fresh installs converge immediately
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for range tick.C {
		if enabled {
			sweep()
		}
	}
}
