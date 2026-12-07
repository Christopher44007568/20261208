const STORAGE_KEY = "chronolab.reltime.editor.v1";
const TIMEZONE = "Asia/Shanghai";
const SCENARIOS = [
  { key: "just", label: "刚刚", offset: -7, meta: "−7 秒" },
  { key: "minutes", label: "分钟", offset: -180, meta: "−3 分钟" },
  { key: "hours", label: "小时", offset: -7200, meta: "−2 小时" },
  { key: "date", label: "日期", offset: -86400, meta: "−1 天" },
  { key: "future", label: "未来", offset: 10800, meta: "+3 小时" },
];
const PROBE_OFFSETS = [-59, -60, -180, -3599, -3600, -7200, -86399, -86400, -172800, 10800];
const LOCALE_META = {
  "zh-CN": { flag: "中", native: "简体中文", region: "中国" },
  "en-US": { flag: "EN", native: "English", region: "United States" },
  "ja-JP": { flag: "日", native: "日本語", region: "日本" },
  "ko-KR": { flag: "한", native: "한국어", region: "대한민국" },
  "ru-RU": { flag: "РУ", native: "Русский", region: "Россия" },
  "ar-SA": { flag: "ع", native: "العربية", region: "السعودية" },
  "de-DE": { flag: "DE", native: "Deutsch", region: "Deutschland" },
  "es-ES": { flag: "ES", native: "Español", region: "España" },
  "fr-FR": { flag: "FR", native: "Français", region: "France" },
  "xx-YY": { flag: "XX", native: "Demo incomplete", region: "词形不完整" },
  "zz-ZZ": { flag: "ZZ", native: "Demo unknown", region: "未知复数规则" },
  "qq-QQ": { flag: "QQ", native: "Demo missing", region: "数据包缺失" },
};
const ALL_LOCALES = Object.keys(LOCALE_META);

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function localParts(date = new Date()) {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: TIMEZONE,
    year: "numeric", month: "2-digit", day: "2-digit",
    hour: "2-digit", minute: "2-digit", second: "2-digit",
    hourCycle: "h23",
  }).formatToParts(date);
  const values = Object.fromEntries(parts.map((part) => [part.type, part.value]));
  return `${values.year}-${values.month}-${values.day}T${values.hour}:${values.minute}:${values.second}`;
}

function localToISO(local) {
  if (!local) throw new Error("时间不能为空");
  const normalized = local.length === 16 ? `${local}:00` : local;
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2})?$/.test(normalized)) {
    throw new Error(`无法解析时间 ${local}`);
  }
  return `${normalized.slice(0, 19)}+08:00`;
}

function offsetLocal(referenceLocal, offsetSeconds) {
  const base = new Date(localToISO(referenceLocal));
  return localParts(new Date(base.getTime() + offsetSeconds * 1000));
}

function secondsBetween(referenceLocal, targetLocal) {
  return Math.trunc((new Date(localToISO(targetLocal)) - new Date(localToISO(referenceLocal))) / 1000);
}

function formatDelta(seconds) {
  const abs = Math.abs(seconds);
  const days = Math.floor(abs / 86400);
  const hours = Math.floor((abs % 86400) / 3600);
  const minutes = Math.floor((abs % 3600) / 60);
  const secs = abs % 60;
  const hhmmss = `${String(hours + days * 24).padStart(2, "0")}:${String(minutes).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;
  return hhmmss;
}

function formatClock(local) {
  if (!local) return "—";
  return local.replace("T", " ");
}

function canonicalSignature(reference, target, locales) {
  return `${reference}|${target}|${TIMEZONE}|${[...locales].sort().join(",")}`;
}

function enabledLocales() {
  return ALL_LOCALES.filter((locale) => state.locales[locale]?.enabled);
}

function defaultEnabled() {
  return Object.fromEntries(ALL_LOCALES.map((locale) => [locale, { enabled: true }]));
}

function freshState() {
  const referenceLocal = localParts();
  return {
    referenceLocal,
    targetLocal: offsetLocal(referenceLocal, -180),
    locales: defaultEnabled(),
    checkpoints: [],
  };
}

function readStoredState() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return freshState();
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== "object") return freshState();
    const fallback = freshState();
    const locales = { ...defaultEnabled() };
    for (const locale of ALL_LOCALES) {
      locales[locale] = { enabled: parsed.locales?.[locale]?.enabled !== false };
    }
    return {
      referenceLocal: typeof parsed.referenceLocal === "string" ? parsed.referenceLocal : fallback.referenceLocal,
      targetLocal: typeof parsed.targetLocal === "string" ? parsed.targetLocal : fallback.targetLocal,
      locales,
      checkpoints: Array.isArray(parsed.checkpoints) ? parsed.checkpoints.slice(0, 5) : [],
    };
  } catch {
    return freshState();
  }
}

let state = readStoredState();
let serverMeta = null;
let results = new Map();
let currentVersion = "—";
let currentResponse = null;
let scenarioRows = Object.fromEntries(SCENARIOS.map((item) => [item.key, new Map()]));
let probeRows = [];
let probeLocale = "zh-CN";
let requestToken = 0;
let mainController = null;
let scenarioBusy = false;
let pendingEntries = new Map();
let task = null;
let taskPendingLocales = new Set();
let conflictCheckpoint = null;
let toastTimer = null;
let computeTimer = null;

function persistState() {
  localStorage.setItem(STORAGE_KEY, JSON.stringify({
    referenceLocal: state.referenceLocal,
    targetLocal: state.targetLocal,
    locales: state.locales,
    checkpoints: state.checkpoints.slice(0, 5),
  }));
}

function showToast(message, kind = "ok") {
  const toast = $("#toast");
  toast.textContent = message;
  toast.classList.toggle("error", kind === "error");
  toast.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { toast.hidden = true; }, 3600);
}

async function apiEvaluate({ reference = state.referenceLocal, target, locales, signal }) {
  const response = await fetch("/api/evaluate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      referenceTime: localToISO(reference),
      targetTime: localToISO(target),
      timezone: TIMEZONE,
      locales,
    }),
    signal,
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(payload?.error?.message || `引擎返回 HTTP ${response.status}`);
  }
  return payload;
}

async function loadMeta() {
  const status = $("#engineStatus");
  const copy = $(".status-copy", status);
  try {
    const response = await fetch("/api/meta");
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    serverMeta = await response.json();
    status.dataset.state = "online";
    copy.innerHTML = `<b>Go 引擎</b><small>${escapeHTML(serverMeta.engineVersion)}</small>`;
    $("#footerEngine").textContent = `engine ${serverMeta.engineVersion}`;
    return true;
  } catch (error) {
    status.dataset.state = "offline";
    copy.innerHTML = `<b>Go 引擎</b><small>离线</small>`;
    showToast(`Go 引擎连接失败：${error.message}`, "error");
    return false;
  }
}

function setBusy(busy, errored = false) {
  const pill = $("#livePill");
  $("#recalculateButton").disabled = busy;
  if (busy) {
    pill.dataset.state = "busy";
    pill.textContent = "RUN";
  } else {
    pill.dataset.state = errored ? "error" : "live";
    pill.textContent = errored ? "ERR" : "LIVE";
  }
}

function showComputeError(error) {
  setBusy(false, true);
  showToast(error.message || String(error), "error");
}

async function computeAll({ clearCanceled = true } = {}) {
  const token = ++requestToken;
  mainController?.abort();
  mainController = new AbortController();
  const { signal } = mainController;
  setBusy(true);

  let referenceISO;
  let targetISO;
  try {
    referenceISO = localToISO(state.referenceLocal);
    targetISO = localToISO(state.targetLocal);
  } catch (error) {
    showComputeError(error);
    return;
  }

  const locales = enabledLocales();
  if (clearCanceled) taskPendingLocales.clear();
  scenarioBusy = true;
  $("#scenarioMatrix").classList.add("is-loading");

  const scenarioTargets = SCENARIOS.map((scenario) => ({
    ...scenario,
    target: offsetLocal(state.referenceLocal, scenario.offset),
  }));
  const probeTargets = PROBE_OFFSETS.map((offset) => ({
    offset,
    target: offsetLocal(state.referenceLocal, offset),
  }));

  try {
    const mainPromise = locales.length
      ? apiEvaluate({ reference: state.referenceLocal, target: state.targetLocal, locales, signal })
      : Promise.resolve(null);
    const scenarioPromises = locales.length
      ? scenarioTargets.map((item) => apiEvaluate({
          reference: state.referenceLocal, target: item.target, locales, signal,
        }).then((payload) => ({ key: item.key, payload })))
      : [];
    const probePromise = enabledLocales().includes(probeLocale)
      ? Promise.all(probeTargets.map((item) => apiEvaluate({
          reference: state.referenceLocal,
          target: item.target,
          locales: [probeLocale],
          signal,
        }).then((payload) => ({ offset: item.offset, payload }))))
      : Promise.resolve([]);

    const [main, scenarioPairs, probes] = await Promise.all([
      mainPromise,
      Promise.all(scenarioPromises),
      probePromise,
    ]);
    if (token !== requestToken) return;

    currentResponse = main;
    currentVersion = main?.version || "empty";
    results = new Map((main?.results || []).map((item) => [item.locale, item]));
    if (main?.results) {
      for (const result of main.results) {
        if (result.status === "ok") taskPendingLocales.delete(result.locale);
      }
    }
    for (const scenario of SCENARIOS) scenarioRows[scenario.key] = new Map();
    for (const { key, payload } of scenarioPairs) {
      scenarioRows[key] = new Map(payload.results.map((item) => [item.locale, item]));
    }
    probeRows = probes.map(({ offset, payload }) => ({
      offset,
      result: payload.results[0],
    }));
    rebuildPending();
    renderAll();
    setBusy(false);
    scenarioBusy = false;
  } catch (error) {
    if (error.name === "AbortError" || token !== requestToken) return;
    scenarioBusy = false;
    showComputeError(error);
  }
}

function rebuildPending() {
  pendingEntries.clear();
  for (const locale of ALL_LOCALES) {
    if (!state.locales[locale]?.enabled) {
      pendingEntries.set(locale, {
        locale,
        reason: "语言配置已停用，缺少 locale 依赖；不会沿用旧的成功值。",
        source: "config-disabled",
      });
      continue;
    }
    const result = results.get(locale);
    if (result?.status === "missing_data") {
      pendingEntries.set(locale, {
        locale,
        reason: result.error?.message || "locale 数据包缺失，无法生成相对时间表达。",
        source: "locale-data-missing",
      });
      continue;
    }
    if (taskPendingLocales.has(locale)) {
      pendingEntries.set(locale, {
        locale,
        reason: task?.canceledReason || "检查任务已取消，该语言缺少本次检查结果。",
        source: "task-canceled",
      });
    }
  }
}

function renderTimeControls() {
  if ($("#referenceInput").value !== state.referenceLocal) $("#referenceInput").value = state.referenceLocal;
  if ($("#targetInput").value !== state.targetLocal) $("#targetInput").value = state.targetLocal;
  const delta = secondsBetween(state.referenceLocal, state.targetLocal);
  const badge = $("#directionBadge");
  const direction = delta < 0 ? "past" : delta > 0 ? "future" : "now";
  badge.dataset.direction = direction;
  badge.textContent = direction === "past" ? "过去" : direction === "future" ? "未来" : "同刻";
  $("#deltaSign").textContent = delta < 0 ? "−" : delta > 0 ? "+" : "·";
  $("#deltaSign").style.color = delta > 0 ? "var(--lime)" : delta < 0 ? "var(--amber)" : "var(--aqua)";
  $("#deltaValue").textContent = formatDelta(delta);
  $("#deltaCaption").textContent = delta < 0 ? "目标早于基准" : delta > 0 ? "目标晚于基准" : "两个时间完全重合";
  try {
    $("#referenceEpoch").textContent = `${Math.round(new Date(localToISO(state.referenceLocal)).getTime() / 1000)} / epoch s`;
  } catch {
    $("#referenceEpoch").textContent = "invalid timestamp";
  }
  for (const chip of $$(".offset-chips button")) {
    const offset = Number(chip.dataset.offset);
    chip.classList.toggle("active", state.targetLocal === offsetLocal(state.referenceLocal, offset));
  }
  const active = enabledLocales();
  $("#localeSummary").textContent = `${active.length} / ${ALL_LOCALES.length} 个语言启用 · ${probeLocale}`;
  const toggleAll = $("#toggleAllButton");
  toggleAll.textContent = active.length === ALL_LOCALES.length ? "全部停用" : "全部启用";
  $("#statOk").textContent = String([...results.values()].filter((item) => item.status === "ok").length);
  $("#statFallback").textContent = String([...results.values()].filter((item) => item.fallback?.used).length);
  $("#statMissing").textContent = String([...results.values()].filter((item) => item.status === "missing_data").length);
  $("#statVersion").textContent = currentVersion;
  $("#statVersion").title = currentVersion;
  $("#checkpointVersion").textContent = currentVersion;
}

function matrixStatus(result) {
  if (!result) return { className: "pending", label: "等待" };
  if (result.status === "missing_data") return { className: "missing", label: "缺数据" };
  if (result.fallback?.used) return { className: "fallback", label: "回退" };
  return { className: "ok", label: "正常" };
}

function renderScenarioMatrix() {
  const table = $("#scenarioMatrix");
  const head = $("thead", table);
  const body = $("tbody", table);
  table.classList.remove("is-loading");
  const active = enabledLocales();
  head.innerHTML = `<tr><th>时间切片</th>${active.map((locale) => `<th>${escapeHTML(locale)}</th>`).join("")}</tr>`;
  if (!active.length) {
    body.innerHTML = `<tr><td colspan="2" class="matrix-loading">没有启用的 locale。启用至少一种语言后重新计算。</td></tr>`;
    return;
  }
  body.innerHTML = SCENARIOS.map((scenario) => {
    const row = scenarioRows[scenario.key];
    const cells = active.map((locale) => {
      const result = row.get(locale);
      if (scenarioBusy && !result) {
        return `<td><div class="matrix-cell"><span class="matrix-loading">计算中…</span></div></td>`;
      }
      if (!result) {
        return `<td><div class="matrix-cell"><span class="missing-text">等待结果</span></div></td>`;
      }
      const status = matrixStatus(result);
      const text = result.status === "missing_data" ? "缺数据 · 未生成" : result.text;
      const meta = result.status === "missing_data"
        ? escapeHTML(result.error?.code || "LOCALE_DATA_MISSING")
        : `${escapeHTML(result.bucket)} · ${escapeHTML(result.pluralCategory || "—")}`;
      return `<td class="${status.className === "fallback" ? "fallback-cell" : ""}">
        <div class="matrix-cell">
          <span class="status-chip ${status.className}">${status.label}</span>
          <span class="matrix-text">${escapeHTML(text)}</span>
          <span class="matrix-meta">${meta}</span>
        </div>
      </td>`;
    }).join("");
    return `<tr><th><span class="scenario-title"><b>${scenario.label}</b><small>${scenario.meta}</small></span></th>${cells}</tr>`;
  }).join("");
}

function localeCard(locale) {
  const meta = LOCALE_META[locale];
  const enabled = state.locales[locale]?.enabled;
  const result = results.get(locale);
  const pending = pendingEntries.get(locale);
  let cardState = "ok";
  let status = { className: "ok", label: "正常" };
  let display = "—";
  let textClass = "";
  let detail = "";

  if (!enabled) {
    cardState = "disabled";
    status = { className: "pending", label: "已停用" };
    display = "待处理";
    textClass = "text-pending";
    detail = "缺少启用的 locale 依赖，重新启用后再计算。";
  } else if (taskPendingLocales.has(locale)) {
    cardState = "pending";
    status = { className: "pending", label: "待处理" };
    display = "任务已取消";
    textClass = "text-pending";
    detail = pending?.reason || "被取消的任务未提供该语言结果。";
  } else if (result?.status === "missing_data") {
    cardState = "missing";
    status = { className: "missing", label: "缺数据" };
    display = "未生成表达";
    textClass = "text-missing";
    detail = result.error?.message || "locale 数据包缺失。";
  } else if (result?.fallback?.used) {
    cardState = "fallback";
    status = { className: "fallback", label: "明确回退" };
    display = result.text;
    textClass = "text-fallback";
  } else if (result?.status === "ok") {
    display = result.text;
  } else {
    cardState = "pending";
    status = { className: "pending", label: "等待" };
    display = "计算中…";
    textClass = "text-pending";
    detail = "等待 Go 引擎返回。";
  }

  const showCurrentResult = enabled && !taskPendingLocales.has(locale) && result?.status === "ok";
  const fallbackNote = showCurrentResult && result?.fallback?.used
    ? `<div class="fallback-note">${escapeHTML(result.fallback.reason)} · ${escapeHTML(result.fallback.detail)}</div>`
    : enabled && !taskPendingLocales.has(locale) && result?.status === "missing_data"
      ? `<div class="fallback-note">${escapeHTML(result.error?.code)} · 不生成成功值</div>`
      : "";
  const tags = showCurrentResult
    ? `<span>${escapeHTML(result.bucket)}/${escapeHTML(result.unit)}</span><span>n=${result.count}</span><span>${escapeHTML(result.pluralCategory || "—")}</span>`
    : `<span>${escapeHTML(status.label)}</span>`;
  const footNote = showCurrentResult ? result.dateText : detail || "无可用结果";
  return `<article class="locale-card" data-state="${cardState}" data-testid="locale-${locale}">
    <div class="locale-head">
      <div class="locale-id">
        <span class="locale-flag">${escapeHTML(meta.flag)}</span>
        <span class="locale-name"><b>${escapeHTML(locale)}</b><small>${escapeHTML(meta.native)} · ${escapeHTML(meta.region)}</small></span>
      </div>
      <button class="locale-toggle" type="button" data-locale="${locale}" aria-checked="${enabled}" aria-label="${enabled ? "停用" : "启用"} ${locale}" title="${enabled ? "停用" : "启用"}"></button>
    </div>
    <div class="locale-result ${textClass}" data-testid="result-${locale}">${escapeHTML(display)}</div>
    <div class="locale-foot">
      <div class="locale-tags"><span class="status-chip ${status.className}">${status.label}</span>${tags}</div>
      <span class="locale-date">${escapeHTML(footNote)}</span>
    </div>
    ${fallbackNote}
  </article>`;
}

function renderLocaleCards() {
  $("#localeGrid").innerHTML = ALL_LOCALES.map(localeCard).join("");
}

function renderPending() {
  const entries = [...pendingEntries.values()];
  $("#pendingCount").textContent = `${entries.length} 项待处理`;
  const list = $("#pendingList");
  if (!entries.length) {
    list.innerHTML = `<div class="pending-empty"><span>✓</span><div>当前没有缺依赖条目。任务取消或 locale 数据缺失时，条目会进入这里，而不会显示成功值。</div></div>`;
    return;
  }
  list.innerHTML = entries.map((entry) => `<article class="pending-item" data-testid="pending-${entry.locale}">
    <div class="pending-top"><b>${escapeHTML(entry.locale)}</b><span class="status-chip pending">待处理</span></div>
    <div class="pending-reason">${escapeHTML(entry.reason)}</div>
    <div class="pending-source">${escapeHTML(entry.source)} · text=null</div>
  </article>`).join("");
}

function renderProbes() {
  const select = $("#boundaryLocale");
  const active = enabledLocales();
  if (!select.options.length) {
    select.innerHTML = ALL_LOCALES.map((locale) => `<option value="${locale}" ${locale === probeLocale ? "selected" : ""}>${locale}</option>`).join("");
  }
  const body = $("#probeTable tbody");
  if (!active.includes(probeLocale)) {
    body.innerHTML = `<tr><td colspan="5" class="missing-text">${escapeHTML(probeLocale)} 已停用或缺少依赖，边界探针进入待处理区。</td></tr>`;
    return;
  }
  if (!probeRows.length) {
    body.innerHTML = `<tr><td colspan="5" class="matrix-loading">等待边界探针返回…</td></tr>`;
    return;
  }
  body.innerHTML = probeRows.map(({ offset, result }) => {
    const sign = offset > 0 ? "+" : "";
    if (!result) {
      return `<tr><td>${sign}${offset}s</td><td colspan="4" class="is-missing">无结果</td></tr>`;
    }
    if (result.status === "missing_data") {
      return `<tr><td class="probe-offset">${sign}${offset}s</td><td colspan="4" class="is-missing">缺数据 · ${escapeHTML(result.error?.code || "MISSING")}</td></tr>`;
    }
    const boundary = result.boundary.atEntryBoundary ? "入口边界"
      : result.boundary.atNextBoundary ? "下一档边界"
      : "—";
    const className = result.fallback?.used ? "is-fallback" : result.direction === "future" ? "probe-boundary" : "";
    return `<tr class="${className}">
      <td class="probe-offset">${sign}${offset}s</td>
      <td>${escapeHTML(result.bucket)}</td>
      <td class="probe-category">${escapeHTML(result.pluralCategory || "—")}</td>
      <td><span class="probe-text">${escapeHTML(result.text)}</span></td>
      <td class="${result.boundary.atEntryBoundary || result.boundary.atNextBoundary ? "probe-boundary" : ""}">${boundary}</td>
    </tr>`;
  }).join("");
}

function renderCheckpointMeta() {
  const latest = state.checkpoints[0];
  if (!latest) {
    $("#checkpointMeta").textContent = "尚未保存检查点";
    return;
  }
  $("#checkpointMeta").innerHTML = `${state.checkpoints.length} 个检查点 · 最近 ${escapeHTML(latest.createdAt)}<br>${escapeHTML(latest.version)} · ${escapeHTML(latest.referenceLocal)} → ${escapeHTML(latest.targetLocal)}`;
}

function renderAll() {
  renderTimeControls();
  renderScenarioMatrix();
  renderLocaleCards();
  renderPending();
  renderProbes();
  renderCheckpointMeta();
}

function renderTaskStrip() {
  const strip = $("#taskStrip");
  if (!task) {
    strip.hidden = true;
    return;
  }
  strip.hidden = false;
  const title = $("#taskTitle");
  const caption = $("#taskCaption");
  const count = $("#taskCount");
  const progress = $("#taskProgressBar");
  const cancel = $("#cancelTaskButton");
  if (task.status === "running") {
    title.textContent = "逐语言检查任务运行中";
    caption.textContent = "每个 locale 单独请求 Go 引擎；取消后未完成条目进入待处理区。";
    count.textContent = `${task.completed} / ${task.total}`;
    progress.style.width = `${task.total ? (task.completed / task.total) * 100 : 0}%`;
    cancel.textContent = "取消任务";
    cancel.className = "danger-button";
  } else if (task.status === "canceled") {
    title.textContent = "检查任务已取消";
    caption.textContent = `${task.pendingAdded} 个缺依赖条目已进入待处理区，未伪造成功值。`;
    count.textContent = `${task.completed} / ${task.total}`;
    progress.style.width = `${task.total ? (task.completed / task.total) * 100 : 0}%`;
    progress.style.background = "var(--red)";
    cancel.textContent = "关闭";
    cancel.className = "ghost-button";
  } else {
    title.textContent = "检查任务完成";
    caption.textContent = "所有已启用 locale 都返回了可核对结果。";
    count.textContent = `${task.completed} / ${task.total}`;
    progress.style.width = "100%";
    progress.style.background = "var(--lime)";
    cancel.textContent = "关闭";
    cancel.className = "ghost-button";
  }
}

async function startCheckTask() {
  if (task?.status === "running") return;
  const locales = enabledLocales();
  if (!locales.length) {
    showToast("没有启用的 locale，无法运行检查任务。", "error");
    return;
  }
  taskPendingLocales.clear();
  const controller = new AbortController();
  task = {
    status: "running",
    total: locales.length,
    completed: 0,
    pendingAdded: 0,
    canceledReason: "",
    controller,
    reference: state.referenceLocal,
    target: state.targetLocal,
  };
  $("#runCheckButton").disabled = true;
  rebuildPending();
  renderPending();
  renderLocaleCards();
  renderTaskStrip();

  for (const locale of locales) {
    if (task.status !== "running") break;
    try {
      const payload = await apiEvaluate({
        reference: task.reference,
        target: task.target,
        locales: [locale],
        signal: controller.signal,
      });
      const result = payload.results[0];
      if (task.status !== "running") break;
      results.set(locale, result);
      if (result?.status === "ok") taskPendingLocales.delete(locale);
      task.completed++;
      rebuildPending();
      renderLocaleCards();
      renderPending();
      renderTaskStrip();
      await sleep(180);
    } catch (error) {
      if (error.name === "AbortError") break;
      task.status = "canceled";
      task.canceledReason = `检查任务失败并停止：${error.message}`;
      addUnfinishedTaskEntries(locales);
      break;
    }
  }

  $("#runCheckButton").disabled = false;
  if (task.status === "running") {
    task.status = "complete";
    showToast(`检查任务完成：${task.completed} 个 locale 已核对。`);
  }
  rebuildPending();
  renderLocaleCards();
  renderPending();
  renderTaskStrip();
}

function addUnfinishedTaskEntries(locales) {
  for (const locale of locales.slice(task.completed)) taskPendingLocales.add(locale);
  task.pendingAdded = taskPendingLocales.size;
}

function cancelCheckTask() {
  if (!task) return;
  if (task.status === "running") {
    task.status = "canceled";
    task.canceledReason = "用户取消了检查任务；未完成 locale 缺少本次依赖，已转入待处理区。";
    task.controller.abort();
    addUnfinishedTaskEntries(enabledLocales());
    rebuildPending();
    renderLocaleCards();
    renderPending();
    renderTaskStrip();
    showToast("任务已取消，未取得结果的 locale 已进入待处理区。");
    return;
}
  task = null;
  renderTaskStrip();
}

function interruptTask(reason) {
  if (task?.status !== "running") return;
  task.status = "canceled";
  task.canceledReason = reason;
  task.controller.abort();
  addUnfinishedTaskEntries(enabledLocales());
  task = null;
  renderTaskStrip();
}

function saveCheckpoint() {
  const checkpoint = {
    id: `cp-${Date.now()}`,
    version: currentVersion,
    signature: canonicalSignature(state.referenceLocal, state.targetLocal, enabledLocales()),
    referenceLocal: state.referenceLocal,
    targetLocal: state.targetLocal,
    enabled: Object.fromEntries(ALL_LOCALES.map((locale) => [locale, state.locales[locale]?.enabled !== false])),
    createdAt: new Date().toLocaleString("zh-CN", { hour12: false, timeZone: TIMEZONE }),
  };
  state.checkpoints.unshift(checkpoint);
  state.checkpoints = state.checkpoints.slice(0, 5);
  persistState();
  renderCheckpointMeta();
  showToast(`检查点已保存：${checkpoint.version}`);
}

function checkpointDiff(checkpoint) {
  const currentEnabled = enabledLocales();
  const oldEnabled = ALL_LOCALES.filter((locale) => checkpoint.enabled?.[locale] !== false);
  const rows = [];
  if (checkpoint.referenceLocal !== state.referenceLocal) {
    rows.push(`<span><b>基准</b><em>${escapeHTML(checkpoint.referenceLocal)}</em><i>${escapeHTML(state.referenceLocal)}</i></span>`);
  }
  if (checkpoint.targetLocal !== state.targetLocal) {
    rows.push(`<span><b>目标</b><em>${escapeHTML(checkpoint.targetLocal)}</em><i>${escapeHTML(state.targetLocal)}</i></span>`);
  }
  if (oldEnabled.join(",") !== currentEnabled.join(",")) {
    rows.push(`<span><b>语言</b><em>${escapeHTML(oldEnabled.join(", "))}</em><i>${escapeHTML(currentEnabled.join(", "))}</i></span>`);
  }
  if (checkpoint.version !== currentVersion) {
    rows.push(`<span><b>版本</b><em>${escapeHTML(checkpoint.version)}</em><i>${escapeHTML(currentVersion)}</i></span>`);
  }
  return rows.length ? rows.join("") : `<span><b>版本</b><em>${escapeHTML(checkpoint.signature)}</em><i>${escapeHTML(canonicalSignature(state.referenceLocal, state.targetLocal, currentEnabled))}</i></span>`;
}

function showCheckpointConflict(checkpoint) {
  conflictCheckpoint = checkpoint;
  const box = $("#checkpointConflict");
  box.hidden = false;
  $("#conflictCopy").textContent = "旧检查点与当前编辑器版本不一致。先核对下列差异，确认后才能恢复，当前配置不会被直接覆盖。";
  $("#conflictDiff").innerHTML = checkpointDiff(checkpoint);
  box.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function hideCheckpointConflict() {
  conflictCheckpoint = null;
  $("#checkpointConflict").hidden = true;
}

function restoreCheckpoint(checkpoint) {
  state.referenceLocal = checkpoint.referenceLocal;
  state.targetLocal = checkpoint.targetLocal;
  for (const locale of ALL_LOCALES) {
    state.locales[locale] = { enabled: checkpoint.enabled?.[locale] !== false };
  }
  if (typeof checkpoint.probeLocale === "string" && ALL_LOCALES.includes(checkpoint.probeLocale)) {
    probeLocale = checkpoint.probeLocale;
    $("#boundaryLocale").value = probeLocale;
  }
  hideCheckpointConflict();
  persistState();
  computeAll();
  showToast("旧检查点已通过核对并恢复，正在按原始时间重算。");
}

function requestRestoreCheckpoint() {
  const checkpoint = state.checkpoints[0];
  if (!checkpoint) {
    showToast("还没有可恢复的检查点。", "error");
    return;
  }
  const sameVersion = checkpoint.version === currentVersion;
  const sameSignature = checkpoint.signature === canonicalSignature(state.referenceLocal, state.targetLocal, enabledLocales());
  if (sameVersion && sameSignature) {
    restoreCheckpoint(checkpoint);
    return;
  }
  showCheckpointConflict(checkpoint);
}

function scheduleCompute(delay = 180) {
  clearTimeout(computeTimer);
  computeTimer = setTimeout(() => computeAll(), delay);
}

function updateReference(value) {
  if (!value) return;
  interruptTask("基准时间变化，原检查任务已取消。");
  state.referenceLocal = value;
  persistState();
  renderTimeControls();
  scheduleCompute();
}

function updateTarget(value) {
  if (!value) return;
  interruptTask("目标时间变化，原检查任务已取消。");
  state.targetLocal = value;
  persistState();
  renderTimeControls();
  scheduleCompute();
}

function setOffset(offset) {
  interruptTask("目标时间偏移变化，原检查任务已取消。");
  state.targetLocal = offsetLocal(state.referenceLocal, offset);
  persistState();
  renderTimeControls();
  computeAll();
}

function exportSnapshot() {
  const payload = {
    contract: "reltime.editor-snapshot/v1",
    engineVersion: serverMeta?.engineVersion || "unknown",
    generatedAt: new Date().toISOString(),
    timezone: TIMEZONE,
    referenceTime: localToISO(state.referenceLocal),
    targetTime: localToISO(state.targetLocal),
    version: currentVersion,
    locales: Object.fromEntries(ALL_LOCALES.map((locale) => [locale, state.locales[locale]])),
    results: [...results.values()],
    scenarios: Object.fromEntries(SCENARIOS.map((scenario) => [
      scenario.key,
      [...scenarioRows[scenario.key].values()],
    ])),
    pending: [...pendingEntries.values()],
  };
  const blob = new Blob([`${JSON.stringify(payload, null, 2)}\n`], { type: "application/json" });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `reltime-snapshot-${state.referenceLocal.replaceAll(":", "-")}.json`;
  anchor.click();
  URL.revokeObjectURL(url);
  showToast("当前快照已导出，包含 text=null 的缺数据结果。");
}

function wireEvents() {
  $("#referenceInput").addEventListener("change", (event) => updateReference(event.target.value));
  $("#targetInput").addEventListener("change", (event) => updateTarget(event.target.value));
  $("#nowButton").addEventListener("click", () => {
    const now = localParts();
    updateReference(now);
  });
  $("#shiftBackButton").addEventListener("click", () => {
    const shifted = offsetLocal(state.referenceLocal, -60);
    updateReference(shifted);
  });
  $("#shiftForwardButton").addEventListener("click", () => {
    const shifted = offsetLocal(state.referenceLocal, 60);
    updateReference(shifted);
  });
  for (const chip of $$(".offset-chips button")) {
    chip.addEventListener("click", () => setOffset(Number(chip.dataset.offset)));
  }
  $("#recalculateButton").addEventListener("click", () => {
    interruptTask("用户重新计算，原检查任务已取消。");
    computeAll();
  });
  $("#exportButton").addEventListener("click", exportSnapshot);
  $("#runCheckButton").addEventListener("click", startCheckTask);
  $("#cancelTaskButton").addEventListener("click", cancelCheckTask);
  $("#localeGrid").addEventListener("click", (event) => {
    const button = event.target.closest(".locale-toggle");
    if (!button) return;
    const locale = button.dataset.locale;
    const enabled = !state.locales[locale].enabled;
    state.locales[locale] = { enabled };
    if (!enabled) taskPendingLocales.delete(locale);
    persistState();
    rebuildPending();
    renderLocaleCards();
    renderPending();
    computeAll({ clearCanceled: false });
  });
  $("#toggleAllButton").addEventListener("click", () => {
    const allEnabled = enabledLocales().length === ALL_LOCALES.length;
    for (const locale of ALL_LOCALES) state.locales[locale] = { enabled: !allEnabled };
    taskPendingLocales.clear();
    persistState();
    rebuildPending();
    renderLocaleCards();
    renderPending();
    computeAll();
  });
  $("#boundaryLocale").addEventListener("change", (event) => {
    probeLocale = event.target.value;
    renderTimeControls();
    computeAll({ clearCanceled: false });
  });
  $("#saveCheckpointButton").addEventListener("click", saveCheckpoint);
  $("#restoreCheckpointButton").addEventListener("click", requestRestoreCheckpoint);
  $("#keepCurrentButton").addEventListener("click", hideCheckpointConflict);
  $("#applyCheckpointButton").addEventListener("click", () => {
    if (conflictCheckpoint) restoreCheckpoint(conflictCheckpoint);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      computeAll();
    }
  });
}

async function init() {
  wireEvents();
  $("#boundaryLocale").value = probeLocale;
  renderAll();
  const online = await loadMeta();
  if (online) await computeAll();
  else {
    setBusy(false, true);
    showToast("前端已加载，但 Go 引擎不可用；没有伪造本地计算值。", "error");
  }
}

init();
