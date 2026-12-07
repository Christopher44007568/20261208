import { api } from './api.js';
import {
	createDocument,
	moveBlock,
	convertBlocks,
	toggleCollapse,
	deleteBlock,
	restorePending,
	filterRoots,
	canStartDrag,
} from './engine.js';
import { History, cloneState } from './history.js';
import { renderTree, renderPending, renderRefs } from './render.js';

const els = {
	tree: document.querySelector('#block-tree'),
	pending: document.querySelector('#pending-list'),
	refs: document.querySelector('#ref-list'),
	banner: document.querySelector('#status-banner'),
	filterInput: document.querySelector('#filter-input'),
	filterType: document.querySelector('#filter-type'),
	clearFilter: document.querySelector('#clear-filter'),
	convertType: document.querySelector('#convert-type'),
	convertBtn: document.querySelector('#convert-selected'),
	undoBtn: document.querySelector('#undo-btn'),
	redoBtn: document.querySelector('#redo-btn'),
	imeNote: document.querySelector('#ime-note'),
};

const app = {
	state: null,
	history: null,
	compositionActive: false,
	dragBlockId: null,
	focusId: null,
	selection: null,
	filter: { q: '', type: '' },
	filteredRootIds: null,
};

function showBanner(kind, message, notCompleted = []) {
	els.banner.hidden = false;
	els.banner.className = `status-banner ${kind}`;
	els.banner.innerHTML = `<div>${message}</div>`;
	if (notCompleted.length) {
		const heading = document.createElement('div');
		heading.textContent = '未完成项：';
		els.banner.append(heading);
		const list = document.createElement('ul');
		list.className = 'incomplete-list';
		notCompleted.forEach((item) => {
			const li = document.createElement('li');
			li.textContent = `${item.id} — ${item.reason}`;
			list.append(li);
		});
		els.banner.append(list);
	}
}

function hideBanner() {
	els.banner.hidden = true;
}

function saveFocus() {
	app.focusId = document.activeElement?.dataset?.editId || app.focusId || null;
	const selection = window.getSelection();
	if (selection && selection.rangeCount) {
		const range = selection.getRangeAt(0);
		app.selection = { offset: range.startOffset };
	}
}

function restoreFocus() {
	if (!app.focusId) {
		return;
	}
	const node = document.querySelector(`[data-edit-id="${CSS.escape(app.focusId)}"]`);
	if (node) {
		node.focus();
	}
}

function visibleRootIds() {
	const { q, type } = app.filter;
	if (!q && !type) {
		return app.state.order;
	}
	// When a service-backed filter is active, the server supplies the matching
	// roots; fall back to the local engine before the first response arrives.
	return app.filteredRootIds ?? filterRoots(app.state, q, type);
}

function render() {
	const roots = visibleRootIds();
	renderTree(els.tree, app.state, roots, handlers);
	renderPending(els.pending, app.state.pending, handlers);
	renderRefs(els.refs, app.state);
	els.undoBtn.disabled = !app.history.canUndo();
	els.redoBtn.disabled = !app.history.canRedo();
	restoreFocus();
}

// Deep copy used to validate an operation without touching live state.
function cloneForProbe() {
	return cloneState(app.state);
}

const handlers = {
	onCompositionStart() {
		app.compositionActive = true;
		els.imeNote.hidden = false;
		document.querySelectorAll('[data-drag-handle]').forEach((handle) => {
			handle.draggable = false;
			handle.classList.add('locked');
		});
	},

	onCompositionEnd() {
		app.compositionActive = false;
		els.imeNote.hidden = true;
		document.querySelectorAll('[data-drag-handle]').forEach((handle) => {
			handle.draggable = true;
			handle.classList.remove('locked');
		});
	},

	onDragStart(event, blockId) {
		if (!canStartDrag(app.compositionActive, event)) {
			event.preventDefault();
			showBanner('error', '输入法组合进行中，已阻止拖拽（不会产生重复内容）。');
			return;
		}
		hideBanner();
		app.dragBlockId = blockId;
		event.dataTransfer.setData('text/plain', blockId);
		event.dataTransfer.effectAllowed = 'move';
		event.currentTarget.closest('.block').classList.add('dragging');
	},

	onDragEnd(event) {
		app.dragBlockId = null;
		event.currentTarget.closest('.block')?.classList.remove('dragging');
		document.querySelectorAll('.block').forEach((node) => {
			node.classList.remove('drop-before', 'drop-after', 'drop-inside');
		});
	},

	onDrop(targetId, position) {
		const blockId = app.dragBlockId || '';
		if (!blockId) {
			return;
		}
		// Validate first against a throwaway check so a rejected move changes
		// nothing and leaves the undo stack untouched.
		const probe = moveBlock(cloneForProbe(), blockId, targetId, position, app.compositionActive);
		if (!probe.ok) {
			showBanner('error', '移动被拒绝。', probe.notCompleted);
			return;
		}
		// Snapshot the pre-move state (position + focus), then mutate for real.
		saveFocus();
		app.history.push(app.state, app.focusId, app.selection);
		const localResult = moveBlock(app.state, blockId, targetId, position, app.compositionActive);
		if (!localResult.ok) {
			render();
			return;
		}
		render();
		// Persist through the Go service and reconcile with its authoritative doc.
		api.move(blockId, targetId, position)
			.then((env) => {
				applyServerDocument(env.data);
				hideBanner();
			})
			.catch((error) => showBanner('error', `服务拒绝移动：${error.message}（本地操作未提交）`, [
				{ id: blockId, reason: error.code || 'service_error' },
			]));
	},

	onToggleCollapse(id) {
		saveFocus();
		app.history.push(app.state, app.focusId, app.selection);
		toggleCollapse(app.state, id);
		render();
	},

	onFocus(id) {
		app.focusId = id;
	},

	onTextBlur(id, text) {
		const block = app.state.blocks.find((item) => item.id === id);
		if (block && block.text !== text) {
			saveFocus();
			app.history.push(app.state, app.focusId, app.selection);
			block.text = text;
		}
	},

	onDelete(id) {
		const probe = deleteBlock(cloneForProbe(), id);
		if (!probe.ok) {
			showBanner('error', '删除失败。', probe.notCompleted);
			return;
		}
		saveFocus();
		app.history.push(app.state, app.focusId, app.selection);
		const result = deleteBlock(app.state, id);
		if (!result.ok) {
			showBanner('error', '删除失败。', result.notCompleted);
			return;
		}
		render();
		api.deleteBlock(id)
			.then((env) => {
				applyServerDocument(env.data.document, env.data.pending || []);
				showBanner('info', `已删除 ${id}，子块已放入待处理区。`, env.data.notCompleted || []);
			})
			.catch((error) => showBanner('error', `服务删除失败：${error.message}`, [
				{ id, reason: error.code || 'service_error' },
			]));
	},

	onRestore(id) {
		const probe = restorePending(cloneForProbe(), id);
		if (!probe.ok) {
			showBanner('error', '恢复失败。', probe.notCompleted);
			return;
		}
		saveFocus();
		app.history.push(app.state, app.focusId, app.selection);
		const result = restorePending(app.state, id);
		if (!result.ok) {
			showBanner('error', '恢复失败。', result.notCompleted);
			return;
		}
		render();
		api.restore(id)
			.then((env) => applyServerDocument(env.data))
			.catch((error) => showBanner('error', `服务恢复失败：${error.message}`, [
				{ id, reason: error.code || 'service_error' },
			]));
	},

	onPurge(id) {
		api.purge(id)
			.then((env) => {
				app.state.pending = env.status === 'empty' ? [] : env.data;
				render();
			})
			.catch((error) => showBanner('error', `清除失败：${error.message}`, [
				{ id, reason: error.code || 'service_error' },
			]));
	},
};

function applyServerDocument(doc, explicitPending = null) {
	app.state.blocks = doc.blocks;
	app.state.order = doc.order;
	app.state.refs = doc.refs;
	if (explicitPending) {
		app.state.pending = explicitPending;
	} else {
		app.state.pending = (doc.pendingIds || []).map((id) =>
			app.state.pending.find((block) => block.id === id) ||
			{ id, type: 'unknown', text: '', collapsed: false, children: [] },
		);
	}
	render();
}

// Filtering goes through the service. A zero-match "empty" status and a
// service "error" status are rendered on strictly separate code paths.
async function applyFilter() {
	try {
		const env = await api.getDocument(app.filter);
		if (env.status === 'empty') {
			// Keep the full local tree; only the rendered root set narrows.
			app.filteredRootIds = [];
			render();
			showBanner('empty', '过滤条件没有匹配的根块：这是空态，不是服务错误。');
			return;
		}
		hideBanner();
		if (app.filter.q || app.filter.type) {
			const payload = env.data;
			// The service decides matching roots; the full local tree is kept
			// so clearing the filter restores the complete operation hierarchy.
			app.filteredRootIds = payload.order;
			app.state.refs = payload.refs;
		} else {
			app.filteredRootIds = null;
			applyServerDocument(env.data);
		}
		render();
	} catch (error) {
		showBanner('error', `服务错误（${error.code || error.httpStatus}）：${error.message}`, [
			{ id: 'filter', reason: error.traceId || 'request_failed' },
		]);
	}
}

els.filterInput.addEventListener('input', () => {
	app.filter.q = els.filterInput.value;
	applyFilter();
});

els.filterType.addEventListener('change', () => {
	app.filter.type = els.filterType.value;
	applyFilter();
});

els.clearFilter.addEventListener('click', () => {
	els.filterInput.value = '';
	els.filterType.value = '';
	app.filter = { q: '', type: '' };
	app.filteredRootIds = null;
	hideBanner();
	loadDocument();
});

els.convertBtn.addEventListener('click', () => {
	const ids = app.state.order; // batch conversion across current root level
	const toType = els.convertType.value;
	const probe = convertBlocks(cloneForProbe(), ids, toType);
	if (!probe.ok) {
		showBanner('error', '批量转换未能完成任何块。', probe.notCompleted);
		return;
	}
	saveFocus();
	app.history.push(app.state, app.focusId, app.selection);
	const result = convertBlocks(app.state, ids, toType);
	render();
	api.convert(ids, toType)
		.then((env) => {
			const notCompleted = env.data.notCompleted || [];
			if (notCompleted.length) {
				showBanner('info',
					`批量转换完成 ${env.data.completedIds.length} 个，以下内容未完成：`, notCompleted);
			} else {
				showBanner('info', `批量转换完成，块身份保持不变（${env.count} 个）。`);
			}
			applyServerDocument(env.data.document);
		})
		.catch((error) => showBanner('error', `批量转换失败：${error.message}`, result.notCompleted));
});

els.undoBtn.addEventListener('click', () => {
	const entry = app.history.undo(app.state, app.focusId, app.selection);
	if (!entry) {
		return;
	}
	Object.assign(app.state, entry.state);
	app.focusId = entry.focusId;
	app.selection = entry.selection;
	render();
	showBanner('info', '已撤销：位置与焦点恢复到操作前。');
});

els.redoBtn.addEventListener('click', () => {
	const entry = app.history.redo(app.state, app.focusId, app.selection);
	if (!entry) {
		return;
	}
	Object.assign(app.state, entry.state);
	app.focusId = entry.focusId;
	app.selection = entry.selection;
	render();
});

async function loadDocument() {
	try {
		app.filteredRootIds = null;
		const env = await api.getDocument();
		if (env.status === 'empty') {
			showBanner('empty', '文档为空：没有任何块（空态，不是错误）。');
			app.state = createDocument([], [], []);
		} else {
			const doc = env.data;
			app.state = createDocument(doc.blocks, doc.order, doc.refs);
			app.state.pending = [];
			const pendingEnv = await api.getPending();
			app.state.pending = pendingEnv.status === 'empty' ? [] : pendingEnv.data;
			hideBanner();
		}
		app.history = new History(app.state);
		render();
	} catch (error) {
		showBanner('error', `无法加载文档（${error.code || error.httpStatus}）：${error.message}`, [
			{ id: 'document', reason: error.traceId || 'request_failed' },
		]);
		app.state = createDocument([], [], []);
		app.history = new History(app.state);
		render();
	}
}

loadDocument();
