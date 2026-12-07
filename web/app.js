import {
  METHOD_LABELS, cellKey, renderCell, mergePatch, sortCells,
  isPathHidden, defaultConfig,
} from "./agg-core.js";

const state = {
  schema: null,
  facts: [],
  config: defaultConfig(),
  previousConfig: defaultConfig(),
  cells: [],
  gaps: [],
  selection: new Set(),
  requestSeq: 0,
  pending: new Set(),
};

const $ = (id) => document.getElementById(id);

async function api(path, body) {
  const res = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    const detail = await res.json().catch(() => ({}));
    throw new Error(detail.error || `HTTP ${res.status}`);
  }
  return res.json();
}

async function loadInitial() {
  const [schema, factsResp] = await Promise.all([
    fetch("/api/schema").then((r) => r.json()),
    fetch("/api/facts").then((r) => r.json()),
  ]);
  state.schema = schema;
  state.facts = factsResp.facts;
  populateMethodSelects(schema);
  populateFilters(schema);
  bindEvents();
  await fullRecompute("初始化");
}

function populateMethodSelects(schema) {
  const fills = [
    ["measure-select", schema.measures, (v) => v],
    ["leaf-method", schema.methods, (v) => METHOD_LABELS[v] || v],
    ["row-method", schema.methods, (v) => METHOD_LABELS[v] || v],
    ["col-method", schema.methods, (v) => METHOD_LABELS[v] || v],
  ];
  for (const [id, options, labelOf] of fills) {
    const sel = $(id);
    sel.innerHTML = "";
    for (const opt of options) {
      const el = document.createElement("option");
      el.value = opt;
      el.textContent = labelOf(opt);
      sel.appendChild(el);
    }
  }
  $("measure-select").value = state.config.measure;
  $("leaf-method").value = state.config.leafMethod;
  $("row-method").value = state.config.rowMethod;
  $("col-method").value = state.config.colMethod;
}

function bindEvents() {
  $("measure-select").addEventListener("change", onMeasureChange);
  $("leaf-method").addEventListener("change", (e) =>
    onMethodChange("leafMethod", e.target.value));
  $("row-method").addEventListener("change", (e) =>
    onMethodChange("rowMethod", e.target.value));
  $("col-method").addEventListener("change", (e) =>
    onMethodChange("colMethod", e.target.value));
  $("reset-btn").addEventListener("click", onReset);
  $("facts-btn").addEventListener("click", showFacts);
}

// 口径变化：优先走增量接口，仅让受影响行列进入 pending 占位。
async function onMethodChange(field, value) {
  const previous = structuredClone(state.config);
  state.config[field] = value;
  state.config.revision += 1;
  await deltaRecompute(previous);
}

async function onMeasureChange(e) {
  const previous = structuredClone(state.config);
  state.config.measure = e.target.value;
  state.config.revision += 1;
  // 指标变化影响所有单元格，做全量重算，但选择与视口由渲染层保持。
  await fullRecompute("切换指标", previous);
}

async function onReset() {
  const previous = structuredClone(state.config);
  const fresh = defaultConfig();
  fresh.revision = state.config.revision + 1;
  state.config = fresh;
  syncControls();
  syncFilterChecks();
  // 恢复默认重算全部；视口位置在 fullRecompute 内显式保持。
  await fullRecompute("恢复默认", previous);
}

function syncControls() {
  $("measure-select").value = state.config.measure;
  $("leaf-method").value = state.config.leafMethod;
  $("row-method").value = state.config.rowMethod;
  $("col-method").value = state.config.colMethod;
}

// 全量重算：保存并恢复滚动位置，选择集合全程不动。
async function fullRecompute(reason, previous = null) {
  const seq = ++state.requestSeq;
  const wrap = $("grid-wrap");
  const viewport = { left: wrap.scrollLeft, top: wrap.scrollTop };
  setStatus(`${reason}：全量重算中…`);
  markAllPending();
  try {
    const result = await api("/api/query", state.config);
    if (seq !== state.requestSeq) return; // 已被更新请求取代
    state.cells = sortCells(result.cells);
    state.gaps = result.gaps;
    state.pending.clear();
    state.previousConfig = previous || structuredClone(state.config);
    render();
  } catch (err) {
    state.pending.clear();
    if (previous) state.config = structuredClone(previous);
    syncControls();
    syncFilterChecks();
    render();
    setStatus(`重算失败：${err.message}`);
  } finally {
    wrap.scrollLeft = viewport.left;
    wrap.scrollTop = viewport.top;
  }
}

// 增量重算：只把受影响单元格标记为占位，补丁返回后逐格替换。
async function deltaRecompute(previous) {
  const seq = ++state.requestSeq;
  const wrap = $("grid-wrap");
  const viewport = { left: wrap.scrollLeft, top: wrap.scrollTop };
  setStatus("口径调整：仅重算受影响分组…");
  // 先基于口径变化预测受影响口径，立即给这些单元格上占位态。
  markMethodPending(previous, state.config);
  render();
  try {
    const result = await api("/api/delta", { previous, current: state.config });
    if (seq !== state.requestSeq) return;
    if (!result.partial) {
      // 服务端判定需全量（如筛选变化），切换为全量结果但保持视口。
      state.cells = sortCells(result.cells);
    } else {
      state.cells = sortCells(mergePatch(state.cells, result));
    }
    state.gaps = result.gaps;
    state.pending.clear();
    state.previousConfig = structuredClone(state.config);
    render();
    setStatus(`增量更新完成：替换 ${result.cells.length} 个受影响单元格`);
  } catch (err) {
    state.pending.clear();
    state.config = structuredClone(previous);
    syncControls();
    render();
    setStatus(`增量更新失败：${err.message}`);
  } finally {
    wrap.scrollLeft = viewport.left;
    wrap.scrollTop = viewport.top;
  }
}

function markAllPending() {
  state.pending = new Set(state.cells.map(cellKey));
  render();
}

// 在服务端补丁返回前，按口径字段预测哪些现有单元格会受影响。
function markMethodPending(previous, current) {
  const maxRow = Math.max(...state.schema.rows.map((m) => m.path.length - 1));
  const maxCol = Math.max(...state.schema.cols.map((m) => m.path.length - 1));
  const pending = new Set();
  const check = (cell) => {
    const isLeaf = cell.rowDepth === maxRow && cell.colDepth === maxCol;
    const isRowSub = cell.rowDepth < maxRow;
    const isColSub = cell.colDepth < maxCol;
    if (current.leafMethod !== previous.leafMethod && isLeaf) return true;
    if (current.rowMethod !== previous.rowMethod && isRowSub) return true;
    if (current.colMethod !== previous.colMethod && isColSub && !isRowSub) return true;
    return false;
  };
  for (const cell of state.cells) {
    if (check(cell)) pending.add(cellKey(cell));
  }
  state.pending = pending;
}

function setStatus(text) {
  $("status-text").textContent = text;
  $("revision-text").textContent = `修订版本 #${state.config.revision}`;
}

function populateFilters(schema) {
  buildFilterList("row-filters", schema.rows, "hiddenRows");
  buildFilterList("col-filters", schema.cols, "hiddenCols");
}

function buildFilterList(containerId, members, configKey) {
  const box = $(containerId);
  box.innerHTML = "";
  for (const member of members) {
    const label = document.createElement("label");
    const input = document.createElement("input");
    input.type = "checkbox";
    input.checked = true;
    input.dataset.path = JSON.stringify(member.path);
    input.dataset.axis = configKey;
    input.addEventListener("change", onFilterToggle);
    label.appendChild(input);
    label.appendChild(document.createTextNode(
      `${"　".repeat(member.depth)}${member.label}`));
    box.appendChild(label);
  }
}

function syncFilterChecks() {
  document.querySelectorAll(".filter-list input").forEach((input) => {
    const path = JSON.parse(input.dataset.path);
    const hidden = input.dataset.axis === "hiddenRows"
      ? state.config.hiddenRows
      : state.config.hiddenCols;
    input.checked = !isPathHidden(path, hidden);
  });
}

async function onFilterToggle(e) {
  const input = e.target;
  const path = JSON.parse(input.dataset.path);
  const key = input.dataset.axis;
  const previous = structuredClone(state.config);
  const list = state.config[key];
  const idx = list.findIndex((p) => JSON.stringify(p) === JSON.stringify(path));
  if (input.checked && idx >= 0) {
    list.splice(idx, 1);
  } else if (!input.checked && idx < 0) {
    list.push(path);
  }
  state.config.revision += 1;
  // 筛选变化需要全量重算（缺口重新评估），但选择与视口保持。
  await fullRecompute("筛选变化", previous);
}

function render() {
  renderGrid();
  renderGaps();
  renderSelectionStatus();
  setStatus($("status-text").textContent || "就绪");
}

function renderGrid() {
  const table = $("pivot-table");
  const rows = gridAxis(state.schema.rows, state.cells, "row");
  const cols = gridAxis(state.schema.cols, state.cells, "col");
  const hiddenRows = state.config.hiddenRows;
  const hiddenCols = state.config.hiddenCols;
  const byKey = new Map(state.cells.map((c) => [cellKey(c), c]));

  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  headRow.appendChild(th("行 \\ 列"));
  for (const col of cols) {
    const thEl = th(labelOf(col));
    if (isPathHidden(col.path, hiddenCols)) thEl.classList.add("hidden-col");
    if (col.synthetic) thEl.classList.add("gap");
    headRow.appendChild(thEl);
  }
  thead.appendChild(headRow);

  const tbody = document.createElement("tbody");
  for (const row of rows) {
    const tr = document.createElement("tr");
    if (row.depth === 0) tr.classList.add("subtotal-row");
    const rowHead = th(labelOf(row));
    rowHead.classList.add(`indent-${row.depth}`);
    if (row.synthetic) rowHead.classList.add("gap");
    if (isPathHidden(row.path, hiddenRows)) rowHead.classList.add("hidden-col");
    tr.appendChild(rowHead);

    for (const col of cols) {
      const key = `${row.key}||${col.key}`;
      const cell = byKey.get(key);
      const td = document.createElement("td");
      td.dataset.key = key;
      if (state.selection.has(key)) td.classList.add("selected");
      if (col.depth === 0) td.classList.add("subtotal-col");
      if (state.pending.has(key)) {
        td.textContent = "…";
        td.className = `cell pending ${td.className}`.trim();
      } else if (cell) {
        const view = renderCell(cell);
        td.textContent = view.text;
        td.title = view.title;
        td.classList.add("cell", view.className);
        if (cell.synthetic) td.classList.add("gap");
      } else {
        // 未返回的单元格只可能是临时占位，绝不当作最终答案。
        td.textContent = "…";
        td.classList.add("cell", "pending");
      }
      td.addEventListener("click", () => toggleSelection(key));
      tr.appendChild(td);
    }
    tbody.appendChild(tr);
  }
  table.replaceChildren(thead, tbody);
}

function orderedAxis(members) {
  return members.map((m) => ({
    key: m.path.join("/"),
    path: m.path,
    label: m.label,
    depth: m.depth,
  }));
}

// 表格轴 = 已声明成员 + 单元格中出现的合成缺口分组。
function gridAxis(members, cells, axis) {
  const base = orderedAxis(members);
  const seen = new Set(base.map((item) => item.key));
  const extras = [];
  for (const cell of cells) {
    if (!cell.synthetic) continue;
    const path = axis === "row" ? cell.rowPath : cell.colPath;
    const depth = axis === "row" ? cell.rowDepth : cell.colDepth;
    const key = path.join("/");
    if (!seen.has(key)) {
      seen.add(key);
      extras.push({
        key, path, depth,
        label: `${path[path.length - 1]}（缺口）`,
        synthetic: true,
      });
    }
  }
  return [...base, ...extras];
}

function labelOf(axisItem) {
  return axisItem.depth === 0 ? `${axisItem.label} 小计` : axisItem.label;
}

function th(text) {
  const el = document.createElement("th");
  el.textContent = text;
  return el;
}

// 选择只存稳定键，口径/筛选/重算都不会清空。
function toggleSelection(key) {
  if (state.selection.has(key)) state.selection.delete(key);
  else state.selection.add(key);
  renderSelectionStatus();
  const td = document.querySelector(`td[data-key="${CSS.escape(key)}"]`);
  if (td) td.classList.toggle("selected");
}

function renderSelectionStatus() {
  $("selection-text").textContent = `已选单元格：${state.selection.size}`;
}

function renderGaps() {
  const box = $("gap-list");
  box.innerHTML = "";
  if (state.gaps.length === 0) {
    const p = document.createElement("p");
    p.className = "gap-empty";
    p.textContent = "当前无依赖缺口。";
    box.appendChild(p);
    return;
  }
  for (const gap of state.gaps) {
    const item = document.createElement("div");
    item.className = "gap-item";
    const kind = document.createElement("span");
    kind.className = "gap-kind";
    kind.textContent = gap.kind === "hiddenContribution" ? "隐藏贡献" : "缺失成员";
    item.appendChild(kind);
    item.appendChild(document.createTextNode(
      `[${gap.axis === "row" ? "行轴" : "列轴"}] ${gap.path.join(" / ")}
       · 涉及事实 ${gap.factCount} 条 · ${gap.reason}`));
    box.appendChild(item);
  }
}

function showFacts() {
  $("facts-pre").textContent = JSON.stringify(state.facts, null, 2);
  $("facts-dialog").showModal();
}

loadInitial().catch((err) => {
  $("status-text").textContent = `初始化失败：${err.message}`;
});

// 仅用于无浏览器环境下的集成测试，不参与页面交互。
export const debug = {
  toggleSelection,
  getSelection: () => state.selection,
  getCells: () => state.cells,
  getGaps: () => state.gaps,
  applyFilter: async (key, paths) => {
    const previous = structuredClone(state.config);
    state.config[key] = paths;
    state.config.revision += 1;
    await fullRecompute("筛选变化", previous);
  },
};
