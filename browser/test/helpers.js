import { SCHEMA_VERSION, RecordKind, TargetType } from '../src/schema.js';

let seq = 0;

export function makeRecord(overrides = {}) {
  seq += 1;
  return {
    schemaVersion: SCHEMA_VERSION,
    kind: RecordKind.REGISTER,
    taskId: overrides.taskId ?? 'task-1',
    instanceId: overrides.instanceId ?? 'instance-1',
    unloadPhase: overrides.unloadPhase ?? 'unmount',
    targetType: overrides.targetType ?? TargetType.ELEMENT,
    targetId: overrides.targetId ?? 'btn-1',
    eventType: overrides.eventType ?? 'click',
    listenerKey: overrides.listenerKey ?? `fn:${seq}`,
    capture: overrides.capture ?? false,
    location: overrides.location ?? {
      file: 'src/Button.js',
      line: 12,
      column: 5,
      function: 'mount',
    },
    ...overrides,
  };
}

export class FakeEventTarget {
  constructor() {
    this.listeners = new Map();
  }

  addEventListener(type, fn) {
    const set = this.listeners.get(type) ?? new Set();
    set.add(fn);
    this.listeners.set(type, set);
  }

  removeEventListener(type, fn) {
    this.listeners.get(type)?.delete(fn);
  }

  dispatch(type, event = {}) {
    for (const fn of this.listeners.get(type) ?? []) {
      fn.call(this, event);
    }
  }
}
