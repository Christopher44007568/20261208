import { AuditDependencyError, AuditValidationError } from './errors.js';
import { RecordKind } from './schema.js';

// Imports/replays old audit data. Records whose dependencies are not yet
// satisfied go into a recoverable queue and can be retried once the missing
// task/Worker data arrives; structurally invalid records go to the invalid
// queue and are never turned into fabricated success values.
export class AuditDataImporter {
  constructor(auditor) {
    this.auditor = auditor;
    this.recoverable = [];
    this.invalid = [];
    this.stale = [];
    this.processed = 0;
  }

  importRecord(record, context = {}) {
    try {
      this.#dispatch(record);
      this.processed += 1;
      return { outcome: 'processed', record };
    } catch (error) {
      const entry = {
        record,
        reason: error.message,
        code: error.code,
        at: new Date().toISOString(),
        context,
      };
      if (error instanceof AuditDependencyError) {
        if (error.message.includes('terminated worker epoch')) {
          this.stale.push(entry);
          return { outcome: 'stale', ...entry };
        }
        this.recoverable.push(entry);
        return { outcome: 'recoverable', ...entry };
      }
      if (error instanceof AuditValidationError) {
        this.invalid.push(entry);
        return { outcome: 'invalid', ...entry };
      }
      // Unknown failure is treated as invalid rather than guessed success.
      entry.code = 'AUDIT_UNEXPECTED_ERROR';
      this.invalid.push(entry);
      return { outcome: 'invalid', ...entry };
    }
  }

  #dispatch(record) {
    const kind = record?.kind;
    if (kind === RecordKind.WORKER_CREATE) {
      this.auditor.epochs.importState({
        workerId: record.workerId,
        epoch: record.epoch,
        terminated: false,
        terminatedAt: null,
      });
      return;
    }
    if (kind === RecordKind.WORKER_TERMINATE) {
      if (!this.auditor.epochs.isKnown(record.workerId)) {
        throw new AuditDependencyError('terminate event precedes worker-create', {
          workerId: record.workerId,
        });
      }
      this.auditor.terminateWorker(record.workerId);
      return;
    }
    if (kind === RecordKind.TASK_RERUN) {
      this.auditor.rerunTask(record.taskId);
      return;
    }
    if (kind === RecordKind.REGISTER) {
      this.auditor.recordAdd(record);
      return;
    }
    if (kind === RecordKind.REMOVE) {
      this.auditor.recordRemove(record);
      return;
    }
    throw new AuditValidationError('unknown record kind', { kind });
  }

  // Replay an ordered envelope. Optional dependencies may be declared up
  // front (e.g. task definitions carried alongside old data).
  importEnvelope(envelope = {}) {
    const records = Array.isArray(envelope.records) ? envelope.records : [];
    for (const task of envelope.tasks ?? []) {
      this.auditor.registerTask(task.taskId, { unloadPhase: task.unloadPhase });
    }
    const results = records.map((record, index) =>
      this.importRecord(record, { index }));
    return {
      total: records.length,
      processed: this.processed,
      recoverable: this.recoverable.length,
      invalid: this.invalid.length,
      stale: this.stale.length,
      results,
    };
  }

  // Retry queued records after more dependency data has been imported.
  // Returns the number still blocked; callers can repeat until it stabilizes.
  drainRecoverable(maxPasses = 10) {
    let passes = 0;
    while (this.recoverable.length > 0 && passes < maxPasses) {
      const pending = this.recoverable.splice(0);
      let progressed = false;
      for (const entry of pending) {
        const result = this.importRecord(entry.record, { retried: true });
        if (result.outcome === 'processed' || result.outcome === 'stale') {
          progressed = true;
        }
      }
      passes += 1;
      if (!progressed) {
        break;
      }
    }
    return {
      passes,
      remainingRecoverable: this.recoverable.length,
      processed: this.processed,
    };
  }

  queueStatus() {
    return {
      processed: this.processed,
      recoverable: this.recoverable.length,
      invalid: this.invalid.length,
      stale: this.stale.length,
    };
  }
}
