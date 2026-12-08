// api.js — thin fetch client for the Go mock bilingual-sync API.
// Every call carries stable provenance headers; the sync body also embeds the
// full source object so run records and request logs can be cross-checked.

const CLIENT_ID_KEY = 'bse.clientId.v1';

export function makeClientId() {
	try {
		if (globalThis.crypto?.randomUUID) return `web-${crypto.randomUUID()}`;
	} catch {
		/* fall through */
	}
	return `web-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`;
}

export function loadClientId(storage = globalThis.localStorage) {
	try {
		let id = storage.getItem(CLIENT_ID_KEY);
		if (!id) {
			id = makeClientId();
			storage.setItem(CLIENT_ID_KEY, id);
		}
		return id;
	} catch {
		return makeClientId();
	}
}

export function makeSessionId() {
	return `sess-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
}

export class ApiError extends Error {
	constructor(code, message, status) {
		super(message);
		this.name = 'ApiError';
		this.code = code;
		this.status = status;
	}
}

export class SyncApi {
	constructor(options = {}) {
		this.base = options.base || '';
		this.clientId = options.clientId || loadClientId();
		this.sessionId = options.sessionId || makeSessionId();
		this.user = options.user || 'demo-editor';
		this.app = 'bilingual-sync-editor';
	}

	source(trigger, extra = {}) {
		return {
			app: this.app,
			clientId: this.clientId,
			sessionId: this.sessionId,
			user: this.user,
			entry: 'web-editor',
			trigger: trigger || 'sync',
			...extra,
		};
	}

	headers() {
		return {
			'Content-Type': 'application/json',
			'X-BSE-App': this.app,
			'X-BSE-Client-Id': this.clientId,
			'X-BSE-Session-Id': this.sessionId,
			'X-BSE-User': this.user,
			'X-BSE-Entry': 'web-editor',
		};
	}

	async request(path, options = {}) {
		const response = await fetch(this.base + path, {
			...options,
			headers: { ...this.headers(), ...(options.headers || {}) },
		});
		let body = null;
		const text = await response.text();
		if (text) {
			try {
				body = JSON.parse(text);
			} catch {
				body = { raw: text };
			}
		}
		if (!response.ok) {
			const err = body?.error || {};
			throw new ApiError(err.code || `HTTP_${response.status}`, err.message || response.statusText, response.status);
		}
		return body;
	}

	health() {
		return this.request('/api/health');
	}

	document() {
		return this.request('/api/document');
	}

	sync(payload) {
		return this.request('/api/sync', { method: 'POST', body: JSON.stringify(payload) });
	}

	runs() {
		return this.request('/api/runs');
	}

	requests() {
		return this.request('/api/requests');
	}

	checkpoints() {
		return this.request('/api/checkpoints');
	}

	state() {
		return this.request('/api/state');
	}

	reset() {
		return this.request('/api/reset', { method: 'POST' });
	}
}
