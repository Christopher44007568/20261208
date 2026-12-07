"use strict";

async function uploadFile(file) {
  const form = new FormData();
  form.append("file", file);
  try {
    const env = await apiJSON("/sanitize", { method: "POST", body: form });
    if (env.code === "already_exists") {
      showToast("内容与现有记录完全一致，已打开既有版本（不会误判为新版本）");
    } else if (env.code === "pending_confirmation") {
      showToast("清洗完成并已写回，等待你确认放行");
    }
    await refreshRecords();
    state.selectedId = env.record.id;
    renderAll();
  } catch (err) {
    if (err.code === "rejected" && err.env && err.env.record) {
      showToast("结构检查未通过，记录已保留为隔离项");
      await refreshRecords();
      state.selectedId = err.env.record.id;
      renderAll();
      return;
    }
    showToast(describeFault(err), true);
  }
}

function describeFault(err) {
  if (err.code === "service_fault" || (err.status && err.status >= 500)) {
    return "本地清洗服务故障，请稍后重试；数据未被标记成功";
  }
  if (err.code === "network_unavailable") {
    return err.message;
  }
  return err.message;
}

async function refreshRecords() {
  const env = await apiJSON("/records");
  state.records = (env.records || []).sort((a, b) =>
    new Date(b.createdAt) - new Date(a.createdAt));
}

function renderRecordList() {
  const list = $("quarantine-list");
  if (state.records.length === 0) {
    list.innerHTML = `<p class="hint">尚无上传记录。原始文件只会出现在这里。</p>`;
    return;
  }
  list.innerHTML = state.records.map((rec) => {
    const active = rec.id === state.selectedId ? "active" : "";
    const shortHash = rec.contentHash.slice(0, 12);
    const actions = renderActions(rec);
    return `
      <div class="record-card ${active}" data-id="${rec.id}">
        <div class="name" title="${escapeHTML(rec.originalName)}">
          ${escapeHTML(rec.originalName)}
        </div>
        <div class="meta">sha256:${shortHash}… · ${rec.size} B</div>
        <div>${statusBadge(rec.status)}</div>
        ${rec.status !== "rejected"
          ? `<iframe class="quarantine-frame" data-raw="${rec.rawUrl}"
               sandbox="" title="隔离区只读预览" loading="lazy"></iframe>`
          : `<p class="hint">${escapeHTML(rec.rejectReason || "结构不合格")}</p>`}
        <div class="actions">${actions}</div>
      </div>`;
  }).join("");

  list.querySelectorAll(".record-card").forEach((card) => {
    card.addEventListener("click", (event) => {
      if (event.target.closest("button")) return;
      state.selectedId = card.dataset.id;
      renderAll();
    });
  });
  list.querySelectorAll("button[data-action]").forEach((btn) => {
    btn.addEventListener("click", (event) => {
      event.stopPropagation();
      handleAction(btn.dataset.action, btn.dataset.id);
    });
  });
  loadSandboxedPreviews(list);
}

function renderActions(rec) {
  const id = rec.id;
  if (rec.status === "rejected") {
    return `<button class="danger" data-action="discard" data-id="${id}">保留隔离</button>`;
  }
  if (rec.status === "sanitized_pending_confirmation") {
    return `
      <button data-action="confirm" data-id="${id}">确认放行</button>
      <button class="danger" data-action="cancel" data-id="${id}">取消放行</button>`;
  }
  if (rec.status === "confirmed") {
    return `<button class="secondary" data-action="cancel" data-id="${id}">撤回（恢复占位）</button>`;
  }
  return `<button data-action="confirm" data-id="${id}">重新放行</button>`;
}

// The original file is fetched and rendered inside a fully sandboxed iframe
// via a blob URL: no scripts, same-origin access, forms or top navigation.
async function loadSandboxedPreviews(scope) {
  const frames = scope.querySelectorAll("iframe.quarantine-frame");
  for (const frame of frames) {
    try {
      const resp = await fetch(frame.dataset.raw);
      if (!resp.ok) throw new Error(`raw fetch ${resp.status}`);
      const text = await resp.text();
      const blob = new Blob([text], { type: "image/svg+xml" });
      frame.src = URL.createObjectURL(blob);
    } catch (err) {
      frame.replaceWith(Object.assign(document.createElement("p"), {
        className: "hint", textContent: "原始文件预览暂不可用（服务故障）",
      }));
    }
  }
}

async function handleAction(action, id) {
  if (action === "discard") {
    showToast("不合格原件保留在隔离区，不进入主画布");
    return;
  }
  const path = action === "confirm" ? `/records/${id}/confirm` : `/records/${id}/cancel`;
  try {
    await apiJSON(path, { method: "POST" });
    showToast(action === "confirm" ? "已确认：foreignObject 清洗现在标记成功" : "已取消：主画布恢复占位");
    await refreshRecords();
    renderAll();
  } catch (err) {
    if (err.code === "not_found") {
      showToast("无该记录（not_found），列表将刷新", true);
      await refreshRecords();
      renderAll();
      return;
    }
    showToast(describeFault(err), true);
  }
}
