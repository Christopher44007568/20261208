const state = {
  snapshot: null,
  selectedFinding: null,
  selectedEvidence: null,
  // 对比版本时保留当前选择，不随刷新丢失
  diff: { from: 1, to: 2, result: null },
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(body.error || `HTTP ${res.status}`);
    err.status = res.status;
    throw err;
  }
  return body;
}

function toast(message, isError = false) {
  const el = $("toast");
  el.textContent = message;
  el.className = isError ? "toast error" : "toast";
  el.hidden = false;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => { el.hidden = true; }, 3200);
}

const TYPE_LABEL = { support: "支持", refute: "反驳", pending: "待核实", invalid: "已失效" };
const STATUS_LABEL = { in_review: "待复核", passed: "已通过", rejected: "已驳回" };

async function load() {
  state.snapshot = await api("/api/canvas");
  // 选中对象被删除时保留选择意图，但避免引用悬空
  if (state.selectedFinding && !state.snapshot.findings.some((f) => f.id === state.selectedFinding)) {
    state.selectedFinding = null;
  }
  renderAll();
}

function renderAll() {
  renderFindings();
  renderEvidence();
  renderCanvas();
  renderReviews();
  renderLogs();
  renderDiff();
  renderFormOptions();
}

function renderFindings() {
  const list = $("findingsList");
  list.innerHTML = "";
  state.snapshot.findings.forEach((f) => {
    const card = document.createElement("div");
    card.className = "finding-card" + (state.selectedFinding === f.id ? " selected" : "");
    card.innerHTML = `
      <div><strong>${f.title}</strong></div>
      <div class="meta">${f.description}</div>
      <div class="meta">
        <span class="badge ${f.status}">${STATUS_LABEL[f.status]}</span>
        ${f.stale ? '<span class="badge stale">结论已失效待人工复核</span>' : ""}
      </div>`;
    card.onclick = () => { state.selectedFinding = f.id; renderAll(); };
    list.appendChild(card);
  });
  $("findingActions").hidden = !state.selectedFinding;
  const selected = state.snapshot.findings.find((f) => f.id === state.selectedFinding);
  if (selected) {
    $("approveBtn").disabled = selected.stale || selected.status === "passed";
    $("approveBtn").title = selected.stale ? "旧结论不能自动重新通过，需先处理证据变化" : "";
  }
}

function renderEvidence() {
  const list = $("evidenceList");
  list.innerHTML = "";
  state.snapshot.evidence.forEach((e) => {
    const card = document.createElement("div");
    card.className = "evidence-card" + (state.selectedEvidence === e.id ? " selected" : "");
    const versions = e.versions.map((v) => `v${v.version}`).join(" / ");
    card.innerHTML = `
      <div><strong>${e.name}</strong>
        ${e.status === "deleted" ? '<span class="badge deleted">已删除·待复核</span>' : ""}
      </div>
      <div class="meta">${e.id} · 当前 v${e.currentVersion} · 历史 ${versions}</div>`;
    card.onclick = () => {
      state.selectedEvidence = state.selectedEvidence === e.id ? null : e.id;
      renderAll();
    };
    list.appendChild(card);
  });
}

function renderCanvas() {
  const canvas = $("canvas");
  canvas.innerHTML = "";
  const findingLane = lane("审计发现");
  const evidenceLane = lane("证据");

  state.snapshot.findings.forEach((f) => {
    const node = document.createElement("div");
    node.className = "node finding";
    node.id = `node-${f.id}`;
    node.innerHTML = `<div class="node-id">${f.id}</div><div>${f.title}</div>
      <div class="node-id">${STATUS_LABEL[f.status]}${f.stale ? " · 失效" : ""}</div>`;
    findingLane.appendChild(node);
  });

  state.snapshot.evidence.forEach((e) => {
    const node = document.createElement("div");
    node.className = "node evidence";
    node.id = `node-${e.id}`;
    node.innerHTML = `<div class="node-id">${e.id}</div><div>${e.name}</div>
      <div class="node-id">当前 v${e.currentVersion}${e.status === "deleted" ? " · 已删除" : ""}</div>`;
    evidenceLane.appendChild(node);
  });
  canvas.append(findingLane, evidenceLane);

  // 支持与反驳同时存在时分别渲染为独立标签
  state.snapshot.relations.forEach((r) => {
    const fNode = $(`node-${r.findingID}`);
    const eNode = $(`node-${r.evidenceID}`);
    if (!fNode || !eNode) return;
    const label = document.createElement("div");
    label.className = `edge-label ${r.type}`;
    label.innerHTML = `${TYPE_LABEL[r.type]} v${r.evidenceVersion}
      <button title="删除关系" data-rel="${r.id}">×</button>`;
    positionLabel(label, fNode, eNode);
    label.querySelector("button").onclick = (ev) => {
      ev.stopPropagation();
      removeRelation(r.id);
    };
    canvas.appendChild(label);
  });
}

function lane(title) {
  const el = document.createElement("div");
  el.className = "lane";
  el.innerHTML = `<h4>${title}</h4>`;
  return el;
}

function positionLabel(label, fNode, eNode) {
  const canvas = $("canvas").getBoundingClientRect();
  const fr = fNode.getBoundingClientRect();
  const er = eNode.getBoundingClientRect();
  const x = (fr.right - canvas.left + er.left - canvas.left) / 2;
  const y = (fr.top - canvas.top + er.top - canvas.top) / 2 + 8;
  label.style.left = `${x}px`;
  label.style.top = `${y}px`;
}

function renderReviews() {
  const list = $("reviewList");
  list.innerHTML = "";
  const items = state.snapshot.reviews.filter((r) => !r.resolved);
  if (!items.length) {
    list.innerHTML = '<div class="meta">暂无待复核项</div>';
    return;
  }
  items.forEach((r) => {
    const card = document.createElement("div");
    card.className = "review-card";
    card.innerHTML = `<div>${r.reason}</div>
      <div class="meta">${r.findingID} ↔ ${r.evidenceID}</div>`;
    const btn = document.createElement("button");
    btn.textContent = "人工复核关闭";
    btn.style.marginTop = "6px";
    btn.onclick = async () => {
      await api(`/api/reviews/${r.id}/resolve`, { method: "POST" });
      toast("待复核项已关闭");
      load();
    };
    card.appendChild(btn);
    list.appendChild(card);
  });
}

function renderLogs() {
  const list = $("logList");
  list.innerHTML = "";
  state.snapshot.logs.slice(-12).reverse().forEach((l) => {
    const card = document.createElement("div");
    card.className = "log-card";
    const basis = l.conflictBasis ? ` · 冲突依据：${l.conflictBasis}` : "";
    card.innerHTML = `<div>${l.action} ${l.fromType ? l.fromType + "→" : ""}${l.toType || ""}</div>
      <div class="meta">入口 ${l.entry}${basis}${l.testRunId ? " · 测试 " + l.testRunId : ""}</div>`;
    list.appendChild(card);
  });
}

function renderFormOptions() {
  const fSel = $("relFinding");
  const eSel = $("relEvidence");
  fSel.innerHTML = state.snapshot.findings.map((f) =>
    `<option value="${f.id}" ${f.id === state.selectedFinding ? "selected" : ""}>${f.title}</option>`).join("");
  eSel.innerHTML = state.snapshot.evidence.filter((e) => e.status === "active").map((e) =>
    `<option value="${e.id}" ${e.id === state.selectedEvidence ? "selected" : ""}>${e.name}</option>`).join("");

  const selected = state.snapshot.evidence.find((e) => e.id === state.selectedEvidence);
  const versions = selected ? selected.versions.map((v) => v.version) : [1];
  $("diffFrom").innerHTML = versions.map((v) =>
    `<option value="${v}" ${v === state.diff.from ? "selected" : ""}>v${v}</option>`).join("");
  $("diffTo").innerHTML = versions.map((v) =>
    `<option value="${v}" ${v === state.diff.to ? "selected" : ""}>v${v}</option>`).join("");
}

function renderDiff() {
  const box = $("diffResult");
  if (!state.diff.result) {
    box.innerHTML = '<div class="meta">选择证据与两个版本后对比</div>';
    return;
  }
  const d = state.diff.result;
  const countRow = (label, map) =>
    `<div>${label}：v${d.fromVersion}=${map[d.fromVersion] || 0} / v${d.toVersion}=${map[d.toVersion] || 0}</div>`;
  const rows = d.changes.length
    ? d.changes.map((c) =>
        `<div class="diff-row ${c.change}">${c.change} · ${c.findingID}
         ${c.fromType ? TYPE_LABEL[c.fromType] : ""}${c.toType ? "→" + TYPE_LABEL[c.toType] : ""}</div>`).join("")
    : '<div class="meta">两个版本关系无变化</div>';
  box.innerHTML = `<div class="count-grid">
      ${countRow("支持", d.supportCount)}${countRow("反驳", d.refuteCount)}
      ${countRow("待核实", d.pendingCount)}${countRow("已失效", d.invalidCount)}
    </div>${rows}`;
}

async function removeRelation(relId) {
  const entry = $("entrySelect").value;
  const rel = state.snapshot.relations.find((r) => r.id === relId);
  let basis = "";
  if (rel && rel.sourceEntry !== entry) {
    basis = prompt(`该关系由「${rel.sourceEntry}」入口创建，跨入口删除需填写冲突依据：`);
    if (basis === null) return;
  }
  const qs = new URLSearchParams({ entry, conflictBasis: basis });
  try {
    await api(`/api/relations/${relId}?${qs}`, { method: "DELETE" });
    toast("关系已解除");
    load();
  } catch (err) {
    toast(err.message, true);
  }
}

$("relationForm").onsubmit = async (ev) => {
  ev.preventDefault();
  const entry = $("entrySelect").value;
  const body = {
    findingId: $("relFinding").value,
    evidenceId: $("relEvidence").value,
    type: $("relType").value,
    note: $("relNote").value,
    entry,
  };
  const rels = state.snapshot.relations.filter((r) =>
    r.active && r.findingId === body.findingId && r.evidenceId === body.evidenceId);
  const otherEntry = rels.some((r) => r.sourceEntry !== entry);
  if (otherEntry) body.conflictBasis = $("relBasis").value;
  try {
    await api("/api/relations", { method: "POST", body: JSON.stringify(body) });
    toast("关系已建立，支持与反驳可并存");
    $("relNote").value = "";
    $("relBasis").value = "";
    load();
  } catch (err) {
    toast(err.status === 409 ? "跨入口冲突：请填写冲突依据后重试" : err.message, true);
  }
};

$("versionForm").onsubmit = async (ev) => {
  ev.preventDefault();
  if (!state.selectedEvidence) {
    toast("请先选择证据", true);
    return;
  }
  try {
    await api(`/api/evidence/${state.selectedEvidence}/versions`, {
      method: "POST",
      body: JSON.stringify({ content: $("versionContent").value, source: "人工更新" }),
    });
    toast("新版本已发布，仅关联结论退回待复核，旧结论不会自动通过");
    $("versionContent").value = "";
    load();
  } catch (err) {
    toast(err.message, true);
  }
};

$("diffBtn").onclick = async () => {
  if (!state.selectedEvidence) {
    toast("请先选择证据", true);
    return;
  }
  // 保留当前选择，仅刷新差异结果
  state.diff.from = Number($("diffFrom").value);
  state.diff.to = Number($("diffTo").value);
  try {
    state.diff.result = await api(
      `/api/evidence/${state.selectedEvidence}/diff?from=${state.diff.from}&to=${state.diff.to}`);
    renderDiff();
  } catch (err) {
    toast(err.message, true);
  }
};

$("approveBtn").onclick = async () => {
  try {
    await api(`/api/findings/${state.selectedFinding}/approve`, { method: "POST" });
    toast("结论已人工通过");
    load();
  } catch (err) {
    toast(err.message, true);
  }
};

$("rejectBtn").onclick = async () => {
  await api(`/api/findings/${state.selectedFinding}/reject`, { method: "POST" });
  toast("结论已驳回");
  load();
};

$("refreshBtn").onclick = () => load().catch((e) => toast(e.message, true));
load().catch((e) => toast(e.message, true));
