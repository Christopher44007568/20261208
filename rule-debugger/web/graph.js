"use strict";

const NODE_W = 190;
const NODE_H = 78;
const LEVEL_GAP_X = 250;
const NODE_GAP_Y = 28;

function computeLayout(graph) {
  const incoming = new Map();
  graph.nodes.forEach((n) => incoming.set(n.id, []));
  graph.edges.forEach((e) => {
    if (incoming.has(e.to)) incoming.get(e.to).push(e.from);
  });

  const levelOf = new Map();
  const start = graph.nodes.find((n) => n.kind === "start");
  levelOf.set(start.id, 0);
  const queue = [start.id];
  while (queue.length) {
    const id = queue.shift();
    const nextLevel = levelOf.get(id) + 1;
    graph.edges.filter((e) => e.from === id).forEach((e) => {
      const known = levelOf.get(e.to);
      if (known === undefined || known < nextLevel) {
        levelOf.set(e.to, nextLevel);
        queue.push(e.to);
      }
    });
  }

  const levels = new Map();
  graph.nodes.forEach((n) => {
    const lv = levelOf.get(n.id) ?? 0;
    if (!levels.has(lv)) levels.set(lv, []);
    levels.get(lv).push(n);
  });

  const positions = new Map();
  Array.from(levels.keys()).sort((a, b) => a - b).forEach((lv) => {
    levels.get(lv).forEach((node, index) => {
      positions.set(node.id, {
        x: 28 + lv * LEVEL_GAP_X,
        y: 24 + index * (NODE_H + NODE_GAP_Y),
      });
    });
  });
  return { positions, levels };
}

function svgEl(tag, attrs) {
  const el = document.createElementNS("http://www.w3.org/2000/svg", tag);
  Object.entries(attrs || {}).forEach(([k, v]) => el.setAttribute(k, v));
  return el;
}

function nodeById(id) {
  return state.graph.nodes.find((n) => n.id === id);
}

function renderGraph() {
  const svg = $("graphSvg");
  svg.replaceChildren();
  if (!state.graph) return;

  const { positions } = computeLayout(state.graph);
  const maxX = Math.max(...Array.from(positions.values()).map((p) => p.x)) + NODE_W + 30;
  const maxY = Math.max(...Array.from(positions.values()).map((p) => p.y)) + NODE_H + 30;
  svg.setAttribute("viewBox", `0 0 ${maxX} ${maxY}`);

  const hitSet = new Set();
  const missSet = new Set();
  const takenEdgeKey = new Set();
  let currentId = "";
  let resultId = "";
  if (state.trace) {
    state.trace.hitNodeIds.forEach((id) => hitSet.add(id));
    state.trace.steps.forEach((step) => {
      if (step.matched === false) missSet.add(step.nodeId);
    });
    state.trace.takenEdges.forEach((e) => takenEdgeKey.add(`${e.from}->${e.to}`));
    resultId = state.trace.resultNodeId;
  }
  if (state.session && state.session.pausedNodeId) {
    currentId = state.session.pausedNodeId;
  }

  state.graph.edges.forEach((edge) => renderEdge(svg, edge, positions, takenEdgeKey));
  state.graph.nodes.forEach((node) => {
    renderNode(svg, node, positions, { hitSet, missSet, currentId, resultId });
  });
}

function renderEdge(svg, edge, positions, takenEdgeKey) {
  const from = positions.get(edge.from);
  const to = positions.get(edge.to);
  const x1 = from.x + NODE_W;
  const y1 = from.y + NODE_H / 2;
  const x2 = to.x;
  const y2 = to.y + NODE_H / 2;
  const midX = (x1 + x2) / 2;
  const key = `${edge.from}->${edge.to}`;
  const taken = takenEdgeKey.has(key);

  const path = svgEl("path", {
    class: "edge" + (taken ? " taken" : ""),
    d: `M ${x1} ${y1} C ${midX} ${y1}, ${midX} ${y2}, ${x2} ${y2}`,
  });
  svg.appendChild(path);

  if (edge.take) {
    const label = svgEl("text", {
      class: "edge-label" + (taken ? " taken" : ""),
      x: midX - 12,
      y: (y1 + y2) / 2 - 6,
    });
    label.textContent = edge.take;
    svg.appendChild(label);
  }
}

function renderNode(svg, node, positions, marks) {
  const pos = positions.get(node.id);
  const group = svgEl("g", { class: "node", "data-id": node.id });
  const classes = ["node"];
  if (marks.hitSet.has(node.id)) classes.push("hit");
  if (marks.missSet.has(node.id)) classes.push("miss");
  if (marks.currentId === node.id) classes.push("current");
  if (node.kind === "result" && marks.resultId === node.id) classes.push("result-node");
  if (!marks.hitSet.has(node.id) && state.trace) classes.push("stale");
  group.setAttribute("class", classes.join(" "));

  group.appendChild(svgEl("rect", { x: pos.x, y: pos.y, width: NODE_W, height: NODE_H, rx: 10 }));

  if (state.breakpoints[node.id]) {
    group.appendChild(svgEl("rect", {
      class: "bp-ring",
      x: pos.x + 5,
      y: pos.y + 5,
      width: NODE_W - 10,
      height: NODE_H - 10,
      rx: 8,
    }));
  }

  const title = svgEl("text", { x: pos.x + 12, y: pos.y + 24 });
  title.textContent = node.label;
  group.appendChild(title);

  if (node.condition) {
    const cond = svgEl("text", { class: "cond", x: pos.x + 12, y: pos.y + 46 });
    cond.textContent = "条件: " + node.condition;
    group.appendChild(cond);
  }
  if (node.resultValue) {
    const val = svgEl("text", { class: "cond", x: pos.x + 12, y: pos.y + 46 });
    val.textContent = "结果表达式: " + node.resultValue;
    group.appendChild(val);
  }
  const kind = svgEl("text", { class: "cond", x: pos.x + 12, y: pos.y + 66 });
  kind.textContent = kindLabel(node.kind) + " · " + node.id;
  group.appendChild(kind);

  group.addEventListener("click", () => toggleBreakpoint(node.id));
  svg.appendChild(group);
}

function kindLabel(kind) {
  if (kind === "start") return "入口";
  if (kind === "condition") return "条件";
  if (kind === "result") return "结果";
  return kind;
}
