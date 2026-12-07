// Shared reference diagnosis used by both the resource-path and link-target
// policies so every HTML/CSS reference follows identical path-safety rules.

import {
  isExternalReference,
  isRootAbsolute,
  joinPath,
  normalizePath,
  referenceKind,
  splitReference,
} from './paths.js';
import { getFile } from './tree.js';
import { FAILURE_BRANCH } from './version.js';

const CONTACT_SCHEMES = /^(mailto|tel|sms|news|irc):/i;

// diagnoseReference classifies one reference and, when it is meant to resolve
// inside the export tree, verifies the target exists. Returns null for safe
// references (contact links, empty anchors, in-document fragments).
export function diagnoseReference(tree, ownerPath, rawValue, {
  allowExternal = false,
} = {}) {
  const raw = String(rawValue ?? '').trim();
  if (!raw || raw.startsWith('#')) return null;

  const kind = referenceKind(raw);
  const base = {
    ownerPath,
    reference: raw,
    referenceKind: kind,
  };

  if (kind === 'contact-uri' || kind === 'data-uri' || kind === 'blob-uri') {
    if (kind === 'blob-uri') {
      return {
		...base,
		failureBranch: FAILURE_BRANCH.EXTERNAL_RESOURCE,
		blocking: true,
		message: 'blob: URL cannot survive an offline export reload',
      };
    }
    return null;
  }

  if (kind === 'script-uri') {
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.SCRIPT_URI,
      blocking: true,
      message: 'javascript: link executes inline script and is not offline-safe',
    };
  }

  if (kind === 'protocol-relative') {
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.PROTOCOL_RELATIVE,
      blocking: true,
      message: 'protocol-relative reference depends on network scheme',
    };
  }

  if (kind === 'external') {
    if (CONTACT_SCHEMES.test(raw)) return null;
    if (allowExternal) {
      return {
        ...base,
        failureBranch: FAILURE_BRANCH.EXTERNAL_RESOURCE,
        blocking: false,
        message: 'external reference retained but unavailable offline',
      };
    }
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.EXTERNAL_RESOURCE,
      blocking: true,
      message: 'external reference breaks fully offline viewing',
    };
  }

  const { target, suffix } = splitReference(raw);
  if (kind === 'root-absolute' || isRootAbsolute(raw)) {
    const relocated = normalizePath(target);
    const exists = relocated && getFile(tree, relocated);
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.ROOT_ABSOLUTE_REFERENCE,
      blocking: true,
      resolvedPath: relocated || null,
      targetExists: Boolean(exists),
      message: exists
        ? 'root-absolute path must be rewritten relative for relocation'
        : 'root-absolute path has no matching export entry',
      fixable: true,
      suffix,
    };
  }

  if (isExternalReference(target)) return null;
  const resolved = joinPath(ownerPath, target);
  const escaped = escapesRoot(ownerPath, target);
  if (escaped) {
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.PATH_ESCAPES_ROOT,
      blocking: true,
      resolvedPath: resolved.startsWith('/') ? resolved.slice(1) : resolved,
      message: 'relative reference escapes the export root',
    };
  }

  const exists = getFile(tree, resolved);
  if (!exists) {
    return {
      ...base,
      failureBranch: FAILURE_BRANCH.MISSING_LOCAL_TARGET,
      blocking: true,
      resolvedPath: resolved,
      message: 'relative reference target is missing from the export tree',
      fixable: false,
      suffix,
    };
  }
  return {
    ...base,
    blocking: false,
    failureBranch: FAILURE_BRANCH.REFERENCE_OK,
    resolvedPath: resolved,
    suffix,
  };
}

// escapesRoot resolves ".." segments without normalizing away the escape,
// since normalizePath would turn "../x" into "/x" and hide the traversal.
function escapesRoot(ownerPath, target) {
  const ownerDir = ownerPath.includes('/')
    ? ownerPath.slice(0, ownerPath.lastIndexOf('/')).split('/')
    : [];
  const depth = ownerDir.filter(Boolean).length;
  const ups = target.split('/').filter((segment) => segment === '..').length;
  return ups > depth;
}
