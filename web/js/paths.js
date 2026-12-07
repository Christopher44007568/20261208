// POSIX-style path helpers used by every policy rule. Export trees always use
// forward slashes regardless of the host operating system.

export function normalizePath(path) {
  if (!path) return '';
  const withSlashes = String(path).replace(/\\/g, '/');
  const segments = withSlashes.split('/');
  const stack = [];
  for (const segment of segments) {
    if (segment === '' || segment === '.') continue;
    if (segment === '..') {
      stack.pop();
      continue;
    }
    stack.push(segment);
  }
  const prefix = withSlashes.startsWith('/') ? '/' : '';
  return prefix + stack.join('/');
}

export function dirname(path) {
  const normalized = normalizePath(path);
  const index = normalized.lastIndexOf('/');
  if (index < 0) return '';
  return normalized.slice(0, index);
}

export function joinPath(base, reference) {
  if (!base) return normalizePath(reference);
  return normalizePath(`${dirname(base)}/${reference}`);
}

export function isWithinTree(path) {
  const normalized = normalizePath(path);
  return normalized !== '' && !normalized.startsWith('/') &&
    !normalized.startsWith('../') && normalized !== '..';
}

// splitReference separates a URL into the local target and its hash/query.
export function splitReference(raw) {
  const hashIndex = raw.indexOf('#');
  const queryIndex = raw.indexOf('?');
  let cut = raw.length;
  if (hashIndex >= 0) cut = Math.min(cut, hashIndex);
  if (queryIndex >= 0) cut = Math.min(cut, queryIndex);
  return { target: raw.slice(0, cut), suffix: raw.slice(cut) };
}

const EXTERNAL_SCHEMES = /^[a-z][a-z0-9+.-]*:/i;

export function isExternalReference(raw) {
  return EXTERNAL_SCHEMES.test(raw.trim());
}

export function isRootAbsolute(raw) {
  return raw.trim().startsWith('/');
}

export function referenceKind(raw) {
  const value = raw.trim();
  if (value.startsWith('javascript:')) return 'script-uri';
  if (value.startsWith('data:')) return 'data-uri';
  if (value.startsWith('blob:')) return 'blob-uri';
  if (/^(mailto|tel|sms|news|irc):/i.test(value)) return 'contact-uri';
  if (/^[a-z][a-z0-9+.-]*:/i.test(value)) return 'external';
  if (value.startsWith('//')) return 'protocol-relative';
  if (value.startsWith('/')) return 'root-absolute';
  return 'relative';
}

export function posixBasename(path) {
  const normalized = normalizePath(path);
  const index = normalized.lastIndexOf('/');
  return index >= 0 ? normalized.slice(index + 1) : normalized;
}
