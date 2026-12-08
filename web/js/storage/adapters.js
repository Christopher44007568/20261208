// Storage adapters for the capability bench.
//
// Three engines share one small key/value contract:
//   - IndexedDBKV  : real IndexedDB (durable)
//   - LocalStorageKV: real localStorage (durable)
//   - MemoryKV      : in-process Map (volatile fallback)
//
// StorageAdapter wraps a KV backend with an injectable fault profile so the
// bench can reproduce quota exhaustion and privacy-mode disabling without
// waiting for a real browser failure. Every failure is a typed StorageError;
// callers must never turn a rejection into a persisted-success state.

export const FAULT_HEALTHY = 'healthy'
export const FAULT_QUOTA = 'quota'
export const FAULT_PRIVACY = 'privacy'

export class StorageError extends Error {
	constructor(code, message, options = {}) {
		super(message)
		this.name = 'StorageError'
		this.code = code
		this.retryable = options.retryable ?? false
		if (options.cause) this.cause = options.cause
	}
}

export function normalizeStorageError(error) {
	const name = error?.name || ''
	const message = String(error?.message || '')
	if (name === 'QuotaExceededError' || name === 'NS_ERROR_DOM_QUOTA_REACHED' ||
		/quota|配额|存储空间/i.test(message)) {
		return new StorageError('QUOTA_EXCEEDED', '存储空间不足，写入被拒绝（QuotaExceededError）', { cause: error })
	}
	if (name === 'SecurityError' || name === 'AccessDeniedError' ||
		/privacy|private|incognito|access is denied|security|禁用/i.test(message)) {
		return new StorageError('STORAGE_DISABLED', '隐私模式或安全策略禁用了存储访问', { cause: error })
	}
	return new StorageError('STORAGE_UNAVAILABLE', message || '存储不可用', { cause: error })
}

export class MemoryKV {
	constructor() {
		this.kind = 'memory'
		this.map = new Map()
	}
	async get(key) {
		return this.map.has(key) ? this.map.get(key) : undefined
	}
	async put(key, value) {
		this.map.set(key, value)
	}
	async keys() {
		return [...this.map.keys()]
	}
	async remove(key) {
		this.map.delete(key)
	}
	size() {
		return this.map.size
	}
}

export class LocalStorageKV {
	constructor(storage) {
		if (!storage) throw new StorageError('STORAGE_UNAVAILABLE', 'localStorage 后端不存在')
		this.storage = storage
		this.kind = 'localstorage'
	}
	async get(key) {
		try {
			const raw = this.storage.getItem(key)
			return raw == null ? undefined : JSON.parse(raw)
		} catch (error) {
			throw normalizeStorageError(error)
		}
	}
	async put(key, value) {
		try {
			this.storage.setItem(key, JSON.stringify(value))
		} catch (error) {
			throw normalizeStorageError(error)
		}
	}
	async keys() {
		const out = []
		try {
			for (let i = 0; i < this.storage.length; i += 1) {
				const key = this.storage.key(i)
				if (key) out.push(key)
			}
		} catch (error) {
			throw normalizeStorageError(error)
		}
		return out
	}
	async remove(key) {
		try {
			this.storage.removeItem(key)
		} catch (error) {
			throw normalizeStorageError(error)
		}
	}
}

function idbRequestAsPromise(request) {
	return new Promise((resolve, reject) => {
		request.onsuccess = () => resolve(request.result)
		request.onerror = () => reject(normalizeStorageError(request.error))
	})
}

export class IndexedDBKV {
	constructor(db, store = 'kv') {
		this.db = db
		this.storeName = store
		this.kind = 'indexeddb'
	}

	static async open({ name = 'storage-bench', store = 'kv', factory } = {}) {
		const idbFactory = factory ?? (typeof globalThis !== 'undefined' ? globalThis.indexedDB : undefined)
		if (!idbFactory) {
			throw new StorageError('STORAGE_UNAVAILABLE', '当前环境不支持 IndexedDB')
		}
		const db = await new Promise((resolve, reject) => {
			const request = idbFactory.open(name, 1)
			request.onupgradeneeded = () => {
				const database = request.result
				if (!database.objectStoreNames.contains(store)) {
					database.createObjectStore(store)
				}
			}
			request.onsuccess = () => resolve(request.result)
			request.onerror = () => reject(normalizeStorageError(request.error))
		})
		return new IndexedDBKV(db, store)
	}

	objectStore(mode) {
		return this.db.transaction(this.storeName, mode).objectStore(this.storeName)
	}
	async put(key, value) {
		await idbRequestAsPromise(this.objectStore('readwrite').put(value, key))
	}
	async get(key) {
		const value = await idbRequestAsPromise(this.objectStore('readonly').get(key))
		return value === undefined ? undefined : value
	}
	async keys() {
		const keys = await idbRequestAsPromise(this.objectStore('readonly').getAllKeys())
		return keys.map((key) => String(key))
	}
	async remove(key) {
		await idbRequestAsPromise(this.objectStore('readwrite').delete(key))
	}
	close() {
		this.db?.close?.()
	}
}

export class StorageAdapter {
	constructor({ name, label, durable, kv, fault = {}, now = () => new Date().toISOString() }) {
		this.name = name
		this.label = label
		this.durable = durable
		this.kv = kv
		this.fault = { mode: FAULT_HEALTHY, quotaBytes: 0, ...fault }
		this.now = now
		this.writeCount = 0
	}

	setFault(patch = {}) {
		this.fault = { ...this.fault, ...patch }
		return this.fault
	}

	gate(payloadBytes) {
		const fault = this.fault
		if (fault.mode === FAULT_PRIVACY) {
			throw new StorageError(
				'STORAGE_DISABLED',
				`模拟隐私模式：${this.label} 被禁用，写入没有执行`,
			)
		}
		if (fault.mode === FAULT_QUOTA) {
			throw new StorageError(
				'QUOTA_EXCEEDED',
				`模拟容量不足：${this.label} 配额已用尽，写入被拒绝`,
			)
		}
		if (fault.quotaBytes > 0 && payloadBytes > fault.quotaBytes) {
			throw new StorageError(
				'QUOTA_EXCEEDED',
				`模拟容量不足：本次写入 ${payloadBytes} 字节超过配额 ${fault.quotaBytes} 字节`,
			)
		}
	}

	async put(key, payload) {
		this.writeCount += 1
		const bytes = JSON.stringify(payload).length
		this.gate(bytes)
		await this.kv.put(key, payload)
		return { ok: true, adapter: this.name, durable: this.durable, bytes, at: this.now() }
	}

	async get(key) {
		return this.kv.get(key)
	}

	async keys() {
		return this.kv.keys()
	}

	async remove(key) {
		return this.kv.remove(key)
	}
}

// StorageRig bundles the three engines and propagates one fault scenario.
export class StorageRig {
	constructor(adapters = {}) {
		this.adapters = adapters
		this.scenario = FAULT_HEALTHY
	}

	get(name) {
		const adapter = this.adapters[name]
		if (!adapter) throw new StorageError('STORAGE_UNAVAILABLE', `存储引擎不可用：${name}`)
		return adapter
	}

	names() {
		return Object.keys(this.adapters)
	}

	setScenario(mode, extra = {}) {
		this.scenario = mode
		for (const adapter of Object.values(this.adapters)) {
			// Fault injection models the browser storage environment: quota
			// and privacy failures hit durable engines only. The in-memory
			// fallback must keep accepting the working draft.
			adapter.setFault(adapter.durable ? { mode, ...extra } : { mode: FAULT_HEALTHY })
		}
		return this.scenario
	}
}

export function detectCapabilities(global = globalThis) {
	const caps = {
		indexedDB: Boolean(global.indexedDB),
		localStorage: false,
		localStorageError: null,
	}
	try {
		const storage = global.localStorage
		const probeKey = '__storage_bench_probe__'
		storage.setItem(probeKey, '1')
		storage.removeItem(probeKey)
		caps.localStorage = true
	} catch (error) {
		caps.localStorageError = error?.name || 'Error'
	}
	return caps
}

// createBrowserRig builds real browser adapters. IndexedDB is opened
// asynchronously; when it is unavailable the returned promise resolves with
// only memory + localStorage so the UI can still offer fallback engines.
export async function createBrowserRig({ fault = {}, global = globalThis } = {}) {
	const adapters = {}
	adapters.memory = new StorageAdapter({
		name: 'memory', label: '内存回退', durable: false,
		kv: new MemoryKV(), fault,
	})
	if (global.localStorage) {
		try {
			const kv = new LocalStorageKV(global.localStorage)
			adapters.localstorage = new StorageAdapter({
				name: 'localstorage', label: 'localStorage', durable: true, kv, fault,
			})
		} catch {
			// localStorage exists but access is blocked (privacy mode): the
			// adapter is omitted; capability detection reports the reason.
		}
	}
	try {
		const kv = await IndexedDBKV.open({ factory: global.indexedDB })
		adapters.indexeddb = new StorageAdapter({
			name: 'indexeddb', label: 'IndexedDB', durable: true, kv, fault,
		})
	} catch {
		// IndexedDB missing or blocked: fall through without the engine.
	}
	return new StorageRig(adapters)
}
