// Thin client for the Go response service. Every response shares one fixed
// field set; empty results and service errors are handled on separate paths.

async function request(path, options = {}) {
	const response = await fetch(path, {
		headers: { 'Content-Type': 'application/json' },
		...options,
	});
	const env = await response.json();
	if (env.status === 'error') {
		const error = new Error(env.error || 'service error');
		error.code = env.errorCode;
		error.traceId = env.traceId;
		error.httpStatus = response.status;
		throw error;
	}
	return {
		status: env.status, // "ok" or "empty"
		data: env.data,
		count: env.count,
		traceId: env.traceId,
	};
}

export const api = {
	getDocument: (params = {}) => {
		const search = new URLSearchParams(
			Object.entries(params).filter(([, value]) => value !== '' && value != null),
		);
		const suffix = search.toString() ? `?${search}` : '';
		return request(`/api/blocks${suffix}`);
	},
	move: (blockId, targetId, position) =>
		request('/api/blocks/move', {
			method: 'POST',
			body: JSON.stringify({ blockId, targetId, position }),
		}),
	convert: (ids, toType) =>
		request('/api/blocks/convert', {
			method: 'POST',
			body: JSON.stringify({ ids, toType }),
		}),
	deleteBlock: (id) =>
		request('/api/blocks/delete', { method: 'POST', body: JSON.stringify({ id }) }),
	getPending: () => request('/api/pending'),
	restore: (id) =>
		request('/api/pending/restore', { method: 'POST', body: JSON.stringify({ id }) }),
	purge: (id) =>
		request('/api/pending/purge', { method: 'POST', body: JSON.stringify({ id }) }),
};
