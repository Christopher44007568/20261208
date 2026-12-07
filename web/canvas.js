"use strict";

const VIEW_MARGIN = 48;

// Only the cleaned SVG fetched from the service is ever rendered on the main
// canvas. The raw original stays in the quarantine iframe.
async function renderCanvas(record) {
  const stage = $("stage");
  const group = $("stage-group");
  const placeholder = $("placeholder");
  const meta = $("canvas-meta");

  if (!record || record.status === "canceled" || record.status === "rejected") {
    stage.hidden = true;
    placeholder.hidden = false;
    state.canvasRecord = null;
    meta.textContent = record && record.status === "canceled"
      ? "用户取消放行，主画布已恢复占位。"
      : "";
    return;
  }

  let svgText;
  try {
    const resp = await fetch(record.cleanUrl);
    if (!resp.ok) throw new Error(`clean fetch ${resp.status}`);
    svgText = await resp.text();
  } catch (err) {
    showToast("清洗后版本加载失败（服务故障），主画布保持占位", true);
    stage.hidden = true;
    placeholder.hidden = false;
    return;
  }

  const parsed = new DOMParser().parseFromString(svgText, "image/svg+xml");
  if (parsed.querySelector("parsererror")) {
    showToast("清洗结果解析失败，拒绝渲染到主画布", true);
    return;
  }
  const sourceSvg = parsed.documentElement;
  const vb = sourceSvg.getAttribute("viewBox");

  // Rebuild content inside our own stage so geometry and zoom are controlled
  // by the canvas, never by untrusted markup.
  group.replaceChildren();
  while (sourceSvg.attributes.length > 0) {
    sourceSvg.removeAttribute(sourceSvg.attributes[0].name);
  }
  const imported = document.importNode(sourceSvg, true);
  while (imported.firstChild) {
    group.appendChild(imported.firstChild);
  }

  const rect = $("canvas").getBoundingClientRect();
  const base = viewBoxMetrics(vb, sourceSvg, rect.width, rect.height);
  stage.setAttribute("viewBox", base.viewBox);
  fitToCanvas(rect, base);

  stage.hidden = false;
  placeholder.hidden = true;
  state.canvasRecord = record;
  meta.textContent =
    `${record.originalName} · 清洗后版本 · viewBox=${base.viewBox}（缩放/平移不裁剪图形）`;
}

function viewBoxMetrics(viewBox, sourceSvg, width, height) {
  if (viewBox) {
    const parts = viewBox.split(/[\s,]+/).map(Number);
    if (parts.length === 4 && parts.every((n) => Number.isFinite(n))) {
      const [x, y, w, h] = parts;
      return {
        viewBox: `${x} ${y} ${w} ${h}`,
        width: w, height: h, x, y,
      };
    }
  }
  const w = parseFloat(sourceSvg.getAttribute("width")) || width;
  const h = parseFloat(sourceSvg.getAttribute("height")) || height;
  return { viewBox: `0 0 ${w} ${h}`, width: w, height: h, x: 0, y: 0 };
}

function fitToCanvas(rect, base) {
  const fit = Math.min(
    (rect.width - VIEW_MARGIN * 2) / base.width,
    (rect.height - VIEW_MARGIN * 2) / base.height,
  );
  state.scale = fit;
  state.tx = (rect.width - base.width * fit) / 2 - base.x * fit;
  state.ty = (rect.height - base.height * fit) / 2 - base.y * fit;
  applyTransform();
}

function applyTransform() {
  $("stage-group").setAttribute(
    "transform",
    `translate(${state.tx} ${state.ty}) scale(${state.scale})`,
  );
  $("zoom-level").textContent = `${Math.round(state.scale * 100)}%`;
}

function zoomAt(factor, clientX, clientY) {
  const rect = $("canvas").getBoundingClientRect();
  const px = clientX - rect.left;
  const py = clientY - rect.top;
  // Keep the point under the cursor stationary while zooming.
  state.tx = px - (px - state.tx) * factor;
  state.ty = py - (py - state.ty) * factor;
  state.scale *= factor;
  applyTransform();
}

function initCanvasInteractions() {
  const canvas = $("canvas");
  canvas.addEventListener("wheel", (event) => {
    if (!state.canvasRecord) return;
    event.preventDefault();
    const factor = event.deltaY < 0 ? 1.12 : 1 / 1.12;
    zoomAt(factor, event.clientX, event.clientY);
  }, { passive: false });

  let dragging = false;
  let startX = 0;
  let startY = 0;
  canvas.addEventListener("pointerdown", (event) => {
    if (!state.canvasRecord) return;
    dragging = true;
    startX = event.clientX - state.tx;
    startY = event.clientY - state.ty;
    canvas.classList.add("dragging");
    canvas.setPointerCapture(event.pointerId);
  });
  canvas.addEventListener("pointermove", (event) => {
    if (!dragging) return;
    state.tx = event.clientX - startX;
    state.ty = event.clientY - startY;
    applyTransform();
  });
  const endDrag = (event) => {
    dragging = false;
    canvas.classList.remove("dragging");
    if (event.pointerId !== undefined) {
      try { canvas.releasePointerCapture(event.pointerId); } catch (_) {}
    }
  };
  canvas.addEventListener("pointerup", endDrag);
  canvas.addEventListener("pointercancel", endDrag);

  $("zoom-in").addEventListener("click", () => {
    if (!state.canvasRecord) return;
    const rect = canvas.getBoundingClientRect();
    zoomAt(1.2, rect.left + rect.width / 2, rect.top + rect.height / 2);
  });
  $("zoom-out").addEventListener("click", () => {
    if (!state.canvasRecord) return;
    const rect = canvas.getBoundingClientRect();
    zoomAt(1 / 1.2, rect.left + rect.width / 2, rect.top + rect.height / 2);
  });
  $("zoom-reset").addEventListener("click", () => {
    if (!state.canvasRecord) return;
    renderCanvas(state.canvasRecord);
  });
}
