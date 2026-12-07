import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CompatResizeObserver,
  CompatIntersectionObserver,
  PollingResizeObserver,
  ObserverPool,
} from '../src/observer-wrapper.js';

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function makeTarget(rect) {
  return {
    rect: { top: 0, left: 0, width: 100, height: 100, ...rect },
    getBoundingClientRect() {
      return this.rect;
    },
  };
}

function makeEnv({ hidden = false } = {}) {
  const listeners = new Map();
  const doc = {
    hidden,
    visibilityState: hidden ? 'hidden' : 'visible',
    addEventListener(type, fn) {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type).add(fn);
    },
    removeEventListener(type, fn) {
      if (listeners.has(type)) listeners.get(type).delete(fn);
    },
    setHidden(value) {
      this.hidden = value;
      this.visibilityState = value ? 'hidden' : 'visible';
      for (const fn of Array.from(listeners.get('visibilitychange') || [])) fn();
    },
    listenerCount() {
      return (listeners.get('visibilitychange') || new Set()).size;
    },
  };
  const win = { innerWidth: 800, innerHeight: 600 };
  return { window: win, document: doc };
}

test('polling fallback fires only when the rect changes', async () => {
  const env = makeEnv();
  const target = makeTarget();
  const calls = [];
  const observer = new PollingResizeObserver(
    (entries) => calls.push(entries),
    { interval: 10 },
    env
  );
  observer.observe(target);
  assert.equal(calls.length, 1, 'initial measurement fires once');
  await sleep(35);
  assert.equal(calls.length, 1, 'no change means no extra callbacks');
  target.rect = { ...target.rect, width: 250 };
  await sleep(35);
  assert.equal(calls.length, 2, 'resize detected by polling');
  assert.equal(calls[1][0].contentRect.width, 250);
  observer.destroy();
});

test('polling intersection fires on threshold crossing', async () => {
  const env = makeEnv();
  const target = makeTarget({ top: 5000 });
  const calls = [];
  const observer = new CompatIntersectionObserver(
    (entries) => calls.push(entries),
    { interval: 10, threshold: [0, 0.5] },
    env
  );
  observer.setImplementation('polling');
  observer.observe(target);
  assert.equal(calls.length, 1);
  assert.equal(calls[0][0].isIntersecting, false);
  target.rect = { ...target.rect, top: 100 };
  await sleep(35);
  assert.equal(calls.length, 2, 'crossing into view fires once');
  assert.equal(calls[2 - 1][0].isIntersecting, true);
  assert.equal(calls[1][0].intersectionRatio, 1);
  observer.destroy();
});

test('switching implementation never duplicates subscriptions', async () => {
  const env = makeEnv();
  const nativeCalls = [];
  class FakeNativeResizeObserver {
    constructor(cb) {
      this.cb = cb;
      this.targets = new Set();
      FakeNativeResizeObserver.instances.push(this);
    }
    observe(t) {
      this.targets.add(t);
    }
    unobserve(t) {
      this.targets.delete(t);
    }
    disconnect() {
      this.targets.clear();
    }
    fire(entries) {
      this.cb(entries, this);
    }
  }
  FakeNativeResizeObserver.instances = [];
  env.window.ResizeObserver = FakeNativeResizeObserver;

  const target = makeTarget();
  const calls = [];
  const observer = new CompatResizeObserver((entries) => calls.push(entries), { interval: 10 }, env);
  observer.observe(target);
  observer.observe(target);
  assert.equal(observer.subscriptions.size, 1, 'duplicate observe is a no-op');

  observer.setImplementation('polling');
  assert.equal(FakeNativeResizeObserver.instances[0].targets.size, 0, 'old native subs cancelled');
  await sleep(35);
  const afterSwitch = calls.length;
  target.rect = { ...target.rect, height: 300 };
  await sleep(35);
  assert.equal(calls.length, afterSwitch + 1, 'exactly one callback after switch');

  observer.setImplementation('native');
  assert.equal(observer.impl.targets.size, 1, 're-subscribed once under native');
  observer.impl.fire([{ target }]);
  assert.equal(calls.length, afterSwitch + 2, 'native callback delivered once');
  observer.destroy();
});

test('page hidden pauses polling and resume re-measures', async () => {
  const env = makeEnv();
  const target = makeTarget();
  const calls = [];
  const observer = new CompatResizeObserver((entries) => calls.push(entries), { interval: 10 }, env);
  observer.observe(target);
  assert.equal(calls.length, 1);

  env.document.setHidden(true);
  assert.equal(observer.impl.timer, null, 'timer stopped while hidden');
  target.rect = { ...target.rect, width: 400 };
  await sleep(35);
  assert.equal(calls.length, 1, 'no callbacks while hidden');

  env.document.setHidden(false);
  assert.equal(calls.length, 2, 'resume re-measures immediately');
  assert.equal(calls[1][0].contentRect.width, 400);
  observer.destroy();
});

test('rebuilding a component does not duplicate callbacks', async () => {
  const env = makeEnv();
  const pool = new ObserverPool(env);
  const target = makeTarget();
  const calls = [];
  const options = { interval: 10 };

  pool.observe('card', 'resize', target, (e) => calls.push(['v1', e]), options);
  pool.observe('card', 'resize', target, (e) => calls.push(['v2', e]), options);
  assert.equal(pool.records.size, 1, 'rebuild replaces the old subscription');

  const before = calls.length;
  target.rect = { ...target.rect, width: 500 };
  await sleep(35);
  const fresh = calls.slice(before).map((c) => c[0]);
  assert.deepEqual(fresh, ['v2'], 'only the new callback fires, exactly once');
  pool.destroy();
});

test('destroy stops every timer and listener', async () => {
  const env = makeEnv();
  const target = makeTarget();
  const calls = [];
  const observer = new CompatResizeObserver((entries) => calls.push(entries), { interval: 10 }, env);
  observer.observe(target);
  const baseline = env.document.listenerCount();
  assert.ok(baseline >= 1, 'visibility listener attached');

  observer.destroy();
  assert.equal(observer.impl, null);
  target.rect = { ...target.rect, width: 600 };
  await sleep(35);
  assert.equal(calls.length, 1, 'no callbacks after destroy');
  env.document.setHidden(true);
  env.document.setHidden(false);
  assert.equal(calls.length, 1, 'visibility changes are ignored after destroy');
});
