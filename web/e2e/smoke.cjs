/*
 * CSS 层叠冲突检查器 —— Playwright 端到端冒烟与行为验收。
 * 用法：
 *   1) 启动服务：go run .            （默认 http://127.0.0.1:18045）
 *   2) 运行：node web/e2e/smoke.cjs
 * 依赖：playwright（或设置 PLAYWRIGHT_MODULE 指向含 playwright 的 node_modules）；
 *      浏览器路径可用 CHROME 环境变量覆盖。
 */
'use strict';

const path = require('path');
const fs = require('fs');

function loadPlaywright() {
  try {
    return require('playwright');
  } catch (_) {
    const candidates = [
      process.env.PLAYWRIGHT_MODULE,
      '/home/hj/pwtest/node_modules/playwright',
      '/home/hj/tmp-diff-e2e/node_modules/playwright-core',
    ].filter(Boolean);
    for (const c of candidates) {
      try {
        const mod = require(c);
        if (mod.chromium) return mod;
      } catch (_) { /* next */ }
    }
    throw new Error('未找到 playwright/playwright-core，请先 npm i playwright');
  }
}

const { chromium } = loadPlaywright();
const BASE = process.env.BASE_URL || 'http://127.0.0.1:18045';
const CHROME = process.env.CHROME || '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome';
const SHOT_DIR = process.env.SHOT_DIR || '/tmp/0045-e2e';
fs.mkdirSync(SHOT_DIR, { recursive: true });

const results = [];
function check(name, cond, extra = '') {
  results.push({ name, ok: !!cond, extra: String(extra || '') });
  console.log(`${cond ? 'PASS' : 'FAIL'}  ${name}${extra ? '  — ' + extra : ''}`);
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function waitForText(page, selector, text, timeout = 8000) {
  await page.waitForFunction(
    ({ sel, txt }) => {
      const el = document.querySelector(sel);
      return el && el.textContent.includes(txt);
    },
    { sel: selector, txt: text },
    { timeout }
  );
}

async function main() {
  const browser = await chromium.launch({
    executablePath: fs.existsSync(CHROME) ? CHROME : undefined,
    headless: true,
    args: ['--no-sandbox', '--disable-dev-shm-usage', '--force-color-profile=srgb'],
  });
  const page = await browser.newPage({ viewport: { width: 1600, height: 1000 } });
  const pageErrors = [];
  const consoleErrors = [];
  page.on('pageerror', (err) => pageErrors.push(err.message));
  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      const text = msg.text();
      if (text.includes('CascadeSans.woff2') || text.includes('/api/assets/')) return;
      // 未加载字体 / 资源的 404 是场景预期（资源闸门），不是应用 JS 错误。
      if (/Failed to load resource|status of 404|ERR_/.test(text)) return;
      consoleErrors.push(text);
    }
  });

  await page.goto(BASE + '/', { waitUntil: 'networkidle' });
  await page.waitForSelector('[data-testid="conflict-item"]', { timeout: 10000 });
  await sleep(300);
  await page.screenshot({ path: path.join(SHOT_DIR, '01-initial.png'), fullPage: false });

  // 1) 基础渲染与初始冲突
  check('标题与核心文案存在', await page.locator('.brand-text h1').textContent().then((t) => t.includes('CSS 层叠冲突检查器')));
  const conflictCount = await page.textContent('[data-testid="conflict-count"]');
  check('初始活跃冲突数为 9', conflictCount.trim() === '9', conflictCount);
  const titleConflict = page.locator('[data-testid="conflict-item"][data-conflict-id="cf-card-title-color"]');
  check('默认标题颜色冲突存在且轴为 layer',
    (await titleConflict.getAttribute('data-axis')) === 'layer');
  check('冲突卡片展示决胜规则 hotfix-title-color',
    (await titleConflict.textContent()).includes('hotfix-title-color'));

  // 默认选中 card-title，层叠链展示优先级/层/排序键
  await page.click('[data-testid="tab-chain"]');
  await page.waitForSelector('[data-testid="candidate-row"]');
  const candidateCount = await page.locator('[data-testid="candidate-row"]').count();
  check('标题 color 层叠链至少 3 个候选', candidateCount >= 3, `count=${candidateCount}`);
  const winnerRow = page.locator('[data-testid="candidate-row"][data-winner="true"]').first();
  check('层叠链胜出者是未分层热修复',
    (await winnerRow.getAttribute('data-rule-id')) === 'hotfix-title-color');
  check('候选行展示特异性 chip', await page.locator('.spec-chip').first().isVisible());
  check('候选行展示层叠层 chip', await page.locator('.layer-chip').first().isVisible());
  await page.screenshot({ path: path.join(SHOT_DIR, '02-chain.png') });

  // 2) 继承来源：在预览中选中副标题，color 继承自 .card
  await page.click('#preview-mount [data-node-id="tagline-pro"]');
  await page.waitForFunction(() => document.querySelector('[data-testid="measure-epoch"]').textContent !== '1');
  await page.click('[data-testid="tab-inherit"]');
  await page.waitForSelector('[data-testid="inheritance-source"][data-property="color"]');
  const inheritBlock = page.locator('[data-testid="inheritance-source"][data-property="color"]');
  const inheritText = await inheritBlock.textContent();
  check('副标题 color 继承自 .card 的 #374151', inheritText.includes('#374151') && inheritText.includes('base-card'),
    inheritText.slice(0, 160));
  check('继承链路包含来源节点 card-pro', inheritText.includes('专业版卡片'));
  await page.screenshot({ path: path.join(SHOT_DIR, '03-inherit.png') });

  // 3) 隐藏元素不产生虚假冲突
  const draftConflictCount = await page.locator('[data-testid="conflict-item"][data-node-id="card-draft"]').count();
  check('隐藏草稿不出现在活跃冲突列表', draftConflictCount === 0);
  const hiddenSkip = page.locator('[data-testid="skipped-hidden"][data-node-id="card-draft"]');
  check('隐藏草稿进入跳过清单并说明原因',
    await hiddenSkip.count() === 1 && (await hiddenSkip.textContent()).includes('隐藏'));

  // 4) 未加载字体不报错报；加载后字体冲突出现
  const fontSuppressed = page.locator('[data-testid="suppressed-item"][data-conflict-id="cf-card-title-font-family"]');
  check('未加载字体的 font-family 冲突被抑制', await fontSuppressed.count() === 1);
  check('活跃冲突中没有 font-family',
    await page.locator('[data-testid="conflict-item"]').filter({ hasText: 'font-family' }).count() === 0);
  await page.click('[data-testid="resource-toggle"][data-resource-id="res-font-cascade"]');
  await page.click('[data-testid="tab-conflicts"]');
  await page.waitForSelector('[data-testid="conflict-item"][data-conflict-id="cf-card-title-font-family"]', { timeout: 8000 });
  const fontCf = page.locator('[data-testid="conflict-item"][data-conflict-id="cf-card-title-font-family"]');
  check('字体加载后字体冲突激活且轴为 layer',
    (await fontCf.getAttribute('data-axis')) === 'layer');
  const countAfterFont = await page.textContent('[data-testid="conflict-count"]');
  check('字体加载后活跃冲突增加 2（两张标题）', countAfterFont.trim() === '11', countAfterFont);
  await page.click('[data-testid="resource-toggle"][data-resource-id="res-font-cascade"]');
  await page.waitForSelector('[data-testid="suppressed-item"][data-conflict-id="cf-card-title-font-family"]');

  // 5) 未加载组件整表排除；加载后徽章冲突出现
  check('组件未加载时无徽章冲突',
    await page.locator('[data-testid="conflict-item"][data-conflict-id="cf-badge-pro-color"]').count() === 0);
  await page.click('[data-testid="resource-toggle"][data-resource-id="res-badge-kit"]');
  await page.click('[data-testid="tab-conflicts"]');
  await page.waitForSelector('[data-testid="conflict-item"][data-conflict-id="cf-badge-pro-color"]', { timeout: 8000 });
  const badgeCf = page.locator('[data-testid="conflict-item"][data-conflict-id="cf-badge-pro-color"]');
  check('组件加载后徽章颜色冲突出现且轴为 layer',
    (await badgeCf.getAttribute('data-axis')) === 'layer');
  await page.screenshot({ path: path.join(SHOT_DIR, '04-resources.png') });
  await page.click('[data-testid="resource-toggle"][data-resource-id="res-badge-kit"]');
  await page.waitForSelector('[data-testid="skipped-hidden"][data-kind="unloaded-component"]');

  // 6) 选中元素变化重启测量（在预览中点选按钮；epoch 递增、耗时为数字、链同步）
  const epochBefore = Number(await page.textContent('[data-testid="measure-epoch"]'));
  await page.click('#preview-mount [data-node-id="btn-pro"]');
  await page.waitForFunction((before) => Number(document.querySelector('[data-testid="measure-epoch"]').textContent) > before, epochBefore);
  await sleep(400);
  const epochAfter = Number(await page.textContent('[data-testid="measure-epoch"]'));
  const msText = (await page.textContent('[data-testid="measure-ms"]')).trim();
  check('选中按钮后测量纪元 +1', epochAfter === epochBefore + 1, `${epochBefore} -> ${epochAfter}`);
  check('测量耗时显示为数字', /^\d+$/.test(msText), msText);
  const chainEl = await page.textContent('[data-testid="chain-element"]');
  check('层叠链切换到升级按钮', chainEl.includes('btn-pro') || chainEl.includes('升级按钮'));
  const btnWinner = page.locator('[data-testid="candidate-row"][data-winner="true"]').first();
  check('按钮背景胜者为高特异性 comp-btn-primary',
    (await btnWinner.getAttribute('data-rule-id')) === 'comp-btn-primary');

  // 7) 修改规则 → 受影响元素
  await page.click('[data-testid="preset-remove-hotfix"]');
  await page.waitForSelector('[data-testid="affected-item"][data-node-id="card-title"]', { timeout: 8000, state: 'attached' });
  await page.click('[data-testid="tab-affected"]');
  await page.waitForSelector('[data-testid="affected-item"][data-node-id="card-title"]', { timeout: 8000 });
  const affectedItem = page.locator('[data-testid="affected-item"][data-node-id="card-title"]');
  const affText = await affectedItem.textContent();
  check('受影响项展示标题颜色前后值 #b91c1c -> #dc2626',
    affText.includes('#b91c1c') && affText.includes('#dc2626'));
  check('受影响计数 >= 2（两张标题）', Number(await page.textContent('[data-testid="affected-count"]')) >= 2);
  const titlePreview = page.locator('#preview-mount [data-node-id="card-title"]');
  check('预览中标题带受影响高亮 class', await titlePreview.evaluate((el) => el.classList.contains('is-affected')));
  await page.click('#preview-mount [data-node-id="card-title"]');
  await page.click('[data-testid="tab-chain"]');
  await page.waitForFunction(() => {
    const w = document.querySelector('[data-testid="candidate-row"][data-winner="true"]');
    return w && w.getAttribute('data-rule-id') === 'util-title-danger';
  });
  check('停用热修复后标题胜者变为 util-title-danger', true);
  await page.screenshot({ path: path.join(SHOT_DIR, '05-affected.png') });

  // 8) 恢复原始样式 → 缓存清除、状态还原
  await page.click('[data-testid="reset-styles"]');
  await page.waitForFunction(() => document.querySelector('[data-testid="toast"]').textContent.includes('缓存已清空'));
  await sleep(300);
  const cacheStatus = await page.textContent('[data-testid="cache-status"]');
  check('重置后缓存状态归零（条目 0）', cacheStatus.includes('条目 0'), cacheStatus);
  const editorVal = await page.inputValue('[data-testid="css-editor"]');
  check('编辑器恢复原始热修复规则', editorVal.includes('hotfix-title-color'));
  check('重置后冲突数恢复 9', (await page.textContent('[data-testid="conflict-count"]')).trim() === '9');
  check('重置后受影响计数归零', (await page.textContent('[data-testid="affected-count"]')).trim() === '0');
  check('重置后预览受影响高亮清除',
    !(await page.locator('#preview-mount [data-node-id="card-title"]').evaluate((el) => el.classList.contains('is-affected'))));
  await page.screenshot({ path: path.join(SHOT_DIR, '06-reset.png') });

  // 9) 后台变化进入冲突 → 依赖边界
  await page.click('[data-testid="background-event"]');
  await page.waitForSelector('[data-testid="boundary-summary"]', { timeout: 8000 });
  const boundaryText = await page.textContent('[data-testid="boundary-summary"]');
  check('边界摘要定位 hero 与依赖范围', boundaryText.includes('hero') && boundaryText.includes('依赖边界'), boundaryText.slice(0, 180));
  check('边界包含注入根规则 bg-hero-v2',
    await page.locator('[data-testid="boundary-node"][data-kind="rule"]', { hasText: 'rule:bg-hero-v2' }).count() >= 1);
  check('边界包含 hero 元素节点',
    await page.locator('[data-testid="boundary-node"][data-kind="element"]', { hasText: 'hero' }).count() >= 1);
  check('预览 hero 带依赖边界高亮',
    await page.locator('#preview-mount [data-node-id="hero"]').evaluate((el) => el.classList.contains('is-boundary')));
  const heroBgCf = page.locator('[data-testid="conflict-item"][data-conflict-id="cf-hero-background"]');
  check('hero 背景冲突标记为后台进入',
    (await heroBgCf.getAttribute('data-background')) === 'true');
  await page.screenshot({ path: path.join(SHOT_DIR, '07-boundary.png') });
  // 撤销后台变化
  await page.click('[data-testid="background-event"]');
  await page.waitForFunction(() => !document.querySelector('[data-testid="boundary-view"]').textContent.includes('bg-hero-v2'));
  check('撤销后 hero 边界高亮移除',
    !(await page.locator('#preview-mount [data-node-id="hero"]').evaluate((el) => el.classList.contains('is-boundary'))));

  // 10) 控制台无应用错误
  await sleep(200);
  check('无 pageerror', pageErrors.length === 0, pageErrors.join(' | ').slice(0, 300));
  check('无意外 console.error', consoleErrors.length === 0, consoleErrors.join(' | ').slice(0, 300));

  await browser.close();
  const failed = results.filter((r) => !r.ok);
  console.log(`\n${results.length - failed.length}/${results.length} checks passed; screenshots in ${SHOT_DIR}`);
  if (failed.length) process.exitCode = 1;
}

main().catch((err) => {
  console.error('E2E harness error:', err);
  process.exit(2);
});
