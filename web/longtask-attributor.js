/**
 * 前端长任务归因器 (Long Task Attributor)
 *
 * Records the user interaction, route and component marker at the start of a
 * long task, splits the task into viewable phases, and reports attribution
 * data to the versioned Go response service.
 *
 * Key guarantees:
 *  - Pausing sampling stops new samples; late "old" events are dropped and
 *    never written into the current session.
 *  - Switching session creates a new identity; events tagged with an old
 *    session/epoch never enter the current attribution.
 *  - A real zero-duration phase is reported as 0 and displayed separately
 *    from a phase that was never sampled (uncollected).
 *  - Cancelling a task runs teardown: temporary handles are cleared and
 *    listeners/observers are detached.
 *  - Repeating the same kind of action stays "unconfirmed" until the commit
 *    receipt arrives from the server.
 */

export const SCHEMA_VERSION = "v1";

/** Marker for a phase that was never sampled (distinct from a real 0ms). */
export const UNCOLLECTED = null;

let nextId = 1;
function localId(prefix) {
  return `${prefix}-${nextId++}`;
}

/**
 * Format a phase duration for display. A real zero duration renders as "0ms";
 * an un-sampled phase renders as the uncollected label instead of 0.
 */
export function formatPhaseDuration(phase, uncollectedLabel = "未采集") {
  if (!phase || phase.durationMs === UNCOLLECTED) return uncollectedLabel;
  return `${phase.durationMs}ms`;
}

export class LongTaskAttributor {
  /**
   * @param {object} opts
   * @param {string} [opts.sessionId] initial session identity
   * @param {(report: object) => Promise<{receiptId: string}>} [opts.transport]
   *        uploader used by commit(); defaults to fetch against the Go service
   * @param {() => number} [opts.now] clock, injectable for tests
   */
  constructor({ sessionId, transport, now } = {}) {
    this._now = now || (() => Date.now());
    this._transport =
      transport ||
      ((report) =>
        fetch(`/api/${SCHEMA_VERSION}/attribution`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(report),
        }).then((res) => {
          if (!res.ok) throw new Error(`attribution upload failed: ${res.status}`);
          return res.json();
        }));

    this._epoch = 0;
    this._sessionId = sessionId || localId("session");
    this._sessions = new Map(); // sessionId -> archived session record
    this._tasks = new Map(); // taskId -> task
    this._paused = false;

    // Teardown registries: temporary handles and listeners/observers that
    // must be released when a task is cancelled or the attributor closes.
    this._tempHandles = new Map(); // taskId -> Set<{clear: () => void}>
    this._listeners = new Map(); // taskId -> Set<{detach: () => void}>

    // Commit receipts: actionKey -> { actionId, status: "pending" | "confirmed" }
    this._actions = new Map();

    this._openSession();
  }

  get sessionId() {
    return this._sessionId;
  }

  get paused() {
    return this._paused;
  }

  _openSession() {
    this._sessions.set(this._sessionId, {
      sessionId: this._sessionId,
      epoch: this._epoch,
      openedAt: this._now(),
      events: [],
    });
  }

  _currentSession() {
    return this._sessions.get(this._sessionId);
  }

  /**
   * Begin a long task. Records the interaction start point, the route and
   * the component marker so the task can be attributed later.
   */
  beginTask({ interaction, route, component, name } = {}) {
    const task = {
      id: localId("task"),
      name: name || interaction || "long-task",
      sessionId: this._sessionId,
      epoch: this._epoch,
      markers: {
        interaction: interaction || null,
        route: route || null,
        component: component || null,
      },
      startedAt: this._now(),
      endedAt: null,
      status: "running",
      phases: [],
      _openPhase: null,
    };
    this._tasks.set(task.id, task);
    this._tempHandles.set(task.id, new Set());
    this._listeners.set(task.id, new Set());
    return task.id;
  }

  /** Start a named phase inside a task (phases are viewable segments). */
  beginPhase(taskId, phaseName) {
    const task = this._tasks.get(taskId);
    if (!task || task.status !== "running") return null;
    if (task._openPhase) this.endPhase(taskId);
    const phase = {
      name: phaseName,
      startedAt: this._now(),
      durationMs: UNCOLLECTED,
    };
    task.phases.push(phase);
    task._openPhase = phase;
    return phase;
  }

  /** Close the open phase. A phase closed in the same tick records a real 0. */
  endPhase(taskId) {
    const task = this._tasks.get(taskId);
    if (!task || !task._openPhase) return;
    const phase = task._openPhase;
    phase.durationMs = Math.max(0, this._now() - phase.startedAt);
    task._openPhase = null;
  }

  /**
   * Record a sampled event into the current session. Events that belong to
   * an old session/epoch, or that arrive while sampling is paused, are
   * dropped and never written into the current attribution.
   */
  sample(event) {
    if (this._paused) return false; // user paused: stop new sampling
    if (!event) return false;
    const eventSession = event.sessionId ?? this._sessionId;
    const eventEpoch = event.epoch ?? this._epoch;
    if (eventSession !== this._sessionId || eventEpoch !== this._epoch) {
      return false; // stale event from an old identity
    }
    this._currentSession().events.push({
      type: event.type || "sample",
      at: this._now(),
      taskId: event.taskId || null,
      data: event.data ?? null,
    });
    return true;
  }

  /** Pause sampling: no new samples are accepted after this call. */
  pause() {
    this._paused = true;
  }

  /** Resume sampling for the current session identity. */
  resume() {
    this._paused = false;
  }

  /**
   * Switch to a fresh session identity. The old session is archived; events
   * still tagged with the old identity can no longer enter the current
   * attribution.
   */
  switchSession() {
    this._epoch += 1;
    this._sessionId = localId("session");
    this._paused = false;
    this._openSession();
    return this._sessionId;
  }

  /**
   * Register a temporary handle (timer, observer, subscription) against a
   * task. `handle` must expose clear()/disconnect()/unsubscribe() or be a
   * function that performs the cleanup.
   */
  addTempHandle(taskId, handle) {
    const set = this._tempHandles.get(taskId);
    if (!set) return;
    set.add({
      clear: () => {
        if (typeof handle === "function") handle();
        else if (handle.clear) handle.clear();
        else if (handle.disconnect) handle.disconnect();
        else if (handle.unsubscribe) handle.unsubscribe();
        else if (handle.abort) handle.abort();
      },
    });
  }

  /**
   * Attach a listener bound to a task's lifecycle. The listener is detached
   * automatically when the task is cancelled.
   */
  addListener(taskId, target, type, fn, options) {
    const set = this._listeners.get(taskId);
    if (!set) return;
    target.addEventListener(type, fn, options);
    set.add({ detach: () => target.removeEventListener(type, fn, options) });
  }

  /** Detach an observer-like object (e.g. PerformanceObserver) for a task. */
  addObserver(taskId, observer) {
    this.addTempHandle(taskId, observer);
  }

  _teardown(taskId) {
    for (const handle of this._tempHandles.get(taskId) || []) {
      try {
        handle.clear();
      } catch {
        /* teardown must not throw */
      }
    }
    this._tempHandles.delete(taskId);
    for (const listener of this._listeners.get(taskId) || []) {
      try {
        listener.detach();
      } catch {
        /* teardown must not throw */
      }
    }
    this._listeners.delete(taskId);
  }

  /**
   * Cancel a task. Runs the teardown: every temporary handle is cleared and
   * every listener/observer is detached before the task is closed out.
   */
  cancel(taskId) {
    const task = this._tasks.get(taskId);
    if (!task || task.status !== "running") return false;
    this._teardown(taskId);
    task.status = "cancelled";
    task.endedAt = this._now();
    task._openPhase = null;
    return true;
  }

  /** Finish a task normally (also tears down handles and listeners). */
  endTask(taskId) {
    const task = this._tasks.get(taskId);
    if (!task || task.status !== "running") return false;
    this.endPhase(taskId);
    this._teardown(taskId);
    task.status = "done";
    task.endedAt = this._now();
    return true;
  }

  /**
   * Perform a commit-style action. Repeating the same kind of action before
   * its receipt arrives returns the still-unconfirmed pending action instead
   * of issuing a duplicate commit.
   */
  async performAction(kind, payload) {
    const existing = this._actions.get(kind);
    if (existing && existing.status === "pending") {
      return existing; // remains unconfirmed until the receipt arrives
    }
    const action = {
      actionId: localId("action"),
      kind,
      status: "pending",
      receiptId: null,
      promise: null,
    };
    action.promise = this._transport({
      schemaVersion: SCHEMA_VERSION,
      sessionId: this._sessionId,
      epoch: this._epoch,
      type: "action",
      actionId: action.actionId,
      kind,
      payload: payload ?? null,
    })
      .then((receipt) => {
        action.status = "confirmed";
        action.receiptId = receipt.receiptId;
        return action;
      })
      .catch((err) => {
        this._actions.delete(kind);
        action.status = "failed";
        throw err;
      });
    this._actions.set(kind, action);
    await action.promise;
    return action;
  }

  /** Status of an action kind: "unconfirmed" while the receipt is pending. */
  actionStatus(kind) {
    const action = this._actions.get(kind);
    if (!action) return "none";
    return action.status === "confirmed" ? "confirmed" : "unconfirmed";
  }

  /** View of a task's phases, with uncollected phases kept distinct from 0. */
  taskView(taskId) {
    const task = this._tasks.get(taskId);
    if (!task) return null;
    return {
      id: task.id,
      name: task.name,
      status: task.status,
      markers: { ...task.markers },
      startedAt: task.startedAt,
      endedAt: task.endedAt,
      phases: task.phases.map((phase) => ({
        name: phase.name,
        durationMs: phase.durationMs, // null = uncollected, 0 = real zero
        display: formatPhaseDuration(phase),
      })),
    };
  }

  /** Build the versioned attribution report for the current session. */
  buildReport() {
    const tasks = [...this._tasks.values()]
      .filter((task) => task.sessionId === this._sessionId)
      .map((task) => this.taskView(task.id));
    return {
      schemaVersion: SCHEMA_VERSION,
      sessionId: this._sessionId,
      epoch: this._epoch,
      type: "report",
      generatedAt: this._now(),
      tasks,
      events: [...this._currentSession().events],
    };
  }

  /** Upload the current session's attribution report to the Go service. */
  commit() {
    return this._transport(this.buildReport());
  }

  /** Tear down everything (all tasks) and stop sampling. */
  close() {
    this.pause();
    for (const taskId of [...this._tasks.keys()]) this._teardown(taskId);
  }
}

export default LongTaskAttributor;
