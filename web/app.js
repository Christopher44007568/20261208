"use strict";

// 每个打开的入口（工具栏/侧边栏/弹窗）拥有独立 entryId，请求头携带来源，
// 便于 Go 接口桩记录“请求来源”。
const entryId = "entry-" + Math.random().toString(36).slice(2, 8);

const state = {
  view: null,          // 服务端确认状态
  draft: [],           // 正在编辑的绑定（未应用）
  report: null,        // 最近一次预览/状态报告
  activeKind: "all",
};

const $ = (sel) => document.querySelector(sel);

function currentSource() {
  return $("#entrySource").value;
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    method: options.method || "GET",
    headers: {
      "Content-Type": "application/json",
      "X-Entry-Source": currentSource(),
      "X-Entry-Id": entryId,
    },
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.reason || data.error || `请求失败 ${res.status}`);
    err.status = res.status;
    err.payload = data;
    throw err;
  }
  return data;
}

function toast(message, isError = false) {
  const el = $("#toast");
  el.textContent = message;
  el.className = "toast show" + (isError ? " error" : "");
  setTimeout(() => {
    el.className = "toast";
  }, 3200);
}

function targetMap() {
  const map = new Map();
  for (const t of state.view.targets) map.set(t.id, t);
  return map;
}

function leafMap() {
  const map = new Map();
  for (const leaf of state.view.leaves) map.set(leaf.id, leaf);
  return map;
}

// 用服务端返回的视图刷新本地状态；草稿直接复制已确认绑定。
function consumeView(view) {
  state.view = view;
  state.draft = view.bindings.map((b) => ({ ...b }));
  state.report = view.report;
  renderAll();
}

async function loadState() {
  consumeView(await api("/api/state"));
}

// ---------- 渲染：多级表头 ----------

function renderTree() {
  const root = $("#headerTree");
  root.innerHTML = "";
  state.view.tree.forEach((group) => {
    const groupEl = document.createElement("div");
    groupEl.className = "group";
    groupEl.draggable = true;
    groupEl.dataset.groupId = group.id;

    const title = document.createElement("div");
    title.className = "group-title";
    title.textContent = "▦ " + group.label;
    groupEl.appendChild(title);

    group.children.forEach((leaf) => {
      const row = document.createElement("div");
      row.className = "leaf-row";
      row.draggable = true;
      row.dataset.leafId = leaf.id;
      row.innerHTML =
        `<span>${leaf.label}<span class="leaf-id">${leaf.id}</span></span>` +
        `<span class="type-chip">${leaf.leaf.sourceType}</span>`;
      groupEl.appendChild(row);
    });
    root.appendChild(groupEl);
  });
  bindDragAndDrop();
}

let draggedEl = null;

function bindDragAndDrop() {
  document.querySelectorAll(".group, .leaf-row").forEach((el) => {
    el.addEventListener("dragstart", (ev) => {
      draggedEl = el;
      el.classList.add("dragging");
      ev.dataTransfer.effectAllowed = "move";
      ev.dataTransfer.setData("text/plain", el.dataset.leafId || el.dataset.groupId || "");
    });
    el.addEventListener("dragend", () => {
      el.classList.remove("dragging");
      document.querySelectorAll(".dragover").forEach((n) => n.classList.remove("dragover"));
      draggedEl = null;
    });
    el.addEventListener("dragover", (ev) => {
      ev.preventDefault();
      ev.dataTransfer.dropEffect = "move";
      el.classList.add("dragover");
    });
    el.addEventListener("dragleave", () => el.classList.remove("dragover"));
    el.addEventListener("drop", (ev) => {
      ev.preventDefault();
      el.classList.remove("dragover");
      if (!draggedEl || draggedEl === el) return;
      applyDomMove(draggedEl, el);
    });
  });
}

// 在 DOM 层完成移动，然后把“当前显示顺序”的叶子身份列表发给后端。
// 绑定不参与拖拽，只按身份继续生效。
function applyDomMove(dragged, target) {
  const treeRoot = $("#headerTree");
  if (dragged.classList.contains("group") && target.classList.contains("group")) {
    const groups = [...treeRoot.children];
    const from = groups.indexOf(dragged);
    const to = groups.indexOf(target);
    treeRoot.insertBefore(dragged, from < to ? target.nextSibling : target);
  } else if (dragged.classList.contains("leaf-row")) {
    const targetRow = target.classList.contains("leaf-row")
      ? target
      : target.querySelector(".leaf-row");
    if (targetRow && targetRow !== dragged) {
      targetRow.parentElement.insertBefore(dragged, targetRow);
    } else if (target.classList.contains("group")) {
      target.appendChild(dragged);
    }
  }
  void persistReorder();
}

async function persistReorder() {
  const orderedLeafIds = [...document.querySelectorAll(".leaf-row")].map((r) => r.dataset.leafId);
  try {
    const view = await api("/api/headers/reorder", {
      method: "POST",
      body: { orderedLeafIds: orderedLeafIds },
    });
    // 服务端按身份保留绑定；只更新树与报告，草稿绑定保持原选择。
    state.view = view;
    state.report = view.report;
    renderTree();
    renderMapping();
    renderConflicts();
    renderAffected(view.report.affectedFields);
    toast("表头位置已更新，映射按字段身份保持不变");
  } catch (err) {
    toast("拖拽失败：" + err.message, true);
    await loadState();
  }
}

// ---------- 渲染：映射编辑表 ----------

const KIND_LABEL = {
  duplicate_target: "重复目标",
  missing_field: "缺失字段",
  type_conflict: "类型冲突",
};

function conflictKindsFor(leafId, targetId) {
  if (!state.report) return [];
  return state.report.conflicts.filter((c) => {
    const hitsLeaf = c.leafIds && c.leafIds.includes(leafId);
    const hitsTarget = c.targetId === targetId;
    return hitsLeaf || (hitsTarget && (!c.leafIds || c.leafIds.length === 0));
  });
}

function renderMapping() {
  const body = $("#mappingBody");
  const targets = targetMap();
  body.innerHTML = "";
  state.view.leaves.forEach((leaf) => {
    const binding = state.draft.find((b) => b.leafId === leaf.id) || { leafId: leaf.id, targetId: "" };
    const tr = document.createElement("tr");

    const nameTd = document.createElement("td");
    nameTd.innerHTML = `${leaf.label}<div class="leaf-id">${leaf.id}</div>`;

    const typeTd = document.createElement("td");
    typeTd.innerHTML = `<span class="type-chip">${leaf.leaf.sourceType}</span>`;

    const targetTd = document.createElement("td");
    const select = document.createElement("select");
    select.innerHTML = `<option value="">（未映射）</option>` +
      state.view.targets.map((t) =>
        `<option value="${t.id}" ${t.id === binding.targetId ? "selected" : ""}>${t.label} · ${t.type}${t.required ? " *" : ""}</option>`
      ).join("");
    select.addEventListener("change", () => {
      binding.targetId = select.value;
      const existing = state.draft.find((b) => b.leafId === leaf.id);
      if (existing) existing.targetId = select.value;
      else state.draft.push({ leafId: leaf.id, targetId: select.value });
      void refreshPreviewLive();
    });
    targetTd.appendChild(select);

    const statusTd = document.createElement("td");
    const conflicts = conflictKindsFor(leaf.id, binding.targetId);
    if (conflicts.length === 0 && binding.targetId) {
      statusTd.innerHTML = `<span class="badge ok">正常</span>`;
    } else if (!binding.targetId) {
      statusTd.innerHTML = `<span class="badge bad">未映射</span>`;
    } else {
      statusTd.innerHTML = conflicts.map((c) =>
        `<span class="badge bad">${KIND_LABEL[c.kind] || c.kind}</span>`).join(" ");
    }

    tr.append(nameTd, typeTd, targetTd, statusTd);
    body.appendChild(tr);
  });
  const canApply = state.report ? state.report.canApply : false;
  $("#applyBtn").disabled = !canApply;
}

// 选择变化后即时预览（不改变已确认状态）。
async function refreshPreviewLive() {
  try {
    state.report = await api("/api/mappings/preview", {
      method: "POST",
      body: { bindings: state.draft },
    });
    renderConflicts();
    renderAffected(state.report.affectedFields);
    renderMapping();
  } catch (err) {
    toast("预览失败：" + err.message, true);
  }
}

// ---------- 渲染：冲突台（三类分开展示） ----------

function renderConflicts() {
  const report = state.report;
  $("#cntAll").textContent = report.conflicts.length;
  $("#cntDup").textContent = report.summary.duplicateTargets;
  $("#cntMiss").textContent = report.summary.missingFields;
  $("#cntType").textContent = report.summary.typeConflicts;

  document.querySelectorAll(".conflict-tabs .tab").forEach((tab) => {
    tab.classList.toggle("active", tab.dataset.kind === state.activeKind);
  });

  const list = $("#conflictList");
  const items = report.conflicts.filter((c) =>
    state.activeKind === "all" || c.kind === state.activeKind);
  list.innerHTML = "";
  if (items.length === 0) {
    list.innerHTML = `<li class="empty">当前没有该类冲突，可以批量应用。</li>`;
    return;
  }
  items.forEach((c) => {
    const li = document.createElement("li");
    li.className = `conflict-item kind-${c.kind}`;
    li.innerHTML =
      `<span class="conflict-kind">${KIND_LABEL[c.kind] || c.kind}</span>${c.message}` +
      (c.leafIds && c.leafIds.length ? `<div class="leaf-id">涉及字段：${c.leafIds.join(", ")}</div>` : "") +
      (c.expected ? `<div class="leaf-id">期望类型：${c.expected}，实际：${c.actual}</div>` : "");
    list.appendChild(li);
  });
}

function renderAffected(fields) {
  const body = $("#affectedBody");
  body.innerHTML = "";
  if (!fields || fields.length === 0) {
    body.innerHTML = `<tr><td colspan="5" class="empty">暂无受影响字段</td></tr>`;
    return;
  }
  fields.forEach((f) => {
    const tr = document.createElement("tr");
    tr.innerHTML =
      `<td>${f.leafLabel || "（缺失）"} <span class="leaf-id">${f.leafId || f.targetId}</span></td>` +
      `<td>${f.groupPath || "-"}</td>` +
      `<td>${f.targetLabel || "未映射"}</td>` +
      `<td>${f.sourceType || "-"} → ${f.targetType || "-"}</td>` +
      `<td><span class="badge ${f.compatible ? "ok" : "bad"}">${f.compatible ? "兼容" : "不兼容/缺失"}</span></td>`;
    body.appendChild(tr);
  });
}

// ---------- 渲染：只读历史 + 接口桩请求记录 ----------

function renderHistory(history) {
  const list = $("#historyList");
  list.innerHTML = "";
  if (!history.length) {
    list.innerHTML = `<li class="empty">暂无应用历史</li>`;
    return;
  }
  history.forEach((h) => {
    const li = document.createElement("li");
    li.innerHTML =
      `<div>#${h.id} 来源：<strong>${h.source}</strong> · 入口：${h.entryId}</div>` +
      `<div class="history-meta">${h.appliedAt} ｜ 映射 ${h.bindingKeys.length} 条 ｜ 冲突 ${h.conflictCnt} ｜ ` +
      `${h.undoable ? '<span class="badge ok">可撤销</span>' : '<span class="badge bad">已撤销</span>'}</div>` +
      `<div class="leaf-id">${h.bindingKeys.join("，")}</div>`;
    list.appendChild(li);
  });
}

async function refreshHistoryAndRequests() {
  const [hist, reqs] = await Promise.all([
    api("/api/history"),
    api("/api/requests"),
  ]);
  renderHistory(hist.entries || []);
  const list = $("#requestList");
  list.innerHTML = "";
  (reqs.requests || []).slice().reverse().forEach((r) => {
    const li = document.createElement("li");
    li.className = r.hasError ? "req-error" : "";
    li.textContent =
      `#${r.seq} ${r.at} ${r.method} ${r.path} [${r.source}/${r.entryId}] ` +
      `→ ${r.status}${r.reason ? " 原因：" + r.reason : ""}`;
    list.appendChild(li);
  });
}

function renderAll() {
  renderTree();
  renderMapping();
  renderConflicts();
  renderAffected(state.report ? state.report.affectedFields : []);
  void refreshHistoryAndRequests();
}

// ---------- 动作 ----------

async function onPreview() {
  try {
    state.report = await api("/api/mappings/preview", {
      method: "POST",
      body: { bindings: state.draft },
    });
    renderConflicts();
    renderAffected(state.report.affectedFields);
    renderMapping();
    toast(state.report.canApply
      ? `预览通过，受影响字段 ${state.report.affectedFields.length} 个，可批量应用`
      : `预览发现 ${state.report.conflicts.length} 个冲突，已列在受影响字段中`);
  } catch (err) {
    toast("预览异常：" + err.message, true);
  }
}

async function onApply() {
  try {
    const view = await api("/api/mappings/apply", {
      method: "POST",
      body: { bindings: state.draft },
    });
    consumeView(view);
    await refreshHistoryAndRequests();
    toast("批量应用成功，已生成可撤销快照");
  } catch (err) {
    if (err.status === 409 && err.payload && err.payload.report) {
      state.report = err.payload.report;
      renderConflicts();
      renderAffected(state.report.affectedFields);
      renderMapping();
    }
    toast("应用被阻止：" + err.message, true);
    await refreshHistoryAndRequests();
  }
}

async function onUndo() {
  try {
    const view = await api("/api/mappings/undo", { method: "POST" });
    consumeView(view);
    await refreshHistoryAndRequests();
    toast("已撤销：恢复原表头位置与映射");
  } catch (err) {
    toast("撤销失败：" + err.message, true);
  }
}

async function onReset() {
  // 内存态服务，刷新页面即回到本次会话的初始演示数据。
  window.location.reload();
}

function bindEvents() {
  $("#entryId").textContent = entryId;
  $("#entrySource").addEventListener("change", () => {
    toast("后续请求来源标记为：" + currentSource());
  });
  $("#previewBtn").addEventListener("click", () => void onPreview());
  $("#applyBtn").addEventListener("click", () => void onApply());
  $("#undoBtn").addEventListener("click", () => void onUndo());
  $("#resetBtn").addEventListener("click", () => void onReset());
  document.querySelectorAll(".conflict-tabs .tab").forEach((tab) => {
    tab.addEventListener("click", () => {
      state.activeKind = tab.dataset.kind;
      renderConflicts();
    });
  });
  $("#openSecondEntry").addEventListener("click", () => {
    window.open(window.location.pathname + "?source=" + currentSource(), "_blank");
  });
}

bindEvents();
loadState().catch((err) => toast("初始化失败：" + err.message, true));
