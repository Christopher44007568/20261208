const BASE = "/api";

async function request(path, options = {}) {
  const resp = await fetch(BASE + path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const text = await resp.text();
  const data = text ? JSON.parse(text) : {};
  if (!resp.ok) {
    const err = new Error(data.error || `HTTP ${resp.status}`);
    err.status = resp.status;
    err.data = data;
    throw err;
  }
  return data;
}

export const api = {
  createSession: (project) =>
    request("/sessions", { method: "POST", body: JSON.stringify(project) }),
  getSession: (id) => request(`/sessions/${id}`),
  updateProject: (id, project) =>
    request(`/sessions/${id}/project`, { method: "PUT", body: JSON.stringify(project) }),
  simulate: (id, scenario) =>
    request(`/sessions/${id}/simulate`, { method: "POST", body: JSON.stringify(scenario) }),
  analysis: (id) => request(`/sessions/${id}/analysis`),
  publish: (id) =>
    request(`/sessions/${id}/publish`, { method: "POST", body: JSON.stringify({}) }),
  importLegacy: (id, legacy) =>
    request(`/sessions/${id}/import`, { method: "POST", body: JSON.stringify(legacy) }),
  mapAction: (id, legacyId, target) =>
    request(`/sessions/${id}/map-action`, {
      method: "POST",
      body: JSON.stringify({ legacyId, target }),
    }),
  replay: (id, ops) =>
    request(`/sessions/${id}/replay`, { method: "POST", body: JSON.stringify({ ops }) }),
  getOps: (id) => request(`/sessions/${id}/ops`),
};
