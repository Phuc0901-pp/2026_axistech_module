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
