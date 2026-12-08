import { spawn, execFile } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import net from 'node:net';
import assert from 'node:assert/strict';
import { promisify } from 'node:util';
import { defaultQuery, cycleQuery } from '../web/js/model.js';

const exec = promisify(execFile);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
    server.on('error', reject);
  });
}

async function waitForHealth(baseUrl) {
  for (let attempt = 0; attempt < 60; attempt += 1) {
    try {
      const response = await fetch(`${baseUrl}/healthz`);
      if (response.ok) return;
    } catch {
      // Server is still compiling/starting.
    }
    await sleep(100);
  }
  throw new Error('Go server did not become healthy');
}

async function postJson(baseUrl, path, body, options = {}) {
  const response = await fetch(`${baseUrl}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    ...options,
  });
  const payload = await response.json().catch(() => null);
  return { status: response.status, payload };
}

async function main() {
  const root = join(import.meta.dirname, '..');
  const workdir = await mkdtemp(join(tmpdir(), 'query-builder-e2e-'));
  const binary = join(workdir, 'multidim-query-builder');
  const port = await freePort();
  const baseUrl = `http://127.0.0.1:${port}`;

  console.log('building Go server...');
  await exec('go', ['build', '-o', binary, '.'], { cwd: root });

  const server = spawn(binary, {
    cwd: root,
    env: {
      ...process.env,
      ADDR: `127.0.0.1:${port}`,
      SAVE_LATENCY_MS: '220',
      STUB_MODE: 'healthy',
    },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  server.stdout.on('data', (chunk) => process.stdout.write(`[go] ${chunk}`));
  server.stderr.on('data', (chunk) => process.stderr.write(`[go] ${chunk}`));

  try {
    await waitForHealth(baseUrl);
    console.log('ok - health endpoint');

    const index = await fetch(`${baseUrl}/`);
    const indexHtml = await index.text();
    assert.equal(index.status, 200);
    assert.match(indexHtml, /多维筛选查询构建器/);
    const appJs = await fetch(`${baseUrl}/js/app.js`);
    assert.equal(appJs.status, 200);
    assert.match(appJs.headers.get('content-type'), /javascript/);
    console.log('ok - embedded static frontend and module MIME');

    const samples = await fetch(`${baseUrl}/api/samples`).then((r) => r.json());
    assert.equal(samples.data.records.length, 24);

    let evaluated = await postJson(baseUrl, '/api/builder/evaluate', { query: defaultQuery(), delayMs: 0 });
    assert.equal(evaluated.status, 200);
    assert.equal(evaluated.payload.data.count, 8);
    assert.equal(evaluated.payload.data.diagnostics.length, 0);
    console.log('ok - Go evaluation matches JS default count = 8');

    const cycle = await postJson(baseUrl, '/api/builder/evaluate', { query: cycleQuery(), delayMs: 0 });
    assert.equal(cycle.status, 200);
    assert.equal(cycle.payload.data.blocked, true);
    assert.equal(cycle.payload.data.diagnostics[0].path, 'root.children[1].children[1]');
    console.log('ok - Go cycle path matches frontend path');

    let mode = await postJson(baseUrl, '/api/stub/mode', { mode: 'failure' });
    assert.equal(mode.status, 200);
    assert.equal(mode.payload.data.mode, 'failure');
    const failed = await postJson(baseUrl, '/api/builder/evaluate', { query: defaultQuery(), delayMs: 0 });
    assert.equal(failed.status, 503);
    assert.equal(failed.payload.error.code, 'BUILDER_STUB_FAILURE');
    assert.equal(failed.payload.error.retryable, true);
    console.log('ok - Go stub switches to failure response');

    mode = await postJson(baseUrl, '/api/stub/mode', { mode: 'healthy' });
    assert.equal(mode.payload.data.mode, 'healthy');
    evaluated = await postJson(baseUrl, '/api/builder/evaluate', { query: defaultQuery(), delayMs: 0 });
    assert.equal(evaluated.status, 200);
    assert.equal(evaluated.payload.data.count, 8);
    console.log('ok - local retry after healthy switch succeeds');

    const controller = new AbortController();
    const slowPromise = postJson(baseUrl, '/api/builder/evaluate', { query: defaultQuery(), delayMs: 1000 }, { signal: controller.signal });
    await sleep(80);
    controller.abort();
    await assert.rejects(slowPromise, /AbortError|The operation was aborted/);
    const afterCancel = await postJson(baseUrl, '/api/builder/evaluate', { query: defaultQuery(), delayMs: 0 });
    assert.equal(afterCancel.status, 200);
    console.log('ok - cancelled slow response cannot block later request');

    const saveStarted = Date.now();
    const saved = await postJson(baseUrl, '/api/queries', {
      name: 'E2E 保存', query: defaultQuery(), resultCount: 8, total: 24, selectedRecordId: 'ORD-1024',
    });
    assert.equal(saved.status, 201);
    assert.ok(Date.now() - saveStarted >= 180, 'save should remain pending for configured latency');
    const savedId = saved.payload.data.savedQuery.id;
    assert.equal(saved.payload.data.savedQuery.selectedRecordId, 'ORD-1024');
    console.log('ok - save stays unfinished until server response and preserves selection payload');

    const list = await fetch(`${baseUrl}/api/queries`).then((r) => r.json());
    assert.equal(list.data.queries.length, 1);
    const deleted = await fetch(`${baseUrl}/api/queries/${savedId}`, { method: 'DELETE' });
    assert.equal(deleted.status, 200);
    console.log('ok - saved query list and delete lifecycle');

    const invalidMode = await postJson(baseUrl, '/api/stub/mode', { mode: 'nope' });
    assert.equal(invalidMode.status, 400);
    console.log('\nE2E OK: Go stub, retry, cancellation, parity and save lifecycle verified.');
  } finally {
    server.kill('SIGTERM');
    await once(server, 'exit').catch(() => {});
    await rm(workdir, { recursive: true, force: true });
  }
}

main().catch((error) => {
  console.error('E2E FAILED:', error);
  process.exit(1);
});
