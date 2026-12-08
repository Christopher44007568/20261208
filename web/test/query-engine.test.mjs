import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import {
  defaultQuery, problemQuery, cycleQuery,
  createQuery, createGroup, createCondition,
} from '../js/model.js';
import { validateQuery } from '../js/validator.js';
import { evaluateQuery, IncrementalQueryEvaluator } from '../js/evaluator.js';

const here = dirname(fileURLToPath(import.meta.url));
const samples = JSON.parse(await readFile(join(here, '../../data/samples.json'), 'utf8'));
const records = samples.records;

test('默认嵌套查询在本地样例上得到 8 条且无诊断', () => {
  const result = evaluateQuery(defaultQuery(), records);
  assert.equal(result.count, 8);
  assert.equal(result.diagnostics.length, 0);
  assert.deepEqual(result.matchedIds, [
    'ORD-1001', 'ORD-1002', 'ORD-1005', 'ORD-1006',
    'ORD-1012', 'ORD-1013', 'ORD-1017', 'ORD-1024',
  ]);
});

test('数值区间使用闭区间边界', () => {
  const query = createQuery('边界', createGroup('and', [
    createCondition('amount', { operator: 'between', min: '268', max: '268' }),
  ]));
  const result = evaluateQuery(query, records);
  assert.deepEqual(result.matchedIds, ['ORD-1001']);
});

test('空分组、无效值和反向区间定位到具体路径', () => {
  const validation = validateQuery(problemQuery());
  const byCode = new Map(validation.diagnostics.map((item) => [item.code, item]));
  assert.equal(validation.valid, false);
  assert.equal(byCode.get('empty_group').path, 'root.children[1]');
  assert.equal(byCode.get('empty_group').nodeId, 'g_empty');
  assert.equal(byCode.get('invalid_number').path, 'root.children[2]');
  assert.equal(byCode.get('invalid_number').fieldPath, 'root.children[2].min');
  const conflicts = validation.diagnostics.filter((item) => item.code === 'rule_conflict');
  assert.equal(conflicts.length, 2);
  assert.ok(conflicts.some((item) => item.nodeId === 'c_amount_low' && item.relatedNodeId === 'c_amount_high'));
  assert.ok(conflicts.some((item) => item.path === 'root.children[0].children[0]'));
  assert.ok(conflicts.some((item) => item.relatedPath === 'root.children[0].children[1]'));
});

test('循环依赖返回闭合引用的路径和环链', () => {
  const validation = validateQuery(cycleQuery());
  const cycle = validation.diagnostics.find((item) => item.code === 'cyclic_dependency');
  assert.ok(cycle);
  assert.equal(cycle.nodeId, 'r_to_a');
  assert.equal(cycle.path, 'root.children[1].children[1]');
  assert.deepEqual(cycle.cycle.groupIds, ['g_cycle_a', 'g_cycle_b', 'g_cycle_a']);
  assert.deepEqual(cycle.cycle.referenceIds, ['r_to_b', 'r_to_a']);
  const result = evaluateQuery(cycleQuery(), records);
  assert.equal(result.blocked, true);
  assert.equal(result.count, 0);
});

test('OR 分支中的互斥区间不被判为同一 AND 规则冲突', () => {
  const query = createQuery('或冲突', createGroup('or', [
    createCondition('amount', { operator: 'between', min: '100', max: '200' }),
    createCondition('amount', { operator: 'between', min: '300', max: '400' }),
  ]));
  const validation = validateQuery(query);
  assert.equal(validation.diagnostics.some((item) => item.code === 'rule_conflict'), false);
  const result = evaluateQuery(query, records);
  assert.ok(result.count > 0);
});

test('修改一个节点只重算该条件和祖先分组', () => {
  const evaluator = new IncrementalQueryEvaluator(records);
  const query = defaultQuery();
  evaluator.evaluate(query);
  query.root.children[3].value = '75';
  const result = evaluator.evaluate(query);
  assert.equal(result.count, 6);
  assert.deepEqual(evaluator.lastStats.recomputedNodeIds, ['c_score_min', 'root']);
  assert.equal(evaluator.lastStats.predicateEvaluations, records.length);
  assert.ok(evaluator.lastStats.reusedNodeIds.includes('c_channel_web_app'));
  assert.ok(evaluator.lastStats.reusedNodeIds.includes('g_channel_or'));
});
