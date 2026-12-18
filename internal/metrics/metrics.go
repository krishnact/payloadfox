// Package metrics renders a Prometheus text-format snapshot of the live
// gateway tables for GET /metrics (issue #19). The exposition format is
// written by hand — no client_golang dependency — matching the lean-deps
// house style of the SigV4 signer (internal/connector/aws_sigv4.go).
package metrics

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Snapshot is one scrape's worth of bounded aggregates over the live tables.
type Snapshot struct {
	// Deliveries counts rows per deliveries.status; statuses absent from the
	// table render as zero (see deliveryStatuses).
	Deliveries map[string]int64
	// EventsIngested sums the incoming_events metering buckets; usage rows
	// survive event retention, so this is a real cumulative counter.
	EventsIngested int64
	// OutboxPending / OutboxPublished split outbox_events by published_at.
	OutboxPending   int64
	OutboxPublished int64
}

// deliveryStatuses mirrors the deliveries.status CHECK constraint in
// migrations/000001_core.up.sql so every enum value is always exposed.
var deliveryStatuses = []string{"pending", "inflight", "succeeded", "retrying", "dead_letter", "cancelled", "expired"}

// Render writes the Prometheus text exposition format for s.
func (s Snapshot) Render(w io.Writer) error {
	b := bufio.NewWriter(w)
	statuses := make([]string, 0, len(s.Deliveries)+len(deliveryStatuses))
	statuses = append(statuses, deliveryStatuses...)
	for st := range s.Deliveries {
		if !contains(statuses, st) {
			statuses = append(statuses, st) // unexpected values still surface
		}
	}
	sort.Strings(statuses)

	fmt.Fprint(b, "# HELP payloadfox_deliveries_total Deliveries by status (live table snapshot).\n",
		"# TYPE payloadfox_deliveries_total gauge\n")
	for _, st := range statuses {
		fmt.Fprintf(b, "payloadfox_deliveries_total{status=%q} %d\n", st, s.Deliveries[st])
	}
	fmt.Fprint(b, "# HELP payloadfox_events_ingested_total Events accepted by ingestion (cumulative).\n",
		"# TYPE payloadfox_events_ingested_total counter\n")
	fmt.Fprintf(b, "payloadfox_events_ingested_total %d\n", s.EventsIngested)
	fmt.Fprint(b, "# HELP payloadfox_outbox_queue_depth Outbox rows by publication state.\n",
		"# TYPE payloadfox_outbox_queue_depth gauge\n")
	fmt.Fprintf(b, "payloadfox_outbox_queue_depth{state=\"pending\"} %d\n", s.OutboxPending)
	fmt.Fprintf(b, "payloadfox_outbox_queue_depth{state=\"published\"} %d\n", s.OutboxPublished)
	return b.Flush()
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

// scrapeTimeout bounds one scrape's SQL. Three aggregate queries, each a
// bounded pass over indexed columns — no per-row work, no N+1.
const scrapeTimeout = 5 * time.Second

// Collector queries the live tables through the shared pool.
type Collector struct {
	pool *pgxpool.Pool
}

// New wires a collector against the API's pool.
func New(pool *pgxpool.Pool) *Collector { return &Collector{pool: pool} }

// Snapshot runs the aggregate queries. Any failure aborts the scrape; the
// handler answers 500 so Prometheus records the scrape as failed.
func (c *Collector) Snapshot(ctx context.Context) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, scrapeTimeout)
	defer cancel()
	s := Snapshot{Deliveries: map[string]int64{}}
	rows, err := c.pool.Query(ctx, `SELECT status, count(*) FROM deliveries GROUP BY status`)
	if err != nil {
		return s, fmt.Errorf("deliveries: %w", err)
	}
	for rows.Next() {
		var st string
		var n int64
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return s, fmt.Errorf("deliveries: scan: %w", err)
		}
		s.Deliveries[st] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("deliveries: rows: %w", err)
	}
	err = c.pool.QueryRow(ctx, `
		SELECT COALESCE(sum(quantity), 0)::bigint
		FROM usage_records WHERE metric = 'incoming_events'
	`).Scan(&s.EventsIngested)
	if err != nil {
		return s, fmt.Errorf("ingested: %w", err)
	}
	err = c.pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE published_at IS NULL),
		       count(*) FILTER (WHERE published_at IS NOT NULL)
		FROM outbox_events
	`).Scan(&s.OutboxPending, &s.OutboxPublished)
	if err != nil {
		return s, fmt.Errorf("outbox: %w", err)
	}
	return s, nil
}
