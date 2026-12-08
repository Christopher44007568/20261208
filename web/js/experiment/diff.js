// Difference locating: join the runner's client-side view of each step with
// the Go simulator's authoritative items and request log. The key case is a
// step the client marks failed after timeout while the server already applied
// the write — the visible divergence explains the resend difference.

export const VERDICT = {
	CONSISTENT: 'consistent',
	CONSISTENT_FAILURE: 'consistent-failure',
	DIVERGED_TIMEOUT_APPLIED: 'diverged-timeout-applied',
	DIVERGED_CLIENT_ONLY: 'diverged-client-only',
	PENDING: 'pending',
}

export function buildDiff(runnerSnapshot, serverState) {
	const items = serverState?.items ?? []
	const requests = serverState?.requests ?? []
	const itemByKey = new Map(items.map((item) => [item.key, item]))

	return (runnerSnapshot?.steps ?? []).map((step) => {
		const serverItem = itemByKey.get(step.key) ?? null
		const stepRequests = requests.filter((entry) =>
			entry.idempotencyKey === step.idempotencyKey || entry.key === step.key)
		const appliedRequests = stepRequests.filter((entry) => entry.applied)

		let verdict = VERDICT.PENDING
		let explanation = '步骤尚未执行'
		if (step.status === 'succeeded' && serverItem) {
			verdict = VERDICT.CONSISTENT
			explanation = `客户端确认成功，服务端存在 item revision=${serverItem.revision}`
		} else if (step.status === 'failed' && serverItem) {
			verdict = VERDICT.DIVERGED_TIMEOUT_APPLIED
			explanation = `客户端判定失败（${step.errorCode}），但服务端已落库 revision=${serverItem.revision}：响应超时/丢失，重发前的写入实际生效`
		} else if (step.status === 'failed' && !serverItem) {
			verdict = VERDICT.CONSISTENT_FAILURE
			explanation = `客户端失败（${step.errorCode}），服务端无此 item：失败两侧一致`
		} else if (step.status === 'succeeded' && !serverItem) {
			verdict = VERDICT.DIVERGED_CLIENT_ONLY
			explanation = '客户端报告成功但服务端查无 item，需要检查接口/环境'
		}

		return {
			id: step.id,
			title: step.title,
			key: step.key,
			clientStatus: step.status,
			errorCode: step.errorCode,
			httpAttempts: step.httpAttempts,
			executions: step.executions,
			serverApplied: Boolean(serverItem),
			serverRevision: serverItem?.revision ?? null,
			serverRequests: stepRequests.length,
			appliedRequests: appliedRequests.length,
			verdict,
			explanation,
		}
	})
}

export function summarizeDiff(diffRows) {
	return diffRows.reduce((acc, row) => {
		acc[row.verdict] = (acc[row.verdict] ?? 0) + 1
		return acc
	}, {})
}
