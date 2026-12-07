import test from 'node:test';
import assert from 'node:assert/strict';

import {
	createBlock,
	createDocument,
	moveBlock,
	convertBlocks,
	toggleCollapse,
	deleteBlock,
	restorePending,
	resolveRefs,
	filterRoots,
	canStartDrag,
	assertNoDuplicateBlocks,
} from './engine.js';
import { History, cloneState } from './history.js';

function seed() {
	const b1 = createBlock({ id: 'b1', type: 'heading', text: '规划', children: ['b2', 'b3'] });
	const b2 = createBlock({ id: 'b2', type: 'text', text: '范围', children: ['b4'] });
	const b3 = createBlock({ id: 'b3', type: 'bullet', text: '里程碑' });
	const b4 = createBlock({ id: 'b4', type: 'todo', text: '接口字段' });
	const b5 = createBlock({ id: 'b5', type: 'text', text: '风险' });
	return createDocument([b1, b2, b3, b4, b5], ['b1', 'b5'], [{ from: 'b3', to: 'b4' }]);
}

test('move carries subtree, collapse state and keeps references intact', () => {
	const state = seed();
	toggleCollapse(state, 'b1');
	const result = moveBlock(state, 'b2', 'b5', 'inside');
	assert.equal(result.ok, true);
	assert.deepEqual(state.blocks.find((b) => b.id === 'b5').children, ['b2']);
	assert.deepEqual(state.blocks.find((b) => b.id === 'b2').children, ['b4']);
	assert.equal(state.blocks.find((b) => b.id === 'b1').collapsed, true);
	const refs = resolveRefs(state);
	assert.equal(refs[0].status, 'ok');
	assertNoDuplicateBlocks(state);
});

test('move refuses cycles, self moves and missing blocks', () => {
	const state = seed();
	assert.equal(moveBlock(state, 'b1', 'b4', 'inside').ok, false);
	assert.equal(moveBlock(state, 'b1', 'b1', 'inside').reason, 'self_move');
	assert.equal(moveBlock(state, 'ghost', 'b1', 'after').reason, 'not_found');
});

test('IME composition blocks drag and leaves content untouched', () => {
	const state = seed();
	const before = cloneState(state);
	const result = moveBlock(state, 'b2', 'b5', 'inside', true);
	assert.equal(result.ok, false);
	assert.equal(result.reason, 'ime_composition');
	assert.deepEqual(cloneState(state), before);
	assert.equal(canStartDrag(false, { isComposing: true }), false);
	assert.equal(canStartDrag(true, null), false);
	assert.equal(canStartDrag(false, { isComposing: false }), true);
});

test('batch conversion preserves block identity and reports unfinished ids', () => {
	const state = seed();
	const result = convertBlocks(state, ['b2', 'b4', 'ghost'], 'quote');
	assert.equal(result.ok, true);
	assert.deepEqual(result.completedIds, ['b2', 'b4']);
	assert.deepEqual(result.notCompleted.map((n) => n.id), ['ghost']);
	const b2 = state.blocks.find((b) => b.id === 'b2');
	assert.equal(b2.type, 'quote');
	assert.equal(b2.text, '范围');
	assert.deepEqual(b2.children, ['b4']);
	const bad = convertBlocks(state, ['b2'], 'nope');
	assert.equal(bad.ok, false);
	assert.equal(bad.completedIds.length, 0);
});

test('deleting a parent parks the whole subtree in pending', () => {
	const state = seed();
	const result = deleteBlock(state, 'b1');
	assert.equal(result.ok, true);
	assert.equal(state.blocks.some((b) => b.id === 'b1'), false);
	const pendingIds = state.pending.map((b) => b.id);
	for (const id of ['b1', 'b2', 'b3', 'b4']) {
		assert.ok(pendingIds.includes(id), `pending must contain ${id}`);
	}
	// Reference to a parked block resolves as pending, not silently ok.
	const refStatus = resolveRefs(state).find((r) => r.from === 'b3');
	assert.equal(refStatus.status, 'pending');

	const restored = restorePending(state, 'b2');
	assert.equal(restored.ok, true);
	assert.ok(state.blocks.some((b) => b.id === 'b2'));
	assert.ok(state.blocks.some((b) => b.id === 'b4'));
	assertNoDuplicateBlocks(state);
});

test('filter returning nothing is an empty result, not an error', () => {
	const state = seed();
	assert.deepEqual(filterRoots(state, '不存在的关键字'), []);
	assert.deepEqual(filterRoots(state, '', 'todo'), []);
	assert.deepEqual(filterRoots(state, '规划'), ['b1']);
});

test('undo and redo restore position (tree) and focus', () => {
	const state = seed();
	const history = new History(state);
	history.push(state, 'b2');
	moveBlock(state, 'b2', 'b5', 'inside');
	assert.deepEqual(state.blocks.find((b) => b.id === 'b5').children, ['b2']);

	const undone = history.undo(state, 'b5');
	assert.equal(undone.focusId, 'b2');
	Object.assign(state, undone.state);
	assert.deepEqual(state.blocks.find((b) => b.id === 'b5').children, []);

	const redone = history.redo(state, 'b2');
	Object.assign(state, redone.state);
	assert.deepEqual(state.blocks.find((b) => b.id === 'b5').children, ['b2']);
});

test('duplicate content triggers the invariant guard', () => {
	const state = seed();
	state.blocks.push({ ...state.blocks[0] });
	assert.throws(() => assertNoDuplicateBlocks(state), /duplicate block/);
});
