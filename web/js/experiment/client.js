// SimClient talks to the Go storage-degradation simulator.
//
// A write is attempted with a per-request timeout (AbortController). Timeouts
// and 5xx/network errors are retried with the SAME idempotency key; permanent
// rejections (QUOTA_EXCEEDED / STORAGE_DISABLED / other 4xx) are not retried.
// Every HTTP attempt is reported through onAttempt so the UI can show the
// timeout-resend trail and compare it with the server request log.

export class TimeoutError extends Error {
	constructor(message, { attempts = [], httpAttempts = 0 } = {}) {
		super(message)
		this.name = 'TimeoutError'
		this.code = 'TIMEOUT'
		this.retryable = true
		this.attempts = attempts
		this.httpAttempts = httpAttempts
	}
}

export class DegradedWriteError extends Error {
	constructor(code, message, { retryable = false, status = 0, attempts = [], httpAttempts = 0, cause } = {}) {
		super(message)
		this.name = 'DegradedWriteError'
		this.code = code
		this.retryable = retryable
		this.status = status
		this.attempts = attempts
		this.httpAttempts = httpAttempts
		if (cause) this.cause = cause
	}
}

const defaultSleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms))

// Storage capability rejections are permanent for the current fault profile:
// retrying the same write cannot help until the environment/fault changes.
const PERMANENT_ERROR_CODES = new Set([
	'QUOTA_EXCEEDED',
	'STORAGE_DISABLED',
	'BAD_REQUEST',
	'UNKNOWN_FAULT_MODE',
])

function isRetryableError(code, status) {
	if (PERMANENT_ERROR_CODES.has(code)) return false
	return status >= 500 || status === 429
}

export class SimClient {
	constructor(baseUrl = '', options = {}) {
		this.baseUrl = baseUrl.replace(/\/+$/, '')
		// Wrap the global fetch so calling this.fetchImpl(...) with the
		// client as receiver does not trigger "Illegal invocation".
		this.fetchImpl = options.fetchImpl
			?? ((url, init) => fetch(url, init))
		if (!this.fetchImpl) throw new Error('SimClient requires fetch')
		this.timeoutMs = options.timeoutMs ?? 500
		this.maxAttempts = options.maxAttempts ?? 2
		this.backoffMs = options.backoffMs ?? 60
		this.sleep = options.sleep ?? defaultSleep
		this.onAttempt = options.onAttempt ?? null
	}

	async getJSON(path) {
		const response = await this.fetchImpl(this.baseUrl + path, { method: 'GET' })
		return this.readJSON(response)
	}

	async sendJSON(method, path, body) {
		const response = await this.fetchImpl(this.baseUrl + path, {
			method,
			headers: { 'Content-Type': 'application/json' },
			body: body === undefined ? undefined : JSON.stringify(body),
		})
		return this.readJSON(response)
	}

	async readJSON(response) {
		const data = await response.json().catch(() => ({}))
		if (!response.ok) {
			const error = data?.error || {}
			const code = error.code || `HTTP_${response.status}`
			throw new DegradedWriteError(
				code,
				error.message || `请求失败（HTTP ${response.status}）`,
				{ retryable: isRetryableError(code, response.status), status: response.status },
			)
		}
		return data
	}

	health() {
		return this.getJSON('/api/health')
	}

	serverState() {
		return this.getJSON('/api/sim/state')
	}

	configureFault(fault) {
		return this.sendJSON('POST', '/api/faults', fault)
	}

	clearFaults(key) {
		const query = key ? `?key=${encodeURIComponent(key)}` : ''
		return this.sendJSON('DELETE', `/api/faults${query}`)
	}

	resetExperiment() {
		return this.sendJSON('POST', '/api/experiment/reset', {})
	}

	// writeItem performs the timeout/resend loop for one experiment step.
	async writeItem({ idempotencyKey, key, value }) {
		const attemptLog = []
		let lastError = null
		for (let attempt = 1; attempt <= this.maxAttempts; attempt += 1) {
			const controller = new AbortController()
			let timedOut = false
			const timer = setTimeout(() => {
				timedOut = true
				controller.abort()
			}, this.timeoutMs)
			const startedAt = Date.now()
			let record
			try {
				const response = await this.fetchImpl(`${this.baseUrl}/api/sim/write`, {
					method: 'POST',
					headers: { 'Content-Type': 'application/json', 'Idempotency-Key': idempotencyKey },
					body: JSON.stringify({ idempotencyKey, key, value }),
					signal: controller.signal,
				})
				clearTimeout(timer)
				const data = await response.json().catch(() => ({}))
				const elapsedMs = Date.now() - startedAt
				if (response.ok && data.ok) {
					record = { attempt, outcome: 'ok', elapsedMs, replay: Boolean(data.replay) }
					attemptLog.push(record)
					this.onAttempt?.({ idempotencyKey, key, ...record })
					return { result: data, httpAttempts: attempt, attempts: attemptLog }
				}
				const errorInfo = data?.error || {}
				const code = errorInfo.code || data.code || `HTTP_${response.status}`
				record = { attempt, outcome: 'error', code, status: response.status, elapsedMs }
				attemptLog.push(record)
				this.onAttempt?.({ idempotencyKey, key, ...record })
				const error = new DegradedWriteError(code, errorInfo.message || `写入失败（HTTP ${response.status}）`, {
					retryable: isRetryableError(code, response.status),
					status: response.status,
					attempts: attemptLog,
					httpAttempts: attempt,
				})
				lastError = error
				if (!error.retryable) throw error
			} catch (error) {
				clearTimeout(timer)
				if (error instanceof DegradedWriteError) {
					throw error
				}
				if (timedOut || error?.name === 'AbortError') {
					record = { attempt, outcome: 'timeout', elapsedMs: this.timeoutMs }
					attemptLog.push(record)
					this.onAttempt?.({ idempotencyKey, key, ...record })
					lastError = new TimeoutError(
						`第 ${attempt} 次请求超过 ${this.timeoutMs}ms 未响应，触发超时重发`,
						{ attempts: attemptLog, httpAttempts: attempt },
					)
				} else {
					record = { attempt, outcome: 'network-error', message: String(error?.message || error), elapsedMs: Date.now() - startedAt }
					attemptLog.push(record)
					this.onAttempt?.({ idempotencyKey, key, ...record })
					lastError = new DegradedWriteError('NETWORK_ERROR', error?.message || '网络错误', {
						retryable: true, attempts: attemptLog, httpAttempts: attempt, cause: error,
					})
				}
			}
			if (attempt < this.maxAttempts) {
				await this.sleep(this.backoffMs)
			}
		}
		throw lastError instanceof Error ? lastError : new Error('write failed')
	}
}
