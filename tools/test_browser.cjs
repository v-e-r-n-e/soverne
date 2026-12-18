'use strict';
// Run on an isolated copy of the release or the canonical origin with Playwright.
const { createHash } = require('node:crypto');
const { execFileSync } = require('node:child_process');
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
  const config = JSON.parse(await p.locator('#config').textContent());
  function verifyBundle(name, platform, chosen, flavor = 'compact', systems) {
    const target = config.release[flavor].find((b) => b.id === platform);
    const zip = path.join(dir, name);
    const extract = (entry) =>
      execFileSync('unzip', ['-p', zip, entry], { maxBuffer: 32 * 1024 * 1024 });
    execFileSync('unzip', ['-tq', zip]);
    const names = execFileSync('unzip', ['-Z1', zip], { encoding: 'utf8' }).trim().split('\n');
    assert.equal(names.length, new Set(names).size);
    const exe = extract(platform.startsWith('windows') ? 'sovereign.exe' : 'sovereign');
    assert.equal(createHash('sha256').update(exe).digest('hex'), target.digest);
    const inside = JSON.parse(extract('sovereign-plan.json'));
    assert.deepEqual(inside, {
      format: 1,
      catalog: config.sha256,
      groups: chosen,
      ...(systems ? { systems } : {}),
    });
  }
  async function showBottomBar() {
    // A short search can leave the main button visible in a tall viewport.
    await p
      .locator('#collections')
      .evaluate((el) => el.scrollIntoView({ block: 'start', behavior: 'instant' }));
    await p.locator('#bottom').waitFor({ state: 'visible' });
  }
  assert.ok(await p.locator('#bottom').isHidden());
  assert.equal(await p.locator('#planned').textContent(), '23.49 TB');
  assert.equal(await p.locator('#duration').textContent(), '4d 8h');
  assert.equal(await p.locator('#reset').innerText(), 'Reset');
  assert.equal(await p.locator('.space-track,#usage').count(), 0);
  for (const id of ['os', 'flavor', 'hardware']) {
    const inset = await p.locator('#' + id).evaluate((e) => parseFloat(getComputedStyle(e).paddingRight));
    assert.ok(inset >= 38);
  }
  const setup = await p.locator('#compat-list').textContent();
  for (const text of ['OLMicro', 'PaddlePaddle 3.3.1', 'Qwen4-35B-A3B', 'Hy4-flash', 'amazon-fmr-ergo', 'Mistral-Large-4']) {
    assert.ok(setup.includes(text), text);
  }
  assert.doesNotMatch(setup, /needs a separate environment|preservation only/i);
  assert.equal(await p.locator('#filters button').count(), 7);
  assert.equal(await p.locator('#filters [data-key=weights] span').textContent(), '9.69 TB');
  assert.equal(await p.locator('#space-left').textContent(), '513 GB free on this drive');
  await p.locator('input[value="1"]').check();
  assert.equal(await p.locator('#planned').textContent(), '915 GB');
  await p.locator('input[value="2"]').check();
  assert.equal(await p.locator('#planned').textContent(), '7.65 TB');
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
  const issueUrl = new URL(await p.locator('.file-row .report').getAttribute('href'));
  assert.equal(
    issueUrl.origin + issueUrl.pathname,
    'https://github.com/v-e-r-n-e/sovereign/issues/new',
  );
  assert.deepEqual([...issueUrl.searchParams.keys()], ['template', 'version', 'collection']);
  assert.equal(issueUrl.searchParams.get('template'), 'broken-file.yml');
  assert.equal(
    issueUrl.searchParams.get('collection'),
    await p.locator('.file-top strong').textContent(),
  );
  assert.match(issueUrl.searchParams.get('version'), /^1[.]1[.]0 [(]2026[.]12[.]1[)]$/);
  assert.equal(await p.locator('#contribute a').count(), 2);
  await shot('files');
  await p.locator('#files .close').click();
  await p.locator('.check input').first().uncheck();
  await p.locator('#selected-only').check();
  assert.ok(await p.locator('.no-results').isVisible());
  await p.locator('#clear-search').click();
  await p.locator('#filters [data-key="weights"]').click();
  await p.locator('#toggle-visible').click();
  assert.equal(await p.locator('#planned').textContent(), '13.80 TB');
  await p.locator('#speed').fill('1000');
  assert.ok((await p.locator('#duration').textContent()).includes('1d'));
  await showBottomBar();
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
  await p.locator('#query').fill('Python pocket manual');
  await p.locator('#toggle-visible').click();
  assert.equal(await p.locator('#planned').textContent(), '4.78 MB');
  await showBottomBar();
  await p.locator('#bottom [data-build]').click();
  await p.locator('#os').selectOption('linux-amd64');
  await p.locator('.extras summary').click();
  await save('[data-export="plan"]', 'sovereign-plan.json');
  const plan = JSON.parse(fs.readFileSync(path.join(dir, 'sovereign-plan.json'), 'utf8'));
  assert.deepEqual(plan.groups, ['paperback']);
  await save('[data-export="csv"]', 'plan.csv');
  await save('[data-export="sha"]', 'plan.sha256');
  await shot('advanced');
  // A bad upstream response must fail closed without saving an archive.
  let unexpected = false;
  const watchDownload = () => {
    unexpected = true;
  };
  p.on('download', watchDownload);
  const linuxURL = new URL(config.release.compact.find((b) => b.id === 'linux-amd64').url, origin)
    .href;
  await p.route(linuxURL, (route) => route.fulfill({ body: 'deliberately incorrect fixture' }), {
    times: 1,
  });
  await p.locator('#download').click();
  await p.getByText('Checksum mismatch.', { exact: false }).waitFor();
  assert.ok(await p.locator('#download').isEnabled());
  p.off('download', watchDownload);
  assert.equal(unexpected, false);
  await save('#download', 'custom.zip');
  verifyBundle('custom.zip', 'linux-amd64', plan.groups);
  assert.match(fs.readFileSync(path.join(dir, 'plan.csv'), 'utf8'), /paperback\/devdocs_en_python/);
  assert.match(
    fs.readFileSync(path.join(dir, 'plan.sha256'), 'utf8'),
    /^[a-f0-9]{64}  paperback\//,
  );
  await p.locator('#bundle .close').click();
  await p.locator('#trial').click();
  assert.equal(await p.locator('#bundle-total').textContent(), '843 MB');
  await shot('trial');
  const trialIds = config.groups.filter((g) => g.trial).map((g) => g.id);
  assert.equal(config.release.binaries.length, 6);
  for (const binary of config.release.binaries) {
    await p.locator('#os').selectOption(binary.id);
    const name = binary.id === 'linux-amd64' ? 'trial.zip' : 'trial-' + binary.id + '.zip';
    await save('#download', name);
    verifyBundle(name, binary.id, trialIds, 'binaries');
  }
  assert.equal(config.release.compact.length, 6);
  await p.locator('#flavor').selectOption('compact');
  for (const binary of config.release.compact) {
    await p.locator('#os').selectOption(binary.id);
    const name = 'compact-' + binary.id + '.zip';
    await save('#download', name);
    verifyBundle(name, binary.id, trialIds);
  }
  await p.locator('#post').waitFor();
  await p.locator('#bundle .close').click();
  await p.goto(origin + '/?size=extra-large');
  assert.equal(await p.locator('#planned').textContent(), '7.65 TB');
  await p.goto(origin + '/#trial');
  assert.equal(await p.locator('#bundle-total').textContent(), '843 MB');
  await p.locator('#bundle .close').click();
  await p.goto(origin + '/');
  await p.locator('.cta [data-build]').click();
  assert.equal(await p.locator('#bundle-files').textContent(), '10,669');
  await p.locator('#os').selectOption('darwin-arm64');
  await save('#download', 'ultra-mac.zip');
  verifyBundle(
    'ultra-mac.zip',
    'darwin-arm64',
    config.groups.map((g) => g.id),
  );
  console.log(
    'Twelve platform ZIPs, program digests, embedded plans and checksum rejection passed',
  );
  await p.locator('#bundle .close').click();
  console.log(
    'Plans, all three presets, search, hashes, multi-select, clipboard, share link and ZIPs passed',
  );
  // Compute using the actual files independently from the picker’s OS subtotals.
  const catalog = await p.evaluate(async (url) => await (await fetch(url)).json(), config.manifest);
  const targets = ['linux', 'macos', 'windows', 'android'];
  const files = catalog.groups.flatMap((g) => g.files);
  const targetFiles = (os) =>
    files.filter((f) => f.tags.includes('os:all') || os.some((k) => f.tags.includes('os:' + k)));
  const system = (id) => p.locator('input[name=target][value="' + id + '"]');
  for (let mask = 1; mask < 16; mask++) {
    const os = targets.filter((_, i) => mask & (1 << i));
    for (const name of os) await system(name).check();
    for (const name of targets.filter((name) => !os.includes(name))) await system(name).uncheck();
    const selected = targetFiles(os);
    const size = selected.reduce((n, f) => n + f.size, 0);
    assert.equal(await p.innerText('#planned'), (size / 1e12).toFixed(2) + ' TB');
    await p.locator('.cta [data-build]').click();
    assert.equal(await p.innerText('#bundle-files'), selected.length.toLocaleString('en-US'));
    await p.locator('#bundle .close').click();
  }
  await p.locator('input[value="1"]').check();
  for (const id of ['windows', 'android', 'macos']) await system(id).uncheck();
  await system('linux').click();
  assert.ok(await system('linux').isChecked());
  assert.equal(await p.innerText('[data-trial]'), '757 MB');
  await p.locator('#hardware').selectOption('blackwell');
  assert.ok((await p.locator('.row').count()) >= 3);
  await p.locator('#query').fill('engine:flare gb10 inkling');
  assert.equal(await p.locator('.row').count(), 1);
  await p.locator('.expand').first().click();
  assert.match(await p.innerText('.serving-note'), /DGX Spark GB10/);
  const hardwareReport = new URL(await p.locator('.serving-note a').getAttribute('href'));
  assert.equal(
    hardwareReport.origin + hardwareReport.pathname,
    'https://github.com/v-e-r-n-e/sovereign/issues/new',
  );
  assert.deepEqual([...hardwareReport.searchParams.keys()], ['template', 'version', 'collection']);
  assert.equal(hardwareReport.searchParams.get('template'), 'hardware.yml');
  assert.match(hardwareReport.searchParams.get('collection'), /^flare-spark/);
  await shot('serving');
  await p.locator('#hardware').selectOption('');
  await p.locator('#query').fill('serve-python engine:vllm');
  assert.equal(await p.locator('.row').count(), 1);
  await p.locator('.check input').uncheck();
  await p.locator('#compat-summary').click();
  assert.match(await p.innerText('#compat-summary'), /missing software/);
  await p.locator('#add-tools').click();
  assert.ok(await p.locator('.check input').isChecked());
  await p.locator('#compat-summary').click();
  await p.locator('.expand').click();
  await p.locator('.actions button').click();
  await p.locator('.file-row').first().waitFor();
  await p.locator('#file-search').fill('vllm-linux-x64 kind:wheel');
  assert.ok((await p.locator('.file-row').count()) >= 20);
  await p.locator('#file-search').fill('mlx-macos-arm64');
  assert.equal(await p.locator('.file-row').count(), 0);
  await p.locator('#files .close').click();
  await showBottomBar();
  await p.locator('#share').click();
  const linuxLink = await p.evaluate(() => navigator.clipboard.readText());
  assert.match(linuxLink, /systems=linux/);
  await p.goto(linuxLink);
  await p.waitForFunction(
    () => document.querySelectorAll('input[name=target]:checked').length === 1,
  );
  const large = catalog.groups.filter((g) => g.tier === 1);
  const linuxFiles = large
    .flatMap((g) => g.files)
    .filter((f) => f.tags.some((t) => ['os:all', 'os:linux'].includes(t)));
  const linuxIds = [...new Set(linuxFiles.map((f) => f.path.split('/')[0]))];
  await p.locator('.cta [data-build]').click();
  assert.equal(await p.innerText('#bundle-files'), linuxFiles.length.toLocaleString('en-US'));
  await p.locator('#os').selectOption('windows-amd64');
  await save('#download', 'linux-via-windows.zip');
  verifyBundle('linux-via-windows.zip', 'windows-amd64', linuxIds, 'compact', ['linux']);
  if (!(await p.locator('.extras').evaluate((node) => node.open)))
    await p.locator('.extras summary').click();
  await save('[data-export=plan]', 'linux-plan.json');
  await save('[data-export=csv]', 'linux.csv');
  await save('[data-export=sha]', 'linux.sha256');
  const hashes = fs.readFileSync(path.join(dir, 'linux.sha256'), 'utf8');
  assert.equal(hashes, linuxFiles.map((f) => f.sha256 + '  ' + f.path + '\n').join(''));
  const csv = fs.readFileSync(path.join(dir, 'linux.csv'), 'utf8');
  assert.match(csv, /rights,tags,environments/);
  assert.ok(!csv.includes('mlx-macos-arm64'));
  assert.ok(csv.includes('vllm-linux-x64'));
  assert.equal(csv.trim().split('\n').length, linuxFiles.length + 1);
  await p.locator('#bundle .close').click();
  await p.locator('#reset').click();
  assert.equal(await p.locator('input[name=target]:checked').count(), 4);
  console.log(
    'All 15 OS combinations, hardware, companion selection, tags, shared plans and file exports passed',
  );
  await p.goto(origin + '/');
  await p.evaluate(() => document.fonts.ready);
  for (const [width, height] of [[320, 568], [375, 667], [390, 844]]) {
    await p.setViewportSize({ width, height });
    const controls = await p.locator('.cta').boundingBox();
    assert.ok(controls.y + controls.height <= height, 'Download controls clipped at ' + width);
  }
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
        const lines = await p
          .locator('#intro')
          .evaluate((el) => Math.round(el.clientHeight / parseFloat(getComputedStyle(el).lineHeight)));
        assert.equal(lines, 2, 'Hero heading should span two lines at ' + w);
        assert.equal(await p.locator('#filter-menu').isVisible(), w <= 960);
      }
      if (w === 375 && ['/guide/', '/sources/'].includes(path1)) {
        const table = p.locator('.table-scroll');
        assert.ok(await table.getAttribute('aria-label'));
        assert.equal(await table.evaluate((el) => el.tabIndex), 0);
        await table.focus();
        await p.keyboard.press('ArrowRight');
        await p.waitForFunction(() => document.querySelector('.table-scroll').scrollLeft > 0);
        await table.evaluate((el) => (el.scrollLeft = 0));
        await p.evaluate(() => window.scrollTo(0, 0));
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
  await p.locator('#filter-menu').focus();
  await p.keyboard.press('Enter');
  await p.keyboard.press('Tab');
  await p.keyboard.press('Escape');
  assert.equal(await p.locator('#filters').isVisible(), false);
  assert.ok(
    await p.locator('#filter-menu').evaluate((button) => document.activeElement === button),
  );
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
