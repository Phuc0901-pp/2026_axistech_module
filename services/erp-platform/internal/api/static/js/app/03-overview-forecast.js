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
      ["Security Status", sec.audit_chain_verified !== false ? "INTACT" : "ALERT", `Crypto: ${encLabel}`, "shield-check"],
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
    const weatherDev = (d.devices || []).find((dev) => dev.source_code === "weather");
    const weatherEl = $("weatherOverview");
    if (weatherEl) {
      if (weatherEl.dataset.bentoPagerBound !== "1") {
        weatherEl.addEventListener("click", (ev) => {
          const btn = ev.target.closest("button[data-bento-page]");
          if (!btn || btn.disabled) return;
          const nextPage = Number(btn.dataset.bentoPage);
          if (!Number.isFinite(nextPage) || !window.ERPAgTechViz?.setWeatherBentoPage) return;
          window.ERPAgTechViz.setWeatherBentoPage(nextPage);
          if (state.dash) {
            renderOverview(state.dash);
            window.ERPIcons.refresh();
          }
        });
        weatherEl.dataset.bentoPagerBound = "1";
      }
      if (keys.length && window.ERPAgTechViz && typeof window.ERPAgTechViz.renderWeatherBentoHtml === "function") {
        weatherEl.className = "bento-mount";
        weatherEl.innerHTML = window.ERPAgTechViz.renderWeatherBentoHtml(w, state.seriesHistory, weatherDev?.id || "", { stationName: weatherDev?.name || "" });
      } else {
        weatherEl.className = "metric-grid";
        weatherEl.innerHTML = keys.length
          ? keys.map((k) => {
              const mm = window.ERPIcons.getMetricMeta(k);
              return `<div class="metric-box" title="${mm.tooltip}"><div class="metric-name">${mm.label}</div><div class="metric-val tabular-nums">${Number(w[k]).toFixed(2)}</div></div>`;
            }).join("")
          : `<div class="kpi-sub">Chưa có dữ liệu thời tiết trực tiếp trong dự án này.</div>`;
      }
    }

    $("isoGrid").innerHTML = Object.entries(d.iso_compliance || {}).map(([k, v]) => {
      const valStr = String(v ?? "");
      const isWarn = /ALERT|TAMPER|FAIL/i.test(valStr);
      return `<div class="iso-tile" title="${escapeHtml(formatComplianceLabel(k))}: ${escapeHtml(valStr)}">
        <div class="iso-tile-head">
          <span class="iso-dot ${isWarn ? "is-warn" : "is-ok"}" aria-hidden="true"></span>
          <span class="iso-tile-label">${escapeHtml(formatComplianceLabel(k))}</span>
        </div>
        <span class="iso-tile-val${isWarn ? " is-warn" : ""}">${escapeHtml(valStr)}</span>
      </div>`;
    }).join("");

    const allOverviewDevices = sortNewestFirst(
      d.devices || [],
      (dev) => snapMap[dev.id]?.latest_timestamp_utc
    );
    const safeDevPage = renderTablePagination(
      ensureTablePager("overviewDevicesBody", "overviewDevicesPagination"),
      allOverviewDevices.length,
      state.overviewDevicesPage,
      PAGE_SIZE,
      (nextPage) => {
        state.overviewDevicesPage = nextPage;
        renderOverview(state.dash || d);
        window.ERPIcons.refresh();
      }
    );
    state.overviewDevicesPage = safeDevPage;
    const overviewDevSlice = allOverviewDevices.slice((safeDevPage - 1) * PAGE_SIZE, safeDevPage * PAGE_SIZE);
    $("overviewDevicesBody").innerHTML = overviewDevSlice.map((dev) => {
      const s = snapMap[dev.id] || {};
      const batt = s.metadata?.battery_level != null ? `${s.metadata.battery_level}%` : "-";
      const sig = s.metadata?.signal_strength_dbm != null
        ? `${window.ERPInspector.rssiBarsHtml(s.metadata.signal_strength_dbm)} ${s.metadata.signal_strength_dbm} dBm`
        : "-";
      const ts = formatTableDateTime(s.latest_timestamp_utc, "NO_DATA");
      return `<tr class="clickable-row" data-device-id="${escapeHtml(dev.id)}">
        <td data-label="Device"><div style="display:flex;align-items:center;gap:9px;min-width:0;"><span class="icon-avatar" style="width:32px;height:32px;">${window.ERPIcons.deviceIconHtml(dev.source_code, 16)}</span><strong>${escapeHtml(dev.name)}</strong></div></td>
        <td data-label="External ID"><code>${escapeHtml(dev.external_id)}</code></td>
        <td data-label="Source">${escapeHtml(dev.source_code)}</td>
        <td data-label="Comm">${escapeHtml(dev.comm_type || "-")}</td>
        <td data-label="Power">${powerBadge(dev, s)}</td>
        <td data-label="Telemetry">${badge(s.status || "UNKNOWN")}</td>
        <td data-label="Battery / Signal" class="tabular-nums">${escapeHtml(batt)} / ${sig}</td>
        <td data-label="Last Reported (UTC+7)" class="tabular-nums">${escapeHtml(ts)}</td>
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

    const curIdx = Math.max(0, Math.min(Math.max(0, steps.length - 1), met.current_step_index || 0));
    const upcomingSteps = steps.slice(curIdx, curIdx + 24);
    const fcStepsAll = sortNewestFirst(upcomingSteps, (s) => s.time_utc || s.time_local);
    const safeFcPage = renderTablePagination(
      ensureTablePager("forecastStepsBody", "forecastStepsPagination"),
      fcStepsAll.length,
      state.forecastStepsPage,
      PAGE_SIZE,
      (nextPage) => {
        state.forecastStepsPage = nextPage;
        renderForecast(state.forecast || bundle);
        window.ERPIcons.refresh();
      }
    );
    state.forecastStepsPage = safeFcPage;
    const fcSlice = fcStepsAll.slice((safeFcPage - 1) * PAGE_SIZE, safeFcPage * PAGE_SIZE);
    $("forecastStepsBody").innerHTML = fcSlice.map((s) => {
      const is6h = (s.interval_hours || 1) >= 6;
      const rainCell = s.precipitation_1h != null
        ? f(s.precipitation_1h)
        : (is6h && s.precipitation_6h != null ? `${f(s.precipitation_6h)} (6h)` : "-");
      return `
      <tr class="tabular-nums">
        <td data-label="Time (UTC+7)">${escapeHtml(formatTableDateTime(s.time_utc || s.time_local, "-"))}</td>
        <td data-label="Temp (°C)">${escapeHtml(f(s.temperature))}</td>
        <td data-label="Feels (°C)">${escapeHtml(f(s.feels_like))}</td>
        <td data-label="RH (%)">${escapeHtml(f(s.humidity))}</td>
        <td data-label="Pressure (hPa)">${escapeHtml(f(s.pressure))}</td>
        <td data-label="Wind (km/h)">${escapeHtml(f(s.wind_speed))}</td>
        <td data-label="Rain 1h (mm)">${escapeHtml(rainCell)}</td>
        <td data-label="Cloud (%)">${escapeHtml(f(s.cloud_cover))}</td>
        <td data-label="UV">${escapeHtml(f(s.uv_index))}</td>
        <td data-label="Symbol">${window.ERPIcons.weatherSymbolBadgeHtml(s.symbol)}</td>
      </tr>`;
    }).join("") || '<tr><td colspan="10">No hourly forecast steps</td></tr>';

    window.ERPCharts.renderForecastChart($("forecastCanvas"), $("forecastTooltip"), upcomingSteps);

    const fcSteps = upcomingSteps;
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
        title: "Lượng mưa",
        subtitle: "Lượng mưa dự báo phục vụ kế hoạch phun",
        unit: "mm",
        icon: "cloud-rain",
        accentColor: "#0ea5e9",
        chartType: "bar",
        badgeHtml: curSymbolHtml,
        series: [{ label: "Lượng mưa", unit: "mm", color: "#0ea5e9", points: fcPts((s) => s.precipitation_1h ?? ((s.interval_hours || 1) >= 6 ? s.precipitation_6h : null) ?? 0) }],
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

    if (window.ERPAgTechViz && typeof window.ERPAgTechViz.renderForecastNineDayHtml === "function") {
      let fcNineHost = $("forecastNineDayHost");
      if (!fcNineHost && $("tab-forecast")) {
        fcNineHost = document.createElement("div");
        fcNineHost.id = "forecastNineDayHost";
        fcNineHost.style.marginTop = "16px";
        $("tab-forecast").appendChild(fcNineHost);
      }
      if (fcNineHost) {
        const rangeDays = Number(state.forecastRangeDays) || 9;
        const meta = bundle?.dashboard_meta || null;
        fcNineHost.innerHTML = window.ERPAgTechViz.renderForecastNineDayHtml(met, meta, rangeDays);
        window.ERPAgTechViz.mountForecastNineDayCharts(fcNineHost, met, meta, rangeDays);
        fcNineHost.querySelectorAll("[data-fc-range]").forEach((btn) => {
          btn.addEventListener("click", () => {
            state.forecastRangeDays = Number(btn.dataset.fcRange) || 9;
            renderForecast(state.forecast || bundle);
            window.ERPIcons.refresh();
          });
        });
      }
    }
  }

  function renderFieldsAndAssets(fields, assets, providers) {
    $("fieldsList").innerHTML = fields.map((f) => `
      <div class="stack-item">
        <div><strong>${f.name}</strong><div class="kpi-sub">${f.address || f.category}</div></div>
        <span class="badge badge-info">${(f.sites || []).length} site(s)</span>
      </div>
    `).join("") || '<div class="kpi-sub">No fields registered</div>';

    const allAssets = assets || [];
    const safeAssetsPage = renderTablePagination(
      ensureTablePager("assetsBody", "assetsPagination"),
      allAssets.length,
      state.assetsPage,
      PAGE_SIZE,
      (nextPage) => {
        state.assetsPage = nextPage;
        renderFieldsAndAssets(state.fields, state.assets, state.dash?.providers || providers);
        window.ERPIcons.refresh();
      }
    );
    state.assetsPage = safeAssetsPage;
    const assetsSlice = allAssets.slice((safeAssetsPage - 1) * PAGE_SIZE, safeAssetsPage * PAGE_SIZE);
    $("assetsBody").innerHTML = assetsSlice.map((a) => `
      <tr>
        <td data-label="Asset"><div style="display:flex;align-items:center;gap:8px;min-width:0;"><span class="icon-avatar" style="width:32px;height:32px;">${window.ERPIcons.assetIconHtml(a.asset_type, 16)}</span><strong>${escapeHtml(a.name)}</strong></div></td>
        <td data-label="Type">${escapeHtml(a.asset_type)}</td>
        <td data-label="Make / Model">${escapeHtml(a.make || "-")} ${escapeHtml(a.model || "")}</td>
        <td data-label="Capacity / Plate" class="tabular-nums">${escapeHtml(a.capacity_litres ? `${a.capacity_litres} L` : (a.number_plate || "-"))}</td>
        <td data-label="GPS Position" class="mono">${a.position ? `${Number(a.position.latitude).toFixed(5)}, ${Number(a.position.longitude).toFixed(5)}` : "-"}</td>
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
    { key: "precipitation_1h", title: "Lượng mưa", tooltip: "Lượng mưa dự báo", unit: "mm", color: "#0ea5e9", chartType: "bar", pick: (s) => s.precipitation_1h ?? ((s.interval_hours || 1) >= 6 ? s.precipitation_6h : null) },
    { key: "humidity", title: "Độ ẩm tương đối", tooltip: "Độ ẩm không khí tương đối", unit: "%", color: "#14b8a6", chartType: "line", pick: (s) => s.humidity },
    { key: "wind_speed", title: "Tốc độ gió TB", tooltip: "Tốc độ gió trung bình", unit: "km/h", color: "#a78bfa", chartType: "line", pick: (s) => s.wind_speed },
    { key: "pressure", title: "Áp suất khí quyển", tooltip: "Áp suất khí quyển tại trạm", unit: "hPa", color: "#60a5fa", chartType: "line", pick: (s) => s.pressure },
    { key: "cloud_cover", title: "Độ che phủ mây", tooltip: "Tỷ lệ mây che phủ bầu trời", unit: "%", color: "#94a3b8", chartType: "line", pick: (s) => s.cloud_cover },
    { key: "uv_index", title: "Chỉ số UV", tooltip: "Chỉ số tia cực tím (UV)", unit: "UV", color: "#facc15", chartType: "line", pick: (s) => s.uv_index },
  ];

  const apiModeTabsEl = document.querySelector(".api-module-mode-tabs");
  const apiModeTabsHandle = (apiModeTabsEl && window.ERPSlidingTabs)
    ? window.ERPSlidingTabs.bind(apiModeTabsEl, { buttonSelector: "[data-api-mode]", activeClass: "active" })
    : null;

  function renderCompositeBuilder() {
    const devListEl = $("compositeDeviceList");
    const fcListEl = $("compositeForecastList");
    const devCountEl = $("compositeSelectedDevCount");
    const fcCountEl = $("compositeSelectedFcCount");
    const devCatalog = state.moduleCatalog?.devices || [];
    const fcCatalog = state.moduleCatalog?.forecasts || [];

    const validDevToks = new Set(devCatalog.map((d) => d.token));
    Array.from(state.compositeSelectedDevices).forEach((t) => {
      if (!validDevToks.has(t)) state.compositeSelectedDevices.delete(t);
    });
    const validFcToks = new Set(fcCatalog.map((f) => f.token));
    Array.from(state.compositeSelectedForecasts).forEach((t) => {
      if (!validFcToks.has(t)) state.compositeSelectedForecasts.delete(t);
    });

    if (devCountEl) devCountEl.textContent = `${state.compositeSelectedDevices.size} đã chọn`;
    if (fcCountEl) fcCountEl.textContent = `${state.compositeSelectedForecasts.size} đã chọn`;

    if (devListEl) {
      devListEl.innerHTML = devCatalog.map((d) => {
        const checked = state.compositeSelectedDevices.has(d.token) ? "checked" : "";
        return `<label class="composite-check-item">
          <input type="checkbox" data-cmp-dev="${escapeHtml(d.token)}" ${checked} />
          <span class="composite-check-meta">
            <strong>${escapeHtml(d.name)}</strong>
            <small>${escapeHtml(d.project_name || d.source_code || "")}</small>
          </span>
          <span class="badge ${d.active ? "badge-ok" : "badge-muted"}">${d.active ? "ON" : "OFF"}</span>
        </label>`;
      }).join("") || `<div class="kpi-sub">Chưa có thiết bị nào trong catalog</div>`;
      devListEl.querySelectorAll("input[data-cmp-dev]").forEach((cb) => {
        cb.addEventListener("change", () => {
          const tok = cb.dataset.cmpDev;
          if (cb.checked) state.compositeSelectedDevices.add(tok);
          else state.compositeSelectedDevices.delete(tok);
          if (devCountEl) devCountEl.textContent = `${state.compositeSelectedDevices.size} đã chọn`;
          renderCompositeBuilderMap();
        });
      });
    }

    if (fcListEl) {
      fcListEl.innerHTML = fcCatalog.map((f) => {
        const checked = state.compositeSelectedForecasts.has(f.token) ? "checked" : "";
        const coordText = f.latitude != null && f.longitude != null
          ? `${Number(f.latitude).toFixed(4)}, ${Number(f.longitude).toFixed(4)}`
          : (f.project_name || "");
        return `<label class="composite-check-item">
          <input type="checkbox" data-cmp-fc="${escapeHtml(f.token)}" ${checked} />
          <span class="composite-check-meta">
            <strong>${escapeHtml(f.name)}</strong>
            <small class="mono">${escapeHtml(coordText)}</small>
          </span>
          <span class="badge badge-info">Forecast</span>
        </label>`;
      }).join("") || `<div class="kpi-sub">Chưa có điểm dự báo nào trong catalog</div>`;
      fcListEl.querySelectorAll("input[data-cmp-fc]").forEach((cb) => {
        cb.addEventListener("change", () => {
          const tok = cb.dataset.cmpFc;
          if (cb.checked) state.compositeSelectedForecasts.add(tok);
          else state.compositeSelectedForecasts.delete(tok);
          if (fcCountEl) fcCountEl.textContent = `${state.compositeSelectedForecasts.size} đã chọn`;
          renderCompositeBuilderMap();
        });
      });
    }
  }

  function renderCompositeBuilderMap() {
    if (!apiModuleMap || typeof apiModuleMap.renderCompositeLocations !== "function") return;
    const devCatalog = state.moduleCatalog?.devices || [];
    const fcCatalog = state.moduleCatalog?.forecasts || [];
    const dashDevsById = Object.fromEntries((state.dash?.devices || []).map((d) => [d.id, d]));

    const selectedDevs = (state.compositeSelectedDevices.size > 0
      ? devCatalog.filter((d) => state.compositeSelectedDevices.has(d.token))
      : devCatalog
    ).map((cat) => {
      const full = dashDevsById[cat.device_id];
      return {
        id: cat.device_id,
        token: cat.token,
        name: cat.name,
        source_code: cat.source_code,
        active: cat.active,
        coordinates: cat.coordinates || full?.coordinates || null,
      };
    });
    const selectedFcs = state.compositeSelectedForecasts.size > 0
      ? fcCatalog.filter((f) => state.compositeSelectedForecasts.has(f.token))
      : fcCatalog;

    const counts = apiModuleMap.renderCompositeLocations({
      fields: state.fields || [],
      devices: selectedDevs,
      snapshots: state.dash?.snapshots || [],
      forecasts: selectedFcs,
    });
    if ($("apiModuleMapTitle")) {
      $("apiModuleMapTitle").textContent = `Bản đồ GPS Tổng hợp — ${counts.devicePins} thiết bị · ${counts.forecastPins} điểm dự báo`;
    }
    if ($("apiModuleGeoSummary")) {
      $("apiModuleGeoSummary").textContent = `${counts.devicePins} ghim thiết bị · ${counts.forecastPins} ghim dự báo (WGS84)`;
    }
  }

  const apiModuleRowTracker = {
    contextKey: "",
    seenKeys: new Set(),
    pendingCount: 0,
    pillEl: null,
  };

  function ensureUpdatesPill(anchorEl, tracker, scrollTargetEl, onFlush) {
    if (!anchorEl || !anchorEl.parentNode) return null;
    if (!tracker.pillEl || !tracker.pillEl.isConnected) {
      const pill = document.createElement("button");
      pill.type = "button";
      pill.className = "table-updates-pill";
      pill.hidden = true;
      pill.addEventListener("click", () => {
        tracker.pendingCount = 0;
        pill.hidden = true;
        if ($("syncBtn")) $("syncBtn").classList.remove("btn-has-updates");
        if (scrollTargetEl && typeof scrollTargetEl.scrollIntoView === "function") {
          scrollTargetEl.scrollIntoView({ behavior: "smooth", block: "start" });
        }
        if (typeof onFlush === "function") onFlush();
      });
      anchorEl.parentNode.insertBefore(pill, anchorEl);
      tracker.pillEl = pill;
    }
    return tracker.pillEl;
  }

  function applyRowMotion(tbodyEl, tracker, contextKey, rowKeys) {
    if (!tbodyEl) return new Set();
    const isFreshCtx = tracker.contextKey !== contextKey;
    if (isFreshCtx) {
      tracker.contextKey = contextKey;
      tracker.seenKeys = new Set(rowKeys);
      tracker.pendingCount = 0;
      if (tracker.pillEl) tracker.pillEl.hidden = true;
      if ($("syncBtn")) $("syncBtn").classList.remove("btn-has-updates");
      return new Set();
    }
    const newKeys = rowKeys.filter((k) => !tracker.seenKeys.has(k));
    if (!newKeys.length) return new Set();

    const tableWrap = tbodyEl.closest(".table-wrap") || tbodyEl;
    const isScrolledPast = tableWrap.getBoundingClientRect().top < -40;
    if (isScrolledPast) {
      tracker.pendingCount += newKeys.length;
      const pill = ensureUpdatesPill(tableWrap, tracker, tableWrap, () => {
        newKeys.forEach((k) => tracker.seenKeys.add(k));
        renderApiModuleDevice();
      });
      if (pill) {
        pill.textContent = `Có ${tracker.pendingCount} cập nhật mới ↑`;
        pill.hidden = false;
      }
      if ($("syncBtn")) $("syncBtn").classList.add("btn-has-updates");
      return new Set();
    }
    newKeys.forEach((k) => tracker.seenKeys.add(k));
    return new Set(newKeys);
  }

