/* Node 冒烟测试：node web/smoke-test.js
 * 验证前端采集 -> Go API 契约 -> 渲染 -> 固定节点 -> 回放/差异的完整流程。 */
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const { createDom } = require("./smoke-dom.js");

const dom = createDom();
const records = new Map();
let recordSeq = 0;
const analyzeResponses = [];

function cannedAnalyzeResponse(request) {
  const blocked = request.nodes
    .filter((node) => !node.visible || node.disabled || (request.overlays[0]?.open && node.inOverlayId !== "new-task-dialog"))
    .map((node) => ({
      nodeId: node.id,
      label: node.label,
      reachable: false,
      blockers: [{ code: node.disabled ? "control-disabled" : node.hiddenAttr ? "hidden-attr" : "overlay-trap", message: "测试原因：" + node.id }],
      alternatives: [{ kind: "script-focus", targetId: node.id, label: node.label, description: "测试替代入口", steps: ["步骤一"] }],
    }));
  return {
    schemaVersion: "fpdebug/v1",
    requestId: request.requestId,
    mutationLabel: request.mutationLabel,
    anchor: { nodeId: request.pinnedId || request.activeId, label: "锚点", pinned: Boolean(request.pinnedId), reachable: true },
    tabOrder: request.nodes.filter((node) => node.visible && !node.disabled).map((node, index) => ({
      order: index + 1, nodeId: node.id, label: node.label, reachable: true, scope: "global", blockerCodes: [],
    })),
    nodes: request.nodes.map((node) => {
      const bad = blocked.find((item) => item.nodeId === node.id);
      return bad || { nodeId: node.id, label: node.label, reachable: true, inTabOrder: true, tabOrder: 1, blockers: [], alternatives: [], path: ["搜索任务"] };
    }),
    hidden: blocked,
    overlay: { active: Boolean(request.overlays[0]?.open), overlayId: "new-task-dialog", label: "新建任务", inside: ["dlg-name"], outsideCount: 9, outsideSample: ["search"] },
    backStack: request.backStack,
    changes: request.changes,
    stats: { total: request.nodes.length, reachable: request.nodes.length - blocked.length, blocked: blocked.length, inTabOrder: 1, overlayBlocked: 0, hiddenCount: blocked.length },
  };
}

const context = {
  console,
  window: {},
  document: dom.document,
  getComputedStyle: (el) => el.style,
  location: { href: "http://localhost/test" },
  setTimeout: (fn) => { fn(); return 0; },
  clearTimeout() {},
  fetch: async (url, options = {}) => {
    if (url.includes("/diff")) {
      const { recordA, recordB } = JSON.parse(options.body);
      return {
        ok: true, status: 200,
        headers: { get: () => null },
        json: async () => ({
          name: "live-diff",
          a: { mutationLabel: "A" }, b: { mutationLabel: "B" },
          summary: { total: 1, traceable: 1 },
          entries: [{ kind: "reason-added", severity: "blocker", label: "控件", before: "无", after: "有", detail: "差异", source: { description: "变更源", recordId: recordB, requestId: "b" } }],
        }),
      };
    }
    if (url.includes("/analyze")) {
      const request = JSON.parse(options.body);
      const body = cannedAnalyzeResponse(request);
      const recordId = `rec-${String(++recordSeq).padStart(6, "0")}-test`;
      records.set(recordId, JSON.stringify(body));
      analyzeResponses.push({ request, body, recordId });
      return { ok: true, status: 200, headers: { get: (name) => (name === "X-Fpdebug-Record-Id" ? recordId : null) }, json: async () => body };
    }
    if (url.includes("/replay")) {
      const id = url.includes("recordId=") ? url.split("recordId=")[1].split("&")[0] : "";
      return { ok: true, status: 200, json: async () => JSON.parse(records.get(id)) };
    }
    throw new Error("unknown url " + url);
  },
  MutationObserver: class {
    observe() {}
    disconnect() {}
  },
};
context.window = context;
context.globalThis = context;
vm.createContext(context);

for (const file of ["app.js", "collect.js", "render.js", "actions.js"]) {
  const code = fs.readFileSync(path.join(__dirname, file), "utf8");
  vm.runInContext(code, context, { filename: file });
}

const FP = context.window.FPDebug;
const assert = (condition, message) => {
  if (!condition) throw new Error("断言失败: " + message);
};

(async () => {
  FP.state.open = true;
  const first = FP.collectSnapshot({ requestId: "r1", seq: 1, label: "baseline" });
  assert(first.nodes.length >= 10, "快照应采集全部潜在控件");
  assert(first.nodes.find((n) => n.id === "adv-tags").hiddenAttr === true, "adv-tags 应被标记 hidden");
  assert(first.nodes.find((n) => n.id === "submit-create").disabled === true, "submit 应被标记 disabled");

  await FP.analyze("baseline");
  assert(FP.state.lastResponse.hidden.length >= 2, "应渲染不可达控件及具体原因");
  assert(FP.state.recordHistory.length === 1, "应保存独立响应记录");

  FP.state.pinnedId = "search";
  await FP.analyze("pin-current-node");
  assert(FP.state.lastResponse.anchor.pinned === true, "固定节点后锚点必须保持 pinned");
  assert(FP.state.lastResponse.anchor.nodeId === "search", "固定节点不能被其他更新抢走");

  FP.overlays[0].open = true;
  await FP.analyze("open-modal");
  assert(FP.state.lastResponse.overlay.active === true, "弹层边界应生效");

  const before = FP.state.recordHistory.length;
  await FP.replayRecord(FP.state.recordHistory[0].recordId);
  assert(FP.state.recordHistory.length === before, "回放不应产生新记录");

  await FP.diffWithPrevious();
  assert(dom.registry.get("fp-diff-view").hidden !== true, "差异视图应显示且带来源");
  assert(dom.registry.get("fp-diff-list").childNodes.length === 1, "差异条目应被渲染");

  FP.closePanel();
  assert(FP.state.open === false && FP.state.pinnedId === "", "关闭面板应复位调试状态");
  console.log("smoke-test OK: 采集/重算/固定/弹层/回放/差异/关闭 全部通过");
})().catch((error) => {
  console.error(error);
  process.exit(1);
});
