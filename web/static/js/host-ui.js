import { escapeHtml, formatDateTime, shortId } from './protocol.js';

const STATUS_LABELS = {
  created: '已登记',
  registering: '后端登记中',
  awaiting_consent: '等待确认',
  approved: '已确认',
  running: 'Go 处理中',
  succeeded: '成功',
  failed: '失败',
  canceled: '已撤销',
  denied: '已拒绝',
};

const ACTIVE_STATUSES = new Set(['created', 'registering', 'awaiting_consent', 'approved', 'running']);
const FAILURE_STATUSES = new Set(['failed', 'denied', 'canceled']);

export function statusLabel(status) {
  return STATUS_LABELS[status] || status;
}

export function statusBadge(status) {
  return `<span class="badge ${escapeHtml(status)}">${escapeHtml(statusLabel(status))}</span>`;
}

export function directionBadge(direction) {
  return `<span class="badge ${direction === 'read' ? 'read' : 'copy'}">${direction === 'read' ? '读取' : '复制'}</span>`;
}

export function renderConsentOverlay(overlay, body, state) {
  if (!state) {
    overlay.hidden = true;
    return;
  }
  overlay.hidden = false;
  const payloadText = state.direction === 'copy'
    ? state.items.map((item) => `[${item.format}]\n${item.data}`).join('\n\n')
    : '确认后由 Go 剪贴板数据源按请求格式返回；确认前不传递读取结果。';
  const preview = payloadText.length > 1600 ? `${payloadText.slice(0, 1600)}\n…（已截断）` : payloadText;
  body.innerHTML = `
    <div class="route-map">
      <div class="region-node source">
        <div class="region-role">请求来源</div>
        <div class="region-name">${escapeHtml(state.source.label)}</div>
        <div class="region-meta">${escapeHtml(state.source.id)}<br />插件实例 ${escapeHtml(shortId(state.pluginInstanceId, 12))}</div>
      </div>
      <div class="route-arrow" aria-hidden="true">→</div>
      <div class="region-node target">
        <div class="region-role">目标区域</div>
        <div class="region-name">${escapeHtml(state.target.label)}</div>
        <div class="region-meta">${escapeHtml(state.target.id)}<br />${state.target.kind === 'clipboard' ? '宿主系统剪贴板' : '嵌入 iframe 区域'}</div>
      </div>
    </div>
    <div class="consent-details">
      <dl class="detail-grid">
        <dt>方向</dt><dd>${directionBadge(state.direction)}</dd>
        <dt>目标格式</dt><dd><div class="format-chips">${state.formats.map((format) => `<span class="badge info">${escapeHtml(format)}</span>`).join('')}</div></dd>
        <dt>请求身份</dt><dd><code>${escapeHtml(state.id)}</code></dd>
        <dt>同类键</dt><dd><code>${escapeHtml(state.classKey || state.policyKey)}</code></dd>
        <dt>载荷预览</dt><dd><pre class="payload-preview">${escapeHtml(preview)}</pre></dd>
      </dl>
    </div>`;
}

export function filterRequests(requests, tab) {
  const filtered = requests.filter((request) => {
    if (tab === 'active') return ACTIVE_STATUSES.has(request.status);
    if (tab === 'succeeded') return request.status === 'succeeded';
    if (tab === 'failed') return FAILURE_STATUSES.has(request.status);
    return true;
  });
  return filtered.sort((a, b) => String(b.createdAt || '').localeCompare(String(a.createdAt || '')));
}

function renderResult(request) {
  if (!request.result) return '';
  const summary = `回执 ${escapeHtml(shortId(request.result.receiptId || request.id, 10))} · ${request.result.attempts || request.attempts || 0} 次提供`;
  return `<div class="request-result">
    <details>
      <summary>${summary}</summary>
      <pre>${escapeHtml(JSON.stringify(request.result, null, 2))}</pre>
    </details>
  </div>`;
}

function renderEvents(request) {
  const events = request.remoteEvents?.length ? request.remoteEvents : request.events || [];
  if (!events.length) return '';
  const items = events.slice(-12).map((event) => `<li>${escapeHtml(formatDateTime(event.at || event.time))} · ${escapeHtml(event.message || event.type)}${event.attempt ? `（attempt ${event.attempt}）` : ''}</li>`).join('');
  return `<div class="request-result"><details><summary>审计与重试事件（${events.length}）</summary><ol style="margin:8px 0 0;padding-left:18px;line-height:1.6;font-size:12px">${items}</ol></details></div>`;
}

function actionButtons(request) {
  const buttons = [];
  if (ACTIVE_STATUSES.has(request.status)) {
    buttons.push(`<button class="btn btn-ghost btn-small" type="button" data-action="cancel" data-id="${escapeHtml(request.id)}">撤销未完成请求</button>`);
  }
  if (request.status === 'failed') {
    buttons.push(`<button class="btn btn-primary btn-small" type="button" data-action="retry" data-id="${escapeHtml(request.id)}">同身份重试</button>`);
  }
  if (request.status === 'denied') {
    buttons.push(`<button class="btn btn-ghost btn-small" type="button" data-action="clear-class" data-key="${escapeHtml(request.policyKey)}">清除该同类记忆</button>`);
  }
  return `<div class="request-actions">${buttons.join('')}</div>`;
}

export function renderLedger(container, requests, tab) {
  const items = filterRequests(requests, tab);
  if (items.length === 0) {
    const emptyText = tab === 'succeeded'
      ? '还没有已确认并成功完成的剪贴板协商。'
      : tab === 'failed'
        ? '还没有失败、拒绝或撤销记录。'
        : '从任意嵌入区域发起剪贴板请求后，这里会按请求身份显示状态。';
    container.innerHTML = `<div class="empty-state">${escapeHtml(emptyText)}</div>`;
    return;
  }
  container.innerHTML = items.map((request) => `
    <article class="request-card ${escapeHtml(request.status)}" data-request-id="${escapeHtml(request.id)}">
      <div class="request-top">
        <div style="min-width:0">
          <div class="request-route">${escapeHtml(request.source?.label || '未知来源')} <span aria-hidden="true">→</span> ${escapeHtml(request.target?.label || '未知目标')}</div>
          <div class="request-id"><code>${escapeHtml(request.id)}</code> · ${escapeHtml(formatDateTime(request.createdAt))}${request.automatic ? ' · 自动同类请求' : ''}</div>
        </div>
        <div style="display:flex;gap:6px;flex-wrap:wrap;justify-content:flex-end">${directionBadge(request.direction)}${statusBadge(request.status)}</div>
      </div>
      <div class="request-meta">
        ${(request.formats || []).map((format) => `<span class="badge info">${escapeHtml(format)}</span>`).join('')}
        ${request.attempts ? `<span class="badge running">attempts ${request.attempts}</span>` : ''}
      </div>
      ${request.error ? `<div class="request-error">${escapeHtml(request.error.code || '')}：${escapeHtml(request.error.message || '')}</div>` : ''}
      ${renderResult(request)}
      ${renderEvents(request)}
      ${actionButtons(request)}
    </article>`).join('');
}

export function renderPolicyList(container, denials) {
  if (!denials.length) {
    container.innerHTML = `<div class="empty-state" style="padding:12px">当前宿主会话没有拒绝记忆。</div>`;
    return;
  }
  container.innerHTML = denials.map((entry) => `
    <div class="policy-item">
      <strong>${escapeHtml(entry.sourceLabel)} → ${escapeHtml(entry.targetLabel)} · ${entry.direction === 'read' ? '读取' : '复制'}</strong>
      <div>${(entry.formats || []).map((format) => `<span class="badge info">${escapeHtml(format)}</span>`).join(' ')}</div>
      <code>${escapeHtml(entry.key)}</code>
      <div style="margin-top:6px;color:var(--muted)">${escapeHtml(formatDateTime(entry.at))}</div>
    </div>`).join('');
}

export function renderPluginInstances(plugins) {
  for (const plugin of plugins) {
    const element = document.getElementById(`instance-${plugin.region.id}`);
    if (element) element.textContent = `已连接 · ${shortId(plugin.instanceId, 10)}`;
  }
  const known = ['source-report', 'target-editor', 'table-zone'];
  for (const regionId of known) {
    if (!plugins.some((plugin) => plugin.region.id === regionId)) {
      const element = document.getElementById(`instance-${regionId}`);
      if (element) element.textContent = '未连接 / 已销毁';
    }
  }
}

export function showToast(stack, message, type = 'info', duration = 4200) {
  const toast = document.createElement('div');
  toast.className = `toast ${type}`;
  toast.textContent = message;
  stack.appendChild(toast);
  window.setTimeout(() => {
    toast.style.opacity = '0';
    toast.style.transform = 'translateY(6px)';
    window.setTimeout(() => toast.remove(), 180);
  }, duration);
}
