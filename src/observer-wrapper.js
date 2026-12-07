// Compatibility wrappers for ResizeObserver and IntersectionObserver.
// Falls back to an equivalent polling implementation when the browser
// does not provide the native observer. Supports runtime implementation
// switching without duplicate subscriptions, pauses non-essential
// detection while the page is hidden, and stops every timer on destroy.

const DEFAULT_INTERVAL = 100;

function defaultEnv() {
  const g = typeof globalThis !== 'undefined' ? globalThis : {};
  return {
    window: typeof g.window !== 'undefined' ? g.window : g,
    document: typeof g.document !== 'undefined' ? g.document : undefined,
  };
}

function isDocumentHidden(doc) {
  if (!doc) return false;
  if (typeof doc.hidden === 'boolean') return doc.hidden;
  return doc.visibilityState === 'hidden';
}

function rectsEqual(a, b) {
  if (!a || !b) return false;
  return (
    a.top === b.top &&
    a.left === b.left &&
    a.width === b.width &&
    a.height === b.height
  );
}

function readRect(target) {
  if (target && typeof target.getBoundingClientRect === 'function') {
    const r = target.getBoundingClientRect();
    return { top: r.top, left: r.left, width: r.width, height: r.height };
  }
  return { top: 0, left: 0, width: 0, height: 0 };
}

function viewportRect(env, root) {
  if (root && typeof root.getBoundingClientRect === 'function') {
    return readRect(root);
  }
  const win = env.window || {};
  const width =
    typeof win.innerWidth === 'number'
      ? win.innerWidth
      : (env.document && env.document.documentElement && env.document.documentElement.clientWidth) || 0;
  const height =
    typeof win.innerHeight === 'number'
      ? win.innerHeight
      : (env.document && env.document.documentElement && env.document.documentElement.clientHeight) || 0;
  return { top: 0, left: 0, width, height };
}

function computeIntersection(targetRect, rootRect) {
  const left = Math.max(targetRect.left, rootRect.left);
  const top = Math.max(targetRect.top, rootRect.top);
  const right = Math.min(targetRect.left + targetRect.width, rootRect.left + rootRect.width);
  const bottom = Math.min(targetRect.top + targetRect.height, rootRect.top + rootRect.height);
  const width = Math.max(0, right - left);
  const height = Math.max(0, bottom - top);
  const area = targetRect.width * targetRect.height;
  const ratio = area > 0 ? (width * height) / area : 0;
  return { ratio, isIntersecting: width > 0 && height > 0 };
}

// Shared visibility tracker so every polling instance in the same
// environment pauses together while the page is hidden.
class VisibilityTracker {
  constructor(env) {
    this.env = env;
    this.listeners = new Set();
    this.boundHandler = () => this.notify();
    this.attached = false;
  }

  get hidden() {
    return isDocumentHidden(this.env.document);
  }

  add(listener) {
    this.listeners.add(listener);
    this.attach();
  }

  remove(listener) {
    this.listeners.delete(listener);
    if (this.listeners.size === 0) this.detach();
  }

  attach() {
    const doc = this.env.document;
    if (this.attached || !doc || typeof doc.addEventListener !== 'function') return;
    doc.addEventListener('visibilitychange', this.boundHandler);
    this.attached = true;
  }

  detach() {
    const doc = this.env.document;
    if (!this.attached || !doc || typeof doc.removeEventListener !== 'function') return;
    doc.removeEventListener('visibilitychange', this.boundHandler);
    this.attached = false;
  }

  notify() {
    const hidden = this.hidden;
    for (const listener of Array.from(this.listeners)) {
      listener(hidden);
    }
  }
}

const trackerCache = new WeakMap();

function trackerFor(env) {
  const key = env.document || env.window || env;
  let tracker = trackerCache.get(key);
  if (!tracker) {
    tracker = new VisibilityTracker(env);
    trackerCache.set(key, tracker);
  }
  return tracker;
}

// Base class for the polling fallbacks. Owns the interval timer, the
// visibility pause/resume behavior and the target bookkeeping shared by
// both observer kinds.
class PollingBase {
  constructor(callback, options, env) {
    this.callback = callback;
    this.env = env || defaultEnv();
    this.interval = (options && options.interval) || DEFAULT_INTERVAL;
    this.targets = new Map();
    this.timer = null;
    this.paused = false;
    this.destroyed = false;
    this.tracker = trackerFor(this.env);
    this.onVisibility = (hidden) => {
      if (this.destroyed) return;
      if (hidden) {
        this.pause();
      } else {
        this.resume();
      }
    };
    this.tracker.add(this.onVisibility);
    if (this.tracker.hidden) this.paused = true;
  }

  observe(target) {
    if (this.destroyed || !target || this.targets.has(target)) return;
    this.targets.set(target, this.initialState(target));
    this.ensureTimer();
    this.measureTarget(target, true);
  }

  unobserve(target) {
    if (!this.targets.has(target)) return;
    this.targets.delete(target);
    if (this.targets.size === 0) this.stopTimer();
  }

  disconnect() {
    this.targets.clear();
    this.stopTimer();
  }

  destroy() {
    if (this.destroyed) return;
    this.disconnect();
    this.tracker.remove(this.onVisibility);
    this.destroyed = true;
  }

  pause() {
    this.paused = true;
    this.stopTimer();
  }

  resume() {
    if (this.destroyed) return;
    this.paused = false;
    // Re-measure everything right after waking up so state that changed
    // while the page was hidden is reported exactly once.
    this.measureAll();
    this.ensureTimer();
  }

  ensureTimer() {
    if (this.destroyed || this.paused || this.timer !== null || this.targets.size === 0) return;
    const setIntervalFn = (this.env.window && this.env.window.setInterval) || setInterval;
    this.timer = setIntervalFn(() => this.measureAll(), this.interval);
    if (this.timer && typeof this.timer.unref === 'function') this.timer.unref();
  }

  stopTimer() {
    if (this.timer === null) return;
    const clearIntervalFn = (this.env.window && this.env.window.clearInterval) || clearInterval;
    clearIntervalFn(this.timer);
    this.timer = null;
  }

  measureAll() {
    if (this.destroyed || this.paused) return;
    for (const target of Array.from(this.targets.keys())) {
      this.measureTarget(target, false);
    }
  }

  emit(entries) {
    if (this.destroyed || entries.length === 0) return;
    this.callback(entries, this);
  }

  // Implemented by subclasses.
  initialState() {
    return null;
  }

  measureTarget() {}
}

export class PollingResizeObserver extends PollingBase {
  constructor(callback, options, env) {
    super(callback, options, env);
  }

  initialState(target) {
    return { rect: readRect(target) };
  }

  measureTarget(target, force) {
    const state = this.targets.get(target);
    if (!state) return;
    const rect = readRect(target);
    if (!force && rectsEqual(rect, state.rect)) return;
    state.rect = rect;
    this.emit([
      {
        target,
        contentRect: rect,
        borderBoxSize: [{ inlineSize: rect.width, blockSize: rect.height }],
      },
    ]);
  }
}

export class PollingIntersectionObserver extends PollingBase {
  constructor(callback, options, env) {
    const opts = options || {};
    super(callback, opts, env);
    this.root = opts.root || null;
    this.thresholds =
      opts.threshold === undefined
        ? [0]
        : Array.isArray(opts.threshold)
          ? opts.threshold.slice()
          : [opts.threshold];
  }

  initialState(target) {
    return { bucket: null, rect: null };
  }

  bucketFor(ratio) {
    // The bucket changes exactly when a threshold crossing would fire
    // natively, so polling emits equivalent callbacks.
    let bucket = 0;
    for (const threshold of this.thresholds) {
      if (ratio >= threshold) bucket += 1;
    }
    return bucket;
  }

  measureTarget(target, force) {
    const state = this.targets.get(target);
    if (!state) return;
    const targetRect = readRect(target);
    const rootRect = viewportRect(this.env, this.root);
    const { ratio, isIntersecting } = computeIntersection(targetRect, rootRect);
    const bucket = this.bucketFor(ratio);
    const moved = !rectsEqual(targetRect, state.rect);
    if (!force && bucket === state.bucket && !moved) return;
    state.bucket = bucket;
    state.rect = targetRect;
    this.emit([
      {
        target,
        intersectionRatio: ratio,
        isIntersecting,
        boundingClientRect: targetRect,
        rootBounds: rootRect,
        time: Date.now(),
      },
    ]);
  }
}

// Switchable wrapper. Picks the native implementation when available,
// otherwise the polling fallback. setImplementation() cancels every old
// subscription before re-subscribing under the new implementation, so
// observers never fire twice for one logical subscription.
class SwitchableObserver {
  constructor(kind, callback, options, env) {
    this.kind = kind;
    this.callback = callback;
    this.options = options || {};
    this.env = env || defaultEnv();
    this.subscriptions = new Map();
    this.mode = 'auto';
    this.impl = null;
    this.destroyed = false;
    this.applyMode('auto');
  }

  nativeCtor() {
    const win = this.env.window || {};
    return this.kind === 'resize' ? win.ResizeObserver : win.IntersectionObserver;
  }

  pollingCtor() {
    return this.kind === 'resize' ? PollingResizeObserver : PollingIntersectionObserver;
  }

  resolveMode(mode) {
    if (mode === 'native' || mode === 'polling') return mode;
    return typeof this.nativeCtor() === 'function' ? 'native' : 'polling';
  }

  applyMode(mode) {
    const resolved = this.resolveMode(mode);
    this.mode = mode;
    this.teardownImpl();
    const entries = Array.from(this.subscriptions.keys());
    this.impl = this.createImpl(resolved);
    for (const target of entries) {
      this.impl.observe(target);
    }
  }

  createImpl(resolved) {
    if (resolved === 'native') {
      const Ctor = this.nativeCtor();
      if (this.kind === 'resize') {
        return new Ctor((entries, observer) => this.callback(entries, observer));
      }
      return new Ctor((entries, observer) => this.callback(entries, observer), this.options);
    }
    const Ctor = this.pollingCtor();
    return new Ctor(this.callback, this.options, this.env);
  }

  teardownImpl() {
    if (!this.impl) return;
    if (typeof this.impl.destroy === 'function') {
      this.impl.destroy();
    } else {
      this.impl.disconnect();
    }
    this.impl = null;
  }

  setImplementation(mode) {
    if (this.destroyed) return;
    if (this.resolveMode(mode) === this.resolveMode(this.mode) && this.impl) {
      this.mode = mode;
      return;
    }
    this.applyMode(mode);
  }

  observe(target) {
    if (this.destroyed || !target || this.subscriptions.has(target)) return;
    this.subscriptions.set(target, true);
    if (this.impl) this.impl.observe(target);
  }

  unobserve(target) {
    if (!this.subscriptions.has(target)) return;
    this.subscriptions.delete(target);
    if (this.impl && typeof this.impl.unobserve === 'function') {
      this.impl.unobserve(target);
    }
  }

  disconnect() {
    this.subscriptions.clear();
    if (this.impl) this.impl.disconnect();
  }

  destroy() {
    if (this.destroyed) return;
    this.subscriptions.clear();
    this.teardownImpl();
    this.destroyed = true;
  }
}

export class CompatResizeObserver extends SwitchableObserver {
  constructor(callback, options, env) {
    super('resize', callback, options, env);
  }
}

export class CompatIntersectionObserver extends SwitchableObserver {
  constructor(callback, options, env) {
    super('intersection', callback, options, env);
  }
}

// Keyed pool for component lifecycles. Re-observing the same key (for
// example when a component is rebuilt) replaces the previous
// subscription instead of stacking a duplicate callback.
export class ObserverPool {
  constructor(env) {
    this.env = env || defaultEnv();
    this.records = new Map();
    this.destroyed = false;
  }

  observe(key, kind, target, callback, options) {
    if (this.destroyed) return null;
    const existing = this.records.get(key);
    if (existing) {
      if (existing.target === target && existing.callback === callback && existing.kind === kind) {
        return existing.observer;
      }
      existing.observer.destroy();
      this.records.delete(key);
    }
    const Ctor = kind === 'resize' ? CompatResizeObserver : CompatIntersectionObserver;
    const observer = new Ctor(callback, options, this.env);
    observer.observe(target);
    this.records.set(key, { kind, target, callback, observer });
    return observer;
  }

  release(key) {
    const record = this.records.get(key);
    if (!record) return;
    record.observer.destroy();
    this.records.delete(key);
  }

  destroy() {
    if (this.destroyed) return;
    for (const record of this.records.values()) {
      record.observer.destroy();
    }
    this.records.clear();
    this.destroyed = true;
  }
}
