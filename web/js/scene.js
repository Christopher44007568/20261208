import { clamp, sanitizeState } from "./model.js";

const SAFE_INPUT_IDS = ["customer-name", "order-note", "gift-wrap"];

export class Scene {
  constructor() {
    this.version = 1;
    this.layout = "standard";
    this.overlay = false;
    this.submitted = 0;
    this.scroll = document.getElementById("board-scroll");
    this.overlayElement = document.getElementById("offer-overlay");
    this.versionBadge = document.getElementById("scene-version-badge");
    this.inputs = {
      "customer-name": document.getElementById("customer-name"),
      "order-note": document.getElementById("order-note"),
      "gift-wrap": document.getElementById("gift-wrap"),
      "card-secret": document.getElementById("card-secret"),
    };
    this.submittedCount = document.getElementById("submitted-count");
    this.scrollReadout = document.getElementById("scroll-readout");
    this.toast = document.getElementById("surface-toast");
    this.cursor = document.getElementById("replay-cursor");
    this.giftPrice = document.getElementById("gift-price");
    this.toastTimer = 0;

    this.scroll.addEventListener("scroll", () => this.updateScrollReadout(), { passive: true });
    this.inputs["gift-wrap"].addEventListener("change", () => this.updateGiftPrice());
    this.updateVersionUI();
    this.updateScrollReadout();
  }

  snapshot() {
    const inputs = {};
    for (const id of SAFE_INPUT_IDS) {
      const input = this.inputs[id];
      inputs[id] = input.type === "checkbox" ? input.checked : input.value;
    }
    return sanitizeState({
      version: this.version,
      layout: this.layout,
      overlay: this.overlay,
      scrollTop: this.scroll.scrollTop,
      scrollLeft: this.scroll.scrollLeft,
      inputs,
    });
  }

  restore(state, options = {}) {
    if (!state) return;
    this.setVersion(Number(state.version) || 1);
    this.setLayout(state.layout === "shifted" ? "shifted" : "standard");
    this.setOverlay(Boolean(state.overlay), { focus: false });
    const inputs = state.inputs || {};
    for (const id of SAFE_INPUT_IDS) {
      if (!(id in inputs)) continue;
      const input = this.inputs[id];
      if (input.type === "checkbox") input.checked = Boolean(inputs[id]);
      else input.value = String(inputs[id] ?? "");
    }
    if (options.scroll !== false) {
      this.scroll.scrollTop = clamp(Number(state.scrollTop) || 0, 0, this.scroll.scrollHeight);
      this.scroll.scrollLeft = clamp(Number(state.scrollLeft) || 0, 0, this.scroll.scrollWidth);
    }
    this.updateGiftPrice();
    this.updateScrollReadout();
  }

  setVersion(version) {
    this.version = Math.max(1, Number(version) || 1);
    this.updateVersionUI();
  }

  bumpVersion(reason = "target") {
    const from = this.version;
    this.setVersion(this.version + 1);
    for (const target of document.querySelectorAll("[data-target-id]")) {
      target.dataset.targetVersion = String(this.version);
    }
    if (reason === "layout") this.setLayout("shifted");
    return { from, to: this.version };
  }

  setLayout(layout) {
    this.layout = layout === "shifted" ? "shifted" : "standard";
    this.scroll.classList.toggle("is-layout-shifted", this.layout === "shifted");
  }

  setOverlay(visible, options = {}) {
    this.overlay = Boolean(visible);
    this.overlayElement.classList.toggle("is-open", this.overlay);
    this.overlayElement.setAttribute("aria-hidden", this.overlay ? "false" : "true");
    if (this.overlay && options.focus !== false) {
      queueMicrotask(() => document.getElementById("close-offer")?.focus({ preventScroll: true }));
    }
  }

  shiftLayout() {
    const version = this.bumpVersion("layout");
    this.scroll.scrollTop = Math.min(this.scroll.scrollTop + 24, this.scroll.scrollHeight);
    return version;
  }

  mutateTarget() {
    const current = this.findByTargetID("offer-button");
    const replacement = current?.cloneNode(true);
    if (replacement && current) {
      replacement.id = "offer-button";
      current.replaceWith(replacement);
    }
    return this.bumpVersion("target");
  }

  findByTargetID(id) {
    if (!id) return null;
    return Array.from(document.querySelectorAll("[data-target-id]"))
      .find((element) => element.dataset.targetId === id) || null;
  }

  resolveTarget(event) {
    const exact = this.findByTargetID(event.targetId);
    if (exact) {
      const targetVersion = Number(exact.dataset.targetVersion) || this.version;
      return {
        element: exact,
        strategy: event.targetVersion !== this.version || event.targetVersion !== targetVersion
          ? "stable-id"
          : "exact",
        rebound: event.targetVersion !== this.version || event.targetVersion !== targetVersion,
      };
    }
    if (event.targetKey) {
      const semantic = Array.from(document.querySelectorAll("[data-semantic-key]"))
        .find((element) => element.dataset.semanticKey === event.targetKey);
      if (semantic) {
        const targetVersion = Number(semantic.dataset.targetVersion) || this.version;
        return {
          element: semantic,
          strategy: "semantic-key",
          rebound: event.targetVersion !== this.version || event.targetVersion !== targetVersion,
        };
      }
    }
    if (event.targetLabel) {
      const labelled = Array.from(document.querySelectorAll("[data-label]"))
        .find((element) => element.dataset.label === event.targetLabel);
      if (labelled) {
        return { element: labelled, strategy: "target-label", rebound: true };
      }
    }
    return { element: null, strategy: "unresolved", rebound: false };
  }

  applyKeyboard(event) {
    if (!event.sensitive) return;
    const target = this.findByTargetID(event.targetId);
    target?.querySelector("input")?.focus({ preventScroll: true });
  }

  markInheritedTargets() {
    for (const target of document.querySelectorAll("[data-target-id]")) {
      target.dataset.targetVersion = String(this.version);
    }
  }

  recordSubmission() {
    this.submitted += 1;
    this.submittedCount.textContent = String(this.submitted);
  }

  updateVersionUI() {
    this.versionBadge.textContent = `v${this.version}`;
    const recordVersion = document.getElementById("record-version");
    if (recordVersion) recordVersion.textContent = `v${this.version}`;
    const inspectorVersion = document.getElementById("inspector-version");
    if (inspectorVersion) inspectorVersion.textContent = `v${this.version}`;
  }

  updateGiftPrice() {
    const checked = this.inputs["gift-wrap"].checked;
    this.giftPrice.textContent = checked ? "¥ 12.00" : "¥ 0.00";
  }

  updateScrollReadout() {
    this.scrollReadout.textContent = `${Math.round(this.scroll.scrollTop)} px`;
  }

  showCursor(x, y) {
    this.cursor.style.left = `${clamp(x, 0, this.scroll.scrollWidth)}px`;
    this.cursor.style.top = `${clamp(y, 0, this.scroll.scrollHeight)}px`;
    this.cursor.classList.add("is-visible");
  }

  highlight(element) {
    for (const previous of document.querySelectorAll(".is-replay-target")) {
      previous.classList.remove("is-replay-target");
    }
    if (element) element.classList.add("is-replay-target");
  }

  clearReplayVisuals() {
    this.cursor.classList.remove("is-visible");
    for (const target of document.querySelectorAll(".is-replay-target")) {
      target.classList.remove("is-replay-target");
    }
  }

  showToast(message) {
    clearTimeout(this.toastTimer);
    this.toast.textContent = message;
    this.toast.classList.add("is-visible");
    this.toastTimer = setTimeout(() => this.toast.classList.remove("is-visible"), 2200);
  }

  stopVisualTimers() {
    clearTimeout(this.toastTimer);
    this.toastTimer = 0;
    this.toast.classList.remove("is-visible");
  }

  reset() {
    this.stopVisualTimers();
    this.clearReplayVisuals();
    this.submitted = 0;
    this.submittedCount.textContent = "0";
    this.inputs["customer-name"].value = "";
    this.inputs["order-note"].value = "";
    this.inputs["gift-wrap"].checked = false;
    this.inputs["card-secret"].value = "";
    this.setVersion(1);
    this.setLayout("standard");
    this.setOverlay(false, { focus: false });
    this.scroll.scrollTop = 0;
    this.scroll.scrollLeft = 0;
    this.updateGiftPrice();
    this.updateScrollReadout();
  }
}
