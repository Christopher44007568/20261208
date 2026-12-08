import { fieldByKey, operatorMeta } from './schema.js';
import { collectGroups, walkNodes } from './path-utils.js';
import { toFiniteNumber, toDateTimestamp } from './predicates.js';

let diagnosticSequence = 0;

export function createDiagnostic(input) {
  diagnosticSequence += 1;
  return {
    id: input.id ?? `diag_${diagnosticSequence}`,
    code: input.code,
    severity: input.severity ?? 'error',
    nodeId: input.nodeId ?? null,
    path: input.path ?? '$',
    fieldPath: input.fieldPath ?? null,
    message: input.message,
    suggestion: input.suggestion ?? '',
    relatedNodeId: input.relatedNodeId ?? null,
    relatedPath: input.relatedPath ?? null,
    cycle: input.cycle ?? null,
    nodeOrder: input.nodeOrder ?? Number.MAX_SAFE_INTEGER,
  };
}

function validateCondition(node, context, diagnostics, orderMap) {
  const { path } = context;
  const order = orderMap.get(node.id) ?? 0;
  const field = fieldByKey(node.field);

  if (!field) {
    diagnostics.push(createDiagnostic({
      code: 'unknown_field', nodeId: node.id, path, nodeOrder: order,
      message: `字段 ${node.field} 不在本地样例字段表中。`,
      suggestion: '请重新选择有效字段。',
    }));
    return;
  }

  const meta = operatorMeta(field, node.operator);
  if (!meta) {
    diagnostics.push(createDiagnostic({
      code: 'operator_field_conflict', nodeId: node.id, path, nodeOrder: order,
      message: `运算符“${node.operator}”与字段“${field.label}”的类型不兼容。`,
      suggestion: '请选择该字段支持的运算符。',
    }));
  }

  if (meta?.needsValue) {
    const raw = node.value;
    const blank = raw === null || raw === undefined || String(raw).trim() === '';
    if (blank) {
      diagnostics.push(createDiagnostic({
        code: 'missing_value', nodeId: node.id, path, fieldPath: `${path}.value`, nodeOrder: order,
        message: `${field.label}的${meta.label}条件缺少比较值。`,
        suggestion: '请输入或选择一个值。',
      }));
    } else if (field.type === 'number' && toFiniteNumber(raw) === null) {
      diagnostics.push(createDiagnostic({
        code: 'invalid_number', nodeId: node.id, path, fieldPath: `${path}.value`, nodeOrder: order,
        message: `${field.label}的条件值“${raw}”不是有效数值。`,
        suggestion: '请输入有限数字，例如 200 或 3.5。',
      }));
    } else if (field.type === 'date' && toDateTimestamp(raw) === null) {
      diagnostics.push(createDiagnostic({
        code: 'invalid_date', nodeId: node.id, path, fieldPath: `${path}.value`, nodeOrder: order,
        message: `${field.label}的日期值“${raw}”无效。`,
        suggestion: '请使用 YYYY-MM-DD 日期。',
      }));
    } else if (field.type === 'enum' && !field.options?.some((option) => option.value === raw)) {
      diagnostics.push(createDiagnostic({
        code: 'invalid_option', nodeId: node.id, path, fieldPath: `${path}.value`, nodeOrder: order,
        message: `枚举值“${raw}”不属于字段“${field.label}”。`,
        suggestion: '请从下拉选项中选择。',
      }));
    }
  }

  if (meta?.needsValues) {
    const values = Array.isArray(node.values) ? node.values : [];
    if (values.length === 0) {
      diagnostics.push(createDiagnostic({
        code: 'empty_value_list', nodeId: node.id, path, fieldPath: `${path}.values`, nodeOrder: order,
        message: `${field.label}的“${meta.label}”没有选择任何枚举值。`,
        suggestion: '至少选择一个选项。',
      }));
    }
    for (const value of values) {
      if (!field.options?.some((option) => option.value === value)) {
        diagnostics.push(createDiagnostic({
          code: 'invalid_option', nodeId: node.id, path, fieldPath: `${path}.values`, nodeOrder: order,
          message: `枚举值“${value}”不属于字段“${field.label}”。`,
        }));
      }
    }
  }

  if (meta?.needsRange) {
    const checkBound = (raw, suffix, boundName) => {
      if (raw === null || raw === undefined || String(raw).trim() === '') {
        diagnostics.push(createDiagnostic({
          code: 'missing_range_bound', nodeId: node.id, path, fieldPath: `${path}.${suffix}`, nodeOrder: order,
          message: `${field.label}数值区间缺少${boundName}。`,
          suggestion: '请填写区间两端。',
        }));
        return null;
      }
      const parsed = field.type === 'date' ? toDateTimestamp(raw) : toFiniteNumber(raw);
      if (parsed === null) {
        diagnostics.push(createDiagnostic({
          code: field.type === 'date' ? 'invalid_date' : 'invalid_number',
          nodeId: node.id, path, fieldPath: `${path}.${suffix}`, nodeOrder: order,
          message: `${field.label}区间${boundName}“${raw}”不是有效${field.type === 'date' ? '日期' : '数值'}。`,
          suggestion: field.type === 'date' ? '请使用 YYYY-MM-DD。' : '请输入有限数字。',
        }));
      }
      return parsed;
    };
    const min = checkBound(node.min, 'min', '下界');
    const max = checkBound(node.max, 'max', '上界');
    if (min !== null && max !== null && min > max) {
      diagnostics.push(createDiagnostic({
        code: 'range_reversed', nodeId: node.id, path, fieldPath: `${path}.min`, nodeOrder: order,
        message: `${field.label}区间反向：下界 ${node.min} 大于上界 ${node.max}。`,
        suggestion: '交换上下界或修改数值。',
      }));
    }
  }
}

function detectCycles(root, diagnostics, orderMap) {
  const references = [];
  walkNodes(root, (node, context) => {
    if (node.kind === 'reference') {
      references.push({ node, ...context, ownerId: context.parent?.id ?? null });
    }
  });
  const groups = collectGroups(root);
  const adjacency = new Map();

  for (const ref of references) {
    if (!ref.node.refId || !groups.has(ref.node.refId)) continue;
    const edge = {
      from: ref.ownerId,
      to: ref.node.refId,
      refId: ref.node.id,
      path: ref.path,
      nodeOrder: orderMap.get(ref.node.id) ?? 0,
    };
    if (!adjacency.has(edge.from)) adjacency.set(edge.from, []);
    adjacency.get(edge.from).push(edge);
  }

  const colors = new Map();
  const groupStack = [];
  const edgeStack = [];

  const dfs = (groupId) => {
    colors.set(groupId, 1);
    groupStack.push(groupId);
    for (const edge of adjacency.get(groupId) ?? []) {
      if (colors.get(edge.to) === 1) {
        const start = groupStack.indexOf(edge.to);
        const groupIds = [...groupStack.slice(start), edge.to];
        const cycleEdges = [...edgeStack.slice(start), edge];
        const closing = cycleEdges[cycleEdges.length - 1];
        diagnostics.push(createDiagnostic({
          code: 'cyclic_dependency',
          severity: 'error',
          nodeId: closing.refId,
          path: closing.path,
          nodeOrder: closing.nodeOrder,
          message: `检测到组间循环依赖：${groupIds.join(' → ')}；环在引用节点 ${closing.refId}（${closing.path}）闭合。`,
          suggestion: '断开一个引用，或把被引用分组直接嵌套到当前树。',
          cycle: { groupIds, referenceIds: cycleEdges.map((item) => item.refId), paths: cycleEdges.map((item) => item.path) },
        }));
      } else if (!colors.has(edge.to)) {
        edgeStack.push(edge);
        dfs(edge.to);
        edgeStack.pop();
      }
    }
    groupStack.pop();
    colors.set(groupId, 2);
  };

  for (const groupId of groups.keys()) {
    if (!colors.has(groupId)) dfs(groupId);
  }
}

function numericConstraint(node) {
  const field = fieldByKey(node.field);
  if (!field || field.type !== 'number') return null;
  if (node.operator === 'between') {
    const low = toFiniteNumber(node.min);
    const high = toFiniteNumber(node.max);
    if (low === null || high === null) return null;
    return { kind: 'interval', low: { value: Math.min(low, high), inclusive: true }, high: { value: Math.max(low, high), inclusive: true } };
  }
  const value = toFiniteNumber(node.value);
  if (value === null) return null;
  if (node.operator === 'eq') return { kind: 'interval', low: { value, inclusive: true }, high: { value, inclusive: true } };
  if (node.operator === 'gte') return { kind: 'interval', low: { value, inclusive: true }, high: null };
  if (node.operator === 'gt') return { kind: 'interval', low: { value, inclusive: false }, high: null };
  if (node.operator === 'lte') return { kind: 'interval', low: null, high: { value, inclusive: true } };
  if (node.operator === 'lt') return { kind: 'interval', low: null, high: { value, inclusive: false } };
  if (node.operator === 'neq') return { kind: 'neq', value };
  return null;
}

function intervalsOverlap(a, b) {
  if (a.low && b.high) {
    if (a.low.value > b.high.value) return false;
    if (a.low.value === b.high.value && (!a.low.inclusive || !b.high.inclusive)) return false;
  }
  if (b.low && a.high) {
    if (b.low.value > a.high.value) return false;
    if (b.low.value === a.high.value && (!b.low.inclusive || !a.high.inclusive)) return false;
  }
  return true;
}

function constraintsConflict(a, b) {
  if (a.kind === 'neq' && b.kind === 'interval') {
    return b.low?.value === b.high?.value && b.low.inclusive && b.high.inclusive && b.low.value === a.value;
  }
  if (b.kind === 'neq' && a.kind === 'interval') {
    return a.low?.value === a.high?.value && a.low.inclusive && a.high.inclusive && a.low.value === b.value;
  }
  if (a.kind === 'interval' && b.kind === 'interval') return !intervalsOverlap(a, b);
  return false;
}

function detectRuleConflicts(root, diagnostics, orderMap) {
  const conditions = [];
  walkNodes(root, (node, context) => {
    if (node.kind !== 'condition') return;
    const groupAncestors = context.ancestors?.filter((item) => item.kind === 'group') ?? [];
    conditions.push({ node, context, groupAncestors, constraint: numericConstraint(node) });
  });

  for (let i = 0; i < conditions.length; i += 1) {
    for (let j = i + 1; j < conditions.length; j += 1) {
      const left = conditions[i];
      const right = conditions[j];
      if (left.node.field !== right.node.field) continue;
      const conjunctive = [...left.groupAncestors, ...right.groupAncestors]
        .every((group) => group.logic === 'and');
      if (!conjunctive) continue;

      const field = fieldByKey(left.node.field);
      let conflict = false;
      if (left.constraint && right.constraint) conflict = constraintsConflict(left.constraint, right.constraint);

      if (!conflict && field?.type === 'enum' && left.node.operator === 'eq' && right.node.operator === 'eq') {
        conflict = String(left.node.value) !== String(right.node.value);
      }
      if (!conflict) continue;

      const pairs = [
        [left, right],
        [right, left],
      ];
      for (const [current, other] of pairs) {
        diagnostics.push(createDiagnostic({
          id: `rule_conflict_${current.node.id}_${other.node.id}`,
          code: 'rule_conflict',
          nodeId: current.node.id,
          path: current.context.path,
          nodeOrder: orderMap.get(current.node.id) ?? 0,
          message: `规则冲突：“${field?.label ?? current.node.field}”约束与 ${other.context.path}（${other.node.id}）互斥，同一 AND 路径无法同时满足。`,
          suggestion: '放宽其中一个区间、改为 OR 分组，或删除互斥条件。',
          relatedNodeId: other.node.id,
          relatedPath: other.context.path,
        }));
      }
    }
  }
}

export function validateQuery(query) {
  const diagnostics = [];
  const orderMap = new Map();
  let order = 0;
  if (!query || !query.root || typeof query.root !== 'object') {
    diagnostics.push(createDiagnostic({ code: 'missing_root', path: '$', message: '查询缺少根分组。' }));
    return { valid: false, diagnostics, cycles: [] };
  }

  walkNodes(query.root, (node) => {
    orderMap.set(node.id, order);
    order += 1;
  });

  walkNodes(query.root, (node, context) => {
    if (node.kind === 'group') {
      if (!['and', 'or'].includes(node.logic)) {
        diagnostics.push(createDiagnostic({ code: 'invalid_logic', nodeId: node.id, path: context.path, nodeOrder: orderMap.get(node.id), message: `分组关系“${node.logic}”无效，只支持 AND/OR。` }));
      }
      if (!Array.isArray(node.children) || node.children.length === 0) {
        diagnostics.push(createDiagnostic({
          code: 'empty_group', nodeId: node.id, path: context.path, nodeOrder: orderMap.get(node.id),
          message: `空分组位于 ${context.path}（节点 ${node.id}），其中没有字段条件或子分组。`,
          suggestion: '添加条件、嵌套分组或引用分组；也可以删除该空分组。',
        }));
      }
    } else if (node.kind === 'condition') {
      validateCondition(node, context, diagnostics, orderMap);
    } else if (node.kind === 'reference') {
      if (!node.refId || typeof node.refId !== 'string') {
        diagnostics.push(createDiagnostic({ code: 'missing_reference', nodeId: node.id, path: context.path, nodeOrder: orderMap.get(node.id), message: '引用节点没有选择目标分组。' }));
      }
    }
  });

  const groups = collectGroups(query.root);
  walkNodes(query.root, (node, context) => {
    if (node.kind === 'reference' && node.refId && !groups.has(node.refId)) {
      diagnostics.push(createDiagnostic({ code: 'missing_reference_target', nodeId: node.id, path: context.path, nodeOrder: orderMap.get(node.id), message: `引用目标分组 ${node.refId} 不存在。`, suggestion: '选择当前树中存在的分组。' }));
    }
  });

  detectCycles(query.root, diagnostics, orderMap);
  detectRuleConflicts(query.root, diagnostics, orderMap);
  diagnostics.sort((a, b) => a.nodeOrder - b.nodeOrder || a.path.localeCompare(b.path) || a.code.localeCompare(b.code));
  const cycles = diagnostics.filter((item) => item.code === 'cyclic_dependency').map((item) => item.cycle);
  return {
    valid: !diagnostics.some((item) => item.severity === 'error'),
    diagnostics,
    cycles,
    errorCount: diagnostics.filter((item) => item.severity === 'error').length,
  };
}
