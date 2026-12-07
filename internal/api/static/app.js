"use strict";

const SAMPLE =
  "مرحبا بكم في BIDI Punctuation Ruler. اكتب نصًا عربيًا مع English phrase ثم اختر علامات الترقيم المناسبة.";

const state = {
  dir: "rtl",
  history: [],
  busy: false,
  recordAttempt: 0,
};

const el = (id) => document.getElementById(id);

const ui = {
  editor: el("editor"),
  preview: el("preview"),
  status: el("status"),
  selectionInfo: el("selectionInfo"),
  editorStats: el("editorStats"),
  previewStats: el("previewStats"),
  controlBadge: el("controlBadge"),
  modeBadge: el("modeBadge"),
  undoBtn: el("undoBtn"),
  undoAllBtn: el("undoAllBtn"),
  copyBtn: el("copyBtn"),
  previewCopyBtn: el("previewCopyBtn"),
  resetBtn: el("resetBtn"),
  showControls: el("showControls"),
  controlInspect: el("controlInspect"),
  historyList: el("historyList"),
  historyCount: el("historyCount"),
  skippedPanel: el("skippedPanel"),
  bracketPair: el("bracketPair"),
  bracketDir: el("bracketDir"),
  commaGlyph: el("commaGlyph"),
  commaDir: el("commaDir"),
  quoteStyle: el("quoteStyle"),
  quoteDir: el("quoteDir"),
  businessKey: el("businessKey"),
  loadRecords: el("loadRecords"),
  retryRecords: el("retryRecords"),
  simulateFailure: el("simulateFailure"),
  recordStatus: el("recordStatus"),
  recordList: el("recordList"),
  recordSource: el("recordSource"),
};

const CONTROL_NAMES = new Map([
  [0x061c, "ALM"],
  [0x200e, "LRM"],
  [0x200f, "RLM"],
  [0x202a, "LRE"],
  [0x202b, "RLE"],
  [0x202c, "PDF"],
  [0x202d, "LRO"],
  [0x202e, "RLO"],
  [0x2066, "LRI"],
  [0x2067, "RLI"],
  [0x2068, "FSI"],
  [0x2069, "PDI"],
  [0x206a, "ISS"],
  [0x206b, "ASS"],
  [0x206c, "IAFS"],
  [0x206d, "AAFS"],
  [0x206e, "NADS"],
  [0x206f, "NODS"],
]);

function isBidiControl(code) {
  return (
    code === 0x061c ||
    (code >= 0x200e && code <= 0x200f) ||
    (code >= 0x202a && code <= 0x202e) ||
    (code >= 0x2066 && code <= 0x206f)
  );
}

function runeArray(text) {
  return Array.from(text);
}

function countControls(text) {
  let count = 0;
  for (const char of text) {
    if (isBidiControl(char.codePointAt(0))) count += 1;
  }
  return count;
}

function stripControls(text) {
  let out = "";
  for (const char of text) {
    if (!isBidiControl(char.codePointAt(0))) out += char;
  }
  return out;
}

function utf16ToRune(text, position) {
  return runeArray(text.slice(0, position)).length;
}

function runeToUtf16(text, position) {
  return runeArray(text).slice(0, position).join("").length;
}

function esc(text) {
  return text.replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[ch]);
}

function annotateControls(text) {
  let out = "";
  for (const char of text) {
    const code = char.codePointAt(0);
    if (isBidiControl(code)) {
      const name = CONTROL_NAMES.get(code) || "CTRL";
      out += `<span class="ctrl" title="U+${code.toString(16).toUpperCase().padStart(4, "0")}">${name}</span>`;
      continue;
    }
    if ("()[]{}（）「」﴿﴾،,«»“”".includes(char)) {
      out += `<span class="punct">${esc(char)}</span>`;
    } else {
      out += esc(char);
    }
  }
  return out;
}

function setStatus(message, kind = "") {
  ui.status.textContent = message;
  ui.status.className = `status${kind ? ` ${kind}` : ""}`;
}

function setBusy(busy) {
  state.busy = busy;
  ui.undoBtn.disabled = busy || state.history.length === 0;
  ui.undoAllBtn.disabled = busy || state.history.length === 0;
  for (const button of document.querySelectorAll("[data-apply]")) {
    button.disabled = busy;
  }
}

function updateSelectionInfo() {
  const start = ui.editor.selectionStart;
  const end = ui.editor.selectionEnd;
  if (start === end) {
    ui.selectionInfo.textContent = `光标位于第 ${utf16ToRune(ui.editor.value, start)} 个字符`;
    return;
  }
  const from = utf16ToRune(ui.editor.value, start);
  const to = utf16ToRune(ui.editor.value, end);
  ui.selectionInfo.textContent = `已选择 ${to - from} 个字符（rune ${from}–${to}）`;
}

function renderPreview() {
  const text = ui.editor.value;
  const controls = countControls(text);
  ui.preview.textContent = text;
  ui.preview.dir = state.dir;
  ui.editor.dir = state.dir;
  ui.previewStats.textContent = `逻辑顺序 · ${controls} 控制符`;
  ui.editorStats.textContent = `${runeArray(text).length} 字符 · ${controls} 控制符`;
  ui.controlBadge.textContent = `隐藏控制符 ${controls}`;
  ui.controlBadge.classList.toggle("muted", controls === 0);
  ui.modeBadge.textContent = `显示方向 ${state.dir.toUpperCase()}`;
  if (ui.showControls.checked) {
    ui.controlInspect.hidden = false;
    ui.controlInspect.innerHTML = annotateControls(text);
  } else {
    ui.controlInspect.hidden = true;
    ui.controlInspect.textContent = "";
  }
}

function ruleLabel(rule) {
  if (rule.kind === "bracket") return `括号 ${rule.bracket} · ${rule.direction}`;
  if (rule.kind === "comma") return `逗号 ${rule.comma} · ${rule.direction}`;
  if (rule.kind === "quote") return `引号 ${rule.quote} · ${rule.direction}`;
  return rule.kind || "规则";
}

function renderHistory() {
  ui.historyCount.textContent = `${state.history.length} 步`;
  ui.undoBtn.disabled = state.busy || state.history.length === 0;
  ui.undoAllBtn.disabled = state.busy || state.history.length === 0;
  if (state.history.length === 0) {
    ui.historyList.innerHTML = '<li class="empty">尚未插入规则。</li>';
    ui.skippedPanel.hidden = true;
    return;
  }

  const items = state.history.map((entry, index) => {
    const delta = countControls(entry.undo.after) - countControls(entry.undo.before);
    const skipped = entry.skipped.length
      ? ` · 跳过 ${entry.skipped.length} 段`
      : "";
    return `<li>
      <span class="step-no">${index + 1}</span>
      <div>
        <strong>${esc(entry.label)}</strong>
        <small>新增 ${delta} 个控制符${skipped}</small>
      </div>
      <span class="badge muted">可撤销</span>
    </li>`;
  });
  ui.historyList.innerHTML = items.join("");
}

async function fetchJSON(url, options = {}, timeoutMs = 6000) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const response = await fetch(url, { ...options, signal: controller.signal });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) {
      const error = new Error(data.error || `HTTP ${response.status}`);
      error.status = response.status;
      error.data = data;
      throw error;
    }
    return data;
  } finally {
    clearTimeout(timer);
  }
}

function selectedRule(kind) {
  if (kind === "bracket") {
    return {
      kind,
      bracket: ui.bracketPair.value,
      direction: ui.bracketDir.value,
    };
  }
  if (kind === "comma") {
    return {
      kind,
      comma: ui.commaGlyph.value,
      direction: ui.commaDir.value,
    };
  }
  return {
    kind,
    quote: ui.quoteStyle.value,
    direction: ui.quoteDir.value,
  };
}

function showSkipped(skipped) {
  if (!skipped || skipped.length === 0) {
    ui.skippedPanel.hidden = true;
    return;
  }
  const spans = skipped
    .map((span) => `rune ${span.start}–${span.end}`)
    .join("、");
  ui.skippedPanel.hidden = false;
  ui.skippedPanel.innerHTML =
    `<strong>规则跳过了 ${skipped.length} 段已隔离内容（${esc(spans)}）。</strong>` +
    " 这些内容没有被重复包装，并完整保存在撤销快照中；撤销即可恢复。";
}

function placeSelectionAfterApply(kind, start, end, text) {
  let from = start;
  let to = end;
  if (kind === "bracket" || kind === "quote") {
    from = start + 2;
    to = end + 2;
  } else {
    from = end + 3;
    to = from;
  }
  const total = runeArray(text).length;
  const utf16From = runeToUtf16(text, Math.min(from, total));
  const utf16To = runeToUtf16(text, Math.min(to, total));
  ui.editor.focus();
  ui.editor.setSelectionRange(utf16From, utf16To);
  updateSelectionInfo();
}

async function applyRule(kind) {
  if (state.busy) return;
  const rule = selectedRule(kind);
  const text = ui.editor.value;
  const start = utf16ToRune(text, ui.editor.selectionStart);
  const end = utf16ToRune(text, ui.editor.selectionEnd);
  setBusy(true);
  setStatus("正在应用规则…");

  try {
    const result = await fetchJSON("/api/v1/rules/apply", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, start, end, rule }),
    });

    const beforeControls = countControls(text);
    ui.editor.value = result.text;
    renderPreview();
    showSkipped(result.skipped);

    if (result.added) {
      state.history.push({
        label: ruleLabel(rule),
        undo: result.undo,
        skipped: result.skipped || [],
      });
      const addedControls = result.controlCount - beforeControls;
      setStatus(
        `已插入 ${ruleLabel(rule)}，新增 ${addedControls} 个隔离控制符；重复应用同规则将被识别并跳过。`,
        "ok",
      );
      placeSelectionAfterApply(kind, start, end, result.text);
    } else {
      setStatus(
        "已跳过：目标位置已有相同规则的双向隔离包装，没有重复添加不可见字符。撤销仍可回到上一快照。",
        "warn",
      );
    }
    renderHistory();
  } catch (error) {
    setStatus(`规则应用失败：${error.message}`, "error");
  } finally {
    setBusy(false);
  }
}

async function undoLast() {
  if (state.busy || state.history.length === 0) {
    setStatus("没有可撤销的插入。", "warn");
    return;
  }
  const entry = state.history[state.history.length - 1];
  setBusy(true);
  setStatus("正在恢复上一文本快照…");
  try {
    const result = await fetchJSON("/api/v1/rules/undo", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text: ui.editor.value, undo: entry.undo }),
    });
    state.history.pop();
    ui.editor.value = result.text;
    ui.skippedPanel.hidden = true;
    renderPreview();
    renderHistory();
    const controls = countControls(result.text);
    setStatus(
      `已撤销“${entry.label}”，恢复 ${runeArray(result.text).length} 个原始字符；当前控制符 ${controls} 个。`,
      "ok",
    );
    ui.editor.focus();
    const end = runeToUtf16(result.text, runeArray(result.text).length);
    ui.editor.setSelectionRange(end, end);
    updateSelectionInfo();
  } catch (error) {
    if (error.status === 409) {
      state.history = [];
      renderHistory();
      setStatus("文本已变化，旧撤销记录失效并已清空。", "warn");
    } else {
      setStatus(`撤销失败：${error.message}`, "error");
    }
  } finally {
    setBusy(false);
  }
}

async function undoAll() {
  if (state.busy || state.history.length === 0) {
    setStatus("没有可撤销的插入。", "warn");
    return;
  }
  setBusy(true);
  const total = state.history.length;
  let steps = 0;
  try {
    while (state.history.length > 0) {
      const entry = state.history[state.history.length - 1];
      const result = await fetchJSON("/api/v1/rules/undo", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ text: ui.editor.value, undo: entry.undo }),
      });
      ui.editor.value = result.text;
      state.history.pop();
      steps += 1;
    }
    ui.skippedPanel.hidden = true;
    renderPreview();
    renderHistory();
    const controls = countControls(ui.editor.value);
    setStatus(
      `已逐层恢复全部 ${steps} 条双向标点插入，文本回到最初快照；当前控制符 ${controls} 个。`,
      "ok",
    );
    ui.editor.focus();
    const end = runeToUtf16(ui.editor.value, runeArray(ui.editor.value).length);
    ui.editor.setSelectionRange(end, end);
    updateSelectionInfo();
  } catch (error) {
    renderHistory();
    if (error.status === 409) {
      setStatus("恢复过程中文本已变化，剩余撤销记录已清空。", "warn");
      state.history = [];
      renderHistory();
      return;
    } else {
      setStatus(`全部撤销在第 ${steps + 1} 步失败：${error.message}`, "error");
    }
  } finally {
    setBusy(false);
  }
  if (steps !== total) {
    setStatus(`已恢复 ${steps}/${total} 步，剩余记录可继续撤销。`, "warn");
  }
}

async function copySemanticText() {
  const text = stripControls(ui.editor.value);
  try {
    if (navigator.clipboard && window.isSecureContext) {
      try {
        await navigator.clipboard.writeText(text);
        setStatus(
          `已复制语义文本：${runeArray(text).length} 个字符，按逻辑顺序输出，已剥离全部双向控制符。`,
          "ok",
        );
        return;
      } catch {
        // Fall through to the selection-based clipboard path.
      }
    }
    const helper = document.createElement("textarea");
    helper.value = text;
    helper.setAttribute("readonly", "");
    helper.style.position = "fixed";
    helper.style.opacity = "0";
    document.body.appendChild(helper);
    helper.select();
    document.execCommand("copy");
    helper.remove();
    setStatus(
      `已复制语义文本：${runeArray(text).length} 个字符，按逻辑顺序输出，已剥离全部双向控制符。`,
      "ok",
    );
  } catch (error) {
    setStatus(`复制失败：${error.message}`, "error");
  }
}

function setDirection(dir) {
  state.dir = dir;
  for (const button of document.querySelectorAll("[data-dir]")) {
    const active = button.dataset.dir === dir;
    button.classList.toggle("active", active);
    button.setAttribute("aria-pressed", active ? "true" : "false");
  }
  renderPreview();
  setStatus(
    `显示方向切换为 ${dir.toUpperCase()}；仅改变段落排版，未改动任何字符或撤销历史。`,
    "ok",
  );
}

function applyRuleToControls(rule) {
  if (!rule || !rule.kind) return;
  if (rule.kind === "bracket") {
    if (rule.bracket) ui.bracketPair.value = rule.bracket;
    if (rule.direction) ui.bracketDir.value = rule.direction;
  } else if (rule.kind === "comma") {
    if (rule.comma) ui.commaGlyph.value = rule.comma;
    if (rule.direction) ui.commaDir.value = rule.direction;
  } else if (rule.kind === "quote") {
    if (rule.quote) ui.quoteStyle.value = rule.quote;
    if (rule.direction) ui.quoteDir.value = rule.direction;
  }
}

function renderRecords(payload) {
  ui.recordList.innerHTML = "";
  if (!payload.records || payload.records.length === 0) {
    ui.recordList.innerHTML =
      '<li><div><strong>没有模拟记录</strong><div class="record-meta">该业务键返回空集合。</div></div></li>';
    return;
  }
  payload.records.forEach((record, index) => {
    const item = document.createElement("li");
    item.innerHTML = `
      <div>
        <strong>${esc(record.title || record.id)}</strong>
        <div class="record-text" dir="auto">${esc(record.text || "")}</div>
        <div class="record-meta">#${esc(record.id)} · rev ${record.revision} · ${esc(
          record.status,
        )} · ${esc(ruleLabel(record.rule || {}))}</div>
      </div>
      <button type="button" data-record-index="${index}">载入文本</button>`;
    item.querySelector("button").addEventListener("click", () => {
      ui.editor.value = record.text || "";
      state.history = [];
      applyRuleToControls(record.rule);
      renderPreview();
      renderHistory();
      showSkipped([]);
      const total = runeArray(ui.editor.value).length;
      const end = runeToUtf16(ui.editor.value, total);
      ui.editor.focus();
      ui.editor.setSelectionRange(0, end);
      updateSelectionInfo();
      setStatus(
        `已载入业务键“${payload.key}”中的记录 ${record.id}，全文已选中，可直接应用规则。`,
        "ok",
      );
    });
    ui.recordList.appendChild(item);
  });
}

async function loadRecords({ retry = false } = {}) {
  const key = ui.businessKey.value.trim();
  if (!key) {
    ui.recordStatus.textContent = "请输入业务键。";
    ui.recordStatus.className = "status error";
    return;
  }
  state.recordAttempt = retry ? state.recordAttempt + 1 : 1;
  const attempt = state.recordAttempt;
  const params = new URLSearchParams({ attempt: String(attempt) });
  if (ui.simulateFailure.checked) params.set("failAttempts", "2");
  ui.loadRecords.disabled = true;
  ui.retryRecords.disabled = true;
  ui.recordSource.textContent = "读取中…";
  ui.recordSource.className = "badge muted";
  ui.recordStatus.className = "status";
  ui.recordStatus.textContent = `第 ${attempt} 次请求 /api/v1/records/${key} …`;

  try {
    const payload = await fetchJSON(
      `/api/v1/records/${encodeURIComponent(key)}?${params.toString()}`,
    );
    renderRecords(payload);
    ui.recordSource.textContent = `${payload.source} · 本地`;
    ui.recordSource.className = "badge";
    ui.recordStatus.className = "status ok";
    ui.recordStatus.textContent =
      `第 ${attempt} 次请求成功：业务键“${payload.key}”返回 ${payload.records.length} 条记录。` +
      (attempt > 1 ? " 本地重试已恢复，未丢失业务键。" : "");
  } catch (error) {
    ui.recordSource.textContent = "上游失败 · 可重试";
    ui.recordSource.className = "badge muted";
    ui.recordStatus.className = "status error";
    ui.recordStatus.textContent =
      `第 ${attempt} 次读取失败：${error.message}。` +
      " 请求按业务键幂等，可在本地直接重试。";
    ui.retryRecords.disabled = false;
  } finally {
    ui.loadRecords.disabled = false;
  }
}

function resetSample() {
  ui.editor.value = SAMPLE;
  state.history = [];
  ui.skippedPanel.hidden = true;
  renderPreview();
  renderHistory();
  updateSelectionInfo();
  setStatus("已恢复示例文本；撤销历史已清空。", "ok");
}

function onEditorInput() {
  if (state.history.length > 0) {
    state.history = [];
    ui.skippedPanel.hidden = true;
    renderHistory();
  }
  renderPreview();
  updateSelectionInfo();
}

function bindEvents() {
  ui.editor.addEventListener("input", onEditorInput);
  ui.editor.addEventListener("copy", (event) => {
    const selected = ui.editor.value.slice(
      ui.editor.selectionStart,
      ui.editor.selectionEnd,
    );
    const semantic = stripControls(selected);
    if (event.clipboardData) {
      event.preventDefault();
      event.clipboardData.setData("text/plain", semantic);
      setStatus(
        `已按语义顺序复制选区：${runeArray(semantic).length} 个字符，已剥离双向控制符。`,
        "ok",
      );
    }
  });
  ui.editor.addEventListener("keyup", updateSelectionInfo);
  ui.editor.addEventListener("mouseup", updateSelectionInfo);
  ui.editor.addEventListener("select", updateSelectionInfo);
  document.addEventListener("selectionchange", () => {
    if (document.activeElement === ui.editor) updateSelectionInfo();
  });
  ui.editor.addEventListener("keydown", (event) => {
    if (
      (event.ctrlKey || event.metaKey) &&
      event.key.toLowerCase() === "z" &&
      state.history.length
    ) {
      event.preventDefault();
      undoLast();
    }
  });

  for (const button of document.querySelectorAll("[data-apply]")) {
    button.addEventListener("click", () => applyRule(button.dataset.apply));
  }
  for (const button of document.querySelectorAll("[data-dir]")) {
    button.addEventListener("click", () => setDirection(button.dataset.dir));
  }

  ui.undoBtn.addEventListener("click", undoLast);
  ui.undoAllBtn.addEventListener("click", undoAll);
  ui.copyBtn.addEventListener("click", copySemanticText);
  ui.previewCopyBtn.addEventListener("click", copySemanticText);
  ui.resetBtn.addEventListener("click", resetSample);
  ui.showControls.addEventListener("change", renderPreview);
  ui.loadRecords.addEventListener("click", () => loadRecords());
  ui.retryRecords.addEventListener("click", () => loadRecords({ retry: true }));
  ui.businessKey.addEventListener("keydown", (event) => {
    if (event.key === "Enter") loadRecords();
  });
}

function init() {
  ui.editor.value = SAMPLE;
  ui.commaGlyph.value = "،";
  ui.quoteStyle.value = "curly";
  bindEvents();
  renderPreview();
  renderHistory();
  updateSelectionInfo();
  ui.retryRecords.disabled = true;
  ui.undoAllBtn.disabled = true;
  setStatus("示例已载入。选择文本后应用规则；方向切换只影响显示。", "");
}

init();
