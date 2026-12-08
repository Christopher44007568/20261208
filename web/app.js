/* CSS 层叠冲突检查器 —— 零依赖原生前端 */
'use strict';

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

const AXIS_LABEL = {
  important: '!important 优先级',
  layer: '层叠层',
  specificity: '选择器优先级',
  order: '源码顺序',
};

const state = {
  scene: null,
  report: null,
  css: '',
  resourceLoaded: {},
  background: null,
  selectedId: null,
  epoch: 0,
  activeTab: 'conflicts',
  propChoice: {},
  reqSeq: 0,
  autoTimer: null,
};

function esc(value) {
  const map = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
  return String(value == null ? '' : value).replace(/[&<>"']/g, (c) => map[c]);
}

async function api(path, body) {
  const opts = body === undefined
    ? {}
    : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
  const res = await fetch(path, opts);
  let data = null;
  try { data = await res.json(); } catch (_) { /* non-json */ }
  if (!res.ok || (data && data.ok === false)) {
    throw new Error(data?.error?.message || `HTTP ${res.status}`);
  }
  return data;
}

let toastTimer = null;
function toast(message, ms = 2600) {
  const el = $('#toast');
  el.textContent = message;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { el.hidden = true; }, ms);
}

function updatePreviewStyle(cssText) {
  let style = $('#preview-style');
  if (!style) {
    style = document.createElement('style');
    style.id = 'preview-style';
    document.head.appendChild(style);
  }
  const next = cssText || '';
  if (style.textContent !== next) style.textContent = next;
}

async function boot() {
  const data = await api('/api/scene');
  state.scene = data.scene;
  state.report = data.report;
  state.css = data.scene.css;
  state.selectedId = data.scene.defaultSelected || 'card-title';
  state.epoch = 1;
  for (const r of state.scene.resources) {
    state.resourceLoaded[r.id] = !!r.defaultLoaded;
  }
  $('#css-editor').value = state.css;
  updatePreviewStyle(state.report.previewCss || state.css);
  renderPreviewDOM();
  renderResources();
  renderTree();
  renderAll();
  bindEvents();
  $('#measure-epoch').textContent = String(state.epoch);
  $('#measure-ms').textContent = String(Math.round(state.report.measurement?.totalMs ?? 0));
  setEditorStatus('原始样式已载入 · 点击预览元素可切换选中', '');
}

function renderPreviewDOM() {
  $('#preview-mount').innerHTML = state.scene.domHtml || '';
}

function effectiveResources() {
  return (state.report?.resources || state.scene.resources).map((r) => ({
    ...r,
    loaded: state.resourceLoaded[r.id] ?? r.defaultLoaded,
  }));
}

function renderResources() {
  const list = $('#resource-list');
  const resources = state.scene.resources;
  list.innerHTML = resources.map((r) => {
    const loaded = !!state.resourceLoaded[r.id];
    const icon = r.kind === 'font' ? 'F' : r.kind === 'component' ? '◈' : '◧';
    return `
      <div class="resource-card ${loaded ? 'loaded' : ''}" data-resource-id="${esc(r.id)}" data-testid="resource-card">
        <span class="r-icon" aria-hidden="true">${icon}</span>
        <div class="r-meta">
          <div class="r-label">${esc(r.label)}</div>
          <div class="r-note">${esc(r.note || '')}</div>
        </div>
        <button type="button" class="resource-toggle ${loaded ? 'loaded' : ''}"
          data-testid="resource-toggle" data-resource-id="${esc(r.id)}"
          aria-pressed="${loaded}">${loaded ? '已加载' : '未加载 · 点击加载'}</button>
      </div>`;
  }).join('');
  $$('.resource-toggle', list).forEach((btn) => {
    btn.addEventListener('click', () => {
      const id = btn.getAttribute('data-resource-id');
      state.resourceLoaded[id] = !state.resourceLoaded[id];
      renderResources();
      runAnalysis({ reason: 'resource' });
      toast(state.resourceLoaded[id] ? '资源已标记为加载，相关对决重新参与检查' : '资源已标记为未加载，相关冲突将被抑制');
    });
  });
}

function affectedIdSet() {
  return new Set(state.report?.affected?.elementIds || []);
}

function boundaryIdSet() {
  return new Set(state.report?.boundary?.elementIds || []);
}

function renderTree() {
  const tree = $('#element-tree');
  const nodes = state.report?.nodes || [];
  const affected = affectedIdSet();
  const boundary = boundaryIdSet();
  tree.innerHTML = nodes.map((n) => {
    const pad = 8 + n.depth * 12;
    const flags = [];
    if (n.hidden) flags.push('<span class="tree-flag hidden">隐藏</span>');
    if (affected.has(n.id)) flags.push('<span class="tree-flag affected">受影响</span>');
    if (boundary.has(n.id)) flags.push('<span class="tree-flag boundary">边界</span>');
    return `
      <button type="button" class="tree-node ${n.id === state.selectedId ? 'is-selected' : ''}"
        data-node-id="${esc(n.id)}" data-testid="tree-node"
        style="padding-left:${pad}px" title="${esc(n.label)}">
        <span class="tree-tag">&lt;${esc(n.tag)}&gt;</span>
        <span class="tree-label">${esc(n.label.replace(/^[^·]*·\s*/, ''))}</span>
        ${flags.join('')}
      </button>`;
  }).join('');
  $$('.tree-node', tree).forEach((btn) => {
    btn.addEventListener('click', () => selectNode(btn.getAttribute('data-node-id')));
  });
}

function renderPreviewHighlights() {
  const mount = $('#preview-mount');
  const affected = affectedIdSet();
  const boundary = boundaryIdSet();
  $$('[data-node-id]', mount).forEach((el) => {
    const id = el.getAttribute('data-node-id');
    el.setAttribute('data-selected', id === state.selectedId ? 'true' : 'false');
    el.classList.toggle('is-affected', affected.has(id) && id !== state.selectedId);
    el.classList.toggle('is-boundary', boundary.has(id));
    const view = (state.report?.nodes || []).find((n) => n.id === id);
    el.classList.toggle('is-skipped', !!(view && view.hidden));
  });
  const sel = (state.report?.elements || []).find((e) => e.nodeId === state.selectedId);
  $('#preview-selected-label').textContent = sel ? sel.label : '—';
}

function setEditorStatus(text, kind) {
  const el = $('#editor-status');
  el.textContent = text;
  el.className = 'editor-status' + (kind ? ' ' + kind : '');
}

function renderOverview() {
  const r = state.report;
  if (!r) return;
  const conflicts = r.conflicts || [];
  const suppressed = r.suppressed || [];
  const affectedEls = r.affected?.elements || [];
  $('#conflict-count').textContent = String(conflicts.length);
  $('#suppressed-count').textContent = String(suppressed.length);
  $('#affected-count').textContent = String(affectedEls.length);
  $('#tab-conflicts-count').textContent = String(conflicts.length);
  $('#tab-affected-count').textContent = String(affectedEls.length);
  const c = r.cache || {};
  $('#cache-status').textContent =
    `诊断缓存 命中 ${c.hits ?? 0} / 未命中 ${c.misses ?? 0} · 条目 ${c.entries ?? 0}`;
}

function switchTab(name) {
  state.activeTab = name;
  $$('.tab').forEach((t) => t.classList.toggle('is-active', t.dataset.tab === name));
  $$('.tab-panel').forEach((p) => {
    const active = p.dataset.panel === name;
    p.classList.toggle('is-active', active);
    p.hidden = !active;
  });
}

function renderConflicts() {
  const list = $('#conflict-list');
  const conflicts = state.report?.conflicts || [];
  if (!conflicts.length) {
    list.innerHTML = `<div class="empty-hint">当前没有活跃层叠冲突。<br>试试编辑规则、加载资源或模拟后台变化。</div>`;
    return;
  }
  list.innerHTML = conflicts.map((cf) => `
    <article class="conflict-item" data-testid="conflict-item" data-conflict-id="${esc(cf.id)}"
      data-node-id="${esc(cf.nodeId)}" data-axis="${esc(cf.axis)}" data-severity="${esc(cf.severity)}"
      data-background="${cf.background ? 'true' : 'false'}" tabindex="0" role="button">
      <div class="cf-top">
        <span class="cf-title">${esc(cf.nodeLabel)} · ${esc(cf.property)}</span>
        <span class="cf-axis axis-${esc(cf.axis)}" data-testid="conflict-axis">${esc(cf.axisLabel)}</span>
        ${cf.background ? '<span class="cf-bg-tag">后台变化进入</span>' : ''}
      </div>
      <p class="cf-desc">${esc(cf.description)}</p>
      <div class="cf-winner">✓ 胜出 ${esc(cf.winner?.selector || '')} = ${esc(cf.winner?.value || '')}</div>
      <div class="cf-meta">规则 ${esc(cf.winner?.ruleId || '')} · 特异性 ${esc(cf.winner?.specificityText || '')}${cf.winner?.layer ? ' · 层 ' + esc(cf.winner.layer) : ' · 未分层'}</div>
    </article>`).join('');
  $$('.conflict-item', list).forEach((item) => {
    const open = () => {
      const id = item.getAttribute('data-node-id');
      const cid = item.getAttribute('data-conflict-id');
      const cf = (state.report.conflicts || []).find((c) => c.id === cid);
      if (cf) state.propChoice[id] = cf.property;
      selectNode(id, { silent: true });
      switchTab('chain');
    };
    item.addEventListener('click', open);
    item.addEventListener('keydown', (e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); open(); } });
  });
}

function selectedElementReport() {
  return (state.report?.elements || []).find((e) => e.nodeId === state.selectedId) || null;
}

function renderChain() {
  const elBox = $('#chain-element');
  const select = $('#property-select');
  const list = $('#chain-list');
  const er = selectedElementReport();
  if (!er) {
    elBox.textContent = '未选中元素';
    select.innerHTML = '';
    list.innerHTML = `<div class="empty-hint">在预览或元素树中选择一个元素，查看选择器优先级、层叠层与排序键。</div>`;
    return;
  }
  elBox.textContent = `${er.label}  ·  ${er.selectorPath}`;
  const props = er.properties.map((t) => t.property);
  const preferred = state.propChoice[er.nodeId]
    || (state.report.conflicts.find((c) => c.nodeId === er.nodeId)?.property)
    || (props.includes('color') ? 'color' : props[0]);
  if (preferred && !props.includes(preferred)) state.propChoice[er.nodeId] = props[0];
  const current = state.propChoice[er.nodeId] || preferred;
  select.innerHTML = props.map((p) => {
    const t = er.properties.find((x) => x.property === p);
    const src = t?.source === 'inherit' ? '继承' : t?.source === 'initial' ? '初始' : '直接声明';
    return `<option value="${esc(p)}" ${p === current ? 'selected' : ''}>${esc(p)}（${src}）</option>`;
  }).join('');
  select.onchange = () => { state.propChoice[er.nodeId] = select.value; renderChain(); };

  const trace = er.properties.find((t) => t.property === current);
  if (!trace) { list.innerHTML = ''; return; }
  if (trace.source === 'inherit' && (!trace.candidates || !trace.candidates.length)) {
    list.innerHTML = `
      <div class="empty-hint">属性 <b>${esc(current)}</b> 无直接声明，计算值 <code>${esc(trace.effective)}</code> 来自继承。<br>切换到「继承来源」查看完整链路。</div>`;
    return;
  }
  const conflict = trace.conflictId
    ? [...(state.report.conflicts || []), ...(state.report.suppressed || [])].find((c) => c.id === trace.conflictId)
    : null;
  list.innerHTML = trace.candidates.map((c, i) => `
    <div class="candidate-row ${c.winner ? 'is-winner' : ''} ${c.gated ? 'is-gated' : ''}"
      data-testid="candidate-row" data-rule-id="${esc(c.ruleId)}" data-winner="${c.winner ? 'true' : 'false'}">
      <div class="cand-line1">
        <span class="cand-rank">${i + 1}</span>
        <span class="cand-selector">${esc(c.selector)}</span>
        <span class="spec-chip" title="ID-类-类型 特异性">优先级 ${esc(c.specificityText)}</span>
        ${c.important ? '<span class="imp-chip">!important</span>' : ''}
        <span class="layer-chip ${c.layer ? '' : 'unlayered'}">${c.layer ? '层 ' + esc(c.layer) : '未分层'}</span>
      </div>
      <div class="cand-value">${c.winner ? '★ 生效值：' : '声明值：'}${esc(c.value)}</div>
      <div class="cand-rule">规则 ${esc(c.ruleId)}${c.ruleLabel ? ' · ' + esc(c.ruleLabel) : ''} · 第 ${c.sourceLine} 行 · 排序键 [${c.rankKey.join(', ')}]</div>
      ${c.winner && conflict ? `<div class="cand-decide">决胜轴：${esc(conflict.axisLabel)} —— ${esc(conflict.description)}</div>` : ''}
      ${c.gated ? `<div class="cand-decide" style="color:var(--warn)">资源未加载，该候选仅作展示，不参与冲突判定：${esc((c.gatedBy || []).join(', '))}</div>` : ''}
    </div>`).join('');
}

function renderInherit() {
  const view = $('#inherit-view');
  const er = selectedElementReport();
  if (!er) { view.innerHTML = `<div class="empty-hint">选择元素后查看继承来源。</div>`; return; }
  const inherited = er.properties.filter((t) => t.source === 'inherit' && t.inheritance);
  if (!inherited.length) {
    view.innerHTML = `<div class="empty-hint">${esc(er.label)} 的可见属性均为直接声明或初始值，没有需要沿祖先链追溯的继承来源。<br>试试选择「专业版副标题 .card__tagline」或「横幅副标题 .hero__subtitle」。</div>`;
    return;
  }
  view.innerHTML = inherited.map((t) => {
    const ch = t.inheritance;
    const steps = ch.chain.map((step, i) => `
      <div class="inherit-step ${i === 0 ? 'source' : ''}" data-testid="inherit-step">
        <span class="inherit-dot">${i + 1}</span>
        <div class="inherit-body">
          <div class="inherit-label">${esc(step.label)}${i === 0 ? ' · 继承来源' : ''}</div>
          ${step.selector ? `<div class="inherit-detail">${esc(step.selector)} → 规则 ${esc(step.ruleId)}</div>` : '<div class="inherit-detail">中间节点（未声明该属性，继续向上继承）</div>'}
          <div class="inherit-value">${esc(t.property)}: ${esc(step.value)}</div>
        </div>
      </div>`).join('');
    return `
      <div class="inherit-block" data-testid="inheritance-source" data-property="${esc(t.property)}">
        <h4>继承属性 <code>${esc(t.property)}</code> · 生效值 <span class="inherit-value">${esc(t.effective)}</span></h4>
        <div class="inherit-chain">${steps}</div>
      </div>`;
  }).join('');
}

function renderAffected() {
  const list = $('#affected-list');
  const aff = state.report?.affected;
  const elements = aff?.elements || [];
  if (!elements.length) {
    list.innerHTML = `<div class="empty-hint">尚无修改差异。<br>在左侧编辑器修改规则并点击「应用修改」，这里会列出重新计算后受影响的元素与属性前后值。</div>`;
    return;
  }
  list.innerHTML = elements.map((e) => `
    <article class="affected-item" data-testid="affected-item" data-node-id="${esc(e.nodeId)}" tabindex="0" role="button">
      <div class="affected-title"><span>${esc(e.label)}</span><span>${e.changes.length + (e.addedConflictIds || []).length + (e.removedConflictIds || []).length} 项变化</span></div>
      ${e.changes.map((c) => `
        <div class="change-row" data-testid="affected-change">
          <span class="change-prop">${esc(c.property)}</span>
          <span class="change-before">${esc(c.before)}</span>
          <span class="change-arrow">→</span>
          <span class="change-after">${esc(c.after)}</span>
        </div>`).join('')}
      ${(e.addedConflictIds || []).length ? `<div class="conflict-delta"><span class="add">+ 新增冲突 ${e.addedConflictIds.map(esc).join(', ')}</span></div>` : ''}
      ${(e.removedConflictIds || []).length ? `<div class="conflict-delta"><span class="rem">− 消除冲突 ${e.removedConflictIds.map(esc).join(', ')}</span></div>` : ''}
    </article>`).join('');
  $$('.affected-item', list).forEach((item) => {
    const open = () => selectNode(item.getAttribute('data-node-id'), { silent: true });
    item.addEventListener('click', open);
    item.addEventListener('keydown', (e) => { if (e.key === 'Enter') open(); });
  });
}

function renderBoundary() {
  const view = $('#boundary-view');
  const b = state.report?.boundary;
  const btn = $('#btn-background');
  if (state.background) {
    btn.classList.add('is-active');
    btn.textContent = '撤销后台变化';
    btn.setAttribute('aria-pressed', 'true');
  } else {
    btn.classList.remove('is-active');
    btn.textContent = '模拟后台变化';
    btn.setAttribute('aria-pressed', 'false');
  }
  if (!b) {
    view.innerHTML = `<div class="empty-hint">点击顶部「模拟后台变化」：后台样式进入层叠冲突时，这里会定位依赖边界（注入规则 → 进入的冲突 → 元素 / 属性 / 竞争规则 / 层），并在预览中高亮边界元素。</div>`;
    return;
  }
  const kindOf = (id) => id.startsWith('event:') ? 'event' : id.startsWith('rule:') ? 'rule'
    : id.startsWith('conflict:') ? 'conflict' : id.startsWith('layer:') ? 'layer'
    : id.startsWith('resource:') ? 'resource' : 'element';
  view.innerHTML = `
    <div class="boundary-summary" data-testid="boundary-summary">${esc(b.summary)}</div>
    ${b.tiers.map((tier) => `
      <div class="boundary-tier" data-testid="boundary-tier" data-level="${tier.level}">
        <h4>${tier.level} · ${esc(tier.title)}</h4>
        <div class="boundary-nodes">
          ${(tier.nodeIds || []).map((id) => `<span class="boundary-node kind-${kindOf(id)}" data-testid="boundary-node" data-kind="${kindOf(id)}">${esc(id)}</span>`).join('')}
        </div>
      </div>`).join('')}
    <div class="boundary-edges" data-testid="boundary-edges">
      ${(b.edges || []).map((e) => `<div class="edge-row"><b>${esc(e.kind)}</b> ${esc(e.from)} → ${esc(e.to)}</div>`).join('')}
    </div>`;
}

function renderSkipped() {
  const skip = $('#skipped-list');
  const sup = $('#suppressed-list');
  const skipped = state.report?.skipped || [];
  skip.innerHTML = skipped.map((s) => `
    <div class="skipped-item" data-testid="skipped-hidden" data-kind="${esc(s.kind)}"${s.nodeId ? ` data-node-id="${esc(s.nodeId)}"` : ''}>
      <b>${esc(s.kind === 'hidden-element' ? '隐藏元素已跳过' : '未加载组件已排除')}</b>
      ${s.nodeLabel ? ` · ${esc(s.nodeLabel)}` : ''}<br>${esc(s.reason)}
      ${s.conflictIds?.length ? `<br><span style="color:var(--text-faint)">忽略潜在冲突：${s.conflictIds.map(esc).join(', ')}</span>` : ''}
    </div>`).join('') || `<div class="skipped-item">没有被跳过的隐藏元素或未加载组件。</div>`;
  const suppressed = state.report?.suppressed || [];
  sup.innerHTML = suppressed.map((c) => `
    <div class="suppressed-item" data-testid="suppressed-item" data-conflict-id="${esc(c.id)}" data-node-id="${esc(c.nodeId)}" style="cursor:pointer" tabindex="0" role="button">
      <b>资源待处理 · ${esc(c.nodeLabel)} · ${esc(c.property)}</b><br>${esc(c.suppressReason)}
    </div>`).join('');
  $$('.suppressed-item', sup).forEach((item) => {
    const open = () => {
      const cid = item.getAttribute('data-conflict-id');
      const cf = (state.report.suppressed || []).find((c) => c.id === cid);
      if (cf) state.propChoice[cf.nodeId] = cf.property;
      selectNode(item.getAttribute('data-node-id'), { silent: true });
      switchTab('chain');
    };
    item.addEventListener('click', open);
  });
}

function renderAll() {
  renderOverview();
  renderConflicts();
  renderChain();
  renderInherit();
  renderAffected();
  renderBoundary();
  renderSkipped();
  renderTree();
  renderPreviewHighlights();
}

function updateMeasureBox(report, clientMs) {
  const msEl = $('#measure-ms');
  if (clientMs != null) {
    msEl.textContent = String(Math.max(1, Math.round(clientMs)));
  } else if (report?.measurement?.totalMs != null) {
    msEl.textContent = String(Math.round(report.measurement.totalMs));
  }
  if (report?.measurement) {
    const m = report.measurement;
    msEl.title = `服务端耗时 ${m.totalMs}ms｜解析 ${m.parseMs}｜匹配 ${m.matchMs}｜级联 ${m.cascadeMs}｜继承 ${m.inheritMs}`;
  }
}

function selectNode(id) {
  if (!id || id === state.selectedId) return;
  state.selectedId = id;
  state.epoch += 1; // 选中元素变化：重启测量纪元
  $('#measure-epoch').textContent = String(state.epoch);
  $('#measure-ms').textContent = '…';
  renderPreviewHighlights();
  renderTree();
  renderChain();
  renderInherit();
  runAnalysis({ reason: 'selection' });
}

async function runAnalysis(options = {}) {
  const seq = ++state.reqSeq;
  if (options.reason === 'apply') setEditorStatus('计算中…', '');
  const t0 = performance.now();
  try {
    const report = await api('/api/analyze', {
      css: state.css,
      resources: state.resourceLoaded,
      background: state.background,
      selectedId: state.selectedId,
      epoch: state.epoch,
    });
    if (seq !== state.reqSeq) return; // 已有更新的请求，丢弃过期响应
    const clientMs = performance.now() - t0;
    state.report = report;
    updatePreviewStyle(report.previewCss);
    renderAll();
    updateMeasureBox(report, clientMs);
    const affCount = report.affected?.elements?.length || 0;
    if (options.reason === 'selection') {
      setEditorStatus(`选中元素已切换：测量重启为第 ${state.epoch} 次 · 本轮 ${report.conflicts.length} 个活跃冲突`, 'applied');
    } else if (options.reason === 'resource') {
      setEditorStatus(`资源状态已更新 · ${report.conflicts.length} 个活跃冲突 · ${report.suppressed.length} 个资源待处理`, 'applied');
    } else if (options.reason === 'background') {
      setEditorStatus(`后台变化已进入分析 · 边界覆盖 ${report.boundary?.elementIds?.length || 0} 个元素`, 'applied');
    } else {
      setEditorStatus(`已重新计算：${report.conflicts.length} 个活跃冲突 · ${report.suppressed.length} 个资源待处理 · ${affCount} 个受影响元素`, 'applied');
    }
  } catch (err) {
    if (seq !== state.reqSeq) return;
    setEditorStatus('分析失败：' + err.message, 'dirty');
    toast('分析失败：' + err.message);
  }
}

function applyEditor() {
  state.css = $('#css-editor').value;
  clearTimeout(state.autoTimer);
  runAnalysis({ reason: 'apply' });
}

function applyPresetRemoveHotfix() {
  const editor = $('#css-editor');
  const re = /\/\* @id: hotfix-title-color[\s\S]*?\}\n?/;
  if (!re.test(editor.value)) {
    toast('未找到未分层热修复规则，请先恢复原始样式');
    return;
  }
  editor.value = editor.value.replace(re, '/* 预设：未分层热修复已停用，标题颜色改由 utilities 层决定 */\n');
  state.css = editor.value;
  runAnalysis({ reason: 'apply' });
  toast('已停用未分层热修复：专业版标题将改由 utilities 层胜出');
}

async function resetStyles() {
  const btn = $('#btn-reset');
  btn.disabled = true;
  try {
    const data = await api('/api/reset', {});
    state.scene = data.scene;
    state.report = data.report;
    state.css = data.scene.css;
    state.background = null;
    state.resourceLoaded = {};
    for (const r of state.scene.resources) state.resourceLoaded[r.id] = !!r.defaultLoaded;
    state.selectedId = data.report.selectedId || state.scene.defaultSelected;
    state.epoch += 1;
    $('#measure-epoch').textContent = String(state.epoch);
    $('#css-editor').value = state.css;
    updatePreviewStyle(data.report.previewCss);
    renderResources();
    renderAll();
    updateMeasureBox(data.report, null);
    switchTab('conflicts');
    const cleared = data.cacheCleared || {};
    toast(`已恢复原始样式，诊断缓存已清空（清除 ${cleared.entries ?? 0} 条缓存，命中 ${cleared.hits ?? 0} 次）`);
    setEditorStatus('原始样式已恢复 · 诊断缓存已清空', 'applied');
  } catch (err) {
    toast('重置失败：' + err.message);
  } finally {
    btn.disabled = false;
  }
}

async function toggleBackground() {
  if (state.background) {
    state.background = null;
    await runAnalysis({ reason: 'background' });
    toast('已撤销后台变化，边界视图已清空');
    return;
  }
  state.background = state.scene.backgroundEvents[0];
  await runAnalysis({ reason: 'background' });
  switchTab('boundary');
  toast('后台样式变化进入层叠冲突，已定位依赖边界（紫色高亮）');
}

function bindEvents() {
  $$('.tab').forEach((tab) => {
    tab.addEventListener('click', () => switchTab(tab.dataset.tab));
  });
  $('#btn-apply').addEventListener('click', applyEditor);
  $('#btn-preset-hotfix').addEventListener('click', applyPresetRemoveHotfix);
  $('#btn-reset').addEventListener('click', resetStyles);
  $('#btn-background').addEventListener('click', toggleBackground);

  const editor = $('#css-editor');
  editor.addEventListener('keydown', (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
      e.preventDefault();
      applyEditor();
    }
  });
  editor.addEventListener('input', () => {
    setEditorStatus('有未应用修改（Ctrl/⌘+Enter 立即应用，或停止输入后自动计算）', 'dirty');
    clearTimeout(state.autoTimer);
    state.autoTimer = setTimeout(() => {
      state.css = editor.value;
      runAnalysis({ reason: 'apply' });
    }, 800);
  });

  // Preview click delegation is bound once.
  $('#preview-mount').addEventListener('click', (event) => {
    const nodeEl = event.target.closest('[data-node-id]');
    if (nodeEl) selectNode(nodeEl.getAttribute('data-node-id'));
  });
}

boot().catch((err) => {
  console.error('boot failed', err);
  const banner = document.createElement('div');
  banner.style.cssText = 'position:fixed;inset:0;display:grid;place-items:center;background:#0b1220;color:#f87171;font:14px monospace;padding:24px;z-index:99';
  banner.textContent = '启动失败：' + err.message + '（请确认 Go 本地 API 已在 127.0.0.1:18045 运行）';
  document.body.appendChild(banner);
});
