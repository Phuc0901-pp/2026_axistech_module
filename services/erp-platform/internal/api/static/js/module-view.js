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
    wind_direction: "#14b8a6",
    wind_dir_var: "#a78bfa",
    rainfall: "#38bdf8",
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

    const cmpPageSize = getTablePageSize();
    const metricParam = state.compareMetricOnly && state.metric ? state.metric : "all";
    const reqSeq = ++state.compareAlignedSeq;
    const url = `/api/tbsgagtech/v1/modules/composite/compare?token=${encodeURIComponent(state.token)}&metric=${encodeURIComponent(metricParam)}&hours=720&page=${state.comparePage}&page_size=${cmpPageSize}`;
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
        <tr>
          <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(row.device_time_utc, "-"))}</td>
          <td data-label="Nguồn A"><strong>${escapeHtml(row.source_a_name || "-")}</strong><div class="kpi-sub">${escapeHtml(formatCompareMetricLabel(row.metric_a))}</div></td>
          <td data-label="Giá trị A" class="tabular-nums">${escapeHtml(valAStr)}</td>
          <td data-label="Nguồn B"><strong>${escapeHtml(row.source_b_name || "-")}</strong><div class="kpi-sub">${escapeHtml(fcTimeLabel)}</div></td>
          <td data-label="Giá trị B" class="tabular-nums">${escapeHtml(valBStr)}</td>
          <td data-label="Chênh lệch" class="tabular-nums">${escapeHtml(diffStr)}</td>
          <td data-label="Sai lệch (%)"><span class="badge ${badgeCls} tabular-nums">${escapeHtml(pctStr)}</span></td>
        </tr>`;
      }).join("") || `<tr><td colspan="7">Chưa có dữ liệu đối chiếu đúng khung giờ cho thông số này.</td></tr>`;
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

    const rawMetrics = Array.isArray(d.available_metrics) && d.available_metrics.length
      ? d.available_metrics
      : (d.chart?.metric ? [d.chart.metric] : []);
    const metrics = window.ERPIcons && typeof window.ERPIcons.sortMetrics === "function"
      ? window.ERPIcons.sortMetrics(rawMetrics)
      : rawMetrics;
    if (!state.metric || (metrics.length && !metrics.includes(state.metric))) {
      state.metric = metrics[0] || d.chart?.metric || "";
    }
    const pagedMetrics = renderPillPager($("standaloneMetricPills"), metrics, {
      pageSize: getPillsPerPage(),
      pagerKey: "standaloneMetricPills",
      contextKey: `dev:${state.token}`,
      activeIndex: metrics.indexOf(state.metric),
      autoJumpOnContext: true,
      onPageChange: () => { if (state.data) renderDeviceView(state.data); },
    });
    $("standaloneMetricPills").innerHTML = pagedMetrics.map((m) => {
      const mm = window.ERPIcons.getMetricMeta(m);
      return `<button type="button" class="metric-pill ${state.metric === m ? "active" : ""}" data-metric="${escapeHtml(m)}" title="${escapeHtml(mm.tooltip)}">${escapeHtml(mm.label)}</button>`;
    }).join("") || '<span class="kpi-sub">Chưa có thông số đo hoạt động</span>';
    $("standaloneMetricPills").querySelectorAll("[data-metric]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.metric = btn.dataset.metric;
        state.page = 1;
        state.lastTableSig = "";
        refreshModule({ skipBundleRefetch: state.mode === "composite" });
      });
    });

    const snapStatus = isOn ? "LIVE" : (pw.reason === "Disabled" ? "OFFLINE" : "NO_DATA");
    if (!(state.mode === "composite" && renderCompositeMap())) {
      $("standaloneMapTitle").textContent = `Định vị thiết bị: ${dev.name || dev.external_id || ""}`;
      $("standaloneGeoSummary").textContent = gps
        ? `${gpsText} · Truyền thông: ${dev.comm_type || "IoT"}`
        : "Chưa có GPS cố định — hiển thị ranh giới vùng";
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
    }

    const chart = d.chart || {};
    const metricName = chart.metric || state.metric || "Telemetry";
    const metricMeta = window.ERPIcons.getMetricMeta(metricName);
    const metricUnit = chart.unit || "";
    const rawPts = (chart.points || []).map((p) => ({
      t: window.ERPTime.formatShortDateTime(p.t, String(p.t || "")),
      ts: p.t,
      v: Number(p.v),
    }));
    const pts = filterPointsByVnDate(rawPts, state.filterDate);
    const isWindDirMetric = metricName === "wind_direction";
    const rawSpeedPts = isWindDirMetric && Array.isArray(chart.companion_speed_points)
      ? chart.companion_speed_points.map((p) => ({
          t: window.ERPTime.formatShortDateTime(p.t, String(p.t || "")),
          ts: p.t,
          v: Number(p.v),
        }))
      : [];
    const windSpeedPoints = isWindDirMetric ? filterPointsByVnDate(rawSpeedPts, state.filterDate) : null;
    syncStandaloneDateHint(state.filterDate, pts.length);

    const vals = pts.map((p) => p.v).filter((n) => isFinite(n));
    const speedVals = isWindDirMetric && windSpeedPoints?.length
      ? windSpeedPoints.map((p) => Number(p.v)).filter((n) => isFinite(n))
      : [];
    const statVals = speedVals.length ? speedVals : vals;
    const minV = statVals.length ? Math.min(...statVals) : null;
    const maxV = statVals.length ? Math.max(...statVals) : null;
    const avgV = statVals.length ? (statVals.reduce((a, b) => a + b, 0) / statVals.length) : null;
    const latestV = vals.length ? vals[vals.length - 1].toFixed(2) : "-";
    const latestBadgeLabel = isWindDirMetric && vals.length
      ? `${window.ERPIcons.windDirectionInfo(vals[vals.length - 1]).deg}° · ${window.ERPIcons.windDirectionInfo(vals[vals.length - 1]).labelVi}`
      : latestV;
    const statsUnit = isWindDirMetric && speedVals.length ? "km/h" : metricUnit;

    $("standaloneMetricTitle").innerHTML = `${window.ERPIcons.iconHtml("table", 16)}<span title="${escapeHtml(metricMeta.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — ${escapeHtml(metricMeta.label)}</span>`;
    updateStandaloneStats(
      { min: minV, avg: avgV, max: maxV, count: pts.length, total: pts.length },
      "Mới nhất",
      latestBadgeLabel,
      isWindDirMetric ? "" : statsUnit,
      2
    );
    $("standaloneChartHeader").textContent = isWindDirMetric && windSpeedPoints?.length
      ? `${metricMeta.label} & Tốc độ gió (km/h)`
      : `${metricMeta.label}${metricUnit ? ` (${metricUnit})` : ""}`;
    $("standaloneChartHeader").title = metricMeta.tooltip;
    if (isWindDirMetric && vals.length) {
      $("standaloneChartBadge").innerHTML = window.ERPIcons.windDirectionBadgeHtml(vals[vals.length - 1]);
    } else {
      $("standaloneChartBadge").textContent = `${latestV} ${metricUnit}`.trim();
    }

    const tbl = d.table || { total: 0, page: 1, rows: [] };
    let displayDevRows = [];
    if (state.filterDate) {
      const rowByTs = new Map();
      (tbl.rows || []).forEach((r) => {
        const ms = parseTimestampMs(r.timestamp_utc);
        if (isFinite(ms)) rowByTs.set(ms, r);
      });
      const derivedRows = dedupeRowsByMinute(
        pts.map((p) => {
          const ms = parseTimestampMs(p.ts);
          return rowByTs.get(ms) || { timestamp_utc: p.ts, metric: metricName, depth_level: null, value: p.v, unit: metricUnit };
        }),
        (r) => r.timestamp_utc
      );
      const safePage = renderPagination(derivedRows.length, state.page, () => { if (state.data) renderDeviceView(state.data); });
      state.page = safePage;
      const devPageSize = getTablePageSize();
      displayDevRows = derivedRows.slice((safePage - 1) * devPageSize, safePage * devPageSize);
    } else {
      renderPagination(tbl.total || 0, tbl.page || state.page);
      displayDevRows = dedupeRowsByMinute(tbl.rows || [], (r) => r.timestamp_utc);
    }
    const emptyDevMsg = state.filterDate
      ? `Không có dữ liệu ngày ${escapeHtml(formatVnDateDisplay(state.filterDate))}`
      : "Không có bản ghi cho thông số này";
    const stDevCtxKey = `sdev:${state.activeCompositeItem?.token || state.token}:${metricName}:${state.page}:${state.filterDate}`;
    const stDevKeys = displayDevRows.map((r) => `${r.timestamp_utc || ""}|${r.value != null ? Number(r.value).toFixed(2) : "-"}`);
    const stTableSig = `${stDevCtxKey}#${stDevKeys.join(",")}`;
    if (state.lastTableSig !== stTableSig) {
      state.lastTableSig = stTableSig;
      const newStKeys = applyStandaloneRowMotion($("standaloneTableBody"), stDevCtxKey, stDevKeys);

      $("standaloneTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th>Thông số</th><th>Độ sâu</th><th>Giá trị</th><th>Đơn vị</th><th>Nguồn</th></tr>`;
      $("standaloneTableBody").innerHTML = displayDevRows.map((r, idx) => {
        const rm = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
        const rKey = stDevKeys[idx];
        const isNew = newStKeys.has(rKey);
        const valCell = isWindDirMetric && r.value != null
          ? window.ERPIcons.windDirectionBadgeHtml(r.value)
          : `<strong>${r.value != null ? Number(r.value).toFixed(2) : "-"}</strong>`;
        return `
        <tr class="${isNew ? "row-is-new" : ""}" data-row-key="${escapeHtml(rKey)}">
          <td data-label="Thời gian (UTC+7)" class="tabular-nums">${isNew ? `<span class="new-row-dot" title="Mới cập nhật"></span>` : ""}${escapeHtml(formatTableDateTime(r.timestamp_utc, "-"))}</td>
          <td data-label="Thông số" title="${escapeHtml(rm.tooltip)}">${escapeHtml(rm.label)}</td>
          <td data-label="Độ sâu">${r.depth_level ? `${Number(r.depth_level) * 10} cm` : "-"}</td>
          <td data-label="Giá trị">${valCell}</td>
          <td data-label="Đơn vị">${escapeHtml(r.unit || "-")}</td>
          <td data-label="Nguồn"><span class="power-pill ${isOn ? "on" : "off"}"><span class="power-dot"></span>${escapeHtml(pw.status)}</span></td>
        </tr>
      `;
      }).join("") || `<tr><td colspan="6">${emptyDevMsg}</td></tr>`;
      $("standaloneTableBody").querySelectorAll("tr.row-is-new").forEach((tr) => {
        const clearDot = () => {
          const dot = tr.querySelector(".new-row-dot");
          if (dot) dot.remove();
        };
        tr.addEventListener("mouseenter", clearDot, { once: true });
        tr.addEventListener("click", clearDot, { once: true });
      });
    }

    window.ERPCharts.renderRealtimeSeries($("standaloneChartCanvas"), $("standaloneChartTooltip"), {
      height: 290,
      title: `${dev.name || "Device"} — ${metricMeta.label}`,
      subtitle: isWindDirMetric && windSpeedPoints?.length ? "Mũi tên chỉ hướng gió thổi · Trục Y: km/h" : (metricUnit ? `Đơn vị: ${metricUnit}` : ""),
      chartType: isWindDirMetric ? "wind_direction" : "line",
      windSpeedPoints,
      unit: statsUnit,
      stateKey: `standalone:dev:${state.token}:${metricName}`,
      externalDateFilter: state.filterDate,
      series: pts.length ? [{ label: metricMeta.label, unit: metricUnit, color: METRIC_COLORS[metricName] || "#38bdf8", points: pts }] : [],
      emptyText: state.filterDate ? `Không có dữ liệu ngày ${formatVnDateDisplay(state.filterDate)}` : "Đang chờ dữ liệu cảm biến...",
      onWindowStats: (winStats) => {
        updateStandaloneStats(winStats, "Mới nhất", latestBadgeLabel, isWindDirMetric ? "" : statsUnit, 2);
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
    const pagedFcMetrics = renderPillPager($("standaloneMetricPills"), FORECAST_METRICS, {
      pageSize: getPillsPerPage(),
      pagerKey: "standaloneMetricPills",
      contextKey: `fc:${state.token}`,
      activeIndex: FORECAST_METRICS.findIndex((fm) => fm.key === state.metric),
      autoJumpOnContext: true,
      onPageChange: () => { if (state.data) renderForecastView(state.data); },
    });
    $("standaloneMetricPills").innerHTML = pagedFcMetrics.map((fm) => `
      <button type="button" class="metric-pill ${state.metric === fm.key ? "active" : ""}" data-fc-metric="${escapeHtml(fm.key)}" title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</button>
    `).join("");
    $("standaloneMetricPills").querySelectorAll("[data-fc-metric]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.metric = btn.dataset.fcMetric;
        state.page = 1;
        state.lastTableSig = "";
        refreshModule({ skipBundleRefetch: state.mode === "composite" });
      });
    });

    if (!(state.mode === "composite" && renderCompositeMap())) {
      $("standaloneMapTitle").textContent = `Định vị điểm dự báo: ${loc.name || ""}`;
      $("standaloneGeoSummary").textContent = `${gpsText}${elevStr} · Dự báo MET Norway`;
      standaloneMap.renderForecastLocation(
        { ...loc, source: "MET Norway (AxisStream)" },
        cur,
        []
      );
    }

    const fm = FORECAST_METRICS.find((x) => x.key === state.metric) || FORECAST_METRICS[0];
    const chart = d.chart || {};
    const fcUnit = chart.unit || fm.unit;
    const allFcPts = (chart.points || []).map((p) => ({
      t: window.ERPTime.formatHHMM(p.t, ""),
      ts: p.t,
      v: Number(p.v),
    }));
    const filteredFcPts = filterPointsByVnDate(allFcPts, state.filterDate);
    syncStandaloneDateHint(state.filterDate, filteredFcPts.length);
    const pts = filteredFcPts.slice(0, 36);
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
    let displayFcRows = [];
    if (state.filterDate) {
      const rowByTs = new Map();
      (tbl.rows || []).forEach((r) => {
        const ms = parseTimestampMs(r.time_utc || r.time_local);
        if (isFinite(ms)) rowByTs.set(ms, r);
      });
      const derivedFcRows = sortNewestFirst(
        filteredFcPts.map((p) => {
          const ms = parseTimestampMs(p.ts);
          return rowByTs.get(ms) || { time_utc: p.ts, value: p.v, unit: fcUnit, symbol: null, precipitation_1h: null, wind_speed: null };
        }),
        (r) => r.time_utc || r.time_local
      );
      const safePage = renderPagination(derivedFcRows.length, state.page, () => { if (state.data) renderForecastView(state.data); });
      state.page = safePage;
      const fcPageSize = getTablePageSize();
      displayFcRows = derivedFcRows.slice((safePage - 1) * fcPageSize, safePage * fcPageSize);
    } else {
      renderPagination(tbl.total || 0, tbl.page || state.page);
      displayFcRows = sortNewestFirst(tbl.rows || [], (r) => r.time_utc || r.time_local);
    }
    const emptyFcMsg = state.filterDate
      ? `Không có dữ liệu dự báo ngày ${escapeHtml(formatVnDateDisplay(state.filterDate))}`
      : "Không có dữ liệu dự báo";
    state.lastTableSig = "";
    $("standaloneTableHead").innerHTML = `<tr><th>Thời gian (UTC+7)</th><th title="Trạng thái thời tiết tổng hợp">Thời tiết</th><th title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</th><th>Đơn vị</th><th title="Lượng mưa trong 1 giờ">Lượng mưa (1 giờ)</th><th title="Tốc độ gió trung bình">Tốc độ gió TB</th></tr>`;
    $("standaloneTableBody").innerHTML = displayFcRows.map((r) => `
      <tr>
        <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(r.time_utc || r.time_local, "-"))}</td>
        <td data-label="Thời tiết">${window.ERPIcons.weatherSymbolBadgeHtml(r.symbol)}</td>
        <td data-label="${escapeHtml(fm.title)}"><strong>${r.value != null ? Number(r.value).toFixed(1) : "-"}</strong></td>
        <td data-label="Đơn vị">${escapeHtml(r.unit || fm.unit)}</td>
        <td data-label="Lượng mưa (1 giờ)">${r.precipitation_1h != null ? `${Number(r.precipitation_1h).toFixed(1)} mm` : "-"}</td>
        <td data-label="Tốc độ gió TB">${r.wind_speed != null ? `${Number(r.wind_speed).toFixed(1)} km/h` : "-"}</td>
      </tr>
    `).join("") || `<tr><td colspan="6">${emptyFcMsg}</td></tr>`;

    window.ERPCharts.renderRealtimeSeries($("standaloneChartCanvas"), $("standaloneChartTooltip"), {
      height: 290,
      title: `${loc.name || "Forecast"} — ${fm.title}`,
      subtitle: fcUnit ? `Đơn vị: ${fcUnit}` : "",
      chartType: chart.chart_type || fm.chartType,
      unit: fcUnit,
      stateKey: `standalone:fc:${state.token}:${state.metric}`,
      externalDateFilter: state.filterDate,
      series: pts.length ? [{ label: fm.title, unit: fcUnit, color: fm.color, points: pts }] : [],
      emptyText: state.filterDate ? `Không có dữ liệu dự báo ngày ${formatVnDateDisplay(state.filterDate)}` : "Chưa có dữ liệu chuỗi dự báo...",
      onWindowStats: (winStats) => {
        updateStandaloneStats(winStats, "Hiện tại", nowV, fcUnit, 1);
      },
    });
  }

  function renderCompositeSidebar(bundle) {
    const ws = $("standaloneWorkspace");
    const sb = $("compositeSidebar");
    const devNav = $("compositeSidebarDevices");
    const fcNav = $("compositeSidebarForecasts");
    const devCount = $("compositeDevicesCount");
    const fcCount = $("compositeForecastsCount");
    const heading = $("compositeSidebarHeading");
    if (!sb || !ws) return;

    const devs = Array.isArray(bundle?.devices) ? bundle.devices : [];
    const fcs = Array.isArray(bundle?.forecasts) ? bundle.forecasts : [];
    sb.hidden = false;
    ws.classList.add("has-sidebar");
    if (heading) heading.textContent = bundle?.title || "API Tổng hợp";
    if (devCount) devCount.textContent = String(devs.length);
    if (fcCount) fcCount.textContent = String(fcs.length);
    if ($("compositeMenuCount")) $("compositeMenuCount").textContent = String(devs.length + fcs.length);
    const activeDev = devs.find((d) => state.activeCompositeItem?.kind === "devices" && state.activeCompositeItem?.token === d.token);
    const activeFc = fcs.find((f) => state.activeCompositeItem?.kind === "forecast" && state.activeCompositeItem?.token === f.token);
    const activeName = activeDev ? (activeDev.device?.name || activeDev.device?.external_id || "Thiết bị") : (activeFc?.name || "");
    if ($("compositeMenuSummary")) {
      const baseTitle = bundle?.title || "API Tổng hợp";
      $("compositeMenuSummary").textContent = activeName ? `${baseTitle} · ${activeName}` : baseTitle;
    }

    const closeMobileMenu = () => {
      sb.classList.remove("is-mobile-open");
      if ($("compositeMenuToggleBtn")) $("compositeMenuToggleBtn").setAttribute("aria-expanded", "false");
    };

    if (devNav) {
      devNav.innerHTML = devs.map((item) => {
        const isAct = state.activeCompositeItem && state.activeCompositeItem.kind === "devices" && state.activeCompositeItem.token === item.token;
        const isOn = String(item.power_state?.status || "").toUpperCase() === "ON";
        const devName = item.device?.name || item.device?.external_id || "Thiết bị";
        return `<button type="button" class="composite-nav-item ${isAct ? "active" : ""}" data-cmp-kind="devices" data-cmp-token="${escapeHtml(item.token)}">
          <span class="composite-nav-name">${window.ERPIcons.deviceIconHtml(item.device?.source_code, 14)}<span>${escapeHtml(devName)}</span></span>
          <span class="power-dot ${isOn ? "on" : "off"}"></span>
        </button>`;
      }).join("") || `<div class="kpi-sub" style="padding:4px 6px;">Không có thiết bị</div>`;
      devNav.querySelectorAll("[data-cmp-token]").forEach((btn) => {
        btn.addEventListener("click", () => {
          state.activeCompositeItem = { kind: "devices", token: btn.dataset.cmpToken };
          state.metric = "";
          state.page = 1;
          state.filterDate = "";
          state.lastTableSig = "";
          const dInput = $("standaloneDateSearch");
          if (dInput) dInput.value = "";
          closeMobileMenu();
          renderCompositeSidebar(state.compositeBundle);
          refreshModule({ skipBundleRefetch: true });
        });
      });
    }

    if (fcNav) {
      fcNav.innerHTML = fcs.map((item) => {
        const isAct = state.activeCompositeItem && state.activeCompositeItem.kind === "forecast" && state.activeCompositeItem.token === item.token;
        return `<button type="button" class="composite-nav-item ${isAct ? "active" : ""}" data-cmp-kind="forecast" data-cmp-token="${escapeHtml(item.token)}">
          <span class="composite-nav-name">${window.ERPIcons.weatherSymbolHtml(item.current?.symbol || "cloud-sun", 14)}<span>${escapeHtml(item.name || "Dự báo")}</span></span>
        </button>`;
      }).join("") || `<div class="kpi-sub" style="padding:4px 6px;">Không có dự báo</div>`;
      fcNav.querySelectorAll("[data-cmp-token]").forEach((btn) => {
        btn.addEventListener("click", () => {
          state.activeCompositeItem = { kind: "forecast", token: btn.dataset.cmpToken };
          state.metric = "temperature";
          state.page = 1;
          state.filterDate = "";
          state.lastTableSig = "";
          const dInput = $("standaloneDateSearch");
          if (dInput) dInput.value = "";
          closeMobileMenu();
          renderCompositeSidebar(state.compositeBundle);
          refreshModule({ skipBundleRefetch: true });
        });
      });
    }
  }

  let lastBgFetchMs = 0;

  function clearPairSkeleton() {
    if (state.skeletonTimer) {
      clearTimeout(state.skeletonTimer);
      state.skeletonTimer = 0;
    }
    const card = $("standalonePairCard");
    if (card) {
      card.classList.remove("is-loading");
      card.setAttribute("aria-busy", "false");
    }
  }

  function schedulePairSkeleton() {
    if (state.skeletonTimer) {
      clearTimeout(state.skeletonTimer);
      state.skeletonTimer = 0;
    }
    const card = $("standalonePairCard");
    if (!card) return;
    state.skeletonTimer = setTimeout(() => {
      state.skeletonTimer = 0;
      const el = $("standalonePairCard");
      if (el) {
        el.classList.add("is-loading");
        el.setAttribute("aria-busy", "true");
      }
    }, 120);
  }

  async function refreshModule(opts = {}) {
    if (!state.token || !state.mode) return;
    const isBg = Boolean(opts && opts.background);
    if (isBg) {
      if (document.hidden || state.activeAbort) return;
      const nowMs = Date.now();
      if (nowMs - lastBgFetchMs < BG_REFRESH_MIN_MS) return;
      lastBgFetchMs = nowMs;
    } else if (state.activeAbort) {
      state.activeAbort.abort();
      state.activeAbort = null;
    }

    const reqSeq = ++state.refreshSeq;
    const ctrl = new AbortController();
    state.activeAbort = ctrl;

    const applyViewPayload = (kind, payload, forceTableReset) => {
      state.data = payload;
      $("standaloneError").style.display = "none";
      if (forceTableReset) state.lastTableSig = "";
      const prevX = window.scrollX;
      const prevY = window.scrollY;
      if (kind === "devices") renderDeviceView(payload);
      else renderForecastView(payload);
      $("standaloneUpdatedAt").textContent = `${window.ERPTime.nowTime()} UTC+7`;
      window.ERPIcons.refresh();
      if (Math.abs(window.scrollY - prevY) > 2) {
        window.scrollTo(prevX, prevY);
      }
    };

    try {
      let targetKind = state.mode;
      let targetToken = state.token;
      const skipBundle = Boolean(opts && opts.skipBundleRefetch && state.compositeBundle);

      if (state.mode === "composite") {
        if (skipBundle) {
          if (!state.activeCompositeItem) {
            throw new Error("API tổng hợp không có thiết bị hoặc điểm dự báo khả dụng.");
          }
          targetKind = state.activeCompositeItem.kind;
          targetToken = state.activeCompositeItem.token;
        } else {
          const cmpRes = await fetch(`/api/tbsgagtech/v1/modules/composite/${encodeURIComponent(state.token)}`, { signal: ctrl.signal });
          if (reqSeq !== state.refreshSeq) return;
          if (!cmpRes.ok) {
            const prob = await cmpRes.json().catch(() => ({}));
            throw new Error(prob.detail || `HTTP ${cmpRes.status} (${prob.title || "COMPOSITE_DENIED"})`);
          }
          const bundle = await cmpRes.json();
          if (reqSeq !== state.refreshSeq) return;
          state.compositeBundle = bundle;

          const allDevs = Array.isArray(bundle.devices) ? bundle.devices : [];
          const allFcs = Array.isArray(bundle.forecasts) ? bundle.forecasts : [];
          const stillValid = state.activeCompositeItem && (
            (state.activeCompositeItem.kind === "devices" && allDevs.some((d) => d.token === state.activeCompositeItem.token)) ||
            (state.activeCompositeItem.kind === "forecast" && allFcs.some((f) => f.token === state.activeCompositeItem.token))
          );
          if (!stillValid) {
            if (allDevs.length) state.activeCompositeItem = { kind: "devices", token: allDevs[0].token };
            else if (allFcs.length) state.activeCompositeItem = { kind: "forecast", token: allFcs[0].token };
            else state.activeCompositeItem = null;
          }
          renderCompositeSidebar(bundle);
          renderCompositeComparison(bundle);
          if (!state.activeCompositeItem) {
            throw new Error("API tổng hợp không có thiết bị hoặc điểm dự báo khả dụng.");
          }
          targetKind = state.activeCompositeItem.kind;
          targetToken = state.activeCompositeItem.token;
        }
      }

      const pageSize = getTablePageSize();
      const cacheKey = `${targetKind}:${targetToken}:${state.metric || ""}:${state.page}:${pageSize}`;
      if (!isBg) {
        if (state.itemCache.has(cacheKey)) {
          clearPairSkeleton();
          applyViewPayload(targetKind, state.itemCache.get(cacheKey), true);
        } else {
          schedulePairSkeleton();
        }
      }
      if (state.mode === "composite" && skipBundle && !isBg) {
        renderCompositeComparison(state.compositeBundle);
      }

      const base = targetKind === "devices"
        ? `/api/tbsgagtech/v1/modules/devices/${encodeURIComponent(targetToken)}`
        : `/api/tbsgagtech/v1/modules/forecast/${encodeURIComponent(targetToken)}`;
      const params = new URLSearchParams();
      if (state.metric) params.set("metric", state.metric);
      params.set("page", String(state.page));
      params.set("page_size", String(pageSize));
      if (targetKind === "devices") params.set("hours", "720");

      const res = await fetch(`${base}?${params.toString()}`, { signal: ctrl.signal });
      if (reqSeq !== state.refreshSeq) return;
      if (!res.ok) {
        const prob = await res.json().catch(() => ({}));
        throw new Error(prob.detail || `HTTP ${res.status} (${prob.title || "ACCESS_DENIED"})`);
      }
      const data = await res.json();
      if (reqSeq !== state.refreshSeq) return;

      if (state.itemCache.size >= 60 && !state.itemCache.has(cacheKey)) {
        const oldestKey = state.itemCache.keys().next().value;
        state.itemCache.delete(oldestKey);
      }
      state.itemCache.set(cacheKey, data);

      clearPairSkeleton();
      applyViewPayload(targetKind, data, false);
    } catch (err) {
      if ((err && err.name === "AbortError") || reqSeq !== state.refreshSeq) return;
      clearPairSkeleton();
      $("standaloneError").textContent = `Module Security / Sync Error: ${err.message}`;
      $("standaloneError").style.display = "block";
      notifyToast("error", "Lỗi đồng bộ module", err.message);
    } finally {
      if (reqSeq === state.refreshSeq) {
        state.activeAbort = null;
      }
    }
  }

  const standaloneThemeBtnEl = $("standaloneThemeBtn");
  if (standaloneThemeBtnEl && window.ERPThemeToggle && typeof window.ERPThemeToggle.mount === "function") {
    window.ERPThemeToggle.mount(standaloneThemeBtnEl, {
      getTheme: () => state.theme,
      onToggle: (nextTheme) => {
        state.theme = nextTheme;
        localStorage.setItem("axs_theme", state.theme);
        document.documentElement.dataset.theme = state.theme;
      },
    });
  } else if (standaloneThemeBtnEl) {
    standaloneThemeBtnEl.addEventListener("click", () => {
      state.theme = state.theme === "dark" ? "light" : "dark";
      localStorage.setItem("axs_theme", state.theme);
      document.documentElement.dataset.theme = state.theme;
    });
  }

  if ($("compareSourceA")) {
    $("compareSourceA").addEventListener("change", () => {
      const srcs = buildCompositeCompareSources(state.compositeBundle);
      renderCompositeCompareMetricOptions($("compareMetricA"), srcs.find((s) => s.id === $("compareSourceA").value));
    });
  }

  if ($("compareSourceB")) {
    $("compareSourceB").addEventListener("change", () => {
      const srcs = buildCompositeCompareSources(state.compositeBundle);
      renderCompositeCompareMetricOptions($("compareMetricB"), srcs.find((s) => s.id === $("compareSourceB").value));
    });
  }

  if ($("addComparePairBtn")) {
    $("addComparePairBtn").addEventListener("click", () => {
      const sourceA = $("compareSourceA")?.value || "";
      const metricA = $("compareMetricA")?.value || "";
      const sourceB = $("compareSourceB")?.value || "";
      const metricB = $("compareMetricB")?.value || "";
      if (!sourceA || !metricA || !sourceB || !metricB) {
        notifyToast("warn", "Thiếu lựa chọn", "Vui lòng chọn đầy đủ Nguồn A/B và thông số để so sánh.");
        return;
      }
      state.comparePairs.push({
        id: `cmp-${Date.now()}-${Math.random().toString(36).slice(2, 6)}`,
        sourceA,
        metricA,
        sourceB,
        metricB,
      });
      state.comparePage = Math.ceil(state.comparePairs.length / getTablePageSize());
      renderCompositeComparison(state.compositeBundle);
    });
  }

  if ($("compareMetricScopeBtn")) {
    $("compareMetricScopeBtn").addEventListener("click", () => {
      state.compareMetricOnly = !state.compareMetricOnly;
      state.comparePage = 1;
      renderCompositeComparison(state.compositeBundle);
    });
  }

  if ($("exportCompareExcelBtn")) {
    $("exportCompareExcelBtn").addEventListener("click", () => {
      if (!state.token || state.mode !== "composite") return;
      const url = `/api/tbsgagtech/v1/modules/composite/compare/export.csv?token=${encodeURIComponent(state.token)}&metric=all&hours=720`;
      window.open(url, "_blank", "noopener");
      notifyToast("info", "Đang xuất file Excel", "Xuất toàn bộ dữ liệu so sánh đã lưu (CSV UTF-8 BOM).");
    });
  }

  if ($("saveComparePairsBtn")) {
    $("saveComparePairsBtn").addEventListener("click", async () => {
      if (!state.token || state.mode !== "composite") return;
      const pairs = state.comparePairs.map((p) => ({
        id: p.id,
        source_a: p.sourceA,
        metric_a: p.metricA,
        source_b: p.sourceB,
        metric_b: p.metricB,
      }));
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/composite/compare-pairs", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ module_token: state.token, pairs }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        if (state.compositeBundle) state.compositeBundle.compare_pairs = data.compare_pairs || pairs;
        notifyToast("success", "Đã lưu cặp so sánh", `${data.count ?? pairs.length} cặp đã được lưu cố định.`);
      } catch (err) {
        notifyToast("error", "Lưu cặp so sánh thất bại", err.message);
      }
    });
  }

  if ($("standaloneTourBtn") && window.ERPGuidedTour) {
    $("standaloneTourBtn").addEventListener("click", () => {
      const steps = [
        {
          selector: ".standalone-header",
          title: "Trạng thái kết nối thời gian thực",
          body: "Theo dõi tình trạng ON/OFF, thời điểm cập nhật UTC+7, nút sao chép nhanh liên kết chia sẻ và đổi giao diện Sáng/Tối.",
        },
      ];
      if (state.mode === "composite") {
        steps.push({
          selector: "#compositeSidebar",
          title: "Danh mục 2 khối (Thiết bị & Dự báo)",
          body: "Chuyển đổi tức thì giữa tất cả thiết bị và điểm dự báo thời tiết nằm trong cùng 1 API tổng hợp.",
        });
      }
      steps.push(
        {
          selector: "#standaloneMap",
          title: "Bản đồ vệ tinh đa điểm GPS",
          body: "Hiển thị đầy đủ ghim GPS của thiết bị và điểm dự báo. Bấm vào từng ghim để xem nhanh thông số hoặc chuyển góc nhìn.",
        },
        {
          selector: "#standaloneMetricPills",
          title: "Chọn thông số (5 mục/trang)",
          body: "Duyệt qua toàn bộ 12+ thông số cảm biến (bao gồm Hướng gió có mũi tên la bàn) bằng thanh phân trang gọn.",
        },
        {
          selector: "#standaloneDateSearch",
          title: "Lọc đồng bộ theo ngày & Đồ thị trực tiếp",
          body: "Lọc bảng dữ liệu và đồ thị cùng lúc theo ngày UTC+7. Khi có dòng mới trong lúc cuộn xuống, nút nổi phía trên bảng sẽ giữ vị trí đọc ổn định.",
        }
      );
      if (state.mode === "composite") {
        steps.push({
          selector: "#compositeCompareCard",
          title: "So sánh chênh lệch (%) giữa các nguồn",
          body: "Gắn bất kỳ cặp dữ liệu Thiết bị ↔ Dự báo (hoặc Thiết bị ↔ Thiết bị) để tính độ lệch tuyệt đối và phần trăm. Nếu một bên thiếu dữ liệu, hệ thống tính 0% sai lệch.",
        });
      }
      window.ERPGuidedTour.start(steps, { storageKey: "axs_module_tour_v1" });
    });
  }

  if ($("standaloneDateSearch")) {
    $("standaloneDateSearch").addEventListener("change", (e) => {
      state.filterDate = String(e.target.value || "").trim();
      state.page = 1;
      if (state.data) {
        const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
        if (activeKind === "devices") renderDeviceView(state.data);
        else renderForecastView(state.data);
      }
    });
  }

  if ($("standaloneDateClearBtn")) {
    $("standaloneDateClearBtn").addEventListener("click", () => {
      state.filterDate = "";
      state.page = 1;
      const inputEl = $("standaloneDateSearch");
      if (inputEl) inputEl.value = "";
      if (state.data) {
        const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
        if (activeKind === "devices") renderDeviceView(state.data);
        else renderForecastView(state.data);
      }
    });
  }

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
    $("standaloneError").textContent = "Invalid module URL: missing encrypted dev_ or fcp_ resource token.";
    $("standaloneError").style.display = "block";
    return;
  }

  function setAuthGateMessage(msg, isError = false) {
    const el = $("modAuthMessage");
    if (!el) return;
    el.textContent = msg || "";
    el.classList.toggle("is-error", Boolean(isError));
  }

  function clearChangePwInputs() {
    if ($("modChgCurrentPw")) $("modChgCurrentPw").value = "";
    if ($("modChgNewPw")) $("modChgNewPw").value = "";
    if ($("modChgConfirmPw")) $("modChgConfirmPw").value = "";
  }

  function switchAuthTab(tab) {
    const isReg = tab === "register";
    const isChange = tab === "change_password";
    const tabsEl = document.querySelector("#moduleAuthGate .mod-auth-tabs");
    if (tabsEl) tabsEl.hidden = isChange;
    if ($("modLoginForm")) $("modLoginForm").hidden = isReg || isChange;
    if ($("modRegisterForm")) $("modRegisterForm").hidden = !isReg || isChange;
    if ($("modChangePwForm")) $("modChangePwForm").hidden = !isChange;
    if (isChange && $("modAuthPreviewBox")) $("modAuthPreviewBox").hidden = true;
    if ($("modAuthTabLogin")) $("modAuthTabLogin").className = isReg ? "btn btn-ghost btn-sm" : "btn btn-primary btn-sm";
    if ($("modAuthTabRegister")) $("modAuthTabRegister").className = isReg ? "btn btn-primary btn-sm" : "btn btn-ghost btn-sm";
    setAuthGateMessage("");
  }

  function startStandaloneClock() {
    if (state.clockStarted) return;
    state.clockStarted = true;
    const tick = () => {
      const el = $("standaloneUpdatedAt");
      if (el && window.ERPTime && typeof window.ERPTime.nowTime === "function") {
        el.textContent = `${window.ERPTime.nowTime()} UTC+7`;
      }
    };
    tick();
    setInterval(tick, 1000);
  }

  function syncAuthenticatedUserBadge(user) {
    const badge = $("standaloneUserBadge");
    const nameEl = $("standaloneUserName");
    if (!badge || !nameEl) return;
    if (user && (user.full_name || user.email)) {
      nameEl.textContent = user.full_name || user.email;
      badge.title = user.email || "";
      badge.hidden = false;
    } else {
      nameEl.textContent = "";
      badge.title = "";
      badge.hidden = true;
    }
  }

  function getThresholdSources() {
    if (state.mode === "composite" && state.compositeBundle) {
      const sources = [];
      const devs = Array.isArray(state.compositeBundle.devices) ? state.compositeBundle.devices : [];
      devs.forEach((d) => {
        const name = d.device?.name || d.device?.external_id || "Thiết bị";
        const metricSet = new Set();
        (d.available_metrics || []).forEach((k) => { if (k) metricSet.add(k); });
        (d.latest_readings || []).forEach((r) => {
          if (!r || !r.metric) return;
          metricSet.add(r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric);
        });
        if (state.activeCompositeItem?.kind === "devices" && state.activeCompositeItem?.token === d.token) {
          (state.data?.available_metrics || []).forEach((k) => { if (k) metricSet.add(k); });
        }
        const metrics = metricSet.size ? Array.from(metricSet) : ["temperature"];
        sources.push({
          token: d.token,
          kind: "devices",
          rawLabel: name,
          label: `Thiết bị: ${name}`,
          metrics,
        });
      });
      const fcs = Array.isArray(state.compositeBundle.forecasts) ? state.compositeBundle.forecasts : [];
      fcs.forEach((f) => {
        const name = f.name || "Dự báo thời tiết";
        sources.push({
          token: f.token,
          kind: "forecast",
          rawLabel: name,
          label: `Dự báo: ${name}`,
          metrics: FORECAST_METRICS.map((m) => m.key),
        });
      });
      return sources;
    }
    const title = $("standaloneTitle")?.textContent?.trim() || "API Page";
    if (state.mode === "forecast") {
      return [{
        token: state.token,
        kind: "forecast",
        rawLabel: title,
        label: `Dự báo: ${title}`,
        metrics: FORECAST_METRICS.map((m) => m.key),
      }];
    }
    return [{
      token: state.token,
      kind: "devices",
      rawLabel: title,
      label: `Thiết bị: ${title}`,
      metrics: (state.data?.available_metrics && state.data.available_metrics.length) ? state.data.available_metrics : ["temperature"],
    }];
  }

  function populateThresholdMetrics(sourceToken) {
    const sel = $("stThresholdMetric");
    if (!sel) return;
    const sources = getThresholdSources();
    const src = sources.find((s) => s.token === sourceToken) || sources[0];
    if (!src) {
      sel.innerHTML = `<option value="temperature">Nhiệt độ không khí (°C)</option>`;
      return;
    }
    if (src.kind === "forecast") {
      sel.innerHTML = FORECAST_METRICS.map((f) => `<option value="${escapeHtml(f.key)}">${escapeHtml(f.title)} (${escapeHtml(f.unit)})</option>`).join("");
    } else {
      sel.innerHTML = src.metrics.map((k) => {
        const meta = window.ERPIcons.getMetricMeta(k);
        return `<option value="${escapeHtml(k)}">${escapeHtml(meta.label)}</option>`;
      }).join("");
    }
  }

  async function refreshStandaloneThresholds() {
    const tbody = $("stThresholdRulesBody");
    if (!tbody) return;
    const res = await fetch(`/api/tbsgagtech/v1/modules/thresholds?module_token=${encodeURIComponent(state.token)}`);
    const data = res.ok ? await res.json() : { items: [] };
    const items = data.items || [];
    tbody.innerHTML = items.map((r) => {
      const condTxt = r.condition === "in_range" ? "Trong khoảng" : "Ngoài khoảng";
      const minStr = r.min_value != null ? Number(r.min_value).toFixed(2) : "-∞";
      const maxStr = r.max_value != null ? Number(r.max_value).toFixed(2) : "+∞";
      const fcMeta = FORECAST_METRICS.find((f) => f.key === r.metric);
      const metricLabel = r.module_kind === "forecast" && fcMeta
        ? `${fcMeta.title} (${fcMeta.unit})`
        : (window.ERPIcons.getMetricMeta(r.metric).label || r.metric);
      return `<tr>
        <td>${escapeHtml(r.module_label || "-")}</td>
        <td>${escapeHtml(metricLabel)}</td>
        <td class="tabular-nums">${escapeHtml(condTxt)} [${escapeHtml(minStr)} .. ${escapeHtml(maxStr)}]</td>
        <td>${escapeHtml(r.notify_email)}</td>
        <td class="tabular-nums">${Number(r.trigger_count || 0)}</td>
        <td><button type="button" class="erp-chart-btn erp-chart-date-clear" data-st-del-thr="${escapeHtml(r.id)}">&times;</button></td>
      </tr>`;
    }).join("") || `<tr><td colspan="6">Chưa có ngưỡng cảnh báo nào</td></tr>`;
    tbody.querySelectorAll("[data-st-del-thr]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const delRes = await fetch(`/api/tbsgagtech/v1/modules/thresholds/${encodeURIComponent(btn.dataset.stDelThr)}`, { method: "DELETE" });
        if (delRes.ok) await refreshStandaloneThresholds();
      });
    });
  }

  function startRealtimeStreams() {
    if (state.sseStarted) return;
    state.sseStarted = true;
    const es = new EventSource("/api/erp/v1/events");
    es.addEventListener("connected", () => {
      $("standaloneLiveBadge").className = "status-pill live";
    });
    es.addEventListener("sync_update", () => refreshModule({ background: true }));
    es.onerror = () => {
      $("standaloneLiveBadge").className = "status-pill connecting";
    };
    setInterval(() => refreshModule({ background: true }), AUTO_POLL_MS);
  }

  async function checkModuleAuthAndBoot() {
    const gate = $("moduleAuthGate");
    try {
      const res = await fetch(`/api/tbsgagtech/v1/modules/auth/me?module_token=${encodeURIComponent(state.token)}`);
      const info = res.ok ? await res.json() : { authenticated: false };
      state.authChecked = true;
      state.isAdminSession = Boolean(info.admin_session);
      if (info.authenticated) {
        state.authUser = info;
        syncAuthenticatedUserBadge(info);
        if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
        if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = false;
        if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = info.is_module_user === false;
        if (info.must_change_password && !state.pwChangeSkipped) {
          if (gate) gate.hidden = false;
          switchAuthTab("change_password");
          if ($("modAuthPageLabel")) $("modAuthPageLabel").textContent = "Lần đăng nhập đầu tiên — bạn có thể đổi mật khẩu mới hoặc bỏ qua";
          if ($("modChgSkipBtn")) $("modChgSkipBtn").hidden = false;
          window.ERPIcons.refresh();
        } else {
          if (gate) gate.hidden = true;
          clearChangePwInputs();
          refreshModule();
          startRealtimeStreams();
        }
      } else {
        state.authUser = null;
        syncAuthenticatedUserBadge(null);
        if (gate) gate.hidden = false;
        switchAuthTab("login");
        if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
        if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = true;
        if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = true;
        if ($("standaloneTitle")) $("standaloneTitle").textContent = "Yêu cầu đăng nhập API Page";
        window.ERPIcons.refresh();
      }
    } catch (_) {
      if (gate) gate.hidden = false;
    }
  }

  function closeModuleAuthGate() {
    const gate = $("moduleAuthGate");
    if (gate) gate.hidden = true;
    clearChangePwInputs();
    if (state.authUser) {
      state.pwChangeSkipped = true;
      syncAuthenticatedUserBadge(state.authUser);
      if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
      if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = false;
      if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = state.authUser.is_module_user === false;
      refreshModule();
      startRealtimeStreams();
      return;
    }
    if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = false;
    if (state.isAdminSession) {
      refreshModule();
      startRealtimeStreams();
    } else if ($("standaloneSubtitle")) {
      $("standaloneSubtitle").textContent = "Vui lòng nhấn Đăng nhập để xem dữ liệu API Page";
    }
  }

  if ($("modAuthCloseBtn")) {
    $("modAuthCloseBtn").addEventListener("click", closeModuleAuthGate);
  }
  if ($("standaloneOpenAuthBtn")) {
    $("standaloneOpenAuthBtn").addEventListener("click", () => {
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      $("standaloneOpenAuthBtn").hidden = true;
    });
  }
  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape") return;
    if ($("standaloneThresholdModal")?.classList.contains("open")) {
      $("standaloneThresholdModal").classList.remove("open");
      return;
    }
    if ($("moduleAuthGate") && !$("moduleAuthGate").hidden) {
      closeModuleAuthGate();
    }
  });
  if ($("standaloneThresholdModal")) {
    $("standaloneThresholdModal").addEventListener("click", (ev) => {
      if (ev.target === $("standaloneThresholdModal")) {
        $("standaloneThresholdModal").classList.remove("open");
      }
    });
  }

  if ($("modAuthTabLogin")) $("modAuthTabLogin").addEventListener("click", () => switchAuthTab("login"));
  if ($("modAuthTabRegister")) $("modAuthTabRegister").addEventListener("click", () => switchAuthTab("register"));

  if ($("modLoginForm")) {
    $("modLoginForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      setAuthGateMessage("Đang xác thực...");
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/auth/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            email: ($("modLoginEmail")?.value || "").trim(),
            password: $("modLoginPassword")?.value || "",
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        const submittedPw = $("modLoginPassword")?.value || "";
        if ($("modLoginPassword")) $("modLoginPassword").value = "";
        if (data.must_change_password && $("modChgCurrentPw")) {
          $("modChgCurrentPw").value = submittedPw;
        }
        state.pwChangeSkipped = false;
        setAuthGateMessage("");
        await checkModuleAuthAndBoot();
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modRegisterForm")) {
    $("modRegisterForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      setAuthGateMessage("Đang đăng ký & gửi email kích hoạt (24 giờ)...");
      if ($("modAuthPreviewBox")) $("modAuthPreviewBox").hidden = true;
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/users/register", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            full_name: ($("modRegName")?.value || "").trim(),
            email: ($("modRegEmail")?.value || "").trim(),
            password: $("modRegPassword")?.value || "",
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        setAuthGateMessage(data.message || "Đăng ký thành công. Vui lòng kiểm tra email (hiệu lực 24 giờ).");
        if (data.activation_preview_url && $("modAuthPreviewBox") && $("modAuthPreviewLink")) {
          $("modAuthPreviewLink").href = data.activation_preview_url;
          $("modAuthPreviewBox").hidden = false;
        }
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modChangePwForm")) {
    $("modChangePwForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const currentPassword = $("modChgCurrentPw")?.value || "";
      const newPassword = $("modChgNewPw")?.value || "";
      const confirmPassword = $("modChgConfirmPw")?.value || "";
      if (newPassword !== confirmPassword) {
        setAuthGateMessage("Mật khẩu xác nhận không khớp.", true);
        return;
      }
      setAuthGateMessage("Đang cập nhật mật khẩu...");
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/auth/change-password", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            current_password: currentPassword,
            new_password: newPassword,
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        clearChangePwInputs();
        state.pwChangeSkipped = true;
        if (state.authUser) state.authUser.must_change_password = false;
        notifyToast("success", "Đổi mật khẩu thành công", "Mật khẩu mới đã được áp dụng cho tài khoản này.");
        await checkModuleAuthAndBoot();
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modChgSkipBtn")) {
    $("modChgSkipBtn").addEventListener("click", () => {
      state.pwChangeSkipped = true;
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = true;
      refreshModule();
      startRealtimeStreams();
    });
  }

  if ($("standaloneChangePwBtn")) {
    $("standaloneChangePwBtn").addEventListener("click", () => {
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      switchAuthTab("change_password");
      if ($("modAuthPageLabel")) $("modAuthPageLabel").textContent = "Cập nhật mật khẩu tài khoản API Page";
      if ($("modChgSkipBtn")) $("modChgSkipBtn").hidden = true;
      window.ERPIcons.refresh();
    });
  }

  if ($("standaloneLogoutBtn")) {
    $("standaloneLogoutBtn").addEventListener("click", async () => {
      const wasAdminOnly = Boolean(state.authUser && state.authUser.is_module_user === false);
      await fetch("/api/tbsgagtech/v1/modules/auth/logout", { method: "POST" });
      if (wasAdminOnly) {
        await fetch("/api/auth/logout", { method: "POST" });
      }
      state.authUser = null;
      state.pwChangeSkipped = false;
      syncAuthenticatedUserBadge(null);
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      switchAuthTab("login");
      $("standaloneLogoutBtn").hidden = true;
      if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = true;
    });
  }

  if ($("stThresholdSource")) {
    $("stThresholdSource").addEventListener("change", (ev) => {
      populateThresholdMetrics(ev.target.value);
    });
  }

  if ($("standaloneThresholdBtn")) {
    $("standaloneThresholdBtn").addEventListener("click", async () => {
      const modal = $("standaloneThresholdModal");
      if (!modal) return;
      const sources = getThresholdSources();
      const srcSel = $("stThresholdSource");
      const preferredToken = state.activeCompositeItem?.token || state.token;
      if (srcSel) {
        srcSel.innerHTML = sources.map((s) => `<option value="${escapeHtml(s.token)}">${escapeHtml(s.label)}</option>`).join("");
        if (sources.some((s) => s.token === preferredToken)) srcSel.value = preferredToken;
      }
      const chosenToken = srcSel ? srcSel.value : preferredToken;
      populateThresholdMetrics(chosenToken);
      const metricSel = $("stThresholdMetric");
      if (metricSel && state.metric && Array.from(metricSel.options).some((o) => o.value === state.metric)) {
        metricSel.value = state.metric;
      }
      if ($("stThresholdEmail") && state.authUser?.email) {
        $("stThresholdEmail").value = state.authUser.email;
      }
      if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = "";
      modal.classList.add("open");
      await refreshStandaloneThresholds();
    });
  }
  if ($("closeStandaloneThresholdBtn")) {
    $("closeStandaloneThresholdBtn").addEventListener("click", () => $("standaloneThresholdModal")?.classList.remove("open"));
  }
  if ($("standaloneThresholdForm")) {
    $("standaloneThresholdForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const minRaw = $("stThresholdMin")?.value;
      const maxRaw = $("stThresholdMax")?.value;
      const sources = getThresholdSources();
      const selectedToken = $("stThresholdSource")?.value || state.token;
      const selectedSrc = sources.find((s) => s.token === selectedToken);
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/thresholds", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: selectedToken,
            module_label: selectedSrc?.rawLabel || $("standaloneTitle")?.textContent || "API Page",
            metric: $("stThresholdMetric")?.value || "",
            condition: $("stThresholdCondition")?.value || "out_of_range",
            min_value: minRaw !== "" ? Number(minRaw) : null,
            max_value: maxRaw !== "" ? Number(maxRaw) : null,
            notify_email: ($("stThresholdEmail")?.value || "").trim(),
            cooldown_min: Number($("stThresholdCooldown")?.value || 30),
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = "Đã lưu ngưỡng cảnh báo email.";
        await refreshStandaloneThresholds();
        notifyToast("success", "Đã lưu ngưỡng email", ($("stThresholdEmail")?.value || "").trim());
      } catch (err) {
        if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = err.message;
      }
    });
  }

  if ($("compositeMenuToggleBtn")) {
    $("compositeMenuToggleBtn").addEventListener("click", () => {
      const sb = $("compositeSidebar");
      if (!sb) return;
      const isOpen = sb.classList.toggle("is-mobile-open");
      $("compositeMenuToggleBtn").setAttribute("aria-expanded", String(isOpen));
    });
  }

  let resizeTimer = null;
  const handleResponsiveReflow = () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      standaloneMap.invalidateSize();
      const nowMobile = isMobileViewport();
      const modeChanged = nowMobile !== lastMobileState;
      lastMobileState = nowMobile;
      if (modeChanged) {
        state.page = 1;
        state.comparePage = 1;
        if (state.mode === "composite" && state.compositeBundle) {
          renderCompositeComparison(state.compositeBundle);
        }
        refreshModule();
        return;
      }
      if (!state.data) return;
      const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
      if (activeKind === "devices") renderDeviceView(state.data);
      else renderForecastView(state.data);
    }, 180);
  };
  window.addEventListener("resize", handleResponsiveReflow);
  window.addEventListener("orientationchange", handleResponsiveReflow);

  ensureHeaderCopyButton();
  startStandaloneClock();
  window.ERPIcons.refresh();
  checkModuleAuthAndBoot();
})();
