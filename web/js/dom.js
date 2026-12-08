export function h(tag, options = {}, children = []) {
  const element = document.createElement(tag);
  const {
    className = '', dataset = {}, attrs = {}, text = null, html = null,
    value = undefined, checked = false, disabled = false, draggable = null,
    ...events
  } = options;
  if (className) element.className = className;
  for (const [key, val] of Object.entries(dataset)) {
    element.dataset[key] = String(val);
  }
  for (const [key, val] of Object.entries(attrs)) {
    if (val === null || val === undefined || val === false) continue;
    element.setAttribute(key, String(val));
  }
  if (value !== undefined) element.value = value;
  if (checked) element.checked = true;
  if (disabled) element.disabled = true;
  if (draggable !== null) element.draggable = draggable;
  if (text !== null) element.textContent = text;
  if (html !== null) element.innerHTML = html;
  for (const [key, handler] of Object.entries(events)) {
    if (key.startsWith('on') && typeof handler === 'function') {
      element.addEventListener(key.slice(2).toLowerCase(), handler);
    }
  }
  const childList = Array.isArray(children) ? children : [children];
  for (const child of childList) {
    if (child === null || child === undefined || child === false) continue;
    element.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return element;
}

export function clearElement(element) {
  while (element.firstChild) element.removeChild(element.firstChild);
}

export function formatCellValue(value, field) {
  if (Array.isArray(value)) return value.join('、');
  if (value === null || value === undefined || value === '') return '—';
  if (field?.type === 'enum') {
    return field.options?.find((option) => option.value === value)?.label ?? String(value);
  }
  if (field?.type === 'number') {
    return Number.isInteger(value) ? String(value) : Number(value).toFixed(1).replace(/\.0$/, '');
  }
  return String(value);
}

export function formatTime(timestamp) {
  const date = new Date(timestamp);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString('zh-CN', { hour12: false });
}
