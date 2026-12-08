import test from 'node:test'
import assert from 'node:assert/strict'

import { DraftStore, STATE_DURABLE, STATE_VOLATILE, STATE_FAILED, STATE_UNCONFIRMED } from '../js/draft-store.js'
import { MemoryKV, StorageAdapter, StorageRig } from '../js/storage/adapters.js'

const FIXED_NOW = '2026-12-08T08:00:00.000Z'

function makeRig(scenario = 'healthy') {
	const adapter = (name, durable) => new StorageAdapter({
		name, label: name, durable, kv: new MemoryKV(), now: () => FIXED_NOW,
	})
	const rig = new StorageRig({
		indexeddb: adapter('indexeddb', true),
		localstorage: adapter('localstorage', true),
		memory: adapter('memory', false),
	})
	if (scenario !== 'healthy') rig.setScenario(scenario)
	return rig
}

function makeStore(rig = makeRig()) {
	return new DraftStore({ rig, now: () => FIXED_NOW })
}

function fillDraft(store, suffix = '') {
	store.editUnit('title', `标题${suffix}`)
	store.editUnit('body', `正文${suffix}\n第二行`)
	store.editUnit('note', `备注${suffix}`)
}

test('edits start unconfirmed and memory save is volatile, not durable', async () => {
	const store = makeStore()
	fillDraft(store)
	for (const key of store.unitKeys()) {
		assert.equal(store.record(key).state, STATE_UNCONFIRMED)
	}

	const result = await store.saveAll('memory')
	assert.equal(result.saved.length, 3)
	assert.equal(result.failed.length, 0)
	for (const key of store.unitKeys()) {
		assert.equal(store.record(key).state, STATE_VOLATILE)
		assert.equal(store.record(key).engine, 'memory')
	}

	const plan = await store.planRefresh()
	assert.equal(plan.safe.length, 0)
	assert.equal(plan.lost.length, 3)
	assert.match(plan.lost[0].reason, /内存/)
	assert.equal(plan.willLoseCount, 3)
	assert.match(plan.warning, /3 项内容无法保留/)
})

test('durable save makes all units refresh-safe and simulation recovers them', async () => {
	const rig = makeRig()
	const store = makeStore(rig)
	fillDraft(store, 'A')
	const result = await store.saveAll('indexeddb')
	assert.equal(result.failed.length, 0)

	const plan = await store.planRefresh()
	assert.equal(plan.safe.length, 3, JSON.stringify(plan))
	assert.deepEqual(plan.safe.map((item) => item.engine), ['indexeddb', 'indexeddb', 'indexeddb'])

	const dry = await store.simulateRefresh('indexeddb')
	assert.equal(dry.recovered.length, 3)
	assert.equal(dry.hydrated.title, '标题A')
	assert.equal(dry.hydrated.body, '正文A\n第二行')
	assert.deepEqual(dry.missing, [])
})

test('quota failure records failed state and never claims persistence', async () => {
	const rig = makeRig('quota')
	const store = makeStore(rig)
	fillDraft(store)
	const result = await store.saveAll('indexeddb')

	assert.equal(result.saved.length, 0)
	assert.equal(result.failed.length, 3)
	assert.ok(result.failed.every((item) => item.code === 'QUOTA_EXCEEDED'))
	for (const key of store.unitKeys()) {
		const record = store.record(key)
		assert.equal(record.state, STATE_FAILED)
		assert.equal(record.errorCode, 'QUOTA_EXCEEDED')
		assert.equal(record.engine, null, 'failed write must not record an engine confirmation')
	}
	const plan = await store.planRefresh()
	assert.equal(plan.lost.length, 3)
	assert.match(plan.lost[0].reason, /写入失败/)

	const exported = JSON.parse(store.exportJSON())
	assert.equal(exported.format, 'storage-bench-draft-export')
	assert.equal(exported.draft.body, '正文\n第二行')
	assert.ok(exported.persistence.every((unit) => unit.state === 'failed'))
})

test('privacy blocks durable engines but memory fallback keeps the draft alive', async () => {
	const rig = makeRig('privacy')
	const store = makeStore(rig)
	fillDraft(store)

	const blocked = await store.saveAll('localstorage')
	assert.equal(blocked.failed[0].code, 'STORAGE_DISABLED')

	store.setActiveEngine('memory')
	const fallback = await store.saveAll('memory')
	assert.equal(fallback.failed.length, 0)
	assert.ok(fallback.saved.every((item) => item.state === STATE_VOLATILE))

	const plan = await store.planRefresh()
	assert.equal(plan.safe.length, 0)
	assert.equal(plan.lost.length, 3)
	assert.ok(plan.lost.every((item) => /内存/.test(item.reason)))
})

test('editing after durable save makes refresh restore stale old content', async () => {
	const store = makeStore()
	fillDraft(store, 'old')
	await store.saveAll('indexeddb')

	store.editUnit('title', '标题-未保存的新修改')
	const plan = await store.planRefresh()
	assert.equal(plan.safe.length, 2)
	assert.equal(plan.stale.length, 1)
	assert.equal(plan.stale[0].key, 'title')
	assert.match(plan.stale[0].engine, /indexeddb/)
})

test('export remains available and import restores working copy as unconfirmed', async () => {
	const store = makeStore(makeRig('privacy'))
	fillDraft(store, '导出前')
	await store.saveAll('indexeddb') // all failed

	const json = store.exportJSON()
	const reloaded = makeStore()
	const exported = reloaded.importDraft(json)
	assert.equal(reloaded.working.title, '标题导出前')
	assert.equal(reloaded.working.body, '正文导出前\n第二行')
	assert.equal(exported.draft.note, '备注导出前')
	for (const key of reloaded.unitKeys()) {
		assert.equal(reloaded.record(key).state, STATE_UNCONFIRMED, 'imported draft is not auto-persisted')
	}

	assert.throws(() => reloaded.importDraft('{"format":"nope"}'), /无法识别/)
})

test('migration copies only durable confirmed units and is idempotent', async () => {
	const rig = makeRig()
	const store = makeStore(rig)
	fillDraft(store, '迁移')
	await store.saveAll('indexeddb')

	// One unit is edited after confirmation -> it is no longer confirmed.
	store.editUnit('note', '备注-迁移后又改了')

	const migration = await store.migrateConfirmed('localstorage')
	assert.equal(migration.migrated.length, 2, 'only the two confirmed units migrate')
	assert.equal(migration.skipped.length, 1)
	assert.equal(migration.skipped[0].key, 'note')
	assert.match(migration.skipped[0].reason, /not-confirmed:unconfirmed/)

	const targetKv = rig.get('localstorage').kv
	const titlePayload = await targetKv.get(store.storageKey('title'))
	assert.equal(titlePayload.value, '标题迁移')
	assert.equal(titlePayload.migratedFrom, 'indexeddb')
	const notePayload = await targetKv.get(store.storageKey('note'))
	assert.equal(notePayload, undefined, 'unconfirmed edit must not be migrated')

	const targetWritesBefore = rig.get('localstorage').writeCount
	const second = await store.migrateConfirmed('localstorage')
	assert.equal(second.migrated.length, 0)
	assert.equal(second.already.length, 2)
	assert.equal(rig.get('localstorage').writeCount, targetWritesBefore, 'retry migration must not rewrite')
})

test('volatile memory content is never migrated as confirmed after recovery', async () => {
	const rig = makeRig('privacy')
	const store = makeStore(rig)
	fillDraft(store, '断网期')
	await store.saveAll('memory')
	assert.ok(store.unitKeys().every((key) => store.record(key).state === STATE_VOLATILE))

	rig.setScenario('healthy') // storage recovered
	const migration = await store.migrateConfirmed('indexeddb')
	assert.equal(migration.migrated.length, 0)
	assert.equal(migration.skipped.length, 3)
	assert.ok(migration.skipped.every((item) => /volatile/.test(item.reason)))
	assert.equal(rig.get('indexeddb').writeCount, 0)

	// Explicit save to the recovered engine is the only way to confirm.
	store.setActiveEngine('indexeddb')
	const saved = await store.saveAll('indexeddb')
	assert.equal(saved.failed.length, 0)
	assert.ok(store.unitKeys().every((key) => store.record(key).state === STATE_DURABLE))
})

test('engine switch keeps working draft and rejects unknown engines', () => {
	const store = makeStore()
	fillDraft(store, '切换不丢稿')
	const switched = store.setActiveEngine('memory')
	assert.equal(switched, 'memory')
	assert.equal(store.working.title, '标题切换不丢稿')
	assert.throws(() => store.setActiveEngine('nonexistent'), /存储引擎不可用/)
})

test('subscribe receives snapshots on edits and saves', async () => {
	const store = makeStore()
	const events = []
	store.subscribe((snapshot) => events.push(snapshot.summary ?? snapshot.draft.title))
	store.editUnit('title', '事件标题')
	await store.saveAll('memory')
	assert.ok(events.includes('事件标题'))
	assert.ok(events.length >= 2)
})
