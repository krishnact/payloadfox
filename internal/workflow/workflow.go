// Package workflow executes versioned event workflows: a trigger (source +
// conditions) selects events, then ordered steps filter, reshape, and deliver
// them. Versions are immutable once published; executions pin the exact
// version that ran, so publishing never rewrites history (PRD §5.9).
package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/stacklab-cs/payloadfox/internal/routing"
	"github.com/stacklab-cs/payloadfox/internal/transformation"
)

// DB is the query surface shared by pools and transactions.
type DB interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Definition is a parsed workflow version. It has two shapes:
//   - legacy linear: trigger + ordered Steps (including nested switch branches)
//   - graph: trigger + Nodes + Edges (n8n-style DAG: fan-out, fan-in, branches)
//
// Exactly one of Steps or Nodes is used; Nodes takes precedence when present.
type Definition struct {
	Trigger Trigger     `json:"trigger"`
	Steps   []Step      `json:"steps,omitempty"`
	Nodes   []GraphNode `json:"nodes,omitempty"`
	Edges   []GraphEdge `json:"edges,omitempty"`
}

// IsGraph reports whether the definition uses the node/edge graph shape.
func (d Definition) IsGraph() bool { return len(d.Nodes) > 0 }

// Trigger selects events: optional source (uuid, public key, or endpoint key;
// empty matches any source) plus routing conditions over the event.
type Trigger struct {
	Source     string              `json:"source"`
	Conditions []routing.Condition `json:"conditions"`
}

// Step is one ordered action. Types: filter (stop unless conditions hold),
// transform (reshape working document), deliver (create a delivery carrying
// the current document as payload_override), delay (suspend the execution
// until now+duration_ms; a resume loop continues it afterwards), switch
// (run the first matching case's steps, else default).
type Step struct {
	Type        string              `json:"type"`
	Conditions  []routing.Condition `json:"conditions"`
	Ops         []transformation.Op `json:"ops"`
	Destination string              `json:"destination"`
	DurationMs  int64               `json:"duration_ms"`
	Cases       []SwitchCase        `json:"cases"`
	Default     []Step              `json:"default"`
}

// SwitchCase is one branch: when When matches, Steps run in order.
type SwitchCase struct {
	When  []routing.Condition `json:"when"`
	Steps []Step              `json:"steps"`
}

// MaxDelayMs caps a single delay step at 7 days: longer waits belong in
// scheduled workflows, not in a suspended execution.
const MaxDelayMs = int64(7 * 24 * time.Hour / time.Millisecond)

// Parse decodes a stored definition.
func Parse(raw []byte) (Definition, error) {
	var d Definition
	if err := json.Unmarshal(raw, &d); err != nil {
		return d, fmt.Errorf("invalid definition: %w", err)
	}
	return d, nil
}

// Validate returns human-readable problems; empty means the definition is
// runnable. Validation is also enforced at draft-save time by the API.
func Validate(d Definition) []string {
	if len(d.Nodes) > 0 {
		if len(d.Steps) > 0 {
			return []string{"definition cannot mix steps and nodes"}
		}
		return validateGraph(d)
	}
	var errs []string
	if len(d.Steps) == 0 {
		errs = append(errs, "workflow needs at least one step")
	}
	seenDeliver := hasDeliver(d.Steps)
	for i, s := range d.Steps {
		switch s.Type {
		case "filter":
			if len(s.Conditions) == 0 {
				errs = append(errs, fmt.Sprintf("step %d (filter): needs conditions", i))
			}
		case "transform":
			if len(s.Ops) == 0 {
				errs = append(errs, fmt.Sprintf("step %d (transform): needs ops", i))
			}
			for j, op := range s.Ops {
				if op.Op == "" {
					errs = append(errs, fmt.Sprintf("step %d op %d: missing op name", i, j))
				}
			}
		case "deliver":
			if s.Destination == "" {
				errs = append(errs, fmt.Sprintf("step %d (deliver): needs destination", i))
			}
		case "delay":
			if s.DurationMs <= 0 || s.DurationMs > MaxDelayMs {
				errs = append(errs, fmt.Sprintf("step %d (delay): duration_ms must be 1..%d", i, MaxDelayMs))
			}
		case "switch":
			errs = append(errs, validateSteps(s.Cases, s.Default, i)...)
		default:
			errs = append(errs, fmt.Sprintf("step %d: unknown type %q", i, s.Type))
		}
	}
	if !seenDeliver {
		errs = append(errs, "workflow needs at least one deliver step")
	}
	return errs
}

// hasDeliver reports whether any step (including inside switch branches)
// delivers. A workflow whose only deliveries are conditional is legitimate,
// so the check is recursive rather than top-level only.
func hasDeliver(steps []Step) bool {
	for _, s := range steps {
		if s.Type == "deliver" {
			return true
		}
		if s.Type == "switch" {
			for _, c := range s.Cases {
				if hasDeliver(c.Steps) {
					return true
				}
			}
			if hasDeliver(s.Default) {
				return true
			}
		}
	}
	return false
}

// validateSteps checks switch branches recursively. Delays may only suspend
// at the top level: a suspended branch cannot be resumed by index.
func validateSteps(cases []SwitchCase, def []Step, parent int) []string {
	var errs []string
	if len(cases) == 0 {
		errs = append(errs, fmt.Sprintf("step %d (switch): needs at least one case", parent))
	}
	check := func(steps []Step, where string) {
		for j, s := range steps {
			if s.Type == "delay" {
				errs = append(errs, fmt.Sprintf("step %d (switch %s step %d): delay only allowed at top level", parent, where, j))
			}
			if s.Type == "switch" {
				errs = append(errs, validateSteps(s.Cases, s.Default, j)...)
			}
			if s.Type == "filter" && len(s.Conditions) == 0 {
				errs = append(errs, fmt.Sprintf("step %d (switch %s step %d filter): needs conditions", parent, where, j))
			}
			if s.Type == "transform" && len(s.Ops) == 0 {
				errs = append(errs, fmt.Sprintf("step %d (switch %s step %d transform): needs ops", parent, where, j))
			}
			if s.Type == "deliver" && s.Destination == "" {
				errs = append(errs, fmt.Sprintf("step %d (switch %s step %d deliver): needs destination", parent, where, j))
			}
			if s.Type != "filter" && s.Type != "transform" && s.Type != "deliver" && s.Type != "switch" {
				errs = append(errs, fmt.Sprintf("step %d (switch %s step %d): unknown type %q", parent, where, j, s.Type))
			}
		}
	}
	for i, c := range cases {
		if len(c.Steps) == 0 {
			errs = append(errs, fmt.Sprintf("step %d (switch case %d): needs steps", parent, i))
		}
		check(c.Steps, fmt.Sprintf("case %d", i))
	}
	if def != nil {
		check(def, "default")
	}
	return errs
}

// MatchTrigger reports whether the definition's trigger selects the event.
func MatchTrigger(d Definition, raw []byte, eventType, subject, sourceID, sourceKey, endpointKey string) bool {
	if s := d.Trigger.Source; s != "" && s != sourceID && s != sourceKey && s != endpointKey {
		return false
	}
	return routing.MatchAll(d.Trigger.Conditions, raw, eventType, subject, sourceKey)
}

// StepTrace describes one executed step for the execution context and for
// dry-run test responses.
type StepTrace struct {
	Type       string   `json:"type"`
	Status     string   `json:"status"` // ok | filtered | failed
	Deliveries []string `json:"deliveries,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// ExecParams carries everything Execute needs; ResolveDest maps a deliver
// step's destination reference (uuid or public key) to a destination id.
type ExecParams struct {
	WorkflowID  string
	VersionID   string
	EventID     string
	EventType   string
	Subject     string
	SourceKey   string
	Raw         []byte
	ResolveDest func(ctx context.Context, ref string) (string, error)
}

// execState is the resumable progress of one execution.
type execState struct {
	Working    map[string]any
	Traces     []StepTrace
	Next       int
	Done       map[string]bool
	Active     map[string]bool
	EdgeActive map[string]bool
}

// eventSnap is the trigger-time event snapshot stored with the execution so
// resumed steps evaluate the same condition inputs.
type eventSnap struct {
	Type      string `json:"type"`
	Subject   string `json:"subject"`
	SourceKey string `json:"source"`
}

// Execute runs the definition inside the caller's transaction: execution row,
// transformed document, and delivery rows commit atomically, so a crash
// re-runs cleanly (at-least-once: destinations may see a retry). A delay step
// suspends instead of finishing: the caller must resume later via
// ResumeExecution once resume_at passes.
func Execute(ctx context.Context, db DB, def Definition, p ExecParams) (execID string, filtered bool, err error) {
	working, err := mustObject(p.Raw)
	if err != nil {
		return "", false, err
	}
	if def.IsGraph() {
		return executeGraph(ctx, db, def, p)
	}
	st := &execState{Working: working}
	ev := eventSnap{Type: p.EventType, Subject: p.Subject, SourceKey: p.SourceKey}
	err = db.QueryRow(ctx, `
		INSERT INTO workflow_executions (workflow_id, workflow_version_id, event_id, status, execution_context)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'running', $4::jsonb)
		RETURNING id::text
	`, p.WorkflowID, p.VersionID, p.EventID, string(snapshot(ev, st))).Scan(&execID)
	if err != nil {
		return "", false, fmt.Errorf("execution record: %w", err)
	}
	var outcome string
	outcome, err = runSteps(ctx, db, def, execID, ev, p.EventID, st, p.ResolveDest)
	if err != nil {
		return "", false, err
	}
	return execID, outcome == "filtered", nil
}

// ResumeExecution continues a suspended execution from its saved step. The
// caller must hold the execution row (FOR UPDATE) inside a transaction.
func ResumeExecution(ctx context.Context, db DB, execID string, resolveDest func(ctx context.Context, ref string) (string, error)) error {
	var status, defRaw, ctxRaw string
	err := db.QueryRow(ctx, `
		SELECT x.status, v.definition::text, x.execution_context::text
		FROM workflow_executions x
		JOIN workflow_versions v ON v.id = x.workflow_version_id
		WHERE x.id = $1::uuid
	`, execID).Scan(&status, &defRaw, &ctxRaw)
	if err != nil {
		return fmt.Errorf("resume load: %w", err)
	}
	if status != "suspended" {
		return fmt.Errorf("execution is %s, not suspended", status)
	}
	def, err := Parse([]byte(defRaw))
	if err != nil {
		return err
	}
	var snap struct {
		Steps      []StepTrace     `json:"steps"`
		Working    map[string]any  `json:"working"`
		Next       int             `json:"next"`
		Event      eventSnap       `json:"event"`
		Done       map[string]bool `json:"done"`
		Active     map[string]bool `json:"active"`
		EdgeActive map[string]bool `json:"edge_active"`
	}
	if err := json.Unmarshal([]byte(ctxRaw), &snap); err != nil {
		return fmt.Errorf("resume state: %w", err)
	}
	var eventID string
	if err := db.QueryRow(ctx, `SELECT event_id::text FROM workflow_executions WHERE id = $1::uuid`, execID).Scan(&eventID); err != nil {
		return err
	}
	st := &execState{
		Working: snap.Working, Traces: snap.Steps, Next: snap.Next,
		Done: snap.Done, Active: snap.Active, EdgeActive: snap.EdgeActive,
	}
	if def.IsGraph() {
		_, err = runGraph(ctx, db, def, execID, snap.Event, eventID, st, resolveDest)
		return err
	}
	_, err = runSteps(ctx, db, def, execID, snap.Event, eventID, st, resolveDest)
	return err
}

// runSteps executes steps from state.Next, persisting terminal and suspended
// states. It returns the outcome: succeeded, filtered, or suspended.
// stepAction results from one step: next continues, brk stops the enclosing
// branch (filter miss inside switch), filtered/suspended/failed end the run.
type stepAction int

const (
	actNext stepAction = iota
	actBreak
	actFiltered
	actSuspended
	actFailed
)

// runner carries execution context through steps and nested branches.
type runner struct {
	ctx         context.Context
	db          DB
	execID      string
	ev          eventSnap
	eventID     string
	st          *execState
	resolveDest func(ctx context.Context, ref string) (string, error)
}

func runSteps(ctx context.Context, db DB, def Definition, execID string, ev eventSnap, eventID string, st *execState, resolveDest func(ctx context.Context, ref string) (string, error)) (string, error) {
	r := &runner{ctx: ctx, db: db, execID: execID, ev: ev, eventID: eventID, st: st, resolveDest: resolveDest}
	for i := st.Next; i < len(def.Steps); i++ {
		st.Next = i + 1
		act, err := r.execStep(&def.Steps[i], true)
		if err != nil {
			return "", err
		}
		switch act {
		case actFiltered:
			if err := persist(ctx, db, execID, "filtered", nil, ev, st); err != nil {
				return "", err
			}
			return "filtered", nil
		case actSuspended:
			return "suspended", nil
		case actFailed:
			return "failed", err
		}
	}
	if err := persist(ctx, db, execID, "succeeded", nil, ev, st); err != nil {
		return "", err
	}
	return "succeeded", nil
}

// execStep runs one step. A top-level filter miss ends the run as filtered;
// a nested filter miss only stops its branch (actBreak). Delay suspends the
// whole execution and is only legal at the top level.
func (r *runner) execStep(s *Step, top bool) (stepAction, error) {
	fail := func(typ, msg string) (stepAction, error) {
		r.st.Traces = append(r.st.Traces, StepTrace{Type: typ, Status: "failed", Error: msg})
		if perr := persist(r.ctx, r.db, r.execID, "failed", nil, r.ev, r.st); perr != nil {
			return actFailed, perr
		}
		return actFailed, fmt.Errorf("%s: %s", typ, msg)
	}
	switch s.Type {
	case "filter":
		if !routing.MatchAll(s.Conditions, mustJSON(r.st.Working), r.ev.Type, r.ev.Subject, r.ev.SourceKey) {
			if top {
				r.st.Traces = append(r.st.Traces, StepTrace{Type: "filter", Status: "filtered"})
				return actFiltered, nil
			}
			r.st.Traces = append(r.st.Traces, StepTrace{Type: "filter", Status: "ok (branch skipped)"})
			return actBreak, nil
		}
		r.st.Traces = append(r.st.Traces, StepTrace{Type: "filter", Status: "ok"})
		return actNext, nil
	case "transform":
		shaped, _, err := transformation.Apply(mustJSON(r.st.Working), s.Ops)
		if err != nil {
			return fail("transform", err.Error())
		}
		var next map[string]any
		if err := json.Unmarshal(shaped, &next); err != nil {
			return actFailed, err
		}
		r.st.Working = next
		r.st.Traces = append(r.st.Traces, StepTrace{Type: "transform", Status: "ok"})
		return actNext, nil
	case "deliver":
		destID, err := r.resolveDest(r.ctx, s.Destination)
		if err != nil {
			return fail("deliver", err.Error())
		}
		payload, _ := json.Marshal(r.st.Working)
		var delID string
		err = r.db.QueryRow(r.ctx, `
			INSERT INTO deliveries (event_id, route_id, destination_id, payload_override)
			VALUES ($1::uuid, NULL, $2::uuid, $3::jsonb)
			RETURNING id::text
		`, r.eventID, destID, string(payload)).Scan(&delID)
		if err != nil {
			return actFailed, fmt.Errorf("delivery insert: %w", err)
		}
		r.st.Traces = append(r.st.Traces, StepTrace{Type: "deliver", Status: "ok", Deliveries: []string{delID}})
		return actNext, nil
	case "delay":
		if !top {
			return fail("delay", "delay only allowed at top level")
		}
		if s.DurationMs <= 0 || s.DurationMs > MaxDelayMs {
			return fail("delay", "duration out of range")
		}
		r.st.Traces = append(r.st.Traces, StepTrace{Type: "delay", Status: "ok"})
		resume := time.Now().Add(time.Duration(s.DurationMs) * time.Millisecond)
		if err := persist(r.ctx, r.db, r.execID, "suspended", &resume, r.ev, r.st); err != nil {
			return actFailed, err
		}
		return actSuspended, nil
	case "switch":
		branch := s.Default
		for _, c := range s.Cases {
			if routing.MatchAll(c.When, mustJSON(r.st.Working), r.ev.Type, r.ev.Subject, r.ev.SourceKey) {
				branch = c.Steps
				break
			}
		}
		r.st.Traces = append(r.st.Traces, StepTrace{Type: "switch", Status: "ok"})
		for j := range branch {
			act, err := r.execStep(&branch[j], false)
			if err != nil {
				return act, err
			}
			switch act {
			case actBreak:
				return actNext, nil
			case actNext:
			default:
				return act, nil
			}
		}
		return actNext, nil
	default:
		return fail(s.Type, "unknown step type")
	}
}

// persist writes progress; terminal states also stamp completed_at.
func persist(ctx context.Context, db DB, execID, status string, resumeAt *time.Time, ev eventSnap, st *execState) error {
	tb, _ := json.Marshal(map[string]any{
		"steps": st.Traces, "working": st.Working, "next": st.Next, "event": ev,
		"done": st.Done, "active": st.Active, "edge_active": st.EdgeActive,
	})
	var ra any
	if resumeAt != nil {
		ra = *resumeAt
	}
	_, err := db.Exec(ctx, `
		UPDATE workflow_executions
		SET status = $2::varchar, resume_at = $3, completed_at = CASE WHEN $2::varchar IN ('succeeded','filtered','failed') THEN now() ELSE completed_at END,
		    execution_context = $4
		WHERE id = $1::uuid
	`, execID, status, ra, string(tb))
	return err
}

func snapshot(ev eventSnap, st *execState) string {
	b, _ := json.Marshal(map[string]any{
		"steps": st.Traces, "working": st.Working, "next": st.Next, "event": ev,
		"done": st.Done, "active": st.Active, "edge_active": st.EdgeActive,
	})
	return string(b)
}

func mustObject(raw []byte) (map[string]any, error) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("invalid event payload: %w", err)
	}
	working, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("event payload must be a JSON object")
	}
	return working, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// DryRun evaluates trigger + steps without side effects for the test endpoint.
// It returns the transformed preview document and referenced destinations.
func DryRun(def Definition, raw []byte, eventType, subject, sourceKey string) (matched bool, preview []byte, dests []string, err error) {
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false, nil, nil, fmt.Errorf("invalid payload: %w", err)
	}
	working, ok := doc.(map[string]any)
	if !ok {
		return false, nil, nil, fmt.Errorf("payload must be a JSON object")
	}
	if def.IsGraph() {
		w2, d2, derr := dryGraph(def, working, eventType, subject, sourceKey)
		if derr != nil {
			return true, nil, nil, derr
		}
		return true, mustJSON(w2), d2, nil
	}
	w2, d2, derr := drySteps(working, def.Steps, eventType, subject, sourceKey, dests)
	if derr != nil {
		return true, nil, nil, derr
	}
	return true, mustJSON(w2), d2, nil
}

// drySteps previews a step list. A filter miss stops the enclosing list only
// (branch or workflow); delay steps are no-ops in previews.
func drySteps(working map[string]any, steps []Step, eventType, subject, sourceKey string, dests []string) (map[string]any, []string, error) {
	for _, s := range steps {
		switch s.Type {
		case "filter":
			if !routing.MatchAll(s.Conditions, mustJSON(working), eventType, subject, sourceKey) {
				return working, dests, nil // stop this list only
			}
		case "transform":
			shaped, _, err := transformation.Apply(mustJSON(working), s.Ops)
			if err != nil {
				return nil, nil, err
			}
			var next map[string]any
			if err := json.Unmarshal(shaped, &next); err != nil {
				return nil, nil, err
			}
			working = next
		case "deliver":
			dests = append(dests, s.Destination)
		case "delay":
		case "switch":
			branch := s.Default
			for _, c := range s.Cases {
				if routing.MatchAll(c.When, mustJSON(working), eventType, subject, sourceKey) {
					branch = c.Steps
					break
				}
			}
			var err error
			working, dests, err = drySteps(working, branch, eventType, subject, sourceKey, dests)
			if err != nil {
				return nil, nil, err
			}
		default:
			return nil, nil, fmt.Errorf("unknown step type %q", s.Type)
		}
	}
	return working, dests, nil
}

// DryRunMatch reports trigger selection only.
func DryRunMatch(def Definition, raw []byte, eventType, subject, sourceID, sourceKey, endpointKey string) bool {
	return MatchTrigger(def, raw, eventType, subject, sourceID, sourceKey, endpointKey)
}
