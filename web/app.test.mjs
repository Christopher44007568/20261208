import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

// 极简 DOM 桩：只实现 app.js 启动期与增量更新期用到的接口。
function makeEl(id = "") {
  return {
    id,
    value: "",
    innerHTML: "",
    textContent: "",
    className: "",
    dataset: {},
    disabled: false,
    checked: false,
    selectedIndex: 0,
    children: [],
    _listeners: {},
    classList: {
      add() {}, remove() {},
    },
    _rows: [],
    querySelector(sel) {
      const key = sel.match(/data-key="([^"]+)"/)?.[1];
      if (key) return this._rows.find((r) => r.dataset.key === key) || null;
      return makeEl();
    },
    querySelectorAll() { return this._rows; },
    appendChild(child) { this._rows.push(child); this.children.push(child); },
    remove() {},
    addEventListener(type, fn) { this._listeners[type] = fn; },
    closest() { return null; },
    click() {},
    get offsetWidth() { return 1; },
  };
}

const elements = new Map();
const documentStub = {
  getElementById(id) {
    if (!elements.has(id)) {
      const el = makeEl(id);
      // explainTable 的 tbody 才需要行存储能力
      if (id === "explainTable") {
        const tbody = makeEl("tbody");
        tbody.dataset = {};
        el.querySelector = () => tbody;
      }
      elements.set(id, el);
    }
    return elements.get(id);
  },
  createElement() {
    const el = makeEl();
    el.remove = function () {
      const parent = elements.get("explainTable").querySelector();
      parent._rows = parent._rows.filter((r) => r !== el);
    };
    return el;
  },
};

const context = {
  document: documentStub,
  window: {},
  fetch: async () => ({
    headers: { get: () => null },
    ok: true,
    status: 200,
    json: async () => ({}),
  }),
  setInterval: () => 0,
  clearInterval: () => {},
  setTimeout: (fn) => 0,
  clearTimeout: () => {},
  console,
};
context.globalThis = context;
vm.createContext(context);

const here = dirname(fileURLToPath(import.meta.url));
const code = readFileSync(join(here, "app.js"), "utf8");
vm.runInContext(code, context);

// 顶层 const/let 不会挂到 context 对象上，通过求值获取绑定。
const get = (name) => vm.runInContext(name, context);
const appState = get("state");

const seed = {
  "zh-CN": { greeting: "你好（简体）", "login.button": "", "regional.only": "仅地区变体存在", "legacy.hint": "" },
  zh: { greeting: "你好", "login.button": "登入", logout: "", "base.only": "仅基础语言存在", "legacy.hint": "" },
  en: { greeting: "Hello", "login.button": "Sign in", logout: "Sign out", "settings.title": "Settings", "legacy.hint": "" },
};

test("fallbackChain: 地区变体 -> 基础语言 -> 默认语言并去重", () => {
  assert.deepEqual([...get("fallbackChain")("zh-CN", "en")], ["zh-CN", "zh", "en"]);
  assert.deepEqual([...get("fallbackChain")("en-US", "en")], ["en-US", "en"]);
});

test("explain: 空字符串已定义但不作为有效回退", () => {
  const exp = get("explain")(seed, "en", "zh-CN", "login.button");
  assert.equal(exp.found, true);
  assert.equal(exp.resolvedLocale, "zh");
  assert.equal(exp.chain[0].status, "empty");
  assert.equal(exp.chain[1].status, "hit");
});

test("explain: 所有来源都是空字符串时判定缺失", () => {
  const exp = get("explain")(seed, "en", "zh-CN", "legacy.hint");
  assert.equal(exp.found, false);
  assert.ok(exp.chain.every((s) => s.status === "empty"));
});

test("explain: 缺失 + 空串 + 命中的完整回退顺序", () => {
  const exp = get("explain")(seed, "en", "zh-CN", "logout");
  assert.deepEqual([...exp.chain.map((s) => s.status)], ["missing", "empty", "hit"]);
  assert.equal(exp.resolvedLocale, "en");
});

test("affectedKeys: 只返回链上来源内可能变化的键", () => {
  const affected = get("affectedKeys")(seed, "en", "zh-CN", "zh-CN", "login.button");
  assert.ok(affected.includes("login.button"));
  assert.ok(affected.includes("greeting"));
  // zh 的键不在 zh-CN 来源内，不应被算作本次受影响键
  assert.ok(!affected.includes("base.only"));
  // 链外地区改动只影响该键本身
  const offChain = get("affectedKeys")(seed, "en", "zh-CN", "fr", "login.button");
  assert.equal(offChain.length, 1);
  assert.equal(offChain[0], "login.button");
});

test("增量重算不增加全量刷新计数", () => {
  appState.catalog = structuredClone(seed);
  appState.working = structuredClone(seed);
  appState.defaultLocale = "en";
  appState.locale = "zh-CN";
  appState.rows = new Map();
  appState.stats = { fullRefreshes: 0, incrementalRuns: 0, lastRecomputed: 0, total: 0 };

  // 模拟一次全量加载
  get("rebuildAllRows")("初始加载");
  assert.equal(appState.stats.fullRefreshes, 1);

  // 删除地区变体中的 greeting，应恢复 zh 候选且只增量更新
  delete appState.working["zh-CN"].greeting;
  get("recomputeAffected")(["greeting"], "删除来源对象");
  assert.equal(appState.stats.fullRefreshes, 1, "删除来源对象不能触发全量刷新");
  assert.equal(appState.stats.incrementalRuns, 1);
  assert.equal(appState.stats.lastRecomputed, 1);
  const exp = appState.rows.get("greeting");
  assert.equal(exp.resolvedLocale, "zh");
  assert.equal(exp.value, "你好");
  assert.equal(exp.chain[0].status, "missing");
});
