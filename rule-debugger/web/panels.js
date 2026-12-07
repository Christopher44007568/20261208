"use strict";

function renderVarsEditor() {
  const box = $("varsEditor");
  box.replaceChildren();
  Object.entries(state.variables).forEach(([name, value]) => {
    const row = document.createElement("div");
    row.className = "var-row";
    const label = document.createElement("label");
    label.textContent = name;

    let input;
    if (typeof value === "boolean") {
      input = document.createElement("select");
      ["true", "false"].forEach((opt) => {
        const option = document.createElement("option");
        option.value = opt;
        option.textContent = opt;
        if (String(value) === opt) option.selected = true;
        input.appendChild(option);
      });
      input.addEventListener("change", () => {
        state.variables[name] = input.value === "true";
      });
    } else {
      input = document.createElement("input");
      input.type = "number";
      input.value = value;
      input.addEventListener("change", () => {
        const parsed = Number(input.value);
        if (Number.isNaN(parsed)) {
          showToast("变量必须是数字", "error");
          input.value = state.variables[name];
          return;
        }
        state.variables[name] = parsed;
      });
    }
    row.append(label, input);
    box.appendChild(row);
  });
}

function renderTrace() {
  const list = $("traceList");
  list.replaceChildren();
  if (!state.trace) {
    const li = document.createElement("li");
    li.textContent = "发起调试后显示逐节点轨迹";
    list.appendChild(li);
    return;
  }
  const currentId = state.session ? state.session.pausedNodeId : "";
  state.trace.steps.forEach((step) => {
    const li = document.createElement("li");
    if (step.nodeId === currentId) {
      const tag = document.createElement("span");
      tag.className = "tag tag-current";
      tag.textContent = "当前";
      li.appendChild(tag);
    }
    li.appendChild(document.createTextNode(`${step.index + 1}. ${step.label}`));
    if (step.condition) {
      const tag = document.createElement("span");
      tag.className = "tag " + (step.matched ? "tag-true" : "tag-false");
      tag.textContent = step.matched ? "条件命中" : "条件未命中";
      li.appendChild(document.createElement("br"));
      li.appendChild(tag);
      li.appendChild(document.createTextNode(` ${step.condition}`));
    }
    if (step.resultValue) {
      li.appendChild(document.createElement("br"));
      li.appendChild(document.createTextNode(`结果值: ${step.resultValue}`));
    }
    list.appendChild(li);
  });
}

function renderResult() {
  const box = $("resultBox");
  box.replaceChildren();
  if (!state.trace || !state.trace.resultNodeId) {
    box.textContent = "暂无结果";
    return;
  }
  const node = nodeById(state.trace.resultNodeId);
  const line1 = document.createElement("div");
  line1.textContent = "命中结果节点: " + (node ? node.label : state.trace.resultNodeId);
  const line2 = document.createElement("div");
  line2.className = "value";
  line2.textContent = state.trace.resultLabel + " = " + state.trace.resultValue;
  const line3 = document.createElement("div");
  line3.style.color = "var(--muted)";
  line3.style.fontSize = "12px";
  line3.textContent = "路径节点数: " + state.trace.steps.length +
    " · 重放次数: " + (state.session ? state.session.replayCount : 0);
  box.append(line1, line2, line3);
}

function renderTaskMeta() {
  const meta = $("taskMeta");
  if (!state.session) {
    meta.textContent = "尚未发起调试任务";
    return;
  }
  const s = state.session;
  meta.innerHTML =
    `<strong>任务编号:</strong> ${s.id}<br>` +
    `<strong>绑定版本:</strong> v${s.graphVersion}<br>` +
    `<strong>状态:</strong> ${statusText(s.status)}<br>` +
    `<strong>暂停节点:</strong> ${s.pausedNodeId || "无"}<br>` +
    `<strong>断点:</strong> ${Object.keys(state.breakpoints).join(", ") || "无"}`;
}

function statusText(status) {
  const map = {
    running: "运行中",
    paused: "已暂停",
    finished: "已完成",
    canceled: "已取消",
  };
  return map[status] || status;
}

function updateButtons() {
  const alive = state.taskAlive && state.session && state.session.status !== "canceled";
  const finished = state.session && state.session.status === "finished";
  $("btnStart").disabled = false;
  $("btnStep").disabled = !alive || finished;
  $("btnResume").disabled = !alive || finished;
  $("btnReplay").disabled = !alive;
  $("btnCancel").disabled = !alive;
}

function applySessionData(data) {
  state.session = data.session;
  if (data.trace) state.trace = data.trace;
  if (state.session && state.session.breakpoints) {
    state.breakpoints = { ...state.session.breakpoints };
  }
  state.taskAlive = state.session.status !== "canceled";
  renderTaskMeta();
  updateButtons();
  renderGraph();
  renderTrace();
  renderResult();
}
