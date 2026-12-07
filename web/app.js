"use strict";

const state = {
  graph: null,
  candidates: [],
  selected: 0,
  failures: [],
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `请求失败：${res.status}`);
  }
  return data;
}

function flash(text, kind = "") {
  const el = $("message");
  el.textContent = text;
  el.className = `message ${kind}`;
}

function minuteOf(timeValue) {
  const [h, m] = timeValue.split(":").map(Number);
  return h * 60 + m;
}

function currentQuery() {
  return {
    origin: $("origin").value,
    destination: $("destination").value,
    k: Number($("k").value) || 3,
    minute: minuteOf($("minute").value),
    role: $("role").value,
  };
}

async function loadGraph() {
  state.graph = await api("/api/graph");
  $("versionTag").textContent = state.graph.version;
  $("hashTag").textContent = state.graph.hash.slice(0, 10);
  fillNodeSelects();
  renderGraph();
}

function fillNodeSelects() {
  const ids = state.graph.nodes.map((n) => n.id).sort();
  for (const [selectId, fallback] of [["origin", "WH"], ["destination", "G"]]) {
  const select = $(selectId);
  const previous = select.value || fallback;
  select.innerHTML = "";
  ids.forEach((id) => {
    const opt = document.createElement("option");
    opt.value = id;
    opt.textContent = id;
    select.appendChild(opt);
  });
  if (ids.includes(previous)) select.value = previous;
  }
}

function nodeById(id) {
  return state.graph.nodes.find((n) => n.id === id);
}

function edgeById(id) {
  return state.graph.edges.find((e) => e.id === id);
}

function renderGraph() {
  const svg = $("graphSvg");
  svg.innerHTML = "";
  const ns = "http://www.w3.org/2000/svg";
  const onRouteEdges = new Set();
  if (state.candidates[state.selected]) {
    state.candidates[state.selected].edges.forEach((id) => onRouteEdges.add(id));
  }

  state.graph.edges.forEach((e) => {
    const from = nodeById(e.from);
    const to = nodeById(e.to);
    const line = document.createElementNS(ns, "line");
    line.setAttribute("x1", from.x);
    line.setAttribute("y1", from.y);
    line.setAttribute("x2", to.x);
    line.setAttribute("y2", to.y);
    line.setAttribute("class", `edge ${onRouteEdges.has(e.id) ? "on-route" : ""}`);
    if (e.direction === "oneway") line.setAttribute("marker-end", "url(#arrow)");
    svg.appendChild(line);

    const label = document.createElementNS(ns, "text");
    label.setAttribute("x", (from.x + to.x) / 2);
    label.setAttribute("y", (from.y + to.y) / 2 - 4);
    label.setAttribute("class", "edge-label");
    const cap = e.capacity <= 0 ? " 满载" : ` 容${e.capacity}`;
    label.textContent = `${e.id}(${e.weight})${cap}`;
    svg.appendChild(label);
  });

  const defs = document.createElementNS(ns, "defs");
  defs.innerHTML =
    '<marker id="arrow" markerWidth="10" markerHeight="10" refX="8" refY="3" ' +
    'orient="auto" markerUnits="strokeWidth"><path d="M0,0 L8,3 L0,6 Z" fill="#64748b" /></marker>';
  svg.appendChild(defs);

  state.graph.nodes.forEach((n) => {
    const g = document.createElementNS(ns, "g");
    const circle = document.createElementNS(ns, "circle");
    circle.setAttribute("cx", n.x);
    circle.setAttribute("cy", n.y);
    circle.setAttribute("r", n.folded ? 12 : 20);
    let cls = "node-circle ";
    cls += n.closed ? "closed" : n.folded ? "folded" : n.access?.length ? "restricted" : "open";
    circle.setAttribute("class", cls);
    g.appendChild(circle);

    const label = document.createElementNS(ns, "text");
    label.setAttribute("x", n.x);
    label.setAttribute("y", n.y + 4);
    label.setAttribute("class", "node-label");
    label.textContent = n.folded ? "⋯" : n.id;
    g.appendChild(label);

    const sub = document.createElementNS(ns, "text");
    sub.setAttribute("x", n.x);
    sub.setAttribute("y", n.y + 34);
    sub.setAttribute("class", "node-sub");
    const tags = [];
    if (n.closed) tags.push("关闭");
    if (n.folded) tags.push("折叠");
    if (n.access?.length) tags.push("限:" + n.access.join("/"));
    sub.textContent = tags.join(" ");
    g.appendChild(sub);

    g.addEventListener("click", () => toggleClosed(n.id));
    g.addEventListener("dblclick", () => toggleFold(n.id));
    svg.appendChild(g);
  });
}

async function search() {
  try {
    const query = currentQuery();
    const data = await api("/api/search", {
      method: "POST",
      body: JSON.stringify(query),
    });
    state.candidates = data.response.candidates;
    state.selected = 0;
    updateCacheTag(data.cached, data.version);
    if (data.response.blocked) {
      flash(`搜索被阻断：${data.response.blocked.detail}`, "err");
    } else if (state.candidates.length === 0) {
      flash("当前约束下无可达候选路线，请查看失败分支诊断。", "err");
    } else {
      flash(
        `返回 ${state.candidates.length} 条候选路线，共同起终点 ${query.origin} → ${query.destination}`,
        "ok",
      );
    }
    renderCompare(query);
    renderGraph();
  } catch (err) {
    flash(err.message, "err");
  }
}

function updateCacheTag(cached, version) {
  const tag = $("cacheTag");
  tag.textContent = cached ? "缓存：命中" : "缓存：已重算";
  tag.className = cached ? "cache-hit" : "cache-miss";
  $("versionTag").textContent = version;
  $("hashTag").textContent = (state.graph?.hash || "").slice(0, 10);
}

function renderCompare(query) {
  const wrap = $("compareWrap");
  wrap.innerHTML = "";
  if (state.candidates.length === 0) {
    wrap.innerHTML = '<p class="muted">无可达候选路线。</p>';
    return;
  }
  state.candidates.forEach((p, idx) => {
    const card = document.createElement("div");
    card.className = `route-card ${idx === state.selected ? "selected" : ""}`;
    const chain = p.nodes
      .map((id, i) => {
        const node = nodeById(id);
        const hop = `<span class="hop">${id}${node?.closed ? "(关)" : ""}</span>`;
        return i === 0 ? hop : `<span class="arrow">→</span>${hop}`;
      })
      .join("");
    card.innerHTML = `
      <h4><span>候选 #${idx + 1}（${p.nodes.length - 1} 段）</span>
        <span class="weight">权重 ${p.weight}</span></h4>
      <div class="route-chain">${chain}</div>
      <div class="route-meta">
        共同起终点：${query.origin} → ${query.destination}；
        路段：${p.edges.join(", ")}
      </div>`;
    card.addEventListener("click", () => {
      state.selected = idx;
      renderCompare(query);
      renderGraph();
    });
    wrap.appendChild(card);
  });
}

// 单击节点切换关闭/恢复；成功后立即重算所有受影响路线。
async function toggleClosed(id) {
  const node = nodeById(id);
  const path = node.closed ? "restore" : "close";
  try {
    const data = await api(`/api/waypoints/${id}/${path}`, { method: "POST", body: "{}" });
    flash(`路线点 ${id} 已${node.closed ? "恢复" : "关闭"}，缓存已失效，正在重算受影响路线…`, "ok");
    await refreshAfterMutation(data);
    await search();
  } catch (err) {
    flash(err.message, "err");
  }
}

// 双击节点切换折叠；折叠仅为视图状态，版本与路径语义保持不变。
async function toggleFold(id) {
  const node = nodeById(id);
  try {
    const data = await api(`/api/waypoints/${id}/fold`, {
      method: "POST",
      body: JSON.stringify({ folded: !node.folded }),
    });
    flash(`节点 ${id} ${node.folded ? "展开" : "折叠"}（不改变图语义，版本仍为 ${data.version}）`, "ok");
    await loadGraph();
    renderGraph();
  } catch (err) {
    flash(err.message, "err");
  }
}

async function refreshAfterMutation(mutation) {
  state.graph.version = mutation.version;
  state.graph.hash = mutation.hash;
  state.graph.closed = mutation.closed;
  await loadGraph();
}

async function diagnose() {
  try {
    const data = await api("/api/failures/diagnose", {
      method: "POST",
      body: JSON.stringify(currentQuery()),
    });
    state.failures = data.candidates;
    renderFailures(data.hash);
    flash(`诊断出 ${state.failures.length} 条失败分支候选，可重复验证。`, "ok");
  } catch (err) {
    flash(err.message, "err");
  }
}

function renderFailures(hash) {
  const box = $("failureList");
  box.innerHTML = "";
  if (state.failures.length === 0) {
    box.innerHTML = '<p class="muted">当前约束下没有失败分支。</p>';
    return;
  }
  state.failures.forEach((c) => {
    const card = document.createElement("div");
    card.className = "failure-card";
    card.innerHTML = `
      <div><span class="reason">${c.reason}</span> · 边 ${c.edgeId}（${c.fromId} → ${c.toId || "?"}）</div>
      <div class="muted">${c.detail}</div>
      <div class="muted">诊断哈希 ${c.graphHash.slice(0, 10)}</div>
      <button data-id="${c.id}">重复验证</button>
      <div class="verify-line muted">待验证</div>`;
    card.querySelector("button").addEventListener("click", async (ev) => {
      await verifyCandidate(ev.target.dataset.id, card, hash);
    });
    box.appendChild(card);
  });
}

async function verifyCandidate(id, card, diagHash) {
  try {
    const v = await api(`/api/failures/${id}/verify`);
    const line = card.querySelector(".verify-line");
    if (!v.recheckable) {
      line.textContent = "该分支引用的边已不存在，无法复核。";
      line.className = "verify-line verify-changed";
      return;
    }
    const status = v.stillFailing
      ? `仍失败，原因：${v.currentReason}（原因一致：${v.reasonMatches}）`
      : "约束已解除，该分支当前可通行";
    line.textContent = `${status}；哈希一致：${v.hashMatches}（当前 ${v.graphHash.slice(0, 10)} / 诊断 ${diagHash.slice(0, 10)}）`;
    line.className = `verify-line ${v.stillFailing && v.reasonMatches ? "verify-ok" : "verify-changed"}`;
  } catch (err) {
    flash(err.message, "err");
  }
}

async function saveDraft() {
  try {
    const payload = {
      search: currentQuery(),
      selected: state.selected,
      note: `候选 ${state.candidates.length} 条，选中 #${state.selected + 1}`,
    };
    await api(`/api/drafts/${$("objectId").value}`, {
      method: "PUT",
      body: JSON.stringify(payload),
    });
    flash(`对象 ${$("objectId").value} 的草稿已保存（与其他对象隔离）。`, "ok");
  } catch (err) {
    flash(err.message, "err");
  }
}

// 重新进入交互约束器时，只恢复当前对象 ID 对应的草稿。
async function restoreDraft() {
  try {
    const d = await api(`/api/drafts/${$("objectId").value}`);
    $("origin").value = d.search.origin;
    $("destination").value = d.search.destination;
    $("k").value = d.search.k;
    $("role").value = d.search.role;
    $("minute").value = `${String(Math.floor(d.search.minute / 60)).padStart(2, "0")}:${String(
      d.search.minute % 60,
    ).padStart(2, "0")}`;
    state.selected = d.selected || 0;
    flash(`已恢复对象 ${d.objectId} 自己的草稿：${d.note}`, "ok");
    await search();
  } catch (err) {
    flash(`恢复失败：${err.message}`, "err");
  }
}

function bind() {
  $("searchBtn").addEventListener("click", search);
  $("diagnoseBtn").addEventListener("click", diagnose);
  $("saveDraftBtn").addEventListener("click", saveDraft);
  $("restoreDraftBtn").addEventListener("click", restoreDraft);
}

(async function init() {
  bind();
  await loadGraph();
  await search();
})();
