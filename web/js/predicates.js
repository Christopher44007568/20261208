import { fieldByKey } from './schema.js';

export function toFiniteNumber(value) {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (trimmed === '') return null;
  const parsed = Number(trimmed);
  return Number.isFinite(parsed) ? parsed : null;
}

export function toDateTimestamp(value) {
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value.getTime();
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  if (typeof value !== 'string' || value.trim() === '') return null;
  const parsed = Date.parse(value.trim());
  return Number.isFinite(parsed) ? parsed : null;
}

export function isBlankValue(value) {
  if (value === null || value === undefined) return true;
  if (typeof value === 'string') return value.trim() === '';
  if (Array.isArray(value)) return value.length === 0;
  return false;
}

function compareText(actual, expected, operator) {
  const left = actual === null || actual === undefined ? '' : String(actual);
  const right = String(expected ?? '');
  switch (operator) {
    case 'eq': return left === right;
    case 'neq': return left !== right;
    case 'contains': return left.includes(right);
    case 'not_contains': return !left.includes(right);
    case 'starts_with': return left.startsWith(right);
    case 'ends_with': return left.endsWith(right);
    default: return false;
  }
}

function compareNumber(actualValue, condition) {
  const actual = toFiniteNumber(actualValue);
  if (actual === null) return { match: false, error: '记录中的字段值不是有效数值' };

  if (condition.operator === 'between') {
    const min = toFiniteNumber(condition.min);
    const max = toFiniteNumber(condition.max);
    if (min === null || max === null) return { match: false, error: '区间边界不是有效数值' };
    return { match: actual >= min && actual <= max };
  }

  const expected = toFiniteNumber(condition.value);
  if (expected === null) return { match: false, error: '条件值不是有效数值' };
  switch (condition.operator) {
    case 'eq': return { match: actual === expected };
    case 'neq': return { match: actual !== expected };
    case 'gt': return { match: actual > expected };
    case 'gte': return { match: actual >= expected };
    case 'lt': return { match: actual < expected };
    case 'lte': return { match: actual <= expected };
    default: return { match: false, error: `不支持的数值运算符 ${condition.operator}` };
  }
}

function compareDate(actualValue, condition) {
  const actual = toDateTimestamp(actualValue);
  if (actual === null) return { match: false, error: '记录中的日期不是有效日期' };
  if (condition.operator === 'between') {
    const min = toDateTimestamp(condition.min);
    const max = toDateTimestamp(condition.max);
    if (min === null || max === null) return { match: false, error: '日期区间边界无效' };
    return { match: actual >= min && actual <= max };
  }
  const expected = toDateTimestamp(condition.value);
  if (expected === null) return { match: false, error: '条件日期无效' };
  switch (condition.operator) {
    case 'eq': return { match: Date.parse(String(actualValue)) === Date.parse(String(condition.value)) };
    case 'gt': return { match: actual > expected };
    case 'gte': return { match: actual >= expected };
    case 'lt': return { match: actual < expected };
    case 'lte': return { match: actual <= expected };
    default: return { match: false, error: `不支持的日期运算符 ${condition.operator}` };
  }
}

export function matchCondition(condition, record) {
  const field = fieldByKey(condition.field);
  const actual = record?.[condition.field];

  if (condition.operator === 'is_empty') return { match: isBlankValue(actual) };
  if (condition.operator === 'not_empty') return { match: !isBlankValue(actual) };

  if (!field) return { match: false, error: `未知字段 ${condition.field}` };

  if (field.type === 'number') return compareNumber(actual, condition);
  if (field.type === 'date') return compareDate(actual, condition);

  if (field.type === 'tags') {
    const tags = Array.isArray(actual) ? actual.map(String) : [];
    const wanted = String(condition.value ?? '');
    const has = tags.includes(wanted);
    return { match: condition.operator === 'contains' ? has : !has };
  }

  if (field.type === 'enum') {
    const current = actual === null || actual === undefined ? '' : String(actual);
    if (condition.operator === 'in') {
      const values = new Set((condition.values ?? []).map(String));
      return { match: values.has(current) };
    }
    if (condition.operator === 'not_in') {
      const values = new Set((condition.values ?? []).map(String));
      return { match: !values.has(current) };
    }
    return { match: compareText(current, condition.value, condition.operator) };
  }

  return { match: compareText(actual, condition.value, condition.operator) };
}
