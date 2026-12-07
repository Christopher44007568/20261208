"use strict";

function renderDetail() {
  const body = $("detail-body");
  const rec = state.records.find((item) => item.id === state.selectedId);
  if (!rec) {
    body.innerHTML = `<p class="hint">选择隔离区中的记录查看结构、脚本、事件与外部引用检查结果。</p>`;
    return;
  }

  const findings = (rec.findings || []);
  const summary = {
    danger: findings.filter((f) => f.severity === "danger").length,
    info: findings.filter((f) => f.severity === "info").length,
  };

  body.innerHTML = `
    <p><strong>${escapeHTML(rec.originalName)}</strong></p>
    <p class="hint">sha256: ${escapeHTML(rec.contentHash)}</p>
    <p>${statusBadge(rec.status)}</p>
    <p class="hint">
      foreignObject 子树：${rec.hasForeignObject ? "检出并已逐项检查" : "未检出"}<br/>
      危险项 ${summary.danger} 条 · 信息项 ${summary.info} 条
    </p>
    ${rec.rejectReason ? `<p class="hint">拒绝原因：${escapeHTML(rec.rejectReason)}</p>` : ""}
    <div class="findings">
      ${findings.length === 0
        ? `<p class="hint">无检查发现，文档结构保持完整。</p>`
        : findings.map((f) => `
          <div class="finding ${f.severity}">
            <div class="code">${escapeHTML(f.code)}</div>
            <div>${escapeHTML(f.detail || "")}
              ${f.element ? `<span class="hint">[${escapeHTML(f.element)}${f.target ? "/" + escapeHTML(f.target) : ""}]</span>` : ""}
            </div>
          </div>`).join("")}
    </div>`;
}

function renderAll() {
  renderRecordList();
  renderDetail();
  const rec = state.records.find((item) => item.id === state.selectedId) || null;
  renderCanvas(rec);
}
