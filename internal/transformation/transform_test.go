package transformation

import (
	"encoding/json"
	"testing"
)

func run(t *testing.T, raw string, opsJSON string) (map[string]any, Headers) {
	t.Helper()
	var ops []Op
	if err := json.Unmarshal([]byte(opsJSON), &ops); err != nil {
		t.Fatal(err)
	}
	out, hdrs, err := Apply([]byte(raw), ops)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	return doc, hdrs
}

func TestPRDExample(t *testing.T) {
	raw := `{"order_id":"ORDER-123","transaction_status":"settlement","gross_amount":"150000"}`
	doc, _ := run(t, raw, `[
		{"op":"rename","from":"order_id","to":"orderId"},
		{"op":"map","field":"transaction_status","mapping":{"settlement":"paid"},"default":"unknown"},
		{"op":"convert","field":"gross_amount","to":"number"},
		{"op":"set","field":"currency","value":"IDR"}
	]`)
	if doc["orderId"] != "ORDER-123" || doc["order_id"] != nil {
		t.Errorf("rename: %v", doc)
	}
	if doc["transaction_status"] != "paid" {
		t.Errorf("map: %v", doc)
	}
	if doc["gross_amount"] != 150000.0 || doc["currency"] != "IDR" {
		t.Errorf("convert/set: %v", doc)
	}
}

func TestRemoveExtractMergeRedact(t *testing.T) {
	raw := `{"a":{"x":1,"y":2},"b":{"z":3},"secret":"s3cr3t","drop":true}`
	doc, _ := run(t, raw, `[
		{"op":"remove","field":"drop"},
		{"op":"extract","from":"a.x","to":"ex"},
		{"op":"merge","fields":["a","b"],"to":"merged"},
		{"op":"redact","field":"secret"}
	]`)
	if _, ok := doc["drop"]; ok {
		t.Error("remove failed")
	}
	if doc["ex"] != 1.0 {
		t.Errorf("extract: %v", doc)
	}
	m := doc["merged"].(map[string]any)
	if m["x"] != 1.0 || m["y"] != 2.0 || m["z"] != 3.0 {
		t.Errorf("merge: %v", m)
	}
	if doc["secret"] != "***" {
		t.Errorf("redact: %v", doc)
	}
}

func TestHeaderMapping(t *testing.T) {
	raw := `{"tenant":"acme","order_id":"O-1"}`
	_, hdrs := run(t, raw, `[
		{"op":"header","name":"X-Tenant","value":"{{data.tenant}}-{{order_id}}"}
	]`)
	if hdrs["X-Tenant"] != "acme-O-1" {
		t.Errorf("header interpolation: %v", hdrs)
	}
}

func TestErrors(t *testing.T) {
	raw := `{"a":"abc"}`
	bad := []string{
		`[{"op":"frobnicate","field":"a"}]`,
		`[{"op":"rename","from":"missing","to":"b"}]`,
		`[{"op":"convert","field":"a","to":"number"}]`,
		`[{"op":"set","field":"b","value":"{{missing.deep}}"}]`,
		`[{"op":"header","value":"x"}]`,
	}
	for _, opsJSON := range bad {
		var ops []Op
		if err := json.Unmarshal([]byte(opsJSON), &ops); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Apply([]byte(raw), ops); err == nil {
			t.Errorf("expected error for %s", opsJSON)
		}
	}
	if _, _, err := Apply([]byte(`[1,2]`), []Op{{Op: "remove", Field: "a"}}); err == nil {
		t.Error("non-object payload must fail")
	}
}
