// Atomic export pipeline. Nothing is delivered until:
//   1. the policy report has zero blocking errors,
//   2. the manifest matches the directory entry by entry,
//   3. the assembled package re-verifies (entry set + hashes).
// A canceled fix flow or any failed stage rolls back, so a partial package
// can never be produced.

import {
  MANIFEST_NAME,
  addFile,
  cloneTree,
  getFile,
  listPaths,
} from './tree.js';
import { buildManifest, manifestAsBytes, verifyConsistency } from './manifest.js';
import { sha256 } from './hash.js';
import { writeZip } from './zip.js';
import { FAILURE_BRANCH, SEVERITY } from './version.js';

export class ExportGateError extends Error {
  constructor(message, failureBranch, details = {}) {
    super(message);
    this.name = 'ExportGateError';
    this.failureBranch = failureBranch;
    this.details = details;
  }
}

// preparePackage validates and assembles an in-memory package descriptor.
// It performs no I/O, which lets the UI cancel freely before delivery.
export async function preparePackage(tree, report, options = {}) {
  const hasher = options.hasher || sha256;
  assertNoBlockingErrors(report);

  const staged = cloneTree(tree);
  if (options.refreshManifest === true) {
    const manifest = await buildManifest(staged, { hasher });
    addFile(staged, MANIFEST_NAME, manifestAsBytes(manifest));
  }
  const preCheck = await verifyConsistency(staged, hasher);
  if (!preCheck.ok) {
    throw new ExportGateError(
      'pre-export manifest consistency gate failed',
      preCheck.failureBranch,
      { mismatches: preCheck.mismatches },
    );
  }

  const consistency = await verifyConsistency(staged, hasher);
  if (!consistency.ok) {
    throw new ExportGateError(
      'manifest consistency gate failed',
      consistency.failureBranch,
      { mismatches: consistency.mismatches },
    );
  }

  const entries = listPaths(staged).map((path) => ({
    path,
    bytes: new Uint8Array(getFile(staged, path).bytes),
  }));
  const zipBytes = writeZip(entries);
  const packageRecord = {
    packageName: `${tree.rootName || 'offline-export'}.zip`,
    entries,
    zipBytes,
    manifest: JSON.parse(new TextDecoder().decode(
      getFile(staged, MANIFEST_NAME).bytes)),
  };
  await verifyPackageBytes(packageRecord, hasher);
  return packageRecord;
}

function assertNoBlockingErrors(report) {
  if (!report) {
    throw new ExportGateError(
      'no validation report available',
      FAILURE_BRANCH.MANIFEST_MISSING,
    );
  }
  const blockers = report.findings
    .filter((finding) => finding.severity === SEVERITY.ERROR);
  if (blockers.length) {
    throw new ExportGateError(
      `export blocked by ${blockers.length} error finding(s)`,
      blockers[0].failureBranch,
      { findingIds: blockers.map((finding) => finding.id) },
    );
  }
}

// verifyPackageBytes re-reads the produced ZIP and compares it entry by
// entry against the staged tree, re-hashing every payload.
async function verifyPackageBytes(record, hasher) {
  const { readZip } = await import('./zip.js');
  const unzipped = readZip(record.zipBytes);
  if (unzipped.length !== record.entries.length) {
    throw new ExportGateError(
      'package entry count mismatch', 'consistency-mismatch',
      { expected: record.entries.length, actual: unzipped.length },
    );
  }
  const byPath = new Map(unzipped.map((entry) => [entry.path, entry]));
  for (const expected of record.entries) {
    const actual = byPath.get(expected.path);
    if (!actual) {
      throw new ExportGateError(
        `package missing entry ${expected.path}`,
        FAILURE_BRANCH.MANIFEST_ENTRY_MISSING,
      );
    }
    const expectedHash = await hasher(expected.bytes);
    const actualHash = await hasher(actual.bytes);
    if (expectedHash.value !== actualHash.value) {
      throw new ExportGateError(
        `package hash mismatch for ${expected.path}`,
        FAILURE_BRANCH.HASH_MISMATCH,
      );
    }
  }
}

// deliverToBrowser triggers a browser download. Callers that lack blob/URL
// support must check capabilities first; the method throws rather than
// emitting a truncated or empty package.
export function deliverToBrowser(record, options = {}) {
  const doc = options.document || globalThis.document;
  const URLApi = options.URL || globalThis.URL;
  const BlobApi = options.Blob || globalThis.Blob;
  if (typeof doc?.createElement !== 'function' ||
      typeof URLApi?.createObjectURL !== 'function' ||
      typeof BlobApi !== 'function') {
    throw new ExportGateError(
      'browser download unsupported; use validated directory export',
      FAILURE_BRANCH.CAPABILITY_DEGRADED,
    );
  }
  const blob = new BlobApi([record.zipBytes], {
    type: 'application/zip',
  });
  const url = URLApi.createObjectURL(blob);
  const anchor = doc.createElement('a');
  anchor.href = url;
  anchor.download = record.packageName;
  doc.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URLApi.revokeObjectURL(url), 1000);
  return { delivered: true, packageName: record.packageName,
    entryCount: record.entries.length };
}

// deliverToDirectory writes the verified entries via an injected writer
// (FileSystemDirectoryHandle in browsers, fs in tests). A failure removes
// already-written files so the directory never ends up partially exported.
export async function deliverToDirectory(record, writer) {
  const written = [];
  try {
    for (const entry of record.entries) {
      await writer.writeFile(entry.path, entry.bytes);
      written.push(entry.path);
    }
    return { delivered: true, mode: 'directory',
      entryCount: record.entries.length, paths: written };
  } catch (err) {
    for (const path of written.reverse()) {
      try {
        await writer.removeFile(path);
      } catch {
        // best-effort rollback; surface the original error below
      }
    }
    throw new ExportGateError(
      `directory export failed and rolled back: ${err.message}`,
      'delivery-rollback',
      { partialPaths: written },
    );
  }
}
