"use strict";

const state = {
  cases: [],
  data: null,
  filter: "all",
  query: "",
  selectedId: null,
  forcedIds: new Set(),
  dom: null,
  loading: false,
};

const el = {};
const KIND = {
  role: { label: "角色", css: "role", icon: "R" },
  name: { label: "名称", css: "name", icon: "N" },
  state: { label: "状态", css: "state", icon: "S" },
  parent: { label: "父子关系", css: "parent", icon: "P" },
  added: { label: "新增", css: "added", icon: "+" },
  removed: { label: "删除", css: "removed", icon: "−" },
};
const FIELD_LABEL = { role: "角色", name: "名称", states: "状态", parent: "父级" };
const ROLE_ABBR = {
  document: "DOC", main: "MAIN", heading: "H", group: "GRP", region: "REG",
  complementary: "ASIDE", text: "TXT", status: "STS", table: "TBL", row: "ROW",
  cell: "CELL", button: "BTN", link: "LNK", textbox: "TXT", radio: "RAD",
};
const INTERACTIVE_ROLES = new Set(["button", "link", "textbox", "radio"]);
const CONTAINER_ROLES = new Set(["document", "main", "group", "region", "complementary"]);
const TABLE_ROLES = new Set(["table", "row", "cell"]);

document.addEventListener("DOMContentLoaded", init);

async function init() {
  cacheElements();
  bindEvents();
  renderRuleContent();
  await loadCases();
  await loadDiff(false);
}

function cacheElements() {
  [
    "caseSelect", "fromVersion", "toVersion", "routeHint", "captureTime", "syncText",
    "revisionChip", "metricTotal", "metricTotalHint", "metricMatched", "metricMatchedHint",
    "metricConflict", "metricConflictHint", "metricFixed", "metricFixedHint", "conflictMetric",
    "visibleCount", "beforeNodeCount", "afterNodeCount", "filterAllCount", "filterRoleCount",
    "filterNameCount", "filterStateCount", "filterParentCount", "filterAddedCount",
    "filterRemovedCount", "filterConflictCount", "clearFilters", "conflictBanner",
    "conflictBannerTitle", "conflictBannerText", "showConflictButton", "diffList",
    "emptyState", "emptyTitle", "emptyText", "emptyReset", "loadingState", "inspectorContent",
    "historyList", "searchInput", "reloadButton", "resetButton", "apiBusinessNo", "domModal",
    "domBeforeTab", "domAfterTab", "domTargetSelector", "locateState", "domBrowserAddress",
    "domPreview", "copySelectorButton", "historyModal", "historyModalContent", "ruleModal",
    "ruleModalContent", "toastRegion", "helpButton", "alignmentHelp",
  ].forEach((id) => { el[id] = document.getElementById(id); });
  el.filterChips = Array.from(document.querySelectorAll(".filter-chip"));
}

function bindEvents() {
  el.caseSelect.addEventListener("change", async () => {
    state.filter = "all";
    state.query = "";
    state.selectedId = null;
    el.searchInput.value = "";
    await loadDiff(false);
  });
  el.reloadButton.addEventListener("click", () => loadDiff(false, true));
  el.resetButton.addEventListener("click", () => loadDiff(true, false));
  el.searchInput.addEventListener("input", () => {
    state.query = el.searchInput.value.trim();
    refreshVisible();
  });
  el.searchInput.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      el.searchInput.value = "";
      state.query = "";
      refreshVisible();
    }
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "/" && !isTyping(event.target)) {
      event.preventDefault();
      el.searchInput.focus();
    }
    if (event.key === "Escape") closeModals();
  });

  el.filterChips.forEach((chip) => {
    chip.addEventListener("click", () => {
      state.filter = chip.dataset.filter;
      if (state.filter === "conflict") {
        el.searchInput.value = "";
        state.query = "";
      }
      refreshVisible();
    });
  });
  el.clearFilters.addEventListener("click", clearFilterState);
  el.emptyReset.addEventListener("click", clearFilterState);
  el.showConflictButton.addEventListener("click", () => {
    state.filter = "conflict";
    state.query = "";
    el.searchInput.value = "";
    refreshVisible();
  });

  el.diffList.addEventListener("click", (event) => {
    const row = event.target.closest("[data-diff-id]");
    if (row) selectDiff(row.dataset.diffId);
  });
  el.diffList.addEventListener("keydown", (event) => {
    const row = event.target.closest("[data-diff-id]");
    if (!row) return;
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      selectDiff(row.dataset.diffId);
    }
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const rows = Array.from(el.diffList.querySelectorAll("[data-diff-id]"));
      const index = rows.indexOf(row);
      const next = rows[index + (event.key === "ArrowDown" ? 1 : -1)];
      if (next) {
        selectDiff(next.dataset.diffId);
        next.focus({ preventScroll: true });
      }
    }
  });

  el.inspectorContent.addEventListener("click", (event) => {
    const locate = event.target.closest("[data-locate]");
    const fix = event.target.closest("[data-fix]");
    const reload = event.target.closest("[data-refresh]");
    if (locate) openDomLocator(locate.dataset.locate, locate.dataset.side);
    if (fix) fixDiff(fix.dataset.fix);
    if (reload) loadDiff(false, true);
  });
  el.historyList.addEventListener("click", (event) => {
    const button = event.target.closest("[data-history-id]");
    if (button) openHistorySnapshot(button.dataset.historyId);
  });

  el.helpButton.addEventListener("click", () => openModal("rule"));
  el.alignmentHelp.addEventListener("click", () => openModal("rule"));
  document.querySelectorAll("[data-close-modal]").forEach((node) => {
    node.addEventListener("click", () => closeModal(node.dataset.closeModal));
  });
  el.domBeforeTab.addEventListener("click", () => selectDomVersion("before"));
  el.domAfterTab.addEventListener("click", () => selectDomVersion("after"));
  el.copySelectorButton.addEventListener("click", copyDomSelector);
}

function isTyping(target) {
  return target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA" || target.isContentEditable);
}

async function api(url, options = {}) {
  const response = await fetch(url, {
    headers: { "Accept": "application/json", "Content-Type": "application/json" },
    ...options,
  });
  let body;
  try {
    body = await response.json();
  } catch {
    body = {};
  }
  if (!response.ok) throw new Error(body.error || `请求失败 (${response.status})`);
  return body;
}

async function loadCases() {
  try {
    const result = await api("/api/a11y/cases");
    state.cases = result.cases || [];
    el.caseSelect.innerHTML = state.cases.map((item) =>
      `<option value="${escapeHTML(item.businessNo)}">${escapeHTML(item.businessNo)} · ${escapeHTML(item.caseName)}</option>`
    ).join("");
  } catch (error) {
    showToast(`样例列表读取失败：${error.message}`, "warn");
  }
}

async function loadDiff(reset = false, announce = false) {
  const businessNo = el.caseSelect.value || "WO-2026-0801";
  state.loading = true;
  el.loadingState.hidden = false;
  el.emptyState.hidden = true;
  el.diffList.innerHTML = "";
  try {
    const result = await api(`/api/a11y/diff?businessNo=${encodeURIComponent(businessNo)}${reset ? "&reset=1" : ""}`);
    state.data = result;
    state.forcedIds = new Set();
    const existing = result.diffs.some((diff) => diff.id === state.selectedId);
    if (!existing) state.selectedId = result.diffs[0]?.id || null;
    renderAll();
    if (announce) showToast("已重新读取只读快照，未触发目标页面。", "success");
    if (reset) showToast("样例已恢复初始快照；相同业务编号可重复测试。", "success");
  } catch (error) {
    el.diffList.innerHTML = errorStateHTML(error.message);
    showToast(`快照载入失败：${error.message}`, "warn");
  } finally {
    state.loading = false;
    el.loadingState.hidden = true;
  }
}

function renderAll() {
  if (!state.data) return;
  renderMeta();
  renderMetrics();
  renderFilterCounts();
  refreshVisible();
  renderHistory();
}

function renderMeta() {
  const data = state.data;
  el.fromVersion.textContent = data.releaseFrom;
  el.toVersion.textContent = data.releaseTo;
  el.routeHint.textContent = data.route;
  el.captureTime.textContent = formatCaptureTime(data.capturedAt);
  el.syncText.textContent = data.summary.total ? "已同步 · 有差异" : "已同步 · 无差异";
  el.revisionChip.textContent = `REV ${String(data.revision).padStart(2, "0")}`;
  el.beforeNodeCount.textContent = `${data.summary.beforeNodes} 节点`;
  el.afterNodeCount.textContent = `${data.summary.afterNodes} 节点`;
  el.apiBusinessNo.textContent = data.businessNo;
}

function renderMetrics() {
  const s = state.data.summary;
  el.metricTotal.textContent = s.total;
  el.metricTotalHint.textContent = `角色 ${s.role} · 名称 ${s.name} · 状态 ${s.state}`;
  el.metricMatched.textContent = `${s.matched}`;
  el.metricMatchedHint.textContent = `修改前 ${s.beforeNodes} / 修改后 ${s.afterNodes} 节点`;
  el.metricConflict.textContent = s.conflict;
  el.metricConflictHint.textContent = s.conflict ? "低置信度对齐需确认" : "当前无对齐冲突";
  el.metricFixed.textContent = s.fixed;
  el.metricFixedHint.textContent = s.fixed ? "历史快照已保留" : "尚未执行修复重算";
  el.conflictMetric.classList.toggle("has-conflict", s.conflict > 0);
}

function renderFilterCounts() {
  const s = state.data.summary;
  el.filterAllCount.textContent = s.total;
  el.filterRoleCount.textContent = s.role;
  el.filterNameCount.textContent = s.name;
  el.filterStateCount.textContent = s.state;
  el.filterParentCount.textContent = s.parent;
  el.filterAddedCount.textContent = s.added;
  el.filterRemovedCount.textContent = s.removed;
  el.filterConflictCount.textContent = s.conflict;
  el.filterChips.forEach((chip) => {
    const active = chip.dataset.filter === state.filter;
    chip.classList.toggle("active", active);
    chip.setAttribute("aria-pressed", String(active));
  });
  el.clearFilters.hidden = state.filter === "all" && !state.query;
}

function matchesBaseFilter(diff) {
  if (state.filter !== "all") {
    if (state.filter === "conflict" && !diff.conflict) return false;
    if (state.filter === "added" && diff.kind !== "added") return false;
    if (state.filter === "removed" && diff.kind !== "removed") return false;
    if (["role", "name", "state", "parent"].includes(state.filter)) {
      if (!(diff.fields || []).some((field) => field.field === state.filter)) return false;
    }
  }
  if (!state.query) return true;
  const query = state.query.toLocaleLowerCase();
  const haystack = [
    diff.summary, diff.detail,
    diff.before?.name, diff.after?.name, diff.before?.role, diff.after?.role,
    diff.before?.path, diff.after?.path, diff.before?.domSelector, diff.after?.domSelector,
  ].filter(Boolean).join(" ").toLocaleLowerCase();
  return haystack.includes(query);
}

function refreshVisible() {
  if (!state.data) return;
  const all = state.data.diffs;
  const visible = all.filter(matchesBaseFilter);
  const hiddenConflicts = all.filter((diff) => diff.conflict && !matchesBaseFilter(diff));
  let rows = visible;
  state.forcedIds = new Set();
  if (visible.length === 0 && hiddenConflicts.length > 0) {
    rows = hiddenConflicts;
    state.forcedIds = new Set(hiddenConflicts.map((diff) => diff.id));
  }
  if (!rows.some((diff) => diff.id === state.selectedId)) {
    state.selectedId = rows[0]?.id || null;
  }
  renderDiffList(rows);
  renderConflictBanner(visible, hiddenConflicts, rows);
  renderInspector();
  renderFilterCounts();
}

function renderConflictBanner(visible, hiddenConflicts, rows) {
  if (!hiddenConflicts.length) {
    el.conflictBanner.hidden = true;
    return;
  }
  el.conflictBanner.hidden = false;
  if (visible.length === 0) {
    el.conflictBannerTitle.textContent = `筛选后没有普通差异，已强制显示 ${hiddenConflicts.length} 项冲突`;
    el.conflictBannerText.textContent = "所选对象或过滤条件更新后，冲突差异仍保留在列表中，避免被静默隐藏。";
    el.showConflictButton.textContent = "聚焦冲突";
  } else {
    el.conflictBannerTitle.textContent = `另有 ${hiddenConflicts.length} 项对齐冲突被当前筛选隐藏`;
    el.conflictBannerText.textContent = "冲突需人工确认。点击下方按钮可立即查看全部冲突差异。";
    el.showConflictButton.textContent = "查看冲突";
  }
  if (!rows.length) el.conflictBanner.hidden = true;
}

function renderDiffList(rows) {
  el.visibleCount.textContent = rows.length;
  el.emptyState.hidden = rows.length > 0;
  el.diffList.innerHTML = "";
  if (!rows.length) {
    el.emptyState.hidden = false;
    el.emptyReset.hidden = state.data.summary.total === 0;
    el.emptyTitle.textContent = state.data.summary.total === 0 ? "当前快照没有无障碍树差异" : "当前筛选没有差异";
    el.emptyText.textContent = state.data.summary.total === 0
      ? "修改前后的角色、名称、状态和父子关系一致。可以切换业务编号继续检查。"
      : "调整搜索或差异类型筛选，或检查是否存在未显示的对齐冲突。";
    return;
  }
  el.emptyState.hidden = true;
  el.diffList.innerHTML = rows.map((diff) => diffRowHTML(diff)).join("");
}

function diffRowHTML(diff) {
  const kind = KIND[diff.kind] || KIND.name;
  const selected = diff.id === state.selectedId;
  const forced = state.forcedIds.has(diff.id);
  const depthBefore = nodeDepth(diff.before);
  const depthAfter = nodeDepth(diff.after);
  const axis = diff.kind === "added" ? "+" : diff.kind === "removed" ? "−" : "→";
  const aria = `${kind.label}：${diff.summary || diff.detail || ""}`;
  return `
    <div class="diff-row ${selected ? "selected" : ""} ${forced ? "forced" : ""} ${diff.conflict ? "conflict" : ""} kind-${escapeHTML(diff.kind)}"
      role="option" tabindex="${selected ? "0" : "-1"}" aria-selected="${selected}"
      data-diff-id="${escapeHTML(diff.id)}" aria-label="${escapeHTML(aria)}">
      ${diffSideHTML(diff, diff.before, "before", depthBefore)}
      <div class="change-axis">
        <span class="change-pill change-${kind.css}">${kind.icon} ${escapeHTML(kind.label)}</span>
        <span class="axis-arrow ${diff.kind === "added" || diff.kind === "removed" ? "diff" : ""}">${axis}</span>
        ${diff.conflict ? `<span class="conflict-flag"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 2.5 1.8 17h16.4L10 2.5Z"/><path d="M10 7.5v4M10 14.3v.2"/></svg>需确认</span>` : ""}
      </div>
      ${diffSideHTML(diff, diff.after, "after", depthAfter)}
    </div>`;
}

function diffSideHTML(diff, node, side, depth) {
  if (!node) {
    const text = side === "before" ? "该节点仅存在于修改后" : "该节点仅存在于修改前";
    return `<div class="diff-side ${side}"><div class="missing-node" style="--depth:${depth}"><i>${side === "before" ? "+" : "−"}</i>${text}</div></div>`;
  }
  const nameChanged = (diff.fields || []).some((field) => field.field === "name");
  const statesChanged = (diff.fields || []).some((field) => field.field === "states");
  const parentChanged = (diff.fields || []).some((field) => field.field === "parent");
  const statesHTML = node.states?.length
    ? `<div class="state-row">${node.states.map((value) => `<span class="state-chip ${statesChanged ? "changed" : ""}">${escapeHTML(value)}</span>`).join("")}</div>`
    : `<div class="node-path"><span>无状态</span></div>`;
  const parentText = node.parentPath || "根节点";
  return `
    <div class="diff-side ${side}">
      <div class="node-stack">
        <span class="tree-indent" style="--depth:${Math.min(depth, 8)}" aria-hidden="true"></span>
        <span class="role-badge ${roleTone(node.role)}" title="${escapeHTML(node.role)}">${escapeHTML(roleAbbr(node.role))}</span>
        <div class="node-copy">
          <div class="node-title">
            <span class="node-name ${nameChanged ? "changed" : ""}">${escapeHTML(node.name || "（无名称）")}</span>
            <span class="node-id">${escapeHTML(node.id)}</span>
          </div>
          <div class="node-path">
            <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4v5a2 2 0 0 0 2 2h8M10 8l3 3-3 3"/></svg>
            <span class="${parentChanged ? "changed" : ""}">${escapeHTML(parentText)}</span>
          </div>
          ${statesHTML}
        </div>
      </div>
    </div>`;
}

function nodeDepth(node) {
  if (!node?.path) return 0;
  return Math.max(0, (node.path.match(/›/g) || []).length);
}

function roleTone(role) {
  if (INTERACTIVE_ROLES.has(role)) return "role-tone-interactive";
  if (CONTAINER_ROLES.has(role)) return "role-tone-container";
  if (TABLE_ROLES.has(role)) return "role-tone-table";
  return "role-tone-text";
}

function roleAbbr(role) {
  return ROLE_ABBR[role] || role.slice(0, 4).toUpperCase();
}

function selectDiff(id) {
  if (!state.data || !id) return;
  const diff = state.data.diffs.find((item) => item.id === id);
  if (!diff) return;
  state.selectedId = id;
  el.diffList.querySelectorAll("[data-diff-id]").forEach((row) => {
    const selected = row.dataset.diffId === id;
    row.classList.toggle("selected", selected);
    row.setAttribute("aria-selected", String(selected));
    row.tabIndex = selected ? 0 : -1;
  });
  renderInspector();
}

function clearFilterState() {
  state.filter = "all";
  state.query = "";
  el.searchInput.value = "";
  refreshVisible();
}

function formatCaptureTime(value) {
  if (!value) return "时间未知";
  const date = new Date(value);
  if (Number.isNaN(date.valueOf())) return value;
  return new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", hour12: false,
  }).format(date).replaceAll("/", "-");
}

function formatHistoryTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.valueOf())) return String(value);
  return new Intl.DateTimeFormat("zh-CN", {
    timeZone: "Asia/Shanghai", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false,
  }).format(date).replaceAll("/", "-");
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function errorStateHTML(message) {
  return `<div class="empty-state"><span class="empty-mark">!</span><h3>快照读取失败</h3><p>${escapeHTML(message)}</p><button class="button ghost small" onclick="location.reload()">重新载入</button></div>`;
}

function showToast(message, type = "success") {
  const icon = type === "warn"
    ? `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3 2.8 20h18.4L12 3Z"/><path d="M12 9v5M12 17.2v.2"/></svg>`
    : `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12.5 9.5 17 19 7"/></svg>`;
  const toast = document.createElement("div");
  toast.className = `toast ${type}`;
  toast.innerHTML = `${icon}<span>${escapeHTML(message)}</span>`;
  el.toastRegion.appendChild(toast);
  window.setTimeout(() => {
    toast.classList.add("leaving");
    window.setTimeout(() => toast.remove(), 220);
  }, 4200);
}

function currentDiff() {
  return state.data?.diffs.find((diff) => diff.id === state.selectedId) || null;
}

function renderInspector() {
  const diff = currentDiff();
  if (!diff) {
    el.inspectorContent.innerHTML = `
      <div class="inspector-placeholder">
        <span class="placeholder-orbit" aria-hidden="true"></span>
        <p>${state.data ? "当前筛选没有可查看的差异<br>调整筛选条件后重试" : "选择左侧任意差异<br>查看角色、名称、状态与 DOM 位置"}</p>
      </div>`;
    return;
  }

  const kind = KIND[diff.kind] || KIND.name;
  const primary = diff.after || diff.before;
  const domNode = diff.after?.domSelector ? diff.after : diff.before?.domSelector ? diff.before : null;
  const domSide = diff.after?.domSelector ? "after" : diff.before?.domSelector ? "before" : null;
  const fields = diff.fields || [];
  const surfaceFields = fields.length ? fields.map(fieldRowHTML).join("") : existenceFieldHTML(diff);
  const compare = `
    <div class="compare-grid">
      ${compareCardHTML(diff.before, "修改前", "before")}
      <div class="compare-vs" aria-hidden="true">→</div>
      ${compareCardHTML(diff.after, "修改后", "after")}
    </div>`;

  el.inspectorContent.innerHTML = `
    <div class="selected-summary">
      <div class="selection-top">
        <span class="change-pill change-${kind.css}">${kind.icon} ${escapeHTML(kind.label)}</span>
        ${diff.conflict ? `<span class="conflict-flag"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 2.5 1.8 17h16.4L10 2.5Z"/><path d="M10 7.5v4M10 14.3v.2"/></svg>对齐冲突</span>` : ""}
        <span class="diff-id" title="${escapeHTML(diff.id)}">${escapeHTML(diff.id)}</span>
      </div>
      <div class="selection-node">
        <span class="selection-role ${roleTone(primary.role)}">${escapeHTML(roleAbbr(primary.role))}</span>
        <div class="selection-title">
          <h3>${escapeHTML(primary.name || "（无名称）")}</h3>
          <span>${escapeHTML(primary.role)} · ${escapeHTML(primary.id)}</span>
        </div>
      </div>
      <p class="selection-detail">${escapeHTML(diff.detail || diff.summary)}</p>
      <div class="alignment-box">
        <span>对齐依据</span>
        <strong>${escapeHTML(diff.alignment)}</strong>
        <span class="confidence ${diff.conflict ? "low" : ""}">${diff.conflict ? "低置信度 · 需确认" : "高置信度 · 已对齐"}</span>
      </div>
      ${diff.conflict ? `<div class="align-conflict"><svg viewBox="0 0 20 20" aria-hidden="true"><path d="M10 2.5 1.8 17h16.4L10 2.5Z"/><path d="M10 7.5v4M10 14.3v.2"/></svg>同级存在同名候选，自动对齐可能不唯一；差异已保留，不会因筛选而隐藏。</div>` : ""}
    </div>
    <div class="inspector-section">
      <div class="section-title"><h4>属性对照</h4><small>${fields.length || 1} 项变化</small></div>
      ${compare}
      <div class="field-diff-list">${surfaceFields}</div>
    </div>
    <div class="inspector-section">
      <div class="section-title"><h4>真实 DOM 定位</h4><small>READ ONLY</small></div>
      <div class="dom-target-card">
        <div class="dom-label"><span>目标选择器</span><span>${domNode ? "已映射" : "无映射"}</span></div>
        <code>${escapeHTML(domNode?.domSelector || "无可用 DOM 选择器")}</code>
        <button class="button ghost small" type="button" ${domNode ? `data-locate="${escapeHTML(diff.id)}" data-side="${domSide}"` : "disabled"}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="11" cy="11" r="6"/><path d="M11 2v3M11 17v3M2 11h3M17 11h3M16 16l4 4"/></svg>
          ${domNode ? "在只读页面中定位" : "无 DOM 映射"}
        </button>
      </div>
      <div class="safe-caption">
        <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="5" y="10" width="14" height="10" rx="2"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg>
        <span>定位只添加高亮，不调用 focus()、click() 或任何目标页面动作。</span>
      </div>
    </div>
    <div class="inspector-section">
      <div class="section-title"><h4>修复与重算</h4><small>DEMO DATA</small></div>
      <div class="fix-actions">
        <button class="button warn" type="button" data-fix="${escapeHTML(diff.id)}" ${state.loading ? "disabled" : ""}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4.5 8.5A8 8 0 1 1 4 14M4.5 4v5h5"/></svg>
          模拟外部修复并重算
        </button>
        <button class="button ghost" type="button" data-refresh>重新载入</button>
      </div>
      <p class="fix-note">样例接口只修改测试快照并重算相关子树；历史差异会保留，查看器不会向真实页面发送操作。</p>
    </div>
    <div class="inspector-section">
      <div class="section-title"><h4>最近活动</h4><small>${escapeHTML(state.data.businessNo)}</small></div>
      <div class="mini-history">${miniHistoryHTML()}</div>
    </div>`;
}

function compareCardHTML(node, label, side) {
  if (!node) return `<div class="compare-card missing">仅存在于${side === "before" ? "修改后" : "修改前"}</div>`;
  const states = node.states?.length
    ? `<div class="mini-states">${node.states.map((value) => `<span>${escapeHTML(value)}</span>`).join("")}</div>`
    : `<p>无状态</p>`;
  return `
    <div class="compare-card ${side}">
      <div class="compare-card-head"><span>${label}</span><em>${escapeHTML(roleAbbr(node.role))}</em></div>
      <strong title="${escapeHTML(node.name)}">${escapeHTML(node.name || "（无名称）")}</strong>
      <p title="${escapeHTML(node.parentPath || "根节点")}">父级：${escapeHTML(node.parentPath || "根节点")}</p>
      ${states}
    </div>`;
}

function fieldRowHTML(field) {
  return `
    <div class="field-row">
      <span class="field-name">${escapeHTML(FIELD_LABEL[field.field] || field.field)}</span>
      <span class="field-value before" title="${escapeHTML(field.before)}">${escapeHTML(field.before || "—")}</span>
      <span class="field-arrow">→</span>
      <span class="field-value after" title="${escapeHTML(field.after)}">${escapeHTML(field.after || "—")}</span>
    </div>`;
}

function existenceFieldHTML(diff) {
  if (diff.kind === "added") {
    return `<div class="field-row only-after"><span class="field-name">节点</span><span class="field-value">不存在</span><span class="field-arrow">→</span><span class="field-value after">新增 ${escapeHTML(diff.after?.role || "")}</span></div>`;
  }
  return `<div class="field-row only-before"><span class="field-name">节点</span><span class="field-value">${escapeHTML(diff.before?.role || "")}</span><span class="field-arrow">→</span><span class="field-value after">已删除</span></div>`;
}

function miniHistoryHTML() {
  const history = (state.data?.history || []).slice(0, 3);
  if (!history.length) return `<span class="field-empty">暂无活动记录</span>`;
  return history.map((entry) => `
    <div class="mini-history-item">
      <span class="mini-history-dot ${entry.action === "capture" ? "scan" : ""}"></span>
      <div class="mini-history-copy">
        <strong>${escapeHTML(entry.title)}</strong>
        <span>${escapeHTML(formatHistoryTime(entry.at))} · ${entry.diffCount} 项差异</span>
      </div>
      <span class="mini-history-rev">R${String(entry.revision).padStart(2, "0")}</span>
    </div>`).join("");
}

async function fixDiff(diffId) {
  if (!state.data || state.loading) return;
  const button = el.inspectorContent.querySelector(`[data-fix="${cssEscape(diffId)}"]`);
  if (button) {
    button.disabled = true;
    button.innerHTML = `<span class="loader" style="width:14px;height:14px"></span> 正在修复并重算…`;
  }
  state.loading = true;
  try {
    const result = await api("/api/a11y/fix", {
      method: "POST",
      body: JSON.stringify({ businessNo: state.data.businessNo, diffId }),
    });
    state.data = result;
    state.loading = false;
    const previousIndex = result.diffs.findIndex((diff) => diff.id === state.selectedId);
    state.selectedId = result.diffs[Math.max(0, Math.min(previousIndex, result.diffs.length - 1))]?.id || null;
    renderAll();
    const latest = result.history[0];
    const recalculated = latest?.recalculated?.length || 0;
    showToast(`已模拟外部修复并重算 ${recalculated} 个相关节点；旧差异已归档。`, "success");
  } catch (error) {
    showToast(`修复重算失败：${error.message}`, "warn");
    if (button) button.disabled = false;
    renderInspector();
  } finally {
    state.loading = false;
  }
}

function cssEscape(value) {
  if (window.CSS?.escape) return CSS.escape(value);
  return String(value).replaceAll('"', '\\"');
}

function renderHistory() {
  const history = state.data?.history || [];
  if (!history.length) {
    el.historyList.innerHTML = `<div class="history-empty">暂无历史记录</div>`;
    return;
  }
  el.historyList.innerHTML = history.map((entry, index) => {
    const archived = entry.archived || [];
    const latest = index === 0;
    return `
      <article class="history-card ${latest ? "latest" : ""}">
        <div class="history-top">
          <span class="history-revision">REV ${String(entry.revision).padStart(2, "0")}</span>
          <span class="history-time">${escapeHTML(formatHistoryTime(entry.at))}</span>
          <span class="history-action">${entry.action === "capture" ? "只读抓取" : "已归档"}</span>
        </div>
        <h3>${escapeHTML(entry.title)}</h3>
        <p>${escapeHTML(entry.detail)}</p>
        <div class="history-stats">
          <span class="history-stat"><b>${entry.diffCount}</b><span>重算前差异</span></span>
          <span class="history-stat"><b>${entry.conflictCount}</b><span>冲突</span></span>
          <span class="history-stat"><b>${archived.length || "—"}</b><span>归档条目</span></span>
        </div>
        ${archived.length ? `<button class="button ghost small" type="button" data-history-id="${escapeHTML(entry.id)}">查看历史差异</button>` : ""}
      </article>`;
  }).join("");
}

function openHistorySnapshot(id) {
  const entry = state.data?.history.find((item) => item.id === id);
  if (!entry) return;
  const archived = entry.archived || [];
  el.historyModalContent.innerHTML = `
    <div class="history-detail-meta">
      <span class="history-revision">REV ${String(entry.revision).padStart(2, "0")}</span>
      <span>${escapeHTML(formatHistoryTime(entry.at))}</span>
      <span>${escapeHTML(state.data.businessNo)}</span>
    </div>
    <p class="history-detail-note">${escapeHTML(entry.detail)} 下列 ${archived.length} 项为修复前归档差异，仍按角色、名称和父子关系对齐。</p>
    <div class="archived-list">
      ${archived.length ? archived.map((diff) => {
        const kind = KIND[diff.kind] || KIND.name;
        return `<div class="archived-row">
          <code>${escapeHTML(kind.label)}</code>
          <span>${escapeHTML(diff.summary || diff.detail)}</span>
          <em>${escapeHTML(diff.alignment)}</em>
        </div>`;
      }).join("") : `<div class="archived-empty">该快照没有归档差异</div>`}
    </div>`;
  openModal("history");
}

function renderRuleContent() {
  if (!el.ruleModalContent) return;
  el.ruleModalContent.innerHTML = `
    <p>对齐不是按节点 ID 猜测，而是逐层比较无障碍对象的业务语义。置信度低的匹配仍会展示差异，并明确标记冲突。</p>
    <div class="rule-steps">
      <div class="rule-step"><b>01</b><span>先对齐根节点，再在同一父级下按<strong>角色 + 名称</strong>匹配兄弟节点。</span><em>HIGH</em></div>
      <div class="rule-step"><b>02</b><span>全局唯一角色名称可识别<strong>跨父级迁移</strong>，并报告父子关系变化。</span><em>HIGH</em></div>
      <div class="rule-step"><b>03</b><span>角色或名称变化时，以<strong>服务端 DOM 锚点 + 父级位置</strong>做回退匹配。</span><em>MEDIUM</em></div>
      <div class="rule-step"><b>04</b><span>同级同名候选无法唯一确定时，保留差异并标记<strong>对齐冲突</strong>，筛选不会静默隐藏它。</span><em>REVIEW</em></div>
    </div>
    <div class="rule-foot">匹配结果只读取快照。选择差异、打开 DOM 定位和切换版本都不会聚焦真实目标元素，也不会触发点击、提交或键盘动作。</div>
    <div class="rule-steps" style="margin-top:13px">
      <div class="rule-step"><b>Go</b><span><code>GET /api/a11y/diff?businessNo=WO-2026-0801&amp;reset=1</code><br>同编号重置后得到相同样例，便于自动化和重复测试。</span><em>API</em></div>
    </div>`;
}

function openModal(name) {
  closeModals(false);
  const modal = modalByName(name);
  if (!modal) return;
  modal.hidden = false;
  document.body.style.overflow = "hidden";
  const close = modal.querySelector("[data-close-modal]");
  window.requestAnimationFrame(() => close?.focus({ preventScroll: true }));
}

function closeModal(name) {
  const modal = modalByName(name);
  if (modal) modal.hidden = true;
  if (name === "dom") state.dom = null;
  if (!document.querySelector(".modal:not([hidden])")) document.body.style.overflow = "";
}

function closeModals(clearDom = true) {
  ["dom", "history", "rule"].forEach((name) => {
    const modal = modalByName(name);
    if (modal) modal.hidden = true;
  });
  document.body.style.overflow = "";
  if (clearDom) state.dom = null;
}

function modalByName(name) {
  return { dom: el.domModal, history: el.historyModal, rule: el.ruleModal }[name] || null;
}

function openDomLocator(diffId, requestedSide) {
  const diff = state.data?.diffs.find((item) => item.id === diffId);
  if (!diff) return;
  const side = requestedSide === "before" && diff.before?.domSelector
    ? "before"
    : diff.after?.domSelector ? "after" : diff.before?.domSelector ? "before" : null;
  if (!side) {
    showToast("该差异没有可定位的 DOM 选择器。", "warn");
    return;
  }
  state.dom = { diffId, version: side, diff };
  openModal("dom");
  renderDomPreview();
}

function selectDomVersion(version) {
  if (!state.dom) return;
  const node = version === "before" ? state.dom.diff.before : state.dom.diff.after;
  if (!node?.domSelector) return;
  state.dom.version = version;
  renderDomPreview();
}

function renderDomPreview() {
  if (!state.dom || !state.data) return;
  const { diff, version } = state.dom;
  const node = version === "before" ? diff.before : diff.after;
  const beforeAvailable = Boolean(diff.before?.domSelector);
  const afterAvailable = Boolean(diff.after?.domSelector);
  el.domBeforeTab.disabled = !beforeAvailable;
  el.domAfterTab.disabled = !afterAvailable;
  el.domBeforeTab.classList.toggle("active", version === "before");
  el.domAfterTab.classList.toggle("active", version === "after");
  el.domBeforeTab.setAttribute("aria-selected", String(version === "before"));
  el.domAfterTab.setAttribute("aria-selected", String(version === "after"));
  el.domBrowserAddress.textContent = `${state.data.route} · ${version === "before" ? state.data.releaseFrom : state.data.releaseTo}`;
  el.domTargetSelector.textContent = node?.domSelector || "—";
  el.locateState.classList.toggle("missing", !node?.domSelector);
  el.locateState.textContent = node?.domSelector ? "已只读高亮" : "该版本无节点";
  el.domPreview.innerHTML = pageMarkup(state.data.businessNo, version);
  el.domPreview.setAttribute("inert", "");
  window.requestAnimationFrame(() => highlightDomTarget(node?.domId));
}

function highlightDomTarget(domId) {
  if (!domId) return;
  const target = document.getElementById(domId);
  if (!target) {
    el.locateState.classList.add("missing");
    el.locateState.textContent = "预览中无对应元素";
    return;
  }
  target.classList.add("dom-target");
  const previewRect = el.domPreview.getBoundingClientRect();
  const targetRect = target.getBoundingClientRect();
  const offset = targetRect.top - previewRect.top - (el.domPreview.clientHeight / 2) + (targetRect.height / 2);
  el.domPreview.scrollTop += offset;
}

async function copyDomSelector() {
  const value = el.domTargetSelector.textContent;
  if (!value || value === "—") return;
  try {
    await navigator.clipboard.writeText(value);
    showToast("DOM 选择器已复制。", "success");
  } catch {
    showToast("剪贴板不可用，请手动选择器文本。", "warn");
  }
}

function pageMarkup(businessNo, version) {
  const after = version === "after";
  if (businessNo === "WO-2026-0802") return checkoutPageMarkup(after);
  if (businessNo === "WO-2026-0803") return accountPageMarkup();
  return orderPageMarkup(after);
}

function orderPageMarkup(after) {
  return `
    <div class="mock-page" id="order-page">
      <header class="mock-header">
        <span class="mock-brand"><i>N</i>NORTHWIND</span>
        <nav class="mock-nav"><span>首页</span><span>订单</span><span>帮助</span></nav>
        <span class="mock-user">LL</span>
      </header>
      <main class="mock-main" id="order-main">
        <div class="mock-crumb">我的账户 / 订单 / SO-20260801</div>
        <div class="mock-order-head" id="order-title">
          <h1>${after ? "订单详情" : "订单"} SO-20260801</h1>
          <p>下单时间 2026-08-01 09:18 · 共 2 件商品</p>
        </div>
        <div class="mock-grid">
          <div class="mock-stack">
            <section class="mock-card" id="summary-block">
              <div class="mock-card-title"><strong>订单摘要</strong><span>ORDER SUMMARY</span></div>
              <div class="mock-summary">
                <div class="${after ? "mock-status" : ""}" id="summary-status"><span>订单状态</span><b>${after ? "已完成" : "待收货"}</b></div>
                <div id="summary-total"><span>实付金额</span><b>¥1,298.00</b></div>
              </div>
            </section>
            <section class="mock-card" id="shipping-card">
              <div class="mock-card-title"><strong>收货信息</strong><span>SHIPPING</span></div>
              <div class="mock-address">
                <span class="mock-avatar">李</span>
                <div>
                  <div class="mock-address-name">李雷 · 138****0088</div>
                  <div class="mock-address-detail">北京市朝阳区望京街道 9 号院 2 单元 1101</div>
                </div>
              </div>
              <div class="mock-field">
                <label>收货人</label>
                <div class="mock-input ${after ? "invalid" : ""}" id="recipient-input">李雷${after ? " · 请输入有效手机号" : ""}</div>
              </div>
              <div class="mock-field">
                <label>手机号</label>
                <div class="mock-input" id="phone-input">138****0088</div>
              </div>
              ${after ? `<div class="mock-field"><label>详细地址</label><div class="mock-input" id="address-input">北京市朝阳区望京街道 9 号院</div></div>` : ""}
              <div class="mock-actions">
                <button class="mock-button secondary" id="edit-address" type="button">编辑收货地址</button>
              </div>
            </section>
            <section class="mock-card" id="items-card">
              <div class="mock-card-title"><strong>商品明细</strong><span>2 ITEMS</span></div>
              <table class="mock-products" id="products-table">
                <thead><tr><th>商品</th><th>数量</th><th>操作</th></tr></thead>
                <tbody>
                  <tr id="cart-item-1" class="${after ? "mock-option selected" : ""}">
                    <td><div class="mock-product"><span class="mock-thumb"></span><span>无线降噪耳机</span></div></td>
                    <td>1</td>
                    <td><button class="mock-row-button" id="remove-item-1" type="button">移除</button></td>
                  </tr>
                  <tr id="cart-item-2">
                    <td><div class="mock-product"><span class="mock-thumb orange"></span><span>USB-C 充电线</span></div></td>
                    <td>2</td>
                    <td><button class="mock-row-button" id="remove-item-2" type="button">移除</button></td>
                  </tr>
                </tbody>
              </table>
              <div class="mock-actions">
                <button class="mock-button secondary" id="track-order" type="button">查看物流</button>
                ${after ? `<button class="mock-button disabled" id="track-order-secondary" type="button" disabled>查看物流</button>` : ""}
                <span class="mock-link" id="delivery-status">预计 8 月 3 日送达</span>
              </div>
              <div class="mock-actions">
                <button class="mock-button ${after ? "disabled" : ""}" id="confirm-receipt" type="button" ${after ? "disabled" : ""}>确认收货</button>
                ${after ? `<span class="mock-link" id="contact-link">联系客服</span>` : ""}
              </div>
            </section>
          </div>
          <aside class="mock-stack">
            <section class="mock-card" id="help-panel">
              <div class="mock-card-title"><strong>帮助中心</strong><span>SUPPORT</span></div>
              <div class="mock-help">
                <a id="returns-link">退换货政策</a>
                ${after ? `<a id="invoice-link">开具发票</a>` : `<a id="contact-link">联系客服</a>`}
                ${after ? "" : `<a id="delivery-note">配送说明</a>`}
              </div>
            </section>
            <section class="mock-card">
              <div class="mock-card-title"><strong>价格明细</strong><span>DETAILS</span></div>
              <div class="mock-meta">
                <div class="mock-meta-row"><span>商品小计</span><b>¥1,298.00</b></div>
                <div class="mock-meta-row"><span>运费</span><b>¥0.00</b></div>
                <div class="mock-meta-row"><span>优惠</span><b>− ¥0.00</b></div>
              </div>
              <div class="mock-total"><span>实付</span><b>¥1,298.00</b></div>
            </section>
          </aside>
        </div>
      </main>
    </div>`;
}

function checkoutPageMarkup(after) {
  return `
    <div class="mock-page" id="checkout-page">
      <header class="mock-header">
        <span class="mock-brand"><i>N</i>NORTHWIND</span>
        <nav class="mock-nav"><span>购物袋</span><span>结算</span><span>安全支付</span></nav>
        <span class="mock-user">LL</span>
      </header>
      <main class="mock-main" id="checkout-main">
        <div class="mock-crumb">购物袋 / 结算 / 确认</div>
        <div class="mock-checkout-hero">
          <div class="mock-order-head" id="checkout-title">
            <h1>${after ? "确认订单信息" : "确认你的订单"}</h1>
            <p>订单 SO-20260803 · 2 件商品</p>
          </div>
          <div class="mock-step"><span></span><span></span><span></span></div>
        </div>
        <div class="mock-grid" style="margin-top:18px">
          <div class="mock-stack">
            <section class="mock-card" id="address-group">
              <div class="mock-card-title"><strong>收货地址</strong><span>ADDRESS</span></div>
              <div class="mock-option ${after ? "selected" : ""}" id="address-a">
                <span class="mock-radio"></span>
                <div><strong>李雷 · 望京</strong><small>北京市朝阳区望京街道 9 号院</small></div>
              </div>
              <div class="mock-option" id="address-b">
                <span class="mock-radio"></span>
                <div><strong>韩梅梅 · 国贸</strong><small>北京市朝阳区建国路 88 号</small></div>
              </div>
              <div class="mock-actions"><button class="mock-button secondary" id="new-address" type="button">新增地址</button></div>
            </section>
            <section class="mock-card" id="payment-group">
              <div class="mock-card-title"><strong>优惠与支付</strong><span>PAYMENT</span></div>
              <div class="mock-field">
                <label>优惠码</label>
                <div class="mock-coupon-row">
                  <div class="mock-input ${after ? "invalid" : ""}" id="coupon-input">${after ? "优惠码（选填） · 格式不正确" : "请输入优惠码"}</div>
                </div>
              </div>
              <div class="mock-actions">
                <button class="mock-button secondary" id="coupon-a" type="button">使用优惠券</button>
                <button class="mock-button ${after ? "disabled" : ""}" id="coupon-b" type="button" ${after ? "disabled" : ""}>使用优惠券</button>
                ${after ? `<button class="mock-button secondary" id="coupon-help" type="button">查看可用优惠</button>` : `<span class="mock-link" id="coupon-help">查看可用优惠</span>`}
              </div>
              <div class="mock-actions">
                <button class="mock-button ${after ? "" : "disabled"}" id="pay-button" type="button" ${after ? "" : "disabled"}>立即支付</button>
                <span class="mock-link" id="back-to-cart">返回购物车</span>
              </div>
            </section>
          </div>
          <aside class="mock-stack">
            <section class="mock-card" id="checkout-summary">
              <div class="mock-card-title"><strong>订单摘要</strong><span>SUMMARY</span></div>
              <div class="mock-meta">
                <div class="mock-meta-row"><span>商品小计</span><b>¥3,482.00</b></div>
                <div class="mock-meta-row"><span>配送</span><b>标准配送</b></div>
                <div class="mock-meta-row" id="shipping-cost"><span>运费</span><b>含运费 ¥0.00</b></div>
              </div>
              <div class="mock-total" id="order-total"><span>应付</span><b>${after ? "¥3,282.00" : "¥3,482.00"}</b></div>
            </section>
            <section class="mock-card">
              <div class="mock-help">
                <a>安全支付说明</a>
                <a>退货政策</a>
                <a>需要帮助？</a>
              </div>
            </section>
          </aside>
        </div>
      </main>
    </div>`;
}

function accountPageMarkup() {
  return `
    <div class="mock-page" id="account-page">
      <header class="mock-header">
        <span class="mock-brand"><i>N</i>NORTHWIND</span>
        <nav class="mock-nav"><span>账户</span><span>安全</span><span>通知</span></nav>
        <span class="mock-user">LL</span>
      </header>
      <main class="mock-main" id="account-main">
        <div class="mock-crumb">账户 / 个人资料</div>
        <div class="mock-account-head" id="account-title">
          <span class="mock-account-avatar">李</span>
          <div><h1>个人资料</h1><p>管理公开信息与账户安全</p></div>
        </div>
        <div class="mock-grid">
          <section class="mock-card" id="profile-group">
            <div class="mock-card-title"><strong>基本资料</strong><span>PROFILE</span></div>
            <div class="mock-field"><label>昵称</label><div class="mock-input" id="nickname-input">李雷</div></div>
            <div class="mock-field"><label>邮箱</label><div class="mock-input" id="email-input">lilei@example.com</div></div>
            <div class="mock-actions"><button class="mock-button" id="save-profile" type="button">保存更改</button></div>
          </section>
          <aside class="mock-card" id="security-group">
            <div class="mock-card-title"><strong>安全设置</strong><span>SECURITY</span></div>
            <div class="mock-help">
              <a id="change-password">修改密码</a>
              <a id="login-sessions">登录设备</a>
              <a>双重验证</a>
            </div>
          </aside>
        </div>
      </main>
    </div>`;
}
