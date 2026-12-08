import { sanitizeHtml } from './safe-html.js';

export function logMessage(element, message, type = 'info') {
  const line = document.createElement('div');
  line.className = `log-line ${type}`;
  const time = new Date().toLocaleTimeString('zh-CN', { hour12: false });
  line.textContent = `[${time}] ${message}`;
  element.appendChild(line);
  while (element.children.length > 60) element.firstElementChild.remove();
  element.scrollTop = element.scrollHeight;
}

function moveSelectionToEnd(editor) {
  editor.focus();
  const range = document.createRange();
  range.selectNodeContents(editor);
  range.collapse(false);
  const selection = window.getSelection();
  selection.removeAllRanges();
  selection.addRange(range);
  return range;
}

export function insertClipItem(editor, item, mode = 'cursor') {
  editor.focus();
  const selection = window.getSelection();
  let range;
  if (mode === 'append' || !selection.rangeCount || !editor.contains(selection.anchorNode)) {
    range = moveSelectionToEnd(editor);
  } else {
    range = selection.getRangeAt(0);
    if (!editor.contains(range.startContainer)) {
      range = moveSelectionToEnd(editor);
    }
  }
  range.deleteContents();

  if (item.format === 'text/html') {
    const template = document.createElement('template');
    template.innerHTML = sanitizeHtml(item.data);
    const fragment = template.content;
    const lastNode = fragment.lastChild;
    range.insertNode(fragment);
    if (lastNode) {
      range.setStartAfter(lastNode);
      range.collapse(true);
      selection.removeAllRanges();
      selection.addRange(range);
    }
  } else {
    const text = item.format === 'application/json' && typeof item.data === 'string'
      ? prettyJson(item.data)
      : item.data;
    const textNode = document.createTextNode(text);
    range.insertNode(textNode);
    range.setStartAfter(textNode);
    range.collapse(true);
    selection.removeAllRanges();
    selection.addRange(range);
  }
  editor.dispatchEvent(new Event('input', { bubbles: true }));
}

function prettyJson(value) {
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

export function addInboxItems(inbox, items, editor) {
  const empty = inbox.querySelector('.empty-state');
  if (empty) empty.remove();
  for (const item of items || []) {
    const card = document.createElement('article');
    card.className = 'inbox-item';

    const head = document.createElement('div');
    head.className = 'inbox-head';
    const format = document.createElement('span');
    format.className = 'inbox-format';
    format.textContent = item.format;
    const actions = document.createElement('div');
    actions.className = 'inbox-actions';

    const insertButton = document.createElement('button');
    insertButton.className = 'btn btn-ok btn-small';
    insertButton.type = 'button';
    insertButton.textContent = '插入光标处';
    insertButton.addEventListener('click', () => insertClipItem(editor, item, 'cursor'));

    const appendButton = document.createElement('button');
    appendButton.className = 'btn btn-ghost btn-small';
    appendButton.type = 'button';
    appendButton.textContent = '追加到草稿';
    appendButton.addEventListener('click', () => insertClipItem(editor, item, 'append'));

    const discardButton = document.createElement('button');
    discardButton.className = 'btn btn-ghost btn-small';
    discardButton.type = 'button';
    discardButton.textContent = '丢弃';
    discardButton.addEventListener('click', () => card.remove());

    actions.append(insertButton, appendButton, discardButton);
    head.append(format, actions);

    const preview = document.createElement('pre');
    preview.textContent = item.data.length > 1200 ? `${item.data.slice(0, 1200)}…` : item.data;
    card.append(head, preview);
    inbox.prepend(card);
  }
}
