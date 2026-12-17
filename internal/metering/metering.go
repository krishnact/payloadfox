// Package metering records billable usage into daily per-tenant buckets
// (PRD §12.3). Writes are additive upserts, so concurrent workers never lose
// counts, and recording is always best-effort: a metering failure must never
// fail the delivery or ingestion it measures.
package metering

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Metric names recorded by the platform.
const (
	IncomingEvents   = "incoming_events"
	DeliveryAttempts = "delivery_attempts"
	DeliveredEvents  = "delivered_events"
	FailedDeliveries = "failed_deliveries"
)

// DayBucket returns the UTC day window containing t (period for usage_records).
func DayBucket(t time.Time) (start, end time.Time) {
	start = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return start, start.Add(24 * time.Hour)
}

// MonthBounds returns the UTC month window containing t (billing periods).
func MonthBounds(t time.Time) (start, end time.Time) {
	start = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

// Add increments a usage bucket, creating it when absent. Errors are returned;
// callers in hot paths must log-and-continue instead of failing the operation.
func Add(ctx context.Context, pool *pgxpool.Pool, orgID, envID, metric string, qty int64) error {
	start, end := DayBucket(time.Now())
	_, err := pool.Exec(ctx, `
		INSERT INTO usage_records (organization_id, environment_id, metric, quantity, period_start, period_end)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		ON CONFLICT (organization_id, environment_id, metric, period_start)
		DO UPDATE SET quantity = usage_records.quantity + EXCLUDED.quantity
	`, orgID, envID, metric, qty, start, end)
	return err
}

// RecordBestEffort wraps Add for hot paths: failures are logged, never returned.
func RecordBestEffort(ctx context.Context, pool *pgxpool.Pool, orgID, envID, metric string, qty int64) {
	if orgID == "" || envID == "" {
		return
	}
	if err := Add(ctx, pool, orgID, envID, metric, qty); err != nil {
		log.Printf("metering %s: %v", metric, err)
	}
}
