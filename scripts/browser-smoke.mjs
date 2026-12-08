// Browser-level verification for the facet result explorer. Requires the Go
// proxy to be running (see scripts/smoke.sh or `go run ./cmd/facetproxy`).
//
//   FACET_URL=http://127.0.0.1:18036 SHOT_DIR=/tmp/facet-shots \
//     node scripts/browser-smoke.mjs
//
// Uses Playwright + a cached Chromium when available.
import { chromium } from 'playwright';
import { mkdirSync, existsSync } from 'node:fs';

const BASE = process.env.FACET_URL || 'http://127.0.0.1:18036';
const SHOT_DIR = process.env.SHOT_DIR || new URL('../artifacts/browser/', import.meta.url).pathname;
mkdirSync(SHOT_DIR, { recursive: true });

const checks = [];
function check(name, cond, detail = '') {
  checks.push({ name, ok: Boolean(cond), detail });
  if (!cond) throw new Error(`CHECK FAILED: ${name} ${detail}`);
  console.log(`ok: ${name}`);
}

const executableCandidates = [
  '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome',
  '/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome',
];
const executablePath = executableCandidates.find((p) => {
  return existsSync(p);
});

const browser = await chromium.launch({
  headless: true,
  ...(executablePath ? { executablePath } : {}),
  args: ['--no-sandbox', '--disable-dev-shm-usage'],
});
const context = await browser.newContext({ viewport: { width: 1440, height: 950 } });
const page = await context.newPage();

const consoleErrors = [];
page.on('console', (msg) => { if (msg.type() === 'error') consoleErrors.push(msg.text()); });
page.on('pageerror', (err) => consoleErrors.push(String(err)));

async function waitExplore(status = 200) {
  await page.waitForResponse(
    (r) => r.url().includes('/api/explore') && r.status() === status,
    { timeout: 15000 },
  );
}

try {
  await page.goto(BASE + '/', { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForSelector('#resultList .record-card', { timeout: 15000 });

  check('initial 26 records rendered', await page.locator('#resultList .record-card').count() === 26);
  check('initial first stable id ds-001',
    await page.locator('#resultList .record-card').first().getAttribute('data-record-id') === 'ds-001');
  check('initial last stable id ds-026',
    await page.locator('#resultList .record-card').last().getAttribute('data-record-id') === 'ds-026');
  check('snapshot badge shows digest', /digest/.test(await page.locator('#snapshotBadge').textContent()));
  check('audit badge reports 2 skipped', (await page.locator('#auditCount').textContent()).trim() === '2');
  check('initial checkpoint exists', await page.locator('#historyList button[data-id="cp-1"]').count() === 1);
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-01-initial.png`, fullPage: true });

  // Include weather -> 7 results in stable rank order; overseas explained.
  const weatherBtn = page.locator('#opt-domain-weather button[data-mode="include"]');
  await Promise.all([waitExplore(200), weatherBtn.click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '7');
  check('weather include yields 7', (await page.locator('#resultCount').textContent()).trim() === '7');
  check('weather chip rendered with remove', await page.locator('.chip[data-facet="domain"][data-value="weather"] .chip-x').count() === 1);
  const ids = await page.locator('#resultList .record-card').evaluateAll((nodes) => nodes.map((n) => n.dataset.recordId));
  check('weather order is stable rank subsequence',
    JSON.stringify(ids) === JSON.stringify(['ds-001', 'ds-002', 'ds-003', 'ds-004', 'ds-005', 'ds-006', 'ds-025']),
    JSON.stringify(ids));
  const overseas = page.locator('#opt-region-overseas');
  check('overseas row stays visible', await overseas.isVisible());
  check('overseas marked unavailable', await overseas.locator('.opt-row').evaluate((n) => n.classList.contains('is-unavailable'))
    .catch(() => false) || await overseas.evaluate((n) => n.classList.contains('is-unavailable')));
  const overseasReason = (await overseas.locator('.opt-reason').textContent()).trim();
  check('overseas reason names weather blocker + restored count',
    overseasReason.includes('气象监测') && overseasReason.includes('恢复 2'), overseasReason);
  check('unavailable row still has include/exclude controls',
    await overseas.locator('button[data-mode="include"]').count() === 1 &&
    await overseas.locator('button[data-mode="exclude"]').count() === 1);
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-02-weather-blockers.png`, fullPage: true });

  // Audit drawer: skipped items keep reason + source at this checkpoint.
  await page.locator('#auditToggle').click();
  await page.waitForSelector('#auditDrawer.open', { timeout: 5000 });
  const energyAudit = page.locator('.audit-item[data-audit-key="domain.energy"]');
  check('audit lists skipped energy with reason', (await energyAudit.locator('.audit-reason').textContent()).includes('403'));
  check('audit lists energy source', (await energyAudit.locator('.audit-source').textContent()).includes('grid-meter/v1'));
  const restrictedAudit = page.locator('.audit-item[data-audit-key="license.restricted"]');
  check('audit lists restricted with legal source',
    (await restrictedAudit.locator('.audit-reason').textContent()).includes('法务') &&
    (await restrictedAudit.locator('.audit-source').textContent()).includes('license-review/restricted'));
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-03-audit.png`, fullPage: true });
  await energyAudit.locator('button.locate-btn').click();
  await page.waitForTimeout(400);
  check('locate closes drawer and flashes energy row',
    !(await page.locator('#auditDrawer').evaluate((n) => n.classList.contains('open'))) &&
    await page.locator('#opt-domain-energy.is-flash').count() >= 1);
  check('energy skipped row still explains reason inline',
    (await page.locator('#opt-domain-energy .opt-reason').textContent()).includes('403'));

  // Clear all -> original order restored; then build D3 combination.
  await page.locator('#chips [data-act="clear-all"]').click();
  await waitExplore(200);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '26');
  check('clear-all restores 26', (await page.locator('#resultCount').textContent()).trim() === '26');
  check('clear-all restores first ds-001',
    await page.locator('#resultList .record-card').first().getAttribute('data-record-id') === 'ds-001');

  await Promise.all([waitExplore(200), page.locator('#opt-domain-transport button[data-mode="include"]').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '6');
  await Promise.all([waitExplore(200), page.locator('#opt-freq-realtime button[data-mode="include"]').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '2');
  await Promise.all([waitExplore(200), page.locator('#opt-region-south button[data-mode="include"]').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '0');
  check('D3 shows empty state', await page.locator('#emptyState').isVisible());
  const apiRow = page.locator('#opt-format-api');
  const apiReason = (await apiRow.locator('.opt-reason').textContent()).trim();
  check('format api blocked by south condition', apiReason.includes('华南') && apiReason.includes('恢复 2'), apiReason);
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-04-combo-empty.png`, fullPage: true });

  // Remove only the south chip -> related candidates restore; south stays blocked.
  await Promise.all([waitExplore(200),
    page.locator('.chip[data-facet="region"][data-value="south"] .chip-x').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '2');
  check('removing south restores 2 transport-realtime records',
    JSON.stringify(await page.locator('#resultList .record-card').evaluateAll((n) => n.map((x) => x.dataset.recordId)))
      === JSON.stringify(['ds-010', 'ds-011']));
  check('format api available again with count 2',
    await page.locator('#opt-format-api').evaluate((n) => !n.classList.contains('is-unavailable')) &&
    (await page.locator('#opt-format-api .opt-count').textContent()).trim() === '2');
  const southRow = page.locator('#opt-region-south');
  check('south remains unavailable with updated reason',
    await southRow.evaluate((n) => n.classList.contains('is-unavailable')) &&
    (await southRow.locator('.opt-reason').textContent()).includes('交通出行'));
  check('only two chips remain', await page.locator('#chips .chip').count() === 2);
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-05-remove-one.png`, fullPage: true });

  // Return to the initial history checkpoint -> order + skipped reasons intact.
  await page.locator('#historyList button[data-id="cp-1"]').click();
  await waitExplore(200);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '26');
  check('checkpoint cp-1 marked current',
    await page.locator('#historyList .cp-item.current button[data-id="cp-1"]').count() === 1);
  check('checkpoint restore restores ds-001 first',
    await page.locator('#resultList .record-card').first().getAttribute('data-record-id') === 'ds-001');
  await page.locator('#auditToggle').click();
  await page.waitForSelector('#auditDrawer.open');
  check('after checkpoint restore skipped energy still viewable with reason/source',
    (await page.locator('.audit-item[data-audit-key="domain.energy"] .audit-reason').textContent()).includes('403') &&
    (await page.locator('.audit-item[data-audit-key="domain.energy"] .audit-source').textContent()).includes('grid-meter/v1'));
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-06-checkpoint-audit.png`, fullPage: true });
  await page.locator('#auditClose').click();

  // Select a skipped/hidden value -> its chip (with tag) stays removable.
  await Promise.all([waitExplore(200), page.locator('#opt-domain-energy button[data-mode="include"]').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '0');
  const energyChip = page.locator('.chip[data-facet="domain"][data-value="energy"]');
  check('selected skipped value has removable chip', await energyChip.isVisible() &&
    await energyChip.locator('.chip-x').count() === 1 &&
    (await energyChip.locator('.chip-skip-tag').textContent()).includes('已跳过'));
  await Promise.all([waitExplore(200), energyChip.locator('.chip-x').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '26');
  check('removing skipped chip restores catalog', (await page.locator('#resultCount').textContent()).trim() === '26');

  // Proxy fault -> rendered reason; recover via banner action and via select.
  await Promise.all([waitExplore(502), page.locator('#faultSelect').selectOption('upstream')]);
  await page.waitForSelector('#errorBanner:not([hidden])', { timeout: 5000 });
  const bannerText = await page.locator('#errorBanner').textContent();
  check('upstream fault shows code and Chinese reason',
    bannerText.includes('mock_upstream_failure') && bannerText.includes('请求代理') && bannerText.includes('上游'));
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-07-error.png`, fullPage: true });
  await Promise.all([waitExplore(200), page.locator('#errorBanner [data-act="recover-normal"]').click()]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '26');
  check('recover-normal clears banner', await page.locator('#errorBanner').isHidden());

  await Promise.all([waitExplore(504), page.locator('#faultSelect').selectOption('timeout')]);
  await page.waitForSelector('#errorBanner:not([hidden])');
  check('timeout fault reason rendered',
    (await page.locator('#errorBanner').textContent()).includes('mock_upstream_timeout'));
  await Promise.all([waitExplore(200), page.locator('#faultSelect').selectOption('')]);
  await page.waitForFunction(() => document.getElementById('resultCount').textContent === '26');
  check('fault select back to normal recovers', await page.locator('#errorBanner').isHidden());

  // Mobile layout smoke.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload({ waitUntil: 'networkidle' });
  await page.waitForSelector('#resultList .record-card');
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-08-mobile.png`, fullPage: true });
  check('mobile facets visible and interactive', await page.locator('#opt-domain-weather').isVisible());

  const unexpected = consoleErrors.filter((t) => !t.includes('Failed to load resource') && !t.includes('api/explore?fault'));
  check('no unexpected browser console errors', unexpected.length === 0, unexpected.join(' | '));

  console.log(`\nBROWSER SMOKE OK — ${checks.length} checks, shots in ${SHOT_DIR}`);
  process.exitCode = 0;
} catch (err) {
  console.error('\nBROWSER SMOKE FAILED:', err.message);
  await page.screenshot({ path: `${SHOT_DIR}/uid5-0036-FAIL.png`, fullPage: true }).catch(() => {});
  console.error('console errors:', consoleErrors);
  process.exitCode = 1;
} finally {
  await browser.close();
}
