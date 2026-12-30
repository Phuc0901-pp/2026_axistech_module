/* Lucian UX/UI Prompt #238 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#238 */
/* Lucian UX/UI Prompt #166 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#166 */
(() => {
  "use strict";

  const POLL_MS = 3000;
  const MAX_BARS = 30;
  const BARS_STORAGE_KEY = "axs_ops_bars_v1";

  const state = {
    theme: localStorage.getItem("axs_theme") || "dark",
    autoRefresh: true,
    timerId: 0,
    serviceFilter: "all",
    errorsOnly: false,
    warnPlus: false,
    search: "",
    selectedIdxKey: "",
    selectedEntry: null,
    seenLogKeys: new Set(),
    lastPayload: null,
    openComponents: new Set(["python_bridge"]),
    history: loadHistory(),
  };

  document.documentElement.dataset.theme = state.theme;

  const $ = (id) => document.getElementById(id);
  const rm = Boolean(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);

  function escapeHtml(val) {
    return String(val == null ? "" : val)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function loadHistory() {
    try {
      const raw = sessionStorage.getItem(BARS_STORAGE_KEY);
      const parsed = raw ? JSON.parse(raw) : null;
      if (parsed && typeof parsed === "object") return parsed;
    } catch (_) {}
    return {};
  }

  function saveHistory() {
    try {
      sessionStorage.setItem(BARS_STORAGE_KEY, JSON.stringify(state.history));
    } catch (_) {}
  }

  function fmtUptime(sec) {
    const s = Math.max(0, Math.floor(Number(sec) || 0));
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    if (h >= 24) return `${Math.floor(h / 24)}d ${h % 24}h`;
    if (h > 0) return `${h}h ${m}m`;
    if (m > 0) return `${m}m ${s % 60}s`;
    return `${s}s`;
  }

  function fmtTimeShort(raw) {
    const ms = Date.parse(String(raw || ""));
    if (!Number.isFinite(ms)) return "--:--:--";
    const vn = new Date(ms + 7 * 3600000);
    const hh = String(vn.getUTCHours()).padStart(2, "0");
    const mi = String(vn.getUTCMinutes()).padStart(2, "0");
    const ss = String(vn.getUTCSeconds()).padStart(2, "0");
    return `${hh}:${mi}:${ss}`;
  }

  function logEntryKey(e) {
    return `${e.timestamp_utc || ""}|${e.service || ""}|${e.level || ""}|${e.message || ""}`;
  }

  function statusCodeForBar(st) {
    const u = String(st || "").toUpperCase();
    if (u === "UP" || u === "READY" || u === "OPERATIONAL") return "o";
    if (u === "WARN" || u === "DEGRADED") return "w";
    if (u === "DOWN" || u === "ERROR") return "e";
    return "s";
  }

  function recordSamples(data) {
    const svcs = data?.services || {};
    const nowLabel = fmtTimeShort(data?.checked_at_utc);
    const specs = [
      { key: "go_erp", st: svcs.go_erp?.status, detail: `${Math.round(svcs.go_erp?.avg_latency_ms || 0)}ms · ${svcs.go_erp?.goroutines || 0} goroutines` },
      { key: "python_bridge", st: svcs.python_bridge?.status, detail: `${svcs.python_bridge?.probe_latency_ms || 0}ms · CB ${svcs.python_bridge?.circuit_breaker || "-"}` },
      { key: "postgres_16", st: svcs.postgres_16?.status, detail: svcs.postgres_16?.attached ? `${svcs.postgres_16?.latency_ms || 0}ms ping` : "Local AES file store" },
      { key: "smtp_alerts", st: svcs.smtp_alerts?.status, detail: `${svcs.smtp_alerts?.active_thresholds || 0} ngưỡng đang bật` },
    ];
    specs.forEach((sp) => {
      const code = statusCodeForBar(sp.st);
      if (!Array.isArray(state.history[sp.key]) || !state.history[sp.key].length) {
        state.history[sp.key] = Array.from({ length: MAX_BARS - 1 }, () => ({
          t: "mẫu nền",
          c: code,
          d: sp.detail,
        }));
      }
      state.history[sp.key].push({ t: nowLabel, c: code, d: sp.detail });
      if (state.history[sp.key].length > MAX_BARS) {
        state.history[sp.key] = state.history[sp.key].slice(-MAX_BARS);
      }
    });
    saveHistory();
  }

  function updateKPIs(data) {
    const erp = data?.services?.go_erp || {};
    const br = data?.services?.python_bridge || {};
    const pg = data?.services?.postgres_16 || {};

    const setKpi = (id, val, dec) => {
      const el = $(id);
      if (!el) return;
      const num = Number(val) || 0;
      if (window.ERPKpiRolling && typeof window.ERPKpiRolling.update === "function") {
        window.ERPKpiRolling.attach(el, num, { decimals: dec });
        window.ERPKpiRolling.update(el, num, { decimals: dec });
      } else {
        el.textContent = num.toFixed(dec);
      }
    };

    setKpi("kpiErpMem", erp.memory_mb || 0, 1);
    if ($("kpiErpSub")) {
      $("kpiErpSub").textContent = `Uptime ${fmtUptime(erp.uptime_sec)} · ${erp.goroutines || 0} goroutines · ${erp.sse_clients || 0} SSE`;
    }

    setKpi("kpiBridgeSync", br.sync_count || 0, 0);
    if ($("kpiBridgeSub")) {
      $("kpiBridgeSub").textContent = `${br.status || "UNKNOWN"} · mode ${br.mode || "-"} · CB ${br.circuit_breaker || "-"}`;
    }

    setKpi("kpiPgLatency", pg.attached ? (pg.latency_ms || 0) : 0, 0);
    if ($("kpiPgSub")) {
      $("kpiPgSub").textContent = pg.note || (pg.attached ? pg.status : "Local AES-256-GCM store");
    }

    const totalErr = Number(erp.error_5xx || 0) + Number(erp.rate_limited || 0);
    setKpi("kpiErrCount", totalErr, 0);
    if ($("kpiErrSub")) {
      $("kpiErrSub").textContent = `5xx: ${erp.error_5xx || 0} · 429: ${erp.rate_limited || 0} · Audit: ${erp.audit_chain_intact ? "INTACT" : "ALERT"}`;
    }

    const pill = $("opsOverallPill");
    if (pill) {
      const ov = String(data?.overall_status || "OPERATIONAL").toUpperCase();
      pill.textContent = ov;
      pill.classList.remove("is-warn", "is-err");
      if (ov === "WARN") pill.classList.add("is-warn");
      else if (ov === "DEGRADED" || ov === "DOWN") pill.classList.add("is-err");
    }
  }

  let u238Tooltip = null;
  function renderStatusU238(data) {
    const root = $("opsStatusU238");
    const hd = $("u238Header");
    const ls = $("u238List");
    if (!root || !hd || !ls) return;

    const ov = String(data?.overall_status || "OPERATIONAL").toUpperCase();
    hd.classList.remove("is-warn", "is-err");
    if (ov === "WARN") {
      hd.classList.add("is-warn");
      $("u238Headline").textContent = "Có cảnh báo cần theo dõi";
    } else if (ov === "DEGRADED" || ov === "DOWN") {
      hd.classList.add("is-err");
      $("u238Headline").textContent = "Một số dịch vụ gián đoạn";
    } else {
      $("u238Headline").textContent = "Tất cả dịch vụ ổn định";
    }
    $("u238Sub").textContent = `Kiểm tra lúc ${fmtTimeShort(data?.checked_at_utc)} UTC+7`;
    $("u238Badge").textContent = state.autoRefresh ? "Live 3s" : "Tạm dừng";

    if (!u238Tooltip) {
      u238Tooltip = document.createElement("div");
      u238Tooltip.className = "u238-tt";
      u238Tooltip.setAttribute("role", "tooltip");
      root.appendChild(u238Tooltip);
    }

    const erp = data?.services?.go_erp || {};
    const br = data?.services?.python_bridge || {};
    const pg = data?.services?.postgres_16 || {};
    const sm = data?.services?.smtp_alerts || {};

    const comps = [
      {
        key: "go_erp",
        name: "Go ERP Platform",
        pct: `${Number(erp.avg_latency_ms || 0).toFixed(1)} ms`,
        rows: [
          { c: "o", t: `Request: ${erp.total_requests || 0} (4xx: ${erp.error_4xx || 0}, 5xx: ${erp.error_5xx || 0}, 429: ${erp.rate_limited || 0})`, r: erp.status || "UP" },
          { c: erp.audit_chain_intact ? "o" : "e", t: `Audit chain: ${erp.audit_chain_intact ? "INTACT" : "TAMPER_ALERT"} · AES-256-GCM: ${erp.encryption_enabled ? "ON" : "OFF"}`, r: erp.audit_chain_intact ? "OK" : "ALERT" },
        ],
      },
      {
        key: "python_bridge",
        name: "Python AxisStream Bridge",
        pct: `${br.probe_latency_ms || 0} ms`,
        rows: [
          { c: statusCodeForBar(br.status), t: `Mode: ${br.mode || "-"} · Projects cached: ${br.projects_cached || 0} · Store: ${br.state_store || "-"}`, r: br.status || "UNKNOWN" },
          { c: br.last_error ? "e" : "o", t: br.last_error ? `Lỗi cuối: ${br.last_error}` : `Không có lỗi upstream · ${br.sync_count || 0} lần sync`, r: br.circuit_breaker || "-" },
        ],
      },
      {
        key: "postgres_16",
        name: "PostgreSQL 16",
        pct: pg.attached ? `${pg.latency_ms || 0} ms` : "STANDBY",
        rows: [
          { c: statusCodeForBar(pg.status), t: pg.note || (pg.attached ? "Đã kết nối" : "Chưa bật DATABASE_URL"), r: pg.status || "STANDBY" },
        ],
      },
      {
        key: "smtp_alerts",
        name: "SMTP & Cảnh báo ngưỡng",
        pct: `${sm.active_thresholds || 0} luật`,
        rows: [
          { c: sm.configured ? "o" : "s", t: sm.configured ? "Gmail SMTP đã sẵn sàng gửi báo cáo & cảnh báo" : "Chế độ demo (chưa cấu hình SMTP)", r: sm.status || "STANDBY" },
          { c: "o", t: `Sync ERP gần nhất: ${sm.last_sync_utc ? fmtTimeShort(sm.last_sync_utc) + " UTC+7" : "Chưa có"}`, r: "07:00 VN" },
        ],
      },
    ];

    ls.innerHTML = comps.map((c) => {
      const open = state.openComponents.has(c.key);
      const bars = (state.history[c.key] || []).map((b, idx) => {
        const cls = b.c === "w" ? "w" : b.c === "e" ? "e" : b.c === "s" ? "s" : "";
        const delay = rm ? "0s" : `${Math.min(idx * 0.012, 0.35).toFixed(3)}s`;
        return `<i class="${cls}" data-bar-key="${escapeHtml(c.key)}" data-bar-idx="${idx}" style="transition-delay:${delay}"></i>`;
      }).join("");
      const histRows = c.rows.map((row) => {
        const col = row.c === "e" ? "var(--ops-err-hex)" : row.c === "w" ? "var(--ops-warn-hex)" : row.c === "s" ? "var(--neutral)" : "var(--ops-ok-hex)";
        return `<p><i style="background:${col}"></i><span>${escapeHtml(row.t)}</span><small>${escapeHtml(row.r)}</small></p>`;
      }).join("");
      return `<div class="u238-it${open ? " is-open" : ""}" data-comp-key="${escapeHtml(c.key)}">
        <div class="u238-tp">
          <button type="button" class="u238-nm" data-comp-toggle="${escapeHtml(c.key)}" aria-expanded="${open}">
            <svg viewBox="0 0 9 9" aria-hidden="true"><path d="M3 1.5l3 3-3 3" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>
            <span>${escapeHtml(c.name)}</span>
          </button>
          <em>${escapeHtml(c.pct)}</em>
        </div>
        <div class="u238-bar" data-bar-strip="${escapeHtml(c.key)}">${bars}</div>
        <div class="u238-ax"><span>${MAX_BARS} mẫu trước</span><span>Mới nhất</span></div>
        <div class="u238-hx"><div>${histRows}</div></div>
      </div>`;
    }).join("");

    ls.querySelectorAll("[data-comp-toggle]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const k = btn.dataset.compToggle;
        const item = btn.closest(".u238-it");
        const nextOpen = !state.openComponents.has(k);
        if (nextOpen) state.openComponents.add(k);
        else state.openComponents.delete(k);
        if (item) item.classList.toggle("is-open", nextOpen);
        btn.setAttribute("aria-expanded", String(nextOpen));
      });
    });

    ls.querySelectorAll("[data-bar-strip]").forEach((strip) => {
      const key = strip.dataset.barStrip;
      const barNodes = Array.from(strip.querySelectorAll("i"));
      const showTip = (clientX) => {
        const r = strip.getBoundingClientRect();
        const samples = state.history[key] || [];
        if (!samples.length || !r.width) return;
        const idx = Math.max(0, Math.min(samples.length - 1, Math.floor(((clientX - r.left) / r.width) * samples.length)));
        const s = samples[idx];
        const b = barNodes[idx];
        barNodes.forEach((o, i) => o.classList.toggle("is-hl", i !== idx));
        const stTxt = s.c === "e" ? "Gián đoạn" : s.c === "w" ? "Cảnh báo" : s.c === "s" ? "Chờ" : "Ổn định";
        u238Tooltip.innerHTML = `<b>${escapeHtml(s.t)} · ${escapeHtml(stTxt)}</b><span>${escapeHtml(s.d)}</span>`;
        const rr = root.getBoundingClientRect();
        const br = b.getBoundingClientRect();
        u238Tooltip.style.left = `${Math.max(85, Math.min(rr.width - 85, br.left + br.width / 2 - rr.left))}px`;
        u238Tooltip.style.top = `${Math.max(36, br.top - rr.top - 6)}px`;
        u238Tooltip.classList.add("is-on");
      };
      strip.addEventListener("pointermove", (ev) => showTip(ev.clientX));
      strip.addEventListener("pointerover", (ev) => showTip(ev.clientX));
      strip.addEventListener("pointerleave", () => {
        u238Tooltip.classList.remove("is-on");
        barNodes.forEach((o) => o.classList.remove("is-hl"));
      });
    });

    if (rm) root.classList.add("is-in");
    else requestAnimationFrame(() => root.classList.add("is-in"));
  }

  function filteredLogs() {
    const items = state.lastPayload?.items || [];
    const q = state.search.trim().toLowerCase();
    return items.filter((e) => {
      if (state.serviceFilter !== "all" && e.service !== state.serviceFilter) return false;
      const lvl = String(e.level || "INFO").toUpperCase();
      if (state.errorsOnly && lvl !== "ERROR" && lvl !== "CRITICAL" && lvl !== "FATAL") return false;
      if (!state.errorsOnly && state.warnPlus && lvl !== "WARN" && lvl !== "WARNING" && lvl !== "ERROR" && lvl !== "CRITICAL" && lvl !== "FATAL") return false;
      if (q) {
        const hay = `${e.message || ""} ${e.correlation_id || ""} ${e.service || ""} ${JSON.stringify(e.fields || {})}`.toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    }).slice().reverse();
  }

  function showLogDetail(entry) {
    state.selectedEntry = entry;
    const drawer = $("opsDetailDrawer");
    const pre = $("opsDetailPre");
    const cidBtn = $("opsFilterCidBtn");
    if (!drawer || !pre || !entry) return;
    drawer.hidden = false;
    $("opsDetailTitle").textContent = `${fmtTimeShort(entry.timestamp_utc)} · ${entry.service || "-"} · ${entry.level || "INFO"}`;
    pre.textContent = JSON.stringify(entry, null, 2);
    if (cidBtn) {
      if (entry.correlation_id) {
        cidBtn.hidden = false;
        cidBtn.onclick = () => {
          state.search = entry.correlation_id;
          if ($("opsLogSearch")) $("opsLogSearch").value = entry.correlation_id;
          renderLogsU166();
        };
      } else {
        cidBtn.hidden = true;
      }
    }
  }

  function renderLogsU166() {
    const term = $("u166Terminal");
    const status = $("u166Status");
    const root = $("opsTerminalU166");
    if (!term || !status || !root) return;

    const shown = filteredLogs();
    const total = (state.lastPayload?.items || []).length;
    root.dataset.state = String(state.errorsOnly);
    $("u166ErrBtn")?.setAttribute("aria-pressed", String(state.errorsOnly));
    $("u166WarnBtn")?.setAttribute("aria-pressed", String(state.warnPlus && !state.errorsOnly));
    $("u166StreamLabel").textContent = state.serviceFilter === "all" ? "unified-backend.log" : `${state.serviceFilter}.log`;

    if (!shown.length) {
      term.innerHTML = `<div class="u166-empty">Không có dòng log phù hợp bộ lọc hiện tại.</div>`;
    } else {
      term.innerHTML = shown.map((e, i) => {
        const k = logEntryKey(e);
        const isFresh = !state.seenLogKeys.has(k);
        const isSel = k === state.selectedIdxKey;
        const lvl = String(e.level || "INFO").toUpperCase();
        const lvlCls = lvl.includes("ERR") || lvl === "CRITICAL" || lvl === "FATAL" ? "error" : (lvl.startsWith("WARN") ? "warn" : (lvl === "DEBUG" ? "debug" : "info"));
        const shortLvl = lvl === "WARNING" ? "WARN" : lvl.slice(0, 5);
        return `<div class="log${isFresh && state.seenLogKeys.size > 0 ? " is-fresh" : ""}${isSel ? " is-selected" : ""}" tabindex="0" role="button" data-log-idx="${i}">
          <time>${escapeHtml(fmtTimeShort(e.timestamp_utc))}</time>
          <span class="svc">${escapeHtml(e.service || "-")}</span>
          <b class="${lvlCls}">${escapeHtml(shortLvl)}</b>
          <span class="msg">${escapeHtml(e.message || "")}</span>
        </div>`;
      }).join("");
      term.querySelectorAll(".log[data-log-idx]").forEach((row) => {
        const pick = () => {
          const entry = shown[Number(row.dataset.logIdx)];
          if (!entry) return;
          state.selectedIdxKey = logEntryKey(entry);
          term.querySelectorAll(".log.is-selected").forEach((n) => n.classList.remove("is-selected"));
          row.classList.add("is-selected");
          showLogDetail(entry);
        };
        row.addEventListener("click", pick);
        row.addEventListener("keydown", (ev) => {
          if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); pick(); }
        });
      });
    }
    (state.lastPayload?.items || []).forEach((e) => state.seenLogKeys.add(logEntryKey(e)));
    status.textContent = `Hiển thị ${shown.length} / ${total} dòng log đã che mật khẩu`;
  }

  async function fetchDiagnostics() {
    const errEl = $("opsErrorBanner");
    try {
      const resp = await fetch("/api/erp/v1/logs?limit=300", { cache: "no-store" });
      if (resp.status === 401) {
        window.location.href = `/login?next=${encodeURIComponent(window.location.pathname)}`;
        return;
      }
      if (!resp.ok) {
        const prob = await resp.json().catch(() => ({}));
        throw new Error(prob.detail || `HTTP ${resp.status}`);
      }
      const data = await resp.json();
      state.lastPayload = data;
      if (errEl) errEl.hidden = true;
      recordSamples(data);
      updateKPIs(data);
      renderStatusU238(data);
      renderLogsU166();
    } catch (err) {
      if (errEl) {
        errEl.textContent = `Không tải được /api/erp/v1/logs: ${err.message}`;
        errEl.hidden = false;
      }
    }
  }

  function schedulePoll() {
    if (state.timerId) {
      clearInterval(state.timerId);
      state.timerId = 0;
    }
    if (state.autoRefresh) {
      state.timerId = setInterval(() => {
        if (!document.hidden) fetchDiagnostics();
      }, POLL_MS);
    }
  }

  function boot() {
    if (window.ERPThemeToggle && $("opsThemeToggleBtn")) {
      window.ERPThemeToggle.mount($("opsThemeToggleBtn"), {
        getTheme: () => state.theme,
        onToggle: (next) => {
          state.theme = next;
          document.documentElement.dataset.theme = next;
          try { localStorage.setItem("axs_theme", next); } catch (_) {}
        },
      });
    }

    if (window.ERPSlidingTabs && $("opsServiceTabs")) {
      window.ERPSlidingTabs.bind($("opsServiceTabs"), { buttonSelector: "button[data-service]", activeClass: "active" });
      $("opsServiceTabs").addEventListener("click", (ev) => {
        const btn = ev.target.closest("button[data-service]");
        if (!btn) return;
        $("opsServiceTabs").querySelectorAll("button[data-service]").forEach((b) => b.classList.remove("active"));
        btn.classList.add("active");
        state.serviceFilter = btn.dataset.service || "all";
        window.ERPSlidingTabs.sync($("opsServiceTabs"));
        renderLogsU166();
      });
    }

    if (window.ERPCopyButton && $("opsCopyDiagBtn")) {
      window.ERPCopyButton.bind($("opsCopyDiagBtn"), {
        getText: () => JSON.stringify({
          checked_at_utc: state.lastPayload?.checked_at_utc,
          overall_status: state.lastPayload?.overall_status,
          services: state.lastPayload?.services,
        }, null, 2),
        onCopy: () => window.ERPToasts?.success?.("Đã sao chép chẩn đoán dịch vụ"),
      });
    }

    $("u166ErrBtn")?.addEventListener("click", () => {
      state.errorsOnly = !state.errorsOnly;
      renderLogsU166();
    });
    $("u166WarnBtn")?.addEventListener("click", () => {
      state.errorsOnly = false;
      state.warnPlus = !state.warnPlus;
      renderLogsU166();
    });
    $("opsLogSearch")?.addEventListener("input", (ev) => {
      state.search = ev.target.value || "";
      renderLogsU166();
    });
    $("opsAutoBtn")?.addEventListener("click", () => {
      state.autoRefresh = !state.autoRefresh;
      $("opsAutoBtn").setAttribute("aria-pressed", String(state.autoRefresh));
      if ($("u238Badge")) $("u238Badge").textContent = state.autoRefresh ? "Live 3s" : "Tạm dừng";
      schedulePoll();
    });
    $("opsRefreshBtn")?.addEventListener("click", () => {
      fetchDiagnostics();
      window.ERPToasts?.info?.("Đã làm mới chẩn đoán /log");
    });
    $("opsDownloadBtn")?.addEventListener("click", () => {
      const lines = filteredLogs().map((e) => JSON.stringify(e)).join("\n");
      const blob = new Blob([lines + "\n"], { type: "application/x-ndjson;charset=utf-8" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `axistech-ops-logs-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, "-")}.jsonl`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    });

    fetchDiagnostics();
    schedulePoll();
  }

  document.addEventListener("DOMContentLoaded", boot);
})();
