// Tracks Worker lifetimes as monotonically increasing epochs.
// Once a Worker is terminated, events carrying an older epoch are stale and
// must never enter the current audit record.

export class WorkerEpochManager {
  constructor() {
    this.#epochs = new Map();
    this.#counter = 0;
  }

  #epochs;
  #counter;

  register(workerId) {
    if (typeof workerId !== 'string' || workerId.length === 0) {
      throw new TypeError('workerId must be a non-empty string');
    }
    this.#counter += 1;
    const epoch = this.#counter;
    this.#epochs.set(workerId, { epoch, terminated: false, terminatedAt: null });
    return epoch;
  }

  terminate(workerId, now = Date.now()) {
    const entry = this.#epochs.get(workerId);
    if (!entry) {
      return null;
    }
    entry.terminated = true;
    entry.terminatedAt = now;
    return entry.epoch;
  }

  getEpoch(workerId) {
    return this.#epochs.get(workerId)?.epoch ?? null;
  }

  isTerminated(workerId) {
    return this.#epochs.get(workerId)?.terminated ?? false;
  }

  // True when the epoch belongs to a currently-live Worker generation.
  isCurrent(workerId, epoch) {
    const entry = this.#epochs.get(workerId);
    if (!entry) {
      return false;
    }
    return entry.epoch === epoch && !entry.terminated;
  }

  // Unknown worker means the dependency (worker-create event) has not been
  // observed yet; importers route such records to the recoverable queue.
  isKnown(workerId) {
    return this.#epochs.has(workerId);
  }

  importState(entry) {
    if (!entry || typeof entry.epoch !== 'number') {
      return false;
    }
    this.#counter = Math.max(this.#counter, entry.epoch);
    this.#epochs.set(entry.workerId, {
      epoch: entry.epoch,
      terminated: entry.terminated === true,
      terminatedAt: entry.terminatedAt ?? null,
    });
    return true;
  }

  snapshot() {
    return Array.from(this.#epochs, ([workerId, entry]) => ({ workerId, ...entry }));
  }
}
