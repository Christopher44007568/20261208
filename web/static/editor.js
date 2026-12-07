import {
  createUndoStack,
  requestPaste,
  importChunks,
  decorateImages,
} from "./paste-core.js";

const editor = document.getElementById("editor");
const statusLine = document.getElementById("status-line");
const versionLine = document.getElementById("version-line");
const dialog = document.getElementById("import-dialog");
const dialogPreview = document.getElementById("dialog-preview");
const dialogMeta = document.getElementById("dialog-meta");
const progressBar = document.getElementById("progress-bar");
const confirmButton = document.getElementById("confirm-import");
const cancelButton = document.getElementById("cancel-import");

const undoStack = createUndoStack(editor.innerHTML);
let activeImport = null;

async function loadBridgeVersion() {
  try {
    const response = await fetch("/api/version");
    const payload = await response.json();
    versionLine.textContent =
      `Office 粘贴内容桥 v${payload.bridgeVersion} · 响应头版本已核对`;
  } catch (error) {
    versionLine.textContent = "无法连接本地粘贴桥服务";
  }
}

editor.addEventListener("input", () => {
  if (activeImport) return;
  undoStack.push(editor.innerHTML);
});

document.addEventListener("keydown", (event) => {
  const isUndo = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "z" && !event.shiftKey;
  const isRedo =
    ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "y") ||
    ((event.ctrlKey || event.metaKey) && event.shiftKey && event.key.toLowerCase() === "z");
  if (isUndo && undoStack.canUndo()) {
    event.preventDefault();
    editor.innerHTML = undoStack.undo();
  } else if (isRedo && undoStack.canRedo()) {
    event.preventDefault();
    editor.innerHTML = undoStack.redo();
  }
});

// Delegated fallback: any image that fails inside the editor becomes a
// placeholder carrying the original source.
editor.addEventListener("error", (event) => {
  if (event.target.tagName !== "IMG") return;
  const source =
    event.target.getAttribute("data-paste-src") ||
    event.target.getAttribute("src") ||
    "";
  const span = document.createElement("span");
  span.className = "paste-image-placeholder";
  span.setAttribute("data-paste-src", source);
  span.textContent = `[图片资源不可用] ${source}`;
  event.target.replaceWith(span);
}, true);

editor.addEventListener("paste", async (event) => {
  const html = event.clipboardData.getData("text/html");
  if (!html) return; // let plain-text paste use the browser default
  event.preventDefault();

  statusLine.textContent = "正在通过本地粘贴桥解析 Office 内容…";
  try {
    const { payload } = await requestPaste("/api/paste", html, {
      source: "clipboard",
    });
    openImportDialog(payload);
  } catch (error) {
    statusLine.textContent = `粘贴失败：${error.message}（原内容未改动）`;
  }
});

function openImportDialog(payload) {
  const fullHTML = payload.chunks.map((chunk) => chunk.html).join("");
  dialogPreview.innerHTML = fullHTML;
  decorateImages(dialogPreview);
  dialogMeta.textContent =
    `分块 ${payload.chunkCount} · 标题 ${payload.stats.headings} · ` +
    `表格 ${payload.stats.tables} · 图片 ${payload.stats.images}（拦截 ${payload.stats.imagesBlocked}） · ` +
    `批注 ${payload.annotations.length} · 剥离脚本/元素 ${payload.stats.elementsDropped} · ` +
    `桥版本 ${payload.bridgeVersion}`;
  progressBar.value = 0;
  dialog.__payload = payload;
  dialog.showModal();
}

confirmButton.addEventListener("click", () => {
  const payload = dialog.__payload;
  if (!payload || activeImport) return;
  startImport(payload);
});

cancelButton.addEventListener("click", () => {
  if (activeImport) {
    activeImport.cancel();
    return;
  }
  dialog.close();
  statusLine.textContent = "已取消导入：编辑内容与撤销栈保持不变。";
});

function startImport(payload) {
  // Snapshot before touching the DOM. Cancelling restores this exact value
  // and never records an undo entry.
  const transaction = undoStack.begin(editor.innerHTML);
  let importedHTML = editor.innerHTML;

  activeImport = importChunks(payload.chunks, {
    delayMs: 0,
    onChunk(chunk) {
      editor.insertAdjacentHTML("beforeend", chunk.html);
      importedHTML = editor.innerHTML;
    },
    onProgress(done, total) {
      progressBar.max = total;
      progressBar.value = done;
    },
    onCancel() {
      transaction.rollback();
      editor.innerHTML = undoStack.value;
      activeImport = null;
      dialog.close();
      statusLine.textContent = "导入已取消：内容与撤销栈已恢复到粘贴前状态。";
    },
    onComplete() {
      transaction.commit(importedHTML);
      activeImport = null;
      dialog.close();
      statusLine.textContent =
        `导入完成：${payload.chunkCount} 个分块，撤销栈新增 1 条事务记录。`;
    },
  });
}

loadBridgeVersion();
