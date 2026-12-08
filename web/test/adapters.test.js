import test from 'node:test'
import assert from 'node:assert/strict'

import {
	MemoryKV,
	LocalStorageKV,
	IndexedDBKV,
	StorageAdapter,
	StorageRig,
	StorageError,
	FAULT_QUOTA,
	FAULT_PRIVACY,
	normalizeStorageError,
} from '../js/storage/adapters.js'

class FakeStorage {
	constructor({ quotaThrow = false } = {}) {
		this.map = new Map()
		this.quotaThrow = quotaThrow
	}
	get length() {
		return this.map.size
	}
	getItem(key) {
		return this.map.has(key) ? this.map.get(key) : null
	}
	setItem(key, value) {
		if (this.quotaThrow) {
			const error = new Error('Quota exceeded')
			error.name = 'QuotaExceededError'
			throw error
		}
		this.map.set(key, String(value))
	}
	removeItem(key) {
		this.map.delete(key)
	}
	key(index) {
		return [...this.map.keys()][index] ?? null
	}
}

class FakeIDBRequest {
	constructor(result) {
		this.result = result
		this.error = null
	}
	emitSuccess() {
		this.onsuccess?.()
	}
	emitError(error) {
		this.error = error
		this.onerror?.()
	}
}

class FakeObjectStore {
	constructor(db, name) {
		this.db = db
		this.name = name
	}
	put(value, key) {
		const request = new FakeIDBRequest(undefined)
		queueMicrotask(() => {
			this.db.data.set(key, value)
			request.result = key
			request.emitSuccess()
		})
		return request
	}
	get(key) {
		const request = new FakeIDBRequest(this.db.data.get(key))
		queueMicrotask(() => request.emitSuccess())
		return request
	}
	getAllKeys() {
		const request = new FakeIDBRequest([...this.db.data.keys()])
		queueMicrotask(() => request.emitSuccess())
		return request
	}
	delete(key) {
		const request = new FakeIDBRequest(undefined)
		queueMicrotask(() => {
			this.db.data.delete(key)
			request.emitSuccess()
		})
		return request
	}
}

class FakeIDBTransaction {
	constructor(db, storeName) {
		this.db = db
		this.storeName = storeName
	}
	objectStore(name) {
		assert.equal(name, this.storeName)
		return new FakeObjectStore(this.db, name)
	}
}

class FakeIDBDatabase {
	constructor() {
		this.data = new Map()
		this.objectStoreNames = { contains: () => false }
	}
	transaction(storeName, _mode) {
		return new FakeIDBTransaction(this, storeName)
	}
	close() {}
}

function fakeIDBFactory(db) {
	return {
		open(_name, _version) {
			const request = new FakeIDBRequest(db)
			queueMicrotask(() => request.emitSuccess())
			return request
		},
	}
}

test('MemoryKV round-trips and reports volatile kind', async () => {
	const kv = new MemoryKV()
	await kv.put('a', { x: 1 })
	assert.deepEqual(await kv.get('a'), { x: 1 })
	assert.equal(await kv.get('missing'), undefined)
	assert.deepEqual(await kv.keys(), ['a'])
	await kv.remove('a')
	assert.equal(kv.size(), 0)
})

test('LocalStorageKV serializes JSON and normalizes quota errors', async () => {
	const kv = new LocalStorageKV(new FakeStorage())
	await kv.put('k', { hello: '世界' })
	assert.deepEqual(await kv.get('k'), { hello: '世界' })
	assert.deepEqual(await kv.keys(), ['k'])

	const blocked = new LocalStorageKV(new FakeStorage({ quotaThrow: true }))
	await assert.rejects(() => blocked.put('k', 'v'), (error) => {
		assert.ok(error instanceof StorageError)
		assert.equal(error.code, 'QUOTA_EXCEEDED')
		return true
	})
})

test('IndexedDBKV works through a minimal fake factory', async () => {
	const db = new FakeIDBDatabase()
	const kv = await IndexedDBKV.open({ factory: fakeIDBFactory(db) })
	assert.equal(kv.kind, 'indexeddb')
	await kv.put('doc', { title: 't' })
	assert.deepEqual(await kv.get('doc'), { title: 't' })
	assert.deepEqual(await kv.keys(), ['doc'])
	await kv.remove('doc')
	assert.equal(await kv.get('doc'), undefined)
})

test('StorageAdapter quota and privacy gates reject before touching backend', async () => {
	const memory = new MemoryKV()
	const adapter = new StorageAdapter({ name: 'memory', label: '内存', durable: false, kv: memory })

	adapter.setFault({ mode: FAULT_QUOTA })
	await assert.rejects(() => adapter.put('k', { v: 1 }), /QUOTA|配额/)
	assert.equal(memory.size(), 0, 'rejected write must not reach backend')

	adapter.setFault({ mode: FAULT_PRIVACY })
	await assert.rejects(() => adapter.put('k', { v: 1 }), (error) => error.code === 'STORAGE_DISABLED')
	assert.equal(memory.size(), 0)

	adapter.setFault({ mode: 'healthy', quotaBytes: 4 })
	await assert.rejects(() => adapter.put('k', { long: 'value' }), (error) => error.code === 'QUOTA_EXCEEDED')

	adapter.setFault({ mode: 'healthy', quotaBytes: 0 })
	const receipt = await adapter.put('k', { ok: true })
	assert.equal(receipt.durable, false)
	assert.equal(receipt.ok, true)
})

test('durable adapter receipt marks durability and rig propagates scenario', async () => {
	const rig = new StorageRig({
		indexeddb: new StorageAdapter({ name: 'indexeddb', label: 'IDB', durable: true, kv: new MemoryKV() }),
		memory: new StorageAdapter({ name: 'memory', label: 'Mem', durable: false, kv: new MemoryKV() }),
	})
	const receipt = await rig.get('indexeddb').put('k', 'v')
	assert.equal(receipt.durable, true)

	rig.setScenario(FAULT_PRIVACY)
	assert.equal(rig.scenario, FAULT_PRIVACY)
	await assert.rejects(() => rig.get('indexeddb').put('k2', 'v'), /隐私模式/)
	const memoryReceipt = await rig.get('memory').put('k2', 'v')
	assert.equal(memoryReceipt.durable, false, 'memory fallback stays available in privacy mode')

	rig.setScenario(FAULT_QUOTA)
	await assert.rejects(() => rig.get('indexeddb').put('k3', 'v'), /配额/)
	const quotaMemory = await rig.get('memory').put('k3', 'v')
	assert.equal(quotaMemory.ok, true)
})

test('normalizeStorageError maps security and quota names', () => {
	const quota = normalizeStorageError({ name: 'QuotaExceededError', message: 'Quota' })
	assert.equal(quota.code, 'QUOTA_EXCEEDED')
	const security = normalizeStorageError({ name: 'SecurityError', message: 'blocked' })
	assert.equal(security.code, 'STORAGE_DISABLED')
	const other = normalizeStorageError({ name: 'Unknown', message: 'boom' })
	assert.equal(other.code, 'STORAGE_UNAVAILABLE')
})
