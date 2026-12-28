/* AgTech Overlays, Weather Station Bento & 9-Day Multi-Chart Workspace */
window.ERPAgTechViz = (() => {
  let svgUid = 0;
  let _bentoPage = 1;
  const VN_MS = 7 * 3600000;
  function setWeatherBentoPage(p) { const n = Math.floor(Number(p)); if (isFinite(n) && n >= 1) _bentoPage = n; }

  const esc = (v) => String(v ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  const safeColor = (c, fb = "var(--accent)") => {
    const s = String(c ?? "").trim();
    return /^(#[0-9a-fA-F]{3,8}|rgba?\([\d\s.,%]+\)|var\(--[a-zA-Z0-9-]+\))$/.test(s) ? s : fb;
  };
  const num = (v) => (v == null || v === "" || !isFinite(Number(v)) ? null : Number(v));
  const fmt = (v, d = 1) => { const n = num(v); return n == null ? "-" : n.toFixed(d); };
  const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));

  function parseTsMs(raw) {
    if (raw == null || raw === "") return NaN;
    if (window.ERPTime?.parseToDate) { const d = window.ERPTime.parseToDate(raw); return d ? d.getTime() : NaN; }
    if (typeof raw === "number") return raw < 1e12 ? raw * 1000 : raw;
    const p = Date.parse(String(raw));
    return isFinite(p) ? p : NaN;
  }

  function fmtHHMM(raw) {
    if (raw == null || raw === "") return "";
    if (window.ERPTime?.formatHHMM) { const s = window.ERPTime.formatHHMM(raw, ""); if (s) return s; }
    const ms = parseTsMs(raw);
    if (!isFinite(ms)) return "";
    const vn = new Date(ms + VN_MS);
    return `${String(vn.getUTCHours()).padStart(2, "0")}:${String(vn.getUTCMinutes()).padStart(2, "0")}`;
  }

  function fmtShortVN(ms, timeOnly = false) {
    if (!isFinite(ms)) return "-";
    const vn = new Date(ms + VN_MS);
    const pad = (x) => String(x).padStart(2, "0");
    if (timeOnly) return `${pad(vn.getUTCHours())}:${pad(vn.getUTCMinutes())}`;
    return `${pad(vn.getUTCDate())}/${pad(vn.getUTCMonth() + 1)} ${pad(vn.getUTCHours())}:${pad(vn.getUTCMinutes())}`;
  }

  function fmtDayVN(ms) {
    if (!isFinite(ms)) return "";
    const vn = new Date(ms + VN_MS);
    return `${String(vn.getUTCDate()).padStart(2, "0")}/${String(vn.getUTCMonth() + 1).padStart(2, "0")}`;
  }

  function dirInfo(deg) {
    const n = num(deg);
    if (window.ERPIcons?.windDirectionInfo) return window.ERPIcons.windDirectionInfo(n);
    if (n == null) return { deg: null, shortVi: "-", labelVi: "Không rõ" };
    const norm = ((n % 360) + 360) % 360;
    const names = ["Bắc", "Đông Bắc", "Đông", "Đông Nam", "Nam", "Tây Nam", "Tây", "Tây Bắc"];
    const shorts = ["B", "ĐB", "Đ", "ĐN", "N", "TN", "T", "TB"];
    const idx = Math.round(norm / 45) % 8;
    return { deg: Math.round(norm), shortVi: shorts[idx], labelVi: names[idx] };
  }

  function miniIcon(k) {
    const m = {
      up: '<path d="M12 19V5M6 11l6-6 6 6"/>',
      down: '<path d="M12 5v14M6 13l6 6 6-6"/>',
      flat: '<path d="M5 12h14"/>',
      check: '<path d="M5 12.5l4.2 4.2L19 7"/>',
      warn: '<path d="M12 9v4m0 4h.01M10.3 3.9L2.5 17.4A1.8 1.8 0 004 20h16a1.8 1.8 0 001.5-2.6L13.7 3.9a1.9 1.9 0 00-3.4 0z"/>',
      ban: '<circle cx="12" cy="12" r="9"/><path d="M5.6 5.6l12.8 12.8"/>',
      sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4l1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4m11.4-11.4l1.4-1.4"/>',
      cool: '<path d="M12 3v18M5 8l14 8M19 8L5 16"/>',
      flame: '<path d="M12 3c2 3 5 5.6 5 10a5 5 0 01-10 0c0-2.6 1.2-4.6 2.5-6.2.1 1.6 1 2.7 2 3.2C11.2 7.5 11.4 5 12 3z"/>',
      rain: '<path d="M16 13a4 4 0 00-1-7.9A5.5 5.5 0 004.5 7.5 3.5 3.5 0 006 14h10zM8 18l-1 3m5-3l-1 3m5-3l-1 3"/>',
      dash: '<path d="M6 12h12"/>',
    };
    return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${m[k] || m.dash}</svg>`;
  }

  function renderSparklineSVG(points, color, label) {
    const col = safeColor(color);
    const aria = esc(label || "Biểu đồ xu hướng");
    const vals = (Array.isArray(points) ? points : [])
      .map((p) => num(typeof p === "object" && p !== null ? (p.v ?? p.value) : p))
      .filter((v) => v != null);
    if (vals.length < 2) {
      return `<svg class="bento-spark-svg" viewBox="0 0 120 36" preserveAspectRatio="none" role="img" aria-label="${aria}: chưa đủ dữ liệu"><line x1="2" y1="20" x2="118" y2="20" stroke="var(--border-strong)" stroke-width="1.5" stroke-dasharray="3 3"/></svg>`;
    }
    const minV = Math.min(...vals), span = (Math.max(...vals) - minV) || 1;
    const pts = vals.map((v, i) => ({ x: 3 + (i / (vals.length - 1)) * 114, y: 32 - ((v - minV) / span) * 28 }));
    let d = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
    for (let i = 1; i < pts.length; i++) {
      const cx = ((pts[i - 1].x + pts[i].x) / 2).toFixed(1);
      d += ` C ${cx} ${pts[i - 1].y.toFixed(1)}, ${cx} ${pts[i].y.toFixed(1)}, ${pts[i].x.toFixed(1)} ${pts[i].y.toFixed(1)}`;
    }
    const last = pts[pts.length - 1], gid = `agtech-sp-${++svgUid}`;
    return `<svg class="bento-spark-svg" viewBox="0 0 120 36" preserveAspectRatio="none" role="img" aria-label="${aria}"><defs><linearGradient id="${gid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stop-color="${col}" stop-opacity="0.34"/><stop offset="100%" stop-color="${col}" stop-opacity="0.02"/></linearGradient></defs><path d="${d} L ${last.x.toFixed(1)} 35 L ${pts[0].x.toFixed(1)} 35 Z" fill="url(#${gid})"/><path d="${d}" fill="none" stroke="${col}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"/><circle cx="${last.x.toFixed(1)}" cy="${last.y.toFixed(1)}" r="2.6" fill="${col}"/></svg>`;
  }

  function renderWindCompassSVG(deg, speedKmh, dirMeta) {
    const dNum = num(deg), spd = num(speedKmh);
    const info = dirMeta?.labelVi ? dirMeta : dirInfo(dNum);
    const norm = dNum == null ? null : ((dNum % 360) + 360) % 360;
    const toInfo = norm == null ? null : dirInfo((norm + 180) % 360);
    const spdTxt = spd == null ? "-" : spd.toFixed(1);
    const caption = norm == null ? "Chưa có hướng gió" : `Từ ${info.labelVi} (${Math.round(norm)}°) → thổi về ${toInfo.labelVi}`;
    const ticks = Array.from({ length: 12 }, (_, i) => {
      const a = (i * 30 * Math.PI) / 180, r1 = i % 3 === 0 ? 44 : 47;
      return `<line x1="${(66 + Math.sin(a) * r1).toFixed(1)}" y1="${(66 - Math.cos(a) * r1).toFixed(1)}" x2="${(66 + Math.sin(a) * 51).toFixed(1)}" y2="${(66 - Math.cos(a) * 51).toFixed(1)}" stroke="var(--border-strong)" stroke-width="${i % 3 === 0 ? 1.6 : 1}"/>`;
    }).join("");
    const needle = norm == null ? "" : `<g transform="rotate(${norm.toFixed(1)} 66 66)"><polygon points="66,18 71,32 66,29 61,32" fill="var(--bento-sky)"/><circle cx="66" cy="112" r="2.6" fill="var(--muted)"/></g>`;
    return `<div class="bento-compass-wrap"><svg class="bento-compass-svg" viewBox="0 0 132 132" role="img" aria-label="${esc(`La bàn gió: ${spdTxt} km/h, ${caption}`)}"><circle cx="66" cy="66" r="52" fill="var(--surface-2)" stroke="var(--border-strong)" stroke-width="1.5"/>${ticks}<text x="66" y="10" text-anchor="middle" fill="var(--danger)" font-size="10" font-weight="700">B</text><text x="125" y="69" text-anchor="middle" fill="var(--text-soft)" font-size="10" font-weight="700">Đ</text><text x="66" y="128" text-anchor="middle" fill="var(--text-soft)" font-size="10" font-weight="700">N</text><text x="7" y="69" text-anchor="middle" fill="var(--text-soft)" font-size="10" font-weight="700">T</text>${needle}<circle cx="66" cy="66" r="32" fill="var(--surface)" stroke="var(--border)" stroke-width="1"/><text x="66" y="62" text-anchor="middle" fill="var(--text)" font-size="17" font-weight="800" class="tabular-nums">${esc(spdTxt)}</text><text x="66" y="75" text-anchor="middle" fill="var(--muted)" font-size="8.5" font-weight="600">km/h</text><text x="66" y="88" text-anchor="middle" fill="var(--bento-sky)" font-size="9.5" font-weight="700">${esc(info.shortVi || "-")}</text></svg><div class="bento-compass-caption">${esc(caption)}</div></div>`;
  }

  function renderUVArcSVG(uvVal) {
    const u = num(uvVal);
    const st = u == null ? { label: "Chưa rõ", cls: "", icon: "dash" }
      : u < 3 ? { label: "Thấp", cls: "is-ok", icon: "check" }
      : u < 6 ? { label: "Trung bình", cls: "is-warn", icon: "sun" }
      : u < 8 ? { label: "Cao", cls: "is-warn", icon: "warn" }
      : { label: "Rất cao", cls: "is-danger", icon: "ban" };
    const gid = `agtech-uv-${++svgUid}`;
    let dot = "";
    if (u != null) {
      const ang = Math.PI - (clamp(u, 0, 11) / 11) * Math.PI;
      dot = `<circle cx="${(74 + Math.cos(ang) * 52).toFixed(1)}" cy="${(72 - Math.sin(ang) * 52).toFixed(1)}" r="7" fill="var(--surface)" stroke="var(--text)" stroke-width="2.5"/>`;
    }
    const valTxt = u == null ? "-" : u.toFixed(1);
    return `<div class="bento-uv-wrap"><svg class="bento-uv-svg" viewBox="0 0 148 86" role="img" aria-label="${esc(`Chỉ số UV ${valTxt} (${st.label})`)}"><defs><linearGradient id="${gid}" x1="0%" y1="0%" x2="100%" y2="0%"><stop offset="0%" stop-color="#22c55e"/><stop offset="30%" stop-color="#eab308"/><stop offset="60%" stop-color="#f97316"/><stop offset="82%" stop-color="#ef4444"/><stop offset="100%" stop-color="#a855f7"/></linearGradient></defs><path d="M 22 72 A 52 52 0 0 1 126 72" fill="none" stroke="var(--border)" stroke-width="10" stroke-linecap="round"/><path d="M 22 72 A 52 52 0 0 1 126 72" fill="none" stroke="url(#${gid})" stroke-width="10" stroke-linecap="round"/>${dot}<text x="74" y="61" text-anchor="middle" fill="var(--text)" font-size="22" font-weight="800" class="tabular-nums">${esc(valTxt)}</text><text x="74" y="76" text-anchor="middle" fill="var(--muted)" font-size="9" font-weight="600">0 — 11 UV</text></svg><span class="bento-status-pill ${st.cls}">${miniIcon(st.icon)}<span>${esc(st.label)}</span></span></div>`;
  }

  function pick(obj, keys) {
    if (!obj) return null;
    for (const k of keys) { const n = num(obj[k]); if (n != null) return n; }
    return null;
  }

  function pickSeries(hist, keys) {
    if (!hist) return [];
    for (const k of keys) { if (Array.isArray(hist[k]) && hist[k].length) return hist[k]; }
    return [];
  }

  function stats(pts) {
    const v = (Array.isArray(pts) ? pts : []).map((p) => ({ v: num(p?.v ?? p?.value), ts: p?.ts ?? p?.t })).filter((p) => p.v != null);
    if (!v.length) return { min: null, max: null, delta: null, slice: [] };
    let min = v[0], max = v[0];
    for (let i = 1; i < v.length; i++) { if (v[i].v < min.v) min = v[i]; if (v[i].v > max.v) max = v[i]; }
    return { min, max, delta: v.length >= 2 ? v[v.length - 1].v - v[v.length - 2].v : null, slice: v.slice(-24) };
  }

  function deltaBadge(d, unit = "") {
    if (d == null) return `<span class="bento-delta-pill">${miniIcon("flat")}<span>-</span></span>`;
    return `<span class="bento-delta-pill tabular-nums">${miniIcon(d > 0.05 ? "up" : d < -0.05 ? "down" : "flat")}<span>${d > 0 ? "+" : ""}${d.toFixed(1)}${esc(unit)}</span></span>`;
  }

  function sparkCard(title, val, unit, dec, series, color, footLeft, footRight, badge = "") {
    const bHtml = badge ? `<span class="bento-status-pill">${esc(badge)}</span>` : "";
    return `<div class="bento-card"><div class="bento-card-head"><span class="bento-card-title">${esc(title)}</span>${bHtml}</div><div class="bento-card-value tabular-nums">${esc(fmt(val, dec))}<span class="bento-card-unit">${val == null ? "" : esc(unit)}</span></div><div class="bento-spark-wrap">${renderSparklineSVG(series, color, `Xu hướng ${title}`)}</div><div class="bento-card-foot tabular-nums"><span>${esc(footLeft)}</span>${footRight}</div></div>`;
  }

  function renderWeatherBentoHtml(latestWeather, seriesHistory, devId, opts = {}) {
    const w = latestWeather || {}, hist = (devId && seriesHistory?.[devId]) || {};
    const temp = pick(w, ["temperature", "air_temperature"]);
    const hum = pick(w, ["humidity", "relative_humidity"]);
    const rain24h = pick(w, ["rainfall_last_24hrs", "rainfall_24h"]);
    const rain3d = num(opts.rain3d) ?? pick(w, ["rainfall_3d", "rainfall_last_3days", "rainfall_total"]);
    const rain1h = num(opts.rain1h) ?? pick(w, ["rainfall_1h", "rainfall_last_1hr", "precipitation_1h", "rainfall"]);
    const windSpd = pick(w, ["wind_speed"]), windDir = pick(w, ["wind_direction"]), windGust = pick(w, ["wind_gust", "wind_speed_max"]);
    const pres = pick(w, ["msl_pressure", "atmos_pressure", "pressure"]);
    const presTag = num(w.msl_pressure) != null ? "MSLP" : (num(w.atmos_pressure) != null ? "Trạm (MSLP -)" : "MSLP");
    const solar = pick(w, ["solar_radiation"]), uv = pick(w, ["uv_index"]), dew = pick(w, ["dew_point"]), deltaT = pick(w, ["delta_t"]);

    const sT = stats(pickSeries(hist, ["temperature", "air_temperature"]));
    const sH = stats(pickSeries(hist, ["humidity", "relative_humidity"]));
    const sG = stats(pickSeries(hist, ["wind_gust", "wind_speed_max"]));
    const sP = stats(pickSeries(hist, ["msl_pressure", "atmos_pressure", "pressure"]));
    const sS = stats(pickSeries(hist, ["solar_radiation"]));
    const sD = stats(pickSeries(hist, ["dew_point"]));
    const sDT = stats(pickSeries(hist, ["delta_t"]));

    const comfort = temp == null ? { l: "Chưa có dữ liệu", c: "", i: "dash" }
      : temp < 24 ? { l: "Mát", c: "is-info", i: "cool" }
      : temp <= 30 ? { l: "Ấm", c: "is-ok", i: "sun" }
      : { l: "Nóng", c: "is-danger", i: "flame" };
    const dtSt = deltaT == null ? { l: "Chưa có dữ liệu", c: "", i: "dash" }
      : (deltaT >= 2 && deltaT <= 8) ? { l: "Phun lý tưởng", c: "is-ok", i: "check" }
      : deltaT > 10 ? { l: "Không nên phun", c: "is-danger", i: "ban" }
      : { l: "Cận biên", c: "is-warn", i: "warn" };

    const tDelta = sT.delta ?? (temp != null && num(opts.prevTemp) != null ? temp - num(opts.prevTemp) : null);
    const hiLo = (pt) => pt ? `${pt.v.toFixed(1)}°C${fmtHHMM(pt.ts) ? ` (${fmtHHMM(pt.ts)})` : ""}` : "-";
    const rainSum = rain24h == null ? "Chưa có mưa 24h" : (rain24h > 0 ? `Mưa 24h: ${rain24h.toFixed(1)} mm` : "24h không mưa");

    const cards = [
      `<div class="bento-card"><div class="bento-card-head"><span class="bento-card-title">Lượng mưa (24h)</span><span class="bento-status-pill">24h</span></div><div class="bento-card-value tabular-nums">${esc(fmt(rain24h, 1))}<span class="bento-card-unit">${rain24h == null ? "" : "mm"}</span></div><div class="bento-card-foot tabular-nums"><span>Tổng 3 ngày</span><strong>${esc(fmt(rain3d, 1))}${rain3d == null ? "" : " mm"}</strong></div></div>`,
      sparkCard("Độ ẩm tương đối", hum, "%", 0, sH.slice, "var(--bento-sky)", "Cao nhất", `<strong>${sH.max ? `${sH.max.v.toFixed(0)}%` : "-"}</strong>`),
      `<div class="bento-card"><div class="bento-card-head"><span class="bento-card-title">Tốc độ &amp; Hướng gió</span></div>${renderWindCompassSVG(windDir, windSpd, dirInfo(windDir))}</div>`,
      sparkCard("Gió giật", windGust, "km/h", 1, sG.slice, "var(--bento-teal)", "Cao nhất", `<strong>${sG.max ? `${sG.max.v.toFixed(1)} km/h` : "-"}</strong>`),
      sparkCard("Áp suất khí quyển", pres, "hPa", 1, sP.slice, "var(--bento-indigo)", "Biên độ", `<strong>${sP.min && sP.max ? `${sP.min.v.toFixed(0)}–${sP.max.v.toFixed(0)}` : "-"}</strong>`, presTag),
      sparkCard("Bức xạ mặt trời", solar, "W/m²", 0, sS.slice, "var(--bento-amber)", "Cao nhất", `<strong>${sS.max ? `${sS.max.v.toFixed(0)} W/m²` : "-"}</strong>`),
      `<div class="bento-card"><div class="bento-card-head"><span class="bento-card-title">Chỉ số UV</span></div>${renderUVArcSVG(uv)}</div>`,
      sparkCard("Điểm sương", dew, "°C", 1, sD.slice, "var(--ok)", "Chênh lệch", deltaBadge(sD.delta, "°C")),
      sparkCard("Chỉ số Delta-T", deltaT, "°C", 1, sDT.slice, "var(--bento-violet)", "Phun thuốc", `<span class="bento-status-pill ${dtSt.c}">${miniIcon(dtSt.i)}<span>${esc(dtSt.l)}</span></span>`),
    ];
    const pageSize = 3;
    const totalPages = Math.max(1, Math.ceil(cards.length / pageSize));
    const reqPage = opts.page != null ? Math.floor(Number(opts.page)) : _bentoPage;
    const page = clamp(isFinite(reqPage) ? reqPage : 1, 1, totalPages);
    _bentoPage = page;
    const startIdx = (page - 1) * pageSize;
    const pageCards = cards.slice(startIdx, startIdx + pageSize);
    const numBtns = Array.from({ length: totalPages }, (_, i) => i + 1)
      .map((p) => `<button type="button" class="bento-page-btn${p === page ? " active" : ""}" data-bento-page="${p}" aria-current="${p === page ? "page" : "false"}">${p}</button>`).join("");
    const pagerHtml = `<div class="bento-pager" role="navigation" aria-label="Phân trang chỉ số thời tiết">
      <span class="bento-pager-info tabular-nums">Hiển thị ${startIdx + 1}–${startIdx + pageCards.length} / ${cards.length} chỉ số · Trang ${page}/${totalPages}</span>
      <div class="bento-pager-btns">
        <button type="button" class="bento-page-btn" data-bento-page="${Math.max(1, page - 1)}"${page <= 1 ? " disabled" : ""}>Trước</button>
        ${numBtns}
        <button type="button" class="bento-page-btn" data-bento-page="${Math.min(totalPages, page + 1)}"${page >= totalPages ? " disabled" : ""}>Sau</button>
      </div>
    </div>`;

    return `<div class="agtech-bento">
      <div class="bento-hero">
        <div class="bento-hero-main">
          <div class="bento-hero-badges">
            <span class="bento-status-pill ${comfort.c}">${miniIcon(comfort.i)}<span>${esc(comfort.l)}</span></span>
            <span class="bento-status-pill">${miniIcon("rain")}<span>${esc(rainSum)}</span></span>
          </div>
          <div class="bento-hero-temp-row">
            <span class="bento-hero-temp tabular-nums">${esc(fmt(temp, 1))}${temp == null ? "" : "°C"}</span>
            ${deltaBadge(tDelta, "°C")}
          </div>
        </div>
        <div class="bento-hero-side">
          <div class="bento-hero-range tabular-nums">
            <span>Thấp hôm nay: <strong>${esc(hiLo(sT.min))}</strong></span>
            <span>Cao hôm nay: <strong>${esc(hiLo(sT.max))}</strong></span>
          </div>
          <span class="bento-status-pill is-info tabular-nums">${miniIcon("rain")}<span>Mưa 1h gần nhất: ${esc(fmt(rain1h, 1))}${rain1h == null ? "" : " mm"}</span></span>
        </div>
      </div>
      <div class="bento-grid-3">${pageCards.join("")}</div>
      ${pagerHtml}
    </div>`;
  }

  /* --- 9-Day Forecast Workspace --- */
  const FORECAST_CHARTS = [
    { key: "temp_dew", title: "Nhiệt độ & Điểm sương (°C)" },
    { key: "rain", title: "Lượng mưa (mm)" },
    { key: "wind", title: "Tốc độ & Hướng gió (km/h)" },
    { key: "humidity_cloud", title: "Độ ẩm & Độ che phủ mây (%)" },
    { key: "pressure", title: "Áp suất khí quyển (hPa)" },
    { key: "uv", title: "Chỉ số UV" },
  ];

  function renderForecastNineDayHtml(met, meta, rangeDays = 9) {
    const active = [1, 3, 7, 9].includes(Number(rangeDays)) ? Number(rangeDays) : 9;
    const pills = [[1, "Hôm nay"], [3, "3 ngày"], [7, "7 ngày"], [9, "9 ngày"]]
      .map(([d, lbl]) => `<button type="button" class="fc-range-pill${d === active ? " active" : ""}" data-fc-range="${d}" aria-pressed="${d === active}">${esc(lbl)}</button>`).join("");
    const cards = FORECAST_CHARTS.map((c) => `<div class="fc-nine-card" data-fc-chart-card="${c.key}"><div class="fc-nine-card-head"><span>${esc(c.title)}</span><span class="kpi-sub tabular-nums" data-fc-summary="${c.key}">-</span></div><div class="fc-nine-canvas-wrap"><canvas class="fc-nine-canvas" data-fc-canvas="${c.key}" role="img" aria-label="${esc(c.title)} (${active} ngày)"></canvas><div class="fc-nine-tooltip" data-fc-tooltip="${c.key}"></div></div></div>`).join("");
    return `<div class="fc-nine-wrap" data-fc-range-active="${active}"><div class="fc-nine-toolbar"><div class="fc-range-pills" role="group" aria-label="Phạm vi dự báo">${pills}</div><div class="fc-nine-legend"><span class="fc-legend-item"><span class="fc-legend-swatch is-night" aria-hidden="true"></span><span>Ban đêm</span></span><span class="fc-legend-item"><span class="fc-legend-swatch is-midnight" aria-hidden="true"></span><span>00:00</span></span><span class="fc-legend-item"><span class="fc-legend-swatch is-6h" aria-hidden="true"></span><span>6h từ đây</span></span></div></div><div class="fc-nine-grid">${cards}</div></div>`;
  }

  function readCssColors() {
    const cs = getComputedStyle(document.documentElement);
    const g = (k, fb) => cs.getPropertyValue(k).trim() || fb;
    return {
      surface: g("--surface", "#0f1714"), border: g("--border", "rgba(148,198,170,0.14)"),
      textSoft: g("--text-soft", "#cbd8d2"), muted: g("--muted", "#8fa399"),
      ok: g("--ok", "#22c55e"), warn: g("--warn", "#eab308"),
      sky: g("--bento-sky", "#38bdf8"), indigo: g("--bento-indigo", "#818cf8"),
      amber: g("--bento-amber", "#f59e0b"), teal: g("--bento-teal", "#2dd4bf"),
      nightBand: g("--bento-night-band", "rgba(15,23,42,0.34)"),
      dayDivider: g("--bento-day-divider", "rgba(203,216,210,0.34)"),
      marker6h: g("--bento-marker-6h", "#38bdf8"),
      sprayBand: g("--bento-spray-band", "rgba(34,197,94,0.14)"),
    };
  }

  function renderDeltaTSprayBand(ctx, geom, yOf, colors) {
    if (!ctx || !geom || typeof yOf !== "function") return;
    const c = colors || readCssColors();
    const yH = clamp(yOf(8), geom.padT, geom.padT + geom.ch), yL = clamp(yOf(2), geom.padT, geom.padT + geom.ch);
    if (yL <= yH) return;
    ctx.save();
    ctx.fillStyle = c.sprayBand;
    ctx.fillRect(geom.padL, yH, geom.cw, yL - yH);
    ctx.fillStyle = c.ok; ctx.font = "600 9.5px system-ui"; ctx.textAlign = "right";
    ctx.fillText("2–8°C Lý tưởng", geom.padL + geom.cw - 4, Math.max(geom.padT + 10, yH + 11));
    ctx.restore();
  }

  function drawOverlays(ctx, steps, meta, xOfMs, tMin, tMax, padL, padT, cw, ch, colors) {
    const nights = [];
    if (Array.isArray(meta?.night_bands) && meta.night_bands.length) {
      meta.night_bands.forEach((b) => {
        const s = parseTsMs(b.start_utc || b.start), e = parseTsMs(b.end_utc || b.end);
        if (isFinite(s) && isFinite(e) && e > s) nights.push([s, e]);
      });
    } else {
      let start = null;
      steps.forEach((st, i) => {
        const night = Boolean(st.is_night) || String(st.symbol || "").toLowerCase().includes("night");
        if (night && start == null) start = st._ms;
        if (!night && start != null) { nights.push([start, st._ms]); start = null; }
        else if (night && i === steps.length - 1 && start != null) nights.push([start, st._ms + (Number(st.interval_hours) || 1) * 3600000]);
      });
    }
    const dividers = [];
    if (Array.isArray(meta?.day_dividers_utc) && meta.day_dividers_utc.length) {
      meta.day_dividers_utc.forEach((raw) => { const ms = parseTsMs(raw); if (isFinite(ms) && ms >= tMin && ms <= tMax) dividers.push(ms); });
    } else {
      for (let i = 1; i < steps.length; i++) {
        const dPrev = Math.floor((steps[i - 1]._ms + VN_MS) / 86400000), dCur = Math.floor((steps[i]._ms + VN_MS) / 86400000);
        if (dCur !== dPrev) dividers.push(dCur * 86400000 - VN_MS);
      }
    }
    let transMs = meta?.transition_6h_utc ? parseTsMs(meta.transition_6h_utc) : NaN;
    if (!isFinite(transMs)) { const hit = steps.find((s) => Number(s.interval_hours || 1) >= 6); if (hit) transMs = hit._ms; }

    ctx.save();
    ctx.fillStyle = colors.nightBand;
    nights.forEach(([s, e]) => {
      const x1 = clamp(xOfMs(s), padL, padL + cw), x2 = clamp(xOfMs(e), padL, padL + cw);
      if (x2 > x1) ctx.fillRect(x1, padT, x2 - x1, ch);
    });
    ctx.setLineDash([4, 4]); ctx.strokeStyle = colors.dayDivider; ctx.lineWidth = 1;
    dividers.forEach((ms) => {
      const x = xOfMs(ms);
      if (x > padL + 1 && x < padL + cw - 1) { ctx.beginPath(); ctx.moveTo(x, padT); ctx.lineTo(x, padT + ch); ctx.stroke(); }
    });
    ctx.setLineDash([]);
    if (isFinite(transMs) && transMs >= tMin && transMs <= tMax) {
      const tx = xOfMs(transMs);
      ctx.strokeStyle = colors.marker6h; ctx.lineWidth = 1.6;
      ctx.beginPath(); ctx.moveTo(tx, padT); ctx.lineTo(tx, padT + ch); ctx.stroke();
      ctx.fillStyle = colors.marker6h; ctx.font = "700 9.5px system-ui";
      ctx.textAlign = tx > padL + cw - 54 ? "right" : "left";
      ctx.fillText("6h từ đây", tx + (tx > padL + cw - 54 ? -4 : 4), padT + 11);
    }
    ctx.restore();
  }

  function mountForecastNineDayCharts(containerEl, met, meta, rangeDays = 9) {
    if (!containerEl) return;
    const raw = Array.isArray(met?.steps) ? met.steps : [];
    const curIdx = clamp(Number(met?.current_step_index || 0), 0, Math.max(0, raw.length - 1));
    const all = raw.slice(curIdx).map((s) => ({ ...s, _ms: parseTsMs(s.time_utc || s.time_local) })).filter((s) => isFinite(s._ms));
    const days = [1, 3, 7, 9].includes(Number(rangeDays)) ? Number(rangeDays) : 9;
    const steps = all.filter((s) => s._ms <= (all.length ? all[0]._ms : Date.now()) + days * 86400000);
    const c = readCssColors();

    const configs = {
      temp_dew: { series: [{ label: "Nhiệt độ", unit: "°C", color: c.amber, get: (s) => num(s.temperature) }, { label: "Điểm sương", unit: "°C", color: c.ok, get: (s) => num(s.dew_point) }] },
      rain: { bar: true, series: [{ label: "Mưa", unit: "mm", color: c.sky, get: (s) => num(s.precipitation_1h ?? ((s.interval_hours || 1) >= 6 ? s.precipitation_6h : null)) }] },
      wind: { windArrows: true, series: [{ label: "Gió TB", unit: "km/h", color: c.teal, get: (s) => num(s.wind_speed) }] },
      humidity_cloud: { min: 0, max: 100, series: [{ label: "Độ ẩm", unit: "%", color: c.sky, get: (s) => num(s.humidity) }, { label: "Mây", unit: "%", color: c.muted, get: (s) => num(s.cloud_cover) }] },
      pressure: { series: [{ label: "Áp suất", unit: "hPa", color: c.indigo, get: (s) => num(s.pressure) }] },
      uv: { min: 0, series: [{ label: "UV", unit: "", color: c.warn, get: (s) => num(s.uv_index) }] },
    };

    Object.entries(configs).forEach(([key, cfg]) => {
      const canvas = containerEl.querySelector(`[data-fc-canvas="${key}"]`);
      const tooltip = containerEl.querySelector(`[data-fc-tooltip="${key}"]`);
      const summary = containerEl.querySelector(`[data-fc-summary="${key}"]`);
      if (!canvas) return;
      const dpr = window.devicePixelRatio || 1;
      const w = Math.max(240, Math.floor(canvas.parentElement?.clientWidth || 360)), h = 210;
      canvas.width = Math.round(w * dpr); canvas.height = Math.round(h * dpr);
      const ctx = canvas.getContext("2d");
      const vals = cfg.series.flatMap((sr) => steps.map(sr.get).filter((v) => v != null));
      if (summary) {
        const dec = key === "pressure" || key === "humidity_cloud" ? 0 : 1;
        summary.textContent = vals.length ? `${Math.min(...vals).toFixed(dec)} – ${Math.max(...vals).toFixed(dec)} ${cfg.series[0].unit}`.trim() : "-";
      }
      const padL = 42, padR = 14, padT = 20, padB = 26, cw = w - padL - padR, ch = h - padT - padB;
      const draw = (hi = -1) => {
        ctx.setTransform(dpr, 0, 0, dpr, 0, 0); ctx.clearRect(0, 0, w, h);
        if (!steps.length || !vals.length) {
          ctx.fillStyle = c.muted; ctx.font = "12px system-ui"; ctx.fillText("Chưa có dữ liệu dự báo", 16, h / 2); return;
        }
        const tMin = steps[0]._ms, tMax = steps.length > 1 ? steps[steps.length - 1]._ms : tMin + 3600000;
        const xOfMs = (ms) => padL + ((ms - tMin) / Math.max(1, tMax - tMin)) * cw;
        let yMin = cfg.bar ? 0 : (cfg.min ?? Math.min(...vals)), yMax = cfg.max ?? Math.max(...vals);
        if (Math.abs(yMax - yMin) < 0.1) { yMin -= 1; yMax += 1; }
        else { const p = (yMax - yMin) * 0.15; if (!cfg.bar && cfg.min == null) yMin -= p; if (cfg.max == null) yMax += p; }
        const yOf = (v) => padT + ch - ((v - yMin) / (yMax - yMin)) * ch;

        drawOverlays(ctx, steps, meta, xOfMs, tMin, tMax, padL, padT, cw, ch, c);
        ctx.strokeStyle = c.border; ctx.lineWidth = 1; ctx.font = "10px system-ui"; ctx.textAlign = "right";
        for (let g = 0; g <= 3; g++) {
          const y = padT + (g / 3) * ch, lv = yMax - (g / 3) * (yMax - yMin);
          ctx.beginPath(); ctx.moveTo(padL, y); ctx.lineTo(padL + cw, y); ctx.stroke();
          ctx.fillStyle = c.muted; ctx.fillText(Math.abs(lv) >= 100 ? lv.toFixed(0) : lv.toFixed(1), padL - 5, y + 3);
        }
        ctx.textAlign = "center";
        const ticks = Math.min(steps.length, w < 420 ? 4 : 5);
        let lastTickX = -999;
        for (let i = 0; i < ticks; i++) {
          const st = steps[Math.round((i / Math.max(1, ticks - 1)) * (steps.length - 1))];
          const tx = clamp(xOfMs(st._ms), padL + 18, padL + cw - 18);
          if (tx - lastTickX < 42) continue;
          lastTickX = tx;
          ctx.fillStyle = c.muted;
          ctx.fillText(days <= 1 ? fmtShortVN(st._ms, true) : fmtDayVN(st._ms), tx, h - 8);
        }
        if (cfg.bar) {
          const sr = cfg.series[0], bw = clamp((cw / Math.max(1, steps.length)) * 0.65, 3, 18);
          steps.forEach((st) => {
            const v = sr.get(st); if (v == null) return;
            const x = xOfMs(st._ms), y = yOf(v);
            ctx.fillStyle = sr.color; ctx.fillRect(x - bw / 2, y, bw, Math.max(v > 0 ? 2 : 0, padT + ch - y));
            if (v > 0 && bw >= 6) { ctx.fillStyle = c.textSoft; ctx.font = "9px system-ui"; ctx.fillText(v >= 10 ? v.toFixed(0) : v.toFixed(1), x, Math.max(padT + 9, y - 3)); }
          });
        } else {
          cfg.series.forEach((sr) => {
            ctx.save(); ctx.strokeStyle = sr.color; ctx.lineWidth = 2; ctx.beginPath();
            let on = false;
            steps.forEach((st) => { const v = sr.get(st); if (v == null) { on = false; return; } if (!on) { ctx.moveTo(xOfMs(st._ms), yOf(v)); on = true; } else ctx.lineTo(xOfMs(st._ms), yOf(v)); });
            ctx.stroke(); ctx.restore();
          });
          if (cfg.windArrows) {
            const step = Math.max(1, Math.ceil(steps.length / 12));
            steps.forEach((st, i) => {
              const v = cfg.series[0].get(st), d = num(st.wind_direction);
              if (v == null || d == null || (i % step !== 0 && i !== steps.length - 1)) return;
              ctx.save(); ctx.translate(xOfMs(st._ms), clamp(yOf(v) - 11, padT + 8, padT + ch - 8)); ctx.rotate(((d + 180) * Math.PI) / 180);
              ctx.strokeStyle = c.textSoft; ctx.lineWidth = 1.4; ctx.beginPath();
              ctx.moveTo(0, 4); ctx.lineTo(0, -4); ctx.moveTo(-2.5, -1.5); ctx.lineTo(0, -4.5); ctx.lineTo(2.5, -1.5); ctx.stroke(); ctx.restore();
            });
          }
        }
        if (hi >= 0 && hi < steps.length) {
          const hx = xOfMs(steps[hi]._ms);
          ctx.save(); ctx.setLineDash([3, 3]); ctx.strokeStyle = c.textSoft; ctx.beginPath(); ctx.moveTo(hx, padT); ctx.lineTo(hx, padT + ch); ctx.stroke(); ctx.restore();
          cfg.series.forEach((sr) => {
            const v = sr.get(steps[hi]); if (v == null) return;
            ctx.fillStyle = sr.color; ctx.strokeStyle = c.surface; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.arc(hx, yOf(v), 4, 0, Math.PI * 2); ctx.fill(); ctx.stroke();
          });
        }
      };
      draw(-1);
      const onMove = (ev) => {
        if (!steps.length) return;
        const rect = canvas.getBoundingClientRect(), pt = ev.touches?.[0] || ev, mx = pt.clientX - rect.left;
        const tMin = steps[0]._ms, tMax = steps.length > 1 ? steps[steps.length - 1]._ms : tMin + 3600000;
        const target = tMin + clamp((mx - padL) / Math.max(1, cw), 0, 1) * (tMax - tMin);
        let best = 0, bestD = Infinity;
        steps.forEach((st, i) => { const d = Math.abs(st._ms - target); if (d < bestD) { bestD = d; best = i; } });
        draw(best);
        if (tooltip) {
          const st = steps[best], iv = Number(st.interval_hours || 1) >= 6 ? "6h" : "1h";
          const nt = (st.is_night || String(st.symbol || "").toLowerCase().includes("night")) ? " · Đêm" : "";
          const rows = cfg.series.map((sr) => { const v = sr.get(st); return `<div>${esc(sr.label)}: <strong>${v == null ? "-" : `${v.toFixed(1)} ${sr.unit}`.trim()}</strong></div>`; }).join("");
          const dirLine = cfg.windArrows && num(st.wind_direction) != null ? `<div>Hướng: <strong>${esc(dirInfo(st.wind_direction).labelVi)} (${Math.round(num(st.wind_direction))}°)</strong></div>` : "";
          tooltip.innerHTML = `<div style="font-weight:700;margin-bottom:2px;">${esc(fmtShortVN(st._ms))} (${iv}${nt})</div>${rows}${dirLine}`;
          tooltip.style.display = "block"; tooltip.style.left = `${clamp(mx + 12, 6, Math.max(6, w - 185))}px`; tooltip.style.top = "10px";
        }
      };
      const onLeave = () => { draw(-1); if (tooltip) tooltip.style.display = "none"; };
      canvas.onmousemove = onMove; canvas.ontouchmove = onMove; canvas.onmouseleave = onLeave; canvas.ontouchend = onLeave;
    });
  }

  return { esc, renderSparklineSVG, renderWindCompassSVG, renderUVArcSVG, renderWeatherBentoHtml, setWeatherBentoPage, renderForecastNineDayHtml, mountForecastNineDayCharts, renderDeltaTSprayBand };
})();
