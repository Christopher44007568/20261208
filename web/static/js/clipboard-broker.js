import { MessageType } from './protocol.js';

export function stripHtml(html) {
  const template = document.createElement('template');
  template.innerHTML = String(html || '');
  return (template.content.textContent || '').replace(/\s+/g, ' ').trim();
}

async function writePlainWithExecCommand(text) {
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.style.position = 'fixed';
  textarea.style.left = '-9999px';
  document.body.appendChild(textarea);
  textarea.select();
  let copied = false;
  try {
    copied = document.execCommand('copy');
  } finally {
    textarea.remove();
  }
  if (!copied) throw new Error('浏览器拒绝了传统复制回退');
  return 'execCommand';
}

export async function writeClipboardItems(items) {
  const outcomes = [];
  for (const item of items || []) {
    try {
      if (item.format === 'text/plain' && navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(item.data);
        outcomes.push({ format: item.format, ok: true, method: 'clipboard.writeText' });
        continue;
      }
      if (item.format === 'text/html' && window.ClipboardItem && navigator.clipboard?.write) {
        const plainItem = (items || []).find((candidate) => candidate.format === 'text/plain');
        const plain = plainItem?.data || stripHtml(item.data);
        const clipboardItem = new ClipboardItem({
          'text/html': new Blob([item.data], { type: 'text/html' }),
          'text/plain': new Blob([plain], { type: 'text/plain' }),
        });
        await navigator.clipboard.write([clipboardItem]);
        outcomes.push({ format: item.format, ok: true, method: 'clipboard.write-html' });
        continue;
      }
      if (navigator.clipboard?.write && window.ClipboardItem) {
        const clipboardItem = new ClipboardItem({
          [item.format]: new Blob([item.data], { type: item.format }),
        });
        await navigator.clipboard.write([clipboardItem]);
        outcomes.push({ format: item.format, ok: true, method: 'clipboard.write-format' });
        continue;
      }
      const method = await writePlainWithExecCommand(String(item.data || ''));
      outcomes.push({ format: item.format, ok: true, method });
    } catch (error) {
      let fallbackMethod = null;
      try {
        fallbackMethod = await writePlainWithExecCommand(stripHtml(item.data) || String(item.data || ''));
      } catch (fallbackError) {
        // The structured negotiation result remains available in the ledger and target frame.
      }
      outcomes.push({
        format: item.format,
        ok: Boolean(fallbackMethod),
        method: fallbackMethod || 'failed',
        error: error.message,
      });
    }
  }
  return outcomes;
}

export function deliverConfirmedToTarget(core, state) {
  const targetInstanceId = core.regions.get(state.target.id);
  const targetPlugin = targetInstanceId ? core.plugins.get(targetInstanceId) : null;
  if (!targetPlugin?.sourceWindow) {
    return { delivered: false, reason: 'target-frame-not-connected' };
  }
  const items = state.result?.items || state.items || [];
  core.sendToPlugin(targetPlugin, MessageType.HOST_DELIVERY, {
    requestId: state.id,
    classKey: state.classKey,
    direction: state.direction,
    sourceRegion: state.source,
    targetRegion: state.target,
    formats: state.formats,
    items,
    receiptId: state.result?.receiptId || null,
  });
  return { delivered: true, targetInstanceId: targetPlugin.instanceId };
}
