// 快照恢复流程：字段勾选 → 影响预览 → 显式应用。
// 恢复永远只写勾选的有效字段；损坏字段不可选；拍摄后被手动改过的
// “当前自定义值”默认不勾选，用户显式勾选才会覆盖。
import { formatValue, fieldLabelForPath, CATEGORY_NAMES } from "./core.js";
import { diffStates } from "./diff.js";

let ctx = null;

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => (
    { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
  ));
}

function targetCorruptPaths(snapshot) {
  return new Set(snapshot.issues?.map((i) => i.path) ?? []);
}

function isCorruptPath(snapshot, path) {
  return (snapshot.issues ?? []).some((i) => i.path === path ||
    i.path.startsWith(`${path}.`) || i.path.startsWith(`${path}[`));
}

export function openRestore(snapshot, deps) {
  const { demoPage } = deps;
  const current = demoPage.getState();
  const changes = diffStates(current, snapshot.state);
  const protectedSet = demoPage.protectedPaths(snapshot);
  const corruptExact = targetCorruptPaths(snapshot);

  ctx = {
    snapshot, deps, changes, protectedSet, corruptExact,
    selected: new Set(),
    previewed: false,
  };

  const modal = document.getElementById("restore-modal");
  document.getElementById("restore-title").textContent = `恢复字段 · ${snapshot.label ?? snapshot.id}`;
  document.getElementById("restore-subtitle").textContent =
    "快照本身保持只读；先勾选字段并预览影响，确认后才写回当前页面。";

  const list = document.getElementById("restore-field-list");
  if (!changes.length) {
    list.innerHTML = `<div class="empty-hint">当前页面与该快照没有字段差异，无需恢复。</div>`;
  } else {
    list.innerHTML = changes.map((c) => {
      const corrupt = isCorruptPath(snapshot, c.path);
      const protectedNow = !corrupt && protectedSet.has(c.path);
      const checked = !corrupt && !protectedNow;
      if (checked) ctx.selected.add(c.path);
      const issue = (snapshot.issues ?? []).find((i) => i.path === c.path || i.path.startsWith(`${c.path}[`) || i.path.startsWith(`${c.path}.`));
      return `
        <label class="restore-field ${corrupt ? "is-corrupt" : ""} ${protectedNow ? "is-protected" : ""}"
               data-restore-row="${esc(c.path)}">
          <input type="checkbox" data-restore-check="${esc(c.path)}"
                 ${checked ? "checked" : ""} ${corrupt ? "disabled" : ""}
                 data-testid="restore-field-check">
          <span class="restore-field-main">
            <span class="restore-field-title">
              <code>${esc(c.path)}</code>
              <span class="muted">${esc(c.label)}</span>
              <span class="tag tag-cat">${esc(CATEGORY_NAMES[c.category] ?? c.category)}</span>
              ${corrupt ? '<span class="tag tag-danger">损坏 · 已隔离</span>' : ""}
              ${protectedNow ? '<span class="tag tag-warn">当前自定义值 · 默认保留</span>' : ""}
            </span>
            <span class="restore-field-values">
              <span class="value-current" data-testid="restore-current">当前：${esc(formatValue(c.path, c.old))}</span>
              <span class="value-arrow" aria-hidden="true">→</span>
              <span class="value-snapshot" data-testid="restore-target">快照：${esc(formatValue(c.path, c.new))}</span>
            </span>
            ${issue ? `<span class="ro-issue">${esc(issue.path)}：${esc(issue.message)}</span>` : ""}
          </span>
        </label>`;
    }).join("");
  }

  const quarantine = document.getElementById("restore-quarantine");
  const issues = snapshot.issues ?? [];
  quarantine.innerHTML = issues.length
    ? `<div class="quarantine-title">损坏字段隔离区（${issues.length}）— 这些字段不会进入恢复</div>` +
      issues.map((i) => `<div class="quarantine-item" data-field-path="${esc(i.path)}">
          <code>${esc(i.path)}</code><span class="tag tag-danger">${esc(i.code)}</span>
          <span>${esc(i.message)}</span></div>`).join("")
    : `<div class="empty-hint">该快照没有损坏字段。</div>`;

  document.getElementById("restore-impact").hidden = true;
  document.getElementById("restore-receipt").hidden = true;
  document.getElementById("btn-apply-restore").disabled = true;
  document.getElementById("btn-preview-impact").disabled = changes.length === 0;
  modal.hidden = false;
  modal.classList.add("open");
  document.body.classList.add("modal-open");
  document.getElementById("btn-preview-impact")?.focus();
}

export function closeRestore() {
  const modal = document.getElementById("restore-modal");
  modal?.classList.remove("open");
  modal?.setAttribute("hidden", "");
  document.body.classList.remove("modal-open");
  ctx = null;
}

function invalidatePreview() {
  if (!ctx) return;
  ctx.previewed = false;
  document.getElementById("restore-impact").hidden = true;
  document.getElementById("btn-apply-restore").disabled = true;
}

function renderImpact() {
  if (!ctx) return;
  const selected = [...ctx.selected];
  const impact = document.getElementById("impact-list");
  impact.innerHTML = selected.map((path) => {
    const change = ctx.changes.find((c) => c.path === path);
    if (!change) return "";
    const overridingProtected = ctx.protectedSet.has(path);
    return `
      <div class="impact-row ${overridingProtected ? "is-override" : ""}" data-impact-path="${esc(path)}" data-testid="impact-row">
        <div class="impact-head"><code>${esc(path)}</code><span>${esc(change.label)}</span>
          ${overridingProtected ? '<span class="tag tag-warn">将覆盖拍摄后的自定义值</span>' : '<span class="tag tag-ok">写入快照值</span>'}
        </div>
        <div class="impact-values">
          <div><span class="muted">当前值</span><div class="impact-value-old">${esc(formatValue(path, change.old))}</div></div>
          <div class="impact-arrow">→</div>
          <div><span class="muted">应用后</span><div class="impact-value-new">${esc(formatValue(path, change.new))}</div></div>
        </div>
      </div>`;
  }).join("");

  const overrideCount = selected.filter((p) => ctx.protectedSet.has(p)).length;
  const corruptCount = ctx.snapshot.issues?.length ?? 0;
  document.getElementById("impact-summary").innerHTML =
    `将应用 <strong>${selected.length}</strong> 个字段` +
    (overrideCount ? `，其中 <strong>${overrideCount}</strong> 个会覆盖当前自定义值` : "，不触碰受保护的自定义值") +
    (corruptCount ? `；<strong>${corruptCount}</strong> 个损坏字段保持隔离` : "") + "。";
  document.getElementById("restore-impact").hidden = false;
  document.getElementById("btn-apply-restore").disabled = selected.length === 0;
  ctx.previewed = true;
  document.getElementById("restore-impact")?.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function applySelected() {
  if (!ctx || !ctx.previewed || ctx.selected.size === 0) return;
  const paths = [...ctx.selected];
  const overrideCount = paths.filter((p) => ctx.protectedSet.has(p)).length;
  ctx.deps.demoPage.applyPaths(paths, ctx.snapshot.state);
  ctx.deps.onApplied?.({ snapshot: ctx.snapshot, paths, overrideCount });
  const receipt = document.getElementById("restore-receipt");
  receipt.hidden = false;
  receipt.innerHTML = `
    <div class="receipt" data-testid="restore-receipt">
      <h3>应用完成</h3>
      <p>已把 <strong>${paths.length}</strong> 个勾选字段写回当前页面${overrideCount ? `（含显式覆盖的 ${overrideCount} 个自定义值）` : ""}。</p>
      <p class="muted">损坏字段未参与应用；未勾选的字段保持当前值不变。快照记录本身没有被修改。</p>
      <button type="button" class="btn btn-primary" id="btn-receipt-done">完成</button>
    </div>`;
  document.getElementById("btn-receipt-done")?.addEventListener("click", closeRestore);
  document.getElementById("btn-apply-restore").disabled = true;
  ctx.deps.toast?.(`已应用 ${paths.length} 个字段到当前页面`, "success");
}

export function initRestore(deps) {
  document.getElementById("btn-preview-impact")?.addEventListener("click", renderImpact);
  document.getElementById("btn-apply-restore")?.addEventListener("click", applySelected);
  document.getElementById("restore-close")?.addEventListener("click", closeRestore);
  document.querySelectorAll("[data-close-restore]").forEach((el) => el.addEventListener("click", closeRestore));
  document.getElementById("restore-field-list")?.addEventListener("change", (event) => {
    const check = event.target.closest("[data-restore-check]");
    if (!check || !ctx) return;
    const path = check.dataset.restoreCheck;
    if (check.checked) ctx.selected.add(path);
    else ctx.selected.delete(path);
    invalidatePreview();
  });
  document.getElementById("btn-restore-all")?.addEventListener("click", () => {
    if (!ctx) return;
    document.querySelectorAll("[data-restore-check]:not(:disabled)").forEach((cb) => {
      cb.checked = true;
      ctx.selected.add(cb.dataset.restoreCheck);
    });
    invalidatePreview();
  });
  document.getElementById("btn-restore-none")?.addEventListener("click", () => {
    if (!ctx) return;
    document.querySelectorAll("[data-restore-check]").forEach((cb) => { cb.checked = false; });
    ctx.selected.clear();
    invalidatePreview();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && !document.getElementById("restore-modal")?.hidden) closeRestore();
  });
}
