package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/stacklab-cs/payloadfox/internal/routing"
	"github.com/stacklab-cs/payloadfox/internal/transformation"
)

// GraphNode is one node in the node/edge workflow graph. Trigger is implicit
// (the definition's Trigger) and is addressed by the reserved id "trigger".
type GraphNode struct {
	ID          string              `json:"id"`
	Type        string              `json:"type"`
	Label       string              `json:"label,omitempty"`
	Conditions  []routing.Condition `json:"conditions,omitempty"`
	Ops         []transformation.Op `json:"ops,omitempty"`
	Destination string              `json:"destination,omitempty"`
	DurationMs  int64               `json:"duration_ms,omitempty"`
	Cases       []GraphCase         `json:"cases,omitempty"`
	X           float64             `json:"x,omitempty"`
	Y           float64             `json:"y,omitempty"`
}

// GraphCase is one switch branch condition list. Outgoing edges select a
// branch with Branch "case:<index>" or "default".
type GraphCase struct {
	When []routing.Condition `json:"when"`
}

// GraphEdge connects trigger or a node to a node. Branch is set only on edges
// leaving a switch node: "case:<i>" or "default".
type GraphEdge struct {
	ID     string `json:"id,omitempty"`
	From   string `json:"from"`
	To     string `json:"to"`
	Branch string `json:"branch,omitempty"`
}

// CollectDestinations returns every destination reference used by deliver steps
// in either definition shape (including nested switch branches and graph nodes).
func CollectDestinations(d Definition) []string {
	var out []string
	var walkSteps func([]Step)
	walkSteps = func(steps []Step) {
		for _, s := range steps {
			if s.Type == "deliver" && s.Destination != "" {
				out = append(out, s.Destination)
			}
			if s.Type == "switch" {
				for _, c := range s.Cases {
					walkSteps(c.Steps)
				}
				walkSteps(s.Default)
			}
		}
	}
	walkSteps(d.Steps)
	for _, n := range d.Nodes {
		if n.Type == "deliver" && n.Destination != "" {
			out = append(out, n.Destination)
		}
	}
	return out
}

func graphNodeMap(d Definition) map[string]GraphNode {
	m := make(map[string]GraphNode, len(d.Nodes))
	for _, n := range d.Nodes {
		m[n.ID] = n
	}
	return m
}

// graphTopo returns a deterministic topological order (definition order breaks
// ties). The graph is validated as a DAG before execution.
func graphTopo(d Definition) []GraphNode {
	idx := make(map[string]int, len(d.Nodes))
	for i, n := range d.Nodes {
		idx[n.ID] = i
	}
	indeg := make(map[string]int, len(d.Nodes))
	adj := make(map[string][]string, len(d.Nodes))
	for _, n := range d.Nodes {
		indeg[n.ID] = 0
	}
	for _, e := range d.Edges {
		if e.From == "trigger" {
			continue
		}
		if _, ok := idx[e.From]; !ok {
			continue
		}
		if _, ok := idx[e.To]; !ok {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	queue := []string{}
	for _, n := range d.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	order := make([]GraphNode, 0, len(d.Nodes))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, d.Nodes[idx[id]])
		next := adj[id]
		sort.SliceStable(next, func(i, j int) bool { return idx[next[i]] < idx[next[j]] })
		for _, to := range next {
			indeg[to]--
			if indeg[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
	// Keep deterministic order even if a cycle slipped past validation.
	seen := map[string]bool{}
	for _, n := range order {
		seen[n.ID] = true
	}
	for _, n := range d.Nodes {
		if !seen[n.ID] {
			order = append(order, n)
		}
	}
	return order
}

func validateGraph(d Definition) []string {
	var errs []string
	if len(d.Nodes) > 200 {
		errs = append(errs, "workflow graph supports at most 200 nodes")
	}
	if len(d.Edges) > 400 {
		errs = append(errs, "workflow graph supports at most 400 edges")
	}
	byID := map[string]GraphNode{}
	hasDeliver := false
	for i, n := range d.Nodes {
		if n.ID == "" {
			errs = append(errs, fmt.Sprintf("node %d: id required", i))
			continue
		}
		if n.ID == "trigger" {
			errs = append(errs, `node id "trigger" is reserved for the trigger`)
			continue
		}
		if _, dup := byID[n.ID]; dup {
			errs = append(errs, fmt.Sprintf("node %s: duplicate id", n.ID))
			continue
		}
		byID[n.ID] = n
		switch n.Type {
		case "filter":
			if len(n.Conditions) == 0 {
				errs = append(errs, fmt.Sprintf("node %s (filter): needs conditions", n.ID))
			}
		case "transform":
			if len(n.Ops) == 0 {
				errs = append(errs, fmt.Sprintf("node %s (transform): needs ops", n.ID))
			}
			for j, op := range n.Ops {
				if op.Op == "" {
					errs = append(errs, fmt.Sprintf("node %s op %d: missing op name", n.ID, j))
				}
			}
		case "deliver":
			hasDeliver = true
			if strings.TrimSpace(n.Destination) == "" {
				errs = append(errs, fmt.Sprintf("node %s (deliver): needs destination", n.ID))
			}
		case "delay":
			if n.DurationMs <= 0 || n.DurationMs > MaxDelayMs {
				errs = append(errs, fmt.Sprintf("node %s (delay): duration_ms must be 1..%d", n.ID, MaxDelayMs))
			}
		case "switch":
			if len(n.Cases) == 0 {
				errs = append(errs, fmt.Sprintf("node %s (switch): needs at least one case", n.ID))
			}
			for ci, c := range n.Cases {
				if len(c.When) == 0 {
					errs = append(errs, fmt.Sprintf("node %s case %d: needs conditions", n.ID, ci))
				}
			}
		default:
			errs = append(errs, fmt.Sprintf("node %s: unknown type %q", n.ID, n.Type))
		}
	}
	if !hasDeliver {
		errs = append(errs, "workflow needs at least one deliver node")
	}
	outCount := map[string]int{}
	adj := map[string][]string{}
	for i, e := range d.Edges {
		if e.From == "" || e.To == "" {
			errs = append(errs, fmt.Sprintf("edge %d: from and to are required", i))
			continue
		}
		if _, ok := byID[e.To]; !ok {
			errs = append(errs, fmt.Sprintf("edge %d: unknown target node %q", i, e.To))
		}
		if e.From == e.To {
			errs = append(errs, fmt.Sprintf("edge %d: a node cannot connect to itself", i))
		}
		if e.From != "trigger" {
			src, ok := byID[e.From]
			if !ok {
				errs = append(errs, fmt.Sprintf("edge %d: unknown source node %q", i, e.From))
			} else if src.Type == "switch" {
				if e.Branch == "default" {
					// ok
				} else if strings.HasPrefix(e.Branch, "case:") {
					ci, err := strconv.Atoi(strings.TrimPrefix(e.Branch, "case:"))
					if err != nil || ci < 0 || ci >= len(src.Cases) {
						errs = append(errs, fmt.Sprintf("edge %d: invalid switch branch %q", i, e.Branch))
					}
				} else {
					errs = append(errs, fmt.Sprintf("edge %d: switch edges need branch case:<n> or default", i))
				}
				outCount[e.From]++
			} else if e.Branch != "" {
				errs = append(errs, fmt.Sprintf("edge %d: only switch edges may set branch", i))
			}
			if _, ok := byID[e.From]; ok {
				adj[e.From] = append(adj[e.From], e.To)
			}
		} else if e.Branch != "" {
			errs = append(errs, fmt.Sprintf("edge %d: trigger edges cannot set branch", i))
		}
		outCount[e.From]++
	}
	if outCount["trigger"] == 0 {
		errs = append(errs, "connect the trigger to at least one node")
	}
	// Reachability + cycle check (Kahn).
	indeg := map[string]int{}
	for _, n := range d.Nodes {
		indeg[n.ID] = 0
	}
	for from, tos := range adj {
		_ = from
		for _, to := range tos {
			indeg[to]++
		}
	}
	queue := []string{}
	for _, n := range d.Nodes {
		if indeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	visited := 0
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		visited++
		for _, to := range adj[id] {
			indeg[to]--
			if indeg[to] == 0 {
				queue = append(queue, to)
			}
		}
	}
	if visited != len(byID) {
		errs = append(errs, "workflow graph must be acyclic (cycle detected)")
	}
	// Reachability from trigger.
	reach := map[string]bool{}
	var dfs func(id string)
	dfs = func(id string) {
		for _, e := range d.Edges {
			if e.From == id && !reach[e.To] {
				reach[e.To] = true
				dfs(e.To)
			}
		}
	}
	dfs("trigger")
	for _, n := range d.Nodes {
		if n.ID != "" && !reach[n.ID] {
			errs = append(errs, fmt.Sprintf("node %s is not reachable from the trigger", n.ID))
		}
	}
	return errs
}

type gEdge struct {
	e   GraphEdge
	idx int
}

func edgeKey(idx int) string { return strconv.Itoa(idx) }

func graphIndex(def Definition) (incoming, outgoing map[string][]gEdge) {
	incoming = map[string][]gEdge{}
	outgoing = map[string][]gEdge{}
	for i, e := range def.Edges {
		ge := gEdge{e: e, idx: i}
		incoming[e.To] = append(incoming[e.To], ge)
		outgoing[e.From] = append(outgoing[e.From], ge)
	}
	return
}

func executeGraph(ctx context.Context, db DB, def Definition, p ExecParams) (execID string, filtered bool, err error) {
	working, err := mustObject(p.Raw)
	if err != nil {
		return "", false, err
	}
	st := &execState{
		Working: working, Done: map[string]bool{}, Active: map[string]bool{}, EdgeActive: map[string]bool{},
	}
	ev := eventSnap{Type: p.EventType, Subject: p.Subject, SourceKey: p.SourceKey}
	err = db.QueryRow(ctx, `
		INSERT INTO workflow_executions (workflow_id, workflow_version_id, event_id, status, execution_context)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'running', $4::jsonb)
		RETURNING id::text
	`, p.WorkflowID, p.VersionID, p.EventID, string(snapshot(ev, st))).Scan(&execID)
	if err != nil {
		return "", false, fmt.Errorf("execution record: %w", err)
	}
	outcome, err := runGraph(ctx, db, def, execID, ev, p.EventID, st, p.ResolveDest)
	if err != nil {
		return "", false, err
	}
	return execID, outcome == "filtered", nil
}

// runGraph executes nodes in topological order. A node runs when at least one
// incoming edge is active (trigger edges are always active); a filter that
// misses marks its node inactive and disables its outgoing edges instead of
// ending the whole execution, so sibling branches continue (n8n branch
// semantics). Switch nodes activate only outgoing edges for the chosen branch.
func runGraph(ctx context.Context, db DB, def Definition, execID string, ev eventSnap, eventID string, st *execState, resolveDest func(context.Context, string) (string, error)) (string, error) {
	if st.Working == nil {
		st.Working = map[string]any{}
	}
	if st.Done == nil {
		st.Done = map[string]bool{}
	}
	if st.Active == nil {
		st.Active = map[string]bool{}
	}
	if st.EdgeActive == nil {
		st.EdgeActive = map[string]bool{}
	}
	order := graphTopo(def)
	incoming, outgoing := graphIndex(def)
	fail := func(typ, msg string) (string, error) {
		st.Traces = append(st.Traces, StepTrace{Type: typ, Status: "failed", Error: msg})
		if perr := persist(ctx, db, execID, "failed", nil, ev, st); perr != nil {
			return "failed", perr
		}
		return "failed", fmt.Errorf("%s: %s", typ, msg)
	}
	for i := st.Next; i < len(order); i++ {
		n := order[i]
		st.Next = i + 1
		run := false
		for _, ge := range incoming[n.ID] {
			if ge.e.From == "trigger" || st.EdgeActive[edgeKey(ge.idx)] {
				run = true
				break
			}
		}
		setOut := func(active bool, chosenBranch string) {
			for _, ge := range outgoing[n.ID] {
				on := active
				if active && n.Type == "switch" {
					on = ge.e.Branch == chosenBranch
				}
				st.EdgeActive[edgeKey(ge.idx)] = on
			}
		}
		if !run {
			st.Done[n.ID] = true
			st.Active[n.ID] = false
			setOut(false, "")
			continue
		}
		switch n.Type {
		case "filter":
			ok := routing.MatchAll(n.Conditions, mustJSON(st.Working), ev.Type, ev.Subject, ev.SourceKey)
			st.Traces = append(st.Traces, StepTrace{Type: "filter", Status: map[bool]string{true: "ok", false: "filtered"}[ok]})
			st.Done[n.ID] = true
			st.Active[n.ID] = ok
			setOut(ok, "")
		case "transform":
			shaped, _, err := transformation.Apply(mustJSON(st.Working), n.Ops)
			if err != nil {
				return fail("transform", err.Error())
			}
			var next map[string]any
			if err := json.Unmarshal(shaped, &next); err != nil {
				return fail("transform", err.Error())
			}
			st.Working = next
			st.Traces = append(st.Traces, StepTrace{Type: "transform", Status: "ok"})
			st.Done[n.ID] = true
			st.Active[n.ID] = true
			setOut(true, "")
		case "deliver":
			destID, err := resolveDest(ctx, n.Destination)
			if err != nil {
				return fail("deliver", err.Error())
			}
			payload, _ := json.Marshal(st.Working)
			var delID string
			if err := db.QueryRow(ctx, `
				INSERT INTO deliveries (event_id, route_id, destination_id, payload_override)
				VALUES ($1::uuid, NULL, $2::uuid, $3::jsonb)
				RETURNING id::text
			`, eventID, destID, string(payload)).Scan(&delID); err != nil {
				return fail("deliver", err.Error())
			}
			st.Traces = append(st.Traces, StepTrace{Type: "deliver", Status: "ok", Deliveries: []string{delID}})
			st.Done[n.ID] = true
			st.Active[n.ID] = true
			setOut(true, "")
		case "delay":
			if n.DurationMs <= 0 || n.DurationMs > MaxDelayMs {
				return fail("delay", "duration out of range")
			}
			st.Traces = append(st.Traces, StepTrace{Type: "delay", Status: "ok"})
			st.Done[n.ID] = true
			st.Active[n.ID] = true
			setOut(true, "")
			resume := time.Now().Add(time.Duration(n.DurationMs) * time.Millisecond)
			if err := persist(ctx, db, execID, "suspended", &resume, ev, st); err != nil {
				return "failed", err
			}
			return "suspended", nil
		case "switch":
			chosen := "default"
			for ci, c := range n.Cases {
				if routing.MatchAll(c.When, mustJSON(st.Working), ev.Type, ev.Subject, ev.SourceKey) {
					chosen = "case:" + strconv.Itoa(ci)
					break
				}
			}
			st.Traces = append(st.Traces, StepTrace{Type: "switch", Status: "ok"})
			st.Done[n.ID] = true
			st.Active[n.ID] = true
			setOut(true, chosen)
		default:
			return fail(n.Type, "unknown step type")
		}
	}
	if err := persist(ctx, db, execID, "succeeded", nil, ev, st); err != nil {
		return "failed", err
	}
	return "succeeded", nil
}

func dryGraph(def Definition, working map[string]any, eventType, subject, sourceKey string) (map[string]any, []string, error) {
	order := graphTopo(def)
	incoming, outgoing := graphIndex(def)
	edgeActive := map[string]bool{}
	dests := []string{}
	for _, n := range order {
		run := false
		for _, ge := range incoming[n.ID] {
			if ge.e.From == "trigger" || edgeActive[edgeKey(ge.idx)] {
				run = true
				break
			}
		}
		setOut := func(active bool, chosen string) {
			for _, ge := range outgoing[n.ID] {
				on := active
				if active && n.Type == "switch" {
					on = ge.e.Branch == chosen
				}
				edgeActive[edgeKey(ge.idx)] = on
			}
		}
		if !run {
			setOut(false, "")
			continue
		}
		switch n.Type {
		case "filter":
			ok := routing.MatchAll(n.Conditions, mustJSON(working), eventType, subject, sourceKey)
			setOut(ok, "")
		case "transform":
			shaped, _, err := transformation.Apply(mustJSON(working), n.Ops)
			if err != nil {
				return nil, nil, err
			}
			var next map[string]any
			if err := json.Unmarshal(shaped, &next); err != nil {
				return nil, nil, err
			}
			working = next
			setOut(true, "")
		case "deliver":
			dests = append(dests, n.Destination)
			setOut(true, "")
		case "delay":
			setOut(true, "")
		case "switch":
			chosen := "default"
			for ci, c := range n.Cases {
				if routing.MatchAll(c.When, mustJSON(working), eventType, subject, sourceKey) {
					chosen = "case:" + strconv.Itoa(ci)
					break
				}
			}
			setOut(true, chosen)
		}
	}
	return working, dests, nil
}

// TraceStep is one node's live-test result: what went in, what came out and
// why. Shape matches the workflow builder's node ids (trigger is "trigger").
type TraceStep struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Status     string          `json:"status"` // ok | filtered | skipped | failed
	Label      string          `json:"label,omitempty"`
	Input      json.RawMessage `json:"input,omitempty"`
	Output     json.RawMessage `json:"output,omitempty"`
	Deliveries []string        `json:"deliveries,omitempty"`
	Detail     string          `json:"detail,omitempty"`
}

// MatchTriggerForTest evaluates only the trigger's conditions against a
// sample event (the source binding is ignored so a saved source-scoped
// workflow can still be tested with synthetic data).
func MatchTriggerForTest(d Definition, raw []byte, eventType, subject string) bool {
	return routing.MatchAll(d.Trigger.Conditions, json.RawMessage(raw), eventType, subject, "")
}

// DryRunDetailed is DryRun plus a per-node trace and the list of active edge
// indexes for the builder's live-test animation.
func DryRunDetailed(def Definition, raw []byte, eventType, subject, sourceKey string) (matched bool, preview []byte, dests []string, trace []TraceStep, activeEdges []int, err error) {
	var doc any
	if uerr := json.Unmarshal(raw, &doc); uerr != nil {
		return false, nil, nil, nil, nil, fmt.Errorf("invalid payload: %w", uerr)
	}
	working, ok := doc.(map[string]any)
	if !ok {
		return false, nil, nil, nil, nil, fmt.Errorf("payload must be a JSON object")
	}
	if !routing.MatchAll(def.Trigger.Conditions, json.RawMessage(raw), eventType, subject, sourceKey) {
		return false, nil, nil, []TraceStep{{ID: "trigger", Type: "trigger", Status: "filtered", Input: json.RawMessage(raw), Detail: "trigger conditions did not match"}}, []int{}, nil
	}
	trace = []TraceStep{{ID: "trigger", Type: "trigger", Status: "ok", Input: json.RawMessage(raw), Detail: "event accepted by trigger"}}
	if !def.IsGraph() {
		w2, d2, derr := drySteps(working, def.Steps, eventType, subject, sourceKey, dests)
		if derr != nil {
			return true, nil, nil, trace, []int{}, derr
		}
		return true, mustJSON(w2), d2, trace, []int{}, nil
	}
	order := graphTopo(def)
	incoming, outgoing := graphIndex(def)
	edgeActive := map[string]bool{}
	dests = []string{}
	for _, n := range order {
		run := false
		for _, ge := range incoming[n.ID] {
			if ge.e.From == "trigger" || edgeActive[edgeKey(ge.idx)] {
				run = true
				break
			}
		}
		setOut := func(active bool, chosen string) {
			for _, ge := range outgoing[n.ID] {
				on := active
				if active && n.Type == "switch" {
					on = ge.e.Branch == chosen
				}
				edgeActive[edgeKey(ge.idx)] = on
			}
		}
		if !run {
			setOut(false, "")
			trace = append(trace, TraceStep{ID: n.ID, Type: n.Type, Label: n.Label, Status: "skipped", Detail: "branch not taken"})
			continue
		}
		inputRaw := append([]byte(nil), mustJSON(working)...)
		step := TraceStep{ID: n.ID, Type: n.Type, Label: n.Label, Status: "ok", Input: json.RawMessage(inputRaw)}
		switch n.Type {
		case "filter":
			if routing.MatchAll(n.Conditions, mustJSON(working), eventType, subject, sourceKey) {
				step.Detail = "conditions matched"
				setOut(true, "")
			} else {
				step.Status = "filtered"
				step.Detail = "conditions did not match — branch stopped"
				setOut(false, "")
			}
		case "transform":
			shaped, _, terr := transformation.Apply(mustJSON(working), n.Ops)
			if terr != nil {
				step.Status = "failed"
				step.Detail = terr.Error()
				step.Output = json.RawMessage(inputRaw)
				trace = append(trace, step)
				setOut(false, "")
				activeEdges = collectActiveEdges(def, edgeActive)
				return true, nil, dests, trace, activeEdges, terr
			}
			var next map[string]any
			if uerr := json.Unmarshal(shaped, &next); uerr != nil {
				step.Status = "failed"
				step.Detail = uerr.Error()
				trace = append(trace, step)
				activeEdges = collectActiveEdges(def, edgeActive)
				return true, nil, dests, trace, activeEdges, uerr
			}
			working = next
			step.Detail = fmt.Sprintf("%d op(s) applied", len(n.Ops))
			setOut(true, "")
		case "deliver":
			dests = append(dests, n.Destination)
			step.Deliveries = []string{n.Destination}
			step.Detail = "would deliver current payload"
			setOut(true, "")
		case "delay":
			step.Detail = fmt.Sprintf("waits %s", time.Duration(n.DurationMs)*time.Millisecond)
			setOut(true, "")
		case "switch":
			chosen := "default"
			for ci, c := range n.Cases {
				if routing.MatchAll(c.When, mustJSON(working), eventType, subject, sourceKey) {
					chosen = "case:" + strconv.Itoa(ci)
					break
				}
			}
			step.Detail = "branch: " + chosen
			setOut(true, chosen)
		default:
			step.Status = "failed"
			step.Detail = "unknown node type"
			setOut(false, "")
		}
		step.Output = json.RawMessage(append([]byte(nil), mustJSON(working)...))
		trace = append(trace, step)
	}
	activeEdges = collectActiveEdges(def, edgeActive)
	return true, mustJSON(working), dests, trace, activeEdges, nil
}

func collectActiveEdges(def Definition, edgeActive map[string]bool) []int {
	out := []int{}
	for i, e := range def.Edges {
		on := e.From == "trigger" || edgeActive[edgeKey(i)]
		if on {
			out = append(out, i)
		}
	}
	return out
}
