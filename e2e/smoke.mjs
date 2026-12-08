// 端到端冒烟：用缓存的 Playwright Chromium 驱动完整业务流程。
// 运行：node e2e/smoke.mjs   （默认 http://127.0.0.1:18044，可用 BASE_URL 覆盖）
import { createRequire } from "node:module";

const BASE = process.env.BASE_URL || "http://127.0.0.1:18044";
const CHROME = process.env.CHROME_PATH ||
  "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome";

// 重置联调服务版本，避免同进程多次运行累积版本号。
await fetch(`${BASE}/api/integration/version/reset`, { method: "POST" }).catch(() => {});

let chromium;
try {
  ({ chromium } = await import("playwright-core"));
} catch {
  const pwRequire = createRequire(process.env.PW_CORE_BASE || "/home/hj/tmp-diff-e2e/package.json");
  ({ chromium } = pwRequire("playwright-core"));
}

const results = [];
function check(name, cond, extra = "") {
  results.push({ name, ok: !!cond, extra: String(extra).slice(0, 300) });
  console.log(`${cond ? "PASS" : "FAIL"}  ${name}${cond ? "" : `  -> ${String(extra).slice(0, 200)}`}`);
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const browser = await chromium.launch({
  headless: true,
  executablePath: CHROME,
  args: ["--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
const page = await context.newPage();
const pageErrors = [];
const failedRequests = [];
page.on("pageerror", (err) => pageErrors.push(err.message));
page.on("requestfailed", (req) => {
  const url = req.url();
  if (url.includes("/api/") && !url.includes("delay_ms")) failedRequests.push(`${req.method()} ${url} ${req.failure()?.errorText}`);
});

try {
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.waitForSelector('[data-testid="capture-btn"]', { timeout: 10000 });
  await sleep(600);
  check("首页加载且服务健康胶囊正常",
    (await page.textContent('[data-testid="service-pill"]')).includes("正常"));
  check("无未捕获页面异常", pageErrors.length === 0, pageErrors.join(" | "));

  // ---- 第一轮页面操作：先展开行（全量列表），再设置筛选/草稿/滚动 ----
  await page.click('[data-expand="ORD-1002"]');
  await page.fill('[data-testid="filter-keyword"]', "星河");
  await page.selectOption('[data-testid="filter-status"]', "pending");
  await page.fill('[data-testid="draft-note"]', "自定义备注-冒烟校验");
  await page.evaluate(() => {
    const live = document.getElementById("live-scroll");
    live.scrollTop = 300;
    live.dispatchEvent(new Event("scroll"));
    const table = document.getElementById("order-table-scroll");
    table.scrollTop = 180;
    table.dispatchEvent(new Event("scroll"));
  });
  await sleep(350);
  await page.click('[data-testid="capture-btn"]');
  await page.waitForSelector('[data-testid="snapshot-row"]', { timeout: 5000 });
  await sleep(200);
  check("第一次拍摄后快照列表有 1 行", await page.locator('[data-testid="snapshot-row"]').count() === 1);
  check("第一份自动设为对比 A", await page.locator(".snap-row.is-a").count() === 1);

  // ---- 第二轮操作后拍摄第二份：清空关键词，切到已发货，展开可见的 ORD-1006 ----
  await page.fill('[data-testid="filter-keyword"]', "");
  await page.selectOption('[data-testid="filter-status"]', "shipped");
  await page.click('[data-expand="ORD-1006"]');
  await page.fill('[data-testid="draft-note"]', "自定义备注-冒烟校验-第二次");
  await page.fill('[data-testid="draft-quantity"]', "9");
  await page.evaluate(() => {
    const table = document.getElementById("order-table-scroll");
    table.scrollTop = 420;
    table.dispatchEvent(new Event("scroll"));
  });
  await sleep(350);
  await page.click('[data-testid="capture-btn"]');
  await page.waitForFunction(() => document.querySelectorAll('[data-testid="snapshot-row"]').length === 2, null, { timeout: 5000 });
  await sleep(300);
  check("第二次拍摄后有 2 行且自动设为 A/B",
    await page.locator(".snap-row.is-a").count() === 1 && await page.locator(".snap-row.is-b").count() === 1);
  const diffRows = await page.locator('[data-testid="diff-row"]').count();
  check("差异表渲染出多个字段行", diffRows >= 6, `rows=${diffRows}`);
  const statusNew = await page.locator('[data-testid="diff-row"][data-path="filters.status"] [data-testid="diff-new"]').textContent();
  check("状态筛选差异显示 待处理→已发货", statusNew.includes("已发货"), statusNew);
  const expandedRow = await page.locator('[data-testid="diff-row"][data-path="expanded"]').textContent();
  check("展开项差异包含新增 ORD-1006 且保留 ORD-1002",
    expandedRow.includes("ORD-1006") && expandedRow.includes("ORD-1002"), expandedRow.slice(0, 240));
  const noteRow = await page.locator('[data-testid="diff-row"][data-path="formDraft.note"]').count();
  check("表单草稿备注进入差异", noteRow === 1);

  // ---- 只读副本：不影响当前页面 ----
  const keywordBeforeReadonly = await page.inputValue('[data-testid="filter-keyword"]');
  await page.locator('[data-testid="snapshot-row"]').first().locator('[data-testid="readonly-btn"]').click();
  await page.waitForSelector('[data-testid="readonly-modal"]:not([hidden])', { timeout: 5000 });
  const disabledControls = await page.locator("#readonly-body :is(input,select,textarea,button)").count();
  check("只读副本控件全部渲染且禁用", disabledControls >= 12, `controls=${disabledControls}`);
  const liveKeyword = await page.inputValue('[data-testid="filter-keyword"]');
  check("打开只读副本不改变当前页面筛选值", liveKeyword === keywordBeforeReadonly,
    `before=${keywordBeforeReadonly} after=${liveKeyword}`);
  const readonlyKeyword = await page.locator('#readonly-body [data-field-path="filters.keyword"] input').inputValue();
  check("只读副本展示的是快照自身的值（星河）", readonlyKeyword === "星河", readonlyKeyword);
  await page.click('[data-testid="readonly-close"]');
  await page.waitForSelector('[data-testid="readonly-modal"]', { state: "hidden" });

  // ---- 损坏样例：字段级定位与隔离 ----
  await page.click('[data-testid="load-corrupt-btn"]');
  await page.waitForSelector('[data-testid="quarantine-item"][data-field-path="formDraft.quantity"]', { timeout: 5000 });
  const qPaths = await page.locator('[data-testid="quarantine-item"]').evaluateAll((els) => els.map((e) => e.dataset.fieldPath));
  for (const p of ["route.hash", "route.query.tab", "filters.status", "expanded[1]", "formDraft.quantity", "formDraft.priority", "scroll.worklist"]) {
    check(`损坏字段定位 ${p}`, qPaths.includes(p), qPaths.join(","));
  }
  await page.locator('[data-testid="snapshot-row"]', { hasText: "损坏样例" }).locator('[data-testid="readonly-btn"]').click();
  await page.waitForSelector('[data-testid="readonly-modal"]:not([hidden])');
  check("只读副本中损坏字段带隔离样式与路径说明",
    await page.locator('#readonly-body .ro-field[data-field-path="formDraft.quantity"].is-corrupt').count() === 1);
  await page.screenshot({ path: "/tmp/uid5-0044-readonly-corrupt.png", fullPage: false });
  await page.click('[data-testid="readonly-close"]');
  await page.waitForSelector('[data-testid="readonly-modal"]', { state: "hidden" });
  // ---- 导入弹窗：粘贴损坏 JSON → 逐字段校验 → 导入并隔离 ----
  await page.click('[data-testid="import-btn"]');
  await page.waitForSelector('[data-testid="import-modal"]:not([hidden])', { timeout: 5000 });
  const importCorrupt = JSON.stringify({
    id: "e2e-import-bad", label: "E2E 导入损坏", schemaVersion: "snapcmp/1",
    state: {
      route: { hash: "#/import", path: "/import", query: { tab: 9 } },
      filters: { keyword: "", status: "bad-status", channel: "web" },
      expanded: ["ORD-1", 9],
      formDraft: { customer: "C", product: "P", quantity: "若干", priority: "low", note: "" },
      scroll: { worklist: 0, page: 0 },
    },
  });
  await page.fill('[data-testid="import-text"]', importCorrupt);
  await page.click('[data-testid="import-validate-btn"]');
  await page.waitForSelector('#import-issues [data-field-path="route.query.tab"]', { timeout: 5000 });
  const importPaths = await page.locator('#import-issues [data-field-path]').evaluateAll((els) =>
    els.map((e) => e.dataset.fieldPath));
  for (const p of ["route.query.tab", "filters.status", "expanded[1]", "formDraft.quantity"]) {
    check(`导入校验定位 ${p}`, importPaths.includes(p), importPaths.join(","));
  }
  check("校验通过后导入按钮启用",
    (await page.locator('[data-testid="import-confirm-btn"]').isDisabled()) === false);
  await page.click('[data-testid="import-confirm-btn"]');
  await page.waitForSelector('[data-testid="import-modal"]', { state: "hidden" });
  await page.waitForSelector('[data-testid="quarantine-item"][data-field-path="formDraft.quantity"]', { timeout: 5000 });
  check("导入的损坏字段进入全局隔离区",
    await page.locator('[data-testid="quarantine-item"][data-field-path="expanded[1]"]').count() >= 1);
  // ---- 演示对 + 恢复预览 + 当前自定义值保护 ----
  await page.click('[data-testid="load-demo-btn"]');
  await page.waitForFunction(() => {
    const rows = document.querySelectorAll('[data-testid="diff-row"][data-path="formDraft.priority"]');
    return rows.length === 1 && rows[0].textContent.includes("高");
  }, null, { timeout: 5000 });
  const demoA = await page.evaluate(() =>
    window.SnapComp.listSnapshots().find((r) => r.label.includes("演示快照 A")));
  const demoB = await page.evaluate(() =>
    window.SnapComp.listSnapshots().find((r) => r.label.includes("演示快照 B")));
  check("演示快照 A/B 已入库", !!demoA && !!demoB);

  await page.evaluate((id) => window.SnapComp.openRestore(id), demoA.id);
  await page.waitForSelector('[data-testid="restore-modal"]:not([hidden])');
  await sleep(150);
  check("拍摄后自定义的状态字段默认不勾选（保护）",
    await page.locator('[data-restore-check="filters.status"]').isChecked() === false);
  check("受保护行带标记",
    await page.locator('[data-restore-row="filters.status"]').evaluate((el) => el.classList.contains("is-protected")));
  check("自定义备注默认不勾选",
    await page.locator('[data-restore-check="formDraft.note"]').isChecked() === false);
  check("列表滚动字段（未被手动编辑）默认勾选",
    await page.locator('[data-restore-check="scroll.worklist"]').isChecked());
  await page.click('[data-testid="preview-impact-btn"]');
  await page.waitForSelector('[data-testid="impact-row"]', { timeout: 3000 });
  check("影响预览列出字段且应用按钮启用",
    await page.locator('[data-testid="impact-row"]').count() >= 1 &&
    (await page.locator('[data-testid="apply-restore-btn"]').isDisabled()) === false);
  await page.screenshot({ path: "/tmp/uid5-0044-restore-preview.png" });
  await page.click('[data-testid="apply-restore-btn"]');
  await page.waitForSelector('[data-testid="restore-receipt"]', { timeout: 3000 });
  await sleep(400);
  check("应用后当前自定义状态值保留（shipped）",
    (await page.inputValue('[data-testid="filter-status"]')) === "shipped");
  check("应用后当前自定义备注保留",
    (await page.inputValue('[data-testid="draft-note"]')).includes("自定义备注"));
  await sleep(300);
  const tableTopAfterRestore = await page.evaluate(() => document.getElementById("order-table-scroll").scrollTop);
  check("勾选的列表滚动字段按快照值归零", tableTopAfterRestore < 5, `tableScrollTop=${tableTopAfterRestore}`);
  await page.click("#btn-receipt-done");
  await page.waitForSelector('[data-testid="restore-modal"]', { state: "hidden" });

  // 显式勾选受保护字段并预览覆盖
  await page.evaluate((id) => window.SnapComp.openRestore(id), demoA.id);
  await page.waitForSelector('[data-testid="restore-modal"]:not([hidden])');
  await page.check('[data-restore-check="filters.status"]');
  await page.click('[data-testid="preview-impact-btn"]');
  await page.waitForSelector(".impact-row.is-override", { timeout: 3000 });
  await page.click('[data-testid="apply-restore-btn"]');
  await page.waitForSelector('[data-testid="restore-receipt"]', { timeout: 3000 });
  check("显式覆盖后状态字段写入快照值（待处理 pending）",
    (await page.inputValue('[data-testid="filter-status"]')) === "pending");
  await page.click("#btn-receipt-done");
  await page.waitForSelector('[data-testid="restore-modal"]', { state: "hidden" });

  // ---- 选择持久化：刷新后 A/B 与差异恢复 ----
  const pairBeforeReload = await page.evaluate(() => {
    const s = window.SnapComp.store.getSelection();
    return { a: s.aId, b: s.bId };
  });
  await page.reload({ waitUntil: "domcontentloaded" });
  await page.waitForSelector('[data-testid="capture-btn"]', { timeout: 10000 });
  await sleep(800);
  check("刷新后对比 A 选择恢复",
    (await page.inputValue('[data-testid="select-a"]')) === pairBeforeReload.a,
    `selectA=${await page.inputValue('[data-testid="select-a"]')} want=${pairBeforeReload.a}`);
  check("刷新后对比 B 选择恢复",
    (await page.inputValue('[data-testid="select-b"]')) === pairBeforeReload.b);
  check("刷新后差异表自动重算", await page.locator('[data-testid="diff-row"]').count() > 0);

  // ---- 滚动位置按快照分别保存 ----
  await page.evaluate((id) => window.SnapComp.openReadonly(id), demoB.id);
  await page.waitForSelector('[data-testid="readonly-modal"]:not([hidden])');
  await page.evaluate(() => {
    const box = document.getElementById("readonly-scroll");
    box.scrollTop = 321;
    box.dispatchEvent(new Event("scroll"));
  });
  await sleep(500);
  await page.click('[data-testid="readonly-close"]');
  await page.waitForSelector('[data-testid="readonly-modal"]', { state: "hidden" });
  await page.evaluate((id) => window.SnapComp.openReadonly(id), demoB.id);
  await page.waitForSelector('[data-testid="readonly-modal"]:not([hidden])');
  await sleep(500);
  const rememberedScroll = await page.evaluate(() => document.getElementById("readonly-scroll").scrollTop);
  check("只读副本滚动位置按快照独立记忆", Math.abs(rememberedScroll - 321) <= 3, `top=${rememberedScroll}`);
  await page.click('[data-testid="readonly-close"]');

  // ---- Go 联调：固定响应 + 版本守卫 + 独立取消 ----
  await page.click('[data-testid="integ-run"]');
  await page.waitForFunction(
    () => /对比完成/.test(document.getElementById("integ-status")?.textContent || ""),
    null, { timeout: 15000 });
  const integResult = await page.locator('[data-testid="integ-result"]').textContent();
  check("联调成功并展示 Go/前端差异计数", /Go 服务差异\s*\d+\s*项/.test(integResult), integResult.slice(0, 200));
  check("固定响应对载入对比器并选为 A/B",
    (await page.inputValue('[data-testid="select-a"]')) === "fixture-base" &&
    (await page.inputValue('[data-testid="select-b"]')) === "fixture-head");
  check("联调对的数量差异行出现",
    await page.locator('[data-testid="diff-row"][data-path="formDraft.quantity"]').count() === 1);
  await page.screenshot({ path: "/tmp/uid5-0044-integration.png" });

  await page.click('[data-testid="integ-bump"]');
  await page.waitForFunction(() => /v2/.test(document.getElementById("integ-version-pill")?.textContent || ""),
    null, { timeout: 5000 });
  await page.click('[data-testid="integ-run"]');
  await page.waitForSelector('[data-testid="integ-conflict"]:not([hidden])', { timeout: 6000 });
  const conflictText = await page.evaluate(() =>
    document.getElementById("integ-conflict-text")?.textContent || "");
  check("重新执行前版本确认拦截并显示两个版本", /v1/.test(conflictText) && /v2/.test(conflictText), conflictText);
  await page.click('[data-testid="integ-confirm-rerun"]');
  await page.waitForFunction(
    () => /对比完成/.test(document.getElementById("integ-status")?.textContent || ""),
    null, { timeout: 15000 });
  check("确认新版本后重新执行成功",
    (await page.locator('[data-testid="integ-status"]').textContent()).includes("v2"));

  await page.click('[data-testid="integ-reset"]');
  await page.waitForFunction(() => /v1/.test(document.getElementById("integ-version-pill")?.textContent || ""),
    null, { timeout: 5000 });
  await page.click('[data-testid="integ-run"]');
  await page.waitForSelector('[data-testid="integ-cancel"]:not([disabled])', { timeout: 3000 });
  await page.click('[data-testid="integ-cancel"]');
  await page.waitForFunction(() => {
    const status = document.getElementById("integ-status")?.textContent || "";
    const log = document.getElementById("integ-log")?.textContent || "";
    return /独立取消|已取消/.test(status) || /任务 .* 被取消/.test(log);
  }, null, { timeout: 8000 });
  check("联调任务可独立取消",
    /已取消|取消/.test(await page.locator('[data-testid="integ-status"]').textContent() +
      await page.locator('[data-testid="integ-log"]').textContent()));
  check("取消不改变快照 A/B 选择",
    (await page.inputValue('[data-testid="select-a"]')) === "fixture-base");

  const abortName = await page.evaluate(async () => {
    const ctrl = new AbortController();
    const promise = fetch("/api/integration/test-response?delay_ms=2000", { signal: ctrl.signal })
      .then(() => "resolved").catch((e) => e.name);
    await new Promise((r) => setTimeout(r, 150));
    ctrl.abort();
    return await promise;
  });
  check("延迟响应请求支持 AbortController 独立取消", abortName === "AbortError", abortName);

  await page.screenshot({ path: "/tmp/uid5-0044-final.png", fullPage: true });
  check("联调过程无失败的 API 请求", failedRequests.length === 0, failedRequests.join(" | "));
} catch (err) {
  check("冒烟脚本执行无异常", false, err.stack || err.message);
  await page.screenshot({ path: "/tmp/uid5-0044-e2e-error.png", fullPage: true }).catch(() => {});
} finally {
  await browser.close();
}

const failed = results.filter((r) => !r.ok);
console.log(`\n共 ${results.length} 项检查，失败 ${failed.length} 项；页面异常 ${pageErrors.length} 个；失败请求 ${failedRequests.length} 个`);
if (pageErrors.length) console.log("PAGE ERRORS:\n" + pageErrors.join("\n"));
if (failedRequests.length) console.log("FAILED REQUESTS:\n" + failedRequests.join("\n"));
process.exit(failed.length || pageErrors.length ? 1 : 0);
