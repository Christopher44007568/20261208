// graph-view.js — deterministic three-column SVG graph rendering for the
// document reference editor. Layout and geometry are pure functions so the
// dependency-free Node test (scripts/frontend-test.mjs) can exercise them
// with a minimal DOM/SVG stub.

export const KIND_LABEL = { chapter: '章节', term: '术语', attachment: '附件' };
export const STATUS_LABEL = { valid: '有效', circular: '循环引用', dangling: '悬空目标' };
export const KIND_ORDER = ['chapter', 'term', 'attachment'];

export const VIEW_W = 1080;
export const VIEW_H = 720;
const NODE_W = 178;
const NODE_H = 64;
const GHOST_H = 56;

export function kindLabel(kind) {
  return KIND_LABEL[kind] || kind || '未知';
}

export function statusLabel(status) {
  return STATUS_LABEL[status] || status || '有效';
}

export function truncate(text, max) {
  const value = String(text || '');
  return value.length > max ? value.slice(0, max - 1) + '…' : value;
}

// layoutPositions places real nodes in kind columns (chapters left, terms
// middle, attachments right) and stacks dangling target ghosts in a bottom
// zone keyed by the unmatched business number.
export function layoutPositions(nodes, refs) {
  const pos = new Map();
  const colX = { chapter: 185, term: 540, attachment: 895 };
  // Top-anchored columns keep the lower-middle band free for the long
  // dangling edges and their labels.
  const firstCenterY = { chapter: 118, term: 178, attachment: 178 };
  const centerStep = { chapter: 108, term: 128, attachment: 128 };

  for (const kind of KIND_ORDER) {
    const list = nodes.filter((n) => n.kind === kind);
    list.forEach((n, i) => {
      pos.set(n.bizNo, {
        x: colX[kind],
        y: firstCenterY[kind] + i * centerStep[kind],
        w: NODE_W, h: NODE_H, ghost: false,
      });
    });
  }

  const ghosts = [];
  for (const r of refs) {
    if (r.status === 'dangling' && !pos.has(r.targetBizNo) && !ghosts.includes(r.targetBizNo)) {
      ghosts.push(r.targetBizNo);
    }
  }
  ghosts.forEach((biz, i) => {
    pos.set(biz, { x: 250 + i * 240, y: VIEW_H - 52, w: NODE_W, h: GHOST_H, ghost: true });
  });
  return pos;
}

function boundaryPoint(p, toward, w, h) {
  const dx = toward.x - p.x;
  const dy = toward.y - p.y;
  if (dx === 0 && dy === 0) return { x: p.x, y: p.y };
  const sx = dx === 0 ? Infinity : w / 2 / Math.abs(dx);
  const sy = dy === 0 ? Infinity : h / 2 / Math.abs(dy);
  const t = Math.min(sx, sy);
  return { x: p.x + dx * t, y: p.y + dy * t };
}

function cubicMid(a, c1, c2, b) {
  return {
    x: 0.125 * a.x + 0.375 * c1.x + 0.375 * c2.x + 0.125 * b.x,
    y: 0.125 * a.y + 0.375 * c1.y + 0.375 * c2.y + 0.125 * b.y,
  };
}

export function cubicPoint(p0, p1, p2, p3, t) {
  const mt = 1 - t;
  const x = mt ** 3 * p0.x + 3 * mt * mt * t * p1.x + 3 * mt * t * t * p2.x + t ** 3 * p3.x;
  const y = mt ** 3 * p0.y + 3 * mt * mt * t * p1.y + 3 * mt * t * t * p2.y + t ** 3 * p3.y;
  return { x, y };
}

// edgeGeometry returns the cubic path data, its t=0.5 midpoint and the
// control points. `lane` (px) separates reciprocal edges along the dominant
// axis in screen space, so reversing an edge does not cancel the offset.
export function edgeGeometry(a, b, lane = 0) {
  const pa = boundaryPoint(a, b, a.w, a.h);
  const pb = boundaryPoint(b, a, b.w, b.h);
  const dx = pb.x - pa.x;
  const dy = pb.y - pa.y;
  const sameColumn = Math.abs(b.x - a.x) < 40;
  let c1;
  let c2;
  if (!sameColumn) {
    const off = Math.max(56, Math.min(190, Math.abs(dx) * 0.45));
    const sign = dx >= 0 ? 1 : -1;
    c1 = { x: pa.x + sign * off, y: pa.y };
    c2 = { x: pb.x - sign * off, y: pb.y };
  } else {
    const sideBow = 56;
    c1 = { x: pa.x + sideBow, y: pa.y + dy * 0.35 };
    c2 = { x: pb.x + sideBow, y: pb.y - dy * 0.35 };
  }
  if (lane !== 0) {
    if (Math.abs(b.x - a.x) >= Math.abs(b.y - a.y)) {
      c1 = { x: c1.x, y: c1.y + lane };
      c2 = { x: c2.x, y: c2.y + lane };
    } else {
      c1 = { x: c1.x + lane, y: c1.y };
      c2 = { x: c2.x + lane, y: c2.y };
    }
  }
  const d = `M ${pa.x.toFixed(1)} ${pa.y.toFixed(1)} C ${c1.x.toFixed(1)} ${c1.y.toFixed(1)}, ${c2.x.toFixed(1)} ${c2.y.toFixed(1)}, ${pb.x.toFixed(1)} ${pb.y.toFixed(1)}`;
  const points = { p0: pa, p1: c1, p2: c2, p3: pb };
  return { d, mid: cubicMid(pa, c1, c2, pb), ...points };
}

function rectHitsNode(cx, cy, w, h, pos, ignore) {
  const left = cx - w / 2;
  const top = cy - h / 2;
  for (const [biz, p] of pos) {
    if (ignore && ignore.has(biz)) continue;
    const nLeft = p.x - p.w / 2;
    const nTop = p.y - p.h / 2;
    if (left < nLeft + p.w && left + w > nLeft && top < nTop + p.h && top + h > nTop) {
      return biz;
    }
  }
  return null;
}

// labelPlacement searches along the curve for a label anchor whose pill (and
// optional status badge) does not overlap any node rectangle. It prefers the
// middle of the edge and falls back to the t=0.5 point.
export function labelPlacement(geo, labelW, hasBadge, pos, endpointBiz) {
  const labelH = 19;
  const candidates = [0.5, 0.38, 0.62, 0.28, 0.72, 0.18, 0.82, 0.1, 0.9];
  const ignore = new Set(endpointBiz || []);
  for (const t of candidates) {
    const p = cubicPoint(geo.p0, geo.p1, geo.p2, geo.p3, t);
    if (rectHitsNode(p.x, p.y, labelW, labelH, pos, ignore)) continue;
    if (hasBadge && rectHitsNode(p.x, p.y - 21, 38, 16, pos, ignore)) continue;
    return p;
  }
  return geo.mid;
}

const SVG_NS = 'http://www.w3.org/2000/svg';

function svgEl(tag, attrs, parent) {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [key, value] of Object.entries(attrs || {})) {
    if (key === 'text') el.textContent = value;
    else el.setAttribute(key, String(value));
  }
  if (parent) parent.appendChild(el);
  return el;
}

const STATUS_COLOR = { valid: '#94a3b8', circular: '#ea580c', dangling: '#dc2626' };
const KIND_COLOR = { chapter: '#4f46e5', term: '#0d9488', attachment: '#d97706' };

// renderGraph rebuilds the SVG from one committed snapshot. It only writes
// to the provided svg element; click handling is delegated by the controller.
export function renderGraph(svg, state, opts = {}) {
  if (!svg) return;
  const selectedBizNo = opts.selectedBizNo || null;
  const flashBizNo = opts.flashBizNo || null;
  svg.setAttribute('viewBox', `0 0 ${VIEW_W} ${VIEW_H}`);
  svg.innerHTML = '';

  const nodes = state.nodes || [];
  const refs = state.references || [];
  const pos = layoutPositions(nodes, refs);
  const nodeByBiz = new Map(nodes.map((n) => [n.bizNo, n]));

  const defs = svgEl('defs', {}, svg);
  for (const status of ['valid', 'circular', 'dangling']) {
    const marker = svgEl('marker', {
      id: `arrow-${status}`, viewBox: '0 0 10 10', refX: '9', refY: '5',
      markerWidth: '7', markerHeight: '7', orient: 'auto-start-reverse',
    }, defs);
    svgEl('path', { d: 'M0,0 L10,5 L0,10 z', fill: STATUS_COLOR[status] }, marker);
  }

  const edgeLayer = svgEl('g', { class: 'edge-layer' }, svg);
  const labelLayer = svgEl('g', { class: 'label-layer' }, svg);

  // Assign separated lanes to edges that share the same unordered endpoint
  // pair (reciprocal references), so both directions stay visible.
  const pairGroups = new Map();
  refs.forEach((r, index) => {
    if (!pos.has(r.sourceBizNo) || !pos.has(r.targetBizNo)) return;
    const key = [r.sourceBizNo, r.targetBizNo].sort().join('|');
    if (!pairGroups.has(key)) pairGroups.set(key, []);
    pairGroups.get(key).push(index);
  });
  const laneByIndex = new Map();
  for (const indices of pairGroups.values()) {
    if (indices.length < 2) continue;
    const ordered = [...indices].sort((i, j) => String(refs[i].id).localeCompare(String(refs[j].id)));
    ordered.forEach((edgeIndex, order) => {
      laneByIndex.set(edgeIndex, (order - (ordered.length - 1) / 2) * 72);
    });
  }

  refs.forEach((r, edgeIndex) => {
    const a = pos.get(r.sourceBizNo);
    const b = pos.get(r.targetBizNo);
    if (!a || !b) return;
    const status = r.status || 'valid';
    const geo = edgeGeometry(a, b, laneByIndex.get(edgeIndex) || 0);

    const g = svgEl('g', { class: `edge-g status-${status}`, 'data-ref-id': r.id }, edgeLayer);
    const title = svgEl('title', {}, g);
    title.textContent =
      `${r.id}：${r.sourceName || r.sourceBizNo} → ${r.targetName || r.targetBizNo}\n` +
      `引用文本：${r.text || ''}\n状态：${statusLabel(status)}` +
      (r.reason ? `\n原因：${r.reason}` : '');
    svgEl('path', {
      class: `edge-path status-${status}`, 'data-ref-id': r.id,
      d: geo.d, fill: 'none', 'stroke-width': status === 'valid' ? 2 : 2.4,
      'marker-end': `url(#arrow-${status})`,
      'stroke-dasharray': status === 'circular' ? '8 5' : status === 'dangling' ? '3 6' : 'none',
      stroke: STATUS_COLOR[status],
    }, g);
    svgEl('path', { class: 'edge-hit', 'data-ref-id': r.id, d: geo.d, fill: 'none', stroke: 'transparent', 'stroke-width': 14 }, g);

    const labelText = truncate(r.text || r.targetName || r.targetBizNo, 12);
    const charW = /[一-鿿]/.test(labelText) ? 12 : 7.5;
    const lw = Math.max(46, labelText.length * charW + 16);
    const hasBadge = status !== 'valid';
    const anchor = labelPlacement(geo, lw, hasBadge, pos, [r.sourceBizNo, r.targetBizNo]);
    const lg = svgEl('g', { class: 'edge-label', 'data-ref-id': r.id }, labelLayer);
    svgEl('rect', {
      class: 'edge-label-bg', x: (anchor.x - lw / 2).toFixed(1), y: (anchor.y - 11).toFixed(1),
      width: lw.toFixed(1), height: 19, rx: 9.5, ry: 9.5,
    }, lg);
    const txt = svgEl('text', {
      class: 'edge-label-text', x: anchor.x.toFixed(1), y: (anchor.y + 2.5).toFixed(1),
    }, lg);
    txt.textContent = labelText;

    if (hasBadge) {
      const badgeText = status === 'circular' ? '循环' : '悬空';
      svgEl('rect', {
        class: 'edge-badge-bg', x: (anchor.x - 19).toFixed(1), y: (anchor.y - 31).toFixed(1),
        width: 38, height: 16, rx: 8, fill: STATUS_COLOR[status],
      }, lg);
      const bt = svgEl('text', {
        class: 'edge-badge', x: anchor.x.toFixed(1), y: (anchor.y - 19.5).toFixed(1),
      }, lg);
      bt.textContent = badgeText;
    }
  });

  if ((state.health?.danglingCount || 0) > 0) {
    const cap = svgEl('text', { x: 24, y: VIEW_H - 64, class: 'zone-caption' }, svg);
    cap.textContent = '悬空目标区';
  }

  const nodeLayer = svgEl('g', { class: 'node-layer' }, svg);
  for (const [biz, p] of pos.entries()) {
    const real = nodeByBiz.get(biz);
    const isGhost = p.ghost || !real;
    const kind = isGhost ? 'dangling' : real.kind;
    const classes = [
      'node-g', `kind-${kind}`,
      selectedBizNo === biz ? 'selected' : '',
      flashBizNo === biz ? 'flash' : '',
    ].filter(Boolean).join(' ');
    const g = svgEl('g', {
      class: classes, 'data-biz-no': biz,
      transform: `translate(${(p.x - p.w / 2).toFixed(1)},${(p.y - p.h / 2).toFixed(1)})`,
    }, nodeLayer);
    svgEl('rect', { class: 'node-rect', width: p.w, height: p.h, rx: 12, ry: 12 }, g);

    if (isGhost) {
      const t1 = svgEl('text', { class: 'node-title ghost-title', x: 14, y: 25 }, g);
      t1.textContent = '⚠ 目标缺失';
      const t2 = svgEl('text', { class: 'node-biz ghost-biz', x: 14, y: 45 }, g);
      t2.textContent = biz;
      continue;
    }

    svgEl('rect', { class: 'kind-tag-bg', x: 10, y: 10, width: 42, height: 18, rx: 9, fill: KIND_COLOR[kind] || '#64748b' }, g);
    const tag = svgEl('text', { class: 'kind-tag-text', x: 31, y: 23 }, g);
    tag.textContent = kindLabel(kind);
    const title = svgEl('text', { class: 'node-title', x: 60, y: 24 }, g);
    title.textContent = truncate(real.name, 10);
    const bizText = svgEl('text', { class: 'node-biz', x: 12, y: 49 }, g);
    bizText.textContent = biz + (real.doc ? ' · ' + truncate(real.doc, 10) : '');
  }
}
