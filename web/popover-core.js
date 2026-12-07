export const STRATEGIES = [
  { id: "native", label: "原生 Popover", short: "Native", capability: "native-popover" },
  { id: "anchor", label: "锚点定位", short: "Anchor", capability: "css-anchor-positioning" },
  { id: "measure", label: "测量回退", short: "Measure", capability: "measurement-fallback" },
];

export const STRATEGY_LABELS = Object.fromEntries(
  STRATEGIES.map((strategy) => [strategy.id, strategy.label]),
);

export function detectCapabilities(root = globalThis) {
  let nativePopover = false;
  let cssAnchor = false;
  let visualViewport = Boolean(root.visualViewport);
  try {
    nativePopover = typeof root.HTMLElement?.prototype?.showPopover === "function";
  } catch {
    nativePopover = false;
  }
  try {
    cssAnchor = Boolean(
      root.CSS?.supports?.("position-anchor: --popover-trigger") &&
      root.CSS?.supports?.("top: anchor(--popover-trigger bottom)"),
    );
  } catch {
    cssAnchor = false;
  }
  return { nativePopover, cssAnchor, visualViewport };
}

export function resolveStrategy(requested, capabilities) {
  if (requested === "native" && !capabilities.nativePopover) {
    return {
      effective: "measure",
      supported: false,
      reason: "浏览器不支持原生 Popover API，自动使用测量回退",
    };
  }
  if (requested === "anchor" && !capabilities.cssAnchor) {
    return {
      effective: "measure",
      supported: false,
      reason: "浏览器不支持 CSS 锚点定位，自动使用测量回退",
    };
  }
  return { effective: requested, supported: true, reason: "" };
}

export function clamp(value, min, max) {
  if (max < min) return min;
  return Math.min(Math.max(value, min), max);
}

export function computeMenuGeometry({ trigger, menu, viewport, gap = 10, margin = 10 }) {
  const viewLeft = Number(viewport?.left ?? 0);
  const viewTop = Number(viewport?.top ?? 0);
  const viewWidth = Number(viewport?.width ?? 0);
  const viewHeight = Number(viewport?.height ?? 0);
  const menuWidth = Math.max(Number(menu?.width ?? 0), 220);
  const menuHeight = Math.max(Number(menu?.height ?? 0), 80);

  const below = trigger.bottom + gap;
  const above = trigger.top - gap - menuHeight;
  const roomBelow = viewTop + viewHeight - margin - below;
  const roomAbove = trigger.top - gap - (viewTop + margin);
  let placement = "below";
  let top = below;
  if (roomBelow < menuHeight && roomAbove > roomBelow) {
    placement = "above";
    top = above;
  }
  top = clamp(top, viewTop + margin, viewTop + viewHeight - menuHeight - margin);

  const centeredLeft = trigger.left + trigger.width / 2 - menuWidth / 2;
  let left = centeredLeft;
  let horizontal = "center";
  if (centeredLeft + menuWidth > viewLeft + viewWidth - margin) {
    left = trigger.right - menuWidth;
    horizontal = "end";
  }
  if (left < viewLeft + margin) {
    left = trigger.left;
    horizontal = "start";
  }
  left = clamp(left, viewLeft + margin, viewLeft + viewWidth - menuWidth - margin);

  return {
    left: Math.round(left * 100) / 100,
    top: Math.round(top * 100) / 100,
    placement,
    horizontal,
    menuWidth,
    menuHeight,
  };
}

export function isPositionInsideViewport(geometry, viewport, tolerance = 1) {
  if (!geometry || !viewport) return false;
  return (
    geometry.left >= viewport.left - tolerance &&
    geometry.top >= viewport.top - tolerance &&
    geometry.left + geometry.menuWidth <= viewport.left + viewport.width + tolerance &&
    geometry.top + geometry.menuHeight <= viewport.top + viewport.height + tolerance
  );
}

export function normalizeMenuState(value) {
  const state = value && typeof value === "object" ? value : {};
  return {
    draft: typeof state.draft === "string" ? state.draft : "",
    choice: ["insert", "replace", "append"].includes(state.choice) ? state.choice : "insert",
    flags: {
      pin: Boolean(state.flags?.pin),
      notify: Boolean(state.flags?.notify),
    },
    revision: Number.isFinite(state.revision) ? Number(state.revision) : 0,
  };
}

export function checkpointFocusId(element) {
  if (!element) return null;
  if (element.id) return element.id;
  return element.dataset?.focusId || null;
}

export function buildTestPayload({
  strategy,
  capabilities,
  observation,
  scenario = "local-retry",
  requestId = "",
}) {
  return {
    requestId,
    strategy,
    scenario,
    capabilities,
    observation: {
      opened: Boolean(observation?.opened),
      focusInside: Boolean(observation?.focusInside),
      focusReturned: Boolean(observation?.focusReturned),
      statePreserved: Boolean(observation?.statePreserved),
      repositioned: Boolean(observation?.repositioned),
      fallbackUsed: Boolean(observation?.fallbackUsed),
      failure: observation?.failure || "",
    },
  };
}

export function testStatusTone(status) {
  if (status === "passed") return "success";
  if (status === "degraded") return "warning";
  if (status === "retryable") return "info";
  return "danger";
}

