"use strict";

async function loadSample() {
  newClientRequestId();
  const data = await apiGet("/api/sample");
  state.graph = data.graph;
  state.variables = data.variables;
  state.session = null;
  state.trace = null;
  state.breakpoints = {};
  state.taskAlive = false;
  $("graphMeta").textContent =
    `${state.graph.name} · 版本 v${state.graph.version} · ${state.graph.description}`;
  renderVarsEditor();
  renderGraph();
  renderTaskMeta();
  renderTrace();
  renderResult();
  updateButtons();
}

async function handleStart() {
  try {
    newClientRequestId();
    const data = await api("/api/debug/start", {
      variables: state.variables,
      breakpoints: state.breakpoints,
    });
    applySessionData(data);
    showToast("调试任务已发起，任务编号 " + data.session.id);
  } catch (err) {
    showToast("发起调试失败: " + err.message, "error");
  }
}

async function handleStep() {
  try {
    const data = await api("/api/debug/step", { taskId: state.session.id });
    applySessionData(data);
  } catch (err) {
    handleTaskError(err);
  }
}

async function handleResume() {
  try {
    const data = await api("/api/debug/resume", { taskId: state.session.id });
    applySessionData(data);
  } catch (err) {
    handleTaskError(err);
  }
}

async function handleReplay() {
  clearHighlights();
  showToast("旧版本高亮已清除，正在用修改变量重新生成路径…", "warn");
  try {
    const data = await api("/api/debug/replay", {
      taskId: state.session.id,
      variables: state.variables,
    });
    applySessionData(data);
    showToast("重放完成，已生成新的节点路径");
  } catch (err) {
    handleTaskError(err);
  }
}

async function handleCancel() {
  if (!state.session) return;
  try {
    await api("/api/debug/cancel", { taskId: state.session.id });
    state.taskAlive = false;
    state.session.status = "canceled";
    state.session.pausedNodeId = "";
    state.trace = null;
    renderTaskMeta();
    updateButtons();
    renderGraph();
    renderTrace();
    renderResult();
    showToast("任务已取消，该任务编号不能再继续使用", "warn");
  } catch (err) {
    handleTaskError(err);
  }
}

async function handleBumpVersion() {
  const oldId = state.session ? state.session.id : null;
  try {
    newClientRequestId();
    const data = await api("/api/version/bump", {});
    state.graph = data.graph;
    state.variables = state.graph.vars;
    state.session = null;
    state.trace = null;
    state.breakpoints = {};
    state.taskAlive = false;
    $("graphMeta").textContent =
      `${state.graph.name} · 版本 v${state.graph.version}（规则已变化）`;
    renderVarsEditor();
    renderTaskMeta();
    updateButtons();
    renderGraph();
    renderTrace();
    renderResult();
    showToast(`规则版本已变化，旧任务编号 ${oldId ?? "-"} 已失效，请重新发起调试`, "warn");
  } catch (err) {
    showToast("版本切换失败: " + err.message, "error");
  }
}

async function toggleBreakpoint(nodeId) {
  if (!state.taskAlive || !state.session) {
    showToast("请先发起调试任务，再切换断点", "warn");
    return;
  }
  const enabled = !state.breakpoints[nodeId];
  try {
    const data = await api("/api/debug/breakpoint", {
      taskId: state.session.id,
      nodeId,
      enabled,
    });
    state.breakpoints = { ...data.session.breakpoints };
    renderTaskMeta();
    renderGraph();
  } catch (err) {
    handleTaskError(err);
  }
}

function handleTaskError(err) {
  if (err.code === "STALE_VERSION" || err.code === "TASK_CANCELED" ||
      err.code === "TASK_NOT_FOUND") {
    state.taskAlive = false;
    if (state.session) state.session.status = "canceled";
    state.trace = null;
    renderTaskMeta();
    updateButtons();
    renderGraph();
    renderTrace();
    renderResult();
  }
  showToast(err.message, "error");
}

function bindEvents() {
  $("btnStart").addEventListener("click", handleStart);
  $("btnStep").addEventListener("click", handleStep);
  $("btnResume").addEventListener("click", handleResume);
  $("btnReplay").addEventListener("click", handleReplay);
  $("btnCancel").addEventListener("click", handleCancel);
  $("btnBumpVersion").addEventListener("click", handleBumpVersion);
}

window.addEventListener("DOMContentLoaded", async () => {
  bindEvents();
  try {
    await loadSample();
  } catch (err) {
    showToast("加载规则图失败: " + err.message, "error");
  }
});
