// engine.js — framework-free bilingual sync editor domain engine.
//
// Invariants:
//  - A concept's CID is stable for its whole life; text edits never rewrite it.
//  - Split keeps the original CID on the first segment and mints one derived
//    CID for the second segment (lineage: splitFrom).
//  - Merge keeps the earlier CID as survivor and retires the other (lineage:
//    mergedFrom / tombstones).
//  - Review findings are computed per CID per language lane, so a structural
//    or text change only flags the counterpart interval of affected concepts.

export const LANGS = ['zh', 'en'];

export const SEED_BLOCKS = [
	{
		cid: 'C-0001', origin: 'seed', rev: 1,
		zh: '本月星轨协作平台发布了双语内容同步编辑器，团队可以在同一篇文档中并行维护中文与英文段落。',
		en: 'This month the StarOrbit collaboration platform ships a bilingual content sync editor, letting teams maintain Chinese and English paragraphs side by side.',
	},
	{
		cid: 'C-0002', origin: 'seed', rev: 1,
		zh: '每个段落都拥有跨语言、跨编辑会话保持不变的概念编号；修改文字只会标记对应语言的复核区间，不会重排整篇文档。',
		en: 'Every paragraph owns a concept identifier that stays stable across languages and editing sessions; editing text only flags the review range in the counterpart language.',
	},
	{
		cid: 'C-0003', origin: 'seed', rev: 1,
		zh: '当一个段落需要拆成两段时，原概念编号保留在第一段，新段落获得派生编号并记录拆分来源。',
		en: 'When a paragraph is split into two, the original concept ID stays on the first segment while the new segment receives a derived ID with split lineage.',
	},
	{
		cid: 'C-0004', origin: 'seed', rev: 1,
		zh: '合并相邻段落时，保留靠前段落的概念编号作为合并目标，被合并编号进入谱系记录，任何无关段落都不会被判定为变化。',
		en: 'When adjacent paragraphs are merged, the earlier concept ID survives as the merge target and the retired ID is kept in lineage; unrelated paragraphs are never reported as changed.',
	},
	{
		cid: 'C-0005', origin: 'seed', rev: 1,
		zh: '复核提示在用户确认译文后清除；若源文随后再次修改，同一区间会重新打开，未确认的译文始终可以继续编辑。',
		en: 'A review prompt is cleared only after the translator confirms the wording; if the source changes again the same range reopens, and unconfirmed translations remain editable.',
	},
	{
		cid: 'C-0006', origin: 'seed', rev: 1,
		zh: '后端 Mock API 记录每次同步请求的来源、逐项成功与失败记录，第二次执行会自动跳过已经完成的概念。',
		en: 'The Go mock API records the source of every sync request plus per-item success and failure traces; a second run automatically skips concepts already completed.',
	},
];

// FNV-1a 32-bit: deterministic, synchronous, works in browsers and Node tests.
export function hash32(input) {
	let h = 0x811c9dc5;
	const s = String(input ?? '');
	for (let i = 0; i < s.length; i++) {
		h ^= s.charCodeAt(i);
		h = Math.imul(h, 0x01000193);
	}
	return (h >>> 0).toString(16).padStart(8, '0');
}

export function contentFingerprint(block) {
	return `${block.cid}:${hash32(block.zh)}:${hash32(block.en)}:r${block.rev}`;
}

function emptyLane() {
	return {
		status: 'none', // none | pending | confirmed
		reason: null, // edit | split | merge
		sourceHash: null,
		openedAt: null,
		confirmedAt: null,
		ackSourceHash: null,
		ackTargetHash: null,
		reopenCount: 0,
	};
}

function emptyLanes() {
	return { en: emptyLane(), zh: emptyLane() };
}

export function maxCidNumber(blocks, tombstones = []) {
	let max = 0;
	for (const b of [...blocks, ...tombstones]) {
		const m = /^C-(\d+)$/.exec(b.cid || '');
		if (m) max = Math.max(max, Number(m[1]));
	}
	return max;
}

// createSeedState builds a fresh editor state. Blocks may be supplied from the
// Go /api/document response; otherwise the embedded seed is used.
export function createSeedState(blocks = SEED_BLOCKS, now = Date.now()) {
	const active = blocks.map((b) => ({
		cid: b.cid,
		zh: b.zh ?? '',
		en: b.en ?? '',
		origin: b.origin ?? 'seed',
		splitFrom: b.splitFrom ?? undefined,
		mergedFrom: Array.isArray(b.mergedFrom) ? [...b.mergedFrom] : undefined,
		rev: b.rev ?? 1,
	}));
	const state = {
		version: 1,
		documentId: 'doc-release-notes-2026-12',
		title: '星轨协作平台 · 12 月发布说明',
		nextCid: maxCidNumber(active) + 1,
		blocks: active,
		tombstones: [],
		review: {},
		structuralOps: [],
		events: [],
		filter: 'all', // all | changed | failed
		sync: {}, // cid -> last sync outcome
		createdAt: now,
	};
	for (const b of state.blocks) state.review[b.cid] = emptyLanes();
	return state;
}

export function findActive(state, cid) {
	return state.blocks.find((b) => b.cid === cid) || null;
}

function pushEvent(state, event) {
	state.events.push({ seq: state.events.length + 1, ...event });
}

// markPending transitions a review lane to pending. A lane that was confirmed
// and then sees its source change reopens and counts the reopen.
function markPending(lane, reason, sourceHash, now) {
	const previous = lane.status;
	lane.status = 'pending';
	lane.reason = reason;
	lane.sourceHash = sourceHash;
	lane.confirmedAt = null;
	if (previous === 'confirmed') {
		lane.reopenCount = (lane.reopenCount || 0) + 1;
	}
	if (!lane.openedAt || previous === 'none') {
		lane.openedAt = now;
	}
}

// editBlock updates one language of a concept and raises the review lane of
// the OTHER language only. The edited language's own lane is untouched, so
// an unconfirmed translation stays editable without losing its prompt.
export function editBlock(state, cid, lang, text, now = Date.now()) {
	const block = findActive(state, cid);
	if (!block) return { ok: false, reason: 'cid_not_found' };
	if (lang !== 'zh' && lang !== 'en') return { ok: false, reason: 'bad_lang' };
	if (block[lang] === text) return { ok: true, changed: false };
	block[lang] = text;
	block.rev += 1;
	const targetLane = lang === 'zh' ? 'en' : 'zh';
	const lane = state.review[cid][targetLane];
	const reopened = lane.status === 'confirmed';
	markPending(lane, 'edit', hash32(text), now);
	pushEvent(state, {
		type: 'edit', cid, lang, lane: targetLane, reason: 'edit', at: now,
	});
	return { ok: true, changed: true, lane: targetLane, reopened };
}

// confirmReview clears the prompt on one target-language lane.
// lane is the language that was flagged for review ('en' = confirm English).
export function confirmReview(state, cid, lane, now = Date.now()) {
	const block = findActive(state, cid);
	if (!block) return { ok: false, reason: 'cid_not_found' };
	const lanes = state.review[cid];
	if (!lanes || !lanes[lane]) return { ok: false, reason: 'bad_lane' };
	const reviewLane = lanes[lane];
	if (reviewLane.status !== 'pending') return { ok: false, reason: 'not_pending' };
	reviewLane.status = 'confirmed';
	reviewLane.confirmedAt = now;
	const sourceText = lane === 'en' ? block.zh : block.en;
	const targetText = lane === 'en' ? block.en : block.zh;
	reviewLane.ackSourceHash = hash32(sourceText);
	reviewLane.ackTargetHash = hash32(targetText);
	pushEvent(state, { type: 'confirm', cid, lane, at: now });
	return { ok: true };
}

// findings returns every currently pending review interval, one per lane.
export function findings(state) {
	const out = [];
	for (const block of state.blocks) {
		const lanes = state.review[block.cid];
		if (!lanes) continue;
		for (const lane of ['en', 'zh']) {
			const reviewLane = lanes[lane];
			if (reviewLane.status !== 'pending') continue;
			const targetText = lane === 'en' ? block.en : block.zh;
			const sourceLang = lane === 'en' ? 'zh' : 'en';
			out.push({
				cid: block.cid,
				lane,
				reason: reviewLane.reason || 'edit',
				reopenCount: reviewLane.reopenCount || 0,
				sourceHash: reviewLane.sourceHash,
				openedAt: reviewLane.openedAt,
				start: 0,
				end: targetText.length,
				targetLength: targetText.length,
				sourceLang,
				targetLang: lane,
			});
		}
	}
	return out;
}

export function pendingCids(state) {
	return [...new Set(findings(state).map((f) => f.cid))];
}

// mapSplitOffset maps a cursor offset in the edited language to a deterministic
// split offset in the counterpart language: proportional mapping, snapped to
// the nearest sentence/word boundary when one is close.
export function mapSplitOffset(sourceText, targetText, offset) {
	const src = String(sourceText ?? '');
	const dst = String(targetText ?? '');
	const clamped = Math.max(0, Math.min(offset, src.length));
	if (dst.length === 0 || src.length === 0) return 0;
	const mapped = Math.round((clamped / src.length) * dst.length);
	const boundaryRe = /[。！？!?；;\n，,、\s.]/g;
	const boundaries = [];
	let match;
	while ((match = boundaryRe.exec(dst)) !== null) boundaries.push(match.index);
	if (boundaries.length > 0) {
		let best = mapped;
		let bestDist = Infinity;
		for (const pos of boundaries) {
			const dist = Math.abs(pos - mapped);
			if (dist < bestDist) {
				bestDist = dist;
				best = pos;
			}
		}
		if (bestDist <= Math.max(4, Math.floor(dst.length * 0.15))) return best;
	}
	return Math.max(0, Math.min(mapped, dst.length));
}

function mintCid(state) {
	const current = Math.max(state.nextCid || 1, maxCidNumber(state.blocks, state.tombstones) + 1);
	state.nextCid = current + 1;
	return `C-${String(current).padStart(4, '0')}`;
}

// splitBlockAt splits concept cid at `offset` in language `lang`.
// The original CID survives on the first segment; the second segment receives
// a fresh derived CID. Both languages are partitioned with the mapped offset.
export function splitBlockAt(state, cid, lang, offset, now = Date.now()) {
	const block = findActive(state, cid);
	if (!block) return { ok: false, reason: 'cid_not_found' };
	if (lang !== 'zh' && lang !== 'en') return { ok: false, reason: 'bad_lang' };
	const sourceText = block[lang];
	if (!Number.isInteger(offset) || offset <= 0 || offset >= sourceText.length) {
		return { ok: false, reason: 'split_offset_empty', offset, length: sourceText.length };
	}
	const otherLang = lang === 'zh' ? 'en' : 'zh';
	const mapped = mapSplitOffset(sourceText, block[otherLang], offset);

	const firstSource = sourceText.slice(0, offset);
	const secondSource = sourceText.slice(offset);
	const firstOther = block[otherLang].slice(0, mapped);
	const secondOther = block[otherLang].slice(mapped);

	block[lang] = firstSource;
	block[otherLang] = firstOther;
	block.rev += 1;

	const newCid = mintCid(state);
	const child = {
		cid: newCid,
		origin: 'split',
		splitFrom: cid,
		zh: lang === 'zh' ? secondSource : secondOther,
		en: lang === 'en' ? secondSource : secondOther,
		rev: 1,
	};
	const index = state.blocks.findIndex((b) => b.cid === cid);
	state.blocks.splice(index + 1, 0, child);
	state.review[newCid] = emptyLanes();

	// The structural split changes the counterpart segmentation of BOTH new
	// concepts; only those two intervals are flagged.
	const targetLane = otherLang;
	markPending(state.review[cid][targetLane], 'split', hash32(block[lang]), now);
	markPending(state.review[newCid][targetLane], 'split', hash32(child[lang]), now);

	const op = {
		type: 'split', cid, from: cid, into: [cid, newCid],
		lang, offset, mappedOffset: mapped, at: now,
	};
	state.structuralOps.push(op);
	pushEvent(state, { ...op });
	return { ok: true, newCid, affected: [cid, newCid], mappedOffset: mapped, op };
}

// mergeAdjacent merges secondCid into firstCid (they must be adjacent).
// firstCid is the stable survivor; secondCid is retired into tombstones with
// a mergedInto lineage pointer. Only the survivor carries review findings.
export function mergeAdjacent(state, firstCid, secondCid, now = Date.now()) {
	const firstIndex = state.blocks.findIndex((b) => b.cid === firstCid);
	const secondIndex = state.blocks.findIndex((b) => b.cid === secondCid);
	if (firstIndex < 0 || secondIndex < 0) return { ok: false, reason: 'cid_not_found' };
	if (secondIndex !== firstIndex + 1) return { ok: false, reason: 'not_adjacent' };

	const survivor = state.blocks[firstIndex];
	const retiredBlock = state.blocks[secondIndex];
	survivor.zh = `${survivor.zh}\n${retiredBlock.zh}`;
	survivor.en = `${survivor.en}\n${retiredBlock.en}`;
	survivor.mergedFrom = [...(survivor.mergedFrom || []), retiredBlock.cid];
	survivor.rev += 1;

	state.tombstones.push({
		...retiredBlock,
		retired: true,
		mergedInto: survivor.cid,
		retiredAt: now,
	});
	state.blocks.splice(secondIndex, 1);

	markPending(state.review[survivor.cid].en, 'merge', hash32(survivor.zh), now);
	markPending(state.review[survivor.cid].zh, 'merge', hash32(survivor.en), now);

	const op = {
		type: 'merge', cid: survivor.cid, retired: retiredBlock.cid,
		mergedFrom: [...survivor.mergedFrom], at: now,
	};
	state.structuralOps.push(op);
	pushEvent(state, { ...op });
	return { ok: true, survivor: survivor.cid, retired: retiredBlock.cid, affected: [survivor.cid], op };
}

// filterBlocks returns the active concepts selected by the toolbar filter.
export function filterBlocks(state, filter) {
	if (filter === 'changed') {
		const pending = new Set(pendingCids(state));
		return state.blocks.filter((b) => pending.has(b.cid));
	}
	if (filter === 'failed') {
		return state.blocks.filter((b) => state.sync?.[b.cid]?.status === 'failed');
	}
	return [...state.blocks];
}

// buildSyncRequest assembles the POST /api/sync payload. Items always carry the
// stable CID and current bilingual text; structural lineage ops travel with
// the run for traceability.
export function buildSyncRequest(state, options = {}) {
	const filter = options.filter || state.filter || 'all';
	const blocks = filterBlocks(state, filter);
	return {
		source: options.source || { app: 'bilingual-sync-editor', entry: 'web-editor' },
		mode: options.mode || (filter === 'changed' ? 'filtered-changes' : filter === 'failed' ? 'retry' : 'all'),
		filter,
		runLabel: options.runLabel || null,
		chaos: options.chaos || null,
		lineageOps: state.structuralOps || [],
		items: blocks.map((b) => ({
			cid: b.cid,
			zh: b.zh,
			en: b.en,
			rev: b.rev,
		})),
	};
}

// applyRunToState records the latest per-CID sync outcome on the editor state
// so the UI can show success/failure dots and the failed filter works.
export function applyRunToState(state, run) {
	state.sync = state.sync || {};
	for (const rec of run.items || []) {
		state.sync[rec.cid] = {
			status: rec.status,
			code: rec.code || '',
			message: rec.message || '',
			runId: rec.runId,
			upstreamId: rec.upstreamId || '',
			attempt: rec.attempt || 1,
			at: rec.at,
		};
	}
	return state;
}

export function reviewCounts(state) {
	const list = findings(state);
	return {
		total: list.length,
		en: list.filter((f) => f.lane === 'en').length,
		zh: list.filter((f) => f.lane === 'zh').length,
		cids: pendingCids(state).length,
		failed: state.blocks.filter((b) => state.sync?.[b.cid]?.status === 'failed').length,
	};
}
