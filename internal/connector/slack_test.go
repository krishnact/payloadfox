package connector

import (
	"strings"
	"testing"
)

func TestFormatSlackMessage(t *testing.T) {
	m := FormatSlackMessage("evt_1", "payment.settlement", []byte(`{"a":1}`))
	if !strings.Contains(m, "payment.settlement") || !strings.Contains(m, "evt_1") {
		t.Errorf("missing context: %q", m)
	}
	long := make([]byte, 5000)
	for i := range long {
		long[i] = 'x'
	}
	m = FormatSlackMessage("e", "", long)
	if !strings.Contains(m, "truncated") || len(m) > 3300 {
		t.Error("long payload must be capped")
	}
	m = FormatSlackMessage("e", "", []byte(`{}`))
	if !strings.Contains(m, "event") {
		t.Errorf("empty type defaults: %q", m)
	}
}
