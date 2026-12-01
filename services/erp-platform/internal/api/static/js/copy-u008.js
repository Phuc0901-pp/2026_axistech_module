/* Lucian UX/UI Prompt #008 · MIT License (c) 2026 Seokwoooo · https://lucianlabs.dev/uxui-prompt/#008 */
(function (global) {
  'use strict';

  var SVG_NS = 'http://www.w3.org/2000/svg';
  var boundContainers = new WeakMap();
  var timers = new WeakMap();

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

  function createSvgEl(tag, attrs) {
    var node = document.createElementNS(SVG_NS, tag);
    if (attrs) {
      Object.keys(attrs).forEach(function (k) {
        node.setAttribute(k, String(attrs[k]));
      });
    }
    return node;
  }

  function buildCopyIcon() {
    var svg = createSvgEl('svg', {
      class: 'u008-cp',
      viewBox: '0 0 24 24',
      'aria-hidden': 'true'
    });
    svg.appendChild(createSvgEl('rect', {
      x: '8.5',
      y: '8.5',
      width: '11',
      height: '11',
      rx: '2.5'
    }));
    svg.appendChild(createSvgEl('path', {
      d: 'M15.5 8.5V6.5a2 2 0 0 0-2-2h-7a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h2'
    }));
    return svg;
  }

  function buildCheckIcon() {
    var svg = createSvgEl('svg', {
      class: 'u008-ok',
      viewBox: '0 0 24 24',
      'aria-hidden': 'true'
    });
    svg.appendChild(createSvgEl('path', {
      d: 'M5.5 12.5l4.2 4.2L18.5 8'
    }));
    return svg;
  }

  function resolveCopiedLabel(btn, options) {
    if (options && options.copiedLabel) {
      return String(options.copiedLabel);
    }
    var attrLabel = btn.getAttribute('data-copied-label') || btn.getAttribute('data-copy-label');
    if (attrLabel) {
      return attrLabel;
    }
    var docLang = (document.documentElement.getAttribute('lang') || '').toLowerCase();
    var aria = btn.getAttribute('aria-label') || '';
    if (docLang.indexOf('vi') === 0 || /sao chép/i.test(aria)) {
      return 'Đã sao chép';
    }
    return 'Copied';
  }

  function ensureButtonDom(btn) {
    if (!btn || btn.nodeType !== 1) return null;
    btn.classList.add('ux', 'u008-btn');
    if (btn.tagName === 'BUTTON' && !btn.getAttribute('type')) {
      btn.setAttribute('type', 'button');
    }
    if (!btn.getAttribute('aria-label')) {
      var docLang = (document.documentElement.getAttribute('lang') || '').toLowerCase();
      btn.setAttribute('aria-label', docLang.indexOf('vi') === 0 ? 'Sao chép' : 'Copy');
    }

    if (!btn.querySelector('.u008-cp')) {
      btn.appendChild(buildCopyIcon());
    }
    if (!btn.querySelector('.u008-ok')) {
      btn.appendChild(buildCheckIcon());
    }

    var box = btn.closest('.u008-box');
    var root = btn.closest('.u008');
    var tip = (box && box.querySelector('.u008-tip')) || btn.querySelector('.u008-tip');
    if (!tip) {
      tip = document.createElement('span');
      tip.className = 'u008-tip';
      tip.setAttribute('role', 'status');
      tip.setAttribute('aria-live', 'polite');
      btn.appendChild(tip);
    } else {
      if (!tip.getAttribute('role')) tip.setAttribute('role', 'status');
      if (!tip.getAttribute('aria-live')) tip.setAttribute('aria-live', 'polite');
    }

    return {
      btn: btn,
      box: box,
      root: root,
      tip: tip
    };
  }

  function fallbackCopyText(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-9999px';
    ta.style.left = '-9999px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);

    var sel = global.getSelection ? global.getSelection() : null;
    var savedRange = sel && sel.rangeCount > 0 ? sel.getRangeAt(0) : null;

    ta.focus({ preventScroll: true });
    ta.select();
    ta.setSelectionRange(0, text.length);

    var copied = false;
    try {
      copied = document.execCommand('copy');
    } catch (err) {
      copied = false;
    }

    document.body.removeChild(ta);
    if (sel && savedRange) {
      sel.removeAllRanges();
      sel.addRange(savedRange);
    }
    return copied;
  }

  function writeClipboard(text) {
    if (
      global.navigator &&
      global.navigator.clipboard &&
      typeof global.navigator.clipboard.writeText === 'function' &&
      global.isSecureContext
    ) {
      return global.navigator.clipboard.writeText(text).then(
        function () { return true; },
        function () { return fallbackCopyText(text); }
      );
    }
    return Promise.resolve(fallbackCopyText(text));
  }

  function resolveCopyText(btn, options) {
    if (options && typeof options.getText === 'function') {
      var custom = options.getText(btn);
      if (custom != null) return String(custom);
    }
    var direct = btn.getAttribute('data-copy-text');
    if (direct !== null) {
      return direct;
    }
    var targetSelector = btn.getAttribute('data-copy-target');
    if (targetSelector) {
      var targetEl = document.querySelector(targetSelector);
      if (targetEl) {
        if ('value' in targetEl && (targetEl.tagName === 'INPUT' || targetEl.tagName === 'TEXTAREA')) {
          return String(targetEl.value || '');
        }
        return String(targetEl.textContent || '').trim();
      }
    }
    var box = btn.closest('.u008-box') || btn.closest('.u008');
    if (box) {
      var codeEl = box.querySelector('.u008-code');
      if (codeEl) {
        var clone = codeEl.cloneNode(true);
        var promptEls = clone.querySelectorAll('em[aria-hidden="true"]');
        for (var i = 0; i < promptEls.length; i++) {
          promptEls[i].parentNode.removeChild(promptEls[i]);
        }
        return String(clone.textContent || '').trim();
      }
    }
    return '';
  }

  function triggerCopiedState(btn, copiedText, options) {
    var parts = ensureButtonDom(btn);
    if (!parts) return;

    var opts = options || {};
    var duration = typeof opts.duration === 'number' ? opts.duration : 1800;
    var label = resolveCopiedLabel(btn, opts);
    var origAria = btn.getAttribute('data-u008-orig-aria');
    if (!origAria) {
      origAria = btn.getAttribute('aria-label') || '';
      btn.setAttribute('data-u008-orig-aria', origAria);
    }

    var prevTimer = timers.get(btn);
    if (prevTimer) {
      global.clearTimeout(prevTimer);
    }

    var stateHost = parts.root || parts.box;
    if (stateHost) {
      stateHost.classList.remove('is-copied');
    }
    btn.classList.remove('is-copied');

    if (!prefersReducedMotion()) {
      void btn.offsetWidth;
    }

    if (stateHost) {
      stateHost.classList.add('is-copied');
    }
    btn.classList.add('is-copied');
    parts.tip.textContent = label;
    btn.setAttribute('aria-label', label);

    if (typeof opts.onCopy === 'function') {
      opts.onCopy(copiedText, btn);
    }

    var t = global.setTimeout(function () {
      if (!btn.isConnected) return;
      if (stateHost) {
        stateHost.classList.remove('is-copied');
      }
      btn.classList.remove('is-copied');
      parts.tip.textContent = '';
      if (origAria) {
        btn.setAttribute('aria-label', origAria);
      }
    }, duration);
    timers.set(btn, t);
  }

  function initTabs(container) {
    var tablists = container.querySelectorAll('.u008-tabs');
    for (var i = 0; i < tablists.length; i++) {
      (function (tablist) {
        if (tablist.getAttribute('data-u008-tabs-bound') === '1') return;
        tablist.setAttribute('data-u008-tabs-bound', '1');

        var tabs = Array.prototype.slice.call(tablist.querySelectorAll('.u008-tab'));
        var widget = tablist.closest('.u008');
        var cmdEl = widget ? widget.querySelector('.u008-cmd') : null;

        function selectTab(idx) {
          tabs.forEach(function (tb, k) {
            tb.setAttribute('aria-selected', String(k === idx));
            tb.tabIndex = k === idx ? 0 : -1;
          });
          if (cmdEl && tabs[idx] && tabs[idx].dataset.cmd !== undefined) {
            cmdEl.textContent = tabs[idx].dataset.cmd;
            if (cmdEl.animate && !prefersReducedMotion()) {
              cmdEl.animate(
                [{ transform: 'translateY(-60%)', opacity: 0 }, { transform: 'none', opacity: 1 }],
                { duration: 360, easing: 'cubic-bezier(.34,1.45,.64,1)' }
              );
            }
          }
        }

        tabs.forEach(function (tab, idx) {
          tab.tabIndex = idx === 0 ? 0 : -1;
          tab.addEventListener('click', function () {
            selectTab(idx);
          });
          tab.addEventListener('keydown', function (e) {
            var dir = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
            if (!dir) return;
            e.preventDefault();
            var next = (idx + dir + tabs.length) % tabs.length;
            selectTab(next);
            tabs[next].focus();
          });
        });
      })(tablists[i]);
    }
  }

  function upgradeButtons(scope) {
    if (!scope || !scope.querySelectorAll) return;
    var nodes = scope.querySelectorAll('[data-copy-text], [data-copy-target], .u008-btn');
    for (var i = 0; i < nodes.length; i++) {
      ensureButtonDom(nodes[i]);
    }
  }

  function isCopyTrigger(el) {
    if (!el || el.nodeType !== 1) return false;
    return (
      el.hasAttribute('data-copy-text') ||
      el.hasAttribute('data-copy-target') ||
      el.classList.contains('u008-btn')
    );
  }

  /**
   * Bind delegated or direct copy interactions on a container or button element.
   * @param {HTMLElement|Document} [containerOrButton]
   * @param {object} [options]
   */
  function bind(containerOrButton, options) {
    var root = containerOrButton || document;
    var opts = options || {};
    var isSingleButton = root !== document && root.nodeType === 1 && isCopyTrigger(root);

    if (isSingleButton) {
      ensureButtonDom(root);
    } else {
      upgradeButtons(root);
      if (root.querySelectorAll) {
        initTabs(root);
      }
    }

    if (boundContainers.has(root)) {
      return boundContainers.get(root);
    }

    function handleActivation(trigger) {
      var text = resolveCopyText(trigger, opts);
      writeClipboard(text).then(function () {
        triggerCopiedState(trigger, text, opts);
      });
    }

    function onClick(e) {
      var target = e.target;
      if (!target || typeof target.closest !== 'function') return;
      var trigger = isSingleButton
        ? (root.contains(target) ? root : null)
        : target.closest('[data-copy-text], [data-copy-target], .u008-btn');
      if (!trigger) return;
      if (!isSingleButton && root !== document && !root.contains(trigger)) return;
      handleActivation(trigger);
    }

    function onKeydown(e) {
      if (e.key !== 'Enter' && e.key !== ' ') return;
      var target = e.target;
      if (!target || target.tagName === 'BUTTON' || target.tagName === 'A') return;
      if (!isCopyTrigger(target)) return;
      e.preventDefault();
      handleActivation(target);
    }

    root.addEventListener('click', onClick);
    root.addEventListener('keydown', onKeydown);

    var binding = {
      refresh: function () {
        if (isSingleButton) {
          ensureButtonDom(root);
        } else {
          upgradeButtons(root);
          if (root.querySelectorAll) initTabs(root);
        }
      },
      destroy: function () {
        root.removeEventListener('click', onClick);
        root.removeEventListener('keydown', onKeydown);
        boundContainers.delete(root);
      }
    };

    boundContainers.set(root, binding);
    return binding;
  }

  function unbind(containerOrButton) {
    var target = containerOrButton || document;
    var binding = boundContainers.get(target);
    if (binding) binding.destroy();
  }

  function copy(text, buttonEl, options) {
    var str = String(text == null ? '' : text);
    return writeClipboard(str).then(function (ok) {
      if (buttonEl) {
        triggerCopiedState(buttonEl, str, options);
      }
      return ok;
    });
  }

  global.ERPCopyButton = {
    bind: bind,
    unbind: unbind,
    copy: copy,
    escapeHtml: escapeHtml
  };
})(window);
