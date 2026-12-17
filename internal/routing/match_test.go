package routing

import (
	"encoding/json"
	"testing"
)

func conds(s string) []Condition {
	var raw []map[string]any
	if err := json.Unmarshal([]byte(s), &raw); err != nil {
		panic(err)
	}
	out := make([]Condition, len(raw))
	for i, r := range raw {
		out[i] = Condition(r)
	}
	return out
}

func TestMatchAll(t *testing.T) {
	raw := json.RawMessage(`{"order_id":"ORDER-123","transaction_status":"settlement","gross_amount":"150000"}`)
	cases := []struct {
		name string
		cond string
		want bool
	}{
		{"empty matches", `[]`, true},
		{"equals hit", `[{"field":"data.transaction_status","operator":"equals","value":"settlement"}]`, true},
		{"equals miss", `[{"field":"data.transaction_status","operator":"equals","value":"pending"}]`, false},
		{"not equals", `[{"field":"data.transaction_status","operator":"not_equals","value":"pending"}]`, true},
		{"numeric gt on string amount", `[{"field":"data.gross_amount","operator":"gt","value":100000}]`, true},
		{"contains", `[{"field":"data.order_id","operator":"contains","value":"ORDER"}]`, true},
		{"starts with", `[{"field":"data.order_id","operator":"starts_with","value":"ORD"}]`, true},
		{"ends with", `[{"field":"data.order_id","operator":"ends_with","value":"123"}]`, true},
		{"exists", `[{"field":"data.order_id","operator":"exists"}]`, true},
		{"not exists miss", `[{"field":"data.nope","operator":"exists"}]`, false},
		{"not_exists", `[{"field":"data.nope","operator":"not_exists"}]`, true},
		{"in", `[{"field":"data.transaction_status","operator":"in","value":["settlement","capture"]}]`, true},
		{"regex", `[{"field":"data.order_id","operator":"regex","value":"^ORDER-\\d+$"}]`, true},
		{"regex bad pattern safe", `[{"field":"data.order_id","operator":"regex","value":"(["}]`, false},
		{"event_type field", `[{"field":"event_type","operator":"equals","value":"payment.settlement"}]`, true},
		{"missing field false", `[{"field":"data.missing","operator":"equals","value":"x"}]`, false},
		{"and combo", `[{"field":"data.transaction_status","operator":"equals","value":"settlement"},{"field":"data.gross_amount","operator":"gte","value":150000}]`, true},
	}
	for _, c := range cases {
		if got := MatchAll(conds(c.cond), raw, "payment.settlement", "ORDER-123", "src"); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestCombinators(t *testing.T) {
	raw := json.RawMessage(`{"status":"settlement"}`)
	doc := map[string]any{"data": map[string]any{"status": "settlement"}}
	_ = raw
	anyHit := Condition{"any": []any{
		map[string]any{"field": "data.status", "operator": "equals", "value": "pending"},
		map[string]any{"field": "data.status", "operator": "equals", "value": "settlement"},
	}}
	if !Evaluate(anyHit, doc) {
		t.Error("any should match")
	}
	allMiss := Condition{"all": []any{
		map[string]any{"field": "data.status", "operator": "equals", "value": "settlement"},
		map[string]any{"field": "data.status", "operator": "equals", "value": "pending"},
	}}
	if Evaluate(allMiss, doc) {
		t.Error("all should not match")
	}
	not := Condition{"not": map[string]any{"field": "data.status", "operator": "equals", "value": "pending"}}
	if !Evaluate(not, doc) {
		t.Error("not should match")
	}
}
