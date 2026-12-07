// End-to-end demo: build audit state in the browser-side auditor, then push
// the agreed-field payload to the local Go service and verify dedup/queues.
import {
  ListenerAuditor,
  AuditDataImporter,
  servicePayload,
} from './src/index.js';
import { TargetType } from './src/schema.js';

const base = process.env.AUDIT_SERVICE_URL ?? 'http://127.0.0.1:8791';

async function post(path, body) {
  const response = await fetch(base + path, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(body),
  });
  return { status: response.status, body: await response.json() };
}

async function get(path) {
  const response = await fetch(base + path);
  return response.json();
}

const auditor = new ListenerAuditor();
auditor.registerTask('checkout', { unloadPhase: 'unmount' });
auditor.registerTask('chat', { unloadPhase: 'unmount' });
auditor.registerWorker('worker-sync');

const location = {
  file: 'src/Checkout.js', line: 40, column: 7, function: 'mount',
};
const shared = {
  taskId: 'checkout',
  instanceId: 'checkout-a',
  targetType: TargetType.WINDOW,
  targetId: 'window',
  eventType: 'resize',
  listenerKey: 'fn:resize',
  location,
};

// First mount, unmount, remount: one diagnostic, occurrence count two.
auditor.recordAdd(shared);
auditor.recordRemove(shared);
auditor.recordAdd({ ...shared, instanceId: 'checkout-b' });

// Shared listener still held by another task instance -> retained.
auditor.recordAdd({ ...shared, taskId: 'chat', instanceId: 'chat-1' });
auditor.recordRemove(shared);

// Worker stale event after termination is isolated.
auditor.recordAdd({
  taskId: 'checkout',
  instanceId: 'checkout-a',
  targetType: TargetType.WORKER,
  targetId: 'worker-sync',
  eventType: 'message',
  listenerKey: 'fn:onmessage',
  epoch: auditor.epochs.getEpoch('worker-sync'),
  location: { file: 'src/Sync.js', line: 9, column: 3, function: 'start' },
});
auditor.terminateWorker('worker-sync');

// An old event arriving after destruction must not enter the current record.
try {
  auditor.recordAdd({
    taskId: 'checkout',
    instanceId: 'checkout-a',
    targetType: TargetType.WORKER,
    targetId: 'worker-sync',
    eventType: 'error',
    listenerKey: 'fn:old',
    epoch: auditor.epochs.getEpoch('worker-sync'),
    location: { file: 'src/Sync.js', line: 21, column: 3, function: 'replay' },
  });
} catch {
  // expected: stale epoch is rejected and parked in staleEvents
}

// Old-data import with missing dependency -> recoverable queue.
const importer = new AuditDataImporter(auditor);
importer.importRecord({
  schemaVersion: 1,
  kind: 'register',
  taskId: 'future-task',
  instanceId: 'inst-x',
  targetType: TargetType.ELEMENT,
  targetId: 'el',
  eventType: 'click',
  listenerKey: 'fn:x',
  location: { file: 'src/Old.js', line: 3, column: 1, function: 'old' },
});

const first = await post('/ingest', servicePayload(auditor));
const second = await post('/ingest', servicePayload(auditor)); // re-run push
const malformed = await post('/ingest', { bogus: true });
await post('/enqueue', {
  record: { taskId: 'future-task' },
  reason: 'task has not been registered',
  code: 'AUDIT_DEPENDENCY_MISSING',
});
const queues = await get('/recoverable');
const active = await get('/diagnostics?status=retained');

const result = {
  localDiagnosticCount: auditor.diagnostics.size,
  localStaleEvents: auditor.staleEvents.length,
  localRecoverable: importer.queueStatus(),
  firstIngest: first.body,
  secondIngest: second.body,
  malformedStatus: malformed.status,
  serviceQueues: queues.queueStatus,
  retainedOnService: active.count,
};
console.log(JSON.stringify(result, null, 2));

const assert = (condition, message) => {
  if (!condition) {
    throw new Error('E2E assertion failed: ' + message);
  }
};
assert(auditor.diagnostics.size === 3, 'three local diagnostics');
assert(first.body.upserted === 3, 'ingest upserts all local diagnostics');
assert(
  second.body.upserted === 3
    && second.body.created === 0
    && second.body.updated === 3,
  're-push updates same keys without creating duplicates',
);
assert(malformed.status === 400, 'malformed envelope rejected');
assert(queues.queueStatus.recoverable >= 1, 'recoverable queue holds item');
assert(active.count === 1, 'one retained diagnostic');
console.log('\nE2E OK');
