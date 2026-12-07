import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ListenerAuditor, findUncleaned } from '../src/index.js';
import { TargetType, DiagnosticStatus } from '../src/schema.js';
import { AuditDependencyError, AuditValidationError } from '../src/errors.js';
import { makeRecord } from './helpers.js';

const TARGETS = [
  TargetType.WINDOW,
  TargetType.DOCUMENT,
  TargetType.ELEMENT,
  TargetType.WORKER,
];

function setupAuditor() {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1', { unloadPhase: 'unmount' });
  auditor.registerTask('task-2', { unloadPhase: 'unmount' });
  return auditor;
}

test('tracks window, document, element and worker targets', () => {
  const auditor = setupAuditor();
  auditor.registerWorker('worker-1');
  const cases = [
    [TargetType.WINDOW, 'win', 'resize'],
    [TargetType.DOCUMENT, 'doc', 'visibilitychange'],
    [TargetType.ELEMENT, 'btn', 'click'],
  ];
  for (const [targetType, targetId, eventType] of cases) {
    auditor.recordAdd(makeRecord({ targetType, targetId, eventType }));
  }
  auditor.recordAdd(makeRecord({
    targetType: TargetType.WORKER,
    targetId: 'worker-1',
    eventType: 'message',
    epoch: 1,
  }));
  const types = new Set(
    Array.from(auditor.diagnostics.values()).map((item) => item.targetType),
  );
  assert.deepEqual([...types].sort(), [...TARGETS].sort());
});

test('repeated mounts upsert one diagnostic, never duplicate', () => {
  const auditor = setupAuditor();
  const record = makeRecord();
  auditor.recordAdd(record);
  auditor.recordRemove(record);
  auditor.recordAdd(makeRecord({ instanceId: 'instance-remount' }));

  assert.equal(auditor.diagnostics.size, 1);
  const diagnostic = auditor.diagnostics.values().next().value;
  assert.equal(diagnostic.status, DiagnosticStatus.ACTIVE);
  assert.equal(diagnostic.occurrenceCount, 2);
});

test('rerun rebuilds scenario without re-accumulating the same diagnostic', () => {
  const auditor = setupAuditor();
  const record = makeRecord();
  auditor.recordAdd(record);
  auditor.recordAdd(makeRecord({
    listenerKey: 'fn:leak',
    location: { file: 'src/Leak.js', line: 7, column: 1, function: 'mount' },
  }));
  assert.equal(auditor.verifyTask('task-1').leakCount, 2);

  auditor.rerunTask('task-1');
  assert.equal(auditor.diagnostics.size, 2); // keys preserved, no duplicates
  for (const diagnostic of auditor.diagnostics.values()) {
    assert.equal(diagnostic.occurrenceCount, 0);
  }

  auditor.recordAdd(record); // replay only the cleaned listener
  auditor.recordRemove(record);
  auditor.recordAdd(makeRecord({
    listenerKey: 'fn:leak',
    location: { file: 'src/Leak.js', line: 7, column: 1, function: 'mount' },
  }));
  assert.equal(auditor.diagnostics.size, 2);
  assert.equal(auditor.verifyTask('task-1').leakCount, 1);
});

test('cleaned listener is confirmed on re-test', () => {
  const auditor = setupAuditor();
  const record = makeRecord();
  auditor.recordAdd(record);
  auditor.recordRemove(record);
  const result = auditor.verifyTask('task-1');
  assert.equal(result.leakCount, 0);
  assert.deepEqual(findUncleaned(auditor, 'task-1'), []);
  const diagnostic = auditor.diagnostics.values().next().value;
  assert.equal(diagnostic.status, DiagnosticStatus.CLEANED);
});

test('remove after rerun re-attach resolves through physical identity', () => {
  const auditor = setupAuditor();
  const record = makeRecord();
  auditor.recordAdd(record);
  auditor.rerunTask('task-1');
  auditor.recordAdd(record);
  const removal = auditor.recordRemove(record);
  assert.equal(removal.fullyReleased, true);
  const diagnostic = auditor.diagnostics.get(removal.attributionKey);
  assert.equal(diagnostic.status, DiagnosticStatus.CLEANED);
  assert.equal(auditor.registry.activeCount(), 0);
});

test('listener still used by another instance is retained, not reported as leak', () => {
  const auditor = setupAuditor();
  const shared = makeRecord({ listenerKey: 'fn:shared' });
  auditor.recordAdd(shared);
  auditor.recordAdd({ ...shared, taskId: 'task-2', instanceId: 'instance-2' });

  auditor.recordRemove(shared); // first instance unmounts
  const key = auditor.diagnostics.keys().next().value;
  assert.equal(auditor.diagnostics.get(key).status, DiagnosticStatus.RETAINED);

  const result = auditor.verifyTask('task-1');
  assert.equal(result.leakCount, 0);
  assert.equal(auditor.registry.activeCount(), 1);
});

test('rerun of one task keeps shared listeners owned by another task', () => {
  const auditor = setupAuditor();
  const shared = makeRecord({ listenerKey: 'fn:shared' });
  auditor.recordAdd(shared);
  auditor.recordAdd({ ...shared, taskId: 'task-2', instanceId: 'instance-2' });

  auditor.rerunTask('task-1');
  assert.equal(auditor.registry.activeCount(), 1);
  const owners = auditor.registry.get(shared).owners;
  assert.deepEqual([...owners.keys()], ['instance-2']);

  // Replaying task-1 registration re-attaches without duplicating diagnostics.
  auditor.recordAdd(shared);
  assert.equal(auditor.diagnostics.size, 2); // one diagnostic per owning task
  assert.equal(auditor.registry.activeCount(), 1);
  assert.equal(
    auditor.diagnostics.get(
      [...auditor.diagnostics.keys()].find((key) => key.startsWith('task-1')),
    ).occurrenceCount,
    1,
  );
});

test('terminated worker events stay out of the current record', () => {
  const auditor = setupAuditor();
  auditor.registerWorker('w1');
  auditor.recordAdd(makeRecord({
    targetType: TargetType.WORKER,
    targetId: 'w1',
    eventType: 'message',
    epoch: 1,
  }));
  auditor.terminateWorker('w1');

  assert.throws(
    () => auditor.recordAdd(makeRecord({
      targetType: TargetType.WORKER,
      targetId: 'w1',
      eventType: 'message',
      epoch: 1,
    })),
    AuditDependencyError,
  );
  assert.equal(auditor.staleEvents.length, 1);
  assert.equal(auditor.registry.activeCount(), 0);

  // A new Worker generation accepts fresh events independently.
  const epoch2 = auditor.registerWorker('w1');
  auditor.recordAdd(makeRecord({
    targetType: TargetType.WORKER,
    targetId: 'w1',
    eventType: 'message',
    epoch: epoch2,
  }));
  assert.equal(auditor.registry.activeCount(), 1);
});

test('missing fields are rejected instead of fabricating success', () => {
  const auditor = setupAuditor();
  const broken = makeRecord();
  delete broken.eventType;
  assert.throws(() => auditor.recordAdd(broken), AuditValidationError);
  assert.equal(auditor.diagnostics.size, 0);
  assert.equal(auditor.registry.activeCount(), 0);
});

test('unknown task is a recoverable dependency error', () => {
  const auditor = new ListenerAuditor();
  assert.throws(() => auditor.recordAdd(makeRecord()), AuditDependencyError);
});
