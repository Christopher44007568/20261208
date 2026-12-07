import { chromium } from "/tmp/pw/node_modules/playwright/index.mjs";

const base = process.env.BASE_URL || "http://localhost:19091";

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1440, height: 900 } });
const errors = [];
page.on("pageerror", (e) => errors.push(String(e)));
page.on("console", (m) => {
  // The cancelled-flow 409 is an expected, handled response.
  if (m.type() === "error" && !m.text().includes("409")) errors.push(m.text());
});

const assert = (cond, msg) => {
  if (!cond) throw new Error("断言失败: " + msg);
};

await page.goto(base, { waitUntil: "networkidle" });
await page.waitForSelector("#grid-body tr");

// 1. 固定列：名称列 sticky left，备注列 sticky right。
const leftPinned = await page.locator("th.pin-left").first().evaluate((el) =>
  getComputedStyle(el).position
);
const rightPinned = await page.locator("th.pin-right").first().evaluate((el) =>
  getComputedStyle(el).position
);
assert(leftPinned === "sticky", "左固定列 position=" + leftPinned);
assert(rightPinned === "sticky", "右固定列 position=" + rightPinned);
console.log("✓ 左右固定列均为 sticky 定位");

// 2. 层级缩进与折叠箭头存在。
assert(await page.locator(".twisty").count() >= 2, "缺少折叠箭头");

// 3. 勾选深层子项，折叠其父节点，选择状态必须保留。
const rowById = (id) => page.locator(`tr[data-id="${id}"]`);
await rowById("r1-1-1").locator('input[type="checkbox"]').check();
await page.waitForTimeout(200);
await rowById("r1-1-2").locator('input[type="checkbox"]').check();
await page.waitForTimeout(200);

const parentTwisty = rowById("r1-1").locator(".twisty");
await parentTwisty.click(); // 折叠
assert(await rowById("r1-1-1").isHidden(), "折叠后子行未隐藏");

// 重新展开，复选框仍勾选（状态来自服务端，未被折叠清除）。
await parentTwisty.click();
assert(await rowById("r1-1-1").locator('input[type="checkbox"]').isChecked(),
  "折叠后选择丢失");
assert(await rowById("r1-1-2").locator('input[type="checkbox"]').isChecked(),
  "折叠后选择丢失");
console.log("✓ 折叠父节点后子项选择保留");

// 4. 筛选隐藏节点：r1 聚合合计不受筛选影响。
const aggBefore = await rowById("r1").locator(".agg-total").textContent();
await page.fill("#filter-input", "北京");
assert(await rowById("r1").isHidden(), "筛选未隐藏不匹配行");
const aggAfter = await rowById("r1").locator(".agg-total").textContent();
assert(aggBefore === aggAfter, `筛选改变了聚合: ${aggBefore} -> ${aggAfter}`);
await page.fill("#filter-input", "");
console.log("✓ 筛选隐藏节点仍参与聚合（%s）", aggAfter.trim());

// 5. 拖拽跨层移动 r1-2 到 r2。
await rowById("r1-2").hover();
await page.mouse.down();
await rowById("r2").hover();
await page.mouse.up();
await page.waitForFunction(() =>
  document.querySelector('tr[data-id="r1-2"] .node-path').textContent.startsWith("r2/")
);
const newPath = await rowById("r1-2").locator(".node-path").textContent();
assert(newPath.startsWith("r2/"), "移动后路径未更新: " + newPath);
console.log("✓ 拖拽跨层移动成功，新路径", newPath);

// 6. 批量编辑部分失败：仅失败项保留在侧栏。
await rowById("r1-1-1").locator('input[type="checkbox"]').check();
await page.waitForTimeout(200);
await rowById("r1-1-2").locator('input[type="checkbox"]').check();
await page.waitForTimeout(200);
await page.click("#btn-batch");
await page.waitForSelector("#panel:not(.hidden)");
await page.fill('#panel-body input[data-ref-for="r1-1-2"]', "ghost");
await page.click("#panel-submit");
await page.waitForSelector("#panel .target-item.failed");
const failText = await page.locator("#panel .fail-reason").first().textContent();
assert(failText.includes("ghost"), "失败原因未展示: " + failText);
const keptTargets = await page.locator("#panel .target-item").count();
assert(keptTargets === 1, "应仅保留 1 个失败项，实际 " + keptTargets);
console.log("✓ 批量编辑失败仅保留失败项:", failText);
await page.click("#panel-close");

// 7. 跳过必须填写原因。
await page.click("#btn-skip");
await page.waitForSelector("#reason-dialog[open]");
await page.click("#reason-confirm");
assert(await page.locator("#banner.error").isVisible(), "空原因未报错");
await page.fill("#reason-text", "缺少凭证，跳过该对象");
await page.click("#reason-confirm");
await page.waitForFunction(() =>
  !document.querySelector("#reason-dialog").open
);
const skipTag = await rowById("r1-1-2").locator(".skip-tag").textContent();
assert(skipTag.includes("缺少凭证"), "跳过标记缺失");
console.log("✓ 跳过原因已记录:", skipTag.trim());

// 8. 取消流程后操作被拒绝并显示错误横幅。
await page.click("#btn-cancel");
await rowById("r1-1").hover();
await page.mouse.down();
await rowById("r2").hover();
await page.mouse.up();
await page.waitForSelector("#banner.error");
const cancelMsg = await page.locator("#banner.error").textContent();
assert(cancelMsg.includes("cancelled") || cancelMsg.includes("取消"),
  "取消后未拦截: " + cancelMsg);
console.log("✓ 取消流程后移动被服务端拒绝");

// 9. 撤销恢复原层级。
await page.click("#btn-resume");
for (let i = 0; i < 8; i++) {
  const path = await page.locator('tr[data-id="r1-2"] .node-path').textContent();
  if (path.startsWith("r1/")) break;
  await page.click("#btn-undo");
  await page.waitForTimeout(150);
}
await page.waitForFunction(() =>
  document.querySelector('tr[data-id="r1-2"] .node-path').textContent.startsWith("r1/")
);
console.log("✓ 撤销恢复原层级");

assert(errors.length === 0, "页面错误: " + errors.join(" | "));
console.log("\n全部 UI 测试通过，无控制台错误。");
await browser.close();
