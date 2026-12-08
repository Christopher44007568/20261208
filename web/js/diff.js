// 字段级差异计算与内置样例数据。算法与 internal/snapcmp/diff.go 对齐。
import { SCHEMA, CATEGORY_ORDER, deepEqual } from "./core.js";

function setDiff(base, head) {
  const baseSet = new Set(base);
  const headSet = new Set(head);
  const added = head.filter((id) => !baseSet.has(id));
  const removed = base.filter((id) => !headSet.has(id));
  return { added, removed };
}

function corruptRoots(record) {
  const roots = new Set();
  for (const issue of record?.issues ?? []) {
    const p = issue.path;
    for (const def of SCHEMA) {
      if (p === def.path || p.startsWith(`${def.path}.`) || p.startsWith(`${def.path}[`)) {
        roots.add(def.path);
        break;
      }
    }
  }
  return roots;
}

// diffStates 返回按契约顺序排列的字段差异行。
export function diffStates(base, head, baseCorrupt = new Set(), headCorrupt = new Set()) {
  const changes = [];
  const annotate = (def, kind, oldVal, newVal, extra = {}) => {
    const c = {
      path: def.path, category: def.category, label: def.label, kind,
      old: oldVal, new: newVal, ...extra,
    };
    if (baseCorrupt.has(def.path) && headCorrupt.has(def.path)) c.corruptIn = "AB";
    else if (baseCorrupt.has(def.path)) c.corruptIn = "A";
    else if (headCorrupt.has(def.path)) c.corruptIn = "B";
    changes.push(c);
  };

  for (const def of SCHEMA) {
    const b = base;
    const h = head;
    switch (def.path) {
      case "route.hash":
        if (b.route.hash !== h.route.hash) annotate(def, "changed", b.route.hash, h.route.hash);
        break;
      case "route.path":
        if (b.route.path !== h.route.path) annotate(def, "changed", b.route.path, h.route.path);
        break;
      case "route.query":
        if (!deepEqual(b.route.query, h.route.query)) annotate(def, "changed", b.route.query, h.route.query);
        break;
      case "filters.keyword":
        if (b.filters.keyword !== h.filters.keyword) annotate(def, "changed", b.filters.keyword, h.filters.keyword);
        break;
      case "filters.status":
        if (b.filters.status !== h.filters.status) annotate(def, "changed", b.filters.status, h.filters.status);
        break;
      case "filters.channel":
        if (b.filters.channel !== h.filters.channel) annotate(def, "changed", b.filters.channel, h.filters.channel);
        break;
      case "expanded": {
        const { added, removed } = setDiff(b.expanded ?? [], h.expanded ?? []);
        if (added.length || removed.length) {
          const c = {
            path: def.path, category: def.category, label: def.label, kind: "changed",
            old: b.expanded, new: h.expanded, added, removed,
          };
          if (baseCorrupt.has(def.path)) c.corruptIn = "A";
          if (headCorrupt.has(def.path)) c.corruptIn = c.corruptIn ? "AB" : "B";
          changes.push(c);
        }
        break;
      }
      case "formDraft.customer":
        if (b.formDraft.customer !== h.formDraft.customer) annotate(def, "changed", b.formDraft.customer, h.formDraft.customer);
        break;
      case "formDraft.product":
        if (b.formDraft.product !== h.formDraft.product) annotate(def, "changed", b.formDraft.product, h.formDraft.product);
        break;
      case "formDraft.quantity":
        if (b.formDraft.quantity !== h.formDraft.quantity) annotate(def, "changed", b.formDraft.quantity, h.formDraft.quantity);
        break;
      case "formDraft.priority":
        if (b.formDraft.priority !== h.formDraft.priority) annotate(def, "changed", b.formDraft.priority, h.formDraft.priority);
        break;
      case "formDraft.note":
        if (b.formDraft.note !== h.formDraft.note) annotate(def, "changed", b.formDraft.note, h.formDraft.note);
        break;
      case "scroll.worklist":
        if (b.scroll.worklist !== h.scroll.worklist) annotate(def, "changed", b.scroll.worklist, h.scroll.worklist);
        break;
      case "scroll.page":
        if (b.scroll.page !== h.scroll.page) annotate(def, "changed", b.scroll.page, h.scroll.page);
        break;
    }
  }

  const catRank = Object.fromEntries(CATEGORY_ORDER.map((c, i) => [c, i]));
  const fieldRank = Object.fromEntries(SCHEMA.map((d, i) => [d.path, i]));
  changes.sort((x, y) => catRank[x.category] - catRank[y.category] || fieldRank[x.path] - fieldRank[y.path]);
  return changes;
}

// diffRecords 对比两条已入库快照记录。
export function diffRecords(baseRec, headRec) {
  const changes = diffStates(
    baseRec.state, headRec.state, corruptRoots(baseRec), corruptRoots(headRec),
  );
  return { baseId: baseRec.id, headId: headRec.id, changes, changeCount: changes.length };
}

// corruptSampleDocument 是一键载入的损坏样例：多个字段同时损坏，
// 用来演示逐字段定位与单独隔离。
export function corruptSampleDocument() {
  return {
    id: "sample-corrupt-001",
    label: "损坏样例（多字段异常）",
    schemaVersion: "snapcmp/1",
    createdAt: "2026-12-08T08:10:00+08:00",
    source: "sample",
    state: {
      route: { hash: "/orders", path: "orders", query: { tab: 42 } },
      filters: { keyword: "订单", status: "archived", channel: "web" },
      expanded: ["ORD-1001", 7, "ORD-1002"],
      formDraft: {
        customer: "测试客户", product: "企业版席位", quantity: "三张",
        priority: "urgent", note: "这条草稿的数量与优先级都坏了",
      },
      scroll: { worklist: -120, page: 0 },
    },
  };
}

// demoSnapshotDocuments 返回一对可一键载入的演示快照，覆盖四类状态变化。
export function demoSnapshotDocuments() {
  return [
    {
      label: "演示快照 A · 上午筛选",
      schemaVersion: "snapcmp/1",
      createdAt: "2026-12-08T09:00:00+08:00",
      source: "sample",
      state: {
        route: { hash: "#/orders?tab=all", path: "/orders", query: { tab: "all" } },
        filters: { keyword: "", status: "pending", channel: "" },
        expanded: ["ORD-1001"],
        formDraft: {
          customer: "星河科技", product: "企业版席位", quantity: 2,
          priority: "normal", note: "待确认开通时间",
        },
        scroll: { worklist: 0, page: 0 },
      },
    },
    {
      label: "演示快照 B · 下午跟进",
      schemaVersion: "snapcmp/1",
      createdAt: "2026-12-08T09:30:00+08:00",
      source: "sample",
      state: {
        route: { hash: "#/orders?tab=shipping", path: "/orders", query: { tab: "shipping" } },
        filters: { keyword: "星河", status: "shipped", channel: "web" },
        expanded: ["ORD-1001", "ORD-1003", "ORD-1005"],
        formDraft: {
          customer: "星河科技", product: "企业版席位", quantity: 6,
          priority: "high", note: "周五前开通，已联系客户",
        },
        scroll: { worklist: 560, page: 120 },
      },
    },
  ];
}
