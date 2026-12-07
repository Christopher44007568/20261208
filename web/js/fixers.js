// Immutable auto-fixers. Every fix returns a new tree plus the set of paths
// that changed, which the engine feeds straight into incremental revalidation
// so only affected files are re-checked.

import {
  MANIFEST_NAME,
  addFile,
  cloneTree,
  decodeText,
  getFile,
  htmlPaths,
  removeFile,
} from './tree.js';
import { buildManifest, manifestAsBytes } from './manifest.js';
import { FAILURE_BRANCH } from './version.js';
import { normalizePath } from './paths.js';

export async function applyFixes(tree, findings, options = {}) {
  const next = cloneTree(tree);
  const affected = new Set();
  const applied = [];
  const skipped = [];

  const byOwner = new Map();
  for (const finding of findings) {
    const owner = finding.path || MANIFEST_NAME;
    if (!byOwner.has(owner)) byOwner.set(owner, []);
    byOwner.get(owner).push(finding);
  }

  for (const [owner, ownerFindings] of byOwner) {
    for (const finding of ownerFindings) {
      const result = await applyOne(next, finding, options);
      if (result.applied) {
        applied.push(finding.id);
        for (const path of result.affectedPaths) affected.add(path);
      } else {
        skipped.push({ id: finding.id, reason: result.reason });
      }
    }
  }

  if (options.regenerateManifest !== false) {
    const manifest = await buildManifest(next, options);
    addFile(next, MANIFEST_NAME, manifestAsBytes(manifest));
    affected.add(MANIFEST_NAME);
  }

  return {
    tree: next,
    affectedPaths: [...affected].sort(),
    appliedFindingIds: applied,
    skipped,
  };
}

async function applyOne(tree, finding, options) {
  switch (finding.failureBranch) {
    case FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE:
      return rewriteRootAbsolute(tree, finding);
    case FAILURE_BRANCH.INLINE_HANDLER:
      return stripInlineHandler(tree, finding);
    case FAILURE_BRANCH.INLINE_SCRIPT:
    case FAILURE_BRANCH.EVAL_LIKE:
      return stripInlineScripts(tree, finding);
    case FAILURE_BRANCH.LOCAL_SCRIPT_FILE:
      return removeLocalScript(tree, finding);
    case FAILURE_BRANCH.MANIFEST_MISSING:
    case FAILURE_BRANCH.MANIFEST_PARSE_ERROR:
    case FAILURE_BRANCH.MANIFEST_ENTRY_MISSING:
    case FAILURE_BRANCH.MANIFEST_UNLISTED_FILE:
    case FAILURE_BRANCH.HASH_MISMATCH:
      return { applied: true, affectedPaths: [MANIFEST_NAME] };
    default:
      return { applied: false, reason: 'no-autofix-available' };
  }
}

function rewriteRootAbsolute(tree, finding) {
  const path = finding.path;
  const file = getFile(tree, path);
  if (!file) return notApplied('owner file missing');
  const reference = finding.detail?.reference?.split(/[?#]/)[0];
  if (!reference) return notApplied('reference missing from finding detail');

  let html = decodeText(file);
  const replacement = toRelative(path, reference);
  const next = path.endsWith('.css')
    ? replaceCssUrl(html, reference, replacement)
    : replaceAttributeValue(html, reference, replacement);
  if (next === html) return notApplied('reference not found verbatim');
  addFile(tree, path, next);
  return { applied: true, affectedPaths: [path] };
}

function replaceCssUrl(css, reference, replacement) {
  const escaped = reference.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const pattern = new RegExp(`(url\\(\\s*["']?)${escaped}(?=["')])`, 'gi');
  return css.replace(pattern, `$1${replacement}`);
}

// Replaces an attribute value while avoiding accidental substring matches
// (e.g. "/a.js" inside "/a.js.map").
function replaceAttributeValue(html, reference, replacement) {
  const escaped = reference.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  const pattern = new RegExp(
    `(\\b(?:href|src|poster|data|action|formaction|cite|longdesc|background|xlink:href)\\s*=\\s*(?:"|'))${escaped}(?="|')`,
    'gi');
  return html.replace(pattern, `$1${replacement}`);
}

function toRelative(ownerPath, reference) {
  const clean = reference.replace(/[?#].*$/, '');
  const suffix = reference.slice(clean.length);
  const target = clean.replace(/^\/+/, '');
  const ownerDir = ownerPath.includes('/')
    ? ownerPath.slice(0, ownerPath.lastIndexOf('/'))
    : '';
  let relative;
  if (!ownerDir) {
    relative = target;
  } else {
    const up = ownerDir.split('/').map(() => '..').join('/');
    relative = `${up}/${target}`;
  }
  return relative + suffix;
}

function stripInlineHandler(tree, finding) {
  const path = finding.path;
  const file = getFile(tree, path);
  if (!file) return notApplied('owner file missing');
  const html = decodeText(file);
  const next = html.replace(
    /\s+on[a-z]+\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)/gi, '');
  if (next === html) return notApplied('handler already absent');
  addFile(tree, path, next);
  return { applied: true, affectedPaths: [path] };
}

function stripInlineScripts(tree, finding) {
  const path = finding.path;
  const file = getFile(tree, path);
  if (!file) return notApplied('owner file missing');
  const html = decodeText(file);
  const next = html.replace(
    /<script\b(?:(?!\bsrc=)[^>])*>[\s\S]*?<\/script\s*>/gi, '');
  if (next === html) return notApplied('inline script already absent');
  addFile(tree, path, next);
  return { applied: true, affectedPaths: [path] };
}

function removeLocalScript(tree, finding) {
  const target = finding.detail?.resolvedPath ||
    (finding.path && finding.failureBranch === FAILURE_BRANCH.LOCAL_SCRIPT_FILE
      ? finding.path : null);
  if (target && getFile(tree, target)) {
    removeFile(tree, target);
  }
  // Drop the referencing <script src> tag from every HTML file.
  const affected = [];
  for (const htmlPath of htmlPaths(tree)) {
    const file = getFile(tree, htmlPath);
    const html = decodeText(file);
    const next = html.replace(
      /<script\b[^>]*\bsrc\s*=\s*(?:"[^"]*"|'[^']*'|[^\s>]+)[^>]*>\s*<\/script\s*>/gi,
      '');
    if (next !== html) {
      addFile(tree, htmlPath, next);
      affected.push(htmlPath);
    }
  }
  if (target) affected.push(target);
  return { applied: true, affectedPaths: [...new Set(affected)] };
}

export async function rebuildManifest(tree, options = {}) {
  const next = cloneTree(tree);
  const manifest = await buildManifest(next, options);
  addFile(next, MANIFEST_NAME, manifestAsBytes(manifest));
  return { tree: next, affectedPaths: [MANIFEST_NAME] };
}

function notApplied(reason) {
  return { applied: false, reason };
}
