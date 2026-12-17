// Package connector implements outbound transports (HTTP, tunnel,
// messaging, notifications) with shared retry policy, SSRF guards, and
// delivery classification (PRD §5.10, §5.14, TDD §6).
package connector

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Policy controls retry behavior per destination (retry_policy JSONB).
type Policy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

func defaultPolicy() Policy {
	return Policy{MaxAttempts: 10, BaseDelay: 5 * time.Second, MaxDelay: time.Hour}
}

func ParsePolicy(raw map[string]any) Policy {
	p := defaultPolicy()
	if v, ok := toInt(raw["max_attempts"]); ok && v > 0 {
		p.MaxAttempts = v
	}
	if v, ok := toInt(raw["base_delay_ms"]); ok && v > 0 {
		p.BaseDelay = time.Duration(v) * time.Millisecond
	}
	if v, ok := toInt(raw["max_delay_ms"]); ok && v > 0 {
		p.MaxDelay = time.Duration(v) * time.Millisecond
	}
	return p
}

func toInt(v any) (int, bool) {
	switch t := v.(type) {
	case float64:
		return int(t), true
	case int:
		return t, true
	case string:
		n, err := strconv.Atoi(t)
		return n, err == nil
	}
	return 0, false
}

// classify maps an outcome to (succeeded, retryable).
func Classify(status int, netErr bool, redirectBlocked bool) (bool, bool) {
	if netErr {
		return false, true // timeouts, DNS, refused: retry
	}
	if redirectBlocked {
		return false, false // redirect policy disabled: permanent
	}
	switch {
	case status >= 200 && status < 300:
		return true, false
	case status == 408 || status == 429 || status >= 500:
		return false, true
	default:
		return false, false // other 4xx + 3xx: permanent
	}
}

// backoff returns base*2^failures capped at max (failures = attempts so far).
// retryAfter, when >0 (from a 429 Retry-After), overrides the computation.
func (p Policy) Backoff(failures int, retryAfter time.Duration) time.Duration {
	if retryAfter > 0 {
		if retryAfter > p.MaxDelay {
			return p.MaxDelay
		}
		return retryAfter
	}
	d := p.BaseDelay
	for i := 0; i < failures && d < p.MaxDelay; i++ {
		d *= 2
		if d > p.MaxDelay {
			return p.MaxDelay
		}
	}
	return d
}

// parseRetryAfter parses seconds or HTTP-date Retry-After values (0 = absent).
func ParseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := time.Parse(time.RFC1123, v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// allowPrivateTargets is a local-dev escape hatch (PF_ALLOW_PRIVATE=true).
// Production workers must resolve through the guard below.
func allowPrivateTargets() bool {
	return os.Getenv("PF_ALLOW_PRIVATE") == "true"
}

// guardTarget rejects loopback, private, link-local, and unspecified IPs so
// public workers cannot be turned into an SSRF proxy (TDD §8). Private targets
// must go through a registered tunnel agent instead.
func guardTarget(rawURL string) error {
	if allowPrivateTargets() {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return err
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if badIP(ip) {
			return fmt.Errorf("target IP not allowed")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("dns resolution failed")
	}
	for _, ip := range ips {
		if badIP(ip) {
			return fmt.Errorf("resolved IP not allowed")
		}
	}
	return nil
}

func badIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}
