const work = require('./browser.cjs');
work('release/public', async (b, origin) => {
  const page = await b.newPage({
    viewport: { width: 1200, height: 630 },
    deviceScaleFactor: 1,
    reducedMotion: 'reduce',
  });
  await page.goto(origin + '/');
  await page.addStyleTag({
    content:
      '.header nav,.options,.allocation,.catalog,.start,.questions,footer,.bottom{display:none!important}.header{height:102px;border:0}.wrap{width:1090px}.hero{height:500px;padding:0;grid-template-areas:"intro image";grid-template-columns:46% 54%}.intro{align-self:center;position:relative;bottom:27px}.intro h1{font-size:74px}.intro p{font:500 26px Plex;color:#c0c9d5;word-spacing:0;margin-top:27px}.illustration img{width:106%;max-height:488px;transform:translateY(-22px)}.brand{font-size:35px}.brand img{width:42px;height:42px}body{height:630px;overflow:hidden}.header::after{content:"verne.sh";font:500 22px Plex;color:#9aabbd}',
  });
  await page.locator('.intro h1').evaluate((el) => (el.textContent = 'Offline AI library'));
  await page.locator('.intro p').evaluate((el) => (el.textContent = '1 TB, 8 TB and 24 TB'));
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: 'art/cover.png' });
}).catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
