import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import { PayloadFox, ApiError } from '../src/client.js';

function stub(handler) {
	const server = http.createServer(handler);
	return new Promise((resolve) => {
		server.listen(0, '127.0.0.1', () => {
			resolve({ server, url: `http://127.0.0.1:${server.address().port}` });
		});
	});
}

function json(res, code, obj) {
	const body = JSON.stringify(obj);
	res.writeHead(code, { 'Content-Type': 'application/json' });
	res.end(body);
}

function client(url, extra = {}) {
	return new PayloadFox({ baseUrl: url, timeoutMs: 5000, maxRetries: 3, ...extra });
}

test('publish success sends headers and returns event id', async () => {
	const { server, url } = await stub((req, res) => {
		assert.equal(req.url, '/v1/sources/src_1/events');
		assert.equal(req.headers['idempotency-key'], 'k-1');
		assert.equal(req.headers['x-payloadfox-event-type'], 'order.created');
		json(res, 202, { success: true, event_id: 'evt_1', status: 'accepted' });
	});
	try {
		const acc = await client(url).publishEvent('src_1', {
			type: 'order.created',
			data: { order_id: 'O-1' },
			idempotencyKey: 'k-1',
		});
		assert.equal(acc.event_id, 'evt_1');
		assert.equal(acc.success, true);
	} finally {
		server.close();
	}
});

test('publish duplicate returns stored status without error', async () => {
	const { server, url } = await stub((req, res) => {
		json(res, 202, { success: true, event_id: 'evt_1', status: 'duplicate' });
	});
	try {
		const acc = await client(url).publishEvent('src_1', { data: {} });
		assert.equal(acc.status, 'duplicate');
	} finally {
		server.close();
	}
});

test('publish 401 is non-retryable', async () => {
	const { server, url } = await stub((req, res) => {
		json(res, 401, { error: 'invalid signature' });
	});
	try {
		await assert.rejects(() => client(url).publishEvent('src_1', { data: {} }), (err) => {
			assert.ok(err instanceof ApiError);
			assert.equal(err.status, 401);
			assert.equal(err.retryable, false);
			return true;
		});
	} finally {
		server.close();
	}
});

test('publish retries 500s then succeeds', async () => {
	let hits = 0;
	const { server, url } = await stub((req, res) => {
		hits += 1;
		if (hits < 3) return json(res, 500, { error: 'boom' });
		json(res, 202, { success: true, event_id: 'evt_9', status: 'accepted' });
	});
	try {
		const acc = await client(url).publishEvent('src_1', { data: {} });
		assert.equal(acc.event_id, 'evt_9');
		assert.equal(hits, 3);
	} finally {
		server.close();
	}
});

test('publish exhausts retries then throws retryable', async () => {
	let hits = 0;
	const { server, url } = await stub((req, res) => {
		hits += 1;
		json(res, 503, { error: 'down' });
	});
	try {
		await assert.rejects(
			() => client(url, { maxRetries: 2 }).publishEvent('src_1', { data: {} }),
			(err) => {
				assert.ok(err instanceof ApiError);
				assert.equal(err.retryable, true);
				return true;
			},
		);
		assert.equal(hits, 3);
	} finally {
		server.close();
	}
});

test('getEvent sends bearer key; missing key fails', async () => {
	const { server, url } = await stub((req, res) => {
		if (req.headers.authorization !== 'Bearer k-secret') return json(res, 401, { error: 'no' });
		json(res, 200, { id: 'evt_1', event_type: 'order.created' });
	});
	try {
		const ev = await client(url, { apiKey: 'k-secret' }).getEvent('evt_1');
		assert.equal(ev.id, 'evt_1');
		await assert.rejects(() => client(url).getEvent('evt_1'));
	} finally {
		server.close();
	}
});

test('constructor requires baseUrl', () => {
	assert.throws(() => new PayloadFox({}), /baseUrl/);
});

test('live publish round-trip (gated)', async (t) => {
	const base = process.env.PAYLOADFOX_E2E_BASE;
	const key = process.env.PAYLOADFOX_E2E_KEY;
	const src = process.env.PAYLOADFOX_E2E_SOURCE;
	if (!base || !key || !src) {
		t.skip('live env not set');
		return;
	}
	const c = new PayloadFox({ baseUrl: base, apiKey: key });
	const acc = await c.publishEvent(src, {
		type: 'sdk.e2e',
		data: { hello: 'node-sdk' },
		idempotencyKey: 'node-sdk-live-1',
	});
	assert.ok(acc.event_id);
	const ev = await c.getEvent(acc.event_id);
	assert.equal(ev.id, acc.event_id);
});
