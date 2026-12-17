// PayloadFox Node SDK: publish events, fetch them back, and survive transient
// failures with bounded retries. Mirrors packages/sdk-go (same API contract).

export class ApiError extends Error {
	/** @param {number} status HTTP status (0 = network). @param {boolean} retryable */
	constructor(status, message, retryable = false) {
		super(`payloadfox: http ${status}: ${message}`);
		this.name = 'ApiError';
		this.status = status;
		this.retryable = retryable;
	}
}

function sleep(ms, signal) {
	return new Promise((resolve) => {
		if (signal?.aborted) return resolve(false);
		const t = setTimeout(() => resolve(true), ms);
		signal?.addEventListener('abort', () => {
			clearTimeout(t);
			resolve(false);
		});
	});
}

/** Bounded exponential backoff with jitter (200ms, 400ms, 800ms … capped 5s). */
export async function sleepBackoff(ctx, attempt) {
	let ms = Math.min(200 * 2 ** attempt, 5000);
	ms = Math.floor(ms * (0.8 + 0.4 * Math.random()));
	return sleep(ms, ctx.signal);
}

/** Honor Retry-After (seconds, max 300) when present, else backoff. */
export async function sleepRetryAfter(ctx, attempt, value) {
	const n = Number.parseInt(String(value ?? '').trim(), 10);
	if (Number.isInteger(n) && n > 0 && n <= 300) {
		return sleep(n * 1000, ctx.signal);
	}
	return sleepBackoff(ctx, attempt);
}

async function readErrorMessage(res) {
	const text = (await res.text().catch(() => '')).slice(0, 1024).trim();
 if (text) {
		try {
			const parsed = JSON.parse(text);
			if (typeof parsed?.error === 'string') return parsed.error;
		} catch {
			/* fall through to raw text */
		}
		return text;
	}
	return res.statusText || `http ${res.status}`;
}

export class PayloadFox {
	/**
	 * @param {{ baseUrl: string; apiKey?: string; timeoutMs?: number; maxRetries?: number }} config
	 */
	constructor(config = {}) {
		if (!config.baseUrl) throw new Error('payloadfox: baseUrl required');
		this.baseUrl = String(config.baseUrl).replace(/\/+$/, '');
		this.apiKey = config.apiKey ?? '';
		this.timeoutMs = config.timeoutMs && config.timeoutMs > 0 ? config.timeoutMs : 10000;
		this.maxRetries = Number.isInteger(config.maxRetries) && config.maxRetries >= 0 ? config.maxRetries : 3;
	}

	async #fetch(path, { method = 'GET', body, headers = {}, signal } = {}) {
		const ctrl = new AbortController();
		const timer = setTimeout(() => ctrl.abort(), this.timeoutMs);
		const onAbort = () => ctrl.abort();
		signal?.addEventListener('abort', onAbort, { once: true });
		try {
			return await fetch(this.baseUrl + path, { method, body, headers, signal: ctrl.signal });
		} finally {
			clearTimeout(timer);
			signal?.removeEventListener('abort', onAbort);
		}
	}

	/**
	 * POST /v1/sources/{key}/events. A duplicate idempotency key returns the
	 * stored event with status "duplicate" and no error.
	 * @param {string} sourceKey
	 * @param {{ type?: string; source?: string; subject?: string; data: object; idempotencyKey?: string }} event
	 */
	async publishEvent(sourceKey, event, ctx = {}) {
		const body = JSON.stringify(event.data ?? {});
		let lastErr = new ApiError(0, 'unreachable', true);
		for (let attempt = 0; ; attempt++) {
			const headers = { 'Content-Type': 'application/json' };
			if (event.idempotencyKey) headers['Idempotency-Key'] = event.idempotencyKey;
			if (event.type) headers['X-PayloadFox-Event-Type'] = event.type;
			let res;
			try {
				res = await this.#fetch(`/v1/sources/${sourceKey}/events`, { method: 'POST', body, headers, signal: ctx.signal });
			} catch (err) {
				lastErr = new ApiError(0, err?.message ?? 'network error', true);
				if (attempt >= this.maxRetries) throw lastErr;
				if (!(await sleepBackoff(ctx, attempt))) throw lastErr;
				continue;
			}
			if (res.status === 429 || res.status >= 500) {
				lastErr = new ApiError(res.status, await readErrorMessage(res), true);
				if (attempt >= this.maxRetries) throw lastErr;
				if (!(await sleepRetryAfter(ctx, attempt, res.headers.get('retry-after')))) throw lastErr;
				continue;
			}
			if (res.status !== 202) {
				throw new ApiError(res.status, await readErrorMessage(res), false);
			}
			return res.json();
		}
	}

	/** GET /v1/events/{id} (requires an env-scoped management key). */
	async getEvent(eventId, ctx = {}) {
		let lastErr = new ApiError(0, 'unreachable', true);
		for (let attempt = 0; ; attempt++) {
			const headers = {};
			if (this.apiKey) headers['Authorization'] = `Bearer ${this.apiKey}`;
			let res;
			try {
				res = await this.#fetch(`/v1/events/${eventId}`, { headers, signal: ctx.signal });
			} catch (err) {
				lastErr = new ApiError(0, err?.message ?? 'network error', true);
				if (attempt >= this.maxRetries) throw lastErr;
				if (!(await sleepBackoff(ctx, attempt))) throw lastErr;
				continue;
			}
			if (res.status === 429 || res.status >= 500) {
				lastErr = new ApiError(res.status, await readErrorMessage(res), true);
				if (attempt >= this.maxRetries) throw lastErr;
				if (!(await sleepRetryAfter(ctx, attempt, res.headers.get('retry-after')))) throw lastErr;
				continue;
			}
			if (res.status !== 200) {
				throw new ApiError(res.status, await readErrorMessage(res), false);
			}
			return res.json();
		}
	}
}
