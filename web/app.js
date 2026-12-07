"use strict";

import {
  safeText,
  createFieldRow,
  captureScreenState as captureState,
  restoreScreenState as restoreState,
} from "./state.js";

const state = {
lastResult: null,
lastScreenHTML: "",
screenState: null,
};

const $ = (id) => document.getElementById(id);

async function callAPI(url, body) {
const options = body
? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) }
: {};
const resp = await fetch(url, options);
return resp.json();
}

function setStatus(text, kind) {
const line = $("statusLine");
line.textContent = text;
line.className = "status" + (kind ? " " + kind : "");
}

function renderScreenDocument(doc) {
const host = $("screenView");
host.replaceChildren();
if (!doc || !doc.pages || doc.pages.length === 0) {
const empty = document.createElement("p");
empty.className = "hint";
empty.textContent = "该文档没有任何页面（空结果样例）。";
host.appendChild(empty);
return;
}
for (const page of doc.pages) {
const card = document.createElement("article");
card.className = "doc-page";
const title = document.createElement("h3");
safeText(title, `${page.title}（类型：${page.type}）`);
card.appendChild(title);
for (const field of page.fields) {
		card.appendChild(createFieldRow(document, field.label, field.value, { sensitive: field.sensitive }));
}
host.appendChild(card);
}
}

function readPolicy() {
const allowed = [...document.querySelectorAll(".type-filter:checked")].map((el) => el.value);
return {
allowedTypes: allowed,
redactKeys: [],
mode: document.querySelector('input[name="maskMode"]:checked').value,
pageSize: Number($("pageSize").value) || 0,
};
}

async function applyFilter() {
const docId = $("docSelect").value;
const env = await callAPI("/api/orchestrate", { documentId: docId, policy: readPolicy() });
if (env.status === "EMPTY") {
state.lastResult = null;
$("previewBtn").disabled = true;
$("restoreBtn").disabled = true;
setStatus(`状态：EMPTY — ${env.message}（接口返回明确空结果状态）`, "empty");
return;
}
if (env.status !== "OK") {
setStatus(`状态：${env.status} — ${env.message || "请求失败"}`, "conflict");
return;
}
state.lastResult = env.data;
$("previewBtn").disabled = false;
$("restoreBtn").disabled = false;
const m = env.data.manifest;
setStatus(`状态：OK · 版本 ${m.version} · 共 ${m.totalPages} 页 · 隐藏 ${m.totalHidden} 个字段`, "ok");
}

function renderPreview(result) {
const body = $("previewBody");
body.replaceChildren();
for (const page of result.pages) {
const sheet = document.createElement("article");
sheet.className = "print-page";
const no = document.createElement("span");
no.className = "page-no";
no.textContent = `第 ${page.number} 页 / 源页面 ${page.sourcePage}`;
const title = document.createElement("h3");
safeText(title, page.title);
sheet.append(no, title);
if (page.fields.length === 0) {
const empty = document.createElement("p");
empty.className = "hint";
empty.textContent = "（本页无可见字段）";
sheet.appendChild(empty);
}
for (const field of page.fields) {
	sheet.appendChild(createFieldRow(document, field.label, field.value, { masked: field.hidden }));
}
body.appendChild(sheet);
}
const hint = $("previewHint");
hint.textContent = "预览内容仅以文本节点渲染，嵌入脚本与事件处理已在服务端和客户端双重清除，不会执行。";
renderManifest(result.manifest);
}

function renderManifest(manifest) {
const host = $("manifestView");
host.replaceChildren();
const badge = document.createElement("p");
badge.className = "hint";
badge.appendChild(document.createTextNode("内容版本 "));
const code = document.createElement("span");
code.className = "version-badge";
safeText(code, manifest.version);
badge.appendChild(code);
badge.appendChild(document.createTextNode(` · 源修订 ${manifest.revision} · 清单页数与可见页面一致（${manifest.totalPages}）`));
host.appendChild(badge);

const table = document.createElement("table");
table.className = "manifest";
const head = document.createElement("thead");
head.innerHTML = "<tr><th>页号</th><th>源页面</th><th>标题</th><th>可见字段数</th><th>隐藏字段</th></tr>";
table.appendChild(head);
const tbody = document.createElement("tbody");
for (const entry of manifest.entries) {
const tr = document.createElement("tr");
[entry.pageNumber, entry.sourcePage, entry.title, entry.fieldCount,
(entry.hiddenKeys || []).join(", ") || "—"].forEach((value) => {
const td = document.createElement("td");
safeText(td, value);
tr.appendChild(td);
});
tbody.appendChild(tr);
}
table.appendChild(tbody);
host.appendChild(table);
}

function openPreview() {
if (!state.lastResult) return;
	state.screenState = captureState(window, document, $("screenView"));
document.body.style.overflow = "hidden";
renderPreview(state.lastResult);
$("previewOverlay").hidden = false;
$("exitBtn").focus({ preventScroll: true });
}

function exitPreview() {
if ($("previewOverlay").hidden) return;
$("previewOverlay").hidden = true;
	restoreState(window, document, $("screenView"), state.screenState);
	state.screenState = null;
setStatus("已退出预览：屏幕布局、滚动位置、焦点与字段显示状态已恢复。", "ok");
}

async function verifyThenPrint() {
const env = await callAPI(`/api/print/${state.lastResult.version}/verify`);
if (env.status === "CONFLICT") {
setStatus(`状态：CONFLICT — ${env.message}。请重新应用安全筛选后再打印。`, "conflict");
exitPreview();
return;
}
if (env.status !== "OK") {
setStatus(`状态：${env.status} — ${env.message || "校验失败"}`, "conflict");
return;
}
setStatus("版本校验通过（OK），调用浏览器打印。", "ok");
window.print();
}

async function restoreFullData() {
if (!state.lastResult) return;
const env = await callAPI("/api/restore", { version: state.lastResult.version });
if (env.status !== "OK") {
setStatus(`恢复失败：${env.status}`, "conflict");
return;
}
renderScreenDocument(env.data);
setStatus("已从快照恢复完整未筛选数据，敏感字段重新显示在屏幕视图中。", "ok");
}

async function bumpRevision() {
const docId = $("docSelect").value;
const env = await callAPI(`/api/dev/bump?documentId=${encodeURIComponent(docId)}`);
if (env.status === "OK") {
setStatus(`并发修改已发生：文档修订号变为 ${env.data.revision}。打印前校验将返回 CONFLICT。`, "conflict");
}
}

async function loadInitialScreen() {
	const env = await callAPI(`/api/document?documentId=${encodeURIComponent($("docSelect").value)}`);
	if (env.status === "OK") {
		renderScreenDocument(env.data);
	} else {
		renderScreenDocument({ pages: [] });
	}
}

function bindEvents() {
	$("applyBtn").addEventListener("click", applyFilter);
	$("previewBtn").addEventListener("click", openPreview);
	$("exitBtn").addEventListener("click", exitPreview);
	$("doPrintBtn").addEventListener("click", verifyThenPrint);
	$("restoreBtn").addEventListener("click", restoreFullData);
	$("bumpBtn").addEventListener("click", bumpRevision);
	$("docSelect").addEventListener("change", loadInitialScreen);
	document.addEventListener("keydown", (event) => {
		if (event.key === "Escape" && !$("previewOverlay").hidden) exitPreview();
	});
	window.addEventListener("afterprint", () => {
		if (!$("previewOverlay").hidden) exitPreview();
	});
}

bindEvents();
loadInitialScreen();
