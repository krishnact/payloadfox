# payloadfox Go SDK

```go
import sdk "github.com/stacklab-cs/payloadfox/packages/sdk-go"

c, _ := sdk.New(sdk.Config{BaseURL: "http://127.0.0.1:8080", APIKey: "pf_..."})

acc, err := c.PublishEvent(ctx, "src_abc123", sdk.Event{
    Type:           "order.created",
    Data:           map[string]any{"order_id": "ORD-1"},
    IdempotencyKey: "order-1",
})
// acc.EventID, acc.Status ("accepted" or "duplicate")
```

- `PublishEvent` targets `POST /v1/sources/{key}/events`; duplicates return
  the stored event id without error.
- `GetEvent` needs an env-scoped management key.
- 429/5xx and network errors retry with backoff (default 3 retries,
  honors `Retry-After`); other statuses return `*APIError` with
  `Retryable == false`.
- Live test: `PAYLOADFOX_E2E_BASE`, `PAYLOADFOX_E2E_KEY`,
  `PAYLOADFOX_E2E_SOURCE` set → `go test -run TestLivePublish ./...`.
