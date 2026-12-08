import test from 'node:test'
import assert from 'node:assert/strict'

import { buildDiff, summarizeDiff, VERDICT } from '../js/experiment/diff.js'

const snapshot = {
	runId: 'run-xyz',
	steps: [
		{ id: 'ok', key: 'k-ok', idempotencyKey: 'run-xyz:ok', status: 'succeeded', errorCode: null, httpAttempts: 1, executions: 1 },
		{ id: 'lost', key: 'k-lost', idempotencyKey: 'run-xyz:lost', status: 'failed', errorCode: 'TIMEOUT', httpAttempts: 2, executions: 1 },
		{ id: 'quota', key: 'k-quota', idempotencyKey: 'run-xyz:quota', status: 'failed', errorCode: 'QUOTA_EXCEEDED', httpAttempts: 1, executions: 1 },
		{ id: 'pending', key: 'k-pending', idempotencyKey: 'run-xyz:pending', status: 'pending', errorCode: null, httpAttempts: 0, executions: 0 },
	],
}

const serverState = {
	items: [
		{ key: 'k-ok', revision: 1, idempotencyKey: 'run-xyz:ok' },
		{ key: 'k-lost', revision: 1, idempotencyKey: 'run-xyz:lost' },
	],
	requests: [
		{ idempotencyKey: 'run-xyz:ok', key: 'k-ok', applied: true, outcome: 'applied' },
		{ idempotencyKey: 'run-xyz:lost', key: 'k-lost', applied: true, outcome: 'applied' },
		{ idempotencyKey: 'run-xyz:lost', key: 'k-lost', applied: false, outcome: 'deduped' },
		{ idempotencyKey: 'run-xyz:quota', key: 'k-quota', applied: false, outcome: 'rejected-quota' },
	],
}

test('diff locates the timeout-but-applied divergence and consistent failures', () => {
	const rows = buildDiff(snapshot, serverState)
	const byId = Object.fromEntries(rows.map((row) => [row.id, row]))

	assert.equal(byId.ok.verdict, VERDICT.CONSISTENT)
	assert.equal(byId.ok.serverApplied, true)
	assert.equal(byId.ok.appliedRequests, 1)

	assert.equal(byId.lost.verdict, VERDICT.DIVERGED_TIMEOUT_APPLIED)
	assert.equal(byId.lost.serverApplied, true)
	assert.equal(byId.lost.serverRevision, 1)
	assert.equal(byId.lost.serverRequests, 2)
	assert.equal(byId.lost.appliedRequests, 1, 'exactly one server-side apply despite resend')
	assert.match(byId.lost.explanation, /服务端已落库/)

	assert.equal(byId.quota.verdict, VERDICT.CONSISTENT_FAILURE)
	assert.equal(byId.quota.serverApplied, false)
	assert.equal(byId.quota.appliedRequests, 0)

	assert.equal(byId.pending.verdict, VERDICT.PENDING)

	const counts = summarizeDiff(rows)
	assert.deepEqual(counts, {
		consistent: 1,
		'diverged-timeout-applied': 1,
		'consistent-failure': 1,
		pending: 1,
	})
})

test('diff handles empty server state defensively', () => {
	const rows = buildDiff({ steps: [snapshot.steps[2]] }, null)
	assert.equal(rows[0].verdict, VERDICT.CONSISTENT_FAILURE)
})
