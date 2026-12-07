import { buildDiffIndex, closedCompare, resolveSelectedRow, summarize } from './diff-index.js';

const STORAGE_KEY = 'snapshot-comparator:working-data';

const state = {
  working: [],
  snapshots: [],
  compare: {
    open: false,
    base: '',
    head: '',
    diff: null,
    index: new Map(),
    selectedId: null,
    selectedRow: null,
    baseVersion: null,
    headVersion: null,
    failure: null,
  },
  // Last version stamps seen from the server. After the page returns from the
  // background these are compared against fresh stamps to detect stale state.
  lastResponseVersion: null,
  failure: null,
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  let response;
  try {
    response = await fetch(path, {
      headers: { 'Content-Type': 'application/json' },
      ...options,
    });
  } catch (err) {
    const wrapped = new Error(`无法连接本地服务：${err.message}`);
    wrapped.network = true;
    throw wrapped;
  }

  const responseVersion = response.headers.get('X-Response-Version');
  const snapshotVersion = response.headers.get('X-Snapshot-Version');

  let payload = null;
  const text = await response.text();
  if (text) {
    try {
      payload = JSON.parse(text);
    } catch {
      payload = { error: text };
    }
  }

  if (!response.ok) {
    const err = new Error(payload?.error || `请求失败（${response.status}）`);
    err.status = response.status;
    err.corrupt = Boolean(payload?.corrupt);
    err.responseVersion = responseVersion;
    throw err;
  }

  return { payload, responseVersion, snapshotVersion };
}

function setStatus(message, isError = false) {
  const line = $('statusLine');
  line.textContent = message || '';
  line.classList.toggle('error', isError);
}

function showFailure(message) {
  state.failure = message;
  setStatus(message, true);
}

function clearFailure() {
  state.failure = null;
  setStatus('');
}
function loadWorking() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    state.working = raw ? JSON.parse(raw) : demoData();
  } catch {
    state.working = demoData();
  }
  if (!Array.isArray(state.working)) {
    state.working = demoData();
  }
}

function persistWorking() {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(state.working));
  scheduleWorkingRefresh();
}

let workingRefreshTimer = null;

// Editing working data invalidates an open comparison only when the head is
// the live working set. Debounce so rapid edits do not flood the server.
function scheduleWorkingRefresh() {
  if (!state.compare.open || state.compare.head !== 'working') {
    return;
  }
  clearTimeout(workingRefreshTimer);
  workingRefreshTimer = setTimeout(() => {
    runDiff({ keepSelection: true });
  }, 250);
}

function newID() {
  return `e-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

function demoData() {
  return [
    { id: newID(), fields: { name: 'Alpha', role: 'admin', level: 3 } },
    { id: newID(), fields: { name: 'Bravo', role: 'user', level: 1 } },
    { id: newID(), fields: { name: 'Charlie', role: 'user', level: 2 } },
  ];
}

function fieldNames(entities) {
  const names = new Set();
  entities.forEach((entity) => {
    Object.keys(entity.fields || {}).forEach((name) => names.add(name));
  });
  return [...names].sort();
}

function renderGrid() {
  const host = $('gridHost');
  if (state.working.length === 0) {
    host.innerHTML = '<p class="empty-hint">暂无记录，点击“新增记录”或“载入示例数据”。</p>';
    return;
  }

  const columns = fieldNames(state.working);
  const table = document.createElement('table');
  table.className = 'grid-table';

  const thead = document.createElement('thead');
  const headRow = document.createElement('tr');
  ['#', 'ID', ...columns, ''].forEach((label) => {
    const th = document.createElement('th');
    th.textContent = label;
    headRow.append(th);
  });
  thead.append(headRow);

  const tbody = document.createElement('tbody');
  state.working.forEach((entity, row) => {
    const tr = document.createElement('tr');
    tr.dataset.id = entity.id;

    const indexCell = document.createElement('td');
    indexCell.className = 'pos';
    indexCell.textContent = row;
    tr.append(indexCell);

    const idCell = document.createElement('td');
    idCell.className = 'snapshot-meta';
    idCell.textContent = entity.id;
    tr.append(idCell);

    columns.forEach((column) => {
      const td = document.createElement('td');
      const input = document.createElement('input');
      input.value = entity.fields?.[column] ?? '';
      input.setAttribute('aria-label', `${entity.id} ${column}`);
      input.addEventListener('change', () => {
        entity.fields[column] = input.value;
        persistWorking();
      });
      td.append(input);
      tr.append(td);
    });

    const actionCell = document.createElement('td');
    const moveUp = document.createElement('button');
    moveUp.type = 'button';
    moveUp.textContent = '上移';
    moveUp.disabled = row === 0;
    moveUp.addEventListener('click', () => moveRow(row, -1));

    const moveDown = document.createElement('button');
    moveDown.type = 'button';
    moveDown.textContent = '下移';
    moveDown.disabled = row === state.working.length - 1;
    moveDown.addEventListener('click', () => moveRow(row, 1));

    const remove = document.createElement('button');
    remove.type = 'button';
    remove.className = 'danger';
    remove.textContent = '删除';
    remove.addEventListener('click', () => removeRow(entity.id));

    actionCell.append(moveUp, moveDown, remove);
    tr.append(actionCell);
    tbody.append(tr);
  });

  table.append(thead, tbody);
  host.replaceChildren(table);
}

function moveRow(row, delta) {
  const target = row + delta;
  if (target < 0 || target >= state.working.length) {
    return;
  }
  const [moved] = state.working.splice(row, 1);
  state.working.splice(target, 0, moved);
  persistWorking();
  renderGrid();
}

function removeRow(id) {
  state.working = state.working.filter((entity) => entity.id !== id);
  persistWorking();
  renderGrid();
}

function addRow() {
  const columns = fieldNames(state.working);
  const fields = {};
  columns.forEach((column) => {
    fields[column] = '';
  });
  state.working.push({ id: newID(), fields });
  persistWorking();
  renderGrid();
}
async function refreshSnapshots() {
  try {
    const { payload, responseVersion } = await api('/api/snapshots');
    state.snapshots = payload;
    state.lastResponseVersion = responseVersion;
    clearFailure();
  } catch (err) {
    showFailure(`快照列表加载失败：${err.message}`);
    state.snapshots = [];
  }
  renderSnapshotList();
  syncCompareSelectors();
}

function renderSnapshotList() {
  const list = $('snapshotList');
  list.replaceChildren();

  if (state.snapshots.length === 0) {
    const hint = document.createElement('p');
    hint.className = 'empty-hint';
    hint.textContent = '还没有快照。保存当前工作数据以创建第一个快照。';
    list.append(hint);
    return;
  }

  state.snapshots.forEach((meta) => {
    const item = document.createElement('li');
    item.className = 'snapshot-item';
    if (meta.corrupt) {
      item.classList.add('corrupt');
    }

    const name = document.createElement('div');
    name.className = 'snapshot-name';
    name.textContent = meta.name;
    item.append(name);

    if (meta.corrupt) {
      const warn = document.createElement('div');
      warn.className = 'notice error';
      warn.textContent = '快照文件已损坏，数据无法恢复。可删除后重新创建。';
      item.append(warn);
    } else {
      const detail = document.createElement('div');
      detail.className = 'snapshot-meta';
      detail.textContent =
        `${meta.entityCount} 条记录 · ${new Date(meta.createdAt).toLocaleString()}`;
      item.append(detail);

      const version = document.createElement('div');
      version.className = 'snapshot-meta';
      version.textContent = `版本 ${meta.version.slice(0, 12)}…`;
      item.append(version);
    }

    const actions = document.createElement('div');
    actions.className = 'snapshot-actions';

    if (!meta.corrupt) {
      const compareBtn = document.createElement('button');
      compareBtn.type = 'button';
      compareBtn.textContent = '作为基准比较';
      compareBtn.addEventListener('click', () => openCompare(meta.name));
      actions.append(compareBtn);
    }

    const deleteBtn = document.createElement('button');
    deleteBtn.type = 'button';
    deleteBtn.className = 'danger';
    deleteBtn.textContent = '删除';
    deleteBtn.addEventListener('click', () => confirmDelete(meta.name));
    actions.append(deleteBtn);

    item.append(actions);
    list.append(item);
  });
}

async function saveSnapshot() {
  const name = window.prompt('为新快照命名：', `snapshot-${state.snapshots.length + 1}`);
  if (name == null || name.trim() === '') {
    return;
  }
  const trimmed = name.trim();
  if (!/^[\p{L}\p{N} ._-]+$/u.test(trimmed) || trimmed === '.' || trimmed === '..') {
    showFailure('快照名称只能包含字母、数字、空格、点、下划线和连字符。');
    return;
  }
  try {
    await api('/api/snapshots', {
      method: 'POST',
      body: JSON.stringify({ name: trimmed, entities: state.working }),
    });
    setStatus(`快照 “${trimmed}” 已保存`);
    await refreshSnapshots();
  } catch (err) {
    showFailure(`保存快照失败：${err.message}`);
  }
}

function confirmDelete(name) {
  openModal({
    title: `删除快照 “${name}”？`,
    body: '删除后无法恢复。',
    confirmLabel: '删除',
    danger: true,
    onConfirm: async () => {
      try {
        await api(`/api/snapshots/${encodeURIComponent(name)}`, { method: 'DELETE' });
        if (state.compare.base === name || state.compare.head === name) {
          closeCompare();
        }
        await refreshSnapshots();
      } catch (err) {
        showFailure(`删除快照失败：${err.message}`);
      }
    },
  });
}
function openModal({ title, body, confirmLabel, danger, onConfirm }) {
  const host = $('modalHost');
  host.replaceChildren();

  const backdrop = document.createElement('div');
  backdrop.className = 'modal-backdrop';
  const modal = document.createElement('div');
  modal.className = 'modal';

  const heading = document.createElement('h3');
  heading.textContent = title;
  const text = document.createElement('p');
  text.textContent = body;

  const actions = document.createElement('div');
  actions.className = 'modal-actions';
  const cancel = document.createElement('button');
  cancel.type = 'button';
  cancel.textContent = '取消';
  const confirm = document.createElement('button');
  confirm.type = 'button';
  confirm.textContent = confirmLabel || '确定';
  if (danger) {
    confirm.className = 'danger';
  }

  function close() {
    host.replaceChildren();
  }
  cancel.addEventListener('click', close);
  backdrop.addEventListener('click', (event) => {
    if (event.target === backdrop) {
      close();
    }
  });
  confirm.addEventListener('click', async () => {
    close();
    await onConfirm();
  });

  actions.append(cancel, confirm);
  modal.append(heading, text, actions);
  backdrop.append(modal);
  host.append(backdrop);
}

function healthySnapshots() {
  return state.snapshots.filter((meta) => !meta.corrupt).map((meta) => meta.name);
}

function syncCompareSelectors() {
  if (!state.compare.open) {
    return;
  }
  const names = healthySnapshots();
  fillSelect($('baseSelect'), names, state.compare.base);
  fillSelect($('headSelect'), ['working', ...names], state.compare.head);

  // The selectors fall back to their first option when a previously selected
  // snapshot disappeared. Write the effective values back to state so the
  // diff never runs against a stale name.
  state.compare.base = $('baseSelect').value;
  state.compare.head = $('headSelect').value;
}

function fillSelect(select, options, selected) {
  const previous = selected || select.value;
  select.replaceChildren();
  options.forEach((value) => {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = value === 'working' ? '当前工作数据（未保存）' : value;
    select.append(option);
  });
  if (options.includes(previous)) {
    select.value = previous;
  } else if (options.length > 0) {
    select.value = options[0];
  }
}

async function openCompare(baseName) {
  state.compare.open = true;
  state.compare.selectedId = null;
  state.compare.selectedRow = null;
  state.compare.failure = null;
  $('comparePanel').hidden = false;

  const names = healthySnapshots();
  if (names.length === 0) {
    state.compare.base = '';
    state.compare.head = 'working';
    fillSelect($('baseSelect'), [], '');
    fillSelect($('headSelect'), ['working'], 'working');
    renderDiffFailure('没有可用的基准快照，请先保存一个健康快照。');
    return;
  }
  const initialBase = names.includes(baseName) ? baseName : names[0] || '';
  state.compare.base = initialBase;
  state.compare.head = 'working';
  fillSelect($('baseSelect'), names, initialBase);
  fillSelect($('headSelect'), ['working', ...names], 'working');

  await runDiff({ keepSelection: false });
}

// closeCompare hides the panel without touching working data or snapshots:
// closing comparison must preserve the current data exactly as-is.
function closeCompare() {
  const reset = closedCompare(state.working);
  state.compare = { ...state.compare, ...reset.compare };
  $('comparePanel').hidden = true;
  $('diffHost').replaceChildren();
  $('compareSummary').replaceChildren();
  clearFailure();
}
async function runDiff({ keepSelection = true } = {}) {
  const compare = state.compare;
  if (!compare.base || !compare.head) {
    renderDiffFailure('请选择有效的基准快照与对照对象。');
    return;
  }

  const previousSelectedId = compare.selectedId;
  try {
    let result;
    if (compare.head === 'working') {
      result = await api('/api/diff', {
        method: 'POST',
        body: JSON.stringify({ base: compare.base, entities: state.working }),
      });
    } else {
      const query = new URLSearchParams({ base: compare.base, head: compare.head });
      result = await api(`/api/diff?${query.toString()}`);
    }

    const diff = result.payload;
    const versions = (result.snapshotVersion || '').split(',');
    compare.baseVersion = versions[0] || null;
    compare.headVersion = versions[1] || (compare.head === 'working' ? 'working' : null);
    state.lastResponseVersion = result.responseVersion;

    compare.diff = diff;
    compare.index = buildDiffIndex(diff.entries || []);

    // Baseline switch: the diff index changes, so re-resolve the selection by
    // stable ID. This never highlights a different record.
    const resolved = keepSelection
      ? resolveSelectedRow(previousSelectedId, diff.entries || [])
      : { selectedId: null, selectedRow: null };
    compare.selectedId = resolved.selectedId;
    compare.selectedRow = resolved.selectedRow;
    compare.failure = null;

    clearFailure();
    renderDiff();
  } catch (err) {
    compare.diff = null;
    compare.index = new Map();
    compare.selectedId = null;
    compare.selectedRow = null;
    compare.failure = err;
    if (err.corrupt) {
      renderDiffFailure(
        `基准或对照快照已损坏且无法恢复，请删除损坏快照后重新比较。详情：${err.message}`,
      );
    } else {
      renderDiffFailure(`比较失败：${err.message}`);
    }
  }
}

function renderDiffFailure(message) {
  const host = $('diffHost');
  host.replaceChildren();
  const notice = document.createElement('div');
  notice.className = 'notice error';
  notice.textContent = message;
  host.append(notice);
  $('compareSummary').replaceChildren();
  showFailure(message);
}
const KIND_LABELS = {
  added: '新增',
  deleted: '删除',
  moved: '移动',
  changed: '值变化',
  unchanged: '未变化',
};

function renderDiff() {
  const compare = state.compare;
  const diff = compare.diff;
  if (!diff) {
    return;
  }

  renderSummary(diff);

  const host = $('diffHost');
  host.replaceChildren();

  if (diff.entries.length === 0) {
    const hint = document.createElement('p');
    hint.className = 'empty-hint';
    hint.textContent = '两个快照都不包含记录。';
    host.append(hint);
    return;
  }

  const columns = new Set();
  diff.entries.forEach((entry) => {
    Object.keys(entry.base?.fields || {}).forEach((name) => columns.add(name));
    Object.keys(entry.head?.fields || {}).forEach((name) => columns.add(name));
    (entry.fields || []).forEach((change) => columns.add(change.field));
  });
  const orderedColumns = [...columns].sort();

  const table = document.createElement('table');
  table.className = 'diff-table';
  const thead = document.createElement('thead');
  const headRow = document.createElement('tr');
  ['状态', 'ID', '基准位置', '对照位置', ...orderedColumns].forEach((label) => {
    const th = document.createElement('th');
    th.textContent = label;
    headRow.append(th);
  });
  thead.append(headRow);

  const tbody = document.createElement('tbody');
  diff.entries.forEach((entry, row) => {
    const tr = document.createElement('tr');
    tr.dataset.id = entry.id;
    tr.tabIndex = 0;
    if (entry.id === compare.selectedId) {
      tr.classList.add('row-selected');
    }

    const kindCell = document.createElement('td');
    const badge = document.createElement('span');
    badge.className = `badge ${entry.kind}`;
    badge.textContent = badgeText(entry);
    kindCell.append(badge);
    tr.append(kindCell);

    const idCell = document.createElement('td');
    idCell.className = 'snapshot-meta';
    idCell.textContent = entry.id;
    tr.append(idCell);

    const basePos = document.createElement('td');
    basePos.className = 'pos';
    basePos.textContent = entry.baseIndex >= 0 ? entry.baseIndex : '—';
    tr.append(basePos);

    const headPos = document.createElement('td');
    headPos.className = 'pos';
    headPos.textContent = entry.headIndex >= 0 ? entry.headIndex : '—';
    tr.append(headPos);

    const changedFields = new Map((entry.fields || []).map((change) => [change.field, change]));
    orderedColumns.forEach((column) => {
      const td = document.createElement('td');
      const change = changedFields.get(column);
      if (change) {
        td.className = 'field-changed';
        td.append(renderValuePair(change.base, change.head));
      } else {
        const value = entry.head?.fields?.[column] ?? entry.base?.fields?.[column];
        td.textContent = value == null ? '—' : String(value);
      }
      tr.append(td);
    });

    tr.addEventListener('click', () => selectDiffRow(entry.id));
    tr.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        selectDiffRow(entry.id);
      }
    });
    tbody.append(tr);
  });

  table.append(thead, tbody);
  host.append(table);
}

function badgeText(entry) {
  const parts = [KIND_LABELS[entry.kind] || entry.kind];
  if (entry.moved && entry.kind !== 'moved') {
    parts.push(KIND_LABELS.moved);
  }
  return parts.join(' + ');
}

function renderValuePair(base, head) {
  const pair = document.createElement('div');
  pair.className = 'value-pair';

  const oldValue = document.createElement('span');
  oldValue.className = 'value-old';
  oldValue.textContent = base == null ? '（无）' : String(base);

  const newValue = document.createElement('span');
  newValue.className = 'value-new';
  newValue.textContent = head == null ? '（已删除）' : String(head);

  pair.append(oldValue, newValue);
  return pair;
}

function renderSummary(diff) {
  const counts = summarize(diff);
  const host = $('compareSummary');
  host.replaceChildren();
  [
    ['added', `新增 ${counts.added}`],
    ['deleted', `删除 ${counts.deleted}`],
    ['moved', `移动 ${counts.moved}`],
    ['changed', `值变化 ${counts.changed}`],
    ['unchanged', `未变化 ${counts.unchanged}`],
  ].forEach(([kind, label]) => {
    const chip = document.createElement('span');
    chip.className = `chip ${kind}`;
    chip.textContent = label;
    host.append(chip);
  });
}

function selectDiffRow(id) {
  const compare = state.compare;
  compare.selectedId = id;
  compare.selectedRow = compare.index.get(id) ?? null;
  document.querySelectorAll('.diff-table tr.row-selected').forEach((row) => {
    row.classList.remove('row-selected');
  });
  const row = document.querySelector(`.diff-table tr[data-id="${cssEscape(id)}"]`);
  row?.classList.add('row-selected');
}

function cssEscape(value) {
  if (window.CSS && typeof window.CSS.escape === 'function') {
    return window.CSS.escape(value);
  }
  return value.replace(/(["\\])/g, '\\$1');
}
// handleVisibilityChange re-validates server state when the page returns from
// the background. Snapshot metadata and any open comparison are refreshed; if
// the server is unreachable, a snapshot is corrupt, or version stamps moved,
// the panel switches to an explicit, explainable error instead of showing
// stale results as if they were current.
async function handleVisibilityChange() {
  if (document.visibilityState !== 'visible') {
    return;
  }

  const previousResponseVersion = state.lastResponseVersion;
  try {
    const { payload, responseVersion } = await api('/api/snapshots');
    const versionMoved =
      previousResponseVersion != null &&
      responseVersion != null &&
      previousResponseVersion !== responseVersion;

    state.snapshots = payload;
    state.lastResponseVersion = responseVersion;
    renderSnapshotList();

    if (state.compare.open) {
      const names = healthySnapshots();
      if (names.length === 0 || !state.compare.base) {
        renderDiffFailure('没有可用的基准快照，请先保存一个健康快照。');
        return;
      }
      if (!names.includes(state.compare.base)) {
        renderDiffFailure('先前选择的基准快照已不存在或损坏，请重新选择基准。');
        syncCompareSelectors();
        return;
      }
      syncCompareSelectors();
      await runDiff({ keepSelection: true });
      if (state.compare.failure) {
        return;
      }
      if (versionMoved) {
        setStatus('检测到快照在页面后台期间发生变化，已重新加载比较结果。');
      }
    } else {
      clearFailure();
    }
  } catch (err) {
    const message = err.corrupt
      ? `快照已损坏且无法恢复：${err.message}`
      : `页面返回后无法确认数据状态：${err.message}`;
    showFailure(message);
    if (state.compare.open) {
      renderDiffFailure(`${message} 当前显示可能已过期，请恢复服务后重试。`);
    }
  }
}

function bindEvents() {
  $('addRowBtn').addEventListener('click', addRow);
  $('loadDemoBtn').addEventListener('click', () => {
    state.working = demoData();
    persistWorking();
    renderGrid();
  });
  $('saveSnapshotBtn').addEventListener('click', saveSnapshot);
  $('closeCompareBtn').addEventListener('click', closeCompare);

  $('baseSelect').addEventListener('change', async (event) => {
    state.compare.base = event.target.value;
    // Switching the baseline rebuilds the diff index; selection follows the
    // stable entity ID rather than a row position.
    await runDiff({ keepSelection: true });
  });

  $('headSelect').addEventListener('change', async (event) => {
    state.compare.head = event.target.value;
    await runDiff({ keepSelection: true });
  });

  document.addEventListener('visibilitychange', handleVisibilityChange);
}

async function init() {
  loadWorking();
  renderGrid();
  bindEvents();
  await refreshSnapshots();
}

init();
