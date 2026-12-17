package delivery

import (
	"context"
	"encoding/json"
	"log"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stacklab-cs/payloadfox/internal/routing"
)

// DB is the query surface shared by pools and transactions.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// unsupportedWarned keeps the resolve-time warning to one line per mode:
// without it, every event hitting a legacy unimplemented-mode route logs.
var unsupportedWarned sync.Map // mode -> struct{}

// ResolveMatches finds enabled routes for the event's source, evaluates their
// conditions, and creates one delivery per (route, destination). Deduplication
// is enforced by deliveries(event_id, route_id, destination_id), so resolve is
// safe to re-run.
//
// Fan-out mode handling (destination_mode, see modes.go):
//   - parallel:   every delivery is claimable immediately.
//   - sequential: the same rows are created; ClaimDue releases them one at a
//     time in execution_order and settle cancels the tail on a permanent
//     failure. No resolve-time difference.
//   - anything else (e.g. load_balanced): the mode is NOT silently executed
//     as parallel and NOT silently skipped: resolve logs once and creates a
//     dead_letter delivery per destination whose last_error names the mode, so
//     the event explorer shows why nothing was sent. The API rejects such
//     modes at create/patch; this path only catches legacy/manual rows.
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
		if !SupportedDestMode(r.mode) {
			if _, seen := unsupportedWarned.LoadOrStore(r.mode, struct{}{}); !seen {
				log.Printf("route %s: %s", r.id, UnsupportedModeError(r.mode))
			}
			if err := recordUnsupportedMode(ctx, db, eventID, r.id, r.mode); err != nil {
				return err
			}
			if r.match == "first_match" {
				break
			}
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

// recordUnsupportedMode turns a match on an unimplemented fan-out mode into
// visible permanent failures instead of nothing. Same destination filter as
// the normal insert, and ON CONFLICT DO NOTHING keeps re-resolves quiet.
func recordUnsupportedMode(ctx context.Context, db DB, eventID, routeID, mode string) error {
	_, err := db.Exec(ctx, `
		INSERT INTO deliveries (event_id, route_id, destination_id, status, last_error)
		SELECT $1::uuid, $2::uuid, rd.destination_id, 'dead_letter', $3
		FROM route_destinations rd
		JOIN destinations dst ON dst.id = rd.destination_id
		WHERE rd.route_id = $2::uuid AND rd.is_enabled
		  AND dst.status = 'enabled'
		ON CONFLICT (event_id, route_id, destination_id) DO NOTHING
	`, eventID, routeID, UnsupportedModeError(mode))
	return err
}
