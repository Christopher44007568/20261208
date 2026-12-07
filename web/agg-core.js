// 前端纯逻辑模块：不接触 DOM，可在 Node 下直接单元测试。

export const METHOD_LABELS = {
  count: "计数",
  sum: "求和",
  avg: "平均值",
  min: "最小值",
  max: "最大值",
  unique: "唯一值",
};

export const STATUS_LABELS = {
  value: "已计算",
  zero: "真实零值",
  empty: "无样本区间",
  missing: "样本数值全缺失",
  gap: "依赖缺口",
};

export function cellKey(cell) {
  return `${cell.rowKey}||${cell.colKey}`;
}

// 渲染文本：真实零值显示 0；无样本与缺失使用不同符号，绝不渲染成 0。
export function renderCell(cell) {
  switch (cell.status) {
    case "zero":
      return { text: "0", className: "zero", title: titleOf(cell) };
    case "empty":
      return { text: "—", className: "empty", title: titleOf(cell) };
    case "missing":
      return { text: "⊘", className: "missing", title: titleOf(cell) };
    case "gap":
      return { text: "⚠", className: "gap", title: cell.note || titleOf(cell) };
    default:
      return { text: formatNumber(cell.value), className: "value", title: titleOf(cell) };
  }
}

export function formatNumber(v) {
  if (v === null || v === undefined) return "—";
  const rounded = Math.abs(v) < 1e-9 ? 0 : Math.round(v * 100) / 100;
  return String(rounded);
}

function titleOf(cell) {
  const parts = [
    `状态：${STATUS_LABELS[cell.status] || cell.status}`,
    `口径：${METHOD_LABELS[cell.method] || cell.method}`,
    `样本：${cell.samples}`,
    `缺失数值：${cell.missing}`,
  ];
  if (cell.unique) parts.push(`唯一负责人：${cell.unique}`);
  if (cell.note) parts.push(cell.note);
  return parts.join("\n");
}

// 将增量补丁合并进现有单元格表，只替换受影响单元格；其余保持不动。
export function mergePatch(cells, patch) {
  const map = new Map(cells.map((c) => [cellKey(c), c]));
  for (const next of patch.cells) {
    map.set(cellKey(next), next);
  }
  return [...map.values()];
}

// 按行列键排序，保证表格渲染顺序稳定。
export function sortCells(cells) {
  return [...cells].sort((a, b) => {
    if (a.rowKey !== b.rowKey) return a.rowKey.localeCompare(b.rowKey, "zh");
    return a.colKey.localeCompare(b.colKey, "zh");
  });
}

// 依据筛选配置判断轴成员路径是否被隐藏（祖先隐藏则后代同样隐藏）。
export function isPathHidden(path, hiddenPaths) {
  return hiddenPaths.some((hidden) =>
    hidden.every((segment, i) => segment === path[i])
  );
}

export function defaultConfig() {
  return {
    measure: "amount",
    leafMethod: "sum",
    rowMethod: "sum",
    colMethod: "sum",
    hiddenRows: [],
    hiddenCols: [],
    revision: 0,
  };
}
