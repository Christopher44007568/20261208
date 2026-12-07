// Thin API client and shared editor state.
(function () {
  'use strict';

  async function request(method, path, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(path, opts);
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
      const err = new Error(data.error || ('HTTP ' + res.status));
      err.payload = data;
      err.status = res.status;
      throw err;
    }
    return data;
  }

  window.API = {
    graph: () => request('GET', '/api/graph'),
    diagnostics: () => request('GET', '/api/diagnostics'),
    transaction: ops =>
      request('POST', '/api/transactions', { reason: 'ui-batch', ops }),
    undo: () => request('POST', '/api/undo'),
    run: startNode => request('POST', '/api/run', { startNode: startNode || '' }),
    records: () => request('GET', '/api/records'),
  };

  window.state = {
    graph: null,
    diagnostics: [],
    lastDiffs: [],
    selectedNode: null,
    selectedEdge: null,
    // Two-step edge creation / batch pick buffer.
    pickBuffer: [],
    batchMode: false,
    pendingBatch: [],
    runResult: null,
    canUndo: false,
  };

  window.nextId = function (prefix) {
    let n = 1;
    const taken = new Set();
    if (window.state.graph) {
      window.state.graph.nodes.forEach(x => taken.add(x.id));
      window.state.graph.edges.forEach(x => taken.add(x.id));
    }
    let id;
    do {
      id = prefix + '_' + Date.now().toString(36) + '_' + n++;
    } while (taken.has(id));
    return id;
  };
})();
