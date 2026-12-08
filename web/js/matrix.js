import {
  STATUS_LABELS,
  cellKey,
  notesForCell,
  notesForRow,
  valueText,
  visibleColumns,
} from "./model.js";

function el(tag, className = "", text = "") {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== "") node.textContent = text;
  return node;
}

function button(className, text, title) {
  const node = el("button", className, text);
  node.type = "button";
  if (title) node.title = title;
  return node;
}

function columnWidth(layout, column) {
  return Number(layout.columnWidths[column.key]) || column.width || 130;
}

function rowHeight(layout, row) {
  return Number(layout.rowHeights[row.entityId]) || 70;
}

export function renderMatrix(container, ctx) {
  const { comparison, layout, selection, selectionStatus, noteIndex, visibleRows, handlers } = ctx;
  container.replaceChildren();
  if (!comparison) return;
  const columns = visibleColumns(comparison.columns, layout.filters, layout.pinnedColumns);
  if (columns.length === 0 || visibleRows.length === 0) return;

  const entityWidth = Number(layout.entityWidth) || 238;
  const table = el("table", "matrix-table");
  const totalWidth = entityWidth + columns.reduce((sum, column) => sum + columnWidth(layout, column), 0);
  table.style.width = `${totalWidth}px`;

  const colgroup = el("colgroup");
  const entityCol = el("col");
  entityCol.style.width = `${entityWidth}px`;
  colgroup.append(entityCol);
  for (const column of columns) {
    const col = el("col");
    col.dataset.col = column.key;
    col.style.width = `${columnWidth(layout, column)}px`;
    colgroup.append(col);
  }

  table.append(colgroup);
  table.append(buildHeader(ctx, columns, entityWidth));
  table.append(buildBody(ctx, columns));
  container.append(table);

  applyStickyColumns(table, columns, layout);
  applyPinnedRowOffsets(table, visibleRows, layout);
  requestAnimationFrame(() => applyPinnedRowOffsets(table, visibleRows, layout));

  table.addEventListener("click", (event) => {
    const pinColumn = event.target.closest(".pin-column");
    if (pinColumn) {
      handlers.togglePinColumn(pinColumn.dataset.col);
      return;
    }
    const pinRow = event.target.closest(".row-pin");
    if (pinRow) {
      handlers.togglePinRow(pinRow.dataset.entity);
      return;
    }
    const noteChip = event.target.closest(".cell-note-chip");
    if (noteChip) {
      handlers.showNotes(noteChip.dataset.entity, noteChip.dataset.col);
      return;
    }
    const rowCheck = event.target.closest(".row-check");
    if (rowCheck) {
      handlers.toggleEntity(rowCheck.dataset.entity, rowCheck.dataset.label, rowCheck.checked);
      return;
    }
    const cellCheck = event.target.closest(".cell-check");
    if (cellCheck) {
      handlers.toggleCell(
        cellCheck.dataset.entity,
        cellCheck.dataset.col,
        cellCheck.dataset.label,
        cellCheck.checked,
      );
    }
  });
}

function buildHeader(ctx, columns, entityWidth) {
  const { comparison, layout, visibleRows, handlers } = ctx;
  const head = el("thead");
  const row = el("tr");
  const entityHeader = el("th", "entity-header");
  const entityHead = el("div", "col-head");
  const title = el("div", "entity-header-title");
  title.append(el("strong", "", "实体 / 行"));
  title.append(el("span", "entity-header-meta", `${visibleRows.length} 行 · 稳定 ID`));
  entityHead.append(title);
  const selectVisible = button("select-visible-button", "选择差异", "选择当前可见行中的差异单元格");
  selectVisible.addEventListener("click", () => handlers.selectVisible());
  entityHead.append(selectVisible);
  entityHeader.dataset.col = "__entity";
  entityHeader.append(entityHead);
  const entityResize = el("div", "col-resize");
  attachColumnResize(entityResize, entityHeader, null, ctx);
  entityHeader.append(entityResize);
  row.append(entityHeader);

  const pinned = new Set(layout.pinnedColumns);
  for (const column of columns) {
    const th = el("th", `column-header${pinned.has(column.key) ? " pinned" : ""}`);
    th.dataset.col = column.key;
    const inner = el("div", "col-head");
    const text = el("div", "col-head-text");
    text.append(el("span", "col-label", column.label));
    text.append(el("span", "col-key", column.key));
    const pin = button(
      `pin-column${pinned.has(column.key) ? " pinned" : ""}`,
      "📌",
      pinned.has(column.key) ? `取消固定 ${column.label}` : `固定列 ${column.label}`,
    );
    pin.dataset.col = column.key;
    pin.setAttribute("aria-label", pin.title);
    inner.append(text, pin);
    th.append(inner);
    const resize = el("div", "col-resize");
    attachColumnResize(resize, th, column, ctx);
    th.append(resize);
    row.append(th);
  }
  head.append(row);
  return head;
}

function buildBody(ctx, columns) {
  const { comparison, layout, selection, selectionStatus, noteIndex, visibleRows, handlers } = ctx;
  const body = el("tbody");
  const pinnedRows = new Set(layout.pinnedRows);
  const selectedCells = new Set(selectionStatus.activeCells);

  for (const dataRow of visibleRows) {
    const pinnedRow = pinnedRows.has(dataRow.entityId);
    const selectedRow = selection.entities.includes(dataRow.entityId);
    const tr = el("tr", `matrix-row${pinnedRow ? " pinned" : ""}${selectedRow ? " selected-row" : ""}`);
    tr.dataset.entity = dataRow.entityId;
    tr.style.height = `${rowHeight(layout, dataRow)}px`;
    tr.append(buildEntityCell(dataRow, ctx, tr));

    for (const column of columns) {
      const cell = dataRow.cells.find((item) => item.columnKey === column.key);
      if (!cell) continue;
      const td = el("td", `diff-cell status-${cell.status}`);
      td.dataset.col = column.key;
      td.dataset.entity = dataRow.entityId;
      const selected = selectedCells.has(cellKey(dataRow.entityId, column.key));
      if (selected) td.classList.add("selected-cell");
      if (cell.status !== "same") td.style.backgroundColor = statusBackground(cell.status);
      else td.style.backgroundColor = "#fff";
      td.append(buildCellContent(dataRow, column, cell, ctx, selected));
      tr.append(td);
    }
    body.append(tr);
  }
  return body;
}

function statusBackground(status) {
  if (status === "changed") return "#fffaf0";
  if (status === "only-left") return "#fff5f5";
  if (status === "only-right") return "#f1fcfa";
  return "#fff";
}

function buildEntityCell(dataRow, ctx, tr) {
  const { layout, selection } = ctx;
  const td = el("td", "entity-cell");
  const inner = el("div", "entity-inner");
  const check = el("input", "row-check");
  check.type = "checkbox";
  check.checked = selection.entities.includes(dataRow.entityId);
  check.dataset.entity = dataRow.entityId;
  check.dataset.label = dataRow.label;
  check.setAttribute("aria-label", `选择实体 ${dataRow.entityId}`);

  const pin = button(
    `row-pin${layout.pinnedRows.includes(dataRow.entityId) ? " pinned" : ""}`,
    layout.pinnedRows.includes(dataRow.entityId) ? "★" : "☆",
    layout.pinnedRows.includes(dataRow.entityId) ? "取消固定该行" : "固定该行",
  );
  pin.dataset.entity = dataRow.entityId;
  pin.setAttribute("aria-label", pin.title);

  const text = el("div", "entity-text");
  text.append(el("span", "entity-id", dataRow.entityId));
  text.append(el("span", "entity-name", dataRow.label));
  const badges = el("div", "entity-badges");
  if (!dataRow.rightPresent) badges.append(el("span", "mini-badge only-left", "仅 A"));
  if (!dataRow.leftPresent) badges.append(el("span", "mini-badge only-right", "仅 B"));
  if (dataRow.changed > 0) badges.append(el("span", "mini-badge changed", `${dataRow.changed} 变更`));
  if (dataRow.onlyLeft > 0) badges.append(el("span", "mini-badge only-left", `${dataRow.onlyLeft} 仅 A`));
  if (dataRow.onlyRight > 0) badges.append(el("span", "mini-badge only-right", `${dataRow.onlyRight} 仅 B`));
  const rowNotes = notesForRow(ctx.noteIndex, dataRow.entityId).length;
  if (rowNotes > 0) badges.append(el("span", "mini-badge note", `备注 ${rowNotes}`));
  if (dataRow.changed + dataRow.onlyLeft + dataRow.onlyRight === 0) {
    badges.append(el("span", "mini-badge", "无差异"));
  }
  text.append(badges);

  inner.append(check, pin, text);
  td.append(inner);
  const rowResize = el("div", "row-resize");
  attachRowResize(rowResize, tr, dataRow.entityId, ctx);
  td.append(rowResize);
  return td;
}

function buildCellContent(dataRow, column, cell, ctx, selected) {
  const { comparison, noteIndex, handlers } = ctx;
  const fragment = document.createDocumentFragment();
  const check = el("input", "cell-check");
  check.type = "checkbox";
  check.checked = selected;
  check.dataset.entity = dataRow.entityId;
  check.dataset.col = column.key;
  check.dataset.label = `${dataRow.label} · ${column.label}`;
  check.setAttribute("aria-label", `选择 ${dataRow.entityId} 的 ${column.label}`);
  fragment.append(check);

  const body = el("div", "cell-body");
  const head = el("div", "cell-head");
  if (cell.status !== "same") {
    head.append(el("span", `cell-status ${cell.status}`, STATUS_LABELS[cell.status]));
  } else {
    head.append(el("span"));
  }
  const notes = notesForCell(noteIndex, dataRow.entityId, column.key);
  if (notes.length > 0) {
    const chip = button("cell-note-chip", `注 ${notes.length}`, notes.map((note) => note.text).join("\n"));
    chip.dataset.entity = dataRow.entityId;
    chip.dataset.col = column.key;
    head.append(chip);
  }
  body.append(head);

  const pair = el("div", "value-pair");
  if (cell.status === "changed") {
    const left = el("span", "cell-value left", valueText(cell.left, column));
    left.title = `A ${comparison.left.id}: ${valueText(cell.left, column)}`;
    const right = el("span", "cell-value right", valueText(cell.right, column));
    right.title = `B ${comparison.right.id}: ${valueText(cell.right, column)}`;
    pair.append(left, el("span", "value-arrow", "→"), right);
  } else if (cell.status === "only-left") {
    const left = el("span", "cell-value left only", valueText(cell.left, column));
    left.title = `仅 A ${comparison.left.id} 存在`;
    pair.append(left, el("span", "value-arrow", "· B 缺失"));
  } else if (cell.status === "only-right") {
    const right = el("span", "cell-value right only", valueText(cell.right, column));
    right.title = `仅 B ${comparison.right.id} 存在`;
    pair.append(right, el("span", "value-arrow", "A 缺失 ·"));
  } else {
    const value = cell.leftPresent ? cell.left : cell.right;
    pair.append(el("span", "cell-value same", valueText(value, column)));
  }
  body.append(pair);

  const source = el("div", "cell-source");
  source.append(el("span", "", `A ${comparison.left.id}`));
  source.append(el("span", "", `B ${comparison.right.id}`));
  body.append(source);
  fragment.append(body);
  return fragment;
}

function attachColumnResize(handle, host, column, ctx) {
  handle.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    event.stopPropagation();
    const table = host.closest("table");
    if (!table) return;
    const isEntity = !column;
    const startX = event.clientX;
    const startWidth = isEntity
      ? Number(ctx.layout.entityWidth) || 238
      : columnWidth(ctx.layout, column);
    const columns = visibleColumns(ctx.comparison.columns, ctx.layout.filters, ctx.layout.pinnedColumns);
    handle.setPointerCapture(event.pointerId);

    const move = (moveEvent) => {
      const min = isEntity ? 190 : 72;
      const max = isEntity ? 380 : 520;
      const width = Math.min(max, Math.max(min, Math.round(startWidth + moveEvent.clientX - startX)));
      if (isEntity) {
        ctx.layout.entityWidth = width;
        const col = table.querySelector("colgroup col:first-child");
        if (col) col.style.width = `${width}px`;
      } else {
        ctx.layout.columnWidths[column.key] = width;
        const col = table.querySelector(`colgroup col[data-col="${column.key}"]`);
        if (col) col.style.width = `${width}px`;
      }
      const total = (Number(ctx.layout.entityWidth) || 238)
        + columns.reduce((sum, item) => sum + columnWidth(ctx.layout, item), 0);
      table.style.width = `${total}px`;
      applyStickyColumns(table, columns, ctx.layout);
    };
    const end = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", end);
      handle.removeEventListener("pointercancel", end);
      if (handle.hasPointerCapture(event.pointerId)) handle.releasePointerCapture(event.pointerId);
      ctx.handlers.commitLayout(isEntity ? "调整实体列宽" : `调整列宽 ${column.label}`);
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", end);
    handle.addEventListener("pointercancel", end);
  });
}

function attachRowResize(handle, tr, entityId, ctx) {
  handle.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    event.stopPropagation();
    const table = tr.closest("table");
    if (!table) return;
    const startY = event.clientY;
    const startHeight = tr.getBoundingClientRect().height;
    handle.setPointerCapture(event.pointerId);
    const move = (moveEvent) => {
      const height = Math.min(260, Math.max(46, Math.round(startHeight + moveEvent.clientY - startY)));
      ctx.layout.rowHeights[entityId] = height;
      tr.style.height = `${height}px`;
      applyPinnedRowOffsets(table, ctx.visibleRows, ctx.layout);
    };
    const end = () => {
      handle.removeEventListener("pointermove", move);
      handle.removeEventListener("pointerup", end);
      handle.removeEventListener("pointercancel", end);
      if (handle.hasPointerCapture(event.pointerId)) handle.releasePointerCapture(event.pointerId);
      ctx.handlers.commitLayout(`调整行高 ${entityId}`);
    };
    handle.addEventListener("pointermove", move);
    handle.addEventListener("pointerup", end);
    handle.addEventListener("pointercancel", end);
  });
}

function applyStickyColumns(table, columns, layout) {
  const pinned = new Set(layout.pinnedColumns);
  let left = Number(layout.entityWidth) || 238;
  for (const column of columns) {
    const isPinned = pinned.has(column.key);
    const nodes = table.querySelectorAll(`[data-col="${column.key}"]`);
    for (const node of nodes) {
      if (node.tagName === "COL") continue;
      node.classList.toggle("pinned-col", isPinned);
      if (isPinned) node.style.left = `${left}px`;
      else node.style.left = "";
    }
    if (isPinned) left += columnWidth(layout, column);
  }
}

function applyPinnedRowOffsets(table, visibleRows, layout) {
  const headerHeight = table.tHead ? table.tHead.getBoundingClientRect().height : 54;
  const pinned = new Set(layout.pinnedRows);
  let top = headerHeight;
  for (const row of visibleRows) {
    if (!pinned.has(row.entityId)) continue;
    const tr = table.querySelector(`tbody tr[data-entity="${row.entityId}"]`);
    if (!tr) continue;
    tr.style.top = `${top}px`;
    top += tr.getBoundingClientRect().height || rowHeight(layout, row);
  }
}
