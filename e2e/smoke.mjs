import { JSDOM } from 'jsdom';
import { readFileSync } from 'node:fs';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('..', import.meta.url));
const BASE = 'http://127.0.0.1:18097';

const server = spawn('go', ['run', '.'], {
  cwd: ROOT,
  env: { ...process.env, ADDR: '127.0.0.1:18097' },
  stdio: 'ignore',
});
await new Promise((r) => setTimeout(r, 2500));

const results = [];
function check(name, ok, extra = '') {
  results.push([name, ok, extra]);
  console.log(`${ok ? 'PASS' : 'FAIL'} ${name}${extra ? ' — ' + extra : ''}`);
}
const tick = (ms = 60) => new Promise((r) => setTimeout(r, ms));

try {
  const html = readFileSync(`${ROOT}/web/index.html`, 'utf8')
    .replace(/<script[^>]*><\/script>/g, '');
  const dom = new JSDOM(html, { url: BASE, runScripts: 'outside-only' });
  const { window } = dom;
  window.fetch = (url, opts) => fetch(new URL(url, BASE), opts);
  window.eval(readFileSync(`${ROOT}/web/probe.js`, 'utf8'));
  window.eval(readFileSync(`${ROOT}/web/app.js`, 'utf8'));
  const doc = window.document;
  const click = (el) => el.dispatchEvent(new window.MouseEvent('click', { bubbles: true, cancelable: true }));
  const eventsCount = async () => (await (await fetch(`${BASE}/api/events`)).json()).items.length;
  const diagsCount = async () => (await (await fetch(`${BASE}/api/diagnostics`)).json()).items.length;
  const field = (name) => doc.querySelector(`[data-field="${name}"]`);

  // 1. 打开面板并选择元素
  click(doc.getElementById('open-probe'));
  check('面板打开', !!doc.getElementById('probe-panel'));
  click(doc.querySelector('[data-probe="pick"]'));
  click(doc.getElementById('submit-order')); // 被选择器拦截，不触发业务
  await tick();
  check('选中元素展示属性', field('props').innerHTML.includes('data-business'));
  check('展示可访问名称', field('a11y').textContent.includes('提交订单'));
  check('展示事件监听', field('listeners').innerHTML.includes('click'));
  check('展示来源版本', field('target').innerHTML.includes('1.0.0'));
  check('选择动作不产生业务事件', (await eventsCount()) === 0);

  // 2. 改选组件容器（观察器跟随选中元素），验证状态变化记录 + 固定证据不被覆盖
  click(doc.querySelector('[data-probe="pick"]'));
  click(doc.getElementById('widget-card'));
  await tick();
  check('重新选择组件容器', field('target').innerHTML.includes('widget-card'));
  click(doc.getElementById('simulate-change'));
  await tick();
  check('记录最近状态变化', field('changes').innerHTML.includes('状态变化'));
  click(doc.querySelector('[data-pin]'));
  await tick();
  const pinnedBefore = field('pinned').textContent;
  check('固定证据展示', pinnedBefore.includes('状态变化 #1'));
  click(doc.getElementById('simulate-change'));
  await tick();
  check('新变化不覆盖固定证据', field('pinned').textContent === pinnedBefore
    && field('changes').innerHTML.includes('状态变化 #2'));
  check('固定后固定按钮禁用', !!doc.querySelector('[data-pin][disabled]'));

  // 3. 测试端点探测两轮：失败状态明确，每轮记录来源版本与错误点
  click(doc.querySelector('[data-probe="run-test"]'));
  await tick(150);
  click(doc.querySelector('[data-probe="run-test"]'));
  await tick(150);
  const roundsHtml = field('rounds').innerHTML;
  check('两轮探测均记录', roundsHtml.includes('#1') && roundsHtml.includes('#2'));
  check('每轮记录来源版本', (roundsHtml.match(/1\.0\.0/g) || []).length >= 2);
  check('每轮记录错误点', (roundsHtml.match(/PROBE_TEST_ENDPOINT_FAILURE/g) || []).length === 2);
  check('失败状态明确展示', roundsHtml.includes('failed') && roundsHtml.includes('503'));
  check('轮次写入诊断而非业务事件', (await diagsCount()) === 2);

  // 4. 面板操作不写入业务事件（目前业务事件只有 2 次 simulate-change）
  check('面板操作未写入业务事件', (await eventsCount()) === 2, `events=${await eventsCount()}`);

  // 5. 关闭清理全部探针；升级版本后重开读取当前版本
  click(doc.querySelector('[data-probe="close"]'));
  check('关闭后面板移除', !doc.getElementById('probe-panel'));
  check('关闭后高亮层移除', !doc.getElementById('probe-highlight'));
  click(doc.getElementById('upgrade-component'));
  click(doc.getElementById('simulate-change')); // 无观察器，不应报错
  await tick();
  click(doc.getElementById('open-probe'));
  click(doc.querySelector('[data-probe="pick"]'));
  click(doc.getElementById('widget-status'));
  await tick();
  check('重开使用当前组件版本', field('target').innerHTML.includes('1.0.1'));
  check('重开后旧证据已清理', field('pinned').textContent.includes('尚未固定'));
  check('业务事件仅含真实业务操作', (await eventsCount()) === 4, `events=${await eventsCount()}`);
} finally {
  server.kill();
}

const failed = results.filter(([, ok]) => !ok);
console.log(`\n${results.length - failed.length}/${results.length} 通过`);
process.exit(failed.length ? 1 : 0);
