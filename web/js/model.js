import { defaultOperatorForField, fieldByKey } from './schema.js';

export const QUERY_VERSION = 1;

let sequence = 0;

export function uid(prefix = 'node') {
  sequence += 1;
  const random = Math.random().toString(36).slice(2, 8);
  return `${prefix}_${Date.now().toString(36)}_${sequence}_${random}`;
}

export function cloneJson(value) {
  return JSON.parse(JSON.stringify(value));
}

export function createCondition(fieldKey = 'amount', overrides = {}) {
  const field = fieldByKey(fieldKey);
  const operator = overrides.operator ?? defaultOperatorForField(field);
  return {
    id: uid('c'),
    kind: 'condition',
    field: fieldKey,
    operator,
    value: '',
    min: '',
    max: '',
    values: [],
    ...overrides,
  };
}

export function createGroup(logic = 'and', children = []) {
  return { id: uid('g'), kind: 'group', logic, children };
}

export function createReference(refId, overrides = {}) {
  return { id: uid('r'), kind: 'reference', refId, ...overrides };
}

export function createQuery(name = '未命名查询', root = createGroup('and', [])) {
  return { version: QUERY_VERSION, name, root };
}

export function defaultQuery() {
  return {
    version: QUERY_VERSION,
    name: '高价值年轻客户',
    root: {
      id: 'root',
      kind: 'group',
      logic: 'and',
      children: [
        {
          id: 'g_channel_or',
          kind: 'group',
          logic: 'or',
          children: [
            { id: 'c_channel_web_app', kind: 'condition', field: 'channel', operator: 'in', values: ['web', 'app'], value: '', min: '', max: '' },
            { id: 'c_status_paid', kind: 'condition', field: 'status', operator: 'eq', value: 'paid', min: '', max: '', values: [] },
          ],
        },
        { id: 'c_amount_range', kind: 'condition', field: 'amount', operator: 'between', min: '200', max: '1000', value: '', values: [] },
        { id: 'c_age_range', kind: 'condition', field: 'age', operator: 'between', min: '25', max: '45', value: '', values: [] },
        { id: 'c_score_min', kind: 'condition', field: 'score', operator: 'gte', value: '70', min: '', max: '', values: [] },
      ],
    },
  };
}

export function problemQuery() {
  return {
    version: QUERY_VERSION,
    name: '路径诊断演练',
    root: {
      id: 'root',
      kind: 'group',
      logic: 'and',
      children: [
        {
          id: 'g_conflict',
          kind: 'group',
          logic: 'and',
          children: [
            { id: 'c_amount_low', kind: 'condition', field: 'amount', operator: 'between', min: '100', max: '200', value: '', values: [] },
            { id: 'c_amount_high', kind: 'condition', field: 'amount', operator: 'between', min: '300', max: '400', value: '', values: [] },
          ],
        },
        { id: 'g_empty', kind: 'group', logic: 'and', children: [] },
        { id: 'c_bad_age', kind: 'condition', field: 'age', operator: 'between', min: 'abc', max: '40', value: '', values: [] },
      ],
    },
  };
}

export function cycleQuery() {
  return {
    version: QUERY_VERSION,
    name: '循环依赖演练',
    root: {
      id: 'root',
      kind: 'group',
      logic: 'and',
      children: [
        {
          id: 'g_cycle_a',
          kind: 'group',
          logic: 'and',
          children: [
            { id: 'c_score_ok', kind: 'condition', field: 'score', operator: 'gte', value: '70', min: '', max: '', values: [] },
            { id: 'r_to_b', kind: 'reference', refId: 'g_cycle_b' },
          ],
        },
        {
          id: 'g_cycle_b',
          kind: 'group',
          logic: 'or',
          children: [
            { id: 'c_status_paid_cycle', kind: 'condition', field: 'status', operator: 'eq', value: 'paid', min: '', max: '', values: [] },
            { id: 'r_to_a', kind: 'reference', refId: 'g_cycle_a' },
          ],
        },
      ],
    },
  };
}

export const QUERY_TEMPLATES = [
  { id: 'default', label: '健康嵌套样例', build: defaultQuery },
  { id: 'problems', label: '冲突/空组/无效值', build: problemQuery },
  { id: 'cycle', label: '循环依赖样例', build: cycleQuery },
  { id: 'blank', label: '空白根分组', build: () => createQuery('空白查询', createGroup('and', [])) },
];
