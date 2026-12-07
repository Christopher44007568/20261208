import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { importLegacyResult, replayResult } from '../js/provenance.js';
import { FAILURE_BRANCH, SEVERITY } from '../js/version.js';

test('legacy result is migrated with source, version and failure branches',
  async () => {
    const raw = await readFile('testdata/legacy-result.json', 'utf8');
    const report = importLegacyResult(raw, { origin: 'unit-test' });

    assert.equal(report.schema, 'exportguard-report/1');
    assert.equal(report.mode, 'legacy-import');
    assert.equal(report.provenance.legacyFormat,
      'offline-export-policy/0.9');
    assert.equal(report.provenance.originVersion, '0.9.3');
    assert.equal(report.provenance.source.origin, 'unit-test');
    assert.equal(report.provenance.source.originalFormat,
      'offline-export-policy/0.9');

    const branches = report.provenance.failureBranches;
    assert.ok(branches.includes(FAILURE_BRANCH.MISSING_LOCAL_TARGET));
    assert.ok(branches.includes(FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE));
    assert.ok(branches.includes(FAILURE_BRANCH.SCRIPT_URI));
    assert.ok(branches.includes(FAILURE_BRANCH.MANIFEST_MISSING));
  });

test('legacy severity and unknown branches map safely', async () => {
  const raw = await readFile('testdata/legacy-result.json', 'utf8');
  const report = importLegacyResult(raw);

  const fatal = report.findings.find(
    (f) => f.failureBranch === FAILURE_BRANCH.MANIFEST_MISSING);
  assert.equal(fatal.severity, SEVERITY.ERROR);

  const warn = report.findings.find(
    (f) => f.failureBranch === FAILURE_BRANCH.EVAL_LIKE);
  assert.equal(warn.severity, SEVERITY.WARNING);

  const unknown = report.findings.find(
    (f) => f.failureBranch === FAILURE_BRANCH.LEGACY_UNKNOWN);
  assert.ok(unknown, 'forward-compatible branch must be preserved as unknown');
  assert.equal(unknown.detail.legacyBranch, 'mystery_branch_from_future');
  assert.equal(unknown.detail.legacy, true);
});

test('every migrated finding retains its legacy origin detail', async () => {
  const raw = await readFile('testdata/legacy-result.json', 'utf8');
  const report = importLegacyResult(raw);
  for (const finding of report.findings) {
    assert.equal(finding.detail.legacy, true);
    assert.ok(finding.detail.legacyBranch);
    assert.equal(finding.detail.originalFormat,
      'offline-export-policy/0.9');
  }
});

test('replay preserves provenance and annotates failure branches',
  async () => {
    const raw = await readFile('testdata/legacy-result.json', 'utf8');
    const imported = importLegacyResult(raw);
    const replayed = replayResult(imported, { reason: 'audit' });

    assert.equal(replayed.mode, 'replay');
    assert.equal(replayed.provenance.source.type, 'replay');
    assert.equal(replayed.provenance.source.replayReason, 'audit');
    assert.equal(replayed.provenance.source.replayedFrom, imported.reportId);
    assert.equal(replayed.provenance.originVersion, '0.9.3');
    assert.deepEqual(
      [...replayed.provenance.failureBranches].sort(),
      [...imported.provenance.failureBranches].sort(),
    );
    assert.ok(replayed.findings.every((f) => f.detail.replayed === true));
  });

test('unknown schema and un-replayable reports are rejected', () => {
  assert.throws(() => importLegacyResult({ schema: 'something/2' }),
    /unrecognized legacy report schema/);
  assert.throws(() => replayResult({ schema: 'old' }),
    /only current-schema reports can be replayed/);
});
