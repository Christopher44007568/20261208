/* CSP 违规回放器 — 零依赖原生 JS。
 * 关键并发约定：每次回放都有独立 session token；关闭/替换回放会话后，
 * 所有迟到的轮询回包都会被守卫丢弃，绝不渲染为成功。
 */
'use strict';

const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function fmtTime(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return esc(iso);
  const p = (n) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

const DECISION_META = {
  allowed: { label: '已放行', cls: 'allowed' },
  blocked: { label: '仍拦截', cls: 'blocked' },
  indeterminate: { label: '待人工确认', cls: 'indeterminate' },
  error: { label: '回放错误', cls: 'error' },
};

function decisionBadge(decision, policyId) {
  const meta = DECISION_META[decision] || { label: '未回放', cls: 'none' };
  const pv = policyId ? `<span class="pv">${esc(policyId)}</span>` : '';
  return `<span class="badge ${meta.cls}">${meta.label}${pv}</span>`;
}

async function api(path, options = {}) {
  const opts = { method: 'GET', ...options };
  if (opts.body && !(opts.body instanceof FormData)) {
    opts.headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
    opts.body = typeof opts.body === 'string' ? opts.body : JSON.stringify(opts.body);
  }
  let res;
  try {
    res = await fetch(path, opts);
  } catch (networkErr) {
    const err = new Error(`无法连接本地回放服务：${networkErr.message}`);
    err.network = true;
    throw err;
  }
  let data = null;
  const text = await res.text();
  if (text) {
    try { data = JSON.parse(text); } catch { data = { raw: text }; }
  }
  if (!res.ok) {
    const err = new Error(data?.error || `请求失败（HTTP ${res.status}）`);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function toast(message, kind = 'info', timeout = 3200) {
  const host = $('#toastHost');
  const el = document.createElement('div');
  el.className = `toast ${kind === 'error' ? 'error' : kind === 'success' ? 'success' : ''}`;
  el.textContent = message;
  host.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; setTimeout(() => el.remove(), 320); }, timeout);
}

const App = {
  state: null,
  dim: 'page',
  impact: null,
};

async function loadState() {
  App.state = await api('/api/state');
  renderAll();
  return App.state;
}

function renderAll() {
  renderEndpoint();
  renderPolicyPanel();
  renderStats();
  renderGroups();
  renderCompareOptions();
}

function renderEndpoint() {
  if (!App.endpoint) return;
  $('#endpointVersion').textContent = App.endpoint.version;
  $('.status-dot', $('#endpointBadge')).className = 'status-dot ok';
}

async function loadEndpoint() {
  try {
    const info = await api('/api/test/version');
    App.endpoint = info;
    $('#endpointVersion').textContent = info.version;
    $('.status-dot', $('#endpointBadge')).className = 'status-dot ok';
    renderCompareOptions();
  } catch (err) {
    $('#endpointVersion').textContent = '端点不可用';
    $('.status-dot', $('#endpointBadge')).className = 'status-dot err';
  }
}

function renderCompareOptions() {
  const versions = new Set(['test-endpoint-v1', 'test-endpoint-v2', 'test-endpoint-v3']);
  if (App.endpoint?.supportedVersions) App.endpoint.supportedVersions.forEach((v) => versions.add(v));
  (App.state?.data?.policies || []).forEach((p) => versions.add(p.id));
  const list = Array.from(versions);
  for (const id of ['compareA', 'compareB']) {
    const sel = $(`#${id}`);
    const initialized = sel.dataset.initialized === '1';
    const current = initialized ? sel.value : '';
    sel.innerHTML = list.map((v) => `<option value="${esc(v)}">${esc(v)}</option>`).join('');
    if (current && list.includes(current)) {
      sel.value = current;
    } else if (id === 'compareA') {
      sel.value = 'test-endpoint-v1';
    } else {
      sel.value = App.endpoint?.version || 'test-endpoint-v3';
    }
    sel.dataset.initialized = '1';
  }
}

async function runCompare() {
  const a = $('#compareA').value;
  const b = $('#compareB').value;
  const box = $('#compareResult');
  box.className = 'compare-result show';
  box.textContent = '比较中…';
  try {
    const r = await api(`/api/test/version/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`);
    box.className = `compare-result show ${r.relation}`;
    box.textContent = `${r.message}（数值段 ${r.aNumbers.join('.') || '—'} vs ${r.bNumbers.join('.') || '—'}）`;
  } catch (err) {
    box.className = 'compare-result show older';
    box.style.background = 'var(--bad-bg)';
    box.style.color = 'var(--bad)';
    box.textContent = `比较失败：${err.message}`;
  }
}

function openModal(id) { $(`#${id}`).hidden = false; }
function closeModal(id) { $(`#${id}`).hidden = true; }

document.addEventListener('click', (ev) => {
  const closer = ev.target.closest('[data-close-modal]');
  if (closer) closeModal(closer.dataset.closeModal);
  if (ev.target.classList && ev.target.classList.contains('modal-overlay')) ev.target.hidden = true;
});

$('#btnCompare').addEventListener('click', () => { openModal('compareModal'); runCompare(); });
$('#btnDoCompare').addEventListener('click', runCompare);

loadEndpoint();
loadState().catch((err) => toast(`加载状态失败：${err.message}`, 'error', 6000));

/* ---------------- 策略版本面板 ---------------- */

let policyDirty = false;

function renderPolicyPanel(forceText = false) {
  const data = App.state?.data;
  if (!data) return;
  const current = data.policies.find((p) => p.id === data.currentPolicyId) || data.policies[data.policies.length - 1];
  $('#currentPolicyTag').textContent = current.id;
  $('#currentPolicyTag').dataset.policy = current.id;
  $('#policyVersionCount').textContent = data.policies.length;
  if (forceText || !policyDirty) $('#policyText').value = current.text;
  $('#policyVersionList').innerHTML = data.policies.slice().reverse().map((p) => `
    <li class="version-item ${p.id === current.id ? 'current' : ''}">
      <div class="version-item-head">
        <span class="version-item-id">${esc(p.id)}</span>
        <span class="version-item-meta">rev ${p.revision} · ${esc(p.source === 'seed' ? '基线' : '用户修改')} · ${fmtTime(p.createdAt)}</span>
        <button type="button" class="btn btn-ghost btn-sm" data-load-version="${esc(p.id)}">载入编辑</button>
      </div>
      <div class="version-item-text" title="${esc(p.text)}">${esc(p.text)}</div>
    </li>`).join('');
}

$('#policyText').addEventListener('input', () => { policyDirty = true; });
$('#btnReloadPolicy').addEventListener('click', () => {
  policyDirty = false;
  renderPolicyPanel(true);
  setPolicyFeedback('', '');
  $('#impactBox').hidden = true;
  App.impact = null;
});
$('#policyVersionList').addEventListener('click', (ev) => {
  const btn = ev.target.closest('[data-load-version]');
  if (!btn) return;
  const p = App.state.data.policies.find((x) => x.id === btn.dataset.loadVersion);
  if (!p) return;
  $('#policyText').value = p.text;
  policyDirty = true;
  setPolicyFeedback(`已载入历史版本 ${p.id} 的文本；保存将基于它创建新版本，不会改动旧版本。`, 'info');
  $('#impactBox').hidden = true;
});

function setPolicyFeedback(message, kind) {
  const box = $('#policyFeedback');
  box.className = `feedback${kind ? ` ${kind}` : ''}`;
  box.textContent = message || '';
  if (!message) box.className = 'feedback';
}

/* ---------------- 分组与统计 ---------------- */

function latestOf(eventId) {
  return App.state.latest[eventId] || null;
}

function renderStats() {
  const events = App.state.data.events;
  const counts = { allowed: 0, blocked: 0, indeterminate: 0, error: 0, none: 0 };
  const policyVersions = new Set();
  for (const e of events) {
    const latest = latestOf(e.id);
    if (!latest) { counts.none++; continue; }
    counts[latest.decision] = (counts[latest.decision] || 0) + 1;
    policyVersions.add(latest.policyId);
  }
  $('#statsRow').innerHTML = `
    <div class="stat-chip info"><span class="num">${events.length}</span><span class="lbl">导入事件总数</span></div>
    <div class="stat-chip ok"><span class="num">${counts.allowed}</span><span class="lbl">当前策略已放行</span></div>
    <div class="stat-chip bad"><span class="num">${counts.blocked}</span><span class="lbl">仍被拦截</span></div>
    <div class="stat-chip warn"><span class="num">${counts.indeterminate + counts.error}</span><span class="lbl">待确认 / 错误</span></div>
    <div class="stat-chip"><span class="num">${counts.none}</span><span class="lbl">尚未回放</span></div>`;
  const unresolved = events.filter((e) => !latestOf(e.id)).map((e) => e.id);
  const banner = $('#unresolvedBanner');
  if (unresolved.length > 0) {
    banner.hidden = false;
    $('#unresolvedText').textContent = `有 ${unresolved.length} 条导入事件还没有回放判定（历史结果不受影响）。`;
    $('#btnReplayUnresolved').dataset.ids = JSON.stringify(unresolved);
  } else {
    banner.hidden = true;
  }
  return unresolved;
}

$$('.tab').forEach((tab) => tab.addEventListener('click', () => {
  $$('.tab').forEach((t) => { t.classList.remove('active'); t.setAttribute('aria-selected', 'false'); });
  tab.classList.add('active');
  tab.setAttribute('aria-selected', 'true');
  App.dim = tab.dataset.dim;
  renderGroups();
}));

function tallyFor(group) {
  const tally = { allowed: 0, blocked: 0, indeterminate: 0, error: 0, none: 0 };
  const versions = new Map();
  for (const id of group.eventIds) {
    const latest = latestOf(id);
    if (!latest) { tally.none++; continue; }
    tally[latest.decision] = (tally[latest.decision] || 0) + 1;
    versions.set(latest.policyId, (versions.get(latest.policyId) || 0) + 1);
  }
  return { tally, versions };
}

function renderGroups() {
  const groups = App.state.groups[App.dim] || [];
  const list = $('#groupList');
  if (groups.length === 0) {
    list.innerHTML = '<div class="empty-note">暂无分组数据，请先导入本地违规事件。</div>';
    return;
  }
  const dimLabel = { page: '页面', resource: '资源', directive: '指令' }[App.dim];
  list.innerHTML = groups.map((g) => {
    const { tally, versions } = tallyFor(g);
    const tallyChips = ['allowed', 'blocked', 'indeterminate', 'error', 'none']
      .filter((k) => tally[k] > 0)
      .map((k) => `<span class="tally ${k}">${DECISION_META[k]?.label || k} ${tally[k]}</span>`)
      .join('');
    const pvTags = Array.from(versions.entries())
      .map(([pv, n]) => `<span class="pv-tag" title="该组最新判定使用的策略版本">${esc(pv)} ×${n}</span>`).join('');
    const eventRows = g.eventIds.map((id) => {
      const ev = App.state.data.events.find((e) => e.id === id);
      const latest = latestOf(id);
      if (!ev) return '';
      const resource = ev.blockedUri || ev.resourceHost || '';
      return `<button type="button" class="result-row" data-event-id="${esc(id)}" style="width:100%;text-align:left;cursor:pointer;margin-bottom:6px">
        <div class="result-row-head">
          <span class="result-uri">${esc(resource)}</span>
          ${decisionBadge(latest?.decision, latest?.policyId)}
        </div>
        <div class="result-meta"><span>${esc(ev.directive)}</span><span>${esc(ev.pageHost || ev.pageUri)}</span>${ev.lineNumber ? `<span>行 ${ev.lineNumber}</span>` : ''}</div>
      </button>`;
    }).join('');
    return `
    <article class="group-card" data-group-key="${esc(g.key)}">
      <div class="group-card-head">
        <div class="group-key">
          <div class="group-label">${esc(g.label || g.key)}</div>
          ${g.subtitle && g.subtitle !== g.label ? `<div class="group-sub">${esc(g.subtitle)}</div>` : ''}
        </div>
        <div class="group-count" title="${dimLabel}事件数">${g.count}</div>
      </div>
      <div class="group-meta">${g.directives.map((d) => `<span class="dir-chip">${esc(d)}</span>`).join('')}</div>
      <div class="verdict-tally">${tallyChips || '<span class="tally none">尚未回放</span>'}</div>
      <div class="group-foot">
        <span class="policy-versions-line">${pvTags || '<span class="pv-tag">无判定版本</span>'}</span>
        <span class="spacer"></span>
        <details class="group-events-details">
          <summary class="btn btn-ghost btn-sm" style="list-style:none;cursor:pointer">查看事件 ${g.count}</summary>
          <div style="margin-top:10px">${eventRows}</div>
        </details>
        <button type="button" class="btn btn-accent btn-sm" data-replay-group="${esc(App.dim)}" data-group-key="${esc(g.key)}">回放本组</button>
      </div>
    </article>`;
  }).join('');
}

$('#groupList').addEventListener('click', (ev) => {
  const eventBtn = ev.target.closest('[data-event-id]');
  if (eventBtn) { openEventDetail(eventBtn.dataset.eventId); return; }
  const groupBtn = ev.target.closest('[data-replay-group]');
  if (groupBtn) {
    const dim = groupBtn.dataset.replayGroup;
    const key = groupBtn.dataset.groupKey;
    const g = (App.state.groups[dim] || []).find((x) => x.key === key);
    startReplay(
      { trigger: 'group', scope: { kind: 'group', dimension: dim, key } },
      `分组回放 · ${({ page: '页面', resource: '资源', directive: '指令' })[dim]}：${g?.label || key}（${g?.count ?? ''} 个事件）`,
    );
  }
});

$('#btnReplayAll').addEventListener('click', () => {
  startReplay({ trigger: 'manual', scope: { kind: 'all' } }, `全部事件回放 · ${App.state.data.events.length} 个事件（当前策略 ${App.state.data.currentPolicyId}）`);
});
$('#btnReplayUnresolved').addEventListener('click', (ev) => {
  let ids = [];
  try { ids = JSON.parse(ev.currentTarget.dataset.ids || '[]'); } catch { ids = []; }
  if (ids.length === 0) return;
  startReplay({ trigger: 'manual', scope: { kind: 'events', eventIds: ids } }, `仅回放 ${ids.length} 条尚未判定的新导入事件`);
});

/* ---------------- 事件详情与版本时间线 ---------------- */

async function openEventDetail(id) {
  const drawer = $('#eventDrawer');
  drawer.hidden = false;
  $('#eventTitle').textContent = '事件详情';
  $('#eventSub').textContent = id;
  $('#eventBody').innerHTML = '<div class="empty-note">加载事件详情…</div>';
  try {
    const d = await api(`/api/events/${encodeURIComponent(id)}`);
    renderEventDetail(d);
  } catch (err) {
    $('#eventBody').innerHTML = `<div class="replay-banner failed show">事件详情加载失败：${esc(err.message)}</div>`;
  }
}

$('#btnCloseEvent').addEventListener('click', () => { $('#eventDrawer').hidden = true; });

function renderEventDetail(d) {
  const e = d.event;
  $('#eventTitle').textContent = e.directive || '违规事件';
  $('#eventSub').textContent = `${e.pageHost || e.pageUri || ''} → ${e.resourceHost || e.blockedUri || ''}`;
  const row = (k, v) => v ? `<dt>${k}</dt><dd>${esc(v)}</dd>` : '';
  const timeline = (d.timeline || []).map((t) => {
    const meta = DECISION_META[t.verdict.decision] || { label: t.verdict.decision, cls: 'none' };
    return `<li class="timeline-item t-${esc(t.verdict.decision)}">
      <div class="timeline-head">
        <span class="version-tag" style="margin:0;padding:1px 8px;font-size:11px">${esc(t.policyId)}</span>
        <strong>${meta.label}</strong>
        <span class="version-item-meta">run #${t.runSeq} · ${esc(t.trigger)} · ${fmtTime(t.createdAt)}</span>
      </div>
      <div class="timeline-reason">${esc(t.verdict.reason || '')}${t.verdict.matchedSource ? `（匹配 ${esc(t.verdict.matchedSource)}）` : ''}</div>
    </li>`;
  }).join('') || '<li class="empty-note">该事件还没有回放记录</li>';
  $('#eventBody').innerHTML = `
    <dl class="event-detail-grid">
      ${row('页面 URI', e.pageUri)}
      ${row('页面主机', e.pageHost)}
      ${row('资源 URI', e.blockedUri)}
      ${row('资源主机', e.resourceHost)}
      ${row('生效指令', e.directive)}
      ${row('报告原始指令', e.rawDirective)}
      ${row('处置方式', e.disposition)}
      ${row('状态码', e.statusCode ? String(e.statusCode) : '')}
      ${row('位置', e.lineNumber ? `${e.lineNumber}:${e.columnNumber || 0}` : '')}
      ${row('来源文件', e.sourceFile)}
      ${row('样本', e.sample)}
      ${row('导入批次', e.batchId)}
      ${row('导入时间', fmtTime(e.importedAt))}
      ${row('捕获时策略版本', e.capturedPolicyVersion || '未知')}
    </dl>
    <button type="button" class="btn btn-accent" id="btnReplayThisEvent">回放该事件</button>
    <div class="section-label">历史回放时间线（旧结果按原策略版本保留）</div>
    <ul class="timeline">${timeline}</ul>
    ${d.capturedPolicy ? `<div class="section-label">违规报告携带的原始策略</div><pre style="white-space:pre-wrap;word-break:break-all;font-family:var(--mono);font-size:11.5px;background:#fbfcff;border:1px solid var(--line);border-radius:10px;padding:10px">${esc(d.capturedPolicy)}</pre>` : ''}`;
  $('#btnReplayThisEvent').addEventListener('click', () => {
    $('#eventDrawer').hidden = true;
    startReplay({ trigger: 'manual', scope: { kind: 'events', eventIds: [e.id] } }, `单事件回放 · ${e.directive} · ${e.blockedUri}`);
  });
}

/* ---------------- 导入 ---------------- */

let pickedFile = null;
$('#btnImport').addEventListener('click', () => {
  $('#importFeedback').className = 'feedback';
  $('#importFeedback').textContent = '';
  openModal('importModal');
});
$('#importFile').addEventListener('change', (ev) => {
  pickedFile = ev.target.files?.[0] || null;
  if (pickedFile) {
    const reader = new FileReader();
    reader.onload = () => { $('#importContent').value = String(reader.result || ''); };
    reader.readAsText(pickedFile);
  }
});
$('#btnLoadSample').addEventListener('click', async () => {
  const fb = $('#importFeedback');
  fb.className = 'feedback info';
  fb.textContent = '正在载入内置示例…';
  try {
    const resp = await api('/api/import', { method: 'POST', body: { sample: true } });
    App.state = resp.state;
    renderAll();
    fb.className = 'feedback success';
    fb.textContent = `示例导入完成：新增 ${resp.addedCount} 条，跳过重复 ${resp.skippedCount} 条（格式 ${resp.format}）。`;
    toast(`示例事件就绪：共 ${App.state.data.events.length} 条`, 'success');
  } catch (err) {
    fb.className = 'feedback error';
    fb.textContent = `示例载入失败：${err.message}`;
  }
});
$('#btnDoImport').addEventListener('click', async () => {
  const fb = $('#importFeedback');
  const content = $('#importContent').value.trim();
  if (!pickedFile && !content) {
    fb.className = 'feedback error';
    fb.textContent = '请粘贴事件内容、选择文件，或点击“载入内置示例”。';
    return;
  }
  const btn = $('#btnDoImport');
  btn.disabled = true;
  fb.className = 'feedback info';
  fb.textContent = '正在解析并导入…';
  try {
    let resp;
    if (pickedFile) {
      const form = new FormData();
      form.append('file', pickedFile);
      resp = await api('/api/import/file', { method: 'POST', body: form });
    } else {
      resp = await api('/api/import', { method: 'POST', body: { content, sourceName: '粘贴导入' } });
    }
    App.state = resp.state;
    policyDirty = false;
    renderAll();
    fb.className = 'feedback success';
    fb.textContent = `导入完成：新增 ${resp.addedCount} 条，跳过重复 ${resp.skippedCount} 条（识别格式 ${resp.format}）。可在分组中查看，或点击“全部回放/回放未判定事件”。`;
    toast(`导入成功：新增 ${resp.addedCount} 条`, 'success');
    $('#importContent').value = '';
    $('#importFile').value = '';
    pickedFile = null;
  } catch (err) {
    fb.className = 'feedback error';
    fb.textContent = `导入失败：${err.message}（已导入的历史数据不受影响）`;
    toast('导入失败，请检查格式', 'error');
  } finally {
    btn.disabled = false;
  }
});

/* ---------------- 策略保存 / 增量影响 / 重置 ---------------- */

$('#btnSavePolicy').addEventListener('click', savePolicy);

async function savePolicy() {
  const text = $('#policyText').value;
  const btn = $('#btnSavePolicy');
  btn.disabled = true;
  setPolicyFeedback('正在校验策略并计算指令差异…', 'info');
  try {
    const resp = await api('/api/policy', { method: 'POST', body: { text, note: '界面编辑' } });
    if (resp.unchanged) {
      setPolicyFeedback(resp.message || '策略内容与当前版本一致，未生成新版本，也无需重放。', 'info');
      App.impact = null;
      $('#impactBox').hidden = true;
      return;
    }
    App.state = resp.state;
    policyDirty = false;
    renderAll();
    const names = resp.update.changes.map((c) => c.directive).join('、') || '无';
    setPolicyFeedback(`已保存为不可变新版本 ${resp.update.version.id}；变化指令：${names}。旧版本与历史判定均保留。`, 'success');
    App.impact = { request: resp.replayRequest, count: resp.affectedCount };
    const box = $('#impactBox');
    box.hidden = false;
    $('#impactTitle').textContent = `只重放受影响规则：${resp.affectedCount} 个事件被选中，其余事件继续使用原策略版本下的结果`;
    $('#impactChanges').innerHTML = resp.update.changes
      .map((c) => `<span class="change-chip">${esc(c.directive)} · ${esc(c.kind)}</span>`).join('') || '<span class="change-chip">无指令差异</span>';
    $('#affectedCount').textContent = resp.affectedCount;
    toast(`策略 ${resp.update.version.id} 已保存，${resp.affectedCount} 个事件受影响`, 'success');
  } catch (err) {
    setPolicyFeedback(`策略保存失败：${err.message}。当前策略版本未改变，请修正后重试（失败不会被记为成功）。`, 'error');
    toast('策略保存失败，原版本保持不变', 'error');
  } finally {
    btn.disabled = false;
  }
}

$('#btnReplayAffected').addEventListener('click', () => {
  if (!App.impact?.request) return;
  const count = App.impact.count;
  startReplay(App.impact.request, `策略变更增量回放 · 仅 ${count} 个受影响事件（新策略 ${App.impact.request.policyId}）`);
});
$('#btnDismissImpact').addEventListener('click', () => { $('#impactBox').hidden = true; });

$('#btnReset').addEventListener('click', async () => {
  if (!window.confirm('重置将清空当前导入与回放历史，恢复内置 16 条示例事件和基线回放。确定继续？')) return;
  const btn = $('#btnReset');
  btn.disabled = true;
  try {
    const resp = await api('/api/reset', { method: 'POST' });
    App.state = resp.state;
    App.impact = null;
    policyDirty = false;
    $('#impactBox').hidden = true;
    setPolicyFeedback('', '');
    renderAll();
    toast('已重置为内置示例数据', 'success');
  } catch (err) {
    toast(`重置失败：${err.message}`, 'error', 5000);
  } finally {
    btn.disabled = false;
  }
});

/* ---------------- 回放会话：关闭后回包一律忽略 ---------------- */

let sessionSeq = 0;
let activeSession = null;
let ignoredTotal = 0;
const replayDebug = { lastClosed: null, ignoredTotal: 0 };
window.__cspReplayDebug = replayDebug;

function startReplay(request, scopeDesc) {
  if (activeSession) retireSession(activeSession);
  const session = {
    token: ++sessionSeq,
    runId: null,
    active: true,
    timer: null,
    ignoredPackets: 0,
    sawSuccess: false,
    sawFailure: false,
    pollErrors: 0,
    request,
    scopeDesc,
  };
  activeSession = session;
  replayDebug.current = session;
  openReplayDrawer(session, scopeDesc);
  renderRunning(session);

  api('/api/replay/runs', { method: 'POST', body: request })
    .then((start) => {
      if (!isCurrent(session)) { countIgnored(session); return; }
      session.runId = start.runId;
      pollJob(session);
    })
    .catch((err) => {
      if (!isCurrent(session)) { countIgnored(session); return; }
      renderFailed(session, `回放启动失败：${err.message}`);
    });
}

function retireSession(session) {
  session.active = false;
  if (session.timer) clearTimeout(session.timer);
  if (session.runId) {
    api(`/api/replay/runs/${encodeURIComponent(session.runId)}/cancel`, { method: 'POST' }).catch(() => {});
  }
}

function isCurrent(session) {
  return activeSession === session && session.active;
}

function countIgnored(session) {
  session.ignoredPackets += 1;
  ignoredTotal += 1;
  replayDebug.ignoredTotal = ignoredTotal;
  const note = $('#ignoredNote');
  if (!$('#replayDrawer').hidden) note.textContent = `已忽略 ${ignoredTotal} 个关闭/过期后的回包`;
}

function openReplayDrawer(session, scopeDesc) {
  $('#replayDrawer').hidden = false;
  $('#replayScope').textContent = scopeDesc || '本地离线回放';
  $('#ignoredNote').textContent = ignoredTotal > 0 ? `已忽略 ${ignoredTotal} 个关闭/过期后的回包` : '';
  $('#btnRerunReplay').hidden = true;
  $('#btnRerunReplay').textContent = '重新回放';
  $('#btnStopReplay').hidden = false;
}

function setPill(status, text) {
  const pill = $('#runStatusPill');
  pill.dataset.status = status;
  pill.textContent = text;
}

function setBanner(kind, html) {
  const banner = $('#replayBanner');
  banner.className = `replay-banner show ${kind}`;
  banner.innerHTML = html;
}

function renderRunning(session) {
  setPill('running', '回放中…');
  setBanner('running', '正在由本地 Go 回放引擎逐条评估策略，<b>不会请求报告中的外部资源</b>。');
  $('#progressWrap').hidden = false;
  const bar = $('#progressBar');
  bar.classList.add('indeterminate');
  bar.style.width = '';
  $('#replaySummary').innerHTML = '<span class="summary-chip s-total">状态<b>执行中</b></span>';
  $('#replayResults').innerHTML = '<div class="empty-note">正在评估事件，结果将逐条出现…</div>';
}

async function pollJob(session) {
  if (!isCurrent(session) || !session.runId) return;
  let job;
  try {
    job = await api(`/api/replay/runs/${encodeURIComponent(session.runId)}`);
  } catch (err) {
    if (!isCurrent(session)) { countIgnored(session); return; }
    session.pollErrors += 1;
    if (session.pollErrors <= 2) {
      session.timer = setTimeout(() => pollJob(session), 400);
      return;
    }
    renderFailed(session, `回放状态获取失败：${err.message}`);
    return;
  }
  // 核心守卫：会话已关闭或被新回放取代时，这个回包必须被丢弃。
  if (!isCurrent(session)) { countIgnored(session); return; }
  if (job.status === 'running') {
    session.timer = setTimeout(() => pollJob(session), 220);
    return;
  }
  renderTerminal(session, job);
}

function renderTerminal(session, run) {
  if (session.timer) clearTimeout(session.timer);
  $('#progressWrap').hidden = true;
  $('#btnStopReplay').hidden = true;
  $('#btnRerunReplay').hidden = false;

  if (run.status === 'failed') {
    session.sawFailure = true;
    setPill('failed', '回放失败');
    setBanner('failed', `回放执行失败：${esc(run.error || '未知错误')}。<b>本次未形成成功结果</b>，历史记录保持不变，可点击“重试回放”。`);
    $('#replaySummary').innerHTML = '';
    $('#replayResults').innerHTML = `<div class="empty-note">失败原因已在上方红色提示中给出；界面不会把执行失败展示为成功。</div>`;
    return;
  }

  const results = run.results || [];
  const counts = { allowed: 0, blocked: 0, indeterminate: 0, error: 0 };
  for (const v of results) counts[v.decision] = (counts[v.decision] || 0) + 1;

  if (run.status === 'canceled') {
    session.sawFailure = false;
    setPill('canceled', '已取消/已关闭');
    setBanner('canceled', `回放已关闭或取消，后续回包已被忽略；已保留 ${results.length} 条已完成的部分结果（状态为取消，不是成功完成）。`);
  } else {
    session.sawSuccess = true;
    const hasErrorVerdict = counts.error > 0;
    setPill('completed', '回放完成');
    setBanner(hasErrorVerdict ? 'failed' : 'completed',
      `回放执行完成：共 ${results.length} 条事件，使用策略 <code>${esc(run.policyId)}</code>。${hasErrorVerdict ? `其中 ${counts.error} 条评估出错，请查看紫色错误行。` : '判定结果区分“已放行 / 仍拦截 / 待确认”，拦截是有效判定而非执行失败。'}`);
  }

  $('#replaySummary').innerHTML = `
    <span class="summary-chip s-total">总数<b>${results.length}</b></span>
    <span class="summary-chip s-allowed">已放行<b>${counts.allowed}</b></span>
    <span class="summary-chip s-blocked">仍拦截<b>${counts.blocked}</b></span>
    <span class="summary-chip s-indeterminate">待确认<b>${counts.indeterminate}</b></span>
    <span class="summary-chip s-error">评估错误<b>${counts.error}</b></span>`;

  $('#replayResults').innerHTML = results.map((v) => {
    const ev = App.state?.data?.events?.find((e) => e.id === v.eventId);
    const uri = ev?.blockedUri || v.resolvedUri || v.eventId;
    const meta = DECISION_META[v.decision] || { label: v.decision, cls: 'none' };
    return `<div class="result-row ${v.decision === 'error' ? 'is-error' : ''}">
      <div class="result-row-head">
        <span class="result-uri">${esc(uri)}</span>
        <span class="badge ${meta.cls}">${meta.label}<span class="pv">${esc(v.policyId)}</span></span>
      </div>
      <div class="result-reason">${esc(v.reason || '')}</div>
      <div class="result-meta">
        <span>生效指令 ${esc(v.governingDirective || '')}</span>
        ${v.matchedSource ? `<span>匹配 ${esc(v.matchedSource)}</span>` : ''}
        ${v.changedDirective ? `<span>${esc(v.changedDirective)}</span>` : ''}
        <span>${fmtTime(v.checkedAt)}</span>
      </div>
    </div>`;
  }).join('') || '<div class="empty-note">本次范围没有可回放的事件。</div>';

  // 静默刷新主界面的最新判定徽章与统计（历史 runs 仅追加）。
  loadState().catch(() => {});
}

function renderFailed(session, message) {
  session.sawFailure = true;
  if (session.timer) clearTimeout(session.timer);
  $('#progressWrap').hidden = true;
  $('#btnStopReplay').hidden = true;
  const rerun = $('#btnRerunReplay');
  rerun.hidden = false;
  rerun.textContent = '重试回放';
  setPill('failed', '回放失败');
  setBanner('failed', esc(message) + '。<b>执行失败不会被渲染为成功</b>，可重试或检查本地服务。');
  $('#replaySummary').innerHTML = '';
  $('#replayResults').innerHTML = '<div class="empty-note">没有可展示的成功结果。</div>';
}

function closeReplayDrawer() {
  const session = activeSession;
  if (session) {
    session.active = false;
    if (session.timer) clearTimeout(session.timer);
    if (session.runId) {
      api(`/api/replay/runs/${encodeURIComponent(session.runId)}/cancel`, { method: 'POST' }).catch(() => {});
    }
    replayDebug.lastClosed = session;
  }
  activeSession = null;
  $('#replayDrawer').hidden = true;
}

$('#btnCloseReplay').addEventListener('click', closeReplayDrawer);
$('#btnCloseReplayFoot').addEventListener('click', closeReplayDrawer);
$('#btnStopReplay').addEventListener('click', () => {
  closeReplayDrawer();
  toast('回放已停止；关闭后到达的回包会被忽略');
});
$('#btnRerunReplay').addEventListener('click', () => {
  // 终态后 activeSession 仍是当前会话；用它的请求重新开始（旧会话立即失效）。
  const previous = activeSession;
  if (!previous) return;
  startReplay(previous.request, previous.scopeDesc);
});
