// Bridges the fallback UI to the Go sample API. Local drafts and server sync
// are tracked separately: saving a draft never flips the synced flag, and the
// flag only turns true after the server accepts a sync response.

export function createServerClient(baseUrl, fetchImpl = globalThis.fetch) {
	async function post(path, payload) {
		const response = await fetchImpl(`${baseUrl}${path}`, {
			method: 'POST',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(payload),
		})
		const data = await response.json()
		if (!response.ok) {
			const error = new Error(data.error || `request failed: ${response.status}`)
			error.response = data
			throw error
		}
		return data
	}

	return {
		saveDraft(id, content) {
			return post('/api/clipboard/draft', { id, content })
		},
		sync(id, content) {
			return post('/api/clipboard/sync', { id, content })
		},
		recordWrite(id, format, source) {
			return post('/api/clipboard/writes', { id, format, source })
		},
	}
}

// Creates a per-surface state machine. Two editors editing the same surface
// share the synced version; any local content change marks the surface dirty
// until a fresh server sync acknowledges that exact content.
export function createSyncState(server, id) {
	let content = ''
	let synced = false
	let serverVersion = 0
	let syncing = null

	function assertNotStale(response) {
		if (typeof response.version === 'number' && response.version < serverVersion) {
			const error = new Error('stale sync response')
			error.response = response
			throw error
		}
	}

	return {
		get id() {
			return id
		},
		get content() {
			return content
		},
		get synced() {
			return synced
		},
		get serverVersion() {
			return serverVersion
		},
		get isSyncing() {
			return syncing !== null
		},

		// Local edit: draft complete, but the server has not seen it yet.
		setContent(next) {
			if (next === content) {
				return
			}
			content = next
			synced = false
		},

		async saveDraft() {
			const response = await server.saveDraft(id, content)
			assertNotStale(response)
			serverVersion = response.version
			// Explicitly stay unsynced: a draft is not a sync.
			synced = false
			return response
		},

		async syncContent(nextContent) {
			if (nextContent !== undefined) {
				this.setContent(nextContent)
			}
			const payload = content
			const request = server.sync(id, payload).then((response) => {
				assertNotStale(response)
				// Only mark synced if the content did not change mid-flight.
				if (content === payload) {
					synced = Boolean(response.synced)
				}
				serverVersion = response.version
				return response
			})
			syncing = request
			try {
				return await request
			} finally {
				if (syncing === request) {
					syncing = null
				}
			}
		},

		// Called when another editor changes the same surface locally.
		markDirty() {
			synced = false
		},
	}
}
