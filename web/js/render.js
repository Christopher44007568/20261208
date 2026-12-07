// DOM rendering for the block tree, pending area and reference list.

import { findBlock, resolveRefs } from './engine.js';

export function renderTree(root, state, visibleRootIds, handlers) {
	root.innerHTML = '';
	if (visibleRootIds.length === 0) {
		const empty = document.createElement('p');
		empty.className = 'muted';
		empty.textContent = '没有匹配的块（空态，不是错误）。';
		root.append(empty);
		return;
	}
	visibleRootIds.forEach((id) => {
		const block = findBlock(state, id);
		if (block) {
			root.append(renderBlock(block, state, handlers, 0));
		}
	});
}

function renderBlock(block, state, handlers, depth) {
	const wrapper = document.createElement('div');
	wrapper.className = `block ${block.collapsed ? 'collapsed' : ''}`;
	wrapper.dataset.blockId = block.id;

	const row = document.createElement('div');
	row.className = 'block-row';

	const handle = document.createElement('span');
	handle.className = 'handle';
	handle.textContent = '⠿';
	handle.title = '拖动以移动（输入法组合期间锁定）';
	handle.draggable = true;
	handle.dataset.dragHandle = block.id;
	handle.addEventListener('dragstart', (event) => handlers.onDragStart(event, block.id));
	handle.addEventListener('dragend', (event) => handlers.onDragEnd(event, block.id));

	const caret = document.createElement('button');
	caret.className = 'caret';
	caret.textContent = block.children.length ? (block.collapsed ? '▶' : '▼') : '•';
	caret.disabled = block.children.length === 0;
	caret.addEventListener('click', () => handlers.onToggleCollapse(block.id));

	const tag = document.createElement('span');
	tag.className = 'type-tag';
	tag.textContent = block.type;

	const content = document.createElement('div');
	content.className = 'block-content';
	content.contentEditable = 'true';
	content.dataset.editId = block.id;
	content.textContent = block.text;
	content.addEventListener('focus', () => handlers.onFocus(block.id));
	content.addEventListener('compositionstart', handlers.onCompositionStart);
	content.addEventListener('compositionend', handlers.onCompositionEnd);
	content.addEventListener('blur', () => handlers.onTextBlur(block.id, content.textContent));

	const deleteBtn = document.createElement('button');
	deleteBtn.className = 'danger';
	deleteBtn.textContent = '删除';
	deleteBtn.addEventListener('click', () => handlers.onDelete(block.id));

	row.append(handle, caret, tag, content, deleteBtn);

	// Drop zone logic: top third = before, bottom third = after, middle = inside.
	wrapper.addEventListener('dragover', (event) => {
		event.preventDefault();
		const rect = wrapper.getBoundingClientRect();
		const ratio = (event.clientY - rect.top) / rect.height;
		wrapper.classList.remove('drop-before', 'drop-after', 'drop-inside');
		const zone = ratio < 0.33 ? 'before' : ratio > 0.66 ? 'after' : 'inside';
		wrapper.classList.add(`drop-${zone}`);
		event.dataTransfer.dropEffect = 'move';
	});
	wrapper.addEventListener('dragleave', () => {
		wrapper.classList.remove('drop-before', 'drop-after', 'drop-inside');
	});
	wrapper.addEventListener('drop', (event) => {
		event.preventDefault();
		const rect = wrapper.getBoundingClientRect();
		const ratio = (event.clientY - rect.top) / rect.height;
		const position = ratio < 0.33 ? 'before' : ratio > 0.66 ? 'after' : 'inside';
		wrapper.classList.remove('drop-before', 'drop-after', 'drop-inside');
		handlers.onDrop(block.id, position);
	});

	wrapper.append(row);

	if (block.children.length) {
		const children = document.createElement('div');
		children.className = 'block-children';
		block.children.forEach((childId) => {
			const child = findBlock(state, childId);
			if (child) {
				children.append(renderBlock(child, state, handlers, depth + 1));
			}
		});
		wrapper.append(children);
	}
	return wrapper;
}

export function renderPending(container, pending, handlers) {
	container.innerHTML = '';
	if (pending.length === 0) {
		const empty = document.createElement('p');
		empty.className = 'muted';
		empty.textContent = '待处理区为空。';
		container.append(empty);
		return;
	}
	pending.forEach((block) => {
		const item = document.createElement('div');
		item.className = 'pending-item';
		const label = document.createElement('span');
		label.textContent = `${block.type}: ${block.text || '(空)'} ${block.collapsed ? '▸' : ''}`;
		const actions = document.createElement('span');
		const restoreBtn = document.createElement('button');
		restoreBtn.textContent = '恢复';
		restoreBtn.addEventListener('click', () => handlers.onRestore(block.id));
		const purgeBtn = document.createElement('button');
		purgeBtn.className = 'danger';
		purgeBtn.textContent = '清除';
		purgeBtn.addEventListener('click', () => handlers.onPurge(block.id));
	actions.append(restoreBtn, purgeBtn);
		item.append(label, actions);
		container.append(item);
	});
}

export function renderRefs(container, state) {
	container.innerHTML = '';
	const refs = resolveRefs(state);
	if (refs.length === 0) {
		const empty = document.createElement('p');
		empty.className = 'muted';
		empty.textContent = '暂无引用。';
		container.append(empty);
		return;
	}
	refs.forEach((ref) => {
		const chip = document.createElement('div');
		chip.className = `ref-chip ${ref.status}`;
		const statusLabel = { ok: '有效', pending: '待处理', broken: '失效' }[ref.status];
		chip.textContent = `${ref.from} → ${ref.to}（${statusLabel}）`;
		container.append(chip);
	});
}
