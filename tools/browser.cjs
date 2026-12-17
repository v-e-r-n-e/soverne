const { chromium } = require('playwright-core');
const http = require('http'),
  fs = require('fs'),
  path = require('path');
const types = {
  '.html': 'text/html; charset=utf-8',
  '.txt': 'text/plain',
  '.css': 'text/css',
  '.js': 'text/javascript',
  '.webp': 'image/webp',
  '.png': 'image/png',
  '.woff2': 'font/woff2',
  '.json': 'application/json',
  '.svg': 'image/svg+xml',
  '.zip': 'application/zip',
};
async function work(root, cb) {
  const dir = path.resolve(root);
  let server, origin;
  if (root.startsWith('https:')) origin = root;
  else {
    if (
      path.basename(dir) !== 'public' ||
      !fs.existsSync(path.join(dir, 'releases')) ||
      !fs.existsSync(path.join(dir, 'mark.svg'))
    )
      throw new Error('Choose the built public directory');
    server = http.createServer((req, res) => {
      let file = path.resolve(dir, '.' + new URL(req.url, 'http://127.0.0.1').pathname);
      if (!(file === dir || file.startsWith(dir + path.sep))) return res.writeHead(403).end();
      if (fs.existsSync(file) && fs.statSync(file).isDirectory())
        file = path.join(file, 'index.html');
      if (!fs.existsSync(file) || !fs.realpathSync(file).startsWith(dir + path.sep))
        return res.writeHead(404).end();
      res.setHeader('Content-Type', types[path.extname(file)] || 'application/octet-stream');
      fs.createReadStream(file).pipe(res);
    });
    await new Promise((r) => server.listen(0, '127.0.0.1', r));
    origin = 'http://127.0.0.1:' + server.address().port;
  }
  let b;
  try {
    b = await chromium.launch({
      headless: true,
      executablePath: process.env.CHROME_BIN || '/usr/bin/google-chrome',
      args: [
        '--disable-background-networking',
        '--disable-sync',
        '--disable-gpu',
        '--no-first-run',
        '--disable-component-update',
      ],
    });
    await cb(b, origin);
  } finally {
    if (b) await b.close();
    if (server) server.close();
  }
}
module.exports = work;
