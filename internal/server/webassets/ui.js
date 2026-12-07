function field(label, inputHtml) {
  return `<label>${label}</label>${inputHtml}`;
}

function input(id, value) {
  return `<input id="${id}" type="text" value="${escapeHtml(String(value ?? ""))}">`;
}

function checkbox(id, checked) {
  return `<div class="check"><input id="${id}" type="checkbox" ${checked ? "checked" : ""}><label for="${id}" style="margin:0">是</label></div>`;
}

function escapeHtml(value) {
  return value.replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

export function renderStateForm(container, state, project) {
  container.innerHTML = `
    <h3 style="margin:0 0 8px">状态</h3>
    ${field("ID", input("f-id", state.id))}
    ${field("显示名", input("f-label", state.label))}
    ${field("X 坐标", input("f-x", Math.round(state.x)))}
    ${field("Y 坐标", input("f-y", Math.round(state.y)))}
    ${field("终态", checkbox("f-final", state.final))}
    <div class="check"><input id="f-initial" type="checkbox"
      ${project.initialState === state.id ? "checked" : ""}>
      <label for="f-initial" style="margin:0">设为初始状态</label></div>
    <div class="row-actions">
      <button id="f-save" type="button" class="primary">保存</button>
      <button id="f-delete" type="button" class="danger">删除</button>
    </div>`;
}

export function renderTransitionForm(container, transition, project) {
  const stateOptions = project.states
    .map((s) => `<option value="${s.id}" ${s.id === transition.source ? "selected" : ""}>${escapeHtml(s.label || s.id)}</option>`)
    .join("");
  const targetOptions = project.states
    .map((s) => `<option value="${s.id}" ${s.id === transition.target ? "selected" : ""}>${escapeHtml(s.label || s.id)}</option>`)
    .join("");
  const actionOptions = project.actions
    .map((a) => `<option value="${a.id}" ${transition.actions.includes(a.id) ? "selected" : ""}>${escapeHtml(a.label || a.id)}</option>`)
    .join("");
  container.innerHTML = `
    <h3 style="margin:0 0 8px">转移</h3>
    ${field("ID", input("f-id", transition.id))}
    <label>来源状态</label><select id="f-source">${stateOptions}</select>
    <label>目标状态</label><select id="f-target">${targetOptions}</select>
    ${field("事件（留空 = 默认转移）", input("f-event", transition.event))}
    ${field("守卫表达式", input("f-guard", transition.guard))}
    ${field("优先级（数字越大越优先）", input("f-priority", transition.priority))}
    ${field("默认转移", checkbox("f-default", transition.isDefault))}
    <label>动作（可多选）</label>
    <select id="f-actions" multiple size="4">${actionOptions}</select>
    <div class="row-actions">
      <button id="f-save" type="button" class="primary">保存</button>
      <button id="f-delete" type="button" class="danger">删除</button>
    </div>`;
}

export function renderAnalysis(container, analysis) {
  if (!analysis) {
    container.innerHTML = `<p class="muted">尚未分析</p>`;
    return;
  }
  const issues = analysis.issues || [];
  if (issues.length === 0) {
    container.innerHTML = `<div class="issue ok">✓ 无错误，可发布（${analysis.reachability.reachable ? Object.keys(analysis.reachability.reachable).length : 0} 个状态可达）</div>`;
    return;
  }
  container.innerHTML = issues.map((issue) => `
    <div class="issue ${issue.severity}">
      <code>${issue.code}</code> · ${escapeHtml(issue.subject || "-")}<br>
      ${escapeHtml(issue.message)}
    </div>`).join("");
}

export function renderChangedKeys(container, keys) {
  if (!keys || keys.length === 0) {
    container.textContent = "无（命中缓存）";
    return;
  }
  container.innerHTML = keys.map((k) => `<span>${k}</span>`).join("");
}

export function renderMapping(container, unmapped, project, onResolve) {
  if (!unmapped || unmapped.length === 0) {
    container.innerHTML = `<p class="muted">无待处理项</p>`;
    return;
  }
  container.innerHTML = unmapped.map((item) => {
    const options = project.actions
      .map((a) => `<option value="${a.id}">${escapeHtml(a.label || a.id)}</option>`)
      .join("");
    return `
    <div class="mapping-item" data-legacy="${escapeHtml(item.legacyId)}">
      <strong>未知动作：${escapeHtml(item.legacyId)}</strong><br>
      <span class="muted">引用位置：${item.usedBy.map(escapeHtml).join(", ")}</span>
      <select class="map-target">
        <option value="">— 移除引用 —</option>
        ${options}
      </select>
      <button type="button" class="map-apply">应用映射</button>
    </div>`;
  }).join("");
  container.querySelectorAll(".mapping-item").forEach((node) => {
    node.querySelector(".map-apply").addEventListener("click", () => {
      const legacyId = node.dataset.legacy;
      const target = node.querySelector(".map-target").value;
      onResolve(legacyId, target);
    });
  });
}

export function renderScenarioVars(container, project, overrides, onChange) {
  const vars = project.variables || [];
  if (vars.length === 0) {
    container.innerHTML = `<p class="muted">未定义变量</p>`;
    return;
  }
  container.innerHTML = vars.map((v) => {
    const value = overrides[v.id] !== undefined ? overrides[v.id] : v.value;
    return `
    <div class="scenario-var">
      <span>${escapeHtml(v.id)} <em class="muted">(${v.type})</em></span>
      <input data-var="${escapeHtml(v.id)}" type="text" value="${escapeHtml(String(value))}">
    </div>`;
  }).join("");
  container.querySelectorAll("input[data-var]").forEach((inputNode) => {
    inputNode.addEventListener("change", () => {
      const def = project.variables.find((v) => v.id === inputNode.dataset.var);
      onChange(inputNode.dataset.var, coerce(inputNode.value, def ? def.type : "number"));
    });
  });
}

function coerce(raw, type) {
  if (type === "string") return raw;
  if (type === "bool") return raw === "true";
  const asNumber = Number(raw);
  return Number.isNaN(asNumber) ? raw : asNumber;
}

export function renderTrace(container, trace) {
  if (!trace || !trace.steps || trace.steps.length === 0) {
    container.innerHTML = `<li class="muted">尚未运行</li>`;
    return;
  }
  container.innerHTML = trace.steps.map((step) => {
    const guardLines = (step.guardHits || []).map((g) => {
      const cls = g.error ? "guard-no" : g.result ? "guard-ok" : "guard-no";
      const text = g.error ? `错误: ${escapeHtml(g.error)}` : g.result ? "通过" : "不满足";
      return `<span class="${cls}">↦ ${escapeHtml(g.transitionId)} P${g.priority} ${escapeHtml(g.guard || "true")} → ${text}</span>`;
    }).join("<br>");
    const actionLines = (step.actions || []).map((a) =>
      `<span class="muted">⚡ ${escapeHtml(a.actionId)}: ${escapeHtml(a.detail)}${a.error ? ` (${escapeHtml(a.error)})` : ""}</span>`
    ).join("<br>");
    return `
    <li>
      <span class="step-state">#${step.index} ${escapeHtml(step.stateId)}</span>
      <span class="step-meta">
        ${step.event ? `事件 ${escapeHtml(step.event)}` : escapeHtml(step.note || "")}
        ${step.transitionId ? `· 命中 ${escapeHtml(step.transitionId)}${step.isDefault ? "（默认）" : ""}` : ""}
      </span>
      ${guardLines ? `<span class="step-meta">${guardLines}</span>` : ""}
      ${actionLines ? `<span class="step-meta">${actionLines}</span>` : ""}
      <span class="step-meta">变量: ${escapeHtml(JSON.stringify(step.varsAfter))}</span>
    </li>`;
  }).join("");
}
