/* Standalone Isolated Module Controller (Least Privilege: ONLY fetches /api/tbsgagtech/v1/modules/{dev|forecast}/{token}) */
(() => {
  const PAGE_SIZE = 5;
  const PILLS_PER_PAGE = 5;
  const isMobileViewport = () => window.innerWidth <= 768;
  const getTablePageSize = () => (isMobileViewport() ? 3 : PAGE_SIZE);
  const getPillsPerPage = () => (isMobileViewport() ? 6 : PILLS_PER_PAGE);
  let lastMobileState = isMobileViewport();
  const AUTO_POLL_MS = 60000;
  const BG_REFRESH_MIN_MS = 60000;

  const FORECAST_METRICS = [
    { key: "temperature", title: "Nhiệt độ không khí", tooltip: "Nhiệt độ môi trường không khí", unit: "°C", color: "#38bdf8", chartType: "line" },
    { key: "feels_like", title: "Nhiệt độ cảm nhận", tooltip: "Nhiệt độ cảm nhận thực tế", unit: "°C", color: "#f59e0b", chartType: "line" },
    { key: "dew_point", title: "Điểm sương", tooltip: "Nhiệt độ điểm sương", unit: "°C", color: "#22c55e", chartType: "line" },
    { key: "precipitation_1h", title: "Lượng mưa", tooltip: "Lượng mưa dự báo", unit: "mm", color: "#0ea5e9", chartType: "bar" },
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
    wind_direction: "#14b8a6",
    wind_dir_var: "#a78bfa",
    rainfall: "#38bdf8",
    rainfall_1h: "#0ea5e9",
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
    filterDate: "",
    sortKey: "time",
    sortDir: "desc",
    compareSortKey: "time",
    compareSortDir: "desc",
    theme: localStorage.getItem("axs_theme") || "dark",
    mapInitializedFor: "",
    data: null,
    compositeBundle: null,
    activeCompositeItem: null,
    comparePairs: [],
    comparePage: 1,
    compareSeededFor: "",
    compareMetricOnly: true,
    compareAlignedSeq: 0,
    lastCompareKey: "",
    lastTableSig: "",
    itemCache: new Map(),
    refreshSeq: 0,
    activeAbort: null,
    skeletonTimer: 0,
    authChecked: false,
    authUser: null,
    isAdminSession: false,
    pwChangeSkipped: false,
    clockStarted: false,
    sseStarted: false,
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
    if (!window.ERPTime.formatTableDateTime) window.ERPTime.formatTableDateTime = formatTableDateTime;
    if (!window.ERPTime.parseTimestampMs) window.ERPTime.parseTimestampMs = parseTimestampMs;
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

  function dedupeRowsByMinute(rows, getRawTs) {
    const sorted = sortNewestFirst(rows, getRawTs);
    const seen = new Set();
    const out = [];
    for (const r of sorted) {
      const label = formatTableDateTime(getRawTs(r), "");
      if (label && seen.has(label)) continue;
      if (label) seen.add(label);
      out.push(r);
    }
    return out;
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

  function syncStandaloneDateHint(dateStr, matchCount) {
    const ymd = String(dateStr || "").trim();
    const inputEl = $("standaloneDateSearch");
    if (inputEl && document.activeElement !== inputEl) inputEl.value = ymd;
    const clearEl = $("standaloneDateClearBtn");
    if (clearEl) clearEl.hidden = !ymd;
    const hintEl = $("standaloneDateHint");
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
    const toolsRow = document.querySelector(".standalone-actions-tools");
    const actions = toolsRow || document.querySelector(".standalone-header .header-actions");
    const themeBtn = $("standaloneThemeBtn");
    if (!actions || $("standaloneCopySummaryBtn")) return;
    const btn = document.createElement("button");
    btn.id = "standaloneCopySummaryBtn";
    btn.type = "button";
    btn.className = "ux u008-btn u008-btn--sm";
    btn.setAttribute("aria-label", "Sao chép thông tin module");
    btn.setAttribute("title", "Sao chép liên kết & tóm tắt chỉ số");
    btn.setAttribute("data-copied-label", "Đã sao chép");
    if (!toolsRow && themeBtn && themeBtn.parentNode === actions) {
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
    const cmpM = path.match(/^\/tbsgagtech\/v1\/modules\/composite\/([^/]+)/);
    if (cmpM) {
      state.mode = "composite";
      state.token = decodeURIComponent(cmpM[1]);
      return true;
    }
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

  const pillPagerPages = Object.create(null);
  const pillPagerContext = Object.create(null);

  function renderPillPager(containerEl, items, opts = {}) {
    if (!containerEl || !containerEl.parentNode) return [];
    const pageSize = Math.max(1, Number(opts.pageSize) || getPillsPerPage());
    const pagerKey = opts.pagerKey || containerEl.id || "pills";
    const pagerId = `${pagerKey}Pager`;
    const contextKey = opts.contextKey != null ? String(opts.contextKey) : "";
    const totalItems = Array.isArray(items) ? items.length : 0;
    const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));

    containerEl.classList.add("metric-pills-grid-5");

    const contextChanged = contextKey !== "" && pillPagerContext[pagerKey] !== contextKey;
    if (contextChanged) pillPagerContext[pagerKey] = contextKey;

    let page = Math.floor(Number(pillPagerPages[pagerKey]) || 1);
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

    let pagerEl = $(pagerId);
    if (!pagerEl) {
      pagerEl = document.createElement("div");
      pagerEl.id = pagerId;
      pagerEl.className = "pill-pager";
      pagerEl.setAttribute("role", "navigation");
      pagerEl.setAttribute("aria-label", "Metric pages");
      containerEl.parentNode.insertBefore(pagerEl, containerEl.nextSibling);
    }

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
    return slice;
  }

  function renderPagination(totalItems, currentPage, onPageSelect) {
    const pagerEl = $("standalonePagination");
    if (!pagerEl) return 1;
    const pageSize = getTablePageSize();
    const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
    const safePage = Math.min(Math.max(1, currentPage), totalPages);
    if (!totalItems) {
      pagerEl.innerHTML = `<span class="kpi-sub">0 records (${pageSize}/page)</span>`;
      return 1;
    }
    const startIdx = (safePage - 1) * pageSize + 1;
    const endIdx = Math.min(totalItems, safePage * pageSize);
    let pageBtns = "";
    for (let p = Math.max(1, safePage - 2); p <= Math.min(totalPages, safePage + 2); p++) {
      pageBtns += `<button type="button" class="page-btn ${p === safePage ? "active" : ""}" data-page="${p}">${p}</button>`;
    }
    pagerEl.innerHTML = `
      <span class="tabular-nums">Showing <strong>${startIdx}-${endIdx}</strong> of <strong>${totalItems}</strong> (${pageSize}/page)</span>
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
          if (typeof onPageSelect === "function") onPageSelect(nextPage);
          else refreshModule({ skipBundleRefetch: state.mode === "composite" });
        }
      });
    });
    return safePage;
  }

  const standaloneRowTracker = {
    contextKey: "",
    seenKeys: new Set(),
    pendingCount: 0,
    pillEl: null,
  };

  function ensureStandaloneUpdatesPill(anchorEl, scrollTargetEl, onFlush) {
    if (!anchorEl || !anchorEl.parentNode) return null;
    if (!standaloneRowTracker.pillEl || !standaloneRowTracker.pillEl.isConnected) {
      const pill = document.createElement("button");
      pill.type = "button";
      pill.className = "table-updates-pill";
      pill.hidden = true;
      pill.addEventListener("click", () => {
        standaloneRowTracker.pendingCount = 0;
        pill.hidden = true;
        if ($("standaloneLiveBadge")) $("standaloneLiveBadge").classList.remove("btn-has-updates");
        if (scrollTargetEl && typeof scrollTargetEl.scrollIntoView === "function") {
          scrollTargetEl.scrollIntoView({ behavior: "smooth", block: "start" });
        }
        if (typeof onFlush === "function") onFlush();
      });
      anchorEl.parentNode.insertBefore(pill, anchorEl);
      standaloneRowTracker.pillEl = pill;
    }
    return standaloneRowTracker.pillEl;
  }

  function applyStandaloneRowMotion(tbodyEl, contextKey, rowKeys) {
    if (!tbodyEl) return new Set();
    if (standaloneRowTracker.contextKey !== contextKey) {
      standaloneRowTracker.contextKey = contextKey;
      standaloneRowTracker.seenKeys = new Set(rowKeys);
      standaloneRowTracker.pendingCount = 0;
      if (standaloneRowTracker.pillEl) standaloneRowTracker.pillEl.hidden = true;
      if ($("standaloneLiveBadge")) $("standaloneLiveBadge").classList.remove("btn-has-updates");
      return new Set();
    }
    const newKeys = rowKeys.filter((k) => !standaloneRowTracker.seenKeys.has(k));
    if (!newKeys.length) return new Set();
    const tableWrap = tbodyEl.closest(".table-wrap") || tbodyEl;
    if (tableWrap.getBoundingClientRect().top < -40) {
      standaloneRowTracker.pendingCount += newKeys.length;
      const pill = ensureStandaloneUpdatesPill(tableWrap, tableWrap, () => {
        newKeys.forEach((k) => standaloneRowTracker.seenKeys.add(k));
        if (state.data) {
          const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
          if (activeKind === "devices") renderDeviceView(state.data);
          else renderForecastView(state.data);
        }
      });
      if (pill) {
        pill.textContent = `Có ${standaloneRowTracker.pendingCount} cập nhật mới ↑`;
        pill.hidden = false;
      }
      if ($("standaloneLiveBadge")) $("standaloneLiveBadge").classList.add("btn-has-updates");
      return new Set();
    }
    newKeys.forEach((k) => standaloneRowTracker.seenKeys.add(k));
    return new Set(newKeys);
  }

  function computeCompareDeviation(valA, valB) {
    const a = valA == null ? NaN : Number(valA);
    const b = valB == null ? NaN : Number(valB);
    if (!isFinite(a) || !isFinite(b)) {
      return { absDiff: 0, pctDiff: 0, missing: true };
    }
    const absDiff = a - b;
    const base = Math.abs(b) > 1e-9 ? Math.abs(b) : (Math.abs(a) > 1e-9 ? Math.abs(a) : 0);
    const pctDiff = base > 0 ? (Math.abs(absDiff) / base) * 100 : 0;
    return { absDiff, pctDiff, missing: false };
  }

  function buildCompositeCompareSources(bundle) {
    const sources = [];
    (bundle?.devices || []).forEach((item) => {
      const metrics = {};
      (item.latest_readings || []).forEach((r) => {
        if (!r || !r.metric || r.value == null) return;
        const k = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
        const meta = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
        metrics[k] = { label: meta.label || k, value: Number(r.value), unit: r.unit || "" };
      });
      sources.push({
        id: `dev:${item.token}`,
        kind: "devices",
        name: `[TB] ${item.device?.name || item.device?.external_id || "Thiết bị"}`,
        metrics,
      });
    });
    (bundle?.forecasts || []).forEach((item) => {
      const cur = item.current || {};
      const metrics = {};
      FORECAST_METRICS.forEach((fm) => {
        const rawVal = cur[fm.key];
        metrics[fm.key] = {
          label: fm.title,
          value: rawVal != null && isFinite(Number(rawVal)) ? Number(rawVal) : null,
          unit: fm.unit,
        };
      });
      sources.push({
        id: `fc:${item.token}`,
        kind: "forecast",
        name: `[DB] ${item.name || "Dự báo"}`,
        metrics,
      });
    });
    return sources;
  }

  function renderCompositeCompareMetricOptions(selectEl, sourceObj) {
    if (!selectEl) return;
    const prev = selectEl.value;
    const entries = sourceObj ? Object.entries(sourceObj.metrics || {}) : [];
    selectEl.innerHTML = entries.map(([k, m]) =>
      `<option value="${escapeHtml(k)}">${escapeHtml(m.label)}${m.unit ? ` (${escapeHtml(m.unit)})` : ""}</option>`
    ).join("") || `<option value="">Không có thông số</option>`;
    if (prev && entries.some(([k]) => k === prev)) selectEl.value = prev;
  }

  function formatCompareMetricLabel(key) {
    const fc = FORECAST_METRICS.find((m) => m.key === key);
    if (fc) return fc.title;
    const meta = window.ERPIcons.getMetricMeta(key);
    return meta?.label || key;
  }

  async function renderCompositeComparison(bundle) {
    const cardEl = $("compositeCompareCard");
    if (!cardEl) return;
    if (state.mode !== "composite" || !bundle) {
      cardEl.hidden = true;
      return;
    }
    cardEl.hidden = false;

    const sources = buildCompositeCompareSources(bundle);
    const srcMap = Object.fromEntries(sources.map((s) => [s.id, s]));
    const canEditCompare = Boolean(state.isAdminSession || state.authUser?.admin_session);
    const builderBar = cardEl.querySelector(".compare-builder-bar");
    if (builderBar) builderBar.hidden = !canEditCompare;
    const delHead = $("compareDeleteColHead");
    if (delHead) delHead.hidden = true;

    if (!canEditCompare && Array.isArray(bundle.compare_pairs) && bundle.compare_pairs.length > 0) {
      state.compareSeededFor = state.token;
      state.comparePairs = bundle.compare_pairs.map((p, idx) => ({
        id: p.id || `cmp-saved-${idx}`,
        sourceA: p.source_a,
        metricA: p.metric_a,
        sourceB: p.source_b,
        metricB: p.metric_b,
      }));
    } else if (state.compareSeededFor !== state.token && sources.length >= 1) {
      state.compareSeededFor = state.token;
      if (Array.isArray(bundle.compare_pairs) && bundle.compare_pairs.length > 0) {
        state.comparePairs = bundle.compare_pairs.map((p, idx) => ({
          id: p.id || `cmp-saved-${idx}`,
          sourceA: p.source_a,
          metricA: p.metric_a,
          sourceB: p.source_b,
          metricB: p.metric_b,
        }));
      } else {
        state.comparePairs = [];
      }
    }

    const srcAEl = $("compareSourceA");
    const srcBEl = $("compareSourceB");
    const metAEl = $("compareMetricA");
    const metBEl = $("compareMetricB");
    const prevA = srcAEl?.value || "";
    const prevB = srcBEl?.value || "";
    const optsHtml = sources.map((s) => `<option value="${escapeHtml(s.id)}">${escapeHtml(s.name)}</option>`).join("");
    if (srcAEl) {
      srcAEl.innerHTML = optsHtml;
      srcAEl.value = srcMap[prevA] ? prevA : (sources[0]?.id || "");
      renderCompositeCompareMetricOptions(metAEl, srcMap[srcAEl.value]);
    }
    if (srcBEl) {
      srcBEl.innerHTML = optsHtml;
      srcBEl.value = srcMap[prevB] ? prevB : (sources[1]?.id || sources[0]?.id || "");
      renderCompositeCompareMetricOptions(metBEl, srcMap[srcBEl.value]);
    }

    const scopeBtn = $("compareMetricScopeBtn");
    if (scopeBtn) {
      scopeBtn.textContent = state.compareMetricOnly ? "Theo thông số đang xem" : "Tất cả cặp";
      scopeBtn.className = state.compareMetricOnly ? "btn btn-primary btn-sm" : "btn btn-ghost btn-sm";
    }

    const cmpHead = $("compositeCompareHead");
    if (cmpHead && !cmpHead.dataset.sortBound) {
      cmpHead.dataset.sortBound = "1";
      cmpHead.addEventListener("click", (ev) => {
        const th = ev.target.closest("th[data-sort-key]");
        if (!th) return;
        const k = th.dataset.sortKey;
        if (state.compareSortKey === k) {
          state.compareSortDir = state.compareSortDir === "asc" ? "desc" : "asc";
        } else {
          state.compareSortKey = k;
          state.compareSortDir = k === "time" ? "desc" : "asc";
        }
        state.comparePage = 1;
        renderCompositeComparison(state.compositeBundle);
      });
    }
    if (cmpHead) {
      cmpHead.querySelectorAll("th[data-sort-key]").forEach((th) => {
        const isAct = th.dataset.sortKey === state.compareSortKey;
        th.classList.toggle("is-sorted", isAct);
        th.setAttribute("aria-sort", isAct ? (state.compareSortDir === "asc" ? "ascending" : "descending") : "none");
        const ind = th.querySelector(".sort-ind");
        if (ind) ind.textContent = isAct ? (state.compareSortDir === "asc" ? "↑" : "↓") : "⇅";
      });
    }

    const cmpPageSize = getTablePageSize();
    const metricParam = state.compareMetricOnly && state.metric ? state.metric : "all";
    state.lastCompareKey = `${state.token}|${metricParam}`;
    const reqSeq = ++state.compareAlignedSeq;
    const url = `/api/tbsgagtech/v1/modules/composite/compare?token=${encodeURIComponent(state.token)}&metric=${encodeURIComponent(metricParam)}&hours=720&page=${state.comparePage}&page_size=${cmpPageSize}&sort_by=${encodeURIComponent(state.compareSortKey)}&sort_dir=${encodeURIComponent(state.compareSortDir)}`;
    let payload = null;
    try {
      const resp = await fetch(url);
      if (resp.ok) payload = await resp.json();
    } catch (_) {
      payload = null;
    }
    if (reqSeq !== state.compareAlignedSeq) return;

    const items = payload?.items || [];
    const meta = payload?.pagination || { page: 1, page_size: cmpPageSize, total_count: 0, total_pages: 1 };
    const total = Number(meta.total_count || 0);
    const totalPages = Math.max(1, Number(meta.total_pages || 1));
    state.comparePage = Math.min(Math.max(1, Number(meta.page || state.comparePage)), totalPages);
    const startIdx = (state.comparePage - 1) * cmpPageSize;

    if ($("compositeCompareCount")) {
      $("compositeCompareCount").textContent = `${total} dòng`;
    }

    const tbody = $("compositeCompareTableBody");
    if (tbody) {
      tbody.innerHTML = items.map((row) => {
        const valAStr = row.value_a != null && isFinite(row.value_a) ? `${Number(row.value_a).toFixed(2)} ${row.unit_a || ""}`.trim() : "Không có dữ liệu";
        const valBStr = !row.missing && row.value_b != null && isFinite(row.value_b) ? `${Number(row.value_b).toFixed(2)} ${row.unit_b || ""}`.trim() : "Không có dữ liệu";
        const diffStr = row.missing ? "0.00" : `${row.abs_diff >= 0 ? "+" : ""}${Number(row.abs_diff).toFixed(2)}`;
        const badgeCls = row.missing ? "badge-muted" : (row.pct_diff <= 5 ? "badge-ok" : (row.pct_diff <= 15 ? "badge-warn" : "badge-danger"));
        const pctStr = row.missing ? "0.00% (chưa khớp giờ)" : `${Number(row.pct_diff).toFixed(2)}%`;
        const fcTimeLabel = row.forecast_time_utc ? `Khớp dự báo: ${formatTableDateTime(row.forecast_time_utc, "-")}` : "Chưa có bước dự báo ±30 phút";
        return `
        <tr data-row-key="${escapeHtml(`${row.source_a_name}|${row.metric_a}|${row.forecast_time_utc || row.device_time_utc}`)}">
          <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(row.device_time_utc, "-"))}</td>
          <td data-label="Nguồn A"><strong>${escapeHtml(row.source_a_name || "-")}</strong><div class="kpi-sub">${escapeHtml(formatCompareMetricLabel(row.metric_a))}</div></td>
          <td data-label="Giá trị A" class="tabular-nums">${escapeHtml(valAStr)}</td>
          <td data-label="Nguồn B"><strong>${escapeHtml(row.source_b_name || "-")}</strong><div class="kpi-sub">${escapeHtml(fcTimeLabel)}</div></td>
          <td data-label="Giá trị B" class="tabular-nums">${escapeHtml(valBStr)}</td>
          <td data-label="Chênh lệch" class="tabular-nums">${escapeHtml(diffStr)}</td>
          <td data-label="Sai lệch (%)"><span class="badge ${badgeCls} tabular-nums">${escapeHtml(pctStr)}</span></td>
        </tr>`;
      }).join("") || `<tr><td colspan="7">Chưa có dữ liệu đối chiếu đúng khung giờ cho thông số này.</td></tr>`;
      window.ERPCellMotion?.apply(tbody, `standalone:compare:${state.token}`);
    }

    const pagerEl = $("compositeComparePagination");
    if (pagerEl) {
      if (!total) {
        pagerEl.innerHTML = `<span class="kpi-sub">0 dòng so sánh (${cmpPageSize}/trang)</span>`;
      } else {
        let btns = "";
        for (let p = Math.max(1, state.comparePage - 2); p <= Math.min(totalPages, state.comparePage + 2); p++) {
          btns += `<button type="button" class="page-btn ${p === state.comparePage ? "active" : ""}" data-cmp-page="${p}">${p}</button>`;
        }
        pagerEl.innerHTML = `<span class="tabular-nums">Hiển thị <strong>${startIdx + 1}-${Math.min(total, startIdx + items.length)}</strong> / <strong>${total}</strong> (${cmpPageSize}/trang)</span><div class="page-controls">${btns}</div>`;
        pagerEl.querySelectorAll("[data-cmp-page]").forEach((btn) => {
          btn.addEventListener("click", () => {
            state.comparePage = Number(btn.dataset.cmpPage) || 1;
            renderCompositeComparison(state.compositeBundle);
          });
        });
      }
    }
  }

  function renderCompositeMap() {
    if (!state.compositeBundle || typeof standaloneMap.renderCompositeLocations !== "function") return false;
    const bundle = state.compositeBundle;
    const devObjs = (bundle.devices || []).map((item) => ({
      ...(item.device || {}),
      token: item.token,
      active: String(item.power_state?.status || "").toUpperCase() === "ON",
    }));
    const snaps = (bundle.devices || []).map((item) => ({
      device_id: item.device?.id,
      status: String(item.power_state?.status || "").toUpperCase() === "ON" ? "LIVE" : "OFFLINE",
    }));
    const counts = standaloneMap.renderCompositeLocations({
      fields: bundle.fields || [],
      devices: devObjs,
      snapshots: snaps,
      forecasts: bundle.forecasts || [],
      activeKind: state.activeCompositeItem?.kind || "",
      activeId: state.activeCompositeItem?.token || "",
      onSelectDevice: (dev) => {
        if (!dev?.token) return;
        state.activeCompositeItem = { kind: "devices", token: dev.token };
        state.metric = "";
        state.page = 1;
        state.filterDate = "";
        state.lastTableSig = "";
        renderCompositeSidebar(state.compositeBundle);
        refreshModule({ skipBundleRefetch: true });
      },
      onSelectForecast: (fc) => {
        if (!fc?.token) return;
        state.activeCompositeItem = { kind: "forecast", token: fc.token };
        state.metric = "temperature";
        state.page = 1;
        state.filterDate = "";
        state.lastTableSig = "";
        renderCompositeSidebar(state.compositeBundle);
        refreshModule({ skipBundleRefetch: true });
      },
    });
    $("standaloneMapTitle").textContent = `Bản đồ GPS Tổng hợp — ${counts.devicePins} thiết bị · ${counts.forecastPins} điểm dự báo`;
    $("standaloneGeoSummary").textContent = `${counts.devicePins} ghim thiết bị · ${counts.forecastPins} ghim dự báo (WGS84)`;
    return true;
  }

