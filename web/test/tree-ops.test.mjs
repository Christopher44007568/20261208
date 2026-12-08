import test from 'node:test';
import assert from 'node:assert/strict';
import { createQuery, createGroup, createCondition } from '../js/model.js';
import { moveNode, moveNodeWithinParent, removeNode } from '../js/tree-ops.js';

function fixture() {
  const root = createGroup('and', [
    createCondition('amount', { id: 'c_a' }),
    createGroup('and', [
      createCondition('age', { id: 'c_inner' }),
    ]),
    createCondition('score', { id: 'c_c' }),
  ]);
  root.id = 'root';
  root.children[1].id = 'g_mid';
  return createQuery('tree', root);
}

test('moveNode before/after 恢复稳定节点身份和顺序', () => {
  const query = fixture();
  const moved = moveNode(query.root, 'c_c', 'c_a', 'before');
  assert.equal(moved.ok, true);
  assert.deepEqual(query.root.children.map((node) => node.id), ['c_c', 'c_a', 'g_mid']);

  const after = moveNode(query.root, 'c_c', 'c_a', 'after');
  assert.equal(after.ok, true);
  assert.deepEqual(query.root.children.map((node) => node.id), ['c_a', 'c_c', 'g_mid']);
});

test('moveNode inside 跨层级移入分组', () => {
  const query = fixture();
  const result = moveNode(query.root, 'c_a', 'g_mid', 'inside');
  assert.equal(result.ok, true);
  assert.deepEqual(query.root.children.map((node) => node.id), ['g_mid', 'c_c']);
  assert.deepEqual(query.root.children[0].children.map((node) => node.id), ['c_inner', 'c_a']);
});

test('禁止把分组拖入自己的后代', () => {
  const query = fixture();
  const result = moveNode(query.root, 'g_mid', 'c_inner', 'inside');
  assert.equal(result.ok, false);
  assert.equal(result.reason, 'descendant-drop');
  assert.equal(query.root.children[1].children[0].id, 'c_inner');
});

test('同层级上下移动到达边界时拒绝', () => {
  const query = fixture();
  assert.equal(moveNodeWithinParent(query.root, 'c_a', 'up').ok, false);
  const moved = moveNodeWithinParent(query.root, 'c_a', 'down');
  assert.equal(moved.ok, true);
  assert.deepEqual(query.root.children.map((node) => node.id), ['g_mid', 'c_a', 'c_c']);
  assert.equal(moveNodeWithinParent(query.root, 'c_c', 'down').ok, false);
});

test('removeNode 返回被移除节点且不修改其他身份', () => {
  const query = fixture();
  const removed = removeNode(query.root, 'c_a');
  assert.equal(removed.node.id, 'c_a');
  assert.deepEqual(query.root.children.map((node) => node.id), ['g_mid', 'c_c']);
  assert.equal(removeNode(query.root, 'root'), null);
});
