  function rerenderAllViews(opts = {}) {
    if (!state.dash) return;
    const prevX = window.scrollX;
    const prevY = window.scrollY;
    const allTabs = ["overview", "telemetry", "forecast", "fields", "assets", "incidents", "audit", "api-module"];
    allTabs.forEach((t) => {
      if (t !== state.activeTab) state.dirtyTabs.add(t);
    });
    renderTabByName(state.activeTab, opts);
    state.dirtyTabs.delete(state.activeTab);
    // Keep incident sidebar badge up to date without re-rendering hidden panels
    const openInc = (state.incidents || []).filter((i) => i.status === "OPEN").length;
    const incBadge = $("u417IncidentBadge");
    if (incBadge) {
      incBadge.textContent = String(openInc);
      incBadge.hidden = openInc <= 0;
    }
    const activePanel = $(`tab-${state.activeTab}`) || document;
    window.ERPIcons.refresh(activePanel);
    if (Math.abs(window.scrollY - prevY) > 2) {
      window.scrollTo(prevX, prevY);
    }
  }

  let isRefreshingAll = false;
  let pendingRefreshAll = false;
  let lastBgRefreshMs = 0;
  const TABLE_BG_REFRESH_MS = 60000;

  async function refreshAll(opts = {}) {
    if (opts && opts.background) {
      if (document.hidden) return;
      const nowMs = Date.now();
      if (nowMs - lastBgRefreshMs < TABLE_BG_REFRESH_MS) return;
      lastBgRefreshMs = nowMs;
    } else {
      lastBgRefreshMs = Date.now();
    }
    if (opts.forceHistory) state.historyLoadedForProject = "";
    if (isRefreshingAll) {
      pendingRefreshAll = true;
      return;
    }
    isRefreshingAll = true;
    try {
      await _refreshAllInternal();
    } finally {
      isRefreshingAll = false;
      if (pendingRefreshAll) {
        pendingRefreshAll = false;
        refreshAll().catch(console.error);
      }
    }
  }

  async function _refreshAllInternal() {
    const q = state.projectId ? `?project_id=${encodeURIComponent(state.projectId)}` : "";
    const dash = await api(`/api/erp/v1/dashboard${q}`);
    state.dash = dash;
    if (!state.projectId && dash.active_project_id) state.projectId = dash.active_project_id;

    const sel = $("projectSelect");
    if (sel.options.length !== (dash.projects || []).length) {
      sel.innerHTML = (dash.projects || []).map((p) => `<option value="${escapeHtml(p.id)}">${escapeHtml(formatWorkspaceLabel(p))}</option>`).join("");
    }
    sel.value = state.projectId;

    const pq = `?project_id=${encodeURIComponent(state.projectId)}`;
    const accessSeq = ++accessFetchSeq;
    const needsHistory = state.historyLoadedForProject !== state.projectId;
    const [fields, assets, policies, alertHistory, incidents, forecast, audit, hist, sec, modCatalog, tokenPol, accessSum, dailyRep] = await Promise.all([
      api(`/api/erp/v1/fields${pq}`),
      api(`/api/erp/v1/assets${pq}`),
      api(`/api/erp/v1/alerts/policies${pq}`),
      api(`/api/erp/v1/alerts/history${pq}`),
      api(`/api/erp/v1/incidents${pq}`),
      api(`/api/erp/v1/forecast${pq}`),
      api(`/api/erp/v1/audit?limit=200`),
      needsHistory ? api(`/api/erp/v1/telemetry/history${pq}&hours=720`).catch(() => ({ data: [] })) : Promise.resolve(null),
      api(`/api/erp/v1/security/status`).catch(() => dash.security || null),
      api(`/api/tbsgagtech/v1/modules/catalog`).catch(() => ({ devices: [], forecasts: [] })),
      api(`/api/erp/v1/tokens/policy`).catch(() => null),
      api(buildAccessSummaryUrl()).catch(() => null),
      api(`/api/erp/v1/reports/daily`).catch(() => null),
    ]);

    state.fields = fields.data || [];
    state.assets = assets.data || [];
    state.policies = policies.data || [];
    state.alertHistory = alertHistory.data || [];
    state.incidents = incidents.data || [];
    state.forecast = forecast;
    state.audit = audit.data || [];
    state.security = sec;
    state.moduleCatalog = modCatalog || { devices: [], forecasts: [] };
    if (tokenPol) {
      state.tokenPolicy = tokenPol.policy || null;
      state.tokenHistory = tokenPol.history || [];
    }
    const isCurrentAccess = accessSeq === accessFetchSeq;
    if (accessSum && isCurrentAccess) state.accessSummary = accessSum;
    if (dailyRep) state.dailyReports = dailyRep;

    if (!state.routeApplied) {
      state.routeApplied = true;
      const prevProj = state.projectId;
      applyRouteFromLocation();
      if (state.projectId && state.projectId !== prevProj) {
        return _refreshAllInternal();
      }
    }

    if (hist && Array.isArray(hist.data)) {
      ingestHistoryReadings(hist.data);
      state.historyLoadedForProject = state.projectId;
    }
    (dash.snapshots || []).forEach((s) => recordDeviceSnapshotSeries(s, []));

    rerenderAllViews({ skipAccessMonitor: !isCurrentAccess });
  }

  function buildSearchCatalog() {
    const items = [];
    (state.dash?.devices || []).forEach((d) => items.push({ kind: "DEVICE", label: d.name, sub: `${d.external_id} · ${d.source_code}`, id: d.id }));
    state.fields.forEach((f) => items.push({ kind: "FIELD", label: f.name, sub: f.address || f.category, tab: "fields" }));
    state.assets.forEach((a) => items.push({ kind: "ASSET", label: a.name, sub: a.asset_type, tab: "assets" }));
    state.policies.forEach((p) => items.push({ kind: "POLICY", label: p.name, sub: `${p.priority} · ${p.status}`, tab: "incidents" }));
    return items;
  }

  function openSearch() {
    const modal = $("searchModal");
    const inp = $("quickSearchInput");
    modal.classList.add("open");
    inp.value = "";
    const catalog = buildSearchCatalog();
    const onSelect = (hit) => {
      modal.classList.remove("open");
      if (hit.kind === "DEVICE") openInspectorForDevice(hit.id);
      else if (hit.tab) switchTab(hit.tab);
    };
    window.ERPInspector.renderQuickSearch("", catalog, onSelect);
    inp.oninput = () => window.ERPInspector.renderQuickSearch(inp.value, catalog, onSelect);
    setTimeout(() => inp.focus(), 30);
  }

  // Event Listeners
  document.querySelectorAll(".nav-item").forEach((btn) => btn.addEventListener("click", () => switchTab(btn.dataset.tab)));
  $("projectSelect").addEventListener("change", (e) => {
    state.projectId = e.target.value;
    state.selectedDeviceId = "";
    state.selectedMetricFilter = "ALL";
    state.apiModuleDeviceId = "";
    state.apiModulePage = 1;
    refreshAll();
  });

  document.querySelectorAll(".mode-tab-btn[data-api-mode]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.apiModuleMode = btn.dataset.apiMode;
      state.apiModulePage = 1;
      renderApiModuleDevice();
    });
  });

  if ($("apiModuleDeviceSelect")) {
    $("apiModuleDeviceSelect").addEventListener("change", (e) => {
      state.apiModuleDeviceId = e.target.value;
      state.apiModuleMetric = "";
      state.apiModulePage = 1;
      renderApiModuleDevice();
    });
  }

  if ($("apiModuleDateSearch")) {
    $("apiModuleDateSearch").addEventListener("change", (e) => {
      state.apiModuleDate = String(e.target.value || "").trim();
      state.apiModulePage = 1;
      renderApiModuleDevice();
    });
  }

  if ($("apiModuleDateClearBtn")) {
    $("apiModuleDateClearBtn").addEventListener("click", () => {
      state.apiModuleDate = "";
      state.apiModulePage = 1;
      const inputEl = $("apiModuleDateSearch");
      if (inputEl) inputEl.value = "";
      renderApiModuleDevice();
    });
  }

  if ($("createCompositeBtn")) {
    $("createCompositeBtn").addEventListener("click", async () => {
      const deviceTokens = Array.from(state.compositeSelectedDevices);
      const forecastTokens = Array.from(state.compositeSelectedForecasts);
      if (!deviceTokens.length && !forecastTokens.length) {
        notifyToast("warn", "Chưa chọn dữ liệu", "Vui lòng tích chọn ít nhất 1 thiết bị hoặc 1 điểm dự báo");
        return;
      }
      const btn = $("createCompositeBtn");
      btn.disabled = true;
      try {
        const titleVal = ($("compositeTitleInput")?.value || "").trim();
        const result = await api("/api/tbsgagtech/v1/modules/composite", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            title: titleVal,
            device_tokens: deviceTokens,
            forecast_tokens: forecastTokens,
          }),
        });
        state.compositeResult = result;
        state.compositeActiveBundle = null;
        state.savedCompositesPage = 1;
        await refreshSavedComposites();
        renderApiModuleDevice();
        await loadCompositeDetailBundle(result.token).catch(() => {});
        $("savedCompositesCard")?.scrollIntoView({ behavior: "smooth", block: "start" });
        notifyToast("success", "Đã tạo & lưu API Tổng hợp", `${result.device_count} thiết bị · ${result.forecast_count} dự báo`);
      } catch (err) {
        notifyToast("error", "Không thể tạo API Tổng hợp", err.message);
      } finally {
        btn.disabled = false;
      }
    });
  }

  if ($("apiModuleApiUrlPreview")) {
    $("apiModuleApiUrlPreview").addEventListener("click", () => { openThresholdModal().catch(() => {}); });
    $("apiModuleApiUrlPreview").addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        openThresholdModal().catch(() => {});
      }
    });
  }
  if ($("openThresholdModalBtn")) {
    $("openThresholdModalBtn").addEventListener("click", () => { openThresholdModal().catch(() => {}); });
  }
  if ($("closeThresholdModalBtn")) {
    $("closeThresholdModalBtn").addEventListener("click", () => { $("thresholdModal")?.classList.remove("open"); });
  }
  if ($("thresholdForm")) {
    $("thresholdForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const modal = $("thresholdModal");
      const moduleToken = modal?.dataset.moduleToken || "";
      const moduleLabel = modal?.dataset.moduleLabel || "";
      const minRaw = $("thresholdMinInput")?.value;
      const maxRaw = $("thresholdMaxInput")?.value;
      const payload = {
        module_token: moduleToken,
        module_label: moduleLabel,
        metric: $("thresholdMetricSelect")?.value || "",
        condition: $("thresholdConditionSelect")?.value || "out_of_range",
        min_value: minRaw !== "" ? Number(minRaw) : null,
        max_value: maxRaw !== "" ? Number(maxRaw) : null,
        notify_email: ($("thresholdEmailInput")?.value || "").trim(),
        cooldown_min: Number($("thresholdCooldownInput")?.value || 30),
      };
      try {
        await api("/api/tbsgagtech/v1/modules/thresholds", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        $("thresholdFeedback").textContent = "Đã lưu ngưỡng cảnh báo email thành công.";
        await refreshThresholdRules(moduleToken);
        notifyToast("success", "Đã lưu ngưỡng cảnh báo", payload.notify_email);
      } catch (err) {
        $("thresholdFeedback").textContent = err.message;
        notifyToast("error", "Không thể lưu ngưỡng", err.message);
      }
    });
  }
  if ($("refreshModulesAuditBtn")) {
    $("refreshModulesAuditBtn").addEventListener("click", () => refreshPhase2Governance().catch(() => {}));
  }
  if ($("refreshModuleUsersBtn")) {
    $("refreshModuleUsersBtn").addEventListener("click", () => refreshPhase2Governance().catch(() => {}));
  }
  if ($("erpCompositeThresholdBtn")) {
    $("erpCompositeThresholdBtn").addEventListener("click", () => openThresholdModal().catch(() => {}));
  }
  if ($("erpCompareSourceA")) {
    $("erpCompareSourceA").addEventListener("change", () => {
      const srcs = buildErpCompareSources(state.compositeActiveBundle);
      fillErpCompareMetricSelect($("erpCompareMetricA"), srcs.find((s) => s.id === $("erpCompareSourceA").value));
    });
  }
  if ($("erpCompareSourceB")) {
    $("erpCompareSourceB").addEventListener("change", () => {
      const srcs = buildErpCompareSources(state.compositeActiveBundle);
      fillErpCompareMetricSelect($("erpCompareMetricB"), srcs.find((s) => s.id === $("erpCompareSourceB").value));
    });
  }
  if ($("erpAddComparePairBtn")) {
    $("erpAddComparePairBtn").addEventListener("click", () => {
      const sourceA = $("erpCompareSourceA")?.value || "";
      const metricA = $("erpCompareMetricA")?.value || "";
      const sourceB = $("erpCompareSourceB")?.value || "";
      const metricB = $("erpCompareMetricB")?.value || "";
      if (!sourceA || !metricA || !sourceB || !metricB) {
        notifyToast("warn", "Thiếu lựa chọn", "Vui lòng chọn đầy đủ Nguồn A/B và thông số để so sánh.");
        return;
      }
      state.erpComparePairs.push({
        id: `ecmp-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        sourceA,
        metricA,
        sourceB,
        metricB,
      });
      state.erpComparePage = Math.ceil(state.erpComparePairs.length / PAGE_SIZE);
      renderErpCompositeComparison(state.compositeActiveBundle);
    });
  }
  if ($("erpSaveComparePairsBtn")) {
    $("erpSaveComparePairsBtn").addEventListener("click", async () => {
      const tok = state.compositeActiveBundle?.token || "";
      if (!tok) {
        notifyToast("warn", "Chưa chọn API Tổng hợp", "Vui lòng chọn một API Tổng hợp trước khi lưu.");
        return;
      }
      const pairs = state.erpComparePairs.map((p) => ({
        id: p.id,
        source_a: p.sourceA,
        metric_a: p.metricA,
        source_b: p.sourceB,
        metric_b: p.metricB,
      }));
      try {
        const res = await api("/api/tbsgagtech/v1/modules/composite/compare-pairs", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ module_token: tok, pairs }),
        });
        state.compositeActiveBundle.compare_pairs = res.compare_pairs || pairs;
        notifyToast("success", "Đã lưu cặp so sánh", `${res.count ?? pairs.length} cặp đã được lưu cố định.`);
      } catch (err) {
        notifyToast("error", "Lưu cặp so sánh thất bại", err.message);
      }
    });
  }
  if ($("erpExportCompareExcelBtn")) {
    $("erpExportCompareExcelBtn").addEventListener("click", () => {
      const tok = state.compositeActiveBundle?.token || "";
      if (!tok) {
        notifyToast("warn", "Chưa chọn API Tổng hợp", "Vui lòng chọn một API Tổng hợp trước khi xuất Excel.");
        return;
      }
      const url = `/api/tbsgagtech/v1/modules/composite/compare/export.csv?token=${encodeURIComponent(tok)}&hours=720`;
      window.open(url, "_blank", "noopener");
      notifyToast("info", "Đang xuất file Excel", "File CSV chuẩn UTF-8 BOM sẽ tự tải xuống.");
    });
  }
  if ($("importTelemetryCsvBtn") && $("importTelemetryCsvInput")) {
    $("importTelemetryCsvBtn").addEventListener("click", () => $("importTelemetryCsvInput").click());
    $("importTelemetryCsvInput").addEventListener("change", async (ev) => {
      const file = ev.target.files?.[0];
      if (!file) return;
      const fd = new FormData();
      fd.append("file", file);
      try {
        const pq = state.projectId ? `?project_id=${encodeURIComponent(state.projectId)}` : "";
        const resp = await fetch(`/api/erp/v1/telemetry/import-csv${pq}`, { method: "POST", body: fd });
        const data = await resp.json().catch(() => ({}));
        if (!resp.ok) throw new Error(data.detail || `HTTP ${resp.status}`);
        notifyToast("success", "Đã nhập CSV thiết bị", `${data.rows_parsed || 0} dòng (${data.readings_inserted || 0} bản ghi mới) cho ${data.device_name || data.external_id}`);
        await refreshAll({ forceHistory: true });
      } catch (err) {
        notifyToast("error", "Nhập CSV thất bại", err.message);
      } finally {
        ev.target.value = "";
      }
    });
  }
  if ($("erpCompositeRegForm")) {
    $("erpCompositeRegForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const tok = state.compositeResult?.token || "";
      if (!tok) return;
      if ($("erpModRegMsg")) $("erpModRegMsg").textContent = "Đang đăng ký...";
      if ($("erpModRegPreviewBox")) $("erpModRegPreviewBox").hidden = true;
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/users/register", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: tok,
            full_name: ($("erpModRegName")?.value || "").trim(),
            email: ($("erpModRegEmail")?.value || "").trim(),
            password: $("erpModRegPassword")?.value || "",
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        if ($("erpModRegMsg")) $("erpModRegMsg").textContent = data.message || "Đăng ký thành công (kích hoạt trong 24 giờ).";
        if (data.activation_preview_url && $("erpModRegPreviewBox") && $("erpModRegPreviewLink")) {
          $("erpModRegPreviewLink").href = data.activation_preview_url;
          $("erpModRegPreviewBox").hidden = false;
        }
        await refreshPhase2Governance();
        renderErpCompositeUsers();
      } catch (err) {
        if ($("erpModRegMsg")) $("erpModRegMsg").textContent = err.message;
      }
    });
  }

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

  document.querySelectorAll(".map-btn-group").forEach((grp) => {
    const t = grp.dataset.mapTarget;
    const engine = t === "overview" ? overviewMap : t === "apimodule" ? apiModuleMap : fullMap;
    grp.addEventListener("click", (e) => {
      const btn = e.target.closest("button");
      if (!btn) return;
      if (btn.dataset.fit) { engine.fitBounds(); return; }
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
