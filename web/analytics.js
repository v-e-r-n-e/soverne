'use strict';
// Keep the Google container away from the picker, its URLs, and its downloads.
// Only the two public origins participate. Each uses the other for the empty frame.
(() => {
  const primary = 'https://so.verne.sh';
  const alias = 'https://sovereign.verne.sh';
  const other = location.origin === primary ? alias : location.origin === alias ? primary : '';
  const stream = 'G-04E7744V9D';
  if (!other || navigator.globalPrivacyControl || navigator.doNotTrack === '1' ||
      window.doNotTrack === '1' || window['ga-disable-' + stream]) return;

  const pages = {
    '/': 'Soverne — Offline AI library · Verne',
    '/guide/': 'Field guide · Soverne',
    '/sources/': 'Sources and method · Soverne',
    '/downloads/': 'Downloads · Soverne',
    '/setups/': 'Model setups · Soverne',
  };
  const actions = ['soverne_review', 'soverne_export_click'];
  const framePath = '/analytics/';

  function referringSite(value) {
    if (!value || typeof value !== 'string') return '';
    try {
      const url = new URL(value);
      if (url.protocol === 'https:' && !url.port &&
          /^[a-z0-9.-]+\.[a-z]{2,}$/.test(url.hostname) &&
          !/\.(local|internal|localhost|lan)$/.test(url.hostname)) return url.origin + '/';
    } catch {}
    return '';
  }

  if (location.pathname === framePath) {
    if (window.parent === window || location.search || location.hash) return;
    let configured = false;
    const layer = window.dataLayer = [];
    function gtag() { layer.push(arguments); }
    window.gtag = gtag;

    window.addEventListener('message', ({ origin, source, data }) => {
      if (source !== window.parent || origin !== other) return;
      if (configured) {
        if (actions.includes(data)) gtag('event', data, { send_to: stream });
        return;
      }
      if (typeof data?.path !== 'string' || !Object.hasOwn(pages, data.path)) return;
      configured = true;

      // Match Verne's consent defaults. The published container sends the page view.
      gtag('consent', 'default', {
        ad_storage: 'denied', ad_user_data: 'denied', ad_personalization: 'denied',
      });
      gtag('consent', 'default', {
        analytics_storage: 'denied',
        region: ['AT', 'BE', 'BG', 'CH', 'CY', 'CZ', 'DE', 'DK', 'EE', 'ES', 'FI',
                 'FR', 'GB', 'GR', 'HR', 'HU', 'IE', 'IS', 'IT', 'LI', 'LT', 'LU',
                 'LV', 'MT', 'NL', 'NO', 'PL', 'PT', 'RO', 'SE', 'SI', 'SK'],
      });
      gtag('set', {
        page_location: origin + data.path,
        page_title: pages[data.path],
        page_referrer: referringSite(data.referrer),
        allow_google_signals: false,
        allow_ad_personalization_signals: false,
      });
      gtag('js', new Date());
      const tag = document.createElement('script');
      tag.async = true;
      tag.referrerPolicy = 'no-referrer';
      tag.src = 'https://www.googletagmanager.com/gtm.js?id=GTM-54H7GL7L';
      document.head.appendChild(tag);
    });
    window.parent.postMessage('soverne_ready', other);
    return;
  }

  const path = location.pathname;
  if (window.top !== window || !Object.hasOwn(pages, path)) return;
  for (const key of new URLSearchParams(location.search).keys()) {
    if (/^(q|s|search|query|keyword)$/i.test(key)) return;
  }

  const frame = document.createElement('iframe');
  // A zero-height viewport can trigger Google's automatic 90% scroll event.
  frame.inert = true;
  frame.setAttribute('aria-hidden', 'true');
  frame.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;border:0;visibility:hidden;pointer-events:none';
  frame.tabIndex = -1;
  frame.title = 'Site analytics';
  frame.referrerPolicy = 'no-referrer';
  frame.sandbox = 'allow-scripts allow-same-origin';
  frame.src = other + framePath;
  let ready = false;
  const pending = [];
  function send(action) {
    if (ready) frame.contentWindow?.postMessage(action, other);
    else if (pending.length < 10) pending.push(action);
  }
  function start({ origin, source, data }) {
    if (origin !== other || source !== frame.contentWindow || data !== 'soverne_ready') return;
    window.removeEventListener('message', start);
    ready = true;
    source.postMessage({ path, referrer: referringSite(document.referrer) }, other);
    pending.splice(0).forEach(send);
  }
  window.addEventListener('message', start);

  const list = document.getElementById('bundle');
  if (list) {
    const observer = new MutationObserver(() => {
      if (list.open) send('soverne_review');
    });
    observer.observe(list, { attributes: true, attributeFilter: ['open'] });
    if (list.open) send('soverne_review');
  }
  document.addEventListener('click', event => {
    if (!event.isTrusted || !(event.target instanceof Element)) return;
    const button = event.target.closest('button[data-export], button#download, button#save-kit');
    if (!button || button.disabled) return;
    if (button.id === 'download' && !document.getElementById('os')?.value) return;
    send('soverne_export_click');
  }, true);
  document.body.appendChild(frame);
})();
