import assert from "node:assert/strict";
import { test } from "node:test";
import { createTestEnv } from "./helpers/fake-dom.js";
import { SelectionStore } from "../js/selection.js";
import { SizeObserver } from "../js/size-observer.js";
import { EngineManager } from "../js/engines/engine-manager.js";
import { ResponsiveComponent } from "../js/component.js";

function setup() {
  const env = createTestEnv({ supportsCQ: true });
  const sizeObserver = new SizeObserver(env, { pollInterval: 99999 });
  const manager = new EngineManager({ sizeObserver, document: env.document });
  manager.useEngine("fallback");
  const selection = new SelectionStore();
  return { env, sizeObserver, manager, selection };
}

test("selection survives table/cards view switching", () => {
  const { env, manager, selection } = setup();
  const el = env.document.createElement("div");
  el.setRect(900, 400);
  const items = [
    { id: "a", label: "Alpha" },
    { id: "b", label: "Bravo" },
    { id: "c", label: "Charlie" },
  ];
  const comp = new ResponsiveComponent({
    container: el,
    items,
    selection,
    engineManager: manager,
    id: "orders",
    document: env.document,
  }).mount();

  comp.toggleItem("a");
  comp.toggleItem("c");
  assert.deepEqual(comp.selected.sort(), ["a", "c"]);

  comp.toggleView();
  assert.equal(selection.getView("orders"), "cards");
  assert.deepEqual(comp.selected.sort(), ["a", "c"]);
  assert.equal(el.getAttribute("data-view"), "cards");

  comp.toggleView();
  assert.equal(selection.getView("orders"), "table");
  assert.deepEqual(comp.selected.sort(), ["a", "c"]);

  // Rendered rows still carry the selected state.
  const selectedRows = collectSelected(el);
  assert.equal(selectedRows.length, 2);
});

test("selection survives engine fallback/native switching", () => {
  const { env, manager, selection } = setup();
  const el = env.document.createElement("div");
  el.setRect(350, 200);
  const items = [{ id: "x", label: "X-ray" }];
  const comp = new ResponsiveComponent({
    container: el,
    items,
    selection,
    engineManager: manager,
    id: "nested-panel",
    document: env.document,
  }).mount();

  comp.toggleItem("x");
  manager.useEngine("native");
  assert.deepEqual(comp.selected, ["x"]);
  manager.useEngine("fallback");
  assert.deepEqual(comp.selected, ["x"]);
  assert.equal(el.getAttribute("data-cq-engine"), "fallback");
});

test("component only recomputes for its own container events", () => {
  const { env, manager, selection } = setup();
  const elA = env.document.createElement("div");
  const elB = env.document.createElement("div");
  elA.setRect(800, 300);
  elB.setRect(800, 300);

  const items = [{ id: "1", label: "one" }];
  const a = new ResponsiveComponent({
    container: elA, items, selection, engineManager: manager, id: "A", document: env.document,
  }).mount();
  const b = new ResponsiveComponent({
    container: elB, items, selection, engineManager: manager, id: "B", document: env.document,
  }).mount();

  const aCount = a.recomputeCount;
  const bCount = b.recomputeCount;
  manager.simulateResize(elB, 300, 300);

  assert.equal(b.recomputeCount, bCount + 1);
  assert.equal(a.recomputeCount, aCount);
});

function collectSelected(root) {
  const out = [];
  const walk = (el) => {
    if (el.className && el.className.split(/\s+/).includes("is-selected")) {
      out.push(el);
    }
    for (const child of el.children) {
      walk(child);
    }
  };
  walk(root);
  return out;
}
