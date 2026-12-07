import test from 'node:test';
import assert from 'node:assert/strict';

import { buildDiffIndex, closedCompare, resolveSelectedRow, summarize } from './diff-index.js';

const entries = (ids) =>
  ids.map((id, row) => ({ id, kind: 'unchanged', headIndex: row, baseIndex: row }));

test('buildDiffIndex maps stable IDs to rows', () => {
  const index = buildDiffIndex(entries(['a', 'b', 'c']));
  assert.equal(index.size, 3);
  assert.equal(index.get('b'), 1);
});

test('baseline switch keeps selection on the same entity by ID', () => {
  // Rows are in a completely different order after the baseline changes.
  const before = entries(['a', 'b', 'c']);
  const after = entries(['c', 'a', 'b']);

  const selectedBefore = buildDiffIndex(before).get('b');
  assert.equal(selectedBefore, 1);

  const result = resolveSelectedRow('b', after);
  assert.deepEqual(result, { selectedId: 'b', selectedRow: 2 });
});

test('selection clears instead of jumping to another record', () => {
  const after = entries(['c', 'a']);
  const result = resolveSelectedRow('b', after);
  assert.deepEqual(result, { selectedId: null, selectedRow: null });
});

test('null prior selection stays null', () => {
  const result = resolveSelectedRow(null, entries(['a']));
  assert.deepEqual(result, { selectedId: null, selectedRow: null });
});

test('summarize separates moved and changed counters', () => {
  const summary = summarize({
    added: 1,
    deleted: 2,
    moved: 3,
    changed: 4,
    unchanged: 5,
  });
  assert.deepEqual(summary, { added: 1, deleted: 2, moved: 3, changed: 4, unchanged: 5 });
});

test('closing comparison resets the view but keeps working data', () => {
  const working = [{ id: 'a', fields: { v: 1 } }, { id: 'b', fields: { v: 2 } }];
  const result = closedCompare(working);

  assert.equal(result.compare.open, false);
  assert.equal(result.compare.diff, null);
  assert.equal(result.compare.selectedId, null);
  assert.equal(result.working, working);
  assert.deepEqual(result.working, working);
});
