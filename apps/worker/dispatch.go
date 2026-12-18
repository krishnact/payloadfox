package main

import (
	"context"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/stacklab-cs/payloadfox/internal/secrets"

	"github.com/stacklab-cs/payloadfox/internal/delivery"
)

// dispatchLoop claims unpublished outbox rows, resolves routes into deliveries,
// publishes each to the pf:events stream, then marks the row published.
// Crash between XAdd and the update re-publishes; consumers stay idempotent.
func dispatchLoop(ctx context.Context, pool *pgxpool.Pool, redisAddr string) {
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if err := dispatchBatch(ctx, pool, rdb); err != nil {
			log.Printf("dispatch: %v", err)
		}
		resumeWorkflows(ctx, pool)
	}
}

func dispatchBatch(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT o.id::text, o.aggregate_id::text, o.event_type,
		       e.environment_id::text, e.source_id::text, e.event_type,
		       COALESCE(e.subject,''), e.raw_payload, s.public_key, s.endpoint_key
		FROM outbox_events o
		JOIN events e ON e.id = o.aggregate_id
		JOIN sources s ON s.id = e.source_id
		WHERE o.published_at IS NULL
		ORDER BY o.created_at LIMIT 100 FOR UPDATE OF o SKIP LOCKED
	`)
	if err != nil {
		return err
	}
	var items []outboxItem
	for rows.Next() {
		var it outboxItem
		if err := rows.Scan(&it.outbox, &it.event, &it.typ, &it.env, &it.src, &it.etype, &it.subject, &it.raw, &it.srcKey, &it.srcEndpoint); err != nil {
			rows.Close()
			return err
		}
		if dec, derr := secrets.Decrypt(it.srcEndpoint, secrets.AADSourceEndpoint); derr == nil {
			it.srcEndpoint = string(dec)
		}
		items = append(items, it)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}
	for _, it := range items {
		// Resolve inside the same tx so deliveries and the published mark commit atomically.
		if err := delivery.ResolveMatches(ctx, tx, it.event, it.env, it.src, it.etype, it.subject, it.src, it.raw); err != nil {
			log.Printf("resolve %s: %v", it.event, err)
			continue
		}
		// Workflows run in the same tx: execution row + deliveries commit atomically.
		if err := triggerWorkflows(ctx, tx, it); err != nil {
			log.Printf("workflows %s: %v", it.event, err)
			continue
		}
		if err := rdb.XAdd(ctx, &redis.XAddArgs{
			Stream: "pf:events",
			Values: map[string]any{"outbox_id": it.outbox, "aggregate_id": it.event, "event_type": it.typ},
		}).Err(); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = $1::uuid`, it.outbox); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if len(items) > 0 {
		log.Printf("dispatched %d outbox events", len(items))
	}
	return nil
}

// executeLoop sends due deliveries until they succeed, exhaust retries into
// the dead-letter state, or fail permanently. Retry state lives in PostgreSQL,
// so restarts never lose it. Each tick first reaps stranded inflight rows
// (workers that died mid-send) back into the retry queue.
func executeLoop(ctx context.Context, pool *pgxpool.Pool) {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for range tick.C {
		if n, err := delivery.ReapStale(ctx, pool, delivery.StaleLease); err != nil {
			log.Printf("reap: %v", err)
		} else if n > 0 {
			log.Printf("reaped %d stranded inflight deliveries", n)
		}
		due, err := delivery.ClaimDue(ctx, pool, 50)
		if err != nil {
			log.Printf("claim: %v", err)
			continue
		}
		for i := range due {
			if err := delivery.Execute(ctx, pool, &due[i]); err != nil {
				log.Printf("execute: %v", err)
			}
		}
	}
}
