// Manifest construction and the strict directory<->manifest parity verifier
// that gates every export. The gate never warns-and-continues: any mismatch
// returns a structured failure branch and blocks the package.

import {
  MANIFEST_NAME,
  getFile,
  listPaths,
} from './tree.js';
import { sha256 } from './hash.js';
import { ENGINE_VERSION, FAILURE_BRANCH } from './version.js';

export async function buildManifest(tree, options = {}) {
  const hasher = options.hasher || sha256;
  const entries = [];
  let degraded = false;
  for (const path of listPaths(tree)) {
    if (path === MANIFEST_NAME) continue;
    const file = getFile(tree, path);
    const hash = await hasher(file.bytes);
    if (hash.degraded) degraded = true;
    entries.push({
      path,
      size: file.bytes.length,
      hash: { algorithm: hash.algorithm, value: hash.value },
    });
  }
  return {
    schema: 'exportguard-manifest/1',
    engineVersion: ENGINE_VERSION,
    generatedAt: new Date().toISOString(),
    hashDegraded: degraded,
    entries,
  };
}

export function manifestAsBytes(manifest) {
  return new TextEncoder().encode(`${JSON.stringify(manifest, null, 2)}\n`);
}

// verifyConsistency compares an in-memory package descriptor against its
// manifest entry by entry, re-hashing every byte. Used both pre-export and
// after package assembly so a partial write can never be delivered.
export async function verifyConsistency(tree, hasher = sha256) {
  const manifestFile = getFile(tree, MANIFEST_NAME);
  if (!manifestFile) {
    return {
      ok: false,
      failureBranch: FAILURE_BRANCH.MANIFEST_MISSING,
      mismatches: [],
    };
  }
  let manifest;
  try {
    manifest = JSON.parse(new TextDecoder().decode(manifestFile.bytes));
  } catch {
    return {
      ok: false,
      failureBranch: FAILURE_BRANCH.MANIFEST_PARSE_ERROR,
      mismatches: [],
    };
  }

  const entries = new Map(
    (manifest.entries || []).map((entry) => [entry.path, entry]));
  const onDisk = new Set(
    listPaths(tree).filter((path) => path !== MANIFEST_NAME));
  const mismatches = [];

  for (const path of onDisk) {
    const entry = entries.get(path);
    if (!entry) {
      mismatches.push({
        path,
        failureBranch: FAILURE_BRANCH.MANIFEST_UNLISTED_FILE,
      });
      continue;
    }
    const file = getFile(tree, path);
    if (entry.size !== file.bytes.length) {
      mismatches.push({
        path,
        failureBranch: FAILURE_BRANCH.HASH_MISMATCH,
        reason: 'size differs',
      });
    }
    const hash = await hasher(file.bytes);
    if (entry.hash?.value !== hash.value) {
      mismatches.push({
        path,
        failureBranch: FAILURE_BRANCH.HASH_MISMATCH,
        reason: 'hash differs',
      });
    }
  }
  for (const path of entries.keys()) {
    if (!onDisk.has(path)) {
      mismatches.push({
        path,
        failureBranch: FAILURE_BRANCH.MANIFEST_ENTRY_MISSING,
      });
    }
  }

  return {
    ok: mismatches.length === 0,
    failureBranch: mismatches.length ? 'consistency-mismatch' : null,
    checked: onDisk.size,
    mismatches,
  };
}
