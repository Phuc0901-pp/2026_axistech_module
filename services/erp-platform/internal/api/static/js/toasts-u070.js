/* Lucian UX/UI Prompt #070 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#070 */

(function (global) {
  'use strict';

  var DEFAULT_DUR = 4500;
  var ICON = {
    ok: '<svg viewBox="0 0 18 18" aria-hidden="true"><path d="M4 9.4l3.2 3.2L14 5.6"/></svg>',
    err: '<svg viewBox="0 0 18 18" aria-hidden="true"><path d="M9 5v5M9 13h.01"/></svg>',
    info: '<svg viewBox="0 0 18 18" aria-hidden="true"><path d="M3.5 4.5h11v7h-6l-3 2.5v-2.5h-2z"/></svg>',
    wait: '<i aria-hidden="true"></i>'
  };
  var CLOSE_SVG = '<svg viewBox="0 0 14 14" aria-hidden="true"><path d="M3.5 3.5l7 7M10.5 3.5l-7 7"/></svg>';

  var KIND_MAP = {
    ok: { key: 'ok', color: 'var(--ux-mint)', role: 'status', dur: DEFAULT_DUR },
    success: { key: 'ok', color: 'var(--ux-mint)', role: 'status', dur: DEFAULT_DUR },
    err: { key: 'err', color: 'var(--ux-danger)', role: 'alert', dur: DEFAULT_DUR },
    error: { key: 'err', color: 'var(--ux-danger)', role: 'alert', dur: DEFAULT_DUR },
    danger: { key: 'err', color: 'var(--ux-danger)', role: 'alert', dur: DEFAULT_DUR },
    info: { key: 'info', color: 'var(--ux-accent)', role: 'status', dur: DEFAULT_DUR },
    accent: { key: 'info', color: 'var(--ux-accent)', role: 'status', dur: DEFAULT_DUR },
    warn: { key: 'err', color: 'var(--ux-warn)', role: 'status', dur: DEFAULT_DUR },
    warning: { key: 'err', color: 'var(--ux-warn)', role: 'status', dur: DEFAULT_DUR },
    wait: { key: 'wait', color: 'var(--ux-warn)', role: 'status', dur: Infinity },
    loading: { key: 'wait', color: 'var(--ux-warn)', role: 'status', dur: Infinity }
  };

  var host = null;
  var zone = null;
  var list = [];
  var open = false;
  var seq = 0;
  var rafId = 0;
  var lastTime = 0;
  var suppressClick = false;
  var pendingQueue = [];
  var domWaitBound = false;

  function escapeHtml(value) {
    return String(value == null ? '' : value)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
  }

  function isReducedMotion() {
    return !!(global.matchMedia && global.matchMedia('(prefers-reduced-motion: reduce)').matches);
  }

  function resolveKind(type) {
    var key = String(type || 'info').toLowerCase();
    return KIND_MAP[key] || KIND_MAP.info;
  }

  function resolveDuration(rawDuration, kindCfg) {
    if (rawDuration === Infinity || rawDuration === 0 || rawDuration === false) {
      return Infinity;
    }
    if (typeof rawDuration === 'number' && isFinite(rawDuration) && rawDuration > 0) {
      return rawDuration;
    }
    return kindCfg.dur;
  }

  function normalizeOpts(opts, fallbackType) {
    if (typeof opts === 'string') {
      return { type: fallbackType || 'info', message: opts, detail: '' };
    }
    var src = opts && typeof opts === 'object' ? opts : {};
    return {
      id: src.id != null ? String(src.id) : null,
      type: src.type || src.variant || src.kind || fallbackType || 'info',
      message: src.message != null ? src.message : (src.title != null ? src.title : (src.text != null ? src.text : '')),
      detail: src.detail != null ? src.detail : (src.description != null ? src.description : (src.subtitle != null ? src.subtitle : '')),
      duration: src.duration,
      action: src.action,
      actionLabel: src.actionLabel,
      onAction: src.onAction,
      keepOpenOnAction: !!src.keepOpenOnAction
    };
  }

  function resolveAction(norm) {
    if (norm.action === null) return null;
    if (norm.action && typeof norm.action === 'object' && norm.action.label) {
      return {
        label: String(norm.action.label),
        onClick: typeof norm.action.onClick === 'function' ? norm.action.onClick : null,
        keepOpen: !!norm.action.keepOpen || norm.keepOpenOnAction
      };
    }
    if (norm.actionLabel) {
      return {
        label: String(norm.actionLabel),
        onClick: typeof norm.onAction === 'function' ? norm.onAction : null,
        keepOpen: norm.keepOpenOnAction
      };
    }
    return undefined;
  }

  function ensureHost() {
    if (host && host.isConnected && zone && zone.isConnected) {
      return true;
    }
    if (!document.body) {
      return false;
    }
    var existing = document.querySelector('[data-u070-host="true"]');
    if (existing) {
      host = existing;
      zone = existing.querySelector('.u070-zone');
      if (!zone) {
        zone = document.createElement('div');
        zone.className = 'u070-zone';
        zone.setAttribute('tabindex', '-1');
        host.appendChild(zone);
        bindZoneEvents(zone);
      }
      return true;
    }

    host = document.createElement('div');
    host.className = 'ux u070';
    host.setAttribute('data-u070-host', 'true');
    host.setAttribute('role', 'region');
    host.setAttribute('aria-label', 'Notifications');
    host.setAttribute('aria-live', 'polite');

    zone = document.createElement('div');
    zone.className = 'u070-zone';
    zone.setAttribute('tabindex', '-1');

    host.appendChild(zone);
    document.body.appendChild(host);
    bindZoneEvents(zone);
    return true;
  }

  function bindZoneEvents(z) {
    z.addEventListener('pointerenter', function (e) {
      if (e.pointerType === 'mouse' && list.length > 0) {
        setOpen(true);
      }
    });
    z.addEventListener('pointerleave', function (e) {
      if (e.pointerType === 'mouse' && !z.contains(document.activeElement)) {
        setOpen(false);
      }
    });
    z.addEventListener('focusin', function () {
      if (list.length > 0) {
        setOpen(true);
      }
    });
    z.addEventListener('focusout', function (e) {
      if (!z.contains(e.relatedTarget)) {
        setOpen(false);
      }
    });
    z.addEventListener('click', function (e) {
      if (suppressClick) return;
      if (!e.target.closest('button') && list.length > 1) {
        setOpen(!open);
      }
    });
    z.addEventListener('keydown', function (e) {
      if (e.key !== 'Escape') return;
      if (open) {
        e.stopPropagation();
        setOpen(false);
        return;
      }
      var toastEl = e.target && e.target.closest ? e.target.closest('.u070-t') : null;
      if (toastEl) {
        var found = findByEl(toastEl);
        if (found) {
          e.stopPropagation();
          remove(found);
        }
      }
    });
  }

  function findById(id) {
    if (id == null) return null;
    var key = String(id);
    for (var i = 0; i < list.length; i++) {
      if (list[i].id === key) return list[i];
    }
    return null;
  }

  function findByEl(el) {
    for (var i = 0; i < list.length; i++) {
      if (list[i].el === el) return list[i];
    }
    return null;
  }

  function setOpen(next) {
    if (open === next) return;
    open = next;
    layout();
  }

  function layout() {
    if (!zone) return;
    var acc = 0;
    for (var i = 0; i < list.length; i++) {
      var t = list[i];
      var el = t.el;
      el.classList.toggle('back', !open && i > 0);
      if (open) {
        el.style.setProperty('--y', -acc + 'px');
        el.style.setProperty('--s', '1');
        el.style.setProperty('--o', '1');
        acc += (el.offsetHeight || 68) + 8;
      } else {
        el.style.setProperty('--y', -(i * 14) + 'px');
        el.style.setProperty('--s', (1 - i * 0.06).toFixed(2));
        el.style.setProperty('--o', i > 2 ? '0' : '1');
      }
      el.style.zIndex = String(50 - i);
      el.inert = !open && i > 0;
    }

    if (list.length === 0) {
      open = false;
      zone.style.height = '0px';
      zone.classList.remove('is-has-items', 'is-open');
    } else if (open) {
      zone.style.height = Math.max(0, acc - 8) + 'px';
      zone.classList.add('is-has-items', 'is-open');
    } else {
      var frontHeight = list[0].el.offsetHeight || 68;
      var backPeek = Math.min(list.length - 1, 2) * 14;
      zone.style.height = (frontHeight + backPeek) + 'px';
      zone.classList.add('is-has-items');
      zone.classList.remove('is-open');
    }
  }

  function remove(t, dir) {
    var idx = list.indexOf(t);
    if (idx < 0) return false;
    list.splice(idx, 1);
    t.el.classList.add('leave');
    if (dir) {
      t.el.style.setProperty('--dir', String(dir));
      t.el.classList.add('side');
    }
    var delay = isReducedMotion() ? 40 : 450;
    global.setTimeout(function () {
      if (t.el && t.el.parentNode) {
        t.el.parentNode.removeChild(t.el);
      }
    }, delay);
    layout();
    return true;
  }

  function bindActionButton(t, actionCfg) {
    var existingBtn = t.el.querySelector('.u070-act');
    if (existingBtn && existingBtn.parentNode) {
      existingBtn.parentNode.removeChild(existingBtn);
    }
    if (!actionCfg) return;

    var btn = document.createElement('button');
    btn.className = 'u070-act';
    btn.type = 'button';
    btn.innerHTML = escapeHtml(actionCfg.label);
    btn.addEventListener('click', function () {
      if (!actionCfg.keepOpen) {
        remove(t);
      }
      if (actionCfg.onClick) {
        try {
          actionCfg.onClick(t.id);
        } catch (_) {}
      }
    });
    var closeBtn = t.el.querySelector('.u070-x');
    if (closeBtn) {
      t.el.insertBefore(btn, closeBtn);
    } else {
      t.el.appendChild(btn);
    }
  }

  function bindSwipe(t) {
    var el = t.el;
    var sx = 0;
    var dx = 0;
    var down = false;

    el.addEventListener('pointerdown', function (e) {
      if (e.target.closest('button')) return;
      if (e.pointerType === 'mouse' && e.button !== 0) return;
      down = true;
      sx = e.clientX;
      dx = 0;
      try {
        el.setPointerCapture(e.pointerId);
      } catch (_) {}
      el.classList.add('drag');
    });

    el.addEventListener('pointermove', function (e) {
      if (!down) return;
      dx = e.clientX - sx;
      if (Math.abs(dx) > 6) {
        suppressClick = true;
      }
      el.style.setProperty('--dx', dx + 'px');
      el.style.setProperty('--o', String(Math.max(0.2, 1 - Math.abs(dx) / 260)));
    });

    function onEnd() {
      if (!down) return;
      down = false;
      el.classList.remove('drag');
      if (Math.abs(dx) > 90) {
        remove(t, dx > 0 ? 1 : -1);
      } else {
        el.style.setProperty('--dx', '0px');
        layout();
      }
      if (suppressClick) {
        global.setTimeout(function () {
          suppressClick = false;
        }, 0);
      }
    }

    el.addEventListener('pointerup', onEnd);
    el.addEventListener('pointercancel', onEnd);
  }

  function hasActiveTimers() {
    for (var i = 0; i < list.length; i++) {
      if (list[i].left !== Infinity) return true;
    }
    return false;
  }

  function tick(now) {
    rafId = 0;
    if (!host || !host.isConnected || list.length === 0 || !hasActiveTimers()) {
      return;
    }
    var dt = Math.min(Math.max(0, now - lastTime), 100);
    lastTime = now;
    if (!open && !document.hidden) {
      var snapshot = list.slice();
      for (var i = 0; i < snapshot.length; i++) {
        if (i > 0) break;
        var t = snapshot[i];
        if (t.left === Infinity) continue;
        t.left -= dt;
        var ratio = t.dur > 0 ? Math.max(0, t.left / t.dur) : 0;
        t.el.style.setProperty('--left', ratio.toFixed(3));
        if (t.left <= 0) {
          remove(t);
        }
      }
    }
    if (list.length > 0 && hasActiveTimers()) {
      rafId = global.requestAnimationFrame(tick);
    }
  }

  function ensureLoop() {
    if (rafId || list.length === 0 || !hasActiveTimers()) return;
    lastTime = global.performance ? global.performance.now() : Date.now();
    rafId = global.requestAnimationFrame(tick);
  }

  function createToast(norm) {
    var kindCfg = resolveKind(norm.type);
    var dur = resolveDuration(norm.duration, kindCfg);
    var id = norm.id || ('u070-' + (++seq));

    var el = document.createElement('div');
    el.className = 'u070-t enter';
    el.style.setProperty('--c', kindCfg.color);
    el.setAttribute('role', kindCfg.role);
    el.setAttribute('data-u070-id', id);
    el.innerHTML =
      '<span class="u070-ic" aria-hidden="true">' + ICON[kindCfg.key] + '</span>' +
      '<span class="u070-tx"><b>' + escapeHtml(norm.message) + '</b><small>' + escapeHtml(norm.detail) + '</small></span>' +
      '<button class="u070-x" type="button" aria-label="Dismiss">' + CLOSE_SVG + '</button>' +
      '<span class="u070-bar" aria-hidden="true"></span>';

    var t = {
      id: id,
      el: el,
      dur: dur,
      left: dur,
      kind: kindCfg.key
    };

    var actionCfg = resolveAction(norm);
    if (actionCfg) {
      bindActionButton(t, actionCfg);
    }

    var closeBtn = el.querySelector('.u070-x');
    if (closeBtn) {
      closeBtn.addEventListener('click', function () {
        remove(t);
      });
    }

    bindSwipe(t);

    zone.appendChild(el);
    list.unshift(t);
    void el.offsetWidth;
    el.classList.remove('enter');
    el.style.setProperty('--left', '1');
    layout();
    ensureLoop();
    return id;
  }

  function applyUpdate(t, opts) {
    var norm = normalizeOpts(opts, null);
    var hasType = !!(opts && typeof opts === 'object' && (opts.type || opts.variant || opts.kind));
    var kindCfg = hasType ? resolveKind(norm.type) : resolveKind(t.kind);

    if (hasType) {
      t.kind = kindCfg.key;
      t.el.style.setProperty('--c', kindCfg.color);
      t.el.setAttribute('role', kindCfg.role);
      var ic = t.el.querySelector('.u070-ic');
      if (ic) {
        ic.innerHTML = ICON[kindCfg.key];
      }
    }

    if (opts && (typeof opts === 'string' || opts.message != null || opts.title != null || opts.text != null)) {
      var bEl = t.el.querySelector('.u070-tx b');
      if (bEl) bEl.innerHTML = escapeHtml(norm.message);
    }

    if (opts && typeof opts === 'object' && (opts.detail != null || opts.description != null || opts.subtitle != null)) {
      var smallEl = t.el.querySelector('.u070-tx small');
      if (smallEl) smallEl.innerHTML = escapeHtml(norm.detail);
    }

    var actionCfg = resolveAction(norm);
    if (actionCfg !== undefined) {
      bindActionButton(t, actionCfg);
    }

    var hasExplicitDuration = opts && typeof opts === 'object' && ('duration' in opts);
    if (hasExplicitDuration || hasType) {
      var nextDur = resolveDuration(hasExplicitDuration ? norm.duration : undefined, kindCfg);
      t.dur = nextDur;
      t.left = nextDur;
      t.el.style.setProperty('--left', '1');
    }

    layout();
    ensureLoop();
    return true;
  }

  function flushPending() {
    if (!ensureHost() || pendingQueue.length === 0) return;
    var items = pendingQueue.splice(0, pendingQueue.length);
    for (var i = 0; i < items.length; i++) {
      createToast(items[i]);
    }
  }

  function queueBeforeBody(norm) {
    var id = norm.id || ('u070-' + (++seq));
    norm.id = id;
    pendingQueue.push(norm);
    if (!domWaitBound) {
      domWaitBound = true;
      document.addEventListener('DOMContentLoaded', flushPending, { once: true });
    }
    return id;
  }

  var api = {
    show: function (opts) {
      var norm = normalizeOpts(opts, 'info');
      if (norm.id) {
        var existing = findById(norm.id);
        if (existing) {
          applyUpdate(existing, opts);
          return existing.id;
        }
      }
      if (!ensureHost()) {
        return queueBeforeBody(norm);
      }
      return createToast(norm);
    },

    loading: function (message, detail, opts) {
      var merged = Object.assign({}, opts && typeof opts === 'object' ? opts : {}, {
        type: 'loading',
        message: message,
        detail: detail != null ? detail : '',
        duration: Infinity
      });
      return api.show(merged);
    },

    success: function (message, detail, opts) {
      var merged = Object.assign({}, opts && typeof opts === 'object' ? opts : {}, {
        type: 'success',
        message: message,
        detail: detail != null ? detail : ''
      });
      return api.show(merged);
    },

    error: function (message, detail, opts) {
      var merged = Object.assign({}, opts && typeof opts === 'object' ? opts : {}, {
        type: 'error',
        message: message,
        detail: detail != null ? detail : ''
      });
      return api.show(merged);
    },

    info: function (message, detail, opts) {
      var merged = Object.assign({}, opts && typeof opts === 'object' ? opts : {}, {
        type: 'info',
        message: message,
        detail: detail != null ? detail : ''
      });
      return api.show(merged);
    },

    update: function (id, opts) {
      if (id == null) return false;
      var key = String(id);
      var t = findById(key);
      if (t) {
        return applyUpdate(t, opts);
      }
      for (var i = 0; i < pendingQueue.length; i++) {
        if (pendingQueue[i].id === key) {
          var norm = normalizeOpts(opts, pendingQueue[i].type);
          Object.assign(pendingQueue[i], norm, { id: key });
          return true;
        }
      }
      return false;
    },

    dismiss: function (id) {
      if (id == null) return false;
      var key = String(id);
      var t = findById(key);
      if (t) {
        return remove(t);
      }
      for (var i = 0; i < pendingQueue.length; i++) {
        if (pendingQueue[i].id === key) {
          pendingQueue.splice(i, 1);
          return true;
        }
      }
      return false;
    },

    clear: function () {
      pendingQueue.length = 0;
      open = false;
      var snapshot = list.slice();
      for (var i = 0; i < snapshot.length; i++) {
        remove(snapshot[i]);
      }
    }
  };

  global.ERPToasts = api;
})(window);
