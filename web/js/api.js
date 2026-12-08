(function () {
  "use strict";

  var SESSION_KEY = "dic_session_id";
  var sessionId = "";
  try {
    sessionId = sessionStorage.getItem(SESSION_KEY) || "";
  } catch (err) {
    sessionId = "";
  }

  function ensureSession() {
    if (sessionId) {
      return Promise.resolve(sessionId);
    }
    return fetch("/api/session", { headers: { "X-Request-Source": "web-console" } })
      .then(function (res) { return res.json(); })
      .then(function (data) {
        sessionId = data.sessionId;
        try { sessionStorage.setItem(SESSION_KEY, sessionId); } catch (err) {}
        return sessionId;
      });
  }

  function ApiError(status, body) {
    var error = (body && body.error) || {};
    this.name = "ApiError";
    this.status = status;
    this.code = error.code || "UNKNOWN";
    this.message = error.message || ("请求失败（HTTP " + status + "）");
    this.reason = error.reason || "";
    this.details = error.details || {};
    this.body = body;
  }
  ApiError.prototype = Object.create(Error.prototype);

  function request(method, path, body, source) {
    return ensureSession().then(function (sid) {
      var headers = {
        "X-Session-Id": sid,
        "X-Request-Source": source || "web-console",
        "Accept": "application/json"
      };
      var init = { method: method, headers: headers };
      if (body !== undefined) {
        headers["Content-Type"] = "application/json";
        init.body = JSON.stringify(body);
      }
      return fetch(path, init).then(function (res) {
        return res.text().then(function (text) {
          var data = null;
          if (text) {
            try { data = JSON.parse(text); } catch (err) { data = { raw: text }; }
          }
          if (!res.ok) {
            throw new ApiError(res.status, data);
          }
          return data;
        });
      });
    });
  }

  // Direct calls to the Go mock API; the mock records X-Request-Source.
  function mockRequest(method, path, body) {
    var headers = { "X-Request-Source": "web-console", "Accept": "application/json" };
    var init = { method: method, headers: headers };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      init.body = JSON.stringify(body);
    }
    return fetch(path, init).then(function (res) {
      return res.text().then(function (text) {
        var data = null;
        try { data = text ? JSON.parse(text) : null; } catch (err) { data = { raw: text }; }
        if (!res.ok) {
          throw new ApiError(res.status, data);
        }
        return data;
      });
    });
  }

  function humanSize(bytes) {
    var value = Number(bytes) || 0;
    if (value < 1024) { return value + " B"; }
    var units = ["KB", "MB", "GB", "TB"];
    var index = -1;
    while (value >= 1024 && index < units.length - 1) {
      value /= 1024;
      index += 1;
    }
    return value.toFixed(value >= 100 ? 0 : 1).replace(/\.0$/, "") + " " + units[index];
  }

  function escapeHtml(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  function shortFp(fp) {
    return fp ? String(fp).slice(0, 12) : "—";
  }

  function fmtTime(iso) {
    if (!iso) { return ""; }
    var date = new Date(iso);
    if (isNaN(date.getTime())) { return String(iso).slice(11, 19); }
    var pad = function (n) { return String(n).padStart(2, "0"); };
    return pad(date.getHours()) + ":" + pad(date.getMinutes()) + ":" + pad(date.getSeconds());
  }

  window.Api = {
    ensureSession: ensureSession,
    getSessionId: function () { return sessionId; },
    request: request,
    mockRequest: mockRequest,
    ApiError: ApiError,
    humanSize: humanSize,
    escapeHtml: escapeHtml,
    shortFp: shortFp,
    fmtTime: fmtTime
  };
})();
