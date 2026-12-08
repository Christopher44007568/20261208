// 降级加载器核心：与 DOM/平台 API 解耦，通过 env 注入，便于在 Node 中测试。

export const STATE = Object.freeze({
  IDLE: 'idle', // 尚未开始加载，页面只保留静态内容
  LOADING: 'loading', // 已预留自定义元素名称，正在拉取记录与模块
  UPGRADED: 'upgraded', // 升级成功
  DEGRADED: 'degraded', // 已确认降级，静态内容继续可用
  DUPLICATE: 'duplicate', // 名称已被其他定义占用，仅记录诊断
  CANCELED: 'canceled', // 当前页面生命周期内被取消
  SKIPPED: 'skipped', // 重放旧数据时跳过
});

// 终态仅指不可被旧请求覆盖的“已确认结果”；降级/重复仍允许用户显式重试。
const CONFIRMED_STATES = new Set([STATE.UPGRADED, STATE.DEGRADED, STATE.DUPLICATE]);

export class DegradationLoader {
  // env 需提供: customElements, document, fetch, now, visibilityState,
  // addVisibilityChange(fn), setTimeout/clearTimeout (可选)
  constructor(env) {
    if (!env || !env.customElements || !env.document || typeof env.fetch !== 'function') {
      throw new TypeError('DegradationLoader requires an env with customElements, document and fetch');
    }
    this.env = env;
    this.entries = new Map(); // tag -> 加载条目
    this.generation = 0; // 全局代次，每次尝试递增
    this.archive = []; // 过期结果留档
    this.listeners = new Set();
  }

  on(fn) {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  emit(event) {
    for (const fn of this.listeners) {
      try {
        fn(event);
      } catch {
        // 监听器异常不影响加载器状态机
      }
    }
  }

  now() {
    return typeof this.env.now === 'function' ? this.env.now() : Date.now();
  }

  status(tag) {
    return this.entries.get(tag)?.state ?? STATE.IDLE;
  }

  // 注册一个待加载的自定义元素。返回加载条目，调用方可 await 其 settledPromise。
  register({ tag, bizKey, recordUrl, moduleUrl }) {
    if (!tag || !bizKey || !recordUrl || !moduleUrl) {
      throw new TypeError('register requires tag, bizKey, recordUrl and moduleUrl');
    }

    const existing = this.entries.get(tag);
    if (existing) {
      // 加载器内部的重复注册：进入诊断，不重启进行中的加载。
      this.#diagnose(existing, 'duplicate-register', `tag ${tag} 被重复注册，忽略后续请求`);
      this.emit({ type: 'diagnostic', tag, code: 'duplicate-register' });
      return existing;
    }

    // 平台层面名称已被其他定义占用：重复注册进入诊断，保留静态内容。
    if (this.env.customElements.get(tag)) {
      const conflict = this.#createEntry({ tag, bizKey, recordUrl, moduleUrl });
      conflict.state = STATE.DUPLICATE;
      conflict.error = `custom element ${tag} 已被其他定义注册`;
      conflict.updatedAt = this.now();
      this.#journal(conflict, 'duplicate', conflict.error);
      this.entries.set(tag, conflict);
      this.emit({ type: 'diagnostic', tag, code: 'duplicate-platform', state: conflict.state });
      return conflict;
    }

    const entry = this.#createEntry({ tag, bizKey, recordUrl, moduleUrl });
    this.entries.set(tag, entry);
    this.#attemptLoad(entry, { reason: 'initial' });
    return entry;
  }

  #createEntry({ tag, bizKey, recordUrl, moduleUrl }) {
    return {
      tag,
      bizKey,
      recordUrl,
      moduleUrl,
      state: STATE.IDLE,
      generation: 0,
      attempts: 0,
      record: null,
      error: null,
      note: null,
      reserved: false,
      pendingAbort: null,
      definedClass: null,
      settledPromise: null,
      settlers: null,
      journal: [],
      updatedAt: this.now(),
    };
  }

  #journal(entry, event, detail = null) {
    entry.journal.push({ at: this.now(), event, detail });
  }

  #diagnose(entry, code, message) {
    this.#journal(entry, 'diagnostic', { code, message });
  }

  // 内部执行一次加载尝试。每次尝试都会获得新代次，旧请求的结果只能进留档。
  #attemptLoad(entry, { reason }) {
    if (entry.state === STATE.UPGRADED) {
      this.#diagnose(entry, 'attempt-ignored', `条目已处于终态 ${entry.state}，拒绝重新加载`);
      return entry.settledPromise;
    }

    // 取消上一轮仍在飞行的请求；它的迟到结果不会覆盖当前状态。
    if (entry.pendingAbort) {
      entry.pendingAbort.abort();
      entry.pendingAbort = null;
    }

    const gen = ++this.generation;
    entry.generation = gen;
    entry.attempts += 1;
    entry.state = STATE.LOADING;
    entry.error = null;
    entry.reserved = true; // 加载器层面预留名称，失败时必须清理
    entry.updatedAt = this.now();
    entry.settledPromise = new Promise((resolve) => {
      entry.settlers ||= new Map();
      entry.settlers.set(gen, resolve);
    });
    this.#journal(entry, 'attempt-start', { generation: gen, reason });
    this.emit({ type: 'state', tag: entry.tag, state: entry.state, generation: gen });

    const focusSnapshot = this.#captureFocus();
    const controller = new AbortController();
    entry.pendingAbort = controller;

    this.#runPipeline(entry, gen, controller.signal, focusSnapshot, reason).catch((error) => {
      this.#handleFailure(entry, gen, error, 'pipeline');
    });
    return entry.settledPromise;
  }

  #settle(entry, gen, result) {
    const resolve = entry.settlers?.get(gen);
    if (resolve) {
      entry.settlers.delete(gen);
      resolve(result);
    }
  }

  #captureFocus() {
    const doc = this.env.document;
    const active = doc.activeElement;
    if (!active || active === doc.body || active.tagName === 'BODY') {
      return null;
    }
    return {
      tag: active.tagName?.toLowerCase?.() ?? null,
      id: active.id || null,
      name: active.getAttribute?.('name') ?? null,
      value: 'value' in active ? active.value : null,
      selectionStart: active.selectionStart ?? null,
      selectionEnd: active.selectionEnd ?? null,
    };
  }

  #restoreFocus(snapshot) {
    if (!snapshot) {
      return;
    }
    const doc = this.env.document;
    const candidates = [];
    if (snapshot.id) {
      candidates.push(doc.getElementById?.(snapshot.id));
    }
    if (snapshot.name) {
      candidates.push(doc.querySelector?.(`[name="${snapshot.name}"]`));
    }
    const target = candidates.find((node) => node && typeof node.focus === 'function');
    if (!target) {
      return;
    }
    if (snapshot.value !== null && 'value' in target && target.value !== snapshot.value) {
      target.value = snapshot.value; // 升级渲染后恢复用户已输入内容
    }
    target.focus();
    if (snapshot.selectionStart !== null && typeof target.setSelectionRange === 'function') {
      target.setSelectionRange(snapshot.selectionStart, snapshot.selectionEnd);
    }
  }

  async #runPipeline(entry, gen, signal, focusSnapshot, reason) {
    const record = await this.#fetchRecord(entry, gen, signal);
    if (!this.#isCurrent(entry, gen)) {
      this.#archiveResult(entry, gen, 'record-stale', '记录返回时代次已过期');
      this.#settle(entry, gen, { state: entry.state, stale: true });
      return;
    }
    entry.record = record;

    const mod = await this.#importModule(entry, gen, signal);
    if (!this.#isCurrent(entry, gen)) {
      this.#archiveResult(entry, gen, 'module-stale', '模块返回时代次已过期');
      this.#settle(entry, gen, { state: entry.state, stale: true });
      return;
    }

    // 平台重复定义检查：升级前再次确认名称未被第三方占用。
    if (this.env.customElements.get(entry.tag)) {
      this.#handleDuplicate(entry, gen, `平台定义冲突：${entry.tag} 已存在`);
      return;
    }

    const ElementClass = this.#buildElementClass(entry, mod, record);
    try {
      this.env.customElements.define(entry.tag, ElementClass);
    } catch (error) {
      this.#handleDuplicate(entry, gen, error?.message ?? String(error));
      return;
    }
    entry.definedClass = ElementClass;

    // 已挂载实例不强制替换：由平台就地升级现有 DOM 节点。
    const upgraded = this.env.customElements.upgrade
      ? this.env.customElements.upgrade(this.env.document)
      : undefined;
    this.#journal(entry, 'defined', { generation: gen, upgradedNodes: upgraded ?? 'n/a' });

    if (!this.#isCurrent(entry, gen)) {
      // 定义已经注册但结果过期：登记留档，状态由更新的尝试负责。
      this.#archiveResult(entry, gen, 'upgraded-stale', reason);
      this.#settle(entry, gen, { state: entry.state, stale: true });
      return;
    }

    entry.state = STATE.UPGRADED;
    entry.reserved = false;
    entry.error = null;
    entry.updatedAt = this.now();
    this.#journal(entry, 'upgraded', { generation: gen, bizKey: entry.bizKey });
    this.#restoreFocus(focusSnapshot);
    this.emit({ type: 'upgraded', tag: entry.tag, generation: gen, record });
    this.#settle(entry, gen, { state: STATE.UPGRADED, record });
  }

  async #fetchRecord(entry, gen, signal) {
    const url = `${entry.recordUrl}${entry.recordUrl.includes('?') ? '&' : '?'}bizKey=${encodeURIComponent(entry.bizKey)}`;
    const res = await this.env.fetch(url, { signal, headers: { Accept: 'application/json' } });
    if (!res.ok) {
      const error = new Error(`记录服务返回 ${res.status}`);
      error.status = res.status;
      throw error;
    }
    return res.json();
  }

  async #importModule(entry, gen, signal) {
    if (signal.aborted) {
      const error = new Error('模块导入前请求已取消');
      error.name = 'AbortError';
      throw error;
    }
    const importFn = this.env.importModule ?? ((href) => import(/* @vite-ignore */ href));
    return importFn(entry.moduleUrl, { signal });
  }

  #isCurrent(entry, gen) {
    return entry.generation === gen && entry.state === STATE.LOADING;
  }

  #buildElementClass(entry, mod, record) {
    const render = mod.default ?? mod.render;
    const baseClass = this.env.HTMLElement;
    return class extends baseClass {
      connectedCallback() {
        this.dataset.upgraded = 'true';
        this.dataset.bizKey = entry.bizKey;
        if (typeof render === 'function') {
          render(this, record);
        }
      }
    };
  }

  // 升级/加载失败：保留静态内容，清理未完成的预留定义。
  #handleFailure(entry, gen, error, phase) {
    if (error?.name === 'AbortError') {
      this.#archiveResult(entry, gen, 'aborted', phase);
      this.#settle(entry, gen, { state: entry.state, aborted: true });
      return;
    }
    if (!this.#isCurrent(entry, gen)) {
      this.#archiveResult(entry, gen, 'failed-stale', error?.message ?? String(error));
      this.#settle(entry, gen, { state: entry.state, stale: true });
      return;
    }

    this.#cleanupReservation(entry);
    entry.state = STATE.DEGRADED;
    entry.error = error?.message ?? String(error);
    entry.updatedAt = this.now();
    this.#journal(entry, 'degraded', { phase, error: entry.error });
    this.emit({ type: 'degraded', tag: entry.tag, generation: gen, error: entry.error });
    this.#settle(entry, gen, { state: STATE.DEGRADED, error: entry.error });
  }

  #handleDuplicate(entry, gen, message) {
    this.#cleanupReservation(entry);
    entry.state = STATE.DUPLICATE;
    entry.error = message;
    entry.updatedAt = this.now();
    this.#journal(entry, 'duplicate', message);
    this.emit({ type: 'diagnostic', tag: entry.tag, code: 'duplicate-late', generation: gen });
    this.#settle(entry, gen, { state: STATE.DUPLICATE, error: message });
  }

  // 清理加载器预留但未成功升级的定义，保证用户重试时名称可用。
  #cleanupReservation(entry) {
    if (!entry.reserved) {
      return;
    }
    const defined = this.env.customElements.get(entry.tag);
    if (defined && defined === entry.definedClass && entry.state !== STATE.UPGRADED) {
      // 标准 API 不支持反注册；测试环境可提供 undefine，真实浏览器仅记录诊断。
      if (typeof this.env.customElements.undefine === 'function') {
        this.env.customElements.undefine(entry.tag);
        entry.definedClass = null;
        this.#journal(entry, 'reservation-cleaned', '已移除未完成定义');
      } else {
        this.#diagnose(entry, 'reservation-retained', '浏览器不支持反注册，名称保留但加载器标记为可重试');
      }
    }
    entry.reserved = false;
  }

  #archiveResult(entry, gen, reason, detail = null) {
    this.archive.push({
      at: this.now(),
      tag: entry.tag,
      bizKey: entry.bizKey,
      generation: gen,
      reason,
      detail: detail ?? null,
      activeGeneration: entry.generation,
      activeState: entry.state,
    });
    this.#journal(entry, 'archived', { generation: gen, reason });
    this.emit({ type: 'archived', tag: entry.tag, generation: gen, reason });
  }

  // 用户重试：清理失败定义后重新尝试，不重建页面 DOM 状态。
  retry(tag) {
    const entry = this.entries.get(tag);
    if (!entry) {
      return Promise.reject(new Error(`未知标签 ${tag}`));
    }
    if (entry.state === STATE.UPGRADED) {
      this.#diagnose(entry, 'retry-ignored', '已成功升级，无需重试');
      return entry.settledPromise;
    }
    this.#cleanupReservation(entry);
    this.#journal(entry, 'retry', { from: entry.state });
    return this.#attemptLoad(entry, { reason: 'user-retry' });
  }

  // 取消进行中的加载；已确认的升级/降级结果不受影响。
  cancel(tag) {
    const entry = this.entries.get(tag);
    if (!entry) {
      return;
    }
    if (entry.state !== STATE.LOADING) {
      this.#diagnose(entry, 'cancel-ignored', `状态 ${entry.state} 不可取消`);
      return;
    }
    entry.pendingAbort?.abort();
    entry.pendingAbort = null;
    entry.state = STATE.CANCELED;
    entry.updatedAt = this.now();
    this.#cleanupReservation(entry);
    this.#journal(entry, 'canceled', '用户取消加载');
    this.emit({ type: 'canceled', tag: entry.tag, generation: entry.generation });
  }

  // 页面恢复可见后盘点在途请求：迟到/过期结果仅留档，确认结果不被旧请求替换。
  handleVisible() {
    for (const entry of this.entries.values()) {
      const state = entry.state;
      if (CONFIRMED_STATES.has(state) || state === STATE.CANCELED) {
        this.#journal(entry, 'visibility-checked', { state, note: '结果已确认，旧请求不得替换' });
        continue;
      }
      if (state === STATE.LOADING && entry.pendingAbort?.signal.aborted) {
        // 隐藏期间请求已被中止，恢复后给出明确留档，等待用户重试。
        this.#archiveResult(entry, entry.generation, 'aborted-during-hidden', '页面隐藏期间请求中止');
        entry.state = STATE.DEGRADED;
        entry.error = '页面隐藏期间请求中止，可重试';
        entry.updatedAt = this.now();
        this.#journal(entry, 'degraded', entry.error);
        this.emit({ type: 'degraded', tag: entry.tag, error: entry.error });
      } else {
        this.#journal(entry, 'visibility-checked', { state, note: '加载继续，代次校验仍然有效' });
      }
    }
    this.emit({ type: 'visibility-swept' });
  }

  listEntries() {
    return [...this.entries.values()].map((entry) => this.#serializeEntry(entry));
  }

  // 导入或重放降级加载器的旧数据。取消/跳过对象必须留下说明。
  importSnapshot(snapshot) {
    const summary = { imported: 0, canceled: 0, skipped: 0, notes: [] };
    if (!snapshot || !Array.isArray(snapshot.entries)) {
      throw new TypeError('快照格式无效：缺少 entries 数组');
    }

    for (const raw of snapshot.entries) {
      const note = this.#replayEntry(raw);
      if (note.kind === 'imported') {
        summary.imported += 1;
      } else if (note.kind === STATE.CANCELED) {
        summary.canceled += 1;
      } else {
        summary.skipped += 1;
      }
      summary.notes.push(note);
    }

    if (Array.isArray(snapshot.archive)) {
      for (const item of snapshot.archive) {
        this.archive.push({ ...item, replayedFrom: snapshot.exportedAt ?? null });
      }
    }

    this.emit({ type: 'snapshot-imported', summary });
    return summary;
  }

  #replayEntry(raw) {
    const tag = raw.tag;
    const current = this.entries.get(tag);

    if (raw.state === STATE.CANCELED) {
      const note = `重放取消对象 ${tag}：不恢复加载，仅保留取消说明（原代次 ${raw.generation ?? 'n/a'}）`;
      if (current) {
        current.note = note;
        this.#journal(current, 'replay-canceled', note);
      } else {
        const placeholder = this.#createEntry({
          tag,
          bizKey: raw.bizKey,
          recordUrl: raw.recordUrl ?? '',
          moduleUrl: raw.moduleUrl ?? '',
        });
        placeholder.state = STATE.CANCELED;
        placeholder.note = note;
        placeholder.journal = Array.isArray(raw.journal) ? raw.journal.map((item) => ({ ...item })) : [];
        this.#journal(placeholder, 'replay-canceled', note);
        this.entries.set(tag, placeholder);
      }
      return { kind: STATE.CANCELED, tag, note };
    }

    if (raw.state === STATE.SKIPPED) {
      const note = `重放跳过对象 ${tag}：当时被跳过，不触发加载（原因：${raw.note ?? '未记录'}）`;
      if (current) {
        current.note = note;
        this.#journal(current, 'replay-skipped', note);
      } else {
        const placeholder = this.#createEntry({
          tag,
          bizKey: raw.bizKey,
          recordUrl: raw.recordUrl ?? '',
          moduleUrl: raw.moduleUrl ?? '',
        });
        placeholder.state = STATE.SKIPPED;
        placeholder.note = note;
        placeholder.journal = Array.isArray(raw.journal) ? raw.journal.map((item) => ({ ...item })) : [];
        this.#journal(placeholder, 'replay-skipped', note);
        this.entries.set(tag, placeholder);
      }
      return { kind: STATE.SKIPPED, tag, note };
    }

    if (current && CONFIRMED_STATES.has(current.state)) {
      const note = `重放对象 ${tag}：当前已是 ${current.state} 终态，旧数据跳过，不覆盖现状态`;
      current.note = note;
      this.#journal(current, 'replay-skipped-terminal', note);
      return { kind: STATE.SKIPPED, tag, note };
    }

    const entry = this.#createEntry({
      tag,
      bizKey: raw.bizKey,
      recordUrl: raw.recordUrl ?? '',
      moduleUrl: raw.moduleUrl ?? '',
    });
    entry.state = raw.state ?? STATE.IDLE;
    entry.generation = raw.generation ?? 0;
    entry.attempts = raw.attempts ?? 0;
    entry.record = raw.record ?? null;
    entry.error = raw.error ?? null;
    entry.journal = Array.isArray(raw.journal) ? raw.journal.map((item) => ({ ...item })) : [];
    entry.updatedAt = this.now();
    entry.note = `重放导入：原状态 ${entry.state}，来自旧快照，不自动发起网络请求`;
    this.entries.set(tag, entry);
    this.#journal(entry, 'replay-imported', entry.note);
    return { kind: 'imported', tag, note: entry.note };
  }

  snapshot() {
    return {
      version: 1,
      exportedAt: new Date(this.now()).toISOString(),
      entries: [...this.entries.values()].map((entry) => this.#serializeEntry(entry)),
      archive: this.archive.map((item) => ({ ...item })),
    };
  }

  #serializeEntry(entry) {
    return {
      tag: entry.tag,
      bizKey: entry.bizKey,
      recordUrl: entry.recordUrl,
      moduleUrl: entry.moduleUrl,
      state: entry.state,
      generation: entry.generation,
      attempts: entry.attempts,
      record: entry.record ?? null,
      error: entry.error ?? null,
      note: entry.note ?? null,
      journal: entry.journal.map((item) => ({ ...item })),
      updatedAt: entry.updatedAt,
    };
  }
}
