package tunnel

// Frame protocol: newline-delimited JSON over one mTLS connection, full duplex.
// Server -> agent: delivery commands. Agent -> server: hello, heartbeats,
// delivery results. Bodies are base64 and capped so one delivery cannot
// exhaust the frame buffer.

const (
	// MaxFrameBytes bounds a single JSON line (headers + base64 body).
	MaxFrameBytes = 2 << 20
	// MaxBodyBytes caps request/response payloads through the tunnel.
	MaxBodyBytes = 1 << 20
)

// FromAgent are messages sent by the agent.
type FromAgent struct {
	Type      string            `json:"type"` // hello | heartbeat | result
	AgentID   string            `json:"agent_id,omitempty"`
	Version   string            `json:"version,omitempty"`
	CmdID     string            `json:"cmd_id,omitempty"`
	Status    int               `json:"status,omitempty"`
	BodyB64   string            `json:"body_b64,omitempty"`
	RespHdrs  map[string]string `json:"resp_headers,omitempty"`
	Error     string            `json:"error,omitempty"`
	LatencyMs int64             `json:"latency_ms,omitempty"`
}

// ToAgent are messages sent by the gateway.
type ToAgent struct {
	Type      string            `json:"type"` // delivery | ping
	CmdID     string            `json:"cmd_id,omitempty"`
	Service   string            `json:"service,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	BodyB64   string            `json:"body_b64,omitempty"`
	TimeoutMs int               `json:"timeout_ms,omitempty"`
}

// ServiceBinding is one provisioned alias -> local target pair.
type ServiceBinding struct {
	Alias  string `json:"alias"`
	Target string `json:"target"`
	Proto  string `json:"proto"`
}
