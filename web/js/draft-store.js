// DraftStore is the honest state machine behind the draft bench.
//
// Every draft unit (title / body / note) carries one persistence record:
//   unconfirmed : edited in the working copy only, never written
//   durable     : acknowledged by IndexedDB or localStorage (survives refresh)
//   volatile    : acknowledged by the in-memory fallback only (lost on refresh)
//   failed      : a write was rejected (quota / privacy / unavailable)
//
// A failed write can never be displayed as persisted success. Export always
// serializes the working draft plus these records, and migration only copies
// units whose record is `durable`.

import { StorageError } from './storage/adapters.js'

export const UNIT_DEFS = [
	{ key: 'title', label: '草稿标题' },
	{ key: 'body', label: '正文内容' },
	{ key: 'note', label: '实验备注' },
]

export const STATE_UNCONFIRMED = 'unconfirmed'
export const STATE_DURABLE = 'durable'
export const STATE_VOLATILE = 'volatile'
export const STATE_FAILED = 'failed'

export function isAtRisk(record) {
	return record.state !== STATE_DURABLE
}

export function createEmptyDraft(now = () => new Date().toISOString()) {
	return { id: 'draft-main', title: '', body: '', note: '', updatedAt: null, createdAt: now() }
}

export class DraftStore {
	constructor({ rig, draftId = 'draft-main', now = () => new Date().toISOString() } = {}) {
		if (!rig) throw new Error('DraftStore requires a StorageRig')
		this.rig = rig
		this.draftId = draftId
		this.now = now
		this.working = createEmptyDraft(now)
		this.activeEngine = rig.names().includes('indexeddb')
			? 'indexeddb'
			: (rig.names()[0] ?? 'memory')
		this.records = new Map()
		this.migrations = []
		this.migratedKeys = new Set()
		this.listeners = new Set()
		for (const def of UNIT_DEFS) {
			this.records.set(def.key, {
				key: def.key,
				label: def.label,
				state: STATE_UNCONFIRMED,
				engine: null,
				revision: 0,
				confirmedValue: null,
				confirmedAt: null,
				errorCode: null,
				errorMessage: null,
				attempts: 0,
			})
		}
	}

	subscribe(listener) {
		this.listeners.add(listener)
		return () => this.listeners.delete(listener)
	}

	emit(extra = {}) {
		const snapshot = this.snapshot()
		for (const listener of this.listeners) listener(snapshot, extra)
	}

	storageKey(unitKey) {
		return `storage-bench:draft:${this.draftId}:${unitKey}`
	}

	record(unitKey) {
		return this.records.get(unitKey)
	}

	unitKeys() {
		return UNIT_DEFS.map((def) => def.key)
	}

	editUnit(unitKey, value) {
		if (!this.records.has(unitKey)) throw new Error(`unknown draft unit: ${unitKey}`)
		if (this.working[unitKey] === value) return
		this.working[unitKey] = value
		this.working.updatedAt = this.now()
		const record = this.records.get(unitKey)
		// Any edit invalidates a previous confirmation: the new value exists
		// only in the working memory until a save acknowledges it.
		record.state = STATE_UNCONFIRMED
		record.errorCode = null
		record.errorMessage = null
		this.emit({ reason: 'edit', unitKey })
	}

	setActiveEngine(engineName) {
		this.rig.get(engineName) // validates availability
		this.activeEngine = engineName
		this.emit({ reason: 'engine-switch', engine: engineName })
		return this.activeEngine
	}

	// saveAll writes every draft unit through the selected engine, one key per
	// unit, so per-unit success and failure are retained independently.
	async saveAll(engineName = this.activeEngine) {
		const adapter = this.rig.get(engineName)
		const result = { engine: engineName, durable: adapter.durable, saved: [], failed: [] }
		for (const key of this.unitKeys()) {
			const record = this.records.get(key)
			record.attempts += 1
			const revision = record.revision + 1
			const payload = {
				draftId: this.draftId,
				unitKey: key,
				value: this.working[key],
				revision,
				savedAt: this.now(),
			}
			try {
				const receipt = await adapter.put(this.storageKey(key), payload)
				record.revision = revision
				record.confirmedValue = this.working[key]
				record.confirmedAt = receipt.at
				record.engine = engineName
				record.errorCode = null
				record.errorMessage = null
				record.state = receipt.durable ? STATE_DURABLE : STATE_VOLATILE
				result.saved.push({ key, state: record.state, engine: engineName })
			} catch (error) {
				record.state = STATE_FAILED
				record.errorCode = error?.code || 'STORAGE_ERROR'
				record.errorMessage = error?.message || String(error)
				result.failed.push({ key, code: record.errorCode, message: record.errorMessage })
			}
		}
		this.emit({ reason: 'save', result })
		return result
	}

	// buildExport produces the always-available export artifact. It includes
	// the working draft and the honest per-unit persistence ledger.
	buildExport() {
		return {
			format: 'storage-bench-draft-export',
			schemaVersion: 1,
			exportedAt: this.now(),
			draftId: this.draftId,
			draft: { ...this.working },
			persistence: this.unitKeys().map((key) => ({ ...this.records.get(key) })),
			note: '导出内容来自当前工作副本；persistence 中 state=failed/volatile/unconfirmed 的单元未被任何持久存储确认。',
		}
	}

	exportJSON() {
		return JSON.stringify(this.buildExport(), null, 2)
	}

	importDraft(jsonText) {
		const data = typeof jsonText === 'string' ? JSON.parse(jsonText) : jsonText
		if (!data || data.format !== 'storage-bench-draft-export' || !data.draft) {
			throw new StorageError('BAD_EXPORT', '无法识别的草稿导出文件')
		}
		const draft = data.draft
		this.working = {
			id: draft.id || this.draftId,
			title: draft.title ?? '',
			body: draft.body ?? '',
			note: draft.note ?? '',
			createdAt: draft.createdAt ?? this.now(),
			updatedAt: this.now(),
		}
		// Imported content is never auto-claimed as persisted: it starts as
		// unconfirmed until an explicit save receives an acknowledgement.
		for (const key of this.unitKeys()) {
			const record = this.records.get(key)
			record.state = STATE_UNCONFIRMED
			record.engine = null
			record.errorCode = null
			record.errorMessage = null
		}
		this.emit({ reason: 'import' })
		return this.buildExport()
	}

	// planRefresh inspects the durable backends and reports exactly which
	// units would survive a reload and which exist only in memory / are stale.
	async planRefresh() {
		const durableNames = this.rig.names().filter((name) => this.rig.get(name).durable)
		const safe = []
		const stale = []
		const lost = []
		for (const key of this.unitKeys()) {
			const record = this.records.get(key)
			const copies = []
			for (const name of durableNames) {
				try {
					const payload = await this.rig.get(name).get(this.storageKey(key))
					if (payload && typeof payload === 'object') {
						copies.push({
							engine: name,
							revision: payload.revision ?? null,
							savedAt: payload.savedAt ?? null,
							value: payload.value,
						})
					}
				} catch {
					// Backend unreadable (e.g. privacy re-entry): treat as no copy.
				}
			}
			const matching = copies.find((copy) => copy.value === this.working[key])
			if (matching) {
				safe.push({ key, label: record.label, engine: matching.engine, savedAt: matching.savedAt })
			} else if (copies.length > 0) {
				const newest = copies.sort((a, b) => String(b.savedAt).localeCompare(String(a.savedAt)))[0]
				stale.push({ key, label: record.label, engine: newest.engine, savedAt: newest.savedAt })
			} else {
				const reason = record.state === STATE_FAILED
					? `写入失败（${record.errorCode || 'UNKNOWN'}），无持久副本`
					: record.state === STATE_VOLATILE
						? '仅写入内存回退，刷新后丢失'
						: '仅存在于当前页面内存，从未确认持久化'
				lost.push({ key, label: record.label, state: record.state, reason })
			}
		}
		const atRisk = [...stale, ...lost]
		return {
			safe, stale, lost, atRisk,
			willLoseCount: atRisk.length,
			warning: atRisk.length > 0
				? `刷新后将有 ${atRisk.length} 项内容无法保留（详见清单），请先导出草稿。`
				: '全部草稿单元均有与当前内容一致的持久副本，刷新可恢复。',
		}
	}

	// simulateRefresh performs a dry-run hydration from one engine without
	// mutating the live working draft.
	async simulateRefresh(engineName = this.activeEngine) {
		const adapter = this.rig.get(engineName)
		const hydrated = { title: '', body: '', note: '' }
		const recovered = []
		const missing = []
		for (const key of this.unitKeys()) {
			const payload = await adapter.get(this.storageKey(key))
			if (payload && typeof payload === 'object' && payload.value != null) {
				hydrated[key] = payload.value
				recovered.push({ key, engine: engineName, revision: payload.revision })
			} else {
				missing.push(key)
			}
		}
		const plan = await this.planRefresh()
		return { engine: engineName, durable: adapter.durable, hydrated, recovered, missing, plan }
	}

	// hydrateFrom replaces the working draft with confirmed backend content.
	// Only stored payloads are loaded; nothing is synthesized.
	async hydrateFrom(engineName) {
		const dry = await this.simulateRefresh(engineName)
		this.working.title = dry.hydrated.title ?? ''
		this.working.body = dry.hydrated.body ?? ''
		this.working.note = dry.hydrated.note ?? ''
		this.working.updatedAt = this.now()
		for (const key of dry.recovered.map((item) => item.key)) {
			const record = this.records.get(key)
			record.state = STATE_DURABLE
			record.engine = engineName
			record.confirmedValue = this.working[key]
			record.errorCode = null
		}
		this.emit({ reason: 'hydrate', engine: engineName })
		return dry
	}

	// migrateConfirmed copies only `durable` units into the target engine.
	// unconfirmed / volatile / failed units are skipped and reported. The
	// operation is idempotent per (draft, unit, target) and never rewrites a
	// target that already holds the identical confirmed value.
	async migrateConfirmed(toEngine, { fromEngine = null } = {}) {
		const target = this.rig.get(toEngine)
		const migrated = []
		const skipped = []
		const already = []
		for (const key of this.unitKeys()) {
			const record = this.records.get(key)
			if (record.state !== STATE_DURABLE) {
				skipped.push({ key, label: record.label, reason: `not-confirmed:${record.state}` })
				continue
			}
			if (fromEngine && record.engine !== fromEngine) {
				skipped.push({ key, label: record.label, reason: `source-engine:${record.engine}` })
				continue
			}
			const idem = `migrate:${this.draftId}:${key}:${toEngine}`
			if (this.migratedKeys.has(idem)) {
				already.push({ key, label: record.label })
				continue
			}
			const payload = {
				draftId: this.draftId,
				unitKey: key,
				value: record.confirmedValue,
				revision: record.revision,
				migratedFrom: record.engine,
				migratedAt: this.now(),
			}
			const existing = await target.get(this.storageKey(key))
			if (existing && existing.value === record.confirmedValue) {
				this.migratedKeys.add(idem)
				already.push({ key, label: record.label })
				continue
			}
			await target.put(this.storageKey(key), payload)
			this.migratedKeys.add(idem)
			const entry = { key, label: record.label, from: record.engine, to: toEngine, at: this.now() }
			this.migrations.push(entry)
			migrated.push(entry)
		}
		this.emit({ reason: 'migration', to: toEngine })
		return { to: toEngine, migrated, skipped, already }
	}

	snapshot() {
		return {
			draft: { ...this.working },
			activeEngine: this.activeEngine,
			scenario: this.rig.scenario,
			records: this.unitKeys().map((key) => ({ ...this.records.get(key) })),
			migrations: [...this.migrations],
		}
	}
}
