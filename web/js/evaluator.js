import { matchCondition } from './predicates.js';
import { validateQuery } from './validator.js';
import { findNode } from './path-utils.js';

export function evaluateQuery(query, records = []) {
  return new IncrementalQueryEvaluator(records).evaluate(query);
}

export class IncrementalQueryEvaluator {
  constructor(records = []) {
    this.records = records;
    this.cache = new Map();
    this.root = null;
    this.lastStats = {
      recomputedNodeIds: [], reusedNodeIds: [], predicateEvaluations: 0,
      groupRecomputes: 0, referenceRecomputes: 0, blocked: false,
    };
    this.lastResult = null;
  }

  clearCache() {
    this.cache.clear();
  }

  evaluate(query) {
    this.root = query?.root ?? null;
    const validation = validateQuery(query);
    const stats = {
      recomputedNodeIds: [],
      reusedNodeIds: [],
      predicateEvaluations: 0,
      groupRecomputes: 0,
      referenceRecomputes: 0,
      blocked: validation.cycles.length > 0,
    };
    this.lastStats = stats;

    if (validation.cycles.length > 0 || !this.root) {
      const result = {
        count: 0,
        matchedIds: [],
        rows: [],
        validation,
        diagnostics: validation.diagnostics,
        stats,
        blocked: true,
      };
      this.lastResult = result;
      return result;
    }

    const matched = this.nodeSet(this.root);
    const matchedIds = [...matched];
    const rows = this.records.filter((record) => matched.has(record.id));
    const result = {
      count: matchedIds.length,
      matchedIds,
      rows,
      validation,
      diagnostics: validation.diagnostics,
      stats,
      blocked: false,
    };
    this.lastResult = result;
    return result;
  }

  remember(node, key, set, kind) {
    const cached = this.cache.get(node.id);
    if (cached && cached.key === key) {
      this.lastStats.reusedNodeIds.push(node.id);
      return cached.set;
    }
    this.cache.set(node.id, { key, set });
    this.lastStats.recomputedNodeIds.push(node.id);
    if (kind === 'group') this.lastStats.groupRecomputes += 1;
    if (kind === 'reference') this.lastStats.referenceRecomputes += 1;
    return set;
  }

  conditionSet(node) {
    const key = JSON.stringify([
      node.field, node.operator, node.value, node.min, node.max, node.values,
    ]);
    const cached = this.cache.get(node.id);
    if (cached && cached.key === key) {
      this.lastStats.reusedNodeIds.push(node.id);
      return cached.set;
    }

    const set = new Set();
    for (const record of this.records) {
      this.lastStats.predicateEvaluations += 1;
      const outcome = matchCondition(node, record);
      if (outcome.match) set.add(record.id);
    }
    return this.remember(node, key, set, 'condition');
  }

  groupSet(node) {
    const childSets = [];
    const childKeys = [];
    for (const child of node.children ?? []) {
      const childSet = this.nodeSet(child);
      childSets.push(childSet);
      childKeys.push(this.cache.get(child.id)?.key ?? null);
    }
    const key = JSON.stringify({ logic: node.logic, childKeys });
    const cached = this.cache.get(node.id);
    if (cached && cached.key === key) {
      this.lastStats.reusedNodeIds.push(node.id);
      return cached.set;
    }

    let set;
    if ((node.children ?? []).length === 0) {
      set = new Set();
    } else if (node.logic === 'or') {
      set = new Set();
      for (const childSet of childSets) {
        for (const id of childSet) set.add(id);
      }
    } else {
      set = new Set(childSets[0]);
      for (let index = 1; index < childSets.length; index += 1) {
        for (const id of [...set]) {
          if (!childSets[index].has(id)) set.delete(id);
        }
      }
    }
    return this.remember(node, key, set, 'group');
  }

  referenceSet(node) {
    const target = findNode(this.root, node.refId);
    if (!target) {
      const key = `missing:${node.refId}`;
      return this.remember(node, key, new Set(), 'reference');
    }
    const targetSet = this.nodeSet(target.node);
    const targetKey = this.cache.get(target.node.id)?.key ?? null;
    const key = `reference:${node.refId}:${targetKey}`;
    return this.remember(node, key, targetSet, 'reference');
  }

  nodeSet(node) {
    if (!node || typeof node !== 'object') return new Set();
    if (node.kind === 'condition') return this.conditionSet(node);
    if (node.kind === 'reference') return this.referenceSet(node);
    return this.groupSet(node);
  }
}
