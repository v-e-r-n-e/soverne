const work = require('./browser.cjs'),
  assert = require('node:assert/strict'),
  path = require('node:path'),
  fs = require('fs'),
  { execFileSync } = require('node:child_process'),
  { pathToFileURL } = require('node:url');
const dir = fs.mkdtempSync(path.resolve('recovery-test-'));
async function test(b, origin) {
  const p = await b.newPage({
    viewport: { width: 1200, height: 800 },
    acceptDownloads: true,
    reducedMotion: 'reduce',
  });
  await p.addInitScript(() => Object.defineProperty(navigator, 'globalPrivacyControl', {value: true}));
  const errors = [];
  p.on('pageerror', (e) => errors.push(String(e)));
  p.on('console', (m) => {
    if (m.type() === 'error') errors.push(m.text().slice(0, 180));
  });
  p.setDefaultTimeout(10000);
  async function save(btn, output) {
    const wait = p.waitForEvent('download', { timeout: 90000 });
    await p.locator(btn).click();
    const dl = await wait;
    await dl.saveAs(path.join(dir, output));
  }
  await p.goto(origin + '/downloads/#recovery');
  await save('#save-kit', 'kit.zip');
  await p.screenshot({ path: path.join(dir, 'kit.png') });
  const zip = path.join(dir, 'kit.zip');
  console.log('ZIP bytes', fs.statSync(zip).size);
  execFileSync('unzip', ['-tq', zip]);
  execFileSync('unzip', ['-nq', zip, '-d', dir + '/kit']);
  execFileSync('sha256sum', ['-c', 'SHA256SUMS.txt'], { cwd: dir + '/kit/release' });
  const base = pathToFileURL(dir + '/kit/').href;
  const network = [];
  await p.route('**/*', (route) => {
    let u = route.request().url();
    if (/^https?:/.test(u)) {
      network.push(new URL(u).hostname);
      return route.abort();
    }
    return route.continue();
  });
  await p.context().setOffline(true);
  for (const f of ['guide.html', 'sources.html', 'downloads.html', 'setups.html', 'START.html']) {
    await p.goto(base + f);
    assert.equal(await p.locator('script[src*="analytics"],iframe').count(), 0);
    await p.evaluate(() => document.fonts.ready);
    assert.ok((await p.locator('h1').innerText()).length > 3);
  }
  const localSetup = 'setups.html#document-original-0';
  await p.goto(base + localSetup);
  assert.ok(await p.locator('#document-original-0').evaluate(e=>e.open));
  assert.match(await p.locator('#document-original-0').textContent(),/PaddleOCR/);
  await p.goto(base+'START.html');
  assert.equal(await p.locator('#planned').textContent(), '23.49 TB');
  await p.locator('input[value="1"]').check();
  assert.equal(await p.locator('#planned').textContent(), '915 GB');
  await p.locator('.cta [data-build]').click();
  await save('#download', 'local-plan.json');
  await p.locator('#bundle .close').click();
  const local = JSON.parse(fs.readFileSync(dir + '/local-plan.json'));
  assert.deepEqual(local, JSON.parse(fs.readFileSync(dir + '/kit/release/large-plan.json')));
  await p.locator('.expand').first().click();
  await p.locator('.actions button').first().click();
  await p.locator('.file-row').first().waitFor();
  assert.equal(await p.locator('.file-row .report').count(), 0);
  await p.locator('#files .close').click();
  for (const id of ['linux', 'android', 'windows'])
    await p.locator('input[name=target][value="' + id + '"]').uncheck();
  await p.locator('.cta [data-build]').click();
  await p.locator('#os').selectOption('darwin-arm64');
  assert.equal(await p.locator('#flavor').count(),0);
  assert.match(await p.locator('#os-tip a').getAttribute('href'), /soverne-darwin-arm64/);
  await save('#download', 'mac.json');
  await save('#save-links','mac-links.txt');
  const raw = fs.readFileSync(dir+'/mac-links.txt','utf8').trimEnd().split('\n');
  assert.ok(raw.length>0 && raw.every(u=>u.startsWith('https://')));
  await save('[data-export="meta4"]','mac.meta4');
  assert.ok(fs.readFileSync(dir+'/mac.meta4','utf8').includes('urn:ietf:params:xml:ns:metalink'));
  const mac = JSON.parse(fs.readFileSync(dir + '/mac.json'));
  assert.deepEqual(mac.systems, ['macos']);
  assert.ok(mac.groups.includes('mlx-first') && !mac.groups.includes('flare-rtx'));
  console.log(
    'Offline picker',
    local.groups.length,
    'collections. Network requests',
    network.length,
    'errors',
    errors.length,
  );
  assert.deepEqual(network, []);
  assert.deepEqual(errors, []);
}
work(process.argv[2] || 'release/public', test).catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
