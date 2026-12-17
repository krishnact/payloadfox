// Usage metering reads: per-tenant metric totals over a time window.
// Backs billing reconciliation without depending on dashboard aggregation
// (PRD §12.3).
package main

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/tenant"
)

// getUsage returns summed quantities grouped by metric. Optional filters:
// metric, from/to (RFC3339, default last 30 days), environment_id (only when
// the key is org-wide; env-scoped keys are always filtered to their env).
func getUsage(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		from, okFrom := parseTime(q.Get("from"))
		to, okTo := parseTime(q.Get("to"))
		if (q.Get("from") != "" && !okFrom) || (q.Get("to") != "" && !okTo) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "from/to must be RFC3339"})
			return
		}
		env := tenant.EnvironmentID(r.Context())
		if q.Get("environment_id") != "" {
			if env != "" && q.Get("environment_id") != env {
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "outside key scope"})
				return
			}
			env = q.Get("environment_id")
		}
		args := []any{orgID(r)}
		cond := "organization_id::text = $1"
		if env != "" {
			args = append(args, env)
			cond += " AND environment_id = $" + strconv.Itoa(len(args)) + "::uuid"
		}
		if v := q.Get("metric"); v != "" {
			args = append(args, v)
			cond += " AND metric = $" + strconv.Itoa(len(args))
		}
		if okFrom {
			args = append(args, from)
			cond += " AND period_start >= $" + strconv.Itoa(len(args))
		}
		if okTo {
			args = append(args, to)
			cond += " AND period_start <= $" + strconv.Itoa(len(args))
		}
		rows, err := pool.Query(r.Context(), `
			SELECT metric, COALESCE(sum(quantity),0)::bigint FROM usage_records
			WHERE `+cond+` GROUP BY metric ORDER BY metric
		`, args...)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
			return
		}
		defer rows.Close()
		out := map[string]int64{}
		for rows.Next() {
			var m string
			var n int64
			if err := rows.Scan(&m, &n); err != nil {
				continue
			}
			out[m] = n
		}
		writeJSON(w, http.StatusOK, map[string]any{"data": out})
	}
}
