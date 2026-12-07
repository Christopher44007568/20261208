const state = {
  scenarios: [],
  preview: null,
  undoToken: null,
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await resp.json();
  if (!resp.ok) throw new Error(data.error || data.message || resp.statusText);
  return data;
}

function scopeParams() {
  return {
    object: $("#object").value.trim(),
    filter: $("#filter").value.trim(),
  };
}

// ---------- 场景切换 ----------

async function loadScenarios() {
  const data = await api("/api/scenarios");
  state.scenarios = data.scenarios;
  const select = $("#scenario");
  select.innerHTML = "";
  for (const s of data.scenarios) {
    const opt = document.createElement("option");
    opt.value = s.id;
    opt.textContent = s.label;
    opt.selected = s.id === data.active;
    select.appendChild(opt);
  }
  updateScenarioDesc();
}

function updateScenarioDesc() {
  const cur = state.scenarios.find((s) => s.id === $("#scenario").value);
  $("#scenario-desc").textContent = cur ? cur.description : "";
}

$("#scenario").addEventListener("change", async (e) => {
  await api("/api/scenario", { method: "POST", body: JSON.stringify({ id: e.target.value }) });
  updateScenarioDesc();
});

$("#reset-fixtures").addEventListener("click", async () => {
  await api("/api/fixtures/reset", { method: "POST", body: "{}" });
  state.undoToken = null;
  $("#undo").disabled = true;
  await refreshSavedResults();
  alert("语言文件与模板已重置为初始数据");
});

// ---------- 重命名对编辑 ----------

function addPairRow(oldKey = "", newKey = "") {
  const tr = document.createElement("tr");
  tr.innerHTML = `
    <td><input class="old-key" value="${oldKey}" placeholder="checkout.submit"></td>
    <td><input class="new-key" value="${newKey}" placeholder="checkout.placeOrder"></td>
    <td><button type="button" class="remove-pair">删除</button></td>`;
  tr.querySelector(".remove-pair").addEventListener("click", () => tr.remove());
  $("#pairs-table tbody").appendChild(tr);
}

$("#add-pair").addEventListener("click", () => addPairRow());

function collectPairs() {
  return [...document.querySelectorAll("#pairs-table tbody tr")].map((tr) => ({
    oldKey: tr.querySelector(".old-key").value.trim(),
    newKey: tr.querySelector(".new-key").value.trim(),
  }));
}

$("#load-mock").addEventListener("click", async () => {
  // 模拟模式：后端按当前场景重复返回同一测试请求。
  const data = await api("/api/rename/preview?mock=1", {
    method: "POST",
    body: JSON.stringify(scopeParams()),
  });
  $("#pairs-table tbody").innerHTML = "";
  for (const p of data.pairs) addPairRow(p.oldKey, p.newKey);
  renderPreview(data);
});

// ---------- 已保存结果 ----------

async function refreshSavedResults() {
  const { object, filter } = scopeParams();
  const data = await api(`/api/results?object=${encodeURIComponent(object)}&filter=${encodeURIComponent(filter)}`);
  const box = $("#saved-results");
  if (!data.results || data.results.length === 0) {
    box.textContent = "当前对象/筛选条件下暂无已保存结果";
    box.className = "muted";
    return;
  }
  box.className = "";
  box.innerHTML = "";
  for (const r of data.results) {
    const div = document.createElement("div");
    div.className = "result-item";
    const files = (r.updated || []).length;
    div.textContent = `[${r.savedAt}] ${r.action === "undo" ? "撤销" : "重命名"}：${r.message}（涉及 ${files} 个文件）`;
    box.appendChild(div);
  }
}

$("#object").addEventListener("change", refreshSavedResults);
$("#filter").addEventListener("change", refreshSavedResults);

// ---------- 预览 ----------

$("#preview").addEventListener("click", async () => {
  const body = { ...scopeParams(), pairs: collectPairs() };
  const data = await api("/api/rename/preview", { method: "POST", body: JSON.stringify(body) });
  renderPreview(data);
});

const STATUS_LABEL = { ok: "正常", conflict: "冲突键", duplicate: "重复键", missing: "遗漏引用" };

function renderPreview(data) {
  state.preview = data;
  state.undoToken = null;
  $("#undo").disabled = true;
  $("#apply-result").innerHTML = "";
  $("#preview-panel").hidden = false;

  const summary = $("#preview-summary");
  summary.innerHTML = "";
  const counts = [
    ["冲突键", data.conflicts, "conflict"],
    ["重复键", data.duplicates, "duplicate"],
    ["遗漏引用", data.missing, "missing"],
  ];
  for (const [label, keys, cls] of counts) {
    const div = document.createElement("div");
    div.innerHTML = `<span class="tag ${cls}">${label} ${keys.length}</span>` +
      (keys.length ? keys.map((k) => `<code>${k}</code>`).join(" ") : '<span class="muted">无</span>');
    summary.appendChild(div);
  }

  const box = $("#preview-pairs");
  box.innerHTML = "";
  for (const p of data.pairs) {
    const card = document.createElement("div");
    card.className = "pair-card";
    const locales = (p.locales || [])
      .map((l) => `<li><code>${l.file}</code> → “${l.value}”</li>`).join("");
    const refs = (p.references || [])
      .map((r) => `<li><code>${r.file}:${r.line}</code> ${escapeHtml(r.snippet)}</li>`).join("");
    card.innerHTML = `
      <h3>${p.oldKey} → ${p.newKey} <span class="tag ${p.status}">${STATUS_LABEL[p.status]}</span></h3>
      ${p.detail ? `<div class="muted">${p.detail}</div>` : ""}
      <div>语言文件（${(p.locales || []).length}）：</div><ul>${locales || "<li class='muted'>无</li>"}</ul>
      <div>模板引用（${(p.references || []).length}）：</div><ul>${refs || "<li class='muted'>无</li>"}</ul>`;
    if (p.status === "conflict") {
      const label = document.createElement("label");
      label.className = "confirm-item";
      label.innerHTML = `<input type="checkbox" class="conflict-confirm" data-key="${p.oldKey}"> 确认将 ${p.oldKey} 重命名为已存在的 ${p.newKey}`;
      card.appendChild(label);
    }
    box.appendChild(card);
  }
}

function escapeHtml(s) {
  return s.replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
}

// ---------- 执行 / 撤销 ----------

$("#apply").addEventListener("click", async () => {
  if (!state.preview) return;
  const confirmed = [...document.querySelectorAll(".conflict-confirm:checked")]
    .map((cb) => cb.dataset.key);
  const body = { ...scopeParams(), pairs: collectPairs(), confirmed };
  const data = await api("/api/rename/apply", { method: "POST", body: JSON.stringify(body) });
  const box = $("#apply-result");
  box.innerHTML = "";
  const banner = document.createElement("div");
  banner.className = "banner " + (data.applied ? "success" : "error");
  banner.textContent = data.message;
  box.appendChild(banner);
  if (data.applied && data.undoToken) {
    state.undoToken = data.undoToken;
    $("#undo").disabled = false;
  }
  await refreshSavedResults();
});

$("#undo").addEventListener("click", async () => {
  if (!state.undoToken) return;
  const body = { ...scopeParams(), token: state.undoToken };
  const data = await api("/api/rename/undo", { method: "POST", body: JSON.stringify(body) });
  const banner = document.createElement("div");
  banner.className = "banner " + (data.restored ? "success" : "error");
  banner.textContent = data.message;
  $("#apply-result").appendChild(banner);
  state.undoToken = null;
  $("#undo").disabled = true;
  await refreshSavedResults();
});

// ---------- 启动 ----------

(async function init() {
  addPairRow();
  await loadScenarios();
  await refreshSavedResults();
})();
