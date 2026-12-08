/* 渲染 Go 服务返回的独立焦点路径响应 */

FPDebug.render = function render(response) {
  FPDebug.renderAnchor(response);
  FPDebug.renderTabOrder(response);
  FPDebug.renderStack(response);
  FPDebug.renderOverlay(response);
  FPDebug.renderHidden(response);
  $("fp-json").textContent = JSON.stringify(response, null, 2);
};

FPDebug.renderAnchor = function renderAnchor(response) {
  const anchor = response.anchor || {};
  const state = anchor.pinned ? "（已固定，其他更新不抢焦点）" : anchor.reachable ? "（可达）" : "（不可达）";
  $("fp-anchor").textContent = `${anchor.label || "—"} ${state}`;
  const pin = $("fp-pin");
  pin.setAttribute("aria-pressed", Boolean(anchor.pinned).toString());
  pin.textContent = anchor.pinned ? "取消固定当前节点" : "固定当前节点";
};

FPDebug.renderTabOrder = function renderTabOrder(response) {
  const list = $("fp-taborder");
  list.innerHTML = "";
  response.tabOrder.forEach((item) => {
    const li = document.createElement("li");
    li.className = item.reachable ? "ok" : "blocked";
    const scope = item.scope === "overlay" ? "scope-overlay" : "";
    li.innerHTML = `<span class="pill ${scope}">#${item.order}</span>${escapeHTML(item.label)}
      <span class="muted">${item.scope === "overlay" ? "弹层内" : "全局"}</span>`;
    if (!item.reachable && item.blockerCodes.length) {
      li.innerHTML += `<span class="reason">阻断：${escapeHTML(item.blockerCodes.join(", "))}</span>`;
    }
    li.addEventListener("mouseenter", () => FPDebug.highlight(item.nodeId));
    li.addEventListener("mouseleave", () => FPDebug.clearHighlight(item.nodeId));
    list.appendChild(li);
  });
};

FPDebug.renderStack = function renderStack(response) {
  const list = $("fp-stack");
  list.innerHTML = "";
  if (!response.backStack.length) {
    list.innerHTML = `<li class="muted">返回栈为空</li>`;
    return;
  }
  response.backStack.forEach((entry, index) => {
    const li = document.createElement("li");
    li.innerHTML = `<span class="pill">#${index + 1}</span>${escapeHTML(entry.label)}
      <span class="muted">弹层关闭时焦点回到此处</span>`;
    list.appendChild(li);
  });
};

FPDebug.renderOverlay = function renderOverlay(response) {
  const box = $("fp-overlay");
  const overlay = response.overlay;
  if (!overlay.active) {
    box.innerHTML = `<p class="muted">无活动弹层，Tab 在整个文档内导航。</p>`;
    return;
  }
  box.innerHTML = `
    <p><strong>活动弹层：</strong>${escapeHTML(overlay.label)}</p>
    <p class="muted">边界内 ${overlay.inside.length} 个控件；边界外 ${overlay.outsideCount} 个控件被 overlay-trap 阻断。</p>
    <p class="reason">边界外示例：${escapeHTML((overlay.outsideSample || []).join(", "))}</p>
  `;
};

FPDebug.renderHidden = function renderHidden(response) {
  const list = $("fp-hidden");
  list.innerHTML = "";
  if (!response.hidden.length) {
    list.innerHTML = `<li class="ok">所有控件当前均可到达</li>`;
    return;
  }
  response.hidden.forEach((item) => {
    const li = document.createElement("li");
    li.className = "blocked";
    const reasons = item.blockers.map((blocker) =>
      `<span class="reason">${escapeHTML(blocker.code)}：${escapeHTML(blocker.message)}</span>`
    ).join("");
    const alternatives = (item.alternatives || []).map((alt) =>
      `<span class="alt">替代入口 → ${escapeHTML(alt.label)}：${escapeHTML(alt.description)}
        ${alt.steps.map((step) => `<br>· ${escapeHTML(step)}`).join("")}</span>`
    ).join("");
    li.innerHTML = `<strong>${escapeHTML(item.label)}</strong>${reasons}${alternatives}`;
    list.appendChild(li);
  });
};

FPDebug.renderRecordPicker = function renderRecordPicker() {
  const select = $("fp-record-select");
  const previous = select.value;
  select.innerHTML = "";
  FPDebug.state.recordHistory.forEach((record, index) => {
    const option = document.createElement("option");
    option.value = record.recordId;
    option.textContent = `#${index + 1} ${record.label} (${record.recordId.slice(4, 10)})`;
    select.appendChild(option);
  });
  if (previous) select.value = previous;
};

FPDebug.renderDiff = function renderDiff(report) {
  $("fp-diff-view").hidden = false;
  $("fp-diff-meta").textContent =
    `${report.name || "差异"}：${report.a.mutationLabel} → ${report.b.mutationLabel}，` +
    `${report.summary.total} 条差异，可溯源 ${report.summary.traceable}/${report.summary.total}`;
  const list = $("fp-diff-list");
  list.innerHTML = "";
  report.entries.forEach((entry) => {
    const li = document.createElement("li");
    li.className = entry.severity === "blocker" ? "blocked" : entry.severity === "change" ? "change" : "ok";
    li.innerHTML = `
      <span class="severity-${entry.severity}">${escapeHTML(entry.kind)}</span>
      <strong> ${escapeHTML(entry.label)}</strong>
      <div class="muted">${escapeHTML(entry.before)} → ${escapeHTML(entry.after)}</div>
      <div>${escapeHTML(entry.detail)}</div>
      <div class="source-box">来源：${escapeHTML(entry.source.description)}
        <br>record=${escapeHTML(entry.source.recordId || "-")} request=${escapeHTML(entry.source.requestId || "-")}
      </div>`;
    li.querySelector(".source-box").addEventListener("click", () => {
      if (entry.source.recordId) FPDebug.replayRecord(entry.source.recordId);
    });
    list.appendChild(li);
  });
};

FPDebug.highlight = function highlight(id) {
  document.getElementById(id)?.setAttribute("data-fp-highlight", "true");
};

FPDebug.clearHighlight = function clearHighlight(id) {
  document.getElementById(id)?.removeAttribute("data-fp-highlight");
};

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[char]));
}
