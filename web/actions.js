/* 页面动作 + 调试器操作：所有变化都会触发 Go 服务重算 */

FPDebug.bindActions = function bindActions() {
  $("debug-toggle").addEventListener("click", () => {
    FPDebug.state.open ? FPDebug.closePanel() : FPDebug.openPanel();
  });
  $("fp-close").addEventListener("click", FPDebug.closePanel);

  $("btn-advanced-toggle").addEventListener("click", () => {
    const panel = $("advanced-panel");
    const opening = panel.hidden;
    panel.hidden = !opening;
    $("btn-advanced-toggle").setAttribute("aria-expanded", String(opening));
    $("btn-advanced-toggle").textContent = opening ? "收起高级选项" : "展开高级选项";
    FPDebug.recordChange({
      id: "chg-reveal-advanced",
      kind: "attr-changed",
      targetId: "region-advanced",
      selector: "#advanced-panel",
      description: opening
        ? "变更记录 chg-reveal-advanced：移除 #advanced-panel 的 hidden，高级选项展开"
        : "变更记录：恢复 #advanced-panel 的 hidden，高级选项折叠",
    });
    FPDebug.analyze(opening ? "reveal-advanced" : "hide-advanced");
  });

  $("title-input").addEventListener("input", () => {
    const valid = $("title-input").value.trim().length > 0;
    const wasDisabled = $("submit-create").disabled;
    $("submit-create").disabled = !valid;
    if (wasDisabled === !valid) return;
    FPDebug.recordChange({
      id: "chg-submit-disabled",
      kind: "control-disabled",
      targetId: "submit-create",
      selector: "#submit-create",
      description: valid
        ? "变更记录：前置必填项已完成，提交按钮解除 disabled"
        : "变更记录 chg-submit-disabled：前置必填项未完成，提交按钮保持 disabled",
    });
    FPDebug.analyze(valid ? "submit-enabled" : "submit-disabled");
  });

  $("btn-add-row").addEventListener("click", () => {
    if (document.getElementById("task-row-1004")) return;
    const li = document.createElement("li");
    li.id = "task-row-1004";
    li.innerHTML = `<span>#1004 新增的动态任务</span><button id="row-view-4">查看任务 #1004</button>`;
    document.querySelector(".task-list").appendChild(li);
    FPDebug.recordChange({
      id: "chg-add-row",
      kind: "node-inserted",
      targetId: "row-view-4",
      selector: "#task-row-1004",
      description: "变更记录 chg-add-row：动态新增任务行，新按钮进入 Tab 序列",
    });
    FPDebug.analyze("add-task-row", "row-view-4");
  });

  $("btn-remove-row").addEventListener("click", () => {
    const row = document.getElementById("task-row-1002");
    if (!row) return;
    row.remove();
    FPDebug.recordChange({
      id: "chg-remove-row",
      kind: "node-removed",
      targetId: "row-view-2",
      selector: "#task-row-1002",
      description: "变更记录 chg-remove-row：删除任务行 #1002，row-view-2 从 DOM 移除",
    });
    FPDebug.analyze("remove-task-row", "row-view-2");
  });

  $("btn-new").addEventListener("click", FPDebug.openDialog);
  $("dlg-cancel").addEventListener("click", FPDebug.closeDialog);
  document.getElementById("dialog-backdrop").addEventListener("click", (event) => {
    if (event.target.id === "dialog-backdrop") FPDebug.closeDialog();
  });
  $("dlg-confirm").addEventListener("click", FPDebug.closeDialog);

  $("fp-pin").addEventListener("click", () => {
    const current = FPDebug.state.lastResponse?.anchor?.nodeId || document.activeElement?.id;
    FPDebug.state.pinnedId = FPDebug.state.pinnedId ? "" : current;
    FPDebug.analyze(FPDebug.state.pinnedId ? "pin-current-node" : "unpin-current-node");
  });

  $("fp-replay").addEventListener("click", () => {
    const recordId = $("fp-record-select").value;
    if (recordId) FPDebug.replayRecord(recordId);
  });
  $("fp-diff").addEventListener("click", FPDebug.diffWithPrevious);

  document.addEventListener("focusin", (event) => {
    if (!FPDebug.state.open || !event.target.id) return;
    if (FPDebug.state.pinnedId && event.target.id !== FPDebug.state.pinnedId) return;
    clearTimeout(FPDebug.focusTimer);
    FPDebug.focusTimer = setTimeout(() => FPDebug.analyze("focus-move"), 150);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && FPDebug.overlays[0].open) FPDebug.closeDialog();
  });
};

FPDebug.openDialog = function openDialog() {
  const overlay = FPDebug.overlays[0];
  if (overlay.open) return;
  FPDebug.state.backStack.push({ nodeId: "btn-new", label: "新建任务" });
  overlay.open = true;
  $("dialog-backdrop").hidden = false;
  FPDebug.recordChange({
    id: "chg-modal-open",
    kind: "overlay-opened",
    targetId: "overlay-new",
    selector: "#new-task-dialog",
    description: "变更记录 chg-modal-open：打开弹层「新建任务」，焦点陷阱生效",
  });
  FPDebug.analyze("open-modal", "dlg-name");
  setTimeout(() => $("dlg-name").focus(), 0);
  FPDebug.trapFocus("new-task-dialog");
};

FPDebug.closeDialog = function closeDialog() {
  const overlay = FPDebug.overlays[0];
  if (!overlay.open) return;
  overlay.open = false;
  $("dialog-backdrop").hidden = true;
  FPDebug.recordChange({
    id: "chg-modal-close",
    kind: "overlay-closed",
    targetId: "overlay-new",
    selector: "#new-task-dialog",
    description: "变更记录：关闭弹层「新建任务」，焦点边界解除",
  });
  FPDebug.analyze("close-modal");
  const stackTop = FPDebug.state.backStack.pop();
  const returnTarget = document.getElementById(stackTop?.nodeId || "btn-new");
  returnTarget?.focus();
  FPDebug.releaseTrap();
};

FPDebug.trapFocus = function trapFocus(containerId) {
  const container = document.getElementById(containerId);
  FPDebug.trapHandler = (event) => {
    if (event.key !== "Tab" || !FPDebug.overlays[0].open) return;
    const focusables = Array.from(container.querySelectorAll("button, input, select, a[href], [tabindex]:not([tabindex='-1'])"))
      .filter((el) => !el.disabled && FPDebug.isVisible(el));
    const first = focusables[0];
    const last = focusables[focusables.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };
  document.addEventListener("keydown", FPDebug.trapHandler, true);
};

FPDebug.releaseTrap = function releaseTrap() {
  if (FPDebug.trapHandler) document.removeEventListener("keydown", FPDebug.trapHandler, true);
  FPDebug.trapHandler = null;
};

FPDebug.replayRecord = async function replayRecord(recordId) {
  try {
    const response = await fetch(`/api/focus/replay?recordId=${encodeURIComponent(recordId)}`);
    const body = await response.json();
    body.recordId = recordId;
    FPDebug.setStatus(`回放 record ${recordId.slice(0, 12)}（字节级一致）`, "ok");
    FPDebug.render(body);
  } catch (error) {
    FPDebug.setStatus("回放失败：" + error.message, "err");
  }
};

FPDebug.diffWithPrevious = async function diffWithPrevious() {
  const history = FPDebug.state.recordHistory;
  if (history.length < 2) {
    FPDebug.setStatus("至少需要两条响应才能比较", "err");
    return;
  }
  const b = history[history.length - 1];
  const a = history[history.length - 2];
  try {
    const { body } = await FPDebug.api("/api/focus/diff", {
      method: "POST",
      body: JSON.stringify({ name: "live-diff", recordA: a.recordId, recordB: b.recordId }),
    });
    FPDebug.renderDiff(body);
  } catch (error) {
    FPDebug.setStatus("差异比较失败：" + error.message, "err");
  }
};

document.addEventListener("DOMContentLoaded", FPDebug.bindActions);
