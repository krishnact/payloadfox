package tunnel

import (
	"context"
	"time"
)

// TunnelResult is the outcome of one delivery executed through an agent.
type TunnelResult struct {
	Status    int
	Body      []byte
	Error     string // transport/app error; empty on clean HTTP completion
	Retryable bool
}

// SendDelivery executes one delivery through the connected agent holding the
// given public agent id and service alias. Unknown agents, unregistered
// aliases, and a missing gateway are retryable (the agent may come online);
// a clean HTTP completion from the local service is classified by the caller
// with the same rules as direct HTTP delivery.
func SendDelivery(ctx context.Context, agentPublicID, alias string, headers map[string]string, body []byte, timeout time.Duration) TunnelResult {
	fail := func(msg string) TunnelResult {
		return TunnelResult{Error: msg, Retryable: true}
	}
	reg := Default
	if reg == nil || reg.pool == nil {
		return fail("tunnel gateway not running here")
	}
	var agentID string
	var target string
	err := reg.pool.QueryRow(ctx, `
		SELECT a.id::text, s.target_address
		FROM tunnel_agents a
		JOIN tunnel_services s ON s.agent_id = a.id
		WHERE a.public_id = $1 AND a.status != 'revoked'
		  AND s.service_alias = $2 AND s.status = 'enabled'
	`, agentPublicID, alias).Scan(&agentID, &target)
	if err != nil {
		return fail("no enabled service alias for agent")
	}
	_ = target // the agent dials its own provisioned copy of this target
	if !reg.Connected(agentID) {
		return fail("agent offline")
	}
	res, err := reg.sendCommand(ctx, agentID, alias, headers, body, timeout)
	if err != nil {
		return fail(err.Error())
	}
	if res.Error != "" {
		return TunnelResult{Error: "agent: " + res.Error, Retryable: true}
	}
	var out []byte
	if res.BodyB64 != "" {
		out, err = unb64(res.BodyB64)
		if err != nil {
			return TunnelResult{Error: "bad agent response encoding", Retryable: true}
		}
		if len(out) > MaxBodyBytes {
			out = out[:MaxBodyBytes]
		}
	}
	return TunnelResult{Status: res.Status, Body: out}
}
