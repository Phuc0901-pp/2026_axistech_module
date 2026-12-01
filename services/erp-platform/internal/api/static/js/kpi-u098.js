/* Lucian UX/UI Prompt #098 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#098 */
(function (global) {
  'use strict';

  var instances = new WeakMap();
  var widgetInstances = new WeakMap();
  var SVG_NS = 'http://www.w3.org/2000/svg';
  var SMALL_SYMBOLS = { M: true, '%': true, K: true, B: true, T: true };

  function escapeHtml(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function prefersReducedMotion() {
    return Boolean(
      global.matchMedia &&
      global.matchMedia('(prefers-reduced-motion: reduce)').matches
    );
  }

  function formatValue(val, options) {
    var opts = options || {};
    if (typeof opts.format === 'function') {
      return String(opts.format(val));
    }
    var prefix = opts.prefix != null ? String(opts.prefix) : '';
    var suffix = opts.suffix != null ? String(opts.suffix) : '';
    if (typeof val === 'number' && isFinite(val)) {
      var formatted;
      if (typeof opts.decimals === 'number') {
        formatted = val.toLocaleString(opts.locale || undefined, {
          minimumFractionDigits: opts.decimals,
          maximumFractionDigits: opts.decimals
        });
      } else {
        formatted = val.toLocaleString(opts.locale || undefined);
      }
      return prefix + formatted + suffix;
    }
    return prefix + String(val == null ? '0' : val) + suffix;
  }

  function buildDigitColumn(index) {
    var col = document.createElement('span');
    col.className = 'u098-col';
    col.style.setProperty('--d', '0');
    col.style.setProperty('--i', String(index));
    for (var d = 0; d <= 9; d++) {
      var cell = document.createElement('span');
      cell.textContent = String(d);
      col.appendChild(cell);
    }
    return col;
  }

  function renderDigits(targetEl, str, opts, state) {
    var rm = prefersReducedMotion();
    var fresh = Boolean(opts && opts.fresh);
    var prevMask = state.shown ? state.shown.replace(/\d/g, '0') : '';
    var nextMask = str.replace(/\d/g, '0');
    var sameStructure = !fresh && prevMask === nextMask && targetEl.querySelector('.u098-col');

    if (!sameStructure) {
      while (targetEl.firstChild) {
        targetEl.removeChild(targetEl.firstChild);
      }
      var chars = str.split('');
      for (var i = 0; i < chars.length; i++) {
        var ch = chars[i];
        if (/\d/.test(ch)) {
          targetEl.appendChild(buildDigitColumn(i));
        } else {
          var sym = document.createElement('span');
          sym.className = 'u098-sym' + (SMALL_SYMBOLS[ch] ? ' sm' : '');
          sym.textContent = ch;
          targetEl.appendChild(sym);
        }
      }

      if (!rm && (!opts || opts.animate !== false)) {
        // Force layout before setting target --d so initial roll transitions from 0
        void targetEl.offsetWidth;
      }
    }

    var cols = targetEl.querySelectorAll('.u098-col');
    var j = 0;
    for (var k = 0; k < str.length; k++) {
      var c = str.charAt(k);
      if (/\d/.test(c) && cols[j]) {
        cols[j].style.setProperty('--d', c);
        j += 1;
      }
    }

    state.shown = str;
    var labelPrefix = opts && opts.label ? String(opts.label) + ' ' : '';
    targetEl.setAttribute('role', 'img');
    targetEl.setAttribute('aria-label', labelPrefix + str);
  }

  function resolveDigitTarget(el) {
    if (!el || el.nodeType !== 1) return null;
    if (el.classList.contains('u098')) {
      return el.querySelector('.u098-num') || el;
    }
    return el;
  }

  function updateDeltaBadge(container, delta) {
    if (!container || delta == null) return;
    var bd = container.querySelector('.u098-bd');
    if (!bd) return;
    var num = Number(delta);
    if (!isFinite(num)) return;
    var up = num >= 0;
    bd.classList.toggle('dn', !up);
    bd.style.setProperty('--c', up ? 'var(--ux-mint)' : 'var(--ux-danger)');
    var b = bd.querySelector('b');
    if (b) {
      b.textContent = Math.abs(num).toFixed(1) + '%';
    }
  }

  /**
   * Attach rolling digit odometer behavior to a KPI value element or `.u098` widget.
   * @param {HTMLElement} el
   * @param {number|string|object} initialValue
   * @param {object} [options]
   */
  function attach(el, initialValue, options) {
    if (!el || el.nodeType !== 1) return null;

    var opts = Object.assign({}, options || {});
    if (el.classList.contains('u098') && (opts.metrics || (initialValue && typeof initialValue === 'object' && Array.isArray(initialValue.metrics)))) {
      return mountWidget(el, opts.metrics ? opts : initialValue);
    }

    var target = resolveDigitTarget(el);
    if (!target) return null;

    var isFullCardNum = el.classList.contains('u098') || target.classList.contains('u098-num') && target.closest('.u098');
    target.classList.add('ux', 'u098-num');
    if (!isFullCardNum && !opts.cardSize) {
      target.classList.add('u098-num--inline');
    }
    if (opts.digitHeight) {
      target.style.setProperty('--u098-digit-h', String(opts.digitHeight));
    }

    var rawInitial = initialValue !== undefined && initialValue !== null
      ? initialValue
      : (target.getAttribute('data-value') || target.textContent.trim() || '0');

    var state = instances.get(target);
    if (!state) {
      state = {
        shown: '',
        options: opts,
        host: el
      };
      instances.set(target, state);
      if (el !== target) {
        instances.set(el, state);
      }
    } else {
      state.options = Object.assign({}, state.options, opts);
    }

    var formatted = formatValue(rawInitial, state.options);
    var animateOnMount = opts.animateOnMount !== false && !prefersReducedMotion();
    renderDigits(target, formatted, {
      fresh: true,
      animate: animateOnMount,
      label: state.options.label
    }, state);

    if (el !== target && opts.delta !== undefined) {
      updateDeltaBadge(el, opts.delta);
    }

    return target;
  }

  /**
   * Update an already attached rolling digit element with a new value.
   * @param {HTMLElement} el
   * @param {number|string} nextValue
   * @param {object} [options]
   */
  function update(el, nextValue, options) {
    if (!el || el.nodeType !== 1) return null;

    var target = resolveDigitTarget(el);
    if (!target) return null;

    var state = instances.get(target) || instances.get(el);
    if (!state) {
      return attach(el, nextValue, options);
    }

    var mergedOpts = options ? Object.assign({}, state.options, options) : state.options;
    state.options = mergedOpts;

    var formatted = formatValue(nextValue, mergedOpts);
    if (formatted === state.shown && !(options && options.fresh)) {
      return target;
    }

    renderDigits(target, formatted, {
      fresh: Boolean(options && options.fresh),
      animate: !(options && options.animate === false),
      label: mergedOpts.label
    }, state);

    if (el !== target && options && options.delta !== undefined) {
      updateDeltaBadge(el, options.delta);
    }

    return target;
  }

  function createSvgEl(tag, attrs) {
    var node = document.createElementNS(SVG_NS, tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function setPlayPauseIcon(pp, paused) {
    while (pp.firstChild) {
      pp.removeChild(pp.firstChild);
    }
    var svg = createSvgEl('svg', { viewBox: '0 0 14 14', 'aria-hidden': 'true' });
    if (paused) {
      svg.appendChild(createSvgEl('path', { d: 'M3.5 2.2v9.6L11.6 7z' }));
    } else {
      svg.appendChild(createSvgEl('rect', { x: '3', y: '2.5', width: '3', height: '9', rx: '1' }));
      svg.appendChild(createSvgEl('rect', { x: '8', y: '2.5', width: '3', height: '9', rx: '1' }));
    }
    pp.appendChild(svg);
  }

  /**
   * Mount interactive Lucian #098 live metric card with sparkline + tabs.
   * @param {HTMLElement} root
   * @param {object} config
   */
  function mountWidget(root, config) {
    if (!root || root.nodeType !== 1) return null;
    if (widgetInstances.has(root)) {
      return widgetInstances.get(root);
    }

    var cfg = config || {};
    var metrics = Array.isArray(cfg.metrics) && cfg.metrics.length ? cfg.metrics : null;
    if (!metrics) return null;

    var num = root.querySelector('.u098-num');
    var tt = root.querySelector('.u098-tt');
    var pp = root.querySelector('.u098-pp');
    var bd = root.querySelector('.u098-bd');
    var bdv = bd ? bd.querySelector('b') : null;
    var g = root.querySelector('.u098-g');
    var ln = root.querySelector('.u098-ln');
    var ar = root.querySelector('.u098-ar');
    var hd = root.querySelector('.u098-hd');
    var tabs = root.querySelector('.u098-tabs');
    var gd = root.querySelector('.u098-gd');

    if (gd && ar) {
      var uid = 'u098_' + Math.random().toString(36).slice(2, 8);
      gd.id = uid;
      ar.setAttribute('fill', 'url(#' + uid + ')');
    }

    var W = 340;
    var H = 128;
    var activeIndex = 0;
    var paused = false;
    var seen = true;
    var timer = 0;
    var busy = false;
    var tw = 0;
    var ys = [];
    var dom = [0, 1];
    var intervalMs = typeof cfg.intervalMs === 'number' ? cfg.intervalMs : 2400;

    var numState = { shown: '', options: {} };
    if (num) {
      instances.set(num, numState);
    }

    function lastVal(m) {
      return m.values[m.values.length - 1];
    }

    function formatMetric(m) {
      return formatValue(lastVal(m), {
        format: m.fmt,
        prefix: m.head || '',
        suffix: m.tail || '',
        decimals: m.decimals,
        locale: m.locale
      });
    }

    function computeDomain(values) {
      var mn = Math.min.apply(null, values);
      var mx = Math.max.apply(null, values);
      var p = (mx - mn) * 0.35 || 1;
      return [mn - p, mx + p];
    }

    function scaleY(v) {
      return 8 + (1 - (v - dom[0]) / (dom[1] - dom[0])) * (H - 16);
    }

    function buildPath(yArr, step) {
      return yArr.map(function (v, idx) {
        return (idx ? 'L' : 'M') + (idx * step).toFixed(1) + ' ' + v.toFixed(1);
      }).join('');
    }

    function paint(yArr, count) {
      if (!ln || !ar || !hd || !yArr.length) return;
      var step = (W - 16) / Math.max(1, (count || yArr.length) - 1);
      var p = buildPath(yArr, step);
      var n = yArr.length - 1;
      ln.setAttribute('d', p);
      ar.setAttribute('d', p + 'L' + (n * step).toFixed(1) + ' ' + (H + 4) + 'L0 ' + (H + 4) + 'Z');
      hd.setAttribute('cx', (n * step).toFixed(1));
      hd.setAttribute('cy', yArr[n].toFixed(1));
    }

    var tabButtons = [];
    if (tabs) {
      while (tabs.firstChild) {
        tabs.removeChild(tabs.firstChild);
      }
      tabButtons = metrics.map(function (m, idx) {
        var b = document.createElement('button');
        b.type = 'button';
        b.className = 'u098-tb';
        b.setAttribute('aria-pressed', String(idx === 0));

        var small = document.createElement('small');
        small.textContent = m.name || '';
        var bold = document.createElement('b');
        var em = document.createElement('em');
        b.appendChild(small);
        b.appendChild(bold);
        b.appendChild(em);

        b.addEventListener('click', function () {
          if (idx !== activeIndex) pick(idx);
        });
        tabs.appendChild(b);
        return b;
      });
    }

    function updateBadges(m) {
      if (bd && bdv) {
        var base = m.base || lastVal(m) || 1;
        var r = (lastVal(m) - base) / base;
        var up = r >= 0;
        bd.classList.toggle('dn', !up);
        bd.style.setProperty('--c', up ? 'var(--ux-mint)' : 'var(--ux-danger)');
        bdv.textContent = Math.abs(r * 100).toFixed(1) + '%';
      }
      tabButtons.forEach(function (b, idx) {
        var mm = metrics[idx];
        var baseVal = mm.base || lastVal(mm) || 1;
        var rr = (lastVal(mm) - baseVal) / baseVal;
        var boldEl = b.querySelector('b');
        var emEl = b.querySelector('em');
        if (boldEl) boldEl.textContent = formatMetric(mm);
        if (emEl) {
          emEl.textContent = (rr >= 0 ? '+' : '\u2212') + Math.abs(rr * 100).toFixed(1) + '%';
          emEl.classList.toggle('dn', rr < 0);
        }
      });
    }

    function pick(idx) {
      activeIndex = idx;
      var m = metrics[idx];
      tabButtons.forEach(function (b, j) {
        b.setAttribute('aria-pressed', String(j === idx));
      });
      if (tt) tt.textContent = m.title || m.name || '';
      dom = computeDomain(m.values);
      var to = m.values.map(scaleY);
      var from = ys.length === to.length ? ys.slice() : to.slice();
      var rm = prefersReducedMotion();
      var t0 = performance.now();
      global.cancelAnimationFrame(tw);

      (function animateMorph(now) {
        if (!root.isConnected) return;
        var t = rm ? 1 : Math.min(1, (now - t0) / 600);
        var ease = t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2;
        ys = from.map(function (y, j) {
          return y + (to[j] - y) * ease;
        });
        paint(ys, m.values.length);
        if (t < 1) tw = global.requestAnimationFrame(animateMorph);
      })(t0);

      if (num) {
        renderDigits(num, formatMetric(m), {
          fresh: true,
          animate: !rm,
          label: m.title || m.name
        }, numState);
      }
      updateBadges(m);
      schedule();
    }

    function pushPoint(idx, nextVal) {
      var m = metrics[idx];
      if (!m || !isFinite(nextVal)) return;
      m.values.push(nextVal);
      if (idx !== activeIndex) {
        m.values.shift();
        updateBadges(metrics[activeIndex]);
        return;
      }

      var step = (W - 16) / Math.max(1, m.values.length - 1);
      ys = ys.concat([scaleY(nextVal)]);
      paint(ys, m.values.length - 1);
      if (num) {
        renderDigits(num, formatMetric(m), {
          fresh: false,
          animate: !prefersReducedMotion(),
          label: m.title || m.name
        }, numState);
      }
      updateBadges(m);

      if (prefersReducedMotion() || !g) {
        m.values.shift();
        ys.shift();
        paint(ys, m.values.length);
        return;
      }

      busy = true;
      var t0 = performance.now();
      (function shiftLine(now) {
        if (!root.isConnected) return;
        var t = Math.min(1, (now - t0) / 700);
        var e = 1 - Math.pow(1 - t, 3);
        g.setAttribute('transform', 'translate(' + (-step * e).toFixed(2) + ' 0)');
        if (t < 1) return global.requestAnimationFrame(shiftLine);
        m.values.shift();
        ys.shift();
        g.removeAttribute('transform');
        paint(ys, m.values.length);
        busy = false;
      })(t0);
    }

    function tick() {
      timer = 0;
      if (!root.isConnected) return;
      if (paused || !seen || busy) return schedule();
      if (typeof cfg.onTick === 'function') {
        cfg.onTick(api, activeIndex);
      }
      schedule();
    }

    function schedule() {
      global.clearTimeout(timer);
      if (typeof cfg.onTick === 'function') {
        timer = global.setTimeout(tick, intervalMs);
      }
    }

    if (pp) {
      setPlayPauseIcon(pp, false);
      pp.addEventListener('click', function () {
        paused = !paused;
        root.classList.toggle('paused', paused);
        pp.setAttribute('aria-pressed', String(paused));
        pp.setAttribute('aria-label', paused ? 'Resume live updates' : 'Pause live updates');
        setPlayPauseIcon(pp, paused);
      });
    }

    var io = null;
    if ('IntersectionObserver' in global) {
      io = new global.IntersectionObserver(function (entries) {
        if (!root.isConnected) {
          io.disconnect();
          return;
        }
        seen = entries[0].isIntersecting;
      });
      io.observe(root);
    }

    dom = computeDomain(metrics[0].values);
    ys = metrics[0].values.map(scaleY);
    paint(ys, metrics[0].values.length);
    if (tt) tt.textContent = metrics[0].title || metrics[0].name || '';
    if (num) {
      renderDigits(num, formatMetric(metrics[0]), {
        fresh: !prefersReducedMotion(),
        animate: !prefersReducedMotion(),
        label: metrics[0].title || metrics[0].name
      }, numState);
    }
    updateBadges(metrics[0]);
    schedule();

    var api = {
      pick: pick,
      pushPoint: pushPoint,
      destroy: function () {
        global.clearTimeout(timer);
        global.cancelAnimationFrame(tw);
        if (io) io.disconnect();
        widgetInstances.delete(root);
      }
    };
    widgetInstances.set(root, api);
    return api;
  }

  function detach(el) {
    if (!el) return;
    var w = widgetInstances.get(el);
    if (w) w.destroy();
    var target = resolveDigitTarget(el);
    if (target) instances.delete(target);
    instances.delete(el);
  }

  global.ERPKpiRolling = {
    attach: attach,
    update: update,
    mountWidget: mountWidget,
    detach: detach,
    escapeHtml: escapeHtml
  };
})(window);
