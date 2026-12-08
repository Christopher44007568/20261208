import { SAMPLE_DATA } from './sample-data.generated.js';

export const FIELDS = SAMPLE_DATA.fields;

export const FIELD_MAP = new Map(FIELDS.map((field) => [field.key, field]));

export const OPERATORS = {
  text: [
    { value: 'eq', label: '等于', needsValue: true },
    { value: 'neq', label: '不等于', needsValue: true },
    { value: 'contains', label: '包含', needsValue: true },
    { value: 'not_contains', label: '不包含', needsValue: true },
    { value: 'starts_with', label: '开头是', needsValue: true },
    { value: 'ends_with', label: '结尾是', needsValue: true },
    { value: 'is_empty', label: '为空', needsValue: false },
    { value: 'not_empty', label: '非空', needsValue: false },
  ],
  enum: [
    { value: 'eq', label: '等于', needsValue: true },
    { value: 'neq', label: '不等于', needsValue: true },
    { value: 'in', label: '属于任一', needsValues: true },
    { value: 'not_in', label: '不属于任一', needsValues: true },
  ],
  number: [
    { value: 'eq', label: '等于', needsValue: true },
    { value: 'neq', label: '不等于', needsValue: true },
    { value: 'gt', label: '大于', needsValue: true },
    { value: 'gte', label: '大于等于', needsValue: true },
    { value: 'lt', label: '小于', needsValue: true },
    { value: 'lte', label: '小于等于', needsValue: true },
    { value: 'between', label: '数值区间', needsRange: true },
  ],
  date: [
    { value: 'eq', label: '日期等于', needsValue: true },
    { value: 'gt', label: '晚于', needsValue: true },
    { value: 'gte', label: '晚于或等于', needsValue: true },
    { value: 'lt', label: '早于', needsValue: true },
    { value: 'lte', label: '早于或等于', needsValue: true },
    { value: 'between', label: '日期区间', needsRange: true },
  ],
  tags: [
    { value: 'contains', label: '包含标签', needsValue: true },
    { value: 'not_contains', label: '不包含标签', needsValue: true },
    { value: 'is_empty', label: '标签为空', needsValue: false },
    { value: 'not_empty', label: '标签非空', needsValue: false },
  ],
};

export function fieldByKey(key) {
  return FIELD_MAP.get(key) ?? null;
}

export function operatorsForField(field) {
  if (!field) return OPERATORS.text;
  return OPERATORS[field.type] ?? OPERATORS.text;
}

export function operatorMeta(field, operator) {
  return operatorsForField(field).find((item) => item.value === operator) ?? null;
}

export function fieldLabel(key) {
  return fieldByKey(key)?.label ?? key;
}

export function operatorLabel(fieldKey, operator) {
  const field = fieldByKey(fieldKey);
  return operatorMeta(field, operator)?.label ?? operator;
}

export function optionLabel(fieldKey, value) {
  const field = fieldByKey(fieldKey);
  return field?.options?.find((option) => option.value === value)?.label ?? value;
}

export function defaultOperatorForField(field) {
  return operatorsForField(field)[0]?.value ?? 'eq';
}
