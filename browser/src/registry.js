// Reference-counted registry of physical event listeners.
// A physical listener is (target, event, listener, capture). Several component
// instances may attach the same shared listener: it stays attached until the
// last owner removes it, so listeners still used by other instances survive.

function compositeKey(record) {
  return [
    record.targetType,
    record.targetId ?? 'unknown-target',
    record.eventType,
    record.listenerKey,
    record.capture === true ? 'capture' : 'bubble',
  ].join('::');
}

export class RefRegistry {
  constructor() {
    this.#listeners = new Map();
  }

  #listeners;

  // Returns true when this owner is newly attached (ref count increased from
  // zero for this owner), false when the owner already held the listener.
  add(record) {
    const key = compositeKey(record);
    let entry = this.#listeners.get(key);
    if (!entry) {
      entry = {
        key,
        record: { ...record },
        owners: new Map(),
        createdAt: record.timestamp ?? Date.now(),
      };
      this.#listeners.set(key, entry);
    }
    const ownerId = record.instanceId;
    const alreadyOwned = entry.owners.has(ownerId);
    entry.owners.set(ownerId, {
      taskId: record.taskId,
      unloadPhase: record.unloadPhase ?? 'default',
      location: record.location,
      attachedAt: record.timestamp ?? Date.now(),
    });
    return !alreadyOwned;
  }

  // Removes one owner. `fullyReleased` is true only when no owner remains,
  // i.e. the physical listener can actually be detached.
  remove(record) {
    const key = compositeKey(record);
    const entry = this.#listeners.get(key);
    if (!entry) {
      return { existed: false, fullyReleased: true, remaining: 0 };
    }
    entry.owners.delete(record.instanceId);
    const remaining = entry.owners.size;
    if (remaining === 0) {
      this.#listeners.delete(key);
    }
    return { existed: true, fullyReleased: remaining === 0, remaining };
  }

  get(record) {
    return this.#listeners.get(compositeKey(record)) ?? null;
  }

  has(record) {
    return this.#listeners.has(compositeKey(record));
  }

  activeCount() {
    return this.#listeners.size;
  }

  // Physical listeners still held by any owner other than the given instance.
  retainedByOthers(record) {
    const entry = this.get(record);
    if (!entry) {
      return false;
    }
    for (const ownerId of entry.owners.keys()) {
      if (ownerId !== record.instanceId) {
        return true;
      }
    }
    return false;
  }

  all() {
    return Array.from(this.#listeners.values()).map((entry) => ({
      ...entry,
      owners: Array.from(entry.owners, ([instanceId, owner]) => ({ instanceId, ...owner })),
    }));
  }

  // Re-runs reset the state of one task's instances without touching other
  // tasks' ownership, so shared listeners owned by other tasks are retained.
  purgeTaskOwners(taskId) {
    const removedKeys = [];
    for (const [key, entry] of this.#listeners) {
      for (const [instanceId, owner] of entry.owners) {
        if (owner.taskId === taskId) {
          entry.owners.delete(instanceId);
        }
      }
      if (entry.owners.size === 0) {
        this.#listeners.delete(key);
        removedKeys.push(key);
      }
    }
    return removedKeys;
  }
}
