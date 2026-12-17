package delivery

import (
	"context"
	"encoding/json"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stacklab-cs/payloadfox/internal/routing"
)

// DB is the query surface shared by pools and transactions.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ResolveMatches finds enabled routes for the event's source, evaluates their
// conditions, and creates one delivery per (route, destination). Deduplication
// is enforced by deliveries(event_id, route_id, destination_id), so resolve is
// safe to re-run. Non-parallel destination modes are skipped (next increment)
// rather than silently executed as parallel.
func ResolveMatches(ctx context.Context, db DB, eventID, envID, sourceID, eventType, subject, sourceKey string, raw []byte) error {
	type route struct {
		id, mode, match string
		conds           []byte
	}
	rows, err := db.Query(ctx, `
		SELECT id::text, destination_mode, match_mode, conditions FROM routes
		WHERE environment_id = $1::uuid AND source_id = $2::uuid AND status = 'enabled'
		ORDER BY priority ASC
	`, envID, sourceID)
	if err != nil {
		return err
	}
	var routes []route
	for rows.Next() {
		var r route
		if err := rows.Scan(&r.id, &r.mode, &r.match, &r.conds); err != nil {
			rows.Close()
			return err
		}
		routes = append(routes, r)
	}
	rows.Close()
	if rows.Err() != nil {
		return rows.Err()
	}

	for _, r := range routes {
		var conds []routing.Condition
		if len(r.conds) > 0 {
			var rawConds []map[string]any
			if err := json.Unmarshal(r.conds, &rawConds); err != nil {
				log.Printf("route %s: bad conditions: %v", r.id, err)
				continue
			}
			for _, c := range rawConds {
				conds = append(conds, c)
			}
		}
		if !routing.MatchAll(conds, raw, eventType, subject, sourceKey) {
			continue
		}
		if r.mode != "parallel" {
			log.Printf("route %s: mode %s not implemented, skipped", r.id, r.mode)
			continue
		}
		tag, err := db.Exec(ctx, `
			INSERT INTO deliveries (event_id, route_id, destination_id)
			SELECT $1::uuid, $2::uuid, rd.destination_id
			FROM route_destinations rd
			JOIN destinations dst ON dst.id = rd.destination_id
			WHERE rd.route_id = $2::uuid AND rd.is_enabled
			  AND dst.status = 'enabled'
			ON CONFLICT (event_id, route_id, destination_id) DO NOTHING
		`, eventID, r.id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			log.Printf("route %s matched: %d deliveries", r.id, tag.RowsAffected())
		}
		if r.match == "first_match" {
			break
		}
	}
	return nil
}
