import { api, ApiError, newRequestId } from "./api.js";
import {
  ALL_SIDES,
  STATUS_LABELS,
  STATUS_ORDER,
  buildNoteTargets,
  cellKey,
  deepClone,
  defaultFilters,
  defaultLayout,
  diffTargets,
  emptySelection,
  filterRows,
  indexNotes,
  normalizeLayout,
  normalizeSelection,
  pairKey,
  parseCellKey,
  rememberLabels,
  rowSide,
  selectionStatus,
  sortRows,
  statusCounts,
  valueText,
  visibleColumns,
} from "./model.js";
import { renderMatrix } from "./matrix.js";

const $ = (id) => document.getElementById(id);
const LAYOUT_PREFIX = "diffmatrix:layout:";
const SELECTION_KEY = "diffmatrix:selection";

const state = {
  versions: [],
  comparison: null,
  left: "",
  right: "",
  layout: null,
  selection: emptySelection(),
  notes: [],
  otherScopes: [],
  noteIndex: new Map(),
  visibleRows: [],
  selectionState: { activeEntities: [], pendingEntities: [], activeCells: [], pendingCells: [] },
  history: [],
  historySeq: 0,
  openHistoryId: null,
  simCalls: [],
  savedViews: [],
  pendingRequestId: "",
  latestSim: null,
  noteFocus: null,
  filterRenderKey: "",
  filterHistoryTimer: null,
  layoutSaveTimer: null,
  searchTimer: null,
  activeTab: "simulator",
  noteIdempotencyKey: "",
  applyingLayout: false,
};

const handlers = {
  toggleEntity,
  toggleCell,
  togglePinRow,
  togglePinColumn,
  showNotes,
  selectVisible,
  commitLayout,
};

async function init() {
  bindControls();
  try {
    const stored = localStorage.getItem(SELECTION_KEY);
    if (stored) state.selection = normalizeSelection(JSON.parse(stored));
  } catch {
    state.selection = emptySelection();
  }
  try {
    await Promise.all([loadHealth(), loadVersions()]);
    await loadSavedViews();
    await loadComparison({ reason: "initial" });
  } catch (error) {
    toast(`初始化失败：${error.message}`, "error", 6000);
    setConnection(false);
  }
  setInterval(loadHealth, 20000);
}

async function loadHealth() {
  try {
    const payload = await api.health();
    $("health-text").textContent = `模拟器 ${payload.latencyMs}ms · ${payload.simulation}`;
    setConnection(true);
  } catch {
    $("health-text").textContent = "模拟器离线";
    setConnection(false);
  }
}

function setConnection(ok) {
  const dot = $("health-dot");
  dot.classList.toggle("ok", ok);
  dot.classList.toggle("error", !ok);
}

async function loadVersions() {
  const payload = await api.versions();
  state.versions = payload.versions || [];
  if (state.versions.length < 2) throw new Error("至少需要两个版本");
  const leftSelect = $("left-version");
  const rightSelect = $("right-version");
  for (const select of [leftSelect, rightSelect]) {
    select.replaceChildren();
    for (const version of state.versions) {
      const option = document.createElement("option");
      option.value = version.id;
      option.textContent = `${version.id} · ${version.label}`;
      select.append(option);
    }
  }
  leftSelect.value = state.versions[0].id;
  rightSelect.value = state.versions[1].id;
  updateVersionMeta();
}

function updateVersionMeta() {
  const left = state.versions.find((version) => version.id === $("left-version").value);
  const right = state.versions.find((version) => version.id === $("right-version").value);
  $("left-meta").textContent = left ? `${left.releasedAt} · ${left.rowCount} 实体` : "";
  $("right-meta").textContent = right ? `${right.releasedAt} · ${right.rowCount} 实体` : "";
}

async function loadComparison({ reason = "switch", layoutOverride = null, viewName = "" } = {}) {
  const left = $("left-version").value;
  const right = $("right-version").value;
  if (!left || !right) return;
  if (left === right) {
    toast("基准与比较版本不能相同", "warn");
    syncVersionSelects();
    return;
  }
  if (state.comparison) saveLayoutLocal(pairKey(state.left, state.right));
  const requestId = newRequestId("compare");
  state.pendingRequestId = requestId;
  setLoading(true);
  try {
    const payload = await api.compare({
      left,
      right,
      clientRequestId: requestId,
      reason,
    });
    refreshSimLog().catch(() => {});
    if (state.pendingRequestId !== requestId) return;
    const previousPending = pendingCount();
    state.comparison = payload.comparison;
    state.left = payload.comparison.left.id;
    state.right = payload.comparison.right.id;
    state.latestSim = payload.sim;
    const pair = pairKey(state.left, state.right);
    const resolved = await resolveLayout(pair, payload.comparison, layoutOverride, viewName);
    state.layout = resolved.layout;
    state.selection = normalizeSelection(state.selection);
    rememberLabels(state.selection, state.comparison.rows, state.comparison.columns);
    await loadNotesForScope();
    computeDerived();
    persistSelection();
    updateVersionMeta();
    renderAll();
    if (resolved.restored) {
      showRestoreBanner(
        viewName
          ? `已恢复视图「${viewName}」：固定行/列、尺寸与筛选组合`
          : `已恢复 ${state.left} → ${state.right} 的固定行/列、尺寸与筛选组合`,
      );
    } else {
      hideRestoreBanner();
    }
    const afterPending = pendingCount();
    if (previousPending > afterPending) {
      toast(`版本切换后 ${previousPending - afterPending} 个选择已恢复为有效实体`, "ok");
    }
    pushHistory("切换比较版本", "compare", `${state.left} → ${state.right} · ${reason}`, {
      sim: payload.sim,
    });
    state.pendingRequestId = "";
  } catch (error) {
    if (state.pendingRequestId !== requestId) return;
    toast(error.message, "error", 6000);
    state.pendingRequestId = "";
  } finally {
    if (state.pendingRequestId === "" || state.pendingRequestId === requestId) setLoading(false);
  }
}

async function resolveLayout(pair, comparison, override, viewName) {
  let raw = override;
  if (!raw) {
    try {
      raw = JSON.parse(localStorage.getItem(LAYOUT_PREFIX + encodeURIComponent(pair)) || "null");
    } catch {
      raw = null;
    }
  }
  if (!raw) {
    try {
      const payload = await api.layout(comparison.left.id, comparison.right.id);
      if (payload.found && payload.layout && payload.layout.state) raw = payload.layout.state;
    } catch {
      raw = null;
    }
  }
  return {
    layout: normalizeLayout(raw, comparison),
    restored: Boolean(raw),
  };
}

async function loadNotesForScope() {
  if (!state.comparison) return;
  const payload = await api.notes(state.left, state.right);
  state.notes = payload.notes || [];
  state.otherScopes = payload.otherScopes || [];
}

function computeDerived() {
  if (!state.comparison) return;
  const status = selectionStatus(state.selection, state.comparison.rows, state.comparison.columns);
  rememberLabels(state.selection, state.comparison.rows, state.comparison.columns);
  state.selectionState = status;
  state.noteIndex = indexNotes(state.notes);
  state.visibleRows = sortRows(
    filterRows(
      state.comparison.rows,
      state.comparison.columns,
      state.layout,
      state.selection,
      state.noteIndex,
    ),
    state.layout.pinnedRows,
  );
}

function renderAll() {
  if (!state.comparison || !state.layout) return;
  computeDerived();
  renderMatrix($("matrix-root"), {
    comparison: state.comparison,
    layout: state.layout,
    selection: state.selection,
    selectionStatus: state.selectionState,
    noteIndex: state.noteIndex,
    visibleRows: state.visibleRows,
    handlers,
  });
  const empty = state.visibleRows.length === 0;
  $("empty-state").hidden = !empty;
  renderFilterControls();
  renderSelectionBar();
  renderStats();
  renderPending();
  renderNotes();
  renderSavedViews();
  renderHistoryList();
  $("matrix-scope").textContent = `${state.left} → ${state.right}`;
}

function setLoading(loading) {
  $("loading-overlay").hidden = !loading;
  $("reload-button").disabled = loading;
}

function showRestoreBanner(message) {
  const banner = $("restore-banner");
  banner.replaceChildren();
  banner.append(document.createTextNode(message));
  const close = document.createElement("button");
  close.type = "button";
  close.textContent = "关闭";
  close.addEventListener("click", hideRestoreBanner);
  banner.append(close);
  banner.hidden = false;
}

function hideRestoreBanner() {
  $("restore-banner").hidden = true;
}

function persistSelection() {
  try {
    localStorage.setItem(SELECTION_KEY, JSON.stringify(state.selection));
  } catch {
    // Selection persistence is a convenience; in-memory state still works.
  }
}

function saveLayoutLocal(pair) {
  if (!state.layout) return;
  try {
    localStorage.setItem(LAYOUT_PREFIX + encodeURIComponent(pair), JSON.stringify(state.layout));
  } catch {
    // Ignore quota/private-mode failures.
  }
}

function scheduleLayoutSave() {
  if (!state.comparison || !state.layout) return;
  saveLayoutLocal(pairKey(state.left, state.right));
  clearTimeout(state.layoutSaveTimer);
  state.layoutSaveTimer = setTimeout(async () => {
    try {
      await api.putLayout({ left: state.left, right: state.right, state: state.layout });
    } catch {
      // Local storage remains authoritative for the current session.
    }
  }, 300);
}

function renderFilterControls() {
  if (!state.comparison) return;
  const columns = state.comparison.columns;
  const renderKey = `${state.left}>${state.right}|${columns.map((column) => column.key).join(",")}`;
  if (state.filterRenderKey !== renderKey) {
    state.filterRenderKey = renderKey;
    buildStatusFilters();
    buildSideFilters();
    buildColumnFilters();
  }
  const layout = state.layout;
  const shownColumns = visibleColumns(columns, layout.filters, layout.pinnedColumns);
  const counts = statusCounts(state.comparison.rows, shownColumns);
  for (const input of document.querySelectorAll("[data-status]")) {
    input.checked = layout.filters.statuses.includes(input.dataset.status);
    const count = input.closest(".status-filter")?.querySelector(".count");
    if (count) count.textContent = counts[input.dataset.status] ?? 0;
  }
  for (const input of document.querySelectorAll("[data-side]")) {
    input.checked = layout.filters.sides.includes(input.dataset.side);
  }
  for (const input of document.querySelectorAll("[data-column]")) {
    input.checked = layout.filters.columns.includes(input.dataset.column);
    const mark = input.closest(".column-toggle")?.querySelector(".pin-mark");
    if (mark) mark.hidden = !layout.pinnedColumns.includes(input.dataset.column);
  }
  $("notes-only").checked = layout.filters.notesOnly;
  $("selected-only").checked = layout.filters.onlySelected;
  if (document.activeElement !== $("filter-search")) {
    $("filter-search").value = layout.filters.search;
  }
  $("restore-hint").textContent =
    `当前版本对保存于 ${new Date().toLocaleDateString("zh-CN")}；切换版本对会自动恢复固定/筛选组合。`;
}

function buildStatusFilters() {
  const container = $("status-filters");
  container.replaceChildren();
  for (const status of STATUS_ORDER) {
    const label = document.createElement("label");
    label.className = `status-filter ${status}`;
    const input = document.createElement("input");
    input.type = "checkbox";
    input.dataset.status = status;
    input.addEventListener("change", handleFilterChange);
    const swatch = document.createElement("span");
    swatch.className = "swatch";
    const text = document.createElement("span");
    text.textContent = STATUS_LABELS[status];
    const count = document.createElement("span");
    count.className = "count";
    count.textContent = "0";
    label.append(input, swatch, text, count);
    container.append(label);
  }
}

function buildSideFilters() {
  const container = $("side-filters");
  container.replaceChildren();
  const labels = { both: "双方存在", "only-left": "仅 A 存在", "only-right": "仅 B 存在" };
  for (const side of ALL_SIDES) {
    const label = document.createElement("label");
    label.className = "toggle";
    const input = document.createElement("input");
    input.type = "checkbox";
    input.dataset.side = side;
    input.addEventListener("change", handleFilterChange);
    label.append(input, document.createTextNode(labels[side]));
    container.append(label);
  }
}

function buildColumnFilters() {
  const container = $("column-filters");
  container.replaceChildren();
  for (const column of state.comparison.columns) {
    const label = document.createElement("label");
    label.className = "column-toggle";
    const input = document.createElement("input");
    input.type = "checkbox";
    input.dataset.column = column.key;
    input.addEventListener("change", handleFilterChange);
    const text = document.createElement("span");
    text.textContent = column.label;
    const mark = document.createElement("span");
    mark.className = "pin-mark";
    mark.textContent = "📌";
    mark.hidden = true;
    label.append(input, text, mark);
    container.append(label);
  }
}

function handleFilterChange() {
  if (!state.layout) return;
  const statuses = [...document.querySelectorAll("[data-status]:checked")].map((input) => input.dataset.status);
  const sides = [...document.querySelectorAll("[data-side]:checked")].map((input) => input.dataset.side);
  const columns = [...document.querySelectorAll("[data-column]:checked")].map((input) => input.dataset.column);
  state.layout.filters.statuses = statuses;
  state.layout.filters.sides = sides;
  state.layout.filters.columns = columns;
  state.layout.filters.notesOnly = $("notes-only").checked;
  state.layout.filters.onlySelected = $("selected-only").checked;
  state.layout.filters.search = $("filter-search").value;
  scheduleLayoutSave();
  computeDerived();
  renderMatrix($("matrix-root"), {
    comparison: state.comparison,
    layout: state.layout,
    selection: state.selection,
    selectionStatus: state.selectionState,
    noteIndex: state.noteIndex,
    visibleRows: state.visibleRows,
    handlers,
  });
  $("empty-state").hidden = state.visibleRows.length !== 0;
  renderStats();
  renderSelectionBar();
  scheduleFilterHistory();
}

function handleSearchInput() {
  clearTimeout(state.searchTimer);
  state.searchTimer = setTimeout(() => {
    if (!state.layout) return;
    state.layout.filters.search = $("filter-search").value;
    scheduleLayoutSave();
    computeDerived();
    renderMatrix($("matrix-root"), {
      comparison: state.comparison,
      layout: state.layout,
      selection: state.selection,
      selectionStatus: state.selectionState,
      noteIndex: state.noteIndex,
      visibleRows: state.visibleRows,
      handlers,
    });
    $("empty-state").hidden = state.visibleRows.length !== 0;
    renderStats();
    renderSelectionBar();
    scheduleFilterHistory();
  }, 180);
}

function scheduleFilterHistory() {
  clearTimeout(state.filterHistoryTimer);
  state.filterHistoryTimer = setTimeout(() => {
    pushHistory("应用筛选", "layout", filterDescription());
  }, 500);
}

function filterDescription() {
  const filters = state.layout.filters;
  const parts = [
    `状态 ${filters.statuses.map((status) => STATUS_LABELS[status]).join("/") || "无"}`,
    `存在 ${filters.sides.length === ALL_SIDES.length ? "全部" : filters.sides.join("/")}`,
    `字段 ${filters.columns.length}/${state.comparison.columns.length}`,
  ];
  if (filters.search) parts.push(`搜索「${filters.search}」`);
  if (filters.onlySelected) parts.push("仅已选");
  if (filters.notesOnly) parts.push("仅有备注");
  return parts.join(" · ");
}

function renderSelectionBar() {
  const status = state.selectionState;
  const pending = status.pendingEntities.length + status.pendingCells.length;
  $("selected-entity-chip").textContent =
    `已选实体 ${status.activeEntities.length}` + (status.pendingEntities.length ? `（${status.pendingEntities.length} 待处理）` : "");
  $("selected-cell-chip").textContent =
    `已选单元格 ${status.activeCells.length}` + (status.pendingCells.length ? `（${status.pendingCells.length} 待处理）` : "");
  $("pending-count").textContent = pending;
  $("rail-pending-count").textContent = pending;
  $("pending-button").classList.toggle("active", pending > 0);
  $("mapping-hint").textContent = pending
    ? `按实体 ID 映射 · ${pending} 个选择已进入待处理`
    : "选择按实体 ID 映射，不按行号";
  $("batch-note-button").disabled = status.activeEntities.length + status.activeCells.length === 0;
}

function renderStats() {
  if (!state.comparison) return;
  const stats = state.comparison.stats;
  const noteCount = state.notes.length;
  const pills = [
    ["行", stats.rows],
    ["可见", state.visibleRows.length],
    ["变更", stats.changedCells, "changed"],
    ["仅 A", stats.onlyLeftCells, "only-left"],
    ["仅 B", stats.onlyRightCells, "only-right"],
    ["双方", stats.commonRows],
    ["备注", noteCount],
  ];
  const container = $("matrix-stats");
  container.replaceChildren();
  for (const [label, value, kind] of pills) {
    const pill = document.createElement("span");
    pill.className = `stat-pill${kind ? ` ${kind}` : ""}`;
    pill.append(document.createTextNode(`${label} `));
    const strong = document.createElement("b");
    strong.textContent = value;
    pill.append(strong);
    container.append(pill);
  }
}

function pendingCount() {
  return state.selectionState.pendingEntities.length + state.selectionState.pendingCells.length;
}

function renderPending() {
  const container = $("pending-list");
  container.replaceChildren();
  const items = [...state.selectionState.pendingEntities, ...state.selectionState.pendingCells];
  if (items.length === 0) {
    const empty = document.createElement("div");
    empty.className = "pending-empty";
    empty.textContent = "暂无失效选择。";
    container.append(empty);
    return;
  }
  for (const item of items) {
    const row = document.createElement("div");
    row.className = "pending-item";
    const main = document.createElement("div");
    main.className = "pending-main";
    const title = document.createElement("strong");
    title.textContent = item.label || item.id;
    const reason = document.createElement("span");
    reason.textContent = `${item.kind === "cell" ? "单元格" : "实体"} · ${item.reason}`;
    main.append(title, reason);
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "pending-remove";
    remove.textContent = "移除";
    remove.addEventListener("click", () => removePending(item));
    row.append(main, remove);
    container.append(row);
  }
}

function renderNotes() {
  if (!state.comparison) return;
  const feed = $("notes-feed");
  feed.replaceChildren();
  const sorted = [...state.notes].sort((a, b) => String(b.createdAt).localeCompare(String(a.createdAt)));
  if (sorted.length === 0) {
    const empty = document.createElement("div");
    empty.className = "notes-empty";
    empty.textContent = "当前版本对还没有备注。选择实体或差异单元格后使用“批量备注”。";
    feed.append(empty);
  } else {
    for (const note of sorted) {
      feed.append(buildNoteItem(note));
    }
  }
  $("rail-note-count").textContent = state.notes.length;

  const preview = $("current-note-preview");
  preview.replaceChildren();
  if (sorted.length === 0) {
    const empty = document.createElement("div");
    empty.className = "preview-empty";
    empty.textContent = "当前版本对暂无备注。";
    preview.append(empty);
  } else {
    for (const note of sorted.slice(0, 3)) {
      const item = document.createElement("div");
      item.className = "preview-note";
      const target = document.createElement("strong");
      target.textContent = noteTargetLabel(note);
      item.append(target, document.createTextNode(note.text));
      preview.append(item);
    }
  }
  renderNoteScopes();
}

function buildNoteItem(note) {
  const item = document.createElement("div");
  item.className = "note-item";
  if (state.noteFocus && state.noteFocus.entityId === note.entityId && state.noteFocus.columnKey === note.columnKey) {
    item.classList.add("focused");
    item.style.outline = "2px solid rgba(47, 99, 233, 0.35)";
  }
  const head = document.createElement("div");
  head.className = "note-item-head";
  const kind = document.createElement("span");
  kind.className = "note-kind";
  kind.textContent = note.kind || "note";
  const target = document.createElement("span");
  target.className = "note-target";
  target.textContent = noteTargetLabel(note);
  const author = document.createElement("span");
  author.className = "note-author";
  author.textContent = note.author || "";
  head.append(kind, target, author);
  const body = document.createElement("p");
  body.className = "note-body";
  body.textContent = note.text;
  const footer = document.createElement("div");
  footer.className = "note-time";
  footer.textContent = formatTime(note.createdAt);
  const remove = document.createElement("button");
  remove.type = "button";
  remove.className = "note-delete";
  remove.textContent = "删除";
  remove.addEventListener("click", () => deleteNote(note));
  footer.append(remove);
  item.append(head, body, footer);
  return item;
}

function noteTargetLabel(note) {
  const row = state.comparison.rows.find((item) => item.entityId === note.entityId);
  if (note.columnKey === "__row") return `${(row && row.label) || note.entityId} · 整行`;
  const column = state.comparison.columns.find((item) => item.key === note.columnKey);
  return `${(row && row.label) || note.entityId} · ${column ? column.label : note.columnKey}`;
}

function renderNoteScopes() {
  const container = $("note-scopes");
  container.replaceChildren();
  const title = document.createElement("h3");
  title.textContent = "所有版本对（备注隔离）";
  container.append(title);
  const scopes = new Map();
  for (const scope of state.otherScopes) {
    scopes.set(pairKey(scope.left, scope.right), scope);
  }
  const current = pairKey(state.left, state.right);
  scopes.set(current, { left: state.left, right: state.right, count: state.notes.length });
  const rows = [...scopes.values()].sort((a, b) => pairKey(a.left, a.right).localeCompare(pairKey(b.left, b.right)));
  for (const scope of rows) {
    const row = document.createElement("div");
    row.className = `scope-row${pairKey(scope.left, scope.right) === current ? " current" : ""}`;
    const name = document.createElement("span");
    name.className = "scope";
    name.textContent = `${scope.left} → ${scope.right}`;
    const count = document.createElement("span");
    count.className = "count";
    count.textContent = `${scope.count} 条`;
    row.append(name, count);
    container.append(row);
  }
}

function renderSavedViews() {
  const container = $("saved-views");
  container.replaceChildren();
  if (state.savedViews.length === 0) {
    const empty = document.createElement("div");
    empty.className = "saved-empty";
    empty.textContent = "尚无保存视图。使用“保存视图”固化固定/筛选组合。";
    container.append(empty);
    return;
  }
  for (const view of state.savedViews) {
    const row = document.createElement("div");
    row.className = "saved-view";
    const name = document.createElement("span");
    name.className = "name";
    name.textContent = view.name;
    name.title = `${view.name} · ${view.left} → ${view.right}`;
    const apply = document.createElement("button");
    apply.type = "button";
    apply.textContent = "恢复";
    apply.addEventListener("click", () => applySavedView(view));
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "remove";
    remove.textContent = "删除";
    remove.addEventListener("click", () => deleteSavedView(view));
    row.append(name, apply, remove);
    container.append(row);
  }
}

function renderHistoryList() {
  const container = $("history-list");
  container.replaceChildren();
  if (state.history.length === 0) {
    const empty = document.createElement("div");
    empty.className = "saved-empty";
    empty.textContent = "操作后生成只读快照。";
    container.append(empty);
    return;
  }
  for (const entry of state.history) {
    const button = document.createElement("button");
    button.type = "button";
    button.className = `history-item${entry.id === state.openHistoryId ? " active" : ""}`;
    const title = document.createElement("div");
    title.className = "history-title";
    const tag = document.createElement("span");
    tag.className = `history-action-tag ${entry.category}`;
    tag.textContent = historyCategoryLabel(entry.category);
    title.append(tag, document.createTextNode(entry.action));
    const meta = document.createElement("div");
    meta.className = "history-meta";
    meta.textContent = `#${entry.seq} · ${formatClock(entry.at)} · ${entry.left} → ${entry.right}`;
    button.append(title, meta);
    button.addEventListener("click", () => openHistory(entry.id));
    container.append(button);
  }
}

function renderHistoryDetail() {
  const container = $("history-detail");
  container.replaceChildren();
  const entry = state.history.find((item) => item.id === state.openHistoryId);
  if (!entry) {
    const placeholder = document.createElement("div");
    placeholder.className = "placeholder";
    placeholder.textContent = "选择左侧历史条目查看只读快照。快照不会锁住当前矩阵。";
    container.append(placeholder);
    return;
  }
  const head = document.createElement("div");
  head.className = "snapshot-head";
  const titleWrap = document.createElement("div");
  titleWrap.className = "snapshot-title";
  const title = document.createElement("h3");
  title.textContent = entry.action;
  const meta = document.createElement("span");
  meta.className = "snapshot-meta";
  meta.textContent = `#${entry.seq} · ${formatTime(entry.at)} · ${entry.left} → ${entry.right}`;
  titleWrap.append(title, meta);
  const badge = document.createElement("span");
  badge.className = "readonly-badge";
  badge.textContent = "只读快照";
  head.append(titleWrap, badge);
  container.append(head);

  const summary = document.createElement("div");
  summary.className = "snapshot-summary";
  const stats = entry.stats || {};
  const values = [
    ["可见行", entry.visibleRows.length],
    ["变更", stats.changedCells || 0],
    ["仅 A", stats.onlyLeftCells || 0],
    ["仅 B", stats.onlyRightCells || 0],
    ["已选实体", entry.selectionState.activeEntities.length],
    ["待处理", entry.selectionState.pendingEntities.length + entry.selectionState.pendingCells.length],
    ["备注", entry.notes.length],
    ["固定行", entry.layout.pinnedRows.length],
    ["固定列", entry.layout.pinnedColumns.length],
  ];
  for (const [label, value] of values) {
    const pill = document.createElement("span");
    pill.className = "mini-badge";
    pill.textContent = `${label} ${value}`;
    summary.append(pill);
  }
  container.append(summary);
  const detail = document.createElement("p");
  detail.className = "snapshot-note";
  detail.textContent = `${entry.detail || "—"} · 此快照冻结于记录时刻，不随实时矩阵变化。`;
  container.append(detail);

  const tableWrap = document.createElement("div");
  tableWrap.className = "snapshot-table-wrap";
  tableWrap.append(buildSnapshotTable(entry));
  container.append(tableWrap);

  const actions = document.createElement("div");
  actions.className = "snapshot-actions";
  const apply = document.createElement("button");
  apply.type = "button";
  apply.className = "ghost-button";
  apply.textContent = "应用快照组合到实时视图";
  apply.disabled = entry.left !== state.left || entry.right !== state.right;
  if (apply.disabled) apply.title = "该快照属于其他版本对，请先切换版本";
  apply.addEventListener("click", () => applyHistoryLayout(entry));
  const close = document.createElement("button");
  close.type = "button";
  close.className = "ghost-button";
  close.textContent = "关闭快照";
  close.addEventListener("click", () => {
    state.openHistoryId = null;
    renderHistoryList();
    renderHistoryDetail();
  });
  actions.append(apply, close);
  container.append(actions);
}

function buildSnapshotTable(entry) {
  const table = document.createElement("table");
  table.className = "snapshot-table";
  const columns = visibleColumns(entry.columns, entry.layout.filters, entry.layout.pinnedColumns);
  const head = document.createElement("tr");
  const entityHead = document.createElement("th");
  entityHead.textContent = "实体";
  head.append(entityHead);
  for (const column of columns) {
    const th = document.createElement("th");
    th.textContent = column.label;
    head.append(th);
  }
  table.append(head);
  for (const row of entry.visibleRows.slice(0, 24)) {
    const tr = document.createElement("tr");
    const cell = document.createElement("td");
    cell.textContent = `${row.entityId} · ${row.label}`;
    tr.append(cell);
    for (const column of columns) {
      const diff = row.cells.find((item) => item.columnKey === column.key);
      const td = document.createElement("td");
      if (!diff) {
        td.textContent = "—";
      } else if (diff.status === "changed") {
        td.className = "changed";
        td.textContent = `${valueText(diff.left, column)} → ${valueText(diff.right, column)}`;
      } else if (diff.status === "only-left") {
        td.className = "only-left";
        td.textContent = valueText(diff.left, column);
      } else if (diff.status === "only-right") {
        td.className = "only-right";
        td.textContent = valueText(diff.right, column);
      } else {
        td.textContent = valueText(diff.right, column);
      }
      tr.append(td);
    }
    table.append(tr);
  }
  return table;
}

function pushHistory(action, category = "layout", detail = "", extra = {}) {
  if (!state.comparison || !state.layout) return;
  state.historySeq += 1;
  const entry = {
    id: `history-${state.historySeq}`,
    seq: state.historySeq,
    at: Date.now(),
    action,
    category,
    detail,
    left: state.left,
    right: state.right,
    layout: deepClone(state.layout),
    selection: deepClone(state.selection),
    selectionState: deepClone(state.selectionState),
    visibleRows: deepClone(state.visibleRows),
    rows: deepClone(state.comparison.rows),
    columns: deepClone(state.comparison.columns),
    stats: deepClone(state.comparison.stats),
    notes: deepClone(state.notes),
    noteScopes: deepClone(state.otherScopes),
    sim: extra.sim ? deepClone(extra.sim) : null,
    readOnly: true,
  };
  state.history.unshift(entry);
  if (state.history.length > 40) state.history.length = 40;
  renderHistoryList();
  if (state.openHistoryId) renderHistoryDetail();
}

function openHistory(id) {
  state.openHistoryId = id;
  renderHistoryList();
  renderHistoryDetail();
  showTab("history", false);
}

function applyHistoryLayout(entry) {
  if (entry.left !== state.left || entry.right !== state.right) return;
  const restored = normalizeLayout(entry.layout, state.comparison);
  state.layout = restored;
  state.selection = normalizeSelection(entry.selection);
  persistSelection();
  scheduleLayoutSave();
  renderAll();
  showRestoreBanner(`已应用历史快照 #${entry.seq} 的固定行/列与筛选组合`);
  toast(`已应用历史快照 #${entry.seq}`, "ok");
  pushHistory("应用历史快照", "layout", `来源快照 #${entry.seq}`);
}

function renderHistoryDetailIfOpen() {
  if (state.openHistoryId) renderHistoryDetail();
}

function historyCategoryLabel(category) {
  return { compare: "版本", note: "备注", export: "导出", layout: "视图" }[category] || "操作";
}

function formatTime(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleString("zh-CN", { hour12: false });
}

function formatClock(value) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return String(value);
  return date.toLocaleTimeString("zh-CN", { hour12: false });
}

function bindControls() {
  $("left-version").addEventListener("change", () => {
    syncVersionSelects();
    updateVersionMeta();
    loadComparison({ reason: "切换基准版本" });
  });
  $("right-version").addEventListener("change", () => {
    syncVersionSelects();
    updateVersionMeta();
    loadComparison({ reason: "切换比较版本" });
  });
  $("swap-versions").addEventListener("click", () => {
    const left = $("left-version").value;
    $("left-version").value = $("right-version").value;
    $("right-version").value = left;
    updateVersionMeta();
    loadComparison({ reason: "交换比较方向" });
  });
  $("reload-button").addEventListener("click", () => loadComparison({ reason: "手动刷新" }));
  $("pending-button").addEventListener("click", () => {
    const rail = document.querySelector(".right-rail");
    if (rail) {
      rail.scrollIntoView({ behavior: "smooth", block: "nearest" });
    }
    if (pendingCount() === 0) toast("当前没有待处理选择", "info");
  });
  $("select-diff-button").addEventListener("click", selectVisible);
  $("clear-selection-button").addEventListener("click", clearSelection);
  $("batch-note-button").addEventListener("click", openNoteComposer);
  $("export-button").addEventListener("click", toggleExportMenu);
  $("save-view-button").addEventListener("click", openViewComposer);
  $("reset-filters").addEventListener("click", resetFilters);
  $("restore-layout-button").addEventListener("click", restoreAutoLayout);
  $("notes-only").addEventListener("change", handleFilterChange);
  $("selected-only").addEventListener("change", handleFilterChange);
  $("filter-search").addEventListener("input", handleSearchInput);

  for (const button of document.querySelectorAll(".tab-button")) {
    button.addEventListener("click", () => showTab(button.dataset.tab));
  }
  $("repeat-compare").addEventListener("click", repeatCompare);
  $("reset-sim-log").addEventListener("click", resetSimLog);
  $("close-composer").addEventListener("click", closeNoteComposer);
  $("note-text").addEventListener("input", updateNoteSubmit);
  $("submit-note").addEventListener("click", submitNote);
  $("close-view-composer").addEventListener("click", closeViewComposer);
  $("view-name").addEventListener("input", updateViewSubmit);
  $("submit-view").addEventListener("click", submitView);
  for (const button of document.querySelectorAll("#export-menu [data-format]")) {
    button.addEventListener("click", () => runExport(button.dataset.format));
  }
  $("export-selected-only").addEventListener("change", updateExportSelectionState);
  document.addEventListener("click", (event) => {
    if (!$("export-menu").hidden && !event.target.closest("#export-menu, #export-button")) {
      $("export-menu").hidden = true;
    }
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    $("export-menu").hidden = true;
    closeNoteComposer();
    closeViewComposer();
  });
  renderSimLog();
}

function syncVersionSelects() {
  if ($("left-version").value === $("right-version").value) {
    const fallback = state.versions.find((version) => version.id !== $("left-version").value);
    if (fallback) $("right-version").value = fallback.id;
  }
}

function toggleEntity(entityId, label, checked) {
  if (checked) {
    if (!state.selection.entities.includes(entityId)) state.selection.entities.push(entityId);
    state.selection.entityLabels[entityId] = label;
  } else {
    state.selection.entities = state.selection.entities.filter((id) => id !== entityId);
  }
  persistSelection();
  computeDerived();
  renderAll();
  scheduleSelectionHistory();
}

function toggleCell(entityId, columnKey, label, checked) {
  const key = cellKey(entityId, columnKey);
  if (checked) {
    if (!state.selection.cells.includes(key)) state.selection.cells.push(key);
    state.selection.cellLabels[key] = label;
  } else {
    state.selection.cells = state.selection.cells.filter((item) => item !== key);
  }
  persistSelection();
  computeDerived();
  renderAll();
  scheduleSelectionHistory();
}

function scheduleSelectionHistory() {
  clearTimeout(state.selectionHistoryTimer);
  state.selectionHistoryTimer = setTimeout(() => {
    const status = state.selectionState;
    pushHistory(
      "更新选择",
      "layout",
      `实体 ${status.activeEntities.length} · 单元格 ${status.activeCells.length} · 待处理 ${status.pendingEntities.length + status.pendingCells.length}`,
    );
  }, 700);
}

function clearSelection() {
  state.selection = emptySelection();
  persistSelection();
  computeDerived();
  renderAll();
  toast("已清除选择", "info");
  pushHistory("清除选择", "layout", "实体与单元格选择已清空");
}

function selectVisible() {
  if (!state.comparison) return;
  const targets = diffTargets(state.visibleRows, state.comparison.columns, state.layout);
  const columns = new Map(state.comparison.columns.map((column) => [column.key, column]));
  const rows = new Map(state.comparison.rows.map((row) => [row.entityId, row]));
  for (const id of targets.entities) {
    if (!state.selection.entities.includes(id)) state.selection.entities.push(id);
    const row = rows.get(id);
    if (row) state.selection.entityLabels[id] = row.label;
  }
  for (const key of targets.cells) {
    if (!state.selection.cells.includes(key)) state.selection.cells.push(key);
    const parsed = parseCellKey(key);
    const row = rows.get(parsed.entityId);
    const column = columns.get(parsed.columnKey);
    state.selection.cellLabels[key] = `${(row && row.label) || parsed.entityId} · ${(column && column.label) || parsed.columnKey}`;
  }
  persistSelection();
  computeDerived();
  renderAll();
  toast(`已选择 ${targets.cells.length} 个差异单元格，覆盖 ${targets.entities.length} 个实体`, "ok");
  pushHistory("选择可见差异", "layout", `${targets.entities.length} 实体 · ${targets.cells.length} 单元格`);
}

function removePending(item) {
  if (item.kind === "entity") {
    state.selection.entities = state.selection.entities.filter((id) => id !== item.id);
  } else {
    state.selection.cells = state.selection.cells.filter((key) => key !== item.id);
  }
  persistSelection();
  computeDerived();
  renderAll();
  toast(`已移除待处理选择 ${item.label || item.id}`, "info");
  pushHistory("移除待处理选择", "layout", item.reason);
}

function togglePinRow(entityId) {
  const pinned = state.layout.pinnedRows;
  const index = pinned.indexOf(entityId);
  if (index >= 0) pinned.splice(index, 1);
  else pinned.push(entityId);
  scheduleLayoutSave();
  computeDerived();
  renderAll();
  pushHistory(index >= 0 ? "取消固定行" : "固定行", "layout", entityId);
}

function togglePinColumn(key) {
  const pinned = state.layout.pinnedColumns;
  const index = pinned.indexOf(key);
  if (index >= 0) pinned.splice(index, 1);
  else pinned.push(key);
  scheduleLayoutSave();
  computeDerived();
  renderAll();
  const column = state.comparison.columns.find((item) => item.key === key);
  pushHistory(index >= 0 ? "取消固定列" : "固定列", "layout", column ? column.label : key);
}

function commitLayout(action) {
  scheduleLayoutSave();
  computeDerived();
  renderAll();
  pushHistory(action, "layout", "固定行/列、尺寸与筛选组合已更新");
}

function resetFilters() {
  if (!state.layout) return;
  state.layout.filters = defaultFilters(state.comparison.columns);
  scheduleLayoutSave();
  renderAll();
  hideRestoreBanner();
  toast("已重置筛选（固定行/列与尺寸保留）", "info");
  pushHistory("重置筛选", "layout", "恢复全部状态、字段与实体存在性");
}

async function restoreAutoLayout() {
  if (!state.comparison) return;
  const pair = pairKey(state.left, state.right);
  let raw = null;
  try {
    raw = JSON.parse(localStorage.getItem(LAYOUT_PREFIX + encodeURIComponent(pair)) || "null");
  } catch {
    raw = null;
  }
  if (!raw) {
    try {
      const payload = await api.layout(state.left, state.right);
      if (payload.found && payload.layout && payload.layout.state) raw = payload.layout.state;
    } catch {
      raw = null;
    }
  }
  if (!raw) {
    toast("当前版本对还没有可恢复的固定/筛选组合", "warn");
    return;
  }
  state.layout = normalizeLayout(raw, state.comparison);
  scheduleLayoutSave();
  renderAll();
  showRestoreBanner(`已恢复 ${state.left} → ${state.right} 的固定行/列、尺寸与筛选组合`);
  toast("固定/筛选组合已恢复", "ok");
  pushHistory("恢复固定/筛选组合", "layout", "本地或服务端保存的组合");
}

function openNoteComposer() {
  if (!state.comparison) return;
  const targets = buildNoteTargets(state.selection, state.comparison.rows, state.comparison.columns);
  if (targets.length === 0) {
    toast("请先选择实体或差异单元格，再批量添加备注", "warn");
    return;
  }
  state.noteTargets = targets;
  state.noteIdempotencyKey = newRequestId("batch-note");
  $("composer-scope").textContent = `${state.left} → ${state.right} · ${targets.length} 个目标 · 追加写入`;
  const container = $("composer-targets");
  container.replaceChildren();
  for (const target of targets.slice(0, 24)) {
    const chip = document.createElement("span");
    chip.className = "target-chip";
    chip.textContent = target.label;
    container.append(chip);
  }
  if (targets.length > 24) {
    const more = document.createElement("span");
    more.className = "target-chip";
    more.textContent = `另有 ${targets.length - 24} 个目标`;
    container.append(more);
  }
  $("composer-isolation").textContent =
    `只写入 ${state.left} → ${state.right} 版本对；其他版本对的 ${otherScopeNoteCount()} 条备注不会被覆盖。`;
  $("note-composer").hidden = false;
  $("note-text").value = "";
  $("note-text").focus();
  updateNoteSubmit();
}

function otherScopeNoteCount() {
  const current = pairKey(state.left, state.right);
  return state.otherScopes
    .filter((scope) => pairKey(scope.left, scope.right) !== current)
    .reduce((sum, scope) => sum + scope.count, 0);
}

function closeNoteComposer() {
  $("note-composer").hidden = true;
}

function updateNoteSubmit() {
  const hasText = $("note-text").value.trim().length > 0;
  const hasTargets = Boolean(state.noteTargets && state.noteTargets.length);
  $("submit-note").disabled = !hasText || !hasTargets;
}

async function submitNote() {
  if (!state.noteTargets || state.noteTargets.length === 0) return;
  const text = $("note-text").value.trim();
  if (!text) return;
  const submit = $("submit-note");
  submit.disabled = true;
  submit.textContent = "写入中…";
  try {
    const result = await api.batchNotes({
      left: state.left,
      right: state.right,
      targets: state.noteTargets,
      text,
      kind: $("note-kind").value,
      author: $("note-author").value.trim() || "本机用户",
      idempotencyKey: state.noteIdempotencyKey,
    });
    await loadNotesForScope();
    computeDerived();
    renderAll();
    closeNoteComposer();
    if (result.deduplicated) {
      toast("重复批量请求已去重：现有备注未被覆盖", "warn");
    } else {
      toast(
        `已追加 ${result.created.length} 条备注到 ${state.left} → ${state.right}；其他版本备注保持不变`,
        "ok",
        5000,
      );
    }
    pushHistory(
      "批量添加备注",
      "note",
      `${result.created.length} 个目标 · ${$("note-kind").value} · ${text.slice(0, 56)}${text.length > 56 ? "…" : ""}`,
    );
    state.noteIdempotencyKey = newRequestId("batch-note");
  } catch (error) {
    toast(`备注写入失败：${error.message}`, "error", 6000);
  } finally {
    submit.textContent = "追加备注";
    updateNoteSubmit();
  }
}

async function deleteNote(note) {
  try {
    await api.deleteNote(note.id);
    await loadNotesForScope();
    computeDerived();
    renderAll();
    toast("备注已删除", "info");
  } catch (error) {
    toast(`删除失败：${error.message}`, "error");
  }
}

function openViewComposer() {
  if (!state.comparison) return;
  $("view-name").value = "";
  $("view-composer").hidden = false;
  $("view-name").focus();
  updateViewSubmit();
}

function closeViewComposer() {
  $("view-composer").hidden = true;
}

function updateViewSubmit() {
  $("submit-view").disabled = $("view-name").value.trim().length === 0;
}

async function submitView() {
  const name = $("view-name").value.trim();
  if (!name) return;
  const submit = $("submit-view");
  submit.disabled = true;
  submit.textContent = "保存中…";
  try {
    const payload = await api.createView({
      name,
      left: state.left,
      right: state.right,
      state: deepClone(state.layout),
    });
    state.savedViews.unshift(payload.view);
    renderSavedViews();
    closeViewComposer();
    toast(`视图「${name}」已保存`, "ok");
    pushHistory("保存视图", "layout", `「${name}」· ${state.left} → ${state.right}`);
  } catch (error) {
    toast(`保存视图失败：${error.message}`, "error");
  } finally {
    submit.textContent = "保存视图";
    updateViewSubmit();
  }
}

async function applySavedView(view) {
  if (view.left === state.left && view.right === state.right) {
    state.layout = normalizeLayout(view.state, state.comparison);
    scheduleLayoutSave();
    renderAll();
    showRestoreBanner(`已恢复视图「${view.name}」的固定行/列、尺寸与筛选组合`);
    toast(`已恢复视图「${view.name}」`, "ok");
    pushHistory("恢复保存视图", "layout", `「${view.name}」`);
    return;
  }
  $("left-version").value = view.left;
  $("right-version").value = view.right;
  updateVersionMeta();
  await loadComparison({ reason: `恢复视图「${view.name}」`, layoutOverride: view.state, viewName: view.name });
}

async function deleteSavedView(view) {
  try {
    await api.deleteView(view.id);
    state.savedViews = state.savedViews.filter((item) => item.id !== view.id);
    renderSavedViews();
    toast(`视图「${view.name}」已删除`, "info");
  } catch (error) {
    toast(`删除视图失败：${error.message}`, "error");
  }
}

async function loadSavedViews() {
  try {
    const payload = await api.views();
    state.savedViews = payload.views || [];
  } catch {
    state.savedViews = [];
  }
  renderSavedViews();
}

function toggleExportMenu() {
  const menu = $("export-menu");
  menu.hidden = !menu.hidden;
  updateExportSelectionState();
}

function updateExportSelectionState() {
  const checkbox = $("export-selected-only");
  const count = state.selectionState.activeEntities.length
    + state.selectionState.activeCells.length;
  checkbox.disabled = count === 0;
  if (checkbox.disabled) checkbox.checked = false;
}

async function runExport(format) {
  if (!state.comparison) return;
  const statuses = state.layout.filters.statuses.filter((status) => status !== "same");
  const effectiveStatuses = statuses.length > 0 ? statuses : ["changed", "only-left", "only-right"];
  const columns = visibleColumns(state.comparison.columns, state.layout.filters, state.layout.pinnedColumns)
    .map((column) => column.key);
  const params = new URLSearchParams({
    left: state.left,
    right: state.right,
    statuses: effectiveStatuses.join(","),
    columns: columns.join(","),
    sides: state.layout.filters.sides.join(","),
    search: state.layout.filters.search,
    notes: $("export-with-notes").checked ? "1" : "0",
  });
  if ($("export-selected-only").checked) {
    const entities = new Set(state.selectionState.activeEntities);
    for (const key of state.selectionState.activeCells) entities.add(parseCellKey(key).entityId);
    params.set("entities", [...entities].join(","));
  }
  try {
    const result = await api.exportDiff(params, format);
    $("export-menu").hidden = true;
    toast(`已导出 ${format.toUpperCase()}：${result.filename}`, "ok");
    pushHistory(
      `导出差异 ${format.toUpperCase()}`,
      "export",
      `${result.filename} · 双方来源 A=${state.left} / B=${state.right}`,
    );
  } catch (error) {
    toast(`导出失败：${error.message}`, "error", 6000);
  }
}

async function refreshSimLog() {
  try {
    const payload = await api.simLog();
    state.simCalls = payload.calls || [];
    renderSimLog();
  } catch {
    // Keep the last known queue snapshot.
  }
}

function renderSimLog() {
  const container = $("sim-log");
  container.replaceChildren();
  if (state.simCalls.length === 0) {
    const empty = document.createElement("div");
    empty.className = "saved-empty";
    empty.style.padding = "14px";
    empty.textContent = "还没有模拟器调用。切换版本或连发请求后，这里会显示调用队列与响应时间。";
    container.append(empty);
    $("queue-summary").textContent = "尚无调用";
    return;
  }
  const calls = [...state.simCalls].reverse();
  $("queue-summary").textContent = `共 ${calls.length} 次 · 最近 ${calls[0].responseTimeMs}ms`;
  const table = document.createElement("table");
  table.className = "sim-table";
  const head = document.createElement("tr");
  for (const label of ["#", "比较", "排队", "处理", "响应", "行", "状态", "请求 ID"]) {
    const th = document.createElement("th");
    th.textContent = label;
    head.append(th);
  }
  table.append(head);
  for (const call of calls) {
    const row = document.createElement("tr");
    const values = [
      [`${call.sequence}`, "seq"],
      [`${call.left} → ${call.right}`, "scope"],
      [`${call.queueWaitMs}ms`, "time"],
      [`${call.processingMs}ms`, "time"],
      [`${call.responseTimeMs}ms`, "time"],
      [`${call.rows}`, ""],
      [call.status, call.status],
      [call.clientRequestId || call.requestId, "scope"],
    ];
    for (const [value, className] of values) {
      const td = document.createElement("td");
      if (className) td.className = className;
      td.textContent = value;
      if (className === "scope" && value.length > 34) {
        td.textContent = `${value.slice(0, 31)}…`;
        td.title = value;
      }
      row.append(td);
    }
    table.append(row);
  }
  container.append(table);
}

async function repeatCompare() {
  if (!state.comparison) return;
  const left = state.left;
  const right = state.right;
  const button = $("repeat-compare");
  button.disabled = true;
  button.textContent = "队列执行中…";
  const requests = [0, 1, 2].map((index) => {
    const clientRequestId = newRequestId(`repeat-${index}`);
    return api.compare({
      left,
      right,
      clientRequestId,
      reason: "重复同类比较 ×3",
    });
  });
  try {
    const settled = await Promise.allSettled(requests);
    await refreshSimLog();
    const successes = settled
      .filter((result) => result.status === "fulfilled")
      .map((result) => result.value)
      .sort((a, b) => b.sim.sequence - a.sim.sequence);
    if (successes.length === 0) {
      toast("三次同类比较均失败", "error");
      return;
    }
    const latest = successes[0];
    if (left === state.left && right === state.right) {
      state.comparison = latest.comparison;
      state.latestSim = latest.sim;
      computeDerived();
      renderAll();
      toast(
        `队列已按调用顺序完成 3 次；实时矩阵只应用最新 #${latest.sim.sequence}，旧响应未覆盖选择`,
        "ok",
        5000,
      );
    } else {
      toast("版本已切换，三次重复比较仅供队列观察，未覆盖当前矩阵", "warn", 5000);
    }
    pushHistory(
      "重复同类比较 ×3",
      "compare",
      `应用最新 #${latest.sim.sequence} · 响应 ${successes.map((item) => item.sim.responseTimeMs).join("/")}ms`,
    );
  } catch (error) {
    toast(`重复比较失败：${error.message}`, "error");
  } finally {
    button.disabled = false;
    button.textContent = "连发 3 次同类比较";
  }
}

async function resetSimLog() {
  try {
    await api.resetSimLog();
    state.simCalls = [];
    renderSimLog();
    toast("模拟器调用日志已清空", "info");
  } catch (error) {
    toast(`清空失败：${error.message}`, "error");
  }
}

function showTab(name, clearFocus = true) {
  state.activeTab = name;
  if (name === "notes") {
    if (clearFocus) state.noteFocus = null;
    renderNotes();
  }
  if (name === "history") {
    renderHistoryList();
    if (state.openHistoryId) renderHistoryDetail();
  }
  for (const button of document.querySelectorAll(".tab-button")) {
    button.classList.toggle("active", button.dataset.tab === name);
  }
  for (const panel of document.querySelectorAll(".tab-panel")) {
    panel.classList.toggle("active", panel.id === `tab-${name}`);
  }
}

function showNotes(entityId, columnKey) {
  state.noteFocus = { entityId, columnKey };
  showTab("notes", false);
}

function toast(message, kind = "info", timeout = 3800) {
  const region = $("toast-region");
  const item = document.createElement("div");
  item.className = `toast ${kind}`;
  item.textContent = message;
  region.append(item);
  setTimeout(() => {
    item.style.opacity = "0";
    item.style.transform = "translateY(6px)";
    item.style.transition = "150ms ease";
    setTimeout(() => item.remove(), 180);
  }, timeout);
}

window.addEventListener("DOMContentLoaded", init);
