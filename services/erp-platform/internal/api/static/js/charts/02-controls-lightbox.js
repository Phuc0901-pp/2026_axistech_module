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

