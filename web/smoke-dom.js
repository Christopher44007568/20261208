/* 极简 DOM stub：仅用于 Node 冒烟测试，不依赖第三方包。 */
function makeElement(id, tag = "div") {
  const listeners = {};
  const el = {
    id,
    tagName: tag.toUpperCase(),
    nodeType: 1,
    children: [],
    childNodes: [],
    attributes: {},
    style: { display: "", visibility: "" },
    hidden: false,
    disabled: false,
    inert: false,
    tabIndex: 0,
    value: "",
    textContent: "",
    innerHTML: "",
    parentElement: null,
    classList: { add() {}, remove() {} },
    setAttribute(name, value) { this.attributes[name] = String(value); },
    getAttribute(name) { return name in this.attributes ? this.attributes[name] : null; },
    hasAttribute(name) { return name in this.attributes; },
    removeAttribute(name) { delete this.attributes[name]; },
    addEventListener(type, fn) { (listeners[type] ||= []).push(fn); },
    dispatch(type, event = {}) { (listeners[type] || []).forEach((fn) => fn({ ...event, target: this })); },
    focus() { globalThis.document.activeElement = this; },
    getBoundingClientRect() { return { width: this.hidden ? 0 : 120, height: this.hidden ? 0 : 32 }; },
    contains(other) { return this === other || this.childNodes.some((child) => child.nodeType === 1 && child.contains(other)); },
    closest() { return null; },
    querySelector() { return makeElement("source-box", "div"); },
    querySelectorAll() { return []; },
    remove() {
      if (this.parentElement) {
        this.parentElement.childNodes = this.parentElement.childNodes.filter((node) => node !== this);
      }
    },
    appendChild(child) {
      child.parentElement = this;
      this.childNodes.push(child);
      this.children.push(child);
      return child;
    },
  };
  return el;
}

function createDom() {
  const ids = [
    "search", "filter", "btn-new", "row-view-1", "row-view-2", "row-view-3",
    "title-input", "priority", "btn-advanced-toggle", "adv-checkbox",
    "adv-date", "adv-tags", "dlg-name", "dlg-cancel", "dlg-confirm",
    "submit-create", "advanced-panel", "new-task-dialog", "dialog-backdrop",
    "fpdebug-panel", "fp-status", "fp-anchor", "fp-pin", "fp-taborder",
    "fp-stack", "fp-overlay", "fp-hidden", "fp-record-select", "fp-replay",
    "fp-diff", "fp-json", "fp-diff-view", "fp-diff-meta", "fp-diff-list",
    "debug-toggle", "fp-close", "task-row-1002", "task-list",
  ];
  const registry = new Map();
  ids.forEach((id) => registry.set(id, makeElement(id, "button")));
  registry.get("search").tagName = "INPUT";
  registry.get("adv-tags").tagName = "INPUT";
  registry.get("submit-create").disabled = true;
  ["adv-checkbox", "adv-date", "adv-tags", "advanced-panel"].forEach((id) => {
    registry.get(id).hidden = true;
  });

  const body = makeElement("body", "body");
  registry.forEach((el) => body.appendChild(el));
  registry.get("fpdebug-panel").hidden = true;
  registry.get("fp-diff-view").hidden = true;
  registry.get("dialog-backdrop").hidden = true;

  return {
    registry,
    document: {
      body,
      title: "任务协同台（焦点调试演示）",
      activeElement: registry.get("search"),
      contains: (node) => body.contains(node),
      getElementById: (id) => registry.get(id) || null,
      querySelectorAll: (selector) => Array.from(registry.values()).filter((el) => el.id.startsWith(selector.replace(/[#[\]]/g, "")) || true),
      querySelector: () => null,
      createElement: (tag) => makeElement("dynamic-" + Math.random().toString(36).slice(2, 7), tag),
      addEventListener() {},
    },
    makeElement,
  };
}

module.exports = { createDom, makeElement };
