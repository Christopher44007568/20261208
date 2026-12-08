import { test } from "node:test";
import assert from "node:assert/strict";
import { validateJSONText, validateDocument, defaultState, formatValue } from "./core.js";
import { diffStates, diffRecords, corruptSampleDocument, demoSnapshotDocuments } from "./diff.js";

test("损坏样例把每个问题定位到具体字段路径", () => {
  const res = validateDocument(corruptSampleDocument());
  assert.equal(res.ok, false);
  const paths = new Set(res.issues.map((i) => i.path));
  for (const p of [
    "route.hash", "route.path", "route.query.tab",
    "filters.status", "expanded[1]",
    "formDraft.quantity", "formDraft.priority", "scroll.worklist",
  ]) {
    assert.ok(paths.has(p), `应定位到 ${p}，实际 ${[...paths].join(",")}`);
  }
  assert.equal(res.state.filters.status, "");
  assert.equal(res.state.formDraft.quantity, 1);
  assert.equal(res.state.filters.keyword, "订单");
});

test("JSON 语法错误定位到根路径", () => {
  const res = validateJSONText('{"state": {');
  assert.equal(res.ok, false);
  assert.equal(res.issues[0].path, "$");
  assert.equal(res.issues[0].code, "json_syntax");
});

test("干净快照校验通过并保留全部值", () => {
  const docs = demoSnapshotDocuments();
  const res = validateDocument(docs[0]);
  assert.equal(res.ok, true, JSON.stringify(res.issues));
  assert.equal(res.state.formDraft.customer, "星河科技");
  assert.deepEqual(res.state.expanded, ["ORD-1001"]);
  assert.equal(res.state.route.query.tab, "all");
});

test("两份演示快照产生四类字段差异与展开项增减", () => {
  const a = validateDocument(demoSnapshotDocuments()[0]);
  const b = validateDocument(demoSnapshotDocuments()[1]);
  const recA = { id: "a", state: a.state, issues: a.issues };
  const recB = { id: "b", state: b.state, issues: b.issues };
  const result = diffRecords(recA, recB);
  const byPath = Object.fromEntries(result.changes.map((c) => [c.path, c]));
  for (const p of ["route.hash", "route.query", "filters.keyword", "filters.status",
    "filters.channel", "expanded", "formDraft.quantity", "formDraft.priority", "formDraft.note",
    "scroll.worklist", "scroll.page"]) {
    assert.ok(byPath[p], `应包含差异 ${p}`);
  }
  assert.deepEqual(byPath.expanded.added, ["ORD-1003", "ORD-1005"]);
  assert.deepEqual(byPath.expanded.removed, []);
  assert.equal(byPath["filters.status"].old, "pending");
  assert.equal(byPath["filters.status"].new, "shipped");
});

test("仅展开顺序变化不判差异", () => {
  const a = defaultState();
  const b = defaultState();
  a.expanded = ["ORD-1", "ORD-2"];
  b.expanded = ["ORD-2", "ORD-1"];
  assert.equal(diffStates(a, b).length, 0);
});

test("formatValue 把枚举转成中文", () => {
  assert.equal(formatValue("filters.status", "shipped"), "已发货");
  assert.equal(formatValue("filters.status", ""), "全部状态");
  assert.equal(formatValue("formDraft.priority", "high"), "高");
  assert.equal(formatValue("filters.keyword", ""), "（空）");
  assert.equal(formatValue("expanded", ["A", "B"]), "A、B");
});

test("损坏侧差异行带隔离标注", () => {
  const a = defaultState();
  const b = defaultState();
  a.filters.status = "pending";
  b.filters.status = "shipped";
  const changes = diffStates(a, b, new Set(["filters.status"]), new Set());
  assert.equal(changes[0].corruptIn, "A");
});
