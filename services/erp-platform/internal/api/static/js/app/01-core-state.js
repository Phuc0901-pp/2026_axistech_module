/* AxisTech ERP Main Application Controller (Pure Lucide + Enterprise 3-Step Flow + Security Posture) */
(() => {
  const MAX_SERIES_POINTS = 600;
  const PAGE_SIZE = 5;
  const API_MODULE_PAGE_SIZE = 5;
  const ACCESS_PAGE_SIZE = 5;
  const TABS_PER_PAGE = 5;
  const PILLS_PER_PAGE = 5;
  const METRICS_PER_PAGE = 5;
  const COMPLIANCE_LABELS = {
    ISO_25010: "Hiệu năng & Độ tin cậy hệ thống",
    ISO_27001: "Mã hóa & Kiểm soát truy cập",
    ISO_42010: "Kiến trúc tách lớp dịch vụ",
    ISO_8601: "Chuẩn thời gian UTC / UTC+7",
    ISO_80000: "Chuẩn hóa đơn vị đo lường",
  };
  function formatComplianceLabel(k) {
    return COMPLIANCE_LABELS[k] || String(k || "").replace(/^ISO_/i, "").replace(/_/g, " ").trim();
  }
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
    tabPage: 1,
    routeApplied: false,
    auditPage: 1,
    alertHistoryPage: 1,
    overviewDevicesPage: 1,
    forecastStepsPage: 1,
    assetsPage: 1,
    incidentsPage: 1,
    policiesPage: 1,
    tokenHistoryPage: 1,
    dailyReportsPage: 1,
    apiModuleMode: "devices",
    apiModuleDeviceId: "",
    apiModuleMetric: "",
    apiModuleForecastMetric: "temperature",
    apiModulePage: 1,
    apiModuleDate: "",
    apiModuleSortKey: "time",
    apiModuleSortDir: "desc",
    compositeSelectedDevices: new Set(),
    compositeSelectedForecasts: new Set(),
    compositeResult: null,
    savedComposites: [],
    savedCompositesPage: 1,
    savedCompositesMeta: { page: 1, page_size: 3, total_count: 0, total_pages: 1 },
    compositeActiveBundle: null,
    erpComparePairs: [],
    erpComparePage: 1,
    erpCompareSeededFor: "",
    modulesAudit: null,
    modulesAuditPage: 1,
    moduleUsers: null,
    moduleUsersPage: 1,
    lastDevTableSig: "",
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
    seriesHistory: {}, // { deviceId: { seriesKey: [{ t, ts, ms, v, label, unit }] } }
    seriesIndex: {}, // { deviceId: { seriesKey: Map(key -> point) } }
    historyLoadedForProject: "",
    dirtyTabs: new Set(),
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

  function parseTimestampMs(raw) {
    if (raw == null || raw === "") return NaN;
    if (typeof raw === "number" && isFinite(raw)) {
      const ms = raw < 1e12 ? raw * 1000 : raw;
      return ms > 946684800000 ? ms : NaN;
    }
    const str = String(raw).trim();
    if (!str) return NaN;
    if (/^\d+(\.\d+)?$/.test(str)) {
      const num = Number(str);
      const ms = num < 1e12 ? num * 1000 : num;
      return ms > 946684800000 ? ms : NaN;
    }
    const dmy = str.match(/^(\d{2})\/(\d{2})\/(\d{4})[ T](\d{2}):(\d{2})(?::(\d{2}))?/);
    if (dmy) {
      const iso = `${dmy[3]}-${dmy[2]}-${dmy[1]}T${dmy[4]}:${dmy[5]}:${dmy[6] || "00"}+07:00`;
      const ms = Date.parse(iso);
      return isFinite(ms) && ms > 946684800000 ? ms : NaN;
    }
    const parsed = Date.parse(str);
    return isFinite(parsed) && parsed > 946684800000 ? parsed : NaN;
  }

  function formatTableDateTime(raw, fallback = "-") {
    const ms = parseTimestampMs(raw);
    if (!isFinite(ms)) return fallback;
    const vn = new Date(ms + 7 * 3600 * 1000);
    const dd = String(vn.getUTCDate()).padStart(2, "0");
    const mm = String(vn.getUTCMonth() + 1).padStart(2, "0");
    const yyyy = vn.getUTCFullYear();
    const hh = String(vn.getUTCHours()).padStart(2, "0");
    const mi = String(vn.getUTCMinutes()).padStart(2, "0");
    return `${dd}/${mm}/${yyyy} ${hh}:${mi}`;
  }

  if (window.ERPTime && typeof window.ERPTime === "object") {
    window.ERPTime.formatTableDateTime = formatTableDateTime;
    window.ERPTime.parseTimestampMs = parseTimestampMs;
  }

  function sortNewestFirst(rows, getRawTs) {
    return [...(rows || [])].sort((a, b) => {
      const am = parseTimestampMs(getRawTs(a));
      const bm = parseTimestampMs(getRawTs(b));
      const aOk = isFinite(am);
      const bOk = isFinite(bm);
      if (aOk && bOk) return bm - am;
      if (bOk) return 1;
      if (aOk) return -1;
      return 0;
    });
  }

  function formatVnDateDisplay(ymd) {
    const m = String(ymd || "").trim().match(/^(\d{4})-(\d{2})-(\d{2})$/);
    return m ? `${m[3]}/${m[2]}/${m[1]}` : String(ymd || "");
  }

  function filterPointsByVnDate(points, dateStr) {
    const ymd = String(dateStr || "").trim();
    if (!/^\d{4}-\d{2}-\d{2}$/.test(ymd)) return points || [];
    const startMs = Date.parse(`${ymd}T00:00:00+07:00`);
    const endMs = Date.parse(`${ymd}T23:59:59.999+07:00`);
    if (!isFinite(startMs) || !isFinite(endMs)) return points || [];
    return (points || []).filter((p) => {
      const ms = parseTimestampMs(p?.ts ?? p?.t ?? p?.timestamp_utc ?? p?.time_utc ?? p?.time_local);
      return isFinite(ms) && ms >= startMs && ms <= endMs;
    });
  }

  function syncTableDateHint(hintId, clearBtnId, inputId, dateStr, matchCount) {
    const ymd = String(dateStr || "").trim();
    const inputEl = $(inputId);
    if (inputEl && document.activeElement !== inputEl) inputEl.value = ymd;
    const clearEl = $(clearBtnId);
    if (clearEl) clearEl.hidden = !ymd;
    const hintEl = $(hintId);
    if (!hintEl) return;
    if (!ymd) {
      hintEl.textContent = "";
      hintEl.classList.remove("is-empty");
      return;
    }
    const label = formatVnDateDisplay(ymd);
    if (matchCount > 0) {
      hintEl.textContent = `${matchCount} bản ghi ngày ${label}`;
      hintEl.classList.remove("is-empty");
    } else {
      hintEl.textContent = `Không có dữ liệu ngày ${label}`;
      hintEl.classList.add("is-empty");
    }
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

  function ensureTablePager(tbodyId, pagerId) {
    let pagerEl = $(pagerId);
    if (pagerEl) return pagerEl;
    const tbody = $(tbodyId);
    if (!tbody) return null;
    const wrap = tbody.closest(".table-wrap") || tbody.closest("table");
    if (!wrap || !wrap.parentNode) return null;
    pagerEl = document.createElement("div");
    pagerEl.id = pagerId;
    pagerEl.className = "table-pagination";
    wrap.parentNode.insertBefore(pagerEl, wrap.nextSibling);
    return pagerEl;
  }

  const pillPagerPages = Object.create(null);
  const pillPagerContext = Object.create(null);

  function ensureInlinePager(containerEl, pagerId) {
    if (!containerEl || !containerEl.parentNode) return null;
    let pagerEl = $(pagerId);
    if (!pagerEl) {
      pagerEl = document.createElement("div");
      pagerEl.id = pagerId;
      pagerEl.className = "pill-pager";
      pagerEl.setAttribute("role", "navigation");
      pagerEl.setAttribute("aria-label", "Pagination");
      containerEl.parentNode.insertBefore(pagerEl, containerEl.nextSibling);
    }
    return pagerEl;
  }

  function clearInlinePager(pagerId) {
    const el = $(pagerId);
    if (el) {
      el.hidden = true;
      el.innerHTML = "";
    }
  }

  function renderPagedCollection(containerEl, items, opts = {}) {
    if (!containerEl) return [];
    const pageSize = Math.max(1, Number(opts.pageSize) || PILLS_PER_PAGE);
    const pagerKey = opts.pagerKey || containerEl.id || "pager";
    const pagerId = opts.pagerId || `${pagerKey}Pager`;
    const contextKey = opts.contextKey != null ? String(opts.contextKey) : "";
    const totalItems = Array.isArray(items) ? items.length : 0;
    const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));

    if (opts.gridClass) containerEl.classList.add(opts.gridClass);

    const contextChanged = contextKey !== "" && pillPagerContext[pagerKey] !== contextKey;
    if (contextChanged) {
      pillPagerContext[pagerKey] = contextKey;
    }

    let page = Math.floor(Number(pillPagerPages[pagerKey]) || 1);
    if (contextChanged && opts.resetOnContextChange) {
      page = 1;
    }
    if (opts.autoJumpOnContext && contextChanged) {
      const activeIdx = Number(opts.activeIndex);
      if (isFinite(activeIdx) && activeIdx >= 0 && activeIdx < totalItems) {
        page = Math.floor(activeIdx / pageSize) + 1;
      }
    }
    if (page < 1) page = 1;
    if (page > totalPages) page = totalPages;
    pillPagerPages[pagerKey] = page;

    const start = (page - 1) * pageSize;
    const slice = (items || []).slice(start, start + pageSize);

    const pagerEl = ensureInlinePager(containerEl, pagerId);
    if (pagerEl) {
      if (totalPages <= 1) {
        pagerEl.hidden = true;
        pagerEl.innerHTML = "";
      } else {
        pagerEl.hidden = false;
        pagerEl.innerHTML = `
          <button type="button" class="pill-pg-btn" data-pill-page="${page - 1}" aria-label="Trang trước" ${page <= 1 ? "disabled" : ""}>&#8249;</button>
          <span class="pill-pg-info tabular-nums">${page} / ${totalPages}</span>
          <button type="button" class="pill-pg-btn" data-pill-page="${page + 1}" aria-label="Trang tiếp" ${page >= totalPages ? "disabled" : ""}>&#8250;</button>
        `;
        pagerEl.querySelectorAll(".pill-pg-btn[data-pill-page]").forEach((btn) => {
          btn.addEventListener("click", () => {
            const nextPage = Number(btn.dataset.pillPage);
            if (!isFinite(nextPage) || nextPage < 1 || nextPage > totalPages || nextPage === page) return;
            pillPagerPages[pagerKey] = nextPage;
            if (typeof opts.onPageChange === "function") opts.onPageChange(nextPage);
          });
        });
      }
    }
    return slice;
  }

  function getSidebarTabItems() {
    return Array.from(document.querySelectorAll(".u417-nav .nav-item"));
  }

  function applySidebarTabPage(page, opts = {}) {
    const items = getSidebarTabItems();
    const totalPages = Math.max(1, Math.ceil(items.length / TABS_PER_PAGE));
    let safePage = Math.floor(Number(page) || 1);
    if (safePage < 1) safePage = 1;
    if (safePage > totalPages) safePage = totalPages;
    state.tabPage = safePage;

    const startIdx = (safePage - 1) * TABS_PER_PAGE;
    const endIdx = startIdx + TABS_PER_PAGE;
    const navList = document.querySelector(".u417-nav");

    if (navList) {
      const visibleMap = new Map();
      items.forEach((btn, idx) => {
        const isVisible = idx >= startIdx && idx < endIdx;
        visibleMap.set(btn, isVisible);
        const li = btn.closest("li");
        if (li) {
          li.hidden = !isVisible;
          li.style.display = isVisible ? "" : "none";
        }
      });

      const children = Array.from(navList.children);
      for (let i = 0; i < children.length; i++) {
        const li = children[i];
        if (!li.classList.contains("u417-sec")) continue;
        let hasVisibleChild = false;
        for (let j = i + 1; j < children.length; j++) {
          const nextLi = children[j];
          if (nextLi.classList.contains("u417-sec")) break;
          const btn = nextLi.querySelector(".nav-item");
          if (btn && visibleMap.get(btn)) {
            hasVisibleChild = true;
            break;
          }
        }
        li.hidden = !hasVisibleChild;
        li.style.display = hasVisibleChild ? "" : "none";
      }

      const pillEl = navList.querySelector(".u417-pl");
      const activeBtn = items.find((b) => b.dataset.tab === state.activeTab || b.classList.contains("active"));
      const activeVisible = Boolean(activeBtn && visibleMap.get(activeBtn));
      if (pillEl) {
        pillEl.style.opacity = activeVisible ? "" : "0";
      }
      if (activeVisible && window.U417Sidebar && typeof window.U417Sidebar.slide === "function") {
        window.requestAnimationFrame(() => window.U417Sidebar.slide(Boolean(opts.instant)));
      }
    }

    const infoEl = $("u417TabPageInfo");
    if (infoEl) infoEl.textContent = `${safePage} / ${totalPages}`;
    const prevBtn = document.querySelector("[data-tab-page-prev]");
    if (prevBtn) prevBtn.disabled = safePage <= 1;
    const nextBtn = document.querySelector("[data-tab-page-next]");
    if (nextBtn) nextBtn.disabled = safePage >= totalPages;
  }

  function wireSidebarTabPager() {
    const prevBtn = document.querySelector("[data-tab-page-prev]");
    const nextBtn = document.querySelector("[data-tab-page-next]");
    if (prevBtn && prevBtn.dataset.bound !== "1") {
      prevBtn.dataset.bound = "1";
      prevBtn.addEventListener("click", () => {
        applySidebarTabPage(state.tabPage - 1, { instant: true });
      });
    }
    if (nextBtn && nextBtn.dataset.bound !== "1") {
      nextBtn.dataset.bound = "1";
      nextBtn.addEventListener("click", () => {
        applySidebarTabPage(state.tabPage + 1, { instant: true });
      });
    }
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

  function ensureSeriesBucket(deviceId, key) {
    if (!state.seriesHistory[deviceId]) state.seriesHistory[deviceId] = {};
    if (!state.seriesHistory[deviceId][key]) state.seriesHistory[deviceId][key] = [];
    if (!state.seriesIndex[deviceId]) state.seriesIndex[deviceId] = {};
    if (!state.seriesIndex[deviceId][key]) state.seriesIndex[deviceId][key] = new Map();
    return { buf: state.seriesHistory[deviceId][key], idx: state.seriesIndex[deviceId][key] };
  }

  function pushSeriesPoint(deviceId, key, label, unit, timeLabel, value, rawTs, skipSort = false) {
    const num = Number(value);
    if (!deviceId || !isFinite(num)) return false;
    const { buf, idx } = ensureSeriesBucket(deviceId, key);
    const tStr = String(timeLabel || window.ERPTime.nowTime());
    const tsVal = rawTs != null && rawTs !== "" ? rawTs : Date.now();
    const tsMs = parseTimestampMs(tsVal);
    const hasMs = isFinite(tsMs);
    const mapKey = hasMs ? `m:${tsMs}` : `t:${tStr}`;

    const existing = idx.get(mapKey);
    if (existing) {
      existing.v = num;
      existing.t = tStr;
      existing.ts = tsVal;
      existing.label = label;
      existing.unit = unit || "";
      return false;
    }
    const point = { t: tStr, ts: tsVal, ms: hasMs ? tsMs : NaN, v: num, label, unit: unit || "" };
    idx.set(mapKey, point);
    buf.push(point);
    if (!skipSort) {
      if (hasMs && buf.length > 1 && isFinite(buf[buf.length - 2].ms) && tsMs < buf[buf.length - 2].ms) {
        buf.sort((a, b) => (isFinite(a.ms) && isFinite(b.ms) ? a.ms - b.ms : 0));
      }
      if (buf.length > MAX_SERIES_POINTS) {
        const dropped = buf.splice(0, buf.length - MAX_SERIES_POINTS);
        dropped.forEach((dp) => {
          const dk = isFinite(dp.ms) ? `m:${dp.ms}` : `t:${dp.t}`;
          if (idx.get(dk) === dp) idx.delete(dk);
        });
      }
    }
    return true;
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

    // Record ALL snapshot readings using their actual timestamps (never wall-clock nowTag)
    const snapTs = snap.latest_timestamp_utc || "";
    const snapTimeLabel = snapTs && isFinite(parseTimestampMs(snapTs))
      ? window.ERPTime.formatShortDateTime(snapTs, baseTime)
      : "";
    (snap.readings || []).forEach((r) => {
      if (r.value == null) return;
      const rTs = r.timestamp_utc || snapTs;
      if (!rTs || !isFinite(parseTimestampMs(rTs))) return;
      const rTimeLabel = window.ERPTime.formatShortDateTime(rTs, baseTime);
      const key = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
      const lbl = window.ERPIcons.getMetricMeta(r.metric, r.depth_level).label;
      pushSeriesPoint(snap.device_id, key, lbl, r.unit || "", rTimeLabel, r.value, rTs);
    });
    if (snapTimeLabel && snap.metadata?.battery_level != null) {
      pushSeriesPoint(snap.device_id, "battery_pct", "Battery Charge", "%", snapTimeLabel, snap.metadata.battery_level, snapTs);
    }
    if (snapTimeLabel && snap.metadata?.signal_strength_dbm != null) {
      pushSeriesPoint(snap.device_id, "signal_dbm", "Signal Strength RSSI", "dBm", snapTimeLabel, snap.metadata.signal_strength_dbm, snapTs);
    }
  }

