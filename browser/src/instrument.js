import { TargetType, RecordKind } from './schema.js';
import { captureCallerLocation } from './location.js';

let keyCounter = 0;
const functionKeys = new WeakMap();

// Stable identity per listener function. Functions carry an explicit tag when
// available; otherwise a WeakMap-backed id keeps shared functions identifiable
// without mutating user code.
export function listenerKey(fn) {
  if (fn == null) {
    return 'null-listener';
  }
  if (typeof fn !== 'function' && typeof fn !== 'object') {
    return `listener:${String(fn)}`;
  }
  if (fn.listenerAuditKey) {
    return fn.listenerAuditKey;
  }
  let key = functionKeys.get(fn);
  if (!key) {
    keyCounter += 1;
    key = `fn:${keyCounter.toString(36)}`;
    functionKeys.set(fn, key);
  }
  return key;
}

function isCapture(options) {
  return options === true || options?.capture === true;
}

function describeTarget(target) {
  if (target === globalThis || target?.window === target) {
    return TargetType.WINDOW;
  }
  if (typeof Document !== 'undefined' && target instanceof Document) {
    return TargetType.DOCUMENT;
  }
  if (typeof Worker !== 'undefined' && target instanceof Worker) {
    return TargetType.WORKER;
  }
  if (target?.constructor?.name === 'Worker') {
    return TargetType.WORKER;
  }
  return TargetType.ELEMENT;
}

// Wrap one event target (or an EventTarget prototype). The auditor receives
// register/remove records carrying the real call-site stack frames.
export function wrapTarget(target, auditor, context = {}) {
  if (!target || typeof target.addEventListener !== 'function') {
    throw new TypeError('target does not implement EventTarget');
  }
  if (target.__listenerAuditWrapped) {
    return target;
  }
  const originalAdd = target.addEventListener;
  const originalRemove = target.removeEventListener;

  target.addEventListener = function patchedAdd(eventType, listener, options) {
    const location = captureCallerLocation(1);
    const targetType = describeTarget(target);
    auditor.recordAdd({
      schemaVersion: 1,
      kind: RecordKind.REGISTER,
      taskId: context.taskId,
      instanceId: context.instanceId,
      unloadPhase: context.unloadPhase,
      targetType,
      targetId: context.targetId ?? null,
      epoch: context.epoch,
      eventType,
      listenerKey: listenerKey(listener, options),
      capture: isCapture(options),
      location,
    });
    return originalAdd.call(this, eventType, listener, options);
  };

  target.removeEventListener = function patchedRemove(eventType, listener, options) {
    const location = captureCallerLocation(1);
    const targetType = describeTarget(target);
    auditor.recordRemove({
      schemaVersion: 1,
      kind: RecordKind.REMOVE,
      taskId: context.taskId,
      instanceId: context.instanceId,
      unloadPhase: context.unloadPhase,
      targetType,
      targetId: context.targetId ?? null,
      epoch: context.epoch,
      eventType,
      listenerKey: listenerKey(listener, options),
      capture: isCapture(options),
      location,
    });
    return originalRemove.call(this, eventType, listener, options);
  };

  target.__listenerAuditWrapped = true;
  target.__listenerAuditRestore = () => {
    target.addEventListener = originalAdd;
    target.removeEventListener = originalRemove;
    delete target.__listenerAuditWrapped;
    delete target.__listenerAuditRestore;
  };
  return target;
}

export function unwrapTarget(target) {
  target?.__listenerAuditRestore?.();
}

// Instrument Worker construction and termination so old events cannot enter
// the current record after the Worker is destroyed.
export function instrumentWorkers(auditor, globalScope = globalThis) {
  if (globalScope.__workerAuditWrapped || typeof globalScope.Worker !== 'function') {
    return () => {};
  }
  const OriginalWorker = globalScope.Worker;
  function AuditedWorker(scriptURL, options) {
    const worker = new OriginalWorker(scriptURL, options);
    const workerId = `worker:${OriginalWorker.name}:${scriptURL}:${Date.now()}`;
    const epoch = auditor.registerWorker(workerId, { scriptURL: String(scriptURL) });
    Object.defineProperty(worker, '__auditWorkerId', { value: workerId });
    Object.defineProperty(worker, '__auditEpoch', { value: epoch });
    const originalTerminate = worker.terminate.bind(worker);
    worker.terminate = () => {
      auditor.terminateWorker(workerId);
      return originalTerminate();
    };
    return worker;
  }
  AuditedWorker.prototype = OriginalWorker.prototype;
  globalScope.Worker = AuditedWorker;
  globalScope.__workerAuditWrapped = true;
  return () => {
    globalScope.Worker = OriginalWorker;
    delete globalScope.__workerAuditWrapped;
  };
}
