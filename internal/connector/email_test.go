package connector

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestBuildSubject(t *testing.T) {
	s, err := buildSubject("PF {{event_type}} {{missing}}", "order.created", "e1", map[string]any{})
	_ = s
	if err == nil {
		t.Error("unknown placeholder must fail")
	}
	s, err = buildSubject("", "order.created", "e1", map[string]any{"tenant": "acme"})
	if err != nil || s != "PayloadFox order.created e1" {
		t.Errorf("default subject: %q %v", s, err)
	}
	s, err = buildSubject("[{{tenant}}] {{event_type}}", "x", "e", map[string]any{"tenant": "acme"})
	if err != nil || s != "[acme] x" {
		t.Errorf("template: %q %v", s, err)
	}
}

func TestBuildBody(t *testing.T) {
	b := buildBody("order.created", "evt_9", []byte(`{"a":1}`))
	for _, want := range []string{"order.created", "evt_9", `"a":1`} {
		if !strings.Contains(b, want) {
			t.Errorf("body missing %q: %q", want, b)
		}
	}
}

func TestClassifyEmail(t *testing.T) {
	if retry, _ := classifyEmail(errors.New("dial tcp: refused")); !retry {
		t.Error("network errors must retry")
	}
}

func TestEmailValidation(t *testing.T) {
	s := emailSender{}
	cfg := Config{Target: map[string]any{}}
	if res := s.Send(context.Background(), cfg, []byte(`{}`)); res.OK || res.Retry {
		t.Errorf("missing host/to/from must fail permanently: %+v", res)
	}
}
