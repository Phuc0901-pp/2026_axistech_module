(function () {
  "use strict";

  document.addEventListener("contextmenu", function (e) {
    e.preventDefault();
  }, true);

  document.addEventListener("keydown", function (e) {
    var key = String(e.key || "").toUpperCase();
    var isDevTools =
      e.key === "F12" ||
      e.keyCode === 123 ||
      ((e.ctrlKey || e.metaKey) && e.shiftKey && (key === "I" || key === "J" || key === "C")) ||
      (e.metaKey && e.altKey && (key === "I" || key === "J" || key === "C" || key === "U")) ||
      (e.ctrlKey && !e.shiftKey && !e.altKey && key === "U");

    if (isDevTools) {
      e.preventDefault();
      e.stopPropagation();
    }
  }, true);

  var versionMeta = document.querySelector('meta[name="app-build-version"]');
  var currentVer = versionMeta ? String(versionMeta.getAttribute("content") || "").trim() : "";
  var versionChecking = false;

  function clearStaleCachesAndReload(nextVer) {
    try {
      if (window.sessionStorage) window.sessionStorage.setItem("axs_reloaded_ver", nextVer);
    } catch (_) {}
    if (window.caches && typeof window.caches.keys === "function") {
      window.caches.keys()
        .then(function (keys) {
          return Promise.all(keys.map(function (k) { return window.caches.delete(k); }));
        })
        .catch(function () {})
        .finally(function () { window.location.reload(); });
    } else {
      window.location.reload();
    }
  }

  function checkAppVersion() {
    if (versionChecking || typeof window.fetch !== "function") return;
    versionChecking = true;
    window.fetch("/api/erp/v1/version?t=" + Date.now(), { cache: "no-store" })
      .then(function (res) { return res.ok ? res.json() : null; })
      .then(function (data) {
        var nextVer = data && data.version ? String(data.version).trim() : "";
        if (!nextVer) return;
        if (!currentVer) {
          currentVer = nextVer;
          return;
        }
        if (nextVer !== currentVer) {
          var alreadyReloaded = "";
          try {
            alreadyReloaded = window.sessionStorage ? (window.sessionStorage.getItem("axs_reloaded_ver") || "") : "";
          } catch (_) {}
          if (alreadyReloaded !== nextVer) {
            clearStaleCachesAndReload(nextVer);
          }
        }
      })
      .catch(function () {})
      .finally(function () { versionChecking = false; });
  }

  window.setTimeout(checkAppVersion, 2000);
  window.setInterval(checkAppVersion, 30000);
  document.addEventListener("visibilitychange", function () {
    if (document.visibilityState === "visible") checkAppVersion();
  });
  window.addEventListener("pageshow", function (ev) {
    if (ev && ev.persisted) checkAppVersion();
  });
})();
