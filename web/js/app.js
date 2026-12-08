/*
 * View layer. It only renders Matrix snapshots and forwards user intents;
 * all classification and lifecycle rules live in matrix.js / capabilities.js.
 */
(function () {
  'use strict';

  const STATUS_LABEL = {
    supported: 'API 存在 · 可用',
    'permission-denied': '权限拒绝（API 仍存在）',
    'insecure-context': '安全上下文不足',
    unsupported: 'API 不存在',
  };

  // Per-capability simulation choices. Every option only updates this entry.
  const SIM_OPTIONS = {
    popover: [
      ['', '真实检测'],
      ['popover:false', '模拟：移除 Popover API'],
    ],
    clipboard: [
      ['', '真实检测'],
      ['deny:clipboard-read', '模拟：拒绝剪切板权限'],
      ['secure:false', '模拟：非安全上下文'],
      ['clipboard:false', '模拟：移除 Clipboard API'],
    ],
    orientation: [
      ['', '真实检测'],
      ['deny:orientation', '模拟：拒绝方向权限'],
      ['orientation:false', '模拟：移除 Orientation API'],
    ],
    fullscreen: [
      ['', '真实检测'],
      ['deny:fullscreen', '模拟：拒绝全屏权限'],
      ['fullscreen:false', '模拟：移除 Fullscreen API'],
    ],
    observers: [
      ['', '真实检测'],
      ['observers:false', '模拟：移除全部 Observer'],
    ],
  };

  const matrix = window.Matrix.create({});
  const tbody = document.getElementById('matrix-body');
  const auditList = document.getElementById('audit-list');
  const proxyOutput = document.getElementById('proxy-output');

  function patchFor(token) {
    if (!token) {
      return { reset: true };
    }
    const [kind, value] = token.split(':');
    if (kind === 'deny') {
      return { deniedPermissions: [value] };
    }
    if (kind === 'secure') {
      return { secure: false };
    }
    const patch = {};
    patch[kind] = false;
    return patch;
  }

  function renderMatrix(view) {
    tbody.innerHTML = '';
    view.forEach(function (entry) {
      const tr = document.createElement('tr');

      const nameTd = document.createElement('td');
      nameTd.textContent = entry.label;

      const statusTd = document.createElement('td');
      const badge = document.createElement('span');
      badge.className = 'badge ' + (entry.result ? entry.result.status : entry.phase);
      badge.textContent = entry.result
        ? STATUS_LABEL[entry.result.status] || entry.result.status
        : entry.phase === 'unloaded'
          ? '来源对象已移除'
          : '检测中…';
      statusTd.appendChild(badge);

      const detailTd = document.createElement('td');
      detailTd.textContent = entry.result ? entry.result.detail : '—';

      const fallbackTd = document.createElement('td');
      fallbackTd.className = 'fallback';
      fallbackTd.textContent = entry.fallback;

      const simTd = document.createElement('td');
      const select = document.createElement('select');
      SIM_OPTIONS[entry.id].forEach(function ([value, label]) {
        const option = document.createElement('option');
        option.value = value;
        option.textContent = label;
        select.appendChild(option);
      });
      select.addEventListener('change', function () {
        const patch = patchFor(select.value);
        if (patch.reset) {
          matrix.resetSimulation(entry.id);
        } else {
          matrix.simulate(entry.id, patch);
        }
      });
      simTd.appendChild(select);

      const sourceTd = document.createElement('td');
      const controls = document.createElement('div');
      controls.className = 'source-controls';
      const unloadBtn = document.createElement('button');
      unloadBtn.textContent = entry.mounted ? '移除来源对象' : '已卸载';
      unloadBtn.disabled = !entry.mounted;
      unloadBtn.addEventListener('click', function () {
        matrix.unload(entry.id);
      });
      const remountBtn = document.createElement('button');
      remountBtn.textContent = '重新挂载并检测';
      remountBtn.addEventListener('click', function () {
        matrix.remount(entry.id);
      });
      controls.appendChild(unloadBtn);
      controls.appendChild(remountBtn);
      sourceTd.appendChild(controls);

      tr.append(nameTd, statusTd, detailTd, fallbackTd, simTd, sourceTd);
      tbody.appendChild(tr);
    });
  }

  function renderAudit() {
    const entries = matrix.audit.all().slice().reverse();
    auditList.innerHTML = '';
    if (entries.length === 0) {
      const li = document.createElement('li');
      li.className = 'hint';
      li.textContent = '暂无审计记录。';
      auditList.appendChild(li);
      return;
    }
    entries.forEach(function (entry) {
      const li = document.createElement('li');
      const time = document.createElement('span');
      time.className = 'audit-time';
      time.textContent = entry.at;
      const reason = document.createElement('span');
      reason.className = 'audit-reason ' + entry.reason;
      reason.textContent = '[' + entry.reason + ']';
      const body = document.createElement('span');
      body.textContent =
        entry.capability + ' · ' + entry.status + (entry.detail ? ' · ' + entry.detail : '');
      li.append(time, reason, body);
      auditList.appendChild(li);
    });
  }

  function showSecureContext() {
    const pill = document.getElementById('secure-context');
    const secure = window.isSecureContext !== false;
    pill.textContent = secure ? '当前为安全上下文 (HTTPS/localhost)' : '当前为非安全上下文';
    pill.className = 'pill ' + (secure ? 'secure' : 'insecure');
  }

  // Tabs: switching back to the matrix view re-runs detection from scratch,
  // so an old permission failure is never carried over as "missing".
  document.querySelectorAll('.tab').forEach(function (tab) {
    tab.addEventListener('click', function () {
      document.querySelectorAll('.tab').forEach(function (t) {
        t.classList.remove('active');
      });
      document.querySelectorAll('.view').forEach(function (v) {
        v.classList.remove('active');
      });
      tab.classList.add('active');
      const viewName = tab.getAttribute('data-view');
      document.getElementById('view-' + viewName).classList.add('active');
      if (viewName === 'matrix') {
        matrix.detectAll();
      } else if (viewName === 'audit') {
        renderAudit();
      }
    });
  });

  document.getElementById('redetect').addEventListener('click', function () {
    matrix.detectAll();
  });

  document.getElementById('clear-audit').addEventListener('click', function () {
    matrix.audit.clear();
    renderAudit();
  });

  document.getElementById('proxy-single').addEventListener('click', function () {
    window.ProxyClient.probe(undefined, 'single').then(function (resp) {
      proxyOutput.textContent = JSON.stringify(resp, null, 2);
    }).catch(function (err) {
      proxyOutput.textContent = '代理请求失败：' + err.message;
    });
  });

  document.getElementById('proxy-concurrent').addEventListener('click', function () {
    window.ProxyClient.concurrentCheck(undefined, 8).then(function (report) {
      proxyOutput.textContent = JSON.stringify(report, null, 2);
    }).catch(function (err) {
      proxyOutput.textContent = '并发请求失败：' + err.message;
    });
  });

  matrix.subscribe(renderMatrix);
  matrix.audit.subscribe(renderAudit);
  showSecureContext();
})();
