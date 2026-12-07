"use strict";

// ---- 与 Go 端 internal/i18n 语义一致的回退解释器（镜像实现） ----
function fallbackChain(requestedLocale, defaultLocale) {
  const seen = new Set();
  const chain = [];
  const add = (loc) => {
    loc = (loc || "").trim();
    if (!loc || seen.has(loc)) return;
    seen.add(loc);
    chain.push(loc);
  };
  add(requestedLocale);
  const sep = requestedLocale.search(/[-_]/);
  if (sep > 0) add(requestedLocale.slice(0, sep));
  add(defaultLocale);
  return chain;
}

function stepKind(index) {
  return index === 0 ? "regional" : index === 1 ? "base" : "default";
}

const KIND_LABEL = { regional: "地区变体", base: "基础语言", default: "默认语言" };
const STATUS_LABEL = { hit: "命中", empty: "空字符串", missing: "未定义", absent: "资源包缺失" };

// 空字符串：已定义（empty），但绝不是有效译文，回退继续。
function explain(catalog, defaultLocale, requestedLocale, key) {
  const result = { key, requestedLocale, chain: [], found: false, value: "", resolvedLocale: "", reason: "" };
  const chain = fallbackChain(requestedLocale, defaultLocale);
  for (let index = 0; index < chain.length; index++) {
    const locale = chain[index];
    const kind = stepKind(index);
    const bundle = catalog[locale];
    if (!bundle) {
      result.chain.push({ locale, kind, status: "absent", value: "", reason: "资源包不存在，跳过该来源" });
      continue;
    }
    if (!Object.prototype.hasOwnProperty.call(bundle, key)) {
      result.chain.push({ locale, kind, status: "missing", value: "", reason: "该来源未定义此键，继续回退" });
      continue;
    }
    const value = bundle[key];
    if (value === "") {
      result.chain.push({ locale, kind, status: "empty", value: "", reason: "键已定义但值为空字符串，空串不是有效译文，继续回退" });
      continue;
    }
    result.chain.push({ locale, kind, status: "hit", value, reason: "命中非空译文，停止回退" });
    result.found = true;
    result.resolvedLocale = locale;
    result.value = value;
    result.reason = `在 ${locale}（${KIND_LABEL[kind]}）命中有效译文`;
    return result;
  }
  if (!result.found) {
    result.reason = "整条回退链均无有效译文（空字符串不算有效译文），翻译缺失";
  }
  return result;
}

function allKeys(catalog) {
  const set = new Set();
  Object.values(catalog).forEach((bundle) => Object.keys(bundle).forEach((k) => set.add(k)));
  return [...set].sort();
}

// 受影响键：改动的键本身；若改动地区位于当前请求地区的回退链上，
// 该地区内定义的所有键（含空串）解析结果都可能变化。
function affectedKeys(catalog, defaultLocale, requestedLocale, touchedLocale, changedKey) {
  const onChain = fallbackChain(requestedLocale, defaultLocale).includes(touchedLocale);
  const set = new Set([changedKey]);
  if (onChain && catalog[touchedLocale]) {
    Object.keys(catalog[touchedLocale]).forEach((k) => set.add(k));
  }
  return [...set].sort();
}

// ---- 全局状态 ----
const state = {
  version: 0,
  defaultLocale: "en",
  catalog: {},          // 服务端基线快照
  working: {},          // 本地工作副本（编辑器直接改它）
  locale: "zh-CN",
  rows: new Map(),      // key -> explanation（增量缓存，只替换受影响行）
  stats: { fullRefreshes: 0, incrementalRuns: 0, lastRecomputed: 0, total: 0 },
  versions: [],
  knownETag: null,
};

const $ = (id) => document.getElementById(id);

function toast(msg, isError = false) {
  const el = $("toast");
  el.textContent = msg;
  el.className = isError ? "toast error" : "toast";
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add("hidden"), 3200);
}

function setLoading(on) {
  $("loadingBadge").textContent = on ? "请求中…" : "空闲";
  $("loadingBadge").className = on ? "badge" : "badge muted";
}

async function api(path, options = {}) {
  setLoading(true);
  try {
    const headers = { ...(options.headers || {}) };
    if (state.knownETag && options.conditional) headers["If-None-Match"] = state.knownETag;
    const res = await fetch(path, { ...options, headers });
    const etag = res.headers.get("ETag");
    if (etag) state.knownETag = etag;
    if (res.status === 304) return { notModified: true, version: state.version };
    if (!res.ok) {
      const body = await res.json().catch(() => ({}));
      throw new Error(body.error || `HTTP ${res.status}`);
    }
    return { body: await res.json(), version: Number(res.headers.get("X-Version") || state.version) };
  } finally {
    setLoading(false);
  }
}

// ---- 渲染：编辑器 ----
function locales() {
  return Object.keys(state.working).sort();
}

function renderLocaleSelects() {
  const locs = locales();
  for (const id of ["lookupLocale"]) {
    const sel = $(id);
    const current = sel.value || state.locale;
    sel.innerHTML = locs.map((l) => `<option value="${l}">${l}</option>`).join("");
    sel.value = locs.includes(current) ? current : locs[0];
  }
}

function renderEditor() {
  const locs = locales();
  const keys = allKeys(state.working);
  const table = $("editorTable");
  table.querySelector("thead").innerHTML =
    "<tr><th>翻译键</th>" +
    locs.map((l) => `<th>${l}${l === state.defaultLocale ? "（默认）" : ""}</th>`).join("") +
    "</tr>";

  const tbody = table.querySelector("tbody");
  tbody.innerHTML = keys.map((key) => {
    const cells = locs.map((loc) => {
      const bundle = state.working[loc];
      const defined = Object.prototype.hasOwnProperty.call(bundle, key);
      const val = defined ? bundle[key] : "";
      return `
        <td>
          <input class="cell-input" data-locale="${loc}" data-key="${key}"
            value="${escapeAttr(val)}" placeholder="${defined ? "（空字符串：已定义但无效）" : "（未定义）"}" />
          <div class="muted" style="margin-top:4px">
            <button class="btn warn" data-action="delete-cell" data-locale="${loc}" data-key="${key}">删除键</button>
          </div>
        </td>`;
    }).join("");
    return `<tr><td><strong>${escapeHtml(key)}</strong></td>${cells}</tr>`;
  }).join("");
}

function escapeHtml(s) {
  return String(s).replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}
function escapeAttr(s) { return escapeHtml(s); }

// ---- 渲染：回退链 ----
function chainHtml(exp) {
  return `<div class="chain">${exp.chain.map((step) => `
    <div class="chain-step ${step.status}">
      <span class="kind">${KIND_LABEL[step.kind]}</span>
      <strong>${escapeHtml(step.locale)}</strong>
      <span class="pill ${step.status}">${STATUS_LABEL[step.status]}</span>
      ${step.status === "hit" ? `<span class="value-text">“${escapeHtml(step.value)}”</span>` : ""}
      <span class="reason">${escapeHtml(step.reason)}</span>
    </div>`).join("")}</div>`;
}

function renderLookup(exp, sourceLabel) {
  const box = exp.found ? "resolved-box hit" : "resolved-box miss";
  $("lookupResult").innerHTML = `
    <div class="${box}">
      <strong>${exp.found ? `命中：${escapeHtml(exp.resolvedLocale)} → “${escapeHtml(exp.value)}”` : "翻译缺失"}</strong>
      <div class="muted" style="margin-top:4px">${escapeHtml(exp.reason)}（${sourceLabel}）</div>
    </div>
    ${chainHtml(exp)}`;
}

// ---- 渲染：全量解释表（按键定位行，只更新受影响行） ----
function renderExplainAll(full = false) {
  const tbody = $("explainTable").querySelector("tbody");
  const keys = allKeys(state.working);

  if (full || tbody.dataset.initialized !== "1") {
    tbody.innerHTML = "";
    keys.forEach((key) => tbody.appendChild(rowFor(key)));
    tbody.dataset.initialized = "1";
    state.stats.fullRefreshes += 1;
    state.stats.lastRecomputed = keys.length;
  } else {
    syncRows(keys, tbody);
  }
  updateCounters();
}

function syncRows(keys, tbody) {
  const wanted = new Set(keys);
  // 删除已经不存在的键行（删除来源对象后可能整键消失）
  [...tbody.querySelectorAll("tr")].forEach((tr) => {
    if (!wanted.has(tr.dataset.key)) tr.remove();
  });
  // 插入新增键行
  const existing = new Set([...tbody.querySelectorAll("tr")].map((tr) => tr.dataset.key));
  keys.forEach((key) => {
    if (!existing.has(key)) tbody.appendChild(rowFor(key));
  });
  // 按 key 排序重排
  const rows = [...tbody.querySelectorAll("tr")].sort((a, b) =>
    a.dataset.key.localeCompare(b.dataset.key));
  rows.forEach((tr) => tbody.appendChild(tr));
}

function rowFor(key) {
  const exp = state.rows.get(key) ||
    explain(state.working, state.defaultLocale, state.locale, key);
  state.rows.set(key, exp);
  const tr = document.createElement("tr");
  tr.dataset.key = key;
  fillRow(tr, exp, "");
  return tr;
}

function fillRow(tr, exp, updatedAt) {
  const chain = exp.chain.map((s) =>
    `<span class="pill ${s.status}" title="${escapeAttr(s.reason)}">` +
    `${escapeHtml(s.locale)}·${STATUS_LABEL[s.status]}</span>`).join(" → ");
  tr.innerHTML = `
    <td><strong>${escapeHtml(exp.key)}</strong></td>
    <td>${escapeHtml(exp.requestedLocale)}</td>
    <td>${chain}</td>
    <td>${exp.found ? escapeHtml(exp.resolvedLocale) : '<span class="muted">无</span>'}</td>
    <td class="value-text">${exp.found ? escapeHtml(exp.value) : '<span class="muted">缺失</span>'}</td>
    <td class="muted row-time">${escapeHtml(updatedAt)}</td>`;
}

// 只重算并重绘受影响的键；绝不重建整张表。
function recomputeAffected(keys, reason) {
  const tbody = $("explainTable").querySelector("tbody");
  const stamp = new Date().toLocaleTimeString("zh-CN", { hour12: false }) + " " + reason;
  keys.forEach((key) => {
    const stillExists = allKeys(state.working).includes(key);
    const tr = tbody.querySelector(`tr[data-key="${cssEscape(key)}"]`);
    if (!stillExists) {
      state.rows.delete(key);
      if (tr) tr.remove();
      return;
    }
    const exp = explain(state.working, state.defaultLocale, state.locale, key);
    state.rows.set(key, exp);
    if (tr) {
      fillRow(tr, exp, stamp);
      flashRow(tr);
    }
  });
  state.stats.incrementalRuns += 1;
  state.stats.lastRecomputed = keys.length;
  state.stats.total = allKeys(state.working).length;
  syncRows(allKeys(state.working), tbody);
  updateCounters();
}

function flashRow(tr) {
  tr.classList.remove("row-flash");
  void tr.offsetWidth;
  tr.classList.add("row-flash");
}

function cssEscape(s) {
  return s.replace(/["\\]/g, "\\$&");
}

function updateCounters() {
  state.stats.total = allKeys(state.working).length;
  $("fullRefreshCount").textContent = state.stats.fullRefreshes;
  $("incrementalCount").textContent = state.stats.incrementalRuns;
  $("lastRecomputed").textContent = state.stats.lastRecomputed;
  $("totalKeys").textContent = state.stats.total;
}

// ---- 数据加载 ----
async function loadState() {
  const { body, version } = await api("/api/state");
  state.version = version;
  state.defaultLocale = body.defaultLocale;
  state.catalog = body.catalog;
  state.working = JSON.parse(JSON.stringify(body.catalog));
  $("versionBadge").textContent = `版本 v${state.version}`;
  $("latencyBadge").textContent = "模拟延迟见服务端 /api/health";
  renderLocaleSelects();
  state.locale = $("lookupLocale").value;
  renderEditor();
  rebuildAllRows("初始加载（唯一一次全量）");
  await loadVersions();
  try {
    const { body: health } = await api("/api/health");
    $("latencyBadge").textContent = `模拟延迟 ${health.delay}`;
  } catch {
    /* 健康检查失败不阻塞主流程 */
  }
  toast(`已加载 v${state.version}：${allKeys(state.working).length} 个键`);
}

function rebuildAllRows(reason) {
  state.rows = new Map();
  const tbody = $("explainTable").querySelector("tbody");
  tbody.dataset.initialized = "0";
  renderExplainAll(true);
  [...tbody.querySelectorAll("tr")].forEach((tr) => {
    tr.querySelector(".row-time").textContent = new Date().toLocaleTimeString("zh-CN", { hour12: false }) + " " + reason;
  });
}

async function loadVersions() {
  const { body } = await api("/api/versions");
  state.versions = body.versions;
  const opts = state.versions.map((v) => `<option value="${v.version}">v${v.version} · ${escapeHtml(v.note || "")}</option>`).join("");
  $("diffFrom").innerHTML = opts;
  $("diffTo").innerHTML = opts;
  $("diffTo").selectedIndex = state.versions.length - 1;
  if (state.versions.length > 1) $("diffFrom").value = state.versions[0].version;
}

// ---- 变更提交：服务端只回传受影响键，前端只替换这些行 ----
async function submitPatch(locale, key, value) {
  const body = value === null
    ? { locale, key, value: null }
    : { locale, key, value };
  const { body: resp, version } = await api("/api/patch?locale=" + encodeURIComponent(state.locale), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  state.version = version;
  state.catalog = resp.catalog;
  state.working = JSON.parse(JSON.stringify(resp.catalog));
  $("versionBadge").textContent = `版本 v${state.version}`;
  renderEditor();
  renderLocaleSelects();

  const affected = resp.patch.affectedKeys || [];
  recomputeAffected(affected, resp.patch.note || "增量更新");
  toast(`v${state.version}：仅重算 ${affected.length} 个受影响键（全量刷新次数未增加）`);
  await loadVersions();
}

// ---- 版本比较 ----
async function runDiff() {
  const from = $("diffFrom").value;
  const to = $("diffTo").value;
  if (Number(from) >= Number(to)) {
    toast("请选择旧版本 < 新版本", true);
    return;
  }
  const { body } = await api(`/api/diff?from=${from}&to=${to}`);
  $("diffMeta").textContent = `v${from} → v${to}：共 ${body.changes.length} 处单元格变化`;
  $("diffTable").querySelector("tbody").innerHTML = body.changes.map((ch) => {
    const type = ch.oldValue == null ? "新增" : ch.newValue == null ? "删除" : "修改";
    const fmt = (v) => v == null ? '<span class="muted">∅ 不存在</span>'
      : v === "" ? '<span class="pill empty">空字符串</span>' : escapeHtml(v);
    return `<tr>
      <td>${escapeHtml(ch.locale)}</td>
      <td><strong>${escapeHtml(ch.key)}</strong></td>
      <td>${fmt(ch.oldValue)}</td>
      <td>${fmt(ch.newValue)}</td>
      <td><span class="pill ${type === "删除" ? "missing" : "hit"}">${type}</span></td>
    </tr>`;
  }).join("");
}

// ---- 条件轮询：版本未变时服务端返回 304，不刷新任何结果 ----
async function pollVersion() {
  const res = await api("/api/state", { conditional: true });
  if (res.notModified) {
    toast("版本未变化（304 Not Modified），结果保持不变");
    return;
  }
  state.version = res.version;
  state.catalog = res.body.catalog;
  state.working = JSON.parse(JSON.stringify(res.body.catalog));
  $("versionBadge").textContent = `版本 v${state.version}`;
  renderEditor();
  recomputeAffected(allKeys(state.working), "检测到外部版本更新，按键合并");
  await loadVersions();
  toast(`检测到新版本 v${state.version}，已按键合并更新`);
}

// ---- 事件绑定与初始化 ----
function bindEvents() {
  $("lookupLocale").addEventListener("change", (e) => {
    state.locale = e.target.value;
    rebuildAllRows(`切换请求地区为 ${state.locale}`);
  });

  $("lookupBtn").addEventListener("click", () => {
    const key = $("lookupKey").value.trim();
    if (!key) return toast("请输入翻译键", true);
    renderLookup(explain(state.working, state.defaultLocale, state.locale, key), "本地镜像解释器");
  });

  $("lookupServerBtn").addEventListener("click", async () => {
    const key = encodeURIComponent($("lookupKey").value.trim());
    if (!key) return toast("请输入翻译键", true);
    const { body } = await api(`/api/explain?key=${key}&locale=${encodeURIComponent(state.locale)}`);
    renderLookup(body, "Go 服务端解释（含模拟延迟）");
  });

  $("editorTable").addEventListener("click", async (e) => {
    const btn = e.target.closest("[data-action='delete-cell']");
    if (!btn) return;
    const { locale, key } = btn.dataset;
    await submitPatch(locale, key, null);
  });

  $("editorTable").addEventListener("change", async (e) => {
    const input = e.target.closest("input.cell-input");
    if (!input) return;
    const { locale, key } = input.dataset;
    const before = state.catalog[locale] && Object.prototype.hasOwnProperty.call(state.catalog[locale], key)
      ? state.catalog[locale][key] : undefined;
    if (input.value === before) return; // 无实际变化
    await submitPatch(locale, key, input.value); // "" 也会被保存为“已定义但空”
  });

  $("diffBtn").addEventListener("click", runDiff);
  $("pollNowBtn").addEventListener("click", pollVersion);
  $("autoPoll").addEventListener("change", (e) => {
    clearInterval(bindEvents._timer);
    if (e.target.checked) bindEvents._timer = setInterval(pollVersion, 5000);
  });
}

(async function init() {
  bindEvents();
  try {
    await loadState();
    $("lookupBtn").click();
  } catch (err) {
    toast("初始化失败：" + err.message, true);
  }
})();
