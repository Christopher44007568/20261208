import { cloneJson } from './model.js';

export class HistoryStack {
  constructor(initialState, limit = 120) {
    this.limit = limit;
    this.past = [];
    this.future = [];
    this.current = cloneJson(initialState);
  }

  snapshot() {
    return cloneJson(this.current);
  }

  syncCurrent(nextState) {
    this.current = cloneJson(nextState);
    return this.snapshot();
  }

  commit(nextState) {
    this.past.push(cloneJson(this.current));
    if (this.past.length > this.limit) this.past.shift();
    this.current = cloneJson(nextState);
    this.future = [];
    return this.snapshot();
  }

  undo() {
    if (this.past.length === 0) return null;
    this.future.push(cloneJson(this.current));
    this.current = this.past.pop();
    return this.snapshot();
  }

  redo() {
    if (this.future.length === 0) return null;
    this.past.push(cloneJson(this.current));
    this.current = this.future.pop();
    return this.snapshot();
  }

  canUndo() {
    return this.past.length > 0;
  }

  canRedo() {
    return this.future.length > 0;
  }

  reset(nextState) {
    this.current = cloneJson(nextState);
    this.past = [];
    this.future = [];
  }
}
