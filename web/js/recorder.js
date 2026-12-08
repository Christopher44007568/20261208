import { makeEvent } from "./model.js";

export class Recorder {
  constructor(scene, callbacks = {}) {
    this.scene = scene;
    this.callbacks = callbacks;
    this.trace = null;
    this.recording = false;
    this.startedAt = 0;
    this.listeners = [];
    this.timers = new Set();
    this.pendingSnapshots = new Set();
    this.pendingScroll = null;
    this.scrollTimer = 0;
    this.lastPointerAt = 0;
    this.lastPointer = { x: -999, y: -999 };
    this.lastKey = { target: "", key: "", at: 0 };
    this.overlayObserver = null;
    this.overlayLast = false;
    this.board = document.getElementById("board-scroll");
    this.overlay = document.getElementById("offer-overlay");
    this.bound = {
      pointerdown: (event) => this.handlePointer("pointerdown", event),
      pointerup: (event) => this.handlePointer("pointerup", event),
      pointermove: (event) => this.handlePointerMove(event),
      click: (event) => this.handleClick(event),
      keydown: (event) => this.handleKeydown(event),
      input: (event) => this.handleInput(event),
      scroll: () => this.handleScroll(),
    };
  }

  start(trace) {
    this.stop({ flush: false, silent: true });
    this.trace = trace;
    this.startedAt = Date.now();
    this.recording = true;
    this.overlayLast = this.scene.overlay;
    this.attach();
    this.emitDebug();
  }

  attach() {
    this.add(this.board, "pointerdown", this.bound.pointerdown, { capture: true, passive: true });
    this.add(this.board, "pointerup", this.bound.pointerup, { capture: true, passive: true });
    this.add(this.board, "pointermove", this.bound.pointermove, { capture: true, passive: true });
    this.add(this.board, "click", this.bound.click, true);
    this.add(this.board, "keydown", this.bound.keydown, true);
    this.add(this.board, "input", this.bound.input, true);
    this.add(this.board, "scroll", this.bound.scroll, { passive: true });
    this.overlayObserver = new MutationObserver(() => this.handleOverlayMutation());
    this.overlayObserver.observe(this.overlay, {
      attributes: true,
      attributeFilter: ["class", "aria-hidden"],
    });
  }

  add(element, type, handler, options) {
    element.addEventListener(type, handler, options);
    this.listeners.push({ element, type, handler, options });
  }

  stop(options = {}) {
    if (options.flush !== false) this.flushPending();
    if (this.scrollTimer) {
      clearTimeout(this.scrollTimer);
      this.timers.delete(this.scrollTimer);
      this.scrollTimer = 0;
    }
    for (const timer of this.timers) clearTimeout(timer);
    this.timers.clear();
    this.pendingSnapshots.clear();
    this.pendingScroll = null;
    this.overlayObserver?.disconnect();
    this.overlayObserver = null;
    for (const { element, type, handler, options: listenerOptions } of this.listeners) {
      element.removeEventListener(type, handler, listenerOptions);
    }
    this.listeners = [];
    this.recording = false;
    if (!options.silent) this.emitDebug();
  }

  getDebugState() {
    return {
      listeners: this.listeners.length + (this.overlayObserver ? 1 : 0),
      timers: this.timers.size,
      mode: this.recording ? "REC" : "OFF",
    };
  }

  emitDebug() {
    this.callbacks.onDebug?.(this.getDebugState());
  }

  schedule(fn, delay) {
    const timer = setTimeout(() => {
      this.timers.delete(timer);
      fn();
    }, delay);
    this.timers.add(timer);
    this.emitDebug();
    return timer;
  }

  targetFor(element) {
    const target = element?.closest?.("[data-target-id]");
    if (!target) {
      return { targetId: "", targetKey: "", targetLabel: "", sensitive: false };
    }
    return {
      targetId: target.dataset.targetId || "",
      targetKey: target.dataset.semanticKey || "",
      targetLabel: target.dataset.label || "",
      sensitive: target.dataset.sensitive === "true" || Boolean(target.querySelector("[data-sensitive='true']")),
    };
  }

  coordinates(event) {
    const bounds = this.board.getBoundingClientRect();
    return {
      x: event.clientX - bounds.left + this.board.scrollLeft,
      y: event.clientY - bounds.top + this.board.scrollTop,
    };
  }

  record(raw, options = {}) {
    if (!this.recording || !this.trace) return null;
    const target = options.target || this.targetFor(options.element);
    const event = makeEvent({
      ...raw,
      ...target,
      ts: Date.now() - this.startedAt,
      stateAfter: raw.stateAfter || this.scene.snapshot(),
    }, {
      seq: this.trace.events.length + 1,
      version: this.scene.version,
    });
    this.callbacks.onEvent?.(event);
    if (options.deferSnapshot) {
      this.pendingSnapshots.add(event);
      this.schedule(() => {
        event.stateAfter = this.scene.snapshot();
        this.pendingSnapshots.delete(event);
        this.callbacks.onRefresh?.();
      }, 0);
    }
    return event;
  }

  recordCustom(raw, options = {}) {
    return this.record(raw, options);
  }

  handlePointer(type, event) {
    if (!this.recording || event.isPrimary === false) return;
    const coords = this.coordinates(event);
    this.record({
      type,
      ...coords,
      stateAfter: this.scene.snapshot(),
    }, { element: event.target });
  }

  handlePointerMove(event) {
    if (!this.recording || event.isPrimary === false) return;
    const now = performance.now();
    const coords = this.coordinates(event);
    const distance = Math.abs(coords.x - this.lastPointer.x) + Math.abs(coords.y - this.lastPointer.y);
    if (now - this.lastPointerAt < 55 || distance < 3) return;
    this.lastPointerAt = now;
    this.lastPointer = coords;
    this.record({ type: "pointermove", ...coords }, { element: event.target });
  }

  handleClick(event) {
    if (!this.recording) return;
    this.record({
      type: "click",
      ...this.coordinates(event),
      stateAfter: this.scene.snapshot(),
    }, { element: event.target });
  }

  handleKeydown(event) {
    if (!this.recording) return;
    const target = this.targetFor(event.target);
    const sensitive = target.sensitive;
    const raw = {
      type: "keyboard",
      sensitive,
      redacted: sensitive,
      stateAfter: this.scene.snapshot(),
    };
    if (!sensitive) {
      raw.key = event.key;
      raw.code = event.code;
    }
    this.lastKey = {
      target: target.targetId,
      key: sensitive ? "sensitive" : event.key,
      at: performance.now(),
    };
    this.record(raw, { element: event.target, deferSnapshot: true });
  }

  handleInput(event) {
    if (!this.recording || event.isComposing) return;
    const target = this.targetFor(event.target);
    const now = performance.now();
    const recentKey = this.lastKey.target === target.targetId && now - this.lastKey.at < 100;
    if (recentKey) return;
    const sensitive = target.sensitive;
    const raw = {
      type: "keyboard",
      sensitive,
      redacted: sensitive,
      stateAfter: this.scene.snapshot(),
    };
    if (!sensitive) {
      raw.key = typeof event.data === "string" && event.data ? event.data : "输入";
      raw.code = event.inputType || "input";
    }
    this.record(raw, { element: event.target });
  }

  handleScroll() {
    if (!this.recording) return;
    const stateAfter = this.scene.snapshot();
    this.pendingScroll = {
      type: "scroll",
      scrollTop: this.board.scrollTop,
      scrollLeft: this.board.scrollLeft,
      x: this.board.scrollLeft,
      y: this.board.scrollTop,
      stateAfter,
    };
    if (this.scrollTimer) {
      clearTimeout(this.scrollTimer);
      this.timers.delete(this.scrollTimer);
    }
    this.scrollTimer = this.schedule(() => {
      this.scrollTimer = 0;
      if (this.pendingScroll) {
        this.record(this.pendingScroll, { target: { targetId: "", targetKey: "", targetLabel: "可滚动工作区" } });
        this.pendingScroll = null;
      }
    }, 70);
  }

  handleOverlayMutation() {
    if (!this.recording) return;
    const visible = this.overlay.classList.contains("is-open");
    if (visible === this.overlayLast) return;
    this.overlayLast = visible;
    this.record({
      type: "overlay",
      overlayVisible: visible,
      targetKey: "offer-overlay",
      targetLabel: "优惠弹层",
      stateAfter: this.scene.snapshot(),
    }, {
      target: { targetId: "", targetKey: "offer-overlay", targetLabel: "优惠弹层", sensitive: false },
    });
  }

  flushPending() {
    if (this.pendingScroll) {
      this.record(this.pendingScroll, { target: { targetId: "", targetKey: "", targetLabel: "可滚动工作区" } });
      this.pendingScroll = null;
    }
    for (const event of this.pendingSnapshots) {
      event.stateAfter = this.scene.snapshot();
    }
    this.pendingSnapshots.clear();
  }
}
