import {
  SCHEMA_VERSION,
  TARGET_TYPES,
  TargetType,
  DiagnosticStatus,
  RecordKind,
  isRecordKind,
  isTargetType,
  attributionKey,
  physicalKey,
  removalKey,
  diagnosticOwnerKey,
  locationHash,
} from './schema.js';
import { RefRegistry } from './registry.js';
import { WorkerEpochManager } from './epochs.js';
import { AuditDependencyError, AuditValidationError, missingFields } from './errors.js';

const REQUIRED = [
  'schemaVersion',
  'kind',
  'taskId',
  'instanceId',
  'targetType',
  'eventType',
  'listenerKey',
  'location',
];

function nowIso() {
  return new Date().toISOString();
}

export class ListenerAuditor {
  constructor() {
    this.registry = new RefRegistry();
    this.epochs = new WorkerEpochManager();
    this.tasks = new Map();
    this.diagnostics = new Map();
    this.ownerIndex = new Map();
    this.eventLog = [];
    this.staleEvents = [];
    this.maxEventLog = 10000;
  }

  registerTask(taskId, { unloadPhase = 'default' } = {}) {
    if (!taskId) {
      throw new AuditValidationError('taskId is required');
    }
    const existing = this.tasks.get(taskId);
    if (existing) {
      return existing;
    }
    const task = {
      taskId,
      unloadPhase,
      registeredAt: nowIso(),
      runs: 0,
      lastRunAt: null,
    };
    this.tasks.set(taskId, task);
    return task;
  }

  registerWorker(workerId, meta = {}) {
    const epoch = this.epochs.register(workerId);
    this.#append({
      kind: RecordKind.WORKER_CREATE,
      workerId,
      epoch,
      timestamp: nowIso(),
      ...meta,
    });
    return epoch;
  }

  terminateWorker(workerId, meta = {}) {
    const epoch = this.epochs.terminate(workerId);
    if (epoch === null) {
      throw new AuditDependencyError('unknown worker cannot be terminated', { workerId });
    }
    this.#append({
      kind: RecordKind.WORKER_TERMINATE,
      workerId,
      epoch,
      timestamp: nowIso(),
      ...meta,
    });
    // Detach every listener owned by the dead Worker and mark diagnostics.
    for (const entry of this.registry.all()) {
      if (entry.record.targetType === TargetType.WORKER
        && entry.record.targetId === workerId) {
        this.registry.remove(entry.record);
      }
    }
    for (const diagnostic of this.diagnostics.values()) {
      if (diagnostic.workerId === workerId) {
        diagnostic.status = DiagnosticStatus.WORKER_TERMINATED;
        diagnostic.stale = true;
        diagnostic.lastSeenAt = nowIso();
      }
    }
    return epoch;
  }

  // Re-run the mount/unmount scenario for one task. Task-scoped ownership is
  // reset so replay rebuilds state; other tasks' shared listeners are retained.
  // Diagnostics are never duplicated: the same attribution key is upserted.
  rerunTask(taskId) {
    const task = this.tasks.get(taskId);
    if (!task) {
      throw new AuditDependencyError('cannot rerun unknown task', { taskId });
    }
    task.runs += 1;
    task.lastRunAt = nowIso();
    this.registry.purgeTaskOwners(taskId);
    for (const diagnostic of this.diagnostics.values()) {
      if (diagnostic.taskId === taskId) {
        diagnostic.occurrenceCount = 0;
        diagnostic.lastSeenAt = nowIso();
      }
    }
    this.#append({
      kind: RecordKind.TASK_RERUN,
      taskId,
      run: task.runs,
      timestamp: nowIso(),
    });
    return task.runs;
  }

  #append(record) {
    this.eventLog.push(record);
    if (this.eventLog.length > this.maxEventLog) {
      this.eventLog.shift();
    }
  }

  #validate(record) {
    const missing = missingFields(record, REQUIRED);
    if (missing.length > 0) {
      throw new AuditValidationError(
        'record is missing required fields',
        { missing },
      );
    }
    if (!isRecordKind(record.kind)) {
      throw new AuditValidationError('unknown record kind', { kind: record.kind });
    }
    if (!isTargetType(record.targetType)) {
      throw new AuditValidationError('unknown target type', {
        targetType: record.targetType,
        allowed: TARGET_TYPES,
      });
    }
    if (record.schemaVersion !== SCHEMA_VERSION) {
      throw new AuditValidationError('unsupported schema version', {
        schemaVersion: record.schemaVersion,
        expected: SCHEMA_VERSION,
      });
    }
  }

  #assertTask(taskId) {
    if (!this.tasks.has(taskId)) {
      // Dependency missing now, but the task may be registered by a later
      // replayed event: recoverable rather than a hard validation failure.
      throw new AuditDependencyError('task has not been registered', { taskId });
    }
  }

  // Guard Worker-scoped records: stale epochs never enter the current record,
  // unknown workers are reported as missing dependencies.
  #checkWorkerEpoch(record) {
    if (record.targetType !== TargetType.WORKER) {
      return;
    }
    const workerId = record.targetId;
    if (!workerId) {
      throw new AuditValidationError('worker record requires targetId', {
        listenerKey: record.listenerKey,
      });
    }
    if (!this.epochs.isKnown(workerId)) {
      throw new AuditDependencyError('worker has not been registered', { workerId });
    }
    if (record.epoch !== undefined
      && !this.epochs.isCurrent(workerId, record.epoch)) {
      this.staleEvents.push({ ...record, rejectedAt: nowIso(), reason: 'stale-epoch' });
      throw new AuditDependencyError('event belongs to a terminated worker epoch', {
        workerId,
        epoch: record.epoch,
        currentEpoch: this.epochs.getEpoch(workerId),
      });
    }
  }

  #upsertDiagnostic(record, extra) {
    const key = attributionKey(record);
    const existing = this.diagnostics.get(key);
    if (existing) {
      existing.occurrenceCount += 1;
      existing.lastSeenAt = nowIso();
      Object.assign(existing, extra);
      return { key, diagnostic: existing, created: false };
    }
    const task = this.tasks.get(record.taskId);
    const diagnostic = {
      attributionKey: key,
      physicalKey: physicalKey(record),
      schemaVersion: SCHEMA_VERSION,
      taskId: record.taskId,
      instanceId: record.instanceId,
      unloadPhase: record.unloadPhase ?? task?.unloadPhase ?? 'default',
      targetType: record.targetType,
      targetId: record.targetId ?? null,
      workerId: record.targetType === TargetType.WORKER
        ? (record.targetId ?? null)
        : null,
      eventType: record.eventType,
      listenerKey: record.listenerKey,
      capture: record.capture === true,
      location: { ...record.location, hash: locationHash(record.location) },
      status: DiagnosticStatus.ACTIVE,
      occurrenceCount: 1,
      firstSeenAt: nowIso(),
      lastSeenAt: nowIso(),
      ...extra,
    };
    this.diagnostics.set(key, diagnostic);
    this.ownerIndex.set(diagnosticOwnerKey(diagnostic), key);
    return { key, diagnostic, created: true };
  }

  recordAdd(input) {
    const record = {
      schemaVersion: SCHEMA_VERSION,
      ...input,
      kind: input.kind ?? RecordKind.REGISTER,
    };
    this.#validate(record);
    this.#assertTask(record.taskId);
    this.#checkWorkerEpoch(record);

    const newlyAttached = this.registry.add(record);
    const { key, diagnostic, created } = this.#upsertDiagnostic(record, {
      status: DiagnosticStatus.ACTIVE,
      stale: false,
    });
    this.#append({ ...record, timestamp: record.timestamp ?? nowIso() });
    return {
      accepted: true,
      stale: false,
      attributionKey: key,
      diagnosticCreated: created,
      newlyAttached,
      refCount: this.registry.get(record)?.owners.size ?? 0,
    };
  }

  recordRemove(input) {
    const record = {
      schemaVersion: SCHEMA_VERSION,
      ...input,
      kind: input.kind ?? RecordKind.REMOVE,
    };
    this.#validate(record);
    this.#assertTask(record.taskId);
    this.#checkWorkerEpoch(record);

    const retained = this.registry.retainedByOthers(record);
    const result = this.registry.remove(record);
    const key = this.ownerIndex.get(removalKey(record))
      ?? attributionKey(record);
    const diagnostic = this.diagnostics.get(key);
    if (diagnostic) {
      diagnostic.status = retained
        ? DiagnosticStatus.RETAINED
        : DiagnosticStatus.CLEANED;
      diagnostic.lastSeenAt = nowIso();
      diagnostic.remainingOwners = result.remaining;
    }
    this.#append({ ...record, timestamp: record.timestamp ?? nowIso() });
    return {
      accepted: true,
      stale: false,
      attributionKey: key,
      existed: result.existed,
      fullyReleased: result.fullyReleased,
      retainedByOthers: retained,
      remaining: result.remaining,
    };
  }

  // Re-test after cleanup: every remaining listener of the task is an active
  // diagnostic; listeners shared with other live instances stay retained.
  verifyTask(taskId) {
    this.#assertTask(taskId);
    const leaks = [];
    for (const diagnostic of this.diagnostics.values()) {
      if (diagnostic.taskId !== taskId
        || diagnostic.status === DiagnosticStatus.WORKER_TERMINATED) {
        continue;
      }
      const live = this.registry.all().find(
        (entry) => entry.key === diagnostic.physicalKey,
      );
      if (!live) {
        continue;
      }
      const stillOwned = live.owners.some((owner) => owner.instanceId === diagnostic.instanceId);
      const otherOwners = live.owners.filter(
        (owner) => owner.instanceId !== diagnostic.instanceId,
      );
      if (!stillOwned && otherOwners.length > 0) {
        diagnostic.status = DiagnosticStatus.RETAINED;
      } else if (stillOwned) {
        diagnostic.status = DiagnosticStatus.ACTIVE;
        leaks.push(diagnostic);
      }
      diagnostic.remainingOwners = live.owners.length;
    }
    return {
      taskId,
      verifiedAt: nowIso(),
      leakCount: leaks.length,
      leaks: leaks.map((item) => item.attributionKey),
    };
  }
}
