# payloadfox PHP SDK

```php
use PayloadFox\Client;
use PayloadFox\PayloadEvent;

$c = new Client(['baseUrl' => 'http://127.0.0.1:8080', 'apiKey' => 'pf_...']);

$acc = $c->publishEvent('src_abc123', new PayloadEvent(
    type: 'order.created',
    data: ['order_id' => 'ORD-1'],
    idempotencyKey: 'order-1',
));
// $acc->eventId, $acc->status ("accepted" or "duplicate")
```

- `publishEvent` targets `POST /v1/sources/{key}/events`; duplicates return
  the stored event id without error.
- `getEvent` needs an env-scoped management key.
- 429/5xx and network errors retry with backoff (default 3 retries,
  honors `Retry-After`); other statuses throw `ApiError` with
  `retryable === false`.
- Tests: `php tests/run.php` (self-contained stub server, 11 checks; skips
  live). Live round-trip needs `PAYLOADFOX_E2E_BASE`,
  `PAYLOADFOX_E2E_KEY`, `PAYLOADFOX_E2E_SOURCE`.
