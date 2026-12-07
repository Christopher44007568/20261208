"use strict";

const state = {
  sessionId: localStorage.getItem("hiertable.session") || null,
  table: null,
  // View-only state. It never overwrites server selection, so collapsing a
  // parent cannot clear the selection of its hidden children.
  collapsed: new Set(),
  filter: "",
  pendingSkipId: null,
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  // 207 Multi-Status is a structured partial-failure response, not success.
  if (res.status === 207) {
    const err = new Error("部分批量编辑项失败");
    err.status = 207;
    err.data = data;
    throw err;
  }
  if (!res.ok) {
    const err = new Error(data?.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.data = data;
    throw err;
  }
  return data;
}

function banner(message, kind = "info") {
  const el = $("#banner");
  el.textContent = message;
  el.className = `banner ${kind}`;
  clearTimeout(banner._timer);
  banner._timer = setTimeout(() => el.classList.add("hidden"), 4000);
}

async function refresh() {
  state.table = await api(`/api/sessions/${state.sessionId}/table`);
  render();
}

async function ensureSession() {
  if (state.sessionId) {
    try {
      await refresh();
      return;
    } catch {
      // Session expired on the server; create a fresh one below.
    }
  }
  const created = await api("/api/sessions", { method: "POST" });
  state.sessionId = created.sessionId;
  localStorage.setItem("hiertable.session", state.sessionId);
  await refresh();
}

function recordMap() {
  const map = new Map();
  for (const rec of state.table.records) map.set(rec.id, rec);
  return map;
}

function childrenOf() {
  const map = new Map();
  for (const rec of state.table.records) {
    const key = rec.parentId || "";
    if (!map.has(key)) map.set(key, []);
    map.get(key).push(rec);
  }
  for (const list of map.values()) {
    list.sort((a, b) => a.childOrder - b.childOrder);
  }
  return map;
}

function aggregateFor(recordId, key) {
  return state.table.aggregates.find(
    (a) => a.recordId === recordId && a.key === key
  );
}

function renderHead() {
  const head = $("#grid-head");
  const tr = document.createElement("tr");
  const selectTh = document.createElement("th");
  selectTh.textContent = "选择";
  tr.append(selectTh);
  for (const col of state.table.columns) {
    const th = document.createElement("th");
    th.textContent = col.title + (col.aggregate ? ` (${col.aggregate === "sum" ? "合计" : "计数"})` : "");
    if (col.pinned) {
      th.classList.add(col.pinned === "left" ? "pin-left" : "pin-right");
    }
    tr.append(th);
  }
  head.replaceChildren(tr);
  applyPinShadows();
}

// Mark the outermost pinned columns with a divider shadow.
function applyPinShadows() {
  const cols = state.table.columns;
  const firstRight = cols.findIndex((c) => c.pinned === "right");
  document.querySelectorAll("#grid .pin-left").forEach((el) => {
    el.classList.toggle("pin-shadow", true);
  });
  document.querySelectorAll("#grid .pin-right").forEach((el) => {
    el.classList.toggle("pin-shadow", firstRight >= 0);
  });
}

function matchFilter(rec) {
  if (!state.filter) return true;
  const q = state.filter.toLowerCase();
  const hay = [rec.name, rec.values?.owner, rec.values?.status]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
  return hay.includes(q);
}

// A row is visible when none of its ancestors is collapsed. Filtering hides
// rows visually but never removes them from the data or aggregates.
function visibleRows(children) {
  const rows = [];
  const walk = (parentId, depth, hiddenByFilter) => {
    for (const rec of children.get(parentId) || []) {
      const kids = children.get(rec.id) || [];
      const selfMatch = matchFilter(rec);
      const subtreeHidden = hiddenByFilter || !selfMatch;
      rows.push({ rec, depth, hidden: subtreeHidden, hasKids: kids.length > 0 });
      if (!state.collapsed.has(rec.id)) {
        walk(rec.id, depth + 1, subtreeHidden);
      }
    }
  };
  walk("", 0, false);
  return rows;
}

function renderBody() {
  const body = $("#grid-body");
  body.replaceChildren();
  const children = childrenOf();

  for (const { rec, depth, hidden, hasKids } of visibleRows(children)) {
    const tr = document.createElement("tr");
    tr.dataset.id = rec.id;
    tr.draggable = true;
    tr.classList.add("movable");
    if (rec.selected) tr.classList.add("row-selected");
    if (rec.skipReason) tr.classList.add("row-skipped");
    if (hidden) tr.classList.add("row-hidden");

    const selectTd = document.createElement("td");
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.checked = !!rec.selected;
    cb.addEventListener("change", () => toggleOne(rec.id, cb.checked));
    selectTd.append(cb);
    tr.append(selectTd);

    for (const col of state.table.columns) {
      const td = document.createElement("td");
      if (col.pinned) {
        td.classList.add(col.pinned === "left" ? "pin-left" : "pin-right");
      }
      if (col.key === "name") {
        td.append(renderNameCell(rec, depth, hasKids));
      } else if (col.aggregate) {
        td.append(renderAggCell(rec, col));
      } else {
        td.textContent = rec.values?.[col.key] ?? "";
      }
      tr.append(td);
    }

    tr.addEventListener("dragstart", (e) => {
      e.dataTransfer.setData("text/plain", rec.id);
      e.dataTransfer.effectAllowed = "move";
    });
    tr.addEventListener("dragover", (e) => {
      e.preventDefault();
      tr.classList.add("drag-over");
    });
    tr.addEventListener("dragleave", () => tr.classList.remove("drag-over"));
    tr.addEventListener("drop", (e) => {
      e.preventDefault();
      tr.classList.remove("drag-over");
      const movedId = e.dataTransfer.getData("text/plain");
      if (movedId && movedId !== rec.id) doMove(movedId, rec.id);
    });

    body.append(tr);
  }
}

function openSkipDialog() {
  const targets = selectedRecords();
  if (targets.length === 0) {
    banner("请先勾选要跳过的对象。", "error");
    return;
  }
  state.pendingSkipId = targets.map((t) => t.id);
  $("#reason-target").textContent =
    "对象：" + targets.map((t) => t.name).join("、");
  $("#reason-text").value = "";
  $("#reason-dialog").showModal();
}

async function confirmSkip() {
  const reason = $("#reason-text").value.trim();
  if (!reason) {
    banner("跳过原因必填。", "error");
    return;
  }
  try {
    for (const recordId of state.pendingSkipId) {
      await api(`/api/sessions/${state.sessionId}/skip`, {
        method: "POST",
        body: { recordId, reason },
      });
    }
    banner("已记录跳过原因并清除其选择。", "info");
    await refresh();
  } catch (err) {
    banner(err.message, "error");
  }
}

function wireEvents() {
  $("#filter-input").addEventListener("input", (e) => {
    state.filter = e.target.value;
    renderBody();
  });
  $("#btn-batch").addEventListener("click", () => openBatchPanel());
  $("#btn-undo").addEventListener("click", undo);
  $("#btn-skip").addEventListener("click", openSkipDialog);
  $("#btn-cancel").addEventListener("click", cancelFlow);
  $("#btn-resume").addEventListener("click", resumeFlow);
  $("#btn-reset").addEventListener("click", resetToEmpty);
  $("#panel-close").addEventListener("click", () =>
    $("#panel").classList.add("hidden")
  );
  $("#reason-confirm").addEventListener("click", (e) => {
    e.preventDefault();
    confirmSkip().then(() => {
      if ($("#reason-text").value.trim()) $("#reason-dialog").close();
    });
  });
}

ensureSession()
  .then(wireEvents)
  .catch((err) => banner("初始化失败：" + err.message, "error"));

function renderNameCell(rec, depth, hasKids) {
  const wrap = document.createElement("div");
  wrap.className = "tree-cell";

  const indent = document.createElement("span");
  indent.className = "indent";
  indent.style.width = `${depth * 18}px`;
  wrap.append(indent);

  const twisty = document.createElement("button");
  twisty.className = "twisty" + (hasKids ? "" : " leaf");
  twisty.textContent = state.collapsed.has(rec.id) ? "▶" : "▼";
  twisty.addEventListener("click", () => {
    if (state.collapsed.has(rec.id)) state.collapsed.delete(rec.id);
    else state.collapsed.add(rec.id);
    renderBody();
  });
  wrap.append(twisty);

  const name = document.createElement("span");
  name.className = "node-name";
  name.textContent = rec.name;
  wrap.append(name);

  const path = document.createElement("span");
  path.className = "node-path";
  path.textContent = state.table.paths[rec.id] || "";
  wrap.append(path);

  if (rec.skipReason) {
    const tag = document.createElement("span");
    tag.className = "skip-tag";
    tag.title = rec.skipReason;
    tag.textContent = `已跳过：${rec.skipReason}`;
    wrap.append(tag);
  }
  return wrap;
}

function renderAggCell(rec, col) {
  const wrap = document.createElement("div");
  const agg = aggregateFor(rec.id, col.key);
  const self = document.createElement("span");
  self.className = "agg";
  self.textContent = `自身: ${rec.values?.[col.key] ?? 0}`;
  const total = document.createElement("span");
  total.className = "agg agg-total";
  total.textContent = `子树合计: ${agg ? formatNum(agg.total) : 0}`;
  wrap.append(self, total);
  return wrap;
}

function formatNum(n) {
  return Number.isInteger(n) ? String(n) : n.toFixed(1);
}

function render() {
  renderHead();
  renderBody();
  $("#session-badge").textContent =
    `${state.sessionId} · v${state.table.version}`;
}

async function toggleOne(id, selected) {
  try {
    await api(`/api/sessions/${state.sessionId}/selection`, {
      method: "POST",
      body: { ids: [id], selected },
    });
    await refresh();
  } catch (err) {
    banner(err.message, "error");
  }
}

async function doMove(recordId, newParentId) {
  try {
    const res = await api(`/api/sessions/${state.sessionId}/move`, {
      method: "POST",
      body: { recordId, newParentId },
    });
    banner(
      `已移动：${res.oldPath} → ${res.newPath}；重算 ${res.affected.length} 个节点聚合`,
      "info"
    );
    // Collapse state is view-only; selection stays as the server persisted it.
    await refresh();
  } catch (err) {
    banner(`移动被拒绝，结构未变更：${err.message}`, "error");
  }
}

async function undo() {
  try {
    await api(`/api/sessions/${state.sessionId}/undo`, { method: "POST" });
    banner("已撤销，恢复到上一状态（含原层级）", "info");
    await refresh();
  } catch (err) {
    banner(err.message, "error");
  }
}

async function cancelFlow() {
  await api(`/api/sessions/${state.sessionId}/cancel`, { method: "POST" });
  banner("流程已取消；恢复前的修改操作将被服务端拒绝。", "error");
  await refresh();
}

async function resumeFlow() {
  await api(`/api/sessions/${state.sessionId}/resume`, { method: "POST" });
  banner("已重新开始流程。", "info");
  await refresh();
}

async function resetToEmpty() {
  state.table = await api(
    `/api/sessions/${state.sessionId}/reset`,
    { method: "POST" }
  );
  state.collapsed.clear();
  banner("已重置为空结果样例。", "info");
  render();
}

function selectedRecords() {
  return state.table.records.filter((r) => r.selected);
}

function openBatchPanel(prevFailures = null) {
  const targets = prevFailures
    ? state.table.records.filter((r) =>
        prevFailures.some((f) => f.recordId === r.id)
      )
    : selectedRecords();

  if (targets.length === 0) {
    banner("没有选中的记录。", "error");
    return;
  }

  $("#panel-title").textContent = prevFailures
    ? `批量编辑（仅保留 ${targets.length} 个失败项）`
    : `批量编辑（${targets.length} 项）`;

  const body = $("#panel-body");
  body.replaceChildren();

  const editableCols = state.table.columns.filter((c) => !c.aggregate && c.key !== "name");
  for (const col of editableCols) {
    const field = document.createElement("div");
    field.className = "field";
    const label = document.createElement("label");
    label.textContent = col.title + "（留空则不修改）";
    const input = document.createElement("input");
    input.dataset.key = col.key;
    if (col.key === "amount") input.type = "number";
    field.append(label, input);
    body.append(field);
  }

  const list = document.createElement("div");
  for (const rec of targets) {
    const item = document.createElement("div");
    item.className = "target-item";
    const fail = prevFailures?.find((f) => f.recordId === rec.id);
    if (fail) {
      item.classList.add("failed");
      item.innerHTML = `<strong>${rec.name}</strong><div class="fail-reason">失败原因：${fail.reason}</div>`;
    } else {
      const title = document.createElement("strong");
      title.textContent = rec.name;
      item.append(title);
    }
    const refLabel = document.createElement("label");
    refLabel.className = "per-row-ref";
    refLabel.textContent = "引用 ID（逗号分隔，留空不修改）";
    const refInput = document.createElement("input");
    refInput.dataset.refFor = rec.id;
    refInput.placeholder = "例如 r2-1";
    item.append(refLabel, refInput);
    list.append(item);
  }
  body.append(list);

  $("#panel").classList.remove("hidden");
  $("#panel-submit").onclick = () => submitBatch(targets.map((t) => t.id));
}

async function submitBatch(ids) {
  const values = {};
  for (const input of $("#panel-body").querySelectorAll("input[data-key]")) {
    if (input.value === "") continue;
    values[input.dataset.key] =
      input.dataset.key === "amount" ? Number(input.value) : input.value;
  }

  const items = ids.map((recordId) => ({
    recordId,
    values,
  }));
  for (const input of $("#panel-body").querySelectorAll("input[data-ref-for]")) {
    if (!input.value.trim()) continue;
    const target = items.find((it) => it.recordId === input.dataset.refFor);
    if (target) {
      target.refs = input.value.split(",").map((s) => s.trim()).filter(Boolean);
    }
  }

  try {
    const res = await api(`/api/sessions/${state.sessionId}/batch`, {
      method: "POST",
      body: items,
    });
    $("#panel").classList.add("hidden");
    banner(`批量编辑成功，应用 ${(res.applied || []).length} 项`, "info");
    await refresh();
  } catch (err) {
    if (err.status === 207 && (err.data?.failed || []).length) {
      await refresh();
      banner(
        `部分失败：仅保留 ${err.data.failed.length} 个失败项处于选中状态，成功项未应用。`,
        "error"
      );
      openBatchPanel(err.data.failed);
    } else {
      banner(err.message, "error");
    }
  }
}
