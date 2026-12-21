/* Interactive Guided Operations Tour (Strict CSP, Zero Inline Handlers) */
window.ERPGuidedTour = (() => {
  let activeState = null;
  let overlayEl = null;
  let spotlightEl = null;
  let popoverEl = null;
  let badgeEl = null;
  let titleEl = null;
  let bodyEl = null;
  let progressBarEl = null;
  let prevBtnEl = null;
  let nextBtnEl = null;
  let skipBtnEl = null;

  function ensureDom() {
    if (overlayEl && overlayEl.isConnected) return;
    overlayEl = document.createElement("div");
    overlayEl.className = "erp-tour-overlay";
    overlayEl.setAttribute("role", "dialog");
    overlayEl.setAttribute("aria-modal", "true");
    overlayEl.setAttribute("aria-label", "Hướng dẫn điều tiết vận hành");
    overlayEl.hidden = true;

    const backdrop = document.createElement("div");
    backdrop.className = "erp-tour-backdrop";
    backdrop.addEventListener("click", () => stop());

    spotlightEl = document.createElement("div");
    spotlightEl.className = "erp-tour-spotlight";

    popoverEl = document.createElement("div");
    popoverEl.className = "erp-tour-popover";
    popoverEl.innerHTML = `
      <div class="erp-tour-head">
        <span class="erp-tour-step-badge" data-tour-badge>Bước 1 / 1</span>
        <button type="button" class="erp-tour-close" data-tour-close aria-label="Đóng hướng dẫn">&times;</button>
      </div>
      <h4 class="erp-tour-title" data-tour-title></h4>
      <p class="erp-tour-body" data-tour-body></p>
      <div class="erp-tour-progress"><div class="erp-tour-progress-bar" data-tour-bar></div></div>
      <div class="erp-tour-actions">
        <button type="button" class="btn btn-ghost btn-sm" data-tour-skip>Bỏ qua</button>
        <div class="erp-tour-nav">
          <button type="button" class="btn btn-ghost btn-sm" data-tour-prev>Trước</button>
          <button type="button" class="btn btn-primary btn-sm" data-tour-next>Tiếp theo</button>
        </div>
      </div>
    `;

    badgeEl = popoverEl.querySelector("[data-tour-badge]");
    titleEl = popoverEl.querySelector("[data-tour-title]");
    bodyEl = popoverEl.querySelector("[data-tour-body]");
    progressBarEl = popoverEl.querySelector("[data-tour-bar]");
    prevBtnEl = popoverEl.querySelector("[data-tour-prev]");
    nextBtnEl = popoverEl.querySelector("[data-tour-next]");
    skipBtnEl = popoverEl.querySelector("[data-tour-skip]");

    popoverEl.querySelector("[data-tour-close]").addEventListener("click", () => stop());
    skipBtnEl.addEventListener("click", () => stop());
    prevBtnEl.addEventListener("click", () => go(-1));
    nextBtnEl.addEventListener("click", () => go(1));

    overlayEl.appendChild(spotlightEl);
    overlayEl.appendChild(popoverEl);
    document.body.appendChild(overlayEl);

    document.addEventListener("keydown", handleTourKey);
    window.addEventListener("resize", handleTourReposition);
    window.addEventListener("scroll", handleTourReposition, true);
  }

  function handleTourKey(ev) {
    if (!activeState) return;
    if (ev.key === "Escape") {
      ev.preventDefault();
      stop();
    } else if (ev.key === "ArrowRight") {
      ev.preventDefault();
      go(1);
    } else if (ev.key === "ArrowLeft") {
      ev.preventDefault();
      go(-1);
    }
  }

  function handleTourReposition() {
    if (!activeState) return;
    positionCurrentStep();
  }

  function resolveTarget(step) {
    if (!step || !step.selector) return null;
    try {
      const el = document.querySelector(step.selector);
      if (!el) return null;
      const r = el.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) return null;
      return el;
    } catch (_) {
      return null;
    }
  }

  function positionCurrentStep() {
    if (!activeState) return;
    const step = activeState.steps[activeState.index];
    const target = resolveTarget(step);
    const vw = window.innerWidth || 1024;
    const vh = window.innerHeight || 768;

    if (target) {
      const pad = 6;
      const r = target.getBoundingClientRect();
      const top = Math.max(6, r.top - pad);
      const left = Math.max(6, r.left - pad);
      const width = Math.min(vw - left - 6, r.width + pad * 2);
      const height = Math.min(vh - top - 6, r.height + pad * 2);
      spotlightEl.style.display = "block";
      spotlightEl.style.top = `${top}px`;
      spotlightEl.style.left = `${left}px`;
      spotlightEl.style.width = `${Math.max(40, width)}px`;
      spotlightEl.style.height = `${Math.max(32, height)}px`;

      const popW = Math.min(360, vw - 24);
      const popH = popoverEl.offsetHeight || 200;
      let pTop = r.bottom + 14;
      if (pTop + popH > vh - 12) {
        pTop = r.top - popH - 14;
      }
      if (pTop < 12) {
        pTop = Math.max(12, Math.min(vh - popH - 12, vh / 2 - popH / 2));
      }
      let pLeft = Math.max(12, Math.min(vw - popW - 12, r.left));
      popoverEl.style.top = `${pTop}px`;
      popoverEl.style.left = `${pLeft}px`;
    } else {
      spotlightEl.style.display = "none";
      const popW = Math.min(360, vw - 24);
      const popH = popoverEl.offsetHeight || 200;
      popoverEl.style.top = `${Math.max(12, vh / 2 - popH / 2)}px`;
      popoverEl.style.left = `${Math.max(12, vw / 2 - popW / 2)}px`;
    }
  }

  function renderStep() {
    if (!activeState) return;
    const total = activeState.steps.length;
    const idx = activeState.index;
    const step = activeState.steps[idx];
    if (typeof step.beforeShow === "function") {
      try { step.beforeShow(); } catch (_) {}
    }

    const target = resolveTarget(step);
    if (target && typeof target.scrollIntoView === "function") {
      target.scrollIntoView({ behavior: "smooth", block: "center", inline: "nearest" });
    }

    badgeEl.textContent = `Bước ${idx + 1} / ${total}`;
    titleEl.textContent = step.title || "";
    bodyEl.textContent = step.body || "";
    progressBarEl.style.width = `${Math.round(((idx + 1) / total) * 100)}%`;
    prevBtnEl.disabled = idx <= 0;
    nextBtnEl.textContent = idx >= total - 1 ? "Hoàn tất" : "Tiếp theo";

    positionCurrentStep();
    window.setTimeout(() => positionCurrentStep(), 240);
  }

  function start(steps, opts = {}) {
    ensureDom();
    const list = (Array.isArray(steps) ? steps : []).filter((s) => s && (s.title || s.body));
    if (!list.length) return;
    activeState = {
      steps: list,
      index: 0,
      storageKey: opts.storageKey || "",
    };
    overlayEl.hidden = false;
    renderStep();
    nextBtnEl.focus();
  }

  function go(delta) {
    if (!activeState) return;
    const nextIdx = activeState.index + delta;
    if (nextIdx >= activeState.steps.length) {
      if (activeState.storageKey) {
        try { localStorage.setItem(activeState.storageKey, "done"); } catch (_) {}
      }
      stop();
      return;
    }
    if (nextIdx < 0) return;
    activeState.index = nextIdx;
    renderStep();
  }

  function stop() {
    if (!overlayEl) return;
    overlayEl.hidden = true;
    activeState = null;
  }

  return { start, stop };
})();
