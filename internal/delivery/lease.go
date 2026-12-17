package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// StaleLease bounds how long a delivery may stay inflight: sending takes at
// most the destination timeout, so anything older means its worker died
// mid-send. Reaped rows go back to retrying (never straight to success),
// preserving at-least-once semantics.
const StaleLease = 5 * time.Minute

// ReapStale returns stranded inflight deliveries to the retry queue and
// reports how many rows moved.
func ReapStale(ctx context.Context, pool *pgxpool.Pool, lease time.Duration) (int64, error) {
	tag, err := pool.Exec(ctx, `
		UPDATE deliveries
		SET status = 'retrying', next_attempt_at = now(), updated_at = now()
		WHERE status = 'inflight'
		  AND updated_at < now() - make_interval(secs => $1)
	`, lease.Seconds())
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
