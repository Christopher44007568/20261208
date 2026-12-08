/*
 * Thin client for the local-only Go proxy. All calls target the same origin
 * served by cmd/proxy; there are no external hosts anywhere in this client.
 */
(function (root) {
  'use strict';

  function probe(fetchImpl, payload) {
    const doFetch = fetchImpl || root.fetch;
    return doFetch('/api/probe', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ payload: payload || '' }),
    }).then(function (response) {
      if (!response.ok) {
        throw new Error('proxy responded ' + response.status);
      }
      return response.json();
    });
  }

  function health(fetchImpl) {
    const doFetch = fetchImpl || root.fetch;
    return doFetch('/healthz').then(function (response) {
      return response.json();
    });
  }

  // Fire several concurrent probes and assert the proxy hands back an
  // independent requestId/sequence for each one.
  function concurrentCheck(fetchImpl, count) {
    const total = count || 8;
    const calls = [];
    for (let i = 0; i < total; i += 1) {
      calls.push(probe(fetchImpl, 'concurrent-' + i));
    }
    return Promise.all(calls).then(function (responses) {
      const ids = responses.map(function (r) {
        return r.requestId;
      });
      const unique = new Set(ids);
      return {
        count: responses.length,
        uniqueIds: unique.size,
        independent: unique.size === responses.length,
        allLocal: responses.every(function (r) {
          return r.localOnly === true;
        }),
        responses: responses,
      };
    });
  }

  root.ProxyClient = { probe: probe, health: health, concurrentCheck: concurrentCheck };
})(typeof self !== 'undefined' ? self : this);
