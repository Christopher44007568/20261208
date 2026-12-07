"use strict";

// ---------- 状态 ----------
const DATASET_ID = "dataset-local";
const state = {
  nodes: [],          // {id, label, x, y}
  edges: [],          // {id, label, source, target} —— 批注按稳定 id 绑定，与端点无关
  annotations: {},    // 服务端批注：id -> annotation
  selected: null,     // {type: "node"|"edge", id}
  identity: null,     // 当前任务身份；页面恢复可见后必须换新
  identityStale: true,
  pendingOps: [],
  lastFailedTask: null,
  filterText: "",
  edgeDraft: null,    // 添加连线的起点
};

const svg = document.getElementById("canvas");
const SVGNS = "http://www.w3.org/2000/svg";
const uid = (p) => `${p}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 7)}`;

// ---------- 任务身份 ----------
// 页面恢复可见后，旧身份即视为过期：重新执行数据关系注释前必须换新身份。
async function refreshIdentity(reason) {
  const res = await fetch("/api/identity", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ reason }),
  });
  const ident = await res.json();
  state.identity = ident.value;
  state.identityStale = false;
  setStatus(`任务身份已更新（${reason}）`);
}

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") {
    // 不沿用可能过期的任务身份
    state.identityStale = true;
    state.identity = null;
    setStatus("页面恢复可见：任务身份已作废，下次提交前将重新获取");
  }
});

async function ensureIdentity() {
  if (state.identityStale || !state.identity) {
    await refreshIdentity("提交前刷新");
  }
}

// ---------- API ----------
async function api(path, opts = {}) {
  const res = await fetch(path, opts);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.body = body;
    throw err;
  }
  return body;
}

async function loadAnnotations() {
  const data = await api("/api/annotations");
  state.annotations = {};
  for (const a of data.annotations || []) state.annotations[a.id] = a;
  renderAnnotationPanel();
  renderInvalidArea();
  renderCanvas();
}

async function syncLiveObjects() {
  // 只有真实删除才同步；筛选永不调用此接口，底层数据不受影响。
  const keys = [
    ...state.nodes.map((n) => `node:${n.id}`),
    ...state.edges.map((e) => `edge:${e.id}`),
  ];
  await api("/api/graph/sync", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ liveObjects: keys }),
  });
}

function setStatus(msg, isError = false) {
  const el = document.getElementById("taskStatus");
  el.textContent = msg;
  el.classList.toggle("error", isError);
}

// ---------- 任务提交与失败重试 ----------
async function submitTask(ops) {
  await ensureIdentity();
  const task = {
    taskId: uid("task"),
    identity: state.identity,
    datasetId: DATASET_ID,
    ops,
  };
  try {
    const saved = await api("/api/tasks", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(task),
    });
    handleTaskResult(saved);
  } catch (err) {
    if (err.status === 409) {
      // 身份过期：换新身份后自动重试一次
      await refreshIdentity("409 过期身份");
      task.identity = state.identity;
      const saved = await api("/api/tasks", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(task),
      });
      handleTaskResult(saved);
    } else {
      setStatus(`任务提交失败：${err.message}`, true);
    }
  }
}

function handleTaskResult(task) {
  if (task.status === "done") {
    state.lastFailedTask = null;
    document.getElementById("retryBtn").hidden = true;
    setStatus(`任务 ${task.taskId} 完成（${task.ops.length} 个操作）`);
  } else {
    state.lastFailedTask = task;
    document.getElementById("retryBtn").hidden = false;
    setStatus(
      `任务 ${task.taskId} ${task.status === "partial" ? "部分失败" : "失败"}，` +
      `${task.failedOps.length} 个操作待重试`, true);
  }
  loadAnnotations();
}

async function retryFailedTask() {
  if (!state.lastFailedTask) return;
  await ensureIdentity(); // 重试同样必须使用新身份，不沿用过期身份
  try {
    const task = await api(`/api/tasks/${state.lastFailedTask.taskId}/retry`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ identity: state.identity }),
    });
    handleTaskResult(task);
  } catch (err) {
    setStatus(`重试失败：${err.message}`, true);
  }
}

// ---------- 画布渲染 ----------
function el(tag, attrs = {}, parent = svg) {
  const node = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs)) node.setAttribute(k, v);
  parent.appendChild(node);
  return node;
}

function nodeById(id) { return state.nodes.find((n) => n.id === id); }

function annotationFor(type, id) {
  return Object.values(state.annotations).find(
    (a) => a.targetType === type && a.targetId === id && !a.orphaned);
}

function matchesFilter(label) {
  if (!state.filterText) return true;
  return label.toLowerCase().includes(state.filterText.toLowerCase());
}

function renderCanvas() {
  svg.innerHTML = "";
  const defs = el("defs");
  const marker = el("marker", {
    id: "arrow", viewBox: "0 0 10 10", refX: 9, refY: 5,
    markerWidth: 7, markerHeight: 7, orient: "auto-start-reverse",
  }, defs);
  el("path", { d: "M 0 0 L 10 5 L 0 10 z", fill: "#7b8794" }, marker);

  // 连线
  for (const e of state.edges) {
    const src = nodeById(e.source);
    const dst = nodeById(e.target);
    if (!src || !dst) continue;
    const visible = matchesFilter(src.label) && matchesFilter(dst.label);
    const g = el("g", {
      class: `edge${isSelected("edge", e.id) ? " selected" : ""}${visible ? "" : " hidden-by-filter"}`,
      "data-id": e.id,
    });
    el("line", {
      x1: src.x, y1: src.y, x2: dst.x, y2: dst.y, "marker-end": "url(#arrow)",
    }, g);
    const mx = (src.x + dst.x) / 2;
    const my = (src.y + dst.y) / 2;
    const label = el("text", { x: mx, y: my - 6, "text-anchor": "middle" }, g);
    label.textContent = e.label;
    if (annotationFor("edge", e.id)) drawBadge(g, mx + 30, my - 14);
    g.addEventListener("click", (ev) => {
      ev.stopPropagation();
      select("edge", e.id);
    });
    // 选中连线时显示端点手柄，可拖动改接；批注仍绑定原连线 id，不复制来源
    if (isSelected("edge", e.id)) {
      for (const end of ["source", "target"]) {
        const p = end === "source" ? src : dst;
        const h = el("circle", { class: "edge-handle", cx: p.x, cy: p.y, r: 7 }, g);
        h.addEventListener("pointerdown", (ev) => startReconnect(ev, e.id, end));
      }
    }
  }

  // 节点
  for (const n of state.nodes) {
    const g = el("g", {
      class: `node${isSelected("node", n.id) ? " selected" : ""}${matchesFilter(n.label) ? "" : " hidden-by-filter"}`,
      "data-id": n.id,
    });
    el("rect", { x: n.x - 60, y: n.y - 22, width: 120, height: 44 }, g);
    const t = el("text", { x: n.x, y: n.y + 4, "text-anchor": "middle" }, g);
    t.textContent = n.label;
    if (annotationFor("node", n.id)) drawBadge(g, n.x + 48, n.y - 26);
    g.addEventListener("pointerdown", (ev) => startDragNode(ev, n.id));
    g.addEventListener("click", (ev) => {
      ev.stopPropagation();
      if (state.edgeDraft) {
        finishEdgeDraft(n.id);
      } else {
        select("node", n.id);
      }
    });
  }
}

function drawBadge(g, x, y) {
  el("circle", { class: "badge", cx: x, cy: y, r: 8 }, g);
  const t = el("text", { class: "badge-text", x, y: y + 3, "text-anchor": "middle" }, g);
  t.textContent = "注";
}

function isSelected(type, id) {
  return state.selected && state.selected.type === type && state.selected.id === id;
}

function select(type, id) {
  state.selected = type ? { type, id } : null;
  document.getElementById("deleteBtn").disabled = !state.selected;
  document.getElementById("saveAnnotBtn").disabled = !state.selected;
  renderCanvas();
  renderAnnotationPanel();
}

// ---------- 交互：拖动 / 改接 / 删除 / 筛选 ----------
function svgPoint(ev) {
  const pt = svg.createSVGPoint();
  pt.x = ev.clientX;
  pt.y = ev.clientY;
  return pt.matrixTransform(svg.getScreenCTM().inverse());
}

function startDragNode(ev, id) {
  ev.preventDefault();
  const n = nodeById(id);
  const start = svgPoint(ev);
  const orig = { x: n.x, y: n.y };
  const move = (e2) => {
    const p = svgPoint(e2);
    n.x = orig.x + p.x - start.x;
    n.y = orig.y + p.y - start.y;
    renderCanvas();
  };
  const up = () => {
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}

// 改接连线端点：只更新该连线自身的 source/target。
// 批注绑定在连线的稳定 id 上，因此改接不会从别的连线复制批注来源。
function startReconnect(ev, edgeId, end) {
  ev.preventDefault();
  ev.stopPropagation();
  const edge = state.edges.find((e) => e.id === edgeId);
  const move = (e2) => {
    const p = svgPoint(e2);
    const hit = state.nodes.find(
      (n) => Math.abs(n.x - p.x) < 60 && Math.abs(n.y - p.y) < 30);
    svg.style.cursor = hit ? "copy" : "crosshair";
    if (hit) edge[end] = hit.id;
    renderCanvas();
  };
  const up = () => {
    svg.style.cursor = "";
    window.removeEventListener("pointermove", move);
    window.removeEventListener("pointerup", up);
    renderCanvas();
  };
  window.addEventListener("pointermove", move);
  window.addEventListener("pointerup", up);
}

async function deleteSelected() {
  if (!state.selected) return;
  const { type, id } = state.selected;
  if (type === "node") {
    state.nodes = state.nodes.filter((n) => n.id !== id);
    state.edges = state.edges.filter((e) => e.source !== id && e.target !== id);
  } else {
    state.edges = state.edges.filter((e) => e.id !== id);
  }
  state.selected = null;
  document.getElementById("deleteBtn").disabled = true;
  document.getElementById("saveAnnotBtn").disabled = true;
  // 删除对象：其批注进入失效区（服务端标记 orphaned），底层批注数据保留
  await submitTask([{ opId: uid("op"), type: "deleteObject", targetType: type, targetId: id }]);
  await syncLiveObjects();
  await loadAnnotations();
  renderCanvas();
  renderAnnotationPanel();
}

function applyFilter(text) {
  // 筛选只切换 CSS 隐藏，绝不触碰 state.nodes/edges 或服务端数据；
  // 恢复筛选时选择状态与批注位置自然保持。
  state.filterText = text.trim();
  renderCanvas();
}

function addNodeAt(x, y) {
  const n = { id: uid("node"), label: `节点 ${state.nodes.length + 1}`, x, y };
  state.nodes.push(n);
  syncLiveObjects();
  renderCanvas();
  return n;
}

function startEdgeDraft() {
  if (!state.selected || state.selected.type !== "node") {
    setStatus("请先选中一个节点作为连线起点", true);
    return;
  }
  state.edgeDraft = state.selected.id;
  setStatus("连线模式：点击目标节点完成连线");
}

function finishEdgeDraft(targetId) {
  const source = state.edgeDraft;
  state.edgeDraft = null;
  if (!source || source === targetId) return;
  state.edges.push({
    id: uid("edge"),
    label: "关系",
    source,
    target: targetId,
  });
  syncLiveObjects();
  renderCanvas();
}

// ---------- 批注面板 ----------
function renderAnnotationPanel() {
  const info = document.getElementById("selInfo");
  const comment = document.getElementById("commentBox");
  const statusSel = document.getElementById("statusSel");
  const evList = document.getElementById("evidenceList");
  evList.innerHTML = "";
  if (!state.selected) {
    info.textContent = "未选中对象";
    comment.value = "";
    return;
  }
  const { type, id } = state.selected;
  const obj = type === "node" ? nodeById(id) : state.edges.find((e) => e.id === id);
  info.textContent = `${type === "node" ? "节点" : "连线"}：${obj ? obj.label : id}（${id}）`;
  const ann = annotationFor(type, id);
  comment.value = ann ? ann.comment : "";
  statusSel.value = ann ? ann.status : "open";
  for (const ev of (ann ? ann.evidence || [] : [])) {
    addEvidenceRow(ev);
  }
}

function addEvidenceRow(ev) {
  const evList = document.getElementById("evidenceList");
  const div = document.createElement("div");
  div.className = "evidence-item";
  const link = document.createElement("a");
  link.href = ev.uri;
  link.textContent = ev.title || ev.uri;
  link.target = "_blank";
  const del = document.createElement("span");
  del.className = "del";
  del.textContent = "✕";
  del.onclick = () => div.remove();
  div.append(link, del);
  div.dataset.title = ev.title;
  div.dataset.uri = ev.uri;
  evList.appendChild(div);
}

async function saveAnnotation() {
  if (!state.selected) return;
  const { type, id } = state.selected;
  const existing = annotationFor(type, id);
  const evidence = [...document.querySelectorAll("#evidenceList .evidence-item")]
    .map((d) => ({ title: d.dataset.title, uri: d.dataset.uri }));
  const ann = {
    id: existing ? existing.id : "",
    datasetId: DATASET_ID,
    targetType: type,
    targetId: id, // 稳定对象身份：与位置、端点无关
    comment: document.getElementById("commentBox").value,
    status: document.getElementById("statusSel").value,
    evidence,
  };
  await submitTask([{ opId: uid("op"), type: "upsertAnnotation", annotation: ann }]);
}

// ---------- 失效区 ----------
function renderInvalidArea() {
  const list = document.getElementById("invalidList");
  list.innerHTML = "";
  const orphaned = Object.values(state.annotations).filter((a) => a.orphaned);
  for (const a of orphaned) {
    const li = document.createElement("li");
    li.textContent =
      `[${a.targetType === "node" ? "节点" : "连线"} ${a.targetId}] ` +
      `${a.comment || "(无内容)"} —— 原对象已删除`;
    list.appendChild(li);
  }
  if (!orphaned.length) {
    const li = document.createElement("li");
    li.textContent = "（空）";
    list.appendChild(li);
  }
}

// ---------- 导入 / 导出 / 回放 ----------
function exportData() {
  const payload = {
    datasetId: DATASET_ID,
    graph: { nodes: state.nodes, edges: state.edges },
    annotations: Object.values(state.annotations),
  };
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "annotations-export.json";
  a.click();
  URL.revokeObjectURL(a.href);
}

async function importData(file) {
  const payload = JSON.parse(await file.text());
  // 恢复未完成内容前先核对原归属：datasetId 不匹配的记录会被服务端隔离
  const report = await api("/api/import", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      datasetId: DATASET_ID,
      annotations: payload.annotations || [],
    }),
  });
  if (payload.graph) {
    state.nodes = payload.graph.nodes || [];
    state.edges = payload.graph.edges || [];
    await syncLiveObjects();
  }
  await loadAnnotations();
  renderCanvas();
  setStatus(
    `导入完成：恢复 ${report.restored} 条，隔离 ${report.quarantined} 条（归属不符），跳过 ${report.skipped} 条`);
}

async function replayLog() {
  const res = await api("/api/replay", { method: "POST" });
  await loadAnnotations();
  setStatus(`回放完成：${res.tasksReplayed} 个任务，${res.opsApplied} 个操作，${res.annotations} 条批注`);
}

// ---------- 事件绑定与初始化 ----------
function bindEvents() {
  document.getElementById("filterInput").addEventListener("input", (e) => applyFilter(e.target.value));
  document.getElementById("addNodeBtn").onclick = () => addNodeAt(200 + Math.random() * 300, 150 + Math.random() * 200);
  document.getElementById("addEdgeBtn").onclick = startEdgeDraft;
  document.getElementById("deleteBtn").onclick = deleteSelected;
  document.getElementById("saveAnnotBtn").onclick = saveAnnotation;
  document.getElementById("retryBtn").onclick = retryFailedTask;
  document.getElementById("replayBtn").onclick = replayLog;
  document.getElementById("exportBtn").onclick = exportData;
  document.getElementById("importInput").addEventListener("change", (e) => {
    if (e.target.files[0]) importData(e.target.files[0]);
    e.target.value = "";
  });
  document.getElementById("evAddBtn").onclick = () => {
    const title = document.getElementById("evTitle").value.trim();
    const uri = document.getElementById("evUri").value.trim();
    if (!title && !uri) return;
    addEvidenceRow({ title, uri });
    document.getElementById("evTitle").value = "";
    document.getElementById("evUri").value = "";
  };
  svg.addEventListener("click", () => {
    state.edgeDraft = null;
    select(null);
  });
  svg.addEventListener("dblclick", (e) => {
    const p = svgPoint(e);
    addNodeAt(p.x, p.y);
  });
}

async function init() {
  bindEvents();
  await refreshIdentity("页面加载");
  // 初始示例数据
  const a = { id: uid("node"), label: "用户表", x: 220, y: 160 };
  const b = { id: uid("node"), label: "订单表", x: 480, y: 260 };
  state.nodes.push(a, b);
  state.edges.push({ id: uid("edge"), label: "下单", source: a.id, target: b.id });
  await syncLiveObjects();
  await loadAnnotations();
  renderCanvas();
}

init().catch((e) => setStatus(`初始化失败：${e.message}`, true));
