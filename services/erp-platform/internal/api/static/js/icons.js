// Pure Lucide icon + color-coded weather symbol mapping for AxisTech ISO ERP.
window.ERPIcons = (() => {
  const DEVICE_ICONS = {
    SOIL_MOISTURE: "droplets",
    SOILPROBE: "sprout",
    TEMP_HUMIDITY: "thermometer-sun",
    WEATHER_STATION: "cloud-sun-rain",
    RAIN_GAUGE: "cloud-rain",
    SOLAR_GATEWAY: "radio-tower",
    IRRIGATION_VALVE: "gauge",
    GATEWAY: "router",
    WATER_LEVEL: "waves",
  };

  const ASSET_ICONS = {
    TRACTOR: "tractor",
    PUMP: "droplet",
    PUMP_STATION: "droplet",
    SILO: "warehouse",
    WAREHOUSE: "warehouse",
    DRONE: "plane",
    GREENHOUSE: "trees",
    FIELD: "map-pinned",
    WEATHER_STATION: "cloud-sun",
    SENSOR: "cpu",
  };

  function deviceName(sourceCode = "") {
    const code = String(sourceCode || "").toUpperCase();
    for (const [key, icon] of Object.entries(DEVICE_ICONS)) {
      if (code.includes(key)) return icon;
    }
    if (code.includes("SOIL")) return "sprout";
    if (code.includes("WEATHER") || code.includes("MET")) return "cloud-sun-rain";
    if (code.includes("VALVE") || code.includes("PUMP")) return "gauge";
    if (code.includes("GATEWAY")) return "radio-tower";
    return "cpu";
  }

  function assetName(assetType = "") {
    const type = String(assetType || "").toUpperCase();
    for (const [key, icon] of Object.entries(ASSET_ICONS)) {
      if (type.includes(key)) return icon;
    }
    return "tractor";
  }

  function vendorName(id = "") {
    const k = String(id || "").toLowerCase();
    if (k.includes("demo")) return "layers";
    return "building-2";
  }

  function getWeatherSymbolMeta(symbol = "") {
    const raw = String(symbol || "").trim();
    if (!raw) {
      return {
        icon: "",
        label: "-",
        color: "#64748b",
        bg: "transparent",
        border: "transparent",
        empty: true,
      };
    }
    const s = raw.toLowerCase();
    const isNight = s.includes("_night") || s.endsWith("night");

    if (s.includes("thunder")) {
      return {
        icon: "cloud-lightning",
        label: "Dông sét",
        color: "#c084fc",
        bg: "rgba(192, 132, 252, 0.16)",
        border: "rgba(192, 132, 252, 0.42)",
      };
    }
    if (s.includes("lightrainshowers")) {
      return {
        icon: isNight ? "cloud-moon-rain" : "cloud-sun-rain",
        label: "Mưa rào nhẹ",
        color: "#38bdf8",
        bg: "rgba(56, 189, 248, 0.16)",
        border: "rgba(56, 189, 248, 0.40)",
      };
    }
    if (s.includes("heavyrain")) {
      return {
        icon: "cloud-rain-wind",
        label: "Mưa lớn",
        color: "#0ea5e9",
        bg: "rgba(14, 165, 233, 0.16)",
        border: "rgba(14, 165, 233, 0.42)",
      };
    }
    if (s.includes("rainshowers")) {
      return {
        icon: isNight ? "cloud-moon-rain" : "cloud-sun-rain",
        label: "Mưa rào",
        color: "#0ea5e9",
        bg: "rgba(14, 165, 233, 0.16)",
        border: "rgba(14, 165, 233, 0.42)",
      };
    }
    if (s.includes("lightrain") || s.includes("drizzle")) {
      return {
        icon: "cloud-rain",
        label: "Mưa nhẹ",
        color: "#38bdf8",
        bg: "rgba(56, 189, 248, 0.16)",
        border: "rgba(56, 189, 248, 0.40)",
      };
    }
    if (s.includes("rain") || s.includes("sleet")) {
      return {
        icon: "cloud-rain",
        label: "Có mưa",
        color: "#38bdf8",
        bg: "rgba(56, 189, 248, 0.16)",
        border: "rgba(56, 189, 248, 0.40)",
      };
    }
    if (s.includes("snow")) {
      return {
        icon: "snowflake",
        label: "Tuyết rơi",
        color: "#67e8f9",
        bg: "rgba(103, 232, 249, 0.16)",
        border: "rgba(103, 232, 249, 0.42)",
      };
    }
    if (s.includes("fog")) {
      return {
        icon: "cloud-fog",
        label: "Sương mù",
        color: "#94a3b8",
        bg: "rgba(148, 163, 184, 0.16)",
        border: "rgba(148, 163, 184, 0.40)",
      };
    }
    if (s.includes("clear")) {
      return isNight
        ? {
            icon: "moon-star",
            label: "Đêm quang",
            color: "#818cf8",
            bg: "rgba(129, 140, 248, 0.16)",
            border: "rgba(129, 140, 248, 0.40)",
          }
        : {
            icon: "sun",
            label: "Trời quang",
            color: "#f59e0b",
            bg: "rgba(245, 158, 11, 0.16)",
            border: "rgba(245, 158, 11, 0.42)",
          };
    }
    if (s.includes("fair")) {
      return isNight
        ? {
            icon: "cloud-moon",
            label: "Đêm ít mây",
            color: "#a78bfa",
            bg: "rgba(167, 139, 250, 0.16)",
            border: "rgba(167, 139, 250, 0.40)",
          }
        : {
            icon: "cloud-sun",
            label: "Ít mây",
            color: "#fbbf24",
            bg: "rgba(251, 191, 36, 0.16)",
            border: "rgba(251, 191, 36, 0.40)",
          };
    }
    if (s.includes("partly")) {
      return isNight
        ? {
            icon: "cloud-moon",
            label: "Đêm có mây",
            color: "#a78bfa",
            bg: "rgba(167, 139, 250, 0.16)",
            border: "rgba(167, 139, 250, 0.40)",
          }
        : {
            icon: "cloud-sun",
            label: "Có mây",
            color: "#fbbf24",
            bg: "rgba(251, 191, 36, 0.16)",
            border: "rgba(251, 191, 36, 0.40)",
          };
    }
    if (s.includes("cloud")) {
      return {
        icon: "cloud",
        label: "Nhiều mây",
        color: "#64748b",
        bg: "rgba(100, 116, 139, 0.16)",
        border: "rgba(100, 116, 139, 0.40)",
      };
    }
    return {
      icon: "cloud-sun",
      label: raw,
      color: "#38bdf8",
      bg: "rgba(56, 189, 248, 0.14)",
      border: "rgba(56, 189, 248, 0.36)",
    };
  }

  function iconHtml(name, size = 18, extraClass = "") {
    const safeName = String(name || "cpu").replace(/[^a-z0-9-]/gi, "");
    const cls = extraClass ? ` ${extraClass}` : "";
    return `<i data-lucide="${safeName}" class="lucide-icon${cls}" style="width:${size}px;height:${size}px"></i>`;
  }

  function weatherSymbolHtml(symbol = "", size = 24) {
    const meta = getWeatherSymbolMeta(symbol);
    if (meta.empty) return `<span class="muted">-</span>`;
    const pad = Math.max(6, Math.round(size * 0.34));
    return `<span class="weather-sym-chip" title="${meta.label}" style="color:${meta.color};background:${meta.bg};border-color:${meta.border};padding:${pad}px;">
      ${iconHtml(meta.icon, size)}
    </span>`;
  }

  function weatherSymbolBadgeHtml(symbol = "") {
    const meta = getWeatherSymbolMeta(symbol);
    if (meta.empty) return `<span class="muted">-</span>`;
    return `<span class="weather-sym-badge" title="${meta.label}" style="color:${meta.color};background:${meta.bg};border-color:${meta.border};">
      ${iconHtml(meta.icon, 14)}
      <span>${meta.label}</span>
    </span>`;
  }

  function deviceIconHtml(sourceCode = "", size = 20, extraClass = "") {
    return iconHtml(deviceName(sourceCode), size, extraClass);
  }

  function assetIconHtml(assetType = "", size = 20, extraClass = "") {
    return iconHtml(assetName(assetType), size, extraClass);
  }

  function vendorIconHtml(vendorId = "", size = 20, extraClass = "") {
    return iconHtml(vendorName(vendorId), size, extraClass);
  }

  const METRIC_META = {
    temperature: { label: "Nhiệt độ không khí", tooltip: "Nhiệt độ môi trường không khí" },
    air_temperature: { label: "Nhiệt độ không khí", tooltip: "Nhiệt độ môi trường không khí" },
    feels_like: { label: "Nhiệt độ cảm nhận", tooltip: "Nhiệt độ cảm nhận thực tế" },
    atmos_pressure: { label: "Áp suất khí quyển", tooltip: "Áp suất khí quyển tại trạm" },
    pressure: { label: "Áp suất khí quyển", tooltip: "Áp suất khí quyển tại trạm" },
    msl_pressure: { label: "Áp suất mực nước biển", tooltip: "Áp suất quy chuẩn mực nước biển (MSLP)" },
    humidity: { label: "Độ ẩm tương đối", tooltip: "Độ ẩm không khí tương đối" },
    relative_humidity: { label: "Độ ẩm tương đối", tooltip: "Độ ẩm không khí tương đối" },
    delta_t: { label: "Chỉ số Delta-T (Bốc hơi)", tooltip: "Chênh lệch nhiệt độ Delta-T (Đánh giá mức bốc hơi)" },
    dew_point: { label: "Điểm sương", tooltip: "Nhiệt độ điểm sương" },
    wind_speed: { label: "Tốc độ gió TB", tooltip: "Tốc độ gió trung bình" },
    wind_speed_min: { label: "Tốc độ gió nhỏ nhất", tooltip: "Tốc độ gió cực tiểu" },
    wind_speed_max: { label: "Tốc độ gió lớn nhất", tooltip: "Tốc độ gió cực đại" },
    wind_gust: { label: "Gió giật", tooltip: "Tốc độ gió giật cực đại" },
    wind_direction: { label: "Hướng gió", tooltip: "Hướng gió thổi" },
    wind_dir_var: { label: "Độ biến thiên hướng gió", tooltip: "Độ lệch chuẩn hướng gió" },
    solar_radiation: { label: "Bức xạ mặt trời", tooltip: "Cường độ bức xạ mặt trời" },
    uv_index: { label: "Chỉ số UV", tooltip: "Chỉ số tia cực tím (UV)" },
    rainfall: { label: "Lượng mưa", tooltip: "Lượng mưa đo được" },
    rainfall_1h: { label: "Lượng mưa theo giờ", tooltip: "Lượng mưa đo được trong từng khung 1 giờ (Hourly Rainfall)" },
    precipitation_1h: { label: "Lượng mưa", tooltip: "Lượng mưa dự báo" },
    precipitation_6h: { label: "Lượng mưa (6 giờ)", tooltip: "Lượng mưa dự báo trong 6 giờ" },
    rainfall_total: { label: "Lượng mưa tích lũy", tooltip: "Tổng lượng mưa tích lũy" },
    rainfall_last_24hrs: { label: "Lượng mưa 24 giờ qua", tooltip: "Lượng mưa trong 24 giờ gần nhất" },
    cloud_cover: { label: "Độ che phủ mây", tooltip: "Tỷ lệ mây che phủ bầu trời" },
    battery: { label: "Nguồn pin", tooltip: "Điện áp / Trạng thái pin thiết bị" },
    battery_pct: { label: "Mức pin", tooltip: "Trạng thái / Dung lượng pin thiết bị" },
    battery_level: { label: "Mức pin", tooltip: "Trạng thái / Dung lượng pin thiết bị" },
    battery_voltage: { label: "Điện áp pin", tooltip: "Điện áp nguồn pin thiết bị" },
    solar_voltage: { label: "Điện áp pin mặt trời", tooltip: "Điện áp tấm sạc năng lượng mặt trời" },
    signal_strength_dbm: { label: "Cường độ tín hiệu (RSSI)", tooltip: "Cường độ tín hiệu thu sóng (RSSI)" },
    rssi: { label: "Cường độ tín hiệu (RSSI)", tooltip: "Cường độ tín hiệu thu sóng (RSSI)" },
    moisture: { label: "Độ ẩm đất", tooltip: "Độ ẩm thể tích tầng đất" },
    vic: { label: "Độ dẫn điện đất (VIC)", tooltip: "Chỉ số độ dẫn điện / ion thể tích đất (VIC)" },
    soil_temperature: { label: "Nhiệt độ đất", tooltip: "Nhiệt độ tầng đất đo từ cảm biến" },
    water_volume: { label: "Lưu lượng nước", tooltip: "Lưu lượng dòng chảy qua cảm biến" },
    cumulative_water: { label: "Tổng lượng nước tích lũy", tooltip: "Tổng thể tích nước tích lũy qua trạm" },
    water_level: { label: "Mực nước", tooltip: "Cao độ / Mực nước đo được" },
    ph: { label: "Độ pH đất", tooltip: "Chỉ số độ pH đất / nước" },
    ec: { label: "Độ dẫn điện (EC)", tooltip: "Độ dẫn điện dung dịch đất (EC)" },
    salinity: { label: "Độ mặn đất", tooltip: "Nồng độ muối / Độ mặn trong đất" },
    nitrogen: { label: "Đạm (N)", tooltip: "Hàm lượng Đạm (Nitơ) khả dụng" },
    phosphorus: { label: "Lân (P)", tooltip: "Hàm lượng Lân (Phốt pho) khả dụng" },
    potassium: { label: "Kali (K)", tooltip: "Hàm lượng Kali khả dụng" },
    weather_symbol: { label: "Biểu tượng thời tiết", tooltip: "Trạng thái thời tiết tổng hợp" },
  };

  function getMetricMeta(rawKey, depthLevel = 0) {
    const raw = String(rawKey || "").trim();
    if (!raw) return { key: "", label: "-", tooltip: "" };
    let normalized = raw
      .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
      .toLowerCase()
      .replace(/[\s-]+/g, "_");
    let depth = Number(depthLevel) || 0;
    const depthMatch = normalized.match(/^(.*)_d(\d+)$/);
    if (depthMatch) {
      normalized = depthMatch[1];
      if (!depth) depth = Number(depthMatch[2]) || 0;
    }
    const base = METRIC_META[normalized] || {
      label: raw.replace(/_/g, " "),
      tooltip: raw.replace(/_/g, " "),
    };
    if (depth > 0) {
      const depthCmMap = { 1: "10 cm", 2: "20 cm", 3: "30 cm", 4: "40 cm", 5: "50 cm", 6: "60 cm" };
      const depthTag = depthCmMap[depth] || `Tầng ${depth}`;
      if (normalized === "temperature" || normalized === "air_temperature" || normalized === "soil_temperature") {
        return {
          key: normalized,
          label: `Nhiệt độ đất (${depthTag})`,
          tooltip: `Nhiệt độ tầng đất ở độ sâu ${depthTag}`,
        };
      }
      return {
        key: normalized,
        label: `${base.label} (${depthTag})`,
        tooltip: `${base.tooltip} ở độ sâu ${depthTag}`,
      };
    }
    return { key: normalized, label: base.label, tooltip: base.tooltip };
  }

  function refresh(root = document) {
    if (window.lucide && typeof window.lucide.createIcons === "function") {
      try {
        window.lucide.createIcons({ root });
      } catch (_) {
        window.lucide.createIcons();
      }
    }
  }

  const WIND_DIRS_16 = [
    { code: "N", shortVi: "B", vi: "Bắc", icon: "arrow-up" },
    { code: "NNE", shortVi: "BĐB", vi: "Bắc Đông Bắc", icon: "arrow-up-right" },
    { code: "NE", shortVi: "ĐB", vi: "Đông Bắc", icon: "arrow-up-right" },
    { code: "ENE", shortVi: "ĐĐB", vi: "Đông Đông Bắc", icon: "arrow-up-right" },
    { code: "E", shortVi: "Đ", vi: "Đông", icon: "arrow-right" },
    { code: "ESE", shortVi: "ĐĐN", vi: "Đông Đông Nam", icon: "arrow-down-right" },
    { code: "SE", shortVi: "ĐN", vi: "Đông Nam", icon: "arrow-down-right" },
    { code: "SSE", shortVi: "NĐN", vi: "Nam Đông Nam", icon: "arrow-down-right" },
    { code: "S", shortVi: "N", vi: "Nam", icon: "arrow-down" },
    { code: "SSW", shortVi: "NTN", vi: "Nam Tây Nam", icon: "arrow-down-left" },
    { code: "SW", shortVi: "TN", vi: "Tây Nam", icon: "arrow-down-left" },
    { code: "WSW", shortVi: "TTN", vi: "Tây Tây Nam", icon: "arrow-down-left" },
    { code: "W", shortVi: "T", vi: "Tây", icon: "arrow-left" },
    { code: "WNW", shortVi: "TTB", vi: "Tây Tây Bắc", icon: "arrow-up-left" },
    { code: "NW", shortVi: "TB", vi: "Tây Bắc", icon: "arrow-up-left" },
    { code: "NNW", shortVi: "BTB", vi: "Bắc Tây Bắc", icon: "arrow-up-left" },
  ];

  const METRIC_DISPLAY_ORDER = [
    ["temperature", "air_temperature"],
    ["humidity", "relative_humidity"],
    ["rainfall_1h"],
    ["rainfall_last_24hrs", "rainfall_24h"],
    ["rainfall_total", "rainfall", "precipitation_1h"],
    ["wind_direction"],
    ["wind_gust"],
    ["wind_speed"],
    ["atmos_pressure", "pressure"],
    ["msl_pressure"],
    ["dew_point"],
    ["solar_radiation"],
    ["uv_index"],
    ["delta_t"],
    ["signal_strength_dbm", "rssi"],
    ["battery_pct", "battery_level", "battery"],
  ];

  function metricRank(rawKey) {
    const key = String(rawKey || "")
      .trim()
      .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
      .toLowerCase()
      .replace(/[\s-]+/g, "_")
      .replace(/_d\d+$/, "");
    for (let i = 0; i < METRIC_DISPLAY_ORDER.length; i++) {
      if (METRIC_DISPLAY_ORDER[i].includes(key)) return i;
    }
    return 999;
  }

  function sortMetrics(keys) {
    return [...(keys || [])].sort((a, b) => {
      const ra = metricRank(a);
      const rb = metricRank(b);
      if (ra !== rb) return ra - rb;
      return String(a).localeCompare(String(b));
    });
  }

  function windDirectionInfo(degVal) {
    const num = Number(degVal);
    if (!isFinite(num)) return { deg: null, cardinal: "-", shortVi: "-", labelVi: "Không rõ", icon: "compass" };
    const norm = ((num % 360) + 360) % 360;
    const idx = Math.round(norm / 22.5) % 16;
    const entry = WIND_DIRS_16[idx] || WIND_DIRS_16[0];
    return { deg: Math.round(norm), cardinal: entry.code, shortVi: entry.shortVi, labelVi: entry.vi, icon: entry.icon };
  }

  function escapeHtml(val) {
    return String(val ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function windDirectionBadgeHtml(degVal) {
    const info = windDirectionInfo(degVal);
    if (info.deg == null) return `<span class="wind-dir-badge">-</span>`;
    return `<span class="wind-dir-badge" title="${escapeHtml(`${info.deg}° · ${info.labelVi} (${info.cardinal})`)}" data-cardinal="${escapeHtml(info.cardinal)}"><span class="wind-dir-arrow" style="transform:rotate(${info.deg}deg);" aria-hidden="true">${iconHtml("arrow-up", 13)}</span><span class="tabular-nums">${info.deg}° · ${escapeHtml(info.labelVi)}</span></span>`;
  }

  return {
    deviceName,
    assetName,
    vendorName,
    getWeatherSymbolMeta,
    weatherSymbolHtml,
    weatherSymbolBadgeHtml,
    getMetricMeta,
    METRIC_DISPLAY_ORDER,
    sortMetrics,
    windDirectionInfo,
    windDirectionBadgeHtml,
    iconHtml,
    deviceIconHtml,
    assetIconHtml,
    vendorIconHtml,
    refresh,
  };
})();

window.ERPTime = (() => {
  const VN_OFFSET_MS = 7 * 60 * 60 * 1000;
  const pad = (n) => String(n).padStart(2, "0");

  function parseToDate(raw) {
    if (raw == null || raw === "") return null;
    if (raw instanceof Date) return isNaN(raw.getTime()) ? null : raw;
    if (typeof raw === "number") {
      const d = new Date(raw);
      return isNaN(d.getTime()) ? null : d;
    }
    let s = String(raw).trim();
    if (!s || s === "NO_DATA" || s === "-") return null;
    if (/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}/.test(s)) s = s.replace(" ", "T");
    // Treat naive ISO timestamps (no Z or +/-HH:MM offset) as UTC
    if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/.test(s) && !/(Z|[+-]\d{2}:?\d{2})$/i.test(s)) {
      s += "Z";
    }
    const d = new Date(s);
    return isNaN(d.getTime()) ? null : d;
  }

  function toVnParts(raw) {
    const d = parseToDate(raw);
    if (!d) return null;
    const vn = new Date(d.getTime() + VN_OFFSET_MS);
    return {
      y: vn.getUTCFullYear(),
      mo: pad(vn.getUTCMonth() + 1),
      d: pad(vn.getUTCDate()),
      h: pad(vn.getUTCHours()),
      mi: pad(vn.getUTCMinutes()),
      s: pad(vn.getUTCSeconds()),
    };
  }

  function formatDateTime(raw, fallback = "-") {
    const p = toVnParts(raw);
    return p ? `${p.y}-${p.mo}-${p.d} ${p.h}:${p.mi}:${p.s}` : fallback;
  }

  function formatShortDateTime(raw, fallback = "-") {
    const p = toVnParts(raw);
    return p ? `${p.mo}-${p.d} ${p.h}:${p.mi}` : fallback;
  }

  function formatTime(raw, fallback = "-") {
    const p = toVnParts(raw);
    return p ? `${p.h}:${p.mi}:${p.s}` : fallback;
  }

  function formatHHMM(raw, fallback = "-") {
    const p = toVnParts(raw);
    return p ? `${p.h}:${p.mi}` : fallback;
  }

  function nowTime() {
    return formatTime(new Date(), "00:00:00");
  }

  return { VN_OFFSET_MS, parseToDate, formatDateTime, formatShortDateTime, formatTime, formatHHMM, nowTime };
})();

window.ERPTableSort = (() => {
  const esc = (v) => String(v ?? "").replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

  function parseComparable(raw) {
    if (raw == null) return { kind: "empty", val: 0 };
    if (typeof raw === "number" && isFinite(raw)) return { kind: "num", val: raw };
    const s = String(raw).trim();
    if (!s || s === "-" || s === "—" || s === "N/A") return { kind: "empty", val: 0 };
    const dmy = s.match(/^(\d{2})\/(\d{2})\/(\d{4})(?:[ T](\d{2}):(\d{2})(?::(\d{2}))?)?/);
    if (dmy) {
      const iso = `${dmy[3]}-${dmy[2]}-${dmy[1]}T${dmy[4] || "00"}:${dmy[5] || "00"}:${dmy[6] || "00"}+07:00`;
      const ms = Date.parse(iso);
      if (isFinite(ms)) return { kind: "num", val: ms };
    }
    if (/^\d{4}-\d{2}-\d{2}[T ]/.test(s)) {
      const ms = Date.parse(s);
      if (isFinite(ms)) return { kind: "num", val: ms };
    }
    const numMatch = s.match(/^([+-]?\d+(?:[.,]\d+)?)\s*(?:°|%|mm|km\/h|hpa|uv|w\/m²|dbm|cm|deg|m)?/i);
    if (numMatch && !/[a-z]{3,}/i.test(s.slice(0, numMatch.index || 0))) {
      const n = Number(numMatch[1].replace(",", "."));
      if (isFinite(n)) return { kind: "num", val: n };
    }
    return { kind: "str", val: s.toLowerCase() };
  }

  function compareValues(aRaw, bRaw, dir = "desc") {
    const a = parseComparable(aRaw);
    const b = parseComparable(bRaw);
    if (a.kind === "empty" && b.kind === "empty") return 0;
    if (a.kind === "empty") return 1;
    if (b.kind === "empty") return -1;
    const mult = dir === "asc" ? 1 : -1;
    if (a.kind === "num" && b.kind === "num") return (a.val - b.val) * mult;
    return String(a.val).localeCompare(String(b.val), "vi") * mult;
  }

  function sortList(list, getter, dir = "desc") {
    return [...(list || [])].sort((a, b) => compareValues(getter(a), getter(b), dir));
  }

  function headerHtml(label, key, activeKey, activeDir, title = "") {
    const isAct = activeKey === key;
    const dir = isAct ? (activeDir === "asc" ? "asc" : "desc") : "";
    const aria = isAct ? (dir === "asc" ? "ascending" : "descending") : "none";
    const ind = isAct ? (dir === "asc" ? "↑" : "↓") : "⇅";
    const titleAttr = title ? ` title="${esc(title)}"` : "";
    return `<th class="sortable-th${isAct ? " is-sorted" : ""}" data-sort-key="${esc(key)}" aria-sort="${aria}"${titleAttr}><span class="sort-th-inner"><span>${esc(label)}</span><span class="sort-ind" aria-hidden="true">${ind}</span></span></th>`;
  }

  if (typeof document !== "undefined") {
    document.addEventListener("click", (ev) => {
      const th = ev.target.closest("table.data-table thead th");
      if (!th || th.hasAttribute("data-sort-key") || th.hasAttribute("data-no-sort")) return;
      const txt = (th.textContent || "").replace(/[↑↓⇅]/g, "").trim();
      if (!txt || /^(xóa|xoá|thao tác|action|delete)$/i.test(txt)) return;
      const table = th.closest("table");
      const tbody = table?.querySelector("tbody");
      if (!tbody) return;
      const rows = Array.from(tbody.querySelectorAll("tr")).filter((r) => r.children.length > 1);
      if (rows.length < 2) return;
      const colIdx = Array.from(th.parentElement.children).indexOf(th);
      if (colIdx < 0) return;
      const nextDir = th.dataset.clientSortDir === "asc" ? "desc" : "asc";
      Array.from(th.parentElement.children).forEach((sib) => {
        delete sib.dataset.clientSortDir;
        sib.classList.remove("is-sorted");
        sib.removeAttribute("aria-sort");
        const ind = sib.querySelector(".sort-ind");
        if (ind) ind.textContent = "⇅";
      });
      th.dataset.clientSortDir = nextDir;
      th.classList.add("is-sorted");
      th.setAttribute("aria-sort", nextDir === "asc" ? "ascending" : "descending");
      let ind = th.querySelector(".sort-ind");
      if (!ind) {
        ind = document.createElement("span");
        ind.className = "sort-ind";
        ind.setAttribute("aria-hidden", "true");
        th.appendChild(document.createTextNode(" "));
        th.appendChild(ind);
      }
      ind.textContent = nextDir === "asc" ? "↑" : "↓";
      rows.sort((ra, rb) => compareValues(ra.children[colIdx]?.textContent || "", rb.children[colIdx]?.textContent || "", nextDir));
      rows.forEach((r) => tbody.appendChild(r));
    });
  }

  return { parseComparable, compareValues, sortList, headerHtml };
})();

window.ERPCellMotion = (() => {
  const prevByTable = new Map();
  const reducedMotion = () => typeof window !== "undefined" && window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const parseNumCell = (txt) => {
    const s = String(txt || "").trim();
    const m = s.match(/^([+-]?)(\d+(?:\.\d+)?)(\s*(?:°C|%|mm|km\/h|hPa|UV|W\/m²|dBm|cm|m)?)?$/);
    if (!m) return null;
    const val = Number(`${m[1]}${m[2]}`);
    if (!isFinite(val)) return null;
    const dec = (m[2].split(".")[1] || "").length;
    return { val, dec, prefix: m[1] === "+" ? "+" : "", suffix: m[3] || "" };
  };
  const flashClass = (el, cls) => {
    el.classList.remove("cell-flash-up", "cell-flash-down", "cell-flash-neutral", "pill-pop");
    void el.offsetWidth;
    el.classList.add(cls);
  };
  const tweenCounter = (target, fromVal, toVal, meta) => {
    if (reducedMotion() || typeof requestAnimationFrame !== "function") return;
    const dur = 420;
    const start = performance.now();
    const tick = (now) => {
      if (!target.isConnected) return;
      const p = Math.min(1, (now - start) / dur);
      const ease = 1 - Math.pow(1 - p, 3);
      const cur = fromVal + (toVal - fromVal) * ease;
      const sign = meta.prefix && cur > 0 ? "+" : "";
      target.textContent = `${sign}${cur.toFixed(meta.dec)}${meta.suffix}`;
      if (p < 1) requestAnimationFrame(tick);
      else target.textContent = `${meta.prefix}${toVal.toFixed(meta.dec)}${meta.suffix}`;
    };
    requestAnimationFrame(tick);
  };

  function apply(tbodyEl, tableId = "default") {
    if (!tbodyEl) return;
    const prevRows = prevByTable.get(tableId) || new Map();
    const nextRows = new Map();
    Array.from(tbodyEl.querySelectorAll("tr")).forEach((tr) => {
      if (!tr.children || tr.children.length < 2) return;
      const rKey = tr.dataset.rowKey || (tr.children[0].textContent || "").trim();
      if (!rKey) return;
      const cells = Array.from(tr.children);
      const prevCells = prevRows.get(rKey);
      const snap = cells.map((td, idx) => {
        const txt = (td.textContent || "").replace(/\s+/g, " ").trim();
        const strong = td.querySelector("strong");
        const pill = td.querySelector(".weather-sym-badge, .power-pill, .badge");
        if (prevCells && prevCells[idx] != null && prevCells[idx] !== txt) {
          const oldNum = parseNumCell(prevCells[idx]);
          const newNum = parseNumCell(txt);
          if (oldNum && newNum && oldNum.val !== newNum.val) {
            flashClass(td, newNum.val > oldNum.val ? "cell-flash-up" : "cell-flash-down");
            tweenCounter(strong && !pill ? strong : td, oldNum.val, newNum.val, newNum);
          } else if (pill) {
            flashClass(pill, "pill-pop");
            flashClass(td, "cell-flash-neutral");
          } else {
            flashClass(td, "cell-flash-neutral");
          }
        }
        return txt;
      });
      nextRows.set(rKey, snap);
    });
    prevByTable.set(tableId, nextRows);
  }

  return { apply };
})();
