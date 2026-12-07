// TransitionOrchestrator coordinates staged parameter transitions.
//
// Invariants:
//   - Rapid drags are coalesced: only the latest target per parameter is
//     kept, so the engine converges once to the final value.
//   - Every staged entry records its owner (active source id); entries
//     belonging to a previous owner are dropped, never applied.
//   - Pause stops automation; resume starts again from current values.
//   - Source switch cancels old-source automation and resets parameters,
//     so old parameter automation never enters the new source.
export class TransitionOrchestrator {
  constructor(engine, options = {}) {
    this.engine = engine;
    this.coalesceWindowMs = options.coalesceWindowMs ?? 40;
    this.owner = null;
    this.paused = false;
    this.epoch = 0;
    this.staged = new Map();
    this.flushTimer = null;
    this.onStagedChange = options.onStagedChange ?? (() => {});
  }

  setOwner(owner) {
    this.owner = owner;
  }

  // Stage a transition target. Rapid repeated calls replace the pending
  // entry instead of queuing intermediate drag values.
  request(parameter, value, owner = this.owner) {
    this.epoch += 1;
    this.staged.set(parameter, {
      parameter,
      value,
      owner,
      epoch: this.epoch,
      stagedAt: Date.now(),
    });
    this.onStagedChange(this.snapshot());
    this._scheduleFlush();
  }

  getStaged(parameter) {
    return this.staged.get(parameter) ?? null;
  }

  snapshot() {
    return [...this.staged.values()].map((entry) => ({ ...entry }));
  }

  pause() {
    this.paused = true;
    this._clearTimer();
    // Mark pending entries paused; their owner is retained for auditing.
    for (const entry of this.staged.values()) entry.paused = true;
    this.onStagedChange(this.snapshot());
    this.engine.pause();
  }

  async resume() {
    this.paused = false;
    this._dropForeignEntries();
    this.onStagedChange(this.snapshot());
    await this.engine.resume();
    if (this.staged.size > 0) this._scheduleFlush(0);
  }

  // Switching owners invalidates every staged entry from the old owner
  // and cancels the engine's old-source automation.
  async switchOwner(newOwner, defaults) {
    this.epoch += 1;
    this._clearTimer();
    this.staged.clear();
    await this.engine.switchSource(newOwner);
    if (defaults) this.engine.resetToDefaults(defaults);
    this.owner = newOwner;
    this.onStagedChange(this.snapshot());
  }

  _scheduleFlush(delay = this.coalesceWindowMs) {
    if (this.paused) return;
    this._clearTimer();
    this.flushTimer = setTimeout(() => {
      this.flushTimer = null;
      this._flush();
    }, delay);
  }

  _flush() {
    if (this.paused) return;
    this._dropForeignEntries();
    for (const entry of this.staged.values()) {
      this.engine.setTarget(entry.parameter, entry.value);
    }
    this.staged.clear();
    this.onStagedChange(this.snapshot());
  }

  // Entries whose owner no longer matches the active source must never
  // drive the engine; they are discarded with their ownership recorded.
  _dropForeignEntries() {
    for (const [parameter, entry] of this.staged) {
      if (entry.owner !== this.owner) {
        this.staged.delete(parameter);
      }
    }
  }

  _clearTimer() {
    if (this.flushTimer !== null) {
      clearTimeout(this.flushTimer);
      this.flushTimer = null;
    }
  }
}
