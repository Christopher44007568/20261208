import test from 'node:test';
import assert from 'node:assert/strict';

import { NegotiatorCore } from './negotiator-core.js';
import { HOST_SOURCE, MessageType, PLUGIN_SOURCE, RequestStatus } from './protocol.js';

const tick = () => new Promise((resolve) => setImmediate(resolve));

class FakeWindow {
  constructor() {
    this.messages = [];
  }

  postMessage(message, origin) {
    this.messages.push({ message, origin });
  }
}

class FakeApi {
  constructor() {
    this.created = new Map();
    this.executed = [];
    this.retried = [];
    this.denied = [];
    this.canceled = [];
    this.nextStatus = RequestStatus.RUNNING;
    this.nextResult = null;
  }

  async create(input) {
    this.created.set(input.requestId, input);
    return { ...input, status: RequestStatus.CREATED, attempts: 0, maxAttempts: input.maxAttempts || 3, classKey: 'class_server' };
  }

  async execute(id, input) {
    this.executed.push({ id, input });
    return { requestId: id, status: RequestStatus.RUNNING, attempts: 1, events: [] };
  }

  async get(id) {
    return {
      requestId: id,
      status: this.nextStatus,
      attempts: this.nextStatus === RequestStatus.SUCCEEDED ? 3 : 1,
      result: this.nextResult,
      failure: this.nextStatus === RequestStatus.FAILED ? { code: 'provider_retryable', message: 'boom', retryable: false } : null,
      events: [],
    };
  }

  async retry(id) {
    this.retried.push(id);
    this.nextStatus = RequestStatus.RUNNING;
    this.nextResult = null;
    return { requestId: id, status: RequestStatus.RUNNING, attempts: 2, events: [] };
  }

  async deny(id, body) {
    this.denied.push({ id, body });
    return { requestId: id, status: RequestStatus.DENIED };
  }

  async cancel(id, body) {
    this.canceled.push({ id, body });
    return { requestId: id, status: RequestStatus.CANCELED, cancelReason: body.reason };
  }
}

function createCore(api = new FakeApi()) {
  const core = new NegotiatorCore({
    api,
    hostOrigin: 'http://127.0.0.1:18090',
    now: () => new Date('2026-12-08T00:00:00.000Z'),
  });
  return { core, api };
}

function hello(core, window, instanceId = 'plugin-instance-1', regionId = 'source-report') {
  return core.handleMessage({
    source: PLUGIN_SOURCE,
    type: MessageType.PLUGIN_HELLO,
    pluginInstanceId: instanceId,
    region: { id: regionId, label: '报表来源插件', kind: 'frame' },
  }, window, 'http://127.0.0.1:18090');
}

function requestMessage(overrides = {}) {
  return {
    source: PLUGIN_SOURCE,
    type: MessageType.PLUGIN_REQUEST,
    request: {
      requestId: overrides.requestId || 'req_test_1',
      direction: 'copy',
      formats: ['text/plain'],
      automatic: overrides.automatic || false,
      target: { id: 'target-editor', label: '目标编辑器', kind: 'frame' },
      items: [{ format: 'text/plain', data: 'hello' }],
      ...overrides.request,
    },
  };
}

test('rejected same source-target-format class is suppressed without another consent', async () => {
  const { core, api } = createCore();
  const pluginWindow = new FakeWindow();
  hello(core, pluginWindow);
  const consentEvents = [];
  core.on('consent-changed', (request) => consentEvents.push(request?.id || null));

  core.handleMessage(requestMessage(), pluginWindow);
  assert.equal(core.currentConsent().id, 'req_test_1');
  core.reject('req_test_1', '用户拒绝');
  await tick();

  const automaticRepeat = requestMessage({
    requestId: 'req_test_2',
    automatic: true,
  });
  core.handleMessage(automaticRepeat, pluginWindow);
  await tick();

  const second = core.requests.get('req_test_2');
  assert.equal(second.status, RequestStatus.DENIED);
  assert.equal(second.denial.key, core.policy.keyFor(second));
  assert.equal(core.currentId, null);
  assert.deepEqual(consentEvents, ['req_test_1', null]);
  assert.ok(pluginWindow.messages.some((entry) => entry.message.type === MessageType.HOST_RESULT && entry.message.reason === 'same-class-rejected'));

  const differentFormat = requestMessage({
    requestId: 'req_test_3',
    request: { formats: ['text/html'], items: [{ format: 'text/html', data: '<p>hi</p>' }] },
  });
  core.handleMessage(differentFormat, pluginWindow);
  assert.equal(core.currentConsent().id, 'req_test_3');
  await tick();
  assert.equal(api.denied.length, 2);
});

test('approval creates one identity and successful remote result is delivered as state', async () => {
  const { core, api } = createCore();
  const pluginWindow = new FakeWindow();
  hello(core, pluginWindow, 'reader-1', 'target-editor');
  const succeeded = [];
  core.on('request-succeeded', (event) => succeeded.push(event.state.id));

  core.handleMessage(requestMessage({
    requestId: 'req_approve',
    request: { direction: 'read', formats: ['application/json'], items: [] },
  }), pluginWindow);
  core.approve('req_approve');
  await tick();

  assert.equal(api.created.size, 1);
  assert.equal(api.executed[0].id, 'req_approve');
  assert.equal(api.executed[0].input.items.length, 0);

  api.nextStatus = RequestStatus.SUCCEEDED;
  api.nextResult = { items: [{ format: 'application/json', data: '{"ok":true}' }], receiptId: 'rcpt_1' };
  await core.refresh();

  const state = core.requests.get('req_approve');
  assert.equal(state.status, RequestStatus.SUCCEEDED);
  assert.equal(state.result.items[0].data, '{"ok":true}');
  assert.deepEqual(succeeded, ['req_approve']);
  assert.ok(pluginWindow.messages.some((entry) => entry.message.type === MessageType.HOST_RESULT && entry.message.decision === 'succeeded'));
});

test('destroying a plugin revokes all unfinished requests and removes its registration', async () => {
  const { core, api } = createCore();
  const pluginWindow = new FakeWindow();
  hello(core, pluginWindow, 'doomed-plugin', 'source-report');

  core.handleMessage(requestMessage({ requestId: 'req_pending_1' }), pluginWindow);
  core.handleMessage(requestMessage({
    requestId: 'req_pending_2',
    request: { formats: ['text/html'], items: [{ format: 'text/html', data: '<p>x</p>' }] },
  }), pluginWindow);
  assert.equal(core.queue.length, 1);

  const destroyed = core.destroyPlugin({ instanceId: 'doomed-plugin', reason: 'iframe removed' });
  assert.equal(destroyed.canceledRequestIds.length, 2);
  assert.equal(core.plugins.has('doomed-plugin'), false);
  assert.equal(core.regions.get('source-report'), undefined);
  assert.equal(core.currentId, null);
  await tick();
  assert.equal(api.canceled.length, 2);
  assert.ok(api.canceled.every((entry) => entry.body.reason.includes('iframe removed')));
});

test('failed retry keeps the original request identity and success/failure stay separate', async () => {
  const { core, api } = createCore();
  const state = core.submitLocalRequest({
    direction: 'copy',
    formats: ['text/plain'],
    target: { id: 'table-zone', label: '表格区域', kind: 'frame' },
    items: [{ format: 'text/plain', data: 'row' }],
  });
  const id = state.id;
  core.approve(id);
  await tick();

  api.nextStatus = RequestStatus.FAILED;
  await core.refresh();
  assert.equal(core.requests.get(id).status, RequestStatus.FAILED);

  const retryResult = await core.retry(id);
  assert.equal(retryResult.ok, true);
  assert.deepEqual(api.retried, [id]);
  assert.equal(api.created.size, 1);

  api.nextStatus = RequestStatus.SUCCEEDED;
  api.nextResult = { items: [{ format: 'text/plain', data: 'row' }], receiptId: 'rcpt_retry' };
  await core.refresh();
  assert.equal(core.requests.get(id).status, RequestStatus.SUCCEEDED);
  assert.equal(core.listByStatus(RequestStatus.FAILED).length, 0);
  assert.equal(core.listByStatus(RequestStatus.SUCCEEDED).length, 1);
});

test('a new host session does not inherit rejection memory or plugin registrations', () => {
  const first = createCore();
  const window = new FakeWindow();
  hello(first.core, window);
  first.core.handleMessage(requestMessage(), window);
  first.core.reject('req_test_1');
  assert.equal(first.core.policy.list().length, 1);

  const second = new NegotiatorCore({ api: first.api, hostOrigin: 'http://127.0.0.1:18090' });
  assert.equal(second.policy.list().length, 0);
  assert.equal(second.plugins.size, 0);
  assert.notEqual(second.hostSessionId, first.core.hostSessionId);
});

test('outbound delivery envelope preserves the host source marker', () => {
  const { core } = createCore();
  const pluginWindow = new FakeWindow();
  hello(core, pluginWindow, 'envelope-plugin', 'target-editor');
  const plugin = core.plugins.get('envelope-plugin');
  core.sendToPlugin(plugin, MessageType.HOST_DELIVERY, {
    requestId: 'req_envelope',
    sourceRegion: { id: 'source-report', label: '来源' },
    targetRegion: { id: 'target-editor', label: '目标' },
    items: [{ format: 'text/plain', data: 'ok' }],
  });
  const message = pluginWindow.messages.at(-1).message;
  assert.equal(message.source, HOST_SOURCE);
  assert.equal(message.type, MessageType.HOST_DELIVERY);
  assert.equal(message.sourceRegion.id, 'source-report');
  assert.equal(message.items[0].data, 'ok');
});

test('a canceled request ignores a late successful remote merge', async () => {
  const { core, api } = createCore();
  const state = core.submitLocalRequest({
    direction: 'read',
    formats: ['text/plain'],
    target: { id: 'system-clipboard', label: '系统剪贴板', kind: 'clipboard' },
    items: [],
  });
  const id = state.id;
  core.approve(id);

  const deadline = Date.now() + 1000;
  while (core.requests.get(id).status !== RequestStatus.RUNNING && Date.now() < deadline) {
    await new Promise((resolve) => setTimeout(resolve, 5));
  }
  assert.equal(core.requests.get(id).status, RequestStatus.RUNNING);

  let successEvents = 0;
  core.on('request-succeeded', () => { successEvents += 1; });
  core.cancel(id, 'plugin destroyed before late result');

  api.nextStatus = RequestStatus.SUCCEEDED;
  api.nextResult = { items: [{ format: 'text/plain', data: 'late result' }], receiptId: 'rcpt_late' };
  await core.refresh();
  await tick();

  assert.equal(core.requests.get(id).status, RequestStatus.CANCELED);
  assert.equal(successEvents, 0);
  assert.equal(api.canceled.length, 1);
});
