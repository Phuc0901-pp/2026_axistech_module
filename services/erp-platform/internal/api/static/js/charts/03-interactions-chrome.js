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
