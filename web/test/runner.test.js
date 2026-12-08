import test from 'node:test'
import assert from 'node:assert/strict'

import { ExperimentRunner, defaultPlan } from '../js/experiment/runner.js'

function makeError(code, message) {
	const error = new Error(message)
	error.code = code
	error.httpAttempts = 1
	error.attempts = [{ attempt: 1, outcome: 'error', code }]
	return error
}

function createFakeClient(behavior) {
	const calls = []
	return {
		calls,
		async writeItem(input) {
			calls.push(input)
			return behavior(input)
		},
	}
}

const plan = [
	{ id: 'a', title: '成功A', key: 'k-a', value: 1 },
	{ id: 'b', title: '成功B', key: 'k-b', value: 2 },
	{ id: 'c', title: '成功C', key: 'k-c', value: 3 },
	{ id: 'd', title: '配额失败D', key: 'k-d', value: 4 },
	{ id: 'e', title: '超时失败E', key: 'k-e', value: 5 },
]

function behaviorWithPersistentFailures(input) {
	if (input.key === 'k-d') throw makeError('QUOTA_EXCEEDED', 'quota')
	if (input.key === 'k-e') throw makeError('TIMEOUT', 'timeout')
	return { result: { ok: true, replay: false }, httpAttempts: 1, attempts: [{ outcome: 'ok' }] }
}

test('run retains success and failure lists separately and tracks executions', async () => {
	const client = createFakeClient(behaviorWithPersistentFailures)
	const updates = []
	const runner = new ExperimentRunner({ client, steps: plan, onUpdate: (snap) => updates.push(snap.summary) })

	const summary = await runner.runAll()
	assert.deepEqual(summary, { total: 5, succeeded: 3, failed: 2, pending: 0, executions: 5 })
	assert.deepEqual(runner.succeededSteps().map((s) => s.id), ['a', 'b', 'c'])
	assert.deepEqual(runner.failedSteps().map((s) => s.id), ['d', 'e'])
	assert.equal(runner.steps.find((s) => s.id === 'd').errorCode, 'QUOTA_EXCEEDED')
	assert.equal(runner.steps.find((s) => s.id === 'e').errorCode, 'TIMEOUT')
	assert.ok(updates.length >= 5, 'UI update callbacks fire per step')

	// Each step dispatched exactly once in the initial run.
	assert.equal(client.calls.length, 5)
	for (const id of ['a', 'b', 'c', 'd', 'e']) {
		const key = `k-${id}`
		assert.equal(client.calls.filter((call) => call.key === key).length, 1)
	}
})

test('retryFailed dispatches only failed steps and never re-runs successes', async () => {
	const client = createFakeClient(behaviorWithPersistentFailures)
	const runner = new ExperimentRunner({ client, steps: plan })
	await runner.runAll()

	const retry = await runner.retryFailed()
	assert.deepEqual(retry.retriedIds, ['d', 'e'])

	// Only d and e received new dispatches; a/b/c untouched.
	for (const id of ['a', 'b', 'c']) {
		assert.equal(runner.steps.find((s) => s.id === id).executions, 1)
		assert.equal(client.calls.filter((call) => call.key === `k-${id}`).length, 1)
	}
	assert.equal(runner.steps.find((s) => s.id === 'd').executions, 2)
	assert.equal(runner.steps.find((s) => s.id === 'e').executions, 2)
	assert.equal(client.calls.length, 7)

	// Retries reuse the stable per-run idempotency key.
	const dKeys = client.calls.filter((call) => call.key === 'k-d').map((call) => call.idempotencyKey)
	assert.deepEqual(dKeys, [`${runner.runId}:d`, `${runner.runId}:d`])
})

test('after storage recovers, retrying failed items moves them to success', async () => {
	let recovered = false
	const client = createFakeClient((input) => {
		if (!recovered && (input.key === 'k-d' || input.key === 'k-e')) {
			throw makeError(input.key === 'k-d' ? 'QUOTA_EXCEEDED' : 'TIMEOUT', 'down')
		}
		return { result: { ok: true, replay: true }, httpAttempts: 1, attempts: [{ outcome: 'ok', replay: true }] }
	})
	const runner = new ExperimentRunner({ client, steps: plan })
	await runner.runAll()
	assert.equal(runner.summary().failed, 2)

	// User clears faults / restores storage, then retries the failed list.
	recovered = true
	const result = await runner.retryFailed()
	assert.deepEqual(result.retriedIds, ['d', 'e'])
	assert.equal(runner.summary().succeeded, 5)
	assert.equal(runner.summary().failed, 0)
	assert.equal(runner.succeededSteps().length, 5)
	// The originally successful three were never executed again.
	assert.equal(client.calls.filter((call) => ['k-a', 'k-b', 'k-c'].includes(call.key)).length, 3)
})

test('retryStep refuses non-failed steps and reset starts a fresh run', async () => {
	const client = createFakeClient(behaviorWithPersistentFailures)
	const runner = new ExperimentRunner({ client, steps: plan })
	await runner.runAll()

	const skipped = await runner.retryStep('a')
	assert.equal(skipped.skipped, true)

	await runner.retryStep('d')
	assert.equal(runner.steps.find((s) => s.id === 'd').status, 'failed') // still failing

	const oldRunId = runner.runId
	const snapshot = runner.reset()
	assert.notEqual(runner.runId, oldRunId)
	assert.equal(snapshot.summary.pending, 5)
	assert.ok(snapshot.steps.every((step) => step.status === 'pending' && step.executions === 0))
})

test('default plan contains the timeout-resend and failure scenarios', () => {
	const steps = defaultPlan()
	const ids = steps.map((step) => step.id)
	assert.deepEqual(ids, [
		'ok-1', 'timeout-resend', 'ok-2', 'flaky-503',
		'quota', 'privacy', 'timeout-lost',
	])
	const keys = new Set(steps.map((step) => step.key))
	assert.equal(keys.size, steps.length, 'each step has a unique sim key')
})

test('snapshot is serializable and history records retry kinds', async () => {
	const client = createFakeClient(behaviorWithPersistentFailures)
	const runner = new ExperimentRunner({ client, steps: plan })
	await runner.runAll()
	await runner.retryFailed()
	const snapshot = runner.snapshot()
	assert.doesNotThrow(() => JSON.stringify(snapshot))
	assert.deepEqual(runner.history.map((entry) => entry.kind), ['run-all', 'retry-failed'])
	assert.deepEqual(runner.history[1].touchedIds, ['d', 'e'])
})
