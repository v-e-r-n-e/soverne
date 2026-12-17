'use strict';
// Run on an isolated copy of the release or the canonical origin with Playwright.
const assert = require('node:assert/strict'),
  fs = require('node:fs'),
  path = require('node:path');
module.exports = async function smoke(browser, origin, out) {
  const dir = path.resolve(out);
  fs.mkdirSync(dir, { recursive: true });
  const context = await browser.newContext({
    viewport: { width: 1366, height: 850 },
    acceptDownloads: true,
    reducedMotion: 'reduce',
    serviceWorkers: 'block',
  });
  const p = await context.newPage();
  p.setDefaultTimeout(8500);
  const errors = [];
  p.on('pageerror', (e) => errors.push(e.message));
  p.on('response', (r) => {
    if (r.status() >= 400) errors.push('HTTP ' + r.status() + ' ' + r.url());
  });
  p.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text());
  });
  const save = async (selector, file) => {
    const [d] = await Promise.all([
      p.waitForEvent('download', { timeout: 30000 }),
      p.locator(selector).click(),
    ]);
    await d.saveAs(path.join(dir, file || d.suggestedFilename()));
    assert.equal(await d.failure(), null);
  };
  const shot = (name) => p.screenshot({ path: path.join(dir, name + '.png') });
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin });
  await p.goto(origin + '/');
  await p.evaluate(() => document.fonts.ready);
  assert.equal(await p.locator('#planned').textContent(), '22.30 TB');
  assert.equal(await p.locator('#duration').textContent(), '4d 3h');
  assert.equal(await p.locator('#filters button').count(), 7);
  assert.equal(await p.locator('#filters [data-key=weights] span').textContent(), '9.67 TB');
  assert.equal(await p.locator('#space-left').textContent(), '1.70 TB free on this drive');
  await p.locator('input[value="1"]').check();
  assert.equal(await p.locator('#planned').textContent(), '910 GB');
  await p.locator('input[value="2"]').check();
  assert.equal(await p.locator('#planned').textContent(), '7.51 TB');
  await p.locator('input[value="3"]').check();
  await p.locator('.tweak').click();
  await p.locator('#query').fill('Wiktionary');
  assert.ok((await p.locator('.row').count()) >= 2);
  await p.locator('#query').fill('Qwen3 639');
  assert.equal(await p.locator('.row').count(), 1);
  await p.locator('.expand').first().click();
  await p.locator('.actions button').first().click();
  await p.locator('.file-row').first().waitFor();
  await p.locator('#file-search').fill('.gguf');
  assert.equal(await p.locator('.file-row').count(), 1);
  assert.match(await p.locator('.file-hash').textContent(), /9465e63a/);
  await shot('files');
  await p.locator('#files .close').click();
  await p.locator('.check input').first().uncheck();
  await p.locator('#selected-only').check();
  assert.ok(await p.locator('.no-results').isVisible());
  await p.locator('#clear-search').click();
  await p.locator('#filters [data-key="weights"]').click();
  await p.locator('#toggle-visible').click();
  assert.equal(await p.locator('#planned').textContent(), '12.63 TB');
  await p.locator('#speed').fill('1000');
  assert.ok((await p.locator('#duration').textContent()).includes('1d'));
  await p.locator('#share').click();
  const shared = await p.evaluate(() => navigator.clipboard.readText());
  assert.match(shared, /#size=ultra&omit=/);
  const q = await context.newPage();
  await q.goto(shared);
  assert.equal(
    await q.locator('#planned').textContent(),
    await p.locator('#planned').textContent(),
  );
  await q.close();
  await p.locator('#reset').click();
  await p.locator('#toggle-visible').click();
  assert.equal(await p.locator('#planned').textContent(), '0 B');
  assert.ok(await p.locator('.cta [data-build]').isDisabled());
  await p.locator('#query').fill('pocket manual');
  await p.locator('#toggle-visible').click();
  assert.equal(await p.locator('#planned').textContent(), '4.78 MB');
  await p.locator('#bottom [data-build]').click();
  await p.locator('#os').selectOption('linux-amd64');
  await p.locator('.extras summary').click();
  await save('[data-export="plan"]', 'sovereign-plan.json');
  const plan = JSON.parse(fs.readFileSync(path.join(dir, 'sovereign-plan.json'), 'utf8'));
  assert.deepEqual(plan.groups, ['paperback']);
  await save('[data-export="csv"]', 'plan.csv');
  await save('[data-export="sha"]', 'plan.sha256');
  await shot('advanced');
  await save('#download', 'custom.zip');
  await p.locator('#bundle .close').click();
  await p.locator('#trial').click();
  assert.equal(await p.locator('#bundle-total').textContent(), '843 MB');
  await shot('trial');
  await save('#download', 'trial.zip');
  await p.locator('#post').waitFor();
  await p.locator('#bundle .close').click();
  await p.goto(origin + '/?size=extra-large');
  assert.equal(await p.locator('#planned').textContent(), '7.51 TB');
  await p.goto(origin + '/#trial');
  assert.equal(await p.locator('#bundle-total').textContent(), '843 MB');
  await p.locator('#bundle .close').click();
  await p.goto(origin + '/');
  await p.locator('.cta [data-build]').click();
  assert.equal(await p.locator('#bundle-files').textContent(), '8,736');
  await p.locator('#os').selectOption('darwin-arm64');
  await save('#download', 'ultra-mac.zip');
  await p.locator('#bundle .close').click();
  console.log(
    'Plans, all three presets, search, hashes, multi-select, clipboard, share link and ZIPs passed',
  );
  for (const path1 of ['/', '/guide/', '/sources/', '/downloads/']) {
    await p.goto(origin + path1);
    await p.evaluate(() => document.fonts.ready);
    for (const w of [
      320, 360, 375, 390, 420, 510, 580, 720, 740, 741, 768, 820, 950, 961, 1024, 1100, 1280, 1440,
      1920,
    ]) {
      await p.setViewportSize({ width: w, height: w < 700 ? 830 : 930 });
      const actual = await p.evaluate(() =>
        Math.max(document.body.scrollWidth, document.documentElement.scrollWidth),
      );
      assert.ok(actual <= w, path1 + ' width ' + w + ' actual ' + actual);
      if (path1 === '/') {
        assert.ok(
          await p
            .locator('#intro')
            .evaluate((el) => el.clientHeight < parseFloat(getComputedStyle(el).lineHeight) * 1.1),
          'Heading wraps at ' + w,
        );
        assert.equal(await p.locator('#filter-menu').isVisible(), w <= 960);
      }
      if ([390, 1280].includes(w)) await shot((path1.replaceAll('/', '') || 'home') + w);
    }
  }
  await p.setViewportSize({ width: 375, height: 760 });
  await p.goto(origin + '/#builder');
  await p.locator('#os').selectOption('windows-amd64');
  await shot('modal375');
  assert.equal(await p.locator('#bundle').evaluate((el) => el.scrollWidth <= el.clientWidth), true);
  await p.locator('#bundle .close').click();
  await p.locator('#filter-menu').click();
  await p.locator('#filters [data-key="reference"]').click();
  assert.equal(await p.locator('#filters').isVisible(), false);
  assert.equal(await p.locator('#filter-menu').textContent(), 'Reference');
  await p.locator('#query').fill('Gutenberg');
  await p.locator('.expand').first().click();
  await shot('filter375');
  assert.deepEqual(errors, []);
  console.log('Four pages × 19 widths passed. No page errors');
  await context.close();
};

if (require.main === module) {
  const root = process.argv[2] || 'release/public';
  const tmp = fs.mkdtempSync(path.resolve('browser-test-'));
  require('./browser.cjs')(root, (browser, origin) => module.exports(browser, origin, tmp)).catch(
    (error) => {
      console.error(error);
      process.exitCode = 1;
    },
  );
}
