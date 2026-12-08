import assert from "node:assert/strict";
import { test } from "node:test";
import { createTestEnv } from "./helpers/fake-dom.js";
import { SizeObserver } from "../js/size-observer.js";
import { EngineManager } from "../js/engines/engine-manager.js";

function buildManager(env) {
  const sizeObserver = new SizeObserver(env, { pollInterval: 99999 });
  const manager = new EngineManager({ sizeObserver, document: env.document });
  return { sizeObserver, manager };
}

test("native and fallback engines report identical state for the same width", () => {
  const widths = [200, 500, 900];
  const states = { native: [], fallback: [] };

  for (const engineName of ["native", "fallback"]) {
    const env = createTestEnv({ supportsCQ: true });
    const { manager } = buildManager(env);
    manager.useEngine(engineName);
    const el = env.document.createElement("div");
    el.setRect(200, 400);

    manager.subscribe(el, (state) => {
      states[engineName].push({ band: state.band, columns: state.columns });
    });
    for (const width of widths.slice(1)) {
      manager.simulateResize(el, width, 400);
    }
  }

  assert.deepEqual(states.native, states.fallback);
  assert.deepEqual(states.fallback.map((s) => s.band), ["compact", "medium", "wide"]);
  assert.deepEqual(states.fallback.map((s) => s.columns), [1, 2, 4]);
});

test("switching engines keeps state consistent and does not duplicate subscriptions", () => {
  const env = createTestEnv({ supportsCQ: true });
  const { sizeObserver, manager } = buildManager(env);
  manager.useEngine("fallback");

  const el = env.document.createElement("div");
  el.setRect(300, 200);
  const seen = [];
  manager.subscribe(el, (state) => seen.push(state.band));

  assert.equal(sizeObserver.shared.subscriberCount(el), 1);
  assert.equal(sizeObserver.shared.observedElementCount(), 1);

  manager.useEngine("native");
  // The shared observer still holds exactly one subscription for the element.
  assert.equal(sizeObserver.shared.subscriberCount(el), 1);
  assert.equal(sizeObserver.shared.observedElementCount(), 1);

  manager.useEngine("fallback");
  assert.equal(sizeObserver.shared.subscriberCount(el), 1);
  assert.equal(sizeObserver.shared.observedElementCount(), 1);

  // A resize after switching still reaches the listener with the right band.
  manager.simulateResize(el, 600, 200);
  assert.equal(manager.getState(el).band, "medium");
  assert.equal(seen.at(-1), "medium");

  // Idempotent re-subscribe does not add a second subscription.
  const listener = () => {};
  manager.subscribe(el, listener);
  manager.subscribe(el, listener);
  // Two distinct listeners on one element, but only one shared RO observe.
  assert.equal(manager.listenerIndex.get(el).size, 2);
  assert.equal(sizeObserver.shared.observedElementCount(), 1);
  manager.unsubscribe(el, listener);
  assert.equal(manager.listenerIndex.get(el).size, 1);
  assert.equal(sizeObserver.shared.observedElementCount(), 1);
});

test("nested container resize recomputes only the affected component", () => {
  const env = createTestEnv({ supportsCQ: true });
  const { manager } = buildManager(env);
  manager.useEngine("fallback");

  const outer = env.document.createElement("div");
  const inner = env.document.createElement("div");
  outer.setRect(1000, 800);
  inner.setRect(400, 300);
  outer.appendChild(inner);

  const counts = { outer: 0, inner: 0 };
  manager.subscribe(outer, () => counts.outer++);
  manager.subscribe(inner, () => counts.inner++);

  const beforeOuter = counts.outer;
  const beforeInner = counts.inner;

  // Only the inner container changes size.
  manager.simulateResize(inner, 250, 300);

  assert.equal(counts.inner, beforeInner + 1);
  assert.equal(counts.outer, beforeOuter);
  assert.equal(manager.getState(inner).band, "compact");
  assert.equal(manager.getState(outer).band, "wide");
});

test("unsubscribe releases the shared observer when ref count reaches zero", () => {
  const env = createTestEnv({ supportsCQ: true });
  const { sizeObserver, manager } = buildManager(env);
  manager.useEngine("native");

  const el = env.document.createElement("div");
  el.setRect(500, 300);
  const off = manager.subscribe(el, () => {});
  assert.equal(sizeObserver.shared.observedElementCount(), 1);

  off();
  assert.equal(sizeObserver.shared.observedElementCount(), 0);
  assert.equal(sizeObserver.shared.subscriberCount(el), 0);
  assert.equal(manager.containerCount ? manager.registrations.size : 0, 0);
});

test("polling fallback works without ResizeObserver", () => {
  const env = createTestEnv({ resizeObserver: false });
  const sizeObserver = new SizeObserver(env, { pollInterval: 99999 });
  const manager = new EngineManager({ sizeObserver, document: env.document });
  manager.useEngine("fallback");

  const el = env.document.createElement("div");
  el.setRect(300, 200);
  const bands = [];
  manager.subscribe(el, (state) => bands.push(state.band));

  el.setRect(900, 200);
  manager.simulateResize(el, 900, 200);
  assert.deepEqual(bands, ["compact", "wide"]);
});
