package connector

import (
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		status            int
		netErr, redir     bool
		name              string
		wantOK, wantRetry bool
	}{
		{200, false, false, "ok", true, false},
		{201, false, false, "created", true, false},
		{500, false, false, "server error retries", false, true},
		{503, false, false, "unavailable retries", false, true},
		{408, false, false, "timeout retries", false, true},
		{429, false, false, "rate limit retries", false, true},
		{400, false, false, "bad request permanent", false, false},
		{404, false, false, "not found permanent", false, false},
		{301, false, false, "redirect permanent by default", false, false},
		{0, true, false, "network error retries", false, true},
		{0, false, true, "blocked redirect permanent", false, false},
	}
	for _, c := range cases {
		ok, retry := Classify(c.status, c.netErr, c.redir)
		if ok != c.wantOK || retry != c.wantRetry {
			t.Errorf("%s: got (%v,%v) want (%v,%v)", c.name, ok, retry, c.wantOK, c.wantRetry)
		}
	}
}

func TestBackoff(t *testing.T) {
	p := Policy{MaxAttempts: 10, BaseDelay: 5 * time.Second, MaxDelay: time.Hour}
	if got := p.Backoff(0, 0); got != 5*time.Second {
		t.Errorf("first retry: got %v", got)
	}
	if got := p.Backoff(1, 0); got != 10*time.Second {
		t.Errorf("second retry: got %v", got)
	}
	if got := p.Backoff(100, 0); got != time.Hour {
		t.Errorf("capped: got %v", got)
	}
	if got := p.Backoff(0, 30*time.Second); got != 30*time.Second {
		t.Errorf("retry-after wins: got %v", got)
	}
	if got := ParseRetryAfter("120"); got != 120*time.Second {
		t.Errorf("seconds: got %v", got)
	}
	if got := ParseRetryAfter("bogus"); got != 0 {
		t.Errorf("bogus: got %v", got)
	}
}

func TestGuardTarget(t *testing.T) {
	for _, u := range []string{
		"http://127.0.0.1:8080/x", "http://10.0.0.5/", "http://169.254.169.254/",
		"http://[::1]/", "https://example.com/hook",
	} {
		_ = u
	}
	if err := guardTarget("http://127.0.0.1:8080/x"); err == nil && !allowPrivateTargets() {
		t.Error("loopback must be rejected without PF_ALLOW_PRIVATE")
	}
	if err := guardTarget("https://203.0.113.10:8443/webhook"); err != nil {
		t.Errorf("public IP must pass guard: %v", err)
	}
}
