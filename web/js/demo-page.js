// 被测页面「订单工作台」的控制器：把真实 DOM 交互同步成 PageState，
// 并支持把快照中的选定字段受控写回（恢复流程只走这里）。
import { defaultState } from "./core.js";
import { ORDERS, filterOrders, orderRowsHTML, customerCardsHTML } from "./orders.js";

function parseHash(hash) {
  const clean = String(hash || "#/orders").replace(/^#/, "");
  const [pathPart, queryPart] = clean.split("?");
  const path = pathPart || "/orders";
  const query = {};
  new URLSearchParams(queryPart ?? "").forEach((value, key) => { query[key] = value; });
  return { hash: hash || `#${path}`, path, query };
}

function cloneState(s) {
  return JSON.parse(JSON.stringify(s));
}

export function createDemoPage({ toast } = {}) {
  const state = defaultState();
  state.route = parseHash("#/orders?tab=all");
  state.expanded = ["ORD-1001"];
  state.formDraft = {
    customer: "星河科技", product: "企业版席位", quantity: 2,
    priority: "normal", note: "待确认开通时间",
  };

  // 用户手动编辑序号：只有真实 DOM 交互会增长；程序化恢复不增长，
  // 用于判断某字段是否在某次快照拍摄之后被用户自定义过。
  let editCounter = 0;
  const pathEditSeq = {};
  const markUserEdit = (path) => {
    editCounter += 1;
    pathEditSeq[path] = editCounter;
  };

  const els = {};
  const cacheEls = () => {
    els.liveScroll = document.getElementById("live-scroll");
    els.tableScroll = document.getElementById("order-table-scroll");
    els.tbody = document.getElementById("order-tbody");
    els.orderCount = document.getElementById("order-count");
    els.keyword = document.getElementById("f-keyword");
    els.status = document.getElementById("f-status");
    els.channel = document.getElementById("f-channel");
    els.form = document.getElementById("draft-form");
    els.views = {
      orders: document.getElementById("view-orders"),
      customers: document.getElementById("view-customers"),
      settings: document.getElementById("view-settings"),
    };
    els.navLinks = [...document.querySelectorAll("[data-route-hash]")];
    els.tabButtons = [...document.querySelectorAll("[data-tab]")];
  };

  function renderRoute() {
    const viewName = state.route.path === "/customers" ? "customers"
      : state.route.path === "/settings" ? "settings" : "orders";
    for (const [name, el] of Object.entries(els.views)) {
      if (el) el.hidden = name !== viewName;
    }
    els.navLinks.forEach((a) => {
      const target = parseHash(a.dataset.routeHash);
      const active = target.path === state.route.path &&
        (target.query.tab ?? "all") === (state.route.query.tab ?? "all");
      a.classList.toggle("active", active);
      a.setAttribute("aria-current", active ? "page" : "false");
    });
    els.tabButtons.forEach((btn) => {
      const active = (state.route.query.tab ?? "all") === btn.dataset.tab;
      btn.classList.toggle("active", active);
      btn.setAttribute("aria-pressed", String(active));
    });
  }

  function renderOrders() {
    const rows = filterOrders(state.filters, state.route.query);
    if (els.tbody) {
      els.tbody.innerHTML = orderRowsHTML(rows, state.expanded);
    }
    if (els.orderCount) {
      els.orderCount.textContent = `共 ${rows.length} 笔订单（数据源 ${ORDERS.length} 笔）`;
    }
  }

  function syncControlValues() {
    if (els.keyword) els.keyword.value = state.filters.keyword;
    if (els.status) els.status.value = state.filters.status;
    if (els.channel) els.channel.value = state.filters.channel;
    if (els.form) {
      for (const key of ["customer", "product", "quantity", "priority", "note"]) {
        const input = els.form.elements.namedItem(key);
        if (input) input.value = state.formDraft[key];
      }
    }
  }

  function renderAll() {
    renderRoute();
    renderOrders();
    syncControlValues();
  }

  function measureScroll() {
    if (els.liveScroll) state.scroll.page = Math.round(els.liveScroll.scrollTop);
    if (els.tableScroll) state.scroll.worklist = Math.round(els.tableScroll.scrollTop);
  }

  function getState() {
    measureScroll();
    return cloneState(state);
  }

  // 返回某快照中各字段是否属于“拍摄后用户自定义”，这类字段恢复时默认保留。
  function protectedPaths(snapshot) {
    const seq = snapshot?.captureSeq ?? 0;
    const protectedSet = new Set();
    for (const [path, at] of Object.entries(pathEditSeq)) {
      if (at > seq) protectedSet.add(path);
    }
    return protectedSet;
  }

  function navigate(hash, userInitiated = true) {
    if (location.hash !== hash) location.hash = hash;
    state.route = parseHash(hash);
    if (userInitiated) {
      markUserEdit("route.hash");
      markUserEdit("route.path");
      markUserEdit("route.query");
    }
    renderRoute();
  }

  // applyPaths 是恢复写回当前页面的唯一入口：只写勾选字段，不整单覆盖。
  function applyPaths(paths, target) {
    const wanted = new Set(paths);
    const has = (p) => wanted.has(p);
    const routeTouched = ["route.hash", "route.path", "route.query"].some(has);
    if (routeTouched) {
      state.route = cloneState(target.route);
      const hash = target.route.hash || `#${target.route.path}`;
      if (location.hash !== hash) location.hash = hash;
      renderRoute();
    }
    if (has("filters.keyword")) { state.filters.keyword = target.filters.keyword; if (els.keyword) els.keyword.value = target.filters.keyword; }
    if (has("filters.status")) { state.filters.status = target.filters.status; if (els.status) els.status.value = target.filters.status; }
    if (has("filters.channel")) { state.filters.channel = target.filters.channel; if (els.channel) els.channel.value = target.filters.channel; }
    if (["filters.keyword", "filters.status", "filters.channel"].some(has)) renderOrders();
    if (has("expanded")) {
      state.expanded = [...(target.expanded ?? [])];
      renderOrders();
    }
    for (const key of ["customer", "product", "quantity", "priority", "note"]) {
      const path = `formDraft.${key}`;
      if (has(path)) {
        state.formDraft[key] = target.formDraft[key];
        const input = els.form?.elements.namedItem(key);
        if (input) input.value = target.formDraft[key];
      }
    }
    if (has("scroll.page") && els.liveScroll) {
      const top = target.scroll?.page ?? 0;
      requestAnimationFrame(() => { els.liveScroll.scrollTop = top; });
      state.scroll.page = top;
    }
    if (has("scroll.worklist") && els.tableScroll) {
      const top = target.scroll?.worklist ?? 0;
      requestAnimationFrame(() => { els.tableScroll.scrollTop = top; });
      state.scroll.worklist = top;
    }
  }

  function init() {
    cacheEls();
    if (!location.hash) location.hash = state.route.hash;

    els.navLinks.forEach((a) => {
      a.addEventListener("click", (event) => {
        event.preventDefault();
        navigate(a.dataset.routeHash, true);
      });
    });
    els.tabButtons.forEach((btn) => {
      btn.addEventListener("click", () => {
        const tab = btn.dataset.tab;
        navigate(`#/orders?tab=${encodeURIComponent(tab)}`, true);
      });
    });
    window.addEventListener("hashchange", () => {
      state.route = parseHash(location.hash || "#/orders");
      renderRoute();
    });

    els.keyword?.addEventListener("input", () => {
      state.filters.keyword = els.keyword.value;
      markUserEdit("filters.keyword");
      renderOrders();
    });
    els.status?.addEventListener("change", () => {
      state.filters.status = els.status.value;
      markUserEdit("filters.status");
      renderOrders();
    });
    els.channel?.addEventListener("change", () => {
      state.filters.channel = els.channel.value;
      markUserEdit("filters.channel");
      renderOrders();
    });

    els.tbody?.addEventListener("click", (event) => {
      const btn = event.target.closest("[data-expand]");
      if (!btn) return;
      const id = btn.dataset.expand;
      const idx = state.expanded.indexOf(id);
      if (idx >= 0) state.expanded.splice(idx, 1);
      else state.expanded.push(id);
      markUserEdit("expanded");
      renderOrders();
    });

    els.form?.addEventListener("input", (event) => {
      const name = event.target.name;
      if (!name || !(name in state.formDraft)) return;
      let value = event.target.value;
      if (name === "quantity") value = Number.isFinite(Number(value)) ? Number(value) : state.formDraft.quantity;
      state.formDraft[name] = value;
      markUserEdit(`formDraft.${name}`);
    });
    els.form?.addEventListener("submit", (event) => {
      event.preventDefault();
      toast?.("草稿表单已提交（本地演示，不发送网络请求）", "success");
    });

    let scrollFrame = 0;
    const onScroll = () => {
      if (scrollFrame) return;
      scrollFrame = requestAnimationFrame(() => {
        scrollFrame = 0;
        measureScroll();
      });
    };
    els.liveScroll?.addEventListener("scroll", onScroll, { passive: true });
    els.tableScroll?.addEventListener("scroll", onScroll, { passive: true });

    const customerHost = document.getElementById("customer-list");
    if (customerHost) customerHost.innerHTML = customerCardsHTML();
    renderAll();
  }

  return {
    init, getState, applyPaths, protectedPaths, navigate, renderAll,
    get editCounter() { return editCounter; },
    ORDERS,
  };
}
