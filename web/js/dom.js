// Browser glue layer: collects shift signals, owns the non-interactive
// measurement overlay, and maps pure attribution logic onto live DOM nodes.

import {
  VERSION,
  SOURCES,
  SOURCE_COLORS,
  SessionManager,
  buildRecord,
  classifyShift,
  filterRecords,
  findAttributionContainer,
  isHiddenEntry,
  recordFingerprint,
  rectArea,
} from './core.js';

const OVERLAY_ID = 'shift-attributor-overlay';

export class ShiftAttributor {
  constructor(options = {}) {
    this.doc = options.document ?? (typeof document !== 'undefined' ? document : null);
    this.win = options.window ?? (typeof window !== 'undefined' ? window : null);
    this.version = options.version ?? VERSION;
    this.target = options.target ?? (this.doc ? this.doc.body : null);
    this.activeSources = new Set(options.sources ?? ['all']);
    this.sessionManager = new SessionManager(this.version);
    this.records = [];
    this.listeners = new Map();
    this.elementIds = new WeakMap();
    this.elementSeq = 0;
    this.signals = {
      imageLoads: [],
      fontLoads: [],
      asyncMutations: [],
      interactions: [],
    };
    this.running = false;
    this.host = null;
    this.boxLayer = null;
    this.observer = null;
    this.mutationObserver = null;
    this.rafHandle = null;
    this.lastSnapshots = new Map();
  }

  on(eventName, callback) {
    if (!this.listeners.has(eventName)) this.listeners.set(eventName, new Set());
    this.listeners.get(eventName).add(callback);
    return () => this.listeners.get(eventName)?.delete(callback);
  }

  emit(eventName, payload) {
    this.listeners.get(eventName)?.forEach((cb) => cb(payload));
  }

  currentFingerprint() {
    return recordFingerprint({
      targetId: this.describeNode(this.target)?.id ?? null,
      filters: [...this.activeSources],
      version: this.version,
    });
  }

  describeNode(node) {
    if (!node) return null;
    let id = this.elementIds.get(node);
    if (!id) {
      this.elementSeq += 1;
      id = `el-${this.elementSeq}`;
      this.elementIds.set(node, id);
    }
    return {
      id,
      tag: node.tagName ? node.tagName.toLowerCase() : 'unknown',
      className: typeof node.className === 'string' ? node.className : '',
    };
  }

  isOverlayNode(node) {
    return Boolean(node && (node === this.host || (this.host && this.host.contains && this.host.contains(node))));
  }

  isHidden(node, currentRect) {
    if (!node || !node.getClientRects) return true;
    if (node.getClientRects().length === 0) return true;
    if (rectArea(currentRect) === 0) return true;
    const style = this.doc?.defaultView?.getComputedStyle
      ? this.doc.defaultView.getComputedStyle(node)
      : node.style;
    if (style && (style.display === 'none' || style.visibility === 'hidden')) return true;
    return false;
  }

  start() {
    if (this.running || !this.doc) return this;
    this.running = true;
    this.mountOverlay();
    this.bindSignalListeners();
    this.sessionManager.ensureSession(this.currentFingerprint());
    this.emit('session', this.sessionManager.session);

    if (this.win && 'PerformanceObserver' in this.win) {
      this.observeLayoutShift();
    } else {
      this.startRafFallback();
    }
    return this;
  }

  stop() {
    this.running = false;
    this.observer?.disconnect?.();
    this.mutationObserver?.disconnect?.();
    if (this.rafHandle != null && this.win?.cancelAnimationFrame) {
      this.win.cancelAnimationFrame(this.rafHandle);
    }
    this.rafHandle = null;
  }

  destroy() {
    this.stop();
    this.host?.remove?.();
    this.host = null;
    this.records = [];
    this.sessionManager.clear();
  }

  mountOverlay() {
    if (this.host || !this.doc?.createElement) return;
    this.host = this.doc.createElement('div');
    this.host.id = OVERLAY_ID;
    this.host.setAttribute('data-shift-attributor', 'host');
    Object.assign(this.host.style, {
      position: 'fixed',
      left: '0',
      top: '0',
      width: '0',
      height: '0',
      zIndex: '2147483647',
      pointerEvents: 'none',
    });

    const shadow = this.host.attachShadow ? this.host.attachShadow({ mode: 'closed' }) : this.host;
    const style = this.doc.createElement('style');
    style.textContent = [
      ':host, * { pointer-events: none !important; }',
      '.shift-box { position: fixed; box-sizing: border-box; border: 2px solid; border-radius: 4px; }',
      '.shift-label { position: fixed; font: 11px/1.4 sans-serif; color: #fff; padding: 1px 6px; border-radius: 3px; white-space: nowrap; }',
    ].join('\n');
    this.boxLayer = this.doc.createElement('div');
    this.boxLayer.className = 'shift-box-layer';
    shadow.appendChild(style);
    shadow.appendChild(this.boxLayer);
    this.doc.body.appendChild(this.host);
  }

  bindSignalListeners() {
    if (!this.doc || !this.win) return;

    this.doc.addEventListener(
      'load',
      (event) => {
        const node = event.target;
        if (node?.tagName === 'IMG') {
          this.signals.imageLoads.push(this.now());
        }
      },
      true,
    );

    this.doc.addEventListener(
      'click',
      () => this.signals.interactions.push(this.now()),
      true,
    );

    if (this.win.document?.fonts) {
      this.win.document.fonts.addEventListener('loadingdone', () => {
        this.signals.fontLoads.push(this.now());
      });
    }

    this.mutationObserver = new this.win.MutationObserver((mutations) => {
      for (const mutation of mutations) {
        for (const node of mutation.addedNodes) {
          if (node.nodeType !== 1 || this.isOverlayNode(node)) continue;
          if (node.hasAttribute?.('data-async-block') || node.closest?.('[data-async-block]')) {
            this.signals.asyncMutations.push(this.now());
          }
        }
      }
    });
    this.mutationObserver.observe(this.doc.body, { childList: true, subtree: true });
  }

  now() {
    return this.win?.performance?.now ? this.win.performance.now() : Date.now();
  }

  observeLayoutShift() {
    this.observer = new this.win.PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        if (!entry.sources) continue;
        for (const attribution of entry.sources) {
          this.handleAttribution(attribution, entry);
        }
      }
    });
    this.observer.observe({ type: 'layout-shift', buffered: true });
  }

  startRafFallback() {
    const tick = () => {
      if (!this.running) return;
      this.snapshotAndDiff();
      this.rafHandle = this.win.requestAnimationFrame(tick);
    };
    this.rafHandle = this.win.requestAnimationFrame(tick);
  }

  handleAttribution(attribution, entry) {
    const node = attribution.node || attribution.currentNode;
    if (!node) return;

    const currentRect = attribution.currentRect || this.readRect(node);
    const previousRect = attribution.previousRect || null;
    const syntheticEvent = {
      startTime: entry.startTime ?? this.now(),
      value: entry.value ?? 0,
      hadRecentInput: entry.hadRecentInput === true,
      currentRect,
      previousRect,
      hidden: this.isHidden(node, currentRect),
    };

    if (isHiddenEntry(syntheticEvent)) return;

    const chain = this.buildChain(node, currentRect);
    const container = findAttributionContainer(chain, currentRect);
    const source = classifyShift(syntheticEvent, this.signals);
    this.sessionManager.ensureSession(this.currentFingerprint());

    const record = buildRecord({
      event: syntheticEvent,
      container,
      source,
      sessionManager: this.sessionManager,
    });
    this.records.push(record);
    this.renderHighlights();
    this.emit('record', record);
    this.emit('records', this.records);
  }

  readRect(node) {
    const rect = node.getBoundingClientRect?.();
    if (!rect) return null;
    return {
      top: rect.top,
      left: rect.left,
      right: rect.right,
      bottom: rect.bottom,
      width: rect.width,
      height: rect.height,
    };
  }

  buildChain(node, shiftedRect) {
    const chain = [];
    let current = node;
    let depth = 0;
    while (current && depth < 12) {
      if (!this.isOverlayNode(current)) {
        chain.push({
          ...this.describeNode(current),
          rect: this.readRect(current),
          isOverlay: false,
        });
      }
      current = current.parentElement;
      depth += 1;
    }
    return chain;
  }

  snapshotAndDiff() {
    if (!this.target?.querySelectorAll) return;
    const nodes = this.target.querySelectorAll('[data-shift-tracked]');
    const seen = new Set();

    nodes.forEach((node) => {
      if (this.isOverlayNode(node)) return;
      seen.add(node);
      const rect = this.readRect(node);
      if (!rect || this.isHidden(node, rect)) {
        this.lastSnapshots.delete(node);
        return;
      }
      const previous = this.lastSnapshots.get(node);
      if (previous && this.rectsDiffer(previous, rect)) {
        this.handleAttribution(
          { node, currentRect: rect, previousRect: previous },
          { startTime: this.now(), value: this.estimateScore(previous, rect), hadRecentInput: false },
        );
      }
      this.lastSnapshots.set(node, rect);
    });

    for (const node of this.lastSnapshots.keys()) {
      if (!seen.has(node)) this.lastSnapshots.delete(node);
    }
  }

  rectsDiffer(a, b) {
    return ['top', 'left', 'width', 'height'].some((key) => Math.abs(a[key] - b[key]) > 0.5);
  }

  estimateScore(previous, current) {
    const movedArea = Math.abs(current.top - previous.top) * Math.max(previous.width, current.width);
    const viewport = (this.win?.innerHeight || 1) * (this.win?.innerWidth || 1);
    return Number((movedArea / viewport).toFixed(4));
  }

  renderHighlights() {
    if (!this.boxLayer) return;
    this.boxLayer.textContent = '';
    const visible = filterRecords(this.records, this.activeSources);

    for (const record of visible) {
      if (!record.rect || rectArea(record.rect) === 0) continue;
      const color = SOURCE_COLORS[record.source] || SOURCE_COLORS[SOURCES.UNKNOWN];
      const box = this.doc.createElement('div');
      box.className = 'shift-box';
      Object.assign(box.style, {
        top: `${record.rect.top}px`,
        left: `${record.rect.left}px`,
        width: `${record.rect.width}px`,
        height: `${record.rect.height}px`,
        borderColor: color,
        pointerEvents: 'none',
      });
      const label = this.doc.createElement('div');
      label.className = 'shift-label';
      label.textContent = record.id;
      Object.assign(label.style, {
        top: `${Math.max(0, record.rect.top - 18)}px`,
        left: `${record.rect.left}px`,
        background: color,
        pointerEvents: 'none',
      });
      this.boxLayer.appendChild(box);
      this.boxLayer.appendChild(label);
    }
  }

  setTarget(node) {
    if (!node || node === this.target) return;
    this.target = node;
    // Object change: old task numbering must not continue.
    this.records = [];
    this.lastSnapshots.clear();
    const session = this.sessionManager.ensureSession(this.currentFingerprint());
    this.renderHighlights();
    this.emit('session', session);
    this.emit('records', this.records);
  }

  setSources(sources) {
    const next = new Set(sources.length === 0 ? ['all'] : sources);
    if (next.size === this.activeSources.size && [...next].every((value) => this.activeSources.has(value))) {
      return;
    }
    this.activeSources = next;
    // Filter change: results stay visible but numbering restarts under a new task.
    const session = this.sessionManager.ensureSession(this.currentFingerprint());
    this.renderHighlights();
    this.emit('session', session);
  }

  rerun() {
    // Rerunning a scenario clears the old session, old records and overlays.
    this.records = [];
    this.lastSnapshots.clear();
    this.signals = { imageLoads: [], fontLoads: [], asyncMutations: [], interactions: [] };
    const session = this.sessionManager.resetForRerun(this.currentFingerprint());
    this.renderHighlights();
    this.emit('session', session);
    this.emit('records', this.records);
    return session;
  }

  getRecords(options = {}) {
    const records = filterRecords(this.records, this.activeSources);
    if (options.includeHidden) return records;
    return records.filter((record) => !record.ignored && record.rect && rectArea(record.rect) > 0);
  }

  getSession() {
    return this.sessionManager.session;
  }

  summary() {
    const visible = this.getRecords();
    return visible.reduce(
      (acc, record) => {
        acc.total += 1;
        acc.bySource[record.source] = (acc.bySource[record.source] || 0) + 1;
        acc.cls += record.score;
        return acc;
      },
      { total: 0, cls: 0, bySource: {}, taskId: this.getSession()?.taskId ?? null },
    );
  }
}

export default ShiftAttributor;
