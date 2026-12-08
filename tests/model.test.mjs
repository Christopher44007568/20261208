import test from "node:test";
import assert from "node:assert/strict";
import {
  buildNoteTargets,
  cellKey,
  defaultFilters,
  defaultLayout,
  deepClone,
  diffTargets,
  emptySelection,
  filterRows,
  indexNotes,
  normalizeLayout,
  normalizeSelection,
  pairKey,
  parseCellKey,
  selectionStatus,
  sortRows,
  visibleColumns,
} from "../web/js/model.js";

const columns = [
  { key: "name", label: "名称", type: "text", width: 140 },
  { key: "amount", label: "金额", type: "currency", width: 120 },
  { key: "status", label: "状态", type: "enum", width: 100 },
];

function row(entityId, label, status = "changed") {
  return {
    entityId,
    label,
    leftPresent: true,
    rightPresent: true,
    changed: status === "changed" ? 1 : 0,
    onlyLeft: 0,
    onlyRight: 0,
    same: 2,
    cells: [
      { columnKey: "name", left: label, right: label, leftPresent: true, rightPresent: true, status: "same" },
      { columnKey: "amount", left: 100, right: status === "changed" ? 120 : 100, leftPresent: true, rightPresent: true, status },
      { columnKey: "status", left: "活跃", right: "活跃", leftPresent: true, rightPresent: true, status: "same" },
    ],
  };
}

test("selection is remapped by stable entity id, never row position", () => {
  const firstRows = [row("E-1001", "A"), row("E-1006", "B"), row("E-1008", "C")];
  const selection = normalizeSelection({
    entities: ["E-1006", "E-1008"],
    cells: [cellKey("E-1006", "amount")],
  });
  const status = selectionStatus(selection, firstRows, columns);
  assert.deepEqual(status.activeEntities.sort(), ["E-1006", "E-1008"]);
  assert.equal(status.pendingEntities.length, 0);

  // E-1006 disappears; a different entity now occupies its old row slot.
  const secondRows = [row("E-1001", "A"), row("E-1007", "D"), row("E-1008", "C")];
  const remapped = selectionStatus(selection, secondRows, columns);
  assert.deepEqual(remapped.activeEntities, ["E-1008"]);
  assert.equal(remapped.pendingEntities[0].id, "E-1006");
  assert.equal(remapped.activeCells.length, 0);
  assert.equal(remapped.pendingCells[0].entityId, "E-1006");
  assert.ok(!remapped.activeEntities.includes("E-1007"), "must not map selection to the replacement row");
});

test("pending entities automatically become active when their version returns", () => {
  const selection = normalizeSelection({ entities: ["E-1005"], cells: [] });
  const status = selectionStatus(selection, [row("E-1001", "A")], columns);
  assert.equal(status.pendingEntities[0].id, "E-1005");
  const restored = selectionStatus(selection, [row("E-1001", "A"), row("E-1005", "E")], columns);
  assert.deepEqual(restored.activeEntities, ["E-1005"]);
  assert.equal(restored.pendingEntities.length, 0);
});

test("filtering combines status, side, search and selection", () => {
  const rows = [
    row("E-1001", "北辰医疗", "changed"),
    { ...row("E-1002", "云杉教育", "same"), rightPresent: false },
    { ...row("E-1003", "星环科技", "changed"), leftPresent: false },
  ];
  const layout = defaultLayout({ columns });
  layout.filters.search = "云杉";
  layout.filters.statuses = ["same"];
  const notes = indexNotes([]);
  const visible = filterRows(rows, columns, layout, emptySelection(), notes);
  assert.deepEqual(visible.map((item) => item.entityId), ["E-1002"]);

  layout.filters.search = "";
  layout.filters.sides = ["only-right"];
  layout.filters.statuses = ["changed"];
  const rightOnly = filterRows(rows, columns, layout, emptySelection(), notes);
  assert.deepEqual(rightOnly.map((item) => item.entityId), ["E-1003"]);
});

test("pinned columns move to the front and pinned rows stay first", () => {
  const layout = defaultLayout({ columns });
  layout.pinnedColumns = ["status"];
  const shown = visibleColumns(columns, layout.filters, layout.pinnedColumns);
  assert.equal(shown[0].key, "status");
  const rows = [row("E-1001", "A"), row("E-1002", "B"), row("E-1003", "C")];
  const sorted = sortRows(rows, ["E-1003", "E-1001"]);
  assert.deepEqual(sorted.map((item) => item.entityId), ["E-1001", "E-1003", "E-1002"]);
});

test("layout normalization keeps widths, pins and filters per pair", () => {
  const raw = {
    filters: { statuses: ["changed"], columns: ["amount"], sides: ["both"], search: "金额" },
    pinnedRows: ["E-1008", "E-1008"],
    pinnedColumns: ["amount", "unknown"],
    entityWidth: 260,
    columnWidths: { amount: 199, missing: 20 },
    rowHeights: { "E-1008": 92 },
  };
  const layout = normalizeLayout(raw, { columns });
  assert.deepEqual(layout.pinnedRows, ["E-1008"]);
  assert.deepEqual(layout.pinnedColumns, ["amount", "unknown"]);
  assert.equal(layout.columnWidths.amount, 199);
  assert.equal(layout.entityWidth, 260);
  assert.equal(layout.filters.columns.length, 1);
  assert.deepEqual(defaultFilters(columns).columns, ["name", "amount", "status"]);
  assert.notEqual(pairKey("v1", "v2"), pairKey("v2", "v3"));
});

test("diff targets and note targets respect selection semantics", () => {
  const rows = [row("E-1001", "A", "changed"), row("E-1002", "B", "same")];
  const layout = defaultLayout({ columns });
  const targets = diffTargets(rows, columns, layout);
  assert.deepEqual(targets.entities, ["E-1001"]);
  assert.equal(targets.cells.length, 1);

  const selection = normalizeSelection({
    entities: ["E-1002"],
    cells: [cellKey("E-1001", "amount")],
  });
  const noteTargets = buildNoteTargets(selection, rows, columns);
  assert.equal(noteTargets.length, 1);
  assert.equal(noteTargets[0].entityId, "E-1001");
  assert.equal(noteTargets[0].columnKey, "amount");
});

test("notes are indexed by entity and field and cloned snapshots stay immutable", () => {
  const notes = [
    { id: "n1", entityId: "E-1001", columnKey: "amount", text: "复核" },
    { id: "n2", entityId: "E-1001", columnKey: "__row", text: "整行" },
  ];
  const index = indexNotes(notes);
  assert.equal(index.get(cellKey("E-1001", "amount")).length, 1);
  assert.equal(index.get(cellKey("E-1001", "__row")).length, 1);
  const snapshot = deepClone({ notes, layout: { pinnedRows: ["E-1001"] } });
  snapshot.notes.push({ id: "n3" });
  snapshot.layout.pinnedRows.push("E-1002");
  assert.equal(notes.length, 2);
  assert.deepEqual(parseCellKey(cellKey("E-1001", "amount")), {
    entityId: "E-1001",
    columnKey: "amount",
  });
});
