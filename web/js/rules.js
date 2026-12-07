// The four policy categories. Each checker returns Finding objects carrying
// the exact failure branch needed for provenance and legacy replay.

import {
  extractAnchorHrefs,
  extractCssReferences,
  extractHtmlReferences,
  extractScriptBlocks,
  findEvalLike,
} from './scan.js';
import { diagnoseReference } from './diagnose.js';
import {
  cssPaths,
  decodeText,
  getFile,
  htmlPaths,
  jsPaths,
  readManifest,
  MANIFEST_NAME,
} from './tree.js';
import { joinPath, referenceKind } from './paths.js';
import { CATEGORY, FAILURE_BRANCH, SEVERITY } from './version.js';

let findingSeq = 0;

function finding(category, ruleCode, severity, failureBranch, path, message,
  detail = {}) {
  findingSeq += 1;
  return {
    id: `f${findingSeq.toString(36)}-${failureBranch}`,
    category,
    ruleCode,
    severity,
    failureBranch,
    path,
    message,
    detail,
    fixable: Boolean(detail.fixable),
  };
}

// 1. Resource paths: every src/href/srcset/url() that must resolve locally.
export function checkResourcePaths(tree) {
  const findings = [];

  for (const path of htmlPaths(tree)) {
    const html = decodeText(getFile(tree, path));
    for (const ref of extractHtmlReferences(html)) {
      if (ref.kind === 'inline-handler') continue;
      // Anchors belong to the link-target policy.
      if (ref.tag === 'a' && ref.attribute === 'href') continue;
      const verdict = diagnoseReference(tree, path, ref.value);
      if (verdict?.blocking) {
        findings.push(finding(
          CATEGORY.RESOURCE_PATHS,
          `RES_${snake(verdict.failureBranch).toUpperCase()}`,
          SEVERITY.ERROR,
          verdict.failureBranch,
          path,
          `${ref.attribute}="${ref.value}": ${verdict.message}`,
          { reference: ref.value, ...verdict },
        ));
      }
    }
  }

  for (const path of cssPaths(tree)) {
    const css = decodeText(getFile(tree, path));
    for (const ref of extractCssReferences(css)) {
      const verdict = diagnoseReference(tree, path, ref.value);
      if (verdict?.blocking) {
        findings.push(finding(
          CATEGORY.RESOURCE_PATHS,
          `RES_${snake(verdict.failureBranch).toUpperCase()}`,
          SEVERITY.ERROR,
          verdict.failureBranch,
          path,
          `url("${ref.value}"): ${verdict.message}`,
          { reference: ref.value, ...verdict },
        ));
      }
    }
  }
  return findings;
}

// 2. Link targets: anchors, image maps and form navigation destinations.
export function checkLinkTargets(tree) {
  const findings = [];
  for (const path of htmlPaths(tree)) {
    const html = decodeText(getFile(tree, path));
    for (const anchor of extractAnchorHrefs(html)) {
      if (anchor.href === null) {
        findings.push(finding(
          CATEGORY.LINK_TARGETS, 'LINK_MISSING_HREF', SEVERITY.WARNING,
          FAILURE_BRANCH.MISSING_LOCAL_TARGET, path,
          'anchor without href is inert in the offline package',
          { anchorIndex: anchor.index },
        ));
        continue;
      }
      const verdict = diagnoseReference(tree, path, anchor.href, {
        allowExternal: true,
      });
      if (!verdict || verdict.failureBranch === FAILURE_BRANCH.REFERENCE_OK) {
        continue;
      }
      const severity = verdict.blocking ? SEVERITY.ERROR : SEVERITY.WARNING;
      findings.push(finding(
        CATEGORY.LINK_TARGETS,
        `LINK_${snake(verdict.failureBranch).toUpperCase()}`,
        severity,
        verdict.failureBranch,
        path,
        `href="${anchor.href}": ${verdict.message}`,
        { reference: anchor.href, ...verdict },
      ));
    }
  }
  return findings;
}

function snake(value) {
  return String(value).replace(/-/g, '_');
}

// Re-exported for the engine's incremental scope calculation.
export { joinPath, referenceKind };

// 3. Script residue: inline handlers, inline script blocks, eval-like calls
// and bundled local script files (offline HTML exports must be static).
export function checkScriptResidue(tree) {
  const findings = [];

  for (const path of htmlPaths(tree)) {
    const html = decodeText(getFile(tree, path));

    for (const ref of extractHtmlReferences(html)) {
      if (ref.kind !== 'inline-handler') continue;
      findings.push(finding(
        CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_INLINE_HANDLER', SEVERITY.ERROR,
        FAILURE_BRANCH.INLINE_HANDLER, path,
        `${ref.tag} uses inline handler ${ref.attribute}`,
        { reference: ref.attribute, fixable: true },
      ));
    }

    for (const block of extractScriptBlocks(html)) {
      if (block.external) {
        const kind = referenceKind(block.src || '');
        if (kind === 'relative' || kind === 'root-absolute') {
          const resolved = kind === 'root-absolute'
            ? block.src.replace(/^\/+/, '')
            : joinPath(path, block.src);
          findings.push(finding(
            CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_LOCAL_FILE', SEVERITY.ERROR,
            FAILURE_BRANCH.LOCAL_SCRIPT_FILE, path,
            `local script file "${block.src}" remains in the export`,
            { reference: block.src, resolvedPath: resolved, fixable: true },
          ));
        }
        else if (kind === 'script-uri' || kind === 'external' ||
                 kind === 'protocol-relative') {
          findings.push(finding(
            CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_REMOTE_TAG', SEVERITY.ERROR,
            FAILURE_BRANCH.EXTERNAL_RESOURCE, path,
            `remote script tag "${block.src}" cannot load offline`,
            { reference: block.src, fixable: true },
          ));
        }
        continue;
      }
      if (block.body.trim()) {
        findings.push(finding(
          CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_INLINE_BLOCK', SEVERITY.ERROR,
          FAILURE_BRANCH.INLINE_SCRIPT, path,
          'inline <script> block must be removed for a static export',
          { blockIndex: block.index, fixable: true },
        ));
        for (const hit of findEvalLike(block.body)) {
          findings.push(finding(
            CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_EVAL_LIKE', SEVERITY.ERROR,
            FAILURE_BRANCH.EVAL_LIKE, path,
            `eval-like construct "${hit.snippet.trim()}" inside script block`,
            { snippet: hit.snippet, fixable: true },
          ));
        }
      }
    }
  }

  for (const path of jsPaths(tree)) {
    const code = decodeText(getFile(tree, path));
    findings.push(finding(
      CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_JS_ASSET', SEVERITY.ERROR,
      FAILURE_BRANCH.LOCAL_SCRIPT_FILE, path,
      'JavaScript asset shipped inside a static offline export',
      { fixable: true },
    ));
    for (const hit of findEvalLike(code)) {
      findings.push(finding(
        CATEGORY.SCRIPT_RESIDUE, 'SCRIPT_EVAL_LIKE', SEVERITY.WARNING,
        FAILURE_BRANCH.EVAL_LIKE, path,
        `eval-like construct "${hit.snippet.trim()}"`,
        { snippet: hit.snippet },
      ));
    }
  }
  return findings;
}

// 4. Manifest: existence, parseability, entry-for-file/file-for-entry parity,
// and hash verification (degrades to fingerprints when crypto is missing).
export function checkManifest(tree, capabilities) {
  const findings = [];
  const manifest = readManifest(tree);
  if (!manifest) {
    findings.push(finding(
      CATEGORY.MANIFEST, 'MANIFEST_MISSING', SEVERITY.ERROR,
      FAILURE_BRANCH.MANIFEST_MISSING, MANIFEST_NAME,
      'export manifest is absent; regenerate before export',
      { fixable: true },
    ));
    return findings;
  }
  if (manifest.__parseError) {
    findings.push(finding(
      CATEGORY.MANIFEST, 'MANIFEST_PARSE_ERROR', SEVERITY.ERROR,
      FAILURE_BRANCH.MANIFEST_PARSE_ERROR, MANIFEST_NAME,
      'manifest is not valid JSON',
      { fixable: true },
    ));
    return findings;
  }

  const entries = new Map(
    (manifest.entries || []).map((entry) => [entry.path, entry]));
  const onDisk = new Set(tree.files.keys());

  for (const [path, entry] of entries) {
    if (!onDisk.has(path)) {
      findings.push(finding(
        CATEGORY.MANIFEST, 'MANIFEST_ENTRY_MISSING', SEVERITY.ERROR,
        FAILURE_BRANCH.MANIFEST_ENTRY_MISSING, MANIFEST_NAME,
        `manifest lists "${path}" but the file is not in the export`,
        { entryPath: path, fixable: true },
      ));
    }
  }
  for (const path of onDisk) {
    if (path === MANIFEST_NAME) continue;
    if (!entries.has(path)) {
      findings.push(finding(
        CATEGORY.MANIFEST, 'MANIFEST_UNLISTED_FILE', SEVERITY.ERROR,
        FAILURE_BRANCH.MANIFEST_UNLISTED_FILE, path,
        `file "${path}" is not listed in the manifest`,
        { entryPath: path, fixable: true },
      ));
    }
  }

  const hashState = capabilities?.features?.sha256;
  const degradedHash = manifest.hashDegraded === true ||
    (hashState && !hashState.supported);
  if (degradedHash) {
    findings.push(finding(
      CATEGORY.MANIFEST, 'MANIFEST_HASH_DEGRADED', SEVERITY.WARNING,
      FAILURE_BRANCH.HASH_DEGRADED, MANIFEST_NAME,
      'SHA-256 unavailable; manifest verification uses legacy fingerprints',
      { safeDegradation: hashState.safeDegradation },
    ));
  }
  return findings;
}

// verifyManifestHashes performs byte-level hash comparison and is async
// because Web Crypto digest returns a promise.
export async function verifyManifestHashes(tree, hasher) {
  const manifest = readManifest(tree);
  if (!manifest || manifest.__parseError || !Array.isArray(manifest.entries)) {
    return [];
  }
  const findings = [];
  for (const entry of manifest.entries) {
    const file = getFile(tree, entry.path);
    if (!file) continue;
    const actual = await hasher(file.bytes);
    const expected = entry.hash?.value;
    if (expected && actual.value !== expected) {
      findings.push(finding(
        CATEGORY.MANIFEST, 'MANIFEST_HASH_MISMATCH', SEVERITY.ERROR,
        FAILURE_BRANCH.HASH_MISMATCH, entry.path,
        `content hash for "${entry.path}" does not match the manifest`,
        { expected, actual: actual.value, degraded: actual.degraded,
          fixable: true },
      ));
    }
  }
  return findings;
}
