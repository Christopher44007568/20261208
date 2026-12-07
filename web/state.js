// Pure browser-state helpers kept framework-free so they can be unit
// tested in Node and reused by the print preview controller.

export function safeText(el, text) {
  el.textContent = text == null ? "" : String(text);
}

export function createFieldRow(doc, label, value, opts = {}) {
  const row = doc.createElement("div");
  row.className = "field-row";
  const key = doc.createElement("span");
  key.className = "k";
  safeText(key, label);
  if (opts.sensitive) {
    const tag = doc.createElement("span");
    tag.className = "tag";
    tag.textContent = "敏感";
    key.appendChild(tag);
  }
  const val = doc.createElement("span");
  if (opts.masked) val.className = "masked";
  // textContent assignment makes any embedded markup inert; scripts can
  // never be parsed or executed from a text node.
  safeText(val, value);
  row.append(key, val);
  return row;
}

export function cssPath(el) {
  if (!(el instanceof Element)) return null;
  const parts = [];
  let node = el;
  while (node && node.nodeType === Node.ELEMENT_NODE && parts.length < 6) {
    let part = node.nodeName.toLowerCase();
    if (node.id) {
      parts.unshift("#" + node.id);
      break;
    }
    const parent = node.parentElement;
    if (parent) {
      const siblings = [...parent.children].filter(
        (n) => n.nodeName === node.nodeName,
      );
      if (siblings.length > 1) {
        part += `:nth-of-type(${siblings.indexOf(node) + 1})`;
      }
    }
    parts.unshift(part);
    node = parent;
  }
  return parts.join(" > ");
}

// Capture scroll position, focus identity and the exact screen markup so
// the display can be rebuilt identically when the preview closes.
export function captureScreenState(win, doc, screenEl) {
  const active = doc.activeElement;
  return {
    scrollY: win.scrollY,
    viewScrollTop: screenEl.scrollTop,
    focusedId: active && active.id ? active.id : null,
    focusedSelector: active && !active.id ? cssPath(active) : null,
    bodyOverflow: doc.body.style.overflow,
    screenHTML: screenEl.innerHTML,
  };
}

export function restoreScreenState(win, doc, screenEl, saved) {
  if (!saved) return;
  screenEl.innerHTML = saved.screenHTML;
  doc.body.style.overflow = saved.bodyOverflow;
  screenEl.scrollTop = saved.viewScrollTop;
  win.scrollTo(0, saved.scrollY);
  let target = null;
  if (saved.focusedId) target = doc.getElementById(saved.focusedId);
  if (!target && saved.focusedSelector) {
    try {
      target = doc.querySelector(saved.focusedSelector);
    } catch (_) {
      target = null;
    }
  }
  if (target && typeof target.focus === "function") {
    target.focus({ preventScroll: true });
  }
}
