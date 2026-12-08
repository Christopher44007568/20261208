// app.js — controller: state wiring, DOM rendering, sync and records panels.

import {
	createSeedState,
	findings,
	reviewCounts,
	editBlock,
	confirmReview,
	splitBlockAt,
	mergeAdjacent,
	filterBlocks,
	buildSyncRequest,
	applyRunToState,
} from './engine.js';
import { SyncApi } from './api.js';

const STATE_KEY = 'bilingual-sync-editor.state.v1';

const STATUS_LABEL = { success: '成功', failed: '失败', skipped: '跳过' };

function h(tag, attrs = {}, children = []) {
	const node = document.createElement(tag);
	for (const [key, value] of Object.entries(attrs || {})) {
		if (value === null || value === undefined || value === false) continue;
		if (key === 'class') node.className = value;
		else if (key === 'dataset') Object.assign(node.dataset, value);
		else if (key === 'text') node.textContent = value;
		else if (key.startsWith('on') && typeof value === 'function') {
			node.addEventListener(key.slice(2).toLowerCase(), value);
		} else if (key === 'value') {
			node.value = value;
		} else {
			node.setAttribute(key, value === true ? '' : String(value));
		}
	}
	const list = Array.isArray(children) ? children : [children];
	for (const child of list) {
		if (child === null || child === undefined || child === false) continue;
		node.append(child instanceof Node ? child : document.createTextNode(String(child)));
	}
	return node;
}

function escapeHtml(value) {
	return String(value ?? '').replace(/[&<>"']/g, (c) => (
		{ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]
	));
}

function shortId(id, n = 12) {
	const s = String(id || '');
	return s.length > n ? `${s.slice(0, n)}…` : s;
}

function formatTime(ms) {
	if (!ms) return '—';
	const d = new Date(ms);
	const pad = (x) => String(x).padStart(2, '0');
	return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}.${String(d.getMilliseconds()).padStart(3, '0')}`;
}

class EditorApp {
	constructor() {
		this.api = new SyncApi();
		this.state = this.loadPersistedState();
		this.selection = {};
		this.pendingFocus = null;
		this.syncing = false;
		this.runs = [];
		this.requests = [];
		this.checkpoints = [];
		this.pollTimer = null;
	}

	loadPersistedState() {
		try {
			const raw = localStorage.getItem(STATE_KEY);
			if (!raw) return null;
			const parsed = JSON.parse(raw);
			if (parsed?.version !== 1 || !Array.isArray(parsed.blocks)) return null;
			for (const block of parsed.blocks) {
				if (!parsed.review[block.cid]) {
					parsed.review[block.cid] = {
						en: { status: 'none', reopenCount: 0 },
						zh: { status: 'none', reopenCount: 0 },
					};
				}
			}
			parsed.tombstones ||= [];
			parsed.structuralOps ||= [];
			parsed.events ||= [];
			parsed.sync ||= {};
			return parsed;
		} catch {
			return null;
		}
	}

	persist() {
		try {
			localStorage.setItem(STATE_KEY, JSON.stringify(this.state));
		} catch {
			/* storage full / unavailable: editor keeps working in memory */
		}
	}

	async boot() {
		this.bindStaticControls();
		await this.initializeDocument();
		this.renderAll();
		await this.refreshRecords();
		this.pollTimer = setInterval(() => this.refreshRecords({ silent: true }), 15000);
		window.__bseEditor = { app: this, getState: () => this.state, api: this.api };
	}

	async initializeDocument() {
		if (this.state) {
			this.setApiStatus('ok', 'Mock API 已连接 · 本地草稿已恢复');
			this.checkHealthQuietly();
			return;
		}
		try {
			const doc = await this.api.document();
			this.state = createSeedState(doc.blocks);
			if (doc.title) this.state.title = doc.title;
			if (doc.documentId) this.state.documentId = doc.documentId;
			this.setApiStatus('ok', `Mock API 已连接 · ${doc.blocks.length} 个稳定概念`);
		} catch (err) {
			this.state = createSeedState();
			this.setApiStatus('bad', 'Mock API 未连接 · 使用内置种子（编辑可用，同步不可用）');
			this.showBanner(`无法连接 Go Mock API（${err.message}）。请先启动服务：go run ./cmd/server`, 'error');
		}
		this.persist();
	}

	async checkHealthQuietly() {
		try {
			await this.api.health();
			this.setApiStatus('ok', 'Mock API 已连接');
		} catch {
			this.setApiStatus('bad', 'Mock API 未连接 · 同步功能不可用');
		}
	}

	setApiStatus(kind, text) {
		const root = document.querySelector('[data-testid="api-status"]');
		const label = document.getElementById('api-status-text');
		if (root) root.classList.remove('is-ok', 'is-bad');
		if (kind) root?.classList.add(`is-${kind}`);
		if (label) label.textContent = text;
	}

	showBanner(message, kind = 'info') {
		const banner = document.getElementById('editor-banner');
		banner.hidden = false;
		banner.className = `banner${kind === 'error' ? ' is-error' : ''}`;
		banner.textContent = message;
	}

	toast(message, kind = 'info') {
		const root = document.querySelector('[data-testid="toast-root"]');
		const node = h('div', { class: `toast ${kind}`, role: 'status', text: message });
		root.append(node);
		setTimeout(() => {
			node.style.opacity = '0';
			node.style.transition = 'opacity .25s ease';
			setTimeout(() => node.remove(), 260);
		}, 3600);
	}

	renderAll() {
		this.renderCounts();
		this.renderList();
	}

	renderCounts() {
		const counts = reviewCounts(this.state);
		document.getElementById('count-all').textContent = this.state.blocks.length;
		document.getElementById('count-changed').textContent = counts.cids;
		document.getElementById('count-failed').textContent = counts.failed;
		const btn = document.getElementById('sync-btn');
		const label = document.getElementById('sync-btn-label');
		if (!this.syncing) {
			const filter = this.state.filter;
			const n = filterBlocks(this.state, filter).length;
			label.textContent = `同步当前筛选（${n}）`;
			btn.disabled = n === 0;
		}
	}

	renderList() {
		const list = document.querySelector('[data-testid="paragraph-list"]');
		const empty = document.querySelector('[data-testid="empty-state"]');
		list.replaceChildren();
		const blocks = filterBlocks(this.state, this.state.filter);
		empty.hidden = blocks.length > 0;
		for (const block of blocks) list.append(this.renderCard(block));
		if (this.pendingFocus) {
			const { cid, lang, pos } = this.pendingFocus;
			const ta = list.querySelector(`textarea[data-cid="${CSS.escape(cid)}"][data-lang="${lang}"]`);
			if (ta) {
				ta.focus();
				const p = Math.max(0, Math.min(pos ?? ta.value.length, ta.value.length));
				try { ta.setSelectionRange(p, p); } catch { /* noop */ }
			}
			this.pendingFocus = null;
		}
	}

	renderCard(block) {
		const findingsFor = this.findingsForCid(block.cid);
		const sync = this.state.sync[block.cid];
		const cardClasses = ['para-card'];
		if (findingsFor.length > 0) cardClasses.push('has-review');
		if (sync?.status === 'failed') cardClasses.push('is-sync-failed');
		if ((block.mergedFrom?.length || 0) > 0) cardClasses.push('is-merge-target');

		const card = h('article', {
			class: cardClasses.join(' '),
			dataset: { cid: block.cid, testid: 'paragraph-card' },
		});

		const head = h('header', { class: 'para-head' });
		head.append(h('span', { class: 'cid-badge', text: block.cid, dataset: { testid: 'cid-badge' } }));
		if (block.splitFrom) {
			head.append(h('span', { class: 'lineage-tag', text: `拆分自 ${block.splitFrom}`, title: '该概念由拆分操作派生，保留稳定概念谱系' }));
		}
		if (block.mergedFrom?.length) {
			head.append(h('span', {
				class: 'lineage-tag',
				text: `合并自 ${block.mergedFrom.join('、')}`,
				title: '该概念为合并后的稳定保留 ID，被合并 ID 已进入谱系',
			}));
		}
		if (sync) head.append(this.renderSyncDot(sync));
		head.append(h('span', { class: 'para-head-spacer' }));

		const index = this.state.blocks.findIndex((b) => b.cid === block.cid);
		if (index < this.state.blocks.length - 1) {
			head.append(h('button', {
				type: 'button',
				class: 'btn btn-sm btn-line',
				dataset: { action: 'merge-next', cid: block.cid, testid: 'merge-btn' },
				title: '将本段落与下一段落合并，保留本概念 ID',
				text: '与下一段合并',
			}));
		}
		card.append(head);

		const grid = h('div', { class: 'lang-grid' });
		grid.append(this.renderPane(block, 'zh'));
		grid.append(this.renderPane(block, 'en'));
		card.append(grid);
		return card;
	}

	findingsForCid(cid) {
		return this.state ? this.allFindings().filter((f) => f.cid === cid) : [];
	}

	allFindings() {
		return findings(this.state);
	}

	renderSyncDot(sync) {
		const label = STATUS_LABEL[sync.status] || sync.status;
		const dot = h('span', {
			class: `sync-dot is-${sync.status}`,
			title: sync.message || '',
			dataset: { testid: 'sync-dot' },
		});
		dot.append(h('span', { class: 'dot' }), document.createTextNode(`同步${label}`));
		return dot;
	}

	renderPane(block, lang) {
		const laneState = this.state.review[block.cid]?.[lang];
		const flagged = laneState?.status === 'pending';
		const pane = h('div', { class: `lang-pane${flagged ? ' is-flagged' : ''}`, dataset: { langPane: lang } });

		const labelRow = h('div', { class: 'lang-label' });
		labelRow.append(h('span', { text: lang === 'zh' ? '中文（源语言 A）' : 'English（源语言 B）' }));
		labelRow.append(h('span', { class: 'lang-code', text: lang.toUpperCase() }));
		const flagSlot = h('span', { dataset: { reviewFlagSlot: '' } });
		labelRow.append(flagSlot);
		pane.append(labelRow);

		const reviewSlot = h('div', { dataset: { reviewSlot: '' } });
		pane.append(reviewSlot);
		this.fillReviewSlot(reviewSlot, flagSlot, block, lang);

		const textarea = h('textarea', {
			class: 'lang-input',
			dataset: { cid: block.cid, lang, testid: `lang-input-${lang}` },
			rows: '6',
			spellcheck: 'false',
			'aria-label': `${block.cid} ${lang === 'zh' ? '中文' : '英文'}段落`,
		});
		textarea.value = block[lang];
		textarea.addEventListener('input', () => this.onEdit(block.cid, lang, textarea.value));
		textarea.addEventListener('focus', () => this.recordSelection(block.cid, lang, textarea));
		textarea.addEventListener('click', () => this.recordSelection(block.cid, lang, textarea));
		textarea.addEventListener('keyup', () => this.recordSelection(block.cid, lang, textarea));
		textarea.addEventListener('select', () => this.recordSelection(block.cid, lang, textarea));
		pane.append(textarea);

		const foot = h('div', { class: 'input-foot' });
		foot.append(h('span', { class: 'char-count', dataset: { charCount: '' }, text: `${block[lang].length} 字符` }));
		foot.append(h('button', {
			type: 'button',
			class: 'btn btn-mini',
			dataset: { action: 'split', cid: block.cid, lang, testid: 'split-btn' },
			title: '以光标位置为拆分点；未放置光标时按段落中点拆分。原 ID 保留在第一段。',
			text: '在光标处拆分',
		}));
		pane.append(foot);
		return pane;
	}

	fillReviewSlot(slot, flagSlot, block, lang) {
		slot.replaceChildren();
		flagSlot.replaceChildren();
		const laneState = this.state.review[block.cid]?.[lang];
		if (!laneState || laneState.status === 'none') return;

		if (laneState.status === 'confirmed') {
			slot.append(h('div', {
				class: 'review-confirmed-note',
				dataset: { testid: 'review-confirmed' },
				text: `✓ 已确认${lang === 'en' ? '英文译文' : '中文译文'}，复核提示已清除；源文再次变化会重新打开。`,
			}));
			return;
		}

		const reasonText = { edit: '段落文字已修改', split: '段落拆分导致区间变化', merge: '段落合并导致区间变化' }[laneState.reason] || '内容已变化';
		const reopened = (laneState.reopenCount || 0) > 0;
		flagSlot.append(h('span', {
			class: `review-flag${reopened ? ' is-reopened' : ''}`,
			dataset: { testid: 'review-flag' },
			text: reopened ? `需要复核（第 ${laneState.reopenCount + 1} 次打开）` : '需要复核',
		}));

		const targetLength = block[lang].length;
		const strip = h('div', { class: 'review-strip', dataset: { testid: 'review-strip' } });
		strip.append(h('strong', { text: `⚠ ${reasonText}，请复核${lang === 'en' ? '英文' : '中文'}区间` }));
		strip.append(h('span', {
			class: 'range-meta',
			dataset: { testid: 'review-range' },
			text: `区间 ${block.cid}/${lang.toUpperCase()} · 字符 0–${targetLength}`,
		}));
		strip.append(h('button', {
			type: 'button',
			class: 'btn btn-sm btn-confirm',
			dataset: { action: 'confirm', cid: block.cid, lane: lang, testid: 'confirm-btn' },
			text: lang === 'en' ? '确认英文译文' : '确认中文译文',
		}));
		slot.append(strip);
	}

	refreshPaneReview(card, cid, lang) {
		const block = this.state.blocks.find((b) => b.cid === cid);
		if (!block) return;
		const pane = card.querySelector(`[data-lang-pane="${lang}"]`);
		if (!pane) return;
		const slot = pane.querySelector('[data-review-slot]');
		const flagSlot = pane.querySelector('[data-review-flag-slot]');
		const laneState = this.state.review[cid]?.[lang];
		pane.classList.toggle('is-flagged', laneState?.status === 'pending');
		this.fillReviewSlot(slot, flagSlot, block, lang);
		const charCount = pane.querySelector('[data-char-count]');
		if (charCount) charCount.textContent = `${block[lang].length} 字符`;
		const cardEl = card.closest('.para-card');
		cardEl?.classList.toggle('has-review', this.findingsForCid(cid).length > 0);
	}

	recordSelection(cid, lang, textarea) {
		this.selection[cid] ||= {};
		this.selection[cid][lang] = textarea.selectionStart ?? textarea.value.length;
	}

	onEdit(cid, lang, value) {
		const result = editBlock(this.state, cid, lang, value);
		if (!result.ok) return;
		this.persist();
		if (result.changed) {
			const list = document.querySelector('[data-testid="paragraph-list"]');
			const card = list.querySelector(`.para-card[data-cid="${CSS.escape(cid)}"]`);
			if (card) this.refreshPaneReview(card, cid, result.lane);
			this.renderCounts();
		}
	}

	handleCardAction(event) {
		const button = event.target.closest('button[data-action]');
		if (!button) return;
		const { action, cid, lane, lang } = button.dataset;
		if (action === 'confirm') return this.handleConfirm(cid, lane);
		if (action === 'split') return this.handleSplit(cid, lang);
		if (action === 'merge-next') return this.handleMergeNext(cid);
	}

	handleConfirm(cid, lane) {
		if (lane !== 'zh' && lane !== 'en') {
			this.toast('确认按钮缺少语言区间标记', 'err');
			return;
		}
		const result = confirmReview(this.state, cid, lane);
		if (!result.ok) {
			this.toast(`无法确认：${result.reason}`, 'warn');
			return;
		}
		this.persist();
		this.renderAll();
		this.toast(`已清除 ${cid} 的${lane === 'en' ? '英文译文' : '中文译文'}复核提示；源文再次变化会重新打开`, 'ok');
	}

	handleSplit(cid, lang) {
		const block = this.state.blocks.find((b) => b.cid === cid);
		if (!block) return;
		if (lang !== 'zh' && lang !== 'en') {
			this.toast('拆分按钮缺少语言标记', 'err');
			return;
		}
		const saved = this.selection[cid]?.[lang];
		const offset = Number.isInteger(saved) ? saved : Math.floor(block[lang].length / 2);
		const result = splitBlockAt(this.state, cid, lang, offset);
		if (!result.ok) {
			if (result.reason === 'split_offset_empty') {
				this.toast('拆分点不能在段落最开头或最末尾，请把光标放在段落中间', 'warn');
			} else {
				this.toast(`拆分失败：${result.reason}`, 'err');
			}
			return;
		}
		this.persist();
		this.pendingFocus = { cid, lang, pos: Math.min(offset, block[lang].length) };
		this.renderAll();
		this.toast(`已拆分：${cid} 保留稳定概念 ID，新段落 ${result.newCid} 记录拆分谱系；仅受影响区间进入复核`, 'ok');
	}

	handleMergeNext(cid) {
		const index = this.state.blocks.findIndex((b) => b.cid === cid);
		const next = this.state.blocks[index + 1];
		if (!next) {
			this.toast('该段落后面没有可合并的相邻段落', 'warn');
			return;
		}
		const result = mergeAdjacent(this.state, cid, next.cid);
		if (!result.ok) {
			this.toast(`合并失败：${result.reason}`, 'err');
			return;
		}
		this.persist();
		this.pendingFocus = { cid: result.survivor, lang: 'zh', pos: 0 };
		this.renderAll();
		this.toast(`已合并：${result.retired} 并入 ${result.survivor}（保留稳定 ID 与谱系），仅合并后的概念需要复核`, 'ok');
	}

	bindStaticControls() {
		document.querySelector('[data-testid="paragraph-list"]')
			.addEventListener('click', (e) => this.handleCardAction(e));

		document.querySelectorAll('.chip[data-filter]').forEach((chip) => {
			chip.addEventListener('click', () => {
				this.state.filter = chip.dataset.filter;
				document.querySelectorAll('.chip[data-filter]').forEach((c) => {
					c.classList.toggle('is-active', c === chip);
				});
				this.persist();
				this.renderList();
				this.renderCounts();
			});
		});

		document.getElementById('sync-btn').addEventListener('click', () => this.runSync());
		document.getElementById('refresh-records-btn').addEventListener('click', () => this.refreshRecords());
		document.getElementById('reset-demo-btn').addEventListener('click', () => this.resetDemo());
		document.getElementById('run-list').addEventListener('click', (e) => {
			const head = e.target.closest('[data-action="toggle-run"]');
			if (!head) return;
			head.closest('.run-card')?.classList.toggle('collapsed');
		});
	}

	async runSync() {
		if (this.syncing) return;
		const filter = this.state.filter;
		const selected = filterBlocks(this.state, filter);
		if (selected.length === 0) {
			this.toast('当前筛选下没有可同步的段落', 'warn');
			return;
		}
		const chaosEnabled = document.getElementById('chaos-toggle').checked;
		const failCids = chaosEnabled ? [selected[selected.length - 1].cid] : [];
		const source = this.api.source(`sync-${filter}`);
		const payload = buildSyncRequest(this.state, {
			source,
			filter,
			chaos: chaosEnabled
				? { enabled: true, failCids, failOnce: true, code: 'MOCK_TRANSLATE_TIMEOUT' }
				: null,
		});

		this.syncing = true;
		const btn = document.getElementById('sync-btn');
		const label = document.getElementById('sync-btn-label');
		btn.disabled = true;
		btn.classList.add('is-busy');
		label.textContent = `同步中… ${selected.length} 项`;
		try {
			const res = await this.api.sync(payload);
			const run = res.run;
			applyRunToState(this.state, run);
			this.persist();
			this.renderList();
			this.renderCounts();
			await this.refreshRecords();
			const kind = run.failed > 0 ? 'warn' : 'ok';
			this.toast(
				`${run.id} 完成：成功 ${run.success} · 失败 ${run.failed} · 跳过 ${run.skipped}（来源 ${source.clientId.slice(0, 14)}）`,
				kind,
			);
		} catch (err) {
			this.toast(`同步请求失败：${err.code || 'ERROR'} ${err.message}`, 'err');
			await this.refreshRecords({ silent: true });
		} finally {
			this.syncing = false;
			btn.classList.remove('is-busy');
			this.renderCounts();
		}
	}

	async resetDemo() {
		try {
			await this.api.reset();
		} catch (err) {
			this.toast(`服务端重置失败：${err.message}（仍重置本地草稿）`, 'warn');
		}
		try {
			localStorage.removeItem(STATE_KEY);
		} catch { /* noop */ }
		const doc = await this.api.document().catch(() => null);
		this.state = createSeedState(doc?.blocks);
		if (doc?.title) this.state.title = doc.title;
		this.selection = {};
		this.persist();
		this.renderAll();
		await this.refreshRecords();
		this.toast('演示已重置：同步记录、请求来源与检查点已清空，种子文档已恢复', 'ok');
	}

	async refreshRecords({ silent = false } = {}) {
		try {
			const [runsResp, reqResp, cpResp] = await Promise.all([
				this.api.runs(),
				this.api.requests(),
				this.api.checkpoints(),
			]);
			this.runs = runsResp.runs || [];
			this.requests = reqResp.requests || [];
			this.checkpoints = cpResp.checkpoints || [];
			this.renderRuns();
			this.renderRequests();
			this.renderCheckpoints();
			this.setApiStatus('ok', 'Mock API 已连接');
		} catch (err) {
			this.setApiStatus('bad', 'Mock API 未连接 · 记录不可用');
			if (!silent) this.toast(`记录刷新失败：${err.message}`, 'err');
		}
	}

	renderRuns() {
		const root = document.querySelector('[data-testid="run-list"]');
		const summary = document.getElementById('sync-summary');
		root.replaceChildren();
		summary.replaceChildren();

		const totals = this.runs.reduce(
			(acc, run) => {
				acc.success += run.success;
				acc.failed += run.failed;
				acc.skipped += run.skipped;
				return acc;
			},
			{ success: 0, failed: 0, skipped: 0 },
		);
		summary.append(
			h('span', { class: 'stat-pill', text: `执行 ${this.runs.length} 次` }),
			h('span', { class: 'stat-pill ok', text: `累计成功 ${totals.success}` }),
			h('span', { class: 'stat-pill fail', text: `累计失败 ${totals.failed}` }),
			h('span', { class: 'stat-pill skip', text: `跳过已完成 ${totals.skipped}` }),
		);

		if (this.runs.length === 0) {
			root.append(h('div', { class: 'empty-panel', text: '暂无同步执行。修改段落后点击「同步当前筛选」，这里会出现按运行编号可追踪的成功/失败记录。' }));
			return;
		}
		for (const run of [...this.runs].reverse()) root.append(this.renderRunCard(run));
	}

	renderRunCard(run) {
		const card = h('div', { class: 'run-card', dataset: { testid: 'run-card', runId: run.id } });
		const head = h('button', {
			type: 'button',
			class: 'run-head',
			dataset: { action: 'toggle-run', runId: run.id, testid: 'run-head' },
		});
		head.append(h('span', { class: 'run-id', text: run.id }));
		head.append(h('span', { class: 'run-time', text: formatTime(run.startedAt) }));
		const src = run.source || {};
		head.append(h('span', {
			class: 'run-source',
			title: `来源：${src.app || '?'} / ${src.entry || '?'} / client=${src.clientId || '?'} / session=${src.sessionId || '?'} / user=${src.user || '?'} / trigger=${src.trigger || '?'}`,
			text: `来源 ${src.app || '?'} · ${shortId(src.clientId || 'anonymous', 16)} · ${src.trigger || run.mode}`,
			dataset: { testid: 'run-source' },
		}));
		const counts = h('span', { class: 'run-counts' });
		if (run.success) counts.append(h('span', { class: 'mini-badge success', text: `成功 ${run.success}` }));
		if (run.failed) counts.append(h('span', { class: 'mini-badge failed', text: `失败 ${run.failed}` }));
		if (run.skipped) counts.append(h('span', { class: 'mini-badge skipped', text: `跳过 ${run.skipped}` }));
		head.append(counts);
		head.append(h('span', { class: 'run-toggle', text: '明细 ▾' }));
		card.append(head);

		const items = h('div', { class: 'run-items', dataset: { testid: 'run-items' } });
		for (const rec of run.items || []) items.append(this.renderItemRecord(rec));
		card.append(items);
		return card;
	}

	renderItemRecord(rec) {
		const row = h('div', {
			class: `item-record is-${rec.status}`,
			dataset: { testid: 'item-record', cid: rec.cid, status: rec.status, seq: String(rec.seq) },
		});
		const line = h('div', { class: 'item-line' });
		line.append(h('span', { class: `mini-badge ${rec.status}`, text: STATUS_LABEL[rec.status] || rec.status }));
		line.append(h('span', { class: 'item-cid', text: rec.cid, dataset: { testid: 'item-cid' } }));
		if (rec.code) line.append(h('span', { class: 'item-code', text: rec.code, dataset: { testid: 'item-code' } }));
		line.append(h('span', { class: 'item-code', text: `尝试 ${rec.attempt} · ${rec.durationMs}ms` }));
		if (rec.upstreamId) line.append(h('span', { class: 'item-upstream', text: rec.upstreamId }));
		row.append(line);
		if (rec.message) row.append(h('div', { class: 'item-meta', text: rec.message, dataset: { testid: 'item-message' } }));
		return row;
	}

	renderRequests() {
		const root = document.querySelector('[data-testid="request-list"]');
		root.replaceChildren();
		const apiRows = this.requests.filter((r) => r.path.startsWith('/api/'));
		if (apiRows.length === 0) {
			root.append(h('div', { class: 'empty-panel', text: '暂无 API 请求记录。同步调用会在此留下请求来源。' }));
			return;
		}
		// Newest first so the latest sync provenance is immediately visible;
		// the seq badge still preserves strict call order.
		for (const req of [...apiRows].reverse()) {
			const row = h('div', { class: 'request-row', dataset: { testid: 'request-row', seq: String(req.seq) } });
			row.append(h('span', { class: 'req-seq', text: `#${req.seq}` }));
			row.append(h('span', { class: `req-method ${req.method}`, text: req.method }));
			const pathCell = h('span', { class: 'req-path', text: req.path, title: req.path });
			row.append(pathCell);
			row.append(h('span', { class: `req-status s${String(req.status)[0]}`, text: String(req.status) }));
			if (req.source) {
				const s = req.source;
				row.append(h('span', {
					class: 'req-source-detail',
					title: JSON.stringify(s),
					text: `来源 ${s.app || '?'} / ${s.entry || '?'} · client=${shortId(s.clientId || '-', 20)} · session=${shortId(s.sessionId || '-', 18)} · user=${s.user || '-'} · trigger=${s.trigger || '-'}${req.runId ? ` · ${req.runId}` : ''}`,
					dataset: { testid: 'request-source' },
				}));
			} else if (req.runId) {
				row.append(h('span', { class: 'req-source-detail', text: req.runId }));
			}
			root.append(row);
		}
	}

	renderCheckpoints() {
		const root = document.querySelector('[data-testid="checkpoint-list"]');
		root.replaceChildren();
		if (this.checkpoints.length === 0) {
			root.append(h('div', { class: 'empty-panel', text: '尚无成功完成的概念；成功同步后此处记录检查点，第二次执行将跳过相同内容版本。' }));
			return;
		}
		for (const cp of this.checkpoints) {
			const row = h('div', { class: 'checkpoint-row', dataset: { testid: 'checkpoint-row', cid: cp.cid } });
			row.append(h('span', { class: 'checkpoint-cid', text: cp.cid }));
			row.append(h('span', { class: 'checkpoint-hash', text: cp.contentHash }));
			row.append(h('span', { class: 'checkpoint-up', text: `${cp.runId} · ${cp.upstreamId}` }));
			root.append(row);
		}
	}
}

const app = new EditorApp();
app.boot().catch((err) => {
	console.error('editor boot failed', err);
	const banner = document.getElementById('editor-banner');
	banner.hidden = false;
	banner.className = 'banner is-error';
	banner.textContent = `编辑器启动失败：${err.message}`;
});
