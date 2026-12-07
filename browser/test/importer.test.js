import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ListenerAuditor, AuditDataImporter } from '../src/index.js';
import { TargetType } from '../src/schema.js';
import { makeRecord } from './helpers.js';

test('records with missing dependencies enter recoverable queue', () => {
  const auditor = new ListenerAuditor();
  const importer = new AuditDataImporter(auditor);

  const result = importer.importRecord(makeRecord());
  assert.equal(result.outcome, 'recoverable');
  assert.equal(importer.recoverable.length, 1);
  assert.equal(auditor.diagnostics.size, 0);

  // Dependency arrives, then the queued record drains successfully.
  auditor.registerTask('task-1');
  const drained = importer.drainRecoverable();
  assert.equal(drained.remainingRecoverable, 0);
  assert.equal(auditor.diagnostics.size, 1);
});

test('structurally incomplete records are invalid, never faked', () => {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1');
  const importer = new AuditDataImporter(auditor);

  const broken = makeRecord();
  delete broken.location;
  const result = importer.importRecord(broken);
  assert.equal(result.outcome, 'invalid');
  assert.equal(result.code, 'AUDIT_VALIDATION_FAILED');
  assert.equal(importer.invalid.length, 1);
  assert.equal(auditor.diagnostics.size, 0);
});

test('stale worker events from destroyed epochs are isolated on import', () => {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1');
  auditor.registerWorker('w1');
  const importer = new AuditDataImporter(auditor);
  auditor.terminateWorker('w1');

  const outcome = importer.importRecord(makeRecord({
    targetType: TargetType.WORKER,
    targetId: 'w1',
    epoch: 1,
    eventType: 'message',
  }));
  assert.equal(outcome.outcome, 'stale');
  assert.equal(importer.stale.length, 1);
  assert.equal(importer.recoverable.length, 0);
  assert.equal(auditor.registry.activeCount(), 0);
});

test('envelope import declares tasks up front and replays ordered events', () => {
  const auditor = new ListenerAuditor();
  const importer = new AuditDataImporter(auditor);
  const record = makeRecord();
  const summary = importer.importEnvelope({
    tasks: [{ taskId: 'task-1', unloadPhase: 'unmount' }],
    records: [record, { ...record, kind: 'remove' }],
  });
  assert.equal(summary.total, 2);
  assert.equal(summary.processed, 2);
  assert.equal(importer.invalid.length, 0);
  assert.equal(auditor.registry.activeCount(), 0);
});

test('re-importing the same envelope keeps diagnostics deduplicated', () => {
  const auditor = new ListenerAuditor();
  auditor.registerTask('task-1');
  const first = new AuditDataImporter(auditor);
  first.importRecord(makeRecord());

  const second = new AuditDataImporter(auditor);
  second.importRecord(makeRecord());
  assert.equal(auditor.diagnostics.size, 1);
  assert.equal(
    auditor.diagnostics.values().next().value.occurrenceCount,
    2,
  );
});
