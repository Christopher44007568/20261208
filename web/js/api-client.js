// API client for the local Go response service.
// Retries locally with exponential backoff on network errors, 502/503/504
// (including the switchable "down" health state) and 429 responses.

const DEFAULT_RETRY = { attempts: 4, baseDelayMs: 200, maxDelayMs: 2000 };

const RETRY_STATUS = new Set([429, 502, 503, 504]);

export class ApiError extends Error {
	constructor(message, { status, retriable, cause } = {}) {
		super(message);
		this.name = 'ApiError';
		this.status = status;
		this.retriable = retriable;
		this.cause = cause;
	}
}

export class ApiClient {
	constructor(baseUrl = '', retry = DEFAULT_RETRY) {
		this.baseUrl = baseUrl.replace(/\/$/, '');
		this.retry = retry;
		this.onRetry = null;
	}

	url(path) {
		return `${this.baseUrl}${path}`;
	}

	async request(path, options = {}) {
		const attemptCount = this.retry.attempts;
		let lastError;
		for (let attempt = 1; attempt <= attemptCount; attempt += 1) {
			try {
				return await this.once(path, options);
			} catch (error) {
				lastError = error;
				if (!error.retriable || attempt === attemptCount) {
					break;
				}
				const delay = this.backoffDelay(attempt);
				if (typeof this.onRetry === 'function') {
					this.onRetry({ attempt, delay, error });
				}
				await sleep(delay);
			}
		}
		throw lastError;
	}

	async once(path, options) {
		let response;
		try {
			response = await fetch(this.url(path), {
				headers: { 'Content-Type': 'application/json' },
				...options,
			});
		} catch (cause) {
			throw new ApiError(`本地服务不可达：${cause.message}`, { retriable: true, cause });
		}
		const payload = await readPayload(response);
		if (!response.ok) {
			const message = payload?.error || `HTTP ${response.status}`;
			throw new ApiError(message, {
				status: response.status,
				retriable: RETRY_STATUS.has(response.status),
			});
		}
		return payload;
	}

	backoffDelay(attempt) {
	const exponential = this.retry.baseDelayMs * 2 ** (attempt - 1);
	return Math.min(exponential, this.retry.maxDelayMs);
}

	getHealth() {
		return this.request('/api/health');
	}

	setHealth(status) {
		return this.request('/api/health', {
			method: 'PUT',
			body: JSON.stringify({ status }),
		});
	}

	getConfig() {
		return this.request('/api/config');
	}

	putConfig(config) {
		return this.request('/api/config', {
			method: 'PUT',
			body: JSON.stringify(config),
		});
	}

	putScript(script, config) {
		return this.request(`/api/config/${script}`, {
			method: 'PUT',
			body: JSON.stringify(config),
		});
	}

	resetScript(script) {
		return this.request(`/api/config/${script}/reset`, { method: 'POST' });
	}

	restoreLegacy(legacy) {
		return this.request('/api/migrate/restore', {
			method: 'POST',
			body: JSON.stringify(legacy),
		});
	}
}

async function readPayload(response) {
	const text = await response.text();
	if (!text) {
		return null;
	}
	try {
		return JSON.parse(text);
	} catch {
		return { raw: text };
	}
}

function sleep(ms) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}
