// Shared field contract for event-listener attribution audit data.
// Field names are camelCase so that browser-side records and the Go
// service emit the exact same agreed fields (see docs/CONTRACT.md).

export const SCHEMA_VERSION = 1;

export const TargetType = Object.freeze({
  WINDOW: 'window',
  DOCUMENT: 'document',
  ELEMENT: 'element',
  WORKER: 'worker',
});

export const TARGET_TYPES = Object.freeze(Object.values(TargetType));

export const DiagnosticStatus = Object.freeze({
  ACTIVE: 'active',
  CLEANED: 'cleaned',
  RETAINED: 'retained',
  WORKER_TERMINATED: 'worker-terminated',
});

export const RecordKind = Object.freeze({
  REGISTER: 'register',
  REMOVE: 'remove',
  WORKER_CREATE: 'worker-create',
  WORKER_TERMINATE: 'worker-terminate',
  TASK_RERUN: 'task-rerun',
});

// Required fields for a listener registration/removal record.
// A record missing any of these cannot be audited and must be reported
// as invalid instead of being filled with a fabricated success value.
export const LISTENER_RECORD_REQUIRED = Object.freeze([
  'schemaVersion',
  'kind',
  'taskId',
  'instanceId',
  'targetType',
  'eventType',
  'listenerKey',
  'location',
]);

export function isTargetType(value) {
  return typeof value === 'string' && TARGET_TYPES.includes(value);
}

export function isRecordKind(value) {
  return typeof value === 'string' && Object.values(RecordKind).includes(value);
}

// 32-bit FNV-1a hash rendered as an 8-char hex string. Deterministic across
// processes so imported/replayed records keep the same attribution identity.
export function fnv1aHex(input) {
  const text = String(input);
  let hash = 0x811c9dc5;
  for (let index = 0; index < text.length; index += 1) {
    hash ^= text.charCodeAt(index);
    hash = Math.imul(hash, 0x01000193);
  }
  return (hash >>> 0).toString(16).padStart(8, '0');
}

// Stable identity of a registration site. Callers without a full stack still
// get a stable, honest identity from whatever location fields are available;
// unknown values are kept explicit rather than replaced with fake frames.
export function locationHash(location = {}) {
  const parts = [
    location.file ?? 'unknown-file',
    location.line ?? 'unknown-line',
    location.column ?? 'unknown-column',
    location.function ?? 'unknown-function',
  ];
  return fnv1aHex(parts.join('|'));
}

// Attribution key: listeners are attributed by registration site, task and
// unload phase. Two records with the same key are the same diagnostic and
// must never be double-counted across repeated mounts or scenario re-runs.
export function attributionKey(record) {
  const site = locationHash(record.location);
  return [
    record.taskId,
    record.unloadPhase ?? 'default',
    record.targetType,
    record.eventType,
    site,
  ].join('::');
}

// Removal events carry the remove call site, not the registration site, so
// they resolve diagnostics through the physical listener identity plus the
// owning task/instance instead of the registration-location hash.
export function removalKey(record) {
  return [
    record.taskId,
    record.instanceId,
    physicalKey(record),
  ].join('::');
}

export function diagnosticOwnerKey(diagnostic) {
  return [
    diagnostic.taskId,
    diagnostic.instanceId,
    diagnostic.physicalKey,
  ].join('::');
}

// Identity of the physical listener on a target. Shared listeners registered
// by several instances collapse onto one physical listener with ref counting.
export function physicalKey(record) {
  return [
    record.targetType,
    record.targetId ?? 'unknown-target',
    record.eventType,
    record.listenerKey,
    record.capture === true ? 'capture' : 'bubble',
  ].join('::');
}
