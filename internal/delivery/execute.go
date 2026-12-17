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
func ClaimDue(ctx context.Context, pool *pgxpool.Pool, limit int) ([]dueDelivery, error) {
	rows, err := pool.Query(ctx, `
		UPDATE deliveries SET status = 'inflight', updated_at = now()
		WHERE id IN (
			SELECT id FROM deliveries
			WHERE status IN ('pending','retrying')
			  AND (next_attempt_at IS NULL OR next_attempt_at <= now())
			ORDER BY next_attempt_at NULLS FIRST LIMIT $1
			FOR UPDATE SKIP LOCKED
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
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	recordDeliveryUsage(ctx, pool, d.id, nextStatus)
	log.Printf("delivery %s -> %s (%s)", d.id, nextStatus, errMsg)
	return nil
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
