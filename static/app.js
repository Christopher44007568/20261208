// 内联脚本风险报告器前端逻辑。
// 安全原则：所有被检查内容一律通过 textContent 渲染，绝不注入 HTML。
"use strict";

const CACHE_KEY = "isr.session.cache";
const TYPE_LABELS = {
  "event-attribute": "事件属性",
  "unsafe-url": "危险 URL",
  "dynamic-style": "动态样式",
  "hidden-iframe": "隐藏 iframe",
};
const STRATEGIES = {
  "remove-attribute": "移除属性",
  "remove-element": "移除元素",
  "neutralize-url": "置空 URL",
};

const els = {
  input: document.getElementById("htmlInput"),
  output: document.getElementById("htmlOutput"),
  simulate: document.getElementById("simulate"),
  scanBtn: document.getElementById("scanBtn"),
  exportBtn: document.getElementById("exportBtn"),
  batchBtn: document.getElementById("batchBtn"),
  selectAll: document.getElementById("selectAll"),
  banner: document.getElementById("statusBanner"),
  list: document.getElementById("riskList"),
  emptyTip: document.getElementById("emptyTip"),
  remain: document.getElementById("remainCount"),
  cacheLog: document.getElementById("cacheLog"),
  dialog: document.getElementById("ctxDialog"),
  ctxMeta: document.getElementById("ctxMeta"),
  ctxSnippet: document.getElementById("ctxSnippet"),
};

const state = { risks: [], status: "idle" };

const SAMPLE = [
  '<div class="card" onclick="track(\'click\')">',
  '  <a href="javascript:void(0)" onmouseover="hover()">链接</a>',
  '  <p style="width:expression(alert(1))">动态样式</p>',
  '  <img src="data:text/html;base64,PHNjcmlwdD4=" alt="x">',
  '  <iframe src="https://evil.example/steal" style="display:none"></iframe>',
  '  <iframe src="https://evil.example/x" width="0" height="0"></iframe>',
  "</div>",
].join("\n");
els.input.value = SAMPLE;

async function api(path, payload) {
  const sim = els.simulate.value;
  const url = sim ? `${path}?simulate=${encodeURIComponent(sim)}` : path;
  const resp = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  const data = await resp.json().catch(() => ({ status: "error", message: "响应解析失败" }));
  return { httpOk: resp.ok, data };
}

function setBanner(status, message) {
  els.banner.className = `banner ${status}`;
  els.banner.textContent = message;
}

function updateRemain() {
  els.remain.textContent = `剩余 ${state.risks.length} 项`;
  els.batchBtn.disabled = state.risks.length === 0;
  els.exportBtn.disabled = state.status === "idle";
}

function saveCache() {
  try {
    sessionStorage.setItem(CACHE_KEY, JSON.stringify({
      at: Date.now(), status: state.status, risks: state.risks,
    }));
  } catch (_) { /* 存储不可用时忽略 */ }
}

function clearSessionCache(reason) {
  try { sessionStorage.removeItem(CACHE_KEY); } catch (_) { /* 忽略 */ }
  state.risks = [];
  els.list.replaceChildren();
  els.emptyTip.textContent = "本次缓存已清理，请重新扫描。";
  updateRemain();
  els.cacheLog.textContent = `${new Date().toLocaleTimeString()} ${reason}：已清理本次缓存（无论上次报告成功或失败）。`;
}

// 页面恢复可见时，无论上次报告成功或失败，都清理本次缓存。
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible" && state.status !== "idle") {
    clearSessionCache("页面恢复可见");
  }
});

function renderRisks() {
  els.list.replaceChildren();
  els.selectAll.checked = false;
  if (state.risks.length === 0) {
    els.emptyTip.textContent = state.status === "ok" ? "未发现剩余风险。" : "暂无风险条目。";
    els.emptyTip.classList.remove("hidden");
    updateRemain();
    return;
  }
  els.emptyTip.classList.add("hidden");
  for (const risk of state.risks) {
    const li = document.createElement("li");
    li.className = "risk-item";
    li.dataset.id = risk.id;

    const check = document.createElement("input");
    check.type = "checkbox";
    check.className = "pick";
    li.appendChild(check);

    const badge = document.createElement("span");
    badge.className = "badge";
    badge.textContent = TYPE_LABELS[risk.type] || risk.type;
    li.appendChild(badge);

    const desc = document.createElement("span");
    desc.className = "grow";
    const tag = document.createElement("code");
    tag.textContent = `<${risk.tag}>`;
    desc.appendChild(tag);
    desc.appendChild(document.createTextNode(` 第${risk.line}行 `));
    if (risk.attribute) {
      const attr = document.createElement("code");
      attr.textContent = risk.value ? `${risk.attribute}="${risk.value}"` : risk.attribute;
      desc.appendChild(attr);
    }
    li.appendChild(desc);

    const ctxBtn = document.createElement("button");
    ctxBtn.type = "button";
    ctxBtn.textContent = "查看上下文";
    ctxBtn.addEventListener("click", () => showContext(risk));
    li.appendChild(ctxBtn);

    const select = document.createElement("select");
    select.className = "strategy";
    for (const [value, label] of Object.entries(STRATEGIES)) {
      if (value === "neutralize-url" && risk.type !== "unsafe-url") continue;
      if (value === "remove-attribute" && !risk.attribute) continue;
      const opt = document.createElement("option");
      opt.value = value;
      opt.textContent = label;
      select.appendChild(opt);
    }
    li.appendChild(select);

    const fixBtn = document.createElement("button");
    fixBtn.type = "button";
    fixBtn.textContent = "修复此项";
    fixBtn.addEventListener("click", () => fixRisks([{ id: risk.id, strategy: select.value }]));
    li.appendChild(fixBtn);

    els.list.appendChild(li);
  }
  updateRemain();
}

// 上下文弹窗：全部使用 textContent，被检查内容不会被执行。
function showContext(risk) {
  els.ctxMeta.replaceChildren();
  const fields = [
    ["类型", TYPE_LABELS[risk.type] || risk.type],
    ["标签", risk.tag],
    ["事件/属性", risk.attribute || "（元素级）"],
    ["URL/值", risk.value || "—"],
    ["行号", String(risk.line)],
  ];
  for (const [k, v] of fields) {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = v;
    els.ctxMeta.append(dt, dd);
  }
  els.ctxSnippet.textContent = risk.context;
  els.dialog.showModal();
}

async function scan() {
  els.scanBtn.disabled = true;
  try {
    const { httpOk, data } = await api("/api/scan", { html: els.input.value });
    state.status = data.status || (httpOk ? "ok" : "error");
    state.risks = Array.isArray(data.risks) ? data.risks : [];
    const note = data.fallback ? "（备选数据）" : "";
    setBanner(state.status, `扫描状态：${state.status}${note}${data.message ? " — " + data.message : ""}`);
    saveCache();
    renderRisks();
  } catch (err) {
    state.status = "error";
    setBanner("error", `扫描失败：${err.message}`);
    saveCache();
  } finally {
    els.scanBtn.disabled = false;
  }
}

// 修复指定风险（单项或批量选中项），随后重新扫描，报告只显示剩余问题。
async function fixRisks(actions) {
  if (actions.length === 0) return;
  const { data } = await api("/api/fix", { html: els.input.value, actions });
  if (data.status !== "ok") {
    setBanner("error", "修复接口异常");
    return;
  }
  els.input.value = data.html;
  els.output.value = data.html;
  await scan();
}

function selectedActions() {
  const rows = els.list.querySelectorAll(".risk-item");
  const actions = [];
  for (const row of rows) {
    if (row.querySelector(".pick").checked) {
      actions.push({ id: row.dataset.id, strategy: row.querySelector(".strategy").value });
    }
  }
  return actions;
}

// 导出前强制重新扫描，保证报告与当前内容一致。
async function exportReport() {
  const { data } = await api("/api/scan", { html: els.input.value });
  const report = {
    tool: "html-inline-script-risk-reporter",
    exportedAt: new Date().toISOString(),
    status: data.status || "error",
    fallback: Boolean(data.fallback),
    remaining: Array.isArray(data.risks) ? data.risks.length : 0,
    risks: (data.risks || []).map(({ id, type, tag, attribute, value, line, context }) =>
      ({ id, type, tag, attribute, value, line, context })),
  };
  const blob = new Blob([JSON.stringify(report, null, 2)], { type: "application/json" });
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = `risk-report-${Date.now()}.json`;
  a.click();
  URL.revokeObjectURL(a.href);
  setBanner(report.status, `导出完成：剩余 ${report.remaining} 项（导出前已重新扫描）`);
}

els.scanBtn.addEventListener("click", scan);
els.batchBtn.addEventListener("click", () => fixRisks(selectedActions()));
els.exportBtn.addEventListener("click", exportReport);
els.selectAll.addEventListener("change", () => {
  for (const box of els.list.querySelectorAll(".pick")) {
    box.checked = els.selectAll.checked;
  }
});
