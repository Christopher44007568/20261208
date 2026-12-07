"use strict";

const state = {
  templates: [],
  currentId: null,
  lastRequestId: null,
};

const el = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const text = await resp.text();
  const data = text ? JSON.parse(text) : {};
  return { ok: resp.ok, status: resp.status, data };
}

function readData() {
  const raw = el("templateData").value.trim();
  if (!raw) return {};
  return JSON.parse(raw);
}

async function loadTemplates(selectId) {
  const { data } = await api("/api/templates");
  state.templates = data.templates || [];
  const list = el("templateList");
  list.innerHTML = "";
  state.templates.forEach((tpl) => {
    const li = document.createElement("li");
    li.textContent = tpl.name;
    li.dataset.id = tpl.id;
    if (tpl.id === state.currentId) li.classList.add("active");
    li.addEventListener("click", () => selectTemplate(tpl.id));
    list.appendChild(li);
  });
  const target = selectId || state.templates[0]?.id;
  if (target && target !== state.currentId) selectTemplate(target);
}

async function selectTemplate(id) {
  const { data } = await api(`/api/templates/${id}`);
  state.currentId = id;
  el("templateName").value = data.name;
  el("templateSource").value = data.source;
  loadTemplates(id);
  clearFeedback();
}

async function createTemplate() {
  const { data } = await api("/api/templates", {
    method: "POST",
    body: JSON.stringify({ name: "新模板", source: "<h1>{{ title }}</h1>" }),
  });
  state.currentId = data.id;
  await loadTemplates(data.id);
}

async function saveTemplate() {
  if (!state.currentId) return;
  await api(`/api/templates/${state.currentId}`, {
    method: "PUT",
    body: JSON.stringify({
      name: el("templateName").value || "未命名模板",
      source: el("templateSource").value,
    }),
  });
  await loadTemplates(state.currentId);
}

function clearFeedback() {
  el("diagnostic").classList.add("hidden");
  el("loopNotice").classList.add("hidden");
  el("renderMeta").textContent = "";
}

async function renderTemplate(isRetry) {
  if (!state.currentId) return;
  clearFeedback();

  let data;
  try {
    data = readData();
  } catch (err) {
    showDiagnostic({ line: 0, col: 0, expr: "", reason: "变量数据不是合法 JSON：" + err.message });
    return;
  }

  const payload = {
    data,
    loopBudget: parseInt(el("loopBudget").value, 10) || 10000,
    failOnce: el("failOnce").checked && !isRetry,
  };
  const headers = {};
  if (isRetry && state.lastRequestId) headers["X-Request-Id"] = state.lastRequestId;

  const resp = await api(`/api/templates/${state.currentId}/render`, {
    method: "POST",
    headers,
    body: JSON.stringify(payload),
  });

  if (resp.status === 503 && resp.data.retryable && !isRetry) {
    state.lastRequestId = resp.data.requestId;
    el("renderMeta").textContent = "首次请求失败，保留原请求身份自动重试…";
    await new Promise((r) => setTimeout(r, 300));
    return renderTemplate(true);
  }

  const result = resp.data;
  if (result.requestId) state.lastRequestId = result.requestId;

  if (result.diagnostics) showDiagnostic(result.diagnostics);
  if (result.loopStopped) showLoopNotice(result.loopStopped);

  // Preview is sandboxed with no allowances: no scripts, no same-origin access.
  const frame = el("preview");
  frame.srcdoc = result.export || "";

  el("renderMeta").textContent =
    `请求 ${result.requestId?.slice(0, 12)}… · 第 ${result.attempt} 次尝试` +
    (result.retried ? "（重试）" : "");

  await loadRecords();
}

function showDiagnostic(diag) {
  const box = el("diagnostic");
  box.classList.remove("hidden");
  const where = diag.line
    ? `第 ${diag.line} 行${diag.col ? ` 第 ${diag.col} 列` : ""}`
    : "数据区";
  const expr = diag.expr ? ` <code>${escapeHtml(diag.expr)}</code>` : "";
  box.innerHTML =
    `<strong>模板${diag.kind === "syntax" ? "语法" : "运行"}错误</strong><br>` +
    `定位：${where}${expr}<br>原因：${escapeHtml(diag.reason || diag.Reason || "")}`;
  if (diag.line) {
    const btn = document.createElement("button");
    btn.textContent = `跳转到第 ${diag.line} 行`;
    btn.addEventListener("click", () => jumpToLine(el("templateSource"), diag.line));
    box.appendChild(btn);
  }
}

function showLoopNotice(loop) {
  const box = el("loopNotice");
  box.classList.remove("hidden");
  box.textContent =
    `循环预算已耗尽：执行 ${loop.iterations} 次后停止（上限 ${loop.budget}）。` +
    `已保留部分输出，源码仍可编辑，修正后仅重渲染当前模板。`;
}

function jumpToLine(textarea, line) {
  const lines = textarea.value.split("\n");
  let pos = 0;
  for (let i = 0; i < line - 1 && i < lines.length; i++) pos += lines[i].length + 1;
  textarea.focus();
  textarea.setSelectionRange(pos, pos + (lines[line - 1]?.length || 0));
}

async function exportTemplate() {
  if (!state.currentId) return;
  let data;
  try {
    data = readData();
  } catch (err) {
    showDiagnostic({ line: 0, col: 0, expr: "", reason: "变量数据不是合法 JSON：" + err.message });
    return;
  }
  const payload = {
    data,
    loopBudget: parseInt(el("loopBudget").value, 10) || 10000,
  };
  const resp = await fetch(`/api/templates/${state.currentId}/export`, {
    method: "GET",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!resp.ok) {
    showDiagnostic({ line: 0, col: 0, expr: "", reason: "导出前渲染失败，请先修正模板。" });
    return;
  }
  const blob = await resp.blob();
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = "preview-export.html";
  a.click();
  URL.revokeObjectURL(url);
}

async function loadRecords() {
  const { data } = await api("/api/records?limit=50");
  const list = el("recordList");
  list.innerHTML = "";
  (data.records || []).forEach((rec) => {
    const li = document.createElement("li");
    const row = document.createElement("div");
    row.className = "rec-row";
    row.innerHTML =
      `<span>${escapeHtml(rec.operation)} · 尝试 ${rec.attempt}</span>` +
      `<span class="badge ${escapeHtml(rec.status)}">${escapeHtml(rec.status)}</span>`;
    li.appendChild(row);
    const meta = document.createElement("div");
    meta.className = "rec-meta";
    meta.textContent = `${rec.requestId.slice(0, 16)}… · ${new Date(rec.createdAt).toLocaleTimeString()}`;
    li.appendChild(meta);
    if (rec.errorMessage) {
      const err = document.createElement("div");
      err.className = "rec-error";
      err.textContent = (rec.line ? `第${rec.line}行 ` : "") + rec.errorMessage;
      li.appendChild(err);
    }
    list.appendChild(li);
  });
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

el("newTemplate").addEventListener("click", createTemplate);
el("saveTemplate").addEventListener("click", saveTemplate);
el("renderTemplate").addEventListener("click", () => renderTemplate(false));
el("exportTemplate").addEventListener("click", exportTemplate);
el("refreshRecords").addEventListener("click", loadRecords);

loadTemplates();
loadRecords();
