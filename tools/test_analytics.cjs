'use strict';
// Exercise both production origins with local files. Never load a real tag or send events.
const work = require('./browser.cjs');
const assert = require('node:assert/strict');
const main = 'https://so.verne.sh', alias = 'https://sovereign.verne.sh';
const fork = 'https://library.example';
const tag = 'https://www.googletagmanager.com/gtm.js?id=GTM-54H7GL7L';
const probe = 'private-analytics-test';

async function test(browser, local) {
  const unknown = [], errors = [];
  async function open(url, optOut) {
    const page = await browser.newPage({ serviceWorkers: 'block', reducedMotion: 'reduce' });
    page.setDefaultTimeout(10000);
    page.on('pageerror', e => errors.push(e.message));
    const calls = [];
    await page.route('**/*', async route => {
      const request = route.request(), u = new URL(request.url());
      if ([main, alias, fork].includes(u.origin)) {
        const response = await route.fetch({url: local + u.pathname + u.search});
        return route.fulfill({response, headers: {...response.headers(), 'Referrer-Policy':'no-referrer'}});
      }
      if (request.url() === tag) {
        calls.push([request.frame().url(), request.headers().referer]);
        return route.fulfill({contentType: 'text/javascript', body: ''});
      }
      unknown.push(u.origin + u.pathname);
      return route.abort();
    });
    if (optOut) await page.addInitScript(optOut);
    await page.goto(url, {referer: 'https://t.co/' + probe + '?token=secret'});
    await page.waitForLoadState('networkidle');
    return {page, calls};
  }

  for (const [url, optOut] of [
    [main + '/', () => Object.defineProperty(navigator, 'globalPrivacyControl', {value:true})],
    [main + '/', () => Object.defineProperty(navigator, 'doNotTrack', {value:'1'})],
    [alias + '/', () => { window['ga-disable-G-04E7744V9D'] = true; }],
    [main + '/?q=' + probe], [main + '/analytics/'], [alias + '/404.html'], [fork + '/'],
  ]) {
    const {page, calls} = await open(url, optOut);
    assert.equal(await page.locator('iframe').count(), 0);
    assert.deepEqual(calls, []);
    await page.unrouteAll({behavior:'wait'});
    await page.close();
  }

  for (const [site, other, path] of [[main, alias, '/'], [alias, main, '/guide/']]) {
    const {page, calls} = await open(site + path + '?utm_source=' + probe + '#size=large&note=' + probe);
    const child = other + '/analytics/';
    await page.waitForSelector('iframe[title="Site analytics"]', {state: 'attached'});
    const frame = page.frame({url: child});
    assert.ok(frame);
    await frame.waitForFunction(src => [...document.scripts].some(s => s.src === src), tag);
    assert.equal(await page.evaluate(() => typeof window.dataLayer), 'undefined');
    assert.ok(await frame.evaluate(() => {
      try { void parent.document; return false; } catch (e) { return e.name === 'SecurityError'; }
    }));
    const config = await frame.evaluate(() => window.dataLayer.find(row => row[0] === 'set')[1]);
    assert.deepEqual(config, {
      page_location: site + path, page_title: await page.title(), page_referrer: 'https://t.co/',
      allow_google_signals: false, allow_ad_personalization_signals: false,
    });
    assert.equal(await frame.evaluate(() => document.referrer), '');
    if (path === '/') {
      await page.evaluate(marker => {
        const w = document.querySelector('iframe').contentWindow;
        w.postMessage(marker, '*');
        w.postMessage({path: '/guide/', referrer: marker}, '*');
      }, probe);
      await page.locator('#query').fill(probe);
      await page.locator('.cta [data-build]').click();
      await page.locator('#review-search').fill(probe);
      await page.locator('#share-review').click();
      await page.locator('#plan-link').waitFor();
      const [file] = await Promise.all([
        page.waitForEvent('download'), page.locator('#save-links').click(),
      ]);
      await file.delete();
      await frame.waitForFunction(() => window.dataLayer.some(row => row[1] === 'soverne_export_click'));
      const events = await frame.evaluate(() =>
        window.dataLayer.filter(row => row[0] === 'event').map(row => Array.from(row)));
      assert.deepEqual(events, [
        ['event', 'soverne_review', {send_to:'G-04E7744V9D'}],
        ['event', 'soverne_export_click', {send_to:'G-04E7744V9D'}],
      ]);
    }
    assert.ok(!(await frame.evaluate(() => JSON.stringify(window.dataLayer))).includes(probe));
    assert.deepEqual(calls, [[child, undefined]]);
    await page.unrouteAll({behavior:'wait'});
    await page.close();
  }
  assert.deepEqual(unknown, []);
  assert.deepEqual(errors, []);
  console.log('Analytics isolation, opt-outs, clean URLs and event allowlist passed with no external requests.');
}
work('release/public', test).catch(e => {
  console.error(e);
  process.exitCode = 1;
});
