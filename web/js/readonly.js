// 只读副本：把快照渲染成与被测页面同构的禁用控件副本。
// 打开它不会触碰当前页面状态；每个快照的副本滚动位置独立保存。
import { CATEGORY_NAMES, STATUS_LABELS, CHANNEL_LABELS, PRIORITY_LABELS, fieldLabelForPath } from "./core.js";

let currentSnapshotId = null;
let storeRef = null;

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => (
    { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
  ));
}

function corruptRootSet(snapshot) {
  const roots = new Set();
  for (const p of snapshot.corruptPaths ?? []) {
    const root = p.split(/[.\[]/)[0];
    roots.add(root);
    if (p.includes(".")) roots.add(p.split(".").slice(0, 2).join("."));
  }
  for (const issue of snapshot.issues ?? []) {
    roots.add(issue.path);
  }
  return roots;
}

function isPathCorrupt(snapshot, path) {
  const roots = corruptRootSet(snapshot);
  if (roots.has(path)) return true;
  return (snapshot.issues ?? []).some((i) => i.path === path ||
    i.path.startsWith(`${path}.`) || i.path.startsWith(`${path}[`));
}

function fieldRow(path, label, inner, snapshot) {
  const corrupt = isPathCorrupt(snapshot, path);
  const issue = (snapshot.issues ?? []).find((i) => i.path === path ||
    i.path.startsWith(`${path}.`) || i.path.startsWith(`${path}[`));
  return `
    <div class="ro-field ${corrupt ? "is-corrupt" : ""}" data-field-path="${esc(path)}" data-testid="readonly-field">
      <div class="ro-field-head">
        <span class="ro-field-label">${esc(label)}</span>
        ${corrupt ? '<span class="tag tag-danger">损坏字段 · 已隔离</span>' : '<span class="tag tag-ok">有效</span>'}
      </div>
      <div class="ro-field-value">${inner}</div>
      ${issue ? `<p class="ro-issue">${esc(issue.path)}：${esc(issue.message)}</p>` : ""}
    </div>`;
}

function disabledSelect(options, selected) {
  return `<select disabled aria-readonly="true">${options.map(([value, text]) =>
    `<option value="${esc(value)}" ${value === selected ? "selected" : ""}>${esc(text)}</option>`).join("")}</select>`;
}

function renderReplica(snapshot) {
  const s = snapshot.state;
  const tab = s.route.query?.tab ?? "all";
  const routeNav = [
    ["#/orders?tab=all", "订单工作台", s.route.path === "/orders" && tab === "all"],
    ["#/orders?tab=shipping", "发货视图", s.route.path === "/orders" && tab === "shipping"],
    ["#/customers", "客户名录", s.route.path === "/customers"],
    ["#/settings", "偏好设置", s.route.path === "/settings"],
  ].map(([hash, text, active]) => `
    <button type="button" class="ro-nav-btn ${active ? "active" : ""}" disabled
            aria-current="${active ? "page" : "false"}" data-ro-route="${esc(hash)}">${esc(text)}</button>`).join("");

  const expandedChips = (s.expanded ?? []).length
    ? s.expanded.map((id) => `<span class="chip chip-expanded" data-expanded-id="${esc(id)}">▾ ${esc(id)}</span>`).join("")
    : '<span class="muted">（没有展开项）</span>';

  return `
    <div class="ro-replica" aria-readonly="true" data-testid="readonly-replica">
      <section class="ro-section" data-category="route">
        <h4>${CATEGORY_NAMES.route}</h4>
        <div class="ro-nav">${routeNav}</div>
        ${fieldRow("route.hash", "路由 Hash", `<code class="ro-code">${esc(s.route.hash)}</code>`, snapshot)}
        ${fieldRow("route.path", "路由路径", `<code class="ro-code">${esc(s.route.path)}</code>`, snapshot)}
        ${fieldRow("route.query", "查询参数", `<code class="ro-code">${esc(Object.entries(s.route.query ?? {}).map(([k, v]) => `${k}=${v}`).join("，") || "（无）")}</code>`, snapshot)}
      </section>
      <section class="ro-section" data-category="filters">
        <h4>${CATEGORY_NAMES.filters}</h4>
        ${fieldRow("filters.keyword", "筛选关键词",
          `<input type="text" value="${esc(s.filters.keyword)}" disabled aria-readonly="true">`, snapshot)}
        ${fieldRow("filters.status", "订单状态筛选",
          disabledSelect(Object.entries(STATUS_LABELS), s.filters.status), snapshot)}
        ${fieldRow("filters.channel", "渠道筛选",
          disabledSelect(Object.entries(CHANNEL_LABELS), s.filters.channel), snapshot)}
      </section>
      <section class="ro-section" data-category="expanded">
        <h4>${CATEGORY_NAMES.expanded}（${(s.expanded ?? []).length}）</h4>
        ${fieldRow("expanded", "展开项 ID 列表", `<div class="chip-row">${expandedChips}</div>`, snapshot)}
      </section>
      <section class="ro-section" data-category="formDraft">
        <h4>${CATEGORY_NAMES.formDraft}</h4>
        ${fieldRow("formDraft.customer", "草稿客户",
          `<input type="text" value="${esc(s.formDraft.customer)}" disabled aria-readonly="true">`, snapshot)}
        ${fieldRow("formDraft.product", "草稿产品",
          `<input type="text" value="${esc(s.formDraft.product)}" disabled aria-readonly="true">`, snapshot)}
        ${fieldRow("formDraft.quantity", "草稿数量",
          `<input type="number" value="${esc(s.formDraft.quantity)}" disabled aria-readonly="true">`, snapshot)}
        ${fieldRow("formDraft.priority", "草稿优先级",
          disabledSelect(Object.entries(PRIORITY_LABELS), s.formDraft.priority), snapshot)}
        ${fieldRow("formDraft.note", "草稿备注",
          `<textarea disabled aria-readonly="true" rows="2">${esc(s.formDraft.note)}</textarea>`, snapshot)}
      </section>
      <section class="ro-section" data-category="scroll">
        <h4>${CATEGORY_NAMES.scroll}</h4>
        ${fieldRow("scroll.page", "页面滚动位置", `<span class="ro-number">${s.scroll.page} px</span>`, snapshot)}
        ${fieldRow("scroll.worklist", "列表滚动位置", `<span class="ro-number">${s.scroll.worklist} px</span>`, snapshot)}
      </section>
    </div>`;
}

export function openReadonly(snapshot, store) {
  storeRef = store;
  currentSnapshotId = snapshot.id;
  const modal = document.getElementById("readonly-modal");
  const body = document.getElementById("readonly-body");
  const title = document.getElementById("readonly-title");
  const meta = document.getElementById("readonly-meta");
  title.textContent = `只读副本 · ${snapshot.label ?? snapshot.id}`;
  const corruptCount = snapshot.issues?.length ?? 0;
  meta.innerHTML = `
    <span class="tag tag-source">来源：${esc(sourceText(snapshot.source))}</span>
    <span class="tag">${esc(snapshot.createdAt ?? "")}</span>
    <span class="tag">ID：${esc(snapshot.id)}</span>
    ${corruptCount ? `<span class="tag tag-danger">${corruptCount} 个字段损坏，已隔离</span>` : '<span class="tag tag-ok">字段完整</span>'}
    <span class="ro-safety">只读副本用于查看与预览，关闭后当前页面保持不变</span>`;
  body.innerHTML = renderReplica(snapshot);
  modal.hidden = false;
  modal.classList.add("open");
  document.body.classList.add("modal-open");

  const scrollBox = document.getElementById("readonly-scroll");
  const saved = store.getScroll(`readonly:${snapshot.id}`, snapshot.state.scroll?.page ?? 0);
  requestAnimationFrame(() => { scrollBox.scrollTop = saved; });
  document.getElementById("readonly-close")?.focus();
}

export function closeReadonly() {
  const modal = document.getElementById("readonly-modal");
  if (!modal) return;
  modal.classList.remove("open");
  modal.hidden = true;
  document.body.classList.remove("modal-open");
  currentSnapshotId = null;
}

export function initReadonly(store) {
  storeRef = store;
  document.getElementById("readonly-close")?.addEventListener("click", closeReadonly);
  document.querySelectorAll("[data-close-readonly]").forEach((el) => el.addEventListener("click", closeReadonly));
  const scrollBox = document.getElementById("readonly-scroll");
  let frame = 0;
  scrollBox?.addEventListener("scroll", () => {
    if (!currentSnapshotId || !storeRef || frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      storeRef.setScroll(`readonly:${currentSnapshotId}`, scrollBox.scrollTop);
    });
  }, { passive: true });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !document.getElementById("readonly-modal")?.hidden) closeReadonly();
  });
}

function sourceText(source) {
  return { capture: "页面拍摄", import: "JSON 导入", sample: "内置样例", fixture: "Go 联调响应", api: "API" }[source] ?? source ?? "未知";
}

export { fieldLabelForPath };
