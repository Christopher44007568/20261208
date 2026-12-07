const SVG_NS = "http://www.w3.org/2000/svg";
const NODE_W = 132;
const NODE_H = 56;

function el(name, attrs = {}) {
  const node = document.createElementNS(SVG_NS, name);
  for (const [key, value] of Object.entries(attrs)) {
    node.setAttribute(key, value);
  }
  return node;
}

function edgeGeometry(source, target) {
  const x1 = source.x + NODE_W / 2;
  const y1 = source.y + NODE_H / 2;
  const x2 = target.x + NODE_W / 2;
  const y2 = target.y + NODE_H / 2;
  const dx = x2 - x1;
  const dy = y2 - y1;
  const len = Math.hypot(dx, dy) || 1;
  const ux = dx / len;
  const uy = dy / len;
  return {
    start: { x: x1 + ux * (NODE_W / 2), y: y1 + uy * (NODE_H / 2) },
    end: { x: x2 - ux * (NODE_W / 2 + 4), y: y2 - uy * (NODE_H / 2 + 4) },
    mid: { x: (x1 + x2) / 2, y: (y1 + y2) / 2 },
  };
}

export class GraphView {
  constructor(svg, handlers) {
    this.svg = svg;
    this.nodeLayer = svg.querySelector("#nodeLayer");
    this.edgeLayer = svg.querySelector("#edgeLayer");
    this.handlers = handlers;
    this.project = null;
    this.selected = { kind: null, id: null };
    this.hitStates = new Set();
    this.hitTransitions = new Set();
  }

  setProject(project) {
    this.project = project;
    this.render();
  }

  select(kind, id) {
    this.selected = { kind, id };
    this.render();
  }

  clearSelection() {
    this.selected = { kind: null, id: null };
    this.render();
  }

  // clearHighlights wipes every previous trace marker before a (re)run, so
  // stale hits never linger after variables change.
  clearHighlights() {
    this.hitStates.clear();
    this.hitTransitions.clear();
    this.render();
  }

  // applyTrace marks the exact states and transitions present in the path.
  applyTrace(trace) {
    this.clearHighlights();
    for (const step of trace.steps || []) {
      this.hitStates.add(step.stateId);
      if (step.transitionId) {
        this.hitTransitions.add(step.transitionId);
      }
    }
    this.render();
  }

  render() {
    if (!this.project) return;
    this.edgeLayer.innerHTML = "";
    this.nodeLayer.innerHTML = "";
    const stateById = new Map(this.project.states.map((s) => [s.id, s]));

    for (const transition of this.project.transitions) {
      const source = stateById.get(transition.source);
      const target = stateById.get(transition.target);
      if (!source || !target) continue;
      this.edgeLayer.appendChild(this.renderEdge(transition, source, target));
    }
    for (const state of this.project.states) {
      this.nodeLayer.appendChild(this.renderState(state));
    }
  }

  renderEdge(transition, source, target) {
    const geo = edgeGeometry(source, target);
    const group = el("g", { class: "edge" });
    if (this.selected.kind === "transition" && this.selected.id === transition.id) {
      group.classList.add("selected");
    }
    if (this.hitTransitions.has(transition.id)) {
      group.classList.add("hit");
    }
    const path = el("path", {
      d: `M ${geo.start.x} ${geo.start.y} L ${geo.end.x} ${geo.end.y}`,
    });
    path.addEventListener("click", (event) => {
      event.stopPropagation();
      this.handlers.onSelect("transition", transition.id);
    });
    group.appendChild(path);

    const label = transition.isDefault || !transition.event ? "default" : transition.event;
    const text = el("text", { x: geo.mid.x, y: geo.mid.y - 6 });
    text.textContent = `${label} · P${transition.priority}${transition.guard ? ` · [${transition.guard}]` : ""}`;
    group.appendChild(text);
    return group;
  }

  renderState(state) {
    const group = el("g", {
      class: "state-node",
      transform: `translate(${state.x}, ${state.y})`,
    });
    if (this.selected.kind === "state" && this.selected.id === state.id) {
      group.classList.add("selected");
    }
    if (state.final) group.classList.add("final");
    if (state.id === this.project.initialState) group.classList.add("initial");
    if (this.hitStates.has(state.id)) group.classList.add("hit");

    const rect = el("rect", { width: NODE_W, height: NODE_H });
    group.appendChild(rect);

    const title = el("text", { x: 12, y: 24 });
    title.textContent = state.label || state.id;
    group.appendChild(title);

    const sub = el("text", { x: 12, y: 42, class: "sub" });
    const tags = [state.id];
    if (state.id === this.project.initialState) tags.push("初始");
    if (state.final) tags.push("终态");
    sub.textContent = tags.join(" · ");
    group.appendChild(sub);

    group.addEventListener("click", (event) => {
      event.stopPropagation();
      this.handlers.onSelect("state", state.id);
    });
    this.attachDrag(group, state);
    return group;
  }

  attachDrag(group, state) {
    let dragging = false;
    let origin = null;
    group.addEventListener("mousedown", (event) => {
      dragging = true;
      origin = { x: event.clientX, y: event.clientY, sx: state.x, sy: state.y };
      event.preventDefault();
    });
    window.addEventListener("mousemove", (event) => {
      if (!dragging) return;
      state.x = origin.sx + (event.clientX - origin.x);
      state.y = origin.sy + (event.clientY - origin.y);
      this.render();
    });
    window.addEventListener("mouseup", () => {
      if (!dragging) return;
      dragging = false;
      this.handlers.onMove(state);
    });
  }
}
