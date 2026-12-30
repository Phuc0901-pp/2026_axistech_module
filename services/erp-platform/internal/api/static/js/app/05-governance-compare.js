  function renderDailyReports() {
    const payload = state.dailyReports || {};
    const mode = String(payload.mode || "DRY_RUN_PREVIEW");
    const schedule = String(payload.schedule_vn || "07:00 UTC+7");
    const reports = payload.reports || [];

    if ($("dailyReportModeBadge")) {
      $("dailyReportModeBadge").className = `badge ${mode === "SMTP_ACTIVE" ? "badge-ok" : "badge-warn"}`;
      $("dailyReportModeBadge").textContent = mode;
    }
    if ($("dailyReportScheduleBadge")) {
      $("dailyReportScheduleBadge").textContent = schedule;
    }

    const repBody = $("dailyReportsBody");
    if (repBody) {
      const safeRepPage = renderTablePagination(
        ensureTablePager("dailyReportsBody", "dailyReportsPagination"),
        reports.length,
        state.dailyReportsPage,
        PAGE_SIZE,
        (nextPage) => {
          state.dailyReportsPage = nextPage;
          renderDailyReports();
        }
      );
      state.dailyReportsPage = safeRepPage;
      const repSlice = reports.slice((safeRepPage - 1) * PAGE_SIZE, safeRepPage * PAGE_SIZE);
      repBody.innerHTML = repSlice.map((rep) => {
        const isErr = Boolean(rep.error_message);
        const stBadge = isErr
          ? `<span class="badge badge-danger">LỖI GỬI</span>`
          : rep.delivery_mode === "SMTP_SENT"
            ? `<span class="badge badge-ok">SMTP SENT</span>`
            : `<span class="badge badge-info">${escapeHtml(rep.delivery_mode || "DRY_RUN_PREVIEW")}</span>`;
        return `
          <tr class="clickable-row" data-report-id="${escapeHtml(rep.id)}">
            <td data-label="Thời gian gửi (UTC+7)" class="tabular-nums">${escapeHtml(window.ERPTime.formatDateTime(rep.sent_at_utc, "-"))}</td>
            <td data-label="Ngày (VN)" class="tabular-nums">${escapeHtml(rep.report_date_vn || "-")}</td>
            <td data-label="Chế độ"><span class="badge badge-muted">${escapeHtml(rep.delivery_mode || mode)}</span></td>
            <td data-label="Tổng / Page / Data" class="tabular-nums">${Number(rep.total_hits || 0)} / ${Number(rep.page_hits || 0)} / ${Number(rep.api_hits || 0)}</td>
            <td data-label="Thiết bị" class="tabular-nums">${Number(rep.unique_devices || 0)}</td>
            <td data-label="Trạng thái / Tiêu đề">${stBadge}<div class="kpi-sub">${escapeHtml(rep.error_message || rep.subject || "-")}</div></td>
          </tr>
        `;
      }).join("") || '<tr><td colspan="6">Chưa có báo cáo email nào được tạo</td></tr>';
    }

    const frame = $("dailyReportPreviewFrame");
    if (frame) {
      const selected = reports.find((r) => r.id === state.selectedReportId) || reports[0];
      if (selected && selected.body_html) {
        frame.srcdoc = selected.body_html;
      } else {
        frame.srcdoc = `<!DOCTYPE html><html lang="vi"><body style="font-family:Inter,system-ui,sans-serif;padding:20px;color:#334155;background:#ffffff;margin:0;"><p style="margin:0;font-size:14px;">Chưa có báo cáo nào. Nhấn <strong>Tạo / Gửi Báo Cáo Thử Ngay</strong> để xem trước nội dung email báo cáo 07:00 UTC+7.</p></body></html>`;
      }
    }
  }

  function renderSavedComposites() {
    const tbody = $("savedCompositesBody");
    const badgeEl = $("savedCompositesTotalBadge");
    const pagerEl = $("savedCompositesPagination");
    if (!tbody) return;
    const items = state.savedComposites || [];
    const meta = state.savedCompositesMeta || { page: 1, page_size: 3, total_count: 0, total_pages: 1 };
    if (badgeEl) badgeEl.textContent = String(meta.total_count || 0);
    tbody.innerHTML = items.map((it) => {
      const isAct = Boolean(state.compositeResult?.token && it.token === state.compositeResult.token);
      return `
      <tr class="composite-saved-row ${isAct ? "is-active" : ""}" data-saved-id="${escapeHtml(it.id)}" title="Nhấn để nạp lại cấu hình cũ">
        <td data-label="Tên cấu hình"><strong>${escapeHtml(it.title || "API Tổng hợp")}</strong></td>
        <td data-label="Thành phần" class="tabular-nums">${Number(it.device_count || 0)} thiết bị · ${Number(it.forecast_count || 0)} dự báo</td>
        <td data-label="Tạo lúc (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(it.created_at_utc, "-"))}</td>
        <td data-label="Thao tác">
          <button type="button" class="erp-chart-btn erp-chart-date-clear" data-del-saved="${escapeHtml(it.id)}" aria-label="Xóa cấu hình">&times;</button>
        </td>
      </tr>
    `;
    }).join("") || `<tr><td colspan="4">Chưa có API Tổng hợp nào được lưu</td></tr>`;

    tbody.querySelectorAll("tr.composite-saved-row").forEach((tr) => {
      tr.addEventListener("click", (ev) => {
        if (ev.target.closest("[data-del-saved]")) return;
        const found = items.find((x) => x.id === tr.dataset.savedId);
        if (!found) return;
        state.compositeSelectedDevices = new Set(found.device_tokens || []);
        state.compositeSelectedForecasts = new Set(found.forecast_tokens || []);
        state.compositeResult = found;
        state.compositeActiveBundle = null;
        if ($("compositeTitleInput")) $("compositeTitleInput").value = found.title || "";
        renderApiModuleDevice();
        loadCompositeDetailBundle(found.token).then(() => {
          $("compositeDetailWorkspace")?.scrollIntoView({ behavior: "smooth", block: "start" });
        }).catch(() => {});
        notifyToast("info", "Đã nạp lại cấu hình API Tổng hợp", found.title || "");
      });
    });

    tbody.querySelectorAll("[data-del-saved]").forEach((btn) => {
      btn.addEventListener("click", async (ev) => {
        ev.stopPropagation();
        try {
          await api(`/api/tbsgagtech/v1/modules/composite/saved/${encodeURIComponent(btn.dataset.delSaved)}`, { method: "DELETE" });
          await refreshSavedComposites();
          notifyToast("success", "Đã xóa API Tổng hợp", "Cấu hình đã được gỡ bỏ");
        } catch (err) {
          notifyToast("error", "Không thể xóa cấu hình", err.message);
        }
      });
    });

    if (pagerEl) {
      const total = Number(meta.total_count || 0);
      const totalPages = Math.max(1, Number(meta.total_pages || 1));
      const curPage = Math.min(Math.max(1, Number(meta.page || 1)), totalPages);
      if (!total) {
        pagerEl.innerHTML = `<span class="kpi-sub">0 cấu hình (3/trang)</span>`;
      } else {
        let btns = "";
        for (let p = 1; p <= totalPages; p++) {
          btns += `<button type="button" class="page-btn ${p === curPage ? "active" : ""}" data-saved-page="${p}">${p}</button>`;
        }
        pagerEl.innerHTML = `<span class="tabular-nums">Trang <strong>${curPage}/${totalPages}</strong> · <strong>${total}</strong> cấu hình (3/trang)</span><div class="page-controls">${btns}</div>`;
        pagerEl.querySelectorAll("[data-saved-page]").forEach((b) => {
          b.addEventListener("click", () => {
            state.savedCompositesPage = Number(b.dataset.savedPage) || 1;
            refreshSavedComposites().catch(() => {});
          });
        });
      }
    }
  }

  async function refreshSavedComposites() {
    const res = await api(`/api/tbsgagtech/v1/modules/composite/saved?page=${state.savedCompositesPage}&page_size=3`).catch(() => null);
    if (!res) return;
    state.savedComposites = res.items || [];
    state.savedCompositesMeta = res.pagination || { page: 1, page_size: 3, total_count: 0, total_pages: 1 };
    renderSavedComposites();
  }

  function erpComputeDeviation(valA, valB) {
    const a = valA == null ? NaN : Number(valA);
    const b = valB == null ? NaN : Number(valB);
    if (!isFinite(a) || !isFinite(b)) return { absDiff: 0, pctDiff: 0, missing: true };
    const absDiff = a - b;
    const base = Math.abs(b) > 1e-9 ? Math.abs(b) : (Math.abs(a) > 1e-9 ? Math.abs(a) : 0);
    return { absDiff, pctDiff: base > 0 ? (Math.abs(absDiff) / base) * 100 : 0, missing: false };
  }

  function buildErpCompareSources(bundle) {
    const sources = [];
    (bundle?.devices || []).forEach((item) => {
      const metrics = {};
      (item.latest_readings || []).forEach((r) => {
        if (!r || !r.metric || r.value == null) return;
        const k = r.depth_level ? `${r.metric}_d${r.depth_level}` : r.metric;
        const meta = window.ERPIcons.getMetricMeta(r.metric, r.depth_level);
        metrics[k] = { label: meta.label || k, value: Number(r.value), unit: r.unit || "" };
      });
      sources.push({
        id: `dev:${item.token}`,
        kind: "devices",
        name: `[TB] ${item.device?.name || item.device?.external_id || "Thiết bị"}`,
        metrics,
      });
    });
    (bundle?.forecasts || []).forEach((item) => {
      const cur = item.current || {};
      const metrics = {};
      API_FORECAST_METRICS.forEach((fm) => {
        const raw = cur[fm.key];
        metrics[fm.key] = { label: fm.title, value: raw != null && isFinite(Number(raw)) ? Number(raw) : null, unit: fm.unit };
      });
      sources.push({
        id: `fc:${item.token}`,
        kind: "forecast",
        name: `[DB] ${item.name || "Dự báo"}`,
        metrics,
      });
    });
    return sources;
  }

  function fillErpCompareMetricSelect(selEl, srcObj) {
    if (!selEl) return;
    const prev = selEl.value;
    const entries = srcObj ? Object.entries(srcObj.metrics || {}) : [];
    selEl.innerHTML = entries.map(([k, m]) =>
      `<option value="${escapeHtml(k)}">${escapeHtml(m.label)}${m.unit ? ` (${escapeHtml(m.unit)})` : ""}</option>`
    ).join("") || `<option value="">Không có thông số</option>`;
    if (prev && entries.some(([k]) => k === prev)) selEl.value = prev;
  }

  function renderErpCompositeUsers() {
    const tbody = $("erpCompositeUsersBody");
    const activeTok = state.compositeResult?.token || "";
    if (!tbody) return;
    const allUsers = state.moduleUsers?.items || [];
    const scoped = allUsers.filter((u) => u.module_token === activeTok);
    tbody.innerHTML = scoped.map((u) => {
      const badgeCls = u.status === "ACTIVE" ? "badge-ok" : (u.status === "LOCKED" ? "badge-danger" : (u.status === "EXPIRED" ? "badge-muted" : "badge-warn"));
      const stLabel = u.status === "ACTIVE" ? "Hoạt động" : (u.status === "LOCKED" ? "Đã khóa" : (u.status === "EXPIRED" ? "Hết hạn 24h" : "Chờ kích hoạt"));
      const timeInfo = u.status === "ACTIVE"
        ? `Hoạt động: ${formatTableDateTime(u.last_activity_at_utc || u.last_login_at_utc || u.activated_at_utc, "-")}`
        : `Hạn KH: ${formatTableDateTime(u.activation_expires_at_utc, "-")}`;
      return `<tr>
        <td data-label="Email / Họ tên"><strong>${escapeHtml(u.email)}</strong><div class="kpi-sub">${escapeHtml(u.full_name || "")}</div></td>
        <td data-label="Trạng thái"><span class="badge ${badgeCls}">${escapeHtml(stLabel)}</span></td>
        <td data-label="Hạn KH / Hoạt động" class="tabular-nums">${escapeHtml(timeInfo)}</td>
        <td data-label="Thao tác">
          <div style="display:flex;gap:4px;flex-wrap:wrap;">
            ${u.status !== "LOCKED"
              ? `<button type="button" class="btn btn-ghost btn-sm" data-cu-act="lock" data-cu-id="${escapeHtml(u.id)}">Vô hiệu hóa</button>`
              : `<button type="button" class="btn btn-ghost btn-sm" data-cu-act="unlock" data-cu-id="${escapeHtml(u.id)}">Mở lại</button>`}
            <button type="button" class="btn btn-ghost btn-sm" data-cu-act="resend" data-cu-id="${escapeHtml(u.id)}">Gửi lại</button>
            <button type="button" class="btn btn-ghost btn-sm" style="color:var(--danger,#ef4444);" data-cu-del="${escapeHtml(u.id)}" data-cu-email="${escapeHtml(u.email)}">Xóa</button>
          </div>
        </td>
      </tr>`;
    }).join("") || `<tr><td colspan="4">Chưa có tài khoản nào đăng ký cho API Tổng hợp này</td></tr>`;

    tbody.querySelectorAll("[data-cu-act]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const resp = await api(`/api/erp/v1/modules/users/${encodeURIComponent(btn.dataset.cuId)}/status`, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ action: btn.dataset.cuAct }),
          });
          notifyToast("success", "Đã cập nhật tài khoản", resp.activation_preview_url ? `Link kích hoạt: ${resp.activation_preview_url}` : (resp.user?.status || "OK"));
          await refreshPhase2Governance();
        } catch (err) {
          notifyToast("error", "Cập nhật thất bại", err.message);
        }
      });
    });
    tbody.querySelectorAll("[data-cu-del]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const email = btn.dataset.cuEmail || "tài khoản này";
        if (!window.confirm(`Xóa vĩnh viễn tài khoản ${email}?`)) return;
        try {
          await api(`/api/erp/v1/modules/users/${encodeURIComponent(btn.dataset.cuDel)}`, { method: "DELETE" });
          notifyToast("success", "Đã xóa tài khoản", email);
          await refreshPhase2Governance();
        } catch (err) {
          notifyToast("error", "Xóa thất bại", err.message);
        }
      });
    });
  }

  function renderErpCompositeComparison(bundle) {
    const tbody = $("erpCompareTableBody");
    if (!tbody || !bundle) return;
    const sources = buildErpCompareSources(bundle);
    const srcMap = Object.fromEntries(sources.map((s) => [s.id, s]));

    if (state.erpCompareSeededFor !== bundle.token && sources.length >= 1) {
      state.erpCompareSeededFor = bundle.token;
      if (Array.isArray(bundle.compare_pairs) && bundle.compare_pairs.length > 0) {
        state.erpComparePairs = bundle.compare_pairs.map((p, idx) => ({
          id: p.id || `ecmp-saved-${idx}`,
          sourceA: p.source_a,
          metricA: p.metric_a,
          sourceB: p.source_b,
          metricB: p.metric_b,
        }));
      } else {
        state.erpComparePairs = [];
        if (sources.length >= 2) {
          const firstDev = sources.find((s) => s.kind === "devices");
          const firstFc = sources.find((s) => s.kind === "forecast");
          if (firstDev && firstFc) {
            ["temperature", "humidity"].forEach((mk) => {
              if (firstDev.metrics[mk] && firstFc.metrics[mk]) {
                state.erpComparePairs.push({
                  id: `ecmp-${mk}-${Date.now()}-${state.erpComparePairs.length}`,
                  sourceA: firstDev.id,
                  metricA: mk,
                  sourceB: firstFc.id,
                  metricB: mk,
                });
              }
            });
          }
          if (!state.erpComparePairs.length) {
            const mA = Object.keys(sources[0].metrics)[0] || "";
            const mB = Object.keys(sources[1].metrics)[0] || "";
            if (mA && mB) {
              state.erpComparePairs.push({ id: `ecmp-init-${Date.now()}`, sourceA: sources[0].id, metricA: mA, sourceB: sources[1].id, metricB: mB });
            }
          }
        }
      }
    }

    const srcAEl = $("erpCompareSourceA");
    const srcBEl = $("erpCompareSourceB");
    const metAEl = $("erpCompareMetricA");
    const metBEl = $("erpCompareMetricB");
    const prevA = srcAEl?.value || "";
    const prevB = srcBEl?.value || "";
    const optsHtml = sources.map((s) => `<option value="${escapeHtml(s.id)}">${escapeHtml(s.name)}</option>`).join("");
    if (srcAEl) {
      srcAEl.innerHTML = optsHtml;
      srcAEl.value = srcMap[prevA] ? prevA : (sources[0]?.id || "");
      fillErpCompareMetricSelect(metAEl, srcMap[srcAEl.value]);
    }
    if (srcBEl) {
      srcBEl.innerHTML = optsHtml;
      srcBEl.value = srcMap[prevB] ? prevB : (sources[1]?.id || sources[0]?.id || "");
      fillErpCompareMetricSelect(metBEl, srcMap[srcBEl.value]);
    }

    if ($("erpCompareCount")) $("erpCompareCount").textContent = `${state.erpComparePairs.length} cặp`;
    const total = state.erpComparePairs.length;
    const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
    state.erpComparePage = Math.min(Math.max(1, state.erpComparePage), totalPages);
    const startIdx = (state.erpComparePage - 1) * PAGE_SIZE;
    const slice = state.erpComparePairs.slice(startIdx, startIdx + PAGE_SIZE);

    tbody.innerHTML = slice.map((pair) => {
      const sA = srcMap[pair.sourceA];
      const sB = srcMap[pair.sourceB];
      const mA = sA?.metrics?.[pair.metricA];
      const mB = sB?.metrics?.[pair.metricB];
      const dev = erpComputeDeviation(mA?.value, mB?.value);
      const valAStr = mA?.value != null && isFinite(mA.value) ? `${mA.value.toFixed(2)} ${mA.unit || ""}`.trim() : "Không có dữ liệu";
      const valBStr = mB?.value != null && isFinite(mB.value) ? `${mB.value.toFixed(2)} ${mB.unit || ""}`.trim() : "Không có dữ liệu";
      const diffStr = dev.missing ? "0.00" : `${dev.absDiff >= 0 ? "+" : ""}${dev.absDiff.toFixed(2)}`;
      const badgeCls = dev.missing ? "badge-muted" : (dev.pctDiff <= 5 ? "badge-ok" : (dev.pctDiff <= 15 ? "badge-warn" : "badge-danger"));
      const pctStr = dev.missing ? "0.00% (thiếu dữ liệu)" : `${dev.pctDiff.toFixed(2)}%`;
      return `<tr>
        <td data-label="Nguồn A"><strong>${escapeHtml(sA?.name || "-")}</strong><div class="kpi-sub">${escapeHtml(mA?.label || pair.metricA)}</div></td>
        <td data-label="Giá trị A" class="tabular-nums">${escapeHtml(valAStr)}</td>
        <td data-label="Nguồn B"><strong>${escapeHtml(sB?.name || "-")}</strong><div class="kpi-sub">${escapeHtml(mB?.label || pair.metricB)}</div></td>
        <td data-label="Giá trị B" class="tabular-nums">${escapeHtml(valBStr)}</td>
        <td data-label="Chênh lệch" class="tabular-nums">${escapeHtml(diffStr)}</td>
        <td data-label="Sai lệch (%)"><span class="badge ${badgeCls} tabular-nums">${escapeHtml(pctStr)}</span></td>
        <td data-label="Xóa"><button type="button" class="erp-chart-btn erp-chart-date-clear" data-del-ecmp="${escapeHtml(pair.id)}">&times;</button></td>
      </tr>`;
    }).join("") || `<tr><td colspan="7">Chọn Nguồn A/B và thông số rồi bấm "Thêm cặp" để so sánh sai lệch (%).</td></tr>`;

    tbody.querySelectorAll("[data-del-ecmp]").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.erpComparePairs = state.erpComparePairs.filter((p) => p.id !== btn.dataset.delEcmp);
        renderErpCompositeComparison(state.compositeActiveBundle);
      });
    });

    const pagerEl = $("erpComparePagination");
    if (pagerEl) {
      let btns = "";
      for (let p = 1; p <= totalPages; p++) {
        btns += `<button type="button" class="page-btn ${p === state.erpComparePage ? "active" : ""}" data-ecmp-page="${p}">${p}</button>`;
      }
      pagerEl.innerHTML = `<span class="tabular-nums"><strong>${total}</strong> cặp (5/trang)</span><div class="page-controls">${btns}</div>`;
      pagerEl.querySelectorAll("[data-ecmp-page]").forEach((b) => {
        b.addEventListener("click", () => {
          state.erpComparePage = Number(b.dataset.ecmpPage) || 1;
          renderErpCompositeComparison(state.compositeActiveBundle);
        });
      });
    }
  }

  async function loadCompositeDetailBundle(token) {
    if (!token) return;
    const bundle = await api(`/api/tbsgagtech/v1/modules/composite/${encodeURIComponent(token)}?admin_preview=1`);
    state.compositeActiveBundle = bundle;
    if ($("compositeDetailWorkspace")) $("compositeDetailWorkspace").style.display = "";
    if ($("erpCompositeActiveTitle")) $("erpCompositeActiveTitle").textContent = bundle.title || "API Tổng hợp";
    if ($("openCompositePageLink")) $("openCompositePageLink").href = bundle.ui_url || "#";
    renderErpCompositeComparison(bundle);
    renderErpCompositeUsers();
  }

  function renderModulesAuditSummary() {
    const data = state.modulesAudit;
    if (!data) return;
    if ($("auditPublishedTotal")) $("auditPublishedTotal").textContent = String(data.published_total ?? 0);
    if ($("auditModuleTotalHits")) $("auditModuleTotalHits").textContent = String(data.total_access_hits ?? 0);
    if ($("auditUniqueIPs")) $("auditUniqueIPs").textContent = String(data.unique_ip_count ?? 0);
    if ($("auditPublishedComposites")) $("auditPublishedComposites").textContent = String(data.published_composites ?? 0);

    const tbody = $("auditIPSummaryBody");
    if (tbody) {
      const rows = data.ip_rows || [];
      tbody.innerHTML = rows.map((r) => `
        <tr>
          <td data-label="IP Thiết bị" class="mono"><strong>${escapeHtml(r.client_ip || "-")}</strong></td>
          <td data-label="Thiết bị / Trình duyệt">${escapeHtml(r.device_label || "-")}</td>
          <td data-label="API gần nhất">${escapeHtml(r.last_resource || "-")}</td>
          <td data-label="Số lượt" class="tabular-nums"><strong>${Number(r.total_hits || 0)}</strong> <span class="kpi-sub">(P:${Number(r.page_hits || 0)} / D:${Number(r.api_hits || 0)})</span></td>
          <td data-label="Truy cập gần nhất (UTC+7)" class="tabular-nums">${escapeHtml(formatTableDateTime(r.last_accessed_utc, "-"))}</td>
        </tr>
      `).join("") || `<tr><td colspan="5">Chưa có IP thiết bị nào truy cập</td></tr>`;
    }
    const pagerEl = $("auditIPSummaryPagination");
    if (pagerEl) {
      const meta = data.pagination || { page: 1, page_size: 5, total_count: 0, total_pages: 1 };
      const total = Number(meta.total_count || 0);
      const totalPages = Math.max(1, Number(meta.total_pages || 1));
      const curPage = Math.min(Math.max(1, Number(meta.page || 1)), totalPages);
      let btns = "";
      for (let p = Math.max(1, curPage - 2); p <= Math.min(totalPages, curPage + 2); p++) {
        btns += `<button type="button" class="page-btn ${p === curPage ? "active" : ""}" data-audit-ip-page="${p}">${p}</button>`;
      }
      pagerEl.innerHTML = `<span class="tabular-nums"><strong>${total}</strong> IP (5/trang)</span><div class="page-controls">${btns}</div>`;
      pagerEl.querySelectorAll("[data-audit-ip-page]").forEach((b) => {
        b.addEventListener("click", () => {
          state.modulesAuditPage = Number(b.dataset.auditIpPage) || 1;
          refreshPhase2Governance().catch(() => {});
        });
      });
    }
  }

  function renderModuleUsersAudit() {
    const data = state.moduleUsers;
    if (!data) return;
    const meta = data.pagination || { page: 1, page_size: 5, total_count: 0, total_pages: 1 };
    if ($("moduleUsersTotalBadge")) $("moduleUsersTotalBadge").textContent = `${meta.total_count || 0} tài khoản`;
    const tbody = $("moduleUsersBody");
    if (tbody) {
      const rows = data.items || [];
      tbody.innerHTML = rows.map((u) => {
        const badgeCls = u.status === "ACTIVE" ? "badge-ok" : (u.status === "LOCKED" ? "badge-danger" : (u.status === "EXPIRED" ? "badge-muted" : "badge-warn"));
        const stLabel = u.status === "ACTIVE" ? "Hoạt động" : (u.status === "LOCKED" ? "Đã khóa" : (u.status === "EXPIRED" ? "Hết hạn 24h" : "Chờ kích hoạt"));
        const timeInfo = u.status === "ACTIVE"
          ? `Hoạt động: ${formatTableDateTime(u.last_activity_at_utc || u.last_login_at_utc || u.activated_at_utc, "-")}`
          : `Hạn KH: ${formatTableDateTime(u.activation_expires_at_utc, "-")}`;
        return `
          <tr>
            <td data-label="Email / Họ tên"><strong>${escapeHtml(u.email)}</strong><div class="kpi-sub">${escapeHtml(u.full_name || "")}</div></td>
            <td data-label="API Page">${escapeHtml(u.module_label || "-")}</td>
            <td data-label="Trạng thái"><span class="badge ${badgeCls}">${escapeHtml(stLabel)}</span></td>
            <td data-label="Hạn KH / Hoạt động" class="tabular-nums">${escapeHtml(timeInfo)}</td>
            <td data-label="Thao tác">
              <div style="display:flex;gap:4px;flex-wrap:wrap;">
                ${u.status !== "LOCKED"
                  ? `<button type="button" class="btn btn-ghost btn-sm" data-mu-act="lock" data-mu-id="${escapeHtml(u.id)}">Khóa</button>`
                  : `<button type="button" class="btn btn-ghost btn-sm" data-mu-act="unlock" data-mu-id="${escapeHtml(u.id)}">Mở</button>`}
                ${u.status !== "ACTIVE"
                  ? `<button type="button" class="btn btn-ghost btn-sm" data-mu-act="activate" data-mu-id="${escapeHtml(u.id)}">Kích hoạt</button><button type="button" class="btn btn-ghost btn-sm" data-mu-act="resend" data-mu-id="${escapeHtml(u.id)}">Gửi lại</button>`
                  : ""}
                <button type="button" class="btn btn-ghost btn-sm" style="color:var(--danger,#ef4444);" data-mu-del="${escapeHtml(u.id)}" data-mu-email="${escapeHtml(u.email)}">Xóa</button>
              </div>
            </td>
          </tr>`;
      }).join("") || `<tr><td colspan="5">Chưa có tài khoản người dùng nào đăng ký trên API Page</td></tr>`;

      tbody.querySelectorAll("[data-mu-act]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          try {
            const resp = await api(`/api/erp/v1/modules/users/${encodeURIComponent(btn.dataset.muId)}/status`, {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ action: btn.dataset.muAct }),
            });
            notifyToast("success", "Đã cập nhật trạng thái", resp.activation_preview_url ? `Link kích hoạt: ${resp.activation_preview_url}` : (resp.user?.status || "OK"));
            await refreshPhase2Governance();
          } catch (err) {
            notifyToast("error", "Cập nhật thất bại", err.message);
          }
        });
      });

      tbody.querySelectorAll("[data-mu-del]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const email = btn.dataset.muEmail || "";
          if (!window.confirm(`Xóa vĩnh viễn tài khoản ${email}?`)) return;
          try {
            await api(`/api/erp/v1/modules/users/${encodeURIComponent(btn.dataset.muDel)}`, {
              method: "DELETE",
            });
            notifyToast("success", "Đã xóa tài khoản", email);
            await refreshPhase2Governance();
          } catch (err) {
            notifyToast("error", "Xóa tài khoản thất bại", err.message);
          }
        });
      });
    }
    const pagerEl = $("moduleUsersPagination");
    if (pagerEl) {
      const total = Number(meta.total_count || 0);
      const totalPages = Math.max(1, Number(meta.total_pages || 1));
      const curPage = Math.min(Math.max(1, Number(meta.page || 1)), totalPages);
      let btns = "";
      for (let p = Math.max(1, curPage - 2); p <= Math.min(totalPages, curPage + 2); p++) {
        btns += `<button type="button" class="page-btn ${p === curPage ? "active" : ""}" data-mu-page="${p}">${p}</button>`;
      }
      pagerEl.innerHTML = `<span class="tabular-nums"><strong>${total}</strong> tài khoản (5/trang)</span><div class="page-controls">${btns}</div>`;
      pagerEl.querySelectorAll("[data-mu-page]").forEach((b) => {
        b.addEventListener("click", () => {
          state.moduleUsersPage = Number(b.dataset.muPage) || 1;
          refreshPhase2Governance().catch(() => {});
        });
      });
    }
  }

  function resolveActiveModuleTokenMeta() {
    const share = resolveCurrentModuleShare();
    const parts = String(share.pageUrl || "").split("/").filter(Boolean);
    const token = parts.length ? parts[parts.length - 1] : "";
    if (!token || token === "modules") return { token: "", label: "-", metrics: [] };
    if (state.apiModuleMode === "forecast") {
      return {
        token,
        label: $("apiModuleMapTitle")?.textContent || "Forecast",
        metrics: API_FORECAST_METRICS.map((f) => ({ key: f.key, label: `${f.title} (${f.unit})` })),
      };
    }
    if (state.apiModuleMode === "composite") {
      return {
        token,
        label: state.compositeResult?.title || "API Tổng hợp",
        metrics: [{ key: "temperature", label: "Nhiệt độ không khí (°C)" }, { key: "humidity", label: "Độ ẩm tương đối (%)" }],
      };
    }
    const dev = (state.dash?.devices || []).find((d) => d.id === state.apiModuleDeviceId);
    const buf = (dev && state.seriesHistory[dev.id]) || {};
    const keys = Object.keys(buf).filter((k) => buf[k]?.length);
    return {
      token,
      label: dev?.name || "Device",
      metrics: keys.map((k) => ({ key: k, label: SINGLE_METRIC_META[k]?.title || window.ERPIcons.getMetricMeta(k).label })),
    };
  }

  async function openThresholdModal() {
    const modal = $("thresholdModal");
    if (!modal) return;
    const meta = resolveActiveModuleTokenMeta();
    if (!meta.token) {
      notifyToast("warn", "Chưa có API URL", "Vui lòng chọn thiết bị, điểm dự báo hoặc tạo API tổng hợp trước.");
      return;
    }
    $("thresholdModuleLabel").textContent = `Module: ${meta.label}`;
    const sel = $("thresholdMetricSelect");
    sel.innerHTML = meta.metrics.map((m) => `<option value="${escapeHtml(m.key)}">${escapeHtml(m.label)}</option>`).join("") || `<option value="temperature">Nhiệt độ không khí</option>`;
    if (state.apiModuleMode === "devices" && state.apiModuleMetric) sel.value = state.apiModuleMetric;
    if (state.apiModuleMode === "forecast" && state.apiModuleForecastMetric) sel.value = state.apiModuleForecastMetric;
    $("thresholdFeedback").textContent = "";
    modal.dataset.moduleToken = meta.token;
    modal.dataset.moduleLabel = meta.label;
    modal.classList.add("open");
    await refreshThresholdRules(meta.token);
  }

  async function refreshThresholdRules(moduleToken) {
    const tbody = $("thresholdRulesBody");
    if (!tbody) return;
    const res = await api(`/api/tbsgagtech/v1/modules/thresholds?module_token=${encodeURIComponent(moduleToken)}`).catch(() => ({ items: [] }));
    const items = res.items || [];
    tbody.innerHTML = items.map((r) => {
      const condTxt = r.condition === "in_range" ? "Trong khoảng" : "Ngoài khoảng";
      const minStr = r.min_value != null ? Number(r.min_value).toFixed(2) : "-∞";
      const maxStr = r.max_value != null ? Number(r.max_value).toFixed(2) : "+∞";
      return `<tr>
        <td>${escapeHtml(r.metric)}</td>
        <td class="tabular-nums">${escapeHtml(condTxt)} [${escapeHtml(minStr)} .. ${escapeHtml(maxStr)}]</td>
        <td>${escapeHtml(r.notify_email)}</td>
        <td class="tabular-nums">${Number(r.trigger_count || 0)}</td>
        <td><button type="button" class="erp-chart-btn erp-chart-date-clear" data-del-thr="${escapeHtml(r.id)}">&times;</button></td>
      </tr>`;
    }).join("") || `<tr><td colspan="5">Chưa có ngưỡng cảnh báo nào</td></tr>`;
    tbody.querySelectorAll("[data-del-thr]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          await api(`/api/tbsgagtech/v1/modules/thresholds/${encodeURIComponent(btn.dataset.delThr)}`, { method: "DELETE" });
          await refreshThresholdRules(moduleToken);
        } catch (err) {
          notifyToast("error", "Không thể xóa ngưỡng", err.message);
        }
      });
    });
  }

  function renderPhase2Governance(opts = {}) {
    renderTokenGovernance();
    renderModulesAuditSummary();
    renderModuleUsersAudit();
    renderSavedComposites();
    if (!opts.skipAccessMonitor) {
      renderAccessMonitor();
    }
    renderDailyReports();
  }

  async function refreshPhase2Governance() {
    const accessSeq = ++accessFetchSeq;
    const [polRes, accRes, repRes, modAudRes, usersRes, savedRes] = await Promise.all([
      api("/api/erp/v1/tokens/policy").catch(() => null),
      api(buildAccessSummaryUrl()).catch(() => null),
      api("/api/erp/v1/reports/daily").catch(() => null),
      api(`/api/erp/v1/access/modules-audit?page=${state.modulesAuditPage}&page_size=5`).catch(() => null),
      api(`/api/erp/v1/modules/users?page=${state.moduleUsersPage}&page_size=5`).catch(() => null),
      api(`/api/tbsgagtech/v1/modules/composite/saved?page=${state.savedCompositesPage}&page_size=3`).catch(() => null),
    ]);
    if (polRes) {
      state.tokenPolicy = polRes.policy || null;
      state.tokenHistory = polRes.history || [];
    }
    const isCurrentAccess = accessSeq === accessFetchSeq;
    if (accRes && isCurrentAccess) {
      state.accessSummary = accRes;
    }
    if (repRes) {
      state.dailyReports = repRes;
    }
    if (modAudRes) state.modulesAudit = modAudRes;
    if (usersRes) state.moduleUsers = usersRes;
    if (savedRes) {
      state.savedComposites = savedRes.items || [];
      state.savedCompositesMeta = savedRes.pagination || { page: 1, page_size: 3, total_count: 0, total_pages: 1 };
    }
    renderPhase2Governance({ skipAccessMonitor: !isCurrentAccess });
    window.ERPIcons.refresh();
  }

  function renderTabByName(tabName, opts = {}) {
    if (!state.dash) return;
    switch (tabName) {
      case "overview":
        renderOverview(state.dash);
        overviewMap.render({
          fields: state.fields,
          devices: state.dash.devices || [],
          snapshots: state.dash.snapshots || [],
          assets: state.assets,
        }, state.projectId);
        break;
      case "telemetry":
        renderTelemetry(state.dash);
        break;
      case "forecast":
        renderForecast(state.forecast);
        break;
      case "fields":
      case "assets":
        renderFieldsAndAssets(state.fields, state.assets, state.dash.providers || []);
        if (tabName === "fields") {
          fullMap.render({
            fields: state.fields,
            devices: state.dash.devices || [],
            snapshots: state.dash.snapshots || [],
            assets: state.assets,
          }, state.projectId);
        }
        break;
      case "incidents":
        renderAlertsOnly(state.incidents, state.policies, state.alertHistory);
        break;
      case "audit":
        renderAudit(state.audit, state.security || state.dash.security || {});
        renderPhase2Governance(opts);
        break;
      case "api-module":
        renderApiModuleDevice();
        renderPhase2Governance(opts);
        break;
      default:
        renderOverview(state.dash);
        break;
    }
  }

