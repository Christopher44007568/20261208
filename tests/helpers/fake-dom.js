// 最小假 DOM / 假 customElements 环境，仅实现加载器依赖的接口。

export class FakeElement {
  constructor(tagName) {
    this.tagName = tagName.toUpperCase();
    this.children = [];
    this.attributes = new Map();
    this.dataset = {};
    this.classList = { add: (name) => (this._classes ||= new Set()).add(name) };
    this.value = '';
    this.id = '';
    this._focused = false;
    this.selectionStart = null;
    this.selectionEnd = null;
  }

  getAttribute(name) {
    return this.attributes.get(name) ?? null;
  }

  get name() {
    return this.attributes.get('name') ?? '';
  }

  setAttribute(name, value) {
    this.attributes.set(name, String(value));
  }

  focus() {
    this._focused = true;
    this.ownerDocument.activeElement = this;
  }

  setSelectionRange(start, end) {
    this.selectionStart = start;
    this.selectionEnd = end;
  }

  querySelector() {
    return null;
  }
}

export class FakeHTMLElement {}

export function createFakeDocument() {
  const body = new FakeElement('body');
  const byId = new Map();
  const doc = {
    body,
    activeElement: body,
    getElementById: (id) => byId.get(id) ?? null,
    querySelector: () => null,
    _byId: byId,
  };
  body.ownerDocument = doc;
  return doc;
}

export function createFakeCustomElements() {
  const registry = new Map();
  return {
    define(tag, ctor) {
      if (registry.has(tag)) {
        throw new Error(`the name "${tag}" has already been used with this registry`);
      }
      registry.set(tag, ctor);
    },
    get(tag) {
      return registry.get(tag);
    },
    undefine(tag) {
      registry.delete(tag);
    },
    upgrade() {
      return registry.size;
    },
    _registry: registry,
  };
}

// 可控的 fetch：按 URL 子串匹配响应。
export function createFakeFetch(routes) {
  return async (url, init = {}) => {
    if (init.signal?.aborted) {
      const error = new Error('aborted');
      error.name = 'AbortError';
      throw error;
    }
    const route = routes.find((item) => url.includes(item.match));
    if (!route) {
      return { ok: false, status: 404, json: async () => ({ error: 'no route' }) };
    }
    if (route.delayMs) {
      await new Promise((resolve, reject) => {
        const timer = setTimeout(resolve, route.delayMs);
        init.signal?.addEventListener('abort', () => {
          clearTimeout(timer);
          const error = new Error('aborted');
          error.name = 'AbortError';
          reject(error);
        });
      });
    }
    if (init.signal?.aborted) {
      const error = new Error('aborted');
      error.name = 'AbortError';
      throw error;
    }
    if (route.status) {
      return { ok: false, status: route.status, json: async () => ({ error: 'fault' }) };
    }
    return { ok: true, status: 200, json: async () => ({ ...route.body, bizKey: route.body.bizKey ?? 'cust-1001' }) };
  };
}

export function createEnv({ fetch, customElements, document: doc }) {
  let time = 1_700_000_000_000;
  const env = {
    fetch,
    customElements: customElements ?? createFakeCustomElements(),
    document: doc ?? createFakeDocument(),
    HTMLElement: FakeHTMLElement,
    now: () => time,
    advance: (ms) => {
      time += ms;
    },
    importModule: async () => {
      throw new Error('importModule not configured');
    },
  };
  return env;
}

export const flush = (ms = 5) => new Promise((resolve) => setTimeout(resolve, ms));
