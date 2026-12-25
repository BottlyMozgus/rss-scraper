// rss-scraper admin: optional enhancements only. Pages work without JS.
(function () {
  'use strict';

  // Legacy copy path. Works on plain-HTTP origins (LAN IPs), where
  // navigator.clipboard is undefined because the page is not a secure context.
  function copyWithTextarea(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.setAttribute('aria-hidden', 'true');
    ta.style.position = 'fixed';
    ta.style.top = '0';
    ta.style.left = '-9999px';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    var active = document.activeElement;
    ta.select();
    ta.setSelectionRange(0, text.length);
    var ok = false;
    try { ok = document.execCommand('copy'); } catch (err) { ok = false; }
    document.body.removeChild(ta);
    if (active && active.focus) active.focus();
    return ok;
  }

  function copyText(text) {
    if (window.isSecureContext && navigator.clipboard && navigator.clipboard.writeText) {
      return navigator.clipboard.writeText(text).then(
        function () { return true; },
        function () { return copyWithTextarea(text); }
      );
    }
    return Promise.resolve(copyWithTextarea(text));
  }

  // Leave the text selected so the user can copy it by hand.
  function selectForManualCopy(target) {
    if (!target) return;
    if (typeof target.select === 'function') { target.select(); return; }
    var r = document.createRange();
    r.selectNodeContents(target);
    var sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(r);
  }

  function flash(btn, label) {
    if (!btn.hasAttribute('data-copy-label')) btn.setAttribute('data-copy-label', btn.textContent);
    clearTimeout(btn._copyTimer);
    btn.textContent = label;
    btn._copyTimer = setTimeout(function () {
      btn.textContent = btn.getAttribute('data-copy-label');
    }, 1800);
  }

  // Copy buttons:
  //   <button data-copy="#element-id">       copies the element's value/text
  //   <button data-copy-text="literal text">  copies the attribute value
  document.addEventListener('click', function (e) {
    var btn = e.target.closest('[data-copy], [data-copy-text]');
    if (!btn) return;
    e.preventDefault();
    e.stopPropagation(); // never trigger row navigation
    var target = null;
    var text = btn.getAttribute('data-copy-text');
    if (text === null) {
      target = document.querySelector(btn.getAttribute('data-copy'));
      text = target ? (target.value !== undefined ? target.value : target.textContent) : '';
    }
    text = (text || '').trim();
    if (!text) return;
    copyText(text).then(function (ok) {
      if (ok) {
        flash(btn, 'Copied');
      } else {
        selectForManualCopy(target);
        flash(btn, 'Press Ctrl+C');
        if (!target) window.prompt('Copy this URL:', text);
      }
    });
  });

  // Clickable table rows: <tr class="rowlink" data-href="...">. Clicks on
  // links, buttons and form controls keep their own behavior, and a text
  // selection (e.g. selecting a URL) does not navigate.
  document.addEventListener('click', function (e) {
    var row = e.target.closest('tr[data-href]');
    if (!row || e.defaultPrevented || e.button !== 0) return;
    if (e.target.closest('a, button, input, select, textarea, label, form')) return;
    var sel = window.getSelection && window.getSelection();
    if (sel && String(sel).length > 0) return;
    var href = row.getAttribute('data-href');
    if (!href) return;
    if (e.ctrlKey || e.metaKey) { window.open(href, '_blank'); return; }
    window.location.href = href;
  });

  // Remote images (favicons, thumbnails): hide when they fail to load.
  // <img data-hide-broken> hides its closest [data-img-wrap], or itself.
  function hideBroken(img) {
    var box = img.closest('[data-img-wrap]') || img;
    box.hidden = true;
  }
  // error events do not bubble; listen in the capture phase.
  document.addEventListener('error', function (e) {
    var el = e.target;
    if (el && el.tagName === 'IMG' && el.hasAttribute('data-hide-broken')) hideBroken(el);
  }, true);
  // Images that already failed before this deferred script ran.
  var imgs = document.querySelectorAll('img[data-hide-broken]');
  for (var i = 0; i < imgs.length; i++) {
    if (imgs[i].complete && imgs[i].naturalWidth === 0 && imgs[i].getAttribute('src')) hideBroken(imgs[i]);
  }

  // Confirm dialogs on destructive forms: <form data-confirm="message">
  document.addEventListener('submit', function (e) {
    var form = e.target;
    if (form.matches('[data-confirm]') && !window.confirm(form.getAttribute('data-confirm'))) {
      e.preventDefault();
    }
  });
})();
