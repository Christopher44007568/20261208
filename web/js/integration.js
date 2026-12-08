// Go 响应服务的前端联调客户端。
// 约定：固定测试响应每次内容相同；重新执行对比前先确认版本未变化；
// 每个联调请求/任务都有独立取消通道，取消不影响快照选择与其他面板。

class ApiError extends Error {
  constructor(status, body) {
    super(`HTTP ${status}`);
    this.status = status;
    this.body = body;
  }
}

async function apiJSON(path, options = {}) {
  const resp = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
    body: options.body ? JSON.stringify(options.body) : undefined,
  });
  let body = null;
  try { body = await resp.json(); } catch { /* 非 JSON */ }
  if (!resp.ok) throw new ApiError(resp.status, body);
  return body;
}

function $(id) { return document.getElementById(id); }

export function createIntegrationController({ onFixturePair, toast } = {}) {
  let lastBoundVersion = "";
  let activeRunId = null;
  let pollTimer = null;
  let fetchController = null;
  let running = false;
  let cancelRequested = false;

  function log(message, kind = "info") {
    const box = $("integ-log");
    if (!box) return;
    const line = document.createElement("div");
    line.className = `log-line log-${kind}`;
    const time = new Date().toLocaleTimeString("zh-CN", { hour12: false });
    line.textContent = `[${time}] ${message}`;
    box.appendChild(line);
    while (box.children.length > 60) box.removeChild(box.firstChild);
    box.scrollTop = box.scrollHeight;
  }

  function setStatus(text, kind = "") {
    const el = $("integ-status");
    if (el) { el.textContent = text; el.className = `integ-status ${kind}`; }
  }

  function setProgress(percent, stage = "") {
    const bar = $("integ-progress-bar");
    if (bar) bar.style.width = `${percent}%`;
    const stageEl = $("integ-stage");
    if (stageEl && stage) stageEl.textContent = stage;
  }

  function setRunButtons(busy) {
    const runBtn = $("btn-integ-run");
    const cancelBtn = $("btn-integ-cancel-run");
    if (runBtn) runBtn.disabled = busy;
    if (cancelBtn) cancelBtn.disabled = !busy;
  }

  function showConflict(from, to) {
    const banner = $("integ-conflict");
    const text = $("integ-conflict-text");
    if (text) text.textContent = `重新执行前版本确认未通过：上次结果基于 ${from}，服务端当前为 ${to}。已阻止本次重新执行，请确认后按新版本继续。`;
    if (banner) banner.hidden = false;
    setStatus("版本变化，重新执行已阻止", "conflict");
    log(`版本冲突：${from} → ${to}，已阻止重新执行`, "warn");
  }

  function hideConflict() {
    const banner = $("integ-conflict");
    if (banner) banner.hidden = true;
  }

  async function refreshVersionPill() {
    try {
      const body = await apiJSON("/api/integration/version");
      const pill = $("integ-version-pill");
      if (pill) { pill.textContent = `服务版本 ${body.version}`; pill.dataset.version = body.version; }
      return body.version;
    } catch (err) {
      const pill = $("integ-version-pill");
      if (pill) { pill.textContent = "Go 服务未连接"; pill.classList.add("pill-down"); }
      return null;
    }
  }

  async function fetchFixedResponse() {
    fetchController = new AbortController();
    $("btn-integ-fetch-cancel")?.removeAttribute("disabled");
    try {
      const resp = await fetch("/api/integration/test-response", { signal: fetchController.signal });
      const text = await resp.text();
      const doc = JSON.parse(text);
      log(`拉取固定测试响应成功：${text.length} 字节，kind=${doc.kind}，含 ${doc.snapshots?.length ?? 0} 份快照（每次内容相同）`, "ok");
      return doc;
    } catch (err) {
      if (err.name === "AbortError") {
        log("固定响应请求已被独立取消", "warn");
        setStatus("固定响应请求已取消", "canceled");
      } else {
        log(`拉取固定响应失败：${err.message}`, "error");
        setStatus("Go 服务不可用", "error");
        toast?.("无法连接 Go 响应服务，请先运行 go run ./cmd/server", "error");
      }
      return null;
    } finally {
      fetchController = null;
      $("btn-integ-fetch-cancel")?.setAttribute("disabled", "");
    }
  }

  async function loadFixturePair(doc) {
    if (!doc?.snapshots?.length || !onFixturePair) return;
    const records = onFixturePair(doc.snapshots);
    const serverCount = doc._serverChangeCount ?? null;
    const clientCount = records?.diffCount ?? null;
    const resultBox = $("integ-result");
    if (resultBox) {
      resultBox.innerHTML = `
        <div class="integ-result-card" data-testid="integ-result">
          <div>固定响应已载入对比器：<strong>${records?.ids?.join(" / ") ?? ""}</strong></div>
          <div>Go 服务差异 <strong>${serverCount ?? "—"}</strong> 项；前端同契约计算 <strong>${clientCount ?? "—"}</strong> 项。</div>
          <div class="muted">两次重复拉取返回同一响应，对比结果保持一致。</div>
        </div>`;
    }
  }

  function stopPolling() {
    if (pollTimer) { clearTimeout(pollTimer); pollTimer = null; }
  }

  function pollRun(runId, baseVersion) {
    return new Promise((resolve) => {
      const tick = async () => {
        try {
          const body = await apiJSON(`/api/integration/runs/${encodeURIComponent(runId)}`);
          const run = body.run;
          setProgress(run.progress ?? 0, run.stage ?? "");
          if (run.status === "running") {
            pollTimer = setTimeout(tick, 120);
            return;
          }
          resolve(run);
        } catch (err) {
          resolve({ status: "failed", error: err.message });
        }
      };
      tick();
    });
  }

  async function execute({ confirmedNewVersion = false } = {}) {
    if (running) return;
    running = true;
    cancelRequested = false;
    hideConflict();
    setRunButtons(true);
    $("btn-integ-run").textContent = "对比执行中…";
    try {
      // 重新执行前先确认版本没有变化（首次执行也取当前版本作为基线）。
      setStatus("正在确认服务版本…");
      const current = await refreshVersionPill();
      if (!current) {
        setStatus("Go 服务未连接，无法执行联调对比", "error");
        return;
      }
      if (lastBoundVersion && !confirmedNewVersion && current !== lastBoundVersion) {
        showConflict(lastBoundVersion, current);
        return;
      }
      const baseVersion = current;
      log(`开始联调对比（baseVersion=${baseVersion}${lastBoundVersion ? "，重新执行" : "，首次执行"}）`);
      setProgress(5, "创建可取消对比任务");

      let created;
      try {
        created = await apiJSON("/api/integration/runs", { method: "POST", body: { baseVersion } });
      } catch (err) {
        if (err.status === 409 && err.body?.status === "version_conflict") {
          showConflict(err.body.baseVersion ?? baseVersion, err.body.currentVersion ?? current);
          return;
        }
        throw err;
      }
      const run = created.run;
      activeRunId = run.id;
      if (cancelRequested) {
        try {
          await apiJSON(`/api/integration/runs/${encodeURIComponent(run.id)}/cancel`, { method: "POST" });
          log(`任务 ${run.id} 创建后立即执行了挂起的取消`, "warn");
        } catch { /* 轮询会收敛到取消态 */ }
      }
      const finalRun = await pollRun(run.id, baseVersion);
      activeRunId = null;

      if (finalRun.status === "succeeded") {
        lastBoundVersion = finalRun.version ?? baseVersion;
        setProgress(100, "对比完成");
        setStatus(`对比完成：${finalRun.result?.changeCount ?? 0} 个字段差异（版本 ${lastBoundVersion}）`, "ok");
        log(`任务 ${run.id} 成功，服务端计算 ${finalRun.result?.changeCount ?? 0} 项差异，绑定版本 ${lastBoundVersion}`, "ok");
        const doc = await fetchFixedResponse();
        if (doc) {
          doc._serverChangeCount = finalRun.result?.changeCount ?? 0;
          await loadFixturePair(doc);
        }
        $("btn-integ-run").textContent = "重新执行对比";
      } else if (finalRun.status === "canceled") {
        setProgress(0, "已取消");
        setStatus("联调对比已独立取消", "canceled");
        log(`任务 ${run.id} 被取消；快照选择与已保存数据不受影响`, "warn");
        $("btn-integ-run").textContent = "重新执行对比";
      } else if (finalRun.status === "conflict") {
        showConflict(baseVersion, finalRun.version ?? current);
        $("btn-integ-run").textContent = "按新版本重新执行";
      } else {
        setStatus(`对比失败：${finalRun.error ?? "未知错误"}`, "error");
        log(`任务 ${run.id} 失败：${finalRun.error ?? ""}`, "error");
        $("btn-integ-run").textContent = "重新执行对比";
      }
    } catch (err) {
      setStatus(`联调执行异常：${err.message}`, "error");
      log(`联调执行异常：${err.message}`, "error");
    } finally {
      running = false;
      setRunButtons(false);
      if ($("btn-integ-run").textContent === "对比执行中…") $("btn-integ-run").textContent = "执行联调对比";
    }
  }

  async function cancelActiveRun() {
    if (fetchController) { fetchController.abort(); return; }
    if (!activeRunId) {
      if (running) {
        cancelRequested = true;
        log("取消请求已记录，任务创建后立即取消", "warn");
        setStatus("正在取消联调任务…", "canceled");
      } else {
        log("当前没有进行中的联调任务", "warn");
      }
      return;
    }
    const id = activeRunId;
    try {
      await apiJSON(`/api/integration/runs/${encodeURIComponent(id)}/cancel`, { method: "POST" });
      log(`已请求取消任务 ${id}（独立取消，不影响其他操作）`, "warn");
    } catch (err) {
      log(`取消请求失败：${err.message}`, "error");
    }
    activeRunId = null;
    setProgress(0, "取消中…");
    setStatus("正在取消联调任务…", "canceled");
  }

  async function bumpVersion() {
    try {
      const body = await apiJSON("/api/integration/version/bump", { method: "POST" });
      await refreshVersionPill();
      log(`服务端版本已推进到 ${body.version}（模拟响应资源变化）`, "warn");
      toast?.("服务端版本已变化，重新执行前会被要求确认", "info");
    } catch (err) {
      log(`版本推进失败：${err.message}`, "error");
    }
  }

  async function resetVersion() {
    try {
      const body = await apiJSON("/api/integration/version/reset", { method: "POST" });
      lastBoundVersion = "";
      hideConflict();
      await refreshVersionPill();
      log(`服务端版本已重置为 ${body.version}，上次绑定清空`, "ok");
    } catch (err) {
      log(`版本重置失败：${err.message}`, "error");
    }
  }

  function init() {
    $("btn-integ-run")?.addEventListener("click", () => execute({ confirmedNewVersion: false }));
    $("btn-integ-confirm-rerun")?.addEventListener("click", () => execute({ confirmedNewVersion: true }));
    $("btn-integ-cancel-run")?.addEventListener("click", cancelActiveRun);
    $("btn-integ-fetch")?.addEventListener("click", async () => {
      const doc = await fetchFixedResponse();
      if (doc) await loadFixturePair(doc);
    });
    $("btn-integ-fetch-cancel")?.addEventListener("click", () => fetchController?.abort());
    $("btn-integ-check-version")?.addEventListener("click", refreshVersionPill);
    $("btn-integ-bump")?.addEventListener("click", bumpVersion);
    $("btn-integ-reset")?.addEventListener("click", resetVersion);
    refreshVersionPill();
    log("联调面板就绪：Go 响应服务提供固定测试响应、版本确认与可取消任务");
  }

  return { init, execute, cancelActiveRun, refreshVersionPill, bumpVersion, resetVersion, fetchFixedResponse };
}
