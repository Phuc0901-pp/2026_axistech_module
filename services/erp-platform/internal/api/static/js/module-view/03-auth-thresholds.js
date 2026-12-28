      state.compareMetricOnly = !state.compareMetricOnly;
      state.comparePage = 1;
      renderCompositeComparison(state.compositeBundle);
    });
  }

  if ($("exportCompareExcelBtn")) {
    $("exportCompareExcelBtn").addEventListener("click", () => {
      if (!state.token || state.mode !== "composite") return;
      const url = `/api/tbsgagtech/v1/modules/composite/compare/export.csv?token=${encodeURIComponent(state.token)}&metric=all&hours=720`;
      window.open(url, "_blank", "noopener");
      notifyToast("info", "Đang xuất file Excel", "Xuất toàn bộ dữ liệu so sánh đã lưu (CSV UTF-8 BOM).");
    });
  }

  if ($("saveComparePairsBtn")) {
    $("saveComparePairsBtn").addEventListener("click", async () => {
      if (!state.token || state.mode !== "composite") return;
      const pairs = state.comparePairs.map((p) => ({
        id: p.id,
        source_a: p.sourceA,
        metric_a: p.metricA,
        source_b: p.sourceB,
        metric_b: p.metricB,
      }));
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/composite/compare-pairs", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ module_token: state.token, pairs }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        if (state.compositeBundle) state.compositeBundle.compare_pairs = data.compare_pairs || pairs;
        notifyToast("success", "Đã lưu cặp so sánh", `${data.count ?? pairs.length} cặp đã được lưu cố định.`);
      } catch (err) {
        notifyToast("error", "Lưu cặp so sánh thất bại", err.message);
      }
    });
  }

  if ($("standaloneTourBtn") && window.ERPGuidedTour) {
    $("standaloneTourBtn").addEventListener("click", () => {
      const steps = [
        {
          selector: ".standalone-header",
          title: "Trạng thái kết nối thời gian thực",
          body: "Theo dõi tình trạng ON/OFF, thời điểm cập nhật UTC+7, nút sao chép nhanh liên kết chia sẻ và đổi giao diện Sáng/Tối.",
        },
      ];
      if (state.mode === "composite") {
        steps.push({
          selector: "#compositeSidebar",
          title: "Danh mục 2 khối (Thiết bị & Dự báo)",
          body: "Chuyển đổi tức thì giữa tất cả thiết bị và điểm dự báo thời tiết nằm trong cùng 1 API tổng hợp.",
        });
      }
      steps.push(
        {
          selector: "#standaloneMap",
          title: "Bản đồ vệ tinh đa điểm GPS",
          body: "Hiển thị đầy đủ ghim GPS của thiết bị và điểm dự báo. Bấm vào từng ghim để xem nhanh thông số hoặc chuyển góc nhìn.",
        },
        {
          selector: "#standaloneMetricPills",
          title: "Chọn thông số (5 mục/trang)",
          body: "Duyệt qua toàn bộ 12+ thông số cảm biến (bao gồm Hướng gió có mũi tên la bàn) bằng thanh phân trang gọn.",
        },
        {
          selector: "#standaloneDateSearch",
          title: "Lọc đồng bộ theo ngày & Đồ thị trực tiếp",
          body: "Lọc bảng dữ liệu và đồ thị cùng lúc theo ngày UTC+7. Khi có dòng mới trong lúc cuộn xuống, nút nổi phía trên bảng sẽ giữ vị trí đọc ổn định.",
        }
      );
      if (state.mode === "composite") {
        steps.push({
          selector: "#compositeCompareCard",
          title: "So sánh chênh lệch (%) giữa các nguồn",
          body: "Gắn bất kỳ cặp dữ liệu Thiết bị ↔ Dự báo (hoặc Thiết bị ↔ Thiết bị) để tính độ lệch tuyệt đối và phần trăm. Nếu một bên thiếu dữ liệu, hệ thống tính 0% sai lệch.",
        });
      }
      window.ERPGuidedTour.start(steps, { storageKey: "axs_module_tour_v1" });
    });
  }

  if ($("standaloneDateSearch")) {
    const applyStandaloneDate = (e) => {
      const val = String(e.target.value || "").trim();
      if (val !== "" && !/^(19|20)\d{2}-\d{2}-\d{2}$/.test(val)) return;
      if (state.filterDate === val && e.type === "input") return;
      state.filterDate = val;
      state.page = 1;
      if (state.data) {
        const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
        if (activeKind === "devices") renderDeviceView(state.data);
        else renderForecastView(state.data);
      }
    };
    $("standaloneDateSearch").addEventListener("input", applyStandaloneDate);
    $("standaloneDateSearch").addEventListener("change", applyStandaloneDate);
  }

  if ($("standaloneDateClearBtn")) {
    $("standaloneDateClearBtn").addEventListener("click", () => {
      state.filterDate = "";
      state.page = 1;
      const inputEl = $("standaloneDateSearch");
      if (inputEl) inputEl.value = "";
      if (state.data) {
        const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
        if (activeKind === "devices") renderDeviceView(state.data);
        else renderForecastView(state.data);
      }
    });
  }

  document.querySelectorAll(".map-btn-group").forEach((grp) => {
    grp.addEventListener("click", (e) => {
      const btn = e.target.closest("button");
      if (!btn) return;
      if (btn.dataset.fit) { standaloneMap.fitBounds(); return; }
      if (btn.dataset.layer) {
        grp.querySelectorAll("button[data-layer]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        standaloneMap.setBaseLayer(btn.dataset.layer);
      }
    });
  });

  if (!parseRouteToken()) {
    $("standaloneError").textContent = "Invalid module URL: missing encrypted dev_ or fcp_ resource token.";
    $("standaloneError").style.display = "block";
    return;
  }

  function setAuthGateMessage(msg, isError = false) {
    const el = $("modAuthMessage");
    if (!el) return;
    el.textContent = msg || "";
    el.classList.toggle("is-error", Boolean(isError));
  }

  function clearChangePwInputs() {
    if ($("modChgCurrentPw")) $("modChgCurrentPw").value = "";
    if ($("modChgNewPw")) $("modChgNewPw").value = "";
    if ($("modChgConfirmPw")) $("modChgConfirmPw").value = "";
  }

  function switchAuthTab(tab) {
    const isReg = tab === "register";
    const isChange = tab === "change_password";
    const tabsEl = document.querySelector("#moduleAuthGate .mod-auth-tabs");
    if (tabsEl) tabsEl.hidden = isChange;
    if ($("modLoginForm")) $("modLoginForm").hidden = isReg || isChange;
    if ($("modRegisterForm")) $("modRegisterForm").hidden = !isReg || isChange;
    if ($("modChangePwForm")) $("modChangePwForm").hidden = !isChange;
    if (isChange && $("modAuthPreviewBox")) $("modAuthPreviewBox").hidden = true;
    if ($("modAuthTabLogin")) $("modAuthTabLogin").className = isReg ? "btn btn-ghost btn-sm" : "btn btn-primary btn-sm";
    if ($("modAuthTabRegister")) $("modAuthTabRegister").className = isReg ? "btn btn-primary btn-sm" : "btn btn-ghost btn-sm";
    setAuthGateMessage("");
  }

  function startStandaloneClock() {
    if (state.clockStarted) return;
    state.clockStarted = true;
    const tick = () => {
      const el = $("standaloneUpdatedAt");
      if (el && window.ERPTime && typeof window.ERPTime.nowTime === "function") {
        el.textContent = `${window.ERPTime.nowTime()} UTC+7`;
      }
    };
    tick();
    setInterval(tick, 1000);
  }

  function syncAuthenticatedUserBadge(user) {
    const badge = $("standaloneUserBadge");
    const nameEl = $("standaloneUserName");
    if (!badge || !nameEl) return;
    if (user && (user.full_name || user.email)) {
      nameEl.textContent = user.full_name || user.email;
      badge.title = user.email || "";
      badge.hidden = false;
    } else {
      nameEl.textContent = "";
      badge.title = "";
      badge.hidden = true;
    }
  }

  function getThresholdSources() {
    if (state.mode === "composite" && state.compositeBundle) {
      const sources = [];
      const devs = Array.isArray(state.compositeBundle.devices) ? state.compositeBundle.devices : [];
      devs.forEach((d) => {
        const name = d.device?.name || d.device?.external_id || "Thiết bị";
        const metricSet = new Set();
        (d.available_metrics || []).forEach((k) => { if (k) metricSet.add(k); });
        (d.latest_readings || []).forEach((r) => {
          if (!r || !r.metric) return;
          metricSet.add(r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric);
        });
        if (state.activeCompositeItem?.kind === "devices" && state.activeCompositeItem?.token === d.token) {
          (state.data?.available_metrics || []).forEach((k) => { if (k) metricSet.add(k); });
        }
        const metrics = metricSet.size ? Array.from(metricSet) : ["temperature"];
        sources.push({
          token: d.token,
          kind: "devices",
          rawLabel: name,
          label: `Thiết bị: ${name}`,
          metrics,
        });
      });
      const fcs = Array.isArray(state.compositeBundle.forecasts) ? state.compositeBundle.forecasts : [];
      fcs.forEach((f) => {
        const name = f.name || "Dự báo thời tiết";
        sources.push({
          token: f.token,
          kind: "forecast",
          rawLabel: name,
          label: `Dự báo: ${name}`,
          metrics: FORECAST_METRICS.map((m) => m.key),
        });
      });
      return sources;
    }
    const title = $("standaloneTitle")?.textContent?.trim() || "API Page";
    if (state.mode === "forecast") {
      return [{
        token: state.token,
        kind: "forecast",
        rawLabel: title,
        label: `Dự báo: ${title}`,
        metrics: FORECAST_METRICS.map((m) => m.key),
      }];
    }
    return [{
      token: state.token,
      kind: "devices",
      rawLabel: title,
      label: `Thiết bị: ${title}`,
      metrics: (state.data?.available_metrics && state.data.available_metrics.length) ? state.data.available_metrics : ["temperature"],
    }];
  }

  function populateThresholdMetrics(sourceToken) {
    const sel = $("stThresholdMetric");
    if (!sel) return;
    const sources = getThresholdSources();
    const src = sources.find((s) => s.token === sourceToken) || sources[0];
    if (!src) {
      sel.innerHTML = `<option value="temperature">Nhiệt độ không khí (°C)</option>`;
      return;
    }
    if (src.kind === "forecast") {
      sel.innerHTML = FORECAST_METRICS.map((f) => `<option value="${escapeHtml(f.key)}">${escapeHtml(f.title)} (${escapeHtml(f.unit)})</option>`).join("");
    } else {
      sel.innerHTML = src.metrics.map((k) => {
        const meta = window.ERPIcons.getMetricMeta(k);
        return `<option value="${escapeHtml(k)}">${escapeHtml(meta.label)}</option>`;
      }).join("");
    }
  }

  async function refreshStandaloneThresholds() {
    const tbody = $("stThresholdRulesBody");
    if (!tbody) return;
    const res = await fetch(`/api/tbsgagtech/v1/modules/thresholds?module_token=${encodeURIComponent(state.token)}`);
    const data = res.ok ? await res.json() : { items: [] };
    const items = data.items || [];
    tbody.innerHTML = items.map((r) => {
      const condTxt = r.condition === "in_range" ? "Trong khoảng" : "Ngoài khoảng";
      const minStr = r.min_value != null ? Number(r.min_value).toFixed(2) : "-∞";
      const maxStr = r.max_value != null ? Number(r.max_value).toFixed(2) : "+∞";
      const fcMeta = FORECAST_METRICS.find((f) => f.key === r.metric);
      const metricLabel = r.module_kind === "forecast" && fcMeta
        ? `${fcMeta.title} (${fcMeta.unit})`
        : (window.ERPIcons.getMetricMeta(r.metric).label || r.metric);
      return `<tr>
        <td>${escapeHtml(r.module_label || "-")}</td>
        <td>${escapeHtml(metricLabel)}</td>
        <td class="tabular-nums">${escapeHtml(condTxt)} [${escapeHtml(minStr)} .. ${escapeHtml(maxStr)}]</td>
        <td>${escapeHtml(r.notify_email)}</td>
        <td class="tabular-nums">${Number(r.trigger_count || 0)}</td>
        <td><button type="button" class="erp-chart-btn erp-chart-date-clear" data-st-del-thr="${escapeHtml(r.id)}">&times;</button></td>
      </tr>`;
    }).join("") || `<tr><td colspan="6">Chưa có ngưỡng cảnh báo nào</td></tr>`;
    tbody.querySelectorAll("[data-st-del-thr]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const delRes = await fetch(`/api/tbsgagtech/v1/modules/thresholds/${encodeURIComponent(btn.dataset.stDelThr)}`, { method: "DELETE" });
        if (delRes.ok) await refreshStandaloneThresholds();
      });
    });
  }

  function startRealtimeStreams() {
    if (state.sseStarted) return;
    state.sseStarted = true;
    const es = new EventSource("/api/erp/v1/events");
    es.addEventListener("connected", () => {
      $("standaloneLiveBadge").className = "status-pill live";
    });
    es.addEventListener("sync_update", () => refreshModule({ background: true }));
    es.onerror = () => {
      $("standaloneLiveBadge").className = "status-pill connecting";
    };
    setInterval(() => refreshModule({ background: true }), AUTO_POLL_MS);
  }

  async function checkModuleAuthAndBoot() {
    const gate = $("moduleAuthGate");
    try {
      const res = await fetch(`/api/tbsgagtech/v1/modules/auth/me?module_token=${encodeURIComponent(state.token)}`);
      const info = res.ok ? await res.json() : { authenticated: false };
      state.authChecked = true;
      state.isAdminSession = Boolean(info.admin_session);
      if (info.authenticated) {
        state.authUser = info;
        syncAuthenticatedUserBadge(info);
        if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
        if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = false;
        if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = info.is_module_user === false;
        if (info.must_change_password && !state.pwChangeSkipped) {
          if (gate) gate.hidden = false;
          switchAuthTab("change_password");
          if ($("modAuthPageLabel")) $("modAuthPageLabel").textContent = "Lần đăng nhập đầu tiên — bạn có thể đổi mật khẩu mới hoặc bỏ qua";
          if ($("modChgSkipBtn")) $("modChgSkipBtn").hidden = false;
          window.ERPIcons.refresh();
        } else {
          if (gate) gate.hidden = true;
          clearChangePwInputs();
          refreshModule();
          startRealtimeStreams();
        }
      } else {
        state.authUser = null;
        syncAuthenticatedUserBadge(null);
        if (gate) gate.hidden = false;
        switchAuthTab("login");
        if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
        if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = true;
        if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = true;
        if ($("standaloneTitle")) $("standaloneTitle").textContent = "Yêu cầu đăng nhập API Page";
        window.ERPIcons.refresh();
      }
    } catch (_) {
      if (gate) gate.hidden = false;
    }
  }

  function closeModuleAuthGate() {
    const gate = $("moduleAuthGate");
    if (gate) gate.hidden = true;
    clearChangePwInputs();
    if (state.authUser) {
      state.pwChangeSkipped = true;
      syncAuthenticatedUserBadge(state.authUser);
      if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = true;
      if ($("standaloneLogoutBtn")) $("standaloneLogoutBtn").hidden = false;
      if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = state.authUser.is_module_user === false;
      refreshModule();
      startRealtimeStreams();
      return;
    }
    if ($("standaloneOpenAuthBtn")) $("standaloneOpenAuthBtn").hidden = false;
    if (state.isAdminSession) {
      refreshModule();
      startRealtimeStreams();
    } else if ($("standaloneSubtitle")) {
      $("standaloneSubtitle").textContent = "Vui lòng nhấn Đăng nhập để xem dữ liệu API Page";
    }
  }

  if ($("modAuthCloseBtn")) {
    $("modAuthCloseBtn").addEventListener("click", closeModuleAuthGate);
  }
  if ($("standaloneOpenAuthBtn")) {
    $("standaloneOpenAuthBtn").addEventListener("click", () => {
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      $("standaloneOpenAuthBtn").hidden = true;
    });
  }
  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape") return;
    if ($("standaloneThresholdModal")?.classList.contains("open")) {
      $("standaloneThresholdModal").classList.remove("open");
      return;
    }
    if ($("moduleAuthGate") && !$("moduleAuthGate").hidden) {
      closeModuleAuthGate();
    }
  });
  if ($("standaloneThresholdModal")) {
    $("standaloneThresholdModal").addEventListener("click", (ev) => {
      if (ev.target === $("standaloneThresholdModal")) {
        $("standaloneThresholdModal").classList.remove("open");
      }
    });
  }

  if ($("modAuthTabLogin")) $("modAuthTabLogin").addEventListener("click", () => switchAuthTab("login"));
  if ($("modAuthTabRegister")) $("modAuthTabRegister").addEventListener("click", () => switchAuthTab("register"));

  if ($("modLoginForm")) {
    $("modLoginForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      setAuthGateMessage("Đang xác thực...");
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/auth/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            email: ($("modLoginEmail")?.value || "").trim().toLowerCase(),
            password: $("modLoginPassword")?.value || "",
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        const submittedPw = $("modLoginPassword")?.value || "";
        if ($("modLoginPassword")) $("modLoginPassword").value = "";
        if (data.must_change_password && $("modChgCurrentPw")) {
          $("modChgCurrentPw").value = submittedPw;
        }
        state.pwChangeSkipped = false;
        setAuthGateMessage("");
        await checkModuleAuthAndBoot();
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modRegisterForm")) {
    $("modRegisterForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      setAuthGateMessage("Đang đăng ký & gửi email kích hoạt (24 giờ)...");
      if ($("modAuthPreviewBox")) $("modAuthPreviewBox").hidden = true;
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/users/register", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            full_name: ($("modRegName")?.value || "").trim(),
            email: ($("modRegEmail")?.value || "").trim().toLowerCase(),
            password: $("modRegPassword")?.value || "",
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        setAuthGateMessage(data.message || "Đăng ký thành công. Vui lòng kiểm tra email (hiệu lực 24 giờ).");
        if (data.activation_preview_url && $("modAuthPreviewBox") && $("modAuthPreviewLink")) {
          $("modAuthPreviewLink").href = data.activation_preview_url;
          $("modAuthPreviewBox").hidden = false;
        }
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modChangePwForm")) {
    $("modChangePwForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const currentPassword = $("modChgCurrentPw")?.value || "";
      const newPassword = $("modChgNewPw")?.value || "";
      const confirmPassword = $("modChgConfirmPw")?.value || "";
      if (newPassword !== confirmPassword) {
        setAuthGateMessage("Mật khẩu xác nhận không khớp.", true);
        return;
      }
      setAuthGateMessage("Đang cập nhật mật khẩu...");
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/auth/change-password", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: state.token,
            current_password: currentPassword,
            new_password: newPassword,
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        clearChangePwInputs();
        state.pwChangeSkipped = true;
        if (state.authUser) state.authUser.must_change_password = false;
        notifyToast("success", "Đổi mật khẩu thành công", "Mật khẩu mới đã được áp dụng cho tài khoản này.");
        await checkModuleAuthAndBoot();
      } catch (err) {
        setAuthGateMessage(err.message, true);
      }
    });
  }

  if ($("modChgSkipBtn")) {
    $("modChgSkipBtn").addEventListener("click", () => {
      state.pwChangeSkipped = true;
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = true;
      refreshModule();
      startRealtimeStreams();
    });
  }

  if ($("standaloneChangePwBtn")) {
    $("standaloneChangePwBtn").addEventListener("click", () => {
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      switchAuthTab("change_password");
      if ($("modAuthPageLabel")) $("modAuthPageLabel").textContent = "Cập nhật mật khẩu tài khoản API Page";
      if ($("modChgSkipBtn")) $("modChgSkipBtn").hidden = true;
      window.ERPIcons.refresh();
    });
  }

  if ($("standaloneLogoutBtn")) {
    $("standaloneLogoutBtn").addEventListener("click", async () => {
      const wasAdminOnly = Boolean(state.authUser && state.authUser.is_module_user === false);
      await fetch("/api/tbsgagtech/v1/modules/auth/logout", { method: "POST" });
      if (wasAdminOnly) {
        await fetch("/api/auth/logout", { method: "POST" });
      }
      state.authUser = null;
      state.pwChangeSkipped = false;
      syncAuthenticatedUserBadge(null);
      clearChangePwInputs();
      if ($("moduleAuthGate")) $("moduleAuthGate").hidden = false;
      switchAuthTab("login");
      $("standaloneLogoutBtn").hidden = true;
      if ($("standaloneChangePwBtn")) $("standaloneChangePwBtn").hidden = true;
    });
  }

  if ($("stThresholdSource")) {
    $("stThresholdSource").addEventListener("change", (ev) => {
      populateThresholdMetrics(ev.target.value);
    });
  }

  if ($("standaloneThresholdBtn")) {
    $("standaloneThresholdBtn").addEventListener("click", async () => {
      const modal = $("standaloneThresholdModal");
      if (!modal) return;
      const sources = getThresholdSources();
      const srcSel = $("stThresholdSource");
      const preferredToken = state.activeCompositeItem?.token || state.token;
      if (srcSel) {
        srcSel.innerHTML = sources.map((s) => `<option value="${escapeHtml(s.token)}">${escapeHtml(s.label)}</option>`).join("");
        if (sources.some((s) => s.token === preferredToken)) srcSel.value = preferredToken;
      }
      const chosenToken = srcSel ? srcSel.value : preferredToken;
      populateThresholdMetrics(chosenToken);
      const metricSel = $("stThresholdMetric");
      if (metricSel && state.metric && Array.from(metricSel.options).some((o) => o.value === state.metric)) {
        metricSel.value = state.metric;
      }
      if ($("stThresholdEmail") && state.authUser?.email) {
        $("stThresholdEmail").value = state.authUser.email;
      }
      if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = "";
      modal.classList.add("open");
      await refreshStandaloneThresholds();
    });
  }
  if ($("closeStandaloneThresholdBtn")) {
    $("closeStandaloneThresholdBtn").addEventListener("click", () => $("standaloneThresholdModal")?.classList.remove("open"));
  }
  if ($("standaloneThresholdForm")) {
    $("standaloneThresholdForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const minRaw = $("stThresholdMin")?.value;
      const maxRaw = $("stThresholdMax")?.value;
      const sources = getThresholdSources();
      const selectedToken = $("stThresholdSource")?.value || state.token;
      const selectedSrc = sources.find((s) => s.token === selectedToken);
      try {
        const res = await fetch("/api/tbsgagtech/v1/modules/thresholds", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            module_token: selectedToken,
            module_label: selectedSrc?.rawLabel || $("standaloneTitle")?.textContent || "API Page",
            metric: $("stThresholdMetric")?.value || "",
            condition: $("stThresholdCondition")?.value || "out_of_range",
            min_value: minRaw !== "" ? Number(minRaw) : null,
            max_value: maxRaw !== "" ? Number(maxRaw) : null,
            notify_email: ($("stThresholdEmail")?.value || "").trim().toLowerCase(),
            cooldown_min: Number($("stThresholdCooldown")?.value || 30),
          }),
        });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) throw new Error(data.detail || `HTTP ${res.status}`);
        if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = "Đã lưu ngưỡng cảnh báo email.";
        await refreshStandaloneThresholds();
        notifyToast("success", "Đã lưu ngưỡng email", ($("stThresholdEmail")?.value || "").trim());
      } catch (err) {
        if ($("stThresholdFeedback")) $("stThresholdFeedback").textContent = err.message;
      }
    });
  }

  if ($("compositeMenuToggleBtn")) {
    $("compositeMenuToggleBtn").addEventListener("click", () => {
      const sb = $("compositeSidebar");
      if (!sb) return;
      const isOpen = sb.classList.toggle("is-mobile-open");
      $("compositeMenuToggleBtn").setAttribute("aria-expanded", String(isOpen));
    });
  }

  let resizeTimer = null;
  const handleResponsiveReflow = () => {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(() => {
      standaloneMap.invalidateSize();
      const nowMobile = isMobileViewport();
      const modeChanged = nowMobile !== lastMobileState;
      lastMobileState = nowMobile;
      if (modeChanged) {
        state.page = 1;
        state.comparePage = 1;
        if (state.mode === "composite" && state.compositeBundle) {
          renderCompositeComparison(state.compositeBundle);
        }
        refreshModule();
        return;
      }
      if (!state.data) return;
      const activeKind = state.mode === "composite" ? (state.activeCompositeItem?.kind || "devices") : state.mode;
      if (activeKind === "devices") renderDeviceView(state.data);
      else renderForecastView(state.data);
    }, 180);
  };
  window.addEventListener("resize", handleResponsiveReflow);
  window.addEventListener("orientationchange", handleResponsiveReflow);

  ensureHeaderCopyButton();
  startStandaloneClock();
  window.ERPIcons.refresh();
  checkModuleAuthAndBoot();
})();
