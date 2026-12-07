// 组件状态探测面板。
// 原则：
//  - 组件探针只记录诊断信息（POST /api/diagnostics），绝不写入业务事件（/api/events）。
//  - 面板自身操作不触发业务事件（业务采集端会跳过 [data-probe-panel] 内部点击）。
//  - 关闭面板时清理全部探针（MutationObserver、选择器、高亮层、面板 DOM 与全部状态）。
//  - 重新打开时从元素实时属性读取当前组件版本，不沿用旧快照。
(function () {
  'use strict';

  // ---- 事件监听注册追踪 ----
  // 页面级钩子，需在业务脚本之前加载（index.html 中 probe.js 先于 app.js）。
  // 面板内部元素的监听器不登记，避免面板自身行为混入组件诊断信息。
  var listenerRegistry = new WeakMap();
  var originalAdd = EventTarget.prototype.addEventListener;
  var originalRemove = EventTarget.prototype.removeEventListener;

  EventTarget.prototype.addEventListener = function (type, listener, options) {
    if (this instanceof Element && !this.closest('[data-probe-panel]')) {
      var entries = listenerRegistry.get(this);
      if (!entries) {
        entries = [];
        listenerRegistry.set(this, entries);
      }
      entries.push({
        type: type,
        name: (listener && listener.name) || 'anonymous',
        capture: Boolean(typeof options === 'object' ? options && options.capture : options),
        removed: false,
      });
    }
    return originalAdd.call(this, type, listener, options);
  };

  EventTarget.prototype.removeEventListener = function (type, listener, options) {
    var entries = this instanceof Element && listenerRegistry.get(this);
    if (entries) {
      var capture = Boolean(typeof options === 'object' ? options && options.capture : options);
      for (var i = entries.length - 1; i >= 0; i--) {
        if (!entries[i].removed && entries[i].type === type && entries[i].capture === capture) {
          entries[i].removed = true;
          break;
        }
      }
    }
    return originalRemove.call(this, type, listener, options);
  };

  // ---- 面板状态（关闭时整体重置）----
  var state = null;

  function freshState() {
    return {
      panelEl: null,
      highlightEl: null,
      selected: null,
      observer: null,
      picking: false,
      changes: [],   // 最近状态变化（最多保留 20 条）
      pinned: null,  // 已固定的状态变化证据，固定后不被新变化覆盖
      rounds: [],    // 探测轮次记录：每轮记下来源版本与错误点
    };
  }

  var MAX_CHANGES = 20;

  // ---- 打开 / 关闭 ----

  function openPanel() {
    if (state) return;
    state = freshState();
    buildPanelDom();
    buildHighlight();
    document.addEventListener('mouseover', onPickHover, true);
    document.addEventListener('click', onPickClick, true);
  }

  function closePanel() {
    if (!state) return;
    // 清理全部探针：观察器、选择器监听、高亮层、面板 DOM。
    if (state.observer) state.observer.disconnect();
    document.removeEventListener('mouseover', onPickHover, true);
    document.removeEventListener('click', onPickClick, true);
    if (state.highlightEl) state.highlightEl.remove();
    if (state.panelEl) state.panelEl.remove();
    state = null; // 全部状态（含固定证据、轮次展示）随探针一并清理
  }

  function buildPanelDom() {
    var panel = document.createElement('div');
    panel.id = 'probe-panel';
    panel.setAttribute('data-probe-panel', '');
    panel.innerHTML =
      '<header><span>组件状态探测面板</span>' +
      '<button type="button" class="danger" data-probe="close">关闭</button></header>' +
      '<div class="probe-body">' +
      '  <div class="toolbar">' +
      '    <button type="button" class="secondary" data-probe="pick">选择页面元素</button>' +
      '    <button type="button" class="secondary" data-probe="run-test">执行测试端点探测</button>' +
      '  </div>' +
      '  <section data-region="target"><h3>目标组件</h3><div data-field="target">未选择元素</div></section>' +
      '  <section data-region="props"><h3>属性</h3><div data-field="props">—</div></section>' +
      '  <section data-region="a11y"><h3>可访问名称</h3><div data-field="a11y">—</div></section>' +
      '  <section data-region="listeners"><h3>事件监听</h3><div data-field="listeners">—</div></section>' +
      '  <section data-region="changes"><h3>最近状态变化</h3><div data-field="changes">—</div></section>' +
      '  <section data-region="pinned"><h3>已固定证据</h3><div data-field="pinned">尚未固定状态变化</div></section>' +
      '  <section data-region="rounds"><h3>探测轮次（来源版本 / 错误点）</h3><div data-field="rounds">—</div></section>' +
      '</div>';
    document.body.appendChild(panel);
    state.panelEl = panel;

    panel.querySelector('[data-probe="close"]').addEventListener('click', closePanel);
    panel.querySelector('[data-probe="pick"]').addEventListener('click', function () {
      state.picking = true;
      setField('target', '请点击页面中的元素（面板除外）…');
    });
    panel.querySelector('[data-probe="run-test"]').addEventListener('click', runTestRound);
  }

  function buildHighlight() {
    var el = document.createElement('div');
    el.id = 'probe-highlight';
    document.body.appendChild(el);
    state.highlightEl = el;
  }

  function setField(name, html) {
    var node = state.panelEl.querySelector('[data-field="' + name + '"]');
    if (node) node.innerHTML = html;
  }

  function escapeHtml(text) {
    return String(text).replace(/[&<>"']/g, function (ch) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch];
    });
  }

  // ---- 元素选择器（探针，关闭时随面板移除）----

  function isInsidePanel(el) {
    return el instanceof Element && Boolean(el.closest('[data-probe-panel]'));
  }

  function onPickHover(e) {
    if (!state || !state.picking || isInsidePanel(e.target)) return;
    var rect = e.target.getBoundingClientRect();
    var hl = state.highlightEl;
    hl.style.display = 'block';
    hl.style.left = rect.left + 'px';
    hl.style.top = rect.top + 'px';
    hl.style.width = rect.width + 'px';
    hl.style.height = rect.height + 'px';
  }

  function onPickClick(e) {
    if (!state || !state.picking || isInsidePanel(e.target)) return;
    // 阻止选择动作触发业务处理器，避免探测操作被记录成业务事件。
    e.preventDefault();
    e.stopPropagation();
    state.picking = false;
    state.highlightEl.style.display = 'none';
    selectElement(e.target);
  }

  // ---- 元素检查：属性 / 可访问名称 / 事件监听 ----

  function selectElement(el) {
    state.selected = el;
    renderTarget();
    renderProps();
    renderA11yName();
    renderListeners();
    state.changes = [];
    setField('changes', '—');
    startObserver(el);
  }

  function currentVersion() {
    var host = state.selected && state.selected.closest('[data-component]');
    return (host && host.dataset.version) || 'unknown';
  }

  function renderTarget() {
    var el = state.selected;
    var host = el.closest('[data-component]');
    setField('target',
      '<div>元素：<code>&lt;' + escapeHtml(el.tagName.toLowerCase()) + '&gt;</code>' +
      (el.id ? ' #' + escapeHtml(el.id) : '') + '</div>' +
      '<div>所属组件：<code>' + escapeHtml(host ? host.dataset.component : '(无)') + '</code></div>' +
      '<div>当前来源版本：<code>' + escapeHtml(currentVersion()) + '</code></div>');
  }

  function renderProps() {
    var el = state.selected;
    var rows = '';
    for (var i = 0; i < el.attributes.length; i++) {
      var attr = el.attributes[i];
      rows += '<tr><td>' + escapeHtml(attr.name) + '</td><td>' + escapeHtml(attr.value) + '</td></tr>';
    }
    setField('props', rows ? '<table><tr><th>属性</th><th>值</th></tr>' + rows + '</table>' : '(无属性)');
  }

  function computeAccessibleName(el) {
    if (el.getAttribute('aria-label')) {
      return { name: el.getAttribute('aria-label'), source: 'aria-label' };
    }
    var labelledby = el.getAttribute('aria-labelledby');
    if (labelledby) {
      var text = labelledby.trim().split(/\s+/).map(function (id) {
        var ref = document.getElementById(id);
        return ref ? ref.textContent.trim() : '';
      }).filter(Boolean).join(' ');
      if (text) return { name: text, source: 'aria-labelledby' };
    }
    if (el.getAttribute('alt')) return { name: el.getAttribute('alt'), source: 'alt' };
    if (el.labels && el.labels.length) {
      return { name: el.labels[0].textContent.trim(), source: 'label' };
    }
    if (el.getAttribute('title')) return { name: el.getAttribute('title'), source: 'title' };
    var own = el.textContent && el.textContent.trim();
    if (own && own.length <= 120) return { name: own, source: '文本内容' };
    return { name: '(无可访问名称)', source: '无' };
  }

  function renderA11yName() {
    var result = computeAccessibleName(state.selected);
    setField('a11y',
      '<div>名称：<strong>' + escapeHtml(result.name) + '</strong></div>' +
      '<div>计算来源：<code>' + escapeHtml(result.source) + '</code></div>');
  }

  function renderListeners() {
    var entries = listenerRegistry.get(state.selected) || [];
    if (!entries.length) {
      setField('listeners', '(未捕获到监听器注册)');
      return;
    }
    var rows = entries.map(function (entry) {
      return '<tr><td>' + escapeHtml(entry.type) + '</td><td>' + escapeHtml(entry.name) + '</td>' +
        '<td>' + (entry.capture ? '捕获' : '冒泡') + '</td>' +
        '<td>' + (entry.removed ? '已移除' : '生效中') + '</td></tr>';
    }).join('');
    setField('listeners',
      '<table><tr><th>事件</th><th>监听器</th><th>阶段</th><th>状态</th></tr>' + rows + '</table>');
  }

  // ---- 最近状态变化（MutationObserver 探针）----

  function startObserver(el) {
    if (state.observer) state.observer.disconnect();
    state.observer = new MutationObserver(function (mutations) {
      mutations.forEach(function (m) { recordChange(m); });
      renderChanges();
    });
    state.observer.observe(el, {
      attributes: true,
      attributeOldValue: true,
      childList: true,
      characterData: true,
      characterDataOldValue: true,
      subtree: true,
    });
  }

  function describeTarget(node) {
    if (node instanceof Element) {
      return '<' + node.tagName.toLowerCase() + (node.id ? '#' + node.id : '') + '>';
    }
    return '(文本节点)';
  }

  function recordChange(m) {
    var change = {
      at: new Date().toISOString(),
      version: currentVersion(),
      target: describeTarget(m.target),
    };
    if (m.type === 'attributes') {
      change.kind = '属性变化';
      change.detail = m.attributeName + ': "' + (m.oldValue == null ? '' : m.oldValue) + '" → "' +
        (m.target.getAttribute(m.attributeName) || '') + '"';
    } else if (m.type === 'characterData') {
      change.kind = '文本变化';
      change.detail = '"' + (m.oldValue || '') + '" → "' + (m.target.data || '') + '"';
    } else {
      change.kind = '结构变化';
      var added = [];
      m.addedNodes.forEach(function (n) { added.push((n.textContent || n.nodeName || '').trim()); });
      change.detail = '新增 ' + m.addedNodes.length + ' 个节点（' +
        added.filter(Boolean).join(', ').slice(0, 80) + '），移除 ' + m.removedNodes.length + ' 个节点';
    }
    state.changes.unshift(change);
    if (state.changes.length > MAX_CHANGES) state.changes.pop();
    // 注意：已固定证据 state.pinned 在此不被触碰，新变化不会覆盖证据。
  }

  function renderChanges() {
    if (!state.changes.length) {
      setField('changes', '—');
      return;
    }
    var rows = state.changes.map(function (c, i) {
      return '<tr><td>' + escapeHtml(c.at.slice(11, 19)) + '</td><td>' + escapeHtml(c.kind) + '</td>' +
        '<td>' + escapeHtml(c.target) + '</td><td>' + escapeHtml(c.detail) + '</td>' +
        '<td><button type="button" class="secondary" data-pin="' + i + '"' +
        (state.pinned ? ' disabled' : '') + '>固定</button></td></tr>';
    }).join('');
    setField('changes',
      '<table><tr><th>时间</th><th>类型</th><th>目标</th><th>变化</th><th></th></tr>' + rows + '</table>');
    state.panelEl.querySelectorAll('[data-pin]').forEach(function (btn) {
      btn.addEventListener('click', function () { pinChange(Number(btn.dataset.pin)); });
    });
  }

  // ---- 固定状态变化证据 ----
  // 固定时做深拷贝快照；此后新状态变化只进入“最近状态变化”，不覆盖该证据。

  function pinChange(index) {
    if (state.pinned) return; // 已有固定证据，拒绝覆盖
    var source = state.changes[index];
    if (!source) return;
    state.pinned = {
      change: JSON.parse(JSON.stringify(source)),
      pinnedAt: new Date().toISOString(),
      sourceVersion: currentVersion(),
      elementSnapshot: state.selected.outerHTML.slice(0, 500),
    };
    renderPinned();
    renderChanges();
  }

  function renderPinned() {
    var p = state.pinned;
    if (!p) {
      setField('pinned', '尚未固定状态变化');
      return;
    }
    setField('pinned',
      '<div class="pinned-box">' +
      '<div>固定时间：' + escapeHtml(p.pinnedAt) + '</div>' +
      '<div>来源版本：<code>' + escapeHtml(p.sourceVersion) + '</code></div>' +
      '<div>变化类型：' + escapeHtml(p.change.kind) + '（' + escapeHtml(p.change.target) + '）</div>' +
      '<div>证据内容：' + escapeHtml(p.change.detail) + '</div>' +
      '<div>元素快照：<code>' + escapeHtml(p.elementSnapshot) + '</code></div>' +
      '<div><button type="button" class="secondary" data-probe="unpin">解除固定</button></div>' +
      '</div>');
    state.panelEl.querySelector('[data-probe="unpin"]').addEventListener('click', function () {
      state.pinned = null;
      renderPinned();
      renderChanges();
    });
  }

  // ---- 测试端点探测轮次 ----
  // 每轮都记录来源版本与错误点；同类动作重复执行时逐轮追加，互不覆盖。
  // 轮次属于诊断信息，只上报 /api/diagnostics，不写入业务事件。

  function runTestRound() {
    var el = state.selected;
    var host = el && el.closest('[data-component]');
    var component = host ? host.dataset.component : '(未选择组件)';
    var sourceVersion = currentVersion();
    var seq = state.rounds.length + 1;

    var url = '/api/test-endpoint?component=' + encodeURIComponent(component) +
      '&version=' + encodeURIComponent(sourceVersion);

    fetch(url)
      .then(function (res) {
        return res.json().then(function (body) {
          return {
            httpStatus: res.status,
            bodyStatus: body.status || 'unknown',
            errorPoint: res.ok ? null : (body.code || 'HTTP_' + res.status) + ' @ ' + (body.endpoint || '/api/test-endpoint'),
            message: body.message || '',
          };
        });
      })
      .catch(function (err) {
        return { httpStatus: 0, bodyStatus: 'unreachable', errorPoint: 'fetch: ' + err.message, message: '' };
      })
      .then(function (result) {
        var round = {
          seq: seq,
          action: 'test-endpoint',
          component: component,
          sourceVersion: sourceVersion,
          httpStatus: result.httpStatus,
          status: result.bodyStatus,
          errorPoint: result.errorPoint || '(无错误)',
          at: new Date().toISOString(),
        };
        state.rounds.push(round);
        renderRounds();
        postDiagnostic(round);
      });
  }

  function renderRounds() {
    if (!state.rounds.length) {
      setField('rounds', '—');
      return;
    }
    var rows = state.rounds.map(function (r) {
      return '<tr><td>#' + r.seq + '</td><td>' + escapeHtml(r.component) + '</td>' +
        '<td><code>' + escapeHtml(r.sourceVersion) + '</code></td>' +
        '<td><span class="status-failed">' + escapeHtml(r.status) + ' (HTTP ' + r.httpStatus + ')</span></td>' +
        '<td>' + escapeHtml(r.errorPoint) + '</td></tr>';
    }).join('');
    setField('rounds',
      '<table><tr><th>轮次</th><th>组件</th><th>来源版本</th><th>状态</th><th>错误点</th></tr>' +
      rows + '</table>');
  }

  function postDiagnostic(round) {
    fetch('/api/diagnostics', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        kind: 'component-state-probe',
        round: round,
        pinnedEvidence: state.pinned ? state.pinned.change : null,
      }),
    }).catch(function () { /* 诊断上报失败不影响面板使用 */ });
  }

  document.getElementById('open-probe').addEventListener('click', openPanel);
})();
