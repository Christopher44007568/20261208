import test from 'node:test';
import assert from 'node:assert/strict';

import { formatEdit } from './engine.js';
import { lookupRule } from './rules.js';

test('US typing groups and caret', () => {
  const cases = [
    ['2', '+1 2', 1, 4],
    ['212', '+1 212', 3, 6],
    ['212555', '+1 212 555', 6, 10],
    ['2125550199', '+1 212 555 0199', 10, 15],
  ];
  for (const [raw, wantText, caret, wantCaret] of cases) {
    const result = formatEdit({ region: 'US', rawText: raw, caret, source: 'type' });
    assert.equal(result.formatted, wantText);
    assert.equal(result.caret, wantCaret);
  }
});

test('international prefix and trunk prefix are stripped', () => {
  const cn = formatEdit({ region: 'CN', rawText: '+86 138 0013 8000', caret: 16, source: 'paste' });
  assert.equal(cn.national, '13800138000');
  assert.equal(cn.prefixStripped, '+86');
  assert.equal(cn.formatted, '+86 138 0013 8000');

  const gb = formatEdit({ region: 'GB', rawText: '07911 123456', caret: 12 });
  assert.equal(gb.national, '7911123456');
  assert.equal(gb.prefixStripped, '0');
  assert.equal(gb.formatted, '+44 7911 123 456');
});

test('truncation reports overflow as unprocessed positions', () => {
  const result = formatEdit({ region: 'US', rawText: '21255501999', caret: 11, source: 'paste' });
  assert.equal(result.truncated, true);
  assert.equal(result.national, '2125550199');
  assert.deepEqual(result.unprocessed, [10]);

  const spaced = formatEdit({ region: 'US', rawText: '212 555', caret: 7, source: 'paste' });
  assert.deepEqual(spaced.unprocessed, [3]);
});

test('unknown region uses conservative fallback', () => {
  const { rule, known } = lookupRule('ZZ');
  assert.equal(known, false);
  const result = formatEdit({ region: 'ZZ', rawText: '+99 123 456', caret: 11 });
  assert.equal(result.known, false);
  assert.equal(result.formatted, '99123456');
  assert.equal(result.caret, 8);
});

test('absent caret stays distinct from explicit zero', () => {
  const absent = formatEdit({ region: 'US', rawText: '212' });
  assert.equal(absent.caret, undefined);
  assert.equal(JSON.stringify(absent.caret), undefined);

  const zero = formatEdit({ region: 'US', rawText: '212', caret: 0 });
  assert.equal(zero.caret, 2);

  const empty = formatEdit({ region: 'CN', rawText: '', caret: 0 });
  assert.equal(empty.formatted, '+86');
  assert.equal(empty.caret, 3);
});

test('mid-caret insertion keeps caret mapped', () => {
  // Inserting a digit in the middle of the second group.
  const result = formatEdit({ region: 'US', rawText: '+1 212 5505', caret: 9, source: 'type' });
  assert.equal(result.formatted, '+1 212 550 5');
  assert.ok(result.caret >= 0 && result.caret <= result.formatted.length);
});

test('region switch keeps convertible digits', () => {
  const us = formatEdit({ region: 'US', rawText: '2125550199', caret: 10, source: 'region' });
  const cn = formatEdit({ region: 'CN', rawText: us.national, caret: 0, source: 'region' });
  assert.equal(cn.national, '2125550199');
  assert.equal(cn.formatted, '+86 212 5550 199');
  assert.equal(cn.source, 'region');
});

test('diff provenance and sanitized source', () => {
  const result = formatEdit({ region: 'US', rawText: '2125550199', source: 'backspace' });
  assert.equal(result.source, 'backspace');
  assert.equal(result.insertedChars, 5);
  assert.equal(result.droppedChars, 0);

  const unknown = formatEdit({ region: 'US', rawText: '12', source: '   ' });
  assert.equal(unknown.source, 'unknown');
});
