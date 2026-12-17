package main

import "testing"

func TestCanReplay(t *testing.T) {
	for _, s := range []string{"dead_letter", "succeeded"} {
		if !canReplay(s) {
			t.Errorf("%s should be replayable", s)
		}
	}
	for _, s := range []string{"pending", "inflight", "retrying", "cancelled", "expired", ""} {
		if canReplay(s) {
			t.Errorf("%s must not be replayable", s)
		}
	}
}

func TestClampLimit(t *testing.T) {
	if clampLimit("") != 50 || clampLimit("0") != 50 || clampLimit("abc") != 50 {
		t.Error("default 50")
	}
	if clampLimit("10000") != 200 {
		t.Error("max 200")
	}
	if clampLimit("25") != 25 {
		t.Error("25 passes through")
	}
}

func TestParseBatchReplay(t *testing.T) {
	f, err := parseBatchReplay([]byte(`{"destination_id":"d1"}`))
	if err != nil || f.status != "dead_letter" || f.limit != 100 || f.destinationID != "d1" {
		t.Errorf("defaults: %+v %v", f, err)
	}
	f, err = parseBatchReplay([]byte(`{"status":"succeeded","limit":9999}`))
	if err != nil || f.status != "succeeded" || f.limit != 500 {
		t.Errorf("cap 500: %+v %v", f, err)
	}
	if _, err := parseBatchReplay([]byte(`{"status":"pending"}`)); err == nil {
		t.Error("pending must be rejected")
	}
	if _, err := parseBatchReplay([]byte(`not json`)); err == nil {
		t.Error("invalid json must be rejected")
	}
}
