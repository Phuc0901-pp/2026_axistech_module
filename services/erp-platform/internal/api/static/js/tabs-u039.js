/* Lucian UX/UI Prompt #039 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#039 */
window.ERPSlidingTabs = (() => {
  const boundMap = new WeakMap();
  const reducedMotionQuery = window.matchMedia ? window.matchMedia("(prefers-reduced-motion: reduce)") : null;

  function isReducedMotion() {
    return Boolean(reducedMotionQuery && reducedMotionQuery.matches);
  }

  function findButtons(groupEl, buttonSelector) {
    return Array.from(groupEl.querySelectorAll(buttonSelector || "button"));
  }

  function findActiveButton(buttons, activeClass) {
    return (
      buttons.find((btn) => btn.classList.contains(activeClass)) ||
      buttons.find((btn) => btn.getAttribute("aria-selected") === "true") ||
      buttons.find((btn) => btn.getAttribute("aria-pressed") === "true") ||
      buttons[0] ||
      null
    );
  }

  function movePill(groupEl, pillEl, targetBtn, animate) {
    if (!groupEl || !pillEl || !targetBtn) return;
    const width = targetBtn.offsetWidth;
    if (!width) {
      pillEl.style.opacity = "0";
      return;
    }
    pillEl.style.opacity = "";
    const shouldAnimate = Boolean(animate) && !isReducedMotion();
    if (!shouldAnimate) {
      pillEl.style.transition = "none";
    }
    pillEl.style.setProperty("--x", `${targetBtn.offsetLeft}px`);
    pillEl.style.setProperty("--w", `${width}px`);
    if (!shouldAnimate) {
      void pillEl.offsetWidth;
      pillEl.style.transition = "";
    }
  }

  function sync(groupEl, opts = {}) {
    if (!groupEl) return;
    const meta = boundMap.get(groupEl);
    const activeClass = opts.activeClass || (meta && meta.activeClass) || "active";
    const buttonSelector = opts.buttonSelector || (meta && meta.buttonSelector) || "button";
    const pillEl = (meta && meta.pillEl) || groupEl.querySelector(".u039-pill");
    if (!pillEl) return;

    const buttons = findButtons(groupEl, buttonSelector);
    if (!buttons.length) return;
    const activeBtn = findActiveButton(buttons, activeClass);
    buttons.forEach((btn) => {
      const isAct = btn === activeBtn;
      btn.setAttribute("aria-selected", String(isAct));
      btn.tabIndex = isAct ? 0 : -1;
    });
    const animate = opts.instant ? false : (opts.animate !== undefined ? Boolean(opts.animate) : true);
    movePill(groupEl, pillEl, activeBtn, animate);
  }

  function bind(groupEl, opts = {}) {
    if (!groupEl) return null;
    const existing = boundMap.get(groupEl);
    if (existing) {
      sync(groupEl, { instant: true });
      return existing;
    }

    const buttonSelector = opts.buttonSelector || "button";
    const activeClass = opts.activeClass || "active";

    groupEl.classList.add("ux", "u039-tabs");
    if (!groupEl.getAttribute("role")) {
      groupEl.setAttribute("role", "tablist");
    }

    let pillEl = groupEl.querySelector(".u039-pill");
    if (!pillEl) {
      pillEl = document.createElement("span");
      pillEl.className = "u039-pill";
      pillEl.setAttribute("aria-hidden", "true");
      groupEl.insertBefore(pillEl, groupEl.firstChild);
    }

    const buttons = findButtons(groupEl, buttonSelector);
    buttons.forEach((btn) => {
      btn.classList.add("u039-tab");
      if (!btn.getAttribute("role")) btn.setAttribute("role", "tab");
    });

    const handleTabClick = (e) => {
      const btn = e.target.closest(buttonSelector);
      if (!btn || !groupEl.contains(btn)) return;
      const list = findButtons(groupEl, buttonSelector);
      // Defer 1 frame so host click handler can toggle active class first.
      window.requestAnimationFrame(() => {
        const currentAct = findActiveButton(list, activeClass);
        const target = currentAct && currentAct !== btn && list.includes(btn) ? currentAct : btn;
        list.forEach((b) => {
          const isAct = b === target;
          b.setAttribute("aria-selected", String(isAct));
          b.tabIndex = isAct ? 0 : -1;
        });
        movePill(groupEl, pillEl, target, true);
      });
    };

    const onKeyDown = (e) => {
      const dir = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      const list = findButtons(groupEl, buttonSelector);
      if (!list.length) return;
      const idx = list.indexOf(document.activeElement);
      if (idx < 0) return;
      let nextIdx = -1;
      if (dir) {
        nextIdx = (idx + dir + list.length) % list.length;
      } else if (e.key === "Home") {
        nextIdx = 0;
      } else if (e.key === "End") {
        nextIdx = list.length - 1;
      }
      if (nextIdx >= 0) {
        e.preventDefault();
        list[nextIdx].focus();
        list[nextIdx].click();
      }
    };

    const onResize = () => sync(groupEl, { instant: true });
    let resizeObserver = null;
    if (typeof ResizeObserver === "function") {
      resizeObserver = new ResizeObserver(() => sync(groupEl, { instant: true }));
      resizeObserver.observe(groupEl);
    }

    groupEl.addEventListener("click", handleTabClick);
    groupEl.addEventListener("keydown", onKeyDown);
    window.addEventListener("resize", onResize);

    const handle = {
      pillEl,
      activeClass,
      buttonSelector,
      sync: (syncOpts) => sync(groupEl, syncOpts),
      destroy: () => {
        groupEl.removeEventListener("click", handleTabClick);
        groupEl.removeEventListener("keydown", onKeyDown);
        window.removeEventListener("resize", onResize);
        if (resizeObserver) resizeObserver.disconnect();
        boundMap.delete(groupEl);
      },
    };
    boundMap.set(groupEl, handle);
    window.requestAnimationFrame(() => sync(groupEl, { instant: true }));
    return handle;
  }

  return {
    bind,
    sync,
  };
})();
