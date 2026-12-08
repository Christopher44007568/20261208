import test from 'node:test';
import assert from 'node:assert/strict';

import {
	createSeedState,
	editBlock,
	confirmReview,
	splitBlockAt,
	mergeAdjacent,
	findings,
	pendingCids,
	filterBlocks,
	buildSyncRequest,
	mapSplitOffset,
	hash32,
} from './engine.js';

function seed4() {
	const state = createSeedState([
		{ cid: 'C-0001', zh: '甲段落内容。', en: 'Alpha paragraph.' },
		{ cid: 'C-0002', zh: '乙段落，包含足够长的中文文本用于拆分测试，这里继续补充一些文字。', en: 'Bravo paragraph with enough English text for a split mapping test, adding more words here.' },
		{ cid: 'C-0003', zh: '丙段落内容。', en: 'Charlie paragraph.' },
		{ cid: 'C-0004', zh: '丁段落内容。', en: 'Delta paragraph.' },
	], 1_700_000_000_000);
	return state;
}

test('editing zh flags only the en lane of that same CID', () => {
	const state = seed4();
	const result = editBlock(state, 'C-0002', 'zh', '乙段落，已经被用户修改过的新内容。');
	assert.equal(result.ok, true);
	assert.equal(result.lane, 'en');
	const list = findings(state);
	assert.equal(list.length, 1);
	assert.deepEqual(
		list.map((f) => ({ cid: f.cid, lane: f.lane, reason: f.reason })),
		[{ cid: 'C-0002', lane: 'en', reason: 'edit' }],
	);
	assert.deepEqual(pendingCids(state), ['C-0002']);
});

test('editing en symmetrically flags only the zh lane', () => {
	const state = seed4();
	editBlock(state, 'C-0003', 'en', 'Charlie paragraph edited by translator.');
	const list = findings(state);
	assert.equal(list.length, 1);
	assert.equal(list[0].cid, 'C-0003');
	assert.equal(list[0].lane, 'zh');
});

test('confirm clears the prompt and a later source edit reopens it with count', () => {
	const state = seed4();
	editBlock(state, 'C-0001', 'zh', '甲段落第一次修改。');
	assert.equal(findings(state).length, 1);
	const confirmed = confirmReview(state, 'C-0001', 'en');
	assert.equal(confirmed.ok, true);
	assert.equal(findings(state).length, 0);
	assert.equal(state.review['C-0001'].en.status, 'confirmed');

	editBlock(state, 'C-0001', 'zh', '甲段落源文再次修改。');
	const list = findings(state);
	assert.equal(list.length, 1);
	assert.equal(list[0].lane, 'en');
	assert.equal(list[0].reopenCount, 1);
	assert.equal(state.review['C-0001'].en.status, 'pending');
});

test('unconfirmed translation stays editable and raises the reverse lane', () => {
	const state = seed4();
	editBlock(state, 'C-0002', 'zh', '乙源文变化。');
	// Translator edits the English target before confirming.
	editBlock(state, 'C-0002', 'en', 'Bravo translation being polished, still unconfirmed.');
	const lanes = state.review['C-0002'];
	assert.equal(lanes.en.status, 'pending'); // original prompt survives
	assert.equal(lanes.zh.status, 'pending'); // target edit flags reverse lane
	const lanesNow = findings(state).map((f) => f.lane).sort();
	assert.deepEqual(lanesNow, ['en', 'zh']);

	confirmReview(state, 'C-0002', 'en');
	assert.equal(state.review['C-0002'].en.status, 'confirmed');
	assert.equal(state.review['C-0002'].zh.status, 'pending');
});

test('split keeps original CID on first segment and mints a derived CID; only affected intervals flag', () => {
	const state = seed4();
	const originalZh = state.blocks[1].zh;
	const originalEn = state.blocks[1].en;
	const offset = 12;
	const result = splitBlockAt(state, 'C-0002', 'zh', offset);
	assert.equal(result.ok, true);
	assert.equal(result.newCid, 'C-0005');

	const ids = state.blocks.map((b) => b.cid);
	assert.deepEqual(ids, ['C-0001', 'C-0002', 'C-0005', 'C-0003', 'C-0004']);

	const kept = state.blocks.find((b) => b.cid === 'C-0002');
	const child = state.blocks.find((b) => b.cid === 'C-0005');
	assert.equal(kept.cid, 'C-0002'); // stable identity retained
	assert.equal(kept.zh, originalZh.slice(0, offset));
	assert.equal(child.zh, originalZh.slice(offset));
	assert.equal(child.splitFrom, 'C-0002');
	assert.ok(kept.en.length > 0 && child.en.length > 0);
	assert.equal(kept.en + child.en, originalEn);

	const flaggedCids = [...new Set(findings(state).map((f) => f.cid))].sort();
	assert.deepEqual(flaggedCids, ['C-0002', 'C-0005']);
	for (const f of findings(state)) assert.equal(f.lane, 'en');
	assert.equal(state.structuralOps.length, 1);
	assert.equal(state.structuralOps[0].type, 'split');
});

test('split at edges is rejected without mutating state', () => {
	const state = seed4();
	assert.equal(splitBlockAt(state, 'C-0001', 'zh', 0).ok, false);
	assert.equal(splitBlockAt(state, 'C-0001', 'zh', state.blocks[0].zh.length).ok, false);
	assert.equal(state.blocks.length, 4);
});

test('merge keeps earlier CID as survivor, retires the other with lineage, flags only survivor', () => {
	const state = seed4();
	editBlock(state, 'C-0001', 'zh', '甲被修改以制造无关变化对照');
	const split = splitBlockAt(state, 'C-0002', 'zh', 10);
	assert.equal(split.ok, true);
	// Now adjacent pair C-0002 -> C-0005 exists; merge them.
	const merged = mergeAdjacent(state, 'C-0002', 'C-0005');
	assert.equal(merged.ok, true);
	assert.equal(merged.survivor, 'C-0002');
	assert.equal(merged.retired, 'C-0005');

	const ids = state.blocks.map((b) => b.cid);
	assert.deepEqual(ids, ['C-0001', 'C-0002', 'C-0003', 'C-0004']);
	const survivor = state.blocks.find((b) => b.cid === 'C-0002');
	assert.ok(survivor.zh.includes('\n'));
	assert.deepEqual(survivor.mergedFrom, ['C-0005']);
	const tombstone = state.tombstones.find((t) => t.cid === 'C-0005');
	assert.equal(tombstone.mergedInto, 'C-0002');

	const flagged = findings(state);
	const flaggedCids = [...new Set(flagged.map((f) => f.cid))].sort();
	// C-0001 still has its edit prompt; C-0002 has merge prompts both lanes;
	// C-0003/C-0004 must never be judged changed.
	assert.deepEqual(flaggedCids, ['C-0001', 'C-0002']);
	const mergeLanes = flagged.filter((f) => f.cid === 'C-0002').map((f) => f.lane).sort();
	assert.deepEqual(mergeLanes, ['en', 'zh']);
	assert.equal(flagged.every((f) => f.reason === (f.cid === 'C-0001' ? 'edit' : 'merge')), true);
});

test('merge refuses non-adjacent or unknown CIDs', () => {
	const state = seed4();
	assert.equal(mergeAdjacent(state, 'C-0001', 'C-0003').ok, false);
	assert.equal(mergeAdjacent(state, 'C-0099', 'C-0002').ok, false);
	assert.equal(state.blocks.length, 4);
});

test('filter changed selects exactly pending concepts and payload uses stable IDs', () => {
	const state = seed4();
	editBlock(state, 'C-0004', 'en', 'Delta edited');
	const changed = filterBlocks(state, 'changed').map((b) => b.cid);
	assert.deepEqual(changed, ['C-0004']);

	const payload = buildSyncRequest(state, {
		filter: 'changed',
		source: { app: 'test', clientId: 'c1', sessionId: 's1', trigger: 'sync-changed' },
	});
	assert.equal(payload.mode, 'filtered-changes');
	assert.deepEqual(payload.items.map((i) => i.cid), ['C-0004']);
});

test('changed filter payload is filtered-changes with items and lineage ops', () => {
	const state = seed4();
	splitBlockAt(state, 'C-0003', 'en', 12);
	const payload = buildSyncRequest(state, {
		filter: 'changed',
		source: { app: 'test', trigger: 'sync-changed' },
		chaos: { enabled: true, failCids: ['C-0003'], failOnce: true },
	});
	assert.equal(payload.mode, 'filtered-changes');
	const ids = payload.items.map((i) => i.cid);
	assert.ok(ids.includes('C-0003'));
	assert.ok(ids.some((id) => id.startsWith('C-000')));
	assert.equal(payload.chaos.failCids[0], 'C-0003');
	assert.equal(payload.lineageOps.length, 1);
	assert.equal(payload.lineageOps[0].type, 'split');
	assert.ok(payload.items.every((item) => item.mockFail === undefined),
		'chaos targeting must not set the unconditional per-item mockFail flag');
});

test('mapSplitOffset stays in range and is deterministic', () => {
	const a = '一二三四五六七八九十。一二三四五六七八九十';
	const b = 'one two three four five six seven eight nine ten. eleven twelve thirteen fourteen fifteen';
	const m1 = mapSplitOffset(a, b, 10);
	const m2 = mapSplitOffset(a, b, 10);
	assert.equal(m1, m2);
	assert.ok(m1 >= 0 && m1 <= b.length);
	assert.equal(hash32('abc'), hash32('abc'));
	assert.notEqual(hash32('abc'), hash32('abd'));
});
