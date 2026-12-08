import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  SOURCES,
  SessionManager,
  buildRecord,
  classifyShift,
  filterRecords,
  findAttributionContainer,
  isHiddenEntry,
  recordFingerprint,
  rectArea,
} from '../js/core.js';

test('rectArea rejects zero-sized boxes', () => {
  assert.equal(rectArea({ width: 10, height: 0 }), 0);
  assert.equal(rectArea({ width: 10, height: 5 }), 50);
});

test('isHiddenEntry excludes hidden and collapsed elements', () => {
  assert.equal(isHiddenEntry({ hidden: true, currentRect: { width: 1, height: 1 } }), true);
  assert.equal(isHiddenEntry({ currentRect: { width: 0, height: 0 } }), true);
  assert.equal(isHiddenEntry({ currentRect: { width: 10, height: 10 } }), false);
});

test('classifyShift priority: interaction > image > font > async > unknown', () => {
  const base = { startTime: 1000 };
  const ctx = {
    imageLoads: [950],
    fontLoads: [960],
    asyncMutations: [970],
    interactions: [900],
  };
  assert.equal(classifyShift(base, ctx), SOURCES.INTERACTION);
  assert.equal(classifyShift(base, { ...ctx, interactions: [] }), SOURCES.IMAGE);
  assert.equal(classifyShift(base, { ...ctx, interactions: [], imageLoads: [] }), SOURCES.FONT);
  assert.equal(
    classifyShift(base, { ...ctx, interactions: [], imageLoads: [], fontLoads: [] }),
    SOURCES.ASYNC,
  );
  assert.equal(classifyShift(base, {}), SOURCES.UNKNOWN);
});

test('classifyShift honours hadRecentInput even without timestamps', () => {
  assert.equal(classifyShift({ startTime: 1, hadRecentInput: true }, {}), SOURCES.INTERACTION);
});

test('old signals outside the attribution window are ignored', () => {
  const event = { startTime: 5000 };
  assert.equal(classifyShift(event, { imageLoads: [1] }), SOURCES.UNKNOWN);
  assert.equal(classifyShift(event, { interactions: [4200] }), SOURCES.INTERACTION);
});

test('findAttributionContainer skips overlay nodes and picks the containing box', () => {
  const shifted = { top: 10, left: 10, right: 60, bottom: 60, width: 50, height: 50 };
  const chain = [
    { id: 'overlay', isOverlay: true, rect: shifted },
    { id: 'inner', rect: { top: 0, left: 0, right: 100, bottom: 100, width: 100, height: 100 } },
    { id: 'outer', rect: { top: 0, left: 0, right: 200, bottom: 200, width: 200, height: 200 } },
  ];
  const picked = findAttributionContainer(chain, shifted);
  assert.equal(picked.id, 'inner');

  assert.equal(findAttributionContainer([{ id: 'x', rect: { width: 0, height: 0 } }], shifted), null);
});

test('filterRecords supports all-source and per-source views', () => {
  const records = [
    { source: SOURCES.IMAGE },
    { source: SOURCES.FONT },
    { source: SOURCES.ASYNC },
  ];
  assert.equal(filterRecords(records, new Set(['all'])).length, 3);
  assert.equal(filterRecords(records, new Set()).length, 3);
  assert.equal(filterRecords(records, new Set([SOURCES.IMAGE])).length, 1);
});

test('fingerprint changes with target, filters and version', () => {
  const a = recordFingerprint({ targetId: 't1', filters: ['image'], version: '1.0.0' });
  const b = recordFingerprint({ targetId: 't2', filters: ['image'], version: '1.0.0' });
  const c = recordFingerprint({ targetId: 't1', filters: ['font'], version: '1.0.0' });
  const d = recordFingerprint({ targetId: 't1', filters: ['image'], version: '2.0.0' });
  assert.notEqual(a, b);
  assert.notEqual(a, c);
  assert.notEqual(a, d);
});

test('SessionManager restarts task numbering when fingerprint changes or rerun happens', () => {
  const manager = new SessionManager();
  const first = manager.ensureSession('fp-a');
  assert.equal(first.taskId, 'task-1');
  assert.equal(manager.nextRecordId(), 'task-1/shift-1');
  assert.equal(manager.nextRecordId(), 'task-1/shift-2');

  const second = manager.ensureSession('fp-b');
  assert.equal(second.taskId, 'task-2');
  assert.equal(manager.nextRecordId(), 'task-2/shift-1');

  const rerun = manager.resetForRerun('fp-b');
  assert.equal(rerun.taskId, 'task-3');
  assert.equal(manager.nextRecordId(), 'task-3/shift-1');
});

test('buildRecord carries stable task and record ids', () => {
  const manager = new SessionManager();
  manager.ensureSession('fp');
  const record = buildRecord({
    event: { startTime: 1, value: 0.2, currentRect: { width: 5, height: 5 } },
    container: { id: 'c1', tag: 'section', className: 'hero' },
    source: SOURCES.IMAGE,
    sessionManager: manager,
  });
  assert.equal(record.id, 'task-1/shift-1');
  assert.equal(record.taskId, 'task-1');
  assert.equal(record.container.id, 'c1');
  assert.equal(record.score, 0.2);
});
