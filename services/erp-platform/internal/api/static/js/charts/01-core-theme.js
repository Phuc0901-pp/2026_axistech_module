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
    const rains = pts.map((s) => Number(s.precipitation_1h ?? ((s.interval_hours || 1) >= 6 ? s.precipitation_6h : null) ?? 0));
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
      const is6hRain = (st.interval_hours || 1) >= 6 && st.precipitation_1h == null && st.precipitation_6h != null;
      const rainLbl = is6hRain ? "Rain (6h)" : "Rain";
      const rainNum = is6hRain ? st.precipitation_6h : (st.precipitation_1h ?? 0);
      tooltip.innerHTML = `
        <strong>${escapeHtml(dtText)} (UTC+7)</strong><br>
        Temp: <b>${escapeHtml(Number(st.temperature).toFixed(1))}°C</b> (Feels ${escapeHtml(st.feels_like != null ? Number(st.feels_like).toFixed(1) : "-")}°C)<br>
        ${rainLbl}: <b>${escapeHtml(Number(rainNum).toFixed(1))} mm</b> · RH: ${escapeHtml(st.humidity ?? "-")}%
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

