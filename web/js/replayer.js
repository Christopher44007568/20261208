import { EVENT_META, clock, eventMeta } from "./model.js";

export class ReplayBranchError extends Error {
  constructor(code, message) {
    super(message);
    this.name = "ReplayBranchError";
    this.code = code;
  }
}

export class Replayer {
  constructor(scene, callbacks = {}) {
    this.scene = scene;
    this.callbacks = callbacks;
    this.trace = null;
    this.events = [];
    this.baseState = null;
    this.nextIndex = 0;
    this.currentIndex = -1;
    this.running = false;
    this.active = false;
    this.timer = 0;
    this.listeners = [];
    this.reboundCount = 0;
    this.blockedSubmits = 0;
    this.sensitiveSkipped = 0;
    this.lastBinding = null;
    this.lastStop = null;
    this.speed = 1;
    this.guards = {
      error: (event) => this.fail(this.currentIndex < 0 ? 0 : this.currentIndex, event.error || new Error(event.message), "runtime-error"),
      rejection: (event) => this.fail(this.currentIndex < 0 ? 0 : this.currentIndex, event.reason, "unhandled-rejection"),
      submit: (event) => this.guardSubmit(event),
    };
  }

  prepare(trace, options = {}) {
    this.release({ keepNode: true });
    this.scene.clearReplayVisuals();
    this.trace = trace;
    this.events = Array.isArray(trace?.events) ? trace.events : [];
    this.nextIndex = Math.max(0, Number(options.startEvent) || 0);
    this.currentIndex = this.nextIndex - 1;
    this.baseState = options.baseState || trace?.checkpoints?.[0]?.state || this.scene.snapshot();
    this.reboundCount = 0;
    this.blockedSubmits = 0;
    this.sensitiveSkipped = 0;
    this.lastBinding = null;
    this.scene.restore(this.baseState);
    this.callbacks.onReset?.({ nextIndex: this.nextIndex, total: this.events.length });
    this.callbacks.onBind?.({ strategy: "waiting", target: "—", rebound: 0 });
    this.emitDebug();
  }

  setSpeed(speed) {
    this.speed = Math.max(0.25, Number(speed) || 1);
  }

  play() {
    if (!this.events.length || this.nextIndex >= this.events.length) return false;
    this.activate();
    this.running = true;
    this.callbacks.onState?.("playing");
    this.scheduleNext();
    return true;
  }

  pause() {
    if (!this.active) return;
    this.running = false;
    this.clearTimer();
    this.callbacks.onState?.("paused");
    this.emitDebug();
  }

  step() {
    if (!this.events.length) return false;
    this.activate();
    this.running = false;
    this.clearTimer();
    const applied = this.applyOne(true);
    if (applied && this.nextIndex >= this.events.length) {
      this.finish();
    } else if (applied) {
      this.callbacks.onState?.("stepped");
    }
    this.emitDebug();
    return applied;
  }

  seek(position) {
    if (!this.events.length) return false;
    this.activate();
    this.running = false;
    this.clearTimer();
    const target = Math.max(0, Math.min(this.events.length, Number(position) || 0));
    this.nextIndex = 0;
    this.currentIndex = -1;
    this.scene.restore(this.baseState);
    for (let index = 0; index < target; index += 1) {
      if (!this.applyOne(true, false)) return false;
    }
    if (target > 0) {
      this.notifyNode(this.events[target - 1], target - 1, this.lastBinding, true);
    }
    this.callbacks.onState?.(target >= this.events.length ? "completed" : "seeking");
    this.emitDebug();
    return true;
  }

  applyOne(silent = false, emit = true) {
    if (this.nextIndex >= this.events.length) return false;
    const index = this.nextIndex;
    const event = this.events[index];
    try {
      const binding = this.applyEvent(event, index);
      this.currentIndex = index;
      this.nextIndex = index + 1;
      this.lastBinding = binding;
      if (emit) this.notifyNode(event, index, binding, silent);
      return true;
    } catch (error) {
      this.fail(index, error, "event-branch");
      return false;
    }
  }

  applyEvent(event, index) {
    if (!event?.type || !Object.hasOwn(EVENT_META, event.type)) {
      throw new ReplayBranchError("unknown-event", `未知事件类型：${event.type}`);
    }
    if (event.type !== "scroll" && event.type !== "system" && event.targetId) {
      const binding = this.scene.resolveTarget(event);
      if (!binding.element) {
        throw new ReplayBranchError("target-unresolved", `目标 ${event.targetId || event.targetKey} 无法重新绑定`);
      }
      if (binding.rebound) {
        this.reboundCount += 1;
        this.callbacks.onBind?.({
          strategy: binding.strategy,
          target: event.targetLabel || event.targetId,
          rebound: this.reboundCount,
        });
      }
      this.scene.highlight(binding.element);
      this.lastBinding = {
        strategy: binding.strategy,
        target: event.targetLabel || event.targetId,
        rebound: this.reboundCount,
      };

      if (event.type === "keyboard" && event.sensitive) {
        this.sensitiveSkipped += 1;
        this.scene.applyKeyboard(event);
        return binding;
      }
    } else {
      this.lastBinding = { strategy: "surface", target: "画布 / 工作区", rebound: this.reboundCount };
      this.callbacks.onBind?.(this.lastBinding);
    }

    if (index >= 0 && (event.type === "pointerdown" || event.type === "pointerup" || event.type === "pointermove" || event.type === "click")) {
      this.scene.showCursor(event.x, event.y);
    }

    if (event.type === "click") {
      if (event.targetId === "submit-order") {
        this.blockedSubmits += 1;
        this.callbacks.onBlocked?.(this.blockedSubmits, event);
        return this.lastBinding || { strategy: "submit-guard", target: event.targetLabel, rebound: this.reboundCount };
      }
      this.scene.restore(event.stateAfter, { scroll: false });
      return this.lastBinding;
    }

    if (event.type === "keyboard") {
      if (!event.sensitive) this.scene.restore(event.stateAfter, { scroll: false });
      return this.lastBinding;
    }

    if (event.type === "scroll") {
      this.scene.scroll.scrollTop = Math.max(0, Number(event.scrollTop) || 0);
      this.scene.scroll.scrollLeft = Math.max(0, Number(event.scrollLeft) || 0);
      this.scene.updateScrollReadout();
      return { strategy: "surface", target: "可滚动工作区", rebound: this.reboundCount };
    }

    if (event.type === "overlay") {
      this.scene.setOverlay(Boolean(event.overlayVisible), { focus: false });
      return this.lastBinding;
    }

    if (event.type === "layout" || event.type === "target" || event.type === "system") {
      if (event.stateAfter) this.scene.restore(event.stateAfter, { scroll: false });
      return this.lastBinding || { strategy: "stable-id", target: event.targetLabel || "场景", rebound: this.reboundCount };
    }

    return this.lastBinding;
  }

  notifyNode(event, index, binding, silent) {
    const meta = eventMeta(event.type);
    this.callbacks.onNode?.({
      event,
      index,
      total: this.events.length,
      node: index + 1,
      typeLabel: meta.label,
      time: clock(event.ts),
      binding,
      reboundCount: this.reboundCount,
      blockedSubmits: this.blockedSubmits,
      sensitiveSkipped: this.sensitiveSkipped,
      silent: Boolean(silent),
    });
  }

  scheduleNext() {
    this.clearTimer();
    if (!this.running) return;
    if (this.nextIndex >= this.events.length) {
      this.finish();
      return;
    }
    const delay = 210 / this.speed;
    this.timer = setTimeout(() => {
      this.timer = 0;
      this.emitDebug();
      if (!this.running) return;
      if (!this.applyOne(false, true)) return;
      if (this.nextIndex >= this.events.length) this.finish();
      else this.scheduleNext();
    }, delay);
    this.emitDebug();
  }

  activate() {
    if (this.active) return;
    this.active = true;
    window.addEventListener("error", this.guards.error, true);
    window.addEventListener("unhandledrejection", this.guards.rejection, true);
    document.addEventListener("submit", this.guards.submit, true);
    this.listeners = [
      { target: window, type: "error", handler: this.guards.error },
      { target: window, type: "unhandledrejection", handler: this.guards.rejection },
      { target: document, type: "submit", handler: this.guards.submit },
    ];
    this.callbacks.onState?.("active");
    this.emitDebug();
  }

  guardSubmit(event) {
    if (!this.active) return;
    event.preventDefault();
    event.stopImmediatePropagation();
    this.blockedSubmits += 1;
    this.callbacks.onBlocked?.(this.blockedSubmits, null);
    this.callbacks.onGuard?.("提交已被沙箱拦截");
  }

  blockSubmitsForUI() {
    this.blockedSubmits += 1;
    this.callbacks.onBlocked?.(this.blockedSubmits, null);
  }

  fail(index, error, source = "event-branch") {
    const node = Math.max(1, Number(index) + 1);
    this.running = false;
    this.clearTimer();
    this.release();
    this.lastStop = {
      status: "error",
      node,
      index: Math.max(0, Number(index) || 0),
      reason: error?.message || "未知分支异常",
      source,
      errorName: error?.name || "Error",
    };
    this.callbacks.onStop?.(this.lastStop);
    this.emitDebug();
  }

  finish() {
    this.running = false;
    this.clearTimer();
    this.release();
    this.lastStop = {
      status: "complete",
      node: this.events.length,
      index: Math.max(0, this.events.length - 1),
      reason: "全部节点已安全执行，真实提交保持 0 次。",
      source: "complete",
    };
    this.callbacks.onStop?.(this.lastStop);
    this.callbacks.onState?.("completed");
    this.emitDebug();
  }

  stop(reason = "用户停止重放") {
    const hadActive = this.active || this.running;
    this.running = false;
    this.clearTimer();
    this.release();
    if (hadActive) {
      this.lastStop = {
        status: "stopped",
        node: this.currentIndex >= 0 ? this.currentIndex + 1 : 0,
        index: this.currentIndex,
        reason,
        source: "user",
      };
      this.callbacks.onStop?.(this.lastStop);
      this.callbacks.onState?.("stopped");
    }
    this.emitDebug();
  }

  clearTimer() {
    if (this.timer) {
      clearTimeout(this.timer);
      this.timer = 0;
    }
  }

  release(options = {}) {
    this.running = false;
    this.clearTimer();
    for (const { target, type, handler } of this.listeners) {
      target.removeEventListener(type, handler, true);
    }
    this.listeners = [];
    this.active = false;
    if (!options.keepNode) this.scene.clearReplayVisuals();
    this.emitDebug();
  }

  getDebugState() {
    return {
      listeners: this.listeners.length,
      timers: this.timer ? 1 : 0,
      mode: this.active ? (this.running ? "PLAY" : "PAUSE") : "OFF",
      blockedSubmits: this.blockedSubmits,
      rebinds: this.reboundCount,
    };
  }

  emitDebug() {
    this.callbacks.onDebug?.(this.getDebugState());
  }
}
