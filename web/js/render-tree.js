import { h, clearElement } from './dom.js';
import { FIELDS, fieldByKey, operatorsForField, operatorMeta, fieldLabel, operatorLabel } from './schema.js';
import { collectGroups } from './path-utils.js';

function selectElement({ nodeId, fieldKey, value, options, focusKey, ariaLabel }) {
  const select = h('select', {
    className: 'input',
    attrs: {
      'data-node-id': nodeId,
      'data-node-field': fieldKey,
      'aria-label': ariaLabel ?? fieldKey,
    },
    value: value ?? '',
  });
  for (const option of options) {
    const item = h('option', { attrs: { value: option.value }, text: option.label });
    if (String(option.value) === String(value)) item.selected = true;
    select.append(item);
  }
  if (focusKey) select.dataset.focusKey = focusKey;
  return select;
}

function textInput({ nodeId, fieldKey, value, placeholder, inputMode, focusKey }) {
  return h('input', {
    className: 'input',
    value: value ?? '',
    attrs: {
      type: 'text',
      'data-node-id': nodeId,
      'data-node-field': fieldKey,
      'data-focus-key': focusKey ?? `${nodeId}:${fieldKey}`,
      placeholder: placeholder ?? '',
      ...(inputMode ? { inputmode: inputMode } : {}),
      autocomplete: 'off',
    },
  });
}

function actionButton(label, action, nodeId, extraClass = '', title = '') {
  return h('button', {
    type: 'button',
    className: `icon-btn ${extraClass}`.trim(),
    dataset: { action, nodeId },
    attrs: title ? { title } : {},
    text: label,
  });
}

function firstNodeError(nodeId, diagnosticsByNode) {
  const list = diagnosticsByNode?.get(nodeId) ?? [];
  return list.find((item) => item.severity === 'error') ?? null;
}

function renderCondition(node, context) {
  const field = fieldByKey(node.field) ?? FIELDS[0];
  const meta = operatorMeta(field, node.operator) ?? operatorsForField(field)[0];
  const body = h('div', { className: 'node-body' });

  body.append(h('div', { className: 'field-control' }, [
    h('label', { text: '字段' }),
    selectElement({
      nodeId: node.id, fieldKey: 'field', value: node.field,
      options: FIELDS.map((item) => ({ value: item.key, label: `${item.label} (${item.key})` })),
      ariaLabel: '选择字段',
    }),
  ]));

  body.append(h('div', { className: 'field-control' }, [
    h('label', { text: '运算符' }),
    selectElement({
      nodeId: node.id, fieldKey: 'operator', value: node.operator,
      options: operatorsForField(field).map((item) => ({ value: item.value, label: item.label })),
      ariaLabel: '选择运算符',
    }),
  ]));

  if (meta?.needsRange) {
    const range = h('div', { className: 'range-grid field-control' }, [
      h('div', { className: 'field-control' }, [
        h('label', { text: '下界' }),
        textInput({ nodeId: node.id, fieldKey: 'min', value: node.min, inputMode: field.type === 'number' ? 'decimal' : undefined, placeholder: field.type === 'date' ? 'YYYY-MM-DD' : '最小值' }),
      ]),
      h('span', { className: 'range-separator', text: '—' }),
      h('div', { className: 'field-control' }, [
        h('label', { text: '上界' }),
        textInput({ nodeId: node.id, fieldKey: 'max', value: node.max, inputMode: field.type === 'number' ? 'decimal' : undefined, placeholder: field.type === 'date' ? 'YYYY-MM-DD' : '最大值' }),
      ]),
    ]);
    body.append(range);
  } else if (meta?.needsValues) {
    const chips = h('div', { className: 'checkbox-row' });
    for (const option of field.options ?? []) {
      const checkbox = h('input', {
        attrs: { type: 'checkbox', 'data-node-id': node.id, 'data-enum-option': option.value, 'aria-label': option.label },
        checked: (node.values ?? []).includes(option.value),
      });
      chips.append(h('label', { className: 'checkbox-chip' }, [checkbox, document.createTextNode(option.label)]));
    }
    body.append(h('div', { className: 'field-control span-full' }, [h('label', { text: '枚举值（可多选）' }), chips]));
  } else if (meta?.needsValue) {
    let control;
    if (field.type === 'enum') {
      control = selectElement({
        nodeId: node.id, fieldKey: 'value', value: node.value,
        options: (field.options ?? []).map((option) => ({ value: option.value, label: option.label })),
        ariaLabel: '选择枚举值',
      });
    } else {
      control = textInput({
        nodeId: node.id, fieldKey: 'value', value: node.value,
        inputMode: field.type === 'number' ? 'decimal' : undefined,
        placeholder: field.type === 'date' ? 'YYYY-MM-DD' : field.type === 'tags' ? '标签名' : '比较值',
      });
    }
    body.append(h('div', { className: 'field-control' }, [h('label', { text: '比较值' }), control]));
  } else {
    body.append(h('div', { className: 'field-control span-full' }, [
      h('label', { text: '值' }),
      h('div', { className: 'muted-note', text: '该运算符不需要额外值' }),
    ]));
  }

  return body;
}

function renderReference(node, context) {
  const options = [...context.groupMap.values()].map((group) => ({
    value: group.node.id,
    label: `${group.node.id} · ${group.path}`,
  }));
  if (node.refId && !context.groupMap.has(node.refId)) {
    options.unshift({ value: node.refId, label: `缺失目标 ${node.refId}` });
  }
  const body = h('div', { className: 'node-body' }, [
    h('div', { className: 'field-control span-full' }, [
      h('label', { text: '引用目标分组' }),
      selectElement({ nodeId: node.id, fieldKey: 'refId', value: node.refId, options, ariaLabel: '选择引用分组' }),
    ]),
  ]);
  return body;
}

function renderNode(node, context, isRoot = false) {
  const error = firstNodeError(node.id, context.diagnosticsByNode);
  const cycle = (context.diagnosticsByNode.get(node.id) ?? []).some((item) => item.code === 'cyclic_dependency');
  const cardClass = [
    'node-card',
    error ? 'has-error' : '',
    cycle ? 'is-cycle' : '',
    context.selectedNodeId === node.id ? 'is-selected' : '',
  ].filter(Boolean).join(' ');

  const card = h('div', {
    className: cardClass,
    dataset: { nodeId: node.id, path: context.path ?? '', nodeKind: node.kind },
  });

  const head = h('div', { className: 'node-head' });
  if (!isRoot) {
    head.append(h('span', {
      className: 'drag-handle',
      draggable: true,
      dataset: { action: 'drag-start', nodeId: node.id },
      attrs: { title: '拖动节点调整位置' },
      text: '⠿',
    }));
  }

  const tagLabel = node.kind === 'group' ? '分组' : node.kind === 'reference' ? '引用' : '条件';
  head.append(h('span', { className: `node-type-tag ${node.kind}`, text: tagLabel }));

  let title = '';
  if (node.kind === 'condition') title = `${fieldLabel(node.field)} · ${operatorLabel(node.field, node.operator)}`;
  if (node.kind === 'group') title = `${node.logic === 'or' ? '任一满足 OR' : '全部满足 AND'} · ${node.children?.length ?? 0} 个子节点`;
  if (node.kind === 'reference') title = `引用分组 → ${node.refId || '未选择'}`;
  head.append(h('span', { className: 'node-title', text: title }));
  head.append(h('span', { className: 'node-path', text: context.path ?? 'root' }));

  const actions = h('div', { className: 'node-actions' });
  if (!isRoot) {
    actions.append(actionButton('↑', 'move-up', node.id, '', '上移'));
    actions.append(actionButton('↓', 'move-down', node.id, '', '下移'));
    actions.append(actionButton('删除', 'delete-node', node.id, 'danger'));
  }
  head.append(actions);
  card.append(head);

  if (node.kind === 'condition') card.append(renderCondition(node, context));
  if (node.kind === 'reference') card.append(renderReference(node, context));

  if (node.kind === 'group') {
    const logicControl = h('div', { className: 'node-body' }, [
      h('div', { className: 'field-control' }, [
        h('label', { text: '组间关系' }),
        selectElement({
          nodeId: node.id, fieldKey: 'logic', value: node.logic,
          options: [{ value: 'and', label: 'AND：全部满足' }, { value: 'or', label: 'OR：任一满足' }],
          ariaLabel: '组间关系',
        }),
      ]),
    ]);
    card.append(logicControl);

    if ((node.children ?? []).length === 0) {
      card.append(h('div', { className: 'empty-group-note', text: '空分组：该节点已被路径诊断标记，请添加子节点。' }));
    } else {
      const children = h('div', { className: 'tree-children' });
      node.children.forEach((child, index) => {
        children.append(renderNode(child, { ...context, path: `root${context.path === 'root' ? '' : context.path.replace(/^root/, '')}.children[${index}]` }, false));
      });
      card.append(children);
    }

    const addRow = h('div', { className: 'node-add-row' }, [
      actionButton('+ 条件', 'add-condition', node.id, 'btn-small'),
      actionButton('+ 子分组', 'add-group', node.id, 'btn-small'),
      actionButton('+ 引用分组', 'add-reference', node.id, 'btn-small'),
    ]);
    card.append(addRow);
  }

  if (error) {
    card.append(h('div', { className: 'node-message', dataset: { diagnosticCode: error.code }, text: `⚠ ${error.message}` }));
  }
  return card;
}

export function createQueryTree(root, options = {}) {
  const container = h('div', { className: 'tree-root', dataset: { testid: 'tree-root' } });
  const groupMap = collectGroups(root);
  const context = {
    diagnosticsByNode: options.diagnosticsByNode ?? new Map(),
    selectedNodeId: options.selectedNodeId ?? null,
    groupMap,
    path: 'root',
  };
  container.append(renderNode(root, context, true));
  return container;
}

export function renderQueryTree(container, root, options = {}) {
  clearElement(container);
  const tree = createQueryTree(root, options);
  container.append(tree);
  if (options.focus) restoreTreeFocus(container, options.focus);
}

export function restoreTreeFocus(container, focus) {
  if (!focus?.key) return;
  const selector = `[data-focus-key="${String(focus.key).replace(/"/g, '\\"')}"]`;
  const element = container.querySelector(selector);
  if (!element || typeof element.focus !== 'function') return;
  element.focus();
  if (typeof focus.start === 'number' && typeof element.setSelectionRange === 'function') {
    try { element.setSelectionRange(focus.start, focus.end ?? focus.start); } catch { /* number/select unsupported */ }
  }
}
