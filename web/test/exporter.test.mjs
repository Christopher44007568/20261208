import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadTreeFromFs } from './helpers.mjs';
import { runFullValidation } from '../js/engine.js';
import {
  ExportGateError,
  preparePackage,
  deliverToDirectory,
} from '../js/exporter.js';
import { readZip, writeZip } from '../js/zip.js';
import { verifyConsistency } from '../js/manifest.js';
import { addFile, getFile, listPaths, MANIFEST_NAME } from '../js/tree.js';

test('zip round trip preserves bytes and CRC integrity', () => {
  const entries = [
    { path: 'a.txt', bytes: 'hello' },
    { path: 'nested/b.txt', bytes: new Uint8Array([9, 8, 7]) },
  ];
  const zipBytes = writeZip(entries);
  const parsed = readZip(zipBytes);
  assert.deepEqual(parsed.map((e) => e.path), ['a.txt', 'nested/b.txt']);
  assert.equal(new TextDecoder().decode(parsed[0].bytes), 'hello');
  assert.deepEqual([...parsed[1].bytes], [9, 8, 7]);
});

test('corrupt zip payload is rejected by CRC verification', () => {
  const entries = [{ path: 'a.txt', bytes: 'abcdef123456' }];
  const zipBytes = writeZip(entries);
  // Local header (30) + name (5) is where the stored payload begins.
  const payloadStart = 30 + entries[0].path.length;
  zipBytes[payloadStart] ^= 0xff;
  assert.throws(() => readZip(zipBytes), /CRC mismatch/);
});

test('clean export assembles a verified package', async () => {
  const tree = await loadTreeFromFs('testdata/clean-export');
  const report = await runFullValidation(tree);
  const pkg = await preparePackage(tree, report);

  assert.equal(pkg.entries.length, listPaths(tree).length);
  const parsed = readZip(pkg.zipBytes);
  assert.equal(parsed.length, pkg.entries.length);
  assert.ok(parsed.some((e) => e.path === MANIFEST_NAME));

  const consistency = await verifyConsistency(treeFromEntries(pkg.entries));
  assert.equal(consistency.ok, true);
});

test('export gate blocks when error findings remain', async () => {
  const tree = await loadTreeFromFs('testdata/sample-export');
  const report = await runFullValidation(tree);
  await assert.rejects(preparePackage(tree, report), ExportGateError);
});

test('package fails closed when directory and manifest disagree',
  async () => {
    const tree = await loadTreeFromFs('testdata/clean-export');
    const report = await runFullValidation(tree);
    addFile(tree, 'unlisted/tamper.txt', 'late addition');
    await assert.rejects(
      preparePackage(tree, report),
      (err) => err instanceof ExportGateError &&
        err.failureBranch === 'consistency-mismatch' &&
        err.details.mismatches.some(
          (m) => m.failureBranch === 'manifest-unlisted-file'),
    );
  });

test('directory delivery rolls back partial writes on failure', async () => {
  const tree = await loadTreeFromFs('testdata/clean-export');
  const report = await runFullValidation(tree);
  const pkg = await preparePackage(tree, report);
  const written = new Map();
  const writer = {
    writeFile: async (path, bytes) => {
      if (path.endsWith('styles.css')) throw new Error('disk full');
      written.set(path, bytes);
    },
    removeFile: async (path) => written.delete(path),
  };
  await assert.rejects(deliverToDirectory(pkg, writer), /rolled back/);
  assert.equal(written.size, 0,
    'all partial writes must be removed during rollback');
});

test('unsupported browser delivery degrades instead of partial output',
  async () => {
    const tree = await loadTreeFromFs('testdata/clean-export');
    const report = await runFullValidation(tree);
    const pkg = await preparePackage(tree, report);
    await assert.rejects(
      async () => {
        const { deliverToBrowser } = await import('../js/exporter.js');
        deliverToBrowser(pkg, { document: undefined, URL: undefined });
      },
      (err) => err instanceof ExportGateError &&
        err.failureBranch === 'capability-degraded',
    );
  });

function treeFromEntries(entries) {
  return {
    rootName: 'rebuilt',
    files: new Map(entries.map((entry) => [
      entry.path,
      { path: entry.path, bytes: entry.bytes },
    ])),
  };
}
