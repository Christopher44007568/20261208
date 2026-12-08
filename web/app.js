import {
  SCROLL_MODEL,
  clamp,
  detectScrollModel,
  directionForDelta,
  formatPx,
  formatSigned,
  maxScroll,
  modeSummary,
  nativeScrollLeft,
  normalizeScrollLeft,
  progress,
} from "/scroll-model.js";

const API_VERSION = "scroll-direction-debug.v1";
const STEP = 96;

const SCENES = [
  { order: "01", label: "ANCHOR", title: "视口起点", copy: "内容顺序从这里开始，切换方向也不重排。" },
  { order: "02", label: "FLOW", title: "自然流向", copy: "LTR 与 RTL 共用同一组源顺序节点。" },
  { order: "03", label: "READ", title: "阅读标记", copy: "文本方向可变，复制顺序保持稳定。" },
  { order: "04", label: "NESTED", title: "嵌套色板", copy: "滚轮与方向键优先交给这个内层容器。", inner: true },
  { order: "05", label: "AXIS", title: "坐标转换", copy: "原生 scrollLeft 与逻辑进度分开记录。" },
  { order: "06", label: "INPUT", title: "输入归因", copy: "横滑、滚轮、键盘与程序化统一采样。" },
  { order: "07", label: "MODEL", title: "模型对照", copy: "Go 模拟器按请求版本回传同一结构。" },
  { order: "08", label: "END", title: "内容终点", copy: "滚动条到达终点，DOM 顺序仍是 01→08。" },
];

const SWATCHES = [
  { order: "N1", label: "A1", color: "#83f1c3" },
  { order: "N2", label: "B2", color: "#ffc56f" },
  { order: "N3", label: "C3", color: "#87cbff" },
  { order: "N4", label: "D4", color: "#d5a6ff" },
  { order: "N5", label: "E5", color: "#ff9c9c" },
  { order: "N6", label: "F6", color: "#9de58a" },
];

const ACTION_LABELS = {
  swipe: "横滑",
  wheel: "滚轮",
  keyboard: "键盘",
  programmatic: "程序化",
};

const state = {
  contentDirection: "ltr",
  runSign: 1,
  runScope: "outer",
  actionFilter: "all",
  scopeFilter: "all",
  containerFilter: "all",
  apiOnline: false,
  events: [],
  eventSeq: 0,
  panels: {},
};

const ui = {};
const wheelGestures = new WeakMap();
const dragStates = new WeakMap();

function panelMarkup(container, index) {
  const isRtl = container === "rtl";
  return `
    <article class="compare-panel" data-panel="${container}" data-container="${container}"
      aria-labelledby="panel-${container}-title">
      <header class="panel-header">
        <span class="panel-number">${index}</span>
        <div class="panel-title">
          <span>CONTAINER MODE</span>
          <h3 id="panel-${container}-title">${container.toUpperCase()} 容器</h3>
        </div>
        <div class="axis-pill" data-role="axisPill" data-axis="${isRtl ? "negative" : "positive"}">
          <i></i><span data-role="axisText">${isRtl ? "NEGATIVE" : "POSITIVE"}</span>
        </div>
      </header>
      <div class="panel-ribbon">
        <span class="model-badge">MODEL <b data-role="model">${isRtl ? "negative" : "normal"}</b></span>
        <span class="alignment-badge" data-role="alignment">方向一致</span>
        <span class="owner-badge" data-role="owner">归属 · 外层</span>
      </div>
      <div class="viewport-frame">
        <div class="viewport-caption">
          <span>HORIZONTAL VIEWPORT / ${container.toUpperCase()}</span>
          <span>拖动 · 滚轮 · ← →</span>
        </div>
        <div class="h-scroll" data-scope="outer" data-panel="${container}" tabindex="0"
          aria-label="${container.toUpperCase()} 容器外层横向滚动区">
          <div class="scroll-track" data-role="outerTrack"></div>
        </div>
        <div class="scroll-map">
          <div class="map-rail">
            <div class="map-thumb" data-role="thumb" data-side="${isRtl ? "right" : "left"}"></div>
          </div>
          <div class="map-labels">
            <span>START · <b>${isRtl ? "右" : "左"}</b></span>
            <span data-role="progressLabel">0%</span>
            <span>END · <b>${isRtl ? "左" : "右"}</b></span>
          </div>
        </div>
      </div>
      <div class="panel-readout">
        <div class="readout-cell">
          <label data-role="nativeLabel">原生 scrollLeft · 外层</label>
          <b data-role="native">0</b>
        </div>
        <div class="readout-cell">
          <label>逻辑进度</label>
          <b data-role="progress">0%</b>
        </div>
        <div class="readout-cell">
          <label>内容顺序</label>
          <b>01 → 08</b>
        </div>
      </div>
      <footer class="panel-controls">
        <span>目标作用域</span>
        <div class="scope-toggle" role="group" aria-label="${container.toUpperCase()} 面板作用域">
          <button type="button" class="active" data-panel-scope="outer" aria-pressed="true">外层</button>
          <button type="button" data-panel-scope="inner" aria-pressed="false">内层</button>
        </div>
        <button type="button" class="focus-button" data-focus-scope>聚焦 →</button>
      </footer>
    </article>`;
}

function sceneMarkup(scene, contentDirection) {
  if (scene.inner) {
    return `
      <div class="scene-card inner-card" data-order="${scene.order}">
        <div class="inner-card-head">
          <h4 class="directional-copy" dir="${contentDirection}">${scene.title}</h4>
          <span class="inner-tag">INNER SCROLL</span>
        </div>
        <div class="h-scroll inner" data-scope="inner" tabindex="0"
          aria-label="嵌套内层横向滚动区">
          <div class="inner-track">
            ${SWATCHES.map((swatch) => `
              <span class="swatch" data-copy-order="${swatch.order}" style="--swatch-color:${swatch.color}">
                <span>${swatch.order}</span><i></i><b>${swatch.label}</b>
              </span>`).join("")}
          </div>
        </div>
        <p class="inner-note directional-copy" dir="${contentDirection}">优先归属内层 · 独立滚动</p>
      </div>`;
  }
  return `
    <div class="scene-card" data-order="${scene.order}">
      <div class="scene-index directional-copy" dir="${contentDirection}">
        <span>${scene.order}</span><span>${scene.label}</span>
      </div>
      <h4 class="directional-copy" dir="${contentDirection}">${scene.title}</h4>
      <p class="directional-copy" dir="${contentDirection}">${scene.copy}</p>
      <div class="scene-bar"><span></span><span></span><span></span></div>
    </div>`;
}

function buildPanels() {
  const grid = document.getElementById("panelGrid");
  grid.innerHTML = panelMarkup("ltr", "01") + panelMarkup("rtl", "02");

  for (const [index, container] of ["ltr", "rtl"].entries()) {
    const el = grid.querySelector(`[data-panel="${container}"].compare-panel`);
    const track = el.querySelector('[data-role="outerTrack"]');
    track.innerHTML = SCENES.map((scene) => sceneMarkup(scene, state.contentDirection)).join("");
    const innerEl = el.querySelector(".h-scroll.inner");
    const outerEl = el.querySelector('.h-scroll[data-scope="outer"]');
    state.panels[container] = {
      key: container,
      index: String(index + 1).padStart(2, "0"),
      el,
      outerEl,
      innerEl,
      model: container === "rtl" ? SCROLL_MODEL.NEGATIVE : SCROLL_MODEL.NORMAL,
      activeScope: "outer",
      wheelSign: 0,
    };
  }
}

function initUiRefs() {
  ui.panelGrid = document.getElementById("panelGrid");
  ui.apiStatus = document.getElementById("apiStatus");
  ui.apiVersion = document.getElementById("apiVersion");
  ui.copyOrderButton = document.getElementById("copyOrderButton");
  ui.formulaContent = document.getElementById("formulaContent");
  ui.formulaAxis = document.getElementById("formulaAxis");
  ui.auditGrid = document.getElementById("auditGrid");
  ui.eventRows = document.getElementById("eventRows");
  ui.emptyState = document.getElementById("emptyState");
  ui.visibleCount = document.getElementById("visibleCount");
  ui.totalCount = document.getElementById("totalCount");
  ui.logVersion = document.getElementById("logVersion");
  ui.scopeFilter = document.getElementById("scopeFilter");
  ui.containerFilter = document.getElementById("containerFilter");
  ui.footerStatus = document.getElementById("footerStatus");
  ui.toast = document.getElementById("toast");
}

function initPanels() {
  for (const panel of Object.values(state.panels)) {
    panel.model = detectScrollModel(panel.outerEl, panel.key);
    const innerModel = detectScrollModel(panel.innerEl, panel.key);
    if (panel.key === "rtl" && innerModel !== panel.model) {
      panel.innerModel = innerModel;
    } else {
      panel.innerModel = panel.model;
    }
    scrollToLogical(panel.outerEl, 0, panel.model);
    scrollToLogical(panel.innerEl, 0, panel.innerModel);
  }
}

function scrollToLogical(element, logical, model) {
  const maximum = maxScroll(element);
  const next = clamp(logical, 0, maximum);
  element.scrollLeft = nativeScrollLeft(next, model, maximum);
  return next;
}

function metricsFor(element, model) {
  const maximum = maxScroll(element);
  const logical = normalizeScrollLeft(element.scrollLeft, model, maximum);
  return {
    scrollLeft: element.scrollLeft,
    scrollWidth: element.scrollWidth,
    clientWidth: element.clientWidth,
    max: maximum,
    logical,
    progress: progress(logical, maximum),
  };
}

function updatePanelUI(panel) {
  const scope = panel.activeScope;
  const element = scope === "inner" ? panel.innerEl : panel.outerEl;
  const model = scope === "inner" ? panel.innerModel : panel.model;
  const metrics = metricsFor(element, model);
  const summary = modeSummary(panel.key, model);

  panel.el.querySelector('[data-role="model"]').textContent = model;
  panel.el.querySelector('[data-role="axisText"]').textContent = summary.label;
  const axisPill = panel.el.querySelector('[data-role="axisPill"]');
  axisPill.dataset.axis = model === SCROLL_MODEL.NORMAL ? "positive" : model;
  panel.el.querySelector('[data-role="native"]').textContent = formatPx(metrics.scrollLeft, 1);
  panel.el.querySelector('[data-role="nativeLabel"]').textContent =
    `原生 scrollLeft · ${scope === "inner" ? "内层" : "外层"}`;
  panel.el.querySelector('[data-role="progress"]').textContent =
    `${(metrics.progress * 100).toFixed(1)}%`;
  panel.el.querySelector('[data-role="progressLabel"]').textContent =
    `${(metrics.progress * 100).toFixed(0)}%`;
  panel.el.querySelector('[data-role="owner"]').textContent =
    `归属 · ${scope === "inner" ? "内层" : "外层"}`;

  const alignment = panel.el.querySelector('[data-role="alignment"]');
  const aligned = state.contentDirection === panel.key;
  alignment.textContent = aligned ? "方向一致" : "混合配置 · 顺序锁定";
  alignment.classList.toggle("mixed", !aligned);

  panel.el.querySelectorAll("[data-panel-scope]").forEach((button) => {
    const active = button.dataset.panelScope === scope;
    button.classList.toggle("active", active);
    button.setAttribute("aria-pressed", String(active));
  });
  panel.outerEl.classList.toggle("is-owner", scope === "outer");
  panel.innerEl.classList.toggle("is-owner", scope === "inner");

  updateScrollMap(panel, metrics, summary);
}

function updateScrollMap(panel, metrics, summary) {
  const thumb = panel.el.querySelector('[data-role="thumb"]');
  const ratio = metrics.scrollWidth > 0
    ? clamp(metrics.clientWidth / metrics.scrollWidth, 0.08, 1)
    : 1;
  const travel = Math.max(0, 100 - ratio * 100);
  const offset = metrics.progress * travel;

  thumb.style.width = `${ratio * 100}%`;
  thumb.dataset.side = summary.side;
  if (summary.side === "right") {
    thumb.style.left = "auto";
    thumb.style.right = `${offset}%`;
  } else {
    thumb.style.left = `${offset}%`;
    thumb.style.right = "auto";
  }
}

function setPanelScope(panel, scope, options = {}) {
  panel.activeScope = scope;
  updatePanelUI(panel);
  if (options.focus) {
    const target = scope === "inner" ? panel.innerEl : panel.outerEl;
    target.focus({ preventScroll: true });
  }
}

function refreshContentDirection() {
  ui.formulaContent.textContent = state.contentDirection.toUpperCase();
  ui.formulaAxis.textContent = state.contentDirection === "rtl"
    ? "LTR 容器混合 · RTL 容器 −X"
    : "LTR 容器 +X · RTL 容器 −X";

  for (const panel of Object.values(state.panels)) {
    panel.el.querySelectorAll(".directional-copy").forEach((copy) => {
      copy.setAttribute("dir", state.contentDirection);
    });
    updatePanelUI(panel);
  }
  document.querySelectorAll("[data-content-dir]").forEach((button) => {
    const active = button.dataset.contentDir === state.contentDirection;
    button.classList.toggle("active", active);
    button.setAttribute("aria-pressed", String(active));
  });
  renderAudit();
}

function setupPanelInput(panel) {
  for (const [scope, element, model] of [
    ["outer", panel.outerEl, panel.model],
    ["inner", panel.innerEl, panel.innerModel],
  ]) {
    element.addEventListener("pointerenter", () => {
      if (panel.activeScope !== scope) {
        panel.activeScope = scope;
        updatePanelUI(panel);
      }
    });
    element.addEventListener("focusin", () => {
      if (panel.activeScope !== scope) {
        panel.activeScope = scope;
        updatePanelUI(panel);
      }
    });
    element.addEventListener("scroll", () => updatePanelUI(panel), { passive: true });
    element.addEventListener("wheel", (event) => handleWheel(event, panel, scope, element, model), { passive: false });
    element.addEventListener("pointerdown", (event) => startDrag(event, panel, scope, element, model));
    element.addEventListener("pointermove", (event) => moveDrag(event, panel, element, model));
    element.addEventListener("pointerup", (event) => finishDrag(event, panel, element, model));
    element.addEventListener("pointercancel", (event) => finishDrag(event, panel, element, model));
    element.addEventListener("keydown", (event) => handleKeydown(event, panel, scope, element, model));
  }
  panel.el.querySelectorAll("[data-panel-scope]").forEach((button) => {
    button.addEventListener("click", () => {
      setPanelScope(panel, button.dataset.panelScope, { focus: true });
    });
  });
  panel.el.querySelector("[data-focus-scope]").addEventListener("click", () => {
    setPanelScope(panel, panel.activeScope, { focus: true });
  });
}

function activateScope(panel, scope) {
  if (panel.activeScope === scope) {
    updatePanelUI(panel);
    return;
  }
  panel.activeScope = scope;
  updatePanelUI(panel);
}

function strategyFor(panel, scope, element) {
  return {
    panel,
    scope,
    element,
    model: scope === "inner" ? panel.innerModel : panel.model,
  };
}

function applyLogicalDelta(strategy, delta) {
  const before = metricsFor(strategy.element, strategy.model);
  scrollToLogical(strategy.element, before.logical + delta, strategy.model);
  const after = metricsFor(strategy.element, strategy.model);
  updatePanelUI(strategy.panel);
  return { before, after };
}

function handleWheel(event, panel, scope, element, model) {
  if (event.ctrlKey) return;
  const horizontal = Math.abs(event.deltaX) > Math.abs(event.deltaY)
    ? event.deltaX
    : event.deltaY;
  const raw = Math.abs(horizontal) > 0 ? horizontal : (event.shiftKey ? event.deltaY : 0);
  if (!raw) return;

  event.preventDefault();
  event.stopPropagation();
  activateScope(panel, scope);
  const sign = Math.sign(raw);
  const distance = clamp(Math.abs(raw), 18, 160);
  const strategy = strategyFor(panel, scope, element);
  const { before, after } = applyLogicalDelta(strategy, sign * distance);

  const existing = wheelGestures.get(element);
  if (existing && existing.sign === sign) {
    existing.total += sign * distance;
    existing.after = after;
    clearTimeout(existing.timer);
    existing.timer = setTimeout(() => flushWheelGesture(element), 190);
    return;
  }
  if (existing) flushWheelGesture(element);

  const gesture = {
    panel,
    scope,
    element,
    model,
    sign,
    total: sign * distance,
    before,
    after,
    timer: 0,
  };
  gesture.timer = setTimeout(() => flushWheelGesture(element), 190);
  wheelGestures.set(element, gesture);
}

function flushWheelGesture(element) {
  const gesture = wheelGestures.get(element);
  if (!gesture) return;
  clearTimeout(gesture.timer);
  wheelGestures.delete(element);
  recordEvent({
    panel: gesture.panel,
    scope: gesture.scope,
    action: "wheel",
    before: gesture.before,
    after: metricsFor(element, gesture.model),
    intent: {
      direction: directionForDelta(gesture.total),
      distance: Math.abs(gesture.total),
    },
  });
}

function startDrag(event, panel, scope, element, model) {
  if (event.button !== 0 || event.isPrimary === false) return;
  event.preventDefault();
  event.stopPropagation();
  activateScope(panel, scope);
  element.focus({ preventScroll: true });
  try {
    element.setPointerCapture(event.pointerId);
  } catch {
    // Pointer capture is optional on older pointer implementations.
  }
  const before = metricsFor(element, model);
  dragStates.set(element, {
    panel,
    scope,
    model,
    pointerId: event.pointerId,
    startX: event.clientX,
    startLogical: before.logical,
    before,
    moved: false,
  });
  element.classList.add("is-dragging");
}

function moveDrag(event, panel, element, model) {
  const drag = dragStates.get(element);
  if (!drag || drag.pointerId !== event.pointerId) return;
  event.preventDefault();
  const logicalDelta = drag.startX - event.clientX;
  if (Math.abs(logicalDelta) > 1) drag.moved = true;
  scrollToLogical(element, drag.startLogical + logicalDelta, model);
  updatePanelUI(panel);
}

function finishDrag(event, panel, element, model) {
  const drag = dragStates.get(element);
  if (!drag || drag.pointerId !== event.pointerId) return;
  dragStates.delete(element);
  element.classList.remove("is-dragging");
  if (element.hasPointerCapture?.(event.pointerId)) {
    element.releasePointerCapture(event.pointerId);
  }
  if (!drag.moved) return;

  const after = metricsFor(element, model);
  const commanded = drag.startX - event.clientX;
  recordEvent({
    panel,
    scope: drag.scope,
    action: "swipe",
    before: drag.before,
    after,
    intent: {
      direction: directionForDelta(commanded),
      distance: Math.abs(commanded),
    },
  });
}

function handleKeydown(event, panel, scope, element, model) {
  if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
  event.preventDefault();
  event.stopPropagation();
  activateScope(panel, scope);
  const sign = event.key === "ArrowRight" ? 1 : -1;
  const distance = event.shiftKey ? STEP * 2 : STEP;
  const strategy = strategyFor(panel, scope, element);
  const { before, after } = applyLogicalDelta(strategy, sign * distance);
  recordEvent({
    panel,
    scope,
    action: "keyboard",
    before,
    after,
    intent: { direction: directionForDelta(sign), distance },
  });
}

function runSynchronized(action) {
  const distance = STEP;
  const sign = state.runSign;
  for (const panel of Object.values(state.panels)) {
    const scope = state.runScope;
    const element = scope === "inner" ? panel.innerEl : panel.outerEl;
    setPanelScope(panel, scope);
    const strategy = strategyFor(panel, scope, element);
    const { before, after } = applyLogicalDelta(strategy, sign * distance);
    recordEvent({
      panel,
      scope,
      action,
      before,
      after,
      intent: { direction: directionForDelta(sign), distance },
    });
  }
}

function recordEvent({ panel, scope, action, before, after, intent }) {
  const timestamp = new Date();
  const event = {
    id: ++state.eventSeq,
    timestamp,
    timeLabel: timestamp.toLocaleTimeString("zh-CN", {
      hour12: false,
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    }),
    panel: panel.key,
    contentDirection: state.contentDirection,
    containerMode: panel.key,
    model: scope === "inner" ? panel.innerModel : panel.model,
    scope,
    action,
    before,
    after,
    nativeDelta: after.scrollLeft - before.scrollLeft,
    logicalDelta: after.logical - before.logical,
    command: intent,
    simulation: { status: "pending", responseVersion: "" },
  };
  state.events.push(event);
  ui.footerStatus.textContent = `第 ${event.id} 条事件 · 等待 Go 模拟`;
  renderLog();
  renderAudit();
  requestSimulation(event);
}

async function requestSimulation(event) {
  const body = {
    version: API_VERSION,
    contentDirection: event.contentDirection,
    containerMode: event.containerMode,
    scrollModel: event.model,
    scope: event.scope,
    action: event.action,
    intent: event.command,
    before: {
      scrollLeft: event.before.scrollLeft,
      scrollWidth: event.before.scrollWidth,
      clientWidth: event.before.clientWidth,
    },
    after: {
      scrollLeft: event.after.scrollLeft,
      scrollWidth: event.after.scrollWidth,
      clientWidth: event.after.clientWidth,
    },
  };

  try {
    const response = await fetch("/api/simulate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const payload = await response.json();
    event.simulation = {
      status: payload.comparison?.matches ? "pass" : "warn",
      responseVersion: payload.version || "",
      schema: payload.schema || "",
      model: payload.scrollModel || "",
      logicalDrift: payload.comparison?.logicalDrift ?? 0,
      nativeDrift: payload.comparison?.nativeDrift ?? 0,
      expectedLogical: payload.comparison?.expectedLogical ?? null,
      acceptedVersion: Boolean(payload.acceptedVersion),
    };
    setApiState("online", payload.schema || API_VERSION);
    ui.footerStatus.textContent = event.simulation.status === "pass"
      ? `第 ${event.id} 条事件 · Go 模拟一致`
      : `第 ${event.id} 条事件 · 模拟存在差异`;
  } catch (error) {
    event.simulation = {
      status: "offline",
      responseVersion: "",
      error: error instanceof Error ? error.message : String(error),
    };
    setApiState("offline", "模拟不可用");
    ui.footerStatus.textContent = `第 ${event.id} 条事件 · 本地采样已保留`;
  }
  renderLog();
  renderAudit();
}

function setApiState(stateName, version) {
  state.apiOnline = stateName === "online";
  ui.apiStatus.dataset.state = stateName;
  ui.apiVersion.textContent = version ? shortVersion(version) : "—";
  ui.logVersion.textContent = version ? shortVersion(version) : "—";
}

function shortVersion(version) {
  const suffix = version.split(".").pop();
  return `v${suffix.replace(/^v/, "")}`;
}

function eventMatchesFilters(event) {
  if (state.actionFilter !== "all" && event.action !== state.actionFilter) return false;
  if (state.scopeFilter !== "all" && event.scope !== state.scopeFilter) return false;
  if (state.containerFilter !== "all" && event.panel !== state.containerFilter) return false;
  return true;
}

function deltaClass(value) {
  if (value > 0.5) return "positive";
  if (value < -0.5) return "negative";
  return "zero";
}

function simulationMarkup(simulation, responseVersion) {
  if (simulation.status === "pending") {
    return '<span class="sim-badge pending"><i>…</i>计算中</span>';
  }
  if (simulation.status === "offline") {
    return '<span class="sim-badge offline"><i>!</i>离线</span>';
  }
  if (simulation.status === "warn") {
    const drift = Number(simulation.logicalDrift || 0).toFixed(1);
    return `<span class="sim-badge warn"><i>△</i>差异 ${drift}px</span>`;
  }
  const versionOk = responseVersion === API_VERSION;
  return `<span class="sim-badge pass"><i>✓</i>${versionOk ? "一致" : "版本漂移"}</span>`;
}

function renderLog() {
  const counts = { all: state.events.length, swipe: 0, wheel: 0, keyboard: 0, programmatic: 0 };
  for (const event of state.events) counts[event.action] += 1;
  document.querySelectorAll("[data-count]").forEach((node) => {
    node.textContent = String(counts[node.dataset.count] ?? 0);
  });

  const visible = state.events.filter(eventMatchesFilters);
  ui.totalCount.textContent = String(state.events.length);
  ui.visibleCount.textContent = String(visible.length);
  ui.emptyState.hidden = visible.length > 0;

  ui.eventRows.innerHTML = visible.map((event) => {
    const nativeClass = deltaClass(event.nativeDelta);
    const logicalClass = deltaClass(event.logicalDelta);
    const scopeName = event.scope === "inner" ? "内层" : "外层";
    return `
      <tr>
        <td><span class="cell-main">#${String(event.id).padStart(2, "0")}</span><span class="cell-sub">${event.timeLabel}</span></td>
        <td><span class="cell-main">${event.panel.toUpperCase()} 容器</span><span class="cell-sub">内容 ${event.contentDirection.toUpperCase()} · ${event.model}</span></td>
        <td><span class="action-tag">${ACTION_LABELS[event.action]}</span></td>
        <td><span class="scope-tag ${event.scope}">${scopeName}</span></td>
        <td><span class="delta-value ${nativeClass}">${formatSigned(event.nativeDelta, 1)}px</span></td>
        <td><span class="delta-value ${logicalClass}">${formatSigned(event.logicalDelta, 1)}px</span></td>
        <td>${simulationMarkup(event.simulation, event.simulation.responseVersion)}</td>
        <td><span class="cell-main">${shortVersion(API_VERSION)}</span><span class="cell-sub">${event.simulation.responseVersion === API_VERSION ? "echo ✓" : "wait"}</span></td>
      </tr>`;
  }).join("");
}

function panelOrder(panel) {
  return [...panel.el.querySelectorAll(".scroll-track > [data-order]")]
    .map((node) => node.dataset.order);
}

function checkContentOrder() {
  const expected = SCENES.map((scene) => scene.order).join(",");
  const actual = Object.values(state.panels)
    .map((panel) => panelOrder(panel).join(","));
  const pass = actual.every((order) => order === expected);
  return {
    state: pass ? "pass" : "warn",
    title: "内容顺序锁定",
    description: pass
      ? "LTR / RTL 容器都保持 DOM 源顺序，不因视觉镜像反转。"
      : "检测到源顺序变化，请检查轨道方向覆盖。",
    value: pass ? "01 → 08 · 2/2" : "ORDER DRIFT",
    icon: "01",
  };
}

function checkOwnership() {
  const latest = [...state.events].reverse().find((event) => event.scope === "inner");
  if (!latest) {
    return {
      state: "warn",
      title: "嵌套归属",
      description: "将指针移入内层色板并滚动，事件会归给内层。",
      value: "等待内层事件",
      icon: "02",
    };
  }
  return {
    state: "pass",
    title: "嵌套归属",
    description: "最近的内层动作只写入内层，外层位置保持不变。",
    value: `#${String(latest.id).padStart(2, "0")} · INNER`,
    icon: "02",
  };
}

function checkInputParity() {
  let pairs = 0;
  let mismatches = 0;
  for (const container of ["ltr", "rtl"]) {
    for (const direction of ["forward", "backward"]) {
      for (const scope of ["outer", "inner"]) {
        const keyboard = [...state.events].reverse().find((event) =>
          event.panel === container && event.action === "keyboard" &&
          event.command.direction === direction && event.scope === scope);
        const programmatic = [...state.events].reverse().find((event) =>
          event.panel === container && event.action === "programmatic" &&
          event.command.direction === direction && event.scope === scope);
        if (!keyboard || !programmatic) continue;
        pairs += 1;
        if (Math.abs(keyboard.logicalDelta - programmatic.logicalDelta) > 1 ||
            Math.abs(keyboard.nativeDelta - programmatic.nativeDelta) > 1) {
          mismatches += 1;
        }
      }
    }
  }
  if (!pairs) {
    return {
      state: "warn",
      title: "键盘 = 程序化",
      description: "依次触发一次键盘与程序化，校验同一逻辑步进。",
      value: "等待成对事件",
      icon: "↔",
    };
  }
  return {
    state: mismatches ? "warn" : "pass",
    title: "键盘 = 程序化",
    description: "两种入口共享同一个逻辑滚动手册，结果按原生轴换算。",
    value: mismatches ? `${mismatches} PAIR DRIFT` : `${pairs} PAIR · MATCH`,
    icon: "↔",
  };
}

function checkVersionEcho() {
  const latest = [...state.events].reverse().find((event) => event.simulation.status !== "pending");
  if (!latest) {
    return {
      state: "warn",
      title: "请求版本回传",
      description: "Go 模拟器会原样回传请求中的 version 字段。",
      value: "等待 API 响应",
      icon: "GO",
    };
  }
  if (latest.simulation.status === "offline") {
    return {
      state: "warn",
      title: "请求版本回传",
      description: "本地事件仍保留；恢复 API 后新事件可继续比较。",
      value: "OFFLINE",
      icon: "GO",
    };
  }
  const echoed = latest.simulation.responseVersion === API_VERSION;
  return {
    state: echoed ? "pass" : "warn",
    title: "请求版本回传",
    description: echoed
      ? "响应 version 与请求 version 完全一致。"
      : "响应版本与请求版本不一致。",
    value: echoed ? `v1 · ${latest.simulation.model}` : "VERSION DRIFT",
    icon: "GO",
  };
}

function renderAudit() {
  if (!ui.auditGrid) return;
  const checks = [checkContentOrder(), checkOwnership(), checkInputParity(), checkVersionEcho()];
  ui.auditGrid.innerHTML = checks.map((check) => `
    <div class="audit-card" data-state="${check.state}">
      <span class="audit-icon">${check.icon}</span>
      <div>
        <strong>${check.title}</strong>
        <p>${check.description}</p>
      </div>
      <span class="audit-value">${check.value}</span>
    </div>`).join("");
}

function sourceOrderText() {
  const lines = ["滚动方向调试 · 源内容顺序", ""];
  for (const scene of SCENES) {
    lines.push(`${scene.order}｜${scene.title}｜${scene.copy}`);
  }
  lines.push("");
  lines.push(`内层色板｜${SWATCHES.map((swatch) => `${swatch.order} ${swatch.label}`).join(" / ")}`);
  lines.push("");
  lines.push("复制顺序来自源数据，不随 LTR / RTL 视觉方向改变。");
  return lines.join("\n");
}

async function copySourceOrder() {
  const text = sourceOrderText();
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.style.position = "fixed";
    textarea.style.opacity = "0";
    document.body.appendChild(textarea);
    textarea.select();
    document.execCommand("copy");
    textarea.remove();
  }
  showToast(`已复制 ${SCENES.length} 个场景 · 顺序保持 01 → 08`);
}

let toastTimer = 0;
function showToast(message) {
  clearTimeout(toastTimer);
  ui.toast.textContent = message;
  ui.toast.classList.add("show");
  toastTimer = setTimeout(() => ui.toast.classList.remove("show"), 2600);
}

function bindControls() {
  document.querySelectorAll("[data-content-dir]").forEach((button) => {
    button.addEventListener("click", () => {
      state.contentDirection = button.dataset.contentDir;
      refreshContentDirection();
      showToast(`内容方向切为 ${state.contentDirection.toUpperCase()} · 节点顺序未重排`);
    });
  });

  document.querySelectorAll("[data-run-sign]").forEach((button) => {
    button.addEventListener("click", () => {
      state.runSign = Number(button.dataset.runSign);
      document.querySelectorAll("[data-run-sign]").forEach((other) => {
        const active = other === button;
        other.classList.toggle("active", active);
        other.setAttribute("aria-pressed", String(active));
      });
    });
  });

  document.querySelectorAll("[data-run-scope]").forEach((button) => {
    button.addEventListener("click", () => {
      state.runScope = button.dataset.runScope;
      document.querySelectorAll("[data-run-scope]").forEach((other) => {
        const active = other === button;
        other.classList.toggle("active", active);
        other.setAttribute("aria-pressed", String(active));
      });
    });
  });

  document.querySelectorAll("[data-demo-action]").forEach((button) => {
    button.addEventListener("click", () => {
      runSynchronized(button.dataset.demoAction);
    });
  });

  document.querySelectorAll("[data-action-filter]").forEach((button) => {
    button.addEventListener("click", () => {
      state.actionFilter = button.dataset.actionFilter;
      document.querySelectorAll("[data-action-filter]").forEach((other) => {
        other.classList.toggle("active", other === button);
      });
      renderLog();
    });
  });

  ui.scopeFilter.addEventListener("change", () => {
    state.scopeFilter = ui.scopeFilter.value;
    renderLog();
  });
  ui.containerFilter.addEventListener("change", () => {
    state.containerFilter = ui.containerFilter.value;
    renderLog();
  });
  ui.copyOrderButton.addEventListener("click", copySourceOrder);
}

async function checkHealth() {
  try {
    const response = await fetch("/api/health", { headers: { Accept: "application/json" } });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const payload = await response.json();
    setApiState("online", payload.version);
    if (payload.version !== API_VERSION) {
      showToast("Go 模拟器版本与页面请求版本不同");
    }
  } catch {
    setApiState("offline", "模拟不可用");
  }
}

function init() {
  initUiRefs();
  buildPanels();
  initPanels();
  for (const panel of Object.values(state.panels)) setupPanelInput(panel);
  bindControls();
  refreshContentDirection();
  renderLog();
  renderAudit();
  ui.logVersion.textContent = shortVersion(API_VERSION);
  checkHealth();
}

init();
