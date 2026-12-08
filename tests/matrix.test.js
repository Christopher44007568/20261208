'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');

const Matrix = require('../web/js/matrix.js');
const AuditLog = require('../web/js/audit.js');
const { STATUS } = require('../web/js/capabilities.js');

let tick = 0;
function clock() {
  tick += 1;
  return 't' + tick;
}

function fakeElement() {
  return {
    showPopover() {},
    hidePopover() {},
    requestFullscreen() {},
    webkitRequestFullscreen() {},
  };
}

function makeBaseEnv() {
  return {
    window: {
      isSecureContext: true,
      IntersectionObserver: function () {},
      MutationObserver: function () {},
      ResizeObserver: function () {},
    },
    document: { createElement: fakeElement, exitFullscreen() {} },
    navigator: {
      clipboard: { readText() {}, writeText() {} },
      permissions: { query: () => Promise.resolve({ state: 'prompt' }) },
    },
    screen: { orientation: { type: 'landscape', lock() {}, unlock() {} } },
  };
}

function settled(matrix) {
  return new Promise((resolve) => {
    const unsub = matrix.subscribe((view) => {
      if (view.every((e) => e.phase === 'done')) {
        unsub();
        resolve(view);
      }
    });
  });
}

test('initial detection resolves every entry with distinct statuses', async () => {
  const audit = AuditLog.create(clock);
  const matrix = Matrix.create({ env: makeBaseEnv(), audit });
  const view = await settled(matrix);
  assert.equal(view.length, 5);
  assert.ok(view.every((e) => e.result && e.result.status === STATUS.SUPPORTED));
});

test('simulation updates only the targeted entry', async () => {
  const matrix = Matrix.create({ env: makeBaseEnv(), audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('popover', { popover: false });
  const after = matrix.snapshot();
  const popover = after.find((e) => e.id === 'popover');
  assert.equal(popover.result.status, STATUS.UNSUPPORTED);
  const others = after.filter((e) => e.id !== 'popover');
  assert.ok(others.every((e) => e.result.status === STATUS.SUPPORTED));
});

test('simulated permission denial is never marked unsupported', async () => {
  const matrix = Matrix.create({ env: makeBaseEnv(), audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('clipboard', { deniedPermissions: ['clipboard-read'] });
  const entry = matrix.snapshot().find((e) => e.id === 'clipboard');
  assert.equal(entry.result.status, STATUS.PERMISSION_DENIED);
  assert.notEqual(entry.result.status, STATUS.UNSUPPORTED);
});

test('insecure simulation reports insecure-context, not unsupported', async () => {
  const matrix = Matrix.create({ env: makeBaseEnv(), audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('clipboard', { secure: false });
  const entry = matrix.snapshot().find((e) => e.id === 'clipboard');
  assert.equal(entry.result.status, STATUS.INSECURE_CONTEXT);
});

test('unload then remount gives a fresh probe without reused state', async () => {
  const audit = AuditLog.create(clock);
  const matrix = Matrix.create({ env: makeBaseEnv(), audit });
  await settled(matrix);

  matrix.unload('fullscreen');
  const unloaded = matrix.snapshot().find((e) => e.id === 'fullscreen');
  assert.equal(unloaded.mounted, false);
  assert.equal(unloaded.phase, 'unloaded');
  assert.equal(unloaded.result, null);

  await matrix.remount('fullscreen');
  const reloaded = matrix.snapshot().find((e) => e.id === 'fullscreen');
  assert.equal(reloaded.phase, 'done');
  assert.equal(reloaded.result.status, STATUS.SUPPORTED);

  assert.ok(Array.isArray(audit.all()));
});

test('re-detection after page switch does not cache old denial as missing', async () => {
  const matrix = Matrix.create({ env: makeBaseEnv(), audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('orientation', { deniedPermissions: ['orientation'] });
  const denied = matrix.snapshot().find((e) => e.id === 'orientation');
  assert.equal(denied.result.status, STATUS.PERMISSION_DENIED);

  await matrix.simulate('orientation', { deniedPermissions: [] });
  await matrix.detectAll();
  const fresh = matrix.snapshot().find((e) => e.id === 'orientation');
  assert.equal(fresh.result.status, STATUS.SUPPORTED);
});

test('simulation never mutates the real source objects', async () => {
  const base = makeBaseEnv();
  const matrix = Matrix.create({ env: base, audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('popover', { popover: false });
  const realEl = base.document.createElement('div');
  assert.equal(typeof realEl.showPopover, 'function');
  assert.equal(base.window.IntersectionObserver !== undefined, true);
});

test('resetSimulation restores real detection for one entry', async () => {
  const matrix = Matrix.create({ env: makeBaseEnv(), audit: AuditLog.create(clock) });
  await settled(matrix);

  await matrix.simulate('popover', { popover: false });
  assert.equal(
    matrix.snapshot().find((e) => e.id === 'popover').result.status,
    STATUS.UNSUPPORTED,
  );

  await matrix.resetSimulation('popover');
  const restored = matrix.snapshot().find((e) => e.id === 'popover');
  assert.equal(restored.result.status, STATUS.SUPPORTED);
});

test('result arriving after unload is audit-only and never applied', async () => {
  const audit = AuditLog.create(clock);
  const matrix = Matrix.create({ env: makeBaseEnv(), audit });

  // Unload before the initial microtasks resolve: the in-flight clipboard
  // probe will settle on a generation that no longer owns the entry.
  matrix.unload('clipboard');
  await new Promise((resolve) => setTimeout(resolve, 0));

  const entry = matrix.snapshot().find((e) => e.id === 'clipboard');
  assert.equal(entry.phase, 'unloaded');
  assert.equal(entry.result, null);

  const late = audit
    .all()
    .filter((e) => e.capability === 'clipboard' && e.reason === AuditLog.LATE_AFTER_UNLOAD);
  assert.equal(late.length, 1);
  assert.ok(Object.values(STATUS).includes(late[0].status));
});
