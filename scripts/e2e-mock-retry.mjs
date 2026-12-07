// End-to-end check against the real Go mock API binary.
//   1. build and launch internal/mockapi on an ephemeral port,
//   2. register failure scenarios,
//   3. download concurrently with per-session isolation,
//   4. verify retry counts, session stats and reset behavior,
//   5. tear the server down.

import { spawn } from 'node:child_process';
import { once } from 'node:events';
import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import {
  configureScenario,
  createDownloader,
  resetSession,
} from '../web/js/downloader.js';

const exec = promisify(execFile);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function main() {
  const workdir = await mkdtemp(join(tmpdir(), 'exportguard-e2e-'));
  const port = 8800 + Math.floor(Math.random() * 200);
  const baseUrl = `http://127.0.0.1:${port}`;

  await exec('go', ['build', '-o', join(workdir, 'mockapi'),
    './cmd/mockapi']);
  const server = spawn(join(workdir, 'mockapi'), ['-addr',
    `127.0.0.1:${port}`], { stdio: ['ignore', 'pipe', 'pipe'] });
  server.stdout.on('data', (chunk) => process.stdout.write(`[mock] ${chunk}`));
  server.stderr.on('data', (chunk) => process.stderr.write(`[mock] ${chunk}`));

  try {
    await waitForHealth(baseUrl);

    await configureScenario(baseUrl, {
      key: 'page.html', failTimes: 2, status: 503, latencyMs: 0,
    });
    await configureScenario(baseUrl, {
      key: 'asset.bin', failTimes: 1, status: 500, latencyMs: 0,
    });

    const downloader = createDownloader({
      baseUrl, maxAttempts: 5, baseDelayMs: 10, concurrency: 4,
    });
    const sessions = ['e2e-a', 'e2e-b', 'e2e-c', 'e2e-d'];
    const tasks = sessions.flatMap((session) => [
      { key: 'page.html', session },
      { key: 'asset.bin', session },
    ]);

    const results = await downloader.downloadAll(tasks);
    assertEqual(results.length, tasks.length, 'all downloads complete');
    for (const session of sessions) {
      const page = results.find((r) => r.session === session &&
        r.key === 'page.html');
      const asset = results.find((r) => r.session === session &&
        r.key === 'asset.bin');
      assertEqual(page.attempts, 3,
        `${session} page.html retried twice then succeeded`);
      assertEqual(asset.attempts, 2,
        `${session} asset.bin retried once then succeeded`);
    }

    // A fresh session independently replays the full failure budget.
    const isolated = await downloader.downloadOne(
      { key: 'page.html', session: 'e2e-fresh' });
    assertEqual(isolated.attempts, 3, 'fresh session has isolated state');

    // Reset restores the failure budget for an existing session.
    await resetSession(baseUrl, 'e2e-a');
    const afterReset = await downloader.downloadOne(
      { key: 'page.html', session: 'e2e-a' });
    assertEqual(afterReset.attempts, 3, 'reset restores failure budget');

    const statsResponse = await fetch(
      `${baseUrl}/api/sessions/e2e-fresh/stats`);
    const stats = await statsResponse.json();
    assertEqual(stats.session, 'e2e-fresh', 'stats report the session id');
    assertEqual(stats.keys[0].succeeded, true,
      'stats show the resource succeeded');

    console.log('\nE2E OK: retry, isolation and reset verified across',
      `${sessions.length} concurrent sessions`);
  } finally {
    server.kill('SIGTERM');
    await once(server, 'exit').catch(() => {});
    await rm(workdir, { recursive: true, force: true });
  }
}

async function waitForHealth(baseUrl) {
  for (let i = 0; i < 50; i++) {
    try {
      const response = await fetch(`${baseUrl}/healthz`);
      if (response.ok) return;
    } catch {
      // server still starting
    }
    await sleep(100);
  }
  throw new Error('mock API did not become healthy');
}

function assertEqual(actual, expected, message) {
  if (actual !== expected) {
    throw new Error(`${message}: expected ${expected}, got ${actual}`);
  }
  console.log(`  ok - ${message}`);
}

main().catch((err) => {
  console.error('E2E FAILED:', err);
  process.exit(1);
});
