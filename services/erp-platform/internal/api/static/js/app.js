/* AxisTech ISO ERP Main Application Controller (Pure Lucide + Enterprise 3-Step Flow + Security Posture) */
(() => {
  const MAX_SERIES_POINTS = 48;
  const PAGE_SIZE = 20;
  const API_MODULE_PAGE_SIZE = 10;
  const ACCESS_PAGE_SIZE = 10;
  const TAB_ROUTES = {
    overview: "/tbsgagtech/v1/overview",
    telemetry: "/tbsgagtech/v1/telemetry",
    forecast: "/tbsgagtech/v1/forecast",
    fields: "/tbsgagtech/v1/fields",
    assets: "/tbsgagtech/v1/assets",
    "api-module": "/tbsgagtech/v1/modules",
    incidents: "/tbsgagtech/v1/incidents",
    audit: "/tbsgagtech/v1/compliance/audit",
  };

  const state = {
    projectId: "",
    selectedDeviceId: "",
    selectedMetricFilter: "ALL",
    activeTab: "overview",
    routeApplied: false,
    auditPage: 1,
    alertHistoryPage: 1,
    apiModuleMode: "devices",
    apiModuleDeviceId: "",
    apiModuleMetric: "",
    apiModuleForecastMetric: "temperature",
    apiModulePage: 1,
    accessDevicesPage: 1,
    accessLogsPage: 1,
    moduleCatalog: { devices: [], forecasts: [] },
    theme: localStorage.getItem("axs_theme") || "dark",
    dash: null,
    security: null,
    fields: [],
    assets: [],
    policies: [],
    alertHistory: [],
    incidents: [],
    exchangeRows: [],
    exchangeTokens: [],
    forecast: null,
    audit: [],
    tokenPolicy: null,
    tokenHistory: [],
    accessSummary: null,
    dailyReports: null,
    selectedReportId: "",
    seriesHistory: {}, // { deviceId: { seriesKey: [{ t, v, label, unit }] } }
  };

  document.documentElement.dataset.theme = state.theme;
  const $ = (id) => document.getElementById(id);

  const api = async (path, opts) => {
    const res = await fetch(path, opts);
    if (!res.ok) {
      let msg = `HTTP ${res.status}`;
      try {
        const body = await res.json();
        if (body && (body.detail || body.message || body.error)) {
          msg = `${msg}: ${body.detail || body.message || body.error}`;
        }
      } catch (_) {}
      throw new Error(msg);
    }
    return res.json();
  };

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

  function updateToast(id, opts) {
    if (id != null && window.ERPToasts && typeof window.ERPToasts.update === "function") {
      return window.ERPToasts.update(id, opts);
    }
    if (opts && opts.type) {
      return notifyToast(opts.type, opts.message || "", opts.detail || "", opts);
    }
    return false;
  }

  function setRollingKpiValue(el, numVal, label) {
    if (!el) return;
    const n = Number(numVal);
    if (!isFinite(n)) {
      el.textContent = String(numVal ?? "-");
      return;
    }
    if (window.ERPKpiRolling && typeof window.ERPKpiRolling.update === "function") {
      window.ERPKpiRolling.update(el, n, { decimals: 0, label: label || "" });
    } else {
      el.textContent = String(n);
    }
  }

  function formatRelativeAge(utcStr) {
    if (!utcStr) return "";
    let s = String(utcStr).trim();
    if (!s || s === "-" || s === "NO_DATA") return "";
    if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(s)) s = s.replace(" ", "T");
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(s) && !/(Z|[+-]\d{2}:?\d{2})$/i.test(s)) s += "Z";
    const ms = Date.parse(s);
    if (!isFinite(ms)) return "";
    const diffSec = Math.max(0, Math.floor((Date.now() - ms) / 1000));
    if (diffSec < 60) return "vừa xong";
    if (diffSec < 3600) return `${Math.floor(diffSec / 60)} phút trước`;
    if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} giờ trước`;
    return `${Math.floor(diffSec / 86400)} ngày trước`;
  }

  function badge(status) {
    const s = String(status || "").toUpperCase();
    if (["LIVE", "ACTIVE", "RESOLVED", "CONNECTED", "DELIVERED"].includes(s)) return `<span class="badge badge-ok">${s}</span>`;
    if (["ACKNOWLEDGED", "PAUSED", "LATE", "DISCONNECTED", "PENDING"].includes(s)) return `<span class="badge badge-warn">${s}</span>`;
    if (["OPEN", "OFFLINE", "HIGH", "CRITICAL", "FAILED"].includes(s)) return `<span class="badge badge-danger">${s}</span>`;
    if (s === "NO_DATA") return `<span class="badge badge-muted">NO_DATA</span>`;
    return `<span class="badge badge-info">${s || "N/A"}</span>`;
  }

  function getDevicePowerState(dev, snap) {
    const devActive = dev ? dev.active !== false : true;
    const snapStatus = String(snap?.status || "UNKNOWN").toUpperCase();
    const rawTs = snap?.latest_timestamp_utc || snap?.readings?.[0]?.timestamp_utc || "";
    const tsMs = rawTs ? Date.parse(rawTs) : NaN;
    const intervalMatch = String(snap?.metadata?.reading_interval || "").match(/(\d+)/);
    const intervalMins = intervalMatch ? Number(intervalMatch[1]) : 15;
    const staleMs = Math.max(6 * 3600 * 1000, intervalMins * 6 * 60 * 1000);
    const ageMs = isFinite(tsMs) ? Date.now() - tsMs : Infinity;
    const isFresh = isFinite(tsMs) && ageMs <= staleMs;
    const isOn = devActive && snapStatus === "LIVE" && isFresh;

    let reason = "No Signal";
    if (!devActive) reason = "Disabled";
    else if (snapStatus === "OFFLINE") reason = "Offline";
    else if (!isFinite(tsMs) || snapStatus === "NO_DATA") reason = "No Signal";
    else if (!isFresh) {
      const hoursAgo = Math.max(1, Math.round(ageMs / 3600000));
      reason = hoursAgo >= 24 ? `Offline ${Math.round(hoursAgo / 24)}d ago` : `Offline ${hoursAgo}h ago`;
    } else reason = "Active";

    return { isOn, label: isOn ? "ON" : "OFF", reason };
  }
  window.getDevicePowerState = getDevicePowerState;

  function powerBadge(dev, snap) {
    const p = getDevicePowerState(dev, snap);
    const ic = window.ERPIcons ? window.ERPIcons.iconHtml(p.isOn ? "power" : "power-off", 12) : "";
    return `<span class="power-pill ${p.isOn ? "on" : "off"}" title="Power: ${p.label} (${p.reason})"><span class="power-dot"></span>${ic}<span>${p.label}</span><small style="opacity:0.8;font-weight:500;">· ${p.reason}</small></span>`;
  }

  function renderTablePagination(pagerEl, totalItems, currentPage, pageSize, onPageChange) {
    if (!pagerEl) return 1;
    const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
    const safePage = Math.min(Math.max(1, currentPage), totalPages);
    if (!totalItems) {
      pagerEl.innerHTML = `<span class="kpi-sub">0 records (${pageSize} records/page)</span>`;
      return 1;
    }
    const startIdx = (safePage - 1) * pageSize + 1;
    const endIdx = Math.min(totalItems, safePage * pageSize);

    let pageButtons = "";
    const winStart = Math.max(1, safePage - 2);
    const winEnd = Math.min(totalPages, safePage + 2);
    for (let p = winStart; p <= winEnd; p++) {
      pageButtons += `<button type="button" class="page-btn ${p === safePage ? "active" : ""}" data-page="${p}">${p}</button>`;
    }

    pagerEl.innerHTML = `
      <span class="tabular-nums">Showing <strong>${startIdx}-${endIdx}</strong> of <strong>${totalItems}</strong> records (${pageSize}/page)</span>
      <div class="page-controls">
        <button type="button" class="page-btn" data-page="${safePage - 1}" ${safePage <= 1 ? "disabled" : ""}>Prev</button>
        ${pageButtons}
        <button type="button" class="page-btn" data-page="${safePage + 1}" ${safePage >= totalPages ? "disabled" : ""}>Next</button>
      </div>
    `;
    pagerEl.querySelectorAll(".page-btn[data-page]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const nextPage = Number(btn.dataset.page);
        if (nextPage >= 1 && nextPage <= totalPages && nextPage !== safePage) {
          onPageChange(nextPage);
        }
      });
    });
    return safePage;
  }

  function weatherLucideIcon(symbol = "") {
    const s = String(symbol || "").toLowerCase();
    if (s.includes("thunder")) return "cloud-lightning";
    if (s.includes("rain") || s.includes("sleet")) return "cloud-rain";
    if (s.includes("snow")) return "snowflake";
    if (s.includes("fog")) return "cloud-fog";
    if (s.includes("clear") || s.includes("fair")) return "sun";
    if (s.includes("partly")) return "cloud-sun";
    if (s.includes("cloud")) return "cloud";
    return "cloud-sun";
  }

  function formatWorkspaceLabel(p) {
    return `${p.name} (${p.organisation?.schema_name || "tbncorp"})`;
  }

  function pushSeriesPoint(deviceId, key, label, unit, timeLabel, value, rawTs) {
    const num = Number(value);
    if (!deviceId || !isFinite(num)) return;
    if (!state.seriesHistory[deviceId]) state.seriesHistory[deviceId] = {};
    if (!state.seriesHistory[deviceId][key]) state.seriesHistory[deviceId][key] = [];
    const buf = state.seriesHistory[deviceId][key];
    const tStr = String(timeLabel || window.ERPTime.nowTime());
    const tsVal = rawTs != null && rawTs !== "" ? rawTs : Date.now();
    const prev = buf[buf.length - 1];
    if (prev && prev.t === tStr && Math.abs(prev.v - num) < 1e-6) return;
    buf.push({ t: tStr, ts: tsVal, v: num, label, unit: unit || "" });
    if (buf.length > MAX_SERIES_POINTS) buf.shift();
  }

  const EXCHANGE_COLUMN_SPECS = [
    { col: "temperature_avg", key: "temperature", title: "Nhiệt độ không khí", unit: "°C", icon: "thermometer-sun", cat: "thermal", color: "#38bdf8" },
    { col: "dewpoint_avg", key: "dew_point", title: "Điểm sương", unit: "°C", icon: "thermometer", cat: "thermal", color: "#a78bfa" },
    { col: "deltat_avg", key: "delta_t", title: "Chỉ số Delta-T (Bốc hơi)", unit: "°C", icon: "droplets", cat: "thermal", color: "#fb7185" },
    { col: "humidity_avg", key: "humidity", title: "Độ ẩm tương đối", unit: "%", icon: "droplet", cat: "moisture", color: "#22c55e" },
    { col: "rainfall", key: "rainfall", title: "Lượng mưa (1 giờ)", unit: "mm", icon: "cloud-rain", cat: "moisture", color: "#38bdf8" },
    { col: "rainfall_total", key: "rainfall_total", title: "Lượng mưa tích lũy", unit: "mm", icon: "cloud-rain-wind", cat: "moisture", color: "#14b8a6" },
    { col: "atmos_pressure_avg", key: "atmos_pressure", title: "Áp suất khí quyển", unit: "hPa", icon: "gauge", cat: "wind_pressure", color: "#60a5fa" },
    { col: "msl_pressure", key: "msl_pressure", title: "Áp suất mực nước biển", unit: "hPa", icon: "gauge", cat: "wind_pressure", color: "#818cf8" },
    { col: "wind_speed_avg", key: "wind_speed", title: "Tốc độ gió TB", unit: "km/h", icon: "wind", cat: "wind_pressure", color: "#f59e0b" },
    { col: "wind_speed_min", key: "wind_speed_min", title: "Tốc độ gió nhỏ nhất", unit: "km/h", icon: "wind", cat: "wind_pressure", color: "#38bdf8" },
    { col: "wind_speed_max", key: "wind_speed_max", title: "Tốc độ gió lớn nhất", unit: "km/h", icon: "wind", cat: "wind_pressure", color: "#ef4444" },
    { col: "wind_dir_deg_avg", key: "wind_direction", title: "Hướng gió", unit: "°", icon: "compass", cat: "wind_pressure", color: "#14b8a6" },
    { col: "wind_dir_var_avg", key: "wind_dir_var", title: "Độ biến thiên hướng gió", unit: "°", icon: "compass", cat: "wind_pressure", color: "#a78bfa" },
    { col: "solar_rad_avg", key: "solar_radiation", title: "Bức xạ mặt trời", unit: "W/m²", icon: "sun", cat: "solar", color: "#facc15" },
    { col: "uv_index_avg", key: "uv_index", title: "Chỉ số UV", unit: "UV", icon: "sun-medium", cat: "solar", color: "#fb923c" },
  ];

  const CATEGORY_LABELS = {
    ALL: "Tất cả thông số",
    thermal: "Nhiệt độ & Delta-T",
    moisture: "Độ ẩm & Lượng mưa",
    wind_pressure: "Gió & Áp suất",
    solar: "Bức xạ & UV",
    soil: "Nhiệt độ / pH / EC đất",
    nutrients: "Dinh dưỡng NPK đất",
    power: "Nguồn pin & Sóng 4G",
    other: "Thông số khác",
  };

  const DEPTH_METRIC_META = {
    temperature: { title: "Nhiệt độ đất (3 độ sâu)", unit: "°C", icon: "thermometer", cat: "soil" },
    moisture: { title: "Độ ẩm đất (3 độ sâu)", unit: "%", icon: "droplets", cat: "soil" },
    ph: { title: "Độ pH đất (3 độ sâu)", unit: "pH", icon: "flask-conical", cat: "soil" },
    ec: { title: "Độ dẫn điện EC (3 độ sâu)", unit: "µS/cm", icon: "zap", cat: "soil" },
    salinity: { title: "Độ mặn đất (3 độ sâu)", unit: "ppm", icon: "waves", cat: "soil" },
    nitrogen: { title: "Đạm N (3 độ sâu)", unit: "mg/kg", icon: "sprout", cat: "nutrients" },
    phosphorus: { title: "Lân P (3 độ sâu)", unit: "mg/kg", icon: "sprout", cat: "nutrients" },
    potassium: { title: "Kali K (3 độ sâu)", unit: "mg/kg", icon: "sprout", cat: "nutrients" },
  };

  const SINGLE_METRIC_META = Object.fromEntries([
    ...EXCHANGE_COLUMN_SPECS.map((s) => [s.key, { title: s.title, unit: s.unit, icon: s.icon, cat: s.cat, color: s.color }]),
    ["rainfall_last_24hrs", { title: "Lượng mưa 24 giờ qua", unit: "mm", icon: "cloud-rain-wind", cat: "moisture", color: "#0284c7" }],
    ["wind_gust", { title: "Gió giật", unit: "km/h", icon: "wind", cat: "wind_pressure", color: "#fb7185" }],
    ["apparent_temperature_avg", { title: "Nhiệt độ cảm nhận", unit: "°C", icon: "thermometer-sun", cat: "thermal", color: "#f59e0b" }],
    ["feels_like", { title: "Nhiệt độ cảm nhận", unit: "°C", icon: "thermometer-sun", cat: "thermal", color: "#f59e0b" }],
    ["pressure", { title: "Áp suất khí quyển", unit: "hPa", icon: "gauge", cat: "wind_pressure", color: "#60a5fa" }],
    ["vapour_pressure_deficit", { title: "Thâm hụt áp suất hơi (VPD)", unit: "kPa", icon: "cloud-fog", cat: "moisture", color: "#a78bfa" }],
    ["vapour_pressure", { title: "Áp suất hơi bão hòa", unit: "kPa", icon: "cloud-fog", cat: "moisture", color: "#38bdf8" }],
    ["battery_voltage", { title: "Điện áp pin", unit: "V", icon: "battery-charging", cat: "power", color: "#22c55e" }],
    ["solar_voltage", { title: "Điện áp pin mặt trời", unit: "V", icon: "sun", cat: "power", color: "#facc15" }],
    ["battery_pct", { title: "Mức pin", unit: "%", icon: "battery", cat: "power", color: "#22c55e" }],
    ["signal_strength_dbm", { title: "Cường độ tín hiệu (RSSI)", unit: "dBm", icon: "signal", cat: "power", color: "#38bdf8" }],
    ["signal_dbm", { title: "Cường độ tín hiệu (RSSI)", unit: "dBm", icon: "signal", cat: "power", color: "#38bdf8" }],
    ["csq", { title: "Chất lượng sóng 4G (CSQ)", unit: "csq", icon: "radio-tower", cat: "power", color: "#a78bfa" }],
    ["water_volume", { title: "Lưu lượng nước", unit: "L", icon: "droplets", cat: "moisture", color: "#38bdf8" }],
    ["cumulative_water", { title: "Tổng lượng nước tích lũy", unit: "L", icon: "waves", cat: "moisture", color: "#14b8a6" }],
    ["water_level", { title: "Mực nước", unit: "m", icon: "waves", cat: "moisture", color: "#38bdf8" }],
  ]);

  function recordDeviceSnapshotSeries(snap, exchangeRows = []) {
    if (!snap || !snap.device_id) return;
    const nowTag = window.ERPTime.nowTime();
    const baseTime = window.ERPTime.formatTime(snap.latest_timestamp_utc, nowTag);

    // Seed ALL 15 numeric Weather Exchange columns when buffer is not yet populated with historical rows
    const existingBuf = state.seriesHistory[snap.device_id];
    const needsExchangeSeed = snap.source_code === "weather" && Array.isArray(exchangeRows) && exchangeRows.length > 0 &&
      (!existingBuf || (existingBuf.atmos_pressure?.length || 0) <= 1);
    if (needsExchangeSeed) {
      const ordered = [...exchangeRows].reverse().slice(-32);
      ordered.forEach((row) => {
        const t = window.ERPTime.formatHHMM(row.time, nowTag);
        EXCHANGE_COLUMN_SPECS.forEach((sp) => {
          if (row[sp.col] != null) pushSeriesPoint(snap.device_id, sp.key, sp.title, sp.unit, t, row[sp.col], row.time);
        });
      });
    }

    // Record ALL snapshot readings cleanly (AxisTech weather/soil/water/gateway metrics + power)
    const sampleTime = state.seriesHistory[snap.device_id] ? nowTag : baseTime;
    const snapTs = snap.latest_timestamp_utc || Date.now();
    (snap.readings || []).forEach((r) => {
      if (r.value == null) return;
      const key = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
      const lbl = window.ERPIcons.getMetricMeta(r.metric, r.depth_level).label;
      pushSeriesPoint(snap.device_id, key, lbl, r.unit || "", sampleTime, r.value, r.timestamp_utc || snapTs);
    });
    if (snap.metadata?.battery_level != null) {
      pushSeriesPoint(snap.device_id, "battery_pct", "Battery Charge", "%", sampleTime, snap.metadata.battery_level, snapTs);
    }
    if (snap.metadata?.signal_strength_dbm != null) {
      pushSeriesPoint(snap.device_id, "signal_dbm", "Signal Strength RSSI", "dBm", sampleTime, snap.metadata.signal_strength_dbm, snapTs);
    }
  }

  function ingestHistoryReadings(readings = []) {
    (readings || []).forEach((r) => {
      if (!r || !r.device_id || r.value == null) return;
      const key = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
      const lbl = r.depth_level
        ? `${r.metric} ${r.depth_level * 10}cm`
        : (SINGLE_METRIC_META[r.metric]?.title || r.metric);
      const rawTs = String(r.timestamp_utc || r.recorded_at || "");
      const timeLabel = window.ERPTime.formatShortDateTime(r.timestamp_utc || r.recorded_at, rawTs);
      pushSeriesPoint(r.device_id, key, lbl, r.unit || "", timeLabel, r.value, rawTs);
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

    const matchedTab = Object.entries(TAB_ROUTES).find(([, route]) => path.startsWith(route))?.[0];
    if (matchedTab) switchTab(matchedTab, { skipPush: true });
  }

  function switchTab(tabName, opts = {}) {
    state.activeTab = tabName;
    document.querySelectorAll(".nav-item").forEach((b) => b.classList.toggle("active", b.dataset.tab === tabName));
    if (window.U417Sidebar) window.U417Sidebar.setActive(tabName);
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${tabName}`));
    syncBrowserUrl(tabName, opts);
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
          return `<span class="badge badge-info badge-wrap tabular-nums" title="${mm.tooltip}">${mm.label}: ${r.value ?? "-"} ${r.unit || ""}</span>`;
        })
        .join("");

      return `<div class="product-card ${isSelected ? "active" : ""}" data-product-id="${dev.id}">
        <div class="sensor-card-head">
          <div class="sensor-title-wrap">
            <div class="icon-avatar" style="width:40px;height:40px;">${window.ERPIcons.deviceIconHtml(dev.source_code, 20)}</div>
            <div style="min-width:0;">
              <strong>${dev.name}</strong>
              <div class="mono" style="color:var(--muted)">${dev.external_id} · ${dev.source_code}</div>
            </div>
          </div>
          <div class="sensor-status-group">
            ${powerBadge(dev, snap)}
            ${badge(snap.status)}
          </div>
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
      $("productMetricPills").innerHTML = "";
      $("componentChartsGrid").innerHTML = "";
      $("detailSoilProfile").style.display = "none";
      $("detailAlertsBox").innerHTML = "";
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

    // Render ALL live metrics (zero truncation)
    $("detailKpiMetrics").innerHTML = readings.map((r) => {
      const mm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
      return `
      <div class="metric-box" title="${mm.tooltip}">
        <div class="metric-name">${mm.label}</div>
        <div class="metric-val tabular-nums">${r.value ?? "-"} <small>${r.unit || ""}</small></div>
      </div>
    `;
    }).join("") || `<div class="kpi-sub">Chưa có thông số đo hoạt động (NO_DATA / Epoch sentinel).</div>`;

    // Build ALL component chart specs and category filter pills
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

    $("productMetricPills").innerHTML = pills.map((p) => `
      <button type="button" class="metric-pill ${state.selectedMetricFilter === p.key ? "active" : ""}" data-metric-key="${p.key}" title="${p.tooltip}">${p.label}</button>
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

    // Pinned single-scale primary component graph (matches first visible component so Y-axis stays accurate)
    const primarySpec = visibleSpecs[0] || allSpecs[0];
    window.ERPCharts.renderRealtimeSeries($("productRealtimeCanvas"), $("productRealtimeTooltip"), {
      series: primarySpec ? primarySpec.series : [],
      emptyText: `Awaiting telemetry readings for ${dev.name} (${dev.external_id})...`,
    });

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

  function renderOverview(d) {
    $("syncMeta").textContent = `Syncs: ${d.sync_status.sync_count || 0} | Bridge: ${d.sync_status.bridge_health}`;
    if (window.U417Sidebar) window.U417Sidebar.setIncidentCount(Number(d.open_incidents || 0));
    const banner = $("errorBanner");
    if (d.sync_status && d.sync_status.last_error) {
      banner.textContent = `Sync Diagnostic: ${d.sync_status.last_error}`;
      banner.style.display = "block";
    } else if (!(d.projects || []).length) {
      banner.textContent = "No projects loaded from Bridge yet. Click Sync Now or verify Bridge service.";
      banner.style.display = "block";
    } else {
      banner.style.display = "none";
    }

    const sec = state.security || d.security || {};
    const encLabel = sec.encryption_at_rest ? sec.encryption_algorithm : "Standby";
    const snapMap = Object.fromEntries((d.snapshots || []).map((s) => [s.device_id, s]));
    const onCount = (d.devices || []).filter((dev) => getDevicePowerState(dev, snapMap[dev.id]).isOn).length;
    const offCount = Math.max(0, (d.devices || []).length - onCount);
    const kpis = [
      ["AxisTech IoT Fleet", d.total_devices, `${onCount} ON · ${offCount} OFF (${d.live_devices} LIVE)`, "cpu"],
      ["Open Incidents", d.open_incidents, `${d.acknowledged_incidents} Acknowledged · ${d.active_policies} Policies`, "bell-ring"],
      ["Fields & Assets", d.total_fields, `${d.total_assets} Assets · ${d.providers?.length || 0} Providers`, "satellite"],
      ["ISO 27001 Security", sec.audit_chain_verified !== false ? "VERIFIED" : "ALERT", `Crypto: ${encLabel}`, "shield-check"],
    ];
    const kpiGridEl = $("kpiGrid");
    if (kpiGridEl) {
      if (kpiGridEl.dataset.u098Mounted !== "1" || kpiGridEl.querySelectorAll(".kpi-card").length !== kpis.length) {
        kpiGridEl.innerHTML = kpis.map(([lbl, val, sub, icon], idx) => `
          <div class="kpi-card" data-kpi-idx="${idx}">
            <div>
              <div class="kpi-label">${escapeHtml(lbl)}</div>
              <div class="kpi-value tabular-nums" data-kpi-val="${idx}">${escapeHtml(val)}</div>
              <div class="kpi-sub" data-kpi-sub="${idx}">${escapeHtml(sub)}</div>
            </div>
            <div class="kpi-icon"><i data-lucide="${escapeHtml(icon)}"></i></div>
          </div>
        `).join("");
        kpiGridEl.dataset.u098Mounted = "1";
        kpis.forEach(([lbl, val], idx) => {
          const valEl = kpiGridEl.querySelector(`[data-kpi-val="${idx}"]`);
          if (valEl && typeof val === "number" && isFinite(val) && window.ERPKpiRolling) {
            window.ERPKpiRolling.attach(valEl, val, { decimals: 0, label: lbl });
          }
        });
      } else {
        kpis.forEach(([lbl, val, sub], idx) => {
          const valEl = kpiGridEl.querySelector(`[data-kpi-val="${idx}"]`);
          const subEl = kpiGridEl.querySelector(`[data-kpi-sub="${idx}"]`);
          if (valEl) {
            if (typeof val === "number" && isFinite(val)) {
              setRollingKpiValue(valEl, val, lbl);
            } else {
              valEl.textContent = String(val ?? "-");
            }
          }
          if (subEl) subEl.textContent = String(sub ?? "");
        });
      }
    }

    renderCascadingWorkflow(d);

    const w = d.latest_weather || {};
    const keys = Object.keys(w);
    $("weatherOverview").innerHTML = keys.length
      ? keys.map((k) => {
          const mm = window.ERPIcons.getMetricMeta(k);
          return `<div class="metric-box" title="${mm.tooltip}"><div class="metric-name">${mm.label}</div><div class="metric-val tabular-nums">${Number(w[k]).toFixed(2)}</div></div>`;
        }).join("")
      : `<div class="kpi-sub">Chưa có dữ liệu thời tiết trực tiếp trong dự án này.</div>`;

    $("isoGrid").innerHTML = Object.entries(d.iso_compliance || {}).map(([k, v]) => `
      <div class="iso-row"><strong>${k}</strong><span class="badge badge-ok">${v}</span></div>
    `).join("");

    $("overviewDevicesBody").innerHTML = (d.devices || []).map((dev) => {
      const s = snapMap[dev.id] || {};
      const batt = s.metadata?.battery_level != null ? `${s.metadata.battery_level}%` : "-";
      const sig = s.metadata?.signal_strength_dbm != null
        ? `${window.ERPInspector.rssiBarsHtml(s.metadata.signal_strength_dbm)} ${s.metadata.signal_strength_dbm} dBm`
        : "-";
      const ts = window.ERPTime.formatDateTime(s.latest_timestamp_utc, "NO_DATA");
      return `<tr class="clickable-row" data-device-id="${dev.id}">
        <td data-label="Device"><div style="display:flex;align-items:center;gap:9px;min-width:0;"><span class="icon-avatar" style="width:32px;height:32px;">${window.ERPIcons.deviceIconHtml(dev.source_code, 16)}</span><strong>${dev.name}</strong></div></td>
        <td data-label="External ID"><code>${dev.external_id}</code></td>
        <td data-label="Source">${dev.source_code}</td>
        <td data-label="Comm">${dev.comm_type || "-"}</td>
        <td data-label="Power">${powerBadge(dev, s)}</td>
        <td data-label="Telemetry">${badge(s.status || "UNKNOWN")}</td>
        <td data-label="Battery / Signal" class="tabular-nums">${batt} / ${sig}</td>
        <td data-label="Last Reported (UTC+7)" class="tabular-nums">${ts}</td>
      </tr>`;
    }).join("") || '<tr><td colspan="8">No devices in selected project</td></tr>';

    $("overviewDevicesBody").querySelectorAll("tr[data-device-id]").forEach((tr) => {
      tr.addEventListener("click", () => openInspectorForDevice(tr.dataset.deviceId));
    });
  }

  function renderTelemetry(d) {
    const devMap = Object.fromEntries((d.devices || []).map((dev) => [dev.id, dev]));
    const isPhone = window.innerWidth <= 768;
    $("telemetryCards").innerHTML = (d.snapshots || []).map((s) => {
      const dev = devMap[s.device_id] || { name: s.external_id, source_code: s.source_code };
      const soilHtml = s.source_code === "soilprobe" ? window.ERPCharts.renderSoilDepthHtml(s.readings) : "";
      const allReadings = s.readings || [];
      const expanded = state.telemetryExpanded?.[s.device_id] === true;
      const shownReadings = (isPhone && !expanded && allReadings.length > 4) ? allReadings.slice(0, 4) : allReadings;
      const extraCount = allReadings.length - shownReadings.length;
      const moreBtnHtml = (isPhone && allReadings.length > 4)
        ? `<button type="button" class="telemetry-more-btn" data-expand-dev="${s.device_id}">${expanded ? "Thu gọn" : `Xem thêm (+${extraCount} thông số)`}</button>`
        : "";
      const metricsHtml = soilHtml || `<div class="metric-grid">
        ${shownReadings.map((r) => {
          const mm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
          return `
          <div class="metric-box" title="${mm.tooltip}">
            <div class="metric-name">${mm.label}</div>
            <div class="metric-val tabular-nums">${r.value ?? "-"} <small>${r.unit || ""}</small></div>
          </div>
        `;
        }).join("") || '<div class="kpi-sub">Chưa có dữ liệu đo (Epoch 1970 / NO_DATA guarded)</div>'}
      </div>${moreBtnHtml}`;

      return `<div class="sensor-card" data-device-id="${s.device_id}">
        <div class="sensor-card-head">
          <div class="sensor-title-wrap">
            <div class="icon-avatar">${window.ERPIcons.deviceIconHtml(s.source_code, 22)}</div>
            <div style="min-width:0;"><strong>${dev.name}</strong><div class="mono" style="color:var(--muted)">${s.external_id} · ${s.source_code}</div></div>
          </div>
          <div class="sensor-status-group">
            ${powerBadge(dev, s)}
            ${badge(s.status)}
          </div>
        </div>
        ${metricsHtml}
      </div>`;
    }).join("") || '<div class="kpi-sub">No sensor telemetry snapshots in this project.</div>';

    $("telemetryCards").querySelectorAll(".telemetry-more-btn[data-expand-dev]").forEach((btn) => {
      btn.addEventListener("click", (ev) => {
        ev.stopPropagation();
        if (!state.telemetryExpanded) state.telemetryExpanded = {};
        const did = btn.dataset.expandDev;
        state.telemetryExpanded[did] = !state.telemetryExpanded[did];
        renderTelemetry(d);
      });
    });

    $("telemetryCards").querySelectorAll(".sensor-card[data-device-id]").forEach((card) => {
      card.addEventListener("click", () => openInspectorForDevice(card.dataset.deviceId));
    });
    renderTelemetryTrendChart();
  }

  function renderForecast(bundle) {
    const met = bundle?.met_norway || { status: "DISCONNECTED", days: [], steps: [] };
    const janes = bundle?.janes_weather || { status: "DISCONNECTED", spray_windows: [], spray_hours: [] };
    const f = (v, suffix = "") => (v == null ? "-" : `${Number(v).toFixed(1)}${suffix}`);

    $("metStatusBadge").className = `badge ${met.status === "CONNECTED" ? "badge-ok" : "badge-warn"}`;
    $("metStatusBadge").textContent = met.status;
    $("metLocationMeta").textContent = met.location
      ? `${met.location.name || "Project Location"} · TZ: UTC+7 (VN) · Updated: ${window.ERPTime.formatDateTime(met.updated_at_utc, "-")}`
      : "No MET Norway forecast location metadata";

    const steps = met.steps || [];
    const cur = steps[met.current_step_index || 0] || steps[0];
    $("metCurrentGrid").innerHTML = cur
      ? [
          ["Nhiệt độ không khí", "Nhiệt độ môi trường không khí", f(cur.temperature, " °C")],
          ["Nhiệt độ cảm nhận", "Nhiệt độ cảm nhận thực tế", f(cur.feels_like, " °C")],
          ["Độ ẩm tương đối", "Độ ẩm không khí tương đối", f(cur.humidity, " %")],
          ["Áp suất khí quyển", "Áp suất khí quyển tại trạm", f(cur.pressure, " hPa")],
          ["Tốc độ gió TB", "Tốc độ gió trung bình", f(cur.wind_speed, " km/h")],
          ["Lượng mưa (1h / 6h)", "Lượng mưa dự báo trong 1 giờ và 6 giờ", `${f(cur.precipitation_1h)} / ${f(cur.precipitation_6h, " mm")}`],
          ["Chỉ số UV", "Chỉ số tia cực tím (UV)", f(cur.uv_index)],
          ["Độ che phủ mây", "Tỷ lệ mây che phủ bầu trời", f(cur.cloud_cover, " %")],
        ].map(([n, tip, v]) => `<div class="metric-box" title="${tip}"><div class="metric-name">${n}</div><div class="metric-val tabular-nums">${v}</div></div>`).join("")
      : `<div class="kpi-sub">Chưa có dữ liệu bước dự báo hiện tại</div>`;

    $("forecastDaysGrid").innerHTML = (met.days || []).map((d) => `
      <div class="forecast-day-card">
        <div class="forecast-day-date">${d.date}</div>
        ${window.ERPIcons.weatherSymbolHtml(d.symbol, 28)}
        <div class="forecast-day-temps tabular-nums">${f(d.temperature_max, "°")} / ${f(d.temperature_min, "°")}</div>
        <div class="kpi-sub tabular-nums">Rain: ${f(d.precipitation, " mm")}</div>
        ${window.ERPIcons.weatherSymbolBadgeHtml(d.symbol)}
      </div>
    `).join("") || `<div class="kpi-sub">No forecast days available</div>`;

    $("forecastStepsBody").innerHTML = steps.slice(0, 24).map((s) => `
      <tr class="tabular-nums">
        <td data-label="Time (UTC+7)">${window.ERPTime.formatDateTime(s.time_utc || s.time_local, "-")}</td>
        <td data-label="Temp (°C)">${f(s.temperature)}</td>
        <td data-label="Feels (°C)">${f(s.feels_like)}</td>
        <td data-label="RH (%)">${f(s.humidity)}</td>
        <td data-label="Pressure (hPa)">${f(s.pressure)}</td>
        <td data-label="Wind (km/h)">${f(s.wind_speed)}</td>
        <td data-label="Rain 1h (mm)">${f(s.precipitation_1h)}</td>
        <td data-label="Cloud (%)">${f(s.cloud_cover)}</td>
        <td data-label="UV">${f(s.uv_index)}</td>
        <td data-label="Symbol">${window.ERPIcons.weatherSymbolBadgeHtml(s.symbol)}</td>
      </tr>
    `).join("") || '<tr><td colspan="10">No hourly forecast steps</td></tr>';

    window.ERPCharts.renderForecastChart($("forecastCanvas"), $("forecastTooltip"), steps);

    const fcSteps = steps.slice(0, 24);
    const curSymbolHtml = cur ? window.ERPIcons.weatherSymbolBadgeHtml(cur.symbol) : "";
    if ($("forecastSymbolStrip")) {
      $("forecastSymbolStrip").innerHTML = fcSteps.slice(0, 10).map((s) => {
        const hhmm = window.ERPTime.formatHHMM(s.time_utc || s.time_local, "-");
        const symMeta = window.ERPIcons.getWeatherSymbolMeta(s.symbol);
        return `<div class="forecast-hour-chip" style="border-top:2px solid ${symMeta.color};">
          <div class="forecast-hour-time">${hhmm}</div>
          ${window.ERPIcons.weatherSymbolHtml(s.symbol, 20)}
          <div class="forecast-hour-temp tabular-nums">${f(s.temperature, "°C")}</div>
          <div class="kpi-sub tabular-nums" style="margin-top:0;font-size:0.69rem;">RH ${f(s.humidity, "%")} · ${f(s.precipitation_1h ?? 0, " mm")}</div>
        </div>`;
      }).join("");
    }

    const uvNow = Number(cur?.uv_index ?? 0);
    const uvBadge = uvNow >= 8
      ? `<span class="badge badge-danger">Very High UV</span>`
      : uvNow >= 6
        ? `<span class="badge badge-warn">High UV</span>`
        : `<span class="badge badge-ok">Low / Moderate UV</span>`;

    const fcPts = (fn) => fcSteps.filter((s) => fn(s) != null).map((s) => ({
      t: window.ERPTime.formatHHMM(s.time_utc || s.time_local, ""),
      ts: s.time_utc || s.time_local || "",
      v: Number(fn(s)),
    }));
    const tempSeries = [
      { label: "Nhiệt độ không khí", unit: "°C", color: "#38bdf8", points: fcPts((s) => s.temperature) },
      { label: "Nhiệt độ cảm nhận", unit: "°C", color: "#f59e0b", points: fcPts((s) => s.feels_like) },
    ];
    const dewPts = fcPts((s) => s.dew_point);
    if (dewPts.length) tempSeries.push({ label: "Điểm sương", unit: "°C", color: "#22c55e", points: dewPts });

    window.ERPCharts.renderComponentChartsGrid($("forecastComponentCharts"), [
      {
        id: "fc_temp",
        title: "Nhiệt độ không khí, Cảm nhận & Điểm sương",
        subtitle: "Nhiệt độ môi trường không khí, cảm nhận thực tế & điểm sương (2m)",
        unit: "°C",
        icon: "thermometer-sun",
        accentColor: "#f59e0b",
        badgeHtml: curSymbolHtml,
        series: tempSeries,
      },
      {
        id: "fc_rain",
        title: "Lượng mưa (1 giờ)",
        subtitle: "Lượng mưa dự báo trong 1 giờ phục vụ kế hoạch phun",
        unit: "mm",
        icon: "cloud-rain",
        accentColor: "#0ea5e9",
        chartType: "bar",
        badgeHtml: curSymbolHtml,
        series: [{ label: "Lượng mưa (1 giờ)", unit: "mm", color: "#0ea5e9", points: fcPts((s) => s.precipitation_1h ?? s.precipitation_6h ?? 0) }],
      },
      {
        id: "fc_rh",
        title: "Độ ẩm tương đối",
        subtitle: "Độ ẩm không khí tương đối & nguy cơ đọng sương",
        unit: "%",
        icon: "droplet",
        accentColor: "#14b8a6",
        series: [{ label: "Độ ẩm tương đối", unit: "%", color: "#14b8a6", points: fcPts((s) => s.humidity) }],
      },
      {
        id: "fc_wind",
        title: "Tốc độ gió TB",
        subtitle: "Tốc độ gió trung bình đánh giá độ bay tạt",
        unit: "km/h",
        icon: "wind",
        accentColor: "#a78bfa",
        series: [{ label: "Tốc độ gió TB", unit: "km/h", color: "#a78bfa", points: fcPts((s) => s.wind_speed) }],
      },
      {
        id: "fc_pressure",
        title: "Áp suất khí quyển",
        subtitle: "Áp suất khí quyển tại trạm",
        unit: "hPa",
        icon: "gauge",
        accentColor: "#60a5fa",
        series: [{ label: "Áp suất khí quyển", unit: "hPa", color: "#60a5fa", points: fcPts((s) => s.pressure) }],
      },
      {
        id: "fc_cloud",
        title: "Độ che phủ mây",
        subtitle: "Tỷ lệ mây che phủ bầu trời trong 24 giờ",
        unit: "%",
        icon: "cloud",
        accentColor: "#94a3b8",
        badgeHtml: curSymbolHtml,
        series: [{ label: "Độ che phủ mây", unit: "%", color: "#94a3b8", points: fcPts((s) => s.cloud_cover) }],
      },
      {
        id: "fc_uv",
        title: "Chỉ số UV",
        subtitle: "Chỉ số tia cực tím (UV) theo dõi cường độ nắng",
        unit: "UV",
        icon: "sun",
        accentColor: "#facc15",
        badgeHtml: uvBadge,
        series: [{ label: "Chỉ số UV", unit: "UV", color: "#facc15", points: fcPts((s) => s.uv_index) }],
      },
    ]);

    $("janesStatusBadge").className = `badge ${janes.status === "CONNECTED" ? "badge-ok" : "badge-warn"}`;
    $("janesStatusBadge").textContent = janes.status;
    $("janesBody").innerHTML = janes.status === "CONNECTED"
      ? (janes.spray_windows || []).map((w) => `<div class="stack-item"><span>${window.ERPTime.formatDateTime(w.start_utc)} &rarr; ${window.ERPTime.formatDateTime(w.end_utc)}</span>${badge(w.quality || "IDEAL")}</div>`).join("") || '<div class="kpi-sub">Connected — no spray windows returned.</div>'
      : `<div class="stack-item"><span>Jane's Weather provider is not connected on this project in AxisStream HQ.</span><span class="badge badge-warn">DISCONNECTED</span></div>`;
  }

  function renderFieldsAndAssets(fields, assets, providers) {
    $("fieldsList").innerHTML = fields.map((f) => `
      <div class="stack-item">
        <div><strong>${f.name}</strong><div class="kpi-sub">${f.address || f.category}</div></div>
        <span class="badge badge-info">${(f.sites || []).length} site(s)</span>
      </div>
    `).join("") || '<div class="kpi-sub">No fields registered</div>';

    $("assetsBody").innerHTML = assets.map((a) => `
      <tr>
        <td data-label="Asset"><div style="display:flex;align-items:center;gap:8px;min-width:0;"><span class="icon-avatar" style="width:32px;height:32px;">${window.ERPIcons.assetIconHtml(a.asset_type, 16)}</span><strong>${a.name}</strong></div></td>
        <td data-label="Type">${a.asset_type}</td>
        <td data-label="Make / Model">${a.make || "-"} ${a.model || ""}</td>
        <td data-label="Capacity / Plate" class="tabular-nums">${a.capacity_litres ? `${a.capacity_litres} L` : (a.number_plate || "-")}</td>
        <td data-label="GPS Position" class="mono">${a.position ? `${a.position.latitude.toFixed(5)}, ${a.position.longitude.toFixed(5)}` : "-"}</td>
      </tr>
    `).join("") || '<tr><td colspan="5">No assets in project</td></tr>';

    $("providersList").innerHTML = providers.map((p) => `
      <div class="stack-item"><strong>${p.name}</strong>${badge(p.status)}</div>
    `).join("") || '<div class="kpi-sub">No connected external providers</div>';
  }

  function resolveForecastLocation(forecast, devices = [], fields = []) {
    const ml = forecast?.met_norway?.location;
    if (ml && Number.isFinite(Number(ml.latitude)) && Number.isFinite(Number(ml.longitude))) {
      return {
        name: ml.name || "AxisStream Forecast Site",
        latitude: Number(ml.latitude),
        longitude: Number(ml.longitude),
        elevation: ml.elevation ?? null,
        time_zone: ml.time_zone || "UTC",
        source: "MET Norway Location (AxisStream HQ)",
      };
    }
    const ws = (devices || []).find((d) => d.source_code === "weather" && d.coordinates) || (devices || []).find((d) => d.coordinates);
    if (ws && ws.coordinates) {
      return {
        name: `${ws.name} (Fallback)`,
        latitude: Number(ws.coordinates.latitude),
        longitude: Number(ws.coordinates.longitude),
        elevation: null,
        time_zone: "UTC",
        source: "Active Device Coordinates",
      };
    }
    for (const f of fields || []) {
      for (const s of f.sites || []) {
        const ring = s.geojson?.coordinates?.[0];
        if (Array.isArray(ring) && ring.length) {
          const avgLon = ring.reduce((acc, pt) => acc + Number(pt[0]), 0) / ring.length;
          const avgLat = ring.reduce((acc, pt) => acc + Number(pt[1]), 0) / ring.length;
          if (Number.isFinite(avgLat) && Number.isFinite(avgLon)) {
            return {
              name: f.name || s.name || "Field Centroid",
              latitude: avgLat,
              longitude: avgLon,
              elevation: null,
              time_zone: "UTC",
              source: "Field GeoJSON Centroid",
            };
          }
        }
      }
    }
    return null;
  }

  const API_FORECAST_METRICS = [
    { key: "temperature", title: "Nhiệt độ không khí", tooltip: "Nhiệt độ môi trường không khí", unit: "°C", color: "#38bdf8", chartType: "line", pick: (s) => s.temperature },
    { key: "feels_like", title: "Nhiệt độ cảm nhận", tooltip: "Nhiệt độ cảm nhận thực tế", unit: "°C", color: "#f59e0b", chartType: "line", pick: (s) => s.feels_like },
    { key: "dew_point", title: "Điểm sương", tooltip: "Nhiệt độ điểm sương", unit: "°C", color: "#22c55e", chartType: "line", pick: (s) => s.dew_point },
    { key: "precipitation_1h", title: "Lượng mưa (1 giờ)", tooltip: "Lượng mưa trong 1 giờ", unit: "mm", color: "#0ea5e9", chartType: "bar", pick: (s) => s.precipitation_1h ?? s.precipitation_6h },
    { key: "humidity", title: "Độ ẩm tương đối", tooltip: "Độ ẩm không khí tương đối", unit: "%", color: "#14b8a6", chartType: "line", pick: (s) => s.humidity },
    { key: "wind_speed", title: "Tốc độ gió TB", tooltip: "Tốc độ gió trung bình", unit: "km/h", color: "#a78bfa", chartType: "line", pick: (s) => s.wind_speed },
    { key: "pressure", title: "Áp suất khí quyển", tooltip: "Áp suất khí quyển tại trạm", unit: "hPa", color: "#60a5fa", chartType: "line", pick: (s) => s.pressure },
    { key: "cloud_cover", title: "Độ che phủ mây", tooltip: "Tỷ lệ mây che phủ bầu trời", unit: "%", color: "#94a3b8", chartType: "line", pick: (s) => s.cloud_cover },
    { key: "uv_index", title: "Chỉ số UV", tooltip: "Chỉ số tia cực tím (UV)", unit: "UV", color: "#facc15", chartType: "line", pick: (s) => s.uv_index },
  ];

  function renderApiModuleDevice() {
    if (!$("tab-api-module")) return;
    const isDevices = state.apiModuleMode !== "forecast";
    document.querySelectorAll(".mode-tab-btn[data-api-mode]").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.apiMode === (isDevices ? "devices" : "forecast"));
    });
    if ($("apiModuleDeviceControls")) $("apiModuleDeviceControls").style.display = isDevices ? "flex" : "none";
    if ($("apiModuleForecastControls")) $("apiModuleForecastControls").style.display = isDevices ? "none" : "flex";

    const devices = state.dash?.devices || [];
    const snapshots = state.dash?.snapshots || [];
    const snapMap = Object.fromEntries(snapshots.map((s) => [s.device_id, s]));

    if (isDevices) {
      if (!devices.some((d) => d.id === state.apiModuleDeviceId)) {
        const liveDev = devices.find((d) => getDevicePowerState(d, snapMap[d.id]).isOn);
        state.apiModuleDeviceId = liveDev?.id || devices[0]?.id || "";
      }
      const selEl = $("apiModuleDeviceSelect");
      if (selEl) {
        selEl.innerHTML = devices.map((d) => {
          const pw = getDevicePowerState(d, snapMap[d.id]);
          return `<option value="${d.id}">${d.name} (${d.external_id}) · ${pw.label}</option>`;
        }).join("") || '<option value="">No devices synced</option>';
        selEl.value = state.apiModuleDeviceId;
      }

      const dev = devices.find((d) => d.id === state.apiModuleDeviceId);
      const snap = snapMap[dev?.id] || { status: "NO_DATA", readings: [] };
      const devBuf = (dev && state.seriesHistory[dev.id]) || {};
      const metricKeys = Object.keys(devBuf).filter((k) => devBuf[k]?.length);
      if (!metricKeys.includes(state.apiModuleMetric)) {
        state.apiModuleMetric = metricKeys[0] || snap.readings?.[0]?.metric || "";
      }

      if ($("apiModuleMetricPills")) {
        $("apiModuleMetricPills").innerHTML = metricKeys.map((k) => {
          const mm = window.ERPIcons.getMetricMeta(k);
          const lbl = SINGLE_METRIC_META[k]?.title || mm.label;
          return `<button type="button" class="metric-pill ${state.apiModuleMetric === k ? "active" : ""}" data-dev-metric="${k}" title="${mm.tooltip}">${lbl}</button>`;
        }).join("") || `<span class="kpi-sub">Chưa có chuỗi dữ liệu cảm biến cho thiết bị này</span>`;

        $("apiModuleMetricPills").querySelectorAll("[data-dev-metric]").forEach((btn) => {
          btn.addEventListener("click", () => {
            state.apiModuleMetric = btn.dataset.devMetric;
            state.apiModulePage = 1;
            renderApiModuleDevice();
          });
        });
      }

      if ($("apiModuleMapTitle")) $("apiModuleMapTitle").textContent = dev ? `Định vị thiết bị: ${dev.name} (${dev.external_id})` : "Định vị thiết bị";
      if ($("apiModuleLocationBadge")) {
        $("apiModuleLocationBadge").innerHTML = dev ? powerBadge(dev, snap) : `<span class="badge badge-muted">KHÔNG CÓ THIẾT BỊ</span>`;
      }
      if ($("apiModuleGeoSummary")) {
        $("apiModuleGeoSummary").textContent = dev?.coordinates
          ? `GPS: ${Number(dev.coordinates.latitude).toFixed(5)}, ${Number(dev.coordinates.longitude).toFixed(5)} · ${dev.comm_type || "IoT"}`
          : "Thiết bị chưa có GPS cố định — hiển thị GeoJSON vùng";
      }

      apiModuleMap.render({ fields: state.fields, devices, snapshots, assets: state.assets }, state.projectId, {
        selectedDeviceId: dev?.id || "",
      });

      const points = (state.apiModuleMetric && devBuf[state.apiModuleMetric]) ? devBuf[state.apiModuleMetric] : [];
      const meta = SINGLE_METRIC_META[state.apiModuleMetric] || {};
      const curMeta = window.ERPIcons.getMetricMeta(state.apiModuleMetric);
      const metricLabel = meta.title || curMeta.label || state.apiModuleMetric || "Thông số đo";
      const metricUnit = points[0]?.unit || meta.unit || "";
      const metricColor = meta.color || "#38bdf8";

      const vals = points.map((p) => Number(p.v)).filter((n) => isFinite(n));
      const minV = vals.length ? Math.min(...vals).toFixed(2) : "-";
      const maxV = vals.length ? Math.max(...vals).toFixed(2) : "-";
      const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length).toFixed(2) : "-";
      const latestV = vals.length ? vals[vals.length - 1].toFixed(2) : "-";

      if ($("apiModuleMetricTitle")) $("apiModuleMetricTitle").innerHTML = `<i data-lucide="table"></i><span title="${escapeHtml(curMeta.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — ${escapeHtml(dev?.name || "Thiết bị")} · ${escapeHtml(metricLabel)}</span>`;
      const updateApiDevStats = (ws) => {
        if (!$("apiModuleMetricStats")) return;
        const mn = ws && ws.min != null ? Number(ws.min).toFixed(2) : minV;
        const av = ws && ws.avg != null ? Number(ws.avg).toFixed(2) : avgV;
        const mx = ws && ws.max != null ? Number(ws.max).toFixed(2) : maxV;
        const ptsBadge = ws && ws.count != null ? `<span class="stat-pill">${escapeHtml(`${ws.count}${ws.total ? "/" + ws.total : ""} pts`)}</span>` : "";
        $("apiModuleMetricStats").innerHTML = `<span class="stat-pill">Mới nhất <strong>${escapeHtml(latestV)} ${escapeHtml(metricUnit)}</strong></span><span class="stat-pill">Min <strong>${escapeHtml(mn)}</strong></span><span class="stat-pill">TB <strong>${escapeHtml(av)}</strong></span><span class="stat-pill">Max <strong>${escapeHtml(mx)}</strong></span>${ptsBadge}`;
      };
      updateApiDevStats({ min: vals.length ? Math.min(...vals) : null, avg: vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length) : null, max: vals.length ? Math.max(...vals) : null, count: points.length, total: points.length });
      if ($("apiModuleChartHeader")) {
        $("apiModuleChartHeader").textContent = `${metricLabel}${metricUnit ? ` (${metricUnit})` : ""}`;
        $("apiModuleChartHeader").title = curMeta.tooltip;
      }
      if ($("apiModuleChartBadge")) $("apiModuleChartBadge").textContent = `${latestV} ${metricUnit}`.trim();

      const reversedPts = [...points].reverse();
      const safePage = renderTablePagination(
        $("apiModulePagination"),
        reversedPts.length,
        state.apiModulePage,
        API_MODULE_PAGE_SIZE,
        (nextPage) => {
          state.apiModulePage = nextPage;
          renderApiModuleDevice();
        }
      );
      state.apiModulePage = safePage;
      const pageRows = reversedPts.slice((safePage - 1) * API_MODULE_PAGE_SIZE, safePage * API_MODULE_PAGE_SIZE);

      $("apiModuleTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th>Thiết bị</th><th>Thông số</th><th>Giá trị</th><th>Đơn vị</th><th>Nguồn</th></tr>`;
      $("apiModuleTableBody").innerHTML = pageRows.map((pt) => `
        <tr>
          <td data-label="Thời gian (UTC+7)">${escapeHtml(pt.t)}</td>
          <td data-label="Thiết bị">${escapeHtml(dev?.name || "-")}</td>
          <td data-label="Thông số" title="${escapeHtml(curMeta.tooltip)}">${escapeHtml(metricLabel)}</td>
          <td data-label="Giá trị"><strong>${Number(pt.v).toFixed(2)}</strong></td>
          <td data-label="Đơn vị">${escapeHtml(metricUnit || "-")}</td>
          <td data-label="Nguồn">${dev ? powerBadge(dev, snap) : "-"}</td>
        </tr>
      `).join("") || `<tr><td colspan="6">Chưa có bản ghi cho thông số thiết bị đã chọn</td></tr>`;

      window.ERPCharts.renderRealtimeSeries($("apiModuleChartCanvas"), $("apiModuleChartTooltip"), {
        height: 290,
        unit: metricUnit,
        stateKey: `apimod:dev:${dev?.id || ""}:${state.apiModuleMetric}`,
        series: points.length ? [{ label: metricLabel, unit: metricUnit, color: metricColor, points }] : [],
        emptyText: "Đang chờ dữ liệu cảm biến cho thiết bị này...",
        onWindowStats: updateApiDevStats,
      });
    } else {
      const met = state.forecast?.met_norway || { status: "DISCONNECTED", steps: [] };
      const steps = met.steps || [];
      const curStep = steps[met.current_step_index || 0] || steps[0] || null;
      const loc = resolveForecastLocation(state.forecast, devices, state.fields);

      if ($("apiModuleForecastMetricPills")) {
        $("apiModuleForecastMetricPills").innerHTML = API_FORECAST_METRICS.map((fm) => `
          <button type="button" class="metric-pill ${state.apiModuleForecastMetric === fm.key ? "active" : ""}" data-fc-metric="${fm.key}" title="${fm.tooltip}">${fm.title}</button>
        `).join("");
        $("apiModuleForecastMetricPills").querySelectorAll("[data-fc-metric]").forEach((btn) => {
          btn.addEventListener("click", () => {
            state.apiModuleForecastMetric = btn.dataset.fcMetric;
            state.apiModulePage = 1;
            renderApiModuleDevice();
          });
        });
      }

      if ($("apiModuleMapTitle")) $("apiModuleMapTitle").textContent = loc ? `Định vị điểm dự báo: ${loc.name}` : "Định vị điểm dự báo";
      if ($("apiModuleLocationBadge")) {
        $("apiModuleLocationBadge").innerHTML = curStep ? window.ERPIcons.weatherSymbolBadgeHtml(curStep.symbol) : badge(met.status || "DISCONNECTED");
      }
      if ($("apiModuleGeoSummary")) {
        $("apiModuleGeoSummary").textContent = loc
          ? `GPS: ${loc.latitude.toFixed(5)}, ${loc.longitude.toFixed(5)}${loc.elevation != null ? ` · Độ cao: ${loc.elevation}m` : ""} · ${loc.time_zone} (${loc.source})`
          : "Chưa nhận được tọa độ WGS84 dự báo";
      }

      apiModuleMap.renderForecastLocation(loc, curStep, state.fields);

      const fm = API_FORECAST_METRICS.find((x) => x.key === state.apiModuleForecastMetric) || API_FORECAST_METRICS[0];
      const fcPoints = steps
        .filter((s) => fm.pick(s) != null)
        .map((s) => ({
          t: window.ERPTime.formatShortDateTime(s.time_utc || s.time_local, ""),
          ts: s.time_utc || s.time_local || "",
          v: Number(fm.pick(s)),
          step: s,
        }));

      const vals = fcPoints.map((p) => p.v).filter((n) => isFinite(n));
      const minV = vals.length ? Math.min(...vals).toFixed(1) : "-";
      const maxV = vals.length ? Math.max(...vals).toFixed(1) : "-";
      const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length).toFixed(1) : "-";
      const curV = curStep && fm.pick(curStep) != null ? Number(fm.pick(curStep)).toFixed(1) : (vals[0] != null ? vals[0].toFixed(1) : "-");

      if ($("apiModuleMetricTitle")) $("apiModuleMetricTitle").innerHTML = `<i data-lucide="cloud-sun-rain"></i><span title="${escapeHtml(fm.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — Dự báo · ${escapeHtml(fm.title)}</span>`;
      const updateApiFcStats = (ws) => {
        if (!$("apiModuleMetricStats")) return;
        const mn = ws && ws.min != null ? Number(ws.min).toFixed(1) : minV;
        const av = ws && ws.avg != null ? Number(ws.avg).toFixed(1) : avgV;
        const mx = ws && ws.max != null ? Number(ws.max).toFixed(1) : maxV;
        const ptsBadge = ws && ws.count != null ? `<span class="stat-pill">${escapeHtml(`${ws.count}${ws.total ? "/" + ws.total : ""} pts`)}</span>` : "";
        $("apiModuleMetricStats").innerHTML = `<span class="stat-pill">Hiện tại <strong>${escapeHtml(curV)} ${escapeHtml(fm.unit)}</strong></span><span class="stat-pill">Min <strong>${escapeHtml(mn)}</strong></span><span class="stat-pill">TB <strong>${escapeHtml(av)}</strong></span><span class="stat-pill">Max <strong>${escapeHtml(mx)}</strong></span>${ptsBadge}`;
      };
      updateApiFcStats({ min: vals.length ? Math.min(...vals) : null, avg: vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length) : null, max: vals.length ? Math.max(...vals) : null, count: Math.min(fcPoints.length, 36), total: Math.min(fcPoints.length, 36) });
      if ($("apiModuleChartHeader")) {
        $("apiModuleChartHeader").textContent = `${fm.title} (${fm.unit})`;
        $("apiModuleChartHeader").title = fm.tooltip;
      }
      if ($("apiModuleChartBadge")) $("apiModuleChartBadge").textContent = `${curV} ${fm.unit}`;

      const safePage = renderTablePagination(
        $("apiModulePagination"),
        fcPoints.length,
        state.apiModulePage,
        API_MODULE_PAGE_SIZE,
        (nextPage) => {
          state.apiModulePage = nextPage;
          renderApiModuleDevice();
        }
      );
      state.apiModulePage = safePage;
      const pageRows = fcPoints.slice((safePage - 1) * API_MODULE_PAGE_SIZE, safePage * API_MODULE_PAGE_SIZE);

      $("apiModuleTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th title="Trạng thái thời tiết tổng hợp">Thời tiết</th><th title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</th><th>Đơn vị</th><th title="Lượng mưa trong 1 giờ">Lượng mưa (1 giờ)</th><th title="Tốc độ gió trung bình">Tốc độ gió TB</th></tr>`;
      $("apiModuleTableBody").innerHTML = pageRows.map((pt) => {
        const st = pt.step;
        const rainStr = st.precipitation_1h != null ? `${Number(st.precipitation_1h).toFixed(1)} mm` : "-";
        const windStr = st.wind_speed != null ? `${Number(st.wind_speed).toFixed(1)} km/h` : "-";
        return `<tr>
          <td data-label="Thời gian (UTC+7)">${escapeHtml(pt.t)}</td>
          <td data-label="Thời tiết">${window.ERPIcons.weatherSymbolBadgeHtml(st.symbol)}</td>
          <td data-label="${escapeHtml(fm.title)}"><strong>${pt.v.toFixed(1)}</strong></td>
          <td data-label="Đơn vị">${escapeHtml(fm.unit)}</td>
          <td data-label="Lượng mưa (1 giờ)">${escapeHtml(rainStr)}</td>
          <td data-label="Tốc độ gió TB">${escapeHtml(windStr)}</td>
        </tr>`;
      }).join("") || `<tr><td colspan="6">Không có bản ghi dự báo cho thông số này</td></tr>`;

      const chartPts = fcPoints.slice(0, 36).map((p) => ({ t: p.t.slice(-5), ts: p.ts, v: p.v }));
      window.ERPCharts.renderRealtimeSeries($("apiModuleChartCanvas"), $("apiModuleChartTooltip"), {
        height: 290,
        chartType: fm.chartType || "line",
        unit: fm.unit,
        stateKey: `apimod:fc:${state.projectId}:${state.apiModuleForecastMetric}`,
        series: chartPts.length ? [{ label: fm.title, unit: fm.unit, color: fm.color, points: chartPts }] : [],
        emptyText: "Chưa có dữ liệu chuỗi dự báo...",
        onWindowStats: updateApiFcStats,
      });
    }

    const share = resolveCurrentModuleShare();
    if ($("apiModuleApiUrlPreview")) $("apiModuleApiUrlPreview").textContent = share.apiUrl;
    if ($("apiModulePageUrlPreview")) $("apiModulePageUrlPreview").textContent = share.pageUrl;
    const tokenParts = String(share.pageUrl || "").split("/").filter(Boolean);
    const activeTokenVal = tokenParts.length ? tokenParts[tokenParts.length - 1] : "";
    const genBadge = $("apiTokenGenBadge");
    if (genBadge && genBadge.parentNode) {
      let tokCopyBtn = $("copyApiTokenBtn");
      if (!tokCopyBtn) {
        tokCopyBtn = document.createElement("button");
        tokCopyBtn.id = "copyApiTokenBtn";
        tokCopyBtn.type = "button";
        tokCopyBtn.className = "ux u008-btn u008-btn--xs";
        tokCopyBtn.setAttribute("aria-label", "Sao chép API Token");
        tokCopyBtn.setAttribute("title", "Sao chép API Token");
        tokCopyBtn.setAttribute("data-copied-label", "Đã sao chép");
        genBadge.insertAdjacentElement("afterend", tokCopyBtn);
        if (window.ERPCopyButton && typeof window.ERPCopyButton.bind === "function") {
          window.ERPCopyButton.bind(tokCopyBtn, {
            onCopy: (text) => notifyToast("success", "Đã sao chép API Token", text),
          });
        }
      }
      tokCopyBtn.setAttribute("data-copy-text", activeTokenVal);
      tokCopyBtn.hidden = !activeTokenVal || activeTokenVal === "modules";
    }
    renderTokenGovernance();
    if (state.activeTab === "api-module") syncBrowserUrl("api-module", { replace: true });
    window.ERPIcons.refresh();
  }

  function renderAlertsOnly(incidents, policies, history) {
    $("incidentsBody").innerHTML = incidents.map((inc) => `
      <tr>
        <td data-label="Policy">${inc.policy_name}</td>
        <td data-label="Device">${inc.device_name || inc.device_id}</td>
        <td data-label="Severity">${badge(inc.severity)}</td>
        <td data-label="Status">${badge(inc.status)}</td>
        <td data-label="Message">${inc.message}</td>
        <td data-label="Actions">
          ${inc.status === "OPEN" ? `<button class="btn btn-ghost btn-sm" data-act="acknowledge" data-id="${inc.id}">Acknowledge</button>` : ""}
          ${inc.status !== "RESOLVED" ? `<button class="btn btn-primary btn-sm" data-act="resolve" data-id="${inc.id}">Resolve</button>` : "Closed"}
        </td>
      </tr>
    `).join("") || '<tr><td colspan="6">No open or historical incidents</td></tr>';

    $("policiesBody").innerHTML = policies.map((p) => `
      <tr>
        <td data-label="Policy">${p.name}</td>
        <td data-label="Device">${p.device_name}</td>
        <td data-label="Priority">${badge(p.priority)}</td>
        <td data-label="Status">${badge(p.status)}</td>
        <td data-label="Window" class="tabular-nums">${p.frequency_window_minutes}m</td>
      </tr>
    `).join("") || '<tr><td colspan="5">No alert policies</td></tr>';

    const safeAlertPage = renderTablePagination(
      $("alertHistoryPagination"),
      (history || []).length,
      state.alertHistoryPage,
      PAGE_SIZE,
      (nextPage) => {
        state.alertHistoryPage = nextPage;
        renderAlertsOnly(incidents, policies, history);
      }
    );
    state.alertHistoryPage = safeAlertPage;
    const alertSlice = (history || []).slice((safeAlertPage - 1) * PAGE_SIZE, safeAlertPage * PAGE_SIZE);
    $("alertHistoryBody").innerHTML = alertSlice.map((h) => `
      <tr>
        <td data-label="Time (UTC+7)" class="tabular-nums">${window.ERPTime.formatDateTime(h.triggered_at_utc, "-")}</td>
        <td data-label="Policy / Title">${h.policy_name}</td>
        <td data-label="Device">${h.device_name || "-"}</td>
        <td data-label="Condition">${h.rule_description}</td>
        <td data-label="Status">${badge(h.delivery_status)}</td>
        <td data-label="Notif" class="tabular-nums">${h.notification_count}</td>
      </tr>
    `).join("") || '<tr><td colspan="6">No alert history</td></tr>';
  }

  function renderAudit(entries, sec = {}) {
    const badgeEl = $("securityOverallBadge");
    if (badgeEl) {
      const ok = sec.audit_chain_verified !== false;
      badgeEl.className = `badge ${ok ? "badge-ok" : "badge-danger"}`;
      badgeEl.textContent = ok ? "CHAIN VERIFIED" : "TAMPER ALERT";
    }
    if ($("securityPostureGrid")) {
      const items = [
        ["Encryption At Rest", sec.encryption_at_rest ? sec.encryption_algorithm : "Standby (Set ERP_ENCRYPTION_KEY)"],
        ["Audit Hash Chain", sec.audit_chain_verified !== false ? `Verified (${sec.audit_entries ?? entries.length} entries)` : "Integrity Mismatch"],
        ["Rate Limit Policy", `${sec.rate_limit_rpm || 300} req/min per IP`],
        ["Write API Key Guard", sec.api_key_guard_enabled ? "Enforced (Constant-Time)" : "Optional (Set ERP_REQUIRE_API_KEY)"],
        ["Content Security Policy", sec.csp_policy || "script-src 'self'"],
        ["Upstream Sync Mode", sec.read_only_cloud_sync !== false ? "Read-Only Cloud Sync" : "Custom"],
      ];
      $("securityPostureGrid").innerHTML = items.map(([k, v]) => `
        <div class="metric-box"><div class="metric-name">${k}</div><div class="metric-val" style="font-size:0.9rem;">${v}</div></div>
      `).join("");
    }
    const safeAuditPage = renderTablePagination(
      $("auditPagination"),
      (entries || []).length,
      state.auditPage,
      PAGE_SIZE,
      (nextPage) => {
        state.auditPage = nextPage;
        renderAudit(entries, sec);
      }
    );
    state.auditPage = safeAuditPage;
    const auditSlice = (entries || []).slice((safeAuditPage - 1) * PAGE_SIZE, safeAuditPage * PAGE_SIZE);
    $("auditBody").innerHTML = auditSlice.map((e) => `
      <tr>
        <td data-label="Timestamp (UTC+7)" class="tabular-nums">${window.ERPTime.formatDateTime(e.timestamp_utc, "-")}</td>
        <td data-label="Actor">${escapeHtml(e.actor)}</td>
        <td data-label="Action"><strong>${escapeHtml(e.action)}</strong></td>
        <td data-label="Resource">${escapeHtml(e.resource_type)}:${escapeHtml(e.resource_id)}</td>
        <td data-label="Correlation ID"><code>${escapeHtml((e.correlation_id || "").slice(0, 12))}</code></td>
        <td data-label="Chain Hash"><code title="${escapeHtml(e.entry_hash || "")}">${escapeHtml(e.entry_hash ? e.entry_hash.slice(0, 12) + "…" : "-")}</code></td>
        <td data-label="Details">${escapeHtml(e.details)}</td>
      </tr>
    `).join("") || '<tr><td colspan="7">No audit events recorded yet</td></tr>';
  }

  function renderTokenGovernance() {
    const pol = state.tokenPolicy || { generation: 1, ttl_days: 7, auto_rotate_enabled: true };
    const gen = Number(pol.generation || 1);
    const ttl = Number(pol.ttl_days ?? 7);
    const autoOn = Boolean(pol.auto_rotate_enabled) && ttl > 0;

    if ($("apiTokenGenBadge")) {
      $("apiTokenGenBadge").textContent = autoOn ? `Gen #${gen} · TTL ${ttl}d` : `Gen #${gen} · Thủ công`;
    }
    if ($("tokenPolicyGenBadge")) {
      $("tokenPolicyGenBadge").textContent = `Gen #${gen}`;
    }
    if ($("tokenPolicyAutoBadge")) {
      $("tokenPolicyAutoBadge").className = `badge ${autoOn ? "badge-ok" : "badge-warn"} tabular-nums`;
      $("tokenPolicyAutoBadge").textContent = autoOn ? `AUTO ${ttl}d` : "THỦ CÔNG";
    }
    if ($("tokenRotatedAtVal")) {
      $("tokenRotatedAtVal").textContent = window.ERPTime.formatDateTime(pol.rotated_at_utc, "-");
    }
    if ($("tokenNextRotationVal")) {
      $("tokenNextRotationVal").textContent = autoOn && pol.next_rotation_utc
        ? window.ERPTime.formatDateTime(pol.next_rotation_utc, "-")
        : "Chỉ reset thủ công";
    }
    if ($("tokenUpdatedByVal")) {
      $("tokenUpdatedByVal").textContent = pol.updated_by || "-";
    }
    const ttlSel = $("tokenTtlSelect");
    if (ttlSel && document.activeElement !== ttlSel) {
      const targetVal = String(autoOn ? ttl : 0);
      if (!Array.from(ttlSel.options).some((opt) => opt.value === targetVal)) {
        const opt = document.createElement("option");
        opt.value = targetVal;
        opt.textContent = `${targetVal} ngày (Tùy chỉnh)`;
        ttlSel.appendChild(opt);
      }
      ttlSel.value = targetVal;
    }

    const histBody = $("tokenHistoryBody");
    if (histBody) {
      const rows = state.tokenHistory || [];
      histBody.innerHTML = rows.map((ev) => {
        const trig = String(ev.trigger_type || "").toUpperCase();
        const trigBadgeClass = trig.includes("MANUAL") ? "badge-warn" : trig.includes("AUTO") ? "badge-info" : "badge-ok";
        return `
          <tr>
            <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(window.ERPTime.formatDateTime(ev.rotated_at_utc, "-"))}</td>
            <td data-label="Generation" class="tabular-nums"><strong>Gen #${Number(ev.generation || 1)}</strong></td>
            <td data-label="Loại"><span class="badge ${trigBadgeClass}">${escapeHtml(trig || "-")}</span></td>
            <td data-label="Người thực hiện">${escapeHtml(ev.actor || "-")}</td>
            <td data-label="Lý do">${escapeHtml(ev.reason || "-")}</td>
          </tr>
        `;
      }).join("") || '<tr><td colspan="5">Chưa có lịch sử reset token</td></tr>';
    }
  }

  let accessFetchSeq = 0;

  function buildAccessSummaryUrl() {
    const devPage = Math.max(1, Number(state.accessDevicesPage) || 1);
    const logPage = Math.max(1, Number(state.accessLogsPage) || 1);
    return `/api/erp/v1/access/summary?devices_page=${devPage}&devices_page_size=${ACCESS_PAGE_SIZE}&logs_page=${logPage}&logs_page_size=${ACCESS_PAGE_SIZE}`;
  }

  async function fetchAccessSummaryPage(opts = {}) {
    const seq = ++accessFetchSeq;
    try {
      const acc = await api(buildAccessSummaryUrl());
      if (seq !== accessFetchSeq) return;
      state.accessSummary = acc;
      renderAccessMonitor(opts);
      window.ERPIcons.refresh();
    } catch (err) {
      console.error(err);
    }
  }

  function renderAccessMonitor(opts = {}) {
    const sum = state.accessSummary || {};
    const totalHits = Number(sum.total_hits || 0);
    const uniqueDevices = Number(sum.unique_devices || 0);
    const macKnown = Number(sum.mac_known_devices || 0);
    const deniedHits = Number(sum.denied_hits || 0);

    if ($("accessSummaryBadge")) $("accessSummaryBadge").textContent = `${totalHits} lượt`;
    setRollingKpiValue($("accessTotalHits"), totalHits, "Tổng lượt truy cập");
    setRollingKpiValue($("accessUniqueDevices"), uniqueDevices, "Thiết bị duy nhất");
    setRollingKpiValue($("accessMacKnown"), macKnown, "Xác định được MAC");
    setRollingKpiValue($("accessDeniedHits"), deniedHits, "Lượt bị từ chối");

    const devs = (sum.devices || []).slice(0, ACCESS_PAGE_SIZE);
    const devTotal = Number(sum.devices_pagination?.total_count ?? (sum.devices || []).length);
    const devPageSize = Number(sum.devices_pagination?.page_size || ACCESS_PAGE_SIZE);
    const devTotalPages = Number(sum.devices_pagination?.total_pages ?? (devTotal > 0 ? Math.ceil(devTotal / devPageSize) : 0));

    const logs = (sum.recent_logs || []).slice(0, ACCESS_PAGE_SIZE);
    const logTotal = Number(sum.logs_pagination?.total_count ?? (sum.recent_logs || []).length);
    const logPageSize = Number(sum.logs_pagination?.page_size || ACCESS_PAGE_SIZE);
    const logTotalPages = Number(sum.logs_pagination?.total_pages ?? (logTotal > 0 ? Math.ceil(logTotal / logPageSize) : 0));

    let needsClampedRefetch = false;
    if (devTotal > 0 && state.accessDevicesPage > devTotalPages) {
      state.accessDevicesPage = Math.max(1, devTotalPages);
      needsClampedRefetch = true;
    }
    if (logTotal > 0 && state.accessLogsPage > logTotalPages) {
      state.accessLogsPage = Math.max(1, logTotalPages);
      needsClampedRefetch = true;
    }

    const safeDevPage = renderTablePagination(
      $("accessDevicesPagination"),
      devTotal,
      state.accessDevicesPage,
      ACCESS_PAGE_SIZE,
      (nextPage) => {
        state.accessDevicesPage = nextPage;
        fetchAccessSummaryPage();
      }
    );
    state.accessDevicesPage = safeDevPage;

    const devBody = $("accessDevicesBody");
    if (devBody) {
      devBody.innerHTML = devs.map((d) => {
        const copyVal = String(d.mac_address || d.device_fingerprint || d.device_key || "").trim();
        const copyBtnHtml = copyVal
          ? ` <button type="button" class="ux u008-btn u008-btn--xs" data-copy-text="${escapeHtml(copyVal)}" aria-label="Sao chép MAC / ID thiết bị" title="Sao chép MAC / ID thiết bị"></button>`
          : "";
        const macText = d.mac_address
          ? `<span style="display:inline-flex;align-items:center;gap:6px;flex-wrap:wrap;"><strong>${escapeHtml(d.mac_address)}</strong>${copyBtnHtml}</span><div class="kpi-sub">${escapeHtml(d.mac_source || "MAC")} · <code>${escapeHtml((d.device_fingerprint || d.device_key || "").slice(0, 12))}</code></div>`
          : `<span style="display:inline-flex;align-items:center;gap:6px;flex-wrap:wrap;"><code>${escapeHtml(d.device_fingerprint || d.device_key || "-")}</code>${copyBtnHtml}</span><div class="kpi-sub">${escapeHtml(d.mac_source || "INTERNET_FINGERPRINT")}</div>`;
        const seenAt = window.ERPTime.formatDateTime(d.last_seen_utc, "-");
        const rel = formatRelativeAge(d.last_seen_utc);
        const deniedVal = Number(d.denied_hits || 0);
        return `
          <tr>
            <td data-label="MAC / Vân tay thiết bị">${macText}</td>
            <td data-label="IP &amp; Thiết bị"><strong>${escapeHtml(d.client_ip || "-")}</strong><div class="kpi-sub">${escapeHtml(d.device_label || d.user_agent || "-")}</div></td>
            <td data-label="API Page / Data" class="tabular-nums">${Number(d.page_hits || 0)} Page / ${Number(d.api_hits || 0)} Data</td>
            <td data-label="Từ chối" class="tabular-nums">${deniedVal > 0 ? `<span class="badge badge-danger">${deniedVal}</span>` : "0"}</td>
            <td data-label="Truy cập gần nhất (UTC+7)" class="tabular-nums">${escapeHtml(seenAt)}${rel ? `<div class="kpi-sub">${escapeHtml(rel)}</div>` : ""}</td>
            <td data-label="Tổng lượt" class="tabular-nums"><strong>${Number(d.access_count || 0)}</strong></td>
          </tr>
        `;
      }).join("") || '<tr><td colspan="6">Chưa ghi nhận thiết bị truy cập API Page / API Data</td></tr>';
      if (window.ERPCopyButton && typeof window.ERPCopyButton.bind === "function") {
        const devCopyBinding = window.ERPCopyButton.bind(devBody, {
          onCopy: (text) => notifyToast("success", "Đã sao chép MAC / ID thiết bị", text),
        });
        if (devCopyBinding && typeof devCopyBinding.refresh === "function") devCopyBinding.refresh();
      }
    }

    const safeLogPage = renderTablePagination(
      $("accessLogsPagination"),
      logTotal,
      state.accessLogsPage,
      ACCESS_PAGE_SIZE,
      (nextPage) => {
        state.accessLogsPage = nextPage;
        fetchAccessSummaryPage();
      }
    );
    state.accessLogsPage = safeLogPage;

    const logsBody = $("accessLogsBody");
    if (logsBody) {
      logsBody.innerHTML = logs.map((l) => {
        const statusNum = Number(l.http_status || 200);
        const statusBadge = statusNum >= 400 ? "badge-danger" : "badge-ok";
        const typeBadge = l.resource_type === "API_PAGE" ? "badge-ok" : "badge-info";
        const fullDevId = String(l.mac_address || l.device_fingerprint || l.device_key || "").trim();
        const devId = l.mac_address || (l.device_fingerprint || l.device_key || "-").slice(0, 14);
        const logCopyBtn = fullDevId
          ? ` <button type="button" class="ux u008-btn u008-btn--xs" data-copy-text="${escapeHtml(fullDevId)}" aria-label="Sao chép MAC / Device ID" title="Sao chép MAC / Device ID"></button>`
          : "";
        return `
          <tr>
            <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(window.ERPTime.formatDateTime(l.accessed_at_utc, "-"))}</td>
            <td data-label="Loại"><span class="badge ${typeBadge}">${escapeHtml(l.resource_type || "-")}</span></td>
            <td data-label="MAC / Device ID"><span style="display:inline-flex;align-items:center;gap:6px;flex-wrap:wrap;"><code>${escapeHtml(devId)}</code>${logCopyBtn}</span></td>
            <td data-label="Client IP">${escapeHtml(l.client_ip || "-")}</td>
            <td data-label="Tài nguyên"><div>${escapeHtml(l.resource_name || "-")}</div><code class="kpi-sub">${escapeHtml(l.resource_path || "")}</code></td>
            <td data-label="Trạng thái"><span class="badge ${statusBadge} tabular-nums">${statusNum} · Gen #${Number(l.token_generation || 1)}</span></td>
          </tr>
        `;
      }).join("") || '<tr><td colspan="6">Chưa có lịch sử truy cập gần đây</td></tr>';
      if (window.ERPCopyButton && typeof window.ERPCopyButton.bind === "function") {
        const logCopyBinding = window.ERPCopyButton.bind(logsBody, {
          onCopy: (text) => notifyToast("success", "Đã sao chép MAC / Device ID", text),
        });
        if (logCopyBinding && typeof logCopyBinding.refresh === "function") logCopyBinding.refresh();
      }
    }

    if (needsClampedRefetch && !opts._clampedRetry) {
      fetchAccessSummaryPage({ _clampedRetry: true });
    }
  }

  function renderDailyReports() {
    const payload = state.dailyReports || {};
    const mode = String(payload.mode || "DRY_RUN_PREVIEW");
    const schedule = String(payload.schedule_vn || "07:00 UTC+7");
    const reports = payload.reports || [];

    if ($("dailyReportModeBadge")) {
      $("dailyReportModeBadge").className = `badge ${mode === "SMTP_ACTIVE" ? "badge-ok" : "badge-warn"}`;
      $("dailyReportModeBadge").textContent = mode;
    }
    if ($("dailyReportScheduleBadge")) {
      $("dailyReportScheduleBadge").textContent = schedule;
    }

    const repBody = $("dailyReportsBody");
    if (repBody) {
      repBody.innerHTML = reports.map((rep) => {
        const isErr = Boolean(rep.error_message);
        const stBadge = isErr
          ? `<span class="badge badge-danger">LỖI GỬI</span>`
          : rep.delivery_mode === "SMTP_SENT"
            ? `<span class="badge badge-ok">SMTP SENT</span>`
            : `<span class="badge badge-info">${escapeHtml(rep.delivery_mode || "DRY_RUN_PREVIEW")}</span>`;
        return `
          <tr class="clickable-row" data-report-id="${escapeHtml(rep.id)}">
            <td data-label="Thời gian gửi (UTC+7)" class="tabular-nums">${escapeHtml(window.ERPTime.formatDateTime(rep.sent_at_utc, "-"))}</td>
            <td data-label="Ngày (VN)" class="tabular-nums">${escapeHtml(rep.report_date_vn || "-")}</td>
            <td data-label="Chế độ"><span class="badge badge-muted">${escapeHtml(rep.delivery_mode || mode)}</span></td>
            <td data-label="Tổng / Page / Data" class="tabular-nums">${Number(rep.total_hits || 0)} / ${Number(rep.page_hits || 0)} / ${Number(rep.api_hits || 0)}</td>
            <td data-label="Thiết bị" class="tabular-nums">${Number(rep.unique_devices || 0)}</td>
            <td data-label="Trạng thái / Tiêu đề">${stBadge}<div class="kpi-sub">${escapeHtml(rep.error_message || rep.subject || "-")}</div></td>
          </tr>
        `;
      }).join("") || '<tr><td colspan="6">Chưa có báo cáo email nào được tạo</td></tr>';
    }

    const frame = $("dailyReportPreviewFrame");
    if (frame) {
      const selected = reports.find((r) => r.id === state.selectedReportId) || reports[0];
      if (selected && selected.body_html) {
        frame.srcdoc = selected.body_html;
      } else {
        frame.srcdoc = `<!DOCTYPE html><html lang="vi"><body style="font-family:Inter,system-ui,sans-serif;padding:20px;color:#334155;background:#ffffff;margin:0;"><p style="margin:0;font-size:14px;">Chưa có báo cáo nào. Nhấn <strong>Tạo / Gửi Báo Cáo Thử Ngay</strong> để xem trước nội dung email báo cáo 07:00 UTC+7.</p></body></html>`;
      }
    }
  }

  function renderPhase2Governance(opts = {}) {
    renderTokenGovernance();
    if (!opts.skipAccessMonitor) {
      renderAccessMonitor();
    }
    renderDailyReports();
  }

  async function refreshPhase2Governance() {
    const accessSeq = ++accessFetchSeq;
    const [polRes, accRes, repRes] = await Promise.all([
      api("/api/erp/v1/tokens/policy").catch(() => null),
      api(buildAccessSummaryUrl()).catch(() => null),
      api("/api/erp/v1/reports/daily").catch(() => null),
    ]);
    if (polRes) {
      state.tokenPolicy = polRes.policy || null;
      state.tokenHistory = polRes.history || [];
    }
    const isCurrentAccess = accessSeq === accessFetchSeq;
    if (accRes && isCurrentAccess) {
      state.accessSummary = accRes;
    }
    if (repRes) {
      state.dailyReports = repRes;
    }
    renderPhase2Governance({ skipAccessMonitor: !isCurrentAccess });
    window.ERPIcons.refresh();
  }

  function rerenderAllViews(opts = {}) {
    if (!state.dash) return;
    renderOverview(state.dash);
    renderTelemetry(state.dash);
    renderForecast(state.forecast);
    renderFieldsAndAssets(state.fields, state.assets, state.dash.providers || []);
    renderAlertsOnly(state.incidents, state.policies, state.alertHistory);
    renderAudit(state.audit, state.security || state.dash.security || {});
    renderPhase2Governance(opts);
    renderApiModuleDevice();

    const mapPayload = {
      fields: state.fields,
      devices: state.dash.devices || [],
      snapshots: state.dash.snapshots || [],
      assets: state.assets,
    };
    overviewMap.render(mapPayload, state.projectId);
    fullMap.render(mapPayload, state.projectId);
    window.ERPIcons.refresh();
  }

  async function refreshAll() {
    const q = state.projectId ? `?project_id=${encodeURIComponent(state.projectId)}` : "";
    const dash = await api(`/api/erp/v1/dashboard${q}`);
    state.dash = dash;
    if (!state.projectId && dash.active_project_id) state.projectId = dash.active_project_id;

    const sel = $("projectSelect");
    if (sel.options.length !== (dash.projects || []).length) {
      sel.innerHTML = (dash.projects || []).map((p) => `<option value="${p.id}">${formatWorkspaceLabel(p)}</option>`).join("");
    }
    sel.value = state.projectId;

    const pq = `?project_id=${encodeURIComponent(state.projectId)}`;
    const accessSeq = ++accessFetchSeq;
    const [fields, assets, policies, alertHistory, incidents, forecast, audit, hist, sec, modCatalog, tokenPol, accessSum, dailyRep] = await Promise.all([
      api(`/api/erp/v1/fields${pq}`),
      api(`/api/erp/v1/assets${pq}`),
      api(`/api/erp/v1/alerts/policies${pq}`),
      api(`/api/erp/v1/alerts/history${pq}`),
      api(`/api/erp/v1/incidents${pq}`),
      api(`/api/erp/v1/forecast${pq}`),
      api(`/api/erp/v1/audit?limit=200`),
      api(`/api/erp/v1/telemetry/history${pq}&hours=24`).catch(() => ({ data: [] })),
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
        return refreshAll();
      }
    }

    ingestHistoryReadings(hist.data || []);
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

  $("themeBtn").addEventListener("click", () => {
    state.theme = state.theme === "dark" ? "light" : "dark";
    localStorage.setItem("axs_theme", state.theme);
    document.documentElement.dataset.theme = state.theme;
  });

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
        body: JSON.stringify({ actor: "erp-operator", notes: `Action ${actionName} via ISO Dashboard` }),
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
  es.addEventListener("sync_update", () => refreshAll());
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
  if ($("copyPageUrlBtn")) $("copyPageUrlBtn").addEventListener("click", () => copyUrlToClipboard($("copyPageUrlBtn"), resolveCurrentModuleShare().pageUrl, "Đã sao chép ISO Page URL"));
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
