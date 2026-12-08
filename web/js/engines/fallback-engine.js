// Fallback engine: container queries are not available, so width bands are
// computed from SizeObserver measurements and applied as data attributes.

import { bandForWidth, columnsForBand } from "../breakpoints.js";

export class FallbackEngine {
  constructor({ sizeObserver, document: doc }) {
    this.sizeObserver = sizeObserver;
    this.doc = doc;
    this.name = "fallback";
    this.containers = new Map(); // element -> {state, listeners:Set, off}
  }

  subscribe(element, listener) {
    let entry = this.containers.get(element);
    const isNew = !entry;
    if (isNew) {
      entry = { state: null, listeners: new Set(), off: null };
      this.containers.set(element, entry);

      element.setAttribute("data-cq-engine", "fallback");
      element.classList.add("cq-container");

      entry.off = this.sizeObserver.observe(element, ({ width }) => {
        this._recompute(element, width);
      });
    }

    entry.listeners.add(listener);
    if (isNew) {
      // Evaluate after the listener is registered so the initial state is
      // delivered through the same callback path as later resizes.
      this._recompute(element, this.sizeObserver.widthOf(element));
    } else if (entry.state) {
      listener(entry.state);
    }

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
    const entry = this.containers.get(element);
    if (!entry) {
      return;
    }
    entry.listeners.delete(listener);
    if (entry.listeners.size > 0) {
      return;
    }
    entry.off?.();
    this.containers.delete(element);
  }

  _recompute(element, width) {
    const entry = this.containers.get(element);
    if (!entry) {
      return;
    }
    const band = bandForWidth(width);
    const next = {
      engine: this.name,
      band,
      width,
      columns: columnsForBand(band),
    };
    const prev = entry.state;
    if (prev && prev.band === next.band && prev.width === next.width) {
      return;
    }
    entry.state = next;
    element.setAttribute("data-cq-band", band);
    for (const fn of [...entry.listeners]) {
      fn(next, prev);
    }
  }

  getState(element) {
    return this.containers.get(element)?.state ?? null;
  }

  // Test/driver hook.
  simulateResize(element, width, height) {
    this.sizeObserver.simulateResize(element, width, height);
  }

  containerCount() {
    return this.containers.size;
  }

  destroy() {
    for (const element of [...this.containers.keys()]) {
      const entry = this.containers.get(element);
      for (const listener of [...entry.listeners]) {
        this.unsubscribe(element, listener);
      }
    }
  }
}
