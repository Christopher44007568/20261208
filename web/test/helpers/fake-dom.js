// Minimal fake DOM for Node-based unit tests. It implements just enough of
// the element/document surface used by the lab modules, including a
// stylesheet with cssRules so the CQ detection probe can be exercised.

let nodeSeq = 0;

export class FakeElement {
  constructor(tagName, ownerDocument) {
    this.tagName = tagName.toUpperCase();
    this.ownerDocument = ownerDocument;
    this.id = "";
    this.className = "";
    this.children = [];
    this.attributes = new Map();
    this.dataset = {};
    this.style = new StyleBag();
    this._listeners = new Map();
    this._rect = { width: 0, height: 0, top: 0, left: 0 };
    this.nodeSeq = ++nodeSeq;
    this.classList = new ClassList(this);
  }

  setAttribute(name, value) {
    this.attributes.set(name, String(value));
    if (name.startsWith("data-")) {
      this.dataset[camelize(name.slice(5))] = String(value);
    }
  }

  getAttribute(name) {
    return this.attributes.has(name) ? this.attributes.get(name) : null;
  }

  removeAttribute(name) {
    this.attributes.delete(name);
    if (name.startsWith("data-")) {
      delete this.dataset[camelize(name.slice(5))];
    }
  }

  appendChild(child) {
    child.parentElement?.removeChild(child);
    child.parentElement = this;
    this.children.push(child);
    child.ownerDocument = this.ownerDocument;
    return child;
  }

  removeChildren() {
    for (const child of [...this.children]) {
      child.parentElement = null;
    }
    this.children = [];
  }

  removeChild(child) {
    const i = this.children.indexOf(child);
    if (i >= 0) {
      this.children.splice(i, 1);
      child.parentElement = null;
    }
  }

  remove() {
    this.parentElement?.removeChild(this);
  }

  set innerHTML(value) {
    if (value === "") {
      this.removeChildren();
    } else {
      this._innerHTML = value;
    }
  }

  get innerHTML() {
    return this._innerHTML ?? "";
  }

  addEventListener(type, fn) {
    if (!this._listeners.has(type)) {
      this._listeners.set(type, new Set());
    }
    this._listeners.get(type).add(fn);
  }

  click() {
    for (const fn of this._listeners.get("click") ?? []) {
      fn({ target: this });
    }
  }

  querySelector(selector) {
    const cls = selector.replace(/^\./, "");
    return this._find((el) => el.className.split(/\s+/).includes(cls));
  }

  _find(predicate) {
    for (const child of this.children) {
      if (predicate(child)) {
        return child;
      }
      const hit = child._find(predicate);
      if (hit) {
        return hit;
      }
    }
    return null;
  }

  setRect(width, height) {
    this._rect = { width, height, top: 0, left: 0 };
  }

  getBoundingClientRect() {
    return { ...this._rect };
  }
}

class StyleBag {
  constructor() {
    this._props = new Map();
  }
  setProperty(name, value) {
    this._props.set(name, String(value));
  }
  getPropertyValue(name) {
    return this._props.get(name) ?? "";
  }
  removeProperty(name) {
    this._props.delete(name);
  }
  set containerType(value) {
    this._props.set("container-type", value);
  }
  get containerType() {
    return this._props.get("container-type") ?? "";
  }
}

class ClassList {
  constructor(element) {
    this.element = element;
  }
  _tokens() {
    return this.element.className ? this.element.className.split(/\s+/).filter(Boolean) : [];
  }
  add(...tokens) {
    const current = new Set(this._tokens());
    for (const token of tokens) {
      current.add(token);
    }
    this.element.className = [...current].join(" ");
  }
  remove(...tokens) {
    const drop = new Set(tokens);
    this.element.className = this._tokens().filter((t) => !drop.has(t)).join(" ");
  }
  contains(token) {
    return this._tokens().includes(token);
  }
  get length() {
    return this._tokens().length;
  }
}

class FakeStyleSheet {
  constructor(ownerNode) {
    this.ownerNode = ownerNode;
    this.cssRules = [];
  }
  insertRule(text, index) {
    const rule = {
      type: text.startsWith("@container") ? 4 : 1,
      cssText: text,
    };
    this.cssRules.splice(index, 0, rule);
    return index;
  }
}

export class FakeDocument {
  constructor() {
    this.head = new FakeElement("head", this);
    this.body = new FakeElement("body", this);
    this._byId = new Map();
  }

  createElement(tagName) {
    const el = new FakeElement(tagName, this);
    if (tagName === "style") {
      el.sheet = new FakeStyleSheet(el);
      let text = "";
      Object.defineProperty(el, "textContent", {
        get: () => text,
        set: (v) => {
          text = v;
        },
      });
    }
    return el;
  }

  getElementById(id) {
    for (const el of [this.head, this.body]) {
      const hit = el._find((candidate) => candidate.id === id);
      if (hit) {
        return hit;
      }
    }
    return null;
  }
}

function camelize(kebab) {
  return kebab.replace(/-([a-z])/g, (_, c) => c.toUpperCase());
}

// createTestEnv builds an environment object the modules accept.
export function createTestEnv({ supportsCQ = true, resizeObserver = true } = {}) {
  const document = new FakeDocument();

  const CSS = {
    supports: (property, value) => {
      if (!supportsCQ) {
        return false;
      }
      if (property === "container-type" && value === "inline-size") {
        return true;
      }
      if (property === "container" && value === "inline-size") {
        return true;
      }
      return false;
    },
  };

  const env = {
    document,
    CSS,
    setTimeout: (fn) => {
      timers.add(fn);
      return fn;
    },
    clearTimeout: (fn) => timers.delete(fn),
    setInterval: () => 0,
    clearInterval: () => {},
    performance: { now: () => nowMs },
  };

  const timers = new Set();
  let nowMs = 1000;
  env.advanceTime = (ms) => {
    nowMs += ms;
  };

  if (resizeObserver) {
    const targets = new Map();
    env.ResizeObserver = class FakeResizeObserver {
      constructor(cb) {
        this.cb = cb;
      }
      observe(el) {
        targets.set(el, this);
      }
      unobserve(el) {
        targets.delete(el);
      }
      disconnect() {
        targets.clear();
      }
      // Test driver.
      static trigger(el, width, height) {
        const obs = targets.get(el);
        if (!obs) {
          throw new Error("element is not observed");
        }
        obs.cb([{ target: el, contentRect: { width, height } }]);
      }
      static observedCount() {
        return targets.size;
      }
    };
    env._roTargets = targets;
  }

  return env;
}
