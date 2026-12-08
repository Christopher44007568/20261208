"use strict";

const $ = (id) => document.getElementById(id);
let lastCells = [];

function esc(v) {
  return String(v == null ? "" : v)
    .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

async function api(method, path, body) {
  const opts = { method, headers: {} };
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    opts.body = JSON.stringify(body);
  }
  const resp = await fetch(path, opts);
  let data = null;
  try { data = await resp.json(); } catch (_) { data = {}; }
  if (!resp.ok) {
    const err = new Error((data.error && data.error.message) || ("HTTP " + resp.status));
    err.status = resp.status;
    err.code = data.error && data.error.code;
    err.details = data.error && data.error.details;
    throw err;
  }
  return data;
}

function flash(text, kind) {
  const box = $("message");
  const div = document.createElement("div");
  div.className = "msg " + (kind || "ok");
  div.textContent = text;
  box.innerHTML = "";
  box.appendChild(div);
  clearTimeout(flash._t);
  flash._t = setTimeout(() => { div.remove(); }, 9000);
}

function tag(cls, text) { return `<span class="tag ${cls}">${esc(text)}</span>`; }

async function loadHealth() {
  try {
    const h = await api("GET", "/api/health");
    const b = $("health-badge");
    b.textContent = h.service + " v" + h.version + " · gen=" + h.gen;
    b.className = "badge ok";
    $("gen-label").textContent = "当前栅栏世代 gen=" + h.gen;
  } catch (e) {
    $("health-badge").textContent = "服务不可达";
    $("health-badge").className = "badge";
  }
}

async function loadRules() {
  const data = await api("GET", "/api/rules");
  $("rules-count").textContent = "(" + data.rules.length + ")";
  $("rules-table").querySelector("tbody").innerHTML = data.rules.map((r) => `
    <tr>
      <td class="mono">${esc(r.id)}<div class="muted">v${r.version}</div></td>
      <td>${tag("", esc(r.operator))}<div class="muted">${esc(r.field || "")}</div></td>
      <td>${r.version}</td>
      <td class="mono">${(r.dependsOn || []).map(esc).join("<br>") || "—"}</td>
      <td>${r.enabled ? tag("on", "启用") : tag("off", "关闭")}</td>
      <td class="row-actions">
        <button data-rule="${esc(r.id)}" data-enabled="${r.enabled ? "1" : "0"}" class="toggle-rule">
          ${r.enabled ? "关闭并增量重算" : "启用并重算"}
        </button>
      </td>
    </tr>`).join("");
  document.querySelectorAll(".toggle-rule").forEach((btn) => {
    btn.onclick = async () => {
      const id = btn.dataset.rule;
      const enabled = btn.dataset.enabled !== "1";
      btn.disabled = true;
      try {
        const res = await api("POST", `/api/rules/${encodeURIComponent(id)}/enabled`, { enabled });
        const rc = res.recompute || {};
        flash(`规则 ${id} 已${enabled ? "启用" : "关闭"}；受影响闭包 [${(rc.affected || []).join(" ")}]，重算 ${rc.recomputedCells} 格，保留 ${rc.preservedCells} 格`, "ok");
        await Promise.all([loadRules(), loadCells(), loadReviews()]);
      } catch (e) { flash("切换失败：" + e.code + " " + e.message, "err"); btn.disabled = false; }
    };
  });
}

async function loadSamples() {
  const data = await api("GET", "/api/samples");
  $("samples-count").textContent = "(" + data.samples.length + ")";
  $("samples-table").querySelector("tbody").innerHTML = data.samples.map((s) => {
    const fields = Object.entries(s.object.fields || {}).map(([k, v]) =>
      `<span class="tag">${esc(k)}=${esc(typeof v === "object" ? JSON.stringify(v) : v)}</span>`).join(" ");
    const exp = Object.entries(s.expected || {}).map(([k, v]) =>
      `<span class="tag ${v ? "hit" : "miss"}">${esc(k)}=${v ? "命中" : "不命中"}</span>`).join(" ") || '<span class="muted">无显式预期</span>';
    return `<tr>
      <td class="mono">${esc(s.id)}<div class="muted">${esc(s.name || "")}</div></td>
      <td class="mono">${esc(s.object.id)}</td>
      <td>${fields}</td>
      <td>${exp}</td>
    </tr>`;
  }).join("");
}

function renderCells(cells) {
  lastCells = cells || [];
  let hits = 0, conflicts = 0, errors = 0;
  for (const c of lastCells) {
    if (c.hit && c.status === "evaluated") hits++;
    if (c.conflict) conflicts++;
    if (c.status === "error") errors++;
  }
  $("run-kv").innerHTML = `
    <span><span class="k">单元格</span> <span class="v">${lastCells.length}</span></span>
    <span><span class="k">命中</span> <span class="v" style="color:var(--bad)">${hits}</span></span>
    <span><span class="k">预期冲突</span> <span class="v" style="color:var(--warn)">${conflicts}</span></span>
    <span><span class="k">求值错误</span> <span class="v" style="color:var(--warn)">${errors}</span></span>`;
  $("cells-table").querySelector("tbody").innerHTML = lastCells.map((c) => {
    const stCls = c.status === "error" ? "err" : c.status === "skipped" ? "skip" : c.status === "disabled" ? "off" : "";
    const hitTag = c.hit ? tag("hit", "命中") : tag("miss", "不命中");
    const exp = c.expectedHit === undefined || c.expectedHit === null ? "—"
      : (c.expectedHit ? tag("hit", "预期命中") : tag("miss", "预期不命中"));
    const conflict = c.conflict ? tag("err", "冲突") : (c.match === true ? tag("confirmed", "一致") : "—");
    return `<tr>
      <td class="mono">${esc(c.sampleId)}</td>
      <td class="mono">${esc(c.ruleId)}</td>
      <td>v${c.ruleVersion}</td>
      <td>${hitTag}</td>
      <td>${tag(stCls, c.status)}${c.error ? `<div class="muted">${esc(c.error)}</div>` : ""}</td>
      <td>${exp}</td>
      <td>${conflict}</td>
      <td class="muted">${esc(c.detail)}</td>
    </tr>`;
  }).join("");
}

async function loadCells() {
  try {
    const data = await api("GET", "/api/cells");
    renderCells(data.cells || []);
  } catch (_) { /* endpoint optional */ }
}

async function loadReviews() {
  const data = await api("GET", "/api/reviews");
  const rows = data.reviews || [];
  $("reviews-table").querySelector("tbody").innerHTML = rows.slice().reverse().map((r) => {
    const cls = r.status === "pending" ? "pending" : r.status === "confirmed" ? "confirmed"
      : r.status === "invalidated" ? "invalidated" : "off";
    const actions = r.status === "pending" ? `
      <button data-confirm="${esc(r.id)}">确认入完成列表</button>
      <button class="ghost" data-reject="${esc(r.id)}">驳回</button>
      <button class="danger" data-delobj="${esc(r.objectId)}" data-rv="${esc(r.id)}">删除原始对象</button>`
      : '<span class="muted">—</span>';
    return `<tr>
      <td class="mono">${esc(r.id)}<div class="muted">run ${esc(r.runId)}</div></td>
      <td class="mono">${esc(r.ruleId)} / ${esc(r.sampleId)}</td>
      <td class="mono">${esc(r.objectId)}</td>
      <td>${tag(cls, r.status)}${r.reason ? `<div class="muted">${esc(r.reason)}</div>` : ""}</td>
      <td><div class="row-actions">${actions}</div></td>
    </tr>`;
  }).join("");
  document.querySelectorAll("[data-confirm]").forEach((b) => b.onclick = async () => {
    try {
      await api("POST", `/api/reviews/${encodeURIComponent(b.dataset.confirm)}/confirm`);
      flash("已确认并进入完成列表", "ok");
      await loadReviews();
    } catch (e) {
      flash(`确认被拒绝：${e.code || ""} ${e.message}`, "err");
      await loadReviews();
    }
  });
  document.querySelectorAll("[data-reject]").forEach((b) => b.onclick = async () => {
    await api("POST", `/api/reviews/${encodeURIComponent(b.dataset.reject)}/reject`);
    await loadReviews();
  });
  document.querySelectorAll("[data-delobj]").forEach((b) => b.onclick = async () => {
    try {
      const res = await api("DELETE", `/api/objects/${encodeURIComponent(b.dataset.delobj)}`);
      flash(`原始对象 ${b.dataset.delobj} 已删除；失效待确认项 [${(res.invalidatedReviews || []).join(", ")}]`, "err");
      await loadReviews();
    } catch (e) { flash("删除对象失败：" + e.message, "err"); }
  });
}

async function loadCheckpoints() {
  const data = await api("GET", "/api/checkpoints");
  const sel = $("cp-select");
  sel.innerHTML = (data.checkpoints || []).map((c) =>
    `<option value="${esc(c.id)}">${esc(c.name)} · gen=${c.gen} · ${esc(c.id)}</option>`).join("")
    || '<option value="">（暂无检查点）</option>';
}

function renderReport(report) {
  const summary = `总检查 ${report.total} · 通过 ${report.passed} · 失败 ${report.failed} · 状态 ${report.status}`;
  const cards = report.scenarios.map((s) => `
    <div class="scenario">
      <div class="row1">${s.ok ? tag("confirmed", "PASS") : tag("invalidated", "FAIL")}
        <strong>${esc(s.name)}</strong><span class="muted">${esc(s.description)}</span></div>
      <div class="detail mono">${esc(s.detail)}</div>
    </div>`).join("");
  const cases = `<details style="margin-top:8px;"><summary class="muted" style="cursor:pointer;">18 个边界用例明细</summary>
    <table style="margin-top:8px;"><thead><tr><th>用例</th><th>规则</th><th>期望</th><th>实际</th><th>状态</th></tr></thead><tbody>
    ${report.cases.map((c) => `<tr>
      <td class="mono">${esc(c.id)}<div class="muted">${esc(c.name)}</div></td>
      <td class="mono">${esc(c.ruleId)}</td>
      <td>${c.expectError ? "错误" : (c.expectHit ? "命中" : "不命中")}</td>
      <td>${c.actualError ? esc(c.actualError) : (c.actualHit ? "命中" : "不命中")}</td>
      <td>${c.ok ? tag("confirmed", c.status) : tag("invalidated", "fail")}</td>
    </tr>`).join("")}</tbody></table></details>`;
  $("scenarios-panel").innerHTML = `<div class="kv"><span class="v">${esc(summary)}</span></div>${cards}${cases}`;
  $("run-summary").textContent = "边界报告 " + report.generatedAt;
}

async function refreshAll() {
  await Promise.all([loadHealth(), loadRules(), loadSamples(), loadReviews(), loadCheckpoints(), loadCells()]);
}

$("btn-seed").onclick = async () => {
  try {
    const r = await api("POST", "/api/seed/demo");
    flash(`演示数据已载入：新增规则 ${r.rulesAdded}、样例 ${r.samplesAdded}（共 ${r.rulesTotal} 规则 / ${r.samplesTotal} 样例）`, "ok");
    await refreshAll();
  } catch (e) { flash("载入演示数据失败：" + e.message, "err"); }
};

$("btn-run").onclick = async () => {
  $("btn-run").disabled = true;
  try {
    const res = await api("POST", "/api/rehearsals", {});
    const r = res.rehearsal;
    renderCells(r.cells);
    $("run-summary").textContent = `run ${r.run.id} · gen=${r.run.gen} · ${r.run.status}`;
    flash(`演练完成：run=${r.run.id}，单元格 ${r.cells.length}，命中 ${r.hits}，冲突 ${r.conflicts}，错误 ${r.errors}`, "ok");
    await loadReviews();
  } catch (e) {
    let detail = e.message;
    if (e.code === "cycle_blocked" && e.details && e.details.cycle) detail += "；环路径 " + e.details.cycle.join(" → ");
    if (e.code === "stale_task_identity") detail += "；请全新执行，不要沿用旧 runId";
    flash("演练被阻止（" + (e.code || e.status) + "）：" + detail, "err");
  } finally { $("btn-run").disabled = false; }
};

$("btn-boundary").onclick = async () => {
  try {
    const report = await api("GET", "/api/boundary");
    renderReport(report);
    flash(`边界报告：${report.passed}/${report.total} 检查通过（${report.generatedAt}）`, report.status === "ok" ? "ok" : "err");
  } catch (e) { flash("边界报告生成失败：" + e.message, "err"); }
};

$("btn-cp-create").onclick = async () => {
  try {
    const res = await api("POST", "/api/checkpoints", { name: "console-checkpoint" });
    flash(`检查点已创建：${res.checkpoint.id}（gen=${res.checkpoint.gen}）`, "ok");
    await loadCheckpoints();
  } catch (e) { flash("创建检查点失败：" + e.message, "err"); }
};

$("btn-cp-restore").onclick = async () => {
  const id = $("cp-select").value;
  if (!id) { flash("没有可恢复的检查点", "err"); return; }
  try {
    const res = await api("POST", `/api/checkpoints/${encodeURIComponent(id)}/restore`);
    const r = res.restore;
    flash(`已恢复检查点，栅栏世代 gen=${r.gen}；作废旧任务身份 [${(r.invalidatedRuns || []).join(", ")}]`, "err");
    await refreshAll();
  } catch (e) { flash("恢复检查点失败：" + e.message, "err"); }
};

$("btn-refresh").onclick = () => refreshAll().catch((e) => flash(e.message, "err"));

refreshAll().catch((e) => flash("初始化加载失败：" + e.message, "err"));
