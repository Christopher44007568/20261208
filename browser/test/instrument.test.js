import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ListenerAuditor } from '../src/index.js';
import {
  wrapTarget,
  unwrapTarget,
  listenerKey,
  instrumentWorkers,
} from '../src/instrument.js';
import { DiagnosticStatus, TargetType } from '../src/schema.js';
import { FakeEventTarget } from './helpers.js';

test('wrapped target records real call sites and cleanup status', () => {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1');
  const target = new FakeEventTarget();
  wrapTarget(target, auditor, {
    taskId: 'task-1',
    instanceId: 'inst-1',
    targetId: 'btn',
  });

  const onClick = () => {};
  target.addEventListener('click', onClick);
  assert.equal(auditor.registry.activeCount(), 1);

  const diagnostic = auditor.diagnostics.values().next().value;
  assert.equal(diagnostic.targetType, TargetType.ELEMENT);
  assert.equal(diagnostic.location.file.endsWith('instrument.test.js'), true);
  assert.equal(diagnostic.location.line > 0, true);

  target.removeEventListener('click', onClick);
  assert.equal(diagnostic.status, DiagnosticStatus.CLEANED);
  assert.equal(auditor.registry.activeCount(), 0);

  unwrapTarget(target);
  assert.equal(target.__listenerAuditWrapped, undefined);
});

test('listenerKey is stable per function and capture mode', () => {
  const fn = () => {};
  assert.equal(listenerKey(fn), listenerKey(fn));
  assert.equal(listenerKey(fn, true), listenerKey(fn, false));
  assert.notEqual(listenerKey(() => {}), listenerKey(() => {}));
});

test('instrumented worker gets epoch and stale events after terminate', () => {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1');
  const calls = [];
  class FakeWorker {
    constructor(url) {
      this.url = url;
    }
    terminate() {
      calls.push('terminated');
    }
  }
  const scope = { Worker: FakeWorker };
  const restore = instrumentWorkers(auditor, scope);

  const worker = new scope.Worker('blob:auditor');
  assert.equal(typeof worker.__auditEpoch, 'number');
  assert.equal(auditor.epochs.isTerminated(worker.__auditWorkerId), false);

  worker.terminate();
  assert.deepEqual(calls, ['terminated']);
  assert.equal(auditor.epochs.isTerminated(worker.__auditWorkerId), true);
  assert.equal(
    auditor.epochs.isCurrent(worker.__auditWorkerId, worker.__auditEpoch),
    false,
  );
  restore();
  assert.equal(scope.Worker, FakeWorker);
});
