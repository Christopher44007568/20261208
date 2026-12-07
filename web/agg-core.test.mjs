import assert from "node:assert/strict";
import { test } from "node:test";
import {
  renderCell, mergePatch, cellKey, isPathHidden, defaultConfig,
} from "./agg-core.js";

const base = {
  rowKey: "华东/上海店", colKey: "电子/手机",
  rowPath: ["华东", "上海店"], colPath: ["电子", "手机"],
  rowDepth: 1, colDepth: 1, samples: 2, missing: 0, method: "sum",
};

test("真实零值渲染为 0，与无样本/缺失完全不同", () => {
  const zero = renderCell({ ...base, status: "zero", value: 0 });
  assert.equal(zero.text, "0");
  assert.equal(zero.className, "zero");

  const empty = renderCell({ ...base, status: "empty", value: null });
  assert.equal(empty.text, "—");
  assert.equal(empty.className, "empty");
  assert.notEqual(empty.text, zero.text);

  const missing = renderCell({ ...base, status: "missing", value: null });
  assert.equal(missing.text, "⊘");
  assert.equal(missing.className, "missing");
  assert.notEqual(missing.text, empty.text);
});

test("缺口单元格只显示警示符号，不携带数值", () => {
  const gap = renderCell({
    ...base, status: "gap", value: null, synthetic: true, note: "占位非答案",
  });
  assert.equal(gap.text, "⚠");
  assert.equal(gap.className, "gap");
  assert.match(gap.title, /占位非答案/);
});

test("增量补丁只替换受影响单元格", () => {
  const cells = [
    { ...base, status: "value", value: 10 },
    { ...base, rowKey: "华东/杭州店", status: "empty", value: null },
  ];
  const patched = mergePatch(cells, {
    cells: [{ ...base, status: "zero", value: 0 }],
  });
  assert.equal(patched.length, 2);
  const updated = patched.find((c) => cellKey(c) === cellKey(base));
  assert.equal(updated.status, "zero");
  assert.equal(updated.value, 0);
  const untouched = patched.find((c) => c.rowKey === "华东/杭州店");
  assert.equal(untouched.status, "empty");
});

test("祖先隐藏会让后代路径同样判定为隐藏", () => {
  assert.equal(isPathHidden(["电子", "手机"], [["电子"]]), true);
  assert.equal(isPathHidden(["家居", "台灯"], [["电子"]]), false);
});

test("默认口径可重复生成且互不共享数组", () => {
  const a = defaultConfig();
  const b = defaultConfig();
  a.hiddenRows.push(["x"]);
  assert.equal(b.hiddenRows.length, 0);
});
