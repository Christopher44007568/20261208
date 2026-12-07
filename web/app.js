import { createStore } from "./store.js";
import { detectSupport, resolveColors } from "./features.js";
import { validateOperation, contrastRatio, isBlankColor, compositeOver } from "./color.js";

const store = createStore();
const support = detectSupport();

const els = {
  scenario: document.querySelector("#scenario-select"),
  role: document.querySelector("#role-filter"),
  kind: document.querySelector("#kind-filter"),
  scenarioDesc: document.querySelector("#scenario-desc"),
  loadBtn: document.querySelector("#load-btn"),
  backBtn: document.querySelector("#back-btn"),
  reviewBtn: document.querySelector("#review-btn"),
  applyBtn: document.querySelector("#apply-btn"),
  applyHint: document.querySelector("#apply-hint"),
  themeToggle: document.querySelector("#theme-toggle"),
  supportPanel: document.querySelector("#support-panel"),
  statusPanel: document.querySelector("#status-panel"),
  resultsPanel: document.querySelector("#results-panel"),
  resultsGrid: document.querySelector("#results-grid"),
  reviewPanel: document.querySelector("#review-panel"),
  reviewSummary: document.querySelector("#review-summary"),
  filterPanel: document.querySelector("#filter-panel"),
  previewTheme: document.querySelector("#preview-theme-name"),
  appliedName: document.querySelector("#applied-theme-name"),
  cardTemplate: document.querySelector("#card-template"),
  steps: {
    filter: document.querySelector("#step-filter-indicator"),
    color: document.querySelector("#step-color-indicator"),
    review: document.querySelector("#step-review-indicator"),
  },
};

const roleLabels = { text: "文本", overlay: "透明叠加", focus: "焦点轮廓" };
const kindLabels = { "color-mix": "color-mix", relative: "相对颜色", static: "静态值" };
const sourceLabels = {
  function: "现代颜色函数",
  fallback: "静态回退",
  none: "无可用颜色（错误）",
};

// Live probe: resolve a CSS custom property under the currently applied
// <html data-theme> so contrast is genuinely recomputed after a switch.
const probe = document.createElement("span");
probe.hidden = true;
document.body.append(probe);

function themeVar(name) {
  probe.style.color = "";
  probe.style.color = `var(${name})`;
  const resolved = getComputedStyle(probe).color;
  return resolved;
}

function themeValidation(op, resolved) {
  if (isBlankColor(op.foreground)) {
    return validateOperation({
      role: op.role,
      foreground: op.foreground,
      surface: "  ",
    });
  }
  if (resolved.hardError) {
    return {
      pass: false,
      ratio: null,
      threshold: op.role === "focus" ? 3 : 4.5,
      role: op.role,
      error: "blank-color",
      note: "生效颜色为空白，已视为错误并阻止写入",
    };
  }
  let surface;
  if (op.role === "overlay") {
    // Scrim is translucent: composite it on the underlying content first,
    // then measure foreground text contrast on the flattened result.
    const flattened = compositeOver(themeVar("--scrim"), "#94a3b8");
    surface = `rgb(${flattened.r}, ${flattened.g}, ${flattened.b})`;
  } else if (op.role === "focus") {
    surface = themeVar("--surface-2");
  } else if (op.surfaceIsPanel) {
    surface = themeVar("--surface-2");
  } else {
    surface = resolved.effective;
  }
  const ratio = contrastRatio(op.foreground, surface);
  return validateOperation({
    role: op.role,
    foreground: op.foreground,
    surface: ratio === null ? " " : surface,
  });
}

async function loadScenarios() {
  const res = await fetch("/api/scenarios");
  const data = await res.json();
  for (const scenario of data.scenarios) {
    const option = document.createElement("option");
    option.value = scenario.id;
    option.textContent = scenario.label;
    option.dataset.desc = scenario.description;
    els.scenario.append(option);
  }
  updateScenarioDesc();
}

function updateScenarioDesc() {
  const option = els.scenario.selectedOptions[0];
  els.scenarioDesc.textContent = option ? option.dataset.desc : "";
}

function buildQuery() {
  const params = new URLSearchParams({
    scenario: store.state.scenario,
    role: store.state.role,
    kind: store.state.kind,
  });
  return `/api/color-operations?${params.toString()}`;
}

// Filter changes while on the color stage refetch; stale responses are dropped
// via the monotonic request token plus stage check in store.acceptResponse.
async function fetchOperations() {
  const { token, signal } = store.beginRequest("color");
  setStatus("info", "正在请求颜色函环节操作…");
  try {
    const res = await fetch(buildQuery(), { signal });
    if (!res.ok) throw new Error(`API 返回 ${res.status}`);
    const data = await res.json();
    const verdict = store.acceptResponse(token);
    if (!verdict.accepted) {
      setStatus(
        "info",
        `已忽略过期响应（原因：${verdict.reason === "stage-left" ? "已离开颜色函环节" : "筛选已再次变化"}）`,
      );
      return;
    }
    if (data.count === 0) {
      store.setOperations([]);
      setStatus("info", "Mock API 返回空结果样例：没有可渲染颜色，页面保持空状态而不写入空白颜色。");
      render();
      return;
    }
    store.setOperations(data.results);
    setStatus("info", `已加载 ${data.count} 条操作；忽略过期响应累计 ${store.state.ignored} 次。`);
    render();
  } catch (err) {
    if (err.name === "AbortError") {
      return;
    }
    const verdict = store.acceptResponse(token);
    if (!verdict.accepted) return;
    store.setError(err.message);
    setStatus("error", `请求失败：${err.message}。保留上一次有效预览，正式主题不变。`);
  }
}

function setStatus(kind, message) {
  els.statusPanel.hidden = false;
  els.statusPanel.innerHTML = "";
  const p = document.createElement("p");
  p.className = `status-line ${kind}`;
  p.textContent = message;
  els.statusPanel.append(p);
}

function renderSupport() {
  els.supportPanel.hidden = false;
  const items = [
    ["color-mix()", support.colorMix],
    ["相对颜色 rgb(from ...)", support.relative],
  ];
  els.supportPanel.innerHTML = "";
  const title = document.createElement("h2");
  title.textContent = "浏览器语法支持探测";
  const ul = document.createElement("ul");
  ul.className = "support-list";
  for (const [name, ok] of items) {
    const li = document.createElement("li");
    li.className = ok ? "ok" : "no";
    li.textContent = `${name}：${ok ? "支持" : "不支持，将使用静态回退"}`;
    ul.append(li);
  }
  els.supportPanel.append(title, ul);
}

function buildCard(op) {
  const node = els.cardTemplate.content.firstElementChild.cloneNode(true);
  const resolved = resolveColors(op, support);
  const validation = themeValidation(op, resolved);

  node.dataset.role = op.role;
  node.classList.toggle("has-error", resolved.hardError || !validation.pass);
  node.querySelector(".card-name").textContent = op.name;
  node.querySelector(".role-badge").textContent =
    `${roleLabels[op.role] || op.role} · ${kindLabels[op.kind] || op.kind}`;

  const fnSwatch = node.querySelector(".swatch-function");
  const fbSwatch = node.querySelector(".swatch-fallback");
  fnSwatch.querySelector("span").textContent =
    resolved.source === "function" ? "函数结果" : `函数不可用 → ${sourceLabels[resolved.source]}`;
  fbSwatch.querySelector("span").textContent = "静态回退";

  if (resolved.effective) {
    if (op.surfaceIsPanel) {
      fnSwatch.style.color = resolved.effective;
      fnSwatch.style.backgroundColor = "var(--surface-2)";
    } else {
      fnSwatch.style.backgroundColor = resolved.effective;
      fnSwatch.style.color = op.foreground;
    }
  } else {
    fnSwatch.classList.add("is-hard-error");
    fnSwatch.querySelector("span").textContent = "空白颜色：已标记为错误";
  }
  fbSwatch.style.backgroundColor = resolved.fallbackUsable ? op.fallback : "transparent";
  fbSwatch.classList.toggle("is-hard-error", !resolved.fallbackUsable);

  node.querySelector(".fn-text").textContent = op.function;
  node.querySelector(".source-text").textContent = sourceLabels[resolved.source];
  node.querySelector(".source-origin").textContent = op.fallbackSource;

  const contrast = node.querySelector(".contrast-text");
  contrast.textContent = validation.ratio
    ? `${validation.ratio}:1（门槛 ${validation.threshold}:1）`
    : `无法计算（${validation.note}）`;

  if (op.role === "overlay") {
    const demo = document.createElement("div");
    demo.className = "swatch overlay-demo";
    demo.textContent = "透明叠加独立校验：先合成再计算文本对比度";
    node.querySelector(".swatch-row").append(demo);
  }
  if (op.role === "focus") {
    const demo = document.createElement("div");
    demo.className = "focus-demo";
    demo.textContent = "焦点轮廓独立校验：3px 轮廓 + 2px 偏移，非文本 3:1 门槛";
    node.querySelector(".swatch-row").append(demo);
  }

  const note = node.querySelector(".card-note");
  if (resolved.hardError) {
    note.className = "card-note error";
    note.textContent = `错误：${validation.note}。该卡片不会写入正式主题。`;
  } else {
    note.className = `card-note ${validation.pass ? "pass" : "fail"}`;
    note.textContent = validation.pass
      ? `达标 · ${validation.note} · 来源：${sourceLabels[resolved.source]}`
      : `对比度未达标 · ${validation.note}`;
  }
  return { node, op, resolved, validation };
}

function render() {
  const onColorStage = store.state.stage === "color";
  els.resultsPanel.hidden = !onColorStage;
  els.reviewPanel.hidden = store.state.stage !== "review";
  els.backBtn.hidden = store.state.stage === "filter";
  els.reviewBtn.hidden = store.state.stage !== "color";

  for (const [key, el] of Object.entries(els.steps)) {
    el.classList.toggle("is-active", key === store.state.stage);
  }

  els.previewTheme.textContent = `预览主题：${store.state.theme === "dark" ? "深色" : "浅色"}`;
  els.appliedName.textContent = store.state.appliedTheme === "dark" ? "深色" : "浅色";
  els.themeToggle.textContent = `切换到${store.state.theme === "dark" ? "浅色" : "深色"}预览`;
  els.themeToggle.setAttribute("aria-pressed", String(store.state.theme === "dark"));

  els.resultsGrid.innerHTML = "";
  if (store.state.operations.length === 0) {
    const empty = document.createElement("div");
    empty.className = "empty-state";
    empty.textContent = "当前场景与筛选条件下无颜色函环节操作（空结果样例）。";
    els.resultsGrid.append(empty);
  } else {
    const rendered = store.state.operations.map(buildCard);
    rendered.forEach(({ node }) => els.resultsGrid.append(node));
    renderReview(rendered);
  }
}

function renderReview(rendered) {
  const failures = rendered.filter((r) => r.resolved.hardError || !r.validation.pass);
  const passes = rendered.length - failures.length;
  const ul = document.createElement("ul");
  ul.className = "review-list";
  for (const item of rendered) {
    const li = document.createElement("li");
    const bad = item.resolved.hardError || !item.validation.pass;
    li.className = bad ? "bad" : "ok";
    li.textContent = `${bad ? "✕" : "✓"} ${item.op.name}（${roleLabels[item.op.role]}）— ${
      bad ? item.resolved.hardError ? "空白/不可用颜色" : "对比度未达标" : "达标"
    }`;
    ul.append(li);
  }
  els.reviewSummary.innerHTML = "";
  const p = document.createElement("p");
  p.textContent = `共 ${rendered.length} 条：${passes} 条达标，${failures.length} 条存在问题。仅在全部通过时允许写入正式主题。`;
  els.reviewSummary.append(p, ul);

  const canApply = failures.length === 0 && rendered.length > 0;
  els.applyBtn.disabled = !canApply;
  els.applyHint.textContent = canApply
    ? "全部检查通过，可写入正式主题。"
    : "存在未解决的错误或对比度失败，写入已锁定，正式主题保持不变。";
}

function bindEvents() {
  els.scenario.addEventListener("change", () => {
    updateScenarioDesc();
    store.setFilters({ scenario: els.scenario.value });
    if (store.state.stage === "color") fetchOperations();
  });
  for (const [key, el] of [["role", els.role], ["kind", els.kind]]) {
    el.addEventListener("change", () => {
      store.setFilters({ [key]: el.value });
      if (store.state.stage === "color") fetchOperations();
    });
  }
  els.loadBtn.addEventListener("click", () => {
    store.setStage("color");
    renderSupport();
    fetchOperations();
  });
  els.backBtn.addEventListener("click", () => store.setStage("filter"));
  els.reviewBtn.addEventListener("click", () => store.setStage("review"));
  els.themeToggle.addEventListener("click", () => {
    // Recompute contrast for the new theme without touching the applied theme.
    const next = store.state.theme === "dark" ? "light" : "dark";
    document.documentElement.dataset.theme = next;
    store.setTheme(next);
    render();
    setStatus("info", `已切换到${next === "dark" ? "深色" : "浅色"}预览并重新计算对比度，正式主题仍为${
      store.state.appliedTheme === "dark" ? "深色" : "浅色"
    }。`);
  });
  els.applyBtn.addEventListener("click", () => {
    if (els.applyBtn.disabled) return;
    store.commitTheme();
    render();
    setStatus("info", "预览已写入正式主题。");
  });
}

loadScenarios().then(bindEvents);
