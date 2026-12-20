package main

import (
	"context"
	"log"
	"os"
	"strconv"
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
	limit := setting("PF_DISPATCH_BATCH", 100, 1000)
	poll := time.Duration(setting("PF_DISPATCH_POLL_MS", 500, 60000)) * time.Millisecond
	var nextResume time.Time
	for ctx.Err() == nil {
		n, err := dispatchBatch(ctx, pool, rdb, limit)
		if err != nil {
			log.Printf("dispatch: %v", err)
		}
		if time.Now().After(nextResume) {
			resumeWorkflows(ctx, pool)
			nextResume = time.Now().Add(2 * time.Second)
		}
		if err != nil || n < limit {
			select {
			case <-ctx.Done():
				return
			case <-time.After(poll):
			}
		}
	}
}

func setting(key string, fallback, maxValue int) int {
	s := os.Getenv(key)
	if s == "" {
		return fallback
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxValue {
		log.Printf("%s must be 1..%d; using %d", key, maxValue, fallback)
		return fallback
	}
	return n
}

func dispatchBatch(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client, limit int) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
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
		ORDER BY o.created_at LIMIT $1 FOR UPDATE OF o SKIP LOCKED
	`, limit)
	if err != nil {
		return 0, err
	}
	var items []outboxItem
	for rows.Next() {
		var it outboxItem
		if err := rows.Scan(&it.outbox, &it.event, &it.typ, &it.env, &it.src, &it.etype, &it.subject, &it.raw, &it.srcKey, &it.srcEndpoint); err != nil {
			rows.Close()
			return 0, err
		}
		if dec, derr := secrets.Decrypt(it.srcEndpoint, secrets.AADSourceEndpoint); derr == nil {
			it.srcEndpoint = string(dec)
		}
		items = append(items, it)
	}
	rows.Close()
	if rows.Err() != nil {
		return 0, rows.Err()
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
			return 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox_events SET published_at = now() WHERE id = $1::uuid`, it.outbox); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if len(items) > 0 {
		log.Printf("dispatched %d outbox events", len(items))
	}
	return len(items), nil
}

// Claim only work that can start now. Sequential route dependencies are
// enforced by ClaimDue, before any delivery is handed to a goroutine.
func executeLoop(ctx context.Context, pool *pgxpool.Pool) {
	workers := setting("PF_DELIVERY_CONCURRENCY", 8, 128)
	batch := setting("PF_DELIVERY_BATCH", 50, 500)
	poll := time.Duration(setting("PF_DELIVERY_POLL_MS", 500, 60000)) * time.Millisecond
	var nextReap time.Time
	runDeliveries(ctx, workers, batch, poll, func(limit int) ([]func(), error) {
		if time.Now().After(nextReap) {
			if n, err := delivery.ReapStale(ctx, pool, delivery.StaleLease); err != nil {
				log.Printf("reap: %v", err)
			} else if n > 0 {
				log.Printf("reaped %d stranded inflight deliveries", n)
			}
			nextReap = time.Now().Add(2 * time.Second)
		}
		due, err := delivery.ClaimDue(ctx, pool, limit)
		if err != nil {
			return nil, err
		}
		jobs := make([]func(), len(due))
		for i := range due {
			jobs[i] = func() {
				if err := delivery.Execute(ctx, pool, &due[i]); err != nil {
					log.Printf("execute: %v", err)
				}
			}
		}
		return jobs, nil
	})
}

func runDeliveries(ctx context.Context, workers, batch int, poll time.Duration, claim func(int) ([]func(), error)) {
	done := make(chan struct{}, workers)
	active := 0
	defer func() {
		for active > 0 {
			<-done
			active--
		}
	}()
	for ctx.Err() == nil {
		for len(done) > 0 {
			<-done
			active--
		}
		if active == workers {
			select {
			case <-ctx.Done():
				return
			case <-done:
				active--
			}
			continue
		}
		limit := min(batch, workers-active)
		jobs, err := claim(limit)
		if err != nil {
			log.Printf("claim: %v", err)
		} else {
			for _, job := range jobs {
				active++
				go func() {
					job()
					done <- struct{}{}
				}()
			}
			if len(jobs) == limit {
				continue
			}
		}
		// Back off on errors or a partial claim, even if jobs finish early.
		select {
		case <-ctx.Done():
			return
		case <-time.After(poll):
		}
	}
}
