  function renderApiModuleDevice() {
    if (!$("tab-api-module")) return;
    const activeMode = state.apiModuleMode === "forecast"
      ? "forecast"
      : (state.apiModuleMode === "composite" ? "composite" : "devices");
    const isDevices = activeMode === "devices";
    const isComposite = activeMode === "composite";
    document.querySelectorAll(".mode-tab-btn[data-api-mode]").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.apiMode === activeMode);
    });
    if (apiModeTabsHandle) apiModeTabsHandle.sync();
    if ($("apiModuleDeviceControls")) $("apiModuleDeviceControls").style.display = isDevices ? "flex" : "none";
    if ($("apiModuleForecastControls")) $("apiModuleForecastControls").style.display = activeMode === "forecast" ? "flex" : "none";
    if ($("apiModuleCompositeControls")) $("apiModuleCompositeControls").style.display = isComposite ? "flex" : "none";
    if ($("savedCompositesCard")) $("savedCompositesCard").style.display = isComposite ? "" : "none";
    if ($("apiModuleSinglePairCard")) $("apiModuleSinglePairCard").style.display = isComposite ? "none" : "";
    if ($("compositeDetailWorkspace")) {
      $("compositeDetailWorkspace").style.display = isComposite && state.compositeResult?.token ? "" : "none";
    }

    const devices = state.dash?.devices || [];
    const snapshots = state.dash?.snapshots || [];
    const snapMap = Object.fromEntries(snapshots.map((s) => [s.device_id, s]));

    if (isComposite) {
      renderCompositeBuilder();
      renderCompositeBuilderMap();
      renderSavedComposites();
      if ($("apiModuleLocationBadge")) {
        const totalSel = state.compositeSelectedDevices.size + state.compositeSelectedForecasts.size;
        $("apiModuleLocationBadge").className = "badge badge-info tabular-nums";
        $("apiModuleLocationBadge").textContent = state.compositeResult
          ? `${state.compositeResult.device_count} thiết bị · ${state.compositeResult.forecast_count} dự báo`
          : `${totalSel} mục đã chọn`;
      }
      if (state.compositeResult?.token) {
        if ($("erpCompositeActiveTitle")) $("erpCompositeActiveTitle").textContent = state.compositeResult.title || "API Tổng hợp";
        if ($("openCompositePageLink")) $("openCompositePageLink").href = state.compositeResult.ui_url || "#";
        renderErpCompositeUsers();
        if (!state.compositeActiveBundle || state.compositeActiveBundle.token !== state.compositeResult.token) {
          loadCompositeDetailBundle(state.compositeResult.token).catch(() => {});
        } else {
          renderErpCompositeComparison(state.compositeActiveBundle);
        }
      }
    } else if (isDevices) {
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
      const rawMetricKeys = Object.keys(devBuf).filter((k) => devBuf[k]?.length);
      const metricKeys = window.ERPIcons && typeof window.ERPIcons.sortMetrics === "function"
        ? window.ERPIcons.sortMetrics(rawMetricKeys)
        : rawMetricKeys;
      if (!metricKeys.includes(state.apiModuleMetric)) {
        state.apiModuleMetric = metricKeys[0] || snap.readings?.[0]?.metric || "";
      }

      if ($("apiModuleMetricPills")) {
        const pagedDevMetrics = renderPagedCollection($("apiModuleMetricPills"), metricKeys, {
          pageSize: PILLS_PER_PAGE,
          pagerKey: "apiModuleMetricPills",
          pagerId: "apiModuleMetricPillsPager",
          gridClass: "metric-pills-grid-5",
          contextKey: `dev:${dev?.id || ""}`,
          activeIndex: metricKeys.indexOf(state.apiModuleMetric),
          autoJumpOnContext: true,
          onPageChange: () => renderApiModuleDevice(),
        });
        $("apiModuleMetricPills").innerHTML = pagedDevMetrics.map((k) => {
          const mm = window.ERPIcons.getMetricMeta(k);
          const lbl = SINGLE_METRIC_META[k]?.title || mm.label;
          return `<button type="button" class="metric-pill ${state.apiModuleMetric === k ? "active" : ""}" data-dev-metric="${escapeHtml(k)}" title="${escapeHtml(mm.tooltip)}">${escapeHtml(lbl)}</button>`;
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

      apiModuleMap.render(
        { fields: state.fields, devices: dev ? [dev] : [], snapshots: snap ? [snap] : [], assets: [] },
        state.projectId,
        { selectedDeviceId: dev?.id || "" }
      );

      const rawPoints = (state.apiModuleMetric && devBuf[state.apiModuleMetric]) ? devBuf[state.apiModuleMetric] : [];
      const points = filterPointsByVnDate(rawPoints, state.apiModuleDate);
      const isWindDirMetric = state.apiModuleMetric === "wind_direction";
      const windSpeedPoints = isWindDirMetric ? filterPointsByVnDate(devBuf.wind_speed || [], state.apiModuleDate) : null;
      const meta = SINGLE_METRIC_META[state.apiModuleMetric] || {};
      const curMeta = window.ERPIcons.getMetricMeta(state.apiModuleMetric);
      const metricLabel = meta.title || curMeta.label || state.apiModuleMetric || "Thông số đo";
      const metricUnit = rawPoints[0]?.unit || meta.unit || "";
      const metricColor = meta.color || "#38bdf8";

      syncTableDateHint("apiModuleDateHint", "apiModuleDateClearBtn", "apiModuleDateSearch", state.apiModuleDate, points.length);

      const vals = points.map((p) => Number(p.v)).filter((n) => isFinite(n));
      const speedVals = isWindDirMetric && windSpeedPoints?.length
        ? windSpeedPoints.map((p) => Number(p.v)).filter((n) => isFinite(n))
        : [];
      const statVals = speedVals.length ? speedVals : vals;
      const minV = statVals.length ? Math.min(...statVals).toFixed(2) : "-";
      const maxV = statVals.length ? Math.max(...statVals).toFixed(2) : "-";
      const avgV = statVals.length ? (statVals.reduce((a, b) => a + b, 0) / statVals.length).toFixed(2) : "-";
      const latestV = vals.length ? vals[vals.length - 1].toFixed(2) : "-";

      if ($("apiModuleMetricTitle")) $("apiModuleMetricTitle").innerHTML = `<i data-lucide="table"></i><span title="${escapeHtml(curMeta.tooltip)}">1 Bảng dữ liệu + 1 Đồ thị — ${escapeHtml(dev?.name || "Thiết bị")} · ${escapeHtml(metricLabel)}</span>`;
      const updateApiDevStats = (ws) => {
        if (!$("apiModuleMetricStats")) return;
        const unitLabel = isWindDirMetric && speedVals.length ? "km/h" : metricUnit;
        const mn = ws && ws.min != null ? Number(ws.min).toFixed(2) : minV;
        const av = ws && ws.avg != null ? Number(ws.avg).toFixed(2) : avgV;
        const mx = ws && ws.max != null ? Number(ws.max).toFixed(2) : maxV;
        const ptsBadge = ws && ws.count != null ? `<span class="stat-pill">${escapeHtml(`${ws.count}${ws.total ? "/" + ws.total : ""} pts`)}</span>` : "";
        const latestDisplay = isWindDirMetric && vals.length
          ? `${window.ERPIcons.windDirectionInfo(vals[vals.length - 1]).deg}° · ${window.ERPIcons.windDirectionInfo(vals[vals.length - 1]).labelVi}`
          : `${latestV} ${metricUnit}`.trim();
        $("apiModuleMetricStats").innerHTML = `<span class="stat-pill">Mới nhất <strong>${escapeHtml(latestDisplay)}</strong></span><span class="stat-pill">Min <strong>${escapeHtml(mn)}${unitLabel ? ` ${escapeHtml(unitLabel)}` : ""}</strong></span><span class="stat-pill">TB <strong>${escapeHtml(av)}</strong></span><span class="stat-pill">Max <strong>${escapeHtml(mx)}</strong></span>${ptsBadge}`;
      };
      updateApiDevStats({ min: statVals.length ? Math.min(...statVals) : null, avg: statVals.length ? (statVals.reduce((a, b) => a + b, 0) / statVals.length) : null, max: statVals.length ? Math.max(...statVals) : null, count: points.length, total: points.length });
      if ($("apiModuleChartHeader")) {
        $("apiModuleChartHeader").textContent = isWindDirMetric && windSpeedPoints?.length
          ? `${metricLabel} & Tốc độ gió (km/h)`
          : `${metricLabel}${metricUnit ? ` (${metricUnit})` : ""}`;
        $("apiModuleChartHeader").title = curMeta.tooltip;
      }
      if ($("apiModuleChartBadge")) {
        if (isWindDirMetric && vals.length) $("apiModuleChartBadge").innerHTML = window.ERPIcons.windDirectionBadgeHtml(vals[vals.length - 1]);
        else $("apiModuleChartBadge").textContent = `${latestV} ${metricUnit}`.trim();
      }

      const sortedRaw = sortNewestFirst(points, (pt) => pt.ts || pt.t);
      const seenMin = new Set();
      let sortedPts = [];
      for (const pt of sortedRaw) {
        const minLbl = formatTableDateTime(pt.ts || pt.t, "");
        if (minLbl && seenMin.has(minLbl)) continue;
        if (minLbl) seenMin.add(minLbl);
        sortedPts.push(pt);
      }
      if (window.ERPTableSort) {
        sortedPts = window.ERPTableSort.sortList(sortedPts, (pt) => state.apiModuleSortKey === "value" ? pt.v : (pt.ts || pt.t), state.apiModuleSortDir);
      }
      const safePage = renderTablePagination(
        $("apiModulePagination"),
        sortedPts.length,
        state.apiModulePage,
        API_MODULE_PAGE_SIZE,
        (nextPage) => {
          state.apiModulePage = nextPage;
          renderApiModuleDevice();
        }
      );
      state.apiModulePage = safePage;
      const pageRows = sortedPts.slice((safePage - 1) * API_MODULE_PAGE_SIZE, safePage * API_MODULE_PAGE_SIZE);
      const emptyDevRow = state.apiModuleDate
        ? `Không có dữ liệu ngày ${escapeHtml(formatVnDateDisplay(state.apiModuleDate))}`
        : "Chưa có bản ghi cho thông số thiết bị đã chọn";

      const devCtxKey = `dev:${dev?.id || ""}:${state.apiModuleMetric}:${state.apiModulePage}:${state.apiModuleDate}:${state.apiModuleSortKey}:${state.apiModuleSortDir}`;
      const devRowKeys = pageRows.map((pt) => `${pt.ts || pt.t}|${Number(pt.v).toFixed(2)}`);
      const tableSig = `${devCtxKey}#${devRowKeys.join(",")}`;
      if (state.lastDevTableSig !== tableSig) {
        state.lastDevTableSig = tableSig;
        const newDevKeys = applyRowMotion($("apiModuleTableBody"), apiModuleRowTracker, devCtxKey, devRowKeys);

        const dHdr = (lbl, k, t) => window.ERPTableSort ? window.ERPTableSort.headerHtml(lbl, k, state.apiModuleSortKey, state.apiModuleSortDir, t) : `<th>${escapeHtml(lbl)}</th>`;
        $("apiModuleTableHead").innerHTML = `<tr>${dHdr("Thời gian (UTC+7)", "time")}<th data-no-sort="1">Thiết bị</th><th data-no-sort="1">Thông số</th>${dHdr("Giá trị", "value")}<th data-no-sort="1">Đơn vị</th><th data-no-sort="1">Nguồn</th></tr>`;
        $("apiModuleTableHead").querySelectorAll("th[data-sort-key]").forEach((th) => {
          th.addEventListener("click", () => {
            const k = th.dataset.sortKey;
            state.apiModuleSortDir = state.apiModuleSortKey === k ? (state.apiModuleSortDir === "asc" ? "desc" : "asc") : (k === "time" ? "desc" : "asc");
            state.apiModuleSortKey = k;
            state.apiModulePage = 1;
            state.lastDevTableSig = "";
            renderApiModuleDevice();
          });
        });
        $("apiModuleTableBody").innerHTML = pageRows.map((pt, idx) => {
          const rKey = devRowKeys[idx];
          const isNew = newDevKeys.has(rKey);
          return `
          <tr class="${isNew ? "row-is-new" : ""}" data-row-key="${escapeHtml(rKey)}">
            <td data-label="Thời gian (UTC+7)" class="tabular-nums">${isNew ? `<span class="new-row-dot" title="Mới cập nhật"></span>` : ""}${escapeHtml(formatTableDateTime(pt.ts || pt.t, pt.t || "-"))}</td>
            <td data-label="Thiết bị">${escapeHtml(dev?.name || "-")}</td>
            <td data-label="Thông số" title="${escapeHtml(curMeta.tooltip)}">${escapeHtml(metricLabel)}</td>
            <td data-label="Giá trị">${isWindDirMetric ? window.ERPIcons.windDirectionBadgeHtml(pt.v) : `<strong>${Number(pt.v).toFixed(2)}</strong>`}</td>
            <td data-label="Đơn vị">${escapeHtml(metricUnit || "-")}</td>
            <td data-label="Nguồn">${dev ? powerBadge(dev, snap) : "-"}</td>
          </tr>
        `;
        }).join("") || `<tr><td colspan="6">${emptyDevRow}</td></tr>`;
        $("apiModuleTableBody").querySelectorAll("tr.row-is-new").forEach((tr) => {
          const clearDot = () => {
            const dot = tr.querySelector(".new-row-dot");
            if (dot) dot.remove();
          };
          tr.addEventListener("mouseenter", clearDot, { once: true });
          tr.addEventListener("click", clearDot, { once: true });
        });
        window.ERPCellMotion?.apply($("apiModuleTableBody"), `apimod:dev:${dev?.id || ""}:${state.apiModuleMetric}`);
      }

      window.ERPCharts.renderRealtimeSeries($("apiModuleChartCanvas"), $("apiModuleChartTooltip"), {
        height: 290,
        title: `${dev?.name || "Device"} — ${metricLabel}`,
        subtitle: isWindDirMetric && windSpeedPoints?.length ? "Mũi tên chỉ hướng gió thổi · Trục Y: km/h" : (metricUnit ? `Đơn vị: ${metricUnit}` : ""),
        chartType: isWindDirMetric ? "wind_direction" : "line",
        windSpeedPoints,
        unit: isWindDirMetric && windSpeedPoints?.length ? "km/h" : metricUnit,
        stateKey: `apimod:dev:${dev?.id || ""}:${state.apiModuleMetric}`,
        externalDateFilter: state.apiModuleDate,
        series: points.length ? [{ label: metricLabel, unit: metricUnit, color: metricColor, points }] : [],
        emptyText: state.apiModuleDate ? `Không có dữ liệu ngày ${formatVnDateDisplay(state.apiModuleDate)}` : "Đang chờ dữ liệu cảm biến cho thiết bị này...",
        onWindowStats: updateApiDevStats,
      });
    } else {
      const met = state.forecast?.met_norway || { status: "DISCONNECTED", steps: [] };
      const steps = met.steps || [];
      const curStep = steps[met.current_step_index || 0] || steps[0] || null;
      const loc = resolveForecastLocation(state.forecast, devices, state.fields);

      if ($("apiModuleForecastMetricPills")) {
        const pagedFcMetrics = renderPagedCollection($("apiModuleForecastMetricPills"), API_FORECAST_METRICS, {
          pageSize: PILLS_PER_PAGE,
          pagerKey: "apiModuleForecastMetricPills",
          pagerId: "apiModuleForecastMetricPillsPager",
          gridClass: "metric-pills-grid-5",
          contextKey: `fc:${state.projectId || ""}`,
          activeIndex: API_FORECAST_METRICS.findIndex((fm) => fm.key === state.apiModuleForecastMetric),
          autoJumpOnContext: true,
          onPageChange: () => renderApiModuleDevice(),
        });
        $("apiModuleForecastMetricPills").innerHTML = pagedFcMetrics.map((fm) => `
          <button type="button" class="metric-pill ${state.apiModuleForecastMetric === fm.key ? "active" : ""}" data-fc-metric="${escapeHtml(fm.key)}" title="${escapeHtml(fm.tooltip)}">${escapeHtml(fm.title)}</button>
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
          : "Chưa nhận được tọa độ dự báo";
      }

      apiModuleMap.renderForecastLocation(loc, curStep, state.fields);

      const fm = API_FORECAST_METRICS.find((x) => x.key === state.apiModuleForecastMetric) || API_FORECAST_METRICS[0];
      const rawFcPoints = steps
        .filter((s) => fm.pick(s) != null)
        .map((s) => ({
          t: window.ERPTime.formatShortDateTime(s.time_utc || s.time_local, ""),
          ts: s.time_utc || s.time_local || "",
          v: Number(fm.pick(s)),
          step: s,
        }));
      const dInputEl = $("apiModuleDateSearch");
      if (dInputEl && rawFcPoints.length) {
        const ymds = rawFcPoints.map((p) => {
          const ms = parseTimestampMs(p.ts);
          if (!isFinite(ms)) return "";
          const vn = new Date(ms + 7 * 3600000);
          return `${vn.getUTCFullYear()}-${String(vn.getUTCMonth() + 1).padStart(2, "0")}-${String(vn.getUTCDate()).padStart(2, "0")}`;
        }).filter(Boolean).sort();
        if (ymds.length) { dInputEl.min = ymds[0]; dInputEl.max = ymds[ymds.length - 1]; }
      }
      const fcPoints = filterPointsByVnDate(rawFcPoints, state.apiModuleDate);
      syncTableDateHint("apiModuleDateHint", "apiModuleDateClearBtn", "apiModuleDateSearch", state.apiModuleDate, fcPoints.length);

      const vals = fcPoints.map((p) => p.v).filter((n) => isFinite(n));
      const minV = vals.length ? Math.min(...vals).toFixed(1) : "-";
      const maxV = vals.length ? Math.max(...vals).toFixed(1) : "-";
      const avgV = vals.length ? (vals.reduce((a, b) => a + b, 0) / vals.length).toFixed(1) : "-";
      const curV = state.apiModuleDate
        ? (vals[0] != null ? vals[0].toFixed(1) : "-")
        : (curStep && fm.pick(curStep) != null ? Number(fm.pick(curStep)).toFixed(1) : (vals[0] != null ? vals[0].toFixed(1) : "-"));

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

      const fcGetter = (pt) => ({ value: pt.v, rain: pt.step?.precipitation_1h ?? ((pt.step?.interval_hours || 1) >= 6 ? pt.step?.precipitation_6h : null), wind: pt.step?.wind_speed, weather: pt.step?.symbol })[state.apiModuleSortKey] ?? (pt.ts || pt.t);
      const sortedFcPoints = window.ERPTableSort ? window.ERPTableSort.sortList(fcPoints, fcGetter, state.apiModuleSortDir) : sortNewestFirst(fcPoints, (pt) => pt.ts || pt.t);
      const safePage = renderTablePagination(
        $("apiModulePagination"),
        sortedFcPoints.length,
        state.apiModulePage,
        API_MODULE_PAGE_SIZE,
        (nextPage) => {
          state.apiModulePage = nextPage;
          renderApiModuleDevice();
        }
      );
      state.apiModulePage = safePage;
      const pageRows = sortedFcPoints.slice((safePage - 1) * API_MODULE_PAGE_SIZE, safePage * API_MODULE_PAGE_SIZE);
      const emptyFcRow = state.apiModuleDate
        ? `Không có dữ liệu dự báo ngày ${escapeHtml(formatVnDateDisplay(state.apiModuleDate))}`
        : "Không có bản ghi dự báo cho thông số này";

      const fHdr = (lbl, k, t) => window.ERPTableSort ? window.ERPTableSort.headerHtml(lbl, k, state.apiModuleSortKey, state.apiModuleSortDir, t) : `<th>${escapeHtml(lbl)}</th>`;
      $("apiModuleTableHead").innerHTML = `<tr>${fHdr("Thời gian (UTC+7)", "time")}${fHdr("Thời tiết", "weather", "Trạng thái thời tiết tổng hợp")}${fHdr(fm.title, "value", fm.tooltip)}<th data-no-sort="1">Đơn vị</th></tr>`;
      $("apiModuleTableHead").querySelectorAll("th[data-sort-key]").forEach((th) => {
        th.addEventListener("click", () => {
          const k = th.dataset.sortKey;
          state.apiModuleSortDir = state.apiModuleSortKey === k ? (state.apiModuleSortDir === "asc" ? "desc" : "asc") : (k === "time" ? "desc" : "asc");
          state.apiModuleSortKey = k;
          state.apiModulePage = 1;
          renderApiModuleDevice();
        });
      });
      $("apiModuleTableBody").innerHTML = pageRows.map((pt) => {
        const st = pt.step;
        const is6h = (st.interval_hours || 1) >= 6;
        const intervalBadge = state.apiModuleForecastMetric === "precipitation_1h"
          ? (is6h
            ? `<span class="badge badge-ok" style="margin-left:6px;font-size:0.68rem;padding:1px 6px;">6h</span>`
            : `<span class="badge" style="margin-left:6px;font-size:0.68rem;padding:1px 6px;background:rgba(148,163,184,0.16);color:#94a3b8;border:1px solid rgba(148,163,184,0.35);">1h</span>`)
          : "";
        return `<tr data-row-key="${escapeHtml(pt.ts || pt.t || "")}">
          <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(pt.ts || pt.t, pt.t || "-"))}${intervalBadge}</td>
          <td data-label="Thời tiết">${window.ERPIcons.weatherSymbolBadgeHtml(st.symbol)}</td>
          <td data-label="${escapeHtml(fm.title)}"><strong>${pt.v.toFixed(1)}</strong></td>
          <td data-label="Đơn vị">${escapeHtml(fm.unit)}</td>
        </tr>`;
      }).join("") || `<tr><td colspan="4">${emptyFcRow}</td></tr>`;
      window.ERPCellMotion?.apply($("apiModuleTableBody"), `apimod:fc:${state.projectId}:${state.apiModuleForecastMetric}`);

      const chartPts = fcPoints.slice(-400).map((p) => ({ t: p.t.slice(-5), ts: p.ts, v: p.v }));
      window.ERPCharts.renderRealtimeSeries($("apiModuleChartCanvas"), $("apiModuleChartTooltip"), {
        height: 290,
        title: `${loc?.name || "Forecast"} — ${fm.title}`,
        subtitle: fm.unit ? `Đơn vị: ${fm.unit}` : "",
        chartType: fm.chartType || "line",
        unit: fm.unit,
        stateKey: `apimod:fc:${state.projectId}:${state.apiModuleForecastMetric}`,
        externalDateFilter: state.apiModuleDate,
        series: chartPts.length ? [{ label: fm.title, unit: fm.unit, color: fm.color, points: chartPts }] : [],
        emptyText: state.apiModuleDate ? `Không có dữ liệu dự báo ngày ${formatVnDateDisplay(state.apiModuleDate)}` : "Chưa có dữ liệu chuỗi dự báo...",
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
    const allInc = incidents || [];
    const safeIncPage = renderTablePagination(
      ensureTablePager("incidentsBody", "incidentsPagination"),
      allInc.length,
      state.incidentsPage,
      PAGE_SIZE,
      (nextPage) => {
        state.incidentsPage = nextPage;
        renderAlertsOnly(incidents, policies, history);
      }
    );
    state.incidentsPage = safeIncPage;
    const incSlice = allInc.slice((safeIncPage - 1) * PAGE_SIZE, safeIncPage * PAGE_SIZE);
    $("incidentsBody").innerHTML = incSlice.map((inc) => `
      <tr>
        <td data-label="Policy">${escapeHtml(inc.policy_name)}</td>
        <td data-label="Device">${escapeHtml(inc.device_name || inc.device_id)}</td>
        <td data-label="Severity">${badge(inc.severity)}</td>
        <td data-label="Status">${badge(inc.status)}</td>
        <td data-label="Message">${escapeHtml(inc.message)}</td>
        <td data-label="Actions">
          ${inc.status === "OPEN" ? `<button type="button" class="btn btn-ghost btn-sm" data-act="acknowledge" data-id="${escapeHtml(inc.id)}">Acknowledge</button>` : ""}
          ${inc.status !== "RESOLVED" ? `<button type="button" class="btn btn-primary btn-sm" data-act="resolve" data-id="${escapeHtml(inc.id)}">Resolve</button>` : "Closed"}
        </td>
      </tr>
    `).join("") || '<tr><td colspan="6">No open or historical incidents</td></tr>';

    const allPol = policies || [];
    const safePolPage = renderTablePagination(
      ensureTablePager("policiesBody", "policiesPagination"),
      allPol.length,
      state.policiesPage,
      PAGE_SIZE,
      (nextPage) => {
        state.policiesPage = nextPage;
        renderAlertsOnly(incidents, policies, history);
      }
    );
    state.policiesPage = safePolPage;
    const polSlice = allPol.slice((safePolPage - 1) * PAGE_SIZE, safePolPage * PAGE_SIZE);
    $("policiesBody").innerHTML = polSlice.map((p) => `
      <tr>
        <td data-label="Policy">${escapeHtml(p.name)}</td>
        <td data-label="Device">${escapeHtml(p.device_name)}</td>
        <td data-label="Priority">${badge(p.priority)}</td>
        <td data-label="Status">${badge(p.status)}</td>
        <td data-label="Window" class="tabular-nums">${escapeHtml(p.frequency_window_minutes)}m</td>
      </tr>
    `).join("") || '<tr><td colspan="5">No alert policies</td></tr>';

    const sortedHistory = sortNewestFirst(history || [], (h) => h.triggered_at_utc);
    const safeAlertPage = renderTablePagination(
      $("alertHistoryPagination"),
      sortedHistory.length,
      state.alertHistoryPage,
      PAGE_SIZE,
      (nextPage) => {
        state.alertHistoryPage = nextPage;
        renderAlertsOnly(incidents, policies, history);
      }
    );
    state.alertHistoryPage = safeAlertPage;
    const alertSlice = sortedHistory.slice((safeAlertPage - 1) * PAGE_SIZE, safeAlertPage * PAGE_SIZE);
    $("alertHistoryBody").innerHTML = alertSlice.map((h) => `
      <tr>
        <td data-label="Time (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(h.triggered_at_utc, "-"))}</td>
        <td data-label="Policy / Title">${escapeHtml(h.policy_name)}</td>
        <td data-label="Device">${escapeHtml(h.device_name || "-")}</td>
        <td data-label="Condition">${escapeHtml(h.rule_description)}</td>
        <td data-label="Status">${badge(h.delivery_status)}</td>
        <td data-label="Notif" class="tabular-nums">${escapeHtml(h.notification_count)}</td>
      </tr>
    `).join("") || '<tr><td colspan="6">No alert history</td></tr>';
  }

  function renderAudit(entries, sec = {}) {
    const badgeEl = $("securityOverallBadge");
    if (badgeEl) {
      const ok = sec.audit_chain_verified !== false;
      badgeEl.className = `badge ${ok ? "badge-ok" : "badge-danger"}`;
      badgeEl.textContent = ok ? "INTACT" : "TAMPER ALERT";
    }
    if ($("securityPostureGrid")) {
      const items = [
        ["Encryption At Rest", sec.encryption_at_rest ? sec.encryption_algorithm : "Standby (Set ERP_ENCRYPTION_KEY)"],
        ["Audit Hash Chain", sec.audit_chain_verified !== false ? `Intact (${sec.audit_entries ?? entries.length} entries)` : "Integrity Mismatch"],
        ["Rate Limit Policy", `${sec.rate_limit_rpm || 300} req/min per IP`],
        ["Write API Key Guard", sec.api_key_guard_enabled ? "Enforced (Constant-Time)" : "Optional (Set ERP_REQUIRE_API_KEY)"],
        ["Content Security Policy", sec.csp_policy || "script-src 'self'"],
        ["Upstream Sync Mode", sec.read_only_cloud_sync !== false ? "Read-Only Cloud Sync" : "Custom"],
      ];
      $("securityPostureGrid").innerHTML = items.map(([k, v]) => `
        <div class="metric-box"><div class="metric-name">${k}</div><div class="metric-val" style="font-size:0.9rem;">${v}</div></div>
      `).join("");
    }
    const sortedAudit = sortNewestFirst(entries || [], (e) => e.timestamp_utc);
    const safeAuditPage = renderTablePagination(
      $("auditPagination"),
      sortedAudit.length,
      state.auditPage,
      PAGE_SIZE,
      (nextPage) => {
        state.auditPage = nextPage;
        renderAudit(entries, sec);
      }
    );
    state.auditPage = safeAuditPage;
    const auditSlice = sortedAudit.slice((safeAuditPage - 1) * PAGE_SIZE, safeAuditPage * PAGE_SIZE);
    $("auditBody").innerHTML = auditSlice.map((e) => `
      <tr>
        <td data-label="Timestamp (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(e.timestamp_utc, "-"))}</td>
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
      const safeTokPage = renderTablePagination(
        ensureTablePager("tokenHistoryBody", "tokenHistoryPagination"),
        rows.length,
        state.tokenHistoryPage,
        PAGE_SIZE,
        (nextPage) => {
          state.tokenHistoryPage = nextPage;
          renderTokenGovernance();
        }
      );
      state.tokenHistoryPage = safeTokPage;
      const tokSlice = rows.slice((safeTokPage - 1) * PAGE_SIZE, safeTokPage * PAGE_SIZE);
      histBody.innerHTML = tokSlice.map((ev) => {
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
      const sortedLogs = sortNewestFirst(logs, (l) => l.accessed_at_utc);
      logsBody.innerHTML = sortedLogs.map((l) => {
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
            <td data-label="Thời gian (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(l.accessed_at_utc, "-"))}</td>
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

