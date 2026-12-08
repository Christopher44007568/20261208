// render.js turns a proxy Payload into HTML strings. It is intentionally a
// pure view layer: all counts, states, reasons and ordering come from the Go
// payload; the browser never recomputes facet semantics.

export function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, (ch) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  }[ch]));
}

function optionLabelMap(payload) {
  const map = new Map();
  for (const f of payload.facets || []) {
    for (const o of f.options || []) {
      map.set(`${f.key}|${o.value}`, o.label);
    }
  }
  return map;
}

export function renderSnapshotBadge(payload) {
  const s = payload.snapshot || {};
  return `快照 ${esc(s.id)} · digest ${esc(String(s.digest || '').slice(0, 12))} · ${s.recordCount ?? 0} 条记录`;
}

export function renderRequestMeta(payload, meta = {}) {
  const parts = [];
  if (payload.requestId) parts.push(`request ${payload.requestId.slice(0, 8)}`);
  if (payload.sequence) parts.push(`#${payload.sequence}`);
  if (meta.errorCode) parts.push(`异常 ${meta.errorCode}`);
  return parts.join(' · ');
}

export function renderChips(payload) {
  const chips = payload.activeChips || [];
  if (!chips.length) {
    return `<span class="chips-empty">暂无条件：结果为快照原始顺序。可在左侧为任意选项设置「包含」或「排除」。</span>`;
  }
  const items = chips.map((c) => {
    return `
    <span class="chip chip-${esc(c.mode)}" data-facet="${esc(c.facetKey)}" data-value="${esc(c.value)}">
      <span class="chip-mode">${esc(c.modeLabel)}</span>
      <span class="chip-text" title="${esc(c.facetLabel)} / ${esc(c.valueLabel)}">${esc(c.facetLabel)} / ${esc(c.valueLabel)}</span>
      ${c.skipped ? '<span class="chip-skip-tag">已跳过</span>' : ''}
      <button type="button" class="chip-x" data-act="remove" data-facet="${esc(c.facetKey)}"
        data-value="${esc(c.value)}" aria-label="移除条件 ${esc(c.label)}" title="移除这一项条件">×</button>
    </span>`;
  }).join('');
  return `${items}
    <button type="button" class="clear-all" data-act="clear-all">清空全部条件，恢复原顺序</button>`;
}

function renderBlockers(blockers) {
  if (!blockers || !blockers.length) return '';
  const items = blockers.map((b) => `
    <li>
      ${esc(b.reason)}
      <span class="blk-src">来源：${esc(b.source?.name || '')} · ${esc(b.source?.feed || '')}${b.joint ? ' · 组合阻断' : ''}</span>
    </li>`).join('');
  return `<ul class="blocker-list">${items}</ul>`;
}

function renderOptionRow(facet, option) {
  const stateClass = option.state === 'include' ? 'state-include'
    : option.state === 'exclude' ? 'state-exclude' : '';
  const unavailableClass = option.available ? '' : 'is-unavailable';
  const skippedClass = option.skipped ? 'is-skipped' : '';
  const includeActive = option.state === 'include' ? 'active-include' : '';
  const excludeActive = option.state === 'exclude' ? 'active-exclude' : '';
  const countText = String(option.count);
  const badges = [
    option.skipped ? `<span class="skip-badge">上游跳过</span>` : '',
    option.state === 'include' ? `<span class="state-badge include">已包含</span>` : '',
    option.state === 'exclude' ? `<span class="state-badge exclude">已排除</span>` : '',
  ].join('');
  const reason = option.reason
    ? `<div class="opt-reason" role="note">${option.skipped ? '⛔ 跳过原因：' : '⚠ 不可用原因：'}${esc(option.reason)}</div>`
    : '';
  return `
  <div class="opt-row ${unavailableClass} ${skippedClass} ${stateClass}"
       data-facet="${esc(facet.key)}" data-value="${esc(option.value)}" id="opt-${esc(facet.key)}-${esc(option.value)}">
    <div class="opt-top">
      <span class="opt-label-text">
        <span class="opt-name" title="${esc(option.label)}">${esc(option.label)}</span>
        <span class="opt-count" title="当前快照下的命中数">${esc(countText)}</span>
        ${badges}
      </span>
      <span class="opt-controls">
        <button type="button" class="mode-btn ${includeActive}" data-act="set-mode" data-mode="include"
          data-facet="${esc(facet.key)}" data-value="${esc(option.value)}"
          aria-pressed="${option.state === 'include'}" title="包含「${esc(option.label)}」：再次点击取消">包含</button>
        <button type="button" class="mode-btn ${excludeActive}" data-act="set-mode" data-mode="exclude"
          data-facet="${esc(facet.key)}" data-value="${esc(option.value)}"
          aria-pressed="${option.state === 'exclude'}" title="排除「${esc(option.label)}」：再次点击取消">排除</button>
        <button type="button" class="info-btn" data-act="info" data-facet="${esc(facet.key)}"
          data-value="${esc(option.value)}" aria-label="查看 ${esc(option.label)} 的原因与来源" title="原因与来源">i</button>
      </span>
    </div>
    <div class="opt-source" title="${esc(option.source?.name || '')} / ${esc(option.source?.feed || '')}">
      来源：${esc(option.source?.name || '未知来源')} · ${esc(option.source?.feed || '')}
    </div>
    ${reason}
    ${renderBlockers(option.blockers)}
  </div>`;
}

export function renderFacets(payload) {
  return (payload.facets || []).map((f) => {
    const clear = f.activeCount > 0
      ? `<button type="button" class="facet-clear" data-act="clear-facet" data-facet="${esc(f.key)}">清除本维度 ${f.activeCount} 项</button>`
      : '';
    return `
    <section class="facet-group" data-facet-group="${esc(f.key)}">
      <div class="facet-group-head">
        <div>
          <div class="facet-group-title">${esc(f.label)}</div>
          ${f.description ? `<p class="facet-group-desc">${esc(f.description)}</p>` : ''}
        </div>
        ${clear}
      </div>
      ${f.options.map((o) => renderOptionRow(f, o)).join('')}
    </section>`;
  }).join('');
}

export function renderResults(payload) {
  const labels = optionLabelMap(payload);
  return (payload.records || []).map((r) => {
    const badges = [];
    for (const f of payload.facets || []) {
      const values = r.values?.[f.key] || [];
      for (const v of values) {
        const label = labels.get(`${f.key}|${v}`) || v;
        const domainClass = f.key === 'domain' ? ' rb-domain' : '';
        badges.push(`<span class="rec-badge${domainClass}"><span class="rb-facet">${esc(f.label)}</span>${esc(label)}</span>`);
      }
    }
    return `
    <li class="record-card" data-record-id="${esc(r.id)}">
      <div class="record-head">
        <span class="record-id">${esc(r.id)}</span>
        <span class="record-rank">#${r.rank + 1} 稳定序</span>
        <h3>${esc(r.title)}</h3>
      </div>
      <div class="record-badges">${badges.join('')}</div>
      <div class="record-source">记录来源：${esc(r.source?.name || '未知')} · ${esc(r.source?.feed || '')}</div>
    </li>`;
  }).join('');
}

export function renderHistory(history, currentId) {
  const items = [...history.items].reverse(); // newest first
  if (!items.length) {
    return `<li class="history-empty">暂无检查点</li>`;
  }
  return items.map((cp) => {
    const current = cp.id === currentId ? ' current' : '';
    const time = new Date(cp.at).toLocaleTimeString('zh-CN', { hour12: false });
    return `
    <li class="cp-item${current}">
      <button type="button" class="cp-restore" data-act="restore-checkpoint" data-id="${esc(cp.id)}"
        title="恢复到检查点 ${cp.seq}：${esc(cp.label)}">
        <span class="cp-seq">#${cp.seq}</span>
        <span class="cp-label">${esc(cp.label)}</span>
        <span class="cp-meta">${esc(time)} · ${cp.resultCount ?? '–'} 条 · ${cp.conditions.length} 条件</span>
      </button>
    </li>`;
  }).join('');
}

function auditKindTag(kind) {
  const map = {
    payload_skipped: '上游跳过项',
    unavailable: '当前不可用',
    selected_blocked: '已选但被阻断',
  };
  return `<span class="audit-kind-tag ${esc(kind)}">${esc(map[kind] || kind)}</span>`;
}

function renderAuditItem(item) {
  const blockers = (item.blockers || []).map((b) => `
    <li>
      ${esc(b.reason)}
      <span class="blk-src">阻断条件来源：${esc(b.source?.name || '')} · ${esc(b.source?.feed || '')}</span>
    </li>`).join('');
  return `
  <article class="audit-item kind-${esc(item.kind)}" data-audit-key="${esc(item.facetKey)}.${esc(item.value)}">
    <div class="audit-title">
      <span class="audit-facet">${esc(item.facetLabel)}</span>
      <span>/</span>
      <strong>${esc(item.valueLabel)}</strong>
      ${auditKindTag(item.kind)}
      ${item.selected ? '<span class="audit-selected-tag">当前检查点已选</span>' : ''}
    </div>
    <p class="audit-reason">${esc(item.reason)}</p>
    <div class="audit-source">来源：${esc(item.source?.name || '未知来源')} · ${esc(item.source?.feed || '')}${item.source?.detail ? ` · ${esc(item.source.detail)}` : ''}</div>
    ${blockers ? `<ul class="audit-blockers">${blockers}</ul>` : ''}
    <button type="button" class="locate-btn" data-act="locate-option"
      data-facet="${esc(item.facetKey)}" data-value="${esc(item.value)}">定位到分面选项</button>
  </article>`;
}

export function renderAudit(payload) {
  const items = payload.skipAudit || [];
  const skipped = items.filter((i) => i.kind === 'payload_skipped');
  const blocked = items.filter((i) => i.kind !== 'payload_skipped');
  if (!items.length) {
    return `<p class="audit-empty">当前检查点没有跳过项或不可用项。</p>`;
  }
  const section = (title, list) => list.length
    ? `<h3 class="audit-section-title">${title}（${list.length}）</h3>${list.map(renderAuditItem).join('')}`
    : '';
  return section('上游声明的跳过项（始终保留原因与来源）', skipped)
    + section('因其他条件而不可用 / 被阻断的选项', blocked);
}

export function checkpointLabel(conditions, payload) {
  if (!conditions.length) {
    return '初始快照（无条件）';
  }
  const labels = [];
  for (const c of conditions.slice(0, 3)) {
    const facet = (payload.facets || []).find((f) => f.key === c.facetKey);
    const opt = facet?.options?.find((o) => o.value === c.value);
    labels.push(`${c.mode === 'exclude' ? '排除' : '包含'}·${opt?.label || c.value}`);
  }
  const more = conditions.length > 3 ? ` 等 ${conditions.length} 项` : '';
  return labels.join(' + ') + more;
}
