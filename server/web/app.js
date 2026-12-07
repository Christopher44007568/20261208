"use strict";

// 与 Go 后端 Rules 保持一致的规则镜像，用于前端规则下拉框展示。
const RULES = [
  { id: "trim_whitespace", name: "去除首尾空格" },
  { id: "normalize_number", name: "金额数值化" },
  { id: "fix_email", name: "修复邮箱格式" },
  { id: "lowercase", name: "统一为小写" },
  { id: "uppercase", name: "统一为大写" },
  { id: "abs_number", name: "负数转正数" },
  { id: "normalize_phone", name: "手机号去格式符" },
];

const STATUS_TEXT = {
  open: "待处理",
  repaired: "已修复",
  failed: "失败",
  cancelled: "已取消",
};

const state = {
  scenarios: [],
  currentKey: "",
  data: null,
  selectedRecordIds: new Set(),
  filterText: "",
  statusFilter: "all",
  editing: {}, // `${recordId}:${field}` => 当前输入值
  suggesting: new Set(),
  evidenceCache: loadEvidenceCache(),
};

const $ = (id) => document.getElementById(id);

// 修复依据在服务端持久化之外，再做一份本地缓存，保证网络异常时也能查看。
function evidenceCacheKey(key) {
  return `repair-evidence:${key}`;
}

function loadEvidenceCache() {
  try {
    return JSON.parse(localStorage.getItem("repair-evidence-index") || "{}");
  } catch {
    return {};
  }
}

function mergeEvidenceCache(key, evidence) {
  const known = new Set((state.evidenceCache[key] || []).map((item) => item.id));
  const merged = [...(state.evidenceCache[key] || [])];
  for (const item of evidence) {
    if (!known.has(item.id)) merged.push(item);
  }
  state.evidenceCache[key] = merged;
  localStorage.setItem("repair-evidence-index", JSON.stringify(state.evidenceCache));
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (response.status === 204) return null;
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(payload.error || `请求失败 (${response.status})`);
    error.code = payload.code;
    error.status = response.status;
    throw error;
  }
  return payload;
}

// 本地联调：建议接口先收到 504 超时，再自动重试一次。
async function suggestWithRetry(anomalyId) {
  const body = JSON.stringify({ anomalyId });
  try {
    return await api(`/api/scenarios/${state.currentKey}/suggest`, {
      method: "POST",
      body,
    });
  } catch (error) {
    if (error.code !== "UPSTREAM_TIMEOUT") throw error;
    toast("首次请求超时，正在自动重试…", "error");
    return await api(`/api/scenarios/${state.currentKey}/suggest`, {
      method: "POST",
      body,
    });
  }
}

function toast(message, kind = "") {
  const element = $("toast");
  element.textContent = message;
  element.className = `toast${kind ? ` toast-${kind}` : ""}`;
  element.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => {
    element.hidden = true;
  }, 3200);
}

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[char]));
}

async function loadScenarios() {
  const payload = await api("/api/scenarios");
  state.scenarios = payload.scenarios;
  const select = $("scenarioSelect");
  select.innerHTML = state.scenarios
    .map((item) => `<option value="${escapeHTML(item.key)}">${escapeHTML(item.title)}</option>`)
    .join("");
  const remembered = localStorage.getItem("repair-scenario");
  state.currentKey = state.scenarios.some((item) => item.key === remembered)
    ? remembered
    : state.scenarios[0].key;
  select.value = state.currentKey;
}

async function loadScenarioData() {
  state.data = await api(`/api/scenarios/${state.currentKey}/records`);
  mergeEvidenceCache(state.currentKey, state.data.evidence || []);
  // 选中集合只保留仍存在的记录；筛选变化不会清空选择。
  const validIds = new Set(state.data.records.map((record) => record.id));
  state.selectedRecordIds = new Set(
    [...state.selectedRecordIds].filter((id) => validIds.has(id)),
  );
  render();
}

async function loadFaults() {
  const faults = await api(`/api/scenarios/${state.currentKey}/faults`);
  $("faultTimeout").checked = !!faults.timeoutFirstSuggestion;
  $("faultTimeoutPending").value = (faults.timeoutPending || []).join(", ");
  $("faultApplyIds").value = (faults.failApplyAnomalyIds || []).join(", ");
  $("faultCommitIds").value = (faults.failCommitRecordIds || []).join(", ");
}

function recordMatchesFilter(record) {
  const keyword = state.filterText.trim().toLowerCase();
  if (state.statusFilter !== "all") {
    const hasStatus = record.anomalies.some((item) => item.status === state.statusFilter);
    if (!hasStatus) return false;
  }
  if (!keyword) return true;
  const haystack = [
    record.id,
    record.name,
    ...Object.values(record.fields).map((field) => field.value),
    ...record.anomalies.map((item) => `${item.field} ${item.anomalyType} ${item.message}`),
  ].join(" ").toLowerCase();
  return haystack.includes(keyword);
}

function visibleRecords() {
  return state.data.records.filter(recordMatchesFilter);
}

function render() {
  renderTable();
  renderEvidence();
  renderSelectionInfo();
}

function renderTable() {
  const table = $("dataTable");
  const columns = state.data.columns;
  const head = table.querySelector("thead");
  const body = table.querySelector("tbody");
  head.innerHTML = `
    <tr>
      <th style="width:36px"><input type="checkbox" id="selectAllCheckbox" /></th>
      <th>记录</th>
      ${columns.map((col) => `<th>${escapeHTML(col)}</th>`).join("")}
      <th style="min-width:320px">异常与修复</th>
    </tr>`;

  const records = visibleRecords();
  $("emptyHint").hidden = records.length > 0;
  body.innerHTML = records.map((record) => renderRow(record, columns)).join("");

  const selectAll = $("selectAllCheckbox");
  const allSelected = records.length > 0 &&
    records.every((record) => state.selectedRecordIds.has(record.id));
  selectAll.checked = allSelected;
  selectAll.addEventListener("change", () => {
    for (const record of records) {
      if (selectAll.checked) state.selectedRecordIds.add(record.id);
      else state.selectedRecordIds.delete(record.id);
    }
    renderSelectionInfo();
    syncRowCheckboxes(records);
  });
  bindRowEvents(records);
}

function renderRow(record, columns) {
  const selected = state.selectedRecordIds.has(record.id);
  return `
    <tr class="${selected ? "row-selected" : ""}" data-record-id="${escapeHTML(record.id)}">
      <td>
        <input type="checkbox" class="row-checkbox" data-record-id="${escapeHTML(record.id)}"
          ${selected ? "checked" : ""} />
      </td>
      <td>
        <strong>${escapeHTML(record.name)}</strong>
        <div class="muted">${escapeHTML(record.id)}</div>
        ${record.submitOk ? '<div class="submit-ok">✓ 已提交成功</div>' : ""}
      </td>
      ${columns.map((col) => `<td>${renderFieldCell(record, col)}</td>`).join("")}
      <td>${renderAnomalyCell(record)}</td>
    </tr>`;
}

function renderFieldCell(record, fieldName) {
  const field = record.fields[fieldName];
  const editKey = `${record.id}:${fieldName}`;
  const editing = Object.prototype.hasOwnProperty.call(state.editing, editKey);
  const value = editing ? state.editing[editKey] : field.value;
  return `
    <div class="cell-field">
      ${editing
        ? `<input class="field-input" data-edit-key="${escapeHTML(editKey)}"
             value="${escapeHTML(value)}" />
           <div class="anomaly-actions">
             <button class="btn btn-mini btn-primary" data-action="save-edit"
               data-record="${escapeHTML(record.id)}" data-field="${escapeHTML(fieldName)}">保存</button>
             <button class="btn btn-mini btn-outline" data-action="cancel-edit"
               data-edit-key="${escapeHTML(editKey)}">取消</button>
           </div>`
        : `<span class="current-value">${escapeHTML(field.value)}</span>
           <div class="field-meta">
             <span class="version-tag">v${field.version}</span>
             <button class="btn btn-mini btn-outline" data-action="start-edit"
               data-record="${escapeHTML(record.id)}" data-field="${escapeHTML(fieldName)}">
               逐条修改
             </button>
           </div>`}
    </div>`;
}

function renderAnomalyCell(record) {
  if (record.anomalies.length === 0) {
    return '<span class="muted">无异常</span>';
  }
  return record.anomalies
    .map((anomaly) => renderAnomalyCard(record, anomaly))
    .join("");
}

function renderAnomalyCard(record, anomaly) {
  const suggestion = anomaly.suggestion;
  const loading = state.suggesting.has(anomaly.id);
  return `
    <div class="anomaly-card status-${anomaly.status}" data-anomaly-id="${escapeHTML(anomaly.id)}">
      <div class="anomaly-top">
        <strong>${escapeHTML(anomaly.field)} · ${escapeHTML(anomaly.anomalyType)}</strong>
        <span class="chip chip-${anomaly.status}">${STATUS_TEXT[anomaly.status] || anomaly.status}</span>
      </div>
      <p class="anomaly-message">${escapeHTML(anomaly.message)}</p>
      ${anomaly.failureReason ? `<p class="failure-text">失败原因：${escapeHTML(anomaly.failureReason)}</p>` : ""}
      ${loading ? '<p class="retry-hint">正在请求修复建议（首次可能超时重试）…</p>' : ""}
      ${suggestion ? renderSuggestion(record, anomaly, suggestion) : ""}
      <div class="anomaly-actions">
        ${!suggestion && !loading
          ? `<button class="btn btn-mini btn-primary" data-action="suggest"
               data-anomaly="${escapeHTML(anomaly.id)}">获取修复建议</button>`
          : ""}
        ${suggestion && !suggestion.applied
          ? `<button class="btn btn-mini btn-primary" data-action="apply-one"
               data-anomaly="${escapeHTML(anomaly.id)}">套用此建议</button>`
          : ""}
        ${suggestion && suggestion.applied
          ? `<button class="btn btn-mini btn-outline" data-action="rollback"
               data-anomaly="${escapeHTML(anomaly.id)}">回退上一建议</button>`
          : ""}
        ${anomaly.status === "failed"
          ? `<button class="btn btn-mini btn-danger-outline" data-action="cancel"
               data-anomaly="${escapeHTML(anomaly.id)}">取消处理（保留状态）</button>`
          : ""}
      </div>
    </div>`;
}

function renderSuggestion(record, anomaly, suggestion) {
  const ruleName = RULES.find((rule) => rule.id === suggestion.ruleID)?.name || suggestion.ruleID;
  const stale = suggestion.stale || suggestion.fieldVersion !== record.fields[anomaly.field].version;
  return `
    <div class="suggestion-box ${stale ? "stale" : ""}">
      <div class="suggestion-row">
        <strong>建议规则：</strong>${escapeHTML(ruleName)}
        <span class="version-tag">绑定字段版本 v${suggestion.fieldVersion}</span>
        ${stale ? '<span class="chip chip-stale">版本已过期</span>' : ""}
      </div>
      <div class="suggestion-row">
        <span class="old-value">${escapeHTML(suggestion.originalValue)}</span>
        <span>→</span>
        <strong>${escapeHTML(suggestion.suggestedValue)}</strong>
      </div>
      <div class="suggestion-row muted">${escapeHTML(suggestion.reason)}</div>
      ${stale ? '<div class="retry-hint">字段已被修改，请重新获取建议</div>' : ""}
    </div>`;
}

function syncRowCheckboxes(records) {
  for (const record of records) {
    const checkbox = document.querySelector(
      `.row-checkbox[data-record-id="${CSS.escape(record.id)}"]`,
    );
    if (checkbox) checkbox.checked = state.selectedRecordIds.has(record.id);
  }
}

function renderSelectionInfo() {
  const count = state.selectedRecordIds.size;
  $("selectionInfo").textContent = count === 0
    ? "未选择记录（批量操作只影响已选记录）"
    : `已选择 ${count} 条记录`;
}

function renderEvidence() {
  const serverEvidence = state.data?.evidence || [];
  mergeEvidenceCache(state.currentKey, serverEvidence);
  const evidence = [...(state.evidenceCache[state.currentKey] || [])]
    .sort((a, b) => new Date(b.at) - new Date(a.at));
  $("evidenceCount").textContent = `${evidence.length} 条`;
  $("evidenceList").innerHTML = evidence.length === 0
    ? '<p class="muted">暂无修复依据</p>'
    : evidence.map(renderEvidenceItem).join("");
}

function renderEvidenceItem(item) {
  const time = new Date(item.at).toLocaleString("zh-CN", { hour12: false });
  const actionText = {
    suggested: "生成建议",
    applied: "套用修复",
    manual: "人工修改",
    rollback: "回退",
    failed: "处理失败",
    cancelled: "取消处理",
  }[item.action] || item.action;
  return `
    <div class="evidence-item">
      <div class="evidence-head">
        <span class="evidence-action ${item.action}">${actionText}</span>
        <span class="muted">${escapeHTML(time)}</span>
      </div>
      <div><strong>${escapeHTML(item.recordID)} · ${escapeHTML(item.field)}</strong>
        ${item.ruleID ? `<span class="version-tag">${escapeHTML(item.ruleID)}</span>` : ""}
      </div>
      <div class="evidence-values">
        ${item.fromValue !== undefined ? `<span class="old-value">${escapeHTML(item.fromValue)}</span> → ` : ""}
        <strong>${escapeHTML(item.toValue ?? "")}</strong>
      </div>
      ${item.reason ? `<div class="evidence-reason muted">${escapeHTML(item.reason)}</div>` : ""}
    </div>`;
}

function selectedAnomalies() {
  const ids = state.selectedRecordIds;
  const anomalies = [];
  for (const record of state.data.records) {
    if (!ids.has(record.id)) continue;
    for (const anomaly of record.anomalies) {
      if (anomaly.status === "open" || anomaly.status === "failed") {
        anomalies.push(anomaly);
      }
    }
  }
  return anomalies;
}

function bindRowEvents(records) {
  document.querySelectorAll(".row-checkbox").forEach((checkbox) => {
    checkbox.addEventListener("change", () => {
      const id = checkbox.dataset.recordId;
      if (checkbox.checked) state.selectedRecordIds.add(id);
      else state.selectedRecordIds.delete(id);
      const row = document.querySelector(`tr[data-record-id="${CSS.escape(id)}"]`);
      row?.classList.toggle("row-selected", checkbox.checked);
      renderSelectionInfo();
    });
  });

  document.querySelectorAll(".field-input").forEach((input) => {
    input.addEventListener("input", () => {
      state.editing[input.dataset.editKey] = input.value;
    });
  });

  document.querySelectorAll("[data-action]").forEach((button) => {
    button.addEventListener("click", () => handleAction(button));
  });
}

async function handleAction(button) {
  const action = button.dataset.action;
  try {
    switch (action) {
      case "start-edit":
        state.editing[`${button.dataset.record}:${button.dataset.field}`] =
          state.data.records.find((r) => r.id === button.dataset.record)
            .fields[button.dataset.field].value;
        render();
        break;
      case "cancel-edit":
        delete state.editing[button.dataset.editKey];
        render();
        break;
      case "save-edit":
        await saveEdit(button.dataset.record, button.dataset.field);
        break;
      case "suggest":
        await requestSuggestion(button.dataset.anomaly);
        break;
      case "apply-one":
        await applyBatch([{ anomalyId: button.dataset.anomaly, ruleId: $("ruleSelect").value }]);
        break;
      case "rollback":
        await rollback(button.dataset.anomaly);
        break;
      case "cancel":
        await cancelAnomaly(button.dataset.anomaly);
        break;
      default:
        break;
    }
  } catch (error) {
    toast(error.message, "error");
  }
}

async function saveEdit(recordId, fieldName) {
  const key = `${recordId}:${fieldName}`;
  const value = state.editing[key] ?? "";
  await api(`/api/scenarios/${state.currentKey}/records/${recordId}/fields/${fieldName}`, {
    method: "PUT",
    body: JSON.stringify({ value }),
  });
  delete state.editing[key];
  toast("人工修改已保存，字段版本已递增", "success");
  await loadScenarioData();
}

async function requestSuggestion(anomalyId) {
  state.suggesting.add(anomalyId);
  render();
  try {
    await suggestWithRetry(anomalyId);
    toast("修复建议已生成，并与字段版本绑定", "success");
  } finally {
    state.suggesting.delete(anomalyId);
  }
  await loadScenarioData();
}

async function applyBatch(items) {
  if (items.length === 0) {
    toast("没有可套用的选中异常项", "error");
    return;
  }
  const payload = await api(`/api/scenarios/${state.currentKey}/apply`, {
    method: "POST",
    body: JSON.stringify({ items }),
  });
  const failed = payload.results.filter((item) => !item.ok);
  const succeeded = payload.results.length - failed.length;
  if (failed.length === 0) {
    toast(`已成功套用 ${succeeded} 项修复`, "success");
  } else {
    toast(`成功 ${succeeded} 项，失败 ${failed.length} 项：${failed[0].error}`, "error");
  }
  await loadScenarioData();
}

async function rollback(anomalyId) {
  await api(`/api/scenarios/${state.currentKey}/rollback`, {
    method: "POST",
    body: JSON.stringify({ anomalyId }),
  });
  toast("已回退到上一建议，原值已恢复", "success");
  await loadScenarioData();
}

async function cancelAnomaly(anomalyId) {
  await api(`/api/scenarios/${state.currentKey}/cancel`, {
    method: "POST",
    body: JSON.stringify({ anomalyId }),
  });
  toast("已取消处理，对象状态与修复依据均保留", "success");
  await loadScenarioData();
}

async function commitSelected() {
  const recordIds = [...state.selectedRecordIds];
  if (recordIds.length === 0) {
    toast("请先勾选要提交的记录", "error");
    return;
  }
  const payload = await api(`/api/scenarios/${state.currentKey}/commit`, {
    method: "POST",
    body: JSON.stringify({ recordIds }),
  });
  const failed = payload.results.filter((item) => !item.ok);
  if (failed.length === 0) {
    toast(`全部 ${payload.results.length} 条记录提交成功`, "success");
  } else {
    const detail = failed.map((item) => `${item.recordID}: ${item.error}`).join("；");
    toast(`部分失败：成功项已保留，失败原因 - ${detail}`, "error");
  }
  await loadScenarioData();
}

function parseIdList(value) {
  return value.split(",").map((item) => item.trim()).filter(Boolean);
}

async function saveFaults() {
  const faults = {
    timeoutFirstSuggestion: $("faultTimeout").checked,
    timeoutPending: parseIdList($("faultTimeoutPending").value),
    failApplyAnomalyIds: parseIdList($("faultApplyIds").value),
    failCommitRecordIds: parseIdList($("faultCommitIds").value),
  };
  await api(`/api/scenarios/${state.currentKey}/faults`, {
    method: "PUT",
    body: JSON.stringify(faults),
  });
  toast("故障注入配置已保存", "success");
}

function populateRuleSelect() {
  $("ruleSelect").innerHTML =
    '<option value="">按异常类型自动匹配规则</option>' +
    RULES.map((rule) => `<option value="${rule.id}">${rule.name}</option>`).join("");
}

function bindGlobalEvents() {
  $("scenarioSelect").addEventListener("change", async (event) => {
    state.currentKey = event.target.value;
    localStorage.setItem("repair-scenario", state.currentKey);
    state.selectedRecordIds.clear();
    await switchScenario();
  });
  $("filterInput").addEventListener("input", (event) => {
    state.filterText = event.target.value;
    renderTable();
  });
  $("statusFilter").addEventListener("change", (event) => {
    state.statusFilter = event.target.value;
    renderTable();
  });
  $("applySelectedBtn").addEventListener("click", () => {
    const ruleId = $("ruleSelect").value;
    const items = selectedAnomalies().map((anomaly) => ({ anomalyId: anomaly.id, ruleId }));
    applyBatch(items).catch((error) => toast(error.message, "error"));
  });
  $("commitSelectedBtn").addEventListener("click", () => {
    commitSelected().catch((error) => toast(error.message, "error"));
  });
  $("saveFaultsBtn").addEventListener("click", () => {
    saveFaults().catch((error) => toast(error.message, "error"));
  });
  $("resetBtn").addEventListener("click", async () => {
    await api(`/api/scenarios/${state.currentKey}/reset`, { method: "POST" });
    state.selectedRecordIds.clear();
    toast("场景已重置为初始种子数据", "success");
    await switchScenario();
  });
}

async function switchScenario() {
  await Promise.all([loadScenarioData(), loadFaults()]);
}

async function init() {
  populateRuleSelect();
  bindGlobalEvents();
  await loadScenarios();
  await switchScenario();
}

init().catch((error) => toast(`初始化失败：${error.message}`, "error"));
