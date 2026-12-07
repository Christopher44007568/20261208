// Pure typography math for the multilingual font-size/line-height adapter.
// No DOM access here so the same rules run in the browser, the print
// stylesheet pipeline and the Node test suite.

export const SCRIPTS = ['latin', 'arabic', 'east_asian'];

export const SCRIPT_META = {
  latin: { label: '拉丁文 Latin', dir: 'ltr', fontFamily: 'Georgia, "Times New Roman", serif' },
  arabic: { label: '阿拉伯文 Arabic', dir: 'rtl', fontFamily: '"Amiri", "Scheherazade New", "Noto Naskh Arabic", serif' },
  east_asian: { label: '东亚文字 CJK', dir: 'ltr', fontFamily: '"Noto Serif CJK SC", "Songti SC", "SimSun", serif' },
};

export const FIELD_META = {
  fontSizePx: { label: '字号', unit: 'px', min: 8, max: 48, step: 1 },
  lineHeight: { label: '行高', unit: '', min: 1, max: 3, step: 0.05 },
  readableWidthCh: { label: '可读行宽', unit: 'ch', min: 10, max: 120, step: 1 },
};

// Estimate the rendered width of one "ch" unit for a script.
// Latin ch is roughly 0.5em; Arabic is wider; CJK is ~1em per character.
export function chWidthPx(script, fontSizePx) {
	const factor = script === 'east_asian' ? 1 : script === 'arabic' ? 0.6 : 0.5;
	return factor * fontSizePx;
}

// Readable measure in pixels for the given script config.
export function measureWidthPx(script, config) {
	return config.readableWidthCh * chWidthPx(script, config.fontSizePx);
}

// LayoutMetrics is the re-measurement result after every language switch.
export function measure(script, config, containerWidthPx) {
	const lineHeightPx = config.fontSizePx * config.lineHeight;
	const measurePx = measureWidthPx(script, config);
	const effectiveWidthPx = Math.min(measurePx, containerWidthPx);
	return {
		script,
		containerWidthPx,
		fontSizePx: config.fontSizePx,
		lineHeight: config.lineHeight,
		lineHeightPx,
		readableWidthCh: config.readableWidthCh,
		measureWidthPx: measurePx,
		effectiveWidthPx,
		measureExceedsContainer: measurePx > containerWidthPx,
	};
}

// FieldOverflow names the concrete field responsible for an overflow.
// Each entry carries the field id, the measured value and the limit so the
// UI can show exactly which field must be adjusted.
export function diagnoseFields(script, config, metrics) {
	const findings = [];
	if (metrics.measureExceedsContainer) {
		findings.push({
			script,
			field: 'readableWidthCh',
			message: `可读行宽 ${config.readableWidthCh}ch 折算 ${round(metrics.measureWidthPx)}px，超出容器 ${round(metrics.containerWidthPx)}px`,
			measured: round(metrics.measureWidthPx),
			limit: round(metrics.containerWidthPx),
			overflowPx: round(metrics.measureWidthPx - metrics.containerWidthPx),
		});
	}
	if (config.fontSizePx > FIELD_META.fontSizePx.max) {
		findings.push({
			script,
			field: 'fontSizePx',
			message: `字号 ${config.fontSizePx}px 超过上限 ${FIELD_META.fontSizePx.max}px`,
			measured: config.fontSizePx,
			limit: FIELD_META.fontSizePx.max,
			overflowPx: round(config.fontSizePx - FIELD_META.fontSizePx.max),
		});
	}
	if (config.lineHeight > FIELD_META.lineHeight.max) {
		findings.push({
			script,
			field: 'lineHeight',
			message: `行高 ${config.lineHeight} 超过上限 ${FIELD_META.lineHeight.max}`,
			measured: config.lineHeight,
			limit: FIELD_META.lineHeight.max,
			overflowPx: round(config.lineHeight - FIELD_META.lineHeight.max),
		});
	}
	return findings;
}

// DOM-level check: compares scroll dimensions with client dimensions and
// attributes the overflow to the specific field that drives that axis.
export function detectElementOverflow(script, config, element, metrics) {
	const findings = diagnoseFields(script, config, metrics);
	const horizontal = element.scrollWidth - element.clientWidth;
	const vertical = element.scrollHeight - element.clientHeight;
	if (horizontal > 1) {
		findings.push({
			script,
			field: 'readableWidthCh',
			message: `元素横向溢出 ${round(horizontal)}px（scrollWidth ${element.scrollWidth} > clientWidth ${element.clientWidth}）`,
			measured: element.scrollWidth,
			limit: element.clientWidth,
			overflowPx: round(horizontal),
		});
	}
	if (vertical > 1) {
		findings.push({
			script,
			field: 'lineHeight',
			message: `元素纵向溢出 ${round(vertical)}px（scrollHeight ${element.scrollHeight} > clientHeight ${element.clientHeight}）`,
			measured: element.scrollHeight,
			limit: element.clientHeight,
			overflowPx: round(vertical),
		});
	}
	return findings;
}

export function round(value) {
	return Math.round(value * 100) / 100;
}

// CSS custom properties applied per script; print styles consume the same
// variables so screen and print follow one set of rules.
export function toCssVariables(script, config, metrics) {
	return {
		'--typo-font-size': `${config.fontSizePx}px`,
		'--typo-line-height': String(config.lineHeight),
		'--typo-line-height-px': `${round(metrics.lineHeightPx)}px`,
		'--typo-measure': `${round(metrics.effectiveWidthPx)}px`,
		'--typo-font-family': SCRIPT_META[script].fontFamily,
	};
}
