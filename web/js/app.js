import { ApiClient, ApiError } from './api-client.js';
import {
	SCRIPTS,
	SCRIPT_META,
	FIELD_META,
	measure,
	detectElementOverflow,
	toCssVariables,
	round,
} from './typography.js';
import { createState, setScriptConfig, activeConfig, mergeAllConfigs } from './state.js';
import { SAMPLE_PARAGRAPHS, LEGACY_SAMPLE } from '../data/content.js';

const STAGE_WIDTH_PX = 720;

const state = createState();
const api = new ApiClient();

const el = {
	healthDot: document.querySelector('#health-dot'),
	healthText: document.querySelector('#health-text'),
	healthToggle: document.querySelector('#health-toggle'),
	retryNow: document.querySelector('#retry-now'),
	langButtons: document.querySelectorAll('.lang-btn'),
	form: document.querySelector('#config-form'),
	editorTitle: document.querySelector('#editor-title'),
	inputs: {
		fontSizePx: document.querySelector('#in-font-size'),
		lineHeight: document.querySelector('#in-line-height'),
		readableWidthCh: document.querySelector('#in-width-ch'),
	},
	resetScript: document.querySelector('#reset-script'),
	saveStatus: document.querySelector('#save-status'),
	stage: document.querySelector('#preview-stage'),
	previews: document.querySelectorAll('.script-preview'),
	metricsGrid: document.querySelector('#metrics-grid'),
	diagnosticsBody: document.querySelector('#diagnostics-body'),
	restoreLegacy: document.querySelector('#restore-legacy'),
	restoreReport: document.querySelector('#restore-report'),
};

api.onRetry = ({ attempt, delay, error }) => {
	setSaveStatus(`第 ${attempt} 次本地重试（${delay}ms 后）：${error.message}`, 'error');
};

function init() {
	renderParagraphs();
	bindEvents();
	void load();
}

function renderParagraphs() {
	for (const preview of el.previews) {
		const script = preview.dataset.script;
		const holder = preview.querySelector('.paragraphs');
		holder.dir = SCRIPT_META[script].dir;
		holder.innerHTML = SAMPLE_PARAGRAPHS[script]
			.map((text) => `<p>${escapeHtml(text)}</p>`)
			.join('');
	}
}

function bindEvents() {
	for (const button of el.langButtons) {
		button.addEventListener('click', () => switchScript(button.dataset.script));
	}
	el.form.addEventListener('submit', (event) => {
		event.preventDefault();
		void saveActiveScript();
	});
	el.resetScript.addEventListener('click', () => void resetActiveScript());
	el.healthToggle.addEventListener('click', () => void toggleHealth());
	el.retryNow.addEventListener('click', () => void load());
	el.restoreLegacy.addEventListener('click', () => void restoreLegacy());

	// Re-measure live as the user edits, before anything is saved.
	for (const input of Object.values(el.inputs)) {
		input.addEventListener('input', () => {
			const draft = readForm();
			if (draft) {
				setScriptConfig(state, state.activeScript, draft);
				remeasureActive();
			}
		});
	}
	window.addEventListener('resize', () => remeasureActive());
}

async function load() {
	try {
		const [health, configs] = await Promise.all([api.getHealth(), api.getConfig()]);
		state.health = health.status;
		mergeAllConfigs(state, configs);
		renderHealth();
		switchScript(state.activeScript);
		setSaveStatus('已从本地 Go 服务加载配置', 'success');
	} catch (error) {
		state.health = 'down';
		renderHealth();
		showFatal(error);
	}
}

function switchScript(script) {
	if (!SCRIPTS.includes(script)) {
		return;
	}
	state.activeScript = script;
	for (const button of el.langButtons) {
		button.classList.toggle('active', button.dataset.script === script);
	}
	for (const preview of el.previews) {
		preview.hidden = preview.dataset.script !== script;
	}
	syncForm();
	remeasureActive();
}

function remeasureActive() {
	const script = state.activeScript;
	const config = activeConfig(state);
	if (!config) {
		return;
	}
	const metrics = measure(script, config, STAGE_WIDTH_PX);
	state.metrics[script] = metrics;

	const preview = document.querySelector(`.script-preview[data-script="${script}"]`);
	const holder = preview.querySelector('.paragraphs');
	const vars = toCssVariables(script, config, metrics);
	for (const [name, value] of Object.entries(vars)) {
		holder.style.setProperty(name, value);
	}

	const measureLine = preview.querySelector('.measure-line');
	const position = Math.min(metrics.measureWidthPx, STAGE_WIDTH_PX - 32);
	if (SCRIPT_META[script].dir === 'rtl') {
		measureLine.style.left = 'auto';
		measureLine.style.right = `${position}px`;
	} else {
		measureLine.style.right = 'auto';
		measureLine.style.left = `${16 + position}px`;
	}

	renderMetrics(metrics);
	renderDiagnostics(script, config, holder, metrics);
}

init();

function syncForm() {
	const config = activeConfig(state);
	if (!config) {
		return;
	}
	el.editorTitle.textContent = `${SCRIPT_META[state.activeScript].label} 排版比例`;
	el.inputs.fontSizePx.value = config.fontSizePx;
	el.inputs.lineHeight.value = config.lineHeight;
	el.inputs.readableWidthCh.value = config.readableWidthCh;
	for (const input of Object.values(el.inputs)) {
		input.classList.remove('invalid');
	}
}

function readForm() {
	const values = {
		fontSizePx: Number(el.inputs.fontSizePx.value),
		lineHeight: Number(el.inputs.lineHeight.value),
		readableWidthCh: Number(el.inputs.readableWidthCh.value),
	};
	let valid = true;
	for (const [field, input] of Object.entries(el.inputs)) {
		const meta = FIELD_META[field];
		const ok = Number.isFinite(values[field]) && values[field] >= meta.min && values[field] <= meta.max;
		input.classList.toggle('invalid', !ok);
		valid = valid && ok;
	}
	return valid ? values : null;
}

async function saveActiveScript() {
	const draft = readForm();
	if (!draft) {
		setSaveStatus('字段超出允许范围，请先修正红色输入框', 'error');
		return;
	}
	const script = state.activeScript;
	try {
		const saved = await api.putScript(script, draft);
		setScriptConfig(state, script, saved);
		remeasureActive();
		setSaveStatus(`${SCRIPT_META[script].label} 配置已保存，其他语言未受影响`, 'success');
	} catch (error) {
		setSaveStatus(describeError(error), 'error');
	}
}

async function resetActiveScript() {
	const script = state.activeScript;
	try {
		const result = await api.resetScript(script);
		setScriptConfig(state, script, result.config);
		syncForm();
		remeasureActive();
		setSaveStatus(`仅重置 ${SCRIPT_META[script].label}，其余语言保持不变`, 'success');
	} catch (error) {
		setSaveStatus(describeError(error), 'error');
	}
}

async function toggleHealth() {
	const next = state.health === 'down' ? 'ok' : 'down';
	try {
		const result = await api.setHealth(next);
		state.health = result.status;
		renderHealth();
		setSaveStatus(`本地服务健康态已切换为 ${result.status}`, 'success');
	} catch (error) {
		setSaveStatus(describeError(error), 'error');
	}
}

function renderHealth() {
	const down = state.health === 'down';
	const known = state.health === 'ok' || down;
	el.healthDot.className = `health-dot ${down ? 'down' : known ? 'ok' : ''}`;
	el.healthText.textContent = down
		? '服务不可用（503，可本地重试）'
		: known ? '服务健康 (ok)' : '正在检测本地服务…';
	el.healthToggle.textContent = down ? '恢复为健康' : '切换为故障';
}

function showFatal(error) {
	setSaveStatus(describeError(error), 'error');
}

function describeError(error) {
	if (error instanceof ApiError) {
		const hint = error.retriable ? '（可点击“本地重试”）' : '';
		return `请求失败：${error.message}${hint}`;
	}
	return `未知错误：${error.message}`;
}

function setSaveStatus(message, kind) {
	el.saveStatus.textContent = message;
	el.saveStatus.className = `save-status ${kind}`;
}

function renderMetrics(metrics) {
	const rows = [
		['字号', `${metrics.fontSizePx}px`],
		['行高(倍数)', String(metrics.lineHeight)],
		['行高(像素)', `${round(metrics.lineHeightPx)}px`],
		['可读行宽', `${metrics.readableWidthCh}ch`],
		['行宽折算', `${round(metrics.measureWidthPx)}px`],
		['容器宽度', `${round(metrics.containerWidthPx)}px`],
	];
	el.metricsGrid.innerHTML = rows
		.map(([label, value]) => `<div class="metric"><div class="metric-label">${label}</div><div class="metric-value">${value}</div></div>`)
		.join('');
}

function renderDiagnostics(script, config, holder, metrics) {
	const findings = detectElementOverflow(script, config, holder, metrics);
	if (findings.length === 0) {
		el.diagnosticsBody.innerHTML = `<div class="diagnostic ok">未发现溢出：${SCRIPT_META[script].label} 所有字段均在可读行宽与允许范围内。</div>`;
		return;
	}
	el.diagnosticsBody.innerHTML = findings
		.map((finding) => {
			return `
				<div class="diagnostic overflow">
					<div>字段：<span class="field-name">${finding.script}.${finding.field}</span></div>
					<div>${escapeHtml(finding.message)}</div>
					<div>测量值 ${finding.measured} / 上限 ${finding.limit}，超出 ${finding.overflowPx}px</div>
				</div>`;
		})
		.join('');
}

async function restoreLegacy() {
	try {
		const report = await api.restoreLegacy(LEGACY_SAMPLE);
		mergeAllConfigs(state, report.config);
		syncForm();
		remeasureActive();
		renderRestoreReport(report);
		setSaveStatus(`已从 ${report.sourceVersion} 恢复，差异清单含来源与未处理项`, 'success');
	} catch (error) {
		setSaveStatus(describeError(error), 'error');
	}
}

function renderRestoreReport(report) {
	el.restoreReport.hidden = false;
	const diffRows = report.diffs
		.map((diff) => `
			<tr>
				<td>${diff.script}.${diff.field}</td>
				<td><code>${escapeHtml(diff.source)}</code></td>
				<td>${diff.old} → ${diff.new}</td>
				<td><span class="pill ${diff.applied ? 'applied' : 'unapplied'}">${diff.applied ? '已应用' : '未应用'}</span></td>
			</tr>`)
		.join('');
	const unhandledRows = report.unhandled
		.map((item) => `
			<tr>
				<td><code>${escapeHtml(item.source)}</code></td>
				<td>${escapeHtml(JSON.stringify(item.value))}</td>
				<td>${escapeHtml(item.reason)}</td>
			</tr>`)
		.join('');
	el.restoreReport.innerHTML = `
		<p><strong>版本：</strong>${report.sourceVersion} → ${report.targetVersion}</p>
		<table>
			<thead><tr><th>目标字段</th><th>来源</th><th>旧值 → 新值</th><th>状态</th></tr></thead>
			<tbody>${diffRows}</tbody>
		</table>
		<p><strong>未处理项（${report.unhandled.length}）</strong></p>
		<table>
			<thead><tr><th>来源字段</th><th>旧值</th><th>原因</th></tr></thead>
			<tbody>${unhandledRows}</tbody>
		</table>`;
}

function escapeHtml(value) {
	return String(value)
		.replaceAll('&', '&amp;')
		.replaceAll('<', '&lt;')
		.replaceAll('>', '&gt;')
		.replaceAll('"', '&quot;')
		.replaceAll("'", '&#39;');
}
