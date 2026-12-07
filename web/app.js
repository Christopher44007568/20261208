import {
  STRATEGIES,
  STRATEGY_LABELS,
  buildTestPayload,
  checkpointFocusId,
  computeMenuGeometry,
  detectCapabilities,
  isPositionInsideViewport,
  normalizeMenuState,
  resolveStrategy,
  testStatusTone,
} from "./popover-core.js";

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const refs = {
  healthBadge: $("#healthBadge"),
  healthText: $("#healthText"),
  strategyGrid: $(".strategy-grid"),
  strategyNotice: $("#strategyNotice"),
  runAllTests: $("#runAllTests"),
  stageScroll: $("#stageScroll"),
  stageCanvas: $("#stageCanvas"),
  positionStatus: $("#positionStatus"),
  zoomLabel: $("#zoomLabel"),
  zoomIn: $("#zoomIn"),
  zoomOut: $("#zoomOut"),
  zoomReset: $("#zoomReset"),
  menuTrigger: $("#menuTrigger"),
  fallbackTrigger: $("#fallbackTrigger"),
  fallbackNotice: $("#fallbackNotice"),
  menu: $("#commandMenu"),
  menuDraft: $("#menuDraft"),
  menuChoiceInputs: $$('input[name="menuChoice"]'),
  flagPin: $("#flagPin"),
  flagNotify: $("#flagNotify"),
  menuStrategyBadge: $("#menuStrategyBadge"),
  menuSyncState: $("#menuSyncState"),
  fallbackBanner: $("#fallbackBanner"),
  menuClose: $("#menuClose"),
  menuCancel: $("#menuCancel"),
  menuApply: $("#menuApply"),
  stateStrategy: $("#stateStrategy"),
  stateDraft: $("#stateDraft"),
  stateChoice: $("#stateChoice"),
  stateFlags: $("#stateFlags"),
  stateRevision: $("#stateRevision"),
  stateContinuity: $("#stateContinuity"),
  checkpointName: $("#checkpointName"),
  saveCheckpoint: $("#saveCheckpoint"),
  rollbackOldCheckpoint: $("#rollbackOldCheckpoint"),
  checkpointList: $("#checkpointList"),
  eventLog: $("#eventLog"),
  clearEvents: $("#clearEvents"),
  testRows: $("#testRows"),
  contractResult: $("#contractResult"),
  contractTitle: $("#contractTitle"),
  contractJSON: $("#contractJSON"),
  retryLastTest: $("#retryLastTest"),
  toast: $("#toast"),
};

const capabilities = detectCapabilities(window);
const ZOOM_LEVELS = [0.75, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2];
const CHECKPOINT_KEY = "popover-compat-checkpoints-v1";
const flags = {
  isOpen: false,
  activeStrategy: "native",
  effectiveStrategy: "native",
  requestedStrategy: "native",
  runtimeFallback: "",
  returnFocusTarget: null,
  lastMenuFocusId: "menu-draft",
  repositionCount: 0,
  lastPositionReason: "initial",
  zoomIndex: 2,
  toastTimer: 0,
  testBusy: false,
  probeBusy: false,
};

let menuState = normalizeMenuState({
  draft: "",
  choice: "insert",
  flags: { pin: false, notify: false },
  revision: 0,
});
let checkpoints = [];
let checkpointSequence = 0;
let geometry = null;
let repositionFrame = 0;
let resizeObserver = null;
let lastTestPayload = null;
let lastTestStrategy = "";

const choiceLabels = { insert: "插入", replace: "替换", append: "追加" };
const strategyById = Object.fromEntries(STRATEGIES.map((item) => [item.id, item]));
const focusableSelector = [
  "textarea",
  "input:not([type='hidden']):not([disabled])",
  "button:not([disabled])",
  "a[href]",
  "[tabindex]:not([tabindex='-1'])",
].join(",");

function currentResolution(strategy = flags.activeStrategy) {
  return resolveStrategy(strategy, capabilities);
}

function addEvent(message, tone = "") {
  const item = document.createElement("li");
  item.className = "event-item";
  if (tone) item.dataset.tone = tone;
  const time = new Date().toLocaleTimeString("zh-CN", { hour12: false });
  item.innerHTML = `<span class="event-time">${time}</span><span>${escapeHTML(message)}</span>`;
  refs.eventLog.prepend(item);
  while (refs.eventLog.children.length > 30) {
    refs.eventLog.lastElementChild.remove();
  }
}

function escapeHTML(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function showToast(message, warning = false) {
  clearTimeout(flags.toastTimer);
  refs.toast.textContent = message;
  refs.toast.classList.toggle("is-warning", warning);
  refs.toast.hidden = false;
  flags.toastTimer = window.setTimeout(() => {
    refs.toast.hidden = true;
  }, 2800);
}

function frame() {
  return new Promise((resolve) => requestAnimationFrame(resolve));
}

function readMenuState() {
  const selected = refs.menuChoiceInputs.find((input) => input.checked);
  return {
    draft: refs.menuDraft.value,
    choice: selected?.value || "insert",
    flags: {
      pin: refs.flagPin.checked,
      notify: refs.flagNotify.checked,
    },
    revision: menuState.revision,
  };
}

function syncMenuState({ touchRevision = true } = {}) {
  const previous = JSON.stringify(menuState);
  menuState = readMenuState();
  if (touchRevision && JSON.stringify({
    draft: menuState.draft,
    choice: menuState.choice,
    flags: menuState.flags,
  }) !== JSON.stringify({
    draft: JSON.parse(previous).draft,
    choice: JSON.parse(previous).choice,
    flags: JSON.parse(previous).flags,
  })) {
    menuState.revision += 1;
  }
  renderStateSummary();
}

function applyStateToMenu() {
  refs.menuDraft.value = menuState.draft;
  for (const input of refs.menuChoiceInputs) {
    input.checked = input.value === menuState.choice;
  }
  refs.flagPin.checked = menuState.flags.pin;
  refs.flagNotify.checked = menuState.flags.notify;
  refs.menuSyncState.textContent = `草稿会同步到三条策略 · 修订 ${menuState.revision}`;
}

function renderStateSummary() {
  const draft = menuState.draft.trim();
  refs.stateDraft.textContent = draft
    ? `${draft.length > 34 ? `${draft.slice(0, 34)}…` : draft}`
    : "（空）";
  refs.stateDraft.title = menuState.draft;
  refs.stateChoice.textContent = choiceLabels[menuState.choice];
  const enabled = [];
  if (menuState.flags.pin) enabled.push("置顶");
  if (menuState.flags.notify) enabled.push("通知");
  refs.stateFlags.textContent = enabled.length ? enabled.join(" / ") : "无";
  refs.stateRevision.textContent = String(menuState.revision);

  const label = STRATEGY_LABELS[flags.requestedStrategy];
  refs.stateStrategy.textContent = flags.effectiveStrategy === flags.requestedStrategy
    ? label
    : `${label} → ${STRATEGY_LABELS[flags.effectiveStrategy]}`;
}

function capabilityStatus(strategy) {
  if (strategy === "native") {
    return capabilities.nativePopover
      ? { text: "可用", className: "is-supported" }
      : { text: "不可用 · 自动回退", className: "is-unsupported" };
  }
  if (strategy === "anchor") {
    return capabilities.cssAnchor
      ? { text: "可用", className: "is-supported" }
      : { text: "不可用 · 自动回退", className: "is-unsupported" };
  }
  return { text: "始终可用", className: "is-always" };
}

function renderStrategyButtons() {
  const active = flags.requestedStrategy;
  refs.strategyGrid.innerHTML = STRATEGIES.map((strategy, index) => {
    const capability = capabilityStatus(strategy.id);
    const pressed = strategy.id === active;
    return `
      <button class="strategy-card${pressed ? " is-active" : ""}" type="button"
              data-strategy="${strategy.id}" aria-pressed="${pressed}">
        <span class="strategy-order">${String.fromCharCode(65 + index)}</span>
        <span class="strategy-name">${strategy.label}</span>
        <span class="strategy-desc">${
          strategy.id === "native"
            ? "Top Layer + 原生生命周期"
            : strategy.id === "anchor"
              ? "CSS anchor() + 自动翻转"
              : "getBoundingClientRect() 重定位"
        }</span>
        <span class="capability-pill ${capability.className}" data-capability="${strategy.id}">
          ${capability.text}
        </span>
      </button>`;
  }).join("");
}

function renderStrategyPresentation() {
  const resolution = currentResolution(flags.requestedStrategy);
  flags.effectiveStrategy = flags.runtimeFallback ? "measure" : resolution.effective;
  for (const button of $$("[data-strategy]", refs.strategyGrid)) {
    const pressed = button.dataset.strategy === flags.requestedStrategy;
    button.classList.toggle("is-active", pressed);
    button.setAttribute("aria-pressed", String(pressed));
  }
  document.body.dataset.activeStrategy = flags.effectiveStrategy;

  refs.menu.classList.remove("is-native", "is-anchor", "is-measure");
  refs.menu.classList.add(`is-${flags.effectiveStrategy}`);
  refs.menuStrategyBadge.textContent = STRATEGY_LABELS[flags.effectiveStrategy];
  refs.menuStrategyBadge.classList.toggle(
    "is-degraded",
    flags.effectiveStrategy !== flags.requestedStrategy,
  );

  const notice = flags.runtimeFallback
    || (!resolution.supported ? resolution.reason : "");
  if (notice) {
    refs.strategyNotice.textContent = `${notice}。菜单仍可操作，替代入口保持可见，不计为业务失败。`;
    refs.strategyNotice.classList.add("is-warning");
    refs.fallbackNotice.hidden = false;
    refs.fallbackNotice.textContent = `${notice}；可通过“替代入口（测量回退）”继续。`;
  } else {
    refs.strategyNotice.textContent = "当前路径可用；拖动滚动条、缩放或切换策略时不会重建菜单状态。";
    refs.strategyNotice.classList.remove("is-warning");
    refs.fallbackNotice.hidden = true;
    refs.fallbackNotice.textContent = "";
  }

  if (flags.isOpen) {
    refs.fallbackBanner.hidden = !notice;
    refs.fallbackBanner.textContent = notice || "";
  } else {
    refs.fallbackBanner.hidden = true;
  }
  renderStateSummary();
}

function applyStrategy(strategy, { openIfWasOpen = true } = {}) {
  if (!strategyById[strategy]) return;
  const wasOpen = flags.isOpen;
  const focusId = flags.isOpen ? flags.lastMenuFocusId : null;
  if (wasOpen) finishClose({ restoreFocus: false });
  flags.requestedStrategy = strategy;
  flags.activeStrategy = strategy;
  flags.runtimeFallback = "";
  renderStrategyPresentation();
  if (wasOpen && openIfWasOpen) {
    openMenu({ preferredFocus: focusId, source: "strategy-switch" });
  }
  addEvent(`策略切换为 ${STRATEGY_LABELS[strategy]}`);
}

function viewportRect() {
  const viewport = window.visualViewport;
  return {
    left: viewport?.offsetLeft || 0,
    top: viewport?.offsetTop || 0,
    width: viewport?.width || window.innerWidth,
    height: viewport?.height || window.innerHeight,
  };
}

function setMenuImplementation(mode) {
  flags.effectiveStrategy = mode;
  refs.menu.classList.remove("is-native", "is-anchor", "is-measure");
  refs.menu.classList.add(`is-${mode}`);
  document.body.dataset.activeStrategy = mode;
  refs.menuStrategyBadge.textContent = STRATEGY_LABELS[mode];
  refs.menuStrategyBadge.classList.toggle("is-degraded", mode !== flags.requestedStrategy);
}

function activateMeasuredFallback(reason) {
  flags.runtimeFallback = reason;
  setMenuImplementation("measure");
  refs.fallbackBanner.hidden = false;
  refs.fallbackBanner.textContent = `${reason}；替代入口仍可继续操作。`;
  refs.strategyNotice.textContent = `${reason}。菜单仍可操作，不计为业务失败。`;
  refs.strategyNotice.classList.add("is-warning");
  refs.fallbackNotice.hidden = false;
  refs.fallbackNotice.textContent = `${reason}；替代入口保持可见。`;
}

function positionMenu(reason = "manual") {
  if (!flags.isOpen) return null;
  const triggerRect = refs.menuTrigger.getBoundingClientRect();
  const menuRect = refs.menu.getBoundingClientRect();
  const viewport = viewportRect();

  if (flags.effectiveStrategy === "anchor") {
    refs.menu.style.left = "";
    refs.menu.style.top = "";
    refs.menu.style.right = "";
    refs.menu.style.bottom = "";
    const actual = refs.menu.getBoundingClientRect();
    const zeroOrigin = actual.left < 1 && actual.top < 1 && triggerRect.left > 12;
    if (zeroOrigin || !isPositionInsideViewport(actual, viewport, 2)) {
      activateMeasuredFallback("锚点定位未产生有效视口坐标");
    } else {
      flags.repositionCount += 1;
      flags.lastPositionReason = reason;
      refs.positionStatus.textContent = `Anchor · ${reason === "scroll" ? "滚动跟随" : "已定位"} · #${flags.repositionCount}`;
      refs.positionStatus.classList.add("is-tracking");
      return {
        left: actual.left,
        top: actual.top,
        placement: actual.top > triggerRect.top ? "below" : "above",
        horizontal: "anchor",
        menuWidth: actual.width,
        menuHeight: actual.height,
      };
    }
  }

  const placement = computeMenuGeometry({
    trigger: {
      left: triggerRect.left,
      right: triggerRect.right,
      top: triggerRect.top,
      bottom: triggerRect.bottom,
      width: triggerRect.width,
      height: triggerRect.height,
    },
    menu: {
      width: menuRect.width || 390,
      height: menuRect.height || 360,
    },
    viewport,
    gap: 10,
    margin: 10,
  });
  refs.menu.style.right = "auto";
  refs.menu.style.bottom = "auto";
  refs.menu.style.left = `${placement.left}px`;
  refs.menu.style.top = `${placement.top}px`;
  flags.repositionCount += 1;
  flags.lastPositionReason = reason;
  refs.positionStatus.textContent = `${STRATEGY_LABELS[flags.effectiveStrategy]} · ${placement.placement === "above" ? "上方" : "下方"}${placement.horizontal === "center" ? "" : " · 贴边"} · #${flags.repositionCount}`;
  refs.positionStatus.classList.toggle("is-tracking", flags.isOpen);
  return placement;
}

function scheduleReposition(reason = "manual") {
  if (!flags.isOpen) return;
  cancelAnimationFrame(repositionFrame);
  repositionFrame = requestAnimationFrame(() => {
    geometry = positionMenu(reason);
  });
}

function focusTargetFor(id) {
  if (id === "menu-trigger") return refs.menuTrigger;
  if (!id) return refs.menuDraft;
  return document.getElementById(id)
    || $$("[data-focus-id]").find((element) => element.dataset.focusId === id)
    || refs.menuDraft;
}

function focusMenuTarget(id) {
  const target = focusTargetFor(id);
  target.focus({ preventScroll: true });
  if (target === refs.menuDraft) {
    target.setSelectionRange(target.value.length, target.value.length);
  }
  flags.lastMenuFocusId = checkpointFocusId(target) || "menu-draft";
}

function openMenu({
  forcedStrategy = null,
  preferredFocus = null,
  source = "trigger",
} = {}) {
  if (flags.isOpen) finishClose({ restoreFocus: false });
  applyStateToMenu();

  const requested = forcedStrategy || flags.activeStrategy || flags.requestedStrategy;
  const resolution = currentResolution(requested);
  flags.runtimeFallback = "";
  flags.returnFocusTarget = source === "fallback" ? refs.fallbackTrigger : refs.menuTrigger;

  setMenuImplementation(resolution.effective);
  if (!resolution.supported) {
    flags.runtimeFallback = resolution.reason;
    refs.fallbackBanner.hidden = false;
    refs.fallbackBanner.textContent = `${resolution.reason}；已自动切换测量回退。`;
    refs.fallbackNotice.hidden = false;
    refs.fallbackNotice.textContent = `${resolution.reason}；替代入口保持可见。`;
  } else if (source === "fallback") {
    flags.runtimeFallback = "通过替代入口打开";
    refs.fallbackBanner.hidden = false;
    refs.fallbackBanner.textContent = "通过替代入口使用测量回退打开。";
  }

  if (flags.effectiveStrategy === "native") {
    refs.menu.setAttribute("popover", "auto");
  } else {
    refs.menu.removeAttribute("popover");
  }
  refs.menu.hidden = false;
  refs.menu.removeAttribute("hidden");

  if (flags.effectiveStrategy === "native") {
    try {
      if (!refs.menu.matches(":popover-open")) refs.menu.showPopover();
    } catch (error) {
      activateMeasuredFallback(`原生 showPopover() 失败：${error.message || error}`);
      refs.menu.removeAttribute("popover");
    }
  }

  flags.isOpen = true;
  refs.menuTrigger.setAttribute("aria-expanded", "true");
  refs.menu.classList.add("is-open");
  positionMenu("open");
  scheduleReposition("settle");
  focusMenuTarget(preferredFocus || "menu-draft");
  refs.positionStatus.classList.add("is-tracking");
  if (source === "fallback") addEvent("通过替代入口打开菜单");
  return true;
}

function finishClose({ restoreFocus = true, skipHide = false } = {}) {
  const wasOpen = flags.isOpen;
  const returnTarget = flags.returnFocusTarget || refs.menuTrigger;
  flags.isOpen = false;
  refs.menuTrigger.setAttribute("aria-expanded", "false");
  refs.menu.classList.remove("is-open");
  if (!skipHide && refs.menu.hasAttribute("popover")) {
    try {
      if (refs.menu.matches(":popover-open")) refs.menu.hidePopover();
    } catch {
      // The browser may have already dismissed the popover.
    }
  }
  refs.menu.removeAttribute("popover");
  refs.menu.hidden = true;
  refs.fallbackBanner.hidden = true;
  refs.positionStatus.textContent = "菜单未打开";
  refs.positionStatus.classList.remove("is-tracking");
  flags.lastMenuFocusId = "menu-draft";
  if (wasOpen && restoreFocus) {
    requestAnimationFrame(() => {
      returnTarget.focus({ preventScroll: true });
    });
  }
}

function applyZoom(index, announce = true) {
  flags.zoomIndex = Math.max(0, Math.min(ZOOM_LEVELS.length - 1, index));
  const zoom = ZOOM_LEVELS[flags.zoomIndex];
  document.documentElement.style.setProperty("--stage-zoom", String(zoom));
  refs.zoomLabel.textContent = `${Math.round(zoom * 100)}%`;
  scheduleReposition("zoom");
  if (announce) addEvent(`预览缩放 ${Math.round(zoom * 100)}%`);
}

function captureSnapshot() {
  const focusId = flags.isOpen
    ? flags.lastMenuFocusId
    : checkpointFocusId(document.activeElement) || "menu-trigger";
  return {
    menuState: JSON.parse(JSON.stringify(menuState)),
    activeStrategy: flags.requestedStrategy,
    effectiveStrategy: flags.effectiveStrategy,
    focusId,
    open: flags.isOpen,
    zoom: ZOOM_LEVELS[flags.zoomIndex],
    scrollTop: refs.stageScroll.scrollTop,
    capturedAt: new Date().toISOString(),
  };
}

function loadCheckpoints() {
  try {
    const parsed = JSON.parse(localStorage.getItem(CHECKPOINT_KEY) || "[]");
    if (Array.isArray(parsed)) checkpoints = parsed.filter((item) => item?.snapshot);
  } catch {
    checkpoints = [];
  }
  if (checkpoints.length === 0) {
    checkpoints.push({
      id: `local-${Date.now()}`,
      name: "自动基线",
      auto: true,
      createdAt: new Date().toISOString(),
      snapshot: captureSnapshot(),
    });
  }
  renderCheckpointList();
}

function persistCheckpoints() {
  try {
    localStorage.setItem(CHECKPOINT_KEY, JSON.stringify(checkpoints.slice(-8)));
  } catch {
    // Local persistence is best effort; the in-memory checkpoint remains usable.
  }
}

function renderCheckpointList() {
  refs.checkpointList.innerHTML = checkpoints
    .slice()
    .reverse()
    .map((checkpoint) => `
      <li class="checkpoint-item">
        <div>
          <strong>${escapeHTML(checkpoint.name)}</strong>
          <small>${new Date(checkpoint.createdAt).toLocaleTimeString("zh-CN", { hour12: false })}
            · ${checkpoint.snapshot.open ? "菜单打开" : "菜单关闭"}
            · ${checkpoint.auto ? "自动" : "手动"}</small>
        </div>
        <button type="button" data-checkpoint-restore="${escapeHTML(checkpoint.id)}"
                aria-label="回退到检查点 ${escapeHTML(checkpoint.name)}">回退</button>
      </li>`)
    .join("");
}

async function saveCheckpoint() {
  syncMenuState();
  const snapshot = captureSnapshot();
  const checkpoint = {
    id: `local-${Date.now()}-${checkpointSequence++}`,
    name: refs.checkpointName.value.trim() || "未命名检查点",
    createdAt: new Date().toISOString(),
    snapshot,
  };
  checkpoints.push(checkpoint);
  checkpoints = checkpoints.slice(-8);
  persistCheckpoints();
  renderCheckpointList();
  addEvent(`保存检查点：${checkpoint.name}`);
  showToast(`已保存“${checkpoint.name}”，回退时会接回原焦点与草稿。`);
  if (flags.isOpen) {
    requestAnimationFrame(() => focusMenuTarget(flags.lastMenuFocusId));
  }
  try {
    const response = await fetch("/api/checkpoints", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name: checkpoint.name, snapshot }),
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const body = await response.json();
    checkpoint.serverId = body.checkpoint?.id;
    persistCheckpoints();
  } catch {
    showToast("检查点已保存在本地；Go 后端暂不可达。", true);
  }
}

async function rollbackToCheckpoint(id) {
  const checkpoint = checkpoints.find((item) => item.id === id);
  if (!checkpoint) {
    showToast("找不到该检查点。", true);
    return;
  }
  const snapshot = checkpoint.snapshot;
  const oldFocus = snapshot.focusId || "menu-trigger";
  if (flags.isOpen) finishClose({ restoreFocus: false });

  menuState = normalizeMenuState(snapshot.menuState);
  flags.requestedStrategy = strategyById[snapshot.activeStrategy] ? snapshot.activeStrategy : "native";
  flags.runtimeFallback = "";
  const zoomIndex = ZOOM_LEVELS.findIndex((value) => Math.abs(value - Number(snapshot.zoom || 1)) < 0.01);
  applyZoom(zoomIndex >= 0 ? zoomIndex : 2, false);
  refs.stageScroll.scrollTop = Number(snapshot.scrollTop || 0);

  // Rebuild the compatibility surface to exercise the post-render focus handoff.
  renderStrategyButtons();
  renderStrategyPresentation();
  applyStateToMenu();
  renderStateSummary();
  await frame();
  await frame();

  if (snapshot.open) {
    openMenu({ preferredFocus: oldFocus, source: "checkpoint" });
    focusMenuTarget(oldFocus);
  } else {
    focusTargetFor(oldFocus).focus({ preventScroll: true });
  }
  addEvent(`回退检查点：${checkpoint.name}（焦点 ${oldFocus}，草稿已接回）`);
  showToast(`已回退到“${checkpoint.name}”，焦点与草稿已接回。`);
}

function rollbackOldCheckpoint() {
  const manual = checkpoints.filter((item) => !item.auto);
  const target = manual.at(-1) || checkpoints.at(-1);
  if (!target) {
    showToast("还没有可回退的检查点，请先保存。", true);
    return;
  }
  rollbackToCheckpoint(target.id);
}

function makeRequestId() {
  if (crypto.randomUUID) return `req-${crypto.randomUUID()}`;
  return `req-${Date.now()}-${Math.floor(Math.random() * 1e6)}`;
}

function setTestRow(strategy, status, label) {
  const state = $(`[data-test-state="${strategy}"]`, refs.testRows);
  const button = $(`[data-test-strategy="${strategy}"]`, refs.testRows);
  if (!state || !button) return;
  const tone = status === "running" || status === "idle" ? status : testStatusTone(status);
  state.className = `test-state is-${tone}`;
  state.textContent = label;
  button.disabled = status === "running" || flags.testBusy;
  if (status === "running") button.textContent = "测试中…";
  else button.textContent = `测试${strategyById[strategy].label.replace(" Popover", "")}`;
}

function renderContractResult(result, strategy) {
  refs.contractResult.hidden = false;
  refs.contractTitle.textContent = `${STRATEGY_LABELS[strategy]} · ${result.requestId} · attempt ${result.attempt}`;
  refs.contractJSON.textContent = JSON.stringify(result, null, 2);
  const retryable = result.status === "retryable" || result.status === "failed";
  refs.retryLastTest.hidden = !retryable;
  lastTestStrategy = strategy;
}

async function postTestPayload(payload) {
  const response = await fetch("/api/test-runs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  let body;
  try {
    body = await response.json();
  } catch {
    body = {
      status: "failed", ok: false, message: `接口返回 HTTP ${response.status}`,
      requestId: payload.requestId, attempt: 0,
    };
  }
  return { response, body };
}

async function performStrategyProbe(strategy) {
  const prior = {
    requested: flags.requestedStrategy,
    wasOpen: flags.isOpen,
    menuFocusId: flags.lastMenuFocusId,
    activeElement: document.activeElement,
    scrollTop: refs.stageScroll.scrollTop,
    state: JSON.stringify(menuState),
  };
  const observation = {
    opened: false,
    focusInside: false,
    focusReturned: false,
    statePreserved: false,
    repositioned: false,
    fallbackUsed: false,
    failure: "",
  };

  try {
    if (flags.isOpen) finishClose({ restoreFocus: false });
    flags.requestedStrategy = strategy;
    flags.runtimeFallback = "";
    renderStrategyPresentation();
    await frame();
    openMenu({ preferredFocus: "menu-draft", source: "probe" });
    await frame();

    const resolution = currentResolution(strategy);
    observation.opened = flags.isOpen && !refs.menu.hidden;
    observation.focusInside = refs.menu.contains(document.activeElement);
    observation.fallbackUsed = flags.effectiveStrategy !== strategy
      || Boolean(flags.runtimeFallback)
      || !resolution.supported;

    const before = refs.menu.getBoundingClientRect();
    refs.stageScroll.scrollTop = prior.scrollTop + 32;
    await frame();
    positionMenu("scroll");
    const after = refs.menu.getBoundingClientRect();
    observation.repositioned = Math.abs(after.top - before.top) > 1
      || Math.abs(after.left - before.left) > 1;

    finishClose({ restoreFocus: true });
    await frame();
    await frame();
    observation.focusReturned = document.activeElement === refs.menuTrigger;
    observation.statePreserved = JSON.stringify(menuState) === prior.state;
  } catch (error) {
    observation.failure = error?.message || String(error);
    if (flags.isOpen) finishClose({ restoreFocus: false });
    try {
      flags.runtimeFallback = `策略测试打开失败：${observation.failure}`;
      setMenuImplementation("measure");
      refs.menu.hidden = false;
      refs.menu.removeAttribute("hidden");
      flags.isOpen = true;
      applyStateToMenu();
      positionMenu("fallback");
      focusMenuTarget(prior.menuFocusId || "menu-draft");
      observation.opened = true;
      observation.focusInside = true;
      observation.fallbackUsed = true;
      finishClose({ restoreFocus: true });
      await frame();
      observation.focusReturned = document.activeElement === refs.menuTrigger;
      observation.statePreserved = JSON.stringify(menuState) === prior.state;
    } catch {
      observation.opened = false;
    }
  } finally {
    if (flags.isOpen) finishClose({ restoreFocus: false });
    flags.requestedStrategy = prior.requested;
    flags.runtimeFallback = "";
    renderStrategyPresentation();
    applyStateToMenu();
    refs.stageScroll.scrollTop = prior.scrollTop;
    await frame();
    if (prior.wasOpen) {
      openMenu({ preferredFocus: prior.menuFocusId, source: "probe-restore" });
    } else if (prior.activeElement?.focus && !refs.menu.contains(prior.activeElement)) {
      prior.activeElement.focus({ preventScroll: true });
    }
  }
  return observation;
}

async function executeStrategyTest(strategy, { requestId = "" } = {}) {
  if (flags.probeBusy) return;
  flags.probeBusy = true;
  setTestRow(strategy, "running", "测试中…");
  addEvent(`开始测试：${STRATEGY_LABELS[strategy]}`);
  try {
    const observation = await performStrategyProbe(strategy);
    const payload = buildTestPayload({
      strategy, capabilities, observation, scenario: "local-retry", requestId,
    });
    lastTestPayload = payload;
    let result = await postTestPayload(payload);
    if (result.body.retryable) {
      setTestRow(strategy, "retryable", "可重试 · 自动重试");
      renderContractResult(result.body, strategy);
      addEvent(`首次响应 ${result.response.status}，以同一 requestId 自动重试`);
      await new Promise((resolve) => setTimeout(resolve, 180));
      result = await postTestPayload(payload);
    }
    if (!result.response.ok && result.body.status !== "failed") {
      throw new Error(result.body.message || `HTTP ${result.response.status}`);
    }
    const resultStatus = result.body.status;
    const labels = {
      passed: "通过",
      degraded: "降级通过",
      failed: "打开失败",
      retryable: "待重试",
    };
    setTestRow(strategy, resultStatus, labels[resultStatus] || resultStatus);
    renderContractResult(result.body, strategy);
    addEvent(
      `${STRATEGY_LABELS[strategy]}：${result.body.status}，attempt ${result.body.attempt}，焦点回收 ${result.body.focusReturned ? "是" : "否"}`,
    );
    if (resultStatus === "degraded") {
      showToast(`${STRATEGY_LABELS[strategy]} 能力缺失或运行时回退，功能降级通过，不是业务失败。`, true);
    }
  } catch (error) {
    setTestRow(strategy, "failed", "接口不可用");
    refs.contractResult.hidden = false;
    refs.contractTitle.textContent = `${STRATEGY_LABELS[strategy]} · 本地接口错误`;
    refs.contractJSON.textContent = String(error?.message || error);
    refs.retryLastTest.hidden = false;
    lastTestStrategy = strategy;
    addEvent(`测试接口错误：${error?.message || error}`);
    showToast("本地测试接口不可用，可稍后重试。", true);
  } finally {
    flags.probeBusy = false;
  }
}

async function runStrategyTest(strategy) {
  await executeStrategyTest(strategy);
}

async function runAllTests() {
  if (flags.testBusy) return;
  flags.testBusy = true;
  refs.runAllTests.disabled = true;
  try {
    for (const strategy of STRATEGIES) {
      await executeStrategyTest(strategy.id);
    }
    showToast("三条策略测试完成；降级能力不会计为业务失败。");
  } finally {
    flags.testBusy = false;
    refs.runAllTests.disabled = false;
    for (const strategy of STRATEGIES) {
      const state = $(`[data-test-state="${strategy.id}"]`, refs.testRows);
      const button = $(`[data-test-strategy="${strategy.id}"]`, refs.testRows);
      if (button) button.disabled = false;
      if (state?.textContent === "测试中…") setTestRow(strategy.id, "idle", "未测试");
    }
  }
}

function trapMenuFocus(event) {
  if (event.key !== "Tab") return;
  const items = $$(focusableSelector, refs.menu).filter((element) => {
    return element.getClientRects().length > 0 && !element.closest("[hidden]");
  });
  if (!items.length) return;
  const first = items[0];
  const last = items[items.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

function bindEvents() {
  refs.strategyGrid.addEventListener("click", (event) => {
    const button = event.target.closest("[data-strategy]");
    if (button) applyStrategy(button.dataset.strategy);
  });

  refs.menuTrigger.addEventListener("click", () => {
    if (flags.isOpen) finishClose({ restoreFocus: true });
    else openMenu({ source: "trigger" });
  });
  refs.menuTrigger.addEventListener("keydown", (event) => {
    if (["ArrowDown", "ArrowUp"].includes(event.key)) {
      event.preventDefault();
      openMenu({ source: "trigger" });
    }
  });

  refs.fallbackTrigger.addEventListener("click", () => {
    if (flags.isOpen) finishClose({ restoreFocus: true });
    else openMenu({ forcedStrategy: "measure", source: "fallback" });
  });

  refs.menuClose.addEventListener("click", () => finishClose({ restoreFocus: true }));
  refs.menuCancel.addEventListener("click", () => finishClose({ restoreFocus: true }));
  refs.menuApply.addEventListener("click", () => {
    syncMenuState();
    applyStateToMenu();
    addEvent(`保存草稿：${menuState.draft || "（空）"}`);
    showToast("草稿已保存，关闭后焦点回到触发按钮。");
    finishClose({ restoreFocus: true });
  });

  refs.menuDraft.addEventListener("input", () => syncMenuState());
  for (const input of refs.menuChoiceInputs) {
    input.addEventListener("change", () => syncMenuState());
  }
  refs.flagPin.addEventListener("change", () => syncMenuState());
  refs.flagNotify.addEventListener("change", () => syncMenuState());

  refs.menu.addEventListener("focusin", (event) => {
    const focusId = checkpointFocusId(event.target);
    if (focusId) flags.lastMenuFocusId = focusId;
  });
  refs.menu.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      event.stopPropagation();
      finishClose({ restoreFocus: true });
      addEvent("Escape 关闭菜单，焦点已返回触发项");
    } else {
      trapMenuFocus(event);
    }
  });
  refs.menu.addEventListener("toggle", (event) => {
    if (event.newState === "closed" && flags.isOpen) {
      finishClose({ restoreFocus: true, skipHide: true });
      addEvent("原生 Popover 已关闭，焦点已返回触发项");
    }
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && flags.isOpen && !refs.menu.contains(event.target)) {
      event.preventDefault();
      finishClose({ restoreFocus: true });
      addEvent("Escape 关闭菜单，焦点已返回触发项");
    }
  }, true);

  document.addEventListener("pointerdown", (event) => {
    if (!flags.isOpen) return;
    if (refs.menu.contains(event.target) || refs.menuTrigger.contains(event.target)) return;
    if (event.target.closest(".side-column, #stageScroll, .zoom-controls")) return;
    finishClose({ restoreFocus: true });
    addEvent("点击菜单外部，焦点已返回触发项");
  }, true);

  const scrollHandler = () => scheduleReposition("scroll");
  document.addEventListener("scroll", scrollHandler, { capture: true, passive: true });
  refs.stageScroll.addEventListener("scroll", scrollHandler, { passive: true });
  window.addEventListener("resize", () => scheduleReposition("resize"));
  window.addEventListener("orientationchange", () => scheduleReposition("resize"));
  if (window.visualViewport) {
    window.visualViewport.addEventListener("resize", () => scheduleReposition("visual-viewport"));
    window.visualViewport.addEventListener("scroll", () => scheduleReposition("visual-viewport"));
  }

  resizeObserver = new ResizeObserver(() => scheduleReposition("resize-observer"));
  resizeObserver.observe(refs.menuTrigger);
  resizeObserver.observe(refs.menu);
  resizeObserver.observe(refs.stageScroll);

  refs.zoomIn.addEventListener("click", () => applyZoom(flags.zoomIndex + 1));
  refs.zoomOut.addEventListener("click", () => applyZoom(flags.zoomIndex - 1));
  refs.zoomReset.addEventListener("click", () => applyZoom(2));

  refs.testRows.addEventListener("click", (event) => {
    const button = event.target.closest("[data-test-strategy]");
    if (button && !button.disabled) runStrategyTest(button.dataset.testStrategy);
  });
  refs.runAllTests.addEventListener("click", runAllTests);
  refs.retryLastTest.addEventListener("click", () => {
    if (!lastTestStrategy) return;
    refs.retryLastTest.hidden = true;
    executeStrategyTest(lastTestStrategy, { requestId: lastTestPayload?.requestId || "" });
  });

  refs.saveCheckpoint.addEventListener("click", saveCheckpoint);
  refs.rollbackOldCheckpoint.addEventListener("click", rollbackOldCheckpoint);
  refs.checkpointList.addEventListener("click", (event) => {
    const button = event.target.closest("[data-checkpoint-restore]");
    if (button) rollbackToCheckpoint(button.dataset.checkpointRestore);
  });
  refs.clearEvents.addEventListener("click", () => {
    refs.eventLog.innerHTML = "";
  });
}

async function healthCheck() {
  try {
    const response = await fetch("/api/health", { cache: "no-store" });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const body = await response.json();
    refs.healthBadge.className = "health-badge is-online";
    refs.healthText.textContent = `本地服务在线 · v${body.version}`;
    addEvent(`Go 服务就绪：${body.service} v${body.version}`);
  } catch {
    refs.healthBadge.className = "health-badge is-offline";
    refs.healthText.textContent = "本地服务离线 · 页面仍可交互";
    addEvent("本地 Go 服务未连接，测试接口可稍后重试", "warning");
  }
}

function init() {
  renderStrategyButtons();
  renderStrategyPresentation();
  applyStateToMenu();
  renderStateSummary();
  applyZoom(flags.zoomIndex, false);
  loadCheckpoints();
  bindEvents();
  addEvent(
    `能力检测：原生 ${capabilities.nativePopover ? "支持" : "不支持"}，锚点 ${capabilities.cssAnchor ? "支持" : "不支持"}，测量回退始终可用`,
  );
  healthCheck();
}

window.popoverConsole = {
  get state() {
    return {
      menuState: JSON.parse(JSON.stringify(menuState)),
      requestedStrategy: flags.requestedStrategy,
      effectiveStrategy: flags.effectiveStrategy,
      open: flags.isOpen,
      focusId: checkpointFocusId(document.activeElement),
      capabilities: { ...capabilities },
      geometry: geometry && { ...geometry },
      checkpoints: checkpoints.map(({ id, name, auto }) => ({ id, name, auto })),
    };
  },
  open: openMenu,
  close: finishClose,
  applyStrategy,
  runTest: runStrategyTest,
  saveCheckpoint,
  rollbackToCheckpoint,
};

init();






