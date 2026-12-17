package delivery

// cancelSequentialTail is a single SQL statement, so unit tests can only pin
// its contract (guards present, args passed, count returned); the state
// machine itself needs a live DB and is covered by scripts/smoke.sh.

import (
	"context"
	"strings"
	"testing"
)

func TestCancelSequentialTail(t *testing.T) {
	tests := []struct {
		name      string
		affected  int64
		wantCount int64
	}{
		{"cancels later siblings", 3, 3},
		{"no tail, no rows", 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := &fakeDB{affected: tc.affected}
			n, err := cancelSequentialTail(context.Background(), db, "del-1")
			if err != nil {
				t.Fatalf("cancelSequentialTail: %v", err)
			}
			if n != tc.wantCount {
				t.Errorf("count = %d, want %d", n, tc.wantCount)
			}
			if len(db.execs) != 1 {
				t.Fatalf("execs = %d, want 1", len(db.execs))
			}
			if got, _ := db.execs[0].args[0].(string); got != "del-1" {
				t.Errorf("args[0] = %q, want the failed delivery id", got)
			}
			q := db.execs[0].query
			for _, must := range []string{
				"destination_mode = 'sequential'",         // never touch parallel routes
				"sc.execution_order > fc.execution_order", // only the not-yet-run tail
				"s.status IN ('pending','retrying')",      // never overwrite finished rows
				"status = 'cancelled'",                    // terminal state from the existing CHECK
				"AND s.id <> f.id",                        // the dead one keeps its dead_letter row
			} {
				if !strings.Contains(q, must) {
					t.Errorf("cancel SQL missing %q:\n%s", must, q)
				}
			}
		})
	}
}

func TestCancelSequentialTailError(t *testing.T) {
	db := &fakeDB{execErr: context.DeadlineExceeded}
	if _, err := cancelSequentialTail(context.Background(), db, "del-1"); err == nil {
		t.Fatal("expected exec error to propagate so settle rolls back")
	}
}
