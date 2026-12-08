// ResponsiveComponent renders the same item set as a table or a card grid
// inside a query container. Only the component whose container resized is
// re-evaluated: each component listens to its own element only.

let seq = 0;

export class ResponsiveComponent {
  constructor({ container, items, selection, engineManager, id, document: doc }) {
    this.id = id || `component-${++seq}`;
    this.container = container;
    this.items = items;
    this.selection = selection;
    this.engines = engineManager;
    this.doc = doc;
    this.state = null;
    this.recomputeCount = 0;
    this.off = null;
  }

  mount() {
    this.container.setAttribute("data-component", this.id);
    this.off = this.engines.subscribe(this.container, (state) => {
      // Scoped recompute: this callback is bound to this container only.
      this.recomputeCount++;
      this.state = state;
      this.render();
    });
    this.render();
    return this;
  }

  destroy() {
    this.off?.();
    this.off = null;
  }

  toggleView() {
    const next = this.selection.getView(this.id) === "table" ? "cards" : "table";
    this.selection.setView(this.id, next);
    this.render();
  }

  setView(view) {
    this.selection.setView(this.id, view);
    this.render();
  }

  toggleItem(itemId) {
    this.selection.toggle(this.id, itemId);
    this.render();
  }

  render() {
    const view = this.selection.getView(this.id);
    const band = this.state?.band ?? "unknown";
    const columns = this.state?.columns ?? 1;

    this.container.setAttribute("data-view", view);
    this.container.setAttribute("data-columns", String(columns));

    if (!this.doc) {
      return; // headless/test mode: state is still queryable via getters.
    }

    const grid = ensureChild(this.doc, this.container, "div", "cq-grid");
    grid.style.setProperty("--cq-columns", String(columns));
    grid.dataset.view = view;
    grid.innerHTML = "";

    const rowClass = view === "table" ? "cq-row cq-row-table" : "cq-row cq-row-card";
    for (const item of this.items) {
      const row = this.doc.createElement(view === "table" ? "tr" : "div");
      row.className = rowClass;
      row.dataset.itemId = item.id;
      if (this.selection.isSelected(this.id, item.id)) {
        row.classList.add("is-selected");
        row.setAttribute("aria-selected", "true");
      }
      row.addEventListener("click", () => this.toggleItem(item.id));
      row.textContent = `${item.id}: ${item.label}`;
      grid.appendChild(row);
    }

    const badge = ensureChild(this.doc, this.container, "div", "cq-badge");
    badge.textContent = `${this.id} · ${view} · ${band} · ${columns} col · selected: ${this.selection
      .selected(this.id)
      .join(",") || "none"}`;
  }

  get selected() {
    return this.selection.selected(this.id);
  }
}

function ensureChild(doc, parent, tag, className) {
  let el = parent.querySelector?.(`.${className}`);
  if (!el) {
    el = doc.createElement(tag);
    el.className = className;
    parent.appendChild(el);
  }
  return el;
}
