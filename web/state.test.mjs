// Node test with a minimal DOM fake: verifies safe text rendering (no
// script execution) and screen-state capture/restore without a browser.
import assert from "node:assert/strict";
import { test } from "node:test";
import {
  safeText,
  createFieldRow,
  captureScreenState,
  restoreScreenState,
} from "./state.js";

class FakeElement {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.attributes = {};
    this.style = {};
    this.id = "";
    this.className = "";
    this._text = "";
  }
  get nodeType() {
    return 1;
  }
  get parentElement() {
    return this._parent || null;
  }
  get nodeName() {
    return this.tagName;
  }
  set textContent(value) {
    this._text = String(value);
    this.children = [];
  }
  get textContent() {
    if (this.children.length) return this.children.map((c) => c.textContent).join("");
    return this._text;
  }
  // Stored raw for assertions; real browsers parse it as inert text.
  get innerHTML() {
    return this.children.length
      ? this.children.map((c) => `<${c.tagName.toLowerCase()}>${c.textContent}</${c.tagName.toLowerCase()}>`).join("")
      : this._text;
  }
  set innerHTML(value) {
    this._text = value;
    this.children = [];
  }
  appendChild(child) {
    child._parent = this;
    this.children.push(child);
    return child;
  }
  append(...nodes) {
    nodes.forEach((n) => this.appendChild(n));
  }
  focus() {
    doc.activeElement = this;
  }
  getElementById(id) {
    if (this.id === id) return this;
    for (const child of this.children) {
      const found = child.getElementById?.(id);
      if (found) return found;
    }
    return null;
  }
  querySelector() {
    return null;
  }
}

const root = new FakeElement("div");
const doc = {
  activeElement: null,
  body: { style: {} },
  createElement: (tag) => new FakeElement(tag),
  getElementById(id) {
    return root.getElementById(id);
  },
};

test("safeText stores hostile markup as inert text, never HTML", () => {
  const el = doc.createElement("span");
  let executed = false;
  globalThis.alert = () => {
    executed = true;
  };
  safeText(el, `<script>alert(1)</script><img src=x onerror="alert(2)">`);
  assert.equal(el.textContent, `<script>alert(1)</script><img src=x onerror="alert(2)">`);
  assert.equal(el.children.length, 0);
  assert.equal(executed, false);
});

test("createFieldRow renders label and masked value via text nodes", () => {
  const row = createFieldRow(doc, "身份证", "<script>x</script>310101", { masked: true });
  assert.equal(row.className, "field-row");
  const value = row.children[1];
  assert.equal(value.className, "masked");
  assert.match(value.textContent, /<script>/); // markup preserved as inert text
  assert.equal(value.children.length, 0);
});

test("capture and restore rebuild layout, scroll and focus", () => {
  const screen = doc.createElement("div");
  screen.id = "screenView";
  screen.scrollTop = 42;
  const card = doc.createElement("article");
  card.textContent = "原始屏幕内容";
  screen.appendChild(card);
  root.appendChild(screen);
  const button = doc.createElement("button");
  button.id = "applyBtn";
  root.appendChild(button);
  button.focus();

  const win = { scrollY: 88, scrollTo: () => {} };
  const saved = captureScreenState(win, doc, screen);
  assert.deepEqual(
    { scrollY: saved.scrollY, top: saved.viewScrollTop, focus: saved.focusedId },
    { scrollY: 88, top: 42, focus: "applyBtn" },
  );

  // Simulate the preview mutating the screen view and stealing focus.
  screen.innerHTML = "预览临时内容";
  screen.scrollTop = 0;
  doc.activeElement = null;

  restoreScreenState(win, doc, screen, saved);
  assert.match(screen.innerHTML, /原始屏幕内容/);
  assert.equal(screen.scrollTop, 42);
  assert.equal(doc.activeElement.id, "applyBtn");
});
