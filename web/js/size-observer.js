// SizeObserver is the single measurement path used by both query engines.
// It prefers the shared ResizeObserver and falls back to a lightweight
// getBoundingClientRect poll when ResizeObserver is unavailable (older
// browsers or non-DOM test environments).

import { SharedResizeObserver } from "./resize-observer.js";

export class SizeObserver {
  constructor(env = globalThis, options = {}) {
    this.env = env;
    this.shared = options.sharedObserver || new SharedResizeObserver(env);
    this.pollInterval = options.pollInterval ?? 200;
    this.sizes = new Map(); // element -> {width, height}
    this.listeners = new Map(); // element -> Set<fn>
    this.unsubRO = new Map();
    this.pollers = new Map();
    this.pollTimer = null;
  }

  _read(element) {
    if (typeof element.getBoundingClientRect === "function") {
      const rect = element.getBoundingClientRect();
      return { width: rect.width, height: rect.height };
    }
    // Minimal fake-DOM support used by the Node test harness.
    return {
      width: Number(element.clientWidth) || 0,
      height: Number(element.clientHeight) || 0,
    };
  }

  observe(element, listener) {
    let set = this.listeners.get(element);
    if (!set) {
      set = new Set();
      this.listeners.set(element, set);
      this.sizes.set(element, this._read(element));
      this._start(element);
    }
    set.add(listener);

    let active = true;
    return () => {
      if (!active) {
        return;
      }
      active = false;
      this.unobserve(element, listener);
    };
  }

  _start(element) {
    if (this.shared.nativeSupported) {
      const off = this.shared.subscribe(element, ({ width, height }) =>
        this._onSize(element, width, height),
      );
      this.unsubRO.set(element, off);
    } else {
      this._startPolling();
    }
  }

  _startPolling() {
    if (this.pollTimer || typeof this.env.setInterval !== "function") {
      return;
    }
    const tick = () => {
      for (const element of this.listeners.keys()) {
        const next = this._read(element);
        const prev = this.sizes.get(element);
        if (!prev || prev.width !== next.width || prev.height !== next.height) {
          this._onSize(element, next.width, next.height);
        }
      }
    };
    this.pollTimer = this.env.setInterval(tick, this.pollInterval);
  }

  _onSize(element, width, height) {
    const prev = this.sizes.get(element);
    if (prev && prev.width === width && prev.height === height) {
      return;
    }
    this.sizes.set(element, { width, height });
    const set = this.listeners.get(element);
    if (!set) {
      return;
    }
    for (const listener of [...set]) {
      listener({ width, height, element, prev });
    }
  }

  unobserve(element, listener) {
    const set = this.listeners.get(element);
    if (!set) {
      return;
    }
    set.delete(listener);
    if (set.size > 0) {
      return;
    }
    this.listeners.delete(element);
    this.sizes.delete(element);
    const off = this.unsubRO.get(element);
    if (off) {
      off();
      this.unsubRO.delete(element);
    }
  }

  // Driver/test hook to push a size change through the same code path.
  simulateResize(element, width, height) {
    if (this.shared.nativeSupported) {
      this.shared.simulateResize(element, width, height);
    } else {
      this._onSize(element, width, height);
    }
  }

  widthOf(element) {
    return this.sizes.get(element)?.width ?? this._read(element).width;
  }

  listenerCount(element) {
    return this.listeners.get(element)?.size ?? 0;
  }

  destroy() {
    for (const element of [...this.listeners.keys()]) {
      const set = this.listeners.get(element);
      for (const listener of [...set]) {
        this.unobserve(element, listener);
      }
    }
    if (this.pollTimer && typeof this.env.clearInterval === "function") {
      this.env.clearInterval(this.pollTimer);
      this.pollTimer = null;
    }
  }
}
