const ALLOWED_TAGS = new Set([
  'A', 'B', 'BLOCKQUOTE', 'BR', 'CODE', 'EM', 'H1', 'H2', 'H3', 'H4',
  'I', 'LI', 'OL', 'P', 'PRE', 'QUOTE', 'SPAN', 'STRONG', 'TABLE',
  'TBODY', 'TD', 'TFOOT', 'TH', 'THEAD', 'TR', 'UL', 'DIV', 'SECTION',
]);

const ALLOWED_ATTRS = new Set(['href', 'title', 'colspan', 'rowspan', 'data-format']);

function safeUrl(value) {
  const trimmed = String(value || '').trim();
  if (!trimmed) return false;
  if (/^https?:\/\//i.test(trimmed) || trimmed.startsWith('#') || trimmed.startsWith('mailto:')) {
    return true;
  }
  return false;
}

export function sanitizeHtml(html) {
  const template = document.createElement('template');
  template.innerHTML = String(html || '');
  const walk = (node) => {
    for (const child of [...node.childNodes]) {
      if (child.nodeType === Node.TEXT_NODE) continue;
      if (child.nodeType !== Node.ELEMENT_NODE) {
        child.remove();
        continue;
      }
      const tag = child.tagName;
      if (!ALLOWED_TAGS.has(tag)) {
        const text = document.createTextNode(child.textContent || '');
        child.replaceWith(text);
        continue;
      }
      for (const attribute of [...child.attributes]) {
        const name = attribute.name.toLowerCase();
        if (name.startsWith('on') || name === 'style' || name === 'src' || name === 'formaction') {
          child.removeAttribute(attribute.name);
        } else if (name === 'href') {
          if (safeUrl(attribute.value)) child.setAttribute('href', attribute.value);
          else child.removeAttribute('href');
        } else if (!ALLOWED_ATTRS.has(name)) {
          child.removeAttribute(attribute.name);
        }
      }
      if (tag === 'A' && child.getAttribute('href')) {
        child.setAttribute('rel', 'noopener noreferrer');
        child.setAttribute('target', '_blank');
      }
      walk(child);
    }
  };
  walk(template.content);
  return template.innerHTML;
}
