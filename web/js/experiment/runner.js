// ExperimentRunner orchestrates a fixed list of degradation steps against the
// Go simulator.
//
// Guarantees encoded here and covered by tests:
//   - each step keeps its own status, attempt trail and execution counter;
//   - after a run, succeeded and failed steps are retained as separate lists;
//   - retryFailed() dispatches ONLY steps whose status is failed;
//   - a succeeded step is never executed again by retry;
//   - every dispatch uses a stable idempotency key per (run, step), so the
//     Go side applies each logical write at most once.

export const STEP_PENDING = 'pending'
export const STEP_RUNNING = 'running'
export const STEP_SUCCEEDED = 'succeeded'
export const STEP_FAILED = 'failed'

export function defaultPlan() {
	return [
		{ id: 'ok-1', title: '正常写入 · 草稿标题', key: 'exp:ok-1', value: { unit: 'title', text: '存储实验台草稿' } },
		{ id: 'timeout-resend', title: '超时重发 · 首次慢响应但已落库', key: 'exp:timeout-resend', value: { unit: 'title', text: '超时重发剧本' } },
		{ id: 'ok-2', title: '正常写入 · 草稿正文', key: 'exp:ok-2', value: { unit: 'body', text: 'IndexeDB / localStorage / 内存三引擎切换' } },
		{ id: 'flaky-503', title: '抖动 503 · 重发后成功', key: 'exp:flaky', value: { unit: 'note', text: 'flaky first attempt' } },
		{ id: 'quota', title: '容量不足 · QuotaExceeded', key: 'exp:quota', value: { unit: 'body', text: 'quota step' } },
		{ id: 'privacy', title: '隐私模式 · 存储禁用', key: 'exp:privacy', value: { unit: 'note', text: 'privacy step' } },
		{ id: 'timeout-lost', title: '持续超时 · 客户端判失败但服务端已落库', key: 'exp:timeout-lost', value: { unit: 'body', text: 'timeout but applied' } },
	]
}

function generateRunId() {
	return `run-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`
}

export class ExperimentRunner {
	constructor({ client, steps = defaultPlan(), onUpdate = null, now = () => new Date().toISOString() } = {}) {
		if (!client) throw new Error('ExperimentRunner requires a SimClient')
		this.client = client
		this.onUpdate = onUpdate
		this.now = now
		this.runId = generateRunId()
		this.steps = steps.map((step) => this.freshStep(step))
		this.history = []
	}

	freshStep(step) {
		return {
			id: step.id,
			title: step.title,
			key: step.key,
			value: step.value ?? { note: step.id },
			status: STEP_PENDING,
			executions: 0,
			httpAttempts: 0,
			idempotencyKey: null,
			result: null,
			errorCode: null,
			errorMessage: null,
			attemptsLog: [],
			startedAt: null,
			finishedAt: null,
		}
	}

	emit(step = null, meta = {}) {
		this.onUpdate?.(this.snapshot(), { stepId: step?.id ?? null, ...meta })
	}

	async runAll() {
		const targets = this.steps.filter((step) => step.status === STEP_PENDING)
		for (const step of targets) {
			await this.execute(step)
		}
		this.recordHistory('run-all')
		return this.summary()
	}

	async retryFailed() {
		const failed = this.steps.filter((step) => step.status === STEP_FAILED)
		for (const step of failed) {
			await this.execute(step)
		}
		this.recordHistory('retry-failed', failed.map((step) => step.id))
		return { retriedIds: failed.map((step) => step.id), summary: this.summary() }
	}

	async retryStep(stepId) {
		const step = this.steps.find((item) => item.id === stepId)
		if (!step) throw new Error(`unknown step: ${stepId}`)
		if (step.status !== STEP_FAILED) {
			return { skipped: true, reason: `step is ${step.status}` }
		}
		await this.execute(step)
		this.recordHistory('retry-step', [step.id])
		return { retriedIds: [step.id], summary: this.summary() }
	}

	async execute(step) {
		step.status = STEP_RUNNING
		step.startedAt = this.now()
		step.executions += 1
		step.idempotencyKey = `${this.runId}:${step.id}`
		step.errorCode = null
		step.errorMessage = null
		this.emit(step, { phase: 'start' })
		try {
			const outcome = await this.client.writeItem({
				idempotencyKey: step.idempotencyKey,
				key: step.key,
				value: step.value,
			})
			step.httpAttempts = outcome.httpAttempts
			step.attemptsLog = outcome.attempts
			step.result = outcome.result
			step.status = STEP_SUCCEEDED
		} catch (error) {
			step.httpAttempts = error?.httpAttempts ?? step.attemptsLog.length
			step.attemptsLog = error?.attempts ?? step.attemptsLog
			step.errorCode = error?.code || 'UNKNOWN'
			step.errorMessage = error?.message || String(error)
			step.status = STEP_FAILED
		} finally {
			step.finishedAt = this.now()
			this.emit(step, { phase: 'finish' })
		}
		return step.status
	}

	// reset restores every step to pending; a new run id means a fresh
	// experiment while the UI may also reset the Go simulator separately.
	reset({ newRunId = true } = {}) {
		if (newRunId) this.runId = generateRunId()
		this.steps = this.steps.map((step) => this.freshStep({ id: step.id, title: step.title, key: step.key, value: step.value }))
		this.emit(null, { phase: 'reset' })
		return this.snapshot()
	}

	recordHistory(kind, touchedIds = []) {
		this.history.push({
			kind,
			at: this.now(),
			touchedIds,
			summary: this.summary(),
		})
	}

	succeededSteps() {
		return this.steps.filter((step) => step.status === STEP_SUCCEEDED)
	}

	failedSteps() {
		return this.steps.filter((step) => step.status === STEP_FAILED)
	}

	pendingSteps() {
		return this.steps.filter((step) => step.status === STEP_PENDING || step.status === STEP_RUNNING)
	}

	summary() {
		return {
			total: this.steps.length,
			succeeded: this.succeededSteps().length,
			failed: this.failedSteps().length,
			pending: this.pendingSteps().length,
			executions: this.steps.reduce((sum, step) => sum + step.executions, 0),
		}
	}

	snapshot() {
		return {
			runId: this.runId,
			summary: this.summary(),
			steps: this.steps.map((step) => ({ ...step, attemptsLog: [...step.attemptsLog] })),
			history: [...this.history],
		}
	}
}
