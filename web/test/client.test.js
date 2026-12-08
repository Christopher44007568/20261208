import test from 'node:test'
import assert from 'node:assert/strict'

import { SimClient, TimeoutError, DegradedWriteError } from '../js/experiment/client.js'

function jsonResponse(status, payload) {
	return { ok: status >= 200 && status < 300, status, json: async () => payload }
}

function abortableDelayedResponse(delayMs, payload = { ok: true }) {
	return (url, options) => new Promise((resolve, reject) => {
		const timer = setTimeout(() => resolve(jsonResponse(200, payload)), delayMs)
		options.signal.addEventListener('abort', () => {
			clearTimeout(timer)
			const error = new Error('The operation was aborted')
			error.name = 'AbortError'
			reject(error)
		}, { once: true })
	})
}

test('timeout triggers abort and resend with the same idempotency key', async () => {
	const calls = []
	let first = true
	const fetchImpl = async (url, options) => {
		calls.push({ url, body: JSON.parse(options.body), signal: options.signal })
		if (first) {
			first = false
			return abortableDelayedResponse(5000)(url, options)
		}
		return jsonResponse(200, { ok: true, replay: true, attempt: 2 })
	}
	const attempts = []
	const client = new SimClient('http://test', {
		fetchImpl, timeoutMs: 25, maxAttempts: 2, backoffMs: 5,
		onAttempt: (record) => attempts.push(record),
	})

	const outcome = await client.writeItem({ idempotencyKey: 'idem-1', key: 'k1', value: 'v' })
	assert.equal(outcome.httpAttempts, 2)
	assert.equal(outcome.result.replay, true)
	assert.equal(calls.length, 2)
	assert.equal(calls[0].body.idempotencyKey, 'idem-1')
	assert.equal(calls[1].body.idempotencyKey, 'idem-1', 'resend must reuse the idempotency key')
	assert.ok(calls[0].signal)
	assert.ok(attempts.some((record) => record.outcome === 'timeout'))
	assert.ok(attempts.some((record) => record.outcome === 'ok'))
})

test('quota rejection is permanent and is not retried', async () => {
	const calls = []
	const fetchImpl = async (url, options) => {
		calls.push({ url, options })
		return jsonResponse(507, { ok: false, error: { code: 'QUOTA_EXCEEDED', message: 'full' } })
	}
	const client = new SimClient('http://test', { fetchImpl, timeoutMs: 50, maxAttempts: 3, backoffMs: 1 })
	await assert.rejects(
		() => client.writeItem({ idempotencyKey: 'q', key: 'qk', value: 1 }),
		(error) => {
			assert.ok(error instanceof DegradedWriteError)
			assert.equal(error.code, 'QUOTA_EXCEEDED')
			assert.equal(error.retryable, false)
			return true
		},
	)
	assert.equal(calls.length, 1, 'permanent storage error must not be retried')
})

test('503 is retried and succeeds on the resend', async () => {
	const calls = []
	let failOnce = true
	const fetchImpl = async (url) => {
		calls.push(url)
		if (failOnce) {
			failOnce = false
			return jsonResponse(503, { ok: false, error: { code: 'SIM_TRANSIENT', message: 'flaky' } })
		}
		return jsonResponse(200, { ok: true, replay: false })
	}
	const client = new SimClient('http://test', { fetchImpl, timeoutMs: 50, maxAttempts: 3, backoffMs: 1 })
	const outcome = await client.writeItem({ idempotencyKey: 'f', key: 'fk', value: 2 })
	assert.equal(outcome.httpAttempts, 2)
	assert.equal(calls.length, 2)
})

test('persistent timeouts exhaust attempts and raise TimeoutError with trail', async () => {
	const fetchImpl = async (url, options) => abortableDelayedResponse(5000)(url, options)
	const client = new SimClient('http://test', { fetchImpl, timeoutMs: 10, maxAttempts: 2, backoffMs: 1 })
	const error = await client.writeItem({ idempotencyKey: 't', key: 'tk', value: 3 }).then(
		() => null,
		(cause) => cause,
	)
	assert.ok(error instanceof TimeoutError)
	assert.equal(error.code, 'TIMEOUT')
	assert.equal(error.httpAttempts, 2)
	assert.equal(error.attempts.length, 2)
	assert.ok(error.attempts.every((attempt) => attempt.outcome === 'timeout'))
})

test('control-plane endpoints use expected methods and paths', async () => {
	const requests = []
	const fetchImpl = async (url, options = {}) => {
		requests.push({ url, method: options.method || 'GET', body: options.body })
		if (url.endsWith('/api/health')) return jsonResponse(200, { ok: true })
		if (url.endsWith('/api/sim/state')) return jsonResponse(200, { items: [] })
		return jsonResponse(200, { ok: true })
	}
	const client = new SimClient('http://test', { fetchImpl })
	assert.equal((await client.health()).ok, true)
	assert.deepEqual(await client.serverState(), { items: [] })
	await client.configureFault({ mode: 'quota' })
	await client.clearFaults('k1')
	await client.resetExperiment()
	assert.deepEqual(requests.map((r) => [r.method, r.url]), [
		['GET', 'http://test/api/health'],
		['GET', 'http://test/api/sim/state'],
		['POST', 'http://test/api/faults'],
		['DELETE', 'http://test/api/faults?key=k1'],
		['POST', 'http://test/api/experiment/reset'],
	])
	assert.ok(JSON.parse(requests[2].body).mode === 'quota')
})
