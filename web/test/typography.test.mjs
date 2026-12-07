import test from 'node:test';
import assert from 'node:assert/strict';

import {
	measure,
	diagnoseFields,
	detectElementOverflow,
	chWidthPx,
	toCssVariables,
} from '../js/typography.js';

const latin = { fontSizePx: 16, lineHeight: 1.5, readableWidthCh: 65 };

test('measure computes line height and measure independently per script', () => {
	const metrics = measure('latin', latin, 720);
	assert.equal(metrics.lineHeightPx, 24);
	assert.equal(metrics.measureWidthPx, 65 * 0.5 * 16);
	assert.equal(metrics.measureExceedsContainer, false);

	const cjk = measure('east_asian', { fontSizePx: 18, lineHeight: 1.8, readableWidthCh: 40 }, 720);
	assert.equal(cjk.measureWidthPx, 40 * 1 * 18);
	assert.notEqual(chWidthPx('latin', 16), chWidthPx('east_asian', 16));
});

test('diagnoseFields names the concrete field when measure overflows', () => {
	const wide = { fontSizePx: 16, lineHeight: 1.5, readableWidthCh: 120 };
	const metrics = measure('latin', wide, 720);
	const findings = diagnoseFields('latin', wide, metrics);
	assert.equal(findings.length, 1);
	assert.equal(findings[0].field, 'readableWidthCh');
	assert.ok(findings[0].overflowPx > 0);
	assert.match(findings[0].message, /readableWidthCh|可读行宽/);
});

test('detectElementOverflow reports axis-specific field on DOM overflow', () => {
	const metrics = measure('latin', latin, 720);
	const element = { scrollWidth: 900, clientWidth: 700, scrollHeight: 500, clientHeight: 500 };
	const findings = detectElementOverflow('latin', latin, element, metrics);
	const horizontal = findings.find((f) => f.field === 'readableWidthCh' && f.message.includes('横向'));
	assert.ok(horizontal, 'horizontal overflow must point at readableWidthCh');
	assert.equal(horizontal.overflowPx, 200);

	const tallElement = { scrollWidth: 700, clientWidth: 700, scrollHeight: 640, clientHeight: 500 };
	const tall = detectElementOverflow('latin', latin, tallElement, metrics);
	assert.ok(tall.some((f) => f.field === 'lineHeight' && f.message.includes('纵向')));
});

test('toCssVariables exposes one shared rule set for screen and print', () => {
	const arabic = { fontSizePx: 17, lineHeight: 1.7, readableWidthCh: 55 };
	const metrics = measure('arabic', arabic, 720);
	const vars = toCssVariables('arabic', arabic, metrics);
	assert.equal(vars['--typo-font-size'], '17px');
	assert.equal(vars['--typo-line-height'], '1.7');
	assert.ok(vars['--typo-measure'].endsWith('px'));
});
