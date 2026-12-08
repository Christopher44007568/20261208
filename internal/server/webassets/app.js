import { renderGraph, KIND_LABEL, STATUS_LABEL, kindLabel, statusLabel } from './graph-view.js';
import { commitSnapshot, failureReason } from './sync.js';

// 文档引用图编辑器前端控制器。
// 关键不变量：图谱视图与列表视图只从同一个已提交快照 S 渲染；任何写操作
// 成功后才整体替换 S 并重绘全部视图，失败只提示服务端给出的原因。

const $ = (id) => document.getElementById(id);

const S = {
  version: 0,
  nodes: [],
  refs: [],
  health: { validCount: 0, circularCount: 0, danglingCount: 0, circularRefs: [], danglingRefs: [] },
  canUndo: false,
  undoLabel: '',
  view: 'graph',
  selectedBizNo: null,
  selectedRefId: null,
  pendingDeleteBizNo: null,
  busy: false,
  flashBizNo: null,
  flashRefId: null,
  addTextTouched: false,
};

function esc(value) {
  return String(value == null ? '' : value).replace(/[&<>"']/g, (c) => (
    { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]
  ));
}

async function api(path, body) {
  const options = body === undefined
    ? {}
    : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const response = await fetch(path, options);
  let data = null;
  try { data = await response.json(); } catch (_) { /* non-JSON error */ }
  if (!response.ok) {
    throw new Error((data && data.error) || `请求失败（HTTP ${response.status}）`);
  }
  return data;
}

function toast(message, type = 'info') {
  const stack = $('toasts');
  const el = document.createElement('div');
  el.className = `toast ${type}`;
  el.dataset.testid = 'toast-item';
  el.textContent = message;
  stack.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; }, 3400);
  setTimeout(() => el.remove(), 3800);
}

function openModal(id) { const el = $(id); if (el) el.hidden = false; }
function closeModal(id) { const el = $(id); if (el) el.hidden = true; }

// adoptState is the single client-side commit point. A rejected snapshot leaves
// both views on the previous complete state.
function adoptState(st) {
  const verdict = commitSnapshot(st);
  if (!verdict.ok) {
    toast(verdict.reason, 'error');
    return false;
  }
  const next = verdict.state;
  S.version = next.version;
  S.nodes = next.nodes;
  S.refs = next.references;
  S.health = next.health;
  S.canUndo = !!next.canUndo;
  S.undoLabel = next.undoLabel || '';
  if (S.selectedBizNo && !S.nodes.some((n) => n.bizNo === S.selectedBizNo)) {
    S.selectedBizNo = null;
  }
  renderAll();
  return true;
}

async function refresh() {
  try {
    adoptState(await api('/api/state'));
  } catch (err) {
    toast('加载图状态失败：' + failureReason(err), 'error');
  }
}

function withBusy(fn) {
  if (S.busy) return;
  S.busy = true;
  document.body.classList.add('busy');
  renderChrome();
  return Promise.resolve()
    .then(fn)
    .finally(() => {
      S.busy = false;
      document.body.classList.remove('busy');
      renderChrome();
      renderInspector();
    });
}

function renderAll() {
  renderLegend();
  renderChrome();
  renderGraphView();
  renderTables();
  renderInspector();
}

function renderLegend() {
  $('legend').innerHTML =
    `<span class="lg"><span class="dot chapter"></span>${KIND_LABEL.chapter}</span>` +
    `<span class="lg"><span class="dot term"></span>${KIND_LABEL.term}</span>` +
    `<span class="lg"><span class="dot attachment"></span>${KIND_LABEL.attachment}</span>` +
    `<span class="lg"><span class="line-sample"></span>${STATUS_LABEL.valid}</span>` +
    `<span class="lg"><span class="line-sample cycle"></span>${STATUS_LABEL.circular}</span>` +
    `<span class="lg"><span class="line-sample dangling"></span>${STATUS_LABEL.dangling}</span>`;
}

function renderChrome() {
  $('version').textContent = 'v' + S.version;
  const h = S.health;
  $('healthChips').innerHTML =
    `<span class="chip ok" data-testid="chip-valid">有效 <b>${h.validCount}</b></span>` +
    `<span class="chip cycle" data-testid="chip-circular">循环 <b>${h.circularCount}</b></span>` +
    `<span class="chip dangling" data-testid="chip-dangling">悬空 <b>${h.danglingCount}</b></span>`;
  const undo = $('undoBtn');
  undo.disabled = !S.canUndo || S.busy;
  undo.title = S.undoLabel ? '可撤销：' + S.undoLabel : '没有可撤销的操作';
  $('nodeCountLine').textContent = `${S.nodes.length} 个节点`;
  $('refCountLine').textContent = `${S.refs.length} 条引用`;
}

function setView(view) {
  S.view = view;
  document.querySelectorAll('.view-tabs .tab').forEach((t) => {
    const active = t.dataset.view === view;
    t.classList.toggle('active', active);
    t.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  $('graphView').hidden = view !== 'graph';
  $('listView').hidden = view !== 'list';
  if (view === 'graph') renderGraphView();
  if (view === 'list') renderTables();
}

function selectNode(bizNo, refId) {
  S.selectedBizNo = bizNo || null;
  S.selectedRefId = refId || null;
  renderGraphView();
  renderTables();
  renderInspector();
}

function renderGraphView() {
  const svg = $('graphSvg');
  if (!svg) return;
  renderGraph(svg, { nodes: S.nodes, references: S.refs, health: S.health }, {
    selectedBizNo: S.selectedBizNo,
    flashBizNo: S.flashBizNo,
  });
  S.flashBizNo = null;
  S.flashRefId = null;
}

function kindBadge(kind) {
  return kind ? `<span class="kind-badge ${esc(kind)}">${esc(kindLabel(kind))}</span>` : '';
}

function refItemHtml(r) {
  const cls = r.status === 'circular' ? 'cycle' : r.status === 'dangling' ? 'dangling' : '';
  return `<div class="ref-item ${cls}" data-ref-id="${esc(r.id)}">
    <div class="ri-top">
      <span class="ri-flow">${esc(r.sourceName || r.sourceBizNo)} <span class="arrow">→</span> ${esc(r.targetName || r.targetBizNo)}</span>
      <span class="status-badge ${esc(r.status)}">${esc(statusLabel(r.status))}</span>
    </div>
    <div class="muted" style="margin-top:2px">引用文本：${esc(r.text || '')} · ${esc(r.id)}</div>
    ${r.reason ? `<div class="ri-reason">${esc(r.reason)}</div>` : ''}
  </div>`;
}

function renderTables() {
  const nodeBody = $('nodeTable').querySelector('tbody');
  nodeBody.innerHTML = S.nodes.map((n) => {
    const inCount = S.refs.filter((r) => r.targetBizNo === n.bizNo).length;
    const outCount = S.refs.filter((r) => r.sourceBizNo === n.bizNo).length;
    return `<tr data-node-biz-no="${esc(n.bizNo)}" class="${S.selectedBizNo === n.bizNo ? 'selected' : ''}">
      <td class="mono">${esc(n.bizNo)}</td>
      <td>${kindBadge(n.kind)}</td>
      <td><strong>${esc(n.name)}</strong></td>
      <td class="muted">${esc(n.doc || '—')}</td>
      <td>${inCount}</td>
      <td>${outCount}</td>
      <td class="row-actions">
        <button type="button" class="mini-btn" data-action="rename" data-biz-no="${esc(n.bizNo)}" data-testid="row-rename">重命名</button>
        <button type="button" class="mini-btn danger" data-action="delete" data-biz-no="${esc(n.bizNo)}" data-testid="row-delete">删除</button>
      </td>
    </tr>`;
  }).join('');

  const refBody = $('refTable').querySelector('tbody');
  refBody.innerHTML = S.refs.map((r) => `<tr data-ref-id="${esc(r.id)}" data-target-biz="${esc(r.targetBizNo)}"
      class="${S.selectedRefId === r.id ? 'selected' : ''}">
    <td class="mono">${esc(r.id)}</td>
    <td>${kindBadge(r.sourceKind)}${esc(r.sourceName || r.sourceBizNo)}</td>
    <td class="dir-cell"><span class="mono">${esc(r.sourceName || r.sourceBizNo)}</span><span class="arrow">→</span><span class="mono">${esc(r.targetName || r.targetBizNo)}</span></td>
    <td>${kindBadge(r.targetKind)}${esc(r.targetName || '（目标缺失）')}<div class="mono">${esc(r.targetBizNo)}</div></td>
    <td>${esc(r.text || '')}</td>
    <td><span class="status-badge ${esc(r.status)}">${esc(statusLabel(r.status))}</span></td>
    <td class="muted" title="${esc(r.reason || '')}">${r.reason ? esc(r.reason.slice(0, 26) + (r.reason.length > 26 ? '…' : '')) : '—'}</td>
  </tr>`).join('');
}

function renderInspector() {
  const box = $('inspectorBody');
  const n = S.nodes.find((x) => x.bizNo === S.selectedBizNo);
  if (!n) {
    box.innerHTML = '<p class="muted">在图谱或列表中选择一个章节、术语或附件，即可重命名、删除或查看全部依赖。新增引用后箭头会自动标注发起方 → 目标方向。</p>';
    return;
  }
  const incoming = S.refs.filter((r) => r.targetBizNo === n.bizNo);
  const outgoing = S.refs.filter((r) => r.sourceBizNo === n.bizNo);
  box.innerHTML = `
    <div class="ins-head">${kindBadge(n.kind)}<span class="mono">${esc(n.bizNo)}</span></div>
    <div class="ins-name">${esc(n.name)}</div>
    <div class="ins-meta">${esc(n.doc || '')}${n.remark ? ' · ' + esc(n.remark) : ''}</div>
    <form class="rename-form" id="renameForm">
      <input type="text" id="renameInput" data-testid="rename-input" value="${esc(n.name)}" maxlength="60" aria-label="新名称" autocomplete="off">
      <button type="submit" class="btn primary small" id="renameSubmit" data-testid="rename-submit">重命名</button>
    </form>
    <div class="ins-actions">
      <button type="button" class="btn danger small" data-ins="delete" data-testid="delete-btn">删除目标</button>
      <button type="button" class="btn small" data-ins="add-from-node" data-testid="add-from-node">＋ 以此为发起方</button>
    </div>
    <div class="ref-group"><h3>入向引用 · 依赖该目标（${incoming.length}）</h3>
      ${incoming.length ? incoming.map(refItemHtml).join('') : '<p class="result-empty">暂无入向依赖；删除前仍会列出全部依赖。</p>'}
    </div>
    <div class="ref-group"><h3>出向引用（${outgoing.length}）</h3>
      ${outgoing.length ? outgoing.map(refItemHtml).join('') : '<p class="result-empty">暂无出向引用。</p>'}
    </div>`;
}

/* ---------------- 新增引用 ---------------- */

function populateAddSelects(preferSource, preferTarget) {
  const options = S.nodes.map((n) =>
    `<option value="${esc(n.bizNo)}">${esc(kindLabel(n.kind))}｜${esc(n.name)}（${esc(n.bizNo)}）</option>`).join('');
  $('addSource').innerHTML = options;
  $('addTarget').innerHTML = options;
  if (preferSource) $('addSource').value = preferSource;
  if (preferTarget) $('addTarget').value = preferTarget;
  else if (!preferSource && S.nodes[1]) $('addTarget').value = S.nodes[1].bizNo;
}

function syncAddTextFromTarget() {
  if (S.addTextTouched) return;
  const t = S.nodes.find((n) => n.bizNo === $('addTarget').value);
  $('addText').value = t ? t.name : '';
}

function updateDirectionPreview() {
  const s = S.nodes.find((n) => n.bizNo === $('addSource').value);
  const t = S.nodes.find((n) => n.bizNo === $('addTarget').value);
  const box = $('dirPreview');
  if (!s || !t) { box.textContent = '请选择发起方与目标'; return; }
  const self = s.bizNo === t.bizNo;
  box.innerHTML =
    `${kindBadge(s.kind)}<strong>${esc(s.name)}</strong><span class="mono">${esc(s.bizNo)}</span>` +
    '<span class="big-arrow">→</span>' +
    `${kindBadge(t.kind)}<strong>${esc(t.name)}</strong><span class="mono">${esc(t.bizNo)}</span>` +
    (self
      ? '<span class="status-badge circular">自引用将标记为循环</span>'
      : '<span class="status-badge valid">方向自动标注：发起方 → 目标</span>');
}

function openAddModal(preferSource) {
  $('addError').hidden = true;
  S.addTextTouched = false;
  const preferTarget = preferSource
    ? (S.nodes.find((n) => n.bizNo !== preferSource) || {}).bizNo
    : null;
  populateAddSelects(preferSource, preferTarget);
  syncAddTextFromTarget();
  updateDirectionPreview();
  openModal('addModal');
}

async function submitAddReference() {
  const sourceBizNo = $('addSource').value;
  const targetBizNo = $('addTarget').value;
  const text = $('addText').value.trim();
  const errBox = $('addError');
  errBox.hidden = true;
  if (!sourceBizNo || !targetBizNo) {
    errBox.textContent = '请选择引用发起方和被引用目标';
    errBox.hidden = false;
    return;
  }
  const btn = $('addSubmit');
  btn.disabled = true;
  try {
    const data = await api('/api/references', { sourceBizNo, targetBizNo, text });
    const ref = data.result.reference;
    if (!adoptState(data.state)) return;
    closeModal('addModal');
    setView('graph');
    S.selectedBizNo = targetBizNo;
    S.selectedRefId = ref.id;
    S.flashBizNo = targetBizNo;
    renderGraphView();
    renderTables();
    renderInspector();
    toast(`已新增引用 ${ref.id}：${data.result.direction.label}，方向已自动显示`, 'success');
  } catch (err) {
    errBox.textContent = failureReason(err);
    errBox.hidden = false;
    toast(failureReason(err), 'error');
  } finally {
    btn.disabled = false;
  }
}

/* ---------------- 重命名与撤销 ---------------- */

async function submitRename(bizNo) {
  const input = $('renameInput');
  const newName = (input && input.value || '').trim();
  if (!newName) {
    toast('新名称不能为空；重命名未提交，目标与引用文本保持不变', 'error');
    return;
  }
  const btn = $('renameSubmit');
  if (btn) btn.disabled = true;
  try {
    const data = await api('/api/rename', { bizNo, newName });
    if (!adoptState(data.state)) return;
    renderRenameResult(data.result);
    openModal('renameResultModal');
    const r = data.result;
    toast(`重命名完成：更新 ${r.updatedCount} 条有效引用；循环隔离 ${r.circularCount} 条；当前悬空 ${r.health.danglingCount} 条`, 'success');
  } catch (err) {
    toast(failureReason(err), 'error');
  } finally {
    if (btn) btn.disabled = false;
  }
}

function renderRenameResult(res) {
  const upd = res.updated || [];
  const circ = (res.health && res.health.circularRefs) || res.circular || [];
  const dang = (res.health && res.health.danglingRefs) || [];
  const skippedIds = new Set((res.circular || []).map((r) => r.id));
  $('renameResultBody').innerHTML = `
    <p class="muted">目标 <strong>${esc(res.oldName)}</strong>（业务编号 ${esc(res.target.bizNo)}）已重命名为 <strong>${esc(res.target.name)}</strong>。
    更新按相同业务编号匹配，仅改写有效链接；循环引用与悬空目标分别标记、隔离。</p>
    <div class="result-section updated" data-testid="rename-updated-section">
      <h3>✓ 已更新有效引用（${upd.length}）</h3>
      <div id="rename-updated-list" data-testid="rename-updated-list">
        ${upd.length ? upd.map((c) => `<div class="change-row"><span class="mono">${esc(c.referenceId)}</span>：<span class="old-text">${esc(c.oldText)}</span> → <span class="new-text">${esc(c.newText)}</span></div>`).join('')
          : '<div class="result-empty">没有需要改写的有效入向引用。</div>'}
      </div>
    </div>
    <div class="result-section circular" data-testid="rename-circular-section">
      <h3>⟳ 循环引用 · 分别标记并隔离（${circ.length}）</h3>
      <div id="rename-circular-list" data-testid="rename-circular-list">
        ${circ.length ? circ.map((r) => `<div class="change-row"><span class="mono">${esc(r.id)}</span>${skippedIds.has(r.id) ? ' <span class="status-badge circular">本次跳过</span>' : ''}：${esc(r.sourceName || r.sourceBizNo)} → ${esc(r.targetName || r.targetBizNo)}<div class="muted">${esc(r.reason || '位于循环引用链中，已跳过文本改写并隔离')}</div></div>`).join('')
          : '<div class="result-empty">无循环引用。</div>'}
      </div>
    </div>
    <div class="result-section dangling" data-testid="rename-dangling-section">
      <h3>⚠ 悬空目标 · 分别标记并隔离（${dang.length}）</h3>
      <div id="rename-dangling-list" data-testid="rename-dangling-list">
        ${dang.length ? dang.map((r) => `<div class="change-row"><span class="mono">${esc(r.id)}</span>：目标业务编号 <span class="mono">${esc(r.targetBizNo)}</span><div class="muted">${esc(r.reason || '目标不存在，引用已隔离')}</div></div>`).join('')
          : '<div class="result-empty">无悬空引用。</div>'}
      </div>
    </div>`;
}

async function undoLast() {
  try {
    const data = await api('/api/undo', {});
    if (!adoptState(data.state)) return false;
    toast(`已撤销：${data.result.undone?.label || data.result.label || '上一步'}，原目标与引用文本已恢复`, 'success');
    return true;
  } catch (err) {
    toast(failureReason(err), 'error');
    return false;
  }
}

async function undoRenameFromResult() {
  const ok = await undoLast();
  if (ok) closeModal('renameResultModal');
}

async function resetSeed() {
  if (!window.confirm('确定重置为示例数据？当前所有修改将丢失。')) return;
  try {
    const data = await api('/api/reset', {});
    S.selectedBizNo = null;
    S.selectedRefId = null;
    adoptState(data.state);
    toast('已重置为示例图数据', 'success');
  } catch (err) {
    toast(failureReason(err), 'error');
  }
}

/* ---------------- 删除与依赖列表 ---------------- */

async function openDeleteModal(bizNo) {
  S.pendingDeleteBizNo = bizNo;
  $('deleteError').hidden = true;
  const n = S.nodes.find((x) => x.bizNo === bizNo);
  $('deleteTargetLine').textContent = n
    ? `将删除${kindLabel(n.kind)}「${n.name}」（业务编号 ${n.bizNo}）`
    : `业务编号 ${bizNo}`;
  $('deleteDepCount').textContent = '…';
  $('deleteDeps').innerHTML = '<li class="muted">正在加载全部依赖…</li>';
  openModal('deleteModal');
  try {
    const data = await api('/api/dependencies?bizNo=' + encodeURIComponent(bizNo));
    const deps = data.dependencies || [];
    $('deleteDepCount').textContent = String(data.count != null ? data.count : deps.length);
    $('deleteDeps').innerHTML = deps.length ? deps.map((d) => `<li>
      ${kindBadge(d.sourceKind)}
      <span class="dep-flow"><strong>${esc(d.sourceName)}</strong> <span class="mono">${esc(d.sourceBizNo)}</span> <span class="arrow">→</span> 目标 <span class="mono">${esc(d.reference.targetBizNo)}</span><br>
      引用文本：${esc(d.reference.text || '')} <span class="status-badge ${esc(d.reference.status)}">${esc(statusLabel(d.reference.status))}</span></span>
    </li>`).join('')
      : '<li class="muted">没有入向依赖；删除后该节点的出向引用会一并移除。</li>';
  } catch (err) {
    $('deleteDeps').innerHTML = '';
    const er = $('deleteError');
    er.textContent = '加载依赖失败：' + failureReason(err);
    er.hidden = false;
  }
}

async function confirmDelete() {
  const biz = S.pendingDeleteBizNo;
  if (!biz) return;
  const btn = $('deleteConfirm');
  const er = $('deleteError');
  er.hidden = true;
  btn.disabled = true;
  try {
    const data = await api('/api/delete', { bizNo: biz });
    if (!adoptState(data.state)) return;
    closeModal('deleteModal');
    const r = data.result || {};
    toast(`已删除「${r.removedNode ? r.removedNode.name : biz}」；${(r.danglingReferenceIds || []).length} 条入向引用已隔离为悬空，可撤销恢复`, 'success');
  } catch (err) {
    er.textContent = failureReason(err);
    er.hidden = false;
    toast(failureReason(err), 'error');
  } finally {
    btn.disabled = false;
  }
}

/* ---------------- 事件绑定与启动 ---------------- */

function onGraphClick(event) {
  const nodeG = event.target.closest ? event.target.closest('.node-g') : null;
  if (nodeG && nodeG.dataset.bizNo) {
    selectNode(nodeG.dataset.bizNo);
    return;
  }
  const edgeEl = event.target.closest ? event.target.closest('[data-ref-id]') : null;
  if (edgeEl && edgeEl.dataset.refId) {
    const r = S.refs.find((x) => x.id === edgeEl.dataset.refId);
    if (r) selectNode(r.targetBizNo, r.id);
  }
}

function onNodeTableClick(event) {
  const btn = event.target.closest('button[data-action]');
  if (btn) {
    const biz = btn.dataset.bizNo;
    selectNode(biz);
    if (btn.dataset.action === 'delete') {
      openDeleteModal(biz);
    } else {
      const input = $('renameInput');
      if (input) { input.focus(); input.select(); }
    }
    return;
  }
  const row = event.target.closest('tr[data-node-biz-no]');
  if (row) selectNode(row.dataset.nodeBizNo);
}

function onRefTableClick(event) {
  const row = event.target.closest('tr[data-ref-id]');
  if (!row) return;
  const r = S.refs.find((x) => x.id === row.dataset.refId);
  if (r) selectNode(r.targetBizNo, r.id);
}

function init() {
  document.querySelectorAll('[data-close]').forEach((btn) => {
    btn.addEventListener('click', () => closeModal(btn.dataset.close));
  });
  document.querySelectorAll('.modal-overlay').forEach((overlay) => {
    overlay.addEventListener('click', (e) => { if (e.target === overlay) overlay.hidden = true; });
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') document.querySelectorAll('.modal-overlay').forEach((m) => { m.hidden = true; });
  });

  document.querySelectorAll('.view-tabs .tab').forEach((t) => {
    t.addEventListener('click', () => setView(t.dataset.view));
  });

  $('addRefBtn').addEventListener('click', () => openAddModal());
  $('swapDirBtn').addEventListener('click', () => {
    const s = $('addSource').value;
    $('addSource').value = $('addTarget').value;
    $('addTarget').value = s;
    syncAddTextFromTarget();
    updateDirectionPreview();
  });
  $('addSource').addEventListener('change', () => { syncAddTextFromTarget(); updateDirectionPreview(); });
  $('addTarget').addEventListener('change', () => { syncAddTextFromTarget(); updateDirectionPreview(); });
  $('addText').addEventListener('input', () => { S.addTextTouched = true; });
  $('addSubmit').addEventListener('click', submitAddReference);

  $('deleteConfirm').addEventListener('click', confirmDelete);
  $('renameUndoBtn').addEventListener('click', undoRenameFromResult);
  $('undoBtn').addEventListener('click', () => undoLast());
  $('resetBtn').addEventListener('click', resetSeed);

  $('graphSvg').addEventListener('click', onGraphClick);
  $('nodeTable').querySelector('tbody').addEventListener('click', onNodeTableClick);
  $('refTable').querySelector('tbody').addEventListener('click', onRefTableClick);

  $('inspectorPanel').addEventListener('submit', (e) => {
    if (e.target && e.target.id === 'renameForm') {
      e.preventDefault();
      submitRename(S.selectedBizNo);
    }
  });
  $('inspectorPanel').addEventListener('click', (e) => {
    const actionBtn = e.target.closest('[data-ins]');
    if (actionBtn) {
      if (actionBtn.dataset.ins === 'delete') openDeleteModal(S.selectedBizNo);
      if (actionBtn.dataset.ins === 'add-from-node') openAddModal(S.selectedBizNo);
      return;
    }
    const item = e.target.closest('.ref-item');
    if (item && item.dataset.refId) {
      const r = S.refs.find((x) => x.id === item.dataset.refId);
      if (r) selectNode(r.targetBizNo, r.id);
    }
  });

  let resizeTimer = null;
  window.addEventListener('resize', () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => { if (S.view === 'graph') renderGraphView(); }, 150);
  });

  refresh();
}

document.addEventListener('DOMContentLoaded', init);
