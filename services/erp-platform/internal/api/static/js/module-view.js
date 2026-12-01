/* Standalone Isolated Module Controller (ISO 27001 Least Privilege: ONLY fetches /api/tbsgagtech/v1/modules/{dev|forecast}/{token}) */
(() => {
  const PAGE_SIZE = 10;
  const AUTO_POLL_MS = 15000;

  const FORECAST_METRICS = [
    { key: "temperature", title: "Nhiệt độ không khí", tooltip: "Nhiệt độ môi trường không khí", unit: "°C", color: "#38bdf8", chartType: "line" },
    { key: "feels_like", title: "Nhiệt độ cảm nhận", tooltip: "Nhiệt độ cảm nhận thực tế", unit: "°C", color: "#f59e0b", chartType: "line" },
    { key: "dew_point", title: "Điểm sương", tooltip: "Nhiệt độ điểm sương", unit: "°C", color: "#22c55e", chartType: "line" },
    { key: "precipitation_1h", title: "Lượng mưa (1 giờ)", tooltip: "Lượng mưa trong 1 giờ", unit: "mm", color: "#0ea5e9", chartType: "bar" },
    { key: "humidity", title: "Độ ẩm tương đối", tooltip: "Độ ẩm không khí tương đối", unit: "%", color: "#14b8a6", chartType: "line" },
    { key: "wind_speed", title: "Tốc độ gió TB", tooltip: "Tốc độ gió trung bình", unit: "km/h", color: "#a78bfa", chartType: "line" },
    { key: "pressure", title: "Áp suất khí quyển", tooltip: "Áp suất khí quyển tại trạm", unit: "hPa", color: "#60a5fa", chartType: "line" },
    { key: "cloud_cover", title: "Độ che phủ mây", tooltip: "Tỷ lệ mây che phủ bầu trời", unit: "%", color: "#94a3b8", chartType: "line" },
    { key: "uv_index", title: "Chỉ số UV", tooltip: "Chỉ số tia cực tím (UV)", unit: "UV", color: "#facc15", chartType: "line" },
  ];

  const METRIC_COLORS = {
    temperature: "#38bdf8",
    humidity: "#22c55e",
    moisture: "#14b8a6",
    atmos_pressure: "#60a5fa",
    msl_pressure: "#818cf8",
    delta_t: "#fb7185",
    dew_point: "#a78bfa",
    wind_speed: "#f59e0b",
    wind_gust: "#fb7185",
    solar_radiation: "#facc15",
    uv_index: "#fb923c",
    battery_pct: "#22c55e",
    signal_strength_dbm: "#14b8a6",
  };

  const state = {
    mode: "",
    token: "",
    metric: "",
    page: 1,
    theme: localStorage.getItem("axs_theme") || "dark",
    mapInitializedFor: "",
    data: null,
  };

  document.documentElement.dataset.theme = state.theme;
  const $ = (id) => document.getElementById(id);

  function escapeHtml(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function notifyToast(kind, message, detail, opts) {
    const apiToasts = window.ERPToasts;
    if (apiToasts && typeof apiToasts[kind] === "function") {
      return apiToasts[kind](message, detail, opts);
    }
    if (apiToasts && typeof apiToasts.show === "function") {
      return apiToasts.show(Object.assign({ type: kind, message, detail }, opts || {}));
    }
    return null;
  }

  function formatStatNum(val, decimals = 2) {
    if (val == null || !isFinite(Number(val))) return "-";
    return Number(val).toFixed(decimals);
  }

  function updateStandaloneStats(winStats, primaryLabel, primaryVal, unitLabel, decimals = 2) {
    const el = $("standaloneMetricStats");
    if (!el) return;
    const minStr = formatStatNum(winStats?.min, decimals);
    const avgStr = formatStatNum(winStats?.avg, decimals);
    const maxStr = formatStatNum(winStats?.max, decimals);
    const countVal = winStats && winStats.count != null ? winStats.count : 0;
    const totalVal = winStats && winStats.total != null ? winStats.total : countVal;
    const ptsLabel = totalVal ? `${countVal}/${totalVal} pts` : `${countVal} pts`;
    el.innerHTML =
      `<span class="stat-pill">${escapeHtml(primaryLabel)} <strong>${escapeHtml(primaryVal)} ${escapeHtml(unitLabel || "")}</strong></span>` +
      `<span class="stat-pill">Min <strong>${escapeHtml(minStr)}</strong></span>` +
      `<span class="stat-pill">Avg <strong>${escapeHtml(avgStr)}</strong></span>` +
      `<span class="stat-pill">Max <strong>${escapeHtml(maxStr)}</strong></span>` +
      `<span class="stat-pill">${escapeHtml(ptsLabel)}</span>`;
  }

  function ensureHeaderCopyButton() {
    const actions = document.querySelector(".standalone-header .header-actions");
    const themeBtn = $("standaloneThemeBtn");
    if (!actions || $("standaloneCopySummaryBtn")) return;
    const btn = document.createElement("button");
    btn.id = "standaloneCopySummaryBtn";
    btn.type = "button";
    btn.className = "ux u008-btn u008-btn--sm";
    btn.setAttribute("aria-label", "Sao chép thông tin module");
    btn.setAttribute("title", "Sao chép liên kết & tóm tắt chỉ số");
    btn.setAttribute("data-copied-label", "Đã sao chép");
    if (themeBtn && themeBtn.parentNode === actions) {
      actions.insertBefore(btn, themeBtn);
    } else {
      actions.appendChild(btn);
    }
    if (window.ERPCopyButton && typeof window.ERPCopyButton.bind === "function") {
      window.ERPCopyButton.bind(btn, {
        getText: () => {
          const title = $("standaloneTitle")?.textContent?.trim() || "Module Axistech";
          const metric = $("standaloneChartHeader")?.textContent?.trim() || "";
          const badge = $("standaloneChartBadge")?.textContent?.trim() || "";
          return `${title}${metric ? " · " + metric : ""}${badge ? ": " + badge : ""}\n${window.location.href}`;
        },
        onCopy: () => {
          notifyToast("success", "Đã sao chép thông tin module", $("standaloneTitle")?.textContent?.trim() || window.location.pathname);
        },
      });
    } else {
      btn.addEventListener("click", () => {
        const text = `${$("standaloneTitle")?.textContent?.trim() || "Module Axistech"}\n${window.location.href}`;
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(text).catch(() => {});
        }
        notifyToast("success", "Đã sao chép thông tin module", window.location.pathname);
      });
    }
  }

  function parseRouteToken() {
    const path = window.location.pathname || "";
    const devM = path.match(/^\/tbsgagtech\/v1\/modules\/devices\/([^/]+)/);
    if (devM) {
      state.mode = "devices";
      state.token = decodeURIComponent(devM[1]);
      return true;
    }
    const fcM = path.match(/^\/tbsgagtech\/v1\/modules\/forecast\/([^/]+)/);
    if (fcM) {
      state.mode = "forecast";
      state.token = decodeURIComponent(fcM[1]);
      state.metric = "temperature";
      return true;
    }
    return false;
  }

  const standaloneMap = new window.SatelliteMapEngine("standaloneMap", "standaloneCoords", {
    onInspectDevice: () => {},
  });

  function renderPagination(totalItems, currentPage) {
    const pagerEl = $("standalonePagination");
    if (!pagerEl) return 1;
    const totalPages = Math.max(1, Math.ceil(totalItems / PAGE_SIZE));
    const safePage = Math.min(Math.max(1, currentPage), totalPages);
    if (!totalItems) {
      pagerEl.innerHTML = `<span class="kpi-sub">0 records (${PAGE_SIZE}/page)</span>`;
      return 1;
    }
    const startIdx = (safePage - 1) * PAGE_SIZE + 1;
    const endIdx = Math.min(totalItems, safePage * PAGE_SIZE);
    let pageBtns = "";
    for (let p = Math.max(1, safePage - 2); p <= Math.min(totalPages, safePage + 2); p++) {
      pageBtns += `<button type="button" class="page-btn ${p === safePage ? "active" : ""}" data-page="${p}">${p}</button>`;
    }
    pagerEl.innerHTML = `
      <span class="tabular-nums">Showing <strong>${startIdx}-${endIdx}</strong> of <strong>${totalItems}</strong> (${PAGE_SIZE}/page)</span>
      <div class="page-controls">
        <button type="button" class="page-btn" data-page="${safePage - 1}" ${safePage <= 1 ? "disabled" : ""}>Prev</button>
        ${pageBtns}
        <button type="button" class="page-btn" data-page="${safePage + 1}" ${safePage >= totalPages ? "disabled" : ""}>Next</button>
      </div>
    `;
    pagerEl.querySelectorAll(".page-btn[data-page]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextPage = Number(btn.dataset.page);
        if (nextPage >= 1 && nextPage <= totalPages && nextPage !== state.page) {
          state.page = nextPage;
          refreshModule();
        }
      });
    });
    return safePage;
  }

  function renderDeviceView(d) {
    const dev = d.device || {};
    const pw = d.power_state || { status: "OFF", reason: "Unknown" };
    const isOn = String(pw.status).toUpperCase() === "ON";
    const meta = d.metadata || {};

    $("standaloneTitle").textContent = dev.name || "AxisTech Device";
    $("standaloneIcon").innerHTML = window.ERPIcons.deviceIconHtml(dev.source_code, 22);
    $("standaloneStatusSlot").innerHTML = `
      <span class="power-pill ${isOn ? "on" : "off"}">
        <span class="power-dot"></span>
        ${window.ERPIcons.iconHtml(isOn ? "power" : "power-off", 12)}
        <span>${escapeHtml(pw.status)} · ${escapeHtml(pw.reason)}</span>
      </span>
    `;
    const gps = d.geolocation?.coordinates;
    const gpsText = gps ? `GPS: ${Number(gps.latitude).toFixed(5)}, ${Number(gps.longitude).toFixed(5)}` : "GPS: N/A";
    const battStr = meta.battery_level != null ? ` · Batt: ${meta.battery_level}%` : "";
    const sigStr = meta.signal_strength_dbm != null ? ` · RSSI: ${meta.signal_strength_dbm} dBm` : "";
    $("standaloneSubtitle").textContent = `ID: ${dev.external_id || "-"} · ${dev.source_code || "sensor"} · ${gpsText}${battStr}${sigStr}`;

    const metrics = Array.isArray(d.available_metrics) && d.available_metrics.length
      ? d.available_metrics
      : (d.chart?.metric ? [d.chart.metric] : []);
    if (!state.metric || (metrics.length && !metrics.includes(state.metric))) {
      state.metric = d.chart?.metric || metrics[0] || "";
    }
    $("standaloneMetricPills").innerHTML = metrics.map((m) => {
      const mm = window.ERPIcons.getMetricMeta(m);
      return `<button type="button" class="metric-pill ${state.metric === m ? "active" : ""}" data-metric="${escapeHtml(m)}" title="${escapeHtml(mm.tooltip)}">${escapeHtml(mm.label)}</button>`;
    }).join("") || '<span class="kpi-sub">Chưa có thông số đo hoạt động</span>';
    $("standaloneMetricPills").querySelectorAll("[data-metric]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.metric = btn.dataset.metric;
        state.page = 1;
        refreshModule();
      });
    });

    $("standaloneMapTitle").textContent = `Định vị thiết bị: ${dev.name || dev.external_id || ""}`;
    $("standaloneGeoSummary").textContent = gps
      ? `${gpsText} · Truyền thông: ${dev.comm_type || "IoT"}`
      : "Chưa có GPS cố định — hiển thị ranh giới vùng";
    const snapStatus = isOn ? "LIVE" : (pw.reason === "Disabled" ? "OFFLINE" : "NO_DATA");
    standaloneMap.render(
      {
        fields: d.geolocation?.fields || [],
        devices: dev.id ? [dev] : [],
        snapshots: dev.id ? [{ device_id: dev.id, status: snapStatus, readings: d.table?.rows || [] }] : [],
        assets: [],
      },
      dev.id || "standalone",
      { selectedDeviceId: dev.id || "" }
    );

    const chart = d.chart || {};
    const metricName = chart.metric || state.metric || "Telemetry";
    const metricMeta = window.ERPIcons.getMetricMeta(metricName);
    const metricUnit = chart.unit || "";
    const pts = (chart.points || []).map((p) => ({
      t: window.ERPTime.formatShortDateTime(p.t, String(p.t || "")),
      ts: p.t,
      v: Number(p.v),
    }));
    const vals = pts.map((p) => p.v).filter((n) => isFinite(n));
    const minV = vals.length ? Math.min(...vals) : null;
    const maxV = vals.length ? Math.max(...vals) : null;
    const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length) : null;
    const latestV = vals.length ? vals[vals.length - 1].toFixed(2) : "-";

    $("standaloneMetricTitle").innerHTML = `${window.ERPIcons.iconHtml("table", 16)}<span title="${escapeHtml(metricMeta.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — ${escapeHtml(metricMeta.label)}</span>`;
    updateStandaloneStats(
      { min: minV, avg: avgV, max: maxV, count: pts.length, total: pts.length },
      "Mới nhất",
      latestV,
      metricUnit,
      2
    );
    $("standaloneChartHeader").textContent = `${metricMeta.label}${metricUnit ? ` (${metricUnit})` : ""}`;
    $("standaloneChartHeader").title = metricMeta.tooltip;
    $("standaloneChartBadge").textContent = `${latestV} ${metricUnit}`.trim();

    const tbl = d.table || { total: 0, page: 1, rows: [] };
    renderPagination(tbl.total || 0, tbl.page || state.page);
    $("standaloneTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th>Thông số</th><th>Độ sâu</th><th>Giá trị</th><th>Đơn vị</th><th>Nguồn</th></tr>`;
    $("standaloneTableBody").innerHTML = (tbl.rows || []).map((r) => {
      const rm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
      return `
      <tr>
        <td data-label="Thời gian (UTC+7)">${escapeHtml(window.ERPTime.formatDateTime(r.timestamp_utc, "-"))}</td>
        <td data-label="Thông số" title="${escapeHtml(rm.tooltip)}">${escapeHtml(rm.label)}</td>
        <td data-label="Độ sâu">${r.depth_level ? `${Number(r.depth_level) * 10} cm` : "-"}</td>
        <td data-label="Giá trị"><strong>${r.value != null ? Number(r.value).toFixed(2) : "-"}</strong></td>
        <td data-label="Đơn vị">${escapeHtml(r.unit || "-")}</td>
        <td data-label="Nguồn"><span class="power-pill ${isOn ? "on" : "off"}"><span class="power-dot"></span>${escapeHtml(pw.status)}</span></td>
      </tr>
    `;
    }).join("") || '<tr><td colspan="6">Không có bản ghi cho thông số này</td></tr>';

    window.ERPCharts.renderRealtimeSeries($("standaloneChartCanvas"), $("standaloneChartTooltip"), {
      height: 290,
      unit: metricUnit,
      stateKey: `standalone:dev:${state.token}:${metricName}`,
      series: pts.length ? [{ label: metricMeta.label, unit: metricUnit, color: METRIC_COLORS[metricName] || "#38bdf8", points: pts }] : [],
      emptyText: "Đang chờ dữ liệu cảm biến...",
      onWindowStats: (winStats) => {
        updateStandaloneStats(winStats, "Mới nhất", latestV, metricUnit, 2);
      },
    });
  }

  function renderForecastView(d) {
    const loc = d.location || {};
    const cur = d.current || null;
    const sym = cur?.symbol || "cloud-sun";

    $("standaloneTitle").textContent = loc.name || "Forecast Point";
    $("standaloneIcon").innerHTML = window.ERPIcons.weatherSymbolHtml(sym, 22);
    $("standaloneStatusSlot").innerHTML = window.ERPIcons.weatherSymbolBadgeHtml(sym);

    const lat = Number(loc.latitude);
    const lon = Number(loc.longitude);
    const gpsText = (isFinite(lat) && isFinite(lon)) ? `GPS: ${lat.toFixed(5)}, ${lon.toFixed(5)}` : "GPS: N/A";
    const elevStr = loc.elevation != null ? ` · Elev: ${loc.elevation}m` : "";
    $("standaloneSubtitle").textContent = `${gpsText}${elevStr} · TZ: UTC+7 (VN)`;

    if (!state.metric) state.metric = "temperature";
    $("standaloneMetricPills").innerHTML = FORECAST_METRICS.map((fm) => `
      <button type="button" class="metric-pill ${state.metric === fm.key ? "active" : ""}" data-fc-metric="${escapeHtml(fm.key)}" title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</button>
    `).join("");
    $("standaloneMetricPills").querySelectorAll("[data-fc-metric]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.metric = btn.dataset.fcMetric;
        state.page = 1;
        refreshModule();
      });
    });

    $("standaloneMapTitle").textContent = `Định vị điểm dự báo: ${loc.name || ""}`;
    $("standaloneGeoSummary").textContent = `${gpsText}${elevStr} · Dự báo MET Norway`;
    standaloneMap.renderForecastLocation(
      { ...loc, source: "MET Norway (AxisStream)" },
      cur,
      []
    );

    const fm = FORECAST_METRICS.find((x) => x.key === state.metric) || FORECAST_METRICS[0];
    const chart = d.chart || {};
    const fcUnit = chart.unit || fm.unit;
    const pts = (chart.points || []).slice(0, 36).map((p) => ({
      t: window.ERPTime.formatHHMM(p.t, ""),
      ts: p.t,
      v: Number(p.v),
    }));
    const vals = pts.map((p) => p.v).filter((n) => isFinite(n));
    const minV = vals.length ? Math.min(...vals) : null;
    const maxV = vals.length ? Math.max(...vals) : null;
    const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length) : null;
    const nowV = vals.length ? vals[0].toFixed(1) : "-";

    $("standaloneMetricTitle").innerHTML = `${window.ERPIcons.iconHtml("cloud-sun-rain", 16)}<span title="${escapeHtml(fm.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — ${escapeHtml(fm.title)}</span>`;
    updateStandaloneStats(
      { min: minV, avg: avgV, max: maxV, count: pts.length, total: pts.length },
      "Hiện tại",
      nowV,
      fcUnit,
      1
    );
    $("standaloneChartHeader").textContent = `${fm.title} (${fcUnit})`;
    $("standaloneChartHeader").title = fm.tooltip;
    $("standaloneChartBadge").textContent = `${nowV} ${fcUnit}`;

    const tbl = d.table || { total: 0, page: 1, rows: [] };
    renderPagination(tbl.total || 0, tbl.page || state.page);
    $("standaloneTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th title="Trạng thái thời tiết tổng hợp">Thời tiết</th><th title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</th><th>Đơn vị</th><th title="Lượng mưa trong 1 giờ">Lượng mưa (1 giờ)</th><th title="Tốc độ gió trung bình">Tốc độ gió TB</th></tr>`;
    $("standaloneTableBody").innerHTML = (tbl.rows || []).map((r) => `
      <tr>
        <td data-label="Thời gian (UTC+7)">${escapeHtml(window.ERPTime.formatShortDateTime(r.time_utc || r.time_local, "-"))}</td>
        <td data-label="Thời tiết">${window.ERPIcons.weatherSymbolBadgeHtml(r.symbol)}</td>
        <td data-label="${escapeHtml(fm.title)}"><strong>${r.value != null ? Number(r.value).toFixed(1) : "-"}</strong></td>
        <td data-label="Đơn vị">${escapeHtml(r.unit || fm.unit)}</td>
        <td data-label="Lượng mưa (1 giờ)">${r.precipitation_1h != null ? `${Number(r.precipitation_1h).toFixed(1)} mm` : "-"}</td>
        <td data-label="Tốc độ gió TB">${r.wind_speed != null ? `${Number(r.wind_speed).toFixed(1)} km/h` : "-"}</td>
      </tr>
    `).join("") || '<tr><td colspan="6">Không có dữ liệu dự báo</td></tr>';

    window.ERPCharts.renderRealtimeSeries($("standaloneChartCanvas"), $("standaloneChartTooltip"), {
      height: 290,
      chartType: chart.chart_type || fm.chartType,
      unit: fcUnit,
      stateKey: `standalone:fc:${state.token}:${state.metric}`,
      series: pts.length ? [{ label: fm.title, unit: fcUnit, color: fm.color, points: pts }] : [],
      emptyText: "Chưa có dữ liệu chuỗi dự báo...",
      onWindowStats: (winStats) => {
        updateStandaloneStats(winStats, "Hiện tại", nowV, fcUnit, 1);
      },
    });
  }

  async function refreshModule() {
    if (!state.token || !state.mode) return;
    const base = state.mode === "devices"
      ? `/api/tbsgagtech/v1/modules/devices/${encodeURIComponent(state.token)}`
      : `/api/tbsgagtech/v1/modules/forecast/${encodeURIComponent(state.token)}`;
    const params = new URLSearchParams();
    if (state.metric) params.set("metric", state.metric);
    params.set("page", String(state.page));
    params.set("page_size", String(PAGE_SIZE));

    try {
      const res = await fetch(`${base}?${params.toString()}`);
      if (!res.ok) {
        const prob = await res.json().catch(() => ({}));
        throw new Error(prob.detail || `HTTP ${res.status} (${prob.title || "ACCESS_DENIED"})`);
      }
      const data = await res.json();
      state.data = data;
      $("standaloneError").style.display = "none";

      if (state.mode === "devices") renderDeviceView(data);
      else renderForecastView(data);

      $("standaloneUpdatedAt").textContent = `${window.ERPTime.nowTime()} UTC+7`;
      window.ERPIcons.refresh();
    } catch (err) {
      $("standaloneError").textContent = `Module Security / Sync Error: ${err.message}`;
      $("standaloneError").style.display = "block";
      notifyToast("error", "Lỗi đồng bộ module", err.message);
    }
  }

  $("standaloneThemeBtn").addEventListener("click", () => {
    state.theme = state.theme === "dark" ? "light" : "dark";
    localStorage.setItem("axs_theme", state.theme);
    document.documentElement.dataset.theme = state.theme;
  });

  document.querySelectorAll(".map-btn-group").forEach((grp) => {
    grp.addEventListener("click", (e) => {
      const btn = e.target.closest("button");
      if (!btn) return;
      if (btn.dataset.fit) { standaloneMap.fitBounds(); return; }
      if (btn.dataset.layer) {
        grp.querySelectorAll("button[data-layer]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        standaloneMap.setBaseLayer(btn.dataset.layer);
      }
    });
  });

  if (!parseRouteToken()) {
    $("standaloneError").textContent = "Invalid ISO module URL: missing encrypted dev_ or fcp_ resource token.";
    $("standaloneError").style.display = "block";
    return;
  }

  // Real-time auto-update via SSE + 15s fallback poll
  const es = new EventSource("/api/erp/v1/events");
  es.addEventListener("connected", () => {
    $("standaloneLiveBadge").className = "status-pill live";
  });
  es.addEventListener("sync_update", () => refreshModule());
  es.onerror = () => {
    $("standaloneLiveBadge").className = "status-pill connecting";
  };
  setInterval(() => refreshModule(), AUTO_POLL_MS);

  let resizeTimer = null;
  const handleResponsiveReflow = () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      standaloneMap.invalidateSize();
      if (!state.data) return;
      if (state.mode === "devices") renderDeviceView(state.data);
      else renderForecastView(state.data);
    }, 180);
  };
  window.addEventListener("resize", handleResponsiveReflow);
  window.addEventListener("orientationchange", handleResponsiveReflow);

  ensureHeaderCopyButton();
  window.ERPIcons.refresh();
  refreshModule();
})();
