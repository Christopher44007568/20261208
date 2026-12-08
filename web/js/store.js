// 快照仓库与界面状态持久化。
// 三个 localStorage 键各司其职：快照数据、对比选择、按快照区分的滚动位置。
import { validateDocument, makeId, nowISO, storageGet, storageSet, storageRemove } from "./core.js";

export const SNAPSHOTS_KEY = "snapcmp.snapshots.v1";
export const SELECTION_KEY = "snapcmp.selection.v1";
export const SCROLL_KEY = "snapcmp.scroll.v1";

export class SnapshotStore {
  constructor() {
    this.records = storageGet(SNAPSHOTS_KEY, []);
    if (!Array.isArray(this.records)) this.records = [];
  }

  save() {
    storageSet(SNAPSHOTS_KEY, this.records);
  }

  list() {
    return this.records;
  }

  get(id) {
    return this.records.find((r) => r.id === id) ?? null;
  }

  count() {
    return this.records.length;
  }

  // addDocument 接收快照信封或纯状态对象，校验后入库；损坏字段保留在 issues 中。
  addDocument(doc, meta = {}) {
    const result = validateDocument(doc);
    const incoming = typeof doc === "object" && doc !== null && !Array.isArray(doc) ? doc : {};
    const record = {
      id: meta.id ?? makeId("snap"),
      label: meta.label ?? incoming.label ?? `快照 ${new Date().toLocaleString("zh-CN", { hour12: false })}`,
      createdAt: meta.createdAt ?? incoming.createdAt ?? nowISO(),
      schemaVersion: incoming.schemaVersion ?? "snapcmp/1",
      source: meta.source ?? incoming.source ?? "import",
      captureSeq: meta.captureSeq ?? incoming.captureSeq ?? 0,
      state: result.state,
      issues: result.issues,
      corruptPaths: result.corruptPaths,
      valid: result.ok,
    };
    this.records.push(record);
    this.save();
    return record;
  }

  // addCaptured 由被测页面控制器调用，状态来自真实 DOM，必然合法。
  addCaptured(state, captureSeq) {
    const record = this.addDocument(
      { schemaVersion: "snapcmp/1", state },
      { source: "capture", captureSeq, label: `拍摄快照 ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}` },
    );
    record.label = `拍摄快照 #${this.records.length} · ${new Date().toLocaleTimeString("zh-CN", { hour12: false })}`;
    this.save();
    return record;
  }

  remove(id) {
    this.records = this.records.filter((r) => r.id !== id);
    this.save();
    const sel = this.getSelection();
    let changed = false;
    if (sel.aId === id) { sel.aId = ""; changed = true; }
    if (sel.bId === id) { sel.bId = ""; changed = true; }
    sel.checkedIds = (sel.checkedIds ?? []).filter((x) => x !== id);
    if (changed || sel.checkedIds.length) this.saveSelection(sel);
  }

  clear() {
    this.records = [];
    this.save();
    this.saveSelection({ aId: "", bId: "", checkedIds: [] });
  }

  getSelection() {
    const sel = storageGet(SELECTION_KEY, { aId: "", bId: "", checkedIds: [] });
    return { aId: sel.aId ?? "", bId: sel.bId ?? "", checkedIds: Array.isArray(sel.checkedIds) ? sel.checkedIds : [] };
  }

  saveSelection(sel) {
    storageSet(SELECTION_KEY, {
      aId: sel.aId ?? "", bId: sel.bId ?? "",
      checkedIds: sel.checkedIds ?? [],
    });
  }

  setPair(aId, bId) {
    const sel = this.getSelection();
    sel.aId = aId;
    sel.bId = bId;
    this.saveSelection(sel);
    return sel;
  }

  toggleChecked(id) {
    const sel = this.getSelection();
    sel.checkedIds = sel.checkedIds ?? [];
    if (sel.checkedIds.includes(id)) sel.checkedIds = sel.checkedIds.filter((x) => x !== id);
    else sel.checkedIds.push(id);
    this.saveSelection(sel);
    return sel;
  }

  // 滚动位置按“快照 + 视图”分别保存，例如 readonly:<id>、live。
  getScroll(key, fallback = 0) {
    const map = storageGet(SCROLL_KEY, {});
    return typeof map[key] === "number" ? map[key] : fallback;
  }

  setScroll(key, top) {
    const map = storageGet(SCROLL_KEY, {});
    map[key] = Math.max(0, Math.round(top));
    storageSet(SCROLL_KEY, map);
  }
}

// 清空全部本地快照数据（测试或重置用）。
export function resetAllLocalState() {
  storageRemove(SNAPSHOTS_KEY);
  storageRemove(SELECTION_KEY);
  storageRemove(SCROLL_KEY);
}
