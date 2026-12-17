package delivery

// Unit tests cover the pure decision paths only (no live database): the SQL
// gating for sequential fan-out lives in ClaimDue/settle and is exercised by
// the smoke script against a real Postgres.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestSupportedDestMode(t *testing.T) {
	tests := []struct {
		mode string
		want bool
	}{
		{"parallel", true},
		{"sequential", true},
		{"load_balanced", false},
		{"", false},
		{"Parallel", false},
		{"first_match", false},
	}
	for _, tc := range tests {
		t.Run(tc.mode, func(t *testing.T) {
			if got := SupportedDestMode(tc.mode); got != tc.want {
				t.Fatalf("SupportedDestMode(%q) = %v, want %v", tc.mode, got, tc.want)
			}
		})
	}
}

func TestUnsupportedModeError(t *testing.T) {
	// The same text is the API 400 body and the dead_letter last_error, so it
	// must name the mode and the supported alternatives.
	msg := UnsupportedModeError("load_balanced")
	for _, want := range []string{"load_balanced", "not implemented", "parallel", "sequential"} {
		if !contains(msg, want) {
			t.Errorf("UnsupportedModeError missing %q in %q", want, msg)
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

// ---------- fakes ----------

type routeRow struct {
	id, mode, match string
	conds           json.RawMessage
}

// fakeRows implements pgx.Rows over preloaded route rows.
type fakeRows struct {
	rows []routeRow
	i    int
	cur  []any
}

func (r *fakeRows) Close()     {}
func (r *fakeRows) Err() error { return nil }
func (r *fakeRows) CommandTag() pgconn.CommandTag {
	return pgconn.NewCommandTag("SELECT " + strconv.Itoa(len(r.rows)))
}
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) TypeMap() *pgtype.Map                         { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return r.cur, nil }

func (r *fakeRows) Next() bool {
	if r.i >= len(r.rows) {
		r.cur = nil
		return false
	}
	row := r.rows[r.i]
	r.i++
	conds := []byte(row.conds)
	r.cur = []any{row.id, row.mode, row.match, conds}
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.cur == nil {
		return fmt.Errorf("scan without row")
	}
	for i, d := range dest {
		switch p := d.(type) {
		case *string:
			*p, _ = r.cur[i].(string)
		case *[]byte:
			*p, _ = r.cur[i].([]byte)
		default:
			return fmt.Errorf("unsupported scan dest %T", d)
		}
	}
	return nil
}

type fakeExec struct {
	query string
	args  []any
}

// fakeDB records Exec statements; Query always serves the canned routes.
type fakeDB struct {
	rows     []routeRow
	execs    []fakeExec
	queryErr error
	execErr  error
	affected int64 // rows reported per Exec
}

func (f *fakeDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if f.queryErr != nil {
		return nil, f.queryErr
	}
	return &fakeRows{rows: f.rows}, nil
}

func (f *fakeDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.execs = append(f.execs, fakeExec{query: sql, args: args})
	if f.execErr != nil {
		return pgconn.CommandTag{}, f.execErr
	}
	return pgconn.NewCommandTag("INSERT 0 " + strconv.FormatInt(f.affected, 10)), nil
}

// ---------- ResolveMatches ----------

func TestResolveMatchesModeHandling(t *testing.T) {
	eqCond := json.RawMessage(`[{"field":"data.status","operator":"equals","value":"paid"}]`)
	neCond := json.RawMessage(`[{"field":"data.status","operator":"equals","value":"failed"}]`)
	badCond := json.RawMessage(`{"oops":`)

	tests := []struct {
		name string
		rows []routeRow
		// expectations on recorded Exec calls, in order.
		wantNormal    []string // route ids that must get the plain INSERT
		wantPermanent []string // route ids that must get the dead_letter INSERT
	}{
		{
			name:       "parallel creates plain deliveries",
			rows:       []routeRow{{id: "r1", mode: "parallel", match: "all_matching"}},
			wantNormal: []string{"r1"},
		},
		{
			name:       "sequential creates plain deliveries too (gating happens at claim)",
			rows:       []routeRow{{id: "r2", mode: "sequential", match: "all_matching"}},
			wantNormal: []string{"r2"},
		},
		{
			name:          "load_balanced becomes visible permanent failure",
			rows:          []routeRow{{id: "r3", mode: "load_balanced", match: "all_matching"}},
			wantPermanent: []string{"r3"},
		},
		{
			name:          "nonsense mode also surfaces, never silently skipped",
			rows:          []routeRow{{id: "r4", mode: "round_robin", match: "all_matching"}},
			wantPermanent: []string{"r4"},
		},
		{
			name:          "no match creates nothing, even with bad mode",
			rows:          []routeRow{{id: "r5", mode: "load_balanced", match: "all_matching", conds: neCond}},
			wantNormal:    nil,
			wantPermanent: nil,
		},
		{
			name:       "bad conditions JSON skips route",
			rows:       []routeRow{{id: "r6", mode: "parallel", match: "all_matching", conds: badCond}},
			wantNormal: nil,
		},
		{
			name: "first_match stops after unsupported-mode route",
			rows: []routeRow{
				{id: "r7", mode: "load_balanced", match: "first_match"},
				{id: "r8", mode: "parallel", match: "all_matching"},
			},
			wantPermanent: []string{"r7"},
		},
		{
			name: "first_match stops after plain route",
			rows: []routeRow{
				{id: "r9", mode: "sequential", match: "first_match"},
				{id: "r10", mode: "parallel", match: "all_matching"},
			},
			wantNormal: []string{"r9"},
		},
		{
			name: "all_matching processes every route",
			rows: []routeRow{
				{id: "r11", mode: "load_balanced", match: "all_matching", conds: eqCond},
				{id: "r12", mode: "sequential", match: "all_matching", conds: eqCond},
			},
			wantNormal:    []string{"r12"},
			wantPermanent: []string{"r11"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeDB{rows: tc.rows, affected: 1}
			raw := json.RawMessage(`{"status":"paid"}`)
			if err := ResolveMatches(context.Background(), db, "ev1", "env1", "src1", "payment.settled", "sub", "key", raw); err != nil {
				t.Fatalf("ResolveMatches: %v", err)
			}
			seenNormal, seenPermanent := map[string]bool{}, map[string]bool{}
			for _, e := range db.execs {
				perma := contains(e.query, "'dead_letter'")
				if perma && !contains(e.query, "last_error") {
					t.Errorf("permanent insert must set last_error: %s", e.query)
				}
				if !contains(e.query, "ON CONFLICT (event_id, route_id, destination_id) DO NOTHING") {
					t.Errorf("insert must stay dedupe-safe: %s", e.query)
				}
				routeID, _ := e.args[1].(string)
				if perma {
					seenPermanent[routeID] = true
					errText, _ := e.args[2].(string)
					if !contains(errText, "not implemented") {
						t.Errorf("permanent delivery last_error %q must explain the skip", errText)
					}
				} else {
					seenNormal[routeID] = true
				}
			}
			for _, id := range tc.wantNormal {
				if !seenNormal[id] {
					t.Errorf("route %s: expected plain delivery insert, execs=%d", id, len(db.execs))
				}
			}
			for _, id := range tc.wantPermanent {
				if !seenPermanent[id] {
					t.Errorf("route %s: expected dead_letter insert, execs=%d", id, len(db.execs))
				}
			}
			if got, want := len(db.execs), len(tc.wantNormal)+len(tc.wantPermanent); got != want {
				t.Errorf("exec count = %d, want %d", got, want)
			}
		})
	}
}

func TestResolveUnsupportedLogsOnce(t *testing.T) {
	mode := "once-" + t.Name() // unique: the log-once map is package state
	var buf bytes.Buffer
	std := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(std)

	for i := 0; i < 3; i++ {
		db := &fakeDB{rows: []routeRow{{id: "rz", mode: mode, match: "all_matching"}}, affected: 1}
		if err := ResolveMatches(context.Background(), db, "ev", "env", "src", "t", "s", "k", nil); err != nil {
			t.Fatalf("ResolveMatches: %v", err)
		}
		if len(db.execs) != 1 {
			t.Fatalf("every event must still get a dead_letter delivery, execs=%d", len(db.execs))
		}
	}
	if n := strings.Count(buf.String(), "not implemented"); n != 1 {
		t.Errorf("expected exactly 1 log line, got %d:\n%s", n, buf.String())
	}
}

func TestResolveMatchesErrorsPropagate(t *testing.T) {
	t.Run("query error", func(t *testing.T) {
		db := &fakeDB{queryErr: fmt.Errorf("db down")}
		if err := ResolveMatches(context.Background(), db, "ev", "env", "src", "t", "s", "k", nil); err == nil {
			t.Fatal("expected error from Query")
		}
	})
	t.Run("exec error on permanent insert", func(t *testing.T) {
		db := &fakeDB{rows: []routeRow{{id: "rx", mode: "load_balanced", match: "all_matching"}}, execErr: fmt.Errorf("insert failed")}
		if err := ResolveMatches(context.Background(), db, "ev", "env", "src", "t", "s", "k", nil); err == nil {
			t.Fatal("expected error from Exec")
		}
	})
}
