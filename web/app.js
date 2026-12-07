const state = {
  flows: [],
  materials: {},
  flowId: null,
  flow: null,
  viewingVersion: null, // null = 当前生效版本
  readonly: false,
  calc: null,
  affected: new Set(),
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options) {
  const res = await fetch(path, options);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || res.statusText);
    err.missing = data.missing;
    throw err;
  }
  return data;
}

function toast(msg, isError = false) {
  const el = $("#toast");
  el.textContent = msg;
  el.className = "show" + (isError ? " error" : "");
  setTimeout(() => (el.className = ""), 2600);
}

function matName(id) {
  const m = state.materials[id];
  return m ? `${m.name}(${id})` : id;
}

function fmt(n) {
  return Number.isInteger(n) ? String(n) : n.toFixed(2);
}

async function loadBase() {
  const [flows, mats] = await Promise.all([
    api("/api/flows"),
    api("/api/materials"),
  ]);
  state.flows = flows;
  state.materials = Object.fromEntries(mats.map((m) => [m.id, m]));
  if (!state.flowId || !flows.some((f) => f.id === state.flowId)) {
    state.flowId = flows[0]?.id;
  }
  renderFlowSelect();
  await loadFlow();
}

function renderFlowSelect() {
  const sel = $("#flowSelect");
  sel.innerHTML = state.flows
    .map((f) => `<option value="${f.id}" ${f.id === state.flowId ? "selected" : ""}>${f.name} ${f.id}</option>`)
    .join("");
}

async function loadFlow() {
  if (!state.flowId) return;
  if (state.viewingVersion) {
    const data = await api(`/api/flows/${state.flowId}?version=${state.viewingVersion}`);
    state.flow = { ...data.viewing, id: data.flow, versions: null };
    state.readonly = data.readonly;
    state.activeVersion = data.activeVersion;
  } else {
    state.flow = await api(`/api/flows/${state.flowId}`);
    state.readonly = false;
    state.activeVersion = state.flow.activeVersion;
  }
  const inv = await api(`/api/flows/${state.flowId}/inventory`);
  state.calc = inv.calc;
  state.inventory = inv.inventory;
  state.affected = new Set();
  renderAll();
}

function renderAll() {
  $("#activeVersion").textContent = `生效版本 v${state.activeVersion}`;
  $("#readonlyHint").hidden = !state.readonly;
  renderNodes();
  renderInventory();
  renderVersions();
  loadRecords();
}

function currentNodes() {
  return state.viewingVersion ? state.flow.nodes : state.flow.versions
    ? state.flow.versions.find((v) => v.version === state.flow.activeVersion).nodes
    : state.flow.nodes;
}

function renderNodes() {
  const nodes = currentNodes();
  const calcNodes = !state.viewingVersion && state.calc ? state.calc.nodes : [];
  const list = $("#nodeList");
  list.innerHTML = nodes
    .map((n, i) => {
      const cr = calcNodes.find((c) => c.nodeId === n.id) || {};
      const affected = state.affected.has(n.id) ? " affected" : "";
      const shortage = cr.shortage ? " shortage" : "";
      const alts = (n.alternatives || [])
        .map(
          (a, ai) => `
        <button class="ghost" data-node="${n.id}" data-alt="${ai}" ${state.readonly ? "disabled" : ""}>
          换用 ${matName(a.materialId)} ×${a.ratio}
        </button>`
        )
        .join("");
      const restore =
        n.activeAlt >= 0
          ? `<button class="ghost" data-node="${n.id}" data-alt="-1" ${state.readonly ? "disabled" : ""}>恢复主料</button>`
          : "";
      const activeTag =
        n.activeAlt >= 0
          ? `<span class="tag warn">替代料: ${matName(n.alternatives[n.activeAlt].materialId)}</span>`
          : `<span class="tag ok">主料</span>`;
      return `
      <div class="node${affected}${shortage}">
        <h3>${n.id} · ${n.name} ${activeTag}
          ${cr.shortage ? '<span class="tag warn">输入不足</span>' : ""}</h3>
        <div class="kv">
          <span><b>输入</b> ${matName(cr.inputId || n.inputId)} × ${fmt(cr.inputQty ?? n.inputQty)}</span>
          <span><b>产出</b> ${matName(n.outputId)} × ${fmt(cr.outputQty ?? n.outputQty)}</span>
          <span><b>损耗</b> ${fmt(n.lossQty)}</span>
          ${cr.stockAfter !== undefined ? `<span><b>产出后库存</b> ${fmt(cr.stockAfter)}</span>` : ""}
        </div>
        <div class="alts">可替代料：${alts || '<span class="hint">无</span>'}${restore}</div>
      </div>
      ${i < nodes.length - 1 ? '<div class="arrow">▼</div>' : ""}`;
    })
    .join("");
  list.querySelectorAll("button[data-node]").forEach((btn) =>
    btn.addEventListener("click", () => substitute(btn.dataset.node, Number(btn.dataset.alt)))
  );
}

async function substitute(nodeId, altIndex) {
  try {
    const data = await api(`/api/flows/${state.flowId}/substitute`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ nodeId, altIndex, source: "ui-editor" }),
    });
    state.calc = data.calc;
    state.inventory = data.inventory;
    state.affected = new Set(data.affectedNodeIds);
    state.viewingVersion = null;
    state.flow = await api(`/api/flows/${state.flowId}`);
    state.activeVersion = state.flow.activeVersion;
    toast(`已生成新版本 v${data.version.version}，重算节点：${data.affectedNodeIds.join(", ")}`);
    renderAll();
  } catch (e) {
    toast("替换失败：" + e.message, true);
  }
}

function renderInventory() {
  const tbody = $("#inventoryTable tbody");
  tbody.innerHTML = (state.inventory || [])
    .map(
      (e) => `
    <tr class="${e.qty < 0 ? "negative" : ""}">
      <td>${matName(e.materialId)}</td><td>${fmt(e.qty)}</td>
    </tr>`
    )
    .join("");
}

function renderVersions() {
  const box = $("#versionList");
  const versions = state.viewingVersion
    ? null
    : state.flow.versions;
  if (!versions) {
    box.innerHTML = '<p class="hint">返回生效版本后可查看完整历史。</p>';
    return;
  }
  box.innerHTML = versions
    .slice()
    .reverse()
    .map((v) => {
      const active = v.version === state.flow.activeVersion;
      return `
      <div class="version-item ${active ? "active" : ""}">
        <span>v${v.version} · ${v.reason}${active ? "（生效）" : ""}<br>
        <small class="hint">${v.note || ""} 来源:${v.source || "-"}</small></span>
        <span class="ops">
          <button class="ghost" data-view="${v.version}">查看</button>
          ${active ? "" : `<button data-rollback="${v.version}">回滚</button>`}
        </span>
      </div>`;
    })
    .join("");
  box.querySelectorAll("[data-view]").forEach((b) =>
    b.addEventListener("click", async () => {
      const v = Number(b.dataset.view);
      state.viewingVersion = v === state.flow.activeVersion ? null : v;
      await loadFlow();
    })
  );
  box.querySelectorAll("[data-rollback]").forEach((b) =>
    b.addEventListener("click", () => rollback(Number(b.dataset.rollback)))
  );
}

async function rollback(version) {
  try {
    const data = await api(`/api/flows/${state.flowId}/rollback`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ version }),
    });
    state.viewingVersion = null;
    state.calc = data.calc;
    state.inventory = data.inventory;
    state.affected = new Set(data.calc.affectedNodeIds);
    state.flow = await api(`/api/flows/${state.flowId}`);
    state.activeVersion = state.flow.activeVersion;
    toast(`已回滚到 v${version} 的库存计算，历史记录保留`);
    renderAll();
  } catch (e) {
    toast("回滚失败：" + e.message, true);
  }
}

async function loadRecords() {
  const recs = await api(`/api/records?flowId=${state.flowId}`);
  const tbody = $("#recordTable tbody");
  tbody.innerHTML = recs
    .map(
      (r) => `
    <tr>
      <td>${r.id}</td><td>v${r.version}</td><td>${r.nodeName}</td>
      <td>${matName(r.inputId)} ×${fmt(r.inputQty)}</td>
      <td>${matName(r.outputId)} ×${fmt(r.outputQty)}</td>
      <td>${fmt(r.lossQty)}</td>
      <td><button class="danger" data-del="${r.id}">删除</button></td>
    </tr>`
    )
    .join("");
  tbody.querySelectorAll("[data-del]").forEach((b) =>
    b.addEventListener("click", async () => {
      try {
        await api(`/api/records/${b.dataset.del}`, { method: "DELETE" });
      } catch (e) {
        toast(`记录 ${b.dataset.del} 已完成，不可删除`, true);
      }
    })
  );
}

$("#branchForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const fd = new FormData(e.target);
  const body = {
    source: fd.get("source").trim(),
    version: Number(fd.get("version")),
    failedNode: fd.get("failedNode").trim(),
    action: fd.get("action"),
  };
  try {
    await api(`/api/flows/${state.flowId}/branch`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    toast(`分支处理已提交：${body.failedNode} @v${body.version}`);
  } catch (err) {
    toast(err.missing ? `缺少必填项：${err.missing.join(", ")}` : err.message, true);
  }
});

$("#flowSelect").addEventListener("change", (e) => {
  state.flowId = e.target.value;
  state.viewingVersion = null;
  loadFlow();
});

$("#reseedBtn").addEventListener("click", async () => {
  await api("/api/mock/seed?seed=42", { method: "POST" });
  state.viewingVersion = null;
  await loadBase();
  toast("Mock 边界数据已重置（seed=42，可重复测试）");
});

loadBase().catch((e) => toast("加载失败：" + e.message, true));
