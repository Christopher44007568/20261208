// Editor orchestration: transactions, validation feedback, drag, collapse.
(function () {
  'use strict';

  const $ = id => document.getElementById(id);

  function toast(msg, kind) {
    const box = $('toast');
    box.textContent = msg;
    box.className = 'toast ' + (kind || '');
    clearTimeout(box._timer);
    box._timer = setTimeout(() => box.classList.add('hidden'), 3200);
  }

  async function refresh() {
    try {
      window.state.graph = await window.API.graph();
      const d = await window.API.diagnostics();
      window.state.diagnostics = d.diagnostics || [];
      window.state.canUndo = (window.state.graph && true);
      drawAll();
      renderDiagnostics();
      renderRules();
    } catch (err) {
      toast('加载图数据失败: ' + err.message, 'error');
    }
  }

  function drawAll() {
    window.Render.draw(handlers);
  }

  // ----- Transactions -------------------------------------------------

  async function commit(ops, successMsg) {
    let resp;
    try {
      resp = await window.API.transaction(ops);
    } catch (err) {
      // Structural failure: whole batch rejected, graph untouched.
      resp = err.payload || {};
      toast('事务失败已回滚: ' + err.message, 'error');
    }
    window.state.lastDiffs = resp.diffs || [];
    renderDiffs(resp);
    await refresh();
    if (resp.committed) {
      toast(successMsg || ('事务 ' + resp.txId + ' 已提交，可单事务撤销'), 'success');
    }
    return resp;
  }

  async function addEdgeNow(from, to) {
    const kind = $('edge-kind').value;
    const edge = {
      id: window.nextId('e'), from, to, kind,
      label: kind === 'mutex' ? '互斥' : kind === 'fallback' ? '回退' : '顺序',
    };
    const resp = await commit(
      [{ type: 'add_edge', edge }],
      '连线已添加，即时校验完成'
    );
    if (!resp.committed) return false;
    const errors = (resp.diagnostics || []).filter(x => x.severity === 'error');
    if (errors.length) {
      toast('连线已保存，但检测到 ' + errors.length + ' 个错误级冲突，见右侧面板', 'error');
    }
    return true;
  }

  // ----- Node click: two-step connect / batch picking ---------------

  const handlers = {
    nodeClick(id) {
      window.state.selectedNode = id;
      if (window.state.batchMode) {
        if (!window.state.pickBuffer.includes(id)) {
          window.state.pickBuffer.push(id);
          if (window.state.pickBuffer.length === 2) {
            const [from, to] = window.state.pickBuffer;
            const kind = $('edge-kind').value;
            window.state.pendingBatch.push({
              id: window.nextId('e'), from, to, kind,
              label: kind,
            });
            window.state.pickBuffer = [];
            renderBatchRows();
          }
        }
        drawAll();
        return;
      }
      window.state.pickBuffer.push(id);
      if (window.state.pickBuffer.length === 2) {
        const [from, to] = window.state.pickBuffer;
        window.state.pickBuffer = [];
        if (from === to) {
          toast('不能连接同一节点', 'error');
          drawAll();
          return;
        }
        addEdgeNow(from, to);
      }
      drawAll();
    },

    selectEdge(id) {
      window.state.selectedEdge = id;
      drawAll();
      const edge = window.state.graph.edges.find(e => e.id === id);
      if (edge && confirm('删除连线 ' + id + ' (' + edge.kind + ')？')) {
        commit([{ type: 'remove_edge', edge }], '连线已删除');
      }
    },

    toggleCollapse(id) {
      const node = window.state.graph.nodes.find(n => n.id === id);
      const updated = Object.assign({}, node, { collapsed: !node.collapsed });
      // Collapse is a presentation-only change; it still rides a
      // transaction so undo restores layout together with connections.
      commit([{ type: 'update_node', node: updated }],
        node.collapsed ? '节点已展开' : '节点已折叠（语义不变）');
    },

    dragStart(ev, node) {
      ev.preventDefault();
      const svg = $('canvas');
      const pt = svgPoint(svg, ev);
      const start = { x: pt.x, y: pt.y, nx: node.x, ny: node.y };
      function move(mev) {
        const cur = svgPoint(svg, mev);
        node.x = start.nx + (cur.x - start.x);
        node.y = start.ny + (cur.y - start.y);
        drawAll();
      }
      function up() {
        window.removeEventListener('mousemove', move);
        window.removeEventListener('mouseup', up);
        const updated = Object.assign({}, node);
        commit([{ type: 'update_node', node: updated }], '布局已保存（撤销可恢复）');
      }
      window.addEventListener('mousemove', move);
      window.addEventListener('mouseup', up);
    },
  };

  function svgPoint(svg, ev) {
    const pt = svg.createSVGPoint();
    pt.x = ev.clientX;
    pt.y = ev.clientY;
    return pt.matrixTransform(svg.getScreenCTM().inverse());
  }

  // ----- Side panels --------------------------------------------------

  function renderDiagnostics() {
    const ul = $('diagnostics');
    ul.innerHTML = '';
    const diags = window.state.diagnostics;
    $('diag-count').textContent = diags.length;
    if (!diags.length) {
      const li = document.createElement('li');
      li.className = 'muted';
      li.textContent = '未发现约束冲突。';
      ul.appendChild(li);
      return;
    }
    diags.forEach(d => {
      const li = document.createElement('li');
      li.className = d.severity === 'error' ? 'diag-error' : 'diag-warning';
      const refs = []
        .concat((d.nodeIds || []).map(x => 'node:' + x))
        .concat((d.edgeIds || []).map(x => 'edge:' + x));
      li.innerHTML = '<strong>[' + d.code + ']</strong> ' + d.message +
        '<span class="diag-refs">回溯对象: ' + refs.join(', ') + '</span>';
      li.addEventListener('click', () => focusDiagnostic(d));
      ul.appendChild(li);
    });
  }

  function focusDiagnostic(d) {
    const id = (d.edgeIds && d.edgeIds[0]) || (d.nodeIds && d.nodeIds[0]);
    if (!id) return;
    const isEdge = (d.edgeIds && d.edgeIds.length) > 0;
    window.state.selectedEdge = isEdge ? id : null;
    window.state.selectedNode = isEdge ? null : id;
    drawAll();
    const target = document.querySelector(
      isEdge ? `[data-edge-id="${id}"]` : `[data-node-id="${id}"]`
    );
    if (target && target.scrollIntoView) target.scrollIntoView({ block: 'center' });
  }

  function renderRules() {
    const box = $('rules');
    box.innerHTML = '';
    const graph = window.state.graph;
    if (!graph) return;
    graph.rules.forEach(rule => {
      const card = document.createElement('div');
      card.className = 'rule-card';
      card.innerHTML = '<strong>' + rule.name + '</strong> (' + rule.id + ')';
      rule.versions.forEach(v => {
        const row = document.createElement('div');
        row.className = 'rule-version' + (v.version === rule.current ? ' current' : '');
        row.innerHTML = '<span>v' + v.version + ' — ' + v.when +
          (v.version === rule.current ? ' · 当前' : '') + '</span>';
        const btn = document.createElement('button');
        btn.textContent = v.version === rule.current ? '当前版本' : '切为当前';
        btn.disabled = v.version === rule.current;
        btn.addEventListener('click', () => {
          commit([{ type: 'set_rule_current', ruleId: rule.id, value: v.version }],
            '规则当前版本已切换为 v' + v.version);
        });
        row.appendChild(btn);
        card.appendChild(row);
      });
      box.appendChild(card);
    });
  }

  // ----- Batch panel --------------------------------------------------

  function renderBatchRows() {
    const tbody = $('batch-rows');
    tbody.innerHTML = '';
    window.state.pendingBatch.forEach((edge, idx) => {
      const tr = document.createElement('tr');
      tr.innerHTML =
        '<td>' + edge.kind + '</td><td>' + edge.from + '</td><td>' + edge.to + '</td>';
      const td = document.createElement('td');
      const del = document.createElement('button');
      del.textContent = '×';
      del.addEventListener('click', () => {
        window.state.pendingBatch.splice(idx, 1);
        renderBatchRows();
      });
      td.appendChild(del);
      tr.appendChild(td);
      tbody.appendChild(tr);
    });
  }

  // ----- Diffs --------------------------------------------------------

  function renderDiffs(resp) {
    const box = $('diffs');
    box.innerHTML = '';
    box.classList.remove('muted');
    const head = document.createElement('div');
    head.innerHTML = '<strong>' + (resp.committed ? '已提交' : '已回滚') +
      '</strong> 事务 ' + (resp.txId || '') +
      (resp.undoId ? ' · 撤销句柄 ' + resp.undoId : '') +
      (resp.error ? ' · 错误: ' + resp.error : '');
    box.appendChild(head);
    (resp.diffs || []).forEach(d => {
      const item = document.createElement('div');
      item.className = 'diff-item';
      item.innerHTML =
        '<span class="diff-action-' + d.action + '">[' + d.action + ']</span> ' +
        d.objectType + ':' + d.objectId;
      if (d.before) {
        const pre = document.createElement('pre');
        pre.textContent = 'before ' + JSON.stringify(d.before);
        item.appendChild(pre);
      }
      if (d.after) {
        const pre = document.createElement('pre');
        pre.textContent = 'after  ' + JSON.stringify(d.after);
        item.appendChild(pre);
      }
      box.appendChild(item);
    });
  }

  // ----- Records ------------------------------------------------------

  async function loadRecords() {
    const data = await window.API.records();
    const ol = $('records');
    ol.innerHTML = '';
    (data.records || []).forEach(r => {
      const li = document.createElement('li');
      const cls = r.status < 300 ? 'status-2xx' : r.status < 500 ? 'status-4xx' : 'status-5xx';
      const meta = r.metadata ? ' ' + JSON.stringify(r.metadata) : '';
      li.innerHTML = '#' + r.seq + ' <span class="rec-meta">' + r.time + '</span> ' +
        r.method + ' ' + r.path + ' <span class="' + cls + '">' + r.status + '</span>' +
        ' <span class="rec-meta">' + r.duration + meta + '</span>';
      ol.appendChild(li);
    });
    toast('已按调用先后加载 ' + (data.count || 0) + ' 条记录');
  }

  // ----- Toolbar wiring ----------------------------------------------

  function wireToolbar() {
    $('btn-add-node').addEventListener('click', async () => {
      const node = {
        id: window.nextId('n'), name: '新节点', kind: 'task',
        x: 120 + Math.round(Math.random() * 200),
        y: 120 + Math.round(Math.random() * 200),
        width: 130, height: 60,
      };
      await commit([{ type: 'add_node', node }], '节点已添加');
    });

    $('btn-batch-add-edge').addEventListener('click', () => {
      window.state.batchMode = !window.state.batchMode;
      $('btn-batch-add-edge').textContent = window.state.batchMode
        ? '批量模式中：点选节点对…' : '批量加连线…';
      window.state.pickBuffer = [];
      drawAll();
    });

    $('btn-batch-pick').addEventListener('click', () => {
      window.state.batchMode = true;
      $('btn-batch-add-edge').textContent = '批量模式中：点选节点对…';
      toast('依次点击两个节点加入批量列表');
    });

    $('btn-batch-clear').addEventListener('click', () => {
      window.state.pendingBatch = [];
      renderBatchRows();
    });

    $('btn-batch-submit').addEventListener('click', async () => {
      if (!window.state.pendingBatch.length) {
        toast('批量列表为空', 'error');
        return;
      }
      const ops = window.state.pendingBatch.map(edge => ({ type: 'add_edge', edge }));
      const resp = await commit(ops, '批量调整已作为单事务提交，可一次撤销');
      if (resp.committed) {
        window.state.pendingBatch = [];
        renderBatchRows();
        window.state.batchMode = false;
        $('btn-batch-add-edge').textContent = '批量加连线…';
      }
    });

    $('btn-undo').addEventListener('click', async () => {
      try {
        const r = await window.API.undo();
        toast('已撤销事务 ' + r.restoredTx + '，连接与布局均已恢复', 'success');
        await refresh();
      } catch (err) {
        toast(err.message, 'error');
      }
    });

    $('btn-run').addEventListener('click', async () => {
      window.state.runResult = await window.API.run('');
      drawAll();
      const r = window.state.runResult;
      toast('示例运行完成: 高亮 ' + r.takenEdges.length +
        ' 条当前版本连线，' + r.staleEdges.length + ' 条旧版本连线未高亮');
    });

    $('btn-refresh').addEventListener('click', () => {
      window.state.runResult = null;
      refresh();
    });
    $('btn-load-records').addEventListener('click', loadRecords);
  }

  window.addEventListener('DOMContentLoaded', async () => {
    wireToolbar();
    renderBatchRows();
    await refresh();
  });
})();
