// SelectionStore keeps each component's selected ids independent of its
// view mode (table/cards) and of the active query engine. Switching either
// one never touches the selection, which is keyed by stable item ids.

export class SelectionStore {
  constructor() {
    // componentId -> Set<itemId>
    this.byComponent = new Map();
    // componentId -> view mode, purely cosmetic
    this.views = new Map();
    this.listeners = new Set();
  }

  _set(componentId) {
    let set = this.byComponent.get(componentId);
    if (!set) {
      set = new Set();
      this.byComponent.set(componentId, set);
    }
    return set;
  }

  select(componentId, itemId) {
    this._set(componentId).add(itemId);
    this._emit(componentId);
  }

  deselect(componentId, itemId) {
    this._set(componentId).delete(itemId);
    this._emit(componentId);
  }

  toggle(componentId, itemId) {
    const set = this._set(componentId);
    if (set.has(itemId)) {
      set.delete(itemId);
    } else {
      set.add(itemId);
    }
    this._emit(componentId);
  }

  isSelected(componentId, itemId) {
    return this.byComponent.get(componentId)?.has(itemId) ?? false;
  }

  selected(componentId) {
    return [...(this.byComponent.get(componentId) ?? [])];
  }

  clear(componentId) {
    this.byComponent.delete(componentId);
    this._emit(componentId);
  }

  setView(componentId, view) {
    if (view !== "table" && view !== "cards") {
      throw new Error(`unsupported view: ${view}`);
    }
    this.views.set(componentId, view);
    this._emit(componentId);
  }

  getView(componentId) {
    return this.views.get(componentId) ?? "table";
  }

  subscribe(listener) {
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  _emit(componentId) {
    for (const listener of [...this.listeners]) {
      listener(componentId, {
        selected: this.selected(componentId),
        view: this.getView(componentId),
      });
    }
  }

  snapshot() {
    const out = {};
    for (const [componentId, set] of this.byComponent) {
      out[componentId] = [...set];
    }
    return out;
  }
}
