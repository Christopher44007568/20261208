import { SCHEMA_VERSION, DiagnosticStatus } from './schema.js';

export function snapshot(auditor) {
  return {
    schemaVersion: SCHEMA_VERSION,
    generatedAt: new Date().toISOString(),
    tasks: Array.from(auditor.tasks.values()),
    workers: auditor.epochs.snapshot(),
    diagnostics: Array.from(auditor.diagnostics.values()),
    activeListeners: auditor.registry.all(),
    staleEventCount: auditor.staleEvents.length,
  };
}

export function listDiagnostics(auditor, filter = {}) {
  const items = Array.from(auditor.diagnostics.values());
  return items.filter((diagnostic) => {
    if (filter.taskId && diagnostic.taskId !== filter.taskId) {
      return false;
    }
    if (filter.targetType && diagnostic.targetType !== filter.targetType) {
      return false;
    }
    if (filter.status && diagnostic.status !== filter.status) {
      return false;
    }
    return true;
  });
}

// Uncleaned listeners the user needs to locate: active ones, plus shared
// listeners that are intentionally retained by other live instances.
export function findUncleaned(auditor, taskId) {
  const statuses = new Set([
    DiagnosticStatus.ACTIVE,
    DiagnosticStatus.RETAINED,
  ]);
  return listDiagnostics(auditor, { taskId }).filter((item) =>
    statuses.has(item.status));
}

// Compact report emitted to the local Go service: only agreed fields.
export function servicePayload(auditor) {
  return {
    schemaVersion: SCHEMA_VERSION,
    generatedAt: new Date().toISOString(),
    diagnostics: Array.from(auditor.diagnostics.values()).map((item) => ({
      attributionKey: item.attributionKey,
      physicalKey: item.physicalKey,
      taskId: item.taskId,
      instanceId: item.instanceId,
      unloadPhase: item.unloadPhase,
      targetType: item.targetType,
      targetId: item.targetId,
      workerId: item.workerId,
      eventType: item.eventType,
      listenerKey: item.listenerKey,
      capture: item.capture,
      location: item.location,
      status: item.status,
      occurrenceCount: item.occurrenceCount,
      remainingOwners: item.remainingOwners ?? 0,
      firstSeenAt: item.firstSeenAt,
      lastSeenAt: item.lastSeenAt,
    })),
  };
}
