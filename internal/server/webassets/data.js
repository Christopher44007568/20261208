export const SCHEMA_VERSION = 2;

export function sampleProject() {
  return {
    schemaVersion: SCHEMA_VERSION,
    id: "order-machine",
    name: "订单审核流程",
    initialState: "draft",
    states: [
      { id: "draft", label: "草稿", x: 60, y: 160, final: false },
      { id: "review", label: "审核中", x: 320, y: 80, final: false },
      { id: "rework", label: "退回修改", x: 320, y: 300, final: false },
      { id: "published", label: "已发布", x: 620, y: 160, final: true },
    ],
    actions: [
      { id: "incTries", label: "尝试次数+1", kind: "assign", target: "tries", expr: "tries + 1" },
      { id: "markFlag", label: "标记通过", kind: "assign", target: "approved", expr: "true" },
      { id: "notify", label: "发出通知", kind: "emit", event: "reviewed" },
    ],
    variables: [
      { id: "tries", type: "number", value: 0 },
      { id: "approved", type: "bool", value: false },
    ],
    transitions: [
      {
        id: "t-submit", source: "draft", target: "review", event: "submit",
        guard: "", priority: 10, actions: ["incTries"], isDefault: false,
      },
      {
        id: "t-approve", source: "review", target: "published", event: "result",
        guard: "approved == true", priority: 10, actions: ["notify", "markFlag"], isDefault: false,
      },
      {
        id: "t-reject", source: "review", target: "rework", event: "result",
        guard: "approved == false && tries < 3", priority: 5, actions: ["notify"], isDefault: false,
      },
      {
        id: "t-default-back", source: "review", target: "draft", event: "",
        guard: "", priority: 1, actions: [], isDefault: true,
      },
      {
        id: "t-resubmit", source: "rework", target: "review", event: "submit",
        guard: "", priority: 10, actions: ["incTries"], isDefault: false,
      },
    ],
    scenarios: [
      {
        id: "sc-1",
        name: "驳回后重新提交并通过",
        variables: { tries: 0, approved: false },
        events: ["submit", "result", "submit", "result"],
      },
    ],
  };
}

// A v1 payload containing an undeclared effect, so the pending mapping area
// is exercised on import.
export function legacyProject() {
  return {
    schemaVersion: 1,
    name: "旧版审批流",
    entry: "start",
    nodes: [
      { id: "start", title: "开始", x: 80, y: 120, end: false },
      { id: "finish", title: "结束", x: 480, y: 120, end: true },
    ],
    links: [
      {
        id: "l-go", from: "start", to: "finish", on: "approve", when: "",
        rank: 1, effects: ["legacyAudit", "legacyLog"], fallback: false,
      },
    ],
    effects: [
      { id: "legacyAudit", title: "审计", type: "emit", signal: "audited" },
      // legacyLog is intentionally missing -> goes to the mapping area.
    ],
    vars: [
      { id: "counter", kind: "number", init: 0 },
    ],
  };
}

export function uid(prefix) {
  return `${prefix}-${Math.random().toString(36).slice(2, 8)}`;
}
