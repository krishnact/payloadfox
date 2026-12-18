// Route dry-run: evaluate a route's conditions against a sample payload
// without creating events or deliveries (PRD §5.8, OpenAPI §9.4).
package main

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/routing"
	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

// testRoute evaluates one route against caller-supplied sample data.
func testRoute(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeID := r.PathValue("route_id")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unreadable body"})
			return
		}
		var in struct {
			Payload   json.RawMessage `json:"payload"`
			EventType string          `json:"event_type"`
			Subject   string          `json:"subject"`
		}
		if err := json.Unmarshal(body, &in); err != nil || len(in.Payload) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "payload object required"})
			return
		}
		var condRaw []byte
		var srcKey string
		err = pool.QueryRow(r.Context(), `
			SELECT r.conditions, s.endpoint_key FROM routes r
			JOIN sources s ON s.id = r.source_id
			JOIN environments env ON env.id = r.environment_id
			JOIN projects p ON p.id = env.project_id
			WHERE r.id = $1::uuid AND p.organization_id::text = $2
		`, routeID, orgID(r)).Scan(&condRaw, &srcKey)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "route not found"})
			return
		}
		if dec, derr := secrets.Decrypt(srcKey, secrets.AADSourceEndpoint); derr == nil {
			srcKey = string(dec)
		}
		var rawConds []map[string]any
		if len(condRaw) > 0 {
			_ = json.Unmarshal(condRaw, &rawConds)
		}
		var conds []routing.Condition
		for _, c := range rawConds {
			conds = append(conds, c)
		}
		matched := routing.MatchAll(conds, in.Payload, in.EventType, in.Subject, srcKey)
		ids := []string{}
		if matched {
			rows, err := pool.Query(r.Context(), `
				SELECT dst.public_key FROM route_destinations rd
				JOIN destinations dst ON dst.id = rd.destination_id
				WHERE rd.route_id = $1::uuid AND rd.is_enabled AND dst.status = 'enabled'
				ORDER BY rd.execution_order
			`, routeID)
			if err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "query failed"})
				return
			}
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err == nil {
					ids = append(ids, id)
				}
			}
			rows.Close()
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"matched": matched, "matched_destination_ids": ids,
			"evaluated_conditions": len(conds),
		})
	}
}
