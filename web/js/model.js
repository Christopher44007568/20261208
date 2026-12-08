export const STATUS_LABELS = {
  changed: "变更",
  same: "相同",
  "only-left": "仅 A",
  "only-right": "仅 B",
};

export const STATUS_ORDER = ["changed", "only-left", "only-right", "same"];
export const ALL_SIDES = ["both", "only-left", "only-right"];

export function pairKey(left, right) {
  return `${left}\u001f${right}`;
}

export function defaultFilters(columns = []) {
  return {
    statuses: ["changed", "only-left", "only-right", "same"],
    search: "",
    columns: columns.map((column) => column.key),
    sides: [...ALL_SIDES],
    onlySelected: false,
    notesOnly: false,
  };
}

export function defaultLayout(comparison) {
  return {
    filters: defaultFilters(comparison ? comparison.columns : []),
    pinnedRows: [],
    pinnedColumns: [],
    entityWidth: 238,
    columnWidths: {},
    rowHeights: {},
  };
}

export function normalizeLayout(raw, comparison) {
  const base = defaultLayout(comparison);
  if (!raw || typeof raw !== "object") return base;
  const columns = new Set((comparison ? comparison.columns : []).map((column) => column.key));
  const filters = raw.filters && typeof raw.filters === "object" ? raw.filters : {};
  const rawColumns = Array.isArray(filters.columns) ? filters.columns : base.filters.columns;
  base.filters = {
    statuses: Array.isArray(filters.statuses)
      ? filters.statuses.filter((value) => STATUS_LABELS[value])
      : base.filters.statuses,
    search: typeof filters.search === "string" ? filters.search : "",
    columns: rawColumns.filter((key) => columns.has(key)),
    sides: Array.isArray(filters.sides)
      ? filters.sides.filter((value) => ALL_SIDES.includes(value))
      : base.filters.sides,
    onlySelected: Boolean(filters.onlySelected),
    notesOnly: Boolean(filters.notesOnly),
  };
  base.pinnedRows = uniqueStrings(raw.pinnedRows);
  base.pinnedColumns = uniqueStrings(raw.pinnedColumns);
  base.entityWidth = numericValue(raw.entityWidth, 238, 190, 380);
  base.columnWidths = numericMap(raw.columnWidths, 72, 520);
  base.rowHeights = numericMap(raw.rowHeights, 46, 260);
  return base;
}

export function emptySelection() {
  return { entities: [], cells: [], entityLabels: {}, cellLabels: {} };
}

export function normalizeSelection(raw) {
  const base = emptySelection();
  if (!raw || typeof raw !== "object") return base;
  base.entities = uniqueStrings(raw.entities);
  base.cells = uniqueStrings(raw.cells);
  if (raw.entityLabels && typeof raw.entityLabels === "object") {
    base.entityLabels = { ...raw.entityLabels };
  }
  if (raw.cellLabels && typeof raw.cellLabels === "object") {
    base.cellLabels = { ...raw.cellLabels };
  }
  return base;
}

export function cellKey(entityId, columnKey) {
  return `${entityId}\u001f${columnKey}`;
}

export function parseCellKey(key) {
  const split = key.indexOf("\u001f");
  if (split < 0) return { entityId: key, columnKey: "" };
  return { entityId: key.slice(0, split), columnKey: key.slice(split + 1) };
}

export function cellLabel(row, column) {
  return `${row.entityId} · ${column ? column.label : "整行"}`;
}

// Selection is stored as stable entity IDs and entity/field keys. It is never
// remapped by row position. Missing entities become pending rather than being
// silently attached to a different entity.
export function selectionStatus(selection, rows, columns) {
  const rowMap = new Map(rows.map((row) => [row.entityId, row]));
  const columnMap = new Map(columns.map((column) => [column.key, column]));
  const activeEntities = [];
  const pendingEntities = [];
  const activeCells = [];
  const pendingCells = [];

  for (const id of selection.entities) {
    if (rowMap.has(id)) {
      activeEntities.push(id);
    } else {
      pendingEntities.push({
        kind: "entity",
        id,
        label: selection.entityLabels[id] || id,
        reason: "当前版本对中不存在该实体",
      });
    }
  }
  for (const key of selection.cells) {
    const parsed = parseCellKey(key);
    if (!rowMap.has(parsed.entityId)) {
      pendingCells.push({
        kind: "cell",
        id: key,
        entityId: parsed.entityId,
        columnKey: parsed.columnKey,
        label: selection.cellLabels[key] || key,
        reason: "所属实体已失效",
      });
    } else if (!columnMap.has(parsed.columnKey)) {
      pendingCells.push({
        kind: "cell",
        id: key,
        entityId: parsed.entityId,
        columnKey: parsed.columnKey,
        label: selection.cellLabels[key] || key,
        reason: "该字段在版本对中不存在",
      });
    } else {
      activeCells.push(key);
    }
  }
  return { activeEntities, pendingEntities, activeCells, pendingCells };
}

export function rememberLabels(selection, rows, columns) {
  const columnMap = new Map(columns.map((column) => [column.key, column]));
  for (const row of rows) {
    if (selection.entities.includes(row.entityId)) {
      selection.entityLabels[row.entityId] = row.label;
    }
    for (const key of selection.cells) {
      const parsed = parseCellKey(key);
      if (parsed.entityId === row.entityId) {
        selection.cellLabels[key] = cellLabel(row, columnMap.get(parsed.columnKey));
      }
    }
  }
}

export function rowSide(row) {
  if (row.leftPresent && row.rightPresent) return "both";
  if (row.leftPresent) return "only-left";
  return "only-right";
}

export function visibleColumns(columns, filters, pinnedColumns) {
  const allowed = new Set(filters.columns);
  const pinned = new Set(pinnedColumns);
  const visible = columns.filter((column) => allowed.has(column.key));
  return [
    ...visible.filter((column) => pinned.has(column.key)),
    ...visible.filter((column) => !pinned.has(column.key)),
  ];
}

export function sortRows(rows, pinnedRows) {
  const pinned = new Set(pinnedRows);
  return [
    ...rows.filter((row) => pinned.has(row.entityId)),
    ...rows.filter((row) => !pinned.has(row.entityId)),
  ];
}

export function indexNotes(notes) {
  const byTarget = new Map();
  for (const note of notes) {
    const key = cellKey(note.entityId, note.columnKey || "__row");
    if (!byTarget.has(key)) byTarget.set(key, []);
    byTarget.get(key).push(note);
  }
  return byTarget;
}

export function notesForCell(noteIndex, entityId, columnKey) {
  return noteIndex.get(cellKey(entityId, columnKey)) || [];
}

export function notesForRow(noteIndex, entityId) {
  const direct = noteIndex.get(cellKey(entityId, "__row")) || [];
  const extras = [];
  for (const [key, notes] of noteIndex.entries()) {
    if (key.startsWith(`${entityId}\u001f`) && !key.endsWith("\u001f__row")) {
      extras.push(...notes);
    }
  }
  return [...direct, ...extras];
}

export function valueText(value, column) {
  if (value === null || value === undefined || value === "") return "—";
  if (column && column.type === "currency") {
    return `¥${new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 0 }).format(Number(value))}`;
  }
  if (column && column.type === "number") {
    return new Intl.NumberFormat("zh-CN", { maximumFractionDigits: 0 }).format(Number(value));
  }
  if (column && column.type === "score") {
    return `${Number(value)} / 100`;
  }
  if (column && column.type === "date") return String(value).replaceAll("-", ".");
  return String(value);
}

function rowSearchText(row, columns, noteIndex) {
  const parts = [row.entityId, row.label];
  for (const column of columns) {
    const cell = row.cells.find((item) => item.columnKey === column.key);
    if (!cell) continue;
    parts.push(String(cell.left ?? ""), String(cell.right ?? ""));
  }
  for (const note of notesForRow(noteIndex, row.entityId)) parts.push(note.text, note.author);
  return parts.join(" ").toLowerCase();
}

export function filterRows(rows, columns, layout, selection, noteIndex) {
  const filters = layout.filters;
  const selected = selectionStatus(selection, rows, columns);
  const selectedEntitySet = new Set(selected.activeEntities);
  const selectedCells = new Set(selected.activeCells);
  const statusSet = new Set(filters.statuses);
  const sideSet = new Set(filters.sides);
  const shownColumns = visibleColumns(columns, filters, layout.pinnedColumns);
  const search = filters.search.trim().toLowerCase();

  return rows.filter((row) => {
    if (!sideSet.has(rowSide(row))) return false;
    const matchingCells = row.cells.filter(
      (cell) => shownColumns.some((column) => column.key === cell.columnKey) && statusSet.has(cell.status),
    );
    if (matchingCells.length === 0) return false;
    if (filters.onlySelected) {
      const hasSelectedCell = selected.activeCells.some((key) => {
        const parsed = parseCellKey(key);
        return parsed.entityId === row.entityId;
      });
      if (!selectedEntitySet.has(row.entityId) && !hasSelectedCell) return false;
    }
    if (filters.notesOnly && notesForRow(noteIndex, row.entityId).length === 0) return false;
    if (search && !rowSearchText(row, shownColumns, noteIndex).includes(search)) return false;
    return true;
  });
}

export function statusCounts(rows, columns) {
  const counts = { changed: 0, same: 0, "only-left": 0, "only-right": 0 };
  const columnSet = new Set(columns.map((column) => column.key));
  for (const row of rows) {
    for (const cell of row.cells) {
      if (columnSet.has(cell.columnKey)) counts[cell.status] = (counts[cell.status] || 0) + 1;
    }
  }
  return counts;
}

export function diffTargets(rows, columns, layout) {
  const shownColumns = visibleColumns(columns, layout.filters, layout.pinnedColumns);
  const shownKeys = new Set(shownColumns.map((column) => column.key));
  const statusSet = new Set(layout.filters.statuses);
  const entities = [];
  const cells = [];
  for (const row of rows) {
    let rowHasDiff = false;
    for (const cell of row.cells) {
      if (!shownKeys.has(cell.columnKey) || !statusSet.has(cell.status)) continue;
      if (cell.status === "same") continue;
      rowHasDiff = true;
      cells.push(cellKey(row.entityId, cell.columnKey));
    }
    if (rowHasDiff) entities.push(row.entityId);
  }
  return { entities, cells };
}

export function buildNoteTargets(selection, rows, columns) {
  const status = selectionStatus(selection, rows, columns);
  const columnMap = new Map(columns.map((column) => [column.key, column]));
  const rowMap = new Map(rows.map((row) => [row.entityId, row]));
  if (status.activeCells.length > 0) {
    return status.activeCells.map((key) => {
      const parsed = parseCellKey(key);
      return {
        entityId: parsed.entityId,
        columnKey: parsed.columnKey,
        label: cellLabel(rowMap.get(parsed.entityId), columnMap.get(parsed.columnKey)),
      };
    });
  }
  return status.activeEntities.map((id) => ({
    entityId: id,
    columnKey: "__row",
    label: `${(rowMap.get(id) || {}).label || id} · 整行`,
  }));
}

export function deepClone(value) {
  if (typeof globalThis.structuredClone === "function") return globalThis.structuredClone(value);
  return JSON.parse(JSON.stringify(value));
}

function uniqueStrings(value) {
  if (!Array.isArray(value)) return [];
  return [...new Set(value.filter((item) => typeof item === "string" && item !== ""))];
}

function numericMap(value, min, max) {
  const out = {};
  if (!value || typeof value !== "object") return out;
  for (const [key, raw] of Object.entries(value)) {
    const number = Number(raw);
    if (Number.isFinite(number)) out[key] = Math.min(max, Math.max(min, Math.round(number)));
  }
  return out;
}

function numericValue(value, fallback, min, max) {
  const number = Number(value);
  if (!Number.isFinite(number)) return fallback;
  return Math.min(max, Math.max(min, Math.round(number)));
}
