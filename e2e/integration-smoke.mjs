// 聚焦验证 Go 联调面板：固定响应重复一致、重新执行前版本确认、冲突后显式继续、
// 任务独立取消且不影响快照选择、延迟请求可 Abort。
// 运行：node e2e/integration-smoke.mjs（默认 http://127.0.0.1:18044）
import { createRequire } from "node:module";

const BASE = process.env.BASE_URL || "http://127.0.0.1:18044";
const CHROME = process.env.CHROME_PATH ||
  "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome";

// 测试服务器的版本是可变状态；每次跑前重置到初始 v1，保证断言确定。
await fetch(`${BASE}/api/integration/version/reset`, { method: "POST" }).catch(() => {});

let chromium;
try { ({ chromium } = await import("playwright-core")); } catch {
  const pwRequire = createRequire(process.env.PW_CORE_BASE || "/home/hj/tmp-diff-e2e/package.json");
  ({ chromium } = pwRequire("playwright-core"));
}

const results = [];
const check = (name, cond, extra = "") => {
  results.push({ name, ok: !!cond });
  console.log(`${cond ? "PASS" : "FAIL"}  ${name}${cond ? "" : `  -> ${String(extra).slice(0, 240)}`}`);
};
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const browser = await chromium.launch({
  headless: true, executablePath: CHROME,
  args: ["--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu"],
});
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
const pageErrors = [];
page.on("pageerror", (e) => pageErrors.push(e.message));

try {
  await page.goto(BASE, { waitUntil: "domcontentloaded" });
  await page.waitForSelector('[data-testid="integ-run"]', { timeout: 10000 });
  await sleep(500);

  const bannerDisplayOnLoad = await page.evaluate(
    () => getComputedStyle(document.getElementById("integ-conflict")).display);
  check("版本冲突横幅初始隐藏（hidden 生效）", bannerDisplayOnLoad === "none", bannerDisplayOnLoad);

  // 首次执行：固定响应 + 服务端差异 + 载入 A/B
  await page.click('[data-testid="integ-run"]');
  await page.waitForFunction(
    () => /对比完成/.test(document.getElementById("integ-status")?.textContent || ""),
    null, { timeout: 15000 });
  const resultText = await page.locator('[data-testid="integ-result"]').textContent();
  check("首次联调成功并显示计数", /Go 服务差异\s*9\s*项/.test(resultText), resultText);
  check("固定响应对选为 A/B",
    (await page.inputValue('[data-testid="select-a"]')) === "fixture-base" &&
    (await page.inputValue('[data-testid="select-b"]')) === "fixture-head");

  // 直接校验固定响应两次字节一致
  const hashes = await page.evaluate(async () => {
    const a = await (await fetch("/api/integration/test-response")).text();
    const b = await (await fetch("/api/integration/test-response")).text();
    return { same: a === b, len: a.length, kind: JSON.parse(a).kind };
  });
  check("浏览器内两次拉取固定响应完全一致", hashes.same && hashes.kind === "page-state-snapshot-test-response",
    JSON.stringify(hashes));

  // 版本变化后重新执行必须被拦截
  await page.click('[data-testid="integ-bump"]');
  await page.waitForFunction(() => /v2/.test(document.getElementById("integ-version-pill")?.textContent || ""));
  await page.click('[data-testid="integ-run"]');
  await page.waitForSelector('[data-testid="integ-conflict"]:not([hidden])', { timeout: 6000 });
  const conflictText = await page.evaluate(() =>
    document.getElementById("integ-conflict-text").textContent || "");
  check("冲突文案包含旧版本 v1 与当前 v2", /v1/.test(conflictText) && /v2/.test(conflictText), conflictText);
  const blockedStatus = await page.locator('[data-testid="integ-status"]').textContent();
  check("状态提示重新执行已阻止", /阻止/.test(blockedStatus), blockedStatus);

  // 显式确认后按新版本执行成功
  await page.click('[data-testid="integ-confirm-rerun"]');
  await page.waitForFunction(
    () => /对比完成/.test(document.getElementById("integ-status")?.textContent || "") &&
      /v2/.test(document.getElementById("integ-status")?.textContent || ""),
    null, { timeout: 15000 });
  check("确认后按 v2 重新执行成功", true);

  // 重置版本后发起任务并立即独立取消
  await page.click('[data-testid="integ-reset"]');
  await page.waitForFunction(() => /v1/.test(document.getElementById("integ-version-pill")?.textContent || ""));
  await page.click('[data-testid="integ-run"]');
  await page.waitForSelector('[data-testid="integ-cancel"]:not([disabled])', { timeout: 3000 });
  await page.click('[data-testid="integ-cancel"]');
  let canceled = false;
  for (let i = 0; i < 60; i++) {
    await sleep(150);
    const status = await page.locator('[data-testid="integ-status"]').textContent().catch(() => "");
    if (/独立取消|已取消/.test(status)) { canceled = true; break; }
  }
  check("联调任务被独立取消（状态收敛 canceled）", canceled);
  check("取消后快照 A/B 选择保持 fixture 对",
    (await page.inputValue('[data-testid="select-a"]')) === "fixture-base");

  // 延迟响应的 Abort 取消
  const abortName = await page.evaluate(async () => {
    const ctrl = new AbortController();
    const p = fetch("/api/integration/test-response?delay_ms=3000", { signal: ctrl.signal })
      .then(() => "resolved").catch((e) => e.name);
    await new Promise((r) => setTimeout(r, 150));
    ctrl.abort();
    return await p;
  });
  check("延迟测试响应支持 AbortController 取消", abortName === "AbortError", abortName);

  check("无页面未捕获异常", pageErrors.length === 0, pageErrors.join(" | "));
  await page.screenshot({ path: "/tmp/uid5-0044-integration-smoke.png", fullPage: true });
} catch (err) {
  check("聚焦脚本无异常", false, err.stack || err.message);
  await page.screenshot({ path: "/tmp/uid5-0044-integration-error.png", fullPage: true }).catch(() => {});
} finally {
  await browser.close();
}

const failed = results.filter((r) => !r.ok);
console.log(`\n联调冒烟：${results.length} 项，失败 ${failed.length} 项`);
process.exit(failed.length ? 1 : 0);
