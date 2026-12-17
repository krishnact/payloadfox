# payloadfox Python SDK

```python
from payloadfox import PayloadFox

c = PayloadFox("http://127.0.0.1:8080", api_key="pf_...")

acc = c.publish_event("src_abc123", {
    "type": "order.created",
    "data": {"order_id": "ORD-1"},
    "idempotency_key": "order-1",
})
# acc["event_id"], acc["status"] ("accepted" or "duplicate")
```

- `publish_event` targets `POST /v1/sources/{key}/events`; duplicates return
  the stored event id without error.
- `get_event` needs an env-scoped management key.
- 429/5xx and network errors retry with backoff (default 3 retries,
  honors `Retry-After`); other statuses raise `ApiError` with
  `retryable is False`.
- Standard library only, no third-party dependencies.
- Tests: `python3 tests/run.py` (skips live); live round-trip needs
  `PAYLOADFOX_E2E_BASE`, `PAYLOADFOX_E2E_KEY`, `PAYLOADFOX_E2E_SOURCE`.
