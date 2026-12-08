(function () {
  "use strict";

  function $(id) { return document.getElementById(id); }

  var state = {
    filters: [],
    links: [],
    filter: "all",
    pendingIntent: null
  };

  function toast(message, kind) {
    var wrap = $("toast-wrap");
    var el = document.createElement("div");
    el.className = "toast " + (kind || "");
    el.textContent = message;
    wrap.appendChild(el);
    setTimeout(function () {
      el.style.transition = "opacity .25s";
      el.style.opacity = "0";
      setTimeout(function () { el.remove(); }, 260);
    }, 3800);
  }

  var dialog = window.createConfirmDialog({
    toast: toast,
    onConfirmed: function (result) {
      toast("下载任务 " + result.task.id + " 已创建；同一意图的重复点击已合并", "success");
      refreshAll();
    },
    onCanceled: function (result) {
      toast("已取消确认，临时下载地址 " + (result.tokenId || "") + " 已释放，未生成任务", "success");
      refreshAll();
    },
    onDeferred: function () {
      toast("已保留待确认意图；切换过滤条件后可通过「恢复确认」继续", "info");
      loadPending();
    }
  });

  Api.ensureSession().then(function (sid) {
    $("session-badge").textContent = "会话 " + sid;
  }).catch(function () {
    $("session-badge").textContent = "会话初始化失败";
  });

  var SVG = {
    archive: '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="4" rx="1"/><path d="M5 8v11a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8"/><path d="M10 12h4"/></svg>',
    document: '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h6"/></svg>',
    image: '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m4 18 5-5 4 4 3-3 4 4"/></svg>',
    data: '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/></svg>',
    link: '<svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.07 0l3-3a5 5 0 0 0-7.07-7.07l-1.5 1.5"/><path d="M14 11a5 5 0 0 0-7.07 0l-3 3a5 5 0 0 0 7.07 7.07l1.5-1.5"/></svg>'
  };

  function renderFilters() {
    var box = $("filters");
    box.innerHTML = "";
    state.filters.forEach(function (filter) {
      var button = document.createElement("button");
      button.type = "button";
      button.className = "filter-tab";
      button.textContent = filter.label;
      button.setAttribute("role", "tab");
      button.setAttribute("aria-selected", filter.id === state.filter ? "true" : "false");
      button.addEventListener("click", function () {
        if (state.filter === filter.id) { return; }
        state.filter = filter.id;
        loadLinks();
      });
      box.appendChild(button);
    });
  }

  function renderLinks() {
    var list = $("link-list");
    list.innerHTML = "";
    if (!state.links.length) {
      list.innerHTML = '<li class="empty">当前过滤条件下没有链接</li>';
      return;
    }
    state.links.forEach(function (link) {
      var snap = link.snapshot || {};
      var card = document.createElement("li");
      card.className = "link-card";

      var icon = document.createElement("span");
      icon.className = "link-icon";
      icon.setAttribute("aria-hidden", "true");
      icon.style.color = "var(--brand)";
      icon.innerHTML = SVG[link.category] || SVG.link;

      var main = document.createElement("span");
      main.className = "link-main";
      var title = document.createElement("p");
      title.className = "link-title";
      title.textContent = link.title;
      var meta = document.createElement("span");
      meta.className = "link-meta";
      meta.innerHTML =
        '<span class="tag cat-' + Api.escapeHtml(link.category) + '">' + Api.escapeHtml(link.categoryLabel) + "</span>" +
        '<span class="host">' + Api.escapeHtml(snap.domain || "") + "</span>" +
        "<span>" + Api.escapeHtml(snap.fileType || snap.mime || "") + " · " + Api.humanSize(snap.sizeBytes) + "</span>" +
        "<span>来源链 " + ((snap.sourceChain || []).length) + " 跳</span>";
      main.appendChild(title);
      main.appendChild(meta);

      var downloadButton = document.createElement("button");
      downloadButton.type = "button";
      downloadButton.className = "btn btn-primary btn-sm";
      downloadButton.setAttribute("data-download", link.id);
      downloadButton.textContent = "下载";
      downloadButton.addEventListener("click", function () {
        dialog.openPrepare(link.id).catch(function () {});
      });

      card.appendChild(icon);
      card.appendChild(main);
      card.appendChild(downloadButton);
      list.appendChild(card);
    });
  }

  function loadLinks() {
    return Api.request("GET", "/api/links?filter=" + encodeURIComponent(state.filter), undefined, "web-list")
      .then(function (data) {
        state.filters = data.filters || [];
        state.links = data.links || [];
        renderFilters();
        renderLinks();
      })
      .catch(function (err) {
        toast("链接列表加载失败：" + (err.reason || err.message), "error");
      });
  }

  function loadTasks() {
    return Api.request("GET", "/api/tasks", undefined, "web-panel")
      .then(function (data) { Panels.renderTasks(data.tasks || []); })
      .catch(function () {});
  }
  function loadGrants() {
    return Api.request("GET", "/api/grants", undefined, "web-panel")
      .then(function (data) { Panels.renderGrants(data.grants || []); })
      .catch(function () {});
  }
  function loadSources() {
    return Api.mockRequest("GET", "/mockapi/requests")
      .then(function (data) { Panels.renderSources(data.requests || []); })
      .catch(function () {});
  }
  function loadAudit() {
    return Api.request("GET", "/api/audit", undefined, "web-panel")
      .then(function (data) { Panels.renderAudit(data.events || []); })
      .catch(function () {});
  }

  var scenarioLabels = {
    ok: ["场景：正常", ""],
    "fail-meta": ["场景：元数据异常注入（fail-meta）", "error"],
    "fail-token": ["场景：临时地址签发异常（fail-token）", "error"],
    "source-changed": ["场景：来源信息变化", "warn"],
    latency: ["场景：人为延迟", "warn"]
  };
  function setDrillStatus(mode, target) {
    var mapping = scenarioLabels[mode] || ["场景：" + mode, ""];
    var label = mapping[0] + (mode === "source-changed" && target ? " · " + target : "");
    var el = $("drill-status");
    el.textContent = label;
    el.className = "drill-status " + mapping[1];
  }
  function loadScenario() {
    return Api.mockRequest("GET", "/mockapi/scenario")
      .then(function (scenario) { setDrillStatus(scenario.mode, scenario.targetLinkId); })
      .catch(function () {});
  }

  function loadPending() {
    return Api.request("GET", "/api/intents", undefined, "web-panel")
      .then(function (data) {
        var open = (data.intents || []).filter(function (intent) {
          return intent.state === "awaiting_confirmation" || intent.state === "conflict" || intent.state === "confirming";
        });
        state.pendingIntent = open.length ? open[0] : null;
        var bar = $("resume-bar");
        if (state.pendingIntent && !dialog.isOpen()) {
          bar.hidden = false;
          $("resume-text").textContent =
            "有一个待确认的下载意图（" + state.pendingIntent.linkId + " · v" + state.pendingIntent.revision +
            "），切换过滤条件后可恢复操作。";
        } else {
          bar.hidden = true;
        }
      })
      .catch(function () {});
  }

  function refreshAll() {
    return Promise.all([loadTasks(), loadGrants(), loadSources(), loadAudit(), loadPending(), loadScenario()]);
  }

  function applyScenario(body, successMessage) {
    return Api.mockRequest("POST", "/mockapi/scenario", body)
      .then(function (scenario) {
        setDrillStatus(scenario.mode, scenario.targetLinkId);
        toast(successMessage || "演练场景已切换", "info");
        loadSources();
      })
      .catch(function (err) { toast("场景切换失败：" + err.message, "error"); });
  }

  $("drill-source").addEventListener("click", function () {
    var view = dialog.getView();
    var linkId = view && view.snapshot ? view.snapshot.linkId : "link-pack-zip";
    applyScenario({ mode: "source-changed", targetLinkId: linkId },
      "已模拟来源信息变化（" + linkId + "）；点击确认时会重新核验并使旧授权失效");
  });

  $("drill-conflict").addEventListener("click", function () {
    if (dialog.isOpen() && dialog.getView() && dialog.getView().intent) {
      dialog.bumpCurrent().then(function (view) {
        toast("并发版本已提交至 v" + view.revision + "；当前确认框仍是旧版本，点击确认将看到冲突", "warn");
        refreshAll();
      }).catch(function (err) { toast(err.message, "error"); });
      return;
    }
    dialog.openPrepare("link-pack-zip").then(function () {
      return dialog.bumpCurrent();
    }).then(function (view) {
      toast("已打开确认框并制造并发冲突（服务端 v" + view.revision + "）；点击「确认下载」查看冲突提示", "warn");
      refreshAll();
    }).catch(function () {});
  });

  $("drill-fail-meta").addEventListener("click", function () {
    applyScenario({ mode: "fail-meta" }, "已注入元数据异常：获取或确认核验时将返回带原因的错误");
  });

  $("drill-reset").addEventListener("click", function () {
    Api.mockRequest("POST", "/mockapi/scenario/reset", {})
      .then(function () {
        setDrillStatus("ok");
        toast("Mock API 已恢复正常", "success");
        refreshAll();
      })
      .catch(function (err) { toast(err.message, "error"); });
  });

  document.querySelectorAll("[data-modal-drill]").forEach(function (button) {
    button.addEventListener("click", function () {
      var action = button.getAttribute("data-modal-drill");
      var view = dialog.getView();
      if (!view || !view.intent) {
        toast("请先打开下载确认框", "error");
        return;
      }
      var linkId = view.snapshot.linkId;
      if (action === "source") {
        applyScenario({ mode: "source-changed", targetLinkId: linkId }, "已模拟来源变化；点击确认将重新核验并提示");
      } else if (action === "fail") {
        applyScenario({ mode: "fail-meta" }, "已注入异常；点击确认可查看具体原因");
      } else if (action === "conflict") {
        var oldRevision = view.revision;
        dialog.bumpCurrent().then(function (updated) {
          toast("并发版本已提交：当前框仍是 v" + oldRevision + "，服务端为 v" + updated.revision + "；点击确认查看冲突", "warn");
          refreshAll();
        }).catch(function (err) { toast(err.message, "error"); });
      }
    });
  });

  $("resume-btn").addEventListener("click", function () {
    if (state.pendingIntent) {
      dialog.openIntent(state.pendingIntent.id).catch(function () {});
    }
  });

  $("refresh-tasks").addEventListener("click", loadTasks);
  $("refresh-grants").addEventListener("click", loadGrants);
  $("refresh-sources").addEventListener("click", loadSources);
  $("refresh-audit").addEventListener("click", loadAudit);

  loadLinks().then(function () {
    refreshAll();
    setInterval(refreshAll, 5000);
  });
})();
