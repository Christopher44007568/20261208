/* 焦点路径调试器前端：采集 -> 请求 Go 服务 -> 渲染独立响应 */
window.FPDebug = {
  state: {
    open: false,
    seq: 0,
    pinnedId: "",
    savedActiveId: "",
    lastResponse: null,
    recordHistory: [],
    backStack: [],
    offline: false,
  },
  overlays: [
    { id: "new-task-dialog", label: "新建任务", modal: true, open: false, selector: "#new-task-dialog" },
  ],
  pendingChanges: [],
  observer: null,
};

const $ = (id) => document.getElementById(id);

FPDebug.nextRequestId = function nextRequestId() {
  FPDebug.state.seq += 1;
  return `browser-${Date.now()}-${FPDebug.state.seq}`;
};

FPDebug.drainChanges = function drainChanges() {
  const changes = FPDebug.pendingChanges.slice();
  FPDebug.pendingChanges = [];
  return changes;
};

FPDebug.recordChange = function recordChange(change) {
  FPDebug.pendingChanges.push(change);
};

FPDebug.api = async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  if (!response.ok) {
    const detail = await response.text();
    throw new Error(`${response.status} ${detail}`);
  }
  return {
    body: await response.json(),
    recordId: response.headers.get("X-Fpdebug-Record-Id") || "",
    raw: response,
  };
};

FPDebug.analyze = async function analyze(label, targetId = "") {
  if (!FPDebug.state.open) return;
  const request = FPDebug.collectSnapshot({
    requestId: FPDebug.nextRequestId(),
    seq: FPDebug.state.seq,
    label,
    targetId,
  });
  try {
    const { body, recordId } = await FPDebug.api("/api/focus/analyze", {
      method: "POST",
      body: JSON.stringify(request),
    });
    body.recordId = recordId;
    FPDebug.state.offline = false;
    FPDebug.state.lastResponse = body;
    FPDebug.state.recordHistory.push({
      recordId,
      requestId: body.requestId,
      label: body.mutationLabel,
    });
    FPDebug.setStatus("已连接 · record " + recordId.slice(0, 12), "ok");
    FPDebug.render(body);
    FPDebug.renderRecordPicker();
    FPDebug.keepPinnedFocus(body);
  } catch (error) {
    FPDebug.state.offline = true;
    FPDebug.setStatus("服务未连接：" + error.message, "err");
  }
};

FPDebug.keepPinnedFocus = function keepPinnedFocus(response) {
  if (!FPDebug.state.pinnedId) return;
  const pinned = response.nodes.find((node) => node.nodeId === FPDebug.state.pinnedId);
  const element = document.getElementById(FPDebug.state.pinnedId);
  if (pinned?.reachable && element && document.activeElement !== element) {
    // 固定节点：其他动态更新不允许抢走焦点。
    element.focus({ preventScroll: false });
  }
};

FPDebug.setStatus = function setStatus(text, kind) {
  const el = $("fp-status");
  el.textContent = text;
  el.className = "status " + (kind || "");
};

FPDebug.startObserver = function startObserver() {
  if (FPDebug.observer) return;
  FPDebug.observer = new MutationObserver((mutations) => {
    if (!FPDebug.state.open) return;
    let touched = false;
    for (const mutation of mutations) {
      if (mutation.target.id?.startsWith("fp-")) continue;
      for (const node of mutation.removedNodes) {
        if (node.nodeType === 1 && node.id) {
          FPDebug.recordChange({
            id: `chg-dom-${Date.now()}`,
            kind: "node-removed",
            targetId: node.id,
            selector: "#" + node.id,
            description: `DOM 变更：节点 #${node.id} 被移除，焦点路径需要重算`,
          });
          touched = true;
        }
      }
      if (mutation.type === "attributes" && mutation.target.nodeType === 1) {
        touched = true;
      }
    }
    if (touched) {
      clearTimeout(FPDebug.observerTimer);
      FPDebug.observerTimer = setTimeout(() => FPDebug.analyze("mutation-observer"), 120);
    }
  });
  FPDebug.observer.observe(document.body, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["hidden", "disabled", "inert", "tabindex", "aria-disabled", "aria-hidden"],
  });
};

FPDebug.openPanel = function openPanel() {
  FPDebug.state.open = true;
  FPDebug.state.savedActiveId = document.activeElement?.id || "";
  $("fpdebug-panel").hidden = false;
  $("debug-toggle").setAttribute("aria-expanded", "true");
  $("debug-toggle").textContent = "调试器运行中";
  FPDebug.startObserver();
  FPDebug.analyze("panel-open");
};

FPDebug.closePanel = function closePanel() {
  FPDebug.state.open = false;
  FPDebug.state.pinnedId = "";
  FPDebug.observer?.disconnect();
  FPDebug.observer = null;
  $("fpdebug-panel").hidden = true;
  $("fp-diff-view").hidden = true;
  $("debug-toggle").setAttribute("aria-expanded", "false");
  $("debug-toggle").textContent = "打开焦点调试器";
  document.querySelectorAll("[data-fp-highlight]").forEach((el) => el.removeAttribute("data-fp-highlight"));
  // 关闭面板恢复原页面焦点路径：回到打开面板前的元素。
  const restore = document.getElementById(FPDebug.state.savedActiveId);
  if (restore) restore.focus();
};
