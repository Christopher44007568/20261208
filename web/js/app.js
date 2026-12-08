import { detectContainerQueries, resolveEngine } from "./detect.js";
import { SizeObserver } from "./size-observer.js";
import { EngineManager } from "./engines/engine-manager.js";
import { SelectionStore } from "./selection.js";
import { ResponsiveComponent } from "./component.js";
import { ApiClient } from "./api-client.js";
import { StagingClient, makeTaskId } from "./staging-client.js";

const detection = detectContainerQueries(globalThis);
const sizeObserver = new SizeObserver(globalThis);
const engineManager = new EngineManager({
  sizeObserver,
  document,
});
const selection = new SelectionStore();
const api = new ApiClient("", globalThis);
const staging = new StagingClient("", globalThis);

const state = {
  forced: "auto",
  currentSourceId: "source-orders-42",
  activeTaskId: null,
  components: new Map(),
};

const logEl = document.getElementById("event-log");
function log(message, level = "") {
  const item = document.createElement("li");
  if (level) {
    item.className = level;
  }
  item.textContent = `${new Date().toLocaleTimeString()} · ${message}`;
  logEl.prepend(item);
}

function renderDetection() {
  const resolved = resolveEngine(state.forced, detection);
  document.getElementById("detection").textContent =
    `支持 CQ: ${detection.supported}\n` +
    `CSS.supports: ${detection.details.cssSupports} · @container 解析: ${detection.details.ruleParse}\n` +
    `ResizeObserver: ${detection.details.hasResizeObserver}\n` +
    `选用实现: ${resolved.engine}（${resolved.reason}）`;
  return resolved;
}

function renderEngineStats() {
  const stats = engineManager.stats();
  document.getElementById("engine-stats").textContent =
    `engine=${stats.engine} containers=${stats.containers} ` +
    `switches=${stats.switchCount} sharedRO(elements=${stats.sharedObservedElements}, subs=${stats.sharedSubscribers})`;
}

function selectEngine(forced) {
  state.forced = forced;
  const resolved = resolveEngine(forced, detection);
  engineManager.useEngine(resolved.engine);
  document.querySelectorAll("[data-engine]").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.engine === forced);
  });
  renderDetection();
  renderEngineStats();
  log(`切换实现 → ${resolved.engine}（${resolved.reason}），选择保持不变`);
}

function mountComponents() {
  const ordersItems = [
    { id: "o-1", label: "订单 A" },
    { id: "o-2", label: "订单 B" },
    { id: "o-3", label: "订单 C" },
    { id: "o-4", label: "订单 D" },
    { id: "o-5", label: "订单 E" },
    { id: "o-6", label: "订单 F" },
  ];
  const nestedItems = [
    { id: "n-1", label: "嵌套项 1" },
    { id: "n-2", label: "嵌套项 2" },
    { id: "n-3", label: "嵌套项 3" },
    { id: "n-4", label: "嵌套项 4" },
  ];

  const orders = new ResponsiveComponent({
    container: document.getElementById("orders"),
    items: ordersItems,
    selection,
    engineManager,
    id: "orders",
    document,
  }).mount();
  const nested = new ResponsiveComponent({
    container: document.getElementById("nested"),
    items: nestedItems,
    selection,
    engineManager,
    id: "nested",
    document,
  }).mount();
  state.components.set("orders", orders);
  state.components.set("nested", nested);
}

function bindRange(rangeId, containerId, widthLabelId) {
  const range = document.getElementById(rangeId);
  const container = document.getElementById(containerId);
  const label = document.getElementById(widthLabelId);
  const apply = () => {
    const width = Number(range.value);
    container.style.width = `${width}px`;
    label.textContent = `${width}px`;
  };
  range.addEventListener("input", apply);
  apply();
}

function bindViewToggles() {
  document.querySelectorAll(".toggle-view").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.target;
      const comp = state.components.get(id);
      comp.toggleView();
      log(`${id} 视图切换为 ${selection.getView(id)}，选择仍为 ${comp.selected.join(",") || "无"}`);
      renderSelectionLabels();
    });
  });
}

function renderSelectionLabels() {
  for (const [id, comp] of state.components) {
    const el = document.getElementById(`${id}-selection`);
    if (el) {
      el.textContent = `已选: ${comp.selected.join(", ") || "无"}`;
    }
  }
}

function bindEngineButtons() {
  document.querySelectorAll("[data-engine]").forEach((btn) => {
    btn.addEventListener("click", () => selectEngine(btn.dataset.engine));
  });
}

async function bindProxyControls() {
  document.querySelectorAll("[data-mode]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const mode = btn.dataset.mode;
      await api.setMode(mode);
      document.querySelectorAll("[data-mode]").forEach((b) => {
        b.classList.toggle("active", b === btn);
      });
      log(`代理模式切换 → ${mode}`);
    });
  });

  document.getElementById("call-upstream").addEventListener("click", async () => {
    const rec = await api.callUpstream();
    const text =
      `status=${rec.status} mode=${rec.mode ?? "-"} ok=${rec.ok} ` +
      `timedOut=${rec.timedOut} responseTimeMs=${rec.responseTimeMs}` +
      (rec.error ? ` error=${rec.error}` : "");
    document.getElementById("proxy-result").textContent = text;
    log(`上游调用：${text}`, rec.ok ? "ok" : "bad");
    refreshMetrics();
  });

  document.getElementById("refresh-metrics").addEventListener("click", refreshMetrics);
  await refreshMetrics();
}

async function refreshMetrics() {
  try {
    const metrics = await api.metrics();
    document.getElementById("proxy-metrics").textContent =
      `total=${metrics.total} timeouts=${metrics.timeouts} ` +
      `counts=${JSON.stringify(metrics.countsByMode)} avgMs=${JSON.stringify(metrics.avgResponseTimeMs)}`;
  } catch (err) {
    document.getElementById("proxy-metrics").textContent = `指标获取失败: ${err.message}`;
  }
}

function setStagingStatus(text) {
  document.getElementById("staging-status").textContent = text;
}

async function bindStagingControls() {
  document.getElementById("create-staging").addEventListener("click", async () => {
    const taskId = makeTaskId(state.currentSourceId);
    state.activeTaskId = taskId;
    const payload = {
      view: selection.getView("orders"),
      selected: selection.selected("orders"),
      nestedSelected: selection.selected("nested"),
    };
    const rec = await staging.create({
      taskId,
      sourceId: state.currentSourceId,
      payload,
    });
    setStagingStatus(`已建暂存 ${taskId} · status=${rec.status} · rev=${rec.rev}`);
    log(`暂存记录创建：${taskId}，携带任务身份与当前选择`, "ok");
  });

  document.getElementById("delete-source").addEventListener("click", async () => {
    if (!state.activeTaskId) {
      setStagingStatus("请先创建暂存记录");
      return;
    }
    const res = await staging.markSourceDeleted(state.currentSourceId);
    const rec = await staging.get(state.activeTaskId);
    setStagingStatus(
      `源对象 ${state.currentSourceId} 已删除 · 孤儿记录 ${res.orphaned} 条 · 任务 ${state.activeTaskId} 状态=${rec.status}，数据保留`,
    );
    log(`源对象删除，暂存转为 orphaned 且可续作：${state.activeTaskId}`, "bad");
  });

  document.getElementById("resume-staging").addEventListener("click", async () => {
    if (!state.activeTaskId) {
      setStagingStatus("没有可续作的任务");
      return;
    }
    const rec = await staging.resume(state.activeTaskId);
    setStagingStatus(
      `续作 ${state.activeTaskId} · status=${rec.status} · 保留选择=${JSON.stringify(rec.payload.selected)}`,
    );
    log(`孤儿暂存已续作：${state.activeTaskId}`, "ok");
  });

  document.getElementById("submit-staging").addEventListener("click", async () => {
    if (!state.activeTaskId) {
      setStagingStatus("没有可提交的任务");
      return;
    }
    const rec = await staging.submit(state.activeTaskId);
    setStagingStatus(`已提交 ${state.activeTaskId} · status=${rec.status}`);
    log(`暂存任务提交：${state.activeTaskId}`, "ok");
  });
}

async function boot() {
  const resolved = renderDetection();
  engineManager.useEngine(resolved.engine);
  bindEngineButtons();
  mountComponents();
  bindRange("outer-range", "outer-container", "outer-width");
  bindRange("inner-range", "inner-container", "inner-width");
  bindViewToggles();
  renderSelectionLabels();
  renderEngineStats();

  selection.subscribe(() => {
    renderSelectionLabels();
    renderEngineStats();
  });

  await bindProxyControls();
  await bindStagingControls();
  log("实验室启动：能力检测、双引擎、代理与暂存均已就绪", "ok");
}

boot().catch((err) => {
  log(`启动失败: ${err.stack || err.message}`, "bad");
});
