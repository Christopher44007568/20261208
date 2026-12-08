// 应用入口：装配被测页面、快照库、差异面板、只读副本、恢复流程与 Go 联调客户端。
import { SnapshotStore, resetAllLocalState } from "./store.js";
import { createDemoPage } from "./demo-page.js";
import { createDiffPanel } from "./diff-panel.js";
import { createSnapshotPanel } from "./snapshot-panel.js";
import { openReadonly, initReadonly, closeReadonly } from "./readonly.js";
import { openRestore, initRestore, closeRestore } from "./restore.js";
import { createIntegrationController } from "./integration.js";

function toast(message, kind = "info") {
  let host = document.getElementById("toast-host");
  if (!host) {
    host = document.createElement("div");
    host.id = "toast-host";
    host.className = "toast-host";
    document.body.appendChild(host);
  }
  const item = document.createElement("div");
  item.className = `toast toast-${kind}`;
  item.textContent = message;
  host.appendChild(item);
  setTimeout(() => {
    item.classList.add("toast-leaving");
    setTimeout(() => item.remove(), 250);
  }, 3400);
}

function wireBackdropClose() {
  for (const modalId of ["readonly-modal", "restore-modal", "import-modal"]) {
    const modal = document.getElementById(modalId);
    modal?.addEventListener("click", (event) => {
      if (event.target !== modal) return;
      const closeBtn = modal.querySelector("[data-close-readonly], [data-close-restore], [data-close-import], .modal-close");
      closeBtn?.click();
    });
  }
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape") return;
    closeReadonly();
    closeRestore();
  });
}

function checkServiceHealth() {
  const pill = document.getElementById("service-pill");
  fetch("/api/healthz")
    .then((r) => (r.ok ? r.json() : Promise.reject(new Error("bad status"))))
    .then(() => {
      if (pill) { pill.textContent = "Go 响应服务正常"; pill.className = "service-pill pill-ok"; }
    })
    .catch(() => {
      if (pill) { pill.textContent = "Go 服务未连接（静态界面仍可使用本地快照）"; pill.className = "service-pill pill-down"; }
    });
}

function bootstrap() {
  wireBackdropClose();
  checkServiceHealth();

  const store = new SnapshotStore();
  const demoPage = createDemoPage({ toast });
  demoPage.init();

  const diffPanel = createDiffPanel({ store, toast });
  diffPanel.init();

  const restoreDeps = {
    store, demoPage, toast,
    onApplied: ({ paths }) => {
      const hint = document.getElementById("capture-hint");
      if (hint) hint.textContent = `已按预览应用 ${paths.length} 个字段；当前页面状态已更新，可再次拍摄快照留存。`;
    },
  };
  initRestore(restoreDeps);
  initReadonly(store);

  const snapshotPanel = createSnapshotPanel({
    store, toast,
    onChange: () => {
      snapshotPanel.refresh();
      diffPanel.refreshAndCompare();
    },
    onOpenReadonly: (record) => openReadonly(record, store),
    onOpenRestore: (record) => openRestore(record, restoreDeps),
  });
  snapshotPanel.init();

  const integration = createIntegrationController({
    toast,
    onFixturePair: (docs) => {
      const ids = snapshotPanel.upsertFixturePair(docs);
      const result = diffPanel.runCompare();
      return { ids, diffCount: result?.changeCount ?? 0 };
    },
  });
  integration.init();

  const captureButton = document.getElementById("btn-capture");
  function captureSnapshot() {
    const state = demoPage.getState();
    const record = store.addCaptured(state, demoPage.editCounter);
    const sel = store.getSelection();
    if (!sel.aId) {
      store.setPair(record.id, sel.bId || "");
    } else if (!sel.bId && sel.aId !== record.id) {
      store.setPair(sel.aId, record.id);
    }
    snapshotPanel.refresh();
    diffPanel.refreshAndCompare();
    const hint = document.getElementById("capture-hint");
    if (hint) hint.textContent = `已拍摄「${record.label}」：路由、筛选、${state.expanded.length} 个展开项、表单草稿与滚动位置均已捕获。`;
    toast(`快照已保存（共 ${store.count()} 份）`, "success");
    return record;
  }
  captureButton?.addEventListener("click", captureSnapshot);

  // 刷新页面后恢复上次选择的 A/B 并重新对比；各快照滚动位置由只读副本自行恢复。
  diffPanel.populateSelects();
  diffPanel.runCompare();

  // 供自动化校验与控制台使用的稳定接口。
  window.SnapComp = {
    app: "page-state-snapshot-comparator",
    capture: captureSnapshot,
    store,
    demoPage,
    listSnapshots: () => store.list(),
    selectPair: (aId, bId) => {
      store.setPair(aId, bId);
      snapshotPanel.refresh();
      return diffPanel.runCompare();
    },
    compare: () => diffPanel.runCompare(),
    importJSON: (text) => snapshotPanel.addImportedText(text),
    loadCorruptSample: () => snapshotPanel.loadCorruptSample(),
    loadDemoPair: () => snapshotPanel.loadDemoPair(),
    openReadonly: (id) => {
      const record = store.get(id);
      if (record) openReadonly(record, store);
      return record;
    },
    openRestore: (id) => {
      const record = store.get(id);
      if (record) openRestore(record, restoreDeps);
      return record;
    },
    integration,
    resetAll: () => { resetAllLocalState(); location.reload(); },
  };

  console.info("[SnapComp] 页面状态快照对比器已就绪，可使用 window.SnapComp 操作。");
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", bootstrap);
} else {
  bootstrap();
}
