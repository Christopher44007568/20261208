// 页面状态快照对比器的纯逻辑核心：字段契约、逐字段校验、字段级差异、
// 展示格式化与本地存储小工具。不依赖 DOM，可被 node --test 直接引用。

export const SCHEMA_VERSION = "snapcmp/1";
export const FIXTURE_VERSION = "snapcmp-fixture-v1";

export const CATEGORY_ORDER = ["route", "filters", "expanded", "formDraft", "scroll"];
export const CATEGORY_NAMES = {
  route: "路由",
  filters: "筛选",
  expanded: "展开项",
  formDraft: "表单草稿",
  scroll: "滚动位置",
};

export const STATUS_LABELS = {
  "": "全部状态", pending: "待处理", shipped: "已发货", done: "已完成", cancelled: "已取消",
};
export const CHANNEL_LABELS = {
  "": "全部渠道", web: "官网", miniprogram: "小程序", store: "门店",
};
export const PRIORITY_LABELS = { low: "低", normal: "普通", high: "高" };

// 与 internal/snapcmp/types.go 的 FieldDefs 保持同一份规则。
export const SCHEMA = [
  { path: "route.hash", label: "路由 Hash", category: "route", type: "string", maxLen: 200 },
  { path: "route.path", label: "路由路径", category: "route", type: "string", maxLen: 200 },
  { path: "route.query", label: "路由查询参数", category: "route", type: "stringMap" },
  { path: "filters.keyword", label: "筛选关键词", category: "filters", type: "string", maxLen: 100 },
  { path: "filters.status", label: "订单状态筛选", category: "filters", type: "string",
    enum: ["", "pending", "shipped", "done", "cancelled"] },
  { path: "filters.channel", label: "渠道筛选", category: "filters", type: "string",
    enum: ["", "web", "miniprogram", "store"] },
  { path: "expanded", label: "展开项", category: "expanded", type: "stringArray" },
  { path: "formDraft.customer", label: "草稿客户", category: "formDraft", type: "string", maxLen: 50 },
  { path: "formDraft.product", label: "草稿产品", category: "formDraft", type: "string", maxLen: 80 },
  { path: "formDraft.quantity", label: "草稿数量", category: "formDraft", type: "int", min: 1, max: 9999 },
  { path: "formDraft.priority", label: "草稿优先级", category: "formDraft", type: "string",
    enum: ["low", "normal", "high"] },
  { path: "formDraft.note", label: "草稿备注", category: "formDraft", type: "string", maxLen: 500 },
  { path: "scroll.worklist", label: "列表滚动位置", category: "scroll", type: "int", min: 0, max: 1_000_000 },
  { path: "scroll.page", label: "页面滚动位置", category: "scroll", type: "int", min: 0, max: 1_000_000 },
];

export const FIELD_BY_PATH = Object.fromEntries(SCHEMA.map((d) => [d.path, d]));

export function defaultState() {
  return {
    route: { hash: "#/orders", path: "/orders", query: {} },
    filters: { keyword: "", status: "", channel: "" },
    expanded: [],
    formDraft: { customer: "", product: "", quantity: 1, priority: "normal", note: "" },
    scroll: { worklist: 0, page: 0 },
  };
}

export function deepEqual(a, b) {
  if (a === b) return true;
  if (typeof a !== typeof b) return false;
  if (a === null || b === null) return a === b;
  if (Array.isArray(a) || Array.isArray(b)) {
    return Array.isArray(a) && Array.isArray(b) && a.length === b.length &&
      a.every((v, i) => deepEqual(v, b[i]));
  }
  if (typeof a === "object") {
    const ka = Object.keys(a), kb = Object.keys(b);
    return ka.length === kb.length && ka.every((k) => deepEqual(a[k], b[k]));
  }
  return false;
}

export function makeId(prefix) {
  const rand = Math.random().toString(36).slice(2, 8);
  return `${prefix}_${Date.now().toString(36)}_${rand}`;
}

export function nowISO() {
  return new Date().toISOString();
}

function jsonTypeName(v) {
  if (v === null || v === undefined) return "null";
  if (Array.isArray(v)) return "数组";
  if (typeof v === "string") return "字符串";
  if (typeof v === "number") return "数字";
  if (typeof v === "boolean") return "布尔";
  if (typeof v === "object") return "对象";
  return typeof v;
}

function lookupPath(m, path) {
  let cur = m;
  const segs = path.split(".");
  for (let i = 0; i < segs.length; i++) {
    const v = cur ? cur[segs[i]] : undefined;
    if (v === undefined || v === null) return { present: false };
    if (i === segs.length - 1) return { present: true, value: v };
    if (typeof v !== "object" || Array.isArray(v)) return { present: false };
    cur = v;
  }
  return { present: false };
}

function toInt(v) {
  if (typeof v === "number" && Number.isFinite(v) && Number.isInteger(v)) return v;
  return null;
}

function validateField(def, value) {
  const issue = (path, code, message, val = value) => ({ path, label: def.label, code, message, value: val });
  if (def.type === "string") {
    if (typeof value !== "string") {
      return issue(def.path, "wrong_type", `「${def.label}」必须是字符串，实际是 ${jsonTypeName(value)}`);
    }
    if (def.maxLen && [...value].length > def.maxLen) {
      return issue(def.path, "too_long", `「${def.label}」长度超过上限 ${def.maxLen}`);
    }
    if (def.enum && !def.enum.includes(value)) {
      return issue(def.path, "invalid_enum",
        `「${def.label}」取值 ${JSON.stringify(value)} 不在允许范围（${def.enum.map((e) => e || "空").join(" / ")}）`);
    }
    if (def.path === "route.hash" && (!value.startsWith("#/") || value.trim() === "#/")) {
      return issue(def.path, "bad_format", "路由 Hash 必须以 #/ 开头，例如 #/orders");
    }
    if (def.path === "route.path" && !value.startsWith("/")) {
      return issue(def.path, "bad_format", "路由路径必须以 / 开头，例如 /orders");
    }
    return null;
  }
  if (def.type === "int") {
    const n = toInt(value);
    if (n === null) {
      return issue(def.path, "wrong_type", `「${def.label}」必须是整数，实际是 ${jsonTypeName(value)}`);
    }
    if (n < def.min || n > def.max) {
      return issue(def.path, "out_of_range", `「${def.label}」值 ${n} 超出允许范围 [${def.min}, ${def.max}]`);
    }
    return null;
  }
  if (def.type === "stringArray") {
    if (!Array.isArray(value)) {
      return issue(def.path, "wrong_type", `「${def.label}」必须是字符串数组，实际是 ${jsonTypeName(value)}`);
    }
    for (let i = 0; i < value.length; i++) {
      if (typeof value[i] !== "string") {
        return {
          path: `${def.path}[${i}]`, label: def.label, code: "wrong_type",
          message: `「${def.label}」第 ${i + 1} 项必须是展开项 ID 字符串，实际是 ${jsonTypeName(value[i])}`,
          value: value[i],
        };
      }
    }
    return null;
  }
  if (def.type === "stringMap") {
    if (typeof value !== "object" || Array.isArray(value) || value === null) {
      return issue(def.path, "wrong_type", `「${def.label}」必须是键值对象，实际是 ${jsonTypeName(value)}`);
    }
    for (const key of Object.keys(value).sort()) {
      if (typeof value[key] !== "string") {
        return {
          path: `${def.path}.${key}`, label: def.label, code: "wrong_type",
          message: `「${def.label}」查询参数 ${JSON.stringify(key)} 的值必须是字符串，实际是 ${jsonTypeName(value[key])}`,
          value: value[key],
        };
      }
    }
  }
  return null;
}

function assignValidated(state, def, value) {
  switch (def.path) {
    case "route.hash": state.route.hash = value; break;
    case "route.path": state.route.path = value; break;
    case "route.query": state.route.query = { ...value }; break;
    case "filters.keyword": state.filters.keyword = value; break;
    case "filters.status": state.filters.status = value; break;
    case "filters.channel": state.filters.channel = value; break;
    case "expanded": state.expanded = [...value]; break;
    case "formDraft.customer": state.formDraft.customer = value; break;
    case "formDraft.product": state.formDraft.product = value; break;
    case "formDraft.quantity": state.formDraft.quantity = value; break;
    case "formDraft.priority": state.formDraft.priority = value; break;
    case "formDraft.note": state.formDraft.note = value; break;
    case "scroll.worklist": state.scroll.worklist = value; break;
    case "scroll.page": state.scroll.page = value; break;
  }
}

// validateDocument 校验完整快照信封或直接的状态对象，返回清洗状态与逐字段问题。
export function validateDocument(raw) {
  const state = defaultState();
  const issues = [];
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) {
    return {
      ok: false, state,
      issues: [{ path: "$", code: "not_object", message: `快照文档必须是 JSON 对象，实际类型为 ${jsonTypeName(raw)}`, value: raw }],
      corruptPaths: ["$"],
    };
  }
  let stateMap = raw.state;
  const isEnvelope = "state" in raw || "id" in raw || "createdAt" in raw || "schemaVersion" in raw;
  if (!(typeof stateMap === "object" && stateMap !== null && !Array.isArray(stateMap))) {
    if (isEnvelope) {
      issues.push({ path: "state", code: "missing", message: "快照缺少 state 对象，无法读取页面状态" });
      stateMap = {};
    } else {
      stateMap = raw;
    }
  }
  const corruptSet = new Set();
  for (const def of SCHEMA) {
    const found = lookupPath(stateMap, def.path);
    if (!found.present) {
      issues.push({ path: def.path, label: def.label, code: "missing",
        message: `缺少字段「${def.label}」（${def.path}）` });
      corruptSet.add(def.path);
      continue;
    }
    const problem = validateField(def, found.value);
    if (problem) {
      issues.push(problem);
      corruptSet.add(def.path);
      if (problem.path !== def.path) corruptSet.add(problem.path);
    } else {
      assignValidated(state, def, found.value);
    }
  }
  return { ok: issues.length === 0, state, issues, corruptPaths: [...corruptSet].sort() };
}

export function validateJSONText(text) {
  let raw;
  try {
    raw = JSON.parse(text);
  } catch (err) {
    return {
      ok: false, state: defaultState(),
      issues: [{ path: "$", code: "json_syntax", message: `JSON 解析失败：${err.message}` }],
      corruptPaths: ["$"],
    };
  }
  return validateDocument(raw);
}

// fieldLabelForPath 把带下标/键的损坏路径翻译成人话字段名。
export function fieldLabelForPath(path) {
  if (FIELD_BY_PATH[path]) return FIELD_BY_PATH[path].label;
  const indexed = path.match(/^expanded\[(\d+)]$/);
  if (indexed) return `展开项第 ${Number(indexed[1]) + 1} 项`;
  const queryKey = path.match(/^route\.query\.(.+)$/);
  if (queryKey) return `路由查询参数 ${queryKey[1]}`;
  return path;
}

export function enumDisplay(path, value) {
  if (path === "filters.status") return STATUS_LABELS[value] ?? String(value);
  if (path === "filters.channel") return CHANNEL_LABELS[value] ?? String(value);
  if (path === "formDraft.priority") return PRIORITY_LABELS[value] ?? String(value);
  return value;
}

// formatValue 把任意快照值格式化成可展示文本。
export function formatValue(path, value) {
  if (value === undefined || value === null) return "（缺失）";
  if (typeof value === "string") {
    if (["filters.status", "filters.channel", "formDraft.priority"].includes(path)) {
      return enumDisplay(path, value);
    }
    if (value === "") return "（空）";
    return value;
  }
  if (Array.isArray(value)) {
    return value.length ? value.join("、") : "（空数组）";
  }
  if (typeof value === "object") {
    const entries = Object.entries(value);
    return entries.length ? entries.map(([k, v]) => `${k}=${v}`).join("，") : "（空对象）";
  }
  return String(value);
}

// 本地存储工具：隐私模式或文件协议下降级为内存对象。
const memoryStore = new Map();
export function storageGet(key, fallback) {
  try {
    const raw = globalThis.localStorage?.getItem(key);
    if (raw === null || raw === undefined) return fallback;
    return JSON.parse(raw);
  } catch {
    return memoryStore.has(key) ? memoryStore.get(key) : fallback;
  }
}
export function storageSet(key, value) {
  try {
    globalThis.localStorage?.setItem(key, JSON.stringify(value));
  } catch {
    memoryStore.set(key, value);
  }
}
export function storageRemove(key) {
  try { globalThis.localStorage?.removeItem(key); } catch { memoryStore.delete(key); }
}
