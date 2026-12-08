// Pure layout-shift attribution logic. No DOM access so it can run unchanged
// under Node for unit tests.

export const VERSION = '1.0.0';

export const SOURCES = Object.freeze({
  IMAGE: 'image',
  FONT: 'font',
  ASYNC: 'async',
  INTERACTION: 'interaction',
  UNKNOWN: 'unknown',
});

export const SOURCE_LABELS = Object.freeze({
  [SOURCES.IMAGE]: '图片',
  [SOURCES.FONT]: '字体',
  [SOURCES.ASYNC]: '异步区块',
  [SOURCES.INTERACTION]: '用户交互',
  [SOURCES.UNKNOWN]: '未归类',
});

export const SOURCE_COLORS = Object.freeze({
  [SOURCES.IMAGE]: '#2563eb',
  [SOURCES.FONT]: '#7c3aed',
  [SOURCES.ASYNC]: '#d97706',
  [SOURCES.INTERACTION]: '#059669',
  [SOURCES.UNKNOWN]: '#6b7280',
});

const INTERACTION_WINDOW_MS = 900;

export function rectArea(rect) {
  if (!rect || rect.width <= 0 || rect.height <= 0) return 0;
  return rect.width * rect.height;
}

// A node counts as hidden when it is not rendered at all or has no visible
// box. Changes on hidden elements must never enter the result set.
export function isHiddenEntry(entry) {
  if (!entry) return true;
  if (entry.hidden === true) return true;
  const current = entry.currentRect || entry.rect;
  const previous = entry.previousRect;
  const currentArea = rectArea(current);
  if (currentArea === 0) return true;
  if (previous && rectArea(previous) === 0 && currentArea === 0) return true;
  return false;
}

function insideOrNear(candidate, target, slack = 4) {
  return (
    candidate.left <= target.left + slack &&
    candidate.top <= target.top + slack &&
    candidate.right >= target.right - slack &&
    candidate.bottom >= target.bottom - slack
  );
}

// findAttributionContainer walks the supplied element chain (innermost first)
// and returns the smallest "real" container: the innermost element whose box
// contains the shifted rect, skipping overlay/measurement nodes.
export function findAttributionContainer(chain, shiftedRect) {
  if (!Array.isArray(chain) || !shiftedRect) return null;
  for (const node of chain) {
    if (!node || node.isOverlay) continue;
    const rect = node.rect;
    if (!rect || rectArea(rect) === 0) continue;
    if (insideOrNear(rect, shiftedRect)) {
      return node;
    }
  }
  return null;
}

function hasRecentEvent(timestamps, now, windowMS = INTERACTION_WINDOW_MS) {
  return timestamps.some((stamp) => now - stamp <= windowMS);
}

// classifyShift attributes one shift event to one of the four target sources.
// Signals are plain data so the rule stays testable without a browser.
export function classifyShift(event, context = {}) {
  const now = event.startTime ?? event.time ?? 0;
  const signals = {
    hadRecentInput: Boolean(event.hadRecentInput),
    imageLoads: context.imageLoads || [],
    fontLoads: context.fontLoads || [],
    asyncMutations: context.asyncMutations || [],
    interactions: context.interactions || [],
  };

  if (signals.hadRecentInput || hasRecentEvent(signals.interactions, now)) {
    return SOURCES.INTERACTION;
  }
  if (hasRecentEvent(signals.imageLoads, now)) {
    return SOURCES.IMAGE;
  }
  if (hasRecentEvent(signals.fontLoads, now)) {
    return SOURCES.FONT;
  }
  if (hasRecentEvent(signals.asyncMutations, now)) {
    return SOURCES.ASYNC;
  }
  return SOURCES.UNKNOWN;
}

export function filterRecords(records, activeSources) {
  if (!activeSources || activeSources.size === 0 || activeSources.has('all')) {
    return records.slice();
  }
  return records.filter((record) => activeSources.has(record.source));
}

export function recordFingerprint({ targetId = null, filters = [], version = VERSION }) {
  const sorted = Array.from(new Set(filters)).sort();
  return `v=${version}|target=${targetId ?? 'page'}|sources=${sorted.join(',')}`;
}

// SessionManager owns task/record numbering. A new fingerprint (target object,
// filter set, or tool version change) always starts a fresh session, so stale
// task numbers can never continue across object/filter/version changes.
export class SessionManager {
  constructor(version = VERSION) {
    this.version = version;
    this.taskSeq = 0;
    this.session = null;
  }

  ensureSession(fingerprint) {
    if (!this.session || this.session.fingerprint !== fingerprint) {
      this.taskSeq += 1;
      this.session = {
        taskId: `task-${this.taskSeq}`,
        fingerprint,
        recordSeq: 0,
        startedAt: Date.now(),
      };
    }
    return this.session;
  }

  nextRecordId() {
    if (!this.session) {
      throw new Error('ensureSession must be called before issuing record ids');
    }
    this.session.recordSeq += 1;
    return `${this.session.taskId}/shift-${this.session.recordSeq}`;
  }

  // Rerunning a scenario drops the old session and its numbering entirely.
  resetForRerun(fingerprint) {
    this.session = null;
    return this.ensureSession(fingerprint);
  }

  clear() {
    this.session = null;
  }
}

export function buildRecord({ event, container, source, sessionManager, ignored = false }) {
  const rect = event.currentRect || event.rect || null;
  return {
    id: sessionManager.nextRecordId(),
    taskId: sessionManager.session.taskId,
    source,
    score: typeof event.value === 'number' ? event.value : 0,
    startTime: event.startTime ?? event.time ?? 0,
    rect,
    container: container
      ? { id: container.id, tag: container.tag, className: container.className }
      : null,
    ignored,
  };
}
