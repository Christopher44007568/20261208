// 快照库面板：快照列表、多选择与 A/B 指定、损坏字段隔离区、
// JSON 导入（字段级定位）、内置损坏样例与演示对。
import { validateJSONText } from "./core.js";
import { corruptSampleDocument, demoSnapshotDocuments } from "./diff.js";

const SOURCE_TEXT = {
  capture: "页面拍摄", import: "JSON 导入", sample: "内置样例",
  fixture: "Go 联调响应", api: "API",
};

function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, (ch) => (
    { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]
  ));
}

function timeText(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? esc(iso) : d.toLocaleString("zh-CN", { hour12: false });
}

export function createSnapshotPanel({ store, toast, onChange, onOpenReadonly, onOpenRestore } = {}) {
  const el = (id) => document.getElementById(id);
  let importParsed = null;

  function renderList() {
    const host = el("snapshot-list");
    const empty = el("snapshot-empty");
    if (!host) return;
    const records = store.list();
    const sel = store.getSelection();
    if (empty) empty.hidden = records.length > 0;
    const checked = new Set(sel.checkedIds ?? []);

    host.innerHTML = records.map((r) => {
      const isA = sel.aId === r.id;
      const isB = sel.bId === r.id;
      const corruptN = r.issues?.length ?? 0;
      return `
      <li class="snap-row ${isA ? "is-a" : ""} ${isB ? "is-b" : ""}" data-snap-id="${esc(r.id)}" data-testid="snapshot-row">
        <div class="snap-row-top">
          <label class="snap-multi" title="多选快照（选择状态会分别保存）">
            <input type="checkbox" data-snap-check ${checked.has(r.id) ? "checked" : ""}
                   aria-label="多选 ${esc(r.label ?? r.id)}">
          </label>
          <div class="snap-info">
            <div class="snap-label-line">
              <span class="snap-label" title="${esc(r.id)}">${esc(r.label ?? r.id)}</span>
              ${isA ? '<span class="pair-badge pair-a">对比 A</span>' : ""}
              ${isB ? '<span class="pair-badge pair-b">对比 B</span>' : ""}
            </div>
            <div class="snap-meta">
              <span class="tag tag-source">${SOURCE_TEXT[r.source] ?? r.source ?? "未知来源"}</span>
              <span>${timeText(r.createdAt)}</span>
              <span class="mono muted">${esc(r.id.slice(0, 18))}…</span>
              ${corruptN
                ? `<span class="tag tag-danger" data-testid="snapshot-corrupt-badge">${corruptN} 字段损坏</span>`
                : '<span class="tag tag-ok">字段完整</span>'}
            </div>
          </div>
        </div>
        <div class="snap-actions">
          <button type="button" class="btn btn-small" data-action="set-a" data-testid="set-a-btn">设为 A</button>
          <button type="button" class="btn btn-small" data-action="set-b" data-testid="set-b-btn">设为 B</button>
          <button type="button" class="btn btn-small btn-ghost" data-action="readonly" data-testid="readonly-btn">只读副本</button>
          <button type="button" class="btn btn-small btn-primary" data-action="restore" data-testid="restore-btn">恢复…</button>
          <button type="button" class="btn btn-small btn-danger-ghost" data-action="delete" aria-label="删除快照">删除</button>
        </div>
      </li>`;
    }).join("");

    const checkedCount = el("checked-count");
    if (checkedCount) checkedCount.textContent = String((sel.checkedIds ?? []).length);
  }

  function renderQuarantine() {
    const host = el("quarantine-list");
    const count = el("quarantine-count");
    if (!host) return;
    const broken = store.list().filter((r) => (r.issues?.length ?? 0) > 0);
    const total = broken.reduce((n, r) => n + r.issues.length, 0);
    if (count) count.textContent = String(total);
    if (!broken.length) {
      host.innerHTML = '<div class="empty-hint">暂无损坏字段。导入异常快照或点击「载入损坏样例」后，损坏字段会按路径列在这里并单独隔离。</div>';
      return;
    }
    host.innerHTML = broken.map((r) => `
      <div class="quarantine-snap" data-quarantine-snap="${esc(r.id)}">
        <div class="quarantine-snap-head">
          <strong>${esc(r.label ?? r.id)}</strong>
          <span class="tag tag-danger">${r.issues.length} 个字段</span>
          <button type="button" class="btn btn-small btn-ghost" data-quarantine-readonly="${esc(r.id)}">查看只读副本</button>
        </div>
        ${r.issues.map((i) => `
          <div class="quarantine-item" data-field-path="${esc(i.path)}" data-testid="quarantine-item">
            <code class="quarantine-path">${esc(i.path)}</code>
            <span class="tag tag-danger">${esc(i.code)}</span>
            <span class="quarantine-msg">${esc(i.message)}</span>
          </div>`).join("")}
      </div>`).join("");
  }

  function refresh() {
    renderList();
    renderQuarantine();
  }

  function openImport() {
    const modal = el("import-modal");
    el("import-text").value = "";
    el("import-issues").innerHTML = "";
    el("btn-import-confirm").disabled = true;
    importParsed = null;
    modal.hidden = false;
    modal.classList.add("open");
    document.body.classList.add("modal-open");
    el("import-text").focus();
  }

  function closeImport() {
    const modal = el("import-modal");
    modal.classList.remove("open");
    modal.hidden = true;
    document.body.classList.remove("modal-open");
  }

  function validateImportText() {
    const text = el("import-text").value;
    const result = validateJSONText(text);
    const box = el("import-issues");
    let parsed = null;
    try { parsed = JSON.parse(text); } catch { parsed = null; }
    importParsed = parsed;
    if (!text.trim()) {
      box.innerHTML = '<div class="empty-hint">粘贴快照 JSON 或选择文件后，这里会按字段路径列出问题。</div>';
      el("btn-import-confirm").disabled = true;
      return null;
    }
    if (result.issues.length) {
      box.innerHTML = `<div class="import-issue-summary">定位到 ${result.issues.length} 个问题字段：</div>` +
        result.issues.map((i) => `<div class="quarantine-item" data-field-path="${esc(i.path)}">
          <code>${esc(i.path)}</code><span class="tag tag-danger">${esc(i.code)}</span><span>${esc(i.message)}</span></div>`).join("");
    } else {
      box.innerHTML = '<div class="import-ok">校验通过：所有字段符合快照契约，可以导入。</div>';
    }
    el("btn-import-confirm").disabled = !parsed || typeof parsed !== "object";
    return result;
  }

  function confirmImport() {
    if (!importParsed) return;
    const record = store.addDocument(importParsed, { source: "import" });
    closeImport();
    refresh();
    onChange?.();
    if (record.issues.length) {
      toast?.(`已导入「${record.label}」：${record.issues.length} 个损坏字段已按路径隔离`, "warn");
      el("quarantine-panel")?.scrollIntoView({ behavior: "smooth", block: "start" });
    } else {
      toast?.(`快照「${record.label}」已导入`, "success");
    }
    return record;
  }

  function loadCorruptSample() {
    const record = store.addDocument(corruptSampleDocument(), { source: "sample" });
    refresh();
    onChange?.();
    toast?.(`损坏样例已载入：${record.issues.length} 个字段损坏并单独隔离`, "warn");
    el("quarantine-panel")?.scrollIntoView({ behavior: "smooth", block: "start" });
    return record;
  }

  function loadDemoPair() {
    const docs = demoSnapshotDocuments();
    const first = store.addDocument(docs[0], { source: "sample" });
    const second = store.addDocument(docs[1], { source: "sample" });
    store.setPair(first.id, second.id);
    refresh();
    onChange?.();
    toast?.("已载入两份演示快照并设为 A/B", "success");
    return [first, second];
  }

  // upsertFixturePair 接收 Go 固定响应里的两份快照，重复执行时替换旧的联调记录。
  function upsertFixturePair(docs) {
    const ids = [];
    for (const doc of docs) {
      const fixedId = doc.id?.startsWith("fixture-") ? doc.id : `fixture-${doc.id ?? ids.length}`;
      const existing = store.get(fixedId);
      if (existing) store.remove(fixedId);
      const rec = store.addDocument(doc, { id: fixedId, source: "fixture", label: doc.label });
      ids.push(rec.id);
    }
    if (ids.length === 2) store.setPair(ids[0], ids[1]);
    refresh();
    onChange?.();
    return ids;
  }

  function clearAll() {
    const btn = el("btn-clear-snapshots");
    if (btn.dataset.confirming !== "1") {
      btn.dataset.confirming = "1";
      const original = btn.textContent;
      btn.textContent = "再次点击确认清空";
      setTimeout(() => { btn.dataset.confirming = "0"; btn.textContent = original; }, 3000);
      return;
    }
    store.clear();
    refresh();
    onChange?.();
    btn.dataset.confirming = "0";
    btn.textContent = "清空快照";
    toast?.("快照库与对比选择已清空", "info");
  }

  function init() {
    el("btn-import")?.addEventListener("click", openImport);
    el("import-close")?.addEventListener("click", closeImport);
    document.querySelectorAll("[data-close-import]").forEach((b) => b.addEventListener("click", closeImport));
    el("btn-import-validate")?.addEventListener("click", validateImportText);
    el("import-text")?.addEventListener("input", () => { el("btn-import-confirm").disabled = true; });
    el("import-file")?.addEventListener("change", async (event) => {
      const file = event.target.files?.[0];
      if (!file) return;
      el("import-text").value = await file.text();
      validateImportText();
    });
    el("btn-import-confirm")?.addEventListener("click", confirmImport);
    el("btn-load-corrupt")?.addEventListener("click", loadCorruptSample);
    el("btn-load-demo")?.addEventListener("click", loadDemoPair);
    el("btn-clear-snapshots")?.addEventListener("click", clearAll);

    el("btn-compare-checked")?.addEventListener("click", () => {
      const sel = store.getSelection();
      const ids = (sel.checkedIds ?? []).filter((id) => store.get(id));
      if (ids.length < 2) { toast?.("请至少勾选两份快照", "warn"); return; }
      store.setPair(ids[0], ids[1]);
      renderList();
      onChange?.();
      toast?.(`已用勾选的前两份快照设置 A/B（共勾选 ${ids.length} 份，选择已保存）`, "success");
    });

    el("snapshot-list")?.addEventListener("click", (event) => {
      const btn = event.target.closest("[data-action]");
      const row = event.target.closest("[data-snap-id]");
      if (!row) return;
      const id = row.dataset.snapId;
      const record = store.get(id);
      if (!btn) return;
      const action = btn.dataset.action;
      if (action === "set-a") {
        const sel = store.getSelection();
        store.setPair(id, sel.bId && sel.bId !== id ? sel.bId : "");
        renderList(); onChange?.(); toast?.(`已设为对比 A：${record?.label ?? id}`, "info");
      } else if (action === "set-b") {
        const sel = store.getSelection();
        store.setPair(sel.aId && sel.aId !== id ? sel.aId : "", id);
        renderList(); onChange?.(); toast?.(`已设为对比 B：${record?.label ?? id}`, "info");
      } else if (action === "readonly") {
        onOpenReadonly?.(record);
      } else if (action === "restore") {
        onOpenRestore?.(record);
      } else if (action === "delete") {
        store.remove(id);
        refresh();
        onChange?.();
        toast?.("快照已删除", "info");
      }
    });

    el("snapshot-list")?.addEventListener("change", (event) => {
      const check = event.target.closest("[data-snap-check]");
      if (!check) return;
      store.toggleChecked(check.dataset.snapCheck);
      renderList();
    });

    el("quarantine-list")?.addEventListener("click", (event) => {
      const btn = event.target.closest("[data-quarantine-readonly]");
      if (!btn) return;
      const record = store.get(btn.dataset.quarantineReadonly);
      if (record) onOpenReadonly?.(record);
    });

    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !el("import-modal")?.hidden) closeImport();
    });

    refresh();
  }

  return { init, refresh, renderList, renderQuarantine, openImport, validateImportText, confirmImport,
    loadCorruptSample, loadDemoPair, upsertFixturePair, addImportedText(text) {
      el("import-text").value = text;
      validateImportText();
      return confirmImport();
    } };
}
