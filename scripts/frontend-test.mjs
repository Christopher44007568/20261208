// Dependency-free logic test for the reference graph frontend modules.
// It stubs just enough DOM/SVG surface for renderGraph, then verifies:
//   1. the snapshot adoption gate rejects partial/malformed updates;
//   2. the seed layout contains 7 real nodes plus the ATT-900 dangling ghost;
//   3. all 9 edges render with the right status classes and arrow markers
//      (4 circular, 1 dangling, 4 valid) and direction-aware geometry;
//   4. edge labels carry the reference text and the R-1001 citation;
//   5. app.js parses and loads as an ES module with the stub DOM.
//
// Run: node scripts/frontend-test.mjs

import assert from 'node:assert/strict';
import {
  layoutPositions, edgeGeometry, renderGraph, labelPlacement, VIEW_W, VIEW_H,
} from '../internal/server/webassets/graph-view.js';
import { commitSnapshot } from '../internal/server/webassets/sync.js';

let failures = 0;
function check(name, fn) {
  try {
    fn();
    console.log('PASS', name);
  } catch (err) {
    failures++;
    console.error('FAIL', name, '\n  ', err.message);
  }
}

class StubElement {
  constructor(tag) {
    this.tag = tag;
    this.children = [];
    this.attrs = {};
    this.textContent = '';
    this._innerHTML = '';
    this.listeners = {};
  }
  setAttribute(key, value) { this.attrs[key] = String(value); }
  getAttribute(key) { return Object.prototype.hasOwnProperty.call(this.attrs, key) ? this.attrs[key] : null; }
  appendChild(child) { this.children.push(child); return child; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  get innerHTML() { return this._innerHTML; }
  set innerHTML(value) { this._innerHTML = String(value); this.children = []; }
}

const created = [];
globalThis.document = {
  createElementNS: (_ns, tag) => {
    const el = new StubElement(tag);
    created.push(el);
    return el;
  },
  addEventListener() {},
};

function walk(el, fn) {
  fn(el);
  for (const child of el.children) walk(child, fn);
}

function findAll(root, predicate) {
  const hits = [];
  walk(root, (el) => { if (predicate(el)) hits.push(el); });
  return hits;
}

// Seed fixture mirroring internal/refgraph NewSeedGraph classification.
const state = {
  version: 1,
  nodes: [
    { bizNo: 'CH-001', kind: 'chapter', name: '产品概述', doc: '产品手册' },
    { bizNo: 'CH-002', kind: 'chapter', name: '登录与认证', doc: '产品手册' },
    { bizNo: 'CH-003', kind: 'chapter', name: '数据导出', doc: '产品手册' },
    { bizNo: 'TERM-001', kind: 'term', name: '访问令牌', doc: '术语表' },
    { bizNo: 'TERM-002', kind: 'term', name: '多因素认证', doc: '术语表' },
    { bizNo: 'ATT-001', kind: 'attachment', name: '架构图.png', doc: '附件库' },
    { bizNo: 'ATT-002', kind: 'attachment', name: '导出模板.xlsx', doc: '附件库' },
  ],
  references: [
    { id: 'R-1001', sourceBizNo: 'CH-001', targetBizNo: 'CH-002', text: '登录与认证', status: 'valid' },
    { id: 'R-1002', sourceBizNo: 'CH-001', targetBizNo: 'TERM-001', text: '访问令牌', status: 'circular' },
    { id: 'R-1003', sourceBizNo: 'CH-002', targetBizNo: 'TERM-002', text: '多因素认证', status: 'circular' },
    { id: 'R-1004', sourceBizNo: 'TERM-002', targetBizNo: 'CH-002', text: '登录与认证', status: 'circular' },
    { id: 'R-1005', sourceBizNo: 'CH-003', targetBizNo: 'ATT-002', text: '导出模板.xlsx', status: 'valid' },
    { id: 'R-1006', sourceBizNo: 'CH-003', targetBizNo: 'ATT-001', text: '架构图.png', status: 'valid' },
    { id: 'R-1007', sourceBizNo: 'CH-001', targetBizNo: 'ATT-900', text: '旧版截图（已归档）', status: 'dangling' },
    { id: 'R-1008', sourceBizNo: 'ATT-001', targetBizNo: 'CH-001', text: '产品概述', status: 'valid' },
    { id: 'R-1009', sourceBizNo: 'TERM-001', targetBizNo: 'CH-001', text: '产品概述', status: 'circular' },
  ],
  health: { validCount: 4, circularCount: 4, danglingCount: 1, circularRefs: [], danglingRefs: [] },
};

check('commitSnapshot accepts a complete snapshot', () => {
  const verdict = commitSnapshot(state);
  assert.equal(verdict.ok, true);
  assert.equal(verdict.state.version, 1);
});

check('commitSnapshot rejects partial and malformed payloads', () => {
  assert.equal(commitSnapshot(null).ok, false);
  assert.equal(commitSnapshot({ version: 1 }).ok, false);
  assert.equal(commitSnapshot({ version: 'v1', nodes: [], references: [], health: {} }).ok, false);
  const partial = { version: 2, nodes: [], references: [] }; // missing health
  assert.equal(commitSnapshot(partial).ok, false);
});

check('layout places 7 nodes and one dangling ghost ATT-900', () => {
  const pos = layoutPositions(state.nodes, state.references);
  assert.equal(pos.size, 8);
  for (const biz of ['CH-001', 'CH-002', 'CH-003', 'TERM-001', 'TERM-002', 'ATT-001', 'ATT-002', 'ATT-900']) {
    assert.ok(pos.has(biz), `missing position for ${biz}`);
  }
  assert.equal(pos.get('ATT-900').ghost, true);
  assert.equal(pos.get('CH-002').ghost, false);
  assert.ok(pos.get('CH-001').x < pos.get('TERM-001').x);
  assert.ok(pos.get('TERM-001').x < pos.get('ATT-001').x);
});

check('edge geometry is finite for cross-column and same-column edges', () => {
  const pos = layoutPositions(state.nodes, state.references);
  const cross = edgeGeometry(pos.get('CH-001'), pos.get('TERM-001'));
  assert.match(cross.d, /^M [\d.]+ [\d.]+ C/);
  assert.ok(Number.isFinite(cross.mid.x) && Number.isFinite(cross.mid.y));
  const same = edgeGeometry(pos.get('CH-001'), pos.get('CH-002'));
  assert.match(same.d, /^M/);
  assert.ok(same.mid.y > pos.get('CH-001').y);
});

const svg = new StubElement('svg');
renderGraph(svg, state, { selectedBizNo: 'CH-002' });

check('renderGraph sets the viewBox', () => {
  assert.equal(svg.attrs.viewBox, `0 0 ${VIEW_W} ${VIEW_H}`);
});

const edgePaths = findAll(svg, (el) => el.tag === 'path' && (el.attrs.class || '').includes('edge-path'));
check('renders 9 visible edge paths', () => assert.equal(edgePaths.length, 9));

check('edge status classes are 4 valid / 4 circular / 1 dangling', () => {
  const count = (cls) => edgePaths.filter((p) => (p.attrs.class || '').includes(cls)).length;
  assert.equal(count('status-valid'), 4);
  assert.equal(count('status-circular'), 4);
  assert.equal(count('status-dangling'), 1);
});

check('every edge uses the matching arrow marker', () => {
  for (const p of edgePaths) {
    const cls = p.attrs.class || '';
    const status = cls.includes('circular') ? 'circular' : cls.includes('dangling') ? 'dangling' : 'valid';
    assert.equal(p.attrs['marker-end'], `url(#arrow-${status})`);
  }
});

const nodeGs = findAll(svg, (el) => el.tag === 'g' && (el.attrs.class || '').includes('node-g'));
check('renders 8 node groups including ATT-900 ghost', () => {
  assert.equal(nodeGs.length, 8);
  const ghost = nodeGs.find((g) => g.attrs['data-biz-no'] === 'ATT-900');
  assert.ok(ghost, 'ATT-900 node group missing');
  assert.ok((ghost.attrs.class || '').includes('kind-dangling'));
  const selected = nodeGs.find((g) => g.attrs['data-biz-no'] === 'CH-002');
  assert.ok((selected.attrs.class || '').includes('selected'));
});

check('R-1001 edge label shows the citation text 登录与认证', () => {
  const labelGroup = findAll(svg, (el) => el.tag === 'g' && el.attrs['data-ref-id'] === 'R-1001'
    && (el.attrs.class || '').includes('edge-label'))[0];
  assert.ok(labelGroup, 'R-1001 label group missing');
  const text = findAll(labelGroup, (el) => el.tag === 'text' && (el.attrs.class || '').includes('edge-label-text'))[0];
  assert.equal(text.textContent, '登录与认证');
});

check('circular and dangling badges are rendered', () => {
  const badges = findAll(svg, (el) => el.tag === 'text' && (el.attrs.class || '').includes('edge-badge'));
  const texts = badges.map((b) => b.textContent).sort();
  assert.deepEqual(texts, ['循环', '循环', '循环', '循环', '悬空']);
});

check('edge labels avoid node rectangles and reciprocal lanes separate', () => {
  const pos = layoutPositions(state.nodes, state.references);
  const laneOf = new Map([['R-1002', -36], ['R-1009', 36], ['R-1003', -36], ['R-1004', 36]]);
  for (const r of state.references) {
    const geo = edgeGeometry(pos.get(r.sourceBizNo), pos.get(r.targetBizNo), laneOf.get(r.id) || 0);
    const charW = /[一-鿿]/.test(r.text) ? 12 : 7.5;
    const lw = Math.max(46, r.text.length * charW + 16);
    const anchor = labelPlacement(geo, lw, r.status !== 'valid', pos, [r.sourceBizNo, r.targetBizNo]);
    const left = anchor.x - lw / 2;
    const top = anchor.y - 11;
    for (const [biz, p] of pos) {
      if (biz === r.sourceBizNo || biz === r.targetBizNo) continue;
      const nLeft = p.x - p.w / 2;
      const nTop = p.y - p.h / 2;
      const overlap = left < nLeft + p.w && left + lw > nLeft && top < nTop + p.h && top + 19 > nTop;
      assert.ok(!overlap, `${r.id} label overlaps node ${biz}`);
    }
  }
  const up = labelPlacement(edgeGeometry(pos.get('CH-001'), pos.get('TERM-001'), -36), 64, true, pos, ['CH-001', 'TERM-001']);
  const down = labelPlacement(edgeGeometry(pos.get('TERM-001'), pos.get('CH-001'), 36), 64, true, pos, ['TERM-001', 'CH-001']);
  assert.ok(Math.abs(up.y - down.y) > 30, `reciprocal labels should separate, got ${up.y} vs ${down.y}`);
});

// Loading app.js verifies the controller module parses and wires its top-level
// DOMContentLoaded registration against the stub document.
try {
  await import(new URL('../internal/server/webassets/app.js', import.meta.url));
  console.log('PASS app.js loads as an ES module');
} catch (err) {
  failures++;
  console.error('FAIL app.js loads as an ES module\n  ', err.message);
}

if (failures > 0) {
  console.error(`\nFRONTEND_TEST_FAILURES=${failures}`);
  process.exit(1);
}
console.log('\nFRONTEND_TEST_ALL_PASS');
