// Native engine: real CSS container queries drive the layout, while a
// SizeObserver keeps the JS state in sync with the same width bands the
// fallback engine uses. The measured state and listener callbacks are
// identical between the two engines, only the layout mechanism differs.

import { BREAKPOINTS, bandForWidth, columnsForBand } from "../breakpoints.js";

const STYLE_ID = "cq-lab-native-rules";

export class NativeEngine {
  constructor({ sizeObserver, document: doc }) {
    this.sizeObserver = sizeObserver;
    this.doc = doc;
    this.name = "native";
    this.containers = new Map();
    this._ensureStylesheet();
  }

  _ensureStylesheet() {
    if (!this.doc || typeof this.doc.createElement !== "function") {
      return;
    }
    if (this.doc.getElementById(STYLE_ID)) {
      return;
    }
    const style = this.doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = buildContainerCSS();
    this.doc.head.appendChild(style);
  }

  subscribe(element, listener) {
    let entry = this.containers.get(element);
    const isNew = !entry;
    if (isNew) {
      entry = { state: null, listeners: new Set(), off: null };
      this.containers.set(element, entry);

      // Establish a real query container.
      element.setAttribute("data-cq-engine", "native");
      element.classList.add("cq-container");
      element.style.containerType = "inline-size";

      entry.off = this.sizeObserver.observe(element, ({ width }) => {
        this._recompute(element, width);
      });
    }

    entry.listeners.add(listener);
    if (isNew) {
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

function buildContainerCSS() {
  const bands = BREAKPOINTS.filter((bp) => Number.isFinite(bp.maxWidth));
  let css = "";
  for (const bp of bands) {
    css += `@container (max-width: ${bp.maxWidth - 1}px) {
  .cq-container[data-cq-engine="native"][data-cq-band="${bp.name}"] { --cq-columns: ${columnsForBand(bp.name)}; }
}`;
  }
  css += `@container (min-width: ${bands[bands.length - 1].maxWidth}px) {
  .cq-container[data-cq-engine="native"] { --cq-columns: ${columnsForBand("wide")}; }
}`;
  return css;
}
