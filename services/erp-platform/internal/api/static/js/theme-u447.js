/* Lucian UX/UI Prompt #447 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#447 */
window.ERPThemeToggle = (() => {
  const SVG_NS = "http://www.w3.org/2000/svg";
  const mountedMap = new WeakMap();

  function svgEl(tag, attrs = {}) {
    const el = document.createElementNS(SVG_NS, tag);
    Object.entries(attrs).forEach(([k, v]) => el.setAttribute(k, String(v)));
    return el;
  }

  function buildSceneDom(buttonEl) {
    while (buttonEl.firstChild) buttonEl.removeChild(buttonEl.firstChild);

    const sky = document.createElement("span");
    sky.className = "u447-sky";
    sky.setAttribute("aria-hidden", "true");

    const night = document.createElement("span");
    night.className = "u447-ngt";
    night.setAttribute("aria-hidden", "true");

    const stars = svgEl("svg", {
      class: "u447-sr",
      viewBox: "0 0 90 58",
      "aria-hidden": "true",
    });
    [
      "M14 9Q14 14 19 14Q14 14 14 19Q14 14 9 14Q14 14 14 9Z",
      "M42 6Q42 10 46 10Q42 10 42 14Q42 10 38 10Q42 10 42 6Z",
      "M28 31Q28 35 32 35Q28 35 28 39Q28 35 24 35Q28 35 28 31Z",
      "M60 23Q60 26 63 26Q60 26 60 29Q60 26 57 26Q60 26 60 23Z",
    ].forEach((d) => stars.appendChild(svgEl("path", { d })));
    [
      [7, 31, 1.3],
      [50, 42, 1.1],
      [68, 10, 1.3],
      [36, 51, 1],
      [76, 38, 1],
    ].forEach(([cx, cy, r]) => stars.appendChild(svgEl("circle", { cx, cy, r })));

    const halo = document.createElement("span");
    halo.className = "u447-halo";
    halo.setAttribute("aria-hidden", "true");
    halo.appendChild(document.createElement("i"));
    halo.appendChild(document.createElement("i"));
    halo.appendChild(document.createElement("i"));

    const clouds = svgEl("svg", {
      class: "u447-cl",
      viewBox: "0 0 136 68",
      "aria-hidden": "true",
    });
    const gBack = svgEl("g", { fill: "#CFE7FF" });
    [
      [34, 46, 18],
      [58, 36, 20],
      [86, 40, 18],
      [110, 28, 21],
      [132, 40, 18],
    ].forEach(([cx, cy, r]) => gBack.appendChild(svgEl("circle", { cx, cy, r })));
    const gFront = svgEl("g", { fill: "#FFFFFF" });
    [
      [22, 60, 16],
      [46, 52, 18],
      [74, 56, 18],
      [98, 46, 19],
      [124, 54, 19],
    ].forEach(([cx, cy, r]) => gFront.appendChild(svgEl("circle", { cx, cy, r })));
    clouds.appendChild(gBack);
    clouds.appendChild(gFront);

    const thumb = document.createElement("span");
    thumb.className = "u447-th";
    thumb.setAttribute("aria-hidden", "true");
    const craters = svgEl("svg", { viewBox: "0 0 62 62", "aria-hidden": "true" });
    [
      [22, 24, 6.5],
      [40, 38, 8],
      [39, 18, 3.6],
    ].forEach(([cx, cy, r]) => craters.appendChild(svgEl("circle", { cx, cy, r })));
    thumb.appendChild(craters);

    buttonEl.appendChild(sky);
    buttonEl.appendChild(night);
    buttonEl.appendChild(stars);
    buttonEl.appendChild(halo);
    buttonEl.appendChild(clouds);
    buttonEl.appendChild(thumb);
  }

  function resolveTheme(theme) {
    if (theme === "dark" || theme === "light") return theme;
    return document.documentElement.dataset.theme === "light" ? "light" : "dark";
  }

  function sync(buttonEl, theme) {
    if (!buttonEl) return;
    const activeTheme = resolveTheme(theme);
    const isDark = activeTheme === "dark";
    buttonEl.classList.toggle("is-dark", isDark);
    buttonEl.setAttribute("aria-checked", String(isDark));
    buttonEl.setAttribute("aria-pressed", String(isDark));
    const label = isDark ? "Switch to light mode" : "Switch to dark mode";
    buttonEl.setAttribute("aria-label", label);
    buttonEl.setAttribute("title", label);
  }

  function mount(buttonEl, opts = {}) {
    if (!buttonEl) return null;
    const existing = mountedMap.get(buttonEl);
    if (existing) {
      const currentTheme = typeof opts.getTheme === "function" ? opts.getTheme() : undefined;
      sync(buttonEl, currentTheme);
      return existing;
    }

    const getTheme = typeof opts.getTheme === "function"
      ? opts.getTheme
      : () => resolveTheme();

    buttonEl.classList.add("ux", "u447", "u447-b");
    buttonEl.setAttribute("type", "button");
    buttonEl.setAttribute("role", "switch");
    buildSceneDom(buttonEl);

    const handleToggleClick = () => {
      const prevTheme = resolveTheme(getTheme());
      const nextTheme = prevTheme === "dark" ? "light" : "dark";
      if (typeof opts.onToggle === "function") {
        opts.onToggle(nextTheme);
      } else {
        document.documentElement.dataset.theme = nextTheme;
        try {
          localStorage.setItem("axs_theme", nextTheme);
        } catch (_) {}
      }
      sync(buttonEl, nextTheme);
    };

    buttonEl.addEventListener("click", handleToggleClick);
    sync(buttonEl, getTheme());

    const handle = {
      sync: (theme) => sync(buttonEl, theme),
      destroy: () => {
        buttonEl.removeEventListener("click", handleToggleClick);
        mountedMap.delete(buttonEl);
      },
    };
    mountedMap.set(buttonEl, handle);
    return handle;
  }

  return {
    mount,
    sync,
  };
})();
