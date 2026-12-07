// Dependency-free smoke test for the SVG graph logic. It stubs just enough
// of the DOM/SVG surface that GraphView uses, then verifies that:
//   1. a trace highlights exactly the states/transitions on the hit path;
//   2. rerunning with different variables clears the previous highlights;
//   3. clearHighlights leaves the canvas with no hit markers.
// Run with: node scripts/frontend-test.mjs

class StubNode {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.attrs = {};
    this.classList = {
      _set: new Set(),
      add(name) { this._set.add(name); },
      contains(name) { return this._set.has(name); },
    };
    this.textContent = "";
    this._handlers = {};
  }
  setAttribute(k, v) { this.attrs[k] = String(v); }
  getAttribute(k) { return this.attrs[k]; }
  appendChild(child) { this.children.push(child); return child; }
  addEventListener(type, fn) { (this._handlers[type] ||= []).push(fn); }
  get innerHTML() {
    return this.children.map((c) => c.tag).join(",");
  }
  set innerHTML(_) { this.children = []; }
}

const created = [];
globalThis.document = {
  createElementNS: (_ns, tag) => {
    const node = new StubNode(tag);
    created.push(node);
    return node;
  },
};
globalThis.window = { addEventListener() {} };

const { GraphView } = await import(
  new URL("../internal/server/webassets/graph.js", import.meta.url)
);

const layer = new StubNode("g");
const svg = {
  querySelector(sel) {
    return sel === "#nodeLayer" ? layer : layer;
  },
};

const project = {
  initialState: "a",
  states: [
    { id: "a", label: "A", x: 0, y: 0 },
    { id: "b", label: "B", x: 200, y: 0 },
    { id: "c", label: "C", x: 400, y: 0 },
  ],
  transitions: [
    { id: "t1", source: "a", target: "b", event: "go", priority: 1 },
    { id: "t2", source: "b", target: "c", event: "go", priority: 1 },
  ],
};

const graph = new GraphView(svg, { onSelect() {}, onMove() {} });
graph.setProject(project);

function assert(condition, message) {
  if (!condition) {
    console.error(`FAIL: ${message}`);
    process.exitCode = 1;
  } else {
    console.log(`PASS: ${message}`);
  }
}

// First run: path a -> b -> c, transitions t1 then t2.
graph.applyTrace({
  steps: [
    { stateId: "a" },
    { stateId: "b", transitionId: "t1" },
    { stateId: "c", transitionId: "t2" },
  ],
});
assert(graph.hitStates.size === 3, "first run highlights all 3 visited states");
assert(graph.hitTransitions.has("t1") && graph.hitTransitions.has("t2"),
  "first run highlights both hit transitions");

// Rerun after the user changes a variable: only a -> b is reached.
graph.applyTrace({
  steps: [
    { stateId: "a" },
    { stateId: "b", transitionId: "t1" },
  ],
});
assert(graph.hitStates.size === 2, "rerun clears the stale state highlight (c removed)");
assert(!graph.hitStates.has("c"), "stale state c is no longer highlighted");
assert(graph.hitTransitions.size === 1 && graph.hitTransitions.has("t1"),
  "rerun clears the stale transition highlight (t2 removed)");

// Explicit clear removes every marker.
graph.clearHighlights();
assert(graph.hitStates.size === 0 && graph.hitTransitions.size === 0,
  "clearHighlights empties both hit sets");
function collectHitMarkers(nodes) {
  let count = 0;
  for (const node of nodes) {
    if (node.classList.contains("hit")) count += 1;
    count += collectHitMarkers(node.children);
  }
  return count;
}
const hitMarkers = collectHitMarkers(layer.children);
assert(hitMarkers === 0, "re-rendered DOM contains no hit-class nodes after clear");
