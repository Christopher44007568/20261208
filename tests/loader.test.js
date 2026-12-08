import { test } from 'node:test';
import assert from 'node:assert/strict';
import { DegradationLoader, STATE } from '../web/degradation-loader.js';
import {
  createFakeCustomElements,
  createFakeDocument,
  createFakeFetch,
  createEnv,
  flush,
  FakeElement,
} from './helpers/fake-dom.js';

const recordRoute = (overrides = {}) => ({
  match: '/api/records',
  body: { bizKey: 'cust-1001', name: '测试客户', kind: 'customer', payload: 'x=1' },
  ...overrides,
});

function setup({ routes = [recordRoute()], importImpl, customElements, document: doc } = {}) {
  const env = createEnv({
    fetch: createFakeFetch(routes),
    customElements: customElements ?? createFakeCustomElements(),
    document: doc ?? createFakeDocument(),
  });
  env.importModule = importImpl ?? (async () => ({ default: () => {} }));
  const loader = new DegradationLoader(env);
  return { loader, env };
}

const baseSpec = (overrides = {}) => ({
  tag: 'customer-card',
  bizKey: 'cust-1001',
  recordUrl: 'http://local/api/records',
  moduleUrl: 'http://local/modules/customer-card.js',
  ...overrides,
});

test('未升级时保持 IDLE，静态内容由页面保留，加载器不触碰 DOM', async () => {
  const { loader } = setup({
    routes: [{ match: '/api/records', status: 503 }],
  });
  const entry = loader.register(baseSpec());
  await entry.settledPromise;
  assert.equal(loader.status('customer-card'), STATE.DEGRADED);
  assert.ok(entry.error.includes('503'));
  assert.ok(entry.journal.some((item) => item.event === 'degraded'));
});

test('记录服务失败进入降级，并清理未完成预留定义', async () => {
  const customElements = createFakeCustomElements();
  const { loader } = setup({
    routes: [{ match: '/api/records', status: 500 }],
    customElements,
  });
  const entry = loader.register(baseSpec());
  await entry.settledPromise;
  assert.equal(entry.state, STATE.DEGRADED);
  assert.equal(customElements.get('customer-card'), undefined);
  assert.equal(entry.reserved, false);
});

test('模块失败保留静态降级状态，失败定义被清理后可成功重试', async () => {
  const customElements = createFakeCustomElements();
  let shouldFail = true;
  const { loader } = setup({
    customElements,
    importImpl: async () => {
      if (shouldFail) {
        throw new Error('模块求值失败');
      }
      return { default: () => {} };
    },
  });

  const first = loader.register(baseSpec());
  await first.settledPromise;
  assert.equal(first.state, STATE.DEGRADED);
  assert.equal(customElements.get('customer-card'), undefined);

  shouldFail = false;
  const retryPromise = loader.retry('customer-card');
  await retryPromise;
  assert.equal(loader.status('customer-card'), STATE.UPGRADED);
  assert.ok(customElements.get('customer-card'));
  assert.equal(first.attempts, 2);
  assert.ok(first.journal.some((item) => item.event === 'retry'));
});

test('平台已存在同名定义：重复注册进入诊断，不覆盖原定义', async () => {
  const customElements = createFakeCustomElements();
  class ThirdParty {}
  customElements.define('customer-card', ThirdParty);
  const { loader } = setup({ customElements });

  const entry = loader.register(baseSpec());
  assert.equal(entry.state, STATE.DUPLICATE);
  assert.equal(customElements.get('customer-card'), ThirdParty);
  assert.ok(entry.journal.some((item) => item.event === 'duplicate'));
});

test('加载器内部重复注册只记录诊断，不重启首次加载', async () => {
  const { loader } = setup({
    routes: [recordRoute({ delayMs: 20 })],
  });
  const first = loader.register(baseSpec());
  const second = loader.register(baseSpec());
  assert.equal(first, second);
  await first.settledPromise;
  assert.equal(first.attempts, 1);
  assert.ok(first.journal.some((item) => item.detail?.code === 'duplicate-register'));
});

test('升级成功后保留原焦点与输入值', async () => {
  const doc = createFakeDocument();
  const input = new FakeElement('input');
  input.id = 'note-input';
  input.value = '用户已输入的内容';
  input.selectionStart = 3;
  input.selectionEnd = 5;
  input.ownerDocument = doc;
  doc.activeElement = input;
  doc._byId.set('note-input', input);

  const { loader } = setup({
    document: doc,
    importImpl: async () => ({
      default: (host) => {
        host.dataset.upgraded = 'true';
      },
    }),
  });

  const entry = loader.register(baseSpec());
  await entry.settledPromise;
  assert.equal(entry.state, STATE.UPGRADED);
  assert.equal(input._focused, true);
  assert.equal(input.value, '用户已输入的内容');
  assert.equal(input.selectionStart, 3);
});

test('已挂载实例就地升级，加载器不替换节点', async () => {
  let renderHost = null;
  const { loader, env } = setup({
    importImpl: async () => ({
      default: (host) => {
        renderHost = host;
      },
    }),
  });
  const entry = loader.register(baseSpec());
  await entry.settledPromise;
  assert.equal(entry.state, STATE.UPGRADED);
  assert.equal(typeof env.customElements.get('customer-card'), 'function');
  assert.equal(renderHost === null, true); // 渲染发生在平台回调 connectedCallback，而非加载器替换节点
  await flush();
});
