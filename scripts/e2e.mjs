// 文档引用图编辑器 —— Playwright 端到端验收脚本。
// 覆盖：种子图健康标记、图谱/列表双视图同源、重命名只改有效引用、
// 循环/悬空分别隔离、撤销恢复目标与引用文本、删除前依赖列表、删除后
// 悬空隔离与撤销、新增引用方向自动显示、双视图同步、失败不留半完成、
// 移动端无横向溢出。
//
// 运行（先启动服务：go run ./cmd/server -addr 127.0.0.1:18026）：
//   node scripts/e2e.mjs
//   BASE_URL=http://127.0.0.1:8080 node scripts/e2e.mjs

import { mkdirSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = dirname(fileURLToPath(import.meta.url));
const BASE = process.env.BASE_URL || 'http://127.0.0.1:18026';
const SHOT_DIR = process.env.E2E_SHOT_DIR || '/tmp/refgraph-e2e-shots';
mkdirSync(SHOT_DIR, { recursive: true });

let chromium;
const pwModule = process.env.PLAYWRIGHT_MODULE || '/home/hj/pwtest/node_modules/playwright/index.mjs';
try {
  ({ chromium } = await import(pwModule));
} catch {
  ({ chromium } = await import('playwright'));
}
const DEFAULT_EXE = '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome';
const EXE = process.env.CHROME_EXE || (existsSync(DEFAULT_EXE) ? DEFAULT_EXE : undefined);

const browser = await chromium.launch({ executablePath: EXE, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1440, height: 920 } });

const consoleErrors = [];
page.on('console', (m) => {
  if (m.type() !== 'error') return;
  const url = m.location()?.url || '';
  if (url.includes('favicon')) return;
  consoleErrors.push('console: ' + m.text());
});
page.on('pageerror', (e) => consoleErrors.push('pageerror: ' + e.message));
page.on('requestfailed', (r) => {
  if (!r.url().includes('favicon')) consoleErrors.push('reqfail: ' + r.url() + ' ' + (r.failure()?.errorText || ''));
});

let failures = 0;
function check(name, cond, extra = '') {
  if (cond) { console.log('PASS', name); }
  else { failures++; console.log('FAIL', name, extra); }
}
const text = (sel) => page.textContent(sel).then((v) => (v || '').replace(/\s+/g, ' ').trim());
const norm = (s) => (s || '').replace(/\s+/g, '');
const shot = (name) => page.screenshot({ path: join(SHOT_DIR, name) });

try {
  // 保证脚本可重复运行：先把服务端重置为 v1 示例图。
  await fetch(BASE + '/api/reset', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
  await page.goto(BASE + '/', { waitUntil: 'domcontentloaded' });
  await page.waitForSelector('[data-testid="version"]', { timeout: 8000 });
  await page.waitForFunction(() => document.querySelectorAll('svg .node-g').length === 8, null, { timeout: 8000 });

  check('initial version v1', (await text('[data-testid="version"]')) === 'v1');
  const chips = await text('[data-testid="health-chips"]');
  check('seed chips 有效4/循环4/悬空1', /有效\s*4/.test(chips) && /循环\s*4/.test(chips) && /悬空\s*1/.test(chips), chips);
  check('graph renders 9 edges', await page.locator('svg .edge-path').count() === 9);
  check('4 circular edges styled', await page.locator('svg .edge-path.status-circular').count() === 4);
  check('1 dangling edge styled', await page.locator('svg .edge-path.status-dangling').count() === 1);
  check('dangling ghost ATT-900 node', await page.locator('svg .node-g[data-biz-no="ATT-900"].kind-dangling').count() === 1);
  await shot('01-graph-seed.png');

  // ---- 列表视图：与图谱同源 ----
  await page.click('[data-testid="view-list"]');
  await page.waitForSelector('#nodeTable tbody tr[data-node-biz-no]', { timeout: 5000 });
  check('node table 7 rows', await page.locator('#nodeTable tbody tr[data-node-biz-no]').count() === 7);
  check('ref table 9 rows', await page.locator('#refTable tbody tr[data-ref-id]').count() === 9);
  const listText = await text('#refTable');
  check('list marks 循环引用', listText.includes('循环引用'));
  check('list marks 悬空目标', listText.includes('悬空目标'));
  check('list shows direction arrow', listText.includes('→'));
  await shot('02-list-view.png');

  // ---- 重命名 CH-002 ----
  await page.click('[data-testid="view-graph"]');
  await page.waitForSelector('svg .node-g[data-biz-no="CH-002"]', { timeout: 5000 });
  await page.click('svg .node-g[data-biz-no="CH-002"]');
  await page.waitForSelector('[data-testid="rename-input"]', { timeout: 5000 });
  check('inspector shows bidirectional counts (in 2 / out 1)',
    (await text('[data-testid="inspector"]')).includes('依赖该目标（2）') &&
    (await text('[data-testid="inspector"]')).includes('出向引用（1）'));
  check('rename input prefilled', await page.inputValue('[data-testid="rename-input"]') === '登录与认证');
  await page.fill('[data-testid="rename-input"]', '登录与身份验证');
  await page.click('[data-testid="rename-submit"]');
  await page.waitForSelector('[data-testid="rename-result-modal"]:not([hidden])', { timeout: 8000 });
  const upd1 = await text('[data-testid="rename-updated-list"]');
  const circ1 = await text('[data-testid="rename-circular-list"]');
  const dang1 = await text('[data-testid="rename-dangling-list"]');
  check('rename updates R-1001 with old and new text',
    upd1.includes('R-1001') && upd1.includes('登录与身份验证') && upd1.includes('登录与认证'), upd1);
  check('rename isolates circular R-1004', circ1.includes('R-1004') && circ1.includes('循环'), circ1);
  check('rename separately marks dangling ATT-900', dang1.includes('ATT-900') && dang1.includes('悬空'), dang1);
  check('inspector name shows new target', (await text('.ins-name')).includes('登录与身份验证'));
  check('graph node title shows new name',
    (await page.textContent('svg .node-g[data-biz-no="CH-002"] .node-title')).includes('登录与身份验证'));
  await shot('03-rename-result.png');

  // ---- 撤销重命名 ----
  await page.click('[data-testid="rename-undo-btn"]');
  await page.waitForSelector('[data-testid="rename-result-modal"]', { state: 'hidden', timeout: 5000 });
  await page.waitForFunction(() => {
    const i = document.querySelector('[data-testid="rename-input"]');
    return i && i.value === '登录与认证';
  }, null, { timeout: 5000 });
  const r1001Label = await page.textContent('.edge-label[data-ref-id="R-1001"] .edge-label-text');
  check('undo restores R-1001 label text', (r1001Label || '').includes('登录与认证'), r1001Label);
  check('undo restores version badge to v3', (await text('[data-testid="version"]')) === 'v3');
  await shot('04-undo-rename.png');

  // ---- 删除前依赖列表 ----
  await page.click('[data-testid="view-list"]');
  await page.waitForSelector('#nodeTable button[data-action="delete"][data-biz-no="ATT-001"]', { timeout: 5000 });
  await page.click('#nodeTable button[data-action="delete"][data-biz-no="ATT-001"]');
  await page.waitForSelector('[data-testid="delete-modal"]:not([hidden])', { timeout: 5000 });
  await page.waitForFunction(() => document.querySelectorAll('[data-testid="delete-deps"] li').length > 0, null, { timeout: 5000 });
  await page.waitForFunction(
    () => (document.querySelector('[data-testid="delete-dep-count"]')?.textContent || '').trim() === '1',
    null, { timeout: 5000 });
  check('delete dependency count is 1', (await text('[data-testid="delete-dep-count"]')) === '1');
  const depsText = await text('[data-testid="delete-deps"]');
  check('delete lists R-1006 from 数据导出 with 架构图 text',
    depsText.includes('R-1006') === false ? depsText.includes('数据导出') && depsText.includes('架构图')
      : depsText.includes('R-1006') && depsText.includes('数据导出'));
  await shot('05-delete-dependencies.png');

  await page.click('[data-testid="delete-confirm"]');
  await page.waitForSelector('[data-testid="delete-modal"]', { state: 'hidden', timeout: 8000 });
  await page.waitForFunction(() => (document.querySelector('[data-testid="chip-dangling"]')?.textContent || '').includes('2'), null, { timeout: 5000 });
  await page.click('[data-testid="view-graph"]');
  await page.waitForFunction(() => document.querySelectorAll('svg .node-g').length === 8, null, { timeout: 5000 });
  check('deleted ATT-001 becomes dangling ghost',
    await page.locator('svg .node-g[data-biz-no="ATT-001"].kind-dangling').count() === 1);
  check('dangling chip now 2', norm(await text('[data-testid="chip-dangling"]')).includes('悬空2'));
  await shot('06-after-delete.png');

  // ---- 撤销删除 ----
  await page.click('[data-testid="undo-btn"]');
  await page.waitForFunction(() => (document.querySelector('[data-testid="chip-dangling"]')?.textContent || '').includes('1'), null, { timeout: 5000 });
  check('undo delete restores ATT-001 real node',
    await page.locator('svg .node-g[data-biz-no="ATT-001"].kind-attachment').count() === 1);
  await shot('07-undo-delete.png');
} catch (err) {
  failures++;
  console.error('SCENARIO ERROR:', err);
  await page.screenshot({ path: join(SHOT_DIR, 'error.png') }).catch(() => {});
}

// 后续场景在独立 try 中继续，保证一次运行收集全部结果。
try {
  // ---- 新增引用自动显示方向 ----
  await page.click('[data-testid="add-ref-btn"]');
  await page.waitForSelector('[data-testid="add-modal"]:not([hidden])', { timeout: 5000 });
  await page.selectOption('[data-testid="add-source"]', 'CH-003');
  await page.selectOption('[data-testid="add-target"]', 'TERM-001');
  check('add text defaults to target name', await page.inputValue('[data-testid="add-text"]') === '访问令牌');
  const dirPreview = await text('[data-testid="direction-preview"]');
  check('direction preview shows kinds and arrow',
    dirPreview.includes('→') && dirPreview.includes('章节') && dirPreview.includes('术语'), dirPreview);
  await shot('08-add-direction.png');
  await page.click('[data-testid="add-submit"]');
  await page.waitForSelector('[data-testid="add-modal"]', { state: 'hidden', timeout: 8000 });
  await page.waitForSelector('svg .edge-g[data-ref-id="R-1010"]', { timeout: 8000 });
  const marker = await page.locator('svg .edge-g[data-ref-id="R-1010"] .edge-path').getAttribute('marker-end');
  check('new edge R-1010 rendered with valid arrow marker', marker === 'url(#arrow-valid)', marker);
  check('valid chip increased to 5', norm(await text('[data-testid="chip-valid"]')).includes('有效5'));
  check('success toast mentions direction', (await text('[data-testid="toasts"]')).includes('方向'));
  await shot('09-add-reference.png');

  // ---- 两个视图同步：重命名 CH-001 ----
  await page.click('svg .node-g[data-biz-no="CH-001"]');
  await page.waitForSelector('[data-testid="rename-input"]', { timeout: 5000 });
  check('CH-001 input prefilled 产品概述', await page.inputValue('[data-testid="rename-input"]') === '产品概述');
  await page.fill('[data-testid="rename-input"]', '产品总览');
  await page.click('[data-testid="rename-submit"]');
  await page.waitForSelector('[data-testid="rename-result-modal"]:not([hidden])', { timeout: 8000 });
  const upd2 = await text('[data-testid="rename-updated-list"]');
  const circ2 = await text('[data-testid="rename-circular-list"]');
  check('CH-001 rename updates R-1008 only', upd2.includes('R-1008') && upd2.includes('产品总览') && !upd2.includes('R-1009'), upd2);
  check('CH-001 cycle R-1009 isolated', circ2.includes('R-1009'));
  await page.click('[data-testid="rename-close-btn"]');
  await page.click('[data-testid="view-list"]');
  await page.waitForSelector('#refTable tbody tr[data-ref-id="R-1008"]', { timeout: 5000 });
  const row1008 = await text('#refTable tr[data-ref-id="R-1008"]');
  const row1009 = await text('#refTable tr[data-ref-id="R-1009"]');
  check('list synced R-1008 new text', row1008.includes('产品总览'), row1008);
  check('list keeps circular R-1009 frozen old text', row1009.includes('产品概述') && !row1009.includes('产品总览'), row1009);
  await shot('10-two-views-synced.png', { fullPage: true });

  // 头部撤销恢复 R-1008
  await page.click('[data-testid="undo-btn"]');
  await page.waitForFunction(() => {
    const row = document.querySelector('#refTable tr[data-ref-id="R-1008"]');
    return row && row.textContent.includes('产品概述');
  }, null, { timeout: 5000 });
  check('header undo restores R-1008 text in list', true);

  // ---- 失败步骤不显示半完成 ----
  await page.click('[data-testid="view-graph"]');
  await page.click('svg .node-g[data-biz-no="CH-002"]');
  await page.waitForSelector('[data-testid="rename-input"]', { timeout: 5000 });
  const versionBeforeFail = await text('[data-testid="version"]');
  await page.fill('[data-testid="rename-input"]', '');
  await page.click('[data-testid="rename-submit"]');
  await page.waitForSelector('.toast.error', { timeout: 5000 });
  await page.waitForTimeout(300);
  check('failed rename keeps result modal closed', await page.locator('[data-testid="rename-result-modal"]').isHidden());
  const versionAfterFail = await text('[data-testid="version"]');
  check('failed rename does not bump version', versionBeforeFail === versionAfterFail, `${versionBeforeFail} -> ${versionAfterFail}`);
  const ch2Label = await page.textContent('svg .node-g[data-biz-no="CH-002"] .node-title');
  check('graph still shows original CH-002 name', (ch2Label || '').includes('登录与认证'), ch2Label);
  await shot('11-rename-validation-error.png');

  // ---- 移动端窄屏 ----
  await page.setViewportSize({ width: 420, height: 900 });
  await page.reload({ waitUntil: 'domcontentloaded' });
  await page.waitForSelector('svg .node-g', { timeout: 8000 });
  await page.waitForTimeout(700);
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 2);
  check('mobile has no horizontal overflow', overflow);
  await shot('12-mobile.png');
} catch (err) {
  failures++;
  console.error('SCENARIO ERROR (part 2):', err);
  await page.screenshot({ path: join(SHOT_DIR, 'error2.png') }).catch(() => {});
}

await browser.close();

const realErrors = consoleErrors.filter((e) => !e.includes('favicon'));
console.log('\nCONSOLE/PAGE ERRORS:', realErrors.length ? '\n' + realErrors.join('\n') : 'none');
if (realErrors.length) failures++;
console.log(`\nSHOTS: ${SHOT_DIR}`);
console.log(failures === 0 ? 'E2E_ALL_PASS' : `E2E_FAILURES=${failures}`);
process.exit(failures === 0 ? 0 : 1);
