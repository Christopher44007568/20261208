import { RejectionPolicy } from './policy.js';
import {
  Direction,
  HOST_SOURCE,
  MessageType,
  PLUGIN_SOURCE,
  PROTOCOL_VERSION,
  RequestStatus,
  createId,
  normalizeFormats,
  policyKey,
} from './protocol.js';

export class NegotiatorCore {
  constructor(options = {}) {
    this.hostSessionId = options.hostSessionId || createId('host');
    this.idFactory = options.idFactory || createId;
    this.api = options.api || null;
    this.postToPluginFn = options.postToPlugin || null;
    this.policy = options.policy || new RejectionPolicy();
    this.now = options.now || (() => new Date());
    this.hostOrigin = options.hostOrigin || (globalThis.location?.origin || '');

    this.plugins = new Map();
    this.regions = new Map();
    this.requests = new Map();
    this.queue = [];
    this.currentId = null;
    this.listeners = new Map();
  }

  on(type, listener) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type).add(listener);
    return () => this.listeners.get(type)?.delete(listener);
  }

  emit(type, detail) {
    for (const listener of this.listeners.get(type) || []) {
      try {
        listener(detail);
      } catch (error) {
        console.error(`[clipboard-negotiator] listener ${type} failed`, error);
      }
    }
  }

  emitChange(state) {
    this.emit('change', this.snapshot());
    if (state) this.emit('request-change', state);
  }

  snapshot() {
    return {
      hostSessionId: this.hostSessionId,
      currentId: this.currentId,
      queue: [...this.queue],
      requests: [...this.requests.values()].map((request) => ({ ...request })),
      plugins: this.pluginList(),
      denials: this.policy.list(),
    };
  }

  pluginList() {
    return [...this.plugins.values()].map((plugin) => ({
      instanceId: plugin.instanceId,
      region: { ...plugin.region },
      connectedAt: plugin.connectedAt,
    }));
  }

  normalizeRegion(value, fallbackId) {
    if (!value || typeof value !== 'object') return null;
    const id = String(value.id || fallbackId || '').trim();
    const label = String(value.label || id).trim();
    if (!id) return null;
    const kind = value.kind === 'clipboard' || id === 'system-clipboard' ? 'clipboard' : 'frame';
    return {
      id,
      label,
      origin: String(value.origin || this.hostOrigin || '').trim(),
      kind,
    };
  }

  registerPlugin(message, sourceWindow, origin = '') {
    const instanceId = String(message?.pluginInstanceId || '').trim();
    const region = this.normalizeRegion(message?.region);
    if (!instanceId || !region) {
      throw new Error('plugin hello requires pluginInstanceId and region');
    }
    const previousInstanceId = this.regions.get(region.id);
    if (previousInstanceId && previousInstanceId !== instanceId) {
      this.destroyPlugin({ instanceId: previousInstanceId, reason: 'region slot rebuilt with a new plugin instance' });
    }

    const plugin = {
      instanceId,
      region,
      sourceWindow,
      origin: origin || region.origin || this.hostOrigin,
      connectedAt: this.now().toISOString(),
    };
    this.plugins.set(instanceId, plugin);
    this.regions.set(region.id, instanceId);

    this.postToPlugin(plugin, {
      source: HOST_SOURCE,
      protocol: PROTOCOL_VERSION,
      type: MessageType.HOST_HELLO_ACK,
      hostSessionId: this.hostSessionId,
      pluginInstanceId: instanceId,
      region,
    });
    this.emit('plugins-changed', this.pluginList());
    this.emitChange();
    return plugin;
  }

  findPluginByWindow(sourceWindow) {
    if (!sourceWindow) return null;
    return [...this.plugins.values()].find((plugin) => plugin.sourceWindow === sourceWindow) || null;
  }

  handleMessage(message, sourceWindow, origin = '') {
    if (!message || typeof message !== 'object' || message.source !== PLUGIN_SOURCE) {
      return false;
    }
    switch (message.type) {
      case MessageType.PLUGIN_HELLO:
        this.registerPlugin(message, sourceWindow, origin);
        return true;
      case MessageType.PLUGIN_REQUEST: {
        const plugin = this.findPluginByWindow(sourceWindow);
        if (!plugin) return false;
        this.submitPluginRequest(message, plugin);
        return true;
      }
      case MessageType.PLUGIN_CANCEL: {
        const plugin = this.findPluginByWindow(sourceWindow);
        if (!plugin) return false;
        const request = this.requests.get(String(message.requestId || ''));
        if (request && request.pluginInstanceId === plugin.instanceId) {
          this.cancel(request.id, 'plugin requested cancellation');
        }
        return true;
      }
      case MessageType.PLUGIN_DESTROY: {
        const plugin = this.findPluginByWindow(sourceWindow);
        if (plugin) this.destroyPlugin({ instanceId: plugin.instanceId, reason: 'plugin sent destroy message' });
        return true;
      }
      default:
        return false;
    }
  }

  postToPlugin(plugin, message) {
    if (this.postToPluginFn) {
      this.postToPluginFn(plugin, message);
      return;
    }
    if (plugin?.sourceWindow?.postMessage) {
      plugin.sourceWindow.postMessage(message, plugin.origin || this.hostOrigin || '*');
    }
  }

  sendToPlugin(plugin, type, payload = {}) {
    if (!plugin) return;
    this.postToPlugin(plugin, {
      ...payload,
      source: HOST_SOURCE,
      protocol: PROTOCOL_VERSION,
      type,
      at: payload.at || this.now().toISOString(),
    });
  }

  currentConsent() {
    return this.currentId ? this.requests.get(this.currentId) || null : null;
  }

  listByStatus(status) {
    return [...this.requests.values()].filter((request) => request.status === status);
  }

  removeFromQueue(id) {
    const index = this.queue.indexOf(id);
    if (index >= 0) this.queue.splice(index, 1);
  }

  pumpQueue() {
    if (this.currentId) return;
    while (this.queue.length > 0) {
      const id = this.queue.shift();
      const request = this.requests.get(id);
      if (!request || request.status === RequestStatus.CANCELED || request.status === RequestStatus.DENIED) {
        continue;
      }
      this.currentId = id;
      request.status = RequestStatus.AWAITING_CONSENT;
      request.updatedAt = this.now().toISOString();
      this.emit('consent-changed', request);
      this.emitChange(request);
      return;
    }
    this.emit('consent-changed', null);
  }

  buildRequest(raw, sourceRegion, pluginInstanceId) {
    const input = raw || {};
    const formatResult = normalizeFormats(input.formats);
    if (formatResult.error) throw new Error(formatResult.error);
    const formats = formatResult.formats;

    const source = this.normalizeRegion(sourceRegion) || {
      id: 'unknown-source', label: '未知来源区域', origin: this.hostOrigin, kind: 'frame',
    };
    const target = this.normalizeRegion(input.target) || {
      id: 'system-clipboard', label: '系统剪贴板', origin: this.hostOrigin, kind: 'clipboard',
    };
    const direction = input.direction === Direction.READ ? Direction.READ : Direction.COPY;
    const items = [];
    if (direction === Direction.COPY) {
      for (const item of input.items || []) {
        const format = normalizeFormatSafe(item?.format);
        if (!format || !formats.includes(format)) {
          throw new Error(`复制数据格式未绑定到请求：${item?.format}`);
        }
        items.push({ format, data: String(item.data ?? ''), encoding: item.encoding || 'text' });
      }
      if (items.length === 0) throw new Error('复制请求必须包含至少一个已声明格式的数据项');
    }

    const now = this.now().toISOString();
    const id = String(input.requestId || this.idFactory('req'));
    return {
      id,
      hostSessionId: this.hostSessionId,
      pluginInstanceId: String(pluginInstanceId || 'host-console'),
      source,
      target,
      direction,
      formats,
      policyKey: policyKey({ source, target, direction, formats }),
      classKey: input.classKey || '',
      automatic: Boolean(input.automatic),
      items,
      status: RequestStatus.CREATED,
      createdAt: now,
      updatedAt: now,
      events: [{ at: now, type: 'received', message: 'host bound source, target, format set, and request identity' }],
      remote: null,
      createPromise: null,
      error: null,
      denial: null,
      settled: false,
      pollInFlight: false,
    };
  }

  submitPluginRequest(message, plugin) {
    const state = this.buildRequest(message.request || {}, plugin.region, plugin.instanceId);
    return this.ingestRequest(state, plugin);
  }

  submitLocalRequest(input) {
    const virtualPlugin = {
      instanceId: 'host-console',
      region: this.normalizeRegion(input.source) || { id: 'host-console', label: '宿主演练台', kind: 'frame' },
      sourceWindow: null,
      origin: this.hostOrigin,
    };
    const state = this.buildRequest(input, virtualPlugin.region, virtualPlugin.instanceId);
    return this.ingestRequest(state, virtualPlugin);
  }

  ingestRequest(state, plugin) {
    const existing = this.requests.get(state.id);
    if (existing) return existing;
    this.requests.set(state.id, state);

    const denial = this.policy.findDenial(state);
    if (denial) {
      state.status = RequestStatus.DENIED;
      state.settled = true;
      state.denial = denial;
      state.reason = 'same-class-rejected';
      state.updatedAt = this.now().toISOString();
      state.events.push({ at: state.updatedAt, type: 'policy_suppressed', message: 'same source/target/format class was rejected in this host session' });
      this.emitChange(state);
      this.sendToPlugin(plugin, MessageType.HOST_RESULT, {
        requestId: state.id,
        decision: 'denied',
        status: RequestStatus.DENIED,
        reason: 'same-class-rejected',
        denial,
      });
      void this.recordRemoteDecision(state, 'deny', 'same-class rejection policy');
      return state;
    }

    this.queue.push(state.id);
    state.events.push({ at: this.now().toISOString(), type: 'queued', message: 'waiting for user consent' });
    this.emitChange(state);
    this.pumpQueue();
    void this.syncCreate(state);
    return state;
  }

  pluginForState(state) {
    return this.plugins.get(state.pluginInstanceId) || null;
  }

  approve(id) {
    const state = this.requests.get(String(id));
    if (!state) return null;
    if (state.status !== RequestStatus.AWAITING_CONSENT && state.status !== RequestStatus.CREATED) {
      return state;
    }
    this.removeFromQueue(state.id);
    if (this.currentId === state.id) {
      this.currentId = null;
      this.pumpQueue();
    }
    state.status = RequestStatus.APPROVED;
    state.decision = 'approved';
    state.decidedAt = this.now().toISOString();
    state.updatedAt = state.decidedAt;
    state.events.push({ at: state.decidedAt, type: 'approved', message: 'user confirmed this exact request identity and format binding' });
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_CONSENT, {
      requestId: state.id,
      decision: 'approved',
    });
    void this.executeApproved(state);
    return state;
  }

  reject(id, reason = 'user rejected clipboard negotiation') {
    const state = this.requests.get(String(id));
    if (!state) return null;
    if (state.status !== RequestStatus.AWAITING_CONSENT && state.status !== RequestStatus.CREATED) {
      return state;
    }
    const entry = this.policy.reject(state, reason);
    state.status = RequestStatus.DENIED;
    state.settled = true;
    state.decision = 'denied';
    state.reason = reason;
    state.denial = entry;
    state.decidedAt = this.now().toISOString();
    state.updatedAt = state.decidedAt;
    state.events.push({ at: state.decidedAt, type: 'denied', message: reason });
    this.removeFromQueue(state.id);
    if (this.currentId === state.id) {
      this.currentId = null;
      this.pumpQueue();
    }
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
      requestId: state.id,
      decision: 'denied',
      status: RequestStatus.DENIED,
      reason,
      denial: entry,
    });
    void this.recordRemoteDecision(state, 'deny', reason);
    return state;
  }

  cancel(id, reason = 'request canceled') {
    const state = this.requests.get(String(id));
    if (!state) return null;
    if ([
      RequestStatus.SUCCEEDED,
      RequestStatus.FAILED,
      RequestStatus.CANCELED,
      RequestStatus.DENIED,
    ].includes(state.status)) {
      return state;
    }
    state.status = RequestStatus.CANCELED;
    state.settled = true;
    state.cancelRequested = true;
    state.reason = reason;
    state.updatedAt = this.now().toISOString();
    state.events.push({ at: state.updatedAt, type: 'canceled', message: reason });
    this.removeFromQueue(state.id);
    if (this.currentId === state.id) {
      this.currentId = null;
      this.pumpQueue();
    }
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_REVOKE, {
      requestId: state.id,
      reason,
    });
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
      requestId: state.id,
      decision: 'canceled',
      status: RequestStatus.CANCELED,
      reason,
    });
    void this.recordRemoteDecision(state, 'cancel', reason);
    return state;
  }

  destroyPlugin({ instanceId = '', regionId = '', reason = 'plugin instance destroyed' } = {}) {
    let plugin = instanceId ? this.plugins.get(String(instanceId)) : null;
    if (!plugin && regionId) {
      const currentInstanceId = this.regions.get(String(regionId));
      plugin = currentInstanceId ? this.plugins.get(currentInstanceId) : null;
    }
    if (!plugin) return null;

    const affected = [...this.requests.values()].filter((request) => {
      const unfinished = ![RequestStatus.SUCCEEDED, RequestStatus.FAILED, RequestStatus.CANCELED, RequestStatus.DENIED].includes(request.status);
      return unfinished && (
        request.pluginInstanceId === plugin.instanceId ||
        request.target.id === plugin.region.id
      );
    });
    for (const request of affected) {
      this.cancel(request.id, reason);
    }

    this.plugins.delete(plugin.instanceId);
    if (this.regions.get(plugin.region.id) === plugin.instanceId) {
      this.regions.delete(plugin.region.id);
    }
    this.emit('plugin-destroyed', { plugin, canceledRequestIds: affected.map((request) => request.id) });
    this.emit('plugins-changed', this.pluginList());
    this.emitChange();
    return { plugin, canceledRequestIds: affected.map((request) => request.id) };
  }

  clearRejectionPolicy(key) {
    const removed = this.policy.clear(key);
    this.emitChange();
    return removed;
  }

  resetSession() {
    this.hostSessionId = this.idFactory('host');
    this.plugins.clear();
    this.regions.clear();
    this.requests.clear();
    this.queue = [];
    this.currentId = null;
    this.policy.clear();
    this.emitChange();
    return this.snapshot();
  }

  toCreateInput(state) {
    return {
      requestId: state.id,
      hostSessionId: state.hostSessionId,
      pluginInstanceId: state.pluginInstanceId,
      source: state.source,
      target: state.target,
      direction: state.direction,
      formats: state.formats,
      automatic: state.automatic,
      maxAttempts: state.maxAttempts || 3,
    };
  }

  syncCreate(state) {
    if (!this.api || state.createPromise) return state.createPromise || Promise.resolve(null);
    const createPromise = (async () => {
      try {
        const remote = await this.api.create(this.toCreateInput(state));
        state.remote = remote;
        state.maxAttempts = remote.maxAttempts || state.maxAttempts || 3;
        state.classKey = remote.classKey || state.classKey;
        this.mergeRemote(state, remote, { initial: true });
        return remote;
      } catch (error) {
        state.createError = errorToObject(error);
        this.emitChange(state);
        throw error;
      }
    })();
    state.createPromise = createPromise.catch((error) => {
      state.createError = errorToObject(error);
      this.emitChange(state);
      return null;
    });
    return state.createPromise;
  }

  async recordRemoteDecision(state, kind, reason) {
    if (!this.api) return;
    try {
      await this.syncCreate(state);
      if (!state.remote) return;
      if (kind === 'deny') {
        const remote = await this.api.deny(state.id, { reason });
        this.mergeRemote(state, remote);
      } else {
        const remote = await this.api.cancel(state.id, { reason });
        this.mergeRemote(state, remote);
      }
    } catch (error) {
      state.remoteError = errorToObject(error);
      this.emitChange(state);
    }
  }

  async executeApproved(state) {
    if (!this.api) {
      state.status = RequestStatus.FAILED;
      state.settled = true;
      state.error = { code: 'no_api', message: 'Go negotiation API is not configured' };
      this.emitChange(state);
      return;
    }
    try {
      await this.syncCreate(state);
      if (!state.remote) throw new Error(state.createError?.message || 'Go request registration failed');
      if (state.status === RequestStatus.CANCELED) return;
      const remote = await this.api.execute(state.id, { items: state.items || [] });
      if (state.status === RequestStatus.CANCELED) return;
      this.mergeRemote(state, remote);
      this.emitChange(state);
      await this.refresh();
    } catch (error) {
      if (state.status === RequestStatus.CANCELED) return;
      state.status = RequestStatus.FAILED;
      state.settled = true;
      state.error = errorToObject(error);
      state.updatedAt = this.now().toISOString();
      state.events.push({ at: state.updatedAt, type: 'execution_error', message: state.error.message });
      this.emitChange(state);
      this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
        requestId: state.id,
        decision: 'failed',
        status: RequestStatus.FAILED,
        error: state.error,
      });
    }
  }

  async refresh() {
    if (!this.api) return;
    const active = [...this.requests.values()].filter((request) => request.status === RequestStatus.RUNNING);
    await Promise.allSettled(active.map(async (state) => {
      if (state.pollInFlight) return;
      state.pollInFlight = true;
      try {
        const remote = await this.api.get(state.id);
        this.mergeRemote(state, remote);
      } catch (error) {
        state.pollError = errorToObject(error);
      } finally {
        state.pollInFlight = false;
      }
    }));
  }

  mergeRemote(state, remote, options = {}) {
    if (!remote || typeof remote !== 'object') return;
    state.remote = remote;
    state.attempts = remote.attempts ?? state.attempts ?? 0;
    state.remoteEvents = remote.events || [];
    if (options.initial) {
      this.emitChange(state);
      return;
    }
    if (state.status === RequestStatus.CANCELED) {
      this.emitChange(state);
      return;
    }
    if (state.status === RequestStatus.DENIED) {
      this.emitChange(state);
      return;
    }
    if (remote.status === RequestStatus.SUCCEEDED) {
      this.handleRemoteSuccess(state, remote);
    } else if (remote.status === RequestStatus.FAILED) {
      this.handleRemoteFailure(state, remote);
    } else if (remote.status === RequestStatus.CANCELED) {
      this.handleRemoteCanceled(state, remote);
    } else if (remote.status === RequestStatus.DENIED) {
      state.status = RequestStatus.DENIED;
      state.settled = true;
      this.emitChange(state);
    } else {
      state.status = RequestStatus.RUNNING;
      state.updatedAt = this.now().toISOString();
      this.emitChange(state);
    }
  }

  handleRemoteSuccess(state, remote) {
    if (state.settled && state.status === RequestStatus.SUCCEEDED) return;
    state.status = RequestStatus.SUCCEEDED;
    state.settled = true;
    state.error = null;
    state.result = remote.result || null;
    state.updatedAt = remote.updatedAt || this.now().toISOString();
    state.events.push({ at: state.updatedAt, type: 'remote_succeeded', message: 'Go gateway returned confirmed clipboard payload' });
    this.emit('request-succeeded', { state, remote, core: this });
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
      requestId: state.id,
      decision: 'succeeded',
      status: RequestStatus.SUCCEEDED,
      result: state.result,
    });
  }

  handleRemoteFailure(state, remote) {
    if (state.settled && state.status === RequestStatus.FAILED) return;
    state.status = RequestStatus.FAILED;
    state.settled = true;
    state.error = remote.failure || { code: 'unknown', message: 'remote request failed' };
    state.updatedAt = remote.updatedAt || this.now().toISOString();
    state.events.push({ at: state.updatedAt, type: 'remote_failed', message: state.error.message || 'remote failure' });
    this.emit('request-failed', { state, remote, core: this });
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
      requestId: state.id,
      decision: 'failed',
      status: RequestStatus.FAILED,
      error: state.error,
    });
  }

  handleRemoteCanceled(state, remote) {
    if (state.status === RequestStatus.CANCELED) return;
    state.status = RequestStatus.CANCELED;
    state.settled = true;
    state.reason = remote.cancelReason || state.reason || 'canceled';
    state.updatedAt = remote.updatedAt || this.now().toISOString();
    this.emitChange(state);
    this.sendToPlugin(this.pluginForState(state), MessageType.HOST_RESULT, {
      requestId: state.id,
      decision: 'canceled',
      status: RequestStatus.CANCELED,
      reason: state.reason,
    });
  }

  async retry(id) {
    const state = this.requests.get(String(id));
    if (!state || state.status !== RequestStatus.FAILED) {
      return { ok: false, reason: 'only failed requests can be retried' };
    }
    state.status = RequestStatus.RUNNING;
    state.settled = false;
    state.error = null;
    state.retryStartedAt = this.now().toISOString();
    state.events.push({ at: state.retryStartedAt, type: 'local_retry', message: 'retry uses the original request identity' });
    this.emitChange(state);
    try {
      const remote = await this.api.retry(state.id);
      this.mergeRemote(state, remote);
      await this.refresh();
      return { ok: true };
    } catch (error) {
      if (state.status === RequestStatus.CANCELED) {
        return { ok: false, reason: 'canceled' };
      }
      state.status = RequestStatus.FAILED;
      state.settled = true;
      state.error = errorToObject(error);
      this.emitChange(state);
      return { ok: false, error: state.error };
    }
  }
}

function errorToObject(error) {
  if (!error) return { code: 'unknown', message: 'unknown error' };
  if (error.response?.error) return error.response.error;
  return { code: error.code || 'client_error', message: error.message || String(error) };
}

function normalizeFormatSafe(format) {
  const value = String(format || '').trim().toLowerCase().split(';', 1)[0].trim();
  if (!value || value.split('/').length !== 2) return null;
  return value;
}
