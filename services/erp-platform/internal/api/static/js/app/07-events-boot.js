  if ($("tourGuideBtn") && window.ERPGuidedTour) {
    $("tourGuideBtn").addEventListener("click", () => {
      window.ERPGuidedTour.start([
        {
          selector: "#u417-erp-sb",
          title: "Điều hướng phân hệ (5 mục/trang)",
          body: "Dùng thanh bên để chuyển nhanh giữa Tổng quan, Dự báo, Vùng canh tác, Thiết bị, API Module Device và Bảo mật. Phân trang giữ gọn 5 mục mỗi trang.",
        },
        {
          selector: "#projectSelect",
          title: "Chọn dự án & Đồng bộ dữ liệu",
          body: "Chọn không gian dự án AxisTech để nạp toàn bộ thiết bị, ranh giới GeoJSON và dữ liệu dự báo thời tiết tương ứng.",
        },
        {
          selector: "#syncBtn",
          title: "Làm mới tức thì & Chỉ báo cập nhật",
          body: "Nhấn Sync Now khi cần kéo dữ liệu mới nhất. Khi có bản ghi mới trong lúc bạn cuộn xuống bảng, nút này sẽ báo chấm đỏ nhấp nháy.",
        },
        {
          selector: ".api-module-mode-tabs",
          title: "API Module Device (Devices · Forecast · Tổng hợp)",
          body: "Chọn Devices xem từng cảm biến (đủ 12+ kênh gồm Hướng gió), Forecast xem dự báo, hoặc Tổng hợp để gộp n thiết bị + n dự báo thành 1 API duy nhất.",
          beforeShow: () => switchTab("api-module"),
        },
        {
          selector: "#apiModuleMap",
          title: "Bản đồ vệ tinh đa điểm GPS",
          body: "Ở chế độ Tổng hợp, bản đồ hiển thị đồng thời toàn bộ ghim GPS của thiết bị và điểm dự báo đã chọn kèm ranh giới GeoJSON.",
        },
        {
          selector: "#apiModuleDateSearch",
          title: "Tìm kiếm đồng bộ theo ngày & Đồ thị tương tác",
          body: "Chọn ngày để lọc đồng thời cả bảng dữ liệu lẫn đồ thị (UTC+7). Đồ thị hỗ trợ 1 ngày/7 ngày/1 tháng, zoom, phóng to và cảnh báo biến động theo thời gian thực.",
        },
      ], { storageKey: "axs_erp_tour_v1" });
    });
  }

  $("syncBtn").addEventListener("click", async () => {
    const syncBtn = $("syncBtn");
    if (syncBtn) syncBtn.disabled = true;
    const toastId = notifyToast("loading", "Đang đồng bộ dữ liệu...", "AxisStream HQ -> ERP");
    try {
      await api("/api/erp/v1/sync/now", { method: "POST" });
      await refreshAll();
      updateToast(toastId, {
        type: "success",
        message: "Đồng bộ hoàn tất",
        detail: $("syncMeta")?.textContent || "Dữ liệu thiết bị & dự báo đã cập nhật",
      });
    } catch (err) {
      $("errorBanner").textContent = `Manual sync error: ${err.message}`;
      $("errorBanner").style.display = "block";
      updateToast(toastId, {
        type: "error",
        message: "Đồng bộ thất bại",
        detail: err.message,
      });
    } finally {
      if (syncBtn) syncBtn.disabled = false;
    }
  });

  const themeBtnEl = $("themeBtn");
  if (themeBtnEl && window.ERPThemeToggle && typeof window.ERPThemeToggle.mount === "function") {
    window.ERPThemeToggle.mount(themeBtnEl, {
      getTheme: () => state.theme,
      onToggle: (nextTheme) => {
        state.theme = nextTheme;
        localStorage.setItem("axs_theme", state.theme);
        document.documentElement.dataset.theme = state.theme;
      },
    });
  } else if (themeBtnEl) {
    themeBtnEl.addEventListener("click", () => {
      state.theme = state.theme === "dark" ? "light" : "dark";
      localStorage.setItem("axs_theme", state.theme);
      document.documentElement.dataset.theme = state.theme;
    });
  }

  let mapFsState = null;
  function closeMapFullscreen() {
    if (!mapFsState) return;
    const { cardEl, engine, btnEl, backdrop, placeholder } = mapFsState;
    mapFsState = null;
    cardEl.classList.remove("is-map-fullscreen");
    if (placeholder && placeholder.parentNode) {
      placeholder.parentNode.insertBefore(cardEl, placeholder);
      placeholder.remove();
    }
    backdrop.remove();
    document.body.style.overflow = "";
    if (btnEl) {
      btnEl.setAttribute("aria-label", "Phóng to bản đồ");
      btnEl.innerHTML = `<i data-lucide="expand"></i><span>Phóng to</span>`;
    }
    if (window.ERPIcons) window.ERPIcons.refresh();
    if (engine) { engine.invalidateSize(); setTimeout(() => engine.invalidateSize(), 220); }
  }
  function toggleMapFullscreen(cardEl, engine, btnEl) {
    if (!cardEl) return;
    if (cardEl.classList.contains("is-map-fullscreen")) { closeMapFullscreen(); return; }
    if (mapFsState) closeMapFullscreen();
    const backdrop = document.createElement("div");
    backdrop.className = "map-fs-backdrop";
    backdrop.addEventListener("click", closeMapFullscreen);
    const placeholder = document.createComment("map-fs-placeholder");
    if (cardEl.parentNode) cardEl.parentNode.insertBefore(placeholder, cardEl);
    document.body.appendChild(backdrop);
    document.body.appendChild(cardEl);
    cardEl.classList.add("is-map-fullscreen");
    document.body.style.overflow = "hidden";
    if (btnEl) {
      btnEl.setAttribute("aria-label", "Thu nhỏ bản đồ");
      btnEl.innerHTML = `<i data-lucide="minimize-2"></i><span>Thu nhỏ</span>`;
    }
    mapFsState = { cardEl, engine, btnEl, backdrop, placeholder };
    if (window.ERPIcons) window.ERPIcons.refresh();
    if (engine) { engine.invalidateSize(); setTimeout(() => engine.invalidateSize(), 220); }
  }

  document.querySelectorAll(".map-btn-group").forEach((grp) => {
    const t = grp.dataset.mapTarget;
    const engine = t === "overview" ? overviewMap : t === "apimodule" ? apiModuleMap : fullMap;
    grp.addEventListener("click", (e) => {
      const btn = e.target.closest("button");
      if (!btn) return;
      if (btn.dataset.fit) { engine.fitBounds(); return; }
      if (btn.dataset.expand) { toggleMapFullscreen(btn.closest(".card"), engine, btn); return; }
      if (btn.dataset.layer) {
        grp.querySelectorAll("button[data-layer]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        engine.setBaseLayer(btn.dataset.layer);
      }
    });
  });

  $("chkFields").addEventListener("change", (e) => fullMap.setLayerVisibility("fields", e.target.checked));
  $("chkDevices").addEventListener("change", (e) => fullMap.setLayerVisibility("devices", e.target.checked));
  $("chkAssets").addEventListener("change", (e) => fullMap.setLayerVisibility("assets", e.target.checked));

  $("closeDrawerBtn").addEventListener("click", () => $("deviceDrawer").classList.remove("open"));
  $("deviceDrawer").addEventListener("click", (e) => { if (e.target.id === "deviceDrawer") $("deviceDrawer").classList.remove("open"); });

  $("quickSearchBtn").addEventListener("click", openSearch);
  $("closeSearchBtn").addEventListener("click", () => $("searchModal").classList.remove("open"));
  $("searchModal").addEventListener("click", (e) => { if (e.target.id === "searchModal") $("searchModal").classList.remove("open"); });

  document.addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === "k") { e.preventDefault(); openSearch(); }
    if (e.key === "Escape") {
      closeMapFullscreen();
      $("searchModal").classList.remove("open");
      $("deviceDrawer").classList.remove("open");
    }
  });

  document.body.addEventListener("click", async (e) => {
    const btn = e.target.closest("button[data-act]");
    if (!btn) return;
    const actionName = btn.dataset.act;
    const toastId = notifyToast("loading", `Đang xử lý sự cố (${actionName})...`, btn.dataset.id || "");
    try {
      await api(`/api/erp/v1/incidents/${btn.dataset.id}/${actionName}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ actor: "erp-operator", notes: `Action ${actionName} via Operations Console` }),
      });
      await refreshAll();
      updateToast(toastId, {
        type: "success",
        message: `Đã cập nhật sự cố (${actionName})`,
        detail: `Incident ${btn.dataset.id}`,
      });
    } catch (err) {
      updateToast(toastId, {
        type: "error",
        message: `Không thể ${actionName} sự cố`,
        detail: err.message,
      });
    }
  });

  const es = new EventSource("/api/erp/v1/events");
  es.addEventListener("connected", () => {
    $("sseStatus").innerHTML = `<i data-lucide="radio"></i><span>SSE LIVE STREAM</span>`;
    $("sseStatus").className = "status-pill live";
    window.ERPIcons.refresh();
  });
  es.addEventListener("sync_update", () => refreshAll({ background: true }));
  es.addEventListener("incident_update", () => refreshAll());
  es.onerror = () => {
    $("sseStatus").innerHTML = `<i data-lucide="radio"></i><span>SSE RECONNECTING</span>`;
    $("sseStatus").className = "status-pill connecting";
    window.ERPIcons.refresh();
  };

  const copyUrlToClipboard = (btnEl, relativeUrl, toastLabel = "Đã sao chép liên kết") => {
    const full = `${window.location.origin}${relativeUrl}`;
    if (window.ERPCopyButton && typeof window.ERPCopyButton.copy === "function") {
      window.ERPCopyButton.copy(full).catch(() => {});
    } else if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(full).catch(() => {});
    }
    notifyToast("success", toastLabel, full);
    if (btnEl) {
      const span = btnEl.querySelector("span");
      const orig = span ? span.textContent : "";
      if (span) span.textContent = "Copied!";
      setTimeout(() => { if (span) span.textContent = orig; }, 1400);
    }
  };
  if ($("copyApiUrlBtn")) $("copyApiUrlBtn").addEventListener("click", () => copyUrlToClipboard($("copyApiUrlBtn"), resolveCurrentModuleShare().apiUrl, "Đã sao chép API URL"));
  if ($("copyPageUrlBtn")) $("copyPageUrlBtn").addEventListener("click", () => copyUrlToClipboard($("copyPageUrlBtn"), resolveCurrentModuleShare().pageUrl, "Đã sao chép Page URL"));
  if ($("copyEmbedUrlBtn")) $("copyEmbedUrlBtn").addEventListener("click", () => copyUrlToClipboard($("copyEmbedUrlBtn"), resolveCurrentModuleShare().embedUrl, "Đã sao chép Embed URL"));

  function setTokenFeedback(msg, isError = false) {
    const fb = $("tokenActionFeedback");
    if (!fb) return;
    fb.className = `kpi-sub phase2-feedback ${isError ? "err" : "ok"}`;
    fb.textContent = msg;
  }

  async function handleSaveTokenPolicy() {
    const ttlDays = Number($("tokenTtlSelect")?.value ?? 7);
    const btn = $("saveTokenPolicyBtn");
    if (btn) btn.disabled = true;
    const toastId = notifyToast("loading", "Đang lưu chu kỳ Reset Token...", ttlDays > 0 ? `Mỗi ${ttlDays} ngày` : "Chỉ reset thủ công");
    try {
      const res = await api("/api/erp/v1/tokens/policy", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ttl_days: ttlDays, auto_rotate_enabled: ttlDays > 0 }),
      });
      if (res?.policy) state.tokenPolicy = res.policy;
      const msg = ttlDays > 0
        ? `Đã lưu chu kỳ tự động reset: mỗi ${ttlDays} ngày (Gen #${res?.policy?.generation || state.tokenPolicy?.generation || 1}).`
        : `Đã tắt tự động reset — chuyển sang chế độ chỉ reset thủ công.`;
      setTokenFeedback(msg);
      await refreshAll();
      updateToast(toastId, {
        type: "success",
        message: "Đã lưu chu kỳ Reset Token",
        detail: msg,
      });
    } catch (err) {
      setTokenFeedback(`Không thể lưu chu kỳ token: ${err.message}`, true);
      updateToast(toastId, {
        type: "error",
        message: "Không thể lưu chu kỳ token",
        detail: err.message,
      });
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function handleRotateTokenNow(triggerBtn) {
    if (triggerBtn) triggerBtn.disabled = true;
    const span = triggerBtn ? triggerBtn.querySelector("span") : null;
    const origText = span ? span.textContent : "";
    const toastId = notifyToast("loading", "Đang reset toàn bộ Token API...", "Vô hiệu hóa các URL cũ");
    try {
      const res = await api("/api/erp/v1/tokens/rotate", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason: "Manual reset from Module Axistech UI" }),
      });
      if (res?.policy) state.tokenPolicy = res.policy;
      const newGen = res?.policy?.generation || state.tokenPolicy?.generation || "";
      setTokenFeedback(`Đã reset toàn bộ Token API sang Gen #${newGen}. Các URL cũ đã bị vô hiệu hóa.`);
      await refreshAll();
      updateToast(toastId, {
        type: "success",
        message: `Đã reset Token API → Gen #${newGen}`,
        detail: "Các URL cũ đã bị vô hiệu hóa",
      });
      if (span) {
        span.textContent = `Gen #${newGen} OK`;
        setTimeout(() => { span.textContent = origText; }, 1600);
      }
    } catch (err) {
      setTokenFeedback(`Không thể reset token: ${err.message}`, true);
      updateToast(toastId, {
        type: "error",
        message: "Không thể reset Token API",
        detail: err.message,
      });
    } finally {
      if (triggerBtn) triggerBtn.disabled = false;
    }
  }

  if ($("saveTokenPolicyBtn")) $("saveTokenPolicyBtn").addEventListener("click", handleSaveTokenPolicy);
  if ($("rotateTokenNowBtn")) $("rotateTokenNowBtn").addEventListener("click", () => handleRotateTokenNow($("rotateTokenNowBtn")));
  if ($("quickRotateTokenBtn")) $("quickRotateTokenBtn").addEventListener("click", () => handleRotateTokenNow($("quickRotateTokenBtn")));

  if ($("refreshAccessBtn")) {
    $("refreshAccessBtn").addEventListener("click", async () => {
      const btn = $("refreshAccessBtn");
      btn.disabled = true;
      try {
        await fetchAccessSummaryPage();
      } finally {
        btn.disabled = false;
      }
    });
  }

  if ($("sendDailyReportBtn")) {
    $("sendDailyReportBtn").addEventListener("click", async () => {
      const btn = $("sendDailyReportBtn");
      const span = btn.querySelector("span");
      const orig = span ? span.textContent : "";
      btn.disabled = true;
      if (span) span.textContent = "Đang tạo báo cáo...";
      const toastId = notifyToast("loading", "Đang tạo / gửi báo cáo Email...", "07:00 UTC+7");
      try {
        const res = await api("/api/erp/v1/reports/send-now", { method: "POST" });
        if (res?.report?.id) state.selectedReportId = res.report.id;
        if (res?.report?.body_html && $("dailyReportPreviewFrame")) {
          $("dailyReportPreviewFrame").srcdoc = res.report.body_html;
        }
        await refreshAll();
        const modeLabel = res?.report?.delivery_mode || "DRY_RUN_PREVIEW";
        updateToast(toastId, {
          type: "success",
          message: "Đã tạo / xem trước báo cáo Email",
          detail: `${modeLabel}${res?.report?.subject ? " · " + res.report.subject : ""}`,
        });
        if (span) {
          span.textContent = "Đã tạo preview!";
          setTimeout(() => { span.textContent = orig; }, 1600);
        }
      } catch (err) {
        updateToast(toastId, {
          type: "error",
          message: "Lỗi tạo / gửi báo cáo Email",
          detail: err.message,
        });
        if (span) {
          span.textContent = `Lỗi: ${err.message}`;
          setTimeout(() => { span.textContent = orig; }, 2200);
        }
      } finally {
        btn.disabled = false;
      }
    });
  }

  if ($("dailyReportsBody")) {
    $("dailyReportsBody").addEventListener("click", (e) => {
      const row = e.target.closest("tr[data-report-id]");
      if (!row) return;
      const repId = row.dataset.reportId;
      const hit = (state.dailyReports?.reports || []).find((r) => r.id === repId);
      if (hit && hit.body_html && $("dailyReportPreviewFrame")) {
        state.selectedReportId = hit.id;
        $("dailyReportPreviewFrame").srcdoc = hit.body_html;
      }
    });
  }

  window.addEventListener("popstate", () => applyRouteFromLocation());

  let resizeTimer = null;
  const handleViewportReflow = () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      overviewMap.invalidateSize();
      fullMap.invalidateSize();
      apiModuleMap.invalidateSize();
      if (!state.dash) return;
      if (state.activeTab === "overview") renderCascadingStep3();
      else if (state.activeTab === "telemetry") renderTelemetryTrendChart();
      else if (state.activeTab === "forecast" && state.forecast) renderForecast(state.forecast);
      else if (state.activeTab === "api-module") renderApiModuleDevice();
    }, 180);
  };
  window.addEventListener("resize", handleViewportReflow);
  window.addEventListener("orientationchange", handleViewportReflow);

  const isEmbedBoot = new URLSearchParams(window.location.search).get("embed") === "1";
  if ($("logoutBtn")) {
    $("logoutBtn").addEventListener("click", async () => {
      await fetch("/api/auth/logout", { method: "POST" }).catch(() => {});
      window.location.href = "/login";
    });
  }
  wireSidebarTabPager();
  applySidebarTabPage(1, { instant: true });
  window.ERPIcons.refresh();
  if (!isEmbedBoot) {
    fetch("/api/auth/me")
      .then((r) => (r.ok ? r.json() : null))
      .then((authInfo) => {
        if (authInfo && authInfo.authenticated === false) {
          const next = encodeURIComponent(window.location.pathname + window.location.search);
          window.location.href = `/login?next=${next}`;
          return;
        }
        refreshAll().catch(console.error);
      })
      .catch(() => refreshAll().catch(console.error));
  } else {
    refreshAll().catch(console.error);
  }
})();
