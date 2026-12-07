"use strict";

// ---- 状态 ----------------------------------------------------------------
// epoch：筛选或新一轮扫描时递增。任何迟到的响应若 epoch 过期，直接丢弃，
// 保证旧请求不能替换已确认的数据策略结果。
let epoch = 0;
let items = [];        // 当前代的结果项
const archives = [];   // 筛选切换前的历史快照

const $ = (sel) => document.querySelector(sel);
const resultsBody = $("#results-body");
const statusEl = $("#scan-status");

// ---- 1. 提取引用 ----------------------------------------------------------
const DATA_URI_RE = /data:[^\s"'<>\\)]+/gi;

function classify(context) {
  if (/url\(\s*["']?$/.test(context) || /@font-face|font-family/i.test(context)) return "font";
  if (/<img\b[^>]*src\s*=\s*["']?[^"'>]*$/i.test(context)) return "image";
  if (/<(a|iframe|embed|object|link)\b[^>]*(href|src|data)\s*=\s*["']?[^"'>]*$/i.test(context)) return "document";
  return "image";
}

// ---- 4. 渲染与筛选 --------------------------------------------------------
const KIND_LABEL = {
  ok: ["通过", "ok"],
  pending: ["检查中", "pending"],
  oversize: ["超限", "bad"],
  bad_format: ["格式错误", "bad"],
  bad_encoding: ["编码错误", "bad"],
  mime_blocked: ["MIME 阻止", "bad"],
  blocked: ["已阻止", "muted"],
};

let activeFilter = "all";

function fmtBytes(n) {
  if (n == null || n === 0) return "0 B";
  if (n < 1024) return n + " B";
  return (n / 1024).toFixed(1) + " KB";
}

function render() {
  resultsBody.textContent = "";
  items
    .filter((it) => activeFilter === "all" || it.kind === activeFilter)
    .forEach((it) => {
      const tr = document.createElement("tr");
      const [label, cls] = KIND_LABEL[it.kind] || [it.kind, "muted"];
      tr.innerHTML =
        `<td>${it.id}</td><td>${it.category}</td>` +
        `<td>${escapeHTML(it.mime || "—")}</td><td>${it.encoding}</td>` +
        `<td>${it.decodedBytes != null ? fmtBytes(it.decodedBytes) : fmtBytes(0)}</td>` +
        `<td><span class="badge ${cls}" title="${escapeHTML(it.message || "")}">${label}</span></td>`;
      const ops = document.createElement("td");

      const prev = document.createElement("button");
      prev.textContent = "隔离预览";
      prev.disabled = it.kind === "blocked";
      prev.addEventListener("click", () => preview(it));
      ops.appendChild(prev);

      if (["oversize", "bad_format", "bad_encoding", "mime_blocked"].includes(it.kind)) {
        const rw = document.createElement("button");
        rw.textContent = "改写 / 阻止";
        rw.addEventListener("click", () => openRewrite(it));
        ops.appendChild(rw);
      }
      tr.appendChild(ops);
      resultsBody.appendChild(tr);
    });
}

function escapeHTML(s) {
  return String(s).replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

// 筛选变化：归档当前结果，并递增 epoch 使进行中的旧请求失效。
function setFilter(filter) {
  if (filter === activeFilter) return;
  if (items.length > 0) {
    archives.push({
      at: new Date().toLocaleTimeString(),
      filter: activeFilter,
      snapshot: items.map((it) => ({ id: it.id, category: it.category, mime: it.mime, kind: it.kind })),
    });
    epoch++; // 继续数据策略操作前，作废旧请求的确认权
    renderArchive();
  }
  activeFilter = filter;
  document.querySelectorAll("#filters button").forEach((b) =>
    b.classList.toggle("active", b.dataset.filter === filter));
  render();
}

function renderArchive() {
  const ul = $("#archive");
  ul.textContent = "";
  archives.forEach((a) => {
    const li = document.createElement("li");
    li.textContent = `${a.at} · 筛选「${a.filter}」归档 ${a.snapshot.length} 条：` +
      a.snapshot.map((s) => `#${s.id} ${s.category}/${s.kind}`).join("，");
    ul.appendChild(li);
  });
}

// ---- 5. 隔离预览 ----------------------------------------------------------
// 不可信内容只写入 sandbox iframe 的 srcdoc，绝不作为主页面节点加载。
function preview(it) {
  const frame = $("#preview-frame");
  const uri = it.uri.replace(/&/g, "&amp;").replace(/"/g, "&quot;").replace(/</g, "&lt;");
  let doc;
  if (it.category === "image") {
    doc = `<body style="margin:0"><img src="${uri}" style="max-width:100%">`;
  } else if (it.category === "font") {
    doc = `<style>@font-face{font-family:p;src:url("${uri}")}p{font-family:p;font-size:24px}</style><p>字体预览 AaBbGg 123</p>`;
  } else {
    doc = `<body style="margin:0"><embed src="${uri}" style="width:100%;height:100vh">`;
  }
  $("#preview-meta").textContent = `#${it.id} ${it.mime || ""}`;
  frame.srcdoc = doc; // sandbox=""：禁脚本、禁同源、禁弹窗
  $("#preview-dialog").showModal();
}

// ---- 6. 改写与单项重验 ----------------------------------------------------
let rewriteTarget = null;

function openRewrite(it) {
  rewriteTarget = it;
  $("#rewrite-reason").textContent = `违规原因：${it.message}`;
  $("#rewrite-input").value = it.uri;
  $("#rewrite-dialog").showModal();
}

async function recheckTarget() {
  const it = rewriteTarget;
  if (!it) return;
  const newURI = $("#rewrite-input").value.trim();
  const myEpoch = epoch;
  const myVersion = ++it.version; // 只认本次改写后的重验结果
  Object.assign(it, preParse(newURI), { uri: newURI, kind: "pending", message: "重验中…" });
  render();
  try {
    const resp = await postJSON("/api/recheck", { category: it.category, uri: newURI });
    // 旧代请求或已被再次改写的目标，其确认结果不得覆盖当前状态
    if (myEpoch !== epoch || it.version !== myVersion) return;
    Object.assign(it, resp.result);
    render();
  } catch (err) {
    if (myEpoch !== epoch || it.version !== myVersion) return;
    it.kind = "bad_format";
    it.message = "重验请求失败：" + err.message;
    render();
  }
  $("#rewrite-dialog").close();
}

function blockTarget() {
  const it = rewriteTarget;
  if (!it) return;
  it.version++;
  it.kind = "blocked";
  it.message = "已按策略阻止：该资源被移除，不进入主页面。";
  it.uri = "";
  render();
  $("#rewrite-dialog").close();
}

// ---- 7. 示例与事件绑定 ----------------------------------------------------
const SAMPLE = [
  '<img src="data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==">',
  '<img src="data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciPjwvc3ZnPg==">',
  '@font-face{font-family:x;src:url(data:font/woff2;base64,d09GMgABAAAAAA==)}',
  '<a href="data:application/pdf;base64,JVBERi0xLjQK">报告.pdf</a>',
  '<img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">',
  'data:image/png;base64,!!!not-base64!!!',
  'data:application/pdf;base64,' + "QUJD".repeat(100000),
].join("\n");

$("#btn-sample").addEventListener("click", () => { $("#source").value = SAMPLE; });
$("#btn-scan").addEventListener("click", scan);
$("#btn-recheck").addEventListener("click", recheckTarget);
$("#btn-block").addEventListener("click", blockTarget);
$("#filters").addEventListener("click", (e) => {
  if (e.target.dataset.filter) setFilter(e.target.dataset.filter);
});
function extractRefs(text) {
  const found = [];
  const seen = new Set();
  let m;
  DATA_URI_RE.lastIndex = 0;
  while ((m = DATA_URI_RE.exec(text)) !== null) {
    const uri = m[0].replace(/[.,;]+$/, "");
    if (seen.has(uri)) continue;
    seen.add(uri);
    found.push({ category: classify(text.slice(Math.max(0, m.index - 200), m.index)), uri });
  }
  return found;
}

// ---- 2. 客户端预解析：先解析 MIME、编码和长度 ------------------------------
function preParse(uri) {
  const out = { mime: "", encoding: "none", encodedLen: 0, ok: false };
  if (!uri.startsWith("data:")) return out;
  const comma = uri.indexOf(",");
  if (comma < 0) return out;
  const meta = uri.slice(5, comma);
  out.encodedLen = uri.length - comma - 1;
  out.mime = (meta.split(";")[0] || "text/plain").toLowerCase();
  out.encoding = /;base64/i.test(meta) ? "base64" : "percent";
  out.ok = true;
  return out;
}

// ---- 3. 与服务端通信 ------------------------------------------------------
async function postJSON(url, body) {
  const res = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error("HTTP " + res.status);
  return res.json();
}

async function scan() {
  const refs = extractRefs($("#source").value);
  if (refs.length === 0) {
    statusEl.textContent = "未找到 data: URI 引用。";
    return;
  }
  const myEpoch = ++epoch; // 新扫描开启新的一代，旧响应全部作废
  items = refs.map((r, i) => {
    const meta = preParse(r.uri);
    return { id: i + 1, ...r, ...meta, kind: "pending", message: "检查中…", version: 0 };
  });
  render();
  statusEl.textContent = `已解析 ${items.length} 条引用，等待服务端校验…`;

  try {
    const resp = await postJSON("/api/check", {
      items: items.map((it) => ({ category: it.category, uri: it.uri })),
    });
    if (resp.policyVersion && resp.policyVersion !== window.__policyVer) {
      window.__policyVer = resp.policyVersion;
    }
    if (myEpoch !== epoch) return; // 旧请求的迟到响应，禁止覆盖
    resp.results.forEach((r, i) => Object.assign(items[i], r));
    statusEl.textContent =
      `校验完成（${resp.requestId}，延迟 ${resp.delayMillis}ms，策略 ${resp.policyVersion}）`;
    render();
  } catch (err) {
    if (myEpoch !== epoch) return;
    statusEl.textContent = "检查失败：" + err.message;
  }
}
