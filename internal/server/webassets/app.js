import { api } from "/api.js";
import { sampleProject, legacyProject, uid } from "/data.js";
import { GraphView } from "/graph.js";
import {
  renderStateForm,
  renderTransitionForm,
  renderAnalysis,
  renderChangedKeys,
  renderMapping,
  renderScenarioVars,
  renderTrace,
} from "/ui.js";

const state = {
  sessionId: null,
  project: null,
  analysis: null,
  unmapped: [],
  selected: { kind: null, id: null },
  scenario: { variables: {}, events: [] },
  lastTrace: null,
  opLog: [],
};

const svg = document.querySelector("#canvas");
const graph = new GraphView(svg, {
  onSelect: selectElement,
  onMove: persistProject,
});

const refs = {
  sessionTag: document.querySelector("#sessionTag"),
  analysisBox: document.querySelector("#analysisBox"),
  changedKeys: document.querySelector("#changedKeys"),
  mappingBox: document.querySelector("#mappingBox"),
  editorForm: document.querySelector("#editorForm"),
  scenarioVars: document.querySelector("#scenarioVars"),
  scenarioEvents: document.querySelector("#scenarioEvents"),
  tracePath: document.querySelector("#tracePath"),
  toast: document.querySelector("#toast"),
};

let toastTimer = null;
function toast(message, kind = "") {
  refs.toast.textContent = message;
  refs.toast.className = `toast ${kind}`;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => refs.toast.classList.add("hidden"), 3200);
}

async function boot() {
  bindToolbar();
  await createSession(sampleProject());
  syncScenarioFromProject();
  renderAll();
}

async function createSession(project) {
  const data = await api.createSession(project);
  state.sessionId = data.sessionId;
  state.project = data.project;
  state.analysis = data.analysis;
  state.unmapped = [];
  state.selected = { kind: null, id: null };
  state.lastTrace = null;
  refs.sessionTag.textContent = `会话 ${state.sessionId.slice(0, 8)}`;
  graph.clearHighlights();
}

async function persistProject() {
  const data = await api.updateProject(state.sessionId, state.project);
  state.analysis = data.analysis;
  renderAnalysisPanel();
}

function selectElement(kind, id) {
  state.selected = { kind, id };
  graph.select(kind, id);
  renderEditorForm();
}

function renderAll() {
  graph.setProject(state.project);
  renderAnalysisPanel();
  renderMappingPanel();
  renderEditorForm();
  renderScenarioPanel();
  renderTrace(refs.tracePath, state.lastTrace);
}

function renderAnalysisPanel() {
  renderAnalysis(refs.analysisBox, state.analysis);
  renderChangedKeys(refs.changedKeys, state.analysis ? state.analysis.changedKeys : []);
}

function renderMappingPanel() {
  renderMapping(refs.mappingBox, state.unmapped, state.project, resolveMapping);
}

function renderEditorForm() {
  const { kind, id } = state.selected;
  if (kind === "state") {
    const target = state.project.states.find((s) => s.id === id);
    if (target) {
      renderStateForm(refs.editorForm, target, state.project);
      bindStateForm(target);
      return;
    }
  }
  if (kind === "transition") {
    const target = state.project.transitions.find((t) => t.id === id);
    if (target) {
      renderTransitionForm(refs.editorForm, target, state.project);
      bindTransitionForm(target);
      return;
    }
  }
  refs.editorForm.innerHTML = `<p class="muted">在画布中选择一个状态或转移进行编辑。</p>`;
}

function renderScenarioPanel() {
  renderScenarioVars(refs.scenarioVars, state.project, state.scenario.variables, (name, value) => {
    state.scenario.variables[name] = value;
  });
  refs.scenarioEvents.value = state.scenario.events.join(", ");
}

function syncScenarioFromProject() {
  const vars = {};
  for (const v of state.project.variables || []) {
    vars[v.id] = v.value;
  }
  state.scenario = { variables: vars, events: ["submit", "result", "submit", "result"] };
}

function bindStateForm(target) {
  document.querySelector("#f-save").addEventListener("click", async () => {
    target.label = document.querySelector("#f-label").value;
    target.x = Number(document.querySelector("#f-x").value) || target.x;
    target.y = Number(document.querySelector("#f-y").value) || target.y;
    target.final = document.querySelector("#f-final").checked;
    if (document.querySelector("#f-initial").checked) {
      state.project.initialState = target.id;
    }
    await persistProject();
    renderAll();
    toast("状态已保存", "success");
  });
  document.querySelector("#f-delete").addEventListener("click", async () => {
    state.project.states = state.project.states.filter((s) => s.id !== target.id);
    state.project.transitions = state.project.transitions.filter(
      (t) => t.source !== target.id && t.target !== target.id);
    state.selected = { kind: null, id: null };
    await persistProject();
    renderAll();
  });
}

function bindTransitionForm(target) {
  document.querySelector("#f-save").addEventListener("click", async () => {
    target.source = document.querySelector("#f-source").value;
    target.target = document.querySelector("#f-target").value;
    target.event = document.querySelector("#f-event").value.trim();
    target.guard = document.querySelector("#f-guard").value.trim();
    target.priority = Number(document.querySelector("#f-priority").value) || 0;
    target.isDefault = document.querySelector("#f-default").checked || target.event === "";
    target.actions = Array.from(document.querySelector("#f-actions").selectedOptions).map((o) => o.value);
    await persistProject();
    renderAll();
    toast("转移已保存", "success");
  });
  document.querySelector("#f-delete").addEventListener("click", async () => {
    state.project.transitions = state.project.transitions.filter((t) => t.id !== target.id);
    state.selected = { kind: null, id: null };
    await persistProject();
    renderAll();
  });
}

async function runSimulation() {
  state.scenario.events = refs.scenarioEvents.value
    .split(",").map((s) => s.trim()).filter(Boolean);
  const scenario = {
    id: "live",
    name: "live",
    variables: state.scenario.variables,
    events: state.scenario.events,
  };
  // Clear any previous highlight first so changed variables cannot leave
  // stale hits on the canvas.
  graph.clearHighlights();
  renderTrace(refs.tracePath, null);
  try {
    const trace = await api.simulate(state.sessionId, scenario);
    state.lastTrace = trace;
    graph.applyTrace(trace);
    renderTrace(refs.tracePath, trace);
    toast(trace.ok ? "模拟完成，完整路径已展示" : "模拟完成（含错误，见路径详情）", trace.ok ? "success" : "error");
  } catch (err) {
    toast(`模拟失败：${err.message}`, "error");
  }
}

async function resolveMapping(legacyId, target) {
  try {
    const data = await api.mapAction(state.sessionId, legacyId, target);
    state.project = data.project;
    state.analysis = data.analysis;
    state.unmapped = data.unmappedActions;
    renderAll();
    toast(target ? `已映射到 ${target}` : "已移除未知动作引用", "success");
  } catch (err) {
    toast(`映射失败：${err.message}`, "error");
  }
}

async function publish() {
  try {
    const data = await api.publish(state.sessionId);
    state.analysis = data.analysis;
    renderAnalysisPanel();
    toast("发布成功", "success");
  } catch (err) {
    if (err.data) {
      if (err.data.analysis) state.analysis = err.data.analysis;
      state.unmapped = err.data.unmappedActions || state.unmapped;
      renderAll();
    }
    toast(`发布被阻止：${err.data?.reason || err.message}`, "error");
  }
}

async function importLegacy() {
  try {
    const data = await api.importLegacy(state.sessionId, legacyProject());
    state.project = data.import.project;
    state.unmapped = data.import.unmappedActions;
    state.analysis = data.analysis;
    state.lastTrace = null;
    graph.clearHighlights();
    state.opLog.push({ type: "importLegacy", path: "project", data: null });
    syncScenarioFromProject();
    renderAll();
    toast(`已从 v${data.import.migratedFrom} 导入，${state.unmapped.length} 个未知动作进入待映射区`, "success");
  } catch (err) {
    toast(`导入失败：${err.message}`, "error");
  }
}

// Replay demonstrates targeted recomputation: the ops only touch variables,
// so states/transitions analysis regions are reported as skipped.
async function replay() {
  const ops = [
    {
      type: "upsertVariable",
      path: "variables",
      data: { id: "tries", type: "number", value: 7 },
    },
  ];
  try {
    const data = await api.replay(state.sessionId, ops);
    state.project = data.project;
    state.analysis = data.analysis;
    state.opLog.push(...ops);
    renderAll();
    toast(`重放 ${data.appliedOps} 个操作；重算：${data.changedKeys.join(", ") || "无"}；跳过：${data.skippedKeys.join(", ")}`, "success");
  } catch (err) {
    toast(`重放失败：${err.message}`, "error");
  }
}

async function addState() {
  const stateNode = {
    id: uid("state"), label: "新状态",
    x: 120 + Math.random() * 200, y: 120 + Math.random() * 160, final: false,
  };
  state.project.states.push(stateNode);
  await persistProject();
  renderAll();
  selectElement("state", stateNode.id);
}

async function addTransition() {
  if (state.project.states.length < 1) {
    toast("请先创建状态", "error");
    return;
  }
  const first = state.project.states[0].id;
  const transition = {
    id: uid("tr"), source: first, target: first, event: "event",
    guard: "", priority: 1, actions: [], isDefault: false,
  };
  state.project.transitions.push(transition);
  await persistProject();
  renderAll();
  selectElement("transition", transition.id);
}

async function addAction() {
  state.project.actions.push({
    id: uid("act"), label: "新动作", kind: "assign",
    target: state.project.variables[0]?.id || "value", expr: "0",
  });
  await persistProject();
  renderAll();
  toast("动作已添加，可在转移中选择", "success");
}

async function addVariable() {
  state.project.variables.push({ id: uid("var"), type: "number", value: 0 });
  await persistProject();
  renderAll();
}

function bindToolbar() {
  document.querySelector("#btnNew").addEventListener("click", async () => {
    await createSession(sampleProject());
    syncScenarioFromProject();
    renderAll();
    toast("已新建隔离会话", "success");
  });
  document.querySelector("#btnSample").addEventListener("click", async () => {
    await createSession(sampleProject());
    syncScenarioFromProject();
    renderAll();
  });
  document.querySelector("#btnImport").addEventListener("click", importLegacy);
  document.querySelector("#btnReplay").addEventListener("click", replay);
  document.querySelector("#btnPublish").addEventListener("click", publish);
  document.querySelector("#btnAddState").addEventListener("click", addState);
  document.querySelector("#btnAddTransition").addEventListener("click", addTransition);
  document.querySelector("#btnAddAction").addEventListener("click", addAction);
  document.querySelector("#btnAddVariable").addEventListener("click", addVariable);
  document.querySelector("#btnRun").addEventListener("click", runSimulation);
  document.querySelector("#btnRerun").addEventListener("click", runSimulation);
  document.querySelector("#btnClearTrace").addEventListener("click", () => {
    state.lastTrace = null;
    graph.clearHighlights();
    renderTrace(refs.tracePath, null);
  });
  svg.addEventListener("click", () => {
    state.selected = { kind: null, id: null };
    graph.clearSelection();
    renderEditorForm();
  });
}

boot().catch((err) => toast(`初始化失败：${err.message}`, "error"));
