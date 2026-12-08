'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');

const { STATUS, runOne } = require('../web/js/capabilities.js');

function fakeElement() {
  return {
    showPopover() {},
    hidePopover() {},
    requestFullscreen() {},
    exitFullscreen() {},
  };
}

function baseEnv(overrides) {
  const window = {
    isSecureContext: true,
    IntersectionObserver: function () {},
    MutationObserver: function () {},
    ResizeObserver: function () {},
  };
  const env = {
    window,
    document: {
      createElement: fakeElement,
      exitFullscreen() {},
    },
    navigator: {
      clipboard: { readText() {}, writeText() {} },
      permissions: {
        query: () => Promise.resolve({ state: 'prompt' }),
      },
    },
    screen: { orientation: { type: 'landscape-primary', lock() {}, unlock() {} } },
  };
  return Object.assign(env, overrides || {});
}

test('popover missing is unsupported, not a permission error', async () => {
  const env = baseEnv();
  env.document.createElement = () => ({});
  const r = await runOne('popover', env);
  assert.equal(r.status, STATUS.UNSUPPORTED);
  assert.ok(r.fallback.length > 0);
});

test('clipboard permission denied stays distinct from unsupported', async () => {
  const env = baseEnv();
  env.navigator.permissions = {
    query: (d) => (d.name === 'clipboard-read'
      ? Promise.resolve({ state: 'denied' })
      : Promise.resolve({ state: 'prompt' })),
  };
  const r = await runOne('clipboard', env);
  assert.equal(r.status, STATUS.PERMISSION_DENIED);
  assert.notEqual(r.status, STATUS.UNSUPPORTED);
});

test('clipboard absent in insecure context reports insecure-context', async () => {
  const env = baseEnv();
  env.window.isSecureContext = false;
  delete env.navigator.clipboard;
  const r = await runOne('clipboard', env);
  assert.equal(r.status, STATUS.INSECURE_CONTEXT);
});

test('clipboard genuinely missing reports unsupported', async () => {
  const env = baseEnv();
  delete env.navigator.clipboard;
  const r = await runOne('clipboard', env);
  assert.equal(r.status, STATUS.UNSUPPORTED);
});

test('orientation permission denial is not reported as missing', async () => {
  const env = baseEnv();
  env.navigator.permissions = {
    query: (d) => (d.name === 'orientation'
      ? Promise.resolve({ state: 'denied' })
      : Promise.resolve({ state: 'prompt' })),
  };
  const r = await runOne('orientation', env);
  assert.equal(r.status, STATUS.PERMISSION_DENIED);
});

test('orientation API absent reports unsupported', async () => {
  const env = baseEnv();
  delete env.screen.orientation;
  const r = await runOne('orientation', env);
  assert.equal(r.status, STATUS.UNSUPPORTED);
});

test('fullscreen denial vs missing are separated', async () => {
  const deniedEnv = baseEnv();
  deniedEnv.navigator.permissions = {
    query: (d) => (d.name === 'fullscreen'
      ? Promise.resolve({ state: 'denied' })
      : Promise.resolve({ state: 'prompt' })),
  };
  const denied = await runOne('fullscreen', deniedEnv);
  assert.equal(denied.status, STATUS.PERMISSION_DENIED);

  const missingEnv = baseEnv();
  missingEnv.document.createElement = () => ({});
  delete missingEnv.document.exitFullscreen;
  const missing = await runOne('fullscreen', missingEnv);
  assert.equal(missing.status, STATUS.UNSUPPORTED);
});

test('observers all present supported; all absent unsupported', async () => {
  const ok = await runOne('observers', baseEnv());
  assert.equal(ok.status, STATUS.SUPPORTED);

  const env = baseEnv();
  delete env.window.IntersectionObserver;
  delete env.window.MutationObserver;
  delete env.window.ResizeObserver;
  const none = await runOne('observers', env);
  assert.equal(none.status, STATUS.UNSUPPORTED);
});

test('thrown SecurityError classifies as permission-denied, never unsupported', async () => {
  const { classifyError } = require('../web/js/capabilities.js');
  const r = classifyError({ name: 'SecurityError' }, 'fb');
  assert.equal(r.status, STATUS.PERMISSION_DENIED);
  assert.equal(classifyError({ name: 'TypeError' }, 'fb').status, STATUS.UNSUPPORTED);
});
