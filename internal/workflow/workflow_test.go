package workflow

import (
	"encoding/json"
	"testing"
)

const goodDef = `{
	"trigger": {"source": "", "conditions": [
		{"field":"data.transaction_status","operator":"equals","value":"settlement"}
	]},
	"steps": [
		{"type":"filter","conditions":[
			{"field":"data.gross_amount","operator":"gte","value":1000}
		]},
		{"type":"transform","ops":[
			{"op":"rename","from":"order_id","to":"orderId"}
		]},
		{"type":"deliver","destination":"dst_finance"}
	]
}`

func mustParse(t *testing.T, s string) Definition {
	t.Helper()
	d, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestValidate(t *testing.T) {
	if errs := Validate(mustParse(t, goodDef)); len(errs) != 0 {
		t.Fatalf("good def: %v", errs)
	}
	bad := []string{
		`{"trigger":{},"steps":[]}`,
		`{"trigger":{},"steps":[{"type":"frob"}]}`,
		`{"trigger":{},"steps":[{"type":"transform","ops":[]}]}`,
		`{"trigger":{},"steps":[{"type":"deliver"}]}`,
		`{"trigger":{},"steps":[{"type":"filter","conditions":[]}]}`,
		`{"trigger":{},"steps":[{"type":"filter","conditions":[{"field":"a","operator":"equals","value":1}]}]}`,
		`{"trigger":{},"steps":[{"type":"delay","duration_ms":0},{"type":"deliver","destination":"d"}]}`,
		`{"trigger":{},"steps":[{"type":"delay","duration_ms":999999999999},{"type":"deliver","destination":"d"}]}`,
		`not json`,
	}
	for _, s := range bad {
		d, err := Parse([]byte(s))
		if err != nil {
			continue // unparseable is also invalid
		}
		if errs := Validate(d); len(errs) == 0 {
			t.Errorf("expected errors for %s", s)
		}
	}
}

func TestMatchTrigger(t *testing.T) {
	d := mustParse(t, goodDef)
	raw := json.RawMessage(`{"transaction_status":"settlement","gross_amount":"5000"}`)
	if !MatchTrigger(d, raw, "payment.settlement", "", "src1", "src_key", "ep") {
		t.Error("should match (any source)")
	}
	d.Trigger.Source = "other"
	if MatchTrigger(d, raw, "payment.settlement", "", "src1", "src_key", "ep") {
		t.Error("source mismatch should not match")
	}
	d.Trigger.Source = "src_key"
	if !MatchTrigger(d, raw, "payment.settlement", "", "src1", "src_key", "ep") {
		t.Error("public key source should match")
	}
	raw2 := json.RawMessage(`{"transaction_status":"pending"}`)
	d.Trigger.Source = ""
	if MatchTrigger(d, raw2, "payment.pending", "", "src1", "src_key", "ep") {
		t.Error("condition mismatch should not match")
	}
}

func TestDelayValidation(t *testing.T) {
	good := `{"trigger":{},"steps":[{"type":"delay","duration_ms":5000},{"type":"deliver","destination":"d"}]}`
	if errs := Validate(mustParse(t, good)); len(errs) != 0 {
		t.Fatalf("delay def: %v", errs)
	}
	max := `{"trigger":{},"steps":[{"type":"delay","duration_ms":604800000},{"type":"deliver","destination":"d"}]}`
	if errs := Validate(mustParse(t, max)); len(errs) != 0 {
		t.Fatalf("max delay def: %v", errs)
	}
}

func TestDryRunSkipsDelay(t *testing.T) {
	d := mustParse(t, `{"trigger":{},"steps":[
		{"type":"transform","ops":[{"op":"set","field":"a","value":1}]},
		{"type":"delay","duration_ms":60000},
		{"type":"deliver","destination":"dst_x"}
	]}`)
	matched, preview, dests, err := DryRun(d, json.RawMessage(`{}`), "", "", "")
	if err != nil || !matched {
		t.Fatalf("dry run: %v %v", matched, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(preview, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["a"] != 1.0 || len(dests) != 1 {
		t.Errorf("preview: %v %v", doc, dests)
	}
}

const switchDef = `{
	"trigger": {"conditions": []},
	"steps": [
		{"type": "switch", "cases": [
			{"when": [{"field":"data.amount","operator":"gte","value":100000}],
			 "steps": [{"type":"filter","conditions":[{"field":"data.tag","operator":"equals","value":"special"}]},
			           {"type":"deliver","destination":"dst_vip"}]}
		],
		"default": [{"type":"deliver","destination":"dst_std"}]}
	]
}`

func TestSwitchValidation(t *testing.T) {
	if errs := Validate(mustParse(t, switchDef)); len(errs) != 0 {
		t.Fatalf("switch def: %v", errs)
	}
	bad := []string{
		`{"trigger":{},"steps":[{"type":"switch","cases":[]}]}`,
		`{"trigger":{},"steps":[{"type":"switch","cases":[{"when":[],"steps":[]}]}]}`,
		`{"trigger":{},"steps":[{"type":"switch","cases":[{"when":[],"steps":[{"type":"delay","duration_ms":1000},{"type":"deliver","destination":"d"}]}]}]}`,
		`{"trigger":{},"steps":[{"type":"switch","cases":[{"when":[],"steps":[{"type":"bogus"}]}]}]}`,
		`{"trigger":{},"steps":[{"type":"switch","cases":[{"when":[],"steps":[{"type":"filter","conditions":[]},{"type":"deliver","destination":"d"}]}]}]}`,
	}
	for _, s := range bad {
		d, err := Parse([]byte(s))
		if err != nil {
			continue
		}
		if errs := Validate(d); len(errs) == 0 {
			t.Errorf("expected errors for %s", s)
		}
	}
}

func TestDryRunSwitch(t *testing.T) {
	d := mustParse(t, switchDef)
	// First match wins: case matches on amount, nested filter then stops the
	// branch, so nothing is delivered (default is NOT a fallback for a taken
	// branch — put the tag check in `when` if fallback is wanted).
	raw := json.RawMessage(`{"amount":200000}`)
	matched, _, dests, err := DryRun(d, raw, "", "", "")
	if err != nil || !matched {
		t.Fatalf("dry run: %v %v", matched, err)
	}
	if len(dests) != 0 {
		t.Errorf("taken branch with failing filter must deliver nothing: %v", dests)
	}
	// tag special: vip branch delivers, default skipped (first match wins)
	raw = json.RawMessage(`{"amount":200000,"tag":"special"}`)
	_, _, dests, err = DryRun(d, raw, "", "", "")
	if err != nil || len(dests) != 1 || dests[0] != "dst_vip" {
		t.Errorf("vip branch: %v %v", dests, err)
	}
	// small amount: default
	raw = json.RawMessage(`{"amount":5}`)
	_, _, dests, err = DryRun(d, raw, "", "", "")
	if err != nil || len(dests) != 1 || dests[0] != "dst_std" {
		t.Errorf("default branch: %v %v", dests, err)
	}
}

func TestDryRun(t *testing.T) {
	d := mustParse(t, goodDef)
	raw := json.RawMessage(`{"order_id":"O-1","transaction_status":"settlement","gross_amount":"5000"}`)
	matched, preview, dests, err := DryRun(d, raw, "payment.settlement", "", "src")
	if err != nil || !matched {
		t.Fatalf("dry run: %v %v", matched, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(preview, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["orderId"] != "O-1" || doc["order_id"] != nil {
		t.Errorf("preview transform: %v", doc)
	}
	if len(dests) != 1 || dests[0] != "dst_finance" {
		t.Errorf("dests: %v", dests)
	}
	// Filtered at step: trigger matches, filter step stops.
	raw2 := json.RawMessage(`{"order_id":"O-2","transaction_status":"settlement","gross_amount":"5"}`)
	matched, _, dests, err = DryRun(d, raw2, "payment.settlement", "", "src")
	if err != nil || !matched || len(dests) != 0 {
		t.Errorf("filtered dry run: %v %v %v", matched, dests, err)
	}
}
