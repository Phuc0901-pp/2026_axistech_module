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
    $("standaloneSubtitle").textContent = dev.external_id ? `ID: ${dev.external_id}` : "";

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
      let derivedRows = dedupeRowsByMinute(
        pts.map((p) => {
          const ms = parseTimestampMs(p.ts);
          return rowByTs.get(ms) || { timestamp_utc: p.ts, metric: metricName, depth_level: null, value: p.v, unit: metricUnit };
        }),
        (r) => r.timestamp_utc
      );
      if (window.ERPTableSort) {
        derivedRows = window.ERPTableSort.sortList(derivedRows, (r) => state.sortKey === "value" ? r.value : (state.sortKey === "depth" ? r.depth_level : r.timestamp_utc), state.sortDir);
      }
      const safePage = renderPagination(derivedRows.length, state.page, () => { if (state.data) renderDeviceView(state.data); });
      state.page = safePage;
      const devPageSize = getTablePageSize();
      displayDevRows = derivedRows.slice((safePage - 1) * devPageSize, safePage * devPageSize);
    } else {
      renderPagination(tbl.total || 0, tbl.page || state.page);
      displayDevRows = (state.sortKey === "time" && state.sortDir === "desc")
        ? dedupeRowsByMinute(tbl.rows || [], (r) => r.timestamp_utc)
        : (tbl.rows || []);
    }
    const emptyDevMsg = state.filterDate
      ? `Không có dữ liệu ngày ${escapeHtml(formatVnDateDisplay(state.filterDate))}`
      : "Không có bản ghi cho thông số này";
    const stDevCtxKey = `sdev:${state.activeCompositeItem?.token || state.token}:${metricName}:${state.page}:${state.filterDate}:${state.sortKey}:${state.sortDir}`;
    const stDevKeys = displayDevRows.map((r) => `${r.timestamp_utc || ""}|${r.value != null ? Number(r.value).toFixed(2) : "-"}`);
    const stTableSig = `${stDevCtxKey}#${stDevKeys.join(",")}`;
    if (state.lastTableSig !== stTableSig) {
      state.lastTableSig = stTableSig;
      const newStKeys = applyStandaloneRowMotion($("standaloneTableBody"), stDevCtxKey, stDevKeys);

      const sHdr = (lbl, k, t) => window.ERPTableSort ? window.ERPTableSort.headerHtml(lbl, k, state.sortKey, state.sortDir, t) : `<th>${escapeHtml(lbl)}</th>`;
      $("standaloneTableHead").innerHTML = `<tr>${sHdr("Thời gian (UTC+7)", "time")}<th data-no-sort="1">Thông số</th>${sHdr("Độ sâu", "depth")}${sHdr("Giá trị", "value")}<th data-no-sort="1">Đơn vị</th><th data-no-sort="1">Nguồn</th></tr>`;
      $("standaloneTableHead").querySelectorAll("th[data-sort-key]").forEach((th) => {
        th.addEventListener("click", () => {
          const k = th.dataset.sortKey;
          state.sortDir = state.sortKey === k ? (state.sortDir === "asc" ? "desc" : "asc") : (k === "time" ? "desc" : "asc");
          state.sortKey = k;
          state.page = 1;
          state.lastTableSig = "";
          if (state.filterDate && state.data) renderDeviceView(state.data);
          else refreshModule({ skipBundleRefetch: state.mode === "composite" });
        });
      });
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
      window.ERPCellMotion?.apply($("standaloneTableBody"), `standalone:dev:${state.activeCompositeItem?.token || state.token}:${metricName}`);
    }

    window.ERPCharts.renderRealtimeSeries($("standaloneChartCanvas"), $("standaloneChartTooltip"), {
      height: 290,
      title: `${dev.name || "Device"} — ${metricMeta.label}`,
      subtitle: isWindDirMetric && windSpeedPoints?.length ? "Mũi tên chỉ hướng gió thổi · Trục Y: km/h" : (metricUnit ? `Đơn vị: ${metricUnit}` : ""),
      chartType: d.chart?.chart_type || (isWindDirMetric ? "wind_direction" : "line"),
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
    window.ERPIcons?.refresh();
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
    $("standaloneSubtitle").textContent = "Dự báo thời tiết · UTC+7";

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
      ih: p.ih || 1,
      sym: p.sym || "",
      r1: p.r1 ?? null,
      r6: p.r6 ?? null,
      ws: p.ws ?? null,
    }));
    const dInputEl = $("standaloneDateSearch");
    if (dInputEl && allFcPts.length) {
      const ymds = allFcPts.map((p) => {
        const ms = parseTimestampMs(p.ts);
        if (!isFinite(ms)) return "";
        const vn = new Date(ms + 7 * 3600000);
        return `${vn.getUTCFullYear()}-${String(vn.getUTCMonth() + 1).padStart(2, "0")}-${String(vn.getUTCDate()).padStart(2, "0")}`;
      }).filter(Boolean).sort();
      if (ymds.length) { dInputEl.min = ymds[0]; dInputEl.max = ymds[ymds.length - 1]; }
    }
    const filteredFcPts = filterPointsByVnDate(allFcPts, state.filterDate);
    syncStandaloneDateHint(state.filterDate, filteredFcPts.length);
    const pts = filteredFcPts.slice(-400);
    const vals = pts.map((p) => p.v).filter((n) => isFinite(n));
    const minV = vals.length ? Math.min(...vals) : null;
    const maxV = vals.length ? Math.max(...vals) : null;
    const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length) : null;
    const nowV = !state.filterDate && cur && cur[state.metric] != null
      ? Number(cur[state.metric]).toFixed(1)
      : (vals.length ? vals[0].toFixed(1) : "-");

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
      let derivedFcRows = filteredFcPts.map((p) => {
        const ms = parseTimestampMs(p.ts);
        return rowByTs.get(ms) || { time_utc: p.ts, value: p.v, unit: fcUnit, interval_hours: p.ih || 1, symbol: p.sym || "", precipitation_1h: p.r1 ?? null, precipitation_6h: p.r6 ?? null, wind_speed: p.ws ?? null };
      });
      const fcValFn = (r) => ({ value: r.value, rain: r.precipitation_1h ?? ((r.interval_hours || 1) >= 6 ? r.precipitation_6h : null), wind: r.wind_speed, weather: r.symbol })[state.sortKey] ?? (r.time_utc || r.time_local);
      derivedFcRows = window.ERPTableSort ? window.ERPTableSort.sortList(derivedFcRows, fcValFn, state.sortDir) : sortNewestFirst(derivedFcRows, (r) => r.time_utc || r.time_local);
      const safePage = renderPagination(derivedFcRows.length, state.page, () => { if (state.data) renderForecastView(state.data); });
      state.page = safePage;
      const fcPageSize = getTablePageSize();
      displayFcRows = derivedFcRows.slice((safePage - 1) * fcPageSize, safePage * fcPageSize);
    } else {
      renderPagination(tbl.total || 0, tbl.page || state.page);
      displayFcRows = (state.sortKey === "time" && state.sortDir === "desc")
        ? sortNewestFirst(tbl.rows || [], (r) => r.time_utc || r.time_local)
        : (tbl.rows || []);
    }
    const emptyFcMsg = state.filterDate
      ? `Không có dữ liệu dự báo ngày ${escapeHtml(formatVnDateDisplay(state.filterDate))}`
      : "Không có dữ liệu dự báo";
    state.lastTableSig = "";
    const fHdr = (lbl, k, t) => window.ERPTableSort ? window.ERPTableSort.headerHtml(lbl, k, state.sortKey, state.sortDir, t) : `<th>${escapeHtml(lbl)}</th>`;
    $("standaloneTableHead").innerHTML = `<tr>${fHdr("Thời gian (UTC+7)", "time")}${fHdr("Thời tiết", "weather", "Trạng thái thời tiết tổng hợp")}${fHdr(fm.title, "value", fm.tooltip)}<th data-no-sort="1">Đơn vị</th></tr>`;
    $("standaloneTableHead").querySelectorAll("th[data-sort-key]").forEach((th) => {
      th.addEventListener("click", () => {
        const k = th.dataset.sortKey;
        state.sortDir = state.sortKey === k ? (state.sortDir === "asc" ? "desc" : "asc") : (k === "time" ? "desc" : "asc");
        state.sortKey = k;
        state.page = 1;
        state.lastTableSig = "";
        if (state.filterDate && state.data) renderForecastView(state.data);
        else refreshModule({ skipBundleRefetch: state.mode === "composite" });
      });
    });
    $("standaloneTableBody").innerHTML = displayFcRows.map((r) => {
      const is6h = (r.interval_hours || 1) >= 6;
      const intervalBadge = state.metric === "precipitation_1h"
        ? (is6h
          ? `<span class="badge badge-ok" style="margin-left:6px;font-size:0.68rem;padding:1px 6px;">6h</span>`
          : `<span class="badge" style="margin-left:6px;font-size:0.68rem;padding:1px 6px;background:rgba(148,163,184,0.16);color:#94a3b8;border:1px solid rgba(148,163,184,0.35);">1h</span>`)
        : "";
      return `
      <tr data-row-key="${escapeHtml(r.time_utc || r.time_local || "")}">
        <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(r.time_utc || r.time_local, "-"))}${intervalBadge}</td>
        <td data-label="Thời tiết">${window.ERPIcons.weatherSymbolBadgeHtml(r.symbol)}</td>
        <td data-label="${escapeHtml(fm.title)}"><strong>${r.value != null ? Number(r.value).toFixed(1) : "-"}</strong></td>
        <td data-label="Đơn vị">${escapeHtml(r.unit || fm.unit)}</td>
      </tr>`;
    }).join("") || `<tr><td colspan="4">${emptyFcMsg}</td></tr>`;
    window.ERPCellMotion?.apply($("standaloneTableBody"), `standalone:fc:${state.activeCompositeItem?.token || state.token}:${state.metric}`);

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
    window.ERPIcons?.refresh();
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
          <span class="composite-nav-name">${window.ERPIcons.weatherSymbolHtml(item.current?.symbol || "", 14)}<span>${escapeHtml(item.name || "Dự báo")}</span></span>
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
      const cacheKey = `${targetKind}:${targetToken}:${state.metric || ""}:${state.page}:${pageSize}:${state.sortKey}:${state.sortDir}`;
      if (!isBg) {
        if (state.itemCache.has(cacheKey)) {
          clearPairSkeleton();
          applyViewPayload(targetKind, state.itemCache.get(cacheKey), true);
        } else {
          schedulePairSkeleton();
        }
      }
      const nextCmpKey = `${state.token}|${state.compareMetricOnly && state.metric ? state.metric : "all"}`;
      if (state.mode === "composite" && skipBundle && !isBg && nextCmpKey !== state.lastCompareKey) {
        renderCompositeComparison(state.compositeBundle);
      }

      const base = targetKind === "devices"
        ? `/api/tbsgagtech/v1/modules/devices/${encodeURIComponent(targetToken)}`
        : `/api/tbsgagtech/v1/modules/forecast/${encodeURIComponent(targetToken)}`;
      const params = new URLSearchParams();
      if (state.metric) params.set("metric", state.metric);
      params.set("page", String(state.page));
      params.set("page_size", String(pageSize));
      params.set("sort_by", state.sortKey);
      params.set("sort_dir", state.sortDir);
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
