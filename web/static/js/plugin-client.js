import {
  HOST_SOURCE,
  MessageType,
  PLUGIN_SOURCE,
  PROTOCOL_VERSION,
  createId,
} from './protocol.js';

export class PluginClient {
  constructor({ zone, label, kind = 'frame' }) {
    this.zone = zone;
    this.kind = kind;
    this.instanceId = createId('plugin-instance');
    this.region = { id: zone, label: label || zone, origin: window.location.origin, kind };
    this.connected = false;
    this.hostSessionId = null;
    this.acknowledged = false;
    this.listeners = new Map();
    this.helloTimer = null;
    this.handleWindowMessage = this.handleWindowMessage.bind(this);
    this.handlePageHide = this.handlePageHide.bind(this);
  }

  on(type, listener) {
    if (!this.listeners.has(type)) this.listeners.set(type, new Set());
    this.listeners.get(type).add(listener);
    return () => this.listeners.get(type)?.delete(listener);
  }

  emit(type, payload) {
    for (const listener of this.listeners.get(type) || []) {
      try {
        listener(payload);
      } catch (error) {
        console.error('[plugin-client] listener failed', error);
      }
    }
  }

  start() {
    window.addEventListener('message', this.handleWindowMessage);
    window.addEventListener('pagehide', this.handlePageHide);
    this.sendHello();
    this.helloTimer = window.setInterval(() => {
      if (this.acknowledged) {
        window.clearInterval(this.helloTimer);
        return;
      }
      this.sendHello();
    }, 300);
  }

  sendHello() {
    this.sendToHost(MessageType.PLUGIN_HELLO, {
      pluginInstanceId: this.instanceId,
      region: this.region,
      kind: this.kind,
    });
  }

  sendToHost(type, extra = {}) {
    if (window.parent === window) return;
    window.parent.postMessage({
      source: PLUGIN_SOURCE,
      protocol: PROTOCOL_VERSION,
      type,
      pluginInstanceId: this.instanceId,
      region: this.region,
      ...extra,
    }, window.location.origin);
  }

  sendRequest(request) {
    const normalized = {
      requestId: request.requestId || createId('req'),
      ...request,
    };
    this.lastRequest = normalized;
    this.sendToHost(MessageType.PLUGIN_REQUEST, { request: normalized });
    return normalized;
  }

  cancelRequest(requestId) {
    this.sendToHost(MessageType.PLUGIN_CANCEL, { requestId });
  }

  destroy() {
    this.sendToHost(MessageType.PLUGIN_DESTROY, {
      pluginInstanceId: this.instanceId,
      region: this.region,
    });
    if (this.helloTimer) window.clearInterval(this.helloTimer);
    window.removeEventListener('message', this.handleWindowMessage);
    window.removeEventListener('pagehide', this.handlePageHide);
  }

  handlePageHide() {
    this.sendToHost(MessageType.PLUGIN_DESTROY, {
      pluginInstanceId: this.instanceId,
      region: this.region,
    });
  }

  handleWindowMessage(event) {
    if (event.origin !== window.location.origin || event.source !== window.parent) return;
    const message = event.data;
    if (!message || typeof message !== 'object' || message.source !== HOST_SOURCE) return;
    if (message.protocol && message.protocol !== PROTOCOL_VERSION) return;

    switch (message.type) {
      case MessageType.HOST_HELLO_REQUEST:
        this.sendHello();
        break;
      case MessageType.HOST_HELLO_ACK:
        this.connected = true;
        this.acknowledged = true;
        this.hostSessionId = message.hostSessionId;
        if (this.helloTimer) window.clearInterval(this.helloTimer);
        this.emit('hello-ack', message);
        break;
      case MessageType.HOST_CONSENT:
        this.emit('consent', message);
        break;
      case MessageType.HOST_RESULT:
        this.emit('result', message);
        break;
      case MessageType.HOST_DELIVERY:
        this.emit('delivery', message);
        break;
      case MessageType.HOST_REVOKE:
        this.emit('revoke', message);
        break;
      default:
        break;
    }
  }
}
