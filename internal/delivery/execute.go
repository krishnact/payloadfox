package delivery

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/connector"
	"github.com/stacklab-cs/payloadfox/internal/metering"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
	"github.com/stacklab-cs/payloadfox/internal/transformation"
)

// dueDelivery is one claimed delivery with everything needed to send it.
// route_id is intentionally not carried: workflow deliveries have none.
type dueDelivery struct {
	id, eventID, destID, eventType string
	attempts                       int
	raw                            []byte
	url                            string
	destType                       string
	headers, authCfg, retryCfg     map[string]any
	timeoutMs                      int
}

// ClaimDue atomically marks up to limit due deliveries inflight and returns them.
//
// Sequential fan-out gate: on a route with destination_mode = 'sequential' a
// delivery only becomes claimable once every earlier sibling of the same
// (event, route) — ordered by route_destinations.execution_order — has
// succeeded; an in-flight or retrying predecessor therefore blocks the chain,
// while an earlier destination that was disabled/removed has no delivery row
// and is skipped. Workflow deliveries (route_id IS NULL) and parallel routes
// bypass the gate entirely. Nothing waits forever: when a sequential chain
// dies, settle cancels the not-yet-run tail.
func ClaimDue(ctx context.Context, pool *pgxpool.Pool, limit int) ([]dueDelivery, error) {
	rows, err := pool.Query(ctx, `
		UPDATE deliveries SET status = 'inflight', updated_at = now()
		WHERE id IN (
			SELECT d.id FROM deliveries d
			LEFT JOIN routes r ON r.id = d.route_id
			LEFT JOIN route_destinations cur
			       ON cur.route_id = d.route_id AND cur.destination_id = d.destination_id
			WHERE d.status IN ('pending','retrying')
			  AND (d.next_attempt_at IS NULL OR d.next_attempt_at <= now())
			  AND (r.destination_mode IS DISTINCT FROM 'sequential' OR NOT EXISTS (
				SELECT 1
				FROM route_destinations prev
				JOIN deliveries pd ON pd.route_id = d.route_id
				                 AND pd.event_id = d.event_id
				                 AND pd.destination_id = prev.destination_id
				WHERE prev.route_id = d.route_id
				  AND prev.execution_order < cur.execution_order
				  AND pd.status <> 'succeeded'
			  ))
			ORDER BY d.next_attempt_at NULLS FIRST LIMIT $1
			FOR UPDATE OF d SKIP LOCKED
		)
		RETURNING id::text, event_id::text, destination_id::text, attempt_count
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dueDelivery
	for rows.Next() {
		var d dueDelivery
		if err := rows.Scan(&d.id, &d.eventID, &d.destID, &d.attempts); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Execute sends one delivery, records the attempt, and advances its state.
// It returns nil on success or on terminal failure (both fully recorded).
func Execute(ctx context.Context, pool *pgxpool.Pool, d *dueDelivery) error {
	// Load event payload + destination config.
	var raw []byte
	var targetRaw, headersRaw, authRaw, retryRaw []byte
	var timeoutMs int
	var transformRaw []byte
	var override []byte
	err := pool.QueryRow(ctx, `
		SELECT e.raw_payload, dst.destination_type, e.event_type,
		       dst.target_config, dst.headers, dst.auth_config, dst.retry_policy, dst.timeout_ms,
		       dst.transform_config, dd.payload_override
		FROM deliveries dd
		JOIN events e ON e.id = dd.event_id
		JOIN destinations dst ON dst.id = dd.destination_id
		WHERE dd.id = $1::uuid
	`, d.id).Scan(&raw, &d.destType, &d.eventType, &targetRaw, &headersRaw, &authRaw, &retryRaw, &timeoutMs, &transformRaw, &override)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}
	if targetRaw, err = secrets.DecryptJSONB(targetRaw, secrets.AADDestTarget); err != nil {
		return settle(ctx, pool, d, connector.ParsePolicy(nil), 0, 0, "permanent", "credential decrypt failed", "")
	}
	if headersRaw, err = secrets.DecryptJSONB(headersRaw, secrets.AADDestHeaders); err != nil {
		return settle(ctx, pool, d, connector.ParsePolicy(nil), 0, 0, "permanent", "credential decrypt failed", "")
	}
	if authRaw, err = secrets.DecryptJSONB(authRaw, secrets.AADDestAuth); err != nil {
		return settle(ctx, pool, d, connector.ParsePolicy(nil), 0, 0, "permanent", "credential decrypt failed", "")
	}
	var target, headers, authCfg, retryCfg map[string]any
	_ = json.Unmarshal(targetRaw, &target)
	_ = json.Unmarshal(headersRaw, &headers)
	_ = json.Unmarshal(authRaw, &authCfg)
	_ = json.Unmarshal(retryRaw, &retryCfg)
	pol := connector.ParsePolicy(retryCfg)

	// Workflow override wins: a delivery created by a workflow execution
	// carries its shaped payload and skips destination-level transformation.
	// Otherwise transformation runs before send: the destination receives the
	// shaped payload, never a half-transformed one (errors fail permanently).
	mappedHdrs := transformation.Headers{}
	if len(override) > 0 && string(override) != "null" {
		raw = override
	} else if len(transformRaw) > 0 && string(transformRaw) != "[]" {
		var ops []transformation.Op
		if err := json.Unmarshal(transformRaw, &ops); err != nil {
			return settle(ctx, pool, d, pol, 0, 0, "permanent", "transform config invalid", "")
		}
		shaped, hdrs, err := transformation.Apply(raw, ops)
		if err != nil {
			return settle(ctx, pool, d, pol, 0, 0, "permanent", "transform: "+err.Error(), "")
		}
		raw = shaped
		mappedHdrs = hdrs
	}
	for k, v := range mappedHdrs {
		headers[k] = v
	}

	if d.destType == "tunnel" {
		return executeTunnel(ctx, pool, d, pol, target, headers, raw, timeoutMs)
	}

	sender, ok := connector.Get(d.destType)
	if !ok {
		return settle(ctx, pool, d, pol, 0, 0, "permanent", "unknown destination type "+d.destType, "")
	}
	hdrs := map[string]string{
		"X-PayloadFox-Event-ID":    d.eventID,
		"X-PayloadFox-Delivery-ID": d.id,
	}
	for k, v := range headers {
		if s, ok := v.(string); ok {
			hdrs[k] = s
		}
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	start := time.Now()
	res := sender.Send(ctx, connector.Config{
		Target:     target,
		Headers:    hdrs,
		Auth:       authCfg,
		Timeout:    timeout,
		EventID:    d.eventID,
		DeliveryID: d.id,
		EventType:  d.eventType,
	}, raw)
	latency := time.Since(start)
	switch {
	case res.OK:
		return settle(ctx, pool, d, pol, res.Status, latency, "ok", "", "")
	case res.Retry:
		return settle(ctx, pool, d, pol, res.Status, latency, "retry", res.ErrMsg, formatRetryAfter(res.RetryAfter))
	default:
		return settle(ctx, pool, d, pol, res.Status, latency, "permanent", res.ErrMsg, "")
	}
}

// settle records the attempt and moves the delivery to its next state.
func settle(ctx context.Context, pool *pgxpool.Pool, d *dueDelivery, pol connector.Policy,
	status int, latency time.Duration, kind, errMsg, retryAfter string) error {
	latMs := int(latency.Milliseconds())
	code := ""
	if kind == "retry" || kind == "permanent" {
		code = kind
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO delivery_attempts
		  (delivery_id, attempt_number, completed_at, response_status, latency_ms, error_code, error_message)
		VALUES ($1::uuid, $2, now(), NULLIF($3,0), $4, NULLIF($5,''), NULLIF($6,''))
	`, d.id, d.attempts+1, status, latMs, code, errMsg); err != nil {
		return err
	}
	failures := d.attempts + 1
	var nextStatus string
	var nextAt any
	switch kind {
	case "ok":
		nextStatus = "succeeded"
		nextAt = nil
		if _, err := tx.Exec(ctx, `
			UPDATE deliveries SET status='succeeded', delivered_at=now(),
			  attempt_count=$2, response_status=$3, last_error=NULL, updated_at=now()
			WHERE id=$1::uuid
		`, d.id, failures, status); err != nil {
			return err
		}
	case "retry":
		if failures >= pol.MaxAttempts {
			nextStatus = "dead_letter"
		} else {
			nextStatus = "retrying"
		}
		delay := pol.Backoff(failures, connector.ParseRetryAfter(retryAfter))
		// Jitter ±20% so a mass failure does not retry in lockstep.
		delay = time.Duration(float64(delay) * (0.8 + 0.4*rand.Float64()))
		nextAt = time.Now().Add(delay)
		if _, err := tx.Exec(ctx, `
			UPDATE deliveries SET status=$2, attempt_count=$3, next_attempt_at=$4,
			  response_status=$5, last_error=$6, updated_at=now()
			WHERE id=$1::uuid
		`, d.id, nextStatus, failures, nextAt, status, errMsg); err != nil {
			return err
		}
	default: // permanent
		nextStatus = "dead_letter"
		if _, err := tx.Exec(ctx, `
			UPDATE deliveries SET status='dead_letter', attempt_count=$2,
			  response_status=$3, last_error=$4, updated_at=now()
			WHERE id=$1::uuid
		`, d.id, failures, status, errMsg); err != nil {
			return err
		}
	}
	// Sequential chain stop: a dead_letter anywhere in a 'sequential' fan-out
	// (permanent error or exhausted retries) cancels the not-yet-run tail in
	// the same transaction, so the explorer shows a definite outcome per
	// destination instead of deliveries waiting forever on a dead predecessor.
	if nextStatus == "dead_letter" {
		n, err := cancelSequentialTail(ctx, tx, d.id)
		if err != nil {
			return err
		}
		if n > 0 {
			log.Printf("delivery %s dead_letter: cancelled %d later sequential deliveries", d.id, n)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	recordDeliveryUsage(ctx, pool, d.id, nextStatus)
	log.Printf("delivery %s -> %s (%s)", d.id, nextStatus, errMsg)
	return nil
}

// cancelSequentialTail stops a sequential fan-out chain after one of its
// deliveries reached dead_letter: every later sibling (by
// route_destinations.execution_order) of the same (event, route) that has not
// run yet moves to 'cancelled' — a state the deliveries.status CHECK has
// allowed since migration 000001, so no schema change is needed. The join on
// routes enforces destination_mode='sequential', and workflow deliveries have
// route_id NULL, so neither can match. Replayed predecessors (replay is
// limited to dead_letter/succeeded) do not resurrect cancelled siblings;
// their definite 'cancelled' row stays visible until a user deletes/re-runs.
// Returns the number of rows cancelled.
func cancelSequentialTail(ctx context.Context, tx DB, deliveryID string) (int64, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE deliveries s
		SET status = 'cancelled',
		    last_error = 'cancelled: earlier delivery in sequential route failed permanently',
		    updated_at = now()
		FROM deliveries f
		JOIN routes r ON r.id = f.route_id AND r.destination_mode = 'sequential'
		JOIN route_destinations fc ON fc.route_id = f.route_id AND fc.destination_id = f.destination_id
		JOIN route_destinations sc ON sc.route_id = f.route_id AND sc.destination_id = s.destination_id
		WHERE f.id = $1::uuid
		  AND s.event_id = f.event_id
		  AND s.route_id = f.route_id
		  AND s.id <> f.id
		  AND sc.execution_order > fc.execution_order
		  AND s.status IN ('pending','retrying')
	`, deliveryID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// recordDeliveryUsage meters the completed attempt without ever failing the
// delivery: metering errors are logged, the outcome stands.
func recordDeliveryUsage(ctx context.Context, pool *pgxpool.Pool, deliveryID, nextStatus string) {
	var orgID, envID string
	err := pool.QueryRow(ctx, `
		SELECT p.organization_id::text, e.environment_id::text
		FROM deliveries d
		JOIN events e ON e.id = d.event_id
		JOIN environments env ON env.id = e.environment_id
		JOIN projects p ON p.id = env.project_id
		WHERE d.id = $1::uuid
	`, deliveryID).Scan(&orgID, &envID)
	if err != nil {
		log.Printf("metering scope: %v", err)
		return
	}
	metering.RecordBestEffort(ctx, pool, orgID, envID, metering.DeliveryAttempts, 1)
	switch nextStatus {
	case "succeeded":
		metering.RecordBestEffort(ctx, pool, orgID, envID, metering.DeliveredEvents, 1)
	case "dead_letter":
		metering.RecordBestEffort(ctx, pool, orgID, envID, metering.FailedDeliveries, 1)
	}
}

// formatRetryAfter converts a sender-provided backoff into the seconds string
// settle expects ("" means compute exponential backoff instead).
func formatRetryAfter(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	secs := int(d.Seconds())
	if secs < 0 {
		return ""
	}
	return strconv.Itoa(secs)
}
