import test from 'node:test';
import assert from 'node:assert/strict';

import { ApiClient, ApiError } from '../js/api-client.js';

function jsonResponse(status, body) {
	return new Response(JSON.stringify(body), {
		status,
		headers: { 'Content-Type': 'application/json' },
	});
}

test('retries 503 with exponential backoff then succeeds', async () => {
	const calls = [];
	const retry = { attempts: 4, baseDelayMs: 10, maxDelayMs: 50 };
	const client = new ApiClient('', retry);
	globalThis.fetch = async (url, options) => {
		calls.push({ url, options });
		if (calls.length < 3) {
			return jsonResponse(503, { error: 'service is set to down' });
		}
		return jsonResponse(200, { status: 'ok' });
	};

	const result = await client.getHealth();
	assert.equal(result.status, 'ok');
	assert.equal(calls.length, 3);

	const delays = [];
	client.onRetry = ({ delay }) => delays.push(delay);
	calls.length = 0;
	await client.getHealth();
	assert.deepEqual(delays.slice(0, 2), [10, 20]);
});

test('non-retriable 400 fails immediately with field error', async () => {
	const client = new ApiClient('', { attempts: 3, baseDelayMs: 1, maxDelayMs: 2 });
	let calls = 0;
	globalThis.fetch = async () => {
		calls += 1;
		return jsonResponse(400, { error: 'arabic.lineHeight = 5 out of range [1, 3]' });
	};
	await assert.rejects(
		() => client.putScript('arabic', { fontSizePx: 17, lineHeight: 5, readableWidthCh: 55 }),
		(error) => error instanceof ApiError && error.status === 400 && error.retriable === false,
	);
	assert.equal(calls, 1);
});

test('network errors are treated as retriable', async () => {
	const client = new ApiClient('', { attempts: 2, baseDelayMs: 1, maxDelayMs: 2 });
	let calls = 0;
	globalThis.fetch = async () => {
		calls += 1;
		if (calls === 1) {
			throw new TypeError('fetch failed');
		}
		return jsonResponse(200, { status: 'ok' });
	};
	const result = await client.getHealth();
	assert.equal(result.status, 'ok');
	assert.equal(calls, 2);
});
