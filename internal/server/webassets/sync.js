// sync.js — pure snapshot adoption gate for the two editor views.
//
// The graph view and the list view are both rendered from one committed
// GraphData snapshot returned by the updater. A snapshot is adopted only when
// it is complete; a malformed or partial payload is rejected so the previous
// complete picture stays on screen (no half-completed update).

export function isCompleteSnapshot(st) {
  if (!st || typeof st !== 'object') return false;
  if (!Number.isInteger(st.version)) return false;
  if (!Array.isArray(st.nodes) || !Array.isArray(st.references)) return false;
  const h = st.health;
  if (!h || typeof h !== 'object') return false;
  if (!Number.isInteger(h.validCount) || !Number.isInteger(h.circularCount) ||
      !Number.isInteger(h.danglingCount)) return false;
  if (!Array.isArray(h.circularRefs) || !Array.isArray(h.danglingRefs)) return false;
  return true;
}

// commitSnapshot validates a server snapshot before the controller replaces
// its state. Returns { ok: true, state } or { ok: false, reason }.
export function commitSnapshot(next) {
  if (!isCompleteSnapshot(next)) {
    return { ok: false, reason: '服务端返回的图快照不完整，两个视图保留更新前的完整状态' };
  }
  return { ok: true, state: next };
}

// summarizeFailure turns a thrown API error into a user-facing reason.
export function failureReason(err) {
  if (!err) return '更新失败，状态未改变';
  if (err instanceof Error && err.message) return err.message;
  return String(err);
}
