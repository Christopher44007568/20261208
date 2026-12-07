// Pure diff-selection helpers. No DOM access so the baseline-switch selection
// behaviour can be unit tested under Node and reused by the page.

// buildDiffIndex maps each stable entity ID to its row index in the current
// diff result.
export function buildDiffIndex(entries) {
  const index = new Map();
  entries.forEach((entry, row) => {
    index.set(entry.id, row);
  });
  return index;
}

// resolveSelectedRow keeps the selection anchored to the same stable entity
// when the baseline snapshot changes. Keyed on ID rather than row number,
// switching baselines can never highlight a different record.
//
// Returns null when the selected entity no longer exists in the new diff
// (for example it was only present in the old head) so the caller clears the
// selection instead of silently selecting another row.
export function resolveSelectedRow(previousSelectedId, entries) {
  if (previousSelectedId == null || entries.length === 0) {
    return { selectedId: null, selectedRow: null };
  }
  const index = buildDiffIndex(entries);
  if (!index.has(previousSelectedId)) {
    return { selectedId: null, selectedRow: null };
  }
  return {
    selectedId: previousSelectedId,
    selectedRow: index.get(previousSelectedId),
  };
}

// summarize produces the counter block shown above the diff table. Moved and
// changed are deliberately separate statistics.
export function summarize(diff) {
  return {
    added: diff.added ?? 0,
    deleted: diff.deleted ?? 0,
    moved: diff.moved ?? 0,
    changed: diff.changed ?? 0,
    unchanged: diff.unchanged ?? 0,
  };
}

// closeCompare produces a reset comparison view without mutating the passed
// working data. Returning a new state object (rather than editing entities in
// place) makes the "closing comparison keeps current data" guarantee testable.
export function closedCompare(working) {
  return {
    working,
    compare: {
      open: false,
      base: '',
      head: '',
      diff: null,
      index: new Map(),
      selectedId: null,
      selectedRow: null,
      baseVersion: null,
      headVersion: null,
      failure: null,
    },
  };
}
