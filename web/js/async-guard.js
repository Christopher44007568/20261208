export class StaleGuard {
  constructor() {
    this.generation = 0;
  }

  nextToken() {
    this.generation += 1;
    return this.generation;
  }

  isCurrent(token) {
    return this.generation === token;
  }

  invalidate() {
    this.generation += 1;
    return this.generation;
  }
}

export class CancellableTask {
  constructor() {
    this.controller = null;
    this.token = 0;
    this.key = null;
  }

  start(key = 'task') {
    this.cancel('superseded');
    this.key = key;
    this.token += 1;
    this.controller = new AbortController();
    const token = this.token;
    const controller = this.controller;
    return {
      key,
      token,
      signal: controller.signal,
      isCurrent: () => this.token === token && this.controller === controller,
    };
  }

  cancel(reason = 'cancelled') {
    if (this.controller) {
      this.controller.abort(reason);
      this.controller = null;
    }
    this.token += 1;
    this.key = null;
  }

  get active() {
    return this.controller !== null;
  }
}

export function isAbortError(error) {
  return error?.name === 'AbortError' || error?.code === 'ABORT_ERR';
}
