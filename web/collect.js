/* global FPDebug */

FPDebug.collectSnapshot = function collectSnapshot(meta) {
  const tracked = Array.from(document.querySelectorAll("[id]"))
    .filter((el) => el.id && !el.id.startsWith("fp-") && el.id !== "debug-toggle");

  const activeOverlay = FPDebug.activeOverlay();
  const nodes = tracked
    .filter((el) => FPDebug.isPotentialControl(el))
    .map((el, index) => FPDebug.describeNode(el, index, activeOverlay));

  const overlays = FPDebug.overlays.map((overlay) => ({
    id: overlay.id,
    label: overlay.label,
    modal: overlay.modal,
    open: overlay.open,
    selector: overlay.selector,
  }));

  return {
    schemaVersion: "fpdebug/v1",
    requestId: meta.requestId,
    batchId: meta.batchId || "browser-session",
    title: document.title,
    mutationLabel: meta.label || "live-dom",
    clientSeq: meta.seq,
    url: location.href,
    activeId: FPDebug.state.pinnedId || document.activeElement?.id || "",
    pinnedId: FPDebug.state.pinnedId || "",
    requestedTargetId: meta.targetId || "",
    nodes,
    overlays,
    backStack: FPDebug.state.backStack.slice(),
    changes: FPDebug.drainChanges(),
  };
};

FPDebug.isPotentialControl = function isPotentialControl(el) {
  const tag = el.tagName.toLowerCase();
  if (["input", "select", "textarea", "button", "a"].includes(tag)) return true;
  return el.hasAttribute("tabindex") || el.getAttribute("role") === "button";
};

FPDebug.describeNode = function describeNode(el, order, activeOverlay) {
  const style = getComputedStyle(el);
  const rect = el.getBoundingClientRect();
  const tabIndexAttr = el.getAttribute("tabindex");
  const hasTabIndex = tabIndexAttr !== null;
  const ancestorHidden = FPDebug.hiddenAncestor(el);
  const inOverlay = FPDebug.overlayOf(el);
  return {
    id: el.id,
    label: FPDebug.labelFor(el),
    tagName: el.tagName.toLowerCase(),
    role: el.getAttribute("role") || "",
    tabIndex: el.tabIndex,
    hasTabIndex,
    domOrder: order,
    inDom: document.contains(el),
    visible: FPDebug.isVisible(el),
    hiddenAttr: el.hidden === true || el.hasAttribute("hidden"),
    displayNone: style.display === "none",
    visibilityHidden: style.visibility === "hidden",
    zeroSize: rect.width === 0 && rect.height === 0,
    disabled: el.disabled === true || el.hasAttribute("disabled"),
    ariaDisabled: el.getAttribute("aria-disabled") === "true",
    inert: el.inert === true,
    inertAncestor: FPDebug.hasInertAncestor(el),
    inOverlayId: inOverlay,
    ancestorHiddenId: ancestorHidden,
    selector: "#" + el.id,
  };
};

FPDebug.isVisible = function isVisible(el) {
  if (!el.isConnected) return false;
  if (el.hidden || el.hasAttribute("hidden")) return false;
  const style = getComputedStyle(el);
  if (style.display === "none" || style.visibility === "hidden") return false;
  const rect = el.getBoundingClientRect();
  return rect.width > 0 || rect.height > 0;
};

FPDebug.hiddenAncestor = function hiddenAncestor(el) {
  let parent = el.parentElement;
  while (parent && parent !== document.body) {
    if (parent.hidden || parent.hasAttribute("hidden") || getComputedStyle(parent).display === "none") {
      return "#" + (parent.id || parent.tagName.toLowerCase());
    }
    parent = parent.parentElement;
  }
  return "";
};

FPDebug.hasInertAncestor = function hasInertAncestor(el) {
  let parent = el.parentElement;
  while (parent) {
    if (parent.inert === true) return true;
    parent = parent.parentElement;
  }
  return false;
};

FPDebug.labelFor = function labelFor(el) {
  if (el.getAttribute("aria-label")) return el.getAttribute("aria-label");
  if (el.id) {
   	const label = document.querySelector(`label[for="${el.id}"]`);
    if (label) return label.textContent.trim().replace(/\s+/g, " ");
  }
  const wrapping = el.closest("label");
  if (wrapping) return wrapping.textContent.trim().replace(/\s+/g, " ").slice(0, 30);
  return (el.textContent || el.value || el.placeholder || el.id).trim().slice(0, 30);
};

FPDebug.overlayOf = function overlayOf(el) {
  for (const overlay of FPDebug.overlays) {
    const root = document.getElementById(overlay.id);
    if (root && root.contains(el)) return overlay.id;
  }
  return "";
};

FPDebug.activeOverlay = function activeOverlay() {
  const open = FPDebug.overlays.filter((overlay) => overlay.open && overlay.modal);
  return open.length ? open[open.length - 1] : null;
};
