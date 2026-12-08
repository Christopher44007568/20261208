import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const port = Number(process.env.E2E_PORT || 18093);
const cdpPort = Number(process.env.E2E_CDP_PORT || 18094);
const baseUrl = `http://127.0.0.1:${port}`;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitForHttp(url, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  let lastError;
  while (Date.now() < deadline) {
    try {
      const response = await fetch(url);
      if (response.ok) return;
      lastError = new Error(`HTTP ${response.status}`);
    } catch (error) {
      lastError = error;
    }
    await sleep(200);
  }
  throw new Error(`service not ready at ${url}: ${lastError?.message}`);
}

function startGoServer() {
  const binary = path.join(os.tmpdir(), `clip-negotiator-e2e-${process.pid}`);
  const build = spawnSync('go', ['build', '-o', binary, '.'], {
    cwd: root,
    encoding: 'utf8',
  });
  if (build.status !== 0) {
    throw new Error(`go build failed:\n${build.stderr || build.stdout}`);
  }
  const logPath = path.join(os.tmpdir(), `clip-negotiator-e2e-${process.pid}.log`);
  const log = fs.createWriteStream(logPath);
  const server = spawn(binary, [
    '-addr', `127.0.0.1:${port}`,
    '-scenario', 'fail-once',
    '-retry-base', '5ms',
    '-retry-max', '80ms',
  ], { cwd: root, stdio: ['ignore', 'pipe', 'pipe'] });
  server.stdout.pipe(log);
  server.stderr.pipe(log);
  return { server, binary, logPath };
}

function findChrome() {
  if (process.env.CHROME_BIN && fs.existsSync(process.env.CHROME_BIN)) return process.env.CHROME_BIN;
  const candidates = [
    '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome',
    '/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome',
    '/home/hj/.cache/ms-playwright/chromium-1169/chrome-linux/chrome',
    '/usr/bin/google-chrome',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
  ];
  return candidates.find((candidate) => fs.existsSync(candidate));
}

class CdpClient {
  constructor(webSocketUrl) {
    this.ws = new WebSocket(webSocketUrl);
    this.nextId = 0;
    this.pending = new Map();
    this.eventListeners = new Set();
    this.ready = new Promise((resolve, reject) => {
      this.ws.addEventListener('open', resolve, { once: true });
      this.ws.addEventListener('error', reject, { once: true });
    });
    this.ws.addEventListener('message', (event) => {
      const message = JSON.parse(event.data);
      if (message.id && this.pending.has(message.id)) {
        const pending = this.pending.get(message.id);
        this.pending.delete(message.id);
        if (message.error) pending.reject(new Error(`${message.method || 'CDP'}: ${message.error.message}`));
        else pending.resolve(message.result);
        return;
      }
      for (const listener of this.eventListeners) listener(message);
    });
  }

  onEvent(listener) {
    this.eventListeners.add(listener);
    return () => this.eventListeners.delete(listener);
  }

  async send(method, params = {}) {
    await this.ready;
    const id = ++this.nextId;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject, method });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async evaluate(expression) {
    const result = await this.send('Runtime.evaluate', {
      expression,
      awaitPromise: true,
      returnByValue: true,
      userGesture: true,
    });
    if (result.exceptionDetails) {
      const details = result.exceptionDetails;
      throw new Error(details.exception?.description || details.text || 'Runtime evaluation failed');
    }
    return result.result.value;
  }

  async waitFor(expression, label, timeoutMs = 15000) {
    const deadline = Date.now() + timeoutMs;
    let lastValue;
    while (Date.now() < deadline) {
      lastValue = await this.evaluate(expression);
      if (lastValue === true) return lastValue;
      await sleep(150);
    }
    throw new Error(`timed out waiting for ${label}; last=${JSON.stringify(lastValue)}`);
  }

  close() {
    this.ws.close();
  }
}

async function connectChrome(chromePath, userDataDir) {
  const chrome = spawn(chromePath, [
    '--headless=new',
    '--no-sandbox',
    '--disable-gpu',
    '--disable-dev-shm-usage',
    '--no-first-run',
    '--no-default-browser-check',
    '--disable-extensions',
    `--remote-debugging-address=127.0.0.1`,
    `--remote-debugging-port=${cdpPort}`,
    `--user-data-dir=${userDataDir}`,
    'about:blank',
  ], { stdio: ['ignore', 'pipe', 'pipe'] });
  let chromeLog = '';
  chrome.stderr.on('data', (chunk) => { chromeLog += chunk.toString(); });
  const versionDeadline = Date.now() + 15000;
  while (Date.now() < versionDeadline) {
    try {
      const response = await fetch(`http://127.0.0.1:${cdpPort}/json/list`);
      const targets = await response.json();
      const page = targets.find((target) => target.type === 'page' && target.webSocketDebuggerUrl);
      if (page) {
        const cdp = new CdpClient(page.webSocketDebuggerUrl);
        await cdp.send('Runtime.enable');
        await cdp.send('Page.enable');
        await cdp.send('Log.enable');
        return { chrome, cdp, chromeLog: () => chromeLog };
      }
    } catch {
      await sleep(200);
    }
  }
  chrome.kill('SIGTERM');
  throw new Error(`Chrome CDP did not become ready. ${chromeLog.slice(-2000)}`);
}

async function runBrowserFlow(cdp) {
  await cdp.send('Page.navigate', { url: baseUrl + '/' });
  await cdp.waitFor('!!window.__clipboardNegotiatorHost', 'host bootstrap');
  await cdp.waitFor(
    'window.__clipboardNegotiatorHost.pluginList().length === 3',
    'three iframe handshakes',
    20000,
  );

  const rejection = await cdp.evaluate(`(async () => {
    const host = window.__clipboardNegotiatorHost;
    const frame = document.querySelector('iframe.plugin-frame[data-region="source-report"]');
    const doc = frame.contentWindow.document;
    doc.getElementById('targetSelect').value = 'target-editor';
    doc.getElementById('directionSelect').value = 'copy';
    doc.querySelector('#formatChecks input[value="text/plain"]').checked = true;
    doc.getElementById('sendRequestBtn').click();
    await new Promise((resolve) => setTimeout(resolve, 250));
    const consent = host.currentConsent();
    return {
      consentId: consent?.id || null,
      source: consent?.source?.id || null,
      target: consent?.target?.id || null,
      overlayHidden: document.getElementById('consentOverlay').hidden,
      bodyHasSource: document.getElementById('consentBody').textContent.includes('报表来源插件'),
      bodyHasTarget: document.getElementById('consentBody').textContent.includes('目标富文本编辑区'),
    };
  })()`);
  if (!rejection.consentId || rejection.source !== 'source-report' || rejection.target !== 'target-editor') {
    throw new Error(`consent binding mismatch: ${JSON.stringify(rejection)}`);
  }
  if (rejection.overlayHidden || !rejection.bodyHasSource || !rejection.bodyHasTarget) {
    throw new Error(`consent dialog did not show source/target: ${JSON.stringify(rejection)}`);
  }
  console.log('✓ 同意弹窗显示来源、目标区域和绑定身份');

  await cdp.evaluate(`document.getElementById('rejectConsentBtn').click()`);
  await cdp.waitFor(
    'window.__clipboardNegotiatorHost.policy.list().length === 1 && window.__clipboardNegotiatorHost.currentId === null',
    'rejection policy memory',
  );
  console.log('✓ 用户拒绝后记录同类策略');

  const repeat = await cdp.evaluate(`(async () => {
    const host = window.__clipboardNegotiatorHost;
    const doc = document.querySelector('iframe[data-region="source-report"]').contentDocument;
    doc.getElementById('autoRepeatBtn').click();
    await new Promise((resolve) => setTimeout(resolve, 350));
    const repeated = [...host.requests.values()].find((request) => request.automatic && request.source.id === 'source-report');
    return {
      status: repeated?.status || null,
      overlayHidden: document.getElementById('consentOverlay').hidden,
      log: doc.getElementById('messageLog').textContent,
    };
  })()`);
  if (repeat.status !== 'denied' || !repeat.overlayHidden || !repeat.log.includes('拒绝策略抑制')) {
    throw new Error(`same-class repeat was not suppressed: ${JSON.stringify(repeat)}`);
  }
  console.log('✓ 同类自动请求被抑制且不再弹出确认框');

  await cdp.evaluate(`document.getElementById('clearPolicyBtn').click()`);
  await cdp.waitFor('window.__clipboardNegotiatorHost.policy.list().length === 0', 'policy cleared');
  await cdp.evaluate(`document.querySelector('iframe[data-region="source-report"]').contentDocument.getElementById('sendRequestBtn').click()`);
  await cdp.waitFor(
    'window.__clipboardNegotiatorHost.currentConsent()?.source.id === "source-report"',
    'new consent after policy clear',
  );
  const approvedId = await cdp.evaluate('window.__clipboardNegotiatorHost.currentConsent().id');
  await cdp.evaluate(`document.getElementById('approveConsentBtn').click()`);
  await cdp.waitFor(
    `[...window.__clipboardNegotiatorHost.requests.values()].find((request) => request.id === '${approvedId}')?.status === 'succeeded'`,
    'Go fail-once retry success',
    12000,
  );
  console.log(`✓ 确认后同一请求身份经 Go 重试成功：${approvedId}`);

  await cdp.waitFor(
    `document.querySelector('iframe[data-region="target-editor"]').contentDocument.querySelectorAll('.inbox-item').length === 1`,
    'confirmed delivery into target staging',
    10000,
  );
  const inserted = await cdp.evaluate(`(async () => {
    const doc = document.querySelector('iframe[data-region="target-editor"]').contentDocument;
    doc.querySelector('.inbox-item .btn-ok').click();
    await new Promise((resolve) => setTimeout(resolve, 120));
    const text = doc.getElementById('draftArea').innerText;
    return { hasPayload: text.includes('季度报表：营收'), keepsDraft: text.includes('尚未提交的草稿') };
  })()`);
  if (!inserted.hasPayload || !inserted.keepsDraft) {
    throw new Error(`target insertion/draft preservation failed: ${JSON.stringify(inserted)}`);
  }
  console.log('✓ 确认数据投递到目标暂存区，手动插入后保留原草稿');

  const tableConsentSource = await cdp.evaluate(`(async () => {
    const frame = document.querySelector('iframe[data-region="table-zone"]');
    const doc = frame.contentDocument;
    doc.getElementById('directionSelect').value = 'read';
    doc.querySelector('#formatChecks input[value="application/json"]').checked = true;
    doc.getElementById('sendRequestBtn').click();
    await new Promise((resolve) => setTimeout(resolve, 250));
    return window.__clipboardNegotiatorHost.currentConsent()?.source?.id || null;
  })()`);
  if (tableConsentSource !== 'table-zone') {
    throw new Error(`table request did not reach consent: ${tableConsentSource}`);
  }
  await cdp.evaluate(`document.querySelector('button[data-region-action="destroy"][data-region="table-zone"]').click()`);
  await cdp.waitFor(`!document.querySelector('iframe[data-region="table-zone"]')`, 'table iframe removal');
  await cdp.waitFor(
    `[...window.__clipboardNegotiatorHost.requests.values()].filter((request) => request.source.id === 'table-zone').every((request) => request.status === 'canceled')`,
    'table unfinished request revocation',
  );
  console.log('✓ 销毁表格插件撤销未完成请求并移除 iframe');

  const oldHostSession = await cdp.evaluate('window.__clipboardNegotiatorHost.hostSessionId');
  await cdp.send('Page.reload', { ignoreCache: true });
  await cdp.waitFor('!!window.__clipboardNegotiatorHost', 'reloaded host bootstrap');
  await cdp.waitFor(
    'window.__clipboardNegotiatorHost.pluginList().length === 3',
    'reloaded iframe handshakes',
    20000,
  );
  const rebuiltHost = await cdp.evaluate(`({
    session: window.__clipboardNegotiatorHost.hostSessionId,
    denials: window.__clipboardNegotiatorHost.policy.list().length,
    requests: window.__clipboardNegotiatorHost.requests.size,
  })`);
  if (rebuiltHost.session === oldHostSession || rebuiltHost.denials !== 0 || rebuiltHost.requests !== 0) {
    throw new Error(`host rebuild inherited state: old=${oldHostSession} new=${JSON.stringify(rebuiltHost)}`);
  }
  console.log('✓ 宿主重建后使用新会话，不继承旧拒绝/请求状态');

  const draftPreservation = await cdp.evaluate(`(async () => {
    const draft = document.getElementById('composerDraft');
    draft.focus();
    draft.setSelectionRange(3, 8);
    draft.dispatchEvent(new Event('focus'));
    document.dispatchEvent(new Event('visibilitychange'));
    await new Promise((resolve) => setTimeout(resolve, 250));
    return {
      value: draft.value,
      start: draft.selectionStart,
      end: draft.selectionEnd,
      focused: document.activeElement === draft,
      containsDraftText: draft.value.includes('页面切到后台再返回时'),
    };
  })()`);
  if (!draftPreservation.containsDraftText || draftPreservation.start !== 3 || draftPreservation.end !== 8) {
    throw new Error(`draft/selection was not preserved: ${JSON.stringify(draftPreservation)}`);
  }
  console.log('✓ 页面可见性恢复后草稿内容与选区保留');

  const burstSucceeded = await cdp.evaluate(`(async () => {
    const host = window.__clipboardNegotiatorHost;
    document.getElementById('burstBtn').click();
    const deadline = Date.now() + 25000;
    while (Date.now() < deadline) {
      if (host.currentConsent()) document.getElementById('approveConsentBtn').click();
      const burst = [...host.requests.values()].filter((request) => request.source.id === 'burst-console');
      if (burst.length === 8 && burst.every((request) => request.status === 'succeeded')) return true;
      if (burst.some((request) => request.status === 'failed')) {
        return { failed: burst.map((request) => ({ id: request.id, error: request.error })) };
      }
      await new Promise((resolve) => setTimeout(resolve, 80));
    }
    return false;
  })()`);
  if (burstSucceeded !== true) {
    throw new Error(`concurrent burst did not isolate and complete: ${JSON.stringify(burstSucceeded)}`);
  }
  console.log('✓ 8 个并发请求分别绑定身份并全部成功，失败重试未串扰');

  await sleep(500);
}

async function main() {
  let serverInfo = null;
  let chromeInfo = null;
  let exitCode = 0;
  const exceptions = [];
  const consoleErrors = [];

  try {
    serverInfo = startGoServer();
    await waitForHttp(`${baseUrl}/api/health`);

    const chromePath = findChrome();
    if (!chromePath) throw new Error('No Chromium binary found; set CHROME_BIN');
    const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'clip-negotiator-e2e-'));
    chromeInfo = await connectChrome(chromePath, userDataDir);
    const { cdp } = chromeInfo;

    cdp.onEvent((message) => {
      if (message.method === 'Runtime.exceptionThrown') {
        exceptions.push(message.params.exceptionDetails);
      }
      if (message.method === 'Runtime.consoleAPICalled' && message.params.type === 'error') {
        consoleErrors.push(message.params.args.map((arg) => arg.description || arg.value || '').join(' '));
      }
    });

    await runBrowserFlow(cdp);
    await sleep(500);

    if (exceptions.length > 0) {
      throw new Error(`browser exceptions: ${JSON.stringify(exceptions, null, 2).slice(0, 6000)}`);
    }
    if (consoleErrors.length > 0) {
      console.warn('Browser console errors (not fatal):\n' + consoleErrors.slice(0, 10).join('\n'));
    }
    console.log('\nE2E smoke passed: cross-iframe negotiation invariants verified in Chromium.');
  } catch (error) {
    console.error('\nE2E smoke failed:', error instanceof Error ? error.stack || error.message : error);
    if (chromeInfo) console.error('Chrome log tail:\n', chromeInfo.chromeLog().slice(-3000));
    exitCode = 1;
  } finally {
    if (chromeInfo) {
      chromeInfo.cdp.close();
      chromeInfo.chrome.kill('SIGTERM');
      await sleep(300);
      try { chromeInfo.chrome.kill('SIGKILL'); } catch {}
    }
    if (serverInfo) {
      serverInfo.server.kill('SIGTERM');
      await sleep(200);
      try { fs.rmSync(serverInfo.binary, { force: true }); } catch {}
      try { fs.rmSync(serverInfo.logPath, { force: true }); } catch {}
    }
    process.exit(exitCode);
  }
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
