import test from 'node:test';
import assert from 'node:assert/strict';

import { measure, detectElementOverflow, SCRIPTS } from '../js/typography.js';

const CONFIGS = {
	latin: { fontSizePx: 16, lineHeight: 1.5, readableWidthCh: 65 },
	arabic: { fontSizePx: 17, lineHeight: 1.7, readableWidthCh: 55 },
	east_asian: { fontSizePx: 18, lineHeight: 1.8, readableWidthCh: 40 },
};

// The preview stage has one fixed outer size for every script, so switching
// language cannot change surrounding layout.
const FIXED_STAGE = 720;

test('every script re-measures against the same fixed stage width', () => {
	const widths = SCRIPTS.map((script) => measure(script, CONFIGS[script], FIXED_STAGE).containerWidthPx);
	assert.deepEqual(widths, [720, 720, 720]);
});

test('each script keeps an independent typographic scale', () => {
	const metrics = SCRIPTS.map((script) => measure(script, CONFIGS[script], FIXED_STAGE));
	const fontSizes = new Set(metrics.map((m) => m.fontSizePx));
	const lineHeights = new Set(metrics.map((m) => m.lineHeight));
	assert.equal(fontSizes.size, 3, 'font sizes must differ across scripts');
	assert.equal(lineHeights.size, 3, 'line heights must differ across scripts');
});

test('overflow is attributed to a concrete script and field', () => {
	const wide = { fontSizePx: 18, lineHeight: 1.8, readableWidthCh: 120 };
	const metrics = measure('east_asian', wide, FIXED_STAGE);
	const fakeElement = {
		scrollWidth: FIXED_STAGE + 140,
		clientWidth: FIXED_STAGE,
		scrollHeight: 400,
		clientHeight: 400,
	};
	const findings = detectElementOverflow('east_asian', wide, fakeElement, metrics);
	assert.ok(findings.every((f) => f.script === 'east_asian'));
	assert.ok(findings.some((f) => f.field === 'readableWidthCh'));
	for (const finding of findings) {
		assert.ok(typeof finding.overflowPx === 'number' && finding.overflowPx > 0);
	}
});

test('within-measure config produces no overflow findings', () => {
	const metrics = measure('latin', CONFIGS.latin, FIXED_STAGE);
	const fakeElement = {
		scrollWidth: 500,
		clientWidth: FIXED_STAGE,
		scrollHeight: 400,
		clientHeight: 400,
	};
	assert.deepEqual(detectElementOverflow('latin', CONFIGS.latin, fakeElement, metrics), []);
});
