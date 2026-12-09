#!/usr/bin/env node
// Build the offline viewer: node viewer/build.mjs
// Reads ../MANIFEST.tsv + ../boards/canvas.json, writes viewer/boards/*.html,
// viewer/boards.json and ../index.html. Never touches ../boards/. No deps.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '..');
const SRC = path.join(ROOT, 'boards');
const OUT = path.join(HERE, 'boards');
const ASSETS = path.join(ROOT, 'assets');

const canvas = JSON.parse(fs.readFileSync(path.join(SRC, 'canvas.json'), 'utf8'));
const cboards = canvas.boards || {};

// blob id -> file name
const assetByID = {};
for (const f of fs.readdirSync(ASSETS)) {
  const m = /^([a-f0-9]+)\.(\w+)$/.exec(f);
  if (m) assetByID[m[1]] = f;
}

// MANIFEST order
const rows = fs.readFileSync(path.join(ROOT, 'MANIFEST.tsv'), 'utf8')
  .split(/\r?\n/).slice(1).filter((l) => l.trim())
  .map((l) => { const [page, title, file] = l.split('\t'); return { page, title, file }; });

const slug = (s) => s.toLowerCase().replace(/&/g, 'and').replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');

fs.mkdirSync(OUT, { recursive: true });
// clear old generated boards so removed ones disappear
for (const f of fs.readdirSync(OUT)) if (f.endsWith('.html')) fs.unlinkSync(path.join(OUT, f));

const missing = new Set();
const list = [];
for (const r of rows) {
  const srcPath = path.join(SRC, r.file);
  if (!fs.existsSync(srcPath)) { console.warn('skip (missing file):', r.file); continue; }
  const meta = cboards[r.file] || {};
  if (meta.page === 'archive') { console.warn('skip (archived):', r.file); continue; }
  let html = fs.readFileSync(srcPath, 'utf8');

  // runtime swap
  html = html.replace(/<script\s+src=["']\.?\/?support\.js["']\s*>\s*<\/script>/i, '<script src="../runtime.js"></script>');
  if (!html.includes('../runtime.js')) html = html.replace(/<\/head>/i, '<script src="../runtime.js"></script>\n</head>');

  // blobs -> local assets
  html = html.replace(/\/_blob\/([a-f0-9]+)/g, (m, id) => {
    const f = assetByID[id];
    if (!f) { missing.add(id); return m; }
    return '../../assets/' + f;
  });

  // keep the board markup inert until the runtime renders it (no raw {{holes}}, no stray requests)
  html = html.replace(/<x-dc(\s[^>]*)?>/i, (m) => m + '<template>').replace(/<\/x-dc>/i, '</template></x-dc>');

  const outName = r.file.replace(/\.dc\.html$/, '.html');
  fs.writeFileSync(path.join(OUT, outName), html);

  const props = /data-props='([^']*)'/.exec(html);
  let themed = false;
  try { themed = !!(props && JSON.parse(props[1]).theme); } catch {}
  const pv = props ? (() => { try { return JSON.parse(props[1]).$preview || {}; } catch { return {}; } })() : {};
  list.push({
    page: r.page, pageSlug: slug(r.page), title: r.title || meta.title || outName,
    file: outName, name: outName.replace(/\.html$/, ''),
    w: meta.w || pv.width || 390, h: meta.h || pv.height || 844, themed,
  });
}
if (missing.size) console.warn('missing assets for blobs:', [...missing].join(', '));

fs.writeFileSync(path.join(HERE, 'boards.json'), JSON.stringify(list, null, 1));

// ---------- index.html ----------
const tpl = fs.readFileSync(path.join(HERE, 'index.template.html'), 'utf8');
const index = tpl.replace('/*__BOARDS__*/[]', JSON.stringify(list).replace(/</g, '\\u003c'));
fs.writeFileSync(path.join(ROOT, 'index.html'), index);

console.log(`built ${list.length} boards -> viewer/boards/, index.html`);
