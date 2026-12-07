// Deterministic phone formatting engine. Mirrors internal/engine in Go.
import { lookupRule } from './rules.js';

const isDigit = (ch) => ch >= '0' && ch <= '9';

export function onlyDigits(text) {
  let out = '';
  for (const ch of text) {
    if (isDigit(ch)) out += ch;
  }
  return out;
}

function render(rule, national) {
  if (!rule.known || !rule.groups || rule.groups.length === 0) {
    return national;
  }
  let out = `+${rule.countryCode}`;
  let pos = 0;
  let group = 0;
  while (pos < national.length) {
    out += ' ';
    const end = Math.min(pos + rule.groups[group], national.length);
    out += national.slice(pos, end);
    pos = end;
    group += 1;
    if (group >= rule.groups.length && pos < national.length) {
      out += ` ${national.slice(pos)}`;
      break;
    }
  }
  return out;
}

function separatorsBefore(nationalSegment, nationalCaret) {
  let separators = 0;
  let digits = 0;
  for (const ch of nationalSegment) {
    if (digits >= nationalCaret) return separators;
    if (isDigit(ch)) digits += 1;
    else separators += 1;
  }
  return separators;
}

function extractNational(raw, rule) {
  const all = onlyDigits(raw);
  let start = 0;
  let prefix = '';
  if (rule.known && rule.countryCode && all.startsWith(rule.countryCode)) {
    start = rule.countryCode.length;
    prefix = `+${rule.countryCode}`;
  } else if (rule.trunkPrefix && all.startsWith(rule.trunkPrefix)) {
    start = rule.trunkPrefix.length;
    prefix = rule.trunkPrefix;
  }
  let body = all.slice(start);
  let truncated = false;
  if (body.length > rule.maxDigits) {
    body = body.slice(0, rule.maxDigits);
    truncated = true;
  }
  const consumed = start + body.length;
  const unprocessed = [];
  let ordinal = 0;
  for (let i = 0; i < raw.length; i += 1) {
    if (!isDigit(raw[i])) {
      unprocessed.push(i);
    } else if (ordinal >= consumed) {
      unprocessed.push(i);
    }
    if (isDigit(raw[i])) ordinal += 1;
  }
  return { national: body, prefixLen: start, unprocessed, truncated, prefix };
}

function mapCaret(raw, rawCaret, prefixLen, nationalLen, rule, rendered) {
  let caret = Math.max(0, Math.min(rawCaret, raw.length));
  let digitsBefore = 0;
  for (let i = 0; i < caret; i += 1) {
    if (isDigit(raw[i])) digitsBefore += 1;
  }
  let nationalCaret = Math.max(0, Math.min(digitsBefore - prefixLen, nationalLen));
  if (!rule.known || !rule.groups || rule.groups.length === 0) {
    return nationalCaret;
  }
  if (nationalLen === 0) {
    return rule.countryCode.length + 1; // end of "+CC"
  }
  const prefixWidth = rule.countryCode.length + 1; // "+CC"; segment includes its leading space
  return prefixWidth + nationalCaret + separatorsBefore(rendered.slice(prefixWidth), nationalCaret);
}

// Character-level LCS for small phone strings.
function lcsLength(a, b) {
  const prev = new Array(b.length + 1).fill(0);
  const cur = new Array(b.length + 1).fill(0);
  for (let i = 1; i <= a.length; i += 1) {
    for (let j = 1; j <= b.length; j += 1) {
      if (a[i - 1] === b[j - 1]) cur[j] = prev[j - 1] + 1;
      else cur[j] = Math.max(prev[j], cur[j - 1]);
    }
    for (let k = 0; k <= b.length; k += 1) prev[k] = cur[k];
    cur.fill(0);
  }
  return prev[b.length];
}

export function sanitizeSource(source) {
  const allowed = ['type', 'paste', 'backspace', 'delete', 'region', 'init'];
  if (allowed.includes(source)) return source;
  return source && source.trim() ? source : 'unknown';
}

// Format one edit. caret may be undefined (absent) but never conflated
// with an explicit 0: the result keeps caret === undefined in that case.
export function formatEdit({ region, rawText, caret, source = 'unknown' }) {
  const { rule, known } = lookupRule(region);
  const extracted = extractNational(rawText, rule);
  const formatted = render(rule, extracted.national);
  const result = {
    region: rule.region,
    known,
    formatted,
    national: extracted.national,
    caret: undefined,
    truncated: extracted.truncated,
    prefixStripped: extracted.prefix,
    source: sanitizeSource(source),
    unprocessed: extracted.unprocessed,
  };
  if (caret !== undefined && caret !== null) {
    result.caret = mapCaret(rawText, caret, extracted.prefixLen, extracted.national.length, rule, formatted);
  }
  const common = lcsLength(rawText, formatted);
  result.droppedChars = rawText.length - common;
  result.insertedChars = formatted.length - common;
  return result;
}
