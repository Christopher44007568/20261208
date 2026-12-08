// 两次快照的差异对比面板：A/B 选择、字段级差异表、分类过滤。
import { CATEGORY_NAMES, formatValue } from "./core.js";
import { diffRecords } from "./diff.js";

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => (
    { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
  ));
}

export function createDiffPanel({ store, toast } = {}) {
  let lastResult = null;
  const activeCategories = new Set(["route", "filters", "expanded", "formDraft", "scroll"]);

  const el = (id) => document.getElementById(id);

  function populateSelects() {
    const records = store.list();
    const sel = store.getSelection();
    for (const [selectId, currentId] of [["select-a", sel.aId], ["select-b", sel.bId]]) {
      const select = el(selectId);
      if (!select) continue;
      select.innerHTML = '<option value="">— 选择快照 —</option>' +
        records.map((r) => `<option value="${esc(r.id)}">${esc(r.label ?? r.id)}</option>`).join("");
      if (currentId && records.some((r) => r.id === currentId)) select.value = currentId;
    }
  }

  function getPair() {
    const aId = el("select-a")?.value || store.getSelection().aId;
    const bId = el("select-b")?.value || store.getSelection().bId;
    const a = store.get(aId);
    const b = store.get(bId);
    return { a, b };
  }

  function kindBadge(change) {
    if (change.path === "expanded") {
      const parts = [];
      if (change.added?.length) parts.push(`新增 ${change.added.length}`);
      if (change.removed?.length) parts.push(`移除 ${change.removed.length}`);
      return parts.join(" / ") || "变化";
    }
    return "值变化";
  }

  function valueCell(path, value, change, side) {
    let html = `<span class="diff-value">${esc(formatValue(path, value))}</span>`;
    if (path === "expanded") {
      const ids = side === "new" ? (change.new ?? []) : (change.old ?? []);
      const added = new Set(change.added ?? []);
      const removed = new Set(change.removed ?? []);
      html = `<div class="chip-row">${(ids ?? []).map((id) => {
        const cls = added.has(id) ? "chip chip-add" : removed.has(id) ? "chip chip-remove" : "chip";
        const mark = added.has(id) ? "+ " : removed.has(id) ? "- " : "";
        return `<span class="${cls}">${mark}${esc(id)}</span>`;
      }).join("") || '<span class="muted">（空）</span>'}</div>`;
    }
    if (change.corruptIn && (change.corruptIn.includes(side === "old" ? "A" : "B"))) {
      html += '<span class="tag tag-danger diff-corrupt-flag">该侧字段损坏·已隔离</span>';
    }
    return html;
  }

  function render(result) {
    lastResult = result;
    const tbody = el("diff-table-body");
    const empty = el("diff-empty");
    const summary = el("diff-summary");
    if (!tbody) return;

    if (!result || !result.changes.length) {
      tbody.innerHTML = "";
      if (empty) empty.hidden = false;
      if (summary) summary.textContent = result ? "两次快照在契约字段上完全一致。" : "请选择两份快照进行对比。";
      return;
    }
    if (empty) empty.hidden = true;
    const catCount = {};
    for (const c of result.changes) catCount[c.category] = (catCount[c.category] ?? 0) + 1;
    if (summary) {
      summary.innerHTML = `共 <strong data-testid="diff-count">${result.changeCount}</strong> 个字段差异：` +
        Object.entries(catCount).map(([cat, n]) => `${CATEGORY_NAMES[cat]} ${n}`).join(" · ");
    }
    tbody.innerHTML = result.changes.map((c) => `
      <tr class="diff-row" data-path="${esc(c.path)}" data-category="${esc(c.category)}"
          data-testid="diff-row" ${activeCategories.has(c.category) ? "" : "hidden"}>
        <td class="diff-path-cell">
          <code class="diff-path">${esc(c.path)}</code>
          <div class="diff-field-label">${esc(c.label)}</div>
        </td>
        <td><span class="tag tag-cat">${esc(CATEGORY_NAMES[c.category] ?? c.category)}</span></td>
        <td class="diff-old-cell" data-testid="diff-old">${valueCell(c.path, c.old, c, "old")}</td>
        <td class="diff-new-cell" data-testid="diff-new">${valueCell(c.path, c.new, c, "new")}</td>
        <td><span class="kind-badge">${esc(kindBadge(c))}</span>
          ${c.corruptIn ? `<span class="tag tag-danger">损坏标注 ${esc(c.corruptIn)}</span>` : ""}</td>
      </tr>`).join("");
    applyCategoryFilter();
  }

  function applyCategoryFilter() {
    document.querySelectorAll(".diff-row").forEach((row) => {
      row.hidden = !activeCategories.has(row.dataset.category);
    });
    const visible = document.querySelectorAll(".diff-row:not([hidden])").length;
    const counter = el("diff-visible-count");
    if (counter) counter.textContent = `显示 ${visible} / ${lastResult?.changeCount ?? 0} 行`;
  }

  function runCompare() {
    populateSelects();
    const { a, b } = getPair();
    if (!a || !b) {
      render(null);
      toast?.("请先在快照库中选择两份快照（A 与 B）", "warn");
      return null;
    }
    if (a.id === b.id) {
      render(null);
      toast?.("A 与 B 不能是同一份快照", "warn");
      return null;
    }
    const result = diffRecords(a, b);
    render(result);
    return result;
  }

  function syncSelectionFromSelects() {
    const aId = el("select-a")?.value ?? "";
    const bId = el("select-b")?.value ?? "";
    if (aId || bId) store.setPair(aId, bId);
  }

  function init() {
    el("select-a")?.addEventListener("change", () => { syncSelectionFromSelects(); runCompare(); });
    el("select-b")?.addEventListener("change", () => { syncSelectionFromSelects(); runCompare(); });
    el("btn-compare")?.addEventListener("click", () => { runCompare(); el("diff-panel")?.scrollIntoView({ behavior: "smooth", block: "start" }); });
    document.querySelectorAll("[data-cat-filter]").forEach((cb) => {
      cb.addEventListener("change", () => {
        const cat = cb.dataset.catFilter;
        if (cb.checked) activeCategories.add(cat); else activeCategories.delete(cat);
        applyCategoryFilter();
      });
    });
    populateSelects();
  }

  function refreshAndCompare() {
    populateSelects();
    runCompare();
  }

  return { init, runCompare, refreshAndCompare, populateSelects, getPair, render };
}
