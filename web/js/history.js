// history.js implements the explorer's history checkpoints as a pure,
// DOM-free state machine so it can be unit-tested under Node. Each checkpoint
// stores the full condition set plus the snapshot identity/result count it
// was rendered from; restoring a checkpoint re-requests the same deterministic
// payload, where skipped items keep their reason and source.

export function conditionKey(c) {
  return `${c.facetKey}|${c.value}|${c.mode}`;
}

// conditionSignature is order-independent so the same condition set reached
// via different toggle order maps to one checkpoint.
export function conditionSignature(conditions) {
  return (conditions || []).map(conditionKey).sort().join(';');
}

export function sameConditions(a, b) {
  return conditionSignature(a) === conditionSignature(b);
}

export function cloneConditions(conditions) {
  return (conditions || []).map((c) => ({
    facetKey: c.facetKey,
    value: c.value,
    mode: c.mode,
  }));
}

export class CheckpointHistory {
  constructor({ limit = 40 } = {}) {
    this.limit = limit;
    this.items = [];
    this.currentId = null;
    this.seq = 0;
  }

  // Record a rendered condition state. Identical signatures reuse the existing
  // checkpoint instead of flooding the timeline.
  record(entry) {
    const conditions = cloneConditions(entry.conditions);
    const signature = conditionSignature(conditions);
    const existing = this.items.find((item) => item.signature === signature);
    if (existing) {
      existing.resultCount = entry.resultCount ?? existing.resultCount;
      existing.digest = entry.digest || existing.digest;
      this.currentId = existing.id;
      return { checkpoint: existing, created: false };
    }

    this.seq += 1;
    const checkpoint = {
      id: `cp-${this.seq}`,
      seq: this.seq,
      at: entry.at || new Date().toISOString(),
      label: entry.label || this.defaultLabel(conditions),
      conditions,
      signature,
      resultCount: entry.resultCount ?? null,
      snapshotId: entry.snapshotId || '',
      digest: entry.digest || '',
    };
    this.items.push(checkpoint);
    this.trim();
    this.currentId = checkpoint.id;
    return { checkpoint, created: true };
  }

  defaultLabel(conditions) {
    if (!conditions.length) {
      return '初始快照（无条件）';
    }
    return `${conditions.length} 个条件`;
  }

  trim() {
    while (this.items.length > this.limit) {
      // Always retain the initial empty checkpoint (first item); drop the
      // oldest other checkpoint that is not the currently active one.
      const idx = this.items.findIndex((item, i) => i > 0 && item.id !== this.currentId);
      if (idx === -1) {
        break;
      }
      this.items.splice(idx, 1);
    }
  }

  get(id) {
    return this.items.find((item) => item.id === id) || null;
  }

  restore(id) {
    const checkpoint = this.get(id);
    if (!checkpoint) {
      return null;
    }
    this.currentId = checkpoint.id;
    return checkpoint;
  }

  markCurrent(id) {
    if (this.get(id)) {
      this.currentId = id;
    }
  }
}

export function formatTime(iso) {
  try {
    return new Date(iso).toLocaleTimeString('zh-CN', { hour12: false });
  } catch {
    return String(iso || '');
  }
}
