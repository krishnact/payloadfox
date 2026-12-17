package delivery

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/stacklab-cs/payloadfox/internal/connector"
	"github.com/stacklab-cs/payloadfox/internal/tunnel"
)

// executeTunnel sends one delivery through a connected tunnel agent.
// target_config shape: {"agent": "<agent public_id>", "service": "<alias>"}.
func executeTunnel(ctx context.Context, pool *pgxpool.Pool, d *dueDelivery, pol connector.Policy, target, headers map[string]any, raw []byte, timeoutMs int) error {
	agentID, _ := target["agent"].(string)
	alias, _ := target["service"].(string)
	if agentID == "" || alias == "" {
		return settle(ctx, pool, d, pol, 0, 0, "permanent", "tunnel destination needs agent+service", "")
	}
	timeout := time.Duration(timeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	hdrs := map[string]string{
		"Content-Type":             "application/json",
		"X-PayloadFox-Event-ID":    d.eventID,
		"X-PayloadFox-Delivery-ID": d.id,
	}
	for k, v := range headers {
		if s, ok := v.(string); ok {
			hdrs[k] = s
		}
	}
	start := time.Now()
	res := tunnel.SendDelivery(ctx, agentID, alias, hdrs, raw, timeout)
	latency := time.Since(start)
	if res.Error != "" {
		return settle(ctx, pool, d, pol, 0, latency, "retry", "tunnel: "+res.Error, "")
	}
	ok, retry := connector.Classify(res.Status, false, false)
	switch {
	case ok:
		return settle(ctx, pool, d, pol, res.Status, latency, "ok", "", "")
	default:
		kind := "permanent"
		if retry {
			kind = "retry"
		}
		return settle(ctx, pool, d, pol, res.Status, latency, kind,
			"tunnel http "+itoa(res.Status), "")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
