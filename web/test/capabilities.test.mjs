import { test } from 'node:test';
import assert from 'node:assert/strict';
import { detectCapabilities, degradedFindings } from '../js/capabilities.js';
import { runFullValidation } from '../js/engine.js';
import { loadTreeFromFs } from './helpers.mjs';
import { FAILURE_BRANCH } from '../js/version.js';

test('Node runtime detects crypto and fetch support', () => {
  const caps = detectCapabilities();
  assert.equal(caps.features.sha256.supported, true);
  assert.equal(caps.features.fetchApi.supported, true);
  for (const state of Object.values(caps.features)) {
    if (!state.supported) assert.ok(state.safeDegradation);
  }
});

test('degraded capabilities emit provenance findings', () => {
  const findings = degradedFindings({
    features: {
      sha256: { supported: false, safeDegradation: 'use fingerprints' },
      zipDelivery: { supported: true, safeDegradation: null },
    },
  });
  assert.equal(findings.length, 1);
  assert.equal(findings[0].failureBranch,
    FAILURE_BRANCH.CAPABILITY_DEGRADED);
  assert.equal(findings[0].detail.feature, 'sha256');
});

test('engine works with an explicitly degraded hasher', async () => {
  const tree = await loadTreeFromFs('testdata/clean-export');
  const degradedHasher = async (bytes) => ({
    algorithm: 'legacy-fingerprint',
    degraded: true,
    value: `fp:${bytes.length}`,
  });
  const { buildManifest, manifestAsBytes } = await import('../js/manifest.js');
  const { addFile, MANIFEST_NAME } = await import('../js/tree.js');
  const degradedManifest = await buildManifest(tree, {
    hasher: degradedHasher,
  });
  addFile(tree, MANIFEST_NAME, manifestAsBytes(degradedManifest));
  const report = await runFullValidation(tree, { hasher: degradedHasher });
  const degraded = report.findings.filter(
    (f) => f.failureBranch === FAILURE_BRANCH.HASH_DEGRADED);
  assert.equal(degraded.length, 1);
});
