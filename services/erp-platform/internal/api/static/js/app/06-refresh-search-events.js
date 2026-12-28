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
    const applyApiDate = (e) => {
      const val = String(e.target.value || "").trim();
      if (val !== "" && !/^(19|20)\d{2}-\d{2}-\d{2}$/.test(val)) return;
      if (state.apiModuleDate === val && e.type === "input") return;
      state.apiModuleDate = val;
      state.apiModulePage = 1;
      renderApiModuleDevice();
    };
    $("apiModuleDateSearch").addEventListener("input", applyApiDate);
    $("apiModuleDateSearch").addEventListener("change", applyApiDate);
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
        notify_email: ($("thresholdEmailInput")?.value || "").trim().toLowerCase(),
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
            email: ($("erpModRegEmail")?.value || "").trim().toLowerCase(),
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
