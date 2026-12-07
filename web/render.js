// SVG rendering for nodes, edges and run highlights.
(function () {
  'use strict';

  const NS = 'http://www.w3.org/2000/svg';

  function el(tag, attrs) {
    const node = document.createElementNS(NS, tag);
    Object.entries(attrs || {}).forEach(([k, v]) => node.setAttribute(k, v));
    return node;
  }

  function center(n) {
    return { x: n.x + n.width / 2, y: n.y + n.height / 2 };
  }

  function edgeEndpoints(edge, nodes) {
    const from = nodes.find(n => n.id === edge.from);
    const to = nodes.find(n => n.id === edge.to);
    if (!from || !to) return null;
    const a = center(from);
    const b = center(to);
    // Trim the line to the rectangle borders instead of centers.
    const trim = (rect, p, q) => {
      const dx = q.x - p.x;
      const dy = q.y - p.y;
      const scale = Math.min(
        Math.abs(dx) > 0 ? rect.width / 2 / Math.abs(dx) : Infinity,
        Math.abs(dy) > 0 ? rect.height / 2 / Math.abs(dy) : Infinity
      );
      return { x: p.x + dx * scale, y: p.y + dy * scale };
    };
    return { from: trim(from, a, b), to: trim(to, b, a) };
  }

  function markerDefs(svg) {
    const defs = el('defs', {});
    [
      ['arrow-sequence', '#2563eb'],
      ['arrow-mutex', '#dc2626'],
      ['arrow-fallback', '#d97706'],
      ['arrow-run', '#16a34a'],
      ['arrow-stale', '#94a3b8'],
    ].forEach(([id, color]) => {
      const marker = el('marker', {
        id, viewBox: '0 0 10 10', refX: 9, refY: 5,
        markerWidth: 7, markerHeight: 7, orient: 'auto-start-reverse',
      });
      const path = el('path', { d: 'M 0 0 L 10 5 L 0 10 z', fill: color });
      marker.appendChild(path);
      defs.appendChild(marker);
    });
    svg.appendChild(defs);
  }

  function visibleNodes(graph) {
    // Folding a group hides its descendants; semantics stay unchanged.
    const collapsedParents = new Set(
      graph.nodes.filter(n => n.collapsed).map(n => n.id)
    );
    return graph.nodes.filter(n => !collapsedParents.has(n.parentId));
  }

  function renderEdges(svg, graph, handlers) {
    const visible = visibleNodes(graph);
    const visibleIds = new Set(visible.map(n => n.id));
    const run = window.state.runResult;
    const taken = new Set(run ? run.takenEdges : []);
    const stale = new Set(run ? run.staleEdges : []);
    const layer = el('g', { id: 'edge-layer' });

    graph.edges
      .filter(e => visibleIds.has(e.from) && visibleIds.has(e.to))
      .forEach(edge => {
        const pts = edgeEndpoints(edge, visible);
        if (!pts) return;
        const g = el('g', { class: 'edge edge-' + edge.kind, 'data-edge-id': edge.id });
        if (window.state.selectedEdge === edge.id) g.classList.add('selected');
        if (run && !taken.has(edge.id)) g.classList.add('dimmed');

        let d;
        let labelX;
        let labelY;
        if (edge.kind === 'fallback') {
          const mx = (pts.from.x + pts.to.x) / 2;
          const my = (pts.from.y + pts.to.y) / 2;
          const bend = 46;
          d = `M ${pts.from.x} ${pts.from.y} Q ${mx + bend} ${my - bend} ${pts.to.x} ${pts.to.y}`;
          labelX = mx + bend;
          labelY = my - bend;
        } else {
          d = `M ${pts.from.x} ${pts.from.y} L ${pts.to.x} ${pts.to.y}`;
          labelX = (pts.from.x + pts.to.x) / 2;
          labelY = (pts.from.y + pts.to.y) / 2;
        }

        let marker = 'arrow-' + edge.kind;
        if (taken.has(edge.id)) marker = 'arrow-run';
        else if (stale.has(edge.id)) marker = 'arrow-stale';
        const path = el('path', {
          class: 'edge-path edge-' + edge.kind +
            (taken.has(edge.id) ? ' edge-run' : '') +
            (stale.has(edge.id) ? ' edge-stale' : ''),
          d, 'marker-end': `url(#${marker})`,
        });
        path.addEventListener('click', ev => {
          ev.stopPropagation();
          handlers.selectEdge(edge.id);
        });
        g.appendChild(path);

        const labelText = edge.label || edge.kind;
        if (labelText) {
          const text = el('text', { x: labelX, y: labelY - 4, class: 'edge-label' });
          text.textContent = labelText;
          g.appendChild(text);
        }
        layer.appendChild(g);
      });
    svg.appendChild(layer);
  }

  function renderNodes(svg, graph, handlers) {
    const unreachable = new Set();
    window.state.diagnostics
      .filter(d => d.code === 'NODE_UNREACHABLE')
      .forEach(d => d.nodeIds.forEach(id => unreachable.add(id)));
    const layer = el('g', { id: 'node-layer' });

    visibleNodes(graph).forEach(node => {
      const g = el('g', {
        class: 'node node-' + node.kind +
          (window.state.selectedNode === node.id ? ' selected' : '') +
          (window.state.pickBuffer.includes(node.id) ? ' pick' : '') +
          (unreachable.has(node.id) ? ' unreachable' : ''),
        'data-node-id': node.id,
      });
      const rect = el('rect', {
        class: 'node-rect', x: node.x, y: node.y,
        width: node.width, height: node.height, rx: 9,
      });
      g.appendChild(rect);

      const label = el('text', {
        x: node.x + 12, y: node.y + 24, class: 'node-label',
      });
      label.textContent = node.name;
      g.appendChild(label);

      const kind = el('text', { x: node.x + 12, y: node.y + 42, class: 'node-kind' });
      kind.textContent = node.id + (node.parentId ? ' · ' + node.parentId : '');
      g.appendChild(kind);

      if (node.kind === 'group') {
        const btn = el('circle', {
          class: 'collapse-btn', cx: node.x + node.width - 16, cy: node.y + 16, r: 9,
        });
        const sign = el('text', {
          x: node.x + node.width - 16, y: node.y + 20,
          'text-anchor': 'middle', class: 'node-kind',
        });
        sign.textContent = node.collapsed ? '▸' : '▾';
        btn.addEventListener('click', ev => {
          ev.stopPropagation();
          handlers.toggleCollapse(node.id);
        });
        g.appendChild(btn);
        g.appendChild(sign);
      }

      rect.addEventListener('click', ev => {
        ev.stopPropagation();
        handlers.nodeClick(node.id);
      });
      rect.addEventListener('mousedown', ev => handlers.dragStart(ev, node));
      layer.appendChild(g);
    });
    svg.appendChild(layer);
  }

  window.Render = {
    draw(handlers) {
      const svg = document.getElementById('canvas');
      svg.innerHTML = '';
      markerDefs(svg);
      if (!window.state.graph) return;
      renderEdges(svg, window.state.graph, handlers);
      renderNodes(svg, window.state.graph, handlers);
    },
  };
})();
