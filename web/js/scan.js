// Dependency-free HTML/CSS reference extraction. The parsers are deliberately
// strict: anything ambiguous is surfaced as a finding rather than guessed.

const TAG_RE = /<([a-zA-Z][a-zA-Z0-9]*)((?:\s+[^<>]*?)?)>/gs;
const ATTR_RE = /([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))/g;

const URL_ATTRS = new Set([
  'href', 'src', 'poster', 'data', 'background', 'cite',
  'longdesc', 'xlink:href', 'formaction', 'icon',
]);

const SRCSET_ATTRS = new Set(['srcset', 'imagesrcset']);
const INLINE_HANDLER_RE = /^on[a-z]+$/i;

export function parseAttributes(tagText) {
  const attributes = [];
  let match;
  ATTR_RE.lastIndex = 0;
  while ((match = ATTR_RE.exec(tagText))) {
    attributes.push({
      name: match[1].toLowerCase(),
      value: match[2] ?? match[3] ?? match[4] ?? '',
    });
  }
  return attributes;
}

export function extractHtmlReferences(html) {
  const references = [];
  let tagMatch;
  TAG_RE.lastIndex = 0;
  while ((tagMatch = TAG_RE.exec(html))) {
    const tag = tagMatch[1].toLowerCase();
    const attrs = parseAttributes(tagMatch[2] || '');
    for (const attr of attrs) {
      if (URL_ATTRS.has(attr.name)) {
        references.push({
          tag, attribute: attr.name, value: attr.value.trim(),
          index: tagMatch.index, kind: 'url-attr',
        });
      }
      if (SRCSET_ATTRS.has(attr.name)) {
        for (const candidate of parseSrcset(attr.value)) {
          references.push({
            tag, attribute: attr.name, value: candidate,
            index: tagMatch.index, kind: 'srcset',
          });
        }
      }
      if (INLINE_HANDLER_RE.test(attr.name)) {
        references.push({
          tag, attribute: attr.name, value: attr.value,
          index: tagMatch.index, kind: 'inline-handler',
        });
      }
    }
  }
  return references;
}

function parseSrcset(value) {
  return value.split(',')
    .map((part) => part.trim().split(/\s+/)[0])
    .filter(Boolean);
}

const SCRIPT_BLOCK_RE =
  /<script\b([^>]*)>([\s\S]*?)<\/script\s*>/gi;
const EXTERNAL_SCRIPT_RE = /\bsrc\s*=\s*(?:"([^"]+)"|'([^']+)'|([^\s>]+))/i;

export function extractScriptBlocks(html) {
  const blocks = [];
  let match;
  SCRIPT_BLOCK_RE.lastIndex = 0;
  while ((match = SCRIPT_BLOCK_RE.exec(html))) {
    const attrs = match[1] || '';
    const srcMatch = EXTERNAL_SCRIPT_RE.exec(attrs);
    blocks.push({
      index: match.index,
      external: Boolean(srcMatch),
      src: srcMatch ? (srcMatch[1] ?? srcMatch[2] ?? srcMatch[3]) : null,
      body: match[2] || '',
    });
  }
  return blocks;
}

const CSS_URL_RE = /url\(\s*(?:"([^"]*)"|'([^']*)'|([^'")]+))\s*\)/gi;
const CSS_IMPORT_RE = /@import\s+(?:url\()?\s*(?:"([^"]+)"|'([^']+)')/gi;

export function extractCssReferences(css) {
  const references = [];
  let match;
  CSS_URL_RE.lastIndex = 0;
  while ((match = CSS_URL_RE.exec(css))) {
    const value = (match[1] ?? match[2] ?? match[3] ?? '').trim();
    if (value) references.push({ value, index: match.index, kind: 'css-url' });
  }
  CSS_IMPORT_RE.lastIndex = 0;
  while ((match = CSS_IMPORT_RE.exec(css))) {
    const value = (match[1] ?? match[2] ?? '').trim();
    if (value) references.push({ value, index: match.index, kind: 'css-import' });
  }
  return references;
}

const EVAL_LIKE_RE =
  /\b(?:eval|new\s+Function|setTimeout\s*\(\s*["'`]|setInterval\s*\(\s*["'`])/g;

export function findEvalLike(code) {
  const hits = [];
  let match;
  EVAL_LIKE_RE.lastIndex = 0;
  while ((match = EVAL_LIKE_RE.exec(code))) {
    hits.push({ index: match.index, snippet: match[0] });
  }
  return hits;
}

const ANCHOR_RE = /<a\b([^>]*)>/gi;

export function extractAnchorHrefs(html) {
  const anchors = [];
  let match;
  ANCHOR_RE.lastIndex = 0;
  while ((match = ANCHOR_RE.exec(html))) {
    const attrs = parseAttributes(match[1]);
    const href = attrs.find((a) => a.name === 'href');
    anchors.push({
      index: match.index,
      href: href ? href.value.trim() : null,
      attributes: attrs,
    });
  }
  return anchors;
}
