#!/usr/bin/env node
// Export every live board to PNG (device scale 2), dark + light where the board has a theme.
//   node viewer/export.mjs                 # all boards
//   node viewer/export.mjs HomeMidday Brand  # only these
// Needs Playwright. It looks in $PW_DIR/node_modules, then installs it once into
// <system temp>/erid-viewer-pw (never into this folder). Run build.mjs first.
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import http from 'node:http';
import { execSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '..');
const OUT = path.join(ROOT, 'png');
const SETTLE_MS = 1500;

function loadPlaywright() {
  const dirs = [process.env.PW_DIR, path.join(os.tmpdir(), 'erid-viewer-pw')].filter(Boolean);
  for (const d of dirs) {
    try { return createRequire(path.join(d, 'noop.js'))('playwright'); } catch {}
  }
  const d = dirs[dirs.length - 1];
  console.log('Installing playwright into', d, '(one time)…');
  fs.mkdirSync(d, { recursive: true });
  if (!fs.existsSync(path.join(d, 'package.json'))) fs.writeFileSync(path.join(d, 'package.json'), '{"private":true}');
  execSync('npm i --no-audit --no-fund playwright@latest', { cwd: d, stdio: 'inherit' });
  try { execSync('npx playwright install chromium', { cwd: d, stdio: 'inherit' }); } catch {}
  return createRequire(path.join(d, 'noop.js'))('playwright');
}

// tiny static server (file:// works too, but http is the safe default)
const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json',
  '.woff2': 'font/woff2', '.webp': 'image/webp', '.png': 'image/png', '.jpg': 'image/jpeg', '.svg': 'image/svg+xml' };
function serve() {
  return new Promise((resolve) => {
    const srv = http.createServer((req, res) => {
      const p = decodeURIComponent(new URL(req.url, 'http://x').pathname);
      const f = path.join(ROOT, p);
      if (!f.startsWith(ROOT) || !fs.existsSync(f) || fs.statSync(f).isDirectory()) { res.writeHead(404); res.end(); return; }
      res.writeHead(200, { 'content-type': TYPES[path.extname(f)] || 'application/octet-stream' });
      fs.createReadStream(f).pipe(res);
    });
    srv.listen(0, '127.0.0.1', () => resolve(srv));
  });
}

const boardsFile = path.join(HERE, 'boards.json');
if (!fs.existsSync(boardsFile)) { console.error('Run node viewer/build.mjs first.'); process.exit(1); }
let boards = JSON.parse(fs.readFileSync(boardsFile, 'utf8'));
const only = process.argv.slice(2);
if (only.length) boards = boards.filter((b) => only.includes(b.name) || only.includes(b.file));

const { chromium } = loadPlaywright();
const srv = await serve();
const base = `http://127.0.0.1:${srv.address().port}`;
const browser = await chromium.launch();
let n = 0, problems = [];
try {
  for (const b of boards) {
    const themes = b.themed ? ['dark', 'light'] : ['dark'];
    for (const theme of themes) {
      const ctx = await browser.newContext({ viewport: { width: b.w, height: b.h }, deviceScaleFactor: 2 });
      const page = await ctx.newPage();
      const errs = [];
      page.on('pageerror', (e) => errs.push(String(e)));
      page.on('console', (m) => { if (m.type() === 'warning' || m.type() === 'error') errs.push(m.text()); });
      page.on('requestfailed', (r) => { if (!r.url().startsWith('https://fonts.')) errs.push('failed: ' + r.url()); });
      const url = `${base}/viewer/boards/${b.file}${b.themed ? '?theme=' + theme : ''}`;
      await page.goto(url, { waitUntil: 'load' });
      try { await page.evaluate(() => document.fonts.ready); } catch {}
      await page.waitForTimeout(SETTLE_MS);
      const leftover = await page.evaluate(() => (document.body.innerText.match(/\{\{[^}]*\}\}/g) || []).length);
      if (leftover) errs.push(leftover + ' unrendered {{holes}}');
      const dir = path.join(OUT, b.pageSlug);
      fs.mkdirSync(dir, { recursive: true });
      const file = path.join(dir, `${b.name}-${theme}.png`);
      await page.screenshot({ path: file, clip: { x: 0, y: 0, width: b.w, height: b.h } });
      n++;
      if (errs.length) problems.push(`${b.name} (${theme}): ${errs.slice(0, 3).join(' | ')}`);
      console.log('ok', path.relative(ROOT, file));
      await ctx.close();
    }
  }
} finally {
  await browser.close();
  srv.close();
}
console.log(`\n${n} PNGs written to png/`);
if (problems.length) { console.log('\nWarnings:'); problems.forEach((p) => console.log('  ' + p)); }
