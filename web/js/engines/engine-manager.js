// EngineManager owns the active query engine and migrates every
// subscription when the implementation is switched. The same SizeObserver
// backs both engines, so toggling back to native never creates a duplicate
// ResizeObserver subscription.

import { FallbackEngine } from "./fallback-engine.js";
import { NativeEngine } from "./native-engine.js";

export class EngineManager {
  constructor({ sizeObserver, document: doc }) {
    this.sizeObserver = sizeObserver;
    this.doc = doc;
    // element -> Map<listener, unsubscribeFn>
    this.registrations = new Map();
    // element -> Set<listener>, retained independently of engine lifecycle
    // so switching implementations can re-register every listener.
    this.listenerIndex = new Map();
    this.engine = null;
    this.engineName = null;
    this.switchLog = [];
  }

  useEngine(name) {
    if (name === this.engineName) {
      return { switched: false, engine: name };
    }
    const previous = this.engineName;

    // Tear down the old engine. Each stored unsubscribe releases exactly
    // one engine-level subscription; the shared observer then drops the
    // element only when its ref count reaches zero.
    if (this.engine) {
      const teardown = [];
      for (const [element, map] of this.registrations) {
        teardown.push([element, new Map(map)]);
        map.clear();
      }
      for (const [, snapshot] of teardown) {
        for (const off of snapshot.values()) {
          off();
        }
      }
      this.engine.destroy();
    }

    this.engineName = name;
    this.engine =
      name === "native"
        ? new NativeEngine({ sizeObserver: this.sizeObserver, document: this.doc })
        : new FallbackEngine({ sizeObserver: this.sizeObserver, document: this.doc });

    // Re-register every existing subscription on the new engine.
    const pending = [];
    for (const [element, map] of this.registrations) {
      pending.push([element, map]);
    }
    for (const [element, map] of pending) {
      for (const listener of this.listenerIndex.get(element) ?? []) {
        map.set(listener, this.engine.subscribe(element, listener));
      }
    }

    this.switchLog.push({ from: previous, to: name, at: Date.now() });
    return { switched: true, engine: name, from: previous };
  }

  subscribe(element, listener) {
    if (!this.engine) {
      throw new Error("EngineManager.useEngine must be called before subscribe");
    }
    let map = this.registrations.get(element);
    if (!map) {
      map = new Map();
      this.registrations.set(element, map);
    }
    if (map.has(listener)) {
      // Idempotent: never double-subscribe the same listener.
      return () => this.unsubscribe(element, listener);
    }
    let index = this.listenerIndex.get(element);
    if (!index) {
      index = new Set();
      this.listenerIndex.set(element, index);
    }
    index.add(listener);
    const off = this.engine.subscribe(element, listener);
    map.set(listener, off);

    let active = true;
    return () => {
      if (!active) {
        return;
      }
      active = false;
      this.unsubscribe(element, listener);
    };
  }

  unsubscribe(element, listener) {
    this.listenerIndex.get(element)?.delete(listener);
    if (this.listenerIndex.get(element)?.size === 0) {
      this.listenerIndex.delete(element);
    }
    const map = this.registrations.get(element);
    if (!map) {
      return;
    }
    const off = map.get(listener);
    if (off) {
      off();
      map.delete(listener);
    }
    if (map.size === 0) {
      this.registrations.delete(element);
      element.style.containerType = "";
      element.removeAttribute("data-cq-engine");
      element.removeAttribute("data-cq-band");
      element.classList?.remove("cq-container");
    }
  }

  getState(element) {
    return this.engine?.getState(element) ?? null;
  }

  simulateResize(element, width, height) {
    this.sizeObserver.simulateResize(element, width, height);
  }

  stats() {
    return {
      engine: this.engineName,
      containers: this.registrations.size,
      switchCount: this.switchLog.length,
      sharedSubscribers: this.sizeObserver.shared.subscriberCount(),
      sharedObservedElements: this.sizeObserver.shared.observedElementCount(),
      switchLog: [...this.switchLog],
    };
  }

  destroy() {
    this.engine?.destroy();
    this.registrations.clear();
    this.listenerIndex.clear();
  }
}
