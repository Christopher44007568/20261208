import assert from 'node:assert/strict';
import { test } from 'node:test';

import { ShiftAttributor } from '../js/dom.js';
import { SOURCES } from '../js/core.js';

function createNode(tag = 'div', rect = {}) {
  const node = {
    tagName: tag.toUpperCase(),
    nodeType: 1,
    className: '',
    attributes: {},
    children: [],
    parentElement: null,
    style: {},
    rect: { top: 0, left: 0, right: 100, bottom: 100, width: 100, height: 100, ...rect },
    listeners: {},
  };
  node.getBoundingClientRect = () => node.rect;
  node.getClientRects = () => (node.rect.width === 0 || node.rect.height === 0 ? [] : [node.rect]);
  node.setAttribute = (name, value) => { node.attributes[name] = value; };
  node.hasAttribute = (name) => Object.hasOwn(node.attributes, name);
  node.appendChild = (child) => {
    if (child.parentElement && child.parentElement !== node) {
      child.parentElement.children = child.parentElement.children.filter((item) => item !== child);
    }
    if (!node.children.includes(child)) node.children.push(child);
    child.parentElement = node;
    return child;
  };
  Object.defineProperty(node, 'textContent', {
    get() { return node.children.map((child) => child.textContent || '').join(''); },
    set(value) {
      if (value === '') node.children = [];
      else node.children = [{ textContent: value }];
    },
  });
  node.remove = () => {
    if (node.parentElement) {
      node.parentElement.children = node.parentElement.children.filter((item) => item !== node);
    }
  };
  node.contains = (candidate) => candidate === node || node.children.includes(candidate);
  node.closest = (selector) => (node.attributes['data-async-block'] && selector === '[data-async-block]' ? node : null);
  node.attachShadow = () => {
    const shadow = createNode('#shadow-root');
    node.shadowRoot = shadow;
    return shadow;
  };
  node.querySelectorAll = (selector) => {
    if (selector !== '[data-shift-tracked]') return [];
    const found = [];
    const walk = (candidate) => {
      if (!candidate.attributes) return;
      if (Object.prototype.hasOwnProperty.call(candidate.attributes, 'data-shift-tracked')) {
        found.push(candidate);
      }
      if (candidate.children) candidate.children.forEach(walk);
    };
    walk(node);
    return found;
  };
  node.addEventListener = (name, cb) => { (node.listeners[name] ||= []).push(cb); };
  node.dispatch = (name, payload) => node.listeners[name]?.forEach((cb) => cb(payload));
  return node;
}

function createDom() {
  const body = createNode('body');
  const doc = {
    body,
    createElement: (tag) => createNode(tag),
    addEventListener: body.addEventListener.bind(body),
    defaultView: { getComputedStyle: (node) => node.style },
  };
  const win = {
    innerWidth: 1000,
    innerHeight: 800,
    performance: { now: () => clock.now },
    requestAnimationFrame: (cb) => rafQueue.push(cb),
    cancelAnimationFrame: () => {},
    MutationObserver: class {
      constructor(cb) { this.cb = cb; }
      observe() {}
      disconnect() {}
      trigger(mutations) { this.cb(mutations); }
    },
  };
  const rafQueue = [];
  const clock = { now: 1000 };
  return { doc, win, body, rafQueue, clock };
}

test('overlay host and every box are non-interactive', () => {
  const { doc, win } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  assert.equal(tool.host.style.pointerEvents, 'none');
  assert.equal(tool.host.id, 'shift-attributor-overlay');

  const tracked = createNode('section', { top: 0, left: 0, right: 200, bottom: 200, width: 200, height: 200 });
  tracked.className = 'hero';
  doc.body.appendChild(tracked);
  tool.signals.imageLoads.push(win.performance.now());

  tool.handleAttribution(
    { node: tracked, currentRect: tracked.rect },
    { startTime: win.performance.now(), value: 0.1, hadRecentInput: false },
  );

  const layer = tool.boxLayer;
  assert.ok(layer.children.length >= 2);
  for (const child of layer.children) {
    assert.equal(child.style.pointerEvents, 'none');
  }
});

test('hidden element changes never produce records', () => {
  const { doc, win } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  const hidden = createNode('div', { top: 0, left: 0, right: 0, bottom: 0, width: 0, height: 0 });
  tool.handleAttribution(
    { node: hidden, currentRect: hidden.rect },
    { startTime: 1, value: 0.5 },
  );
  assert.equal(tool.getRecords().length, 0);

  const styledHidden = createNode('div');
  styledHidden.style.visibility = 'hidden';
  tool.handleAttribution(
    { node: styledHidden, currentRect: styledHidden.rect },
    { startTime: 1, value: 0.5 },
  );
  assert.equal(tool.getRecords().length, 0);
});

test('rerun clears the old session, records and task numbering', () => {
  const { doc, win } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  const node = createNode('section');
  tool.handleAttribution({ node, currentRect: node.rect }, { startTime: 1, value: 0.1 });
  assert.equal(tool.getSession().taskId, 'task-1');
  assert.equal(tool.getRecords().length, 1);

  const rerun = tool.rerun();
  assert.equal(rerun.taskId, 'task-2');
  assert.equal(tool.getRecords().length, 0);
  assert.equal(tool.boxLayer.children.length, 0);
});

test('filter and target changes start new task numbers instead of continuing them', () => {
  const { doc, win } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();
  assert.equal(tool.getSession().taskId, 'task-1');

  tool.setSources([SOURCES.IMAGE]);
  assert.equal(tool.getSession().taskId, 'task-2');

  const otherTarget = createNode('main');
  tool.setTarget(otherTarget);
  assert.equal(tool.getSession().taskId, 'task-3');

  const toolV2 = new ShiftAttributor({ document: doc, window: win, version: '2.0.0' });
  toolV2.start();
  assert.equal(toolV2.getSession().taskId, 'task-1');
  assert.notEqual(toolV2.currentFingerprint(), tool.currentFingerprint());
});

test('async block mutation is attributed to the async source', () => {
  const { doc, win, body } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  const asyncBlock = createNode('div');
  asyncBlock.setAttribute('data-async-block', '');
  body.dispatch = body.listeners.childList ? body.dispatch : body.dispatch;
  tool.mutationObserver.trigger([{ addedNodes: [asyncBlock] }]);

  const node = createNode('p');
  tool.handleAttribution({ node, currentRect: node.rect }, { startTime: win.performance.now() + 10, value: 0.05 });
  const records = tool.getRecords();
  assert.equal(records.length, 1);
  assert.equal(records[0].source, SOURCES.ASYNC);
});

test('click input marks subsequent shifts as user interaction', () => {
  const { doc, win, body } = createDom();
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  body.dispatch('click', { target: body });
  const node = createNode('button');
  tool.handleAttribution(
    { node, currentRect: node.rect },
    { startTime: win.performance.now() + 5, value: 0.02, hadRecentInput: true },
  );
  assert.equal(tool.getRecords()[0].source, SOURCES.INTERACTION);
});

test('rAF fallback diffs tracked rectangles when PerformanceObserver is unavailable', () => {
  const { doc, win, rafQueue } = createDom();
  delete win.PerformanceObserver;
  const tool = new ShiftAttributor({ document: doc, window: win });
  tool.start();

  const node = createNode('p', { top: 0, left: 0, right: 100, bottom: 40, width: 100, height: 40 });
  node.setAttribute('data-shift-tracked', '');
  node.tagName = 'P';
  doc.body.appendChild(node);
  doc.body.tagName = 'BODY';
  tool.setTarget(doc.body);

  rafQueue.pop()(); // first snapshot establishes the baseline
  assert.equal(tool.getRecords().length, 0);

  node.rect = { top: 60, left: 0, right: 100, bottom: 100, width: 100, height: 40 };
  rafQueue.pop()(); // second snapshot detects the move
  assert.equal(tool.getRecords().length, 1);
  assert.equal(tool.getRecords()[0].rect.top, 60);

  tool.stop();
});
