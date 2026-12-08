import { createBrowserLoader } from './browser-adapter.js';

const loader = createBrowserLoader();
const API_ORIGIN = window.location.origin;

const REGISTRY = [
  { tag: 'customer-card', bizKey: 'cust-1001', moduleUrl: './modules/customer-card.js' },
  { tag: 'customer-card-2', bizKey: 'cust-1002', moduleUrl: './modules/customer-card.js' },
  { tag: 'order-card', bizKey: 'order-2001', moduleUrl: './modules/order-card.js' },
  { tag: 'broken-card', bizKey: 'notice-3001', moduleUrl: './modules/broken-card.js' },
];

const entriesView = document.querySelector('#entries-view');
const archiveView = document.querySelector('#archive-view');
const eventsView = document.querySelector('#events-view');
const eventLog = [];

function renderDiagnostics() {
  entriesView.textContent = JSON.stringify(
    loader.listEntries().map(({ tag, state, attempts, error, note, generation }) => ({
      tag,
      state,
      generation,
      attempts,
      error,
      note,
    })),
    null,
    2,
  );
  archiveView.textContent = JSON.stringify(loader.snapshot().archive, null, 2);
  eventsView.textContent = eventLog.slice(-80).join('\n');
}

loader.on((event) => {
  eventLog.push(`${new Date().toLocaleTimeString()} ${event.type} ${event.tag ?? ''} ${event.reason ?? event.error ?? ''}`.trim());
  renderDiagnostics();
});

function boot() {
  for (const item of REGISTRY) {
    loader.register({
      tag: item.tag,
      bizKey: item.bizKey,
      recordUrl: `${API_ORIGIN}/api/records`,
      moduleUrl: new URL(item.moduleUrl, import.meta.url).href,
    });
  }
  renderDiagnostics();
}

document.querySelector('#apply-fault').addEventListener('click', async () => {
  await fetch('/api/faults', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      bizKey: document.querySelector('#fault-key').value,
      status: Number(document.querySelector('#fault-status').value),
      delayMs: Number(document.querySelector('#fault-delay').value),
    }),
  });
});

document.querySelector('#clear-fault').addEventListener('click', async () => {
  await fetch('/api/faults', { method: 'DELETE' });
});

document.querySelector('#retry-failed').addEventListener('click', () => {
  for (const entry of loader.listEntries()) {
    if (entry.state === 'degraded' || entry.state === 'canceled' || entry.state === 'duplicate') {
      loader.retry(entry.tag);
    }
  }
});

document.querySelector('#cancel-loading').addEventListener('click', () => {
  for (const entry of loader.listEntries()) {
    if (entry.state === 'loading') {
      loader.cancel(entry.tag);
    }
  }
});

document.querySelector('#export-snapshot').addEventListener('click', () => {
  const blob = new Blob([JSON.stringify(loader.snapshot(), null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = 'loader-snapshot.json';
  anchor.click();
  URL.revokeObjectURL(url);
});

document.querySelector('#import-snapshot').addEventListener('click', () => {
  const input = document.createElement('input');
  input.type = 'file';
  input.accept = 'application/json';
  input.addEventListener('change', async () => {
    const [file] = input.files;
    if (!file) {
      return;
    }
    const snapshot = JSON.parse(await file.text());
    const summary = loader.importSnapshot(snapshot);
    eventLog.push(`快照重放：导入 ${summary.imported}，取消 ${summary.canceled}，跳过 ${summary.skipped}`);
    renderDiagnostics();
  });
  input.click();
});

boot();
