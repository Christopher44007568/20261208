import { policyKey } from './protocol.js';

export class RejectionPolicy {
  constructor() {
    this.denials = new Map();
  }

  keyFor(request) {
    return policyKey(request);
  }

  reject(request, reason = 'user rejected same clipboard class') {
    const key = this.keyFor(request);
    const entry = {
      key,
      requestId: request.id,
      classKey: request.classKey || key,
      sourceId: request.source?.id || '',
      sourceLabel: request.source?.label || '',
      targetId: request.target?.id || '',
      targetLabel: request.target?.label || '',
      direction: request.direction,
      formats: [...(request.formats || [])],
      reason,
      at: new Date().toISOString(),
    };
    this.denials.set(key, entry);
    return entry;
  }

  findDenial(request) {
    return this.denials.get(this.keyFor(request)) || null;
  }

  clear(key) {
    if (key) return this.denials.delete(key);
    const count = this.denials.size;
    this.denials.clear();
    return count;
  }

  list() {
    return [...this.denials.values()].sort((a, b) => b.at.localeCompare(a.at));
  }
}
