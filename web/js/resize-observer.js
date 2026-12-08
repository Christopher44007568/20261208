// A single shared ResizeObserver with reference-counted subscriptions.
// Both query engines and the lab's nested containers go through this one
// observer, so switching implementations never leaves duplicate native
// subscriptions behind.

export class SharedResizeObserver {
  constructor(env = globalThis) {
    this.env = env;
    this.observer = null;
    this.entries = new Map(); // element -> Set<callback>
    this.nativeSupported = typeof env.ResizeObserver === "function";
  }

  _ensureObserver() {
    if (this.observer || !this.nativeSupported) {
      return;
    }
    this.observer = new this.env.ResizeObserver((events) => {
      for (const event of events) {
        this._dispatch(event.target, event.contentRect.width, event.contentRect.height);
      }
    });
  }

  subscribe(element, callback) {
    if (!element || typeof callback !== "function") {
      return () => {};
    }
    let set = this.entries.get(element);
    if (!set) {
      set = new Set();
      this.entries.set(element, set);
      this._ensureObserver();
      if (this.observer) {
        this.observer.observe(element);
      }
    }
    set.add(callback);

    let active = true;
    return () => {
      if (!active) {
        return;
      }
      active = false;
      this.unsubscribe(element, callback);
    };
  }

  unsubscribe(element, callback) {
    const set = this.entries.get(element);
    if (!set) {
      return;
    }
    set.delete(callback);
    if (set.size === 0) {
      this.entries.delete(element);
      if (this.observer) {
        this.observer.unobserve(element);
      }
    }
  }

  // Test/driver hook: simulate a size change without a real browser.
  simulateResize(element, width, height) {
    this._dispatch(element, width, height);
  }

  _dispatch(element, width, height) {
    const set = this.entries.get(element);
    if (!set) {
      return;
    }
    for (const callback of [...set]) {
      callback({ width, height, element });
    }
  }

  subscriberCount(element) {
    if (element) {
      return this.entries.get(element)?.size ?? 0;
    }
    let total = 0;
    for (const set of this.entries.values()) {
      total += set.size;
    }
    return total;
  }

  observedElementCount() {
    return this.entries.size;
  }

  disconnect() {
    if (this.observer) {
      this.observer.disconnect();
      this.observer = null;
    }
    this.entries.clear();
  }
}
