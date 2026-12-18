package workflow

import (
	"encoding/json"
	"testing"
)

const fanDef = `{
  "trigger": {"source": "", "conditions": []},
  "nodes": [
    {"id":"f","type":"filter","conditions":[{"field":"data.status","operator":"equals","value":"paid"}]},
    {"id":"t","type":"transform","ops":[{"op":"set","field":"shaped","value":"yes"}]},
    {"id":"d1","type":"deliver","destination":"dst_a"},
    {"id":"d2","type":"deliver","destination":"dst_b"},
    {"id":"sw","type":"switch","cases":[{"when":[{"field":"data.status","operator":"equals","value":"paid"}]}]},
    {"id":"d3","type":"deliver","destination":"dst_c"}
  ],
  "edges": [
    {"from":"trigger","to":"f"},
    {"from":"f","to":"t"},
    {"from":"t","to":"d1"},
    {"from":"t","to":"d2"},
    {"from":"t","to":"sw"},
    {"from":"sw","to":"d3","branch":"case:0"}
  ]
}`

func TestGraphValidateAndDryRun(t *testing.T) {
	d, err := Parse([]byte(fanDef))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Validate(d); len(errs) != 0 {
		t.Fatalf("fan graph should validate: %v", errs)
	}
	if !d.IsGraph() {
		t.Fatal("expected graph definition")
	}
	dests := CollectDestinations(d)
	if len(dests) != 3 {
		t.Fatalf("expected 3 destinations, got %v", dests)
	}
	matched, preview, would, err := DryRun(d, json.RawMessage(`{"status":"paid"}`), "payment.settlement", "", "src")
	if err != nil || !matched {
		t.Fatalf("dry run: matched=%v err=%v", matched, err)
	}
	if len(would) != 3 {
		t.Fatalf("expected fan-out to 3 destinations, got %v", would)
	}
	var doc map[string]any
	if err := json.Unmarshal(preview, &doc); err != nil || doc["shaped"] != "yes" {
		t.Fatalf("preview transform missing: %s (%v)", preview, err)
	}
	// filter miss stops that branch only: no deliveries, no error
	_, _, would2, err := DryRun(d, json.RawMessage(`{"status":"pending"}`), "payment.settlement", "", "src")
	if err != nil {
		t.Fatal(err)
	}
	if len(would2) != 0 {
		t.Fatalf("filter miss should stop fan-out, got %v", would2)
	}
}

func TestGraphValidationErrors(t *testing.T) {
	cases := map[string]string{
		"cycle":         `{"trigger":{},"nodes":[{"id":"a","type":"deliver","destination":"d"},{"id":"b","type":"transform","ops":[{"op":"set","field":"x","value":1}]}],"edges":[{"from":"trigger","to":"a"},{"from":"a","to":"b"},{"from":"b","to":"a"}]}`,
		"unreachable":   `{"trigger":{},"nodes":[{"id":"a","type":"deliver","destination":"d"},{"id":"b","type":"deliver","destination":"e"}],"edges":[{"from":"trigger","to":"a"}]}`,
		"switch branch": `{"trigger":{},"nodes":[{"id":"s","type":"switch","cases":[{"when":[{"field":"a","operator":"exists"}]}]},{"id":"d","type":"deliver","destination":"x"}],"edges":[{"from":"trigger","to":"s"},{"from":"s","to":"d","branch":"case:4"}]}`,
		"no deliver":    `{"trigger":{},"nodes":[{"id":"f","type":"filter","conditions":[{"field":"a","operator":"exists"}]}],"edges":[{"from":"trigger","to":"f"}]}`,
		"mixed":         `{"trigger":{},"steps":[{"type":"deliver","destination":"d"}],"nodes":[{"id":"a","type":"deliver","destination":"d"}],"edges":[{"from":"trigger","to":"a"}]}`,
	}
	for name, raw := range cases {
		d, err := Parse([]byte(raw))
		if err != nil {
			continue
		}
		if errs := Validate(d); len(errs) == 0 {
			t.Errorf("%s: expected validation errors", name)
		}
	}
}

func TestDryRunDetailedTrace(t *testing.T) {
	d, err := Parse([]byte(fanDef))
	if err != nil {
		t.Fatal(err)
	}
	matched, preview, dests, trace, active, err := DryRunDetailed(d, json.RawMessage(`{"status":"paid"}`), "payment.settlement", "", "test")
	if err != nil || !matched || len(preview) == 0 {
		t.Fatalf("detailed dry run failed: matched=%v err=%v", matched, err)
	}
	if len(dests) != 3 {
		t.Fatalf("dests=%v", dests)
	}
	if trace[0].ID != "trigger" || trace[0].Status != "ok" {
		t.Fatalf("trigger trace missing: %+v", trace[0])
	}
	byID := map[string]TraceStep{}
	for _, s := range trace {
		byID[s.ID] = s
	}
	if byID["f"].Status != "ok" || byID["t"].Status != "ok" || byID["d1"].Status != "ok" || byID["sw"].Status != "ok" {
		t.Fatalf("unexpected trace: %+v", trace)
	}
	if len(active) != len(d.Edges) {
		t.Fatalf("expected all %d edges active (case:0 chosen), got %v", len(d.Edges), active)
	}
	// filter miss: downstream trace nodes are skipped and no edges leave the filter
	matched, _, _, trace2, active2, err := DryRunDetailed(d, json.RawMessage(`{"status":"pending"}`), "payment.settlement", "", "test")
	if err != nil || !matched {
		t.Fatalf("matched=%v err=%v", matched, err)
	}
	by2 := map[string]TraceStep{}
	for _, s := range trace2 {
		by2[s.ID] = s
	}
	if by2["f"].Status != "filtered" || by2["t"].Status != "skipped" {
		t.Fatalf("filter miss trace wrong: %+v", trace2)
	}
	if len(active2) != 1 {
		t.Fatalf("only trigger->filter should be active, got %v", active2)
	}
}
