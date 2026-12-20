// Observability and replay endpoints: event/delivery exploration plus manual
// replay of terminal deliveries (PRD §5.10, §5.12). All reads and replays are
// scoped to the caller's organization (PRD §10.5).
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

// replayable lists delivery states a manual replay may reset to pending.
// In-flight and scheduled deliveries are never reset: that would fork one
// logical delivery into two concurrent senders.
var replayable = map[string]bool{"dead_letter": true, "succeeded": true}

func canReplay(status string) bool { return replayable[status] }

// clampLimit bounds page sizes (default 50, max 200).
func clampLimit(raw string) int {
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 50
	}
	if n > 200 {
		return 200
	}
	return n
}

// parseTime bounds (RFC3339, optional).
func parseTime(raw string) (time.Time, bool) {
	if raw == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	return t, err == nil
}

// cursorTime resolves a keyset cursor (a row id) to its timestamp column.
func cursorTime(r *http.Request, pool *pgxpool.Pool, table, tsCol string) (time.Time, string, error) {
	cur := r.URL.Query().Get("cursor")
	if cur == "" {
		return time.Time{}, "", nil
	}
	var ts time.Time
	err := pool.QueryRow(r.Context(), `SELECT `+tsCol+` FROM `+table+` WHERE id = $1::uuid`, cur).Scan(&ts)
	if err != nil {
		return time.Time{}, "", err
	}
	return ts, cur, nil
}

func orgID(r *http.Request) string { return tenant.OrganizationID(r.Context()) }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func listEvents(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ts, cur, err := cursorTime(r, pool, "events", "received_at")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown cursor"})
			return
		}
		from, okFrom := parseTime(q.Get("from"))
		to, okTo := parseTime(q.Get("to"))
		if (q.Get("from") != "" && !okFrom) || (q.Get("to") != "" && !okTo) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "from/to must be RFC3339"})
			return
		}
		args := []any{orgID(r)}
		cond := "p.organization_id::text = $1"
		if v := q.Get("source_id"); v != "" {
			args = append(args, v)
			cond += " AND e.source_id = $" + strconv.Itoa(len(args)) + "::uuid"
		}
		if v := q.Get("event_type"); v != "" {
			args = append(args, v)
			cond += " AND e.event_type = $" + strconv.Itoa(len(args))
		}
		if v := q.Get("status"); v != "" {
			args = append(args, v)
			cond += " AND e.processing_status = $" + strconv.Itoa(len(args))
		}
		if okFrom {
			args = append(args, from)
			cond += " AND e.received_at >= $" + strconv.Itoa(len(args))
		}
		if okTo {
			args = append(args, to)
			cond += " AND e.received_at <= $" + strconv.Itoa(len(args))
		}
		if cur != "" {
			args = append(args, ts, cur)
			cond += " AND (e.received_at, e.id) < ($" + strconv.Itoa(len(args)-1) + ", $" + strconv.Itoa(len(args)) + "::uuid)"
		}
		limit := clampLimit(q.Get("limit"))
		args = append(args, limit+1)
		rows, err := pool.Query(r.Context(), `
			SELECT e.id::text, e.source_id::text, e.event_type, COALESCE(e.subject,''),
			       COALESCE(e.correlation_id,''), e.received_at, e.processing_status,
			       e.raw_payload, e.normalized_payload
			FROM events e
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE `+cond+`
			ORDER BY e.received_at DESC, e.id DESC LIMIT $`+strconv.Itoa(len(args)),
			args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id, src, typ, subj, corr, status string
			var ts time.Time
			var raw, norm []byte
			if err := rows.Scan(&id, &src, &typ, &subj, &corr, &ts, &status, &raw, &norm); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "source_id": src, "event_type": typ, "subject": subj,
				"correlation_id": corr, "received_at": ts, "processing_status": status,
				"raw_payload": json.RawMessage(raw), "normalized_payload": json.RawMessage(norm),
			})
		}
		next := ""
		if len(out) > limit {
			out = out[:limit]
			next = out[len(out)-1]["id"].(string)
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	}
}

func getEvent(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("event_id")
		var out map[string]any
		var routingPending bool
		var raw, norm []byte
		var eid, src, typ, subj, corr, status string
		var ts time.Time
		err := pool.QueryRow(r.Context(), `
			SELECT e.id::text, e.source_id::text, e.event_type, COALESCE(e.subject,''),
			       COALESCE(e.correlation_id,''), e.received_at, e.processing_status,
			       e.raw_payload, e.normalized_payload,
			       EXISTS (SELECT 1 FROM outbox_events o
			               WHERE o.published_at IS NULL AND o.aggregate_type = 'event'
			                 AND o.aggregate_id = e.id)
			FROM events e
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE e.id = $1::uuid AND p.organization_id::text = $2
		`, id, orgID(r)).Scan(&eid, &src, &typ, &subj, &corr, &ts, &status, &raw, &norm, &routingPending)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "event not found"})
			return
		}
		out = map[string]any{
			"id": eid, "source_id": src, "event_type": typ, "subject": subj,
			"correlation_id": corr, "received_at": ts, "processing_status": status,
			"routing_pending": routingPending,
			"raw_payload": json.RawMessage(raw), "normalized_payload": json.RawMessage(norm),
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func listDeliveries(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		ts, cur, err := cursorTime(r, pool, "deliveries", "created_at")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unknown cursor"})
			return
		}
		args := []any{orgID(r)}
		cond := "p.organization_id::text = $1"
		if v := firstNonEmpty(q.Get("event_id"), r.PathValue("event_id")); v != "" {
			args = append(args, v)
			cond += " AND dy.event_id = $" + strconv.Itoa(len(args)) + "::uuid"
		}
		if v := q.Get("destination_id"); v != "" {
			args = append(args, v)
			cond += " AND dy.destination_id = $" + strconv.Itoa(len(args)) + "::uuid"
		}
		if v := q.Get("status"); v != "" {
			args = append(args, v)
			cond += " AND dy.status = $" + strconv.Itoa(len(args))
		}
		if cur != "" {
			args = append(args, ts, cur)
			cond += " AND (dy.created_at, dy.id) < ($" + strconv.Itoa(len(args)-1) + ", $" + strconv.Itoa(len(args)) + "::uuid)"
		}
		limit := clampLimit(q.Get("limit"))
		args = append(args, limit+1)
		rows, err := pool.Query(r.Context(), `
			SELECT dy.id::text, dy.event_id::text, dy.destination_id::text, dy.route_id::text,
			       dy.status, dy.attempt_count, dy.next_attempt_at, dy.delivered_at,
			       dy.response_status, COALESCE(dy.last_error,''), dy.created_at
			FROM deliveries dy
			JOIN events e ON e.id = dy.event_id
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE `+cond+`
			ORDER BY dy.created_at DESC, dy.id DESC LIMIT $`+strconv.Itoa(len(args)),
			args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		var out []map[string]any
		for rows.Next() {
			var id, ev, dst, rt, status, lastErr string
			var attempts int
			var nextAt, deliveredAt, created *time.Time
			var respStatus *int
			if err := rows.Scan(&id, &ev, &dst, &rt, &status, &attempts, &nextAt, &deliveredAt, &respStatus, &lastErr, &created); err != nil {
				continue
			}
			out = append(out, map[string]any{
				"id": id, "event_id": ev, "destination_id": dst, "route_id": rt,
				"status": status, "attempt_count": attempts, "next_attempt_at": nextAt,
				"delivered_at": deliveredAt, "response_status": respStatus,
				"last_error": lastErr, "created_at": created,
			})
		}
		next := ""
		if len(out) > limit {
			out = out[:limit]
			next = out[len(out)-1]["id"].(string)
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out, "next_cursor": next})
	}
}

func deliveryDetail(pool *pgxpool.Pool, attempts bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("delivery_id")
		if attempts {
			rows, err := pool.Query(r.Context(), `
				SELECT a.attempt_number, a.started_at, a.completed_at, a.response_status,
				       a.latency_ms, COALESCE(a.error_code,''), COALESCE(a.error_message,'')
				FROM delivery_attempts a
				JOIN deliveries dy ON dy.id = a.delivery_id
				JOIN events e ON e.id = dy.event_id
				JOIN environments env ON env.id = e.environment_id
				JOIN projects p ON p.id = env.project_id
				WHERE dy.id = $1::uuid AND p.organization_id::text = $2
				ORDER BY a.attempt_number
			`, id, orgID(r))
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
				return
			}
			defer rows.Close()
			var out []map[string]any
			for rows.Next() {
				var n int
				var started time.Time
				var completed *time.Time
				var resp, lat *int
				var code, msg string
				if err := rows.Scan(&n, &started, &completed, &resp, &lat, &code, &msg); err != nil {
					continue
				}
				out = append(out, map[string]any{
					"attempt_number": n, "started_at": started, "completed_at": completed,
					"response_status": resp, "latency_ms": lat,
					"error_code": code, "error_message": msg,
				})
			}
			if out == nil {
				out = []map[string]any{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"data": out})
			return
		}
		var m = map[string]any{}
		var id2, ev, dst, rt, status, lastErr string
		var attemptsN int
		var nextAt, deliveredAt, created *time.Time
		var respStatus *int
		err := pool.QueryRow(r.Context(), `
			SELECT dy.id::text, dy.event_id::text, dy.destination_id::text, dy.route_id::text,
			       dy.status, dy.attempt_count, dy.next_attempt_at, dy.delivered_at,
			       dy.response_status, COALESCE(dy.last_error,''), dy.created_at
			FROM deliveries dy
			JOIN events e ON e.id = dy.event_id
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE dy.id = $1::uuid AND p.organization_id::text = $2
		`, id, orgID(r)).Scan(&id2, &ev, &dst, &rt, &status, &attemptsN, &nextAt, &deliveredAt, &respStatus, &lastErr, &created)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "delivery not found"})
			return
		}
		m = map[string]any{
			"id": id2, "event_id": ev, "destination_id": dst, "route_id": rt,
			"status": status, "attempt_count": attemptsN, "next_attempt_at": nextAt,
			"delivered_at": deliveredAt, "response_status": respStatus,
			"last_error": lastErr, "created_at": created,
		}
		writeJSON(w, http.StatusOK, m)
	}
}

// replayDelivery resets one terminal delivery to pending for redelivery with
// the original payload. Non-terminal deliveries are rejected with 409.
func replayDelivery(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("delivery_id")
		var status string
		err := pool.QueryRow(r.Context(), `
			SELECT dy.status FROM deliveries dy
			JOIN events e ON e.id = dy.event_id
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE dy.id = $1::uuid AND p.organization_id::text = $2
		`, id, orgID(r)).Scan(&status)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "delivery not found"})
			return
		}
		if !canReplay(status) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "only terminal deliveries can be replayed"})
			return
		}
		if _, err := pool.Exec(r.Context(), `
			UPDATE deliveries SET status = 'pending', next_attempt_at = now(), updated_at = now()
			WHERE id = $1::uuid
		`, id); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "replay failed"})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"id": id, "status": "pending"})
	}
}

// batchReplayFilter is the validated form of POST /v1/deliveries/replay.
type batchReplayFilter struct {
	destinationID string
	status        string
	limit         int
}

func parseBatchReplay(body []byte) (batchReplayFilter, error) {
	var in struct {
		DestinationID string `json:"destination_id"`
		Status        string `json:"status"`
		Limit         int    `json:"limit"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return batchReplayFilter{}, err
	}
	f := batchReplayFilter{destinationID: in.DestinationID, status: in.Status, limit: in.Limit}
	if f.status == "" {
		f.status = "dead_letter"
	}
	if !canReplay(f.status) {
		return batchReplayFilter{}, errBadStatus
	}
	if f.limit <= 0 {
		f.limit = 100
	}
	if f.limit > 500 {
		f.limit = 500
	}
	return f, nil
}

var errBadStatus = errorString("only terminal delivery states can be replayed")

type errorString string

func (e errorString) Error() string { return string(e) }

// replayBatch resets up to limit terminal deliveries matching the filter.
func replayBatch(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		f, err := parseBatchReplay(body)
		if err != nil {
			if !strings.Contains(err.Error(), "only terminal") {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid filter"})
				return
			}
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		inner := `
			SELECT dy.id FROM deliveries dy
			JOIN events e ON e.id = dy.event_id
			JOIN environments env ON env.id = e.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE dy.status = $1 AND p.organization_id::text = $2`
		args := []any{f.status, orgID(r)}
		if f.destinationID != "" {
			args = append(args, f.destinationID)
			inner += " AND dy.destination_id = $" + strconv.Itoa(len(args)) + "::uuid"
		}
		args = append(args, f.limit)
		inner += " ORDER BY dy.created_at LIMIT $" + strconv.Itoa(len(args))
		query := `WITH cand AS (` + inner + `)
			UPDATE deliveries SET status = 'pending', next_attempt_at = now(), updated_at = now()
			WHERE id IN (SELECT id FROM cand) RETURNING id`
		rows, err := pool.Query(r.Context(), query, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "replay failed"})
			return
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			n++
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"replayed": n})
	}
}
