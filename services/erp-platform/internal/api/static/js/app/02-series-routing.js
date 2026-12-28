  function ingestHistoryReadings(readings = []) {
    const touched = new Set();
    (readings || []).forEach((r) => {
      if (!r || !r.device_id || r.value == null) return;
      const key = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
      const lbl = r.depth_level
        ? `${r.metric} ${r.depth_level * 10}cm`
        : (SINGLE_METRIC_META[r.metric]?.title || r.metric);
      const rawTs = String(r.timestamp_utc || r.recorded_at || "");
      const timeLabel = window.ERPTime.formatShortDateTime(r.timestamp_utc || r.recorded_at, rawTs);
      if (pushSeriesPoint(r.device_id, key, lbl, r.unit || "", timeLabel, r.value, rawTs, true)) {
        touched.add(`${r.device_id}\0${key}`);
      }
    });
    touched.forEach((tk) => {
      const [did, key] = tk.split("\0");
      const { buf, idx } = ensureSeriesBucket(did, key);
      buf.sort((a, b) => (isFinite(a.ms) && isFinite(b.ms) ? a.ms - b.ms : 0));
      if (buf.length > MAX_SERIES_POINTS) {
        const dropped = buf.splice(0, buf.length - MAX_SERIES_POINTS);
        dropped.forEach((dp) => {
          const dk = isFinite(dp.ms) ? `m:${dp.ms}` : `t:${dp.t}`;
          if (idx.get(dk) === dp) idx.delete(dk);
        });
      }
    });
  }

  function openInspectorForDevice(deviceId) {
    const allDevs = state.dash?.devices || [];
    const allSnaps = state.dash?.snapshots || [];
    const device = allDevs.find((x) => x.id === deviceId || x.external_id === deviceId);
    if (!device) return;
    const snapshot = allSnaps.find((s) => s.device_id === device.id);
    window.ERPInspector.openDeviceDrawer(document, {
      device,
      snapshot,
      alerts: state.alertHistory,
      onLocate: (lat, lon) => {
        switchTab("fields");
        setTimeout(() => fullMap.focusCoordinate(lat, lon), 120);
      },
    });
  }

  const overviewMap = new window.SatelliteMapEngine("overviewMap", "overviewCoords", {
    onInspectDevice: openInspectorForDevice,
  });
  const fullMap = new window.SatelliteMapEngine("fullMap", "fullCoords", {
    onInspectDevice: openInspectorForDevice,
  });
  const apiModuleMap = new window.SatelliteMapEngine("apiModuleMap", "apiModuleCoords", {
    onInspectDevice: openInspectorForDevice,
  });

  function resolveCurrentModuleShare() {
    if (state.apiModuleMode === "composite") {
      if (state.compositeResult && state.compositeResult.token) {
        return {
          apiUrl: state.compositeResult.api_url,
          pageUrl: state.compositeResult.ui_url,
          embedUrl: state.compositeResult.embed_url,
        };
      }
      return { apiUrl: "/api/tbsgagtech/v1/modules/composite", pageUrl: "/tbsgagtech/v1/modules", embedUrl: "/tbsgagtech/v1/modules?embed=1" };
    }
    const isDevices = state.apiModuleMode !== "forecast";
    if (isDevices) {
      const hit = (state.moduleCatalog?.devices || []).find((x) => x.device_id === state.apiModuleDeviceId && (!state.projectId || x.project_id === state.projectId))
        || (state.moduleCatalog?.devices || []).find((x) => x.device_id === state.apiModuleDeviceId);
      if (hit) {
        const mQ = state.apiModuleMetric ? `?metric=${encodeURIComponent(state.apiModuleMetric)}&page=${state.apiModulePage}&page_size=${API_MODULE_PAGE_SIZE}` : `?page=${state.apiModulePage}&page_size=${API_MODULE_PAGE_SIZE}`;
        return { apiUrl: hit.api_url + mQ, pageUrl: hit.ui_url, embedUrl: hit.embed_url };
      }
      return { apiUrl: "/api/tbsgagtech/v1/modules/catalog", pageUrl: "/tbsgagtech/v1/modules", embedUrl: "/tbsgagtech/v1/modules?embed=1" };
    }
    const fHit = (state.moduleCatalog?.forecasts || []).find((x) => x.project_id === state.projectId) || (state.moduleCatalog?.forecasts || [])[0];
    if (fHit) {
      const fQ = `?metric=${encodeURIComponent(state.apiModuleForecastMetric || "temperature")}&page=${state.apiModulePage}&page_size=${API_MODULE_PAGE_SIZE}`;
      return { apiUrl: fHit.api_url + fQ, pageUrl: fHit.ui_url, embedUrl: fHit.embed_url };
    }
    return { apiUrl: "/api/tbsgagtech/v1/modules/catalog", pageUrl: "/tbsgagtech/v1/modules", embedUrl: "/tbsgagtech/v1/modules?embed=1" };
  }

  function syncBrowserUrl(tabName, opts = {}) {
    const isEmbed = new URLSearchParams(window.location.search).get("embed") === "1";
    document.body.classList.toggle("embed-mode", isEmbed);
    let path = TAB_ROUTES[tabName] || "/tbsgagtech/v1/overview";
    if (tabName === "api-module") {
      path = resolveCurrentModuleShare().pageUrl || "/tbsgagtech/v1/modules";
    }
    const nextUrl = path + (isEmbed ? "?embed=1" : "");
    if ((window.location.pathname + window.location.search) !== nextUrl) {
      if (opts.replace) window.history.replaceState({ tab: tabName }, "", nextUrl);
      else if (!opts.skipPush) window.history.pushState({ tab: tabName }, "", nextUrl);
    }
  }

  function applyRouteFromLocation() {
    const params = new URLSearchParams(window.location.search);
    document.body.classList.toggle("embed-mode", params.get("embed") === "1");
    const path = window.location.pathname || "/";
    if (path === "/" || path === "") return;

    const devMatch = path.match(/^\/tbsgagtech\/v1\/modules\/devices\/([^/]+)/);
    if (devMatch) {
      const tok = decodeURIComponent(devMatch[1]);
      const hit = (state.moduleCatalog?.devices || []).find((d) => d.token === tok);
      state.apiModuleMode = "devices";
      if (hit) {
        if (hit.project_id && hit.project_id !== state.projectId) {
          state.projectId = hit.project_id;
        }
        state.apiModuleDeviceId = hit.device_id;
      }
      switchTab("api-module", { skipPush: true });
      return;
    }

    const fcMatch = path.match(/^\/tbsgagtech\/v1\/modules\/forecast\/([^/]+)/);
    if (fcMatch) {
      const tok = decodeURIComponent(fcMatch[1]);
      const hit = (state.moduleCatalog?.forecasts || []).find((f) => f.token === tok);
      state.apiModuleMode = "forecast";
      if (hit && hit.project_id) state.projectId = hit.project_id;
      switchTab("api-module", { skipPush: true });
      return;
    }

    const cmpMatch = path.match(/^\/tbsgagtech\/v1\/modules\/composite\/([^/]+)/);
    if (cmpMatch) {
      state.apiModuleMode = "composite";
      switchTab("api-module", { skipPush: true });
      return;
    }

    const matchedTab = Object.entries(TAB_ROUTES).find(([, route]) => path.startsWith(route))?.[0];
    if (matchedTab) switchTab(matchedTab, { skipPush: true });
  }

  function switchTab(tabName, opts = {}) {
    state.activeTab = tabName;
    const tabItems = getSidebarTabItems();
    const tabIdx = tabItems.findIndex((b) => b.dataset.tab === tabName);
    if (tabIdx >= 0) {
      const targetPage = Math.floor(tabIdx / TABS_PER_PAGE) + 1;
      applySidebarTabPage(targetPage, { instant: targetPage !== state.tabPage });
    }
    tabItems.forEach((b) => b.classList.toggle("active", b.dataset.tab === tabName));
    if (window.U417Sidebar) window.U417Sidebar.setActive(tabName);
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${tabName}`));
    syncBrowserUrl(tabName, opts);
    if (state.dash && state.dirtyTabs.has(tabName)) {
      renderTabByName(tabName, {});
      state.dirtyTabs.delete(tabName);
      const activePanel = $(`tab-${tabName}`);
      if (activePanel) window.ERPIcons.refresh(activePanel);
    }
    if (tabName === "overview") {
      overviewMap.invalidateSize();
      setTimeout(() => renderCascadingStep3(), 40);
    }
    if (tabName === "fields") fullMap.invalidateSize();
    if (tabName === "forecast" && state.forecast) {
      setTimeout(() => renderForecast(state.forecast), 40);
    }
    if (tabName === "telemetry") {
      setTimeout(() => renderTelemetryTrendChart(), 40);
    }
    if (tabName === "api-module") {
      apiModuleMap.invalidateSize();
      setTimeout(() => renderApiModuleDevice(), 40);
      refreshPhase2Governance().catch(() => {});
    }
    if (tabName === "audit") {
      refreshPhase2Governance().catch(() => {});
    }
  }

  function getActiveWorkspaceContext() {
    const actProj = (state.dash?.projects || []).find((p) => p.id === state.projectId);
    return {
      vendorName: actProj?.organisation?.name || "AxisTech Enterprise",
      projectName: actProj?.name || state.projectId || "Workspace",
      devices: state.dash?.devices || [],
      snapshots: state.dash?.snapshots || [],
      alerts: state.alertHistory || [],
    };
  }

  function renderCascadingWorkflow(d) {
    const projects = d.projects || [];
    const activeCtx = getActiveWorkspaceContext();
    const products = activeCtx.devices || [];

    if (!products.some((p) => p.id === state.selectedDeviceId)) {
      const preferred = products.find((p) => {
        const s = (activeCtx.snapshots || []).find((sn) => sn.device_id === p.id);
        return s && s.status === "LIVE";
      });
      state.selectedDeviceId = preferred?.id || products[0]?.id || "";
      state.selectedMetricFilter = "ALL";
    }

    const activeProd = products.find((p) => p.id === state.selectedDeviceId);
    $("cascadeBreadcrumb").innerHTML = `
      ${window.ERPIcons.iconHtml("git-branch", 15)}
      <span>ERP Flow:</span>
      <strong>1. ${activeCtx.projectName}</strong>
      <span>&rarr;</span>
      <strong>2. ${products.length} Device(s)</strong>
      <span>&rarr;</span>
      <strong>3. ${activeProd ? `${activeProd.name} (${activeProd.external_id})` : "Select a device"}</strong>
    `;

    // STEP 1: WORKSPACE CARDS
    $("vendorGrid").innerHTML = projects.map((proj) => {
      const isSelected = proj.id === state.projectId;
      return `<div class="vendor-card ${isSelected ? "active" : ""}" data-proj-card="${proj.id}">
        <div class="vendor-head">
          <div class="vendor-title">
            <div class="icon-avatar" style="width:38px;height:38px;">${window.ERPIcons.vendorIconHtml(proj.id, 19)}</div>
            <div>
              <div>${proj.name}</div>
              <div class="kpi-sub">${proj.organisation?.name || "AxisTech"} · Schema: ${proj.organisation?.schema_name || "tbncorp"}</div>
            </div>
          </div>
          ${badge(isSelected ? "ACTIVE" : (proj.role || "CONNECTED"))}
        </div>
        <div class="kpi-sub tabular-nums">${isSelected ? `${products.length} device(s) · ${d.live_devices} LIVE · ${d.total_fields} field(s)` : "Click workspace to inspect devices"}</div>
      </div>`;
    }).join("") || `<div class="kpi-sub">No AxisTech workspaces synced from Bridge yet.</div>`;

    $("vendorGrid").querySelectorAll(".vendor-card[data-proj-card]").forEach((card) => {
      card.addEventListener("click", async () => {
        const pId = card.dataset.projCard;
        if (pId && pId !== state.projectId) {
          state.projectId = pId;
          state.selectedDeviceId = "";
          state.selectedMetricFilter = "ALL";
          await refreshAll();
        }
      });
    });

    // STEP 2: DEVICE LIST FOR SELECTED WORKSPACE
    const snapMap = Object.fromEntries((activeCtx.snapshots || []).map((s) => [s.device_id, s]));
    $("productCountBadge").textContent = `${products.length} device(s)`;
    $("productList").innerHTML = products.map((dev) => {
      const snap = snapMap[dev.id] || { status: "UNKNOWN", readings: [] };
      const isSelected = dev.id === state.selectedDeviceId;
      const topMetrics = (snap.readings || []).slice(0, 3)
        .map((r) => {
          const mm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
          return `<span class="badge badge-info badge-wrap tabular-nums" title="${escapeHtml(mm.tooltip)}">${escapeHtml(mm.label)}: ${escapeHtml(r.value ?? "-")} ${escapeHtml(r.unit || "")}</span>`;
        })
        .join("");

      return `<div class="product-card ${isSelected ? "active" : ""}" data-product-id="${escapeHtml(dev.id)}">
        <div class="product-card-head">
          <div class="icon-avatar" style="width:40px;height:40px;">${window.ERPIcons.deviceIconHtml(dev.source_code, 20)}</div>
          <div class="product-card-title">
            <strong>${escapeHtml(dev.name)}</strong>
            <div class="mono" style="color:var(--muted)">${escapeHtml(dev.external_id)} · ${escapeHtml(dev.source_code)}</div>
          </div>
        </div>
        <div class="product-card-badges">
          ${powerBadge(dev, snap)}
          ${badge(snap.status)}
        </div>
        <div style="display:flex;gap:5px;flex-wrap:wrap;">${topMetrics || '<span class="kpi-sub">Click to view diagnostics &amp; real-time graph</span>'}</div>
      </div>`;
    }).join("") || `<div class="kpi-sub">No products found in ${activeCtx.projectName}. Click a populated project pill in Step 1.</div>`;

    $("productList").querySelectorAll(".product-card").forEach((card) => {
      card.addEventListener("click", () => {
        state.selectedDeviceId = card.dataset.productId;
        state.selectedMetricFilter = "ALL";
        rerenderAllViews();
      });
    });

    // STEP 3: SELECTED PRODUCT LIVE DATA & REAL-TIME GRAPH
    renderCascadingStep3();
  }

  function buildComponentChartSpecs(dev, devBuf = {}) {
    const specs = [];
    const consumed = new Set();
    const depthColors = { 1: "#38bdf8", 2: "#22c55e", 3: "#f59e0b" };

    // 1. Group 3-depth soil channels by base agronomic parameter (Temp, Moisture, pH, EC, Salinity, N, P, K)
    Object.keys(devBuf).forEach((k) => {
      const m = k.match(/^(.+)_d([123])$/);
      if (!m) return;
      const base = m[1];
      if (consumed.has(`depth:${base}`)) return;
      consumed.add(`depth:${base}`);
      const meta = DEPTH_METRIC_META[base] || { title: `${base} (By Depth)`, unit: devBuf[k]?.[0]?.unit || "", icon: "layers", cat: "soil" };
      const series = [1, 2, 3]
        .filter((d) => devBuf[`${base}_d${d}`]?.length)
        .map((d) => {
          consumed.add(`${base}_d${d}`);
          return {
            label: `${d * 10} cm`,
            unit: meta.unit || devBuf[`${base}_d${d}`][0]?.unit || "",
            color: depthColors[d],
            points: devBuf[`${base}_d${d}`],
          };
        });
      if (series.length) specs.push({ id: `depth_${base}`, ...meta, series });
    });

    // 2. Group compatible same-unit speed bounds (Wind Speed Avg / Min / Max / Gust)
    const windKeys = ["wind_speed", "wind_speed_min", "wind_speed_max", "wind_gust"].filter((k) => devBuf[k]?.length);
    if (windKeys.length > 1) {
      const wColors = { wind_speed: "#f59e0b", wind_speed_min: "#38bdf8", wind_speed_max: "#ef4444", wind_gust: "#fb7185" };
      specs.push({
        id: "wind_speed_bundle",
        title: "Tốc độ gió (TB / Nhỏ nhất / Lớn nhất / Gió giật)",
        unit: "km/h",
        icon: "wind",
        cat: "wind_pressure",
        series: windKeys.map((k) => {
          consumed.add(k);
          return {
            label: SINGLE_METRIC_META[k]?.title || window.ERPIcons.getMetricMeta(k).label,
            unit: "km/h",
            color: wColors[k],
            points: devBuf[k],
          };
        }),
      });
    }

    // 3. Group compatible same-unit DC voltage channels (Battery V & Solar Panel V)
    const voltKeys = ["battery_voltage", "solar_voltage"].filter((k) => devBuf[k]?.length);
    if (voltKeys.length > 1) {
      specs.push({
        id: "voltage_bundle",
        title: "Điện áp pin & Tấm sạc mặt trời",
        unit: "V",
        icon: "battery-charging",
        cat: "power",
        series: voltKeys.map((k) => {
          consumed.add(k);
          return {
            label: SINGLE_METRIC_META[k]?.title || window.ERPIcons.getMetricMeta(k).label,
            unit: "V",
            color: SINGLE_METRIC_META[k]?.color || "#22c55e",
            points: devBuf[k],
          };
        }),
      });
    }

    // 4. Every remaining component gets its own independent single-scale chart card
    const remainingKeys = Object.keys(devBuf).filter((k) => !consumed.has(k) && devBuf[k]?.length);
    remainingKeys.forEach((k) => {
      const mm = window.ERPIcons.getMetricMeta(k);
      const meta = SINGLE_METRIC_META[k] || {
        title: mm.label || devBuf[k][0]?.label || k,
        unit: devBuf[k][0]?.unit || "",
        icon: "activity",
        cat: "other",
        color: "#38bdf8",
      };
      specs.push({
        id: `cmp_${k}`,
        title: meta.title,
        unit: meta.unit || devBuf[k][0]?.unit || "",
        icon: meta.icon,
        cat: meta.cat,
        chartType: k === "wind_direction" ? "wind_direction" : "line",
        windSpeedPoints: k === "wind_direction" ? (devBuf.wind_speed || []) : null,
        series: [{ label: meta.title, unit: meta.unit || devBuf[k][0]?.unit || "", color: meta.color || "#38bdf8", points: devBuf[k] }],
      });
    });

    return specs;
  }

  function renderCascadingStep3() {
    const activeCtx = getActiveWorkspaceContext();
    const products = activeCtx.devices || [];
    const dev = products.find((p) => p.id === state.selectedDeviceId);
    const snap = (activeCtx.snapshots || []).find((s) => s.device_id === dev?.id);

    if (!dev) {
      $("detailTitle").textContent = "Select a product in Step 2 to inspect live data & real-time graphs";
      $("detailMetaHeader").innerHTML = `<div class="kpi-sub">Waiting for product selection...</div>`;
      $("detailKpiMetrics").innerHTML = "";
      clearInlinePager("detailKpiMetricsPager");
      $("productMetricPills").innerHTML = "";
      clearInlinePager("productMetricPillsPager");
      $("componentChartsGrid").innerHTML = "";
      $("detailSoilProfile").style.display = "none";
      $("detailAlertsBox").innerHTML = "";
      const pinnedWrap = $("pinnedPrimaryStreamWrap");
      if (pinnedWrap) pinnedWrap.style.display = "none";
      window.ERPCharts.renderRealtimeSeries($("productRealtimeCanvas"), $("productRealtimeTooltip"), { series: [] });
      return;
    }

    $("detailTitle").textContent = `${dev.name} (${dev.external_id}) — All Split Component Graphs & Live Telemetry`;
    $("detailInspectBtn").onclick = () => openInspectorForDevice(dev.id);

    const status = snap?.status || "UNKNOWN";
    const meta = snap?.metadata || {};
    const readings = snap?.readings || [];
    const rssiHtml = meta.signal_strength_dbm != null
      ? `${window.ERPInspector.rssiBarsHtml(meta.signal_strength_dbm)} ${meta.signal_strength_dbm} dBm`
      : "-";

    $("detailMetaHeader").innerHTML = `
      <div style="display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:12px;">
        <div style="display:flex;align-items:center;gap:12px;min-width:0;">
          <div class="icon-avatar" style="width:48px;height:48px;">${window.ERPIcons.deviceIconHtml(dev.source_code, 24)}</div>
          <div style="min-width:0;">
            <div style="display:flex;align-items:center;gap:8px;flex-wrap:wrap;">
              <strong style="font-size:1.05rem;">${dev.name}</strong>
              ${powerBadge(dev, snap)}
              ${badge(status)}
              <span class="badge badge-info">${dev.source_code}</span>
              <span class="badge badge-ok tabular-nums">${readings.length} channels</span>
            </div>
            <div class="detail-meta-chips mono">
              <span class="detail-meta-chip">Vendor: ${activeCtx.vendorName}</span>
              <span class="detail-meta-chip">ID: ${dev.external_id}</span>
              <span class="detail-meta-chip">Pin: ${meta.battery_level != null ? meta.battery_level + "%" : "-"}</span>
              <span class="detail-meta-chip">Sóng: ${rssiHtml}</span>
              <span class="detail-meta-chip">UTC+7: ${window.ERPTime.formatDateTime(snap?.latest_timestamp_utc, "NO_DATA")}</span>
            </div>
          </div>
        </div>
      </div>
    `;

    // Render live metrics paginated (5 cards/page, balanced grid)
    const pagedReadings = renderPagedCollection($("detailKpiMetrics"), readings, {
      pageSize: METRICS_PER_PAGE,
      pagerKey: "detailKpiMetrics",
      pagerId: "detailKpiMetricsPager",
      gridClass: "metrics-grid-5",
      contextKey: dev.id,
      resetOnContextChange: true,
      onPageChange: () => renderCascadingStep3(),
    });
    $("detailKpiMetrics").innerHTML = pagedReadings.map((r) => {
      const mm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
      return `
      <div class="metric-box" title="${escapeHtml(mm.tooltip)}">
        <div class="metric-name">${escapeHtml(mm.label)}</div>
        <div class="metric-val tabular-nums">${escapeHtml(r.value ?? "-")} <small>${escapeHtml(r.unit || "")}</small></div>
      </div>
    `;
    }).join("") || `<div class="kpi-sub">Chưa có thông số đo hoạt động (NO_DATA / Epoch sentinel).</div>`;

    // Build ALL component chart specs and category filter pills (5 pills/page)
    const devBuf = state.seriesHistory[dev.id] || {};
    const allSpecs = buildComponentChartSpecs(dev, devBuf);
    const categoriesPresent = [...new Set(allSpecs.map((s) => s.cat))];
    const pills = [{ key: "ALL", label: `Tất cả (${allSpecs.length})`, tooltip: "Hiển thị toàn bộ thông số" }]
      .concat(categoriesPresent.map((cat) => ({
        key: `CAT:${cat}`,
        label: `${CATEGORY_LABELS[cat] || cat} (${allSpecs.filter((s) => s.cat === cat).length})`,
        tooltip: CATEGORY_LABELS[cat] || cat,
      })))
      .concat(allSpecs.map((s) => {
        const rawMetricKey = s.id.startsWith("cmp_") ? s.id.slice(4) : s.id;
        const mm = window.ERPIcons.getMetricMeta(rawMetricKey);
        return { key: `SPEC:${s.id}`, label: s.title, tooltip: mm.tooltip || s.title };
      }));

    const pagedPills = renderPagedCollection($("productMetricPills"), pills, {
      pageSize: PILLS_PER_PAGE,
      pagerKey: "productMetricPills",
      pagerId: "productMetricPillsPager",
      gridClass: "metric-pills-grid-5",
      contextKey: dev.id,
      activeIndex: pills.findIndex((p) => p.key === state.selectedMetricFilter),
      autoJumpOnContext: true,
      onPageChange: () => renderCascadingStep3(),
    });
    $("productMetricPills").innerHTML = pagedPills.map((p) => `
      <button type="button" class="metric-pill ${state.selectedMetricFilter === p.key ? "active" : ""}" data-metric-key="${escapeHtml(p.key)}" title="${escapeHtml(p.tooltip)}">${escapeHtml(p.label)}</button>
    `).join("");

    $("productMetricPills").querySelectorAll(".metric-pill").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.selectedMetricFilter = btn.dataset.metricKey;
        renderCascadingStep3();
      });
    });

    let visibleSpecs = allSpecs;
    if (state.selectedMetricFilter.startsWith("CAT:")) {
      const cat = state.selectedMetricFilter.slice(4);
      visibleSpecs = allSpecs.filter((s) => s.cat === cat);
    } else if (state.selectedMetricFilter.startsWith("SPEC:")) {
      const id = state.selectedMetricFilter.slice(5);
      visibleSpecs = allSpecs.filter((s) => s.id === id);
    }

    window.ERPCharts.renderComponentChartsGrid($("componentChartsGrid"), visibleSpecs);

    // Avoid duplicate chart: show pinned single-scale fallback only when there are no split component charts
    const pinnedWrap = $("pinnedPrimaryStreamWrap");
    if (visibleSpecs.length > 0) {
      if (pinnedWrap) pinnedWrap.style.display = "none";
    } else {
      if (pinnedWrap) pinnedWrap.style.display = "block";
      window.ERPCharts.renderRealtimeSeries($("productRealtimeCanvas"), $("productRealtimeTooltip"), {
        series: [],
        emptyText: `Awaiting telemetry readings for ${dev.name} (${dev.external_id})...`,
      });
    }

    if (dev.source_code === "soilprobe") {
      $("detailSoilProfile").style.display = "block";
      $("detailSoilProfile").innerHTML = `
        <h4 style="font-size:0.86rem;margin-bottom:8px;">3-Depth Rootzone Soil Profile (10 / 20 / 30 cm)</h4>
        ${window.ERPCharts.renderSoilDepthHtml(readings)}
      `;
    } else {
      $("detailSoilProfile").style.display = "none";
      $("detailSoilProfile").innerHTML = "";
    }

    const devAlerts = (activeCtx.alerts || []).filter((a) =>
      a.device_name === dev.name || String(a.device_name || "").includes(dev.external_id)
    ).slice(0, 5);
    $("detailAlertsBox").innerHTML = devAlerts.map((a) => `
      <div class="stack-item">
        <div><strong>${a.policy_name || "Alert"}</strong> · <span class="kpi-sub">${a.rule_description}</span></div>
        <span class="tabular-nums kpi-sub">${window.ERPTime.formatDateTime(a.triggered_at_utc, "")}</span>
      </div>
    `).join("");
  }

  function renderTelemetryTrendChart() {
    const devs = state.dash?.devices || [];
    const primaryDev = devs.find((d) => d.source_code === "weather") || devs[0];
    const devBuf = (primaryDev && state.seriesHistory[primaryDev.id]) || {};
    const specs = [];
    devs.forEach((dev) => {
      const buf = state.seriesHistory[dev.id];
      if (!buf) return;
      buildComponentChartSpecs(dev, buf).forEach((sp) => {
        specs.push({ ...sp, title: `${dev.name}: ${sp.title}` });
      });
    });

    const firstKey = Object.keys(devBuf)[0];
    window.ERPCharts.renderRealtimeSeries($("trendCanvas"), $("trendTooltip"), {
      series: firstKey ? [{ label: devBuf[firstKey][0]?.label || firstKey, unit: devBuf[firstKey][0]?.unit || "", points: devBuf[firstKey] }] : [],
      emptyText: "Waiting for real-time station telemetry series...",
    });
    window.ERPCharts.renderComponentChartsGrid($("telemetryComponentCharts"), specs);
  }

