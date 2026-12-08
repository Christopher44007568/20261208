export const PROTOCOL_VERSION = 'clip-negotiation/v1';
export const HOST_SOURCE = 'clipboard-negotiator-host';
export const PLUGIN_SOURCE = 'clipboard-negotiator-plugin';

export const MessageType = Object.freeze({
  PLUGIN_HELLO: 'plugin:hello',
  HOST_HELLO_REQUEST: 'host:hello-request',
  PLUGIN_REQUEST: 'plugin:request',
  PLUGIN_CANCEL: 'plugin:cancel',
  PLUGIN_DESTROY: 'plugin:destroy',
  HOST_HELLO_ACK: 'host:hello-ack',
  HOST_CONSENT: 'host:consent',
  HOST_RESULT: 'host:request-result',
  HOST_DELIVERY: 'host:delivery',
  HOST_REVOKE: 'host:revoke',
});

export const Direction = Object.freeze({
  COPY: 'copy',
  READ: 'read',
});

export const RequestStatus = Object.freeze({
  CREATED: 'created',
  REGISTERING: 'registering',
  AWAITING_CONSENT: 'awaiting_consent',
  APPROVED: 'approved',
  RUNNING: 'running',
  SUCCEEDED: 'succeeded',
  FAILED: 'failed',
  CANCELED: 'canceled',
  DENIED: 'denied',
});

export function createId(prefix) {
  const cryptoObject = globalThis.crypto;
  if (cryptoObject && typeof cryptoObject.randomUUID === 'function') {
    return `${prefix}_${cryptoObject.randomUUID()}`;
  }
  const random = Math.random().toString(16).slice(2, 10) + Date.now().toString(16);
  return `${prefix}_${random}`;
}

export function normalizeFormat(format) {
  const value = String(format || '').trim().toLowerCase().split(';', 1)[0].trim();
  if (!value || value.split('/').length !== 2) return null;
  const [type, subtype] = value.split('/');
  if (!type || !subtype || /[\s\\\x00]/.test(type + subtype)) return null;
  return value;
}

export function normalizeFormats(formats) {
  const normalized = [];
  const seen = new Set();
  for (const format of formats || []) {
    const value = normalizeFormat(format);
    if (!value) return { error: `不支持的剪贴板格式：${format}` };
    if (!seen.has(value)) {
      seen.add(value);
      normalized.push(value);
    }
  }
  if (normalized.length === 0) return { error: '至少需要一种格式' };
  if (normalized.length > 8) return { error: '每个请求最多八种格式' };
  return { formats: normalized.sort() };
}

export function policyKey(request) {
  const formats = normalizeFormats(request.formats);
  const list = formats.formats || [];
  return [
    request.source?.id || 'unknown-source',
    request.target?.id || 'unknown-target',
    request.direction,
    list.join(','),
  ].join('|');
}

export function isSameOriginMessage(event, expectedOrigin) {
  return Boolean(event && event.origin === expectedOrigin);
}

export function shortId(id, length = 8) {
  const text = String(id || '');
  return text.length <= length ? text : text.slice(-length);
}

export function formatTime(value) {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleTimeString('zh-CN', { hour12: false });
}

export function formatDateTime(value) {
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString('zh-CN', { hour12: false });
}

export function escapeHtml(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}
