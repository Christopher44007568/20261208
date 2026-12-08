(function () {
  "use strict";

  function $(id) { return document.getElementById(id); }

  function badgeClass(status) {
    return {
      active: "ok", confirmed: "ok", completed: "ok",
      created: "info", downloading: "info", awaiting_confirmation: "info",
      invalidated: "warn", conflict: "warn",
      canceled: "warn", failed: "err"
    }[status] || "info";
  }

  function statusLabel(status) {
    return {
      created: "已创建", downloading: "下载中", completed: "已完成", failed: "失败",
      awaiting_confirmation: "待确认", confirming: "确认中", confirmed: "已确认",
      canceled: "已取消", conflict: "版本冲突", active: "有效", invalidated: "已失效"
    }[status] || status;
  }

  function renderTasks(tasks) {
    var list = $("task-list");
    if (!tasks.length) {
      list.innerHTML = '<li class="empty">暂无下载任务（重复点击只会生成一个任务）</li>';
      return;
    }
    list.innerHTML = tasks.map(function (task) {
      var title = task.attrs && task.attrs.title ? task.attrs.title : task.linkId;
      var error = task.errorReason
        ? '<div class="record-sub" style="color:var(--danger)">原因：' + Api.escapeHtml(task.errorReason) + "</div>"
        : "";
      var dedup = task.deduped ? ' <span class="badge warn">重复请求已合并</span>' : "";
      return '<li class="record-item">' +
        '<div class="record-title">' + Api.escapeHtml(title) +
          ' <span class="badge ' + badgeClass(task.status) + '">' + statusLabel(task.status) + "</span>" + dedup + "</div>" +
        '<div class="record-sub">' + Api.escapeHtml(task.id) + " · 指纹 " + Api.shortFp(task.fingerprint) +
          " · " + Api.fmtTime(task.createdAt) + "</div>" +
        error +
        '<div style="margin-top:6px"><a class="btn btn-ghost btn-sm" href="' + Api.escapeHtml(task.downloadPath) +
          '" rel="noopener">打开下载地址</a></div>' +
      "</li>";
    }).join("");
  }

  function renderGrants(grants) {
    var list = $("grant-list");
    if (!grants.length) {
      list.innerHTML = '<li class="empty">本会话尚未记住任何下载选择</li>';
      return;
    }
    list.innerHTML = grants.map(function (grant) {
      var title = grant.attrs && grant.attrs.title ? grant.attrs.title : grant.linkId;
      var reason = grant.invalidReason
        ? '<div class="record-sub" style="color:var(--warn)">失效原因：' + Api.escapeHtml(grant.invalidReason) + "</div>"
        : '<div class="record-sub">绑定：域名/类型/大小/来源链指纹 ' + Api.shortFp(grant.fingerprint) + "</div>";
      return '<li class="record-item">' +
        '<div class="record-title">' + Api.escapeHtml(title) +
          ' <span class="badge ' + badgeClass(grant.status) + '">' + statusLabel(grant.status) + "</span></div>" +
        '<div class="record-sub">' + Api.escapeHtml(grant.id) + " · " + Api.fmtTime(grant.grantedAt) + "</div>" +
        reason + "</li>";
    }).join("");
  }

  function renderSources(records) {
    var list = $("source-log");
    if (!records.length) {
      list.innerHTML = '<li class="empty">等待 Mock 请求…</li>';
      return;
    }
    list.innerHTML = records.slice(0, 40).map(function (record) {
      var statusClass = record.status < 400 ? "ok" : (record.status === 409 || record.status === 410 ? "warn" : "err");
      var source = record.source || "unknown";
      var referer = record.browserReferer || record.referer || "";
      return '<li class="record-item">' +
        '<div class="record-title"><span class="badge info">' + Api.escapeHtml(record.method) + "</span>" +
          '<span title="' + Api.escapeHtml(record.path) + '">' + Api.escapeHtml(record.path.split("?")[0]) + "</span>" +
          ' <span class="badge ' + statusClass + '">' + record.status + "</span></div>" +
        '<div class="record-sub">来源 ' + Api.escapeHtml(source) + " · " + Api.fmtTime(record.at) + "</div>" +
        (referer ? '<div class="record-sub">页面 Referer：' + Api.escapeHtml(referer) + "</div>" : "") +
      "</li>";
    }).join("");
  }

  function renderAudit(events) {
    var list = $("audit-log");
    if (!events.length) {
      list.innerHTML = '<li class="empty">暂无审计事件</li>';
      return;
    }
    list.innerHTML = events.slice(0, 50).map(function (event) {
      return '<li class="record-item level-' + Api.escapeHtml(event.level) + '">' +
        '<div class="record-title">' + Api.escapeHtml(event.kind) +
          ' <span class="badge ' + badgeClass(event.level === "error" ? "failed" : event.level === "warn" ? "conflict" : "active") + '">' +
          Api.escapeHtml(event.level) + "</span>" +
          '<span class="record-sub" style="margin-left:auto">' + Api.fmtTime(event.at) + "</span></div>" +
        "<div>" + Api.escapeHtml(event.message) + "</div>" +
      "</li>";
    }).join("");
  }

  window.Panels = {
    renderTasks: renderTasks,
    renderGrants: renderGrants,
    renderSources: renderSources,
    renderAudit: renderAudit,
    statusLabel: statusLabel
  };
})();
