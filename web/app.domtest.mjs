// 无浏览器环境下的集成验证：用最小 DOM 桩驱动 app.js 的状态流转。
// 真实 DOM 渲染逻辑由 renderCell 等纯函数测试 + 手动冒烟覆盖。
import assert from "node:assert/strict";
import { test } from "node:test";

class El {
  constructor(tag = "div") {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.classList = new Set();
    this.dataset = {};
    this._text = "";
    this.style = {};
    this.value = "";
  }
  get textContent() { return this._text; }
  set textContent(v) { this._text = String(v); }
  set innerHTML(v) { if (v === "") this.children = []; }
  get innerHTML() { return ""; }
  appendChild(child) { this.children.push(child); return child; }
  replaceChildren(...kids) { this.children = kids; }
  // 应用代码会清空后重建选项，保留同一桩对象的引用即可。
  addEventListener(type, fn) { (this._listeners ||= {})[type] = fn; }
  dispatch(type, event = {}) { this._listeners?.[type]?.({ target: this, ...event }); }
  showModal() {}
  querySelector() { return null; }
}

const ids = {};
const makeId = (id) => (ids[id] ||= new El("div"));

globalThis.document = {
  getElementById: makeId,
  createElement: (tag) => new El(tag),
  createTextNode: (text) => ({ text, textContent: text }),
  querySelector: () => null,
};
globalThis.structuredClone = (v) => JSON.parse(JSON.stringify(v));
globalThis.CSS = { escape: (v) => v.replace(/["\\]/g, "\\$&") };

let mode = "full";
globalThis.fetch = async (path, init) => {
  const rawBody = typeof path === "string" ? init?.body : path.body;
  const url = typeof path === "string" ? path : path.url;
  const body = rawBody ? JSON.parse(rawBody) : {};
  if (url === "/api/schema") {
    return resp({
      rows: [
        { path: ["华东"], label: "华东", depth: 0 },
        { path: ["华东", "上海店"], label: "上海店", depth: 1 },
      ],
      cols: [
        { path: ["电子"], label: "电子", depth: 0 },
        { path: ["电子", "手机"], label: "手机", depth: 1 },
      ],
      measures: ["amount", "quantity"],
      methods: ["count", "sum", "avg", "min", "max", "unique"],
    });
  }
  if (url === "/api/facts") return resp({ facts: [{ id: 1 }] });
  if (url === "/api/delta") {
    mode = "delta";
    const changed = body.current.leafMethod !== body.previous.leafMethod;
    return resp({
      revision: body.current.revision,
      config: body.current,
      partial: true,
      gaps: [],
      cells: changed
        ? cells.filter((c) => c.rowDepth === 1 && c.colDepth === 1)
            .map((c) => {
              const next = { ...c, method: body.current.leafMethod, status: "value" };
              next.rowKey = c.rowKey;
              next.colKey = c.colKey;
              return next;
            })
        : [],
    });
  }
  return resp({
    revision: body.revision, config: body, partial: false,
    cells: mode === "full" ? cells : cells.map((c) => ({ ...c })),
    gaps: body.hiddenCols?.length
      ? [{ kind: "hiddenContribution", axis: "col", path: body.hiddenCols[0],
          factCount: 3, reason: "隐藏仍参与聚合" }]
      : [],
  });
};
function resp(v) {
  return { ok: true, json: async () => v };
}

const cells = [];
const push = (rowKey, colKey, rowDepth, colDepth, status, value, method = "sum", extra = {}) =>
  cells.push({
    rowKey, colKey, rowPath: rowKey.split("/"), colPath: colKey.split("/"),
    rowDepth, colDepth, status, value, samples: 1, missing: 0, method, ...extra,
  });

push("华东", "电子", 0, 0, "value", 200);
push("华东", "电子/手机", 0, 1, "value", 120);
push("华东/上海店", "电子", 1, 0, "value", 80);
push("华东/上海店", "电子/手机", 1, 1, "zero", 0);

const app = await import("./app.js");
await new Promise((r) => setTimeout(r, 10));

test("初始化后渲染全量单元格并保持选择键", () => {
  assert.ok(ids["status-text"].textContent.length > 0);
  // 模拟用户选择两个稳定键
  app.debug.toggleSelection("华东/上海店||电子/手机");
  app.debug.toggleSelection("华东||电子");
  assert.equal(app.debug.getSelection().size, 2);
});

test("切换叶子口径走增量，选择不丢失且只替换叶子单元格", async () => {
  const before = app.debug.getCells().length;
  const leafSelect = document.getElementById("leaf-method");
  leafSelect.value = "count";
  leafSelect.dispatch("change");
  await new Promise((r) => setTimeout(r, 10));
  const after = app.debug.getCells();
  assert.equal(after.length, before);
  const leaf = after.find((c) => c.rowKey === "华东/上海店" && c.colKey === "电子/手机");
  assert.equal(leaf.method, "count");
  const sub = after.find((c) => c.rowKey === "华东" && c.colKey === "电子");
  assert.equal(sub.method, "sum"); // 小计不受叶子口径影响
  assert.equal(app.debug.getSelection().size, 2); // 选择保持
});

test("筛选变化触发全量重算，缺口单列且选择仍保持", async () => {
  await app.debug.applyFilter("hiddenCols", [["电子", "手机"]]);
  const gaps = app.debug.getGaps();
  assert.equal(gaps.length, 1);
  assert.equal(gaps[0].kind, "hiddenContribution");
  assert.equal(app.debug.getSelection().size, 2);
});
