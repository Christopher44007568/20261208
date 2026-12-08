import test from 'node:test';
import assert from 'node:assert/strict';
import { HistoryStack } from '../js/history.js';
import { StaleGuard, CancellableTask, isAbortError } from '../js/async-guard.js';
import { QueryBuilderApi, ApiError } from '../js/api.js';
import { defaultQuery, problemQuery, cloneJson } from '../js/model.js';
import { validateQuery } from '../js/validator.js';

test('撤销恢复节点顺序以及派生的校验状态', () => {
  const history = new HistoryStack({ query: problemQuery(), selectedNodeId: 'g_empty' });
  const fixed = defaultQuery();
  history.commit({ query: fixed, selectedNodeId: null });
  assert.equal(validateQuery(history.current.query).valid, true);

  const restored = history.undo();
  assert.equal(restored.selectedNodeId, 'g_empty');
  const validation = validateQuery(restored.query);
  assert.equal(validation.errorCount, 4);
  assert.ok(validation.diagnostics.some((item) => item.code === 'empty_group' && item.nodeId === 'g_empty'));

  const redone = history.redo();
  assert.equal(validateQuery(redone.query).valid, true);
  assert.equal(history.canRedo(), false);
});

test('连续编辑后撤销回到本次编辑前的节点值', () => {
  const history = new HistoryStack({ query: defaultQuery() });
  history.commit(history.snapshot());
  const working = cloneJson(history.current.query);
  working.root.children[2].min = '500';
  history.syncCurrent({ query: working, selectedNodeId: null });
  const restored = history.undo();
  assert.equal(restored.query.root.children[2].min, '25');
});

test('StaleGuard 使旧响应令牌失效', () => {
  const guard = new StaleGuard();
  const first = guard.nextToken();
  assert.equal(guard.isCurrent(first), true);
  const second = guard.nextToken();
  assert.equal(guard.isCurrent(first), false);
  assert.equal(guard.isCurrent(second), true);
  guard.invalidate();
  assert.equal(guard.isCurrent(second), false);
});

test('CancellableTask 取消后旧会话不再是当前会话', () => {
  const task = new CancellableTask();
  const session = task.start('query');
  assert.equal(session.signal.aborted, false);
  assert.equal(session.isCurrent(), true);
  task.cancel('leave-view');
  assert.equal(session.signal.aborted, true);
  assert.equal(session.isCurrent(), false);
  assert.equal(isAbortError(new DOMException('aborted', 'AbortError')), true);
});

test('ApiClient 将 Go 失败响应归一化为可重试 ApiError', async () => {
  const fetchImpl = async () => ({
    ok: false,
    status: 503,
    json: async () => ({ error: { code: 'BUILDER_STUB_FAILURE', message: 'Go 桩失败', retryable: true } }),
  });
  const client = new QueryBuilderApi('http://127.0.0.1:1', fetchImpl);
  await assert.rejects(
    () => client.getStubState(),
    (error) => error instanceof ApiError && error.code === 'BUILDER_STUB_FAILURE' && error.retryable === true,
  );
});

test('ApiClient 成功保存并携带 JSON 载荷', async () => {
  let received = null;
  const fetchImpl = async (url, options) => {
    received = { url, options };
    return {
      ok: true,
      status: 200,
      json: async () => ({ ok: true, data: { savedQuery: { id: 'q_1', name: '测试' } } }),
    };
  };
  const client = new QueryBuilderApi('', fetchImpl);
  const response = await client.saveQuery({ name: '测试', query: defaultQuery() });
  assert.equal(response.data.savedQuery.id, 'q_1');
  assert.equal(received.url, '/api/queries');
  assert.equal(received.options.method, 'POST');
  assert.ok(JSON.parse(received.options.body).query.root);
});
