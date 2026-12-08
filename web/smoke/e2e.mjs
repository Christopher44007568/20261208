// e2e.mjs — repeatable browser scenario for the bilingual sync editor.
//
// Usage (after the Go server is running, e.g. `go run ./cmd/server -addr :18020`):
//   BASE=http://127.0.0.1:18020 node web/smoke/e2e.mjs
// Optional: E2E_CHROMIUM=/path/to/chrome to force an executable.
//
// The script drives the real UI and asserts the headline requirements:
// per-CID review intervals, stable IDs across split/merge, confirm/reopen,
// filtered sync with mixed success/failure records, and second-run skipping.

import { chromium } from 'playwright';

const BASE = process.env.BASE || 'http://127.0.0.1:8080';
const CHROMIUM = process.env.E2E_CHROMIUM || undefined;

let failures = 0;
function check(name, condition, detail = '') {
	if (condition) {
		console.log(`  PASS  ${name}`);
	} else {
		failures += 1;
		console.error(`  FAIL  ${name}${detail ? ` — ${detail}` : ''}`);
	}
}

async function card(page, cid) {
	return page.locator(`[data-testid="paragraph-card"][data-cid="${cid}"]`).first();
}

async function flagCount(cardLocator) {
	return cardLocator.locator('[data-testid="review-flag"]').count();
}

async function main() {
	const browser = await chromium.launch({
		headless: true,
		executablePath: CHROMIUM,
		args: ['--no-sandbox', '--disable-dev-shm-usage'],
	});
	const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
	const page = await context.newPage();
	const pageErrors = [];
	page.on('pageerror', (err) => pageErrors.push(String(err && err.stack || err)));
	page.on('console', (msg) => {
		if (msg.type() === 'error') pageErrors.push(`console.error: ${msg.text()}`);
	});

	try {
		await page.request.post(`${BASE}/api/reset`);
		await page.goto(BASE, { waitUntil: 'networkidle' });
		await page.waitForSelector('[data-testid="paragraph-card"]', { timeout: 10000 });
		check('loads six seed concept cards', await page.locator('[data-testid="paragraph-card"]').count() === 6);

		// --- Edit C-0001 zh: only C-0001 en interval is flagged -------------
		const c1 = await card(page, 'C-0001');
		await c1.locator('textarea[data-testid="lang-input-zh"]').fill(
			'本月星轨协作平台发布了双语内容同步编辑器（E2E 第一次修改 C1 中文源文）。',
		);
		await c1.locator('[data-testid="review-flag"]').waitFor({ timeout: 5000 });
		check('C1 shows review flag in English pane', await flagCount(c1) === 1);
		check('C1 confirm-English button exists', await c1.locator('[data-testid="confirm-btn"][data-lane="en"]').count() === 1);
		for (const cid of ['C-0002', 'C-0003', 'C-0004', 'C-0005', 'C-0006']) {
			const other = await card(page, cid);
			check(`unrelated ${cid} has no review flag`, (await flagCount(other)) === 0);
		}

		// --- Edit C-0002 zh so the filtered batch has two changed concepts --
		const c2 = await card(page, 'C-0002');
		await c2.locator('textarea[data-testid="lang-input-zh"]').fill(
			'每个段落都拥有跨语言保持不变的概念编号（E2E 修改 C2）。',
		);
		await c2.locator('[data-testid="review-flag"]').waitFor({ timeout: 5000 });
		check('C2 shows review flag', await flagCount(c2) === 1);
		check('changed chip counts 2 concepts', (await page.locator('#count-changed').textContent()).trim() === '2');

		// --- Filter to changed ---------------------------------------------
		await page.click('[data-testid="filter-changed"]');
		await page.waitForTimeout(150);
		check('changed filter renders exactly C1+C2',
			(await page.locator('[data-testid="paragraph-card"]').evaluateAll((nodes) => nodes.map((n) => n.dataset.cid).sort().join(','))) === 'C-0001,C-0002');

		// --- First filtered sync: mixed success + injected failure --------
		await page.check('[data-testid="chaos-toggle"]');
		await page.click('[data-testid="sync-btn"]');
		await page.waitForSelector('[data-testid="run-card"][data-run-id="run-1"] [data-testid="item-record"]', { timeout: 15000 });
		const run1Items = await page.locator('[data-testid="run-card"][data-run-id="run-1"] [data-testid="item-record"]').evaluateAll(
			(nodes) => nodes.map((n) => ({ cid: n.dataset.cid, status: n.dataset.status })),
		);
		check('run-1 has two item records', run1Items.length === 2, JSON.stringify(run1Items));
		check('run-1 contains C1 success', run1Items.some((i) => i.cid === 'C-0001' && i.status === 'success'));
		check('run-1 contains C2 failed trace', run1Items.some((i) => i.cid === 'C-0002' && i.status === 'failed'));
		check('run-1 record shows failure code', await page.locator('[data-testid="run-card"][data-run-id="run-1"] [data-testid="item-code"]').allTextContents()
			.then((codes) => codes.some((c) => c.includes('MOCK_TRANSLATE_TIMEOUT'))));

		// --- Failed filter surfaces the failed concept ---------------------
		await page.click('[data-testid="filter-failed"]');
		await page.waitForTimeout(150);
		const failedCards = await page.locator('[data-testid="paragraph-card"]').evaluateAll((n) => n.map((x) => x.dataset.cid));
		check('failed filter shows only C2', failedCards.length === 1 && failedCards[0] === 'C-0002', JSON.stringify(failedCards));
		check('C2 card shows sync-failed dot', await (await card(page, 'C-0002')).locator('[data-testid="sync-dot"].is-failed').count() === 1);
		await page.click('[data-testid="filter-changed"]');
		await page.waitForTimeout(150);

		// --- Second sync: completed C1 skipped, failed C2 retried OK ------
		await page.click('[data-testid="sync-btn"]');
		await page.waitForSelector('[data-testid="run-card"][data-run-id="run-2"]', { timeout: 15000 });
		await page.waitForFunction(() => {
			const card = document.querySelector('[data-testid="run-card"][data-run-id="run-2"]');
			return card && card.querySelectorAll('[data-testid="item-record"]').length === 2;
		}, null, { timeout: 10000 });
		const run2Items = await page.locator('[data-testid="run-card"][data-run-id="run-2"] [data-testid="item-record"]').evaluateAll(
			(nodes) => nodes.map((n) => ({ cid: n.dataset.cid, status: n.dataset.status })),
		);
		check('run-2 C1 is skipped as already completed', run2Items.some((i) => i.cid === 'C-0001' && i.status === 'skipped'), JSON.stringify(run2Items));
		check('run-2 C2 retried to success', run2Items.some((i) => i.cid === 'C-0002' && i.status === 'success'), JSON.stringify(run2Items));

		// --- Confirm C1 translation clears the prompt ---------------------
		const c1Filtered = await card(page, 'C-0001');
		await c1Filtered.locator('[data-testid="confirm-btn"][data-lane="en"]').click();
		await page.waitForTimeout(200);
		check('confirm removes C1 from changed filter',
			(await page.locator('[data-testid="paragraph-card"]').evaluateAll((n) => n.map((x) => x.dataset.cid))).join(',') === 'C-0002');
		await page.click('[data-testid="filter-all"]');
		await page.waitForTimeout(150);
		const c1All = await card(page, 'C-0001');
		check('C1 shows confirmed note', await c1All.locator('[data-testid="review-confirmed"]').count() === 1);
		check('C1 flag cleared after confirm', await flagCount(c1All) === 0);

		// --- Source changes again => prompt reopens ------------------------
		await c1All.locator('textarea[data-testid="lang-input-zh"]').fill('本月发布说明的中文源文在确认后再次被修改（E2E reopen）。');
		await c1All.locator('[data-testid="review-flag"].is-reopened').waitFor({ timeout: 5000 });
		const reopenText = await c1All.locator('[data-testid="review-flag"]').textContent();
		check('C1 prompt reopens with reopen count', reopenText.includes('第 2 次打开'), reopenText);

		// --- Split C3 zh at cursor: stable CID survives, child minted ------
		const c3 = await card(page, 'C-0003');
		const c3Zh = c3.locator('textarea[data-testid="lang-input-zh"]');
		await c3Zh.click({ position: { x: 120, y: 24 } });
		await page.waitForTimeout(50);
		await c3.locator('[data-testid="split-btn"][data-lang="zh"]').click();
		await page.waitForSelector('[data-testid="paragraph-card"][data-cid="C-0007"]', { timeout: 5000 });
		const c3After = await card(page, 'C-0003');
		const c7 = await card(page, 'C-0007');
		check('split keeps C-0003 on first segment', await c3After.count() === 1);
		check('split mints derived C-0007 with lineage tag',
			(await c7.locator('[data-testid="cid-badge"]').textContent()).trim() === 'C-0007' &&
			(await c7.locator('.lineage-tag').textContent().catch(() => ''))?.includes('C-0003'));
		check('split flags C3 counterpart interval', await flagCount(c3After) >= 1);
		check('split flags C7 counterpart interval', await flagCount(c7) === 1);
		const c4 = await card(page, 'C-0004');
		const c5 = await card(page, 'C-0005');
		const c6 = await card(page, 'C-0006');
		check('split leaves C4/C5/C6 unflagged',
			(await flagCount(c4)) === 0 && (await flagCount(c5)) === 0 && (await flagCount(c6)) === 0);

		// --- Merge C3 + C7: survivor C3 keeps ID, C7 retired ---------------
		await (await card(page, 'C-0003')).locator('[data-testid="merge-btn"]').click();
		await page.waitForTimeout(300);
		check('merge retires C-0007 from active list', await page.locator('[data-testid="paragraph-card"][data-cid="C-0007"]').count() === 0);
		const c3Merged = await card(page, 'C-0003');
		check('merge keeps C-0003 as survivor', await c3Merged.count() === 1);
		const lineageText = await c3Merged.locator('.lineage-tag').allTextContents();
		check('C3 records mergedFrom C-0007 lineage', lineageText.some((t) => t.includes('C-0007')), JSON.stringify(lineageText));
		check('merge flags only survivor C3 (both lanes)', await flagCount(c3Merged) === 2);
		check('merge does not flag C4', await flagCount(await card(page, 'C-0004')) === 0);

		// --- Provenance panel + checkpoints -------------------------------
		await page.waitForTimeout(300);
		const sourceRows = await page.locator('[data-testid="request-source"]').allTextContents();
		check('request source log names web editor and sync trigger',
			sourceRows.some((t) => t.includes('bilingual-sync-editor') && t.includes('sync-changed')),
			sourceRows.slice(0, 3).join(' | '));
		const cpCids = await page.locator('[data-testid="checkpoint-row"]').evaluateAll((n) => n.map((x) => x.dataset.cid));
		check('checkpoints include C-0001 and C-0002', cpCids.includes('C-0001') && cpCids.includes('C-0002'), JSON.stringify(cpCids));

		// --- Reload: stable structural state persists ---------------------
		await page.reload({ waitUntil: 'networkidle' });
		await page.waitForSelector('[data-testid="paragraph-card"]', { timeout: 10000 });
		check('after reload C3 survivor remains', await page.locator('[data-testid="paragraph-card"][data-cid="C-0003"]').count() === 1);
		check('after reload C7 stays retired', await page.locator('[data-testid="paragraph-card"][data-cid="C-0007"]').count() === 0);
		check('after reload C1 reopen state persisted',
			await page.locator('[data-testid="paragraph-card"][data-cid="C-0001"] [data-testid="review-flag"].is-reopened').count() === 1);

		check('no uncaught page/console errors', pageErrors.length === 0, pageErrors.slice(0, 3).join('\n'));
	} catch (err) {
		failures += 1;
		console.error('  ERROR  scenario threw:', err);
		await page.screenshot({ path: '/tmp/bse-e2e-failure.png', fullPage: true }).catch(() => {});
	} finally {
		await context.close();
		await browser.close();
	}

	console.log(`\n${failures === 0 ? 'E2E ALL CHECKS PASSED' : `E2E ${failures} CHECK(S) FAILED`}`);
	process.exit(failures === 0 ? 0 : 1);
}

main().catch((err) => {
	console.error('e2e runner failed:', err);
	process.exit(2);
});
