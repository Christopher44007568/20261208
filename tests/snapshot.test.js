import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DegradationLoader, STATE } from '../web/degradation-loader.js';
import {
  createFakeCustomElements,
  createFakeDocument,
  createFakeFetch,
  createEnv,
  flush,
} from './helpers/fake-dom.js';

const recordRoute = (overrides = {}) => ({
  match: '/api/records',
  body: { bizKey: 'cust-1001', name: '测试客户' },
  ...overrides,
});

function setup({ routes = [recordRoute()], importImpl } = {}) {
  const env = createEnv({
    fetch: createFakeFetch(routes),
    customElements: createFakeCustomElements(),
    document: createFakeDocument(),
  });
  env.importModule = importImpl ?? (async () => ({ default: () => {} }));
  return { loader: new DegradationLoader(env), env };
}

const spec = (overrides = {}) => ({
  tag: 'customer-card',
  bizKey: 'cust-1001',
  recordUrl: 'http://local/api/records',
  moduleUrl: 'http://local/modules/customer-card.js',
  ...overrides,
});

test('旧请求迟到结果仅留档，不替换已确认的升级结果', async () => {
  const { loader } = setup({
    routes: [
      {
        match: '/api/records',
        body: { bizKey: 'cust-1001' },
      },
    ],
    importImpl: async () => ({ default: () => {} }),
  });

  // 让首轮记录请求可控挂起，第二轮请求直接走假 fetch。
  const originalFetch = loader.env.fetch;
  let gate;
  loader.env.fetch = (url, init) =>
    new Promise((resolve, reject) => {
      if (gate) {
        originalFetch(url, init).then(resolve, reject);
        return;
      }
      gate = { release: () => originalFetch(url, init).then(resolve, reject) };
      init.signal?.addEventListener('abort', () => {
        const error = new Error('aborted');
        error.name = 'AbortError';
        reject(error);
      });
    });

  const first = loader.register(spec());
  await flush(5);
  assert.equal(first.state, STATE.LOADING);
  const firstGen = first.generation;
  assert.ok(gate);

  // 第二次尝试取代第一次；旧请求被中止并留档，新请求正常完成。
  const retryPromise = loader.retry('customer-card');
  assert.ok(first.generation > firstGen);
  gate.release();
  await retryPromise;

  assert.equal(first.state, STATE.UPGRADED);
  assert.ok(loader.archive.some((item) => item.generation === firstGen));
});

test('已确认降级结果不会被旧的成功请求替换', async () => {
  let shouldFail = true;
  const { loader } = setup({
    routes: [{ match: '/api/records', body: { bizKey: 'cust-1001' } }],
    importImpl: async () => {
      if (shouldFail) {
        throw new Error('首轮模块失败');
      }
      return { default: () => {} };
    },
  });

  const entry = loader.register(spec());
  await entry.settledPromise;
  assert.equal(entry.state, STATE.DEGRADED);

  // 旧快照里的“成功结果”重放到已确认降级的条目上，只能被跳过。
  const summary = loader.importSnapshot({
    entries: [{ tag: 'customer-card', bizKey: 'cust-1001', state: STATE.UPGRADED, generation: 99, journal: [] }],
  });
  assert.equal(summary.skipped, 1);
  assert.equal(loader.status('customer-card'), STATE.DEGRADED);

  shouldFail = false;
  await loader.retry('customer-card');
  assert.equal(entry.state, STATE.UPGRADED);
  assert.ok(entry.journal.some((item) => item.event === 'replay-skipped-terminal'));
});

test('页面恢复可见：终态条目被保护，中止的在途请求转为降级并留档', async () => {
  const { loader } = setup({ routes: [recordRoute({ delayMs: 40 })] });
  const entry = loader.register(spec());
  await flush(5);
  entry.pendingAbort.abort();

  loader.handleVisible();
  assert.equal(entry.state, STATE.DEGRADED);
  assert.ok(entry.error.includes('页面隐藏'));
  assert.ok(loader.archive.some((item) => item.reason === 'aborted-during-hidden'));

  const upgraded = loader.register(spec({ tag: 'other-card', bizKey: 'cust-1002' }));
  await upgraded.settledPromise;
  loader.handleVisible();
  assert.equal(upgraded.state, STATE.UPGRADED);
  assert.ok(upgraded.journal.some((item) => item.event === 'visibility-checked'));
});

test('取消加载后保留说明，且不定义自定义元素', async () => {
  const { loader, env } = setup({ routes: [recordRoute({ delayMs: 40 })] });
  const entry = loader.register(spec());
  await flush(5);
  loader.cancel('customer-card');
  assert.equal(entry.state, STATE.CANCELED);
  assert.equal(env.customElements.get('customer-card'), undefined);
  assert.ok(entry.journal.some((item) => item.event === 'canceled'));
});

test('导出快照包含条目与留档；重放时取消和跳过对象留下说明', async () => {
  const { loader } = setup();
  const entry = loader.register(spec());
  await entry.settledPromise;

  const snapshot = loader.snapshot();
  assert.equal(snapshot.version, 1);
  assert.equal(snapshot.entries[0].recordUrl, 'http://local/api/records');

  const replay = new DegradationLoader({
    ...createEnv({
      fetch: createFakeFetch([recordRoute()]),
      customElements: createFakeCustomElements(),
      document: createFakeDocument(),
    }),
    importModule: async () => ({ default: () => {} }),
  });

  const oldSnapshot = {
    version: 1,
    exportedAt: '2026-01-01T00:00:00.000Z',
    entries: [
      { tag: 'legacy-canceled', bizKey: 'k-1', state: STATE.CANCELED, generation: 3, journal: [] },
      { tag: 'legacy-skipped', bizKey: 'k-2', state: STATE.SKIPPED, generation: 1, note: '源端跳过', journal: [] },
      { tag: 'legacy-ok', bizKey: 'k-3', state: STATE.UPGRADED, generation: 2, record: { bizKey: 'k-3' }, journal: [] },
    ],
    archive: [{ tag: 'legacy-ok', generation: 1, reason: 'failed-stale' }],
  };

  const summary = replay.importSnapshot(oldSnapshot);
  assert.equal(summary.imported, 1);
  assert.equal(summary.canceled, 1);
  assert.equal(summary.skipped, 1);

  const canceled = replay.entries.get('legacy-canceled');
  const skipped = replay.entries.get('legacy-skipped');
  assert.match(canceled.note, /不恢复加载/);
  assert.match(skipped.note, /源端跳过/);
  assert.ok(replay.archive.some((item) => item.replayedFrom === oldSnapshot.exportedAt));
});

test('重放数据不覆盖当前已确认终态，并记录跳过说明', async () => {
  const { loader } = setup();
  const entry = loader.register(spec());
  await entry.settledPromise;
  assert.equal(entry.state, STATE.UPGRADED);

  const summary = loader.importSnapshot({
    entries: [{ tag: 'customer-card', bizKey: 'cust-1001', state: STATE.DEGRADED, generation: 9, journal: [] }],
  });
  assert.equal(summary.skipped, 1);
  assert.equal(loader.status('customer-card'), STATE.UPGRADED);
  assert.match(entry.note, /终态/);
});
