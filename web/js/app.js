import { SAMPLE_DATA } from './sample-data.generated.js';
import {
  QUERY_TEMPLATES, defaultQuery, cloneJson, uid,
  createCondition, createGroup, createReference,
} from './model.js';
import { IncrementalQueryEvaluator } from './evaluator.js';
import { HistoryStack } from './history.js';
import { CancellableTask, isAbortError } from './async-guard.js';
import { QueryBuilderApi, ApiError } from './api.js';
import { renderQueryTree } from './render-tree.js';
import {
  renderDiagnostics, renderResultRows, renderSamplesTable,
  renderSavedList, renderServerResponse,
} from './render-panels.js';
import { h } from './dom.js';
import { findNode } from './path-utils.js';
import { moveNode, moveNodeWithinParent, removeNode } from './tree-ops.js';
import { operatorMeta, defaultOperatorForField } from './schema.js';

const $ = (id) => document.getElementById(id);
const records = SAMPLE_DATA.records;
const evaluator = new IncrementalQueryEvaluator(records);
const initialQuery = defaultQuery();

const state = {
  query: initialQuery,
  selectedNodeId: null,
  selectedRecordId: null,
  view: 'builder',
  savedQueries: [],
  stubMode: 'unknown',
  serverStatus: 'idle',
};

const history = new HistoryStack({ query: cloneJson(initialQuery), selectedNodeId: null });
const api = new QueryBuilderApi();
const serverTask = new CancellableTask();

let currentResult = null;
let editSessionKey = null;
let editHistoryPushed = false;
let dragNodeId = null;
let saveInFlight = false;

const elements = {
  app: $('app'),
  queryName: $('query-name'),
  templateSelect: $('template-select'),
  tree: $('query-tree'),
  diagnosticList: $('diagnostic-list'),
  diagnosticSummary: $('diagnostic-summary'),
  diagnosticCount: $('diagnostic-count'),
  resultCount: $('result-count-number'),
  sampleTotal: $('sample-total'),
  recomputeInfo: $('recompute-info'),
  resultBody: $('result-tbody'),
  selectedRecordInfo: $('selected-record-info'),
  undo: $('undo-button'),
  redo: $('redo-button'),
  save: $('save-query-button'),
  runServer: $('run-server-query'),
  cancelServer: $('cancel-server-query'),
  retryServer: $('retry-server-query'),
  serverStatus: $('server-status'),
  serverResponse: $('server-response'),
  stubDot: $('stub-dot'),
  stubText: $('stub-state-text'),
  savedList: $('saved-list'),
  savedBadge: $('saved-count-badge'),
  samplesHead: $('samples-thead'),
  samplesBody: $('samples-tbody'),
  toastRegion: $('toast-region'),
};

const historyState = () => ({
  query: cloneJson(state.query),
  selectedNodeId: state.selectedNodeId,
});

function toast(message, type = 'info', action = null) {
  const toastElement = h('div', { className: `toast ${type}`, dataset: { testid: 'toast' } }, [
    document.createTextNode(message),
    action ? h('button', {
      type: 'button',
      dataset: { action: 'toast-action' },
      text: action.label,
    }) : null,
  ]);
  if (action) {
    toastElement.querySelector('[data-action="toast-action"]').addEventListener('click', () => {
      action.run();
      toastElement.remove();
    });
  }
  elements.toastRegion.append(toastElement);
  window.setTimeout(() => toastElement.remove(), action ? 7000 : 4200);
  return toastElement;
}

function setStubUi(mode, message) {
  state.stubMode = mode;
  elements.stubDot.className = `status-dot status-${mode === 'healthy' ? 'healthy' : mode === 'failure' ? 'failure' : mode === 'pending' ? 'pending' : 'unknown'}`;
  elements.stubText.textContent = message ?? (mode === 'healthy' ? 'Go 桩：健康响应' : mode === 'failure' ? 'Go 桩：失败响应' : 'Go 桩状态未知');
  document.querySelectorAll('[data-stub-mode]').forEach((button) => {
    button.setAttribute('aria-pressed', String(button.dataset.stubMode === mode));
  });
}

function updateHistoryButtons() {
  elements.undo.disabled = !history.canUndo();
  elements.redo.disabled = !history.canRedo();
}

function updateSelectedRecordInfo() {
  if (!state.selectedRecordId) {
    elements.selectedRecordInfo.textContent = '未选择结果行；保存查询不会改变此处选择。';
    return;
  }
  const record = records.find((item) => item.id === state.selectedRecordId);
  elements.selectedRecordInfo.textContent = record
    ? `当前结果选择：${record.id} · ${record.customer}；保存查询不会清空或替换该选择。`
    : `当前结果选择：${state.selectedRecordId}`;
}

function renderAll(focus = null) {
  currentResult = evaluator.evaluate(state.query);
  const diagnosticsByNode = new Map();
  for (const diagnostic of currentResult.diagnostics) {
    if (!diagnostic.nodeId) continue;
    if (!diagnosticsByNode.has(diagnostic.nodeId)) diagnosticsByNode.set(diagnostic.nodeId, []);
    diagnosticsByNode.get(diagnostic.nodeId).push(diagnostic);
  }

  renderQueryTree(elements.tree, state.query.root, {
    diagnosticsByNode,
    selectedNodeId: state.selectedNodeId,
    focus,
  });
  renderDiagnostics(elements.diagnosticList, currentResult.diagnostics, {
    focusedNodeId: state.selectedNodeId,
  });

  const errorCount = currentResult.validation.errorCount;
  elements.diagnosticSummary.textContent = currentResult.diagnostics.length === 0
    ? '所有节点通过路径级校验。'
    : `${errorCount} 个错误 / ${currentResult.diagnostics.length} 条诊断，点击条目定位节点。`;
  elements.diagnosticCount.textContent = String(errorCount || currentResult.diagnostics.length);
  elements.diagnosticCount.className = `pill ${errorCount > 0 ? 'pill-error' : 'pill-ok'}`;

  elements.resultCount.textContent = String(currentResult.count);
  elements.sampleTotal.textContent = String(records.length);
  renderResultRows(elements.resultBody, currentResult.rows, { selectedRecordId: state.selectedRecordId });
  updateSelectedRecordInfo();

  const stats = currentResult.stats;
  elements.recomputeInfo.textContent = currentResult.blocked
    ? `循环依赖阻断求值；路径诊断已定位闭合引用。本次重算节点：${stats.recomputedNodeIds.join('、') || '无'}。`
    : `增量重算：重算 ${stats.recomputedNodeIds.length} 个相关节点（${stats.recomputedNodeIds.join('、') || '无'}），复用 ${stats.reusedNodeIds.length} 个缓存节点，谓词求值 ${stats.predicateEvaluations} 次。`;
  updateHistoryButtons();
}

function focusNode(nodeId) {
  if (!nodeId) return;
  state.selectedNodeId = nodeId;
  renderAll();
  const card = elements.tree.querySelector(`[data-node-id="${CSS.escape(nodeId)}"]`);
  card?.scrollIntoView?.({ behavior: 'smooth', block: 'center' });
}

function switchView(view) {
  state.view = view;
  elements.app.dataset.view = view;
  document.querySelectorAll('[data-view-nav]').forEach((button) => {
    button.classList.toggle('is-active', button.dataset.viewNav === view);
  });
  document.querySelectorAll('[data-view-section]').forEach((section) => {
    section.hidden = section.dataset.viewSection !== view;
  });
  if (view !== 'builder') cancelServerTask('leave-view');
  if (view === 'saved') loadSavedQueries();
  if (view === 'samples') renderSamplesTable(elements.samplesHead, elements.samplesBody, SAMPLE_DATA);
}

function applyHistorySnapshot(snapshot) {
  state.query = cloneJson(snapshot.query);
  state.selectedNodeId = snapshot.selectedNodeId ?? null;
  elements.queryName.value = state.query.name ?? '';
}

function runDiscrete(mutator, focus = null) {
  history.commit(historyState());
  mutator();
  history.syncCurrent(historyState());
  renderAll(focus);
}

function loadTemplate(templateId) {
  const template = QUERY_TEMPLATES.find((item) => item.id === templateId);
  if (!template) return;
  runDiscrete(() => {
    state.query = template.build();
    state.selectedNodeId = null;
  });
  elements.templateSelect.value = templateId;
  elements.queryName.value = state.query.name ?? '';
  toast(`已载入模板：${template.label}`, 'success');
}

function loadSavedSnapshot(query, shouldSwitch = true) {
  runDiscrete(() => {
    state.query = cloneJson(query);
    state.selectedNodeId = null;
  });
  elements.queryName.value = state.query.name ?? '';
  if (shouldSwitch) switchView('builder');
  toast('已载入保存的查询快照；可继续编辑或撤销。', 'success');
}

function undoQuery() {
  const snapshot = history.undo();
  if (!snapshot) {
    toast('没有可撤销的操作。', 'info');
    return;
  }
  applyHistorySnapshot(snapshot);
  renderAll();
  toast('已撤销：节点位置与校验状态已恢复。', 'success');
}

function redoQuery() {
  const snapshot = history.redo();
  if (!snapshot) {
    toast('没有可重做的操作。', 'info');
    return;
  }
  applyHistorySnapshot(snapshot);
  renderAll();
  toast('已重做。', 'success');
}

function addNodeToGroup(groupId, kind) {
  const found = findNode(state.query.root, groupId);
  if (!found?.node || found.node.kind !== 'group') return;
  const node = kind === 'condition'
    ? createCondition('amount')
    : kind === 'reference'
      ? createReference('')
      : createGroup('and', []);
  runDiscrete(() => {
    found.node.children.push(node);
    state.selectedNodeId = node.id;
  });
}

function deleteNode(nodeId) {
  const found = findNode(state.query.root, nodeId);
  if (!found) return;
  if (!found.parent) {
    toast('根分组不能删除；可以清空或替换模板。', 'warning');
    return;
  }
  runDiscrete(() => {
    removeNode(state.query.root, nodeId);
    if (state.selectedNodeId === nodeId) state.selectedNodeId = null;
  });
  toast('节点已删除，可使用撤销恢复位置与校验状态。', 'success');
}

function moveNodeButton(nodeId, direction) {
  const found = findNode(state.query.root, nodeId);
  if (!found?.parent) {
    toast('根节点不能移动。', 'warning');
    return;
  }
  const children = found.parent.children;
  const nextIndex = found.index + (direction === 'up' ? -1 : 1);
  if (nextIndex < 0 || nextIndex >= children.length) {
    toast('节点已到达当前分组边界。', 'warning');
    return;
  }
  runDiscrete(() => moveNodeWithinParent(state.query.root, nodeId, direction));
}

function changeConditionField(node, fieldKey) {
  const field = SAMPLE_DATA.fields.find((item) => item.key === fieldKey);
  if (!field) return;
  node.field = fieldKey;
  node.operator = defaultOperatorForField(field);
  node.value = '';
  node.min = '';
  node.max = '';
  node.values = [];
}

function normalizeOperator(node) {
  const field = SAMPLE_DATA.fields.find((item) => item.key === node.field);
  const meta = operatorMeta(field, node.operator);
  if (meta?.needsValues && !Array.isArray(node.values)) node.values = [];
  if (meta?.needsRange) {
    node.min = node.min ?? '';
    node.max = node.max ?? '';
  }
  if (meta?.needsValue && typeof node.value !== 'string') node.value = '';
}

function handleTreeInput(event) {
  const target = event.target.closest?.('[data-node-field]');
  if (!target || target.tagName !== 'INPUT' || !elements.tree.contains(target)) return;
  const nodeId = target.dataset.nodeId;
  const fieldKey = target.dataset.nodeField;
  const focusKey = target.dataset.focusKey ?? `${nodeId}:${fieldKey}`;
  if (editSessionKey !== focusKey) {
    editSessionKey = focusKey;
    editHistoryPushed = false;
  }
  if (!editHistoryPushed) {
    history.commit(historyState());
    editHistoryPushed = true;
  }
  const node = findNode(state.query.root, nodeId)?.node;
  if (!node) return;
  node[fieldKey] = target.value;
  history.syncCurrent(historyState());
  renderAll({ key: focusKey, start: target.selectionStart ?? null, end: target.selectionEnd ?? null });
}

function handleTreeChange(event) {
  const checkbox = event.target.closest?.('[data-enum-option]');
  if (checkbox && elements.tree.contains(checkbox)) {
    const nodeId = checkbox.dataset.nodeId;
    const optionValue = checkbox.dataset.enumOption;
    runDiscrete(() => {
      const node = findNode(state.query.root, nodeId)?.node;
      if (!node) return;
      node.values = Array.isArray(node.values) ? node.values : [];
      const index = node.values.indexOf(optionValue);
      if (checkbox.checked && index < 0) node.values.push(optionValue);
      if (!checkbox.checked && index >= 0) node.values.splice(index, 1);
    });
    return;
  }

  const target = event.target.closest?.('select[data-node-field]');
  if (!target || !elements.tree.contains(target)) return;
  const nodeId = target.dataset.nodeId;
  const fieldKey = target.dataset.nodeField;
  const focusKey = target.dataset.focusKey ?? `${nodeId}:${fieldKey}`;
  runDiscrete(() => {
    const node = findNode(state.query.root, nodeId)?.node;
    if (!node) return;
    if (fieldKey === 'field') changeConditionField(node, target.value);
    else {
      node[fieldKey] = target.value;
      if (fieldKey === 'operator') normalizeOperator(node);
    }
  }, { key: focusKey });
}

function handleTreeClick(event) {
  const actionElement = event.target.closest?.('[data-action]');
  if (!actionElement || !elements.tree.contains(actionElement)) return;
  const action = actionElement.dataset.action;
  const nodeId = actionElement.dataset.nodeId;
  if (action === 'add-condition') addNodeToGroup(nodeId, 'condition');
  if (action === 'add-group') addNodeToGroup(nodeId, 'group');
  if (action === 'add-reference') addNodeToGroup(nodeId, 'reference');
  if (action === 'delete-node') deleteNode(nodeId);
  if (action === 'move-up') moveNodeButton(nodeId, 'up');
  if (action === 'move-down') moveNodeButton(nodeId, 'down');
}

async function refreshStubState() {
  setStubUi('pending', '正在连接本地 Go 接口桩…');
  try {
    const statePayload = await api.getStubState();
    const mode = statePayload.mode === 'failure' ? 'failure' : 'healthy';
    setStubUi(mode, statePayload.message ?? (mode === 'healthy' ? 'Go 桩：健康响应' : 'Go 桩：失败响应'));
  } catch (error) {
    setStubUi('unknown', `Go 桩未连接：${error instanceof ApiError ? error.message : '请先运行 go run .'}`);
  }
}

async function changeStubMode(mode) {
  try {
    const statePayload = await api.setStubMode(mode);
    setStubUi(statePayload.mode === 'failure' ? 'failure' : 'healthy', statePayload.message ?? 'Go 桩状态已切换');
    toast(mode === 'healthy' ? '接口桩已切换为健康响应，可以重试。' : '接口桩已切换为失败响应。', mode === 'healthy' ? 'success' : 'warning');
  } catch (error) {
    toast(`切换接口桩失败：${error instanceof ApiError ? error.message : error.message}`, 'error');
  }
}

function setServerUi(kind, message, response = undefined) {
  elements.serverStatus.className = `server-status is-${kind}`;
  elements.serverStatus.dataset.state = kind;
  elements.serverStatus.textContent = message;
  if (response !== undefined) renderServerResponse(elements.serverResponse, response);
  elements.runServer.disabled = kind === 'pending';
  elements.cancelServer.disabled = kind !== 'pending';
  elements.retryServer.disabled = kind !== 'failure';
}

function cancelServerTask(reason = 'user-cancelled') {
  if (!serverTask.active) return false;
  serverTask.cancel(reason);
  setServerUi('cancelled', '任务已取消；旧响应的代际令牌已失效，不会再改变当前界面。');
  toast('已取消多维筛选查询中的任务。', 'warning');
  return true;
}

async function runServerQuery() {
  const session = serverTask.start('builder-evaluate');
  setServerUi('pending', '正在请求 Go 多维筛选查询接口（延迟样例约 700ms）…');
  try {
    const response = await api.evaluateBuilder(state.query, { signal: session.signal, delayMs: 700 });
    if (!session.isCurrent()) return;
    const data = response.data ?? response;
    const serverCount = data.count ?? data.result?.count;
    setServerUi(
      'healthy',
      `Go 健康响应已返回：服务端计数 ${serverCount ?? '—'}；本地样例即时计数 ${currentResult.count}。`,
      response,
    );
    toast('Go 接口健康响应已写入联调面板。', 'success');
  } catch (error) {
    if (isAbortError(error) || !session.isCurrent()) return;
    const message = error instanceof ApiError ? error.message : error.message ?? '服务端请求失败';
    setServerUi('failure', `Go 失败响应：${message}。切换为健康响应后可点击“本地重试”。`, error.details ?? { code: error.code, message });
    toast('Go 接口返回失败，保留当前本地结果，可本地重试。', 'error', { label: '重试', run: () => runServerQuery() });
  }
}

async function saveQuery() {
  if (saveInFlight) {
    toast('同类保存动作尚未返回，构建器保持未完成且不会重复保存。', 'warning');
    return;
  }
  saveInFlight = true;
  elements.save.disabled = true;
  elements.save.classList.add('is-loading');
  elements.save.textContent = '保存中…';
  elements.save.dataset.state = 'saving';
  elements.save.setAttribute('aria-busy', 'true');

  const payload = {
    name: state.query.name?.trim() || '未命名查询',
    query: cloneJson(state.query),
    resultCount: currentResult.count,
    total: records.length,
    selectedRecordId: state.selectedRecordId,
    requestedAt: new Date().toISOString(),
  };

  try {
    const response = await api.saveQuery(payload);
    const saved = response.data?.savedQuery ?? response.savedQuery;
    if (saved) {
      state.savedQueries = [saved, ...state.savedQueries.filter((item) => item.id !== saved.id)];
      elements.savedBadge.textContent = String(state.savedQueries.length);
      renderSavedList(elements.savedList, state.savedQueries);
    }
    toast(`查询“${payload.name}”已保存；当前结果行选择未改变。`, 'success');
  } catch (error) {
    const message = error instanceof ApiError ? error.message : error.message;
    toast(`保存返回前失败：${message}`, 'error', { label: '重试保存', run: () => saveQuery() });
  } finally {
    saveInFlight = false;
    elements.save.disabled = false;
    elements.save.classList.remove('is-loading');
    elements.save.textContent = '保存查询';
    delete elements.save.dataset.state;
    elements.save.removeAttribute('aria-busy');
  }
}

async function loadSavedQueries() {
  try {
    const response = await api.listQueries();
    const list = response.data?.queries ?? response.queries ?? [];
    state.savedQueries = list;
    elements.savedBadge.textContent = String(list.length);
    renderSavedList(elements.savedList, list);
  } catch (error) {
    elements.savedBadge.textContent = String(state.savedQueries.length);
    renderSavedList(elements.savedList, state.savedQueries);
    if (state.view === 'saved') {
      toast(`无法读取已保存查询：${error instanceof ApiError ? error.message : error.message}`, 'error');
    }
  }
}

async function deleteSavedQuery(savedId) {
  try {
    await api.deleteQuery(savedId);
    state.savedQueries = state.savedQueries.filter((item) => item.id !== savedId);
    elements.savedBadge.textContent = String(state.savedQueries.length);
    renderSavedList(elements.savedList, state.savedQueries);
    toast('已删除保存快照。', 'success');
  } catch (error) {
    toast(`删除失败：${error instanceof ApiError ? error.message : error.message}`, 'error');
  }
}

function handleDrop(event) {
  event.preventDefault();
  const card = event.target.closest?.('.node-card');
  if (!dragNodeId || !card) return;
  const targetId = card.dataset.nodeId;
  const childrenZone = event.target.closest?.('.tree-children');
  const rect = card.getBoundingClientRect();
  const position = childrenZone && card.dataset.nodeKind === 'group'
    ? 'inside'
    : event.clientY < rect.top + rect.height / 2 ? 'before' : 'after';
  clearDropMarkers();
  if (dragNodeId === targetId) return;
  let result;
  runDiscrete(() => {
    result = moveNode(state.query.root, dragNodeId, targetId, position);
  });
  if (!result?.ok) {
    toast(result?.reason === 'descendant-drop' ? '不能把分组拖入它自己的子树。' : '节点移动失败。', 'warning');
  } else {
    toast('节点位置已更新，撤销可恢复原位置。', 'success');
  }
  dragNodeId = null;
}

function clearDropMarkers() {
  elements.tree.querySelectorAll('.drop-before,.drop-after,.drop-inside').forEach((node) => {
    node.classList.remove('drop-before', 'drop-after', 'drop-inside');
  });
}

function exposeDebugApi() {
  window.__QB__ = {
    getState: () => ({
      view: state.view,
      query: cloneJson(state.query),
      selectedNodeId: state.selectedNodeId,
      selectedRecordId: state.selectedRecordId,
      count: currentResult.count,
      diagnostics: currentResult.diagnostics,
      saveInFlight,
      serverActive: serverTask.active,
      savedQueries: cloneJson(state.savedQueries),
    }),
    loadTemplate,
    loadSavedSnapshot,
    focusNode,
    switchView,
    undo: undoQuery,
    redo: redoQuery,
    saveQuery,
    runServerQuery,
    cancelServerTask,
    retryServerQuery: runServerQuery,
    changeStubMode,
    refreshStubState,
    loadSavedQueries,
    deleteSavedQuery,
    evaluator,
  };
}

function wireEvents() {
  document.querySelectorAll('[data-view-nav]').forEach((button) => {
    button.addEventListener('click', () => switchView(button.dataset.viewNav));
  });

  elements.templateSelect.addEventListener('change', (event) => loadTemplate(event.target.value));
  $('add-root-group').addEventListener('click', () => addNodeToGroup(state.query.root.id, 'group'));
  elements.undo.addEventListener('click', undoQuery);
  elements.redo.addEventListener('click', redoQuery);
  elements.save.addEventListener('click', saveQuery);

  elements.queryName.addEventListener('input', (event) => {
    state.query.name = event.target.value;
    history.syncCurrent(historyState());
  });

  elements.tree.addEventListener('click', handleTreeClick);
  elements.tree.addEventListener('input', handleTreeInput);
  elements.tree.addEventListener('change', handleTreeChange);
  elements.tree.addEventListener('focusout', (event) => {
    if (event.target.matches?.('[data-node-field]')) {
      editSessionKey = null;
      editHistoryPushed = false;
    }
  });

  elements.tree.addEventListener('dragstart', (event) => {
    const handle = event.target.closest?.('[data-action="drag-start"]');
    if (!handle) return;
    dragNodeId = handle.dataset.nodeId;
    event.dataTransfer?.setData('text/plain', dragNodeId);
    if (event.dataTransfer) event.dataTransfer.effectAllowed = 'move';
    handle.closest('.node-card')?.classList.add('dragging');
  });
  elements.tree.addEventListener('dragover', (event) => {
    const card = event.target.closest?.('.node-card');
    if (!card || !dragNodeId) return;
    event.preventDefault();
    clearDropMarkers();
    const childrenZone = event.target.closest?.('.tree-children');
    if (childrenZone && card.dataset.nodeKind === 'group') {
      card.classList.add('drop-inside');
      return;
    }
    const rect = card.getBoundingClientRect();
    card.classList.add(event.clientY < rect.top + rect.height / 2 ? 'drop-before' : 'drop-after');
  });
  elements.tree.addEventListener('drop', handleDrop);
  elements.tree.addEventListener('dragend', () => {
    dragNodeId = null;
    clearDropMarkers();
    elements.tree.querySelectorAll('.dragging').forEach((node) => node.classList.remove('dragging'));
  });

  elements.diagnosticList.addEventListener('click', (event) => {
    const item = event.target.closest?.('[data-action="focus-diagnostic"]');
    if (item?.dataset.nodeId) focusNode(item.dataset.nodeId);
  });

  elements.resultBody.addEventListener('click', (event) => {
    const row = event.target.closest?.('[data-action="select-record"]');
    if (!row) return;
    state.selectedRecordId = row.dataset.recordId;
    renderResultRows(elements.resultBody, currentResult.rows, { selectedRecordId: state.selectedRecordId });
    updateSelectedRecordInfo();
  });

  elements.savedList.addEventListener('click', async (event) => {
    const button = event.target.closest?.('[data-action]');
    if (!button) return;
    const savedId = button.dataset.savedId;
    if (button.dataset.action === 'load-saved') {
      const saved = state.savedQueries.find((item) => item.id === savedId);
      if (saved?.query) loadSavedSnapshot(saved.query, true);
    }
    if (button.dataset.action === 'delete-saved') await deleteSavedQuery(savedId);
  });

  $('refresh-saved').addEventListener('click', loadSavedQueries);
  $('stub-refresh').addEventListener('click', refreshStubState);
  document.querySelectorAll('[data-stub-mode]').forEach((button) => {
    button.addEventListener('click', () => changeStubMode(button.dataset.stubMode));
  });

  elements.runServer.addEventListener('click', runServerQuery);
  elements.cancelServer.addEventListener('click', () => cancelServerTask('user-cancelled'));
  elements.retryServer.addEventListener('click', runServerQuery);

  document.addEventListener('keydown', (event) => {
    const mod = event.ctrlKey || event.metaKey;
    if (!mod) return;
    const key = event.key.toLowerCase();
    if (key === 'z' && !event.shiftKey) {
      event.preventDefault();
      undoQuery();
    } else if (key === 'y' || (key === 'z' && event.shiftKey)) {
      event.preventDefault();
      redoQuery();
    }
  });
}

// __EVENT_WIRING__

// __EVENT_WIRING__

function init() {
  for (const template of QUERY_TEMPLATES) {
    const option = h('option', { attrs: { value: template.id }, text: template.label });
    if (template.id === 'default') option.selected = true;
    elements.templateSelect.append(option);
  }
  renderSamplesTable(elements.samplesHead, elements.samplesBody, SAMPLE_DATA);
  renderAll();
  wireEvents();
  refreshStubState();
  loadSavedQueries();
  exposeDebugApi();
}

init();
