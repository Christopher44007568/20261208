// 演示页业务脚本：模拟真实业务交互，并把业务事件上报到 /api/events。
// 注意：组件状态探测面板的操作不写入业务事件（见下方 closest 判断），
// 探测面板自身也只向 /api/diagnostics 写诊断信息。
(function () {
  'use strict';

  function postBusinessEvent(name, detail) {
    fetch('/api/events', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ event: name, detail: detail || null, at: new Date().toISOString() }),
    }).catch(function () { /* 演示环境忽略上报失败 */ });
  }

  // 全局业务事件采集：面板内部点击直接跳过，保证面板操作不被记录成业务事件。
  document.addEventListener('click', function (e) {
    if (e.target.closest('[data-probe-panel]')) return;
    var el = e.target.closest('[data-business]');
    if (el) postBusinessEvent(el.dataset.business, { component: el.closest('[data-component]')?.dataset.component || null });
  });

  var widget = document.getElementById('widget-card');
  var statusOut = document.getElementById('widget-status');
  var versionOut = document.getElementById('widget-version');
  var changeCount = 0;

  document.getElementById('submit-order').addEventListener('click', function () {
    statusOut.textContent = '订单已提交（' + new Date().toLocaleTimeString() + '）';
    widget.dataset.state = 'submitted';
  });

  document.getElementById('simulate-change').addEventListener('click', function () {
    changeCount += 1;
    statusOut.textContent = '状态变化 #' + changeCount;
    widget.dataset.state = 'changed-' + changeCount;
  });

  document.getElementById('upgrade-component').addEventListener('click', function () {
    var parts = widget.dataset.version.split('.').map(Number);
    parts[2] += 1;
    widget.dataset.version = parts.join('.');
    versionOut.textContent = 'v' + widget.dataset.version;
    statusOut.textContent = '组件已升级到 v' + widget.dataset.version;
  });

  document.getElementById('search-btn').addEventListener('click', function () {
    var input = document.getElementById('search-input');
    input.dataset.lastQuery = input.value;
  });
})();
