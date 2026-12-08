import test from 'node:test'
import assert from 'node:assert/strict'

import { createServerClient, createSyncState } from '../js/sync.js'

function fakeFetch(routes) {
	return async (url, options) => {
		const body = JSON.parse(options.body)
		const handler = routes[url]
		const payload = handler(body)
		const status = payload.status || 200
		return {
			ok: status >= 200 && status < 300,
			status,
			json: async () => payload.json,
		}
	}
}

test('server client posts drafts, syncs and writes with version envelopes', async () => {
	const seen = []
	const fetchImpl = fakeFetch({
		'http://test/api/clipboard/draft': (body) => {
			seen.push(['draft', body])
			return { json: { version: 1, synced: false, replay: false } }
		},
		'http://test/api/clipboard/sync': (body) => {
			seen.push(['sync', body])
			return { json: { version: 2, synced: true, replay: false } }
		},
		'http://test/api/clipboard/writes': (body) => {
			seen.push(['write', body])
			return { status: 201, json: { version: 3, synced: false, writeLog: [] } }
		},
	})

	const client = createServerClient('http://test', fetchImpl)
	const draft = await client.saveDraft('s1', 'a')
	const synced = await client.sync('s1', 'a')
	const write = await client.recordWrite('s1', 'text/plain', 'clipboard-api')

	assert.equal(draft.version, 1)
	assert.equal(synced.synced, true)
	assert.equal(write.version, 3)
	assert.deepEqual(seen.map(([kind]) => kind), ['draft', 'sync', 'write'])
})

test('saved draft stays unsynced until a sync response arrives', async () => {
	let version = 0
	const fetchImpl = fakeFetch({
		'http://test/api/clipboard/draft': () => ({ json: { version: ++version, synced: false } }),
		'http://test/api/clipboard/sync': () => ({ json: { version: ++version, synced: true } }),
	})
	const state = createSyncState(createServerClient('http://test', fetchImpl), 's1')

	state.setContent('hello')
	await state.saveDraft()

	assert.equal(state.synced, false)
	assert.equal(state.serverVersion, 1)

	await state.syncContent()
	assert.equal(state.synced, true)
	assert.equal(state.serverVersion, 2)
})

test('local edit during an in-flight sync keeps surface unsynced', async () => {
	let resolveSync
	const fetchImpl = fakeFetch({
		'http://test/api/clipboard/sync': () => ({
			json: new Promise((resolve) => {
				resolveSync = () => resolve({ version: 5, synced: true })
			}),
		}),
	})
	const state = createSyncState(createServerClient('http://test', fetchImpl), 's1')
	state.setContent('v1')

	const inFlight = state.syncContent()
	state.setContent('v2')
	resolveSync()
	await inFlight

	assert.equal(state.synced, false, 'draft complete locally does not mean server synced')
	assert.equal(state.serverVersion, 5, 'server version is still recorded for retries')
})

test('concurrent editor marking dirty resets the synced flag', async () => {
	const fetchImpl = fakeFetch({
		'http://test/api/clipboard/sync': () => ({ json: { version: 9, synced: true } }),
	})
	const state = createSyncState(createServerClient('http://test', fetchImpl), 's1')
	state.setContent('shared')
	await state.syncContent()
	assert.equal(state.synced, true)

	state.markDirty()
	assert.equal(state.synced, false)
})

test('stale server responses are rejected', async () => {
	const fetchImpl = fakeFetch({
		'http://test/api/clipboard/draft': () => ({ json: { version: 3, synced: false } }),
	})
	const state = createSyncState(createServerClient('http://test', fetchImpl), 's1')
	state.setContent('a')
	await state.saveDraft()

	const staleFetch = fakeFetch({
		'http://test/api/clipboard/draft': (body) => ({
			json: { version: body.content === 'b' ? 1 : 0, synced: false },
		}),
	})
	const staleState = createSyncState(createServerClient('http://test', staleFetch), 's2')
	staleState.setContent('b')
	const first = await staleState.saveDraft()
	assert.equal(first.version, 1)
	staleState.setContent('b2')
	await assert.rejects(() => staleState.saveDraft(), /stale/)
})
