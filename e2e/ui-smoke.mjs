// Browser end-to-end smoke for the CSP violation replayer UI.
// It builds the Go server, launches it on an ephemeral port with a fresh
// data directory, and exercises grouping, the incremental policy replay,
// close-after-replay stale-packet ignoring, failure rendering, import and
// the Go version-comparison endpoint.
//
// Usage: node e2e/ui-smoke.mjs
// Requires playwright-core (or playwright) and a Chromium build. In this
// environment PLAYWRIGHT_CORE_PATH may point at an existing node_modules.

import { spawn, execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { mkdtempSync, existsSync, readdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import net from 'node:net';
import { createRequire } from 'node:module';

const exec = promisify(execFile);
const require = createRequire(import.meta.url);
let chromium;
try {
  ({ chromium } = await import('playwright-core'));
} catch {
  const pwPath = process.env.PLAYWRIGHT_CORE_PATH || '/home/hj/tmp-diff-e2e/node_modules/playwright-core';
  ({ chromium } = require(pwPath));
}

const ROOT = process.env.CSP_REPO_ROOT || resolve(dirname(fileURLToPath(import.meta.url)), '..');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const failures = [];
function check(name, cond, extra = '') {
  if (cond) {
    console.log(`  PASS  ${name}`);
  } else {
    failures.push(name);
    console.error(`  FAIL  ${name} ${extra}`);
  }
}

function freePort() {
  return new Promise((resolvePort, reject) => {
    const srv = net.createServer();
    srv.listen(0, '127.0.0.1', () => {
      const port = srv.address().port;
      srv.close(() => resolvePort(port));
    });
    srv.on('error', reject);
  });
}

function findChromium() {
  if (process.env.PLAYWRIGHT_CHROMIUM_PATH && existsSync(process.env.PLAYWRIGHT_CHROMIUM_PATH)) {
    return process.env.PLAYWRIGHT_CHROMIUM_PATH;
  }
  const roots = [
    process.env.PLAYWRIGHT_BROWSERS_PATH,
    '/home/hj/.cache/ms-playwright',
    join(process.env.HOME || '', '.cache', 'ms-playwright'),
  ].filter(Boolean);
  for (const base of roots) {
    if (!existsSync(base)) continue;
    const builds = readdirSync(base).filter((d) => d.startsWith('chromium-')).sort();
    for (const dir of builds.reverse()) {
      for (const rel of ['chrome-linux64/chrome', 'chrome-linux/chrome']) {
        const p = join(base, dir, rel);
        if (existsSync(p)) return p;
      }
    }
  }
  return undefined;
}

async function waitForHealth(baseUrl, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const r = await fetch(`${baseUrl}/api/health`);
      if (r.ok) return;
    } catch { /* server still starting */ }
    await sleep(200);
  }
  throw new Error('server did not become healthy');
}

async function scenario(name, fn) {
  console.log(`\n== ${name} ==`);
  try {
    await fn();
  } catch (err) {
    failures.push(name + ' (threw)');
    console.error(`  ERROR ${name}: ${err.stack || err.message}`);
  }
}

async function main() {
  const workdir = mkdtempSync(join(tmpdir(), 'csp-e2e-'));
  const bin = join(workdir, 'cspreplay');
  console.log('building Go server…');
  await exec('go', ['build', '-o', bin, '.'], { cwd: ROOT });
  const port = await freePort();
  const baseUrl = `http://127.0.0.1:${port}`;
  const dataPath = join(workdir, 'store.json');
  const server = spawn(bin, ['-addr', `127.0.0.1:${port}`, '-data', dataPath], {
    cwd: ROOT, stdio: ['ignore', 'pipe', 'pipe'],
  });
  server.stdout.on('data', (c) => process.stdout.write(`[server] ${c}`));
  server.stderr.on('data', (c) => process.stderr.write(`[server] ${c}`));

  const browser = await chromium.launch({
    headless: true,
    executablePath: findChromium(),
    args: ['--no-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage({ viewport: { width: 1440, height: 960 } });
  const pageErrors = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));

  try {
    await waitForHealth(baseUrl);
    await page.goto(baseUrl + '/', { waitUntil: 'networkidle' });
    await page.waitForSelector('.group-card', { timeout: 10000 });

    await scenario('初始分组与测试端点版本', async () => {
      const title = await page.title();
      check('页面标题包含 CSP', title.includes('CSP'));
      const badge = await page.textContent('#endpointVersion');
      check('端点徽标显示 test-endpoint-v3', badge.trim() === 'test-endpoint-v3', badge);
      const cards = await page.locator('.group-card').count();
      check('默认按页面渲染 8 个分组卡片', cards === 8, `cards=${cards}`);
      const total = await page.textContent('.stat-chip.info .num');
      check('事件总数 16', total.trim() === '16', total);
      const pills = await page.locator('#policyVersionList .version-item').count();
      check('策略版本历史只有 policy-v1', pills === 1, `pills=${pills}`);
    });

    await scenario('版本比较弹窗', async () => {
      await page.click('#btnCompare');
      await page.waitForSelector('#compareModal:not([hidden])');
      await page.selectOption('#compareA', 'test-endpoint-v1');
      await page.selectOption('#compareB', 'test-endpoint-v3');
      await page.click('#btnDoCompare');
      await page.waitForFunction(() => {
        const b = document.querySelector('#compareResult');
        return b && b.classList.contains('show') && /旧于|新于|相同/.test(b.textContent);
      }, null, { timeout: 5000 });
      const text = await page.textContent('#compareResult');
      check('v1 vs v3 比较结果为旧于', text.includes('旧于'), text);
      await page.click('#compareModal [data-close-modal]');
      await page.waitForSelector('#compareModal', { state: 'hidden' });
    });

    await scenario('修改策略只重放受影响的 script-src 事件', async () => {
      const v2 = await page.evaluate(() => {
        const ta = document.querySelector('#policyText');
        return ta.value.replace(
          "script-src 'self' https://cdn.example.net https://js.example.com",
          "script-src 'self' https://cdn.example.net https://js.example.com https://tracker.example.org https://widgets.blog-cdn.example.net",
        );
      });
      check('策略文本替换成功', v2.includes('tracker.example.org'));
      await page.fill('#policyText', v2);
      await page.click('#btnSavePolicy');
      await page.waitForSelector('#impactBox:not([hidden])', { timeout: 8000 });
      const affected = (await page.textContent('#affectedCount')).trim();
      check('影响分析选中 4 个事件', affected === '4', `affected=${affected}`);
      const chips = await page.locator('#impactChanges .change-chip').allTextContents();
      check('差异指令只有 script-src', chips.length === 1 && chips[0].includes('script-src'), JSON.stringify(chips));

      await page.click('#btnReplayAffected');
      await page.waitForSelector('#runStatusPill[data-status="completed"]', { timeout: 10000 });
      const total = (await page.textContent('#replaySummary .s-total b')).trim();
      check('增量回放结果总数为 4', total === '4', total);
      const rows = await page.locator('#replayResults .result-row').count();
      check('渲染 4 条结果行', rows === 4, `rows=${rows}`);
      const trackerBadge = await page.locator('#replayResults .result-row', { hasText: 'tracker.example.org' }).locator('.badge').textContent();
      check('tracker 重放判定为已放行且带 policy-v2', trackerBadge.includes('已放行') && trackerBadge.includes('policy-v2'), trackerBadge);
      const inlineUris = await page.locator('#replayResults .result-uri').filter({ hasText: 'inline' }).count();
      check('内联脚本行仍存在（保持拦截判定）', inlineUris >= 1, `inlineUris=${inlineUris}`);
      const banner = await page.textContent('#replayBanner');
      check('完成横幅没有把拦截说成失败', banner.includes('回放执行完成'), banner.slice(0, 80));
      await page.click('#btnCloseReplay');
      await page.waitForSelector('#replayDrawer', { state: 'hidden' });
    });

    await scenario('关闭回放后迟到回包被忽略（竞态守卫）', async () => {
      await page.click('.tab[data-dim="directive"]');
      await page.waitForSelector('[data-group-key="style-src"]');
      // Delay polling responses so the packet lands after the user closes.
      await page.route('**/api/replay/runs/**', async (route) => {
        const req = route.request();
        if (req.method() === 'GET' && req.url().includes('/api/replay/runs/run_')) {
          await sleep(1500);
        }
        await route.continue();
      });
      await page.click('button[data-replay-group="directive"][data-group-key="style-src"]');
      await page.waitForSelector('#runStatusPill[data-status="running"]', { timeout: 5000 });
      await sleep(400);
      await page.click('#btnCloseReplay');
      await page.waitForSelector('#replayDrawer', { state: 'hidden' });
      let ignored = 0;
      for (let i = 0; i < 40; i += 1) {
        await sleep(150);
        ignored = await page.evaluate(() => window.__cspReplayDebug?.lastClosed?.ignoredPackets ?? 0);
        if (ignored >= 1) break;
      }
      check('关闭后至少丢弃 1 个迟到回包', ignored >= 1, `ignored=${ignored}`);
      const closed = await page.evaluate(() => {
        const s = window.__cspReplayDebug?.lastClosed;
        return s ? { ignored: s.ignoredPackets, sawSuccess: s.sawSuccess, active: s.active } : null;
      });
      check('被关闭会话未记录成功', closed && closed.sawSuccess === false && closed.active === false, JSON.stringify(closed));
      const drawerHidden = await page.$eval('#replayDrawer', (el) => el.hidden);
      check('回放抽屉保持关闭', drawerHidden === true);
      await page.unrouteAll();
    });

    await scenario('执行失败必须显示失败而不是成功', async () => {
      await page.route('**/api/replay/runs', (route) => {
        if (route.request().method() === 'POST') {
          return route.fulfill({
            status: 500,
            contentType: 'application/json',
            body: JSON.stringify({ error: '模拟回放服务故障（e2e）' }),
          });
        }
        return route.continue();
      });
      await page.click('#btnReplayAll');
      await page.waitForSelector('#runStatusPill[data-status="failed"]', { timeout: 6000 });
      const banner = await page.textContent('#replayBanner');
      check('红色失败横幅展示服务错误', banner.includes('失败') && banner.includes('模拟回放服务故障（e2e）'), banner.slice(0, 120));
      const completedBanners = await page.locator('#replayBanner.completed').count();
      check('没有任何成功横幅', completedBanners === 0, `completedBanners=${completedBanners}`);
      const resultsText = await page.textContent('#replayResults');
      check('结果区明确无成功结果', resultsText.includes('没有可展示的成功结果'), resultsText.slice(0, 80));
      await page.unrouteAll();
      await page.click('#btnRerunReplay');
      await page.waitForSelector('#runStatusPill[data-status="completed"]', { timeout: 12000 });
      const total = (await page.textContent('#replaySummary .s-total b')).trim();
      check('解除故障后重试成功，总数 16', total === '16', total);
      await page.click('#btnCloseReplay');
      await page.waitForSelector('#replayDrawer', { state: 'hidden' });
    });

    await scenario('导入新事件并回放未判定事件', async () => {
      await page.click('#btnImport');
      await page.waitForSelector('#importModal:not([hidden])');
      const newEvent = {
        'document-uri': 'https://ui-e2e.example.net/page',
        'blocked-uri': 'https://ui-e2e.example.net/collect',
        'effective-directive': 'connect-src',
      };
      await page.fill('#importContent', JSON.stringify(newEvent) + '\n');
      await page.click('#btnDoImport');
      await page.waitForFunction(() => {
        const fb = document.querySelector('#importFeedback');
        return fb && fb.textContent.includes('新增 1');
      }, null, { timeout: 8000 });
      const fbText = await page.textContent('#importFeedback');
      check('导入反馈为新增 1', fbText.includes('新增 1'), fbText.slice(0, 80));
      await page.click('#importModal .modal-foot [data-close-modal="importModal"]');
      await page.waitForSelector('#importModal', { state: 'hidden' });
      const total = (await page.textContent('.stat-chip.info .num')).trim();
      check('事件总数刷新为 17', total === '17', total);
      await page.waitForSelector('#unresolvedBanner:not([hidden])', { timeout: 5000 });
      await page.click('#btnReplayUnresolved');
      await page.waitForSelector('#runStatusPill[data-status="completed"]', { timeout: 8000 });
      const scopeTotal = (await page.textContent('#replaySummary .s-total b')).trim();
      check('未判定回放只含 1 条新事件', scopeTotal === '1', scopeTotal);
      const rowBadge = await page.locator('#replayResults .badge').textContent();
      check('新事件得到判定且带策略版本', /已放行|仍拦截|待人工确认/.test(rowBadge) && rowBadge.includes('policy-v'), rowBadge);
      await page.click('#btnCloseReplay');
      await page.waitForSelector('#replayDrawer', { state: 'hidden' });
    });

    await scenario('事件详情保留跨版本历史时间线', async () => {
      await page.click('.tab[data-dim="page"]');
      await page.waitForSelector('[data-dim="page"].active');
      const card = page.locator('.group-card', { hasText: 'shop.example.com/cart' }).first();
      await card.locator('summary').click();
      await card.locator('.result-row', { hasText: 'tracker.example.org' }).click();
      await page.waitForSelector('#eventDrawer:not([hidden])', { timeout: 5000 });
      await page.waitForSelector('#eventDrawer .timeline-item', { timeout: 8000 });
      const timelineText = await page.textContent('#eventBody');
      const items = await page.locator('#eventDrawer .timeline-item').count();
      check('时间线至少有基线 v1 与增量 v2 两条', items >= 2, `items=${items}`);
      check('时间线包含 policy-v2 的已放行记录', timelineText.includes('policy-v2') && timelineText.includes('已放行'), timelineText.slice(0, 200));
      check('详情保留捕获时策略版本 policy-v1', timelineText.includes('policy-v1'));
      await page.click('#btnCloseEvent');
      await page.waitForSelector('#eventDrawer', { state: 'hidden' });
    });
  } finally {
    await browser.close();
    server.kill('SIGTERM');
  }

  if (pageErrors.length) {
    failures.push('浏览器 pageerror: ' + pageErrors.join(' | '));
  }
  if (failures.length) {
    console.error(`\nE2E FAILED: ${failures.length} issue(s)`);
    for (const f of failures) console.error(' - ' + f);
    process.exit(1);
  }
  console.log('\nAll UI e2e checks passed.');
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
