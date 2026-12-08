import { h, clearElement, formatCellValue, formatTime } from './dom.js';
import { FIELDS, FIELD_MAP } from './schema.js';

export function renderDiagnostics(container, diagnostics, options = {}) {
  clearElement(container);
  if (!diagnostics.length) {
    container.append(h('div', { className: 'empty-diagnostics', dataset: { testid: 'diagnostic-empty' }, text: '✓ 空分组、无效值、规则冲突与循环依赖均未发现。' }));
    return;
  }
  for (const diagnostic of diagnostics) {
    const item = h('button', {
      type: 'button',
      className: `diagnostic-item ${options.focusedNodeId === diagnostic.nodeId ? 'is-focused' : ''}`,
      dataset: {
        action: 'focus-diagnostic',
        nodeId: diagnostic.nodeId ?? '',
        path: diagnostic.path,
        code: diagnostic.code,
        testid: 'diagnostic',
      },
      attrs: { 'data-testid': 'diagnostic' },
    }, [
      h('span', { className: 'diagnostic-code', text: diagnostic.code }),
      h('span', { className: 'diagnostic-message', text: diagnostic.message }),
      h('span', { className: 'diagnostic-path', text: `路径：${diagnostic.path}${diagnostic.fieldPath ? ` · 字段：${diagnostic.fieldPath}` : ''}` }),
      diagnostic.suggestion ? h('span', { className: 'diagnostic-suggestion', text: `建议：${diagnostic.suggestion}` }) : null,
      diagnostic.relatedPath ? h('span', { className: 'diagnostic-path', text: `关联节点：${diagnostic.relatedPath}（${diagnostic.relatedNodeId}）` }) : null,
    ]);
    container.append(item);
  }
}

export function renderResultRows(tbody, records, options = {}) {
  clearElement(tbody);
  if (!records.length) {
    const row = h('tr', {}, [h('td', { attrs: { colspan: '7' }, className: 'empty-row', text: '当前查询没有匹配记录；请查看路径级诊断。' })]);
    tbody.append(row);
    return;
  }
  for (const record of records) {
    const row = h('tr', {
      className: options.selectedRecordId === record.id ? 'is-selected' : '',
      dataset: { action: 'select-record', recordId: record.id, testid: 'result-row' },
      attrs: { 'data-testid': 'result-row' },
    }, [
      h('td', { text: record.id }),
      h('td', { text: record.customer }),
      h('td', { text: formatCellValue(record.channel, FIELD_MAP.get('channel')) }),
      h('td', { text: formatCellValue(record.status, FIELD_MAP.get('status')) }),
      h('td', { className: 'num', text: formatCellValue(record.amount, FIELD_MAP.get('amount')) }),
      h('td', { className: 'num', text: formatCellValue(record.age, FIELD_MAP.get('age')) }),
      h('td', { className: 'num', text: formatCellValue(record.score, FIELD_MAP.get('score')) }),
    ]);
    tbody.append(row);
  }
}

export function renderSamplesTable(head, body, data) {
  clearElement(head);
  clearElement(body);
  const columns = FIELDS;
  head.append(h('tr', {}, columns.map((field) => h('th', { className: field.type === 'number' ? 'num' : '', text: field.label }))));
  for (const record of data.records) {
    body.append(h('tr', {}, columns.map((field) => h('td', {
      className: field.type === 'number' ? 'num' : '',
      text: formatCellValue(record[field.key], field),
    }))));
  }
}

export function renderSavedList(container, savedQueries, handlers) {
  clearElement(container);
  if (!savedQueries.length) {
    container.append(h('div', { className: 'saved-empty', dataset: { testid: 'saved-empty' }, text: '还没有保存查询。在构建器中点击“保存查询”，当前结果选择不会被改变。' }));
    return;
  }
  for (const saved of savedQueries) {
    const card = h('article', { className: 'saved-card', dataset: { savedId: saved.id, testid: 'saved-card' } }, [
      h('h3', { text: saved.name }),
      h('p', { text: `保存时间：${formatTime(saved.createdAt)}` }),
      h('p', { text: `保存时匹配：${saved.resultCount ?? '—'} / ${saved.total ?? '—'} 条` }),
      h('p', { className: 'node-path', text: `快照节点：${saved.query?.root?.id ?? 'root'}` }),
      h('div', { className: 'saved-card-actions' }, [
        h('button', { type: 'button', className: 'btn btn-small btn-primary', dataset: { action: 'load-saved', savedId: saved.id, testid: 'load-saved' }, text: '载入构建器' }),
        h('button', { type: 'button', className: 'btn btn-small btn-danger-ghost', dataset: { action: 'delete-saved', savedId: saved.id, testid: 'delete-saved' }, text: '删除' }),
      ]),
    ]);
    container.append(card);
  }
}

export function renderServerResponse(element, payload) {
  element.textContent = typeof payload === 'string' ? payload : JSON.stringify(payload, null, 2);
}
