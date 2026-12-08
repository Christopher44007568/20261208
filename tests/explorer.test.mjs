import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  CheckpointHistory,
  conditionSignature,
  sameConditions,
  cloneConditions,
} from '../web/js/history.js';
import { buildExploreUrl } from '../web/js/api.js';
import { renderChips, renderFacets, renderAudit, renderResults, checkpointLabel } from '../web/js/render.js';

const weatherInclude = { facetKey: 'domain', value: 'weather', mode: 'include' };
const csvExclude = { facetKey: 'format', value: 'csv', mode: 'exclude' };

test('condition signature is order-independent and mode-sensitive', () => {
  const a = [weatherInclude, csvExclude];
  const b = [csvExclude, weatherInclude];
  assert.equal(conditionSignature(a), conditionSignature(b));
  assert.ok(sameConditions(a, b));
  const flipped = [{ ...weatherInclude, mode: 'exclude' }, csvExclude];
  assert.notEqual(conditionSignature(a), conditionSignature(flipped));
  assert.deepEqual(cloneConditions(a), a);
  assert.notEqual(cloneConditions(a)[0], a[0]);
});

test('checkpoint history deduplicates identical states and restores by id', () => {
  const h = new CheckpointHistory();
  const first = h.record({ conditions: [], resultCount: 26, label: '初始快照（无条件）' });
  assert.equal(first.created, true);
  assert.equal(h.items.length, 1);

  const w = h.record({ conditions: [weatherInclude], resultCount: 7, label: '包含·气象监测' });
  assert.equal(w.created, true);
  const again = h.record({ conditions: [csvExclude, weatherInclude], resultCount: 4 });
  assert.equal(again.created, true);
  const dup = h.record({ conditions: [weatherInclude, csvExclude], resultCount: 4 });
  assert.equal(dup.created, false);
  assert.equal(dup.checkpoint.id, again.checkpoint.id);
  assert.equal(h.items.length, 3);

  const restored = h.restore(first.checkpoint.id);
  assert.ok(restored);
  assert.deepEqual(restored.conditions, []);
  assert.equal(h.currentId, first.checkpoint.id);
  assert.equal(h.restore('missing'), null);
});

test('checkpoint history caps size while retaining the initial checkpoint', () => {
  const h = new CheckpointHistory({ limit: 5 });
  h.record({ conditions: [], resultCount: 26 });
  for (let i = 0; i < 10; i += 1) {
    h.record({ conditions: [{ facetKey: 'f', value: `v${i}`, mode: 'include' }], resultCount: i });
  }
  assert.ok(h.items.length <= 5);
  assert.equal(h.items[0].conditions.length, 0);
});

test('buildExploreUrl encodes repeated conditions and fault', () => {
  assert.equal(buildExploreUrl({}), '/api/explore');
  const url = buildExploreUrl({ conditions: [weatherInclude, csvExclude], fault: 'upstream' });
  assert.match(url, /^\/api\/explore\?/);
  assert.match(url, /c=domain\.weather\.include/);
  assert.match(url, /c=format\.csv\.exclude/);
  assert.match(url, /fault=upstream/);
});

const fixturePayload = {
  snapshot: { id: 'snap-1', digest: 'abcdef1234567890', recordCount: 3 },
  resultCount: 1,
  totalCount: 3,
  records: [
    { id: 'ds-001', rank: 0, title: '气象观测 <b>x</b>', source: { name: '气象中心', feed: 'w/v1' },
      values: { domain: ['weather'], region: ['overseas'] } },
  ],
  facets: [
    { key: 'domain', label: '数据领域', activeCount: 1, options: [
      { value: 'weather', label: '气象监测', count: 1, state: 'include', available: true, source: { name: '气象中心', feed: 'w/v1' }, blockers: [] },
      { value: 'energy', label: '能源电力', count: 0, state: 'none', available: false, skipped: true,
        skipReason: '上游 403 跳过', reason: '上游 403 跳过',
        source: { name: '电网公司', feed: 'g/v1' }, blockers: [] },
    ] },
    { key: 'region', label: '覆盖区域', activeCount: 0, options: [
      { value: 'overseas', label: '海外', count: 0, state: 'none', available: false,
        reason: '移除条件「包含 数据领域「气象监测」」后可恢复 2 条。',
        source: { name: 'UN M49', feed: 'm49' },
        blockers: [{ facetKey: 'domain', facetLabel: '数据领域', value: 'weather', valueLabel: '气象监测',
          mode: 'include', modeLabel: '包含', restoredCount: 2, reason: '移除条件后可恢复 2 条候选记录。',
          source: { name: '气象中心', feed: 'w/v1' } }] },
    ] },
  ],
  activeChips: [
    { facetKey: 'domain', facetLabel: '数据领域', value: 'weather', valueLabel: '气象监测',
      mode: 'include', modeLabel: '包含', label: '包含 数据领域「气象监测」', skipped: false,
      source: { name: '气象中心', feed: 'w/v1' } },
    { facetKey: 'domain', facetLabel: '数据领域', value: 'energy', valueLabel: '能源电力',
      mode: 'include', modeLabel: '包含', label: '包含 数据领域「能源电力」', skipped: true,
      source: { name: '电网公司', feed: 'g/v1' } },
  ],
  skipAudit: [
    { kind: 'payload_skipped', facetKey: 'domain', facetLabel: '数据领域', value: 'energy',
      valueLabel: '能源电力', selected: true, count: 0, reason: '上游 403 跳过',
      source: { name: '电网公司', feed: 'g/v1' }, blockers: [] },
    { kind: 'unavailable', facetKey: 'region', facetLabel: '覆盖区域', value: 'overseas',
      valueLabel: '海外', selected: false, count: 0, reason: '被气象条件阻断',
      source: { name: 'UN M49', feed: 'm49' }, blockers: [] },
  ],
};

test('renderers keep unavailable and skipped options visible with reason/source', () => {
  const facetsHtml = renderFacets(fixturePayload);
  assert.match(facetsHtml, /能源电力/);
  assert.match(facetsHtml, /上游跳过/);
  assert.match(facetsHtml, /上游 403 跳过/);
  assert.match(facetsHtml, /电网公司/);
  assert.match(facetsHtml, /海外/);
  assert.match(facetsHtml, /移除条件「包含 数据领域「气象监测」」后可恢复 2 条/);
  assert.match(facetsHtml, /data-act="set-mode"[^>]*data-mode="include"/);
  assert.match(facetsHtml, /data-act="info"/);
  // Unavailable rows must not be removed or hidden from the DOM string.
  assert.match(facetsHtml, /opt-row is-unavailable/);
});

test('chips always render removable controls including skipped selected values', () => {
  const chipsHtml = renderChips(fixturePayload);
  assert.equal((chipsHtml.match(/data-act="remove"/g) || []).length, 2);
  assert.match(chipsHtml, /chip-skip-tag/);
  assert.match(chipsHtml, /已跳过/);
  assert.match(chipsHtml, /data-act="clear-all"/);
});

test('audit drawer separates skipped and unavailable with sources', () => {
  const auditHtml = renderAudit(fixturePayload);
  assert.match(auditHtml, /上游声明的跳过项/);
  assert.match(auditHtml, /因其他条件而不可用/);
  assert.match(auditHtml, /kind-payload_skipped/);
  assert.match(auditHtml, /kind-unavailable/);
  assert.match(auditHtml, /定位到分面选项/);
});

test('results escape record titles and render stable ids', () => {
  const html = renderResults(fixturePayload);
  assert.match(html, /data-record-id="ds-001"/);
  assert.match(html, /气象观测 &lt;b&gt;x&lt;\/b&gt;/);
  assert.match(html, /稳定序/);
});

test('checkpoint label summarizes conditions', () => {
  assert.equal(checkpointLabel([], fixturePayload), '初始快照（无条件）');
  const label = checkpointLabel([weatherInclude], fixturePayload);
  assert.match(label, /包含/);
  assert.match(label, /气象监测/);
});
