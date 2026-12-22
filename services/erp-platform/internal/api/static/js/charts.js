/* Interactive HiDPI Canvas Charts + Soil 3-Depth Profile Renderer */
window.ERPCharts = (() => {
  const CHARTS_PER_PAGE = 6;
  const chartPageMap = new Map();
  const RANGE_MS = {
    "1h": 3600 * 1000,
    "6h": 6 * 3600 * 1000,
    "24h": 24 * 3600 * 1000,
    "7d": 7 * 24 * 3600 * 1000,
    "30d": 30 * 24 * 3600 * 1000,
  };
  const RANGE_FALLBACK_FRAC = {
    "1h": 0.2,
    "6h": 0.45,
    "24h": 0.5,
    "7d": 0.78,
    "30d": 0.96,
    "all": 1.0,
  };
  const RANGE_BUTTONS = [
    { key: "24h", label: "1 ngày", title: "1 ngày gần nhất" },
    { key: "7d", label: "7 ngày", title: "7 ngày gần nhất" },
    { key: "30d", label: "1 tháng", title: "1 tháng gần nhất (30 ngày)" },
    { key: "all", label: "Tất cả", title: "Toàn bộ dữ liệu" },
  ];

  const simpleTooltipMap = new WeakMap();
  const realtimeStateMap = new WeakMap();
  const persistedViewMap = new Map();
  const activeRealtimeCanvases = new Set();
  const reducedMotionQuery = typeof window !== "undefined" && window.matchMedia
    ? window.matchMedia("(prefers-reduced-motion: reduce)")
    : null;
  let themeObserverAttached = false;
  let pulseRafId = 0;
  let lastPulseDrawMs = 0;
  let lightboxState = null;

  function prefersReducedMotion() {
    return Boolean(reducedMotionQuery && reducedMotionQuery.matches);
  }

  function ensurePulseTicker() {
    if (pulseRafId || prefersReducedMotion() || typeof requestAnimationFrame !== "function") return;
    const tick = (nowMs) => {
      pulseRafId = 0;
      if (prefersReducedMotion() || document.hidden) return;
      let hasActive = false;
      let hasFastAnim = false;
      const vh = window.innerHeight || 800;
      const elapsed = nowMs - lastPulseDrawMs;
      const allowIdleDraw = elapsed >= 140;
      const allowFastDraw = elapsed >= 36;
      activeRealtimeCanvases.forEach((cv) => {
        if (!cv.isConnected) {
          activeRealtimeCanvases.delete(cv);
          return;
        }
        const st = realtimeStateMap.get(cv);
        if (!st || !st.opts || !st.lastPointPos || st.isPanning) return;
        const animatingAxis = Boolean(st.axisAnim && nowMs < st.axisAnim.endMs);
        const animatingDelta = Boolean(st.deltaCallout && nowMs < st.deltaCallout.endMs);
        const wantsPulse = st.opts.livePulse !== false;
        if (!animatingAxis && !animatingDelta && !wantsPulse) return;
        hasActive = true;
        if (animatingAxis || animatingDelta) hasFastAnim = true;
        if (!cv.offsetParent) return;
        const rect = cv.getBoundingClientRect();
        if (rect.width < 10 || rect.bottom < -40 || rect.top > vh + 40) return;
        if ((animatingAxis || animatingDelta) ? allowFastDraw : allowIdleDraw) {
          lastPulseDrawMs = nowMs;
          drawRealtimeCanvas(cv, st, nowMs);
        }
      });
      if (hasActive) {
        if (hasFastAnim) {
          pulseRafId = requestAnimationFrame(tick);
        } else {
          pulseRafId = setTimeout(() => {
            pulseRafId = requestAnimationFrame(tick);
          }, 140);
        }
      }
    };
    pulseRafId = requestAnimationFrame(tick);
  }

  if (typeof document !== "undefined" && typeof document.addEventListener === "function") {
    document.addEventListener("visibilitychange", () => {
      if (!document.hidden && activeRealtimeCanvases.size > 0) {
        ensurePulseTicker();
      }
    });
  }

  function decimatePointsForDraw(points, maxBuckets = 240) {
    if (!Array.isArray(points) || points.length <= maxBuckets + 20) return points;
    const out = [points[0]];
    const innerLen = points.length - 2;
    const bucketSize = innerLen / Math.max(1, Math.floor(maxBuckets / 2));
    for (let b = 0; b < Math.floor(maxBuckets / 2); b++) {
      const start = 1 + Math.floor(b * bucketSize);
      const end = Math.min(points.length - 1, 1 + Math.floor((b + 1) * bucketSize));
      if (start >= end) continue;
      let minIdx = start;
      let maxIdx = start;
      let minVal = Number(points[start]?.v);
      let maxVal = minVal;
      for (let i = start + 1; i < end; i++) {
        const v = Number(points[i]?.v);
        if (!isFinite(v)) continue;
        if (!isFinite(minVal) || v < minVal) { minVal = v; minIdx = i; }
        if (!isFinite(maxVal) || v > maxVal) { maxVal = v; maxIdx = i; }
      }
      if (minIdx === maxIdx) {
        out.push(points[minIdx]);
      } else if (minIdx < maxIdx) {
        out.push(points[minIdx], points[maxIdx]);
      } else {
        out.push(points[maxIdx], points[minIdx]);
      }
    }
    out.push(points[points.length - 1]);
    return out;
  }

  function escapeHtml(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function safeColor(color, fallback = "#38bdf8") {
    const raw = String(color ?? "").trim();
    if (
      /^#[0-9a-fA-F]{3,8}$/.test(raw) ||
      /^rgba?\([\d\s.,%]+\)$/.test(raw) ||
      /^var\(--[a-zA-Z0-9-]+\)$/.test(raw)
    ) {
      return raw;
    }
    return fallback;
  }

  function clamp(val, min, max) {
    return Math.min(max, Math.max(min, val));
  }

  function formatStatNum(val) {
    if (!isFinite(val)) return "-";
    const abs = Math.abs(val);
    if (abs >= 1000) return val.toFixed(0);
    if (abs >= 100) return val.toFixed(1);
    return val.toFixed(2).replace(/\.00$/, "").replace(/(\.\d)0$/, "$1");
  }

  function getThemePalette(canvas) {
    const target = canvas || document.documentElement;
    const cs = getComputedStyle(target);
    const rootCs = getComputedStyle(document.documentElement);
    const read = (name, fb) => {
      const v = (cs.getPropertyValue(name) || rootCs.getPropertyValue(name) || "").trim();
      return v || fb;
    };
    const isLight = document.documentElement.getAttribute("data-theme") === "light";
    return {
      isLight,
      surface: read("--surface", isLight ? "#ffffff" : "#0b1220"),
      surface2: read("--surface-2", isLight ? "#edf2f8" : "#121c2e"),
      border: read("--border", isLight ? "#cbd5e1" : "#23334e"),
      text: read("--text", isLight ? "#0f172a" : "#f8fafc"),
      textSoft: read("--text-soft", isLight ? "#334155" : "#cbd5e1"),
      muted: read("--muted", isLight ? "#52637a" : "#8da2be"),
      accent: read("--accent", isLight ? "#0284c7" : "#38bdf8"),
      ok: read("--ok", isLight ? "#059669" : "#10b981"),
      warn: read("--warn", isLight ? "#d97706" : "#f59e0b"),
      danger: read("--danger", isLight ? "#dc2626" : "#ef4444"),
      grid: isLight ? "rgba(15, 23, 42, 0.10)" : "rgba(148, 163, 184, 0.18)",
      avgLine: isLight ? "rgba(217, 119, 6, 0.88)" : "rgba(245, 158, 11, 0.90)",
      tagBg: isLight ? "rgba(255, 255, 255, 0.94)" : "rgba(11, 18, 32, 0.92)",
    };
  }

  function ensureThemeObserver() {
    if (themeObserverAttached || typeof MutationObserver === "undefined" || !document.documentElement) return;
    themeObserverAttached = true;
    const obs = new MutationObserver(() => {
      activeRealtimeCanvases.forEach((cv) => {
        if (!cv.isConnected) {
          activeRealtimeCanvases.delete(cv);
          return;
        }
        const st = realtimeStateMap.get(cv);
        if (st && st.opts) drawRealtimeCanvas(cv, st);
      });
    });
    obs.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
  }

  function setupCanvas(canvas, customHeight = 240) {
    const dpr = window.devicePixelRatio || 1;
    canvas.style.width = "100%";
    canvas.style.maxWidth = "100%";
    const parent = canvas.parentElement;
    const parentW = parent ? Math.floor(parent.clientWidth) : 0;
    const rectW = Math.floor(canvas.getBoundingClientRect().width || 0);
    const viewportCap = Math.max(220, Math.floor((window.innerWidth || 360) - 44));
    const rawW = parentW > 0 ? parentW : (rectW > 0 ? rectW : Math.min(880, viewportCap));
    const w = Math.max(220, Math.min(rawW, viewportCap));
    const rectH = Math.round(canvas.getBoundingClientRect().height || 0);
    const h = rectH > 80 ? rectH : (customHeight || 240);
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
    const ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    return { ctx, w, h };
  }

  function bindPointerTooltip(canvas, tooltip, onMove) {
    let entry = simpleTooltipMap.get(canvas);
    if (!entry) {
      const extractCoords = (ev) => {
        const rect = canvas.getBoundingClientRect();
        const touch = ev.touches && ev.touches[0]
          ? ev.touches[0]
          : (ev.changedTouches && ev.changedTouches[0] ? ev.changedTouches[0] : null);
        const clientX = touch ? touch.clientX : ev.clientX;
        const clientY = touch ? touch.clientY : ev.clientY;
        return { rect, mx: clientX - rect.left, my: clientY - rect.top };
      };
      entry = {
        tooltip,
        onMove,
      };
      const handle = (ev) => {
        if (!entry.tooltip || !entry.onMove) return;
        entry.onMove(extractCoords(ev));
      };
      const hide = () => {
        if (entry.tooltip) entry.tooltip.style.display = "none";
      };
      canvas.onmousemove = handle;
      canvas.ontouchstart = handle;
      canvas.ontouchmove = handle;
      canvas.onmouseleave = hide;
      canvas.ontouchend = hide;
      simpleTooltipMap.set(canvas, entry);
    } else {
      entry.tooltip = tooltip;
      entry.onMove = onMove;
    }
  }

  function positionTooltip(canvas, tooltip, rect, mx, my, widthHint = 200, offsetY = 44) {
    const offL = canvas.offsetLeft || 0;
    const offT = canvas.offsetTop || 0;
    const maxL = Math.max(4, offL + rect.width - widthHint);
    tooltip.style.display = "block";
    tooltip.style.left = `${Math.min(maxL, Math.max(4, offL + mx + 10))}px`;
    tooltip.style.top = `${Math.max(offT + 4, offT + my - offsetY)}px`;
  }

  function renderForecastChart(canvas, tooltip, steps) {
    if (!canvas) return;
    const theme = getThemePalette(canvas);
    const { ctx, w, h } = setupCanvas(canvas);
    ctx.clearRect(0, 0, w, h);

    const pts = (steps || []).slice(0, 24).filter((s) => s.temperature != null);
    if (!pts.length) {
      ctx.fillStyle = theme.muted;
      ctx.font = "13px system-ui";
      ctx.fillText("No MET Norway hourly forecast steps available", 24, 42);
      bindPointerTooltip(canvas, tooltip, null);
      return;
    }

    const temps = pts.map((s) => Number(s.temperature));
    const rains = pts.map((s) => Number(s.precipitation_1h ?? s.precipitation_6h ?? 0));
    const minT = Math.min(...temps) - 2;
    const maxT = Math.max(...temps) + 2;
    const maxR = Math.max(2, ...rains);
    const padL = 44, padR = 44, padT = 28, padB = 28;
    const cw = w - padL - padR, ch = h - padT - padB;

    ctx.strokeStyle = theme.grid;
    ctx.lineWidth = 1;
    for (let g = 0; g <= 4; g++) {
      const y = padT + (g / 4) * ch;
      ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(w - padR, y); ctx.stroke();
      const val = maxT - (g / 4) * (maxT - minT);
      ctx.fillStyle = theme.muted; ctx.font = "11px system-ui";
      ctx.fillText(`${val.toFixed(0)}°`, 8, y + 4);
    }

    const barW = Math.max(6, (cw / pts.length) * 0.45);
    pts.forEach((s, idx) => {
      const x = padL + (idx / Math.max(1, pts.length - 1)) * cw;
      const r = rains[idx];
      const barH = (r / maxR) * (ch * 0.6);
      ctx.fillStyle = "rgba(56, 189, 248, 0.35)";
      ctx.fillRect(x - barW / 2, padT + ch - barH, barW, barH);
    });

    const coords = pts.map((s, idx) => ({
      x: padL + (idx / Math.max(1, pts.length - 1)) * cw,
      y: padT + ch - ((Number(s.temperature) - minT) / Math.max(0.1, maxT - minT)) * ch,
      s,
    }));

    ctx.strokeStyle = theme.ok;
    ctx.lineWidth = 2.6;
    ctx.beginPath();
    coords.forEach((p, idx) => (idx === 0 ? ctx.moveTo(p.x, p.y) : ctx.lineTo(p.x, p.y)));
    ctx.stroke();

    coords.forEach((p) => {
      ctx.fillStyle = theme.ok;
      ctx.beginPath(); ctx.arc(p.x, p.y, 3.2, 0, Math.PI * 2); ctx.fill();
    });

    ctx.fillStyle = theme.ok; ctx.font = "12px system-ui";
    ctx.fillText("MET Norway Hourly Temp (°C)", padL, 16);
    ctx.fillStyle = theme.accent;
    ctx.fillText("Precipitation (mm)", Math.min(w - 130, padL + 190), 16);

    bindPointerTooltip(canvas, tooltip, ({ rect, mx }) => {
      let best = coords[0], bestDist = Infinity;
      coords.forEach((p) => {
        const d = Math.abs(p.x - mx);
        if (d < bestDist) { bestDist = d; best = p; }
      });
      if (bestDist > 36) { tooltip.style.display = "none"; return; }
      const st = best.s;
      const dtText = window.ERPTime
        ? window.ERPTime.formatDateTime(st.time_utc || st.time_local, "-")
        : (st.time_local || st.time_utc);
      tooltip.innerHTML = `
        <strong>${escapeHtml(dtText)} (UTC+7)</strong><br>
        Temp: <b>${escapeHtml(Number(st.temperature).toFixed(1))}°C</b> (Feels ${escapeHtml(st.feels_like != null ? Number(st.feels_like).toFixed(1) : "-")}°C)<br>
        Rain: <b>${escapeHtml(Number(st.precipitation_1h ?? st.precipitation_6h ?? 0).toFixed(1))} mm</b> · RH: ${escapeHtml(st.humidity ?? "-")}%
      `;
      positionTooltip(canvas, tooltip, rect, best.x, best.y, 195, 45);
    });
  }

  function renderExchangeChart(canvas, tooltip, rows) {
    if (!canvas) return;
    const theme = getThemePalette(canvas);
    const { ctx, w, h } = setupCanvas(canvas);
    ctx.clearRect(0, 0, w, h);
    const ordered = [...(rows || [])].reverse();
    if (!ordered.length) {
      ctx.fillStyle = theme.muted; ctx.font = "13px system-ui";
      ctx.fillText("No tbncorp.weather exchange rows available", 24, 42);
      bindPointerTooltip(canvas, tooltip, null);
      return;
    }

    const temps = ordered.map((r) => Number(r.temperature_avg ?? 0));
    const minT = Math.min(...temps) - 1, maxT = Math.max(...temps) + 1;
    const padL = 44, padR = 24, padT = 28, padB = 26;
    const cw = w - padL - padR, ch = h - padT - padB;

    const coords = ordered.map((r, idx) => ({
      x: padL + (idx / Math.max(1, ordered.length - 1)) * cw,
      y: padT + ch - ((Number(r.temperature_avg ?? minT) - minT) / Math.max(0.1, maxT - minT)) * ch,
      r,
    }));

    ctx.strokeStyle = theme.accent; ctx.lineWidth = 2.6;
    ctx.beginPath();
    coords.forEach((p, idx) => (idx === 0 ? ctx.moveTo(p.x, p.y) : ctx.lineTo(p.x, p.y)));
    ctx.stroke();

    coords.forEach((p) => {
      ctx.fillStyle = theme.accent;
      ctx.beginPath(); ctx.arc(p.x, p.y, 3.2, 0, Math.PI * 2); ctx.fill();
    });

    ctx.fillStyle = theme.accent; ctx.font = "12px system-ui";
    ctx.fillText(`tbncorp.weather Avg Temperature (${minT.toFixed(1)}°C .. ${maxT.toFixed(1)}°C)`, padL, 16);

    bindPointerTooltip(canvas, tooltip, ({ rect, mx }) => {
      let best = coords[0], bestDist = Infinity;
      coords.forEach((p) => { const d = Math.abs(p.x - mx); if (d < bestDist) { bestDist = d; best = p; } });
      if (bestDist > 40) { tooltip.style.display = "none"; return; }
      tooltip.innerHTML = `<strong>${escapeHtml(best.r.code)}</strong> · ${escapeHtml(best.r.time)}<br>Temp: <b>${escapeHtml(best.r.temperature_avg)}°C</b> · RH: <b>${escapeHtml(best.r.humidity_avg)}%</b>`;
      positionTooltip(canvas, tooltip, rect, best.x, best.y, 195, 36);
    });
  }

  function renderSoilDepthHtml(readings) {
    const byDepth = {};
    (readings || []).forEach((r) => {
      if (!r.depth_level) return;
      if (!byDepth[r.depth_level]) byDepth[r.depth_level] = {};
      byDepth[r.depth_level][r.metric] = r;
    });
    const depths = Object.keys(byDepth).sort((a, b) => Number(a) - Number(b));
    if (!depths.length) return "";
    return `<div class="soil-depth-list">${depths.map((d) => {
      const m = byDepth[d];
      const moist = m.moisture ? Number(m.moisture.value) : 0;
      const temp = m.temperature ? Number(m.temperature.value).toFixed(1) : "-";
      const vic = m.vic ? Number(m.vic.value).toFixed(0) : null;
      const ph = m.ph ? Number(m.ph.value).toFixed(1) : null;
      const ec = m.ec ? Number(m.ec.value).toFixed(0) : null;
      const sal = m.salinity ? Number(m.salinity.value).toFixed(0) : null;
      const n = m.nitrogen ? Number(m.nitrogen.value).toFixed(0) : null;
      const p = m.phosphorus ? Number(m.phosphorus.value).toFixed(0) : null;
      const k = m.potassium ? Number(m.potassium.value).toFixed(0) : null;
      const pct = Math.min(100, Math.max(0, moist));
      const extras = [
        `<span class="soil-chip"><strong>${escapeHtml(moist.toFixed(1))}%</strong> · ${escapeHtml(temp)}°C</span>`,
        vic !== null ? `<span class="soil-chip">VIC ${escapeHtml(vic)}</span>` : null,
        ph !== null ? `<span class="soil-chip">pH ${escapeHtml(ph)}</span>` : null,
        ec !== null ? `<span class="soil-chip">EC ${escapeHtml(ec)} µS/cm</span>` : null,
        sal !== null ? `<span class="soil-chip">Sal ${escapeHtml(sal)} ppm</span>` : null,
        n !== null ? `<span class="soil-chip">N-P-K ${escapeHtml(n)}/${escapeHtml(p ?? "-")}/${escapeHtml(k ?? "-")} mg/kg</span>` : null,
      ].filter(Boolean).join("");
      return `<div class="soil-depth-row">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;">
          <span><strong>Depth ${escapeHtml(Number(d) * 10)} cm</strong></span>
          <div class="soil-meta-chips tabular-nums">${extras}</div>
        </div>
        <div class="soil-bar-track"><div class="soil-bar-fill" style="width:${pct}%"></div></div>
      </div>`;
    }).join("")}</div>`;
  }

  function renderSoilNpkChart(canvas, tooltip, readings) {
    if (!canvas) return;
    const theme = getThemePalette(canvas);
    const { ctx, w, h } = setupCanvas(canvas);
    ctx.clearRect(0, 0, w, h);

    const byDepth = { 1: {}, 2: {}, 3: {} };
    (readings || []).forEach((r) => {
      if (r.depth_level && byDepth[r.depth_level]) {
        byDepth[r.depth_level][r.metric] = Number(r.value ?? 0);
      }
    });
    const depths = [1, 2, 3].filter((d) => Object.keys(byDepth[d]).length > 0);
    if (!depths.length) {
      ctx.fillStyle = theme.muted;
      ctx.font = "13px system-ui";
      ctx.fillText("No multi-depth soil N-P-K readings synced yet", 24, 42);
      bindPointerTooltip(canvas, tooltip, null);
      return;
    }

    const metrics = [
      { key: "nitrogen", label: "N (Nitrogen)", color: "#38bdf8" },
      { key: "phosphorus", label: "P (Phosphorus)", color: "#22c55e" },
      { key: "potassium", label: "K (Potassium)", color: "#f59e0b" },
    ];
    let maxVal = 100;
    depths.forEach((d) => metrics.forEach((m) => { maxVal = Math.max(maxVal, byDepth[d][m.key] || 0); }));
    maxVal *= 1.15;

    const padL = 48, padR = 24, padT = 32, padB = 30;
    const cw = w - padL - padR, ch = h - padT - padB;
    const groupW = cw / depths.length;
    const barW = Math.min(44, (groupW - 36) / metrics.length);

    ctx.strokeStyle = theme.grid;
    for (let g = 0; g <= 4; g++) {
      const y = padT + (g / 4) * ch;
      ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(w - padR, y); ctx.stroke();
      ctx.fillStyle = theme.muted; ctx.font = "11px system-ui";
      ctx.fillText(`${Math.round(maxVal * (1 - g / 4))}`, 6, y + 4);
    }

    const hitBoxes = [];
    depths.forEach((d, gi) => {
      const gx = padL + gi * groupW + (groupW - barW * metrics.length - 12) / 2;
      metrics.forEach((m, mi) => {
        const val = byDepth[d][m.key] || 0;
        const bh = (val / maxVal) * ch;
        const x = gx + mi * (barW + 6);
        const y = padT + ch - bh;
        ctx.fillStyle = m.color;
        ctx.fillRect(x, y, barW, bh);
        ctx.fillStyle = theme.text; ctx.font = "10px system-ui";
        ctx.fillText(`${Math.round(val)}`, x + 4, Math.max(padT + 10, y - 4));
        hitBoxes.push({ x, y, w: barW, h: bh, depth: d * 10, label: m.label, val });
      });
      ctx.fillStyle = theme.textSoft; ctx.font = "12px system-ui";
      ctx.fillText(`Depth ${d * 10} cm`, padL + gi * groupW + groupW / 2 - 34, h - 8);
    });

    metrics.forEach((m, i) => {
      ctx.fillStyle = m.color;
      ctx.fillRect(padL + i * 130, 8, 10, 10);
      ctx.fillStyle = theme.textSoft; ctx.font = "11px system-ui";
      ctx.fillText(m.label + " mg/kg", padL + i * 130 + 14, 17);
    });

    bindPointerTooltip(canvas, tooltip, ({ rect, mx, my }) => {
      const hit = hitBoxes.find((b) => mx >= b.x && mx <= b.x + b.w && my >= b.y && my <= b.y + b.h);
      if (!hit) { tooltip.style.display = "none"; return; }
      tooltip.innerHTML = `<strong>${escapeHtml(hit.depth)} cm</strong> · ${escapeHtml(hit.label)}: <b>${escapeHtml(hit.val)} mg/kg</b>`;
      positionTooltip(canvas, tooltip, rect, mx, my, 175, 34);
    });
  }

  /* --- Interactive Time-Series Zoom, Time-Range & Dynamic Min/Avg/Max Engine --- */

  function parsePointTs(pt) {
    if (!pt) return NaN;
    if (pt.ts != null && pt.ts !== "") {
      if (typeof pt.ts === "number" && isFinite(pt.ts)) {
        return pt.ts < 1e12 ? pt.ts * 1000 : pt.ts;
      }
      const str = String(pt.ts).trim();
      if (/^\d+(\.\d+)?$/.test(str)) {
        const num = Number(str);
        return num < 1e12 ? num * 1000 : num;
      }
      const parsed = Date.parse(str);
      if (isFinite(parsed)) return parsed;
    }
    if (pt.t != null && pt.t !== "") {
      if (typeof pt.t === "number" && isFinite(pt.t)) {
        return pt.t < 1e12 ? pt.t * 1000 : pt.t;
      }
      const tStr = String(pt.t).trim();
      const direct = Date.parse(tStr);
      if (isFinite(direct)) return direct;
      const hms = tStr.match(/(\d{1,2}):(\d{2})(?::(\d{2}))?/);
      if (hms) {
        const d = new Date();
        d.setHours(Number(hms[1]), Number(hms[2]), Number(hms[3] || 0), 0);
        return d.getTime();
      }
    }
    return NaN;
  }

  function computeRangeRatios(seriesList, rangeKey) {
    if (rangeKey === "all" || !seriesList.length) return { startRatio: 0, endRatio: 1 };
    const primary = seriesList[0].points || [];
    const n = primary.length;
    if (n <= 2) return { startRatio: 0, endRatio: 1 };

    const durationMs = RANGE_MS[rangeKey];
    const fallbackFrac = RANGE_FALLBACK_FRAC[rangeKey] ?? 1.0;
    const timestamps = primary.map(parsePointTs);
    const validTs = timestamps.filter((v) => isFinite(v));

    if (durationMs && validTs.length >= 2) {
      const minTs = Math.min(...validTs);
      const maxTs = Math.max(...validTs);
      const totalSpanMs = maxTs - minTs;
      // Only use real timestamp filtering when the recorded data actually spans >= 1 hour
      // so short live SSE buffers still yield distinct zoom slices per button.
      if (totalSpanMs >= RANGE_MS["1h"]) {
        if (totalSpanMs <= durationMs) {
          return { startRatio: 0, endRatio: 1 };
        }
        const cutoff = maxTs - durationMs;
        let firstIdx = timestamps.findIndex((ts) => isFinite(ts) && ts >= cutoff);
        if (firstIdx < 0) firstIdx = 0;
        firstIdx = Math.min(n - 2, firstIdx);
        return {
          startRatio: clamp(firstIdx / (n - 1), 0, 1),
          endRatio: 1,
        };
      }
    }

    const keepCount = Math.min(n, Math.max(2, Math.round(n * fallbackFrac)));
    const startIdx = Math.max(0, n - keepCount);
    return {
      startRatio: clamp(startIdx / (n - 1), 0, 1),
      endRatio: 1,
    };
  }

  function getMinSpan(maxLen) {
    if (maxLen <= 2) return 1;
    return clamp(1.5 / (maxLen - 1), 0.02, 1);
  }

  function parseVnDateStart(ymd) {
    const s = String(ymd || "").trim();
    if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return NaN;
    return Date.parse(`${s}T00:00:00+07:00`);
  }

  function parseVnDateEnd(ymd) {
    const s = String(ymd || "").trim();
    if (!/^\d{4}-\d{2}-\d{2}$/.test(s)) return NaN;
    return Date.parse(`${s}T23:59:59.999+07:00`);
  }

  function filterSeriesByDateRange(seriesList, dateStart, dateEnd) {
    const startMs = parseVnDateStart(dateStart);
    const endMs = parseVnDateEnd(dateEnd);
    const hasStart = isFinite(startMs);
    const hasEnd = isFinite(endMs);
    if (!hasStart && !hasEnd) {
      return { filteredSeries: seriesList, dateFilterActive: false };
    }
    let minBound = hasStart ? startMs : -Infinity;
    let maxBound = hasEnd ? endMs : Infinity;
    if (minBound > maxBound) {
      const tmp = minBound;
      minBound = maxBound;
      maxBound = tmp;
    }
    const filteredSeries = seriesList
      .map((s) => ({
        ...s,
        points: (s.points || []).filter((p) => {
          const ts = parsePointTs(p);
          return isFinite(ts) && ts >= minBound && ts <= maxBound;
        }),
      }))
      .filter((s) => s.points.length > 0);
    return { filteredSeries, dateFilterActive: true };
  }

  function hasExternalStatsContainer(canvas, opts) {
    if (opts && opts.isLightbox) return false;
    const compCard = canvas.closest(".component-chart-card");
    if (compCard && compCard.querySelector(".component-chart-stats")) return true;
    const card = canvas.closest(".card");
    if (card && card.querySelector("#apiModuleMetricStats, #standaloneMetricStats")) return true;
    return false;
  }

  function ensureLightboxModal() {
    if (lightboxState && lightboxState.backdrop && lightboxState.backdrop.isConnected) {
      return lightboxState;
    }
    const backdrop = document.createElement("div");
    backdrop.className = "erp-chart-lightbox";
    backdrop.setAttribute("role", "dialog");
    backdrop.setAttribute("aria-modal", "true");
    backdrop.setAttribute("aria-labelledby", "erpChartLightboxTitle");
    backdrop.hidden = true;

    const dialog = document.createElement("div");
    dialog.className = "erp-chart-lightbox-dialog";

    const head = document.createElement("div");
    head.className = "erp-chart-lightbox-head";

    const titleWrap = document.createElement("div");
    titleWrap.className = "erp-chart-lightbox-titles";
    const titleEl = document.createElement("h3");
    titleEl.id = "erpChartLightboxTitle";
    titleEl.className = "erp-chart-lightbox-title";
    const subEl = document.createElement("div");
    subEl.className = "erp-chart-lightbox-sub kpi-sub";
    titleWrap.append(titleEl, subEl);

    const closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "erp-chart-lightbox-close";
    closeBtn.setAttribute("aria-label", "Đóng biểu đồ phóng to");
    closeBtn.textContent = "×";

    head.append(titleWrap, closeBtn);

    const body = document.createElement("div");
    body.className = "erp-chart-lightbox-body chart-wrap";

    const lbCanvas = document.createElement("canvas");
    lbCanvas.id = "erpChartLightboxCanvas";
    lbCanvas.className = "erp-canvas erp-chart-lightbox-canvas";

    const lbTooltip = document.createElement("div");
    lbTooltip.id = "erpChartLightboxTooltip";
    lbTooltip.className = "chart-tooltip";

    body.append(lbCanvas, lbTooltip);
    dialog.append(head, body);
    backdrop.appendChild(dialog);
    document.body.appendChild(backdrop);

    const closeModal = () => {
      if (backdrop.hidden) return;
      backdrop.hidden = true;
      backdrop.classList.remove("is-open");
      document.body.style.overflow = lightboxState.prevOverflow || "";
      if (lightboxState.sourceState && lightboxState.sourceCanvas && lightboxState.sourceCanvas.isConnected) {
        const lbSt = realtimeStateMap.get(lbCanvas);
        if (lbSt) {
          lightboxState.sourceState.startRatio = lbSt.startRatio;
          lightboxState.sourceState.endRatio = lbSt.endRatio;
          lightboxState.sourceState.rangeKey = lbSt.rangeKey;
          lightboxState.sourceState.dateStart = lbSt.dateStart;
          lightboxState.sourceState.dateEnd = lbSt.dateEnd;
          lightboxState.sourceState.showMarkers = lbSt.showMarkers;
          persistState(lightboxState.sourceState);
          drawRealtimeCanvas(lightboxState.sourceCanvas, lightboxState.sourceState);
        }
      }
      if (lightboxState.lastFocus && typeof lightboxState.lastFocus.focus === "function") {
        lightboxState.lastFocus.focus();
      }
      lightboxState.sourceCanvas = null;
      lightboxState.sourceState = null;
    };

    closeBtn.addEventListener("click", closeModal);
    backdrop.addEventListener("click", (ev) => {
      if (ev.target === backdrop) closeModal();
    });
    document.addEventListener("keydown", (ev) => {
      if (ev.key === "Escape" && !backdrop.hidden) closeModal();
    });
    window.addEventListener("resize", () => {
      if (!backdrop.hidden) {
        const lbSt = realtimeStateMap.get(lbCanvas);
        if (lbSt) drawRealtimeCanvas(lbCanvas, lbSt);
      }
    });

    lightboxState = {
      backdrop,
      titleEl,
      subEl,
      closeBtn,
      canvas: lbCanvas,
      tooltip: lbTooltip,
      close: closeModal,
      lastFocus: null,
      prevOverflow: "",
      sourceCanvas: null,
      sourceState: null,
    };
    return lightboxState;
  }

  function openLightbox(sourceCanvas, sourceState) {
    const lb = ensureLightboxModal();
    lb.lastFocus = document.activeElement;
    lb.prevOverflow = document.body.style.overflow || "";
    lb.sourceCanvas = sourceCanvas;
    lb.sourceState = sourceState;

    const compCard = sourceCanvas.closest(".component-chart-card");
    const headerTitle = compCard?.querySelector(".component-chart-head strong, .component-chart-head [style*='font-weight:600']");
    const titleText = sourceState.opts?.title || headerTitle?.textContent?.trim() || "Biểu đồ chi tiết";
    const subText = sourceState.opts?.subtitle || "";
    lb.titleEl.textContent = titleText;
    lb.subEl.textContent = subText;
    lb.subEl.style.display = subText ? "" : "none";

    lb.backdrop.hidden = false;
    lb.backdrop.classList.add("is-open");
    document.body.style.overflow = "hidden";

    const isDesktop = window.innerWidth > 768;
    const lbHeight = isDesktop
      ? Math.min(620, Math.max(420, Math.round(window.innerHeight * 0.68)))
      : Math.min(400, Math.max(260, Math.round(window.innerHeight * 0.48)));
    lb.canvas.style.height = `${lbHeight}px`;

    const lbOpts = {
      ...sourceState.opts,
      height: lbHeight,
      isLightbox: true,
      onWindowStats: null,
      stateKey: `${sourceState.stateKey || "chart"}::lightbox`,
    };
    renderRealtimeSeries(lb.canvas, lb.tooltip, lbOpts);
    const lbSt = realtimeStateMap.get(lb.canvas);
    if (lbSt) {
      lbSt.startRatio = sourceState.startRatio;
      lbSt.endRatio = sourceState.endRatio;
      lbSt.rangeKey = sourceState.rangeKey;
      lbSt.dateStart = sourceState.dateStart || "";
      lbSt.dateEnd = sourceState.dateEnd || "";
      lbSt.showMarkers = sourceState.showMarkers;
      drawRealtimeCanvas(lb.canvas, lbSt);
    }
    lb.closeBtn.focus();
  }

  function persistState(state) {
    if (!state || !state.stateKey) return;
    persistedViewMap.set(state.stateKey, {
      startRatio: state.startRatio,
      endRatio: state.endRatio,
      rangeKey: state.rangeKey,
      dateStart: state.dateStart || "",
      dateEnd: state.dateEnd || "",
      showMarkers: state.showMarkers,
    });
  }

  function getOrCreateState(canvas, opts) {
    const stateKey = opts.stateKey || (canvas.id ? `id:${canvas.id}` : "");
    let state = realtimeStateMap.get(canvas);
    if (!state) {
      const saved = stateKey ? persistedViewMap.get(stateKey) : null;
      state = {
        stateKey,
        startRatio: saved ? saved.startRatio : 0,
        endRatio: saved ? saved.endRatio : 1,
        rangeKey: saved ? saved.rangeKey : "all",
        dateStart: saved ? (saved.dateStart || "") : "",
        dateEnd: saved ? (saved.dateEnd || "") : "",
        lastExternalDate: "",
        showMarkers: saved ? saved.showMarkers : true,
        opts,
        tooltip: null,
        controlsEl: null,
        windowEl: null,
        geometry: null,
        columns: [],
        maxLen: 0,
        isPanning: false,
        dragStartX: 0,
        dragStartStart: 0,
        dragStartEnd: 1,
        pointerId: null,
        boundCanvasEvents: false,
      };
      realtimeStateMap.set(canvas, state);
    } else {
      if (stateKey && stateKey !== state.stateKey) {
        state.stateKey = stateKey;
        const saved = persistedViewMap.get(stateKey);
        if (saved) {
          state.startRatio = saved.startRatio;
          state.endRatio = saved.endRatio;
          state.rangeKey = saved.rangeKey;
          state.dateStart = saved.dateStart || "";
          state.dateEnd = saved.dateEnd || "";
          state.showMarkers = saved.showMarkers;
        } else {
          state.dateStart = "";
          state.dateEnd = "";
        }
        state.lastExternalDate = "";
      }
      state.opts = opts;
    }
    return state;
  }

  function drawRoundedPill(ctx, x, y, w, h, r, bg, border) {
    const rad = Math.min(r, w / 2, h / 2);
    ctx.beginPath();
    ctx.moveTo(x + rad, y);
    ctx.lineTo(x + w - rad, y);
    ctx.quadraticCurveTo(x + w, y, x + w, y + rad);
    ctx.lineTo(x + w, y + h - rad);
    ctx.quadraticCurveTo(x + w, y + h, x + w - rad, y + h);
    ctx.lineTo(x + rad, y + h);
    ctx.quadraticCurveTo(x, y + h, x, y + h - rad);
    ctx.lineTo(x, y + rad);
    ctx.quadraticCurveTo(x, y, x + rad, y);
    ctx.closePath();
    if (bg) {
      ctx.fillStyle = bg;
      ctx.fill();
    }
    if (border) {
      ctx.strokeStyle = border;
      ctx.lineWidth = 1;
      ctx.stroke();
    }
  }

  function rectsOverlap(a, b) {
    return !(a.x + a.w + 4 < b.x || b.x + b.w + 4 < a.x || a.y + a.h + 2 < b.y || b.y + b.h + 2 < a.y);
  }

  function buildControlsDom(canvas, state) {
    const wrap = canvas.closest(".chart-wrap") || canvas.parentElement;
    if (!wrap) return;

    if (state.controlsEl && state.controlsEl.isConnected && state.windowEl && state.windowEl.isConnected) {
      return;
    }

    // Remove stale sibling controls from any replaced canvas inside the same wrap
    wrap.querySelectorAll(":scope > .erp-chart-controls, :scope > .erp-chart-window").forEach((el) => {
      if (el !== state.controlsEl && el !== state.windowEl) el.remove();
    });

    const controlsEl = document.createElement("div");
    controlsEl.className = "erp-chart-controls";

    const rangeGroup = document.createElement("div");
    rangeGroup.className = "erp-chart-group erp-chart-ranges";
    RANGE_BUTTONS.forEach((rb) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "erp-chart-btn";
      btn.dataset.range = rb.key;
      btn.title = rb.title;
      btn.textContent = rb.label;
      btn.addEventListener("click", () => {
        const seriesList = Array.isArray(state.opts?.series)
          ? state.opts.series.filter((s) => Array.isArray(s.points) && s.points.length > 0)
          : [];
        state.dateStart = "";
        state.dateEnd = "";
        const { startRatio, endRatio } = computeRangeRatios(seriesList, rb.key);
        state.rangeKey = rb.key;
        state.startRatio = startRatio;
        state.endRatio = endRatio;
        persistState(state);
        drawRealtimeCanvas(canvas, state);
      });
      rangeGroup.appendChild(btn);
    });

    const dateGroup = document.createElement("div");
    dateGroup.className = "erp-chart-group erp-chart-daterange";

    const startInput = document.createElement("input");
    startInput.type = "date";
    startInput.className = "erp-chart-date";
    startInput.setAttribute("data-date-start", "");
    startInput.setAttribute("aria-label", "Từ ngày");
    startInput.title = "Từ ngày (UTC+7)";

    const sepSpan = document.createElement("span");
    sepSpan.className = "erp-chart-daterange-sep";
    sepSpan.setAttribute("aria-hidden", "true");
    sepSpan.textContent = "→";

    const endInput = document.createElement("input");
    endInput.type = "date";
    endInput.className = "erp-chart-date";
    endInput.setAttribute("data-date-end", "");
    endInput.setAttribute("aria-label", "Đến ngày");
    endInput.title = "Đến ngày (UTC+7)";

    const clearDateBtn = document.createElement("button");
    clearDateBtn.type = "button";
    clearDateBtn.className = "erp-chart-btn erp-chart-date-clear";
    clearDateBtn.dataset.action = "clear-dates";
    clearDateBtn.title = "Xóa khoảng ngày";
    clearDateBtn.setAttribute("aria-label", "Xóa khoảng ngày");
    clearDateBtn.textContent = "×";
    clearDateBtn.hidden = true;

    const onDateChange = () => {
      state.dateStart = startInput.value || "";
      state.dateEnd = endInput.value || "";
      state.rangeKey = (state.dateStart || state.dateEnd) ? "daterange" : "all";
      state.startRatio = 0;
      state.endRatio = 1;
      persistState(state);
      drawRealtimeCanvas(canvas, state);
    };
    startInput.addEventListener("change", onDateChange);
    endInput.addEventListener("change", onDateChange);
    clearDateBtn.addEventListener("click", () => {
      state.dateStart = "";
      state.dateEnd = "";
      state.rangeKey = "all";
      state.startRatio = 0;
      state.endRatio = 1;
      startInput.value = "";
      endInput.value = "";
      persistState(state);
      drawRealtimeCanvas(canvas, state);
    });
    dateGroup.append(startInput, sepSpan, endInput, clearDateBtn);

    const zoomGroup = document.createElement("div");
    zoomGroup.className = "erp-chart-group erp-chart-zoom";

    const mkActionBtn = (action, text, title, extraClass = "") => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `erp-chart-btn${extraClass ? ` ${extraClass}` : ""}`;
      btn.dataset.action = action;
      btn.title = title;
      btn.setAttribute("aria-label", title);
      btn.textContent = text;
      return btn;
    };

    const zoomInBtn = mkActionBtn("zoom-in", "+", "Zoom In");
    const zoomOutBtn = mkActionBtn("zoom-out", "−", "Zoom Out");
    const resetBtn = mkActionBtn("reset", "100%", "Reset Zoom");
    const markerBtn = mkActionBtn("toggle-markers", "Min/Avg/Max", "Toggle Min/Avg/Max overlays", "is-marker-toggle");

    zoomInBtn.addEventListener("click", () => {
      applyZoomFactor(canvas, state, 0.7, 0.5);
    });
    zoomOutBtn.addEventListener("click", () => {
      applyZoomFactor(canvas, state, 1 / 0.7, 0.5);
    });
    resetBtn.addEventListener("click", () => {
      state.startRatio = 0;
      state.endRatio = 1;
      state.rangeKey = "all";
      state.dateStart = "";
      state.dateEnd = "";
      persistState(state);
      drawRealtimeCanvas(canvas, state);
    });
    markerBtn.addEventListener("click", () => {
      state.showMarkers = !state.showMarkers;
      persistState(state);
      drawRealtimeCanvas(canvas, state);
    });

    zoomGroup.append(zoomInBtn, zoomOutBtn, resetBtn, markerBtn);
    if (!state.opts?.isLightbox) {
      const expandBtn = mkActionBtn("expand", "⛶ Phóng to", "Phóng to biểu đồ", "is-expand-btn");
      expandBtn.addEventListener("click", () => openLightbox(canvas, state));
      zoomGroup.appendChild(expandBtn);
    }

    const statsEl = document.createElement("div");
    statsEl.className = "erp-chart-stats";
    statsEl.innerHTML =
      `<span class="erp-chart-stat erp-chart-stat-min">Min <strong data-stat="min">-</strong></span>` +
      `<span class="erp-chart-stat erp-chart-stat-avg">Avg <strong data-stat="avg">-</strong></span>` +
      `<span class="erp-chart-stat erp-chart-stat-max">Max <strong data-stat="max">-</strong></span>` +
      `<span class="erp-chart-stat erp-chart-stat-pts"><strong data-stat="pts">0/0</strong> pts</span>`;

    const hideDupStats = hasExternalStatsContainer(canvas, state.opts);
    statsEl.hidden = hideDupStats;
    if (hideDupStats) statsEl.style.display = "none";

    controlsEl.append(rangeGroup, dateGroup, zoomGroup, statsEl);

    const windowEl = document.createElement("div");
    windowEl.className = "erp-chart-window";
    const scrubber = document.createElement("input");
    scrubber.type = "range";
    scrubber.className = "erp-chart-scrubber";
    scrubber.min = "0";
    scrubber.max = "1000";
    scrubber.step = "1";
    scrubber.value = "0";
    scrubber.setAttribute("aria-label", "Pan zoomed time window");
    scrubber.addEventListener("input", () => {
      const span = state.endRatio - state.startRatio;
      if (span >= 0.999) return;
      const frac = Number(scrubber.value) / 1000;
      const newStart = clamp(frac * (1 - span), 0, 1 - span);
      state.startRatio = newStart;
      state.endRatio = newStart + span;
      state.rangeKey = "custom";
      persistState(state);
      drawRealtimeCanvas(canvas, state);
    });

    const metaEl = document.createElement("div");
    metaEl.className = "erp-chart-window-meta";
    metaEl.innerHTML =
      `<span data-window="range">-</span>` +
      `<span class="erp-chart-window-badge" data-window="pct">100%</span>`;

    windowEl.append(scrubber, metaEl);

    wrap.insertBefore(controlsEl, canvas);
    canvas.insertAdjacentElement("afterend", windowEl);

    state.controlsEl = controlsEl;
    state.windowEl = windowEl;
  }

  function applyZoomFactor(canvas, state, factor, anchorNorm = 0.5) {
    const minSpan = getMinSpan(state.maxLen || 2);
    const curSpan = clamp(state.endRatio - state.startRatio, minSpan, 1);
    const nextSpan = clamp(curSpan * factor, minSpan, 1);
    if (nextSpan >= 0.999) {
      state.startRatio = 0;
      state.endRatio = 1;
      state.rangeKey = "all";
    } else {
      const anchorVal = state.startRatio + clamp(anchorNorm, 0, 1) * curSpan;
      let nextStart = anchorVal - clamp(anchorNorm, 0, 1) * nextSpan;
      nextStart = clamp(nextStart, 0, 1 - nextSpan);
      state.startRatio = nextStart;
      state.endRatio = nextStart + nextSpan;
      state.rangeKey = "custom";
    }
    persistState(state);
    drawRealtimeCanvas(canvas, state);
  }

  function bindCanvasInteractions(canvas, state) {
    if (state.boundCanvasEvents) return;
    state.boundCanvasEvents = true;

    const showHoverTooltip = (clientX, clientY) => {
      const tooltip = state.tooltip;
      if (!tooltip || !state.columns.length || state.isPanning) return;
      const pal = getThemePalette(canvas);
      const rect = canvas.getBoundingClientRect();
      const mx = clientX - rect.left;
      const my = clientY - rect.top;
      let nearest = state.columns[0];
      let bestDist = Infinity;
      state.columns.forEach((col) => {
        const d = Math.abs(mx - col.x);
        if (d < bestDist) {
          bestDist = d;
          nearest = col;
        }
      });
      if (!nearest) return;
      if (state.hoverColumn !== nearest) {
        state.hoverColumn = nearest;
        drawRealtimeCanvas(canvas, state, performance.now());
      }
      tooltip.innerHTML =
        `<div style="font-weight:700;margin-bottom:4px;">${escapeHtml(nearest.time)}</div>` +
        nearest.items
          .map((it) => {
            const col = safeColor(it.color, "#38bdf8");
            if (it.windDirDeg != null && isFinite(it.windDirDeg)) {
              const info = window.ERPIcons && window.ERPIcons.windDirectionInfo
                ? window.ERPIcons.windDirectionInfo(it.windDirDeg)
                : { deg: Math.round(((it.windDirDeg % 360) + 360) % 360), cardinal: "-", shortVi: "-", labelVi: "Không rõ" };
              let html = `<div style="display:flex;justify-content:space-between;gap:12px;"><span style="color:${col}">● Hướng gió</span><b class="tabular-nums">${info.deg}° · ${escapeHtml(info.labelVi)}</b></div>`;
              if (it.windSpeed != null && isFinite(it.windSpeed)) {
                html += `<div style="display:flex;justify-content:space-between;gap:12px;"><span style="color:${pal.accent}">● Tốc độ gió</span><b class="tabular-nums">${it.windSpeed.toFixed(1)} km/h</b></div>`;
              }
              return html;
            }
            const valText = isFinite(it.val) ? it.val.toFixed(2) : "-";
            return `<div style="display:flex;justify-content:space-between;gap:12px;"><span style="color:${col}">● ${escapeHtml(it.label)}</span><b class="tabular-nums">${escapeHtml(valText)} ${escapeHtml(it.unit)}</b></div>`;
          })
          .join("");
      positionTooltip(canvas, tooltip, rect, mx, my, 208, 44);
    };

    const clearHoverTooltip = () => {
      if (state.tooltip) state.tooltip.style.display = "none";
      if (state.hoverColumn) {
        state.hoverColumn = null;
        drawRealtimeCanvas(canvas, state, performance.now());
      }
    };

    canvas.addEventListener("pointerdown", (ev) => {
      const span = state.endRatio - state.startRatio;
      if (span >= 0.999 || !state.geometry) return;
      if (ev.pointerType === "mouse" && ev.button !== 0) return;
      if (ev.pointerType === "touch") return;
      state.isPanning = true;
      state.dragStartX = ev.clientX;
      state.dragStartStart = state.startRatio;
      state.dragStartEnd = state.endRatio;
      state.pointerId = ev.pointerId;
      canvas.classList.add("is-panning");
      clearHoverTooltip();
      try { canvas.setPointerCapture(ev.pointerId); } catch (_) {}
    });

    canvas.addEventListener("pointermove", (ev) => {
      if (ev.pointerType === "touch") return;
      if (state.isPanning && state.geometry) {
        const cw = Math.max(40, state.geometry.cw);
        const span = state.dragStartEnd - state.dragStartStart;
        const dx = ev.clientX - state.dragStartX;
        const deltaRatio = -(dx / cw) * span;
        const nextStart = clamp(state.dragStartStart + deltaRatio, 0, 1 - span);
        state.startRatio = nextStart;
        state.endRatio = nextStart + span;
        state.rangeKey = "custom";
        persistState(state);
        drawRealtimeCanvas(canvas, state);
        return;
      }
      showHoverTooltip(ev.clientX, ev.clientY);
    });

    canvas.addEventListener("mousemove", (ev) => {
      if (!state.isPanning) showHoverTooltip(ev.clientX, ev.clientY);
    });

    const endPan = (ev) => {
      if (!state.isPanning) return;
      state.isPanning = false;
      canvas.classList.remove("is-panning");
      if (state.pointerId != null) {
        try { canvas.releasePointerCapture(state.pointerId); } catch (_) {}
        state.pointerId = null;
      }
      if (ev && ev.type === "pointerup" && ev.pointerType !== "touch") {
        showHoverTooltip(ev.clientX, ev.clientY);
      }
    };

    canvas.addEventListener("pointerup", endPan);
    canvas.addEventListener("pointercancel", endPan);
    canvas.addEventListener("pointerleave", () => {
      if (!state.isPanning) clearHoverTooltip();
    });
    canvas.addEventListener("mouseleave", () => {
      if (!state.isPanning) clearHoverTooltip();
    });

    const cancelTouchHold = () => {
      if (state.touchHoldTimer) {
        clearTimeout(state.touchHoldTimer);
        state.touchHoldTimer = 0;
      }
    };

    const getTouchDist = (t1, t2) => Math.hypot(t2.clientX - t1.clientX, t2.clientY - t1.clientY);

    canvas.addEventListener(
      "touchstart",
      (ev) => {
        if (!ev.touches || !ev.touches.length) return;
        if (ev.touches.length === 2) {
          cancelTouchHold();
          state.isTouchScrubbing = false;
          state.isPanning = false;
          state.pinchDist = getTouchDist(ev.touches[0], ev.touches[1]);
          clearHoverTooltip();
          if (ev.cancelable) ev.preventDefault();
          return;
        }
        if (ev.touches.length === 1) {
          const t = ev.touches[0];
          state.pinchDist = 0;
          state.touchStartX = t.clientX;
          state.touchStartY = t.clientY;
          state.dragStartX = t.clientX;
          state.dragStartStart = state.startRatio;
          state.dragStartEnd = state.endRatio;
          state.isTouchScrubbing = false;
          cancelTouchHold();
          state.touchHoldTimer = setTimeout(() => {
            state.touchHoldTimer = 0;
            state.isTouchScrubbing = true;
            showHoverTooltip(t.clientX, t.clientY);
          }, 160);
        }
      },
      { passive: false }
    );

    canvas.addEventListener(
      "touchmove",
      (ev) => {
        if (!ev.touches || !ev.touches.length) return;
        if (ev.touches.length === 2) {
          cancelTouchHold();
          const dist = getTouchDist(ev.touches[0], ev.touches[1]);
          if (state.pinchDist > 10 && dist > 10 && state.geometry) {
            const rect = canvas.getBoundingClientRect();
            const midX = (ev.touches[0].clientX + ev.touches[1].clientX) / 2 - rect.left;
            const anchor = clamp((midX - state.geometry.padL) / Math.max(1, state.geometry.cw), 0, 1);
            const factor = state.pinchDist / dist;
            state.pinchDist = dist;
            applyZoomFactor(canvas, state, factor, anchor);
          } else {
            state.pinchDist = dist;
          }
          if (ev.cancelable) ev.preventDefault();
          return;
        }
        if (ev.touches.length === 1) {
          const t = ev.touches[0];
          const dx = t.clientX - state.touchStartX;
          const dy = t.clientY - state.touchStartY;
          const span = state.endRatio - state.startRatio;
          if (state.isTouchScrubbing) {
            if (ev.cancelable) ev.preventDefault();
            showHoverTooltip(t.clientX, t.clientY);
            return;
          }
          if (span < 0.999 && state.geometry && Math.abs(dx) > 8 && Math.abs(dx) > Math.abs(dy)) {
            cancelTouchHold();
            state.isPanning = true;
            const cw = Math.max(40, state.geometry.cw);
            const dragDx = t.clientX - state.dragStartX;
            const nextStart = clamp(state.dragStartStart - (dragDx / cw) * span, 0, 1 - span);
            state.startRatio = nextStart;
            state.endRatio = nextStart + span;
            state.rangeKey = "custom";
            persistState(state);
            drawRealtimeCanvas(canvas, state);
            if (ev.cancelable) ev.preventDefault();
            return;
          }
          if (Math.abs(dx) > Math.abs(dy) && Math.abs(dx) > 6) {
            cancelTouchHold();
            state.isTouchScrubbing = true;
            if (ev.cancelable) ev.preventDefault();
            showHoverTooltip(t.clientX, t.clientY);
          } else if (Math.abs(dy) > 12) {
            cancelTouchHold();
          }
        }
      },
      { passive: false }
    );

    const endTouch = () => {
      cancelTouchHold();
      state.pinchDist = 0;
      state.isTouchScrubbing = false;
      state.isPanning = false;
      clearHoverTooltip();
    };
    canvas.addEventListener("touchend", endTouch);
    canvas.addEventListener("touchcancel", endTouch);

    canvas.addEventListener(
      "wheel",
      (ev) => {
        if (!state.geometry || !state.maxLen || state.maxLen < 2) return;
        const rect = canvas.getBoundingClientRect();
        const mx = ev.clientX - rect.left;
        const my = ev.clientY - rect.top;
        const { padL, padT, cw, ch } = state.geometry;
        if (mx < padL || mx > padL + cw || my < padT || my > padT + ch) return;

        const span = state.endRatio - state.startRatio;
        const isHoriz = Math.abs(ev.deltaX) > Math.abs(ev.deltaY);
        if (isHoriz && span < 0.999) {
          ev.preventDefault();
          const step = (ev.deltaX / Math.max(60, cw)) * span;
          const nextStart = clamp(state.startRatio + step, 0, 1 - span);
          state.startRatio = nextStart;
          state.endRatio = nextStart + span;
          state.rangeKey = "custom";
          persistState(state);
          drawRealtimeCanvas(canvas, state);
          return;
        }

        if (ev.deltaY === 0) return;
        const zoomingIn = ev.deltaY < 0;
        if (!zoomingIn && span >= 0.999) {
          // Allow natural page scrolling when already at 100%
          return;
        }
        ev.preventDefault();
        const anchor = clamp((mx - padL) / Math.max(1, cw), 0, 1);
        const factor = zoomingIn ? 0.82 : 1 / 0.82;
        applyZoomFactor(canvas, state, factor, anchor);
      },
      { passive: false }
    );
  }

  function updateInteractiveChrome(canvas, state, stats, unitStr, startLabel, endLabel) {
    const span = clamp(state.endRatio - state.startRatio, 0, 1);
    const isZoomed = span < 0.999;
    const minSpan = getMinSpan(state.maxLen || 2);
    canvas.classList.toggle("is-zoomed", isZoomed);

    if (state.controlsEl) {
      const hasRawSeries = Boolean(stats.hasRawSeries || stats.total > 0 || state.dateStart || state.dateEnd);
      state.controlsEl.style.display = hasRawSeries ? "" : "none";
      state.controlsEl.querySelectorAll("[data-range]").forEach((btn) => {
        btn.classList.toggle("is-active", btn.dataset.range === state.rangeKey);
      });
      const startInput = state.controlsEl.querySelector("[data-date-start]");
      const endInput = state.controlsEl.querySelector("[data-date-end]");
      const clearDateBtn = state.controlsEl.querySelector('[data-action="clear-dates"]');
      if (startInput && document.activeElement !== startInput) startInput.value = state.dateStart || "";
      if (endInput && document.activeElement !== endInput) endInput.value = state.dateEnd || "";
      if (clearDateBtn) clearDateBtn.hidden = !(state.dateStart || state.dateEnd);

      const zoomInBtn = state.controlsEl.querySelector('[data-action="zoom-in"]');
      const zoomOutBtn = state.controlsEl.querySelector('[data-action="zoom-out"]');
      const resetBtn = state.controlsEl.querySelector('[data-action="reset"]');
      const markerBtn = state.controlsEl.querySelector('[data-action="toggle-markers"]');

      if (zoomInBtn) zoomInBtn.disabled = stats.total <= 2 || span <= minSpan + 0.001;
      if (zoomOutBtn) zoomOutBtn.disabled = !isZoomed;
      if (resetBtn) resetBtn.disabled = !isZoomed && !(state.dateStart || state.dateEnd);
      if (markerBtn) {
        markerBtn.classList.toggle("is-active", state.showMarkers);
        markerBtn.setAttribute("aria-pressed", state.showMarkers ? "true" : "false");
      }

      const inlineStats = state.controlsEl.querySelector(".erp-chart-stats");
      if (inlineStats) {
        const hideDup = hasExternalStatsContainer(canvas, state.opts);
        inlineStats.hidden = hideDup;
        inlineStats.style.display = hideDup ? "none" : "";
      }

      const suffix = unitStr ? ` ${unitStr}` : "";
      const minEl = state.controlsEl.querySelector('[data-stat="min"]');
      const avgEl = state.controlsEl.querySelector('[data-stat="avg"]');
      const maxEl = state.controlsEl.querySelector('[data-stat="max"]');
      const ptsEl = state.controlsEl.querySelector('[data-stat="pts"]');
      if (minEl) minEl.textContent = stats.count ? `${formatStatNum(stats.min)}${suffix}` : "-";
      if (avgEl) avgEl.textContent = stats.count ? `${formatStatNum(stats.avg)}${suffix}` : "-";
      if (maxEl) maxEl.textContent = stats.count ? `${formatStatNum(stats.max)}${suffix}` : "-";
      if (ptsEl) ptsEl.textContent = `${stats.visiblePts}/${stats.total}`;
    }

    if (state.windowEl) {
      state.windowEl.style.display = stats.total > 0 ? "" : "none";
      const scrubber = state.windowEl.querySelector(".erp-chart-scrubber");
      const rangeSpan = state.windowEl.querySelector('[data-window="range"]');
      const pctBadge = state.windowEl.querySelector('[data-window="pct"]');
      if (scrubber) {
        scrubber.disabled = !isZoomed;
        scrubber.value = isZoomed
          ? String(Math.round((state.startRatio / Math.max(0.0001, 1 - span)) * 1000))
          : "0";
      }
      if (rangeSpan) {
        rangeSpan.textContent = startLabel && endLabel
          ? (startLabel === endLabel ? startLabel : `${startLabel} → ${endLabel}`)
          : `${stats.visiblePts} pts`;
      }
      if (pctBadge) {
        pctBadge.textContent = `${Math.max(1, Math.round(span * 100))}%`;
      }
    }

    // Keep surrounding .component-chart-card stats synced dynamically on zoom/pan
    const card = canvas.closest(".component-chart-card");
    if (card) {
      const cardStats = card.querySelector(".component-chart-stats");
      if (cardStats) {
        const minStr = stats.count ? formatStatNum(stats.min) : "-";
        const avgStr = stats.count ? formatStatNum(stats.avg) : "-";
        const maxStr = stats.count ? formatStatNum(stats.max) : "-";
        const minStrong = cardStats.querySelector('[data-stat="min"] strong') || cardStats.querySelector('[data-stat="min"]');
        const avgStrong = cardStats.querySelector('[data-stat="avg"] strong') || cardStats.querySelector('[data-stat="avg"]');
        const maxStrong = cardStats.querySelector('[data-stat="max"] strong') || cardStats.querySelector('[data-stat="max"]');
        const countEl = cardStats.querySelector('[data-stat="count"]');
        if (minStrong) minStrong.textContent = minStr;
        if (avgStrong) avgStrong.textContent = avgStr;
        if (maxStrong) maxStrong.textContent = maxStr;
        if (countEl) {
          countEl.textContent = `${stats.seriesCount} series · ${stats.visiblePts}/${stats.total} pts`;
        } else {
          const pills = cardStats.querySelectorAll(".stat-pill strong");
          if (pills.length >= 3) {
            pills[0].textContent = minStr;
            pills[1].textContent = avgStr;
            pills[2].textContent = maxStr;
          }
        }
      }
    }

    if (typeof state.opts?.onWindowStats === "function") {
      state.opts.onWindowStats({
        min: stats.count ? stats.min : null,
        max: stats.count ? stats.max : null,
        avg: stats.count ? stats.avg : null,
        count: stats.visiblePts,
        total: stats.total,
        unit: unitStr || "",
      });
    }
  }

  function drawRealtimeCanvas(canvas, state, frameMs = 0) {
    const nowMs = frameMs || (typeof performance !== "undefined" ? performance.now() : Date.now());
    const opts = state.opts || {};
    const theme = getThemePalette(canvas);
    const rawSeriesList = Array.isArray(opts.series)
      ? opts.series.filter((s) => Array.isArray(s.points) && s.points.length > 0)
      : [];
    const { ctx, w, h } = setupCanvas(canvas, opts.height || 240);
    ctx.clearRect(0, 0, w, h);

    if (!rawSeriesList.length) {
      ctx.fillStyle = theme.muted;
      ctx.font = "13px system-ui";
      ctx.fillText(opts.emptyText || "Waiting for live telemetry points...", 18, Math.max(40, h / 2));
      state.columns = [];
      state.maxLen = 0;
      state.geometry = null;
      if (state.tooltip) state.tooltip.style.display = "none";
      updateInteractiveChrome(
        canvas,
        state,
        { min: 0, max: 0, avg: 0, count: 0, visiblePts: 0, total: 0, seriesCount: 0, hasRawSeries: false },
        opts.unit || "",
        "",
        ""
      );
      return;
    }

    const { filteredSeries: seriesList, dateFilterActive } = filterSeriesByDateRange(
      rawSeriesList,
      state.dateStart,
      state.dateEnd
    );
    if (!seriesList.length) {
      ctx.fillStyle = theme.muted;
      ctx.font = "13px system-ui";
      ctx.fillText(
        dateFilterActive ? "Không có dữ liệu trong khoảng ngày đã chọn" : (opts.emptyText || "Waiting for live telemetry points..."),
        18,
        Math.max(40, h / 2)
      );
      state.columns = [];
      state.maxLen = 0;
      state.geometry = null;
      if (state.tooltip) state.tooltip.style.display = "none";
      updateInteractiveChrome(
        canvas,
        state,
        { min: 0, max: 0, avg: 0, count: 0, visiblePts: 0, total: 0, seriesCount: 0, hasRawSeries: true },
        opts.unit || "",
        state.dateStart || "",
        state.dateEnd || ""
      );
      return;
    }

    const totalLen = seriesList.reduce((acc, s) => Math.max(acc, s.points.length), 0);
    state.maxLen = totalLen;

    // Keep sliding presets ("1h", "6h", "24h", "7d") pinned to latest when at right edge
    if (state.rangeKey === "all") {
      state.startRatio = 0;
      state.endRatio = 1;
    } else if (RANGE_MS[state.rangeKey] && state.endRatio >= 0.995) {
      const next = computeRangeRatios(seriesList, state.rangeKey);
      state.startRatio = next.startRatio;
      state.endRatio = next.endRatio;
    }

    const minSpan = getMinSpan(totalLen);
    let span = clamp(state.endRatio - state.startRatio, minSpan, 1);
    state.startRatio = clamp(state.startRatio, 0, 1 - span);
    state.endRatio = state.startRatio + span;

    // Slice visible points per series
    const slicedSeries = seriesList.map((s) => {
      const len = s.points.length;
      if (len <= 1) return { ...s, visiblePoints: s.points };
      const lastIdx = len - 1;
      let sIdx = Math.floor(state.startRatio * lastIdx);
      let eIdx = Math.ceil(state.endRatio * lastIdx);
      if (eIdx - sIdx < 1) {
        if (sIdx > 0) sIdx -= 1;
        else eIdx = Math.min(lastIdx, sIdx + 1);
      }
      sIdx = clamp(sIdx, 0, lastIdx);
      eIdx = clamp(eIdx, sIdx, lastIdx);
      return { ...s, visiblePoints: decimatePointsForDraw(s.points.slice(sIdx, eIdx + 1), 240) };
    });

    const isWindDir = opts.chartType === "wind_direction";
    const speedLookup = isWindDir && Array.isArray(opts.windSpeedPoints) ? opts.windSpeedPoints : [];
    const matchSpeedForPoint = (pt, idx, total) => {
      if (!speedLookup.length) return null;
      const pTs = parsePointTs(pt);
      if (isFinite(pTs)) {
        let best = null;
        let bestDiff = 2 * 3600 * 1000;
        for (let i = 0; i < speedLookup.length; i++) {
          const sp = speedLookup[i];
          const sTs = parsePointTs(sp);
          if (!isFinite(sTs)) continue;
          const diff = Math.abs(sTs - pTs);
          if (diff < bestDiff) {
            bestDiff = diff;
            best = sp;
          }
        }
        if (best && isFinite(Number(best.v))) return Number(best.v);
      }
      if (speedLookup.length === total && isFinite(Number(speedLookup[idx]?.v))) {
        return Number(speedLookup[idx].v);
      }
      const mappedIdx = Math.round((idx / Math.max(1, total - 1)) * (speedLookup.length - 1));
      const v = Number(speedLookup[mappedIdx]?.v);
      return isFinite(v) ? v : null;
    };
    const windPlotMode = isWindDir && speedLookup.length > 0;
    const rawPrimary = slicedSeries[0].visiblePoints;
    const windJoined = windPlotMode
      ? rawPrimary.map((pt, idx) => ({
          ...pt,
          dirDeg: Number(pt.v),
          windSpeed: matchSpeedForPoint(pt, idx, rawPrimary.length),
        }))
      : [];
    const windHasSpeed = windPlotMode && windJoined.some((p) => p.windSpeed != null && isFinite(p.windSpeed));
    const effectiveSliced = windHasSpeed
      ? [{
          ...slicedSeries[0],
          label: "Tốc độ gió",
          unit: "km/h",
          color: "#38bdf8",
          visiblePoints: windJoined.map((p) => ({
            t: p.t,
            ts: p.ts,
            v: p.windSpeed != null && isFinite(p.windSpeed) ? p.windSpeed : 0,
            dirDeg: p.dirDeg,
            windSpeed: p.windSpeed,
          })),
        }]
      : (isWindDir
          ? [{
              ...slicedSeries[0],
              visiblePoints: rawPrimary.map((p) => ({ ...p, dirDeg: Number(p.v), windSpeed: null })),
            }]
          : slicedSeries);

    const palette = ["#38bdf8", "#22c55e", "#f59e0b", "#a78bfa", "#fb7185", "#14b8a6"];
    let rawMin = Infinity;
    let rawMax = -Infinity;
    let valSum = 0;
    let valCount = 0;
    let visMaxLen = 0;

    effectiveSliced.forEach((s) => {
      visMaxLen = Math.max(visMaxLen, s.visiblePoints.length);
      s.visiblePoints.forEach((pt) => {
        const v = Number(pt.v);
        if (isFinite(v)) {
          rawMin = Math.min(rawMin, v);
          rawMax = Math.max(rawMax, v);
          valSum += v;
          valCount += 1;
        }
      });
    });

    const hasFinite = valCount > 0 && isFinite(rawMin) && isFinite(rawMax);
    const statMin = hasFinite ? rawMin : 0;
    const statMax = hasFinite ? rawMax : 0;
    const statAvg = hasFinite ? valSum / valCount : 0;

    let targetYMin = hasFinite ? rawMin : 0;
    let targetYMax = hasFinite ? rawMax : (isWindDir && !windHasSpeed ? 360 : 100);
    if (isWindDir && !windHasSpeed) {
      targetYMin = 0;
      targetYMax = 360;
    } else if (windHasSpeed) {
      targetYMin = 0;
      targetYMax = Math.max(4, rawMax * 1.25);
    } else if (Math.abs(targetYMax - targetYMin) < 0.001) {
      targetYMin -= 1;
      targetYMax += 1;
    } else {
      const spanPad = (targetYMax - targetYMin) * 0.14;
      targetYMin -= spanPad;
      targetYMax += spanPad;
    }

    // Dynamic Axis Scaling (350ms ease-out normal, 180ms high-freq)
    let yMin = targetYMin;
    let yMax = targetYMax;
    if (!prefersReducedMotion() && hasFinite && !isWindDir) {
      if (!state.axisAnim) {
        state.axisAnim = { fromMin: targetYMin, fromMax: targetYMax, toMin: targetYMin, toMax: targetYMax, startMs: nowMs, endMs: nowMs, curMin: targetYMin, curMax: targetYMax };
      } else if (Math.abs(targetYMin - state.axisAnim.toMin) > 1e-4 || Math.abs(targetYMax - state.axisAnim.toMax) > 1e-4) {
        const dtPrev = nowMs - (state.lastUpdateMs || nowMs);
        const dur = dtPrev > 0 && dtPrev < 2000 ? 180 : 350;
        state.axisAnim = {
          fromMin: state.axisAnim.curMin ?? targetYMin,
          fromMax: state.axisAnim.curMax ?? targetYMax,
          toMin: targetYMin,
          toMax: targetYMax,
          startMs: nowMs,
          endMs: nowMs + dur,
          curMin: state.axisAnim.curMin ?? targetYMin,
          curMax: state.axisAnim.curMax ?? targetYMax,
        };
        state.lastUpdateMs = nowMs;
      }
      if (nowMs < state.axisAnim.endMs) {
        const p = clamp((nowMs - state.axisAnim.startMs) / Math.max(1, state.axisAnim.endMs - state.axisAnim.startMs), 0, 1);
        const eased = 1 - Math.pow(1 - p, 3);
        yMin = state.axisAnim.fromMin + (state.axisAnim.toMin - state.axisAnim.fromMin) * eased;
        yMax = state.axisAnim.fromMax + (state.axisAnim.toMax - state.axisAnim.fromMax) * eased;
      }
      state.axisAnim.curMin = yMin;
      state.axisAnim.curMax = yMax;
    }

    const padL = 50, padR = isWindDir ? 48 : 20, padT = isWindDir ? 42 : 34, padB = isWindDir ? 40 : 30;
    const cw = Math.max(40, w - padL - padR);
    const ch = Math.max(40, h - padT - padB);
    state.geometry = { padL, padR, padT, padB, cw, ch, w, h };

    const yOf = (v) => padT + ch - ((v - yMin) / (yMax - yMin)) * ch;

    ctx.save();
    ctx.setLineDash([3, 4]);
    ctx.strokeStyle = theme.grid;
    ctx.lineWidth = 1;
    for (let g = 0; g <= 4; g++) {
      const y = padT + (g / 4) * ch;
      ctx.beginPath();
      ctx.moveTo(padL, y);
      ctx.lineTo(w - padR, y);
      ctx.stroke();
      const labelVal = yMax - (g / 4) * (yMax - yMin);
      ctx.fillStyle = theme.muted;
      ctx.font = "11px system-ui";
      ctx.fillText(isWindDir && !windHasSpeed ? `${Math.round(labelVal)}°` : `${labelVal.toFixed(1)}`, 6, y + 4);
    }
    ctx.restore();

    const refPoints = effectiveSliced[0].visiblePoints;
    const refLabels = refPoints.map((p) => p.t || "");
    const xOf = (idx, count = visMaxLen) => {
      if (count <= 1) return padL + cw / 2;
      const d = Math.max(1, count - 1);
      return padL + (idx / d) * cw;
    };

    const maxTicks = w < 420 ? 3 : 6;
    const stepX = Math.max(1, Math.ceil(refLabels.length / maxTicks));
    refLabels.forEach((lbl, idx) => {
      if (idx % stepX === 0 || idx === refLabels.length - 1) {
        ctx.fillStyle = theme.muted;
        ctx.font = "10px system-ui";
        const px = xOf(idx, refLabels.length);
        const tx = Math.min(w - 50, Math.max(padL, px - 20));
        if (isWindDir) {
          const degVal = refPoints[idx]?.dirDeg;
          const card = window.ERPIcons && window.ERPIcons.windDirectionInfo
            ? window.ERPIcons.windDirectionInfo(degVal).shortVi
            : "-";
          ctx.fillStyle = theme.textSoft;
          ctx.font = "700 10px system-ui";
          ctx.fillText(card, Math.min(w - 30, Math.max(padL, px - 8)), h - 22);
          ctx.fillStyle = theme.muted;
          ctx.font = "9px system-ui";
          ctx.fillText(String(lbl).slice(-5), Math.min(w - 34, Math.max(padL, px - 14)), h - 9);
        } else {
          ctx.fillText(String(lbl).slice(-8), tx, h - 8);
        }
      }
    });

    const isBar = opts.chartType === "bar";
    const smooth = opts.smooth !== false;
    const drawSmoothPath = (pts) => {
      pts.forEach((pt, idx) => {
        const px = xOf(idx, pts.length);
        const py = yOf(Number(pt.v));
        if (idx === 0) {
          ctx.moveTo(px, py);
        } else if (smooth && idx > 0) {
          const prevX = xOf(idx - 1, pts.length);
          const prevY = yOf(Number(pts[idx - 1].v));
          const cx = (prevX + px) / 2;
          ctx.bezierCurveTo(cx, prevY, cx, py, px, py);
        } else {
          ctx.lineTo(px, py);
        }
      });
    };

    const drawWindArrow = (cx, cy, deg, isLatest, arrowColor) => {
      if (!isFinite(deg)) return;
      ctx.save();
      ctx.translate(cx, cy);
      ctx.rotate((deg * Math.PI) / 180);
      if (isLatest) {
        ctx.fillStyle = theme.accent;
        drawRoundedPill(ctx, -10, -10, 20, 20, 5, theme.accent, theme.surface);
        ctx.strokeStyle = "#ffffff";
        ctx.lineWidth = 2;
      } else {
        ctx.strokeStyle = arrowColor;
        ctx.lineWidth = 1.6;
      }
      ctx.beginPath();
      ctx.moveTo(0, 5);
      ctx.lineTo(0, -5);
      ctx.moveTo(-3.5, -1.5);
      ctx.lineTo(0, -5.5);
      ctx.lineTo(3.5, -1.5);
      ctx.stroke();
      ctx.restore();
    };

    const drawCompassRose = () => {
      const rx = w - 24;
      const ry = 22;
      const rad = 14;
      ctx.save();
      ctx.strokeStyle = theme.border;
      ctx.fillStyle = theme.tagBg;
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.arc(rx, ry, rad, 0, Math.PI * 2);
      ctx.fill();
      ctx.stroke();
      ctx.font = "700 7px system-ui";
      ctx.textAlign = "center";
      ctx.textBaseline = "middle";
      ctx.fillStyle = theme.danger;
      ctx.fillText("B", rx, ry - rad + 4);
      ctx.fillStyle = theme.muted;
      ctx.fillText("N", rx, ry + rad - 4);
      ctx.fillText("Đ", rx + rad - 4, ry);
      ctx.fillText("T", rx - rad + 4, ry);
      const lastDeg = refPoints.length ? Number(refPoints[refPoints.length - 1].dirDeg) : NaN;
      if (isFinite(lastDeg)) {
        ctx.translate(rx, ry);
        ctx.rotate((lastDeg * Math.PI) / 180);
        ctx.fillStyle = theme.accent;
        ctx.beginPath();
        ctx.moveTo(0, -7);
        ctx.lineTo(2.5, 2);
        ctx.lineTo(0, 0);
        ctx.lineTo(-2.5, 2);
        ctx.closePath();
        ctx.fill();
      }
      ctx.restore();
    };

    const columns = [];
    let minMarker = null;
    let maxMarker = null;

    effectiveSliced.forEach((s, si) => {
      const color = safeColor(s.color || palette[si % palette.length], palette[si % palette.length]);
      const pts = s.visiblePoints;
      if (!pts.length) return;

      pts.forEach((pt, idx) => {
        const v = Number(pt.v);
        if (!isFinite(v)) return;
        const px = xOf(idx, pts.length);
        const py = yOf(v);
        if (!minMarker || v < minMarker.val) minMarker = { val: v, x: px, y: py, color };
        if (!maxMarker || v > maxMarker.val) maxMarker = { val: v, x: px, y: py, color };
      });

      if (isBar) {
        const barSlot = cw / Math.max(1, pts.length);
        const bw = Math.max(4, Math.min(20, barSlot * 0.62));
        const baseY = padT + ch;
        pts.forEach((pt, idx) => {
          const val = Number(pt.v);
          const px = xOf(idx, pts.length);
          const py = yOf(val);
          const barH = Math.max(2, baseY - py);
          const grad = ctx.createLinearGradient(0, py, 0, baseY);
          grad.addColorStop(0, `${color}ee`);
          grad.addColorStop(1, `${color}33`);
          ctx.fillStyle = grad;
          ctx.fillRect(px - bw / 2, py, bw, barH);
          if (!columns[idx]) columns[idx] = { x: px, time: pt.t || `#${idx + 1}`, items: [] };
          columns[idx].items.push({ label: s.label, val, unit: s.unit || "", color });
        });
        return;
      }

      const grad = ctx.createLinearGradient(0, padT, 0, padT + ch);
      grad.addColorStop(0, `${color}48`);
      grad.addColorStop(1, `${color}02`);

      ctx.beginPath();
      drawSmoothPath(pts);
      if (pts.length > 1) {
        ctx.lineTo(xOf(pts.length - 1, pts.length), padT + ch);
        ctx.lineTo(xOf(0, pts.length), padT + ch);
        ctx.closePath();
        ctx.fillStyle = grad;
        ctx.fill();
      }

      ctx.strokeStyle = color;
      ctx.lineWidth = 2.4;
      ctx.beginPath();
      drawSmoothPath(pts);
      pts.forEach((pt, idx) => {
        const px = xOf(idx, pts.length);
        if (!columns[idx]) columns[idx] = { x: px, time: pt.t || `#${idx + 1}`, items: [] };
        columns[idx].items.push(isWindDir
          ? { label: s.label, val: Number(pt.v), unit: s.unit || "", color, windDirDeg: pt.dirDeg, windSpeed: pt.windSpeed }
          : { label: s.label, val: Number(pt.v), unit: s.unit || "", color });
      });
      ctx.stroke();

      const dotRadius = pts.length > 80 ? 1.4 : 2.3;
      const arrowStep = Math.max(1, Math.ceil(pts.length / (w < 460 ? 10 : 22)));
      pts.forEach((pt, idx) => {
        const px = xOf(idx, pts.length);
        const py = yOf(Number(pt.v));
        const isLast = idx === pts.length - 1;
        if (isWindDir) {
          if (idx % arrowStep === 0 || isLast) {
            drawWindArrow(px, py - (isLast ? 12 : 10), Number(pt.dirDeg), isLast, theme.ok);
          }
          ctx.fillStyle = isLast ? theme.surface : color;
          ctx.beginPath();
          ctx.arc(px, py, isLast ? 4 : dotRadius, 0, Math.PI * 2);
          ctx.fill();
          if (isLast) {
            ctx.strokeStyle = color;
            ctx.lineWidth = 2;
            ctx.stroke();
          }
        } else {
          ctx.fillStyle = isLast ? theme.surface : color;
          ctx.beginPath();
          ctx.arc(px, py, isLast ? 4.2 : dotRadius, 0, Math.PI * 2);
          ctx.fill();
          if (isLast) {
            ctx.strokeStyle = color;
            ctx.lineWidth = 2;
            ctx.stroke();
          }
        }
      });
    });

    if (isWindDir) drawCompassRose();

    // Track latest point position for Live Pulse Dot & Floating Delta Callout
    const primaryPts = effectiveSliced[0]?.visiblePoints || [];
    const lastPt = primaryPts.length ? primaryPts[primaryPts.length - 1] : null;
    if (lastPt && isFinite(Number(lastPt.v))) {
      const lxPt = xOf(primaryPts.length - 1, primaryPts.length);
      const lyPt = yOf(Number(lastPt.v));
      const lastColor = safeColor(effectiveSliced[0].color || "#38bdf8", "#38bdf8");
      const lastKey = `${lastPt.ts || lastPt.t || primaryPts.length}`;
      const lastVal = Number(lastPt.v);
      state.lastPointPos = { x: lxPt, y: lyPt, color: lastColor };
      if (state.prevLatest && state.prevLatest.stateKey === state.stateKey) {
        const diff = lastVal - state.prevLatest.val;
        if ((lastKey !== state.prevLatest.key || Math.abs(diff) > 1e-4) && Math.abs(diff) > 1e-4 && !prefersReducedMotion()) {
          const pct = Math.abs(state.prevLatest.val) > 1e-6 ? (diff / Math.abs(state.prevLatest.val)) * 100 : 0;
          const sign = diff > 0 ? "+" : "";
          const label = Math.abs(pct) >= 0.1
            ? `${sign}${formatStatNum(diff)} (${sign}${pct.toFixed(1)}%)`
            : `${sign}${formatStatNum(diff)}`;
          state.deltaCallout = { label, positive: diff >= 0, startMs: nowMs, endMs: nowMs + 1300 };
        }
      }
      state.prevLatest = { stateKey: state.stateKey, key: lastKey, val: lastVal };

      // Live Pulse Dot (concentric ripple around rightmost data point)
      if (!prefersReducedMotion() && opts.livePulse !== false) {
        const phase = (nowMs % 1800) / 1800;
        const rPulse = 4 + phase * 11;
        const alpha = (1 - phase) * 0.65;
        ctx.save();
        ctx.strokeStyle = lastColor;
        ctx.globalAlpha = alpha;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(lxPt, lyPt, rPulse, 0, Math.PI * 2);
        ctx.stroke();
        ctx.restore();
      }

      // Floating Delta Callout (+X / +Y%)
      if (state.deltaCallout && nowMs < state.deltaCallout.endMs && !prefersReducedMotion()) {
        const dp = clamp((nowMs - state.deltaCallout.startMs) / 1300, 0, 1);
        const fade = dp < 0.2 ? dp / 0.2 : 1 - (dp - 0.2) / 0.8;
        const driftY = dp * 16;
        ctx.save();
        ctx.globalAlpha = Math.max(0, fade);
        ctx.font = "700 10px system-ui";
        const dw = Math.ceil(ctx.measureText(state.deltaCallout.label).width) + 12;
        const dx = clamp(lxPt - dw / 2, padL + 2, w - padR - dw - 2);
        const dy = clamp(lyPt - 28 - driftY, padT + 2, padT + ch - 20);
        const dCol = state.deltaCallout.positive ? theme.ok : theme.danger;
        drawRoundedPill(ctx, dx, dy, dw, 17, 5, theme.tagBg, dCol);
        ctx.fillStyle = dCol;
        ctx.fillText(state.deltaCallout.label, dx + 6, dy + 12);
        ctx.restore();
      }
    } else {
      state.lastPointPos = null;
    }

    const unitStr = windHasSpeed ? "km/h" : (opts.unit || seriesList[0]?.unit || "");

    // Draw Dynamic Avg Dashed Reference Line + Min/Max Markers
    if (state.showMarkers && hasFinite) {
      const avgY = clamp(yOf(statAvg), padT + 2, padT + ch - 2);
      ctx.save();
      ctx.setLineDash([6, 4]);
      ctx.strokeStyle = theme.avgLine;
      ctx.lineWidth = 1.6;
      ctx.beginPath();
      ctx.moveTo(padL, avgY);
      ctx.lineTo(w - padR, avgY);
      ctx.stroke();
      ctx.restore();

      const placedRects = [];
      ctx.font = "600 10px system-ui";

      const placeMarkerTag = (marker, prefix, tagColor) => {
        if (!marker) return null;
        // Distinct ring + dot
        ctx.save();
        ctx.fillStyle = tagColor;
        ctx.strokeStyle = theme.surface;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(marker.x, marker.y, 5.2, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();

        const label = `${prefix} ${formatStatNum(marker.val)}`;
        const tw = Math.ceil(ctx.measureText(label).width) + 12;
        const th = 17;
        const tx = clamp(marker.x - tw / 2, padL + 2, w - padR - tw - 2);
        let ty = prefix === "Max" ? marker.y - th - 8 : marker.y + 8;
        if (ty < padT + 2) ty = marker.y + 8;
        if (ty + th > padT + ch - 2) ty = marker.y - th - 8;
        ty = clamp(ty, padT + 2, padT + ch - th - 2);

        let rect = { x: tx, y: ty, w: tw, h: th };
        for (const prev of placedRects) {
          if (rectsOverlap(rect, prev)) {
            const altY = ty <= marker.y ? marker.y + 8 : marker.y - th - 8;
            const clampedAltY = clamp(altY, padT + 2, padT + ch - th - 2);
            const altRect = { x: tx, y: clampedAltY, w: tw, h: th };
            if (!rectsOverlap(altRect, prev)) {
              rect = altRect;
            } else {
              rect.x = clamp(
                marker.x + 10 + tw <= w - padR ? marker.x + 8 : marker.x - tw - 8,
                padL + 2,
                w - padR - tw - 2
              );
            }
          }
        }
        placedRects.push(rect);
        drawRoundedPill(ctx, rect.x, rect.y, rect.w, rect.h, 5, theme.tagBg, tagColor);
        ctx.fillStyle = tagColor;
        ctx.fillText(label, rect.x + 6, rect.y + 12);
        ctx.restore();
        return rect;
      };

      placeMarkerTag(maxMarker, "Max", theme.ok);
      placeMarkerTag(minMarker, "Min", theme.accent);

      // Avg pill tag avoiding overlap with Min/Max tags
      const avgLabel = `Avg ${formatStatNum(statAvg)}${unitStr ? ` ${unitStr}` : ""}`;
      const avgW = Math.ceil(ctx.measureText(avgLabel).width) + 12;
      const avgH = 17;
      let avgRect = {
        x: Math.max(padL + 4, w - padR - avgW - 4),
        y: clamp(avgY - avgH / 2, padT + 2, padT + ch - avgH - 2),
        w: avgW,
        h: avgH,
      };
      if (placedRects.some((r) => rectsOverlap(avgRect, r))) {
        const leftCandidate = { ...avgRect, x: padL + 4 };
        if (!placedRects.some((r) => rectsOverlap(leftCandidate, r))) {
          avgRect = leftCandidate;
        } else {
          const shiftUp = clamp(avgY - avgH - 4, padT + 2, padT + ch - avgH - 2);
          avgRect = { ...avgRect, y: shiftUp };
        }
      }
      ctx.save();
      drawRoundedPill(ctx, avgRect.x, avgRect.y, avgRect.w, avgRect.h, 5, theme.tagBg, theme.avgLine);
      ctx.fillStyle = theme.warn;
      ctx.fillText(avgLabel, avgRect.x + 6, avgRect.y + 12);
      ctx.restore();
    }

    // Legend
    let lx = padL;
    if (isWindDir) {
      const legendItems = windHasSpeed
        ? [
            { color: "#38bdf8", text: "Tốc độ gió (km/h)" },
            { color: theme.ok, text: "Hướng gió" },
          ]
        : [{ color: theme.ok, text: "Hướng gió (°)" }];
      legendItems.forEach((it) => {
        ctx.font = "11px system-ui";
        const tw = Math.ceil(ctx.measureText(it.text).width);
        if (lx + 14 + tw > w - 48) return;
        ctx.fillStyle = it.color;
        ctx.fillRect(lx, 12, 10, 10);
        ctx.fillStyle = theme.textSoft;
        ctx.fillText(it.text, lx + 14, 21);
        lx += 14 + tw + 14;
      });
    } else {
      seriesList.slice(0, 5).forEach((s, si) => {
        const color = safeColor(s.color || palette[si % palette.length], palette[si % palette.length]);
        const txt = `${s.label}${s.unit ? ` (${s.unit})` : ""}`;
        if (lx + 30 > w - padR) return;
        ctx.fillStyle = color;
        ctx.fillRect(lx, 10, 10, 10);
        ctx.fillStyle = theme.textSoft;
        ctx.font = "11px system-ui";
        ctx.fillText(txt, lx + 14, 19);
        lx += Math.min(180, txt.length * 6.5 + 26);
      });
    }

    state.columns = columns.filter(Boolean);

    if (state.hoverColumn && isFinite(state.hoverColumn.x)) {
      const hx = clamp(state.hoverColumn.x, padL, w - padR);
      ctx.save();
      ctx.setLineDash([4, 4]);
      ctx.strokeStyle = theme.accent;
      ctx.globalAlpha = 0.72;
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.moveTo(hx, padT);
      ctx.lineTo(hx, padT + ch);
      ctx.stroke();
      ctx.setLineDash([]);
      ctx.globalAlpha = 1;
      (state.hoverColumn.items || []).forEach((it) => {
        if (!isFinite(Number(it.val))) return;
        const hy = clamp(yOf(Number(it.val)), padT, padT + ch);
        ctx.fillStyle = safeColor(it.color, theme.accent);
        ctx.strokeStyle = theme.surface;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(hx, hy, 4.8, 0, Math.PI * 2);
        ctx.fill();
        ctx.stroke();
      });
      ctx.restore();
    }

    const firstLbl = refLabels.length ? String(refLabels[0]).slice(-8) : "";
    const lastLbl = refLabels.length ? String(refLabels[refLabels.length - 1]).slice(-8) : "";
    // Avoid rewriting DOM chrome/stats inside 30fps rAF pulse ticks (prevents table/card jitter)
    if (!frameMs) {
      updateInteractiveChrome(
        canvas,
        state,
        {
          min: statMin,
          max: statMax,
          avg: statAvg,
          count: valCount,
          visiblePts: visMaxLen,
          total: totalLen,
          seriesCount: seriesList.length,
        },
        unitStr,
        firstLbl,
        lastLbl
      );
    }
  }

  function renderRealtimeSeries(canvas, tooltip, opts = {}) {
    if (!canvas) return;
    ensureThemeObserver();
    activeRealtimeCanvases.add(canvas);
    const state = getOrCreateState(canvas, opts);
    if (opts && opts.externalDateFilter !== undefined) {
      const extDate = String(opts.externalDateFilter || "").trim();
      if (extDate !== (state.lastExternalDate || "")) {
        state.lastExternalDate = extDate;
        state.dateStart = extDate;
        state.dateEnd = extDate;
        state.rangeKey = extDate ? "daterange" : "all";
        state.startRatio = 0;
        state.endRatio = 1;
        persistState(state);
      }
    }
    state.tooltip = tooltip || null;
    buildControlsDom(canvas, state);
    bindCanvasInteractions(canvas, state);
    drawRealtimeCanvas(canvas, state);
    ensurePulseTicker();
  }

  function renderComponentChartsGrid(containerEl, specs = []) {
    if (!containerEl) return;
    const validSpecs = Array.isArray(specs)
      ? specs.filter((sp) => Array.isArray(sp.series) && sp.series.some((s) => s.points?.length))
      : [];
    if (!validSpecs.length) {
      containerEl.innerHTML = `<div class="kpi-sub">No active time-series components available for this view yet.</div>`;
      return;
    }

    const isCompactViewport = window.innerWidth <= 1024;
    const showAll = !isCompactViewport || containerEl.dataset.viewMode === "all" || validSpecs.length <= 1;
    let focusIdx = Number(containerEl.dataset.focusIdx || 0);
    if (!isFinite(focusIdx) || focusIdx < 0 || focusIdx >= validSpecs.length) focusIdx = 0;
    containerEl.dataset.focusIdx = String(focusIdx);

    const totalChartPages = Math.max(1, Math.ceil(validSpecs.length / CHARTS_PER_PAGE));
    const pageKey = containerEl.id || "";
    const storedPage = pageKey && chartPageMap.has(pageKey) ? chartPageMap.get(pageKey) : Number(containerEl.dataset.chartPage || 1);
    let chartPage = Math.floor(Number(storedPage) || 1);
    if (chartPage < 1) chartPage = 1;
    if (chartPage > totalChartPages) chartPage = totalChartPages;
    containerEl.dataset.chartPage = String(chartPage);
    if (pageKey) chartPageMap.set(pageKey, chartPage);

    const pageStart = (chartPage - 1) * CHARTS_PER_PAGE;
    const pageEnd = Math.min(validSpecs.length, pageStart + CHARTS_PER_PAGE);

    const visibleItems = showAll
      ? validSpecs.slice(pageStart, pageEnd).map((sp, offset) => ({ sp, idx: pageStart + offset }))
      : [{ sp: validSpecs[focusIdx], idx: focusIdx }];

    const focusBarHtml = isCompactViewport && validSpecs.length > 1
      ? `<div class="focus-chart-bar">
          <div class="focus-chart-pills">
            ${validSpecs.map((sp, idx) => `
              <button type="button" class="focus-chart-pill ${!showAll && idx === focusIdx ? "active" : ""}" data-focus-idx="${idx}">${escapeHtml(sp.title)}</button>
            `).join("")}
          </div>
          <button type="button" class="focus-toggle-btn" data-toggle-all="1">${showAll ? "Thu gọn (1 đồ thị)" : `Xem tất cả (${validSpecs.length})`}</button>
        </div>`
      : "";

    let chartPagerHtml = "";
    if (showAll && totalChartPages > 1) {
      let pageBtns = "";
      const winStart = Math.max(1, chartPage - 2);
      const winEnd = Math.min(totalChartPages, chartPage + 2);
      for (let p = winStart; p <= winEnd; p++) {
        pageBtns += `<button type="button" class="page-btn ${p === chartPage ? "active" : ""}" data-chart-page="${p}"${p === chartPage ? ' aria-current="page"' : ""}>${p}</button>`;
      }
      chartPagerHtml = `<div class="chart-grid-pager" role="navigation" aria-label="Chart pages">
        <span class="tabular-nums"><strong>${pageStart + 1}–${pageEnd}</strong> of <strong>${validSpecs.length}</strong> charts (${CHARTS_PER_PAGE}/page)</span>
        <div class="chart-grid-pager-controls">
          <button type="button" class="page-btn" data-chart-page="${chartPage - 1}" ${chartPage <= 1 ? "disabled" : ""}>Prev</button>
          ${pageBtns}
          <button type="button" class="page-btn" data-chart-page="${chartPage + 1}" ${chartPage >= totalChartPages ? "disabled" : ""}>Next</button>
        </div>
      </div>`;
    }

    containerEl.innerHTML = focusBarHtml + visibleItems.map(({ sp, idx }) => {
      const allVals = [];
      let totalPts = 0;
      let latestStr = "-";
      sp.series.forEach((s, si) => {
        totalPts = Math.max(totalPts, s.points.length);
        s.points.forEach((p) => {
          const n = Number(p.v);
          if (isFinite(n)) allVals.push(n);
        });
        if (si === 0 && s.points.length) {
          const last = Number(s.points[s.points.length - 1].v);
          if (isFinite(last)) latestStr = `${last.toFixed(1)} ${sp.unit || s.unit || ""}`.trim();
        }
      });
      const minStr = allVals.length ? Math.min(...allVals).toFixed(1) : "-";
      const maxStr = allVals.length ? Math.max(...allVals).toFixed(1) : "-";
      const avgStr = allVals.length ? (allVals.reduce((a, b) => a + b, 0) / allVals.length).toFixed(1) : "-";
      const accent = safeColor(sp.accentColor || sp.series[0]?.color || "#38bdf8", "#38bdf8");
      const iconHtml = window.ERPIcons
        ? window.ERPIcons.iconHtml(sp.icon || "activity", 16)
        : `<i data-lucide="activity"></i>`;

      return `<div class="component-chart-card" style="border-top: 3px solid ${accent};">
        <div class="component-chart-head">
          <div style="display:flex;align-items:center;gap:9px;min-width:0;">
            <span class="component-icon-pill" style="color:${accent};background:${accent}20;border-color:${accent}45;">${iconHtml}</span>
            <div style="min-width:0;">
              <div style="font-weight:600;font-size:0.88rem;line-height:1.25;">${escapeHtml(sp.title)}</div>
              ${sp.subtitle ? `<div class="kpi-sub" style="margin-top:1px;font-size:0.71rem;">${escapeHtml(sp.subtitle)}</div>` : ""}
            </div>
          </div>
          <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
            ${sp.badgeHtml || ""}
            <span class="badge badge-info tabular-nums" style="color:${accent};background:${accent}18;border-color:${accent}44;">Now: ${escapeHtml(latestStr)}</span>
          </div>
        </div>
        <div class="component-chart-stats tabular-nums">
          <span class="stat-pill" data-stat="min">Min <strong>${escapeHtml(minStr)}</strong></span>
          <span class="stat-pill" data-stat="avg">Avg <strong>${escapeHtml(avgStr)}</strong></span>
          <span class="stat-pill" data-stat="max">Max <strong>${escapeHtml(maxStr)}</strong></span>
          <span data-stat="count" style="margin-left:auto;">${sp.series.length} series · ${totalPts} pts</span>
        </div>
        <div class="chart-wrap">
          <canvas id="${escapeHtml(containerEl.id)}_cv_${idx}" class="erp-canvas erp-canvas-sm"></canvas>
          <div id="${escapeHtml(containerEl.id)}_tt_${idx}" class="chart-tooltip"></div>
        </div>
      </div>`;
    }).join("") + chartPagerHtml;

    visibleItems.forEach(({ sp, idx }) => {
      const cv = document.getElementById(`${containerEl.id}_cv_${idx}`);
      const tt = document.getElementById(`${containerEl.id}_tt_${idx}`);
      renderRealtimeSeries(cv, tt, {
        series: sp.series,
        height: 195,
        title: sp.title,
        subtitle: sp.subtitle || "",
        chartType: sp.chartType || "line",
        windSpeedPoints: sp.windSpeedPoints || null,
        emptyText: sp.emptyText,
        unit: sp.unit || sp.series[0]?.unit || "",
        stateKey: `${containerEl.id || "grid"}::${sp.id || sp.title || idx}`,
      });
    });

    if (showAll && totalChartPages > 1) {
      containerEl.querySelectorAll("[data-chart-page]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const nextPage = Number(btn.dataset.chartPage);
          if (!isFinite(nextPage) || nextPage < 1 || nextPage > totalChartPages || nextPage === chartPage) return;
          containerEl.dataset.chartPage = String(nextPage);
          if (pageKey) chartPageMap.set(pageKey, nextPage);
          renderComponentChartsGrid(containerEl, validSpecs);
        });
      });
    }

    if (isCompactViewport && validSpecs.length > 1) {
      containerEl.querySelectorAll("[data-focus-idx]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const nextFocus = Number(btn.dataset.focusIdx);
          containerEl.dataset.viewMode = "focus";
          containerEl.dataset.focusIdx = String(isFinite(nextFocus) ? nextFocus : 0);
          renderComponentChartsGrid(containerEl, validSpecs);
        });
      });
      const toggleBtn = containerEl.querySelector("[data-toggle-all]");
      if (toggleBtn) {
        toggleBtn.addEventListener("click", () => {
          containerEl.dataset.viewMode = showAll ? "focus" : "all";
          renderComponentChartsGrid(containerEl, validSpecs);
        });
      }
    }
    if (window.ERPIcons) window.ERPIcons.refresh(containerEl);
  }

  return {
    renderForecastChart,
    renderExchangeChart,
    renderSoilDepthHtml,
    renderSoilNpkChart,
    renderRealtimeSeries,
    renderComponentChartsGrid,
  };
})();
