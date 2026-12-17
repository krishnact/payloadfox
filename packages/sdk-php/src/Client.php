<?php

declare(strict_types=1);

namespace PayloadFox;

/** Non-2xx response. Retryable marks 429/5xx and network errors. */
class ApiError extends \RuntimeException
{
	public function __construct(
		public readonly int $status,
		string $message,
		public readonly bool $retryable = false,
	) {
		parent::__construct("payloadfox: http {$status}: {$message}");
	}
}

/** Accepted 202 ingestion response. */
class Accepted
{
	public function __construct(
		public readonly bool $success,
		public readonly string $eventId,
		public readonly string $status,
		public readonly string $receivedAt,
	) {
	}
}

/**
 * Publishable event. The raw provider payload is $data; type/subject travel
 * as headers like the other first-party SDKs.
 */
class PayloadEvent
{
	/** @param array<string,mixed> $data */
	public function __construct(
		public readonly string $type = '',
		public readonly string $source = '',
		public readonly string $subject = '',
		public readonly array $data = [],
		public readonly string $idempotencyKey = '',
	) {
	}
}

/** Go/Node-compatible client: publish + fetch with bounded retries. */
class Client
{
	private string $baseUrl;
	private string $apiKey;
	private int $timeoutMs;
	private int $maxRetries;

	/** @param array{baseUrl:string,apiKey?:string,timeoutMs?:int,maxRetries?:int} $config */
	public function __construct(array $config)
	{
		if (empty($config['baseUrl'])) {
			throw new \InvalidArgumentException('payloadfox: baseUrl required');
		}
		$this->baseUrl = rtrim($config['baseUrl'], '/');
		$this->apiKey = $config['apiKey'] ?? '';
		$this->timeoutMs = max(1, (int) ($config['timeoutMs'] ?? 10000));
		$this->maxRetries = max(0, (int) ($config['maxRetries'] ?? 3));
	}

	/**
	 * POST /v1/sources/{key}/events. A duplicate idempotency key returns the
	 * stored event with status "duplicate" and no error.
	 */
	public function publishEvent(string $sourceKey, PayloadEvent $event): Accepted
	{
		$body = json_encode($event->data, JSON_THROW_ON_ERROR);
		$headers = ['Content-Type: application/json'];
		if ($event->idempotencyKey !== '') {
			$headers[] = 'Idempotency-Key: ' . $event->idempotencyKey;
		}
		if ($event->type !== '') {
			$headers[] = 'X-PayloadFox-Event-Type: ' . $event->type;
		}
		$attempt = 0;
		while (true) {
			[$code, $raw, $retryAfter, $err] = $this->request('POST', "/v1/sources/{$sourceKey}/events", $headers, $body);
			if ($err !== null) {
				$exc = new ApiError(0, $err, true);
				if ($attempt >= $this->maxRetries || !$this->backoff($attempt)) {
					throw $exc;
				}
				$attempt++;
				continue;
			}
			if ($code === 429 || $code >= 500) {
				$exc = new ApiError($code, self::errorMessage($raw, $code), true);
				if ($attempt >= $this->maxRetries || !$this->sleepRetryAfter($attempt, $retryAfter)) {
					throw $exc;
				}
				$attempt++;
				continue;
			}
			if ($code !== 202) {
				throw new ApiError($code, self::errorMessage($raw, $code), false);
			}
			$dec = json_decode($raw, true);
			if (!is_array($dec) || !isset($dec['event_id'])) {
				throw new ApiError($code, 'invalid accepted payload', false);
			}
			return new Accepted((bool) ($dec['success'] ?? false), (string) $dec['event_id'], (string) ($dec['status'] ?? ''), (string) ($dec['received_at'] ?? ''));
		}
	}

	/** GET /v1/events/{id} (requires an env-scoped management key). */
	public function getEvent(string $eventId): array
	{
		$headers = $this->apiKey !== '' ? ['Authorization: Bearer ' . $this->apiKey] : [];
		$attempt = 0;
		while (true) {
			[$code, $raw, $retryAfter, $err] = $this->request('GET', "/v1/events/{$eventId}", $headers, null);
			if ($err !== null) {
				$exc = new ApiError(0, $err, true);
				if ($attempt >= $this->maxRetries || !$this->backoff($attempt)) {
					throw $exc;
				}
				$attempt++;
				continue;
			}
			if ($code === 429 || $code >= 500) {
				$exc = new ApiError($code, self::errorMessage($raw, $code), true);
				if ($attempt >= $this->maxRetries || !$this->sleepRetryAfter($attempt, $retryAfter)) {
					throw $exc;
				}
				$attempt++;
				continue;
			}
			if ($code !== 200) {
				throw new ApiError($code, self::errorMessage($raw, $code), false);
			}
			$dec = json_decode($raw, true);
			if (!is_array($dec)) {
				throw new ApiError($code, 'invalid event payload', false);
			}
			return $dec;
		}
	}

	/** @return array{int,string,string|null,string|null} [code, body, retry-after, curl-error] */
	private function request(string $method, string $path, array $headers, ?string $body): array
	{
		$ch = curl_init($this->baseUrl . $path);
		curl_setopt($ch, CURLOPT_RETURNTRANSFER, true);
		curl_setopt($ch, CURLOPT_CUSTOMREQUEST, $method);
		curl_setopt($ch, CURLOPT_HTTPHEADER, $headers);
		curl_setopt($ch, CURLOPT_TIMEOUT_MS, $this->timeoutMs);
		curl_setopt($ch, CURLOPT_CONNECTTIMEOUT_MS, min($this->timeoutMs, 5000));
		$respHeaders = [];
		curl_setopt($ch, CURLOPT_HEADERFUNCTION, function ($ch, string $line) use (&$respHeaders): int {
			$parts = explode(':', $line, 2);
			if (count($parts) === 2) {
				$respHeaders[strtolower(trim($parts[0]))] = trim($parts[1]);
			}
			return strlen($line);
		});
		if ($body !== null) {
			curl_setopt($ch, CURLOPT_POSTFIELDS, $body);
		}
		$raw = curl_exec($ch);
		if ($raw === false) {
			$err = curl_error($ch) ?: 'network error';
			curl_close($ch);
			return [0, '', null, $err];
		}
		$code = (int) curl_getinfo($ch, CURLINFO_HTTP_CODE);
		curl_close($ch);
		return [$code, (string) $raw, $respHeaders['retry-after'] ?? null, null];
	}

	private function backoff(int $attempt): bool
	{
		$ms = min(200 * (2 ** $attempt), 5000);
		$ms = (int) ($ms * (0.8 + mt_rand() / mt_getrandmax() * 0.4));
		usleep($ms * 1000);
		return true;
	}

	private function sleepRetryAfter(int $attempt, ?string $retryAfter): bool
	{
		$n = (int) trim((string) $retryAfter);
		if ($n > 0 && $n <= 300) {
			sleep($n);
			return true;
		}
		return $this->backoff($attempt);
	}

	private static function errorMessage(string $raw, int $code): string
	{
		$trimmed = trim(substr($raw, 0, 1024));
		if ($trimmed !== '') {
			$dec = json_decode($trimmed, true);
			if (is_array($dec) && isset($dec['error']) && is_string($dec['error'])) {
				return $dec['error'];
			}
			return $trimmed;
		}
		return "http {$code}";
	}
}
