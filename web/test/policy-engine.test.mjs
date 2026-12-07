import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadTreeFromFs, findingBranches, findingsByBranch } from './helpers.mjs';
import { runFullValidation, revalidate } from '../js/engine.js';
import { applyFixes } from '../js/fixers.js';
import { addFile, getFile, MANIFEST_NAME } from '../js/tree.js';
import { decodeText } from '../js/tree.js';
import { CATEGORY, FAILURE_BRANCH, SEVERITY } from '../js/version.js';

test('clean export fixture passes every policy category', async () => {
  const tree = await loadTreeFromFs('testdata/clean-export');
  const report = await runFullValidation(tree);
  const errors = report.findings.filter((f) => f.severity === SEVERITY.ERROR);
  assert.equal(errors.length, 0,
    `unexpected errors: ${JSON.stringify(errors, null, 2)}`);
  assert.equal(report.status, 'passed');
  assert.equal(report.schema, 'exportguard-report/1');
  assert.ok(report.provenance.engineVersion);
  assert.ok(Array.isArray(report.provenance.failureBranches));
});

test('sample export fires every expected failure branch', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const report = await runFullValidation(tree);
  assert.equal(report.status, 'failed');
  const branches = new Set(findingBranches(report));

  for (const expected of [
    FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE,
    FAILURE_BRANCH.MISSING_LOCAL_TARGET,
    FAILURE_BRANCH.EXTERNAL_RESOURCE,
    FAILURE_BRANCH.PATH_ESCAPES_ROOT,
    FAILURE_BRANCH.SCRIPT_URI,
    FAILURE_BRANCH.INLINE_HANDLER,
    FAILURE_BRANCH.INLINE_SCRIPT,
    FAILURE_BRANCH.EVAL_LIKE,
    FAILURE_BRANCH.LOCAL_SCRIPT_FILE,
    FAILURE_BRANCH.MANIFEST_ENTRY_MISSING,
    FAILURE_BRANCH.MANIFEST_UNLISTED_FILE,
    FAILURE_BRANCH.HASH_MISMATCH,
  ]) {
    assert.ok(branches.has(expected),
      `expected failure branch ${expected}; got ${[...branches].join(', ')}`);
  }
});

test('findings carry stable category and rule metadata', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const report = await runFullValidation(tree);
  for (const finding of report.findings) {
    assert.ok(Object.values(CATEGORY).includes(finding.category));
    assert.ok(finding.ruleCode.length > 0);
    assert.ok(finding.failureBranch);
    assert.ok(Object.values(SEVERITY).includes(finding.severity));
  }
});

test('root-absolute reference with an existing target is still flagged',
  async () => {
    const tree = await loadTreeFromFs('testdata/sample-export');
    const report = await runFullValidation(tree);
    const flagged = findingsByBranch(
      report, FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE);
    const logo = flagged.find((f) => f.detail.reference === '/assets/logo.png');
    assert.ok(logo, 'existing root-absolute target must still be flagged');
    assert.equal(logo.detail.targetExists, true);
    assert.equal(logo.fixable, true);
  });

test('auto-fixes produce a tree that revalidates cleanly', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const first = await runFullValidation(tree);
  const fixable = first.findings.filter((f) => f.fixable);
  assert.ok(fixable.length > 3);

  const result = await applyFixes(tree, fixable);
  assert.ok(result.affectedPaths.includes(MANIFEST_NAME));
  assert.ok(result.affectedPaths.includes('index.html'));

  const second = await runFullValidation(result.tree);
  const remaining = second.findings.filter(
    (f) => f.severity === SEVERITY.ERROR);
  const branches = remaining.map((f) => f.failureBranch);
  // Missing/external targets cannot be auto-fixed; everything fixable is gone.
  assert.ok(!branches.includes(FAILURE_BRANCH.INLINE_HANDLER));
  assert.ok(!branches.includes(FAILURE_BRANCH.INLINE_SCRIPT));
  assert.ok(!branches.includes(FAILURE_BRANCH.LOCAL_SCRIPT_FILE));
  assert.ok(!branches.includes(FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE));
  assert.ok(branches.includes(FAILURE_BRANCH.MISSING_LOCAL_TARGET));
});

test('incremental revalidation only reruns affected categories', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const first = await runFullValidation(tree);

  addFile(tree, 'assets/missing.png', new Uint8Array([1, 2, 3]));
  const second = await revalidate(first, tree, ['assets/missing.png']);
  assert.equal(second.mode, 'incremental');
  assert.deepEqual(second.revalidation.rerunCategories.sort(),
    [CATEGORY.MANIFEST]);
  assert.ok(second.revalidation.changedPaths.includes('assets/missing.png'));
  // Findings from untouched categories survive the merge.
  const scriptFindings = second.findings.filter(
    (f) => f.category === CATEGORY.SCRIPT_RESIDUE);
  assert.ok(scriptFindings.length > 0);
});

test('editing an HTML file reruns path, link and script categories',
  async () => {
    const tree = await loadTreeFromFs('testdata/sample-export');
    const first = await runFullValidation(tree);
    addFile(tree, 'index.html', '<!doctype html><html><body>clean</body></html>');
    const second = await revalidate(first, tree, ['index.html']);
    const rerun = new Set(second.revalidation.rerunCategories);
    assert.ok(rerun.has(CATEGORY.RESOURCE_PATHS));
    assert.ok(rerun.has(CATEGORY.LINK_TARGETS));
    assert.ok(rerun.has(CATEGORY.SCRIPT_RESIDUE));
    assert.ok(rerun.has(CATEGORY.MANIFEST));
  });

test('merge never produces duplicate findings', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const first = await runFullValidation(tree);
  const second = await revalidate(first, tree, ['index.html']);
  const keys = second.findings.map((f) =>
    `${f.category}|${f.failureBranch}|${f.path}|${f.message}`);
  assert.equal(new Set(keys).size, keys.length);
});

test('manifest gate catches a manually corrupted file', async () => {
  const tree = await loadTreeFromFs('testdata/clean-export');
  const file = getFile(tree, 'about.html');
  addFile(tree, 'about.html',
    new TextEncoder().encode(decodeText(file) + '\n<!-- tampered -->'));
  const report = await runFullValidation(tree);
  const mismatch = findingsByBranch(report, FAILURE_BRANCH.HASH_MISMATCH);
  assert.equal(mismatch.length, 1);
  assert.equal(mismatch[0].path, 'about.html');
});
