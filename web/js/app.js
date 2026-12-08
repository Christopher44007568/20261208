// app.js is the explorer controller: it owns the active condition set and the
// checkpoint timeline, calls the Go proxy for every state change, and renders
// the returned directly-renderable payload through render.js.

import { fetchExplore, ProxyError } from './api.js';
import { CheckpointHistory, cloneConditions } from './history.js';
import * as R from './render.js';

const el = {
  snapshotBadge: document.getElementById('snapshotBadge'),
  faultSelect: document.getElementById('faultSelect'),
  auditToggle: document.getElementById('auditToggle'),
  auditCount: document.getElementById('auditCount'),
  errorBanner: document.getElementById('errorBanner'),
  chips: document.getElementById('chips'),
  facetGroups: document.getElementById('facetGroups'),
  resultCount: document.getElementById('resultCount'),
  totalCount: document.getElementById('totalCount'),
  resultList: document.getElementById('resultList'),
  emptyState: document.getElementById('emptyState'),
  loadingBar: document.getElementById('loadingBar'),
  layout: document.getElementById('layout'),
  historyList: document.getElementById('historyList'),
  historyPanel: document.getElementById('historyPanel'),
  historyScrollBtn: document.getElementById('historyScrollBtn'),
  auditDrawer: document.getElementById('auditDrawer'),
  auditBody: document.getElementById('auditBody'),
  auditClose: document.getElementById('auditClose'),
  drawerBackdrop: document.getElementById('drawerBackdrop'),
  requestMeta: document.getElementById('requestMeta'),
  emptyClear: document.getElementById('emptyClear'),
};

const state = {
  conditions: [],
  fault: '',
  payload: null,
  error: null,
};

const history = new CheckpointHistory({ limit: 40 });
let loadToken = 0;
let pendingFocus = null;

function setLoading(busy) {
  el.loadingBar.hidden = !busy;
  el.layout.classList.toggle('is-busy', busy);
}

function renderError() {
  const err = state.error;
  if (!err) {
    el.errorBanner.hidden = true;
    el.errorBanner.innerHTML = '';
    return;
  }
  el.errorBanner.hidden = false;
  el.errorBanner.innerHTML = `
    <div class="error-main">
      <h3>请求代理异常 · ${R.esc(err.code || 'error')}（HTTP ${err.status || '–'}）</h3>
      <p>${R.esc(err.reason || '代理返回异常，但未提供原因。')}</p>
      <div class="error-meta">来源：${R.esc(err.source || 'facet-proxy')}${err.requestId ? ` · 请求编号 ${R.esc(err.requestId)}` : ''}${err.retryable ? ' · 该异常可重试' : ''}</div>
    </div>
    <div class="error-actions">
      <button type="button" class="btn btn-danger-outline" data-act="retry">重试本次请求</button>
      <button type="button" class="btn btn-danger-outline" data-act="recover-normal">切回正常代理</button>
      <button type="button" class="btn btn-danger-outline" data-act="dismiss-error">关闭提示</button>
    </div>`;
}

function renderAll() {
  const p = state.payload;
  if (!p) return;
  el.snapshotBadge.textContent = R.renderSnapshotBadge(p);
  el.chips.innerHTML = R.renderChips(p);
  el.facetGroups.innerHTML = R.renderFacets(p);
  el.resultList.innerHTML = R.renderResults(p);
  el.resultCount.textContent = String(p.resultCount);
  el.totalCount.textContent = String(p.totalCount);
  el.resultList.hidden = p.resultCount === 0;
  el.emptyState.hidden = p.resultCount !== 0;
  el.auditCount.textContent = String((p.skipAudit || []).length);
  el.auditBody.innerHTML = R.renderAudit(p);
  el.requestMeta.textContent = R.renderRequestMeta(p);
}

function renderHistoryTimeline() {
  el.historyList.innerHTML = R.renderHistory(history, history.currentId);
}

async function load() {
  const token = ++loadToken;
  setLoading(true);
  try {
    const data = await fetchExplore({ conditions: state.conditions, fault: state.fault });
    if (token !== loadToken) return;
    state.payload = data;
    state.error = null;
    state.conditions = cloneConditions(data.conditions);
    renderAll();
    renderError();

    const label = R.checkpointLabel(state.conditions, data);
    const { checkpoint } = history.record({
      conditions: state.conditions,
      resultCount: data.resultCount,
      snapshotId: data.snapshot?.id || '',
      digest: data.snapshot?.digest || '',
      label,
    });
    history.markCurrent(checkpoint.id);
    renderHistoryTimeline();
    focusPending();
  } catch (err) {
    if (token !== loadToken) return;
    state.error = err instanceof ProxyError ? err
      : new ProxyError({ reason: err?.message || String(err) });
    renderError();
  } finally {
    if (token === loadToken) setLoading(false);
  }
}

function findCondition(facetKey, value) {
  return state.conditions.find((c) => c.facetKey === facetKey && c.value === value) || null;
}

function toggleMode(facetKey, value, mode) {
  const existing = findCondition(facetKey, value);
  if (existing && existing.mode === mode) {
    state.conditions = state.conditions.filter((c) => !(c.facetKey === facetKey && c.value === value));
  } else {
    state.conditions = state.conditions
      .filter((c) => !(c.facetKey === facetKey && c.value === value));
    state.conditions.push({ facetKey, value, mode });
  }
  void load();
}

function removeCondition(facetKey, value) {
  state.conditions = state.conditions.filter((c) => !(c.facetKey === facetKey && c.value === value));
  void load();
}

function clearFacet(facetKey) {
  state.conditions = state.conditions.filter((c) => c.facetKey !== facetKey);
  void load();
}

function clearAll() {
  state.conditions = [];
  void load();
}

function openDrawer(auditKey = null) {
  el.auditDrawer.classList.add('open');
  el.auditDrawer.setAttribute('aria-hidden', 'false');
  el.drawerBackdrop.hidden = false;
  if (auditKey) {
    pendingFocus = { auditKey };
    requestAnimationFrame(() => focusPending());
  }
}

function closeDrawer() {
  el.auditDrawer.classList.remove('open');
  el.auditDrawer.setAttribute('aria-hidden', 'true');
  el.drawerBackdrop.hidden = true;
}

function focusOption(facetKey, value) {
  const row = document.getElementById(`opt-${facetKey}-${value}`);
  if (!row) return;
  row.scrollIntoView({ behavior: 'smooth', block: 'center' });
  row.classList.remove('is-flash');
  void row.offsetWidth;
  row.classList.add('is-flash');
}

function focusPending() {
  if (!pendingFocus) return;
  const focus = pendingFocus;
  pendingFocus = null;
  if (focus.auditKey) {
    const item = el.auditBody.querySelector(`[data-audit-key="${CSS.escape(focus.auditKey)}"]`);
    if (item) {
      item.scrollIntoView({ behavior: 'smooth', block: 'center' });
      item.classList.remove('is-flash');
      void item.offsetWidth;
      item.classList.add('is-flash');
    }
  } else if (focus.facetKey && focus.value) {
    focusOption(focus.facetKey, focus.value);
  }
}

// Global click delegation for all data-act controls, including re-rendered ones.
document.addEventListener('click', (event) => {
  const trigger = event.target.closest('[data-act]');
  if (!trigger) return;
  const act = trigger.dataset.act;
  const facetKey = trigger.dataset.facet;
  const value = trigger.dataset.value;

  switch (act) {
    case 'set-mode':
      toggleMode(facetKey, value, trigger.dataset.mode);
      break;
    case 'remove':
      removeCondition(facetKey, value);
      break;
    case 'clear-all':
      clearAll();
      break;
    case 'clear-facet':
      clearFacet(facetKey);
      break;
    case 'restore-checkpoint': {
      const cp = history.get(trigger.dataset.id);
      if (!cp) break;
      history.restore(cp.id);
      state.conditions = cloneConditions(cp.conditions);
      renderHistoryTimeline();
      void load();
      break;
    }
    case 'open-audit':
      openDrawer();
      break;
    case 'info':
      openDrawer(`${facetKey}.${value}`);
      break;
    case 'locate-option':
      closeDrawer();
      pendingFocus = { facetKey, value };
      requestAnimationFrame(() => focusPending());
      break;
    case 'retry':
      void load();
      break;
    case 'recover-normal':
      state.fault = '';
      el.faultSelect.value = '';
      void load();
      break;
    case 'dismiss-error':
      state.error = null;
      renderError();
      break;
    default:
      break;
  }
});

el.auditToggle.addEventListener('click', () => openDrawer());
el.auditClose.addEventListener('click', closeDrawer);
el.drawerBackdrop.addEventListener('click', closeDrawer);
el.emptyClear.addEventListener('click', clearAll);
el.historyScrollBtn.addEventListener('click', () => {
  el.historyPanel.scrollIntoView({ behavior: 'smooth', block: 'start' });
});
el.faultSelect.addEventListener('change', () => {
  state.fault = el.faultSelect.value;
  void load();
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape' && el.auditDrawer.classList.contains('open')) {
    closeDrawer();
  }
});

renderHistoryTimeline();
void load();
