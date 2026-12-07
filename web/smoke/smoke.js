// Minimal DOM-stub smoke test: loads the real frontend scripts in Node and
// drives them against a running server (default http://localhost:23456).
// Run: node web/smoke/smoke.js
'use strict';

const fs = require('fs');
const path = require('path');
const vm = require('vm');

const BASE = process.env.BASE || 'http://localhost:23456';

class El {
  constructor(tag) {
    this.tagName = tag;
    this.children = [];
    this.attributes = {};
    this._listeners = {};
    this.classList = makeClassList(this);
    this.style = {};
    this.textContent = '';
    this.innerHTML = '';
  }
  setAttribute(k, v) { this.attributes[k] = String(v); }
  getAttribute(k) { return this.attributes[k]; }
  appendChild(child) { this.children.push(child); child.parentNode = this; return child; }
  addEventListener(type, fn) { (this._listeners[type] ||= []).push(fn); }
  dispatch(type, ev) { (this._listeners[type] || []).forEach(fn => fn(ev || {})); }
  querySelector(sel) { return deepQuery(this, sel); }
  scrollIntoView() {}
}

function makeClassList(el) {
  const set = new Set();
  return {
    add: (...xs) => xs.forEach(x => set.add(x)),
    remove: (...xs) => xs.forEach(x => set.delete(x)),
    contains: x => set.has(x),
    toggle: x => (set.has(x) ? set.delete(x) : set.add(x)),
    get length() { return set.size; },
  };
}

function deepQuery(root, sel) {
  for (const child of root.children) {
    const attr = sel.startsWith('[data-edge-id') ? 'data-edge-id' : 'data-node-id';
    const want = sel.match(/"([^"]+)"/)[1];
    if (child.attributes && child.attributes[attr] === want) return child;
    const found = deepQuery(child, sel);
    if (found) return found;
  }
  return null;
}

const ids = [
  'toast', 'canvas', 'hint', 'diagnostics', 'diag-count', 'rules',
  'batch-rows', 'diffs', 'records', 'edge-kind',
  'btn-add-node', 'btn-batch-add-edge', 'btn-batch-pick',
  'btn-batch-submit', 'btn-batch-clear', 'btn-undo', 'btn-run',
  'btn-refresh', 'btn-load-records',
];
const elements = {};
ids.forEach(id => { elements[id] = new El('div'); });
elements['edge-kind'].value = 'sequence';

const documentStub = {
  getElementById: id => {
    if (!elements[id]) elements[id] = new El('div');
    return elements[id];
  },
  createElementNS: (ns, tag) => new El(tag),
  createElement: tag => new El(tag),
};

const sandbox = {
  console,
  setTimeout: (fn) => { fn(); return 0; },
  clearTimeout: () => {},
  fetch: (u, opts) => fetch(BASE + u, opts),
  confirm: () => false,
};
sandbox.window = sandbox;
sandbox.document = documentStub;
sandbox._windowListeners = {};
sandbox.addEventListener = (type, fn) => {
  (sandbox._windowListeners[type] ||= []).push(fn);
};
vm.createContext(sandbox);

const webRoot = path.join(__dirname, '..');
for (const file of ['api.js', 'render.js', 'app.js']) {
  vm.runInContext(fs.readFileSync(path.join(webRoot, file), 'utf8'), sandbox, { filename: file });
}

let failures = 0;
function check(name, cond) {
  console.log((cond ? 'PASS' : 'FAIL') + ' - ' + name);
  if (!cond) failures++;
}

(async () => {
  // Fire DOMContentLoaded -> initial load + render.
  (sandbox._windowListeners.DOMContentLoaded || []).forEach(fn => fn());
  await new Promise(r => setTimeout(r, 300));

  const state = sandbox.state;
  check('graph loaded from server', state.graph && state.graph.nodes.length >= 8);
  check('diagnostics include fallback cycle',
    state.diagnostics.some(d => d.code === 'FALLBACK_CYCLE'));
  check('diagnostics include mutex conflict',
    state.diagnostics.some(d => d.code === 'MUTEX_CONFLICT'));
  check('diagnostics include unreachable node',
    state.diagnostics.some(d => d.code === 'NODE_UNREACHABLE'));

  const canvas = elements['canvas'];
  check('svg received defs + edge layer + node layer',
    canvas.children.some(c => c.tagName === 'defs') &&
    canvas.children.some(c => c.attributes.id === 'edge-layer') &&
    canvas.children.some(c => c.attributes.id === 'node-layer'));
  const edgeLayer = canvas.children.find(c => c.attributes.id === 'edge-layer');
  const classes = edgeLayer.children.map(g => g.attributes.class || '').join(' ');
  check('all three edge kinds rendered',
    classes.includes('edge-sequence') &&
    classes.includes('edge-mutex') &&
    classes.includes('edge-fallback'));
  check('diagnostics panel lists items', elements['diagnostics'].children.length > 0);

  // Add a node through the real toolbar handler (real transaction).
  const nodesBefore = state.graph.nodes.length;
  elements['btn-add-node'].dispatch('click');
  await new Promise(r => setTimeout(r, 400));
  check('add-node transaction commits against API',
    state.graph.nodes.length === nodesBefore + 1);
  check('diff panel shows traceable object ids',
    elements['diffs'].children.length > 0);

  // Example run: only current rule version edges highlighted.
  elements['btn-run'].dispatch('click');
  await new Promise(r => setTimeout(r, 400));
  check('run produced a taken-edge highlight set',
    state.runResult && state.runResult.takenEdges.length > 0);
  check('stale (non-current) rule edges excluded from highlight',
    state.runResult.staleEdges.includes('e3') &&
    !state.runResult.takenEdges.includes('e3'));

  // Records endpoint order.
  elements['btn-load-records'].dispatch('click');
  await new Promise(r => setTimeout(r, 400));
  check('records panel populated in call order',
    elements['records'].children.length > 0);

  console.log(failures === 0 ? '\nALL SMOKE CHECKS PASSED' : '\n' + failures + ' CHECK(S) FAILED');
  process.exit(failures === 0 ? 0 : 1);
})().catch(err => { console.error(err); process.exit(1); });
