// 组件子树冻结分析界面：演示业务组件树 + 分析面板。
// 探针（FreezeProbe）只旁路观察，不参与业务渲染。
(function () {
  "use strict";
  const probe = new FreezeProbe("/api");
  // 演示树：App -> UserList(memo 缓存边界) -> UserCard -> UserBadge
  const TREE = {
    App: ["UserList"],
    UserList: ["UserCard"],
    UserCard: ["UserBadge"],
    UserBadge: [],
  };
  const BOUNDARY_KIND = { UserList: "memo 缓存边界" };
  const state = {
    theme: "dark",
    session: null,
    records: [],
    selectedRecordId: null,
    lastAnalysis: null,
  };
  function subtreeComponents(root) {
    const out = [];
    (function walk(name) {
      out.push(name);
      for (const child of TREE[name] || []) walk(child);
    })(root);
    return out;
  }
  // 业务渲染：只负责渲染 DOM；探针计数是旁路调用，不影响渲染结果。
  function renderComponent(name, container) {
    probe.observeRender(name);
    const node = document.createElement("div");
    const tag = BOUNDARY_KIND[name]
      ? ' <span class="boundary">[' + BOUNDARY_KIND[name] + "]</span>"
      : "";
    node.innerHTML =
      '<span class="leaf">' + name + "</span> theme=" + state.theme + tag;
    node.style.paddingLeft = "12px";
    container.appendChild(node);
    for (const child of TREE[name] || []) renderComponent(child, node);
  }
  function renderTree(rootName) {
    if (rootName === "App") {
      const el = document.getElementById("app-root");
      el.innerHTML = "";
      renderComponent("App", el);
    } else {
      // 只重算选中子树：不触碰整棵树的 DOM，仅驱动子树渲染计数。
      const scratch = document.createElement("div");
      renderComponent(rootName, scratch);
    }
  }
  // 模拟一次被拦截的更新：theme 变化没有传播到子组件，并给出诊断。
  function buildFreezeAnalysis() {
    const next = state.theme === "dark" ? "light" : "dark";
    return {
      source: "theme-update:" + state.theme + "->" + next,
      skippedProps: [
        {
          component: "UserCard",
          prop: "theme",
          prev: state.theme,
          next: next,
          compare: "shallow-equal",
        },
      ],
      skippedContexts: [
        { component: "UserCard", context: "ThemeContext", reason: "selector-opt-out" },
      ],
      cacheBoundaries: [
        { component: "UserList", kind: "memo", hitKey: "users:v1" },
      ],
      reasons: [
        { kind: "cache-boundary", detail: "UserList memo 命中缓存 users:v1，更新未向下传播" },
        { kind: "prop", detail: "UserCard 的 theme 被 shallow-equal 比较判等而跳过" },
        { kind: "context", detail: "ThemeContext 订阅被 selector-opt-out 跳过" },
      ],
    };
  }
  async function triggerUpdate() {
    const analysis = buildFreezeAnalysis();
    state.lastAnalysis = analysis;
    state.theme = state.theme === "dark" ? "light" : "dark";
    renderTree("App"); // 业务树照常渲染，但子树因边界未收到更新
    const res = await probe.reportFreeze(analysis);
    if (res.status === "deduplicated") {
      showNotice("相同来源已存在分析结果，本次进入被去重");
    }
    await refreshRecords(res.record && res.record.id);
  }
  function showNotice(text) {
    const el = document.getElementById("notice");
    el.textContent = text;
    el.hidden = false;
    setTimeout(() => {
      el.hidden = true;
    }, 4000);
  }
  // ---- 分析面板 -------------------------------------------------------
  async function refreshRecords(selectId) {
    const res = await probe.listRecords();
    state.records = res.records || [];
    const tbody = document.querySelector("#records-table tbody");
    tbody.innerHTML = "";
    for (const rec of state.records) {
      const tr = document.createElement("tr");
      tr.dataset.id = rec.id;
      tr.innerHTML =
        "<td>" + rec.seq + "</td><td>" + rec.source + "</td><td>" + rec.status +
        "</td><td>" + rec.reasons.length + "</td><td>" +
        new Date(rec.createdAt).toLocaleTimeString() + "</td>";
      tr.addEventListener("click", () => selectRecord(rec.id));
      tbody.appendChild(tr);
    }
    if (selectId) selectRecord(selectId);
  }
  function selectedRecord() {
    return state.records.find((r) => r.id === state.selectedRecordId);
  }
  function fillList(id, items, render) {
    const ul = document.getElementById(id);
    ul.innerHTML = "";
    if (!items || items.length === 0) {
      ul.innerHTML = '<li class="muted">无</li>';
      return;
    }
    for (const item of items) {
      const li = document.createElement("li");
      li.innerHTML = render(item);
      ul.appendChild(li);
    }
  }
  function selectRecord(id) {
    state.selectedRecordId = id;
    document
      .querySelectorAll("#records-table tbody tr")
      .forEach((tr) => tr.classList.toggle("selected", tr.dataset.id === id));
    const rec = selectedRecord();
    if (!rec) return;
    document.getElementById("detail-panel").hidden = false;
    document.getElementById("detail-id").textContent =
      rec.id + " · 状态 " + rec.status;
    fillList("skipped-props", rec.skippedProps, (p) =>
      '<span class="tag">' + p.component + "</span>" + p.prop + ": " +
      p.prev + " → " + p.next + ' <span class="tag">' + p.compare + "</span>");
    fillList("skipped-contexts", rec.skippedContexts, (c) =>
      '<span class="tag">' + c.component + "</span>" + c.context +
      ' <span class="tag">' + c.reason + "</span>");
    fillList("cache-boundaries", rec.cacheBoundaries, (b) =>
      '<span class="tag">' + b.kind + "</span>" + b.component +
      ' 命中 <span class="tag">' + b.hitKey + "</span>");
    fillList("reasons", rec.reasons, (r) =>
      '<span class="tag' + (r.fixed ? " fixed" : "") + '">' +
      (r.fixed ? "已修复" : r.kind) + "</span>" + r.detail);
    fillList("history", rec.history, (h) =>
      '<span class="tag fixed">已修复</span>' + h.reason.detail +
      ' <span class="muted">' + new Date(h.at).toLocaleTimeString() + "</span>");
    const sel = document.getElementById("subtree-select");
    sel.innerHTML = "";
    for (const name of Object.keys(TREE)) {
      const opt = document.createElement("option");
      opt.value = name;
      opt.textContent = name;
      sel.appendChild(opt);
    }
    renderCompare(rec.compare);
  }
  function renderCompare(compare) {
    const table = document.getElementById("compare-table");
    const tbody = table.querySelector("tbody");
    tbody.innerHTML = "";
    if (!compare) {
      table.hidden = true;
      return;
    }
    table.hidden = false;
    const names = Object.keys(compare.before);
    for (const name of names) {
      const before = compare.before[name] || 0;
      const after = compare.after[name] || 0;
      const delta = after - before;
      const cls = delta > 0 ? "delta-pos" : "delta-neg";
      const tr = document.createElement("tr");
      tr.innerHTML =
        "<td>" + name + "</td><td>" + before + "</td><td>" + after +
        '</td><td class="' + cls + '">' + (delta > 0 ? "+" : "") + delta + "</td>";
      tbody.appendChild(tr);
    }
  }
  async function recomputeSubtree() {
    const rec = selectedRecord();
    if (!rec) return;
    const root = document.getElementById("subtree-select").value;
    const components = subtreeComponents(root);
    const before = probe.snapshotCounts(components);
    renderTree(root); // 只重算选中子树
    const after = probe.snapshotCounts(components);
    const res = await probe.submitRecompute(rec.id, {
      subtreeRoot: root,
      before: before,
      after: after,
    });
    if (res.status === "recomputed") {
      await refreshRecords(rec.id);
    }
  }
  async function fixReasons() {
    const rec = selectedRecord();
    if (!rec) return;
    const ids = rec.reasons.filter((r) => !r.fixed).map((r) => r.id);
    if (ids.length === 0) {
      showNotice("没有待修复的原因");
      return;
    }
    const res = await probe.fixReasons(rec.id, ids);
    if (res.status === "fixed") {
      showNotice("已修复，旧原因保留在历史中");
      await refreshRecords(rec.id);
    }
  }
  // ---- 会话与页面可见性 -----------------------------------------------
  async function openScene(scene) {
    state.session = await probe.openSession(scene); // 切换场景创建新会话
    state.records = [];
    state.selectedRecordId = null;
    document.getElementById("detail-panel").hidden = true;
    document.getElementById("session-info").textContent =
      "会话 " + state.session.id + " · 场景 " + state.session.scene;
    renderTree("App");
    await refreshRecords();
  }
  function watchVisibility() {
    document.addEventListener("visibilitychange", async () => {
      if (document.visibilityState !== "visible" || !state.lastAnalysis) return;
      // 页面恢复可见后重报相同来源：服务端保证只对应一个结果。
      const res = await probe.reportFreeze(state.lastAnalysis);
      if (res.status === "deduplicated") {
        showNotice("页面恢复可见：相同来源进入分析已被去重，只保留一个结果");
        await refreshRecords(res.record.id);
      }
    });
  }
  function bindEvents() {
    document.getElementById("btn-update").addEventListener("click", triggerUpdate);
    document.getElementById("btn-recompute").addEventListener("click", recomputeSubtree);
    document.getElementById("btn-fix").addEventListener("click", fixReasons);
    document.getElementById("scene-select").addEventListener("change", (e) =>
      openScene(e.target.value));
  }
  bindEvents();
  watchVisibility();
  openScene(document.getElementById("scene-select").value);
})();
