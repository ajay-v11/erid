import { Sky } from './sky.js';
import { Flyers } from './flyers.js';
import { PaperPlanes } from './paperplane.js';
import { skyState } from './astro.js';
import { guessLocation, requestLocation, fetchWeather } from './weather.js';

const $ = (s) => document.querySelector(s);
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;

const sky = new Sky($('#sky'));
const flyers = new Flyers($('#flyers'));
const planes = new PaperPlanes($('#fx'));

// ---- state ----
const app = {
  loc: guessLocation(),
  live: { kind: 'clear', cover: 0.25, temp: null },
  weatherOverride: 'auto',
  timeOverride: null,   // minutes since midnight, or null for real time
  playing: false,
};
const COVER = { clear: 0.12, cloudy: 0.55, overcast: 0.9, rain: 0.95 };

function now() {
  const d = new Date();
  if (app.timeOverride == null) return d;
  d.setHours(0, 0, 0, 0);
  return new Date(d.getTime() + app.timeOverride * 60e3);
}
function weather() {
  const w = app.weatherOverride === 'auto' ? app.live : { kind: app.weatherOverride, cover: COVER[app.weatherOverride], temp: app.live.temp };
  return { ...w, lat: app.loc.lat };
}

async function refreshWeather() {
  try {
    app.live = await fetchWeather(app.loc.lat, app.loc.lon);
  } catch { /* keep last */ }
  renderChip();
}
requestLocation().then((loc) => { if (loc) { app.loc = loc; refreshWeather(); } renderLoc(); });
refreshWeather();
setInterval(refreshWeather, 15 * 60e3);

// ---- tasks (demo data) ----
const TASKS = [
  { title: 'BFS & DFS, 3 problems', short: 'Graphs', meta: 'DSA · Graphs', time: '7:30a', at: 450, c: '#7B6CF6', done: true },
  { title: 'Revise topological sort', short: 'Topo sort', meta: 'DSA · 15 min', time: '4:00p', at: 960, c: '#7B6CF6', done: false },
  { title: 'Push day', short: 'Push day', meta: 'Gym · moved from yesterday', time: '7:15p', at: 1155, c: '#F2643F', done: false },
  { title: 'Read 20 pages', short: 'Read', meta: 'Life', time: '9:30p', at: 1290, c: '#1E9E70', done: false },
];
const WAKE = 6 * 60 + 30, SLEEP = 23 * 60 + 30;   // the waking day the arc spans (settings later)
const tick = '<svg viewBox="0 0 24 24" width="13" height="13" fill="none" stroke="currentColor" stroke-width="2.6" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>';
function renderTasks() {
  const ul = $('#tasks');
  ul.innerHTML = '';
  TASKS.forEach((t) => {
    const li = document.createElement('li');
    li.innerHTML = `<button type="button" class="task ${t.done ? 'done' : ''}" style="--c:${t.c}"><span class="check">${tick}</span><span><span class="task-title"></span><span class="task-meta"></span></span><span class="task-time"></span></button>`;
    li.querySelector('.task-title').textContent = t.title;
    li.querySelector('.task-meta').textContent = t.meta;
    li.querySelector('.task-time').textContent = t.time;
    li.querySelector('button').addEventListener('click', (e) => {
      t.done = !t.done;
      if (t.done && !reduced) {
        const r = e.currentTarget.querySelector('.check').getBoundingClientRect();
        planes.launch(r.left + r.width / 2, r.top + r.height / 2);
      }
      renderTasks();
      arcDirty = true;
    });
    ul.appendChild(li);
  });
  const done = TASKS.filter((t) => t.done).length, left = TASKS.length - done;
  $('#done-count').textContent = `${done} of ${TASKS.length}`;
  $('#subline').textContent = left ? `${left} ${left === 1 ? 'thing' : 'things'} left, no rush.` : 'All done. The rest of the day is yours.';
}
renderTasks();

// ---- header text ----
function renderChip() {
  const w = weather();
  const label = { clear: 'Clear', cloudy: 'Cloudy', overcast: 'Overcast', rain: 'Rain' }[w.kind];
  $('#wx').textContent = (w.temp != null ? `${Math.round(w.temp)}° · ` : '') + label;
}
function renderLoc() {
  $('#loc').textContent = `Location: ${app.loc.lat}, ${app.loc.lon} (${app.loc.source})`;
}
function renderHeader(d, st) {
  $('#date').textContent = d.toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'short' });
  const h = d.getHours();
  $('#greeting').textContent = h < 4 ? 'Still up?' : h < 12 ? 'Good morning' : h < 17 ? 'Good afternoon' : h < 21 ? 'Good evening' : 'Winding down';
  const w = weather();
  const dark = st.day < 0.45 || (w.kind === 'rain' && st.day < 0.8);
  document.body.classList.toggle('dark', dark);
  document.body.classList.toggle('bright', w.kind === 'overcast' && st.day > 0.6);
  $('#t-label').textContent = d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) + ` · sun ${st.alt.toFixed(0)}°`;
}

// ---- today's arc ----
let arcDirty = true;
const fmtMin = (m) => { const h = Math.floor(m / 60) % 24, mm = Math.round(m % 60); const ap = h >= 12 ? 'p' : 'a'; return `${h % 12 || 12}:${String(mm).padStart(2, '0')}${ap}`; };
function arcGeom() {
  const el = $('#arc'), r = el.getBoundingClientRect();
  const W = r.width, H = r.height, x0 = 18, x1 = W - 18, base = H - 34, apex = 24;
  return { r, W, H, pt: (t) => [x0 + t * (x1 - x0), base - (base - apex) * Math.sin(Math.PI * t)] };
}
const tOf = (min) => Math.min(1, Math.max(0, (min - WAKE) / (SLEEP - WAKE)));
const pathFor = (g, a, b) => { let d = ''; const n = 48; for (let i = 0; i <= n; i++) { const [x, y] = g.pt(a + (b - a) * (i / n)); d += (i ? 'L' : 'M') + x.toFixed(1) + ' ' + y.toFixed(1); } return d; };
function updateArc(d, st) {
  const g = arcGeom();
  const mins = d.getHours() * 60 + d.getMinutes() + d.getSeconds() / 60;
  const tn = tOf(mins);
  $('#arc-past').setAttribute('d', pathFor(g, 0, tn));
  $('#arc-future').setAttribute('d', pathFor(g, tn, 1));
  // the sun (or the moon after dark) rides the arc at "now"
  const [px, py] = g.pt(tn);
  const pos = { x: (g.r.left + px) / innerWidth, y: (g.r.top + py) / innerHeight };
  if (st.alt > -3) st.sunScreen = pos; else st.moonScreen = pos;
  if (!arcDirty && arcMinute === Math.floor(mins)) return;
  arcDirty = false; arcMinute = Math.floor(mins);
  const box = $('#arc-marks'); box.innerHTML = '';
  const add = (cls, x, y, html, style = '') => { const e = document.createElement('div'); e.className = cls; e.style.cssText = `left:${x}px;top:${y}px;${style}`; if (html) e.textContent = html; box.appendChild(e); return e; };
  // sunrise / sunset: a small tick on the arc, times in one quiet line underneath
  const sun = [];
  for (const k of ['sunrise', 'sunset']) {
    const tt = st.times[k]; if (!tt || isNaN(tt)) continue;
    const m = tt.getHours() * 60 + tt.getMinutes();
    sun.push(fmtMin(m));
    if (m > WAKE && m < SLEEP) { const [x, y] = g.pt(tOf(m)); add('arc-tick', x, y, ''); }
  }
  if (sun.length === 2) { const e = add('arc-end', 0, 0, `sun ${sun[0]} – ${sun[1]}`); e.style.cssText = 'left:50%;transform:translateX(-50%);bottom:2px;top:auto'; }
  add('arc-end', 10, 0, fmtMin(WAKE)).style.top = 'auto';
  const end = add('arc-end', 0, 0, fmtMin(SLEEP)); end.style.left = 'auto'; end.style.right = '10px'; end.style.top = 'auto';
  const next = TASKS.find((t) => !t.done && t.at >= mins) || TASKS.find((t) => !t.done);
  for (const t of TASKS) {
    const [x, y] = g.pt(tOf(t.at));
    add('arc-dot' + (t.done ? ' done' : ''), x, y, '', `--c:${t.c}`);
    if (t === next) {
      const lbl = add('arc-label glass', Math.min(g.W - 70, Math.max(70, x)), y, `${t.short} · ${t.time}`);
      lbl.style.color = '';
    }
  }
  if (next) { $('#next-label').textContent = 'Up next · ' + next.time; $('.next-title').textContent = next.title; $('#next .muted').textContent = next.meta; }
}
let arcMinute = -1;
window.addEventListener('resize', () => (arcDirty = true));
$('#home').addEventListener('scroll', () => (arcDirty = true), { passive: true });

// ---- loop ----
let last = performance.now(), skyAcc = 0, headerAcc = 1, t = 0;
function frame(ms) {
  const dt = Math.min(0.1, (ms - last) / 1000); last = ms; t += dt;
  if (app.playing) { app.timeOverride = ((app.timeOverride ?? 0) + dt * 40) % 1440; $('#t').value = Math.round(app.timeOverride); }
  const d = now();
  const st = skyState(d, app.loc.lat, app.loc.lon);
  if (app.moonPhase != null) { st.moon.phase = app.moonPhase; st.moon.fraction = (1 - Math.cos(app.moonPhase * Math.PI * 2)) / 2; if (st.moon.alt < 10) { st.moon.alt = 38; st.moon.az = 0.5; } }
  const w = weather();
  updateArc(d, st);
  skyAcc += dt; headerAcc += dt;
  if (skyAcc >= 1 / 30) { sky.update(st, w, t, skyAcc); sky.render(); skyAcc = 0; }   // sky at 30fps
  flyers.update(st, w, dt, t);
  planes.update(dt);
  if (headerAcc > 0.5) { renderHeader(d, st); headerAcc = 0; }
  if (!reduced) raf = requestAnimationFrame(frame);
}
let raf = requestAnimationFrame(frame);
document.addEventListener('visibilitychange', () => {
  if (document.hidden) cancelAnimationFrame(raf);
  else { last = performance.now(); raf = requestAnimationFrame(frame); }
});
if (reduced) setInterval(() => requestAnimationFrame(frame), 60e3);

// ---- debug panel ----
const dbg = $('#debug');
const openDebug = () => { dbg.hidden = false; renderLoc(); };
$('#date').addEventListener('click', () => (dbg.hidden ? openDebug() : (dbg.hidden = true)));
$('#debug-close').addEventListener('click', () => (dbg.hidden = true));
const qs = new URLSearchParams(location.search);
if (qs.has('debug')) openDebug();
if (qs.get('t')) { const [hh, mm] = qs.get('t').split(':').map(Number); app.timeOverride = hh * 60 + (mm || 0); }
if (qs.get('w')) app.weatherOverride = qs.get('w');
if (qs.get('moon')) app.moonPhase = +qs.get('moon');
const tIn = $('#t');
const d0 = new Date(); tIn.value = d0.getHours() * 60 + d0.getMinutes();
tIn.addEventListener('input', () => { app.playing = false; app.timeOverride = +tIn.value; });
$('#t-real').addEventListener('click', () => { app.playing = false; app.timeOverride = null; const d = new Date(); tIn.value = d.getHours() * 60 + d.getMinutes(); });
$('#t-play').addEventListener('click', (e) => { app.playing = !app.playing; if (app.timeOverride == null) app.timeOverride = +tIn.value; e.target.textContent = app.playing ? 'Pause' : 'Play day'; });
$('#w').addEventListener('change', (e) => { app.weatherOverride = e.target.value; renderChip(); });
$('#font').addEventListener('change', (e) => { document.body.dataset.font = e.target.value; localStorage.setItem('font', e.target.value); });
const savedFont = localStorage.getItem('font'); if (savedFont) { document.body.dataset.font = savedFont; $('#font').value = savedFont; }
dbg.addEventListener('click', (e) => {
  const k = e.target.dataset?.spawn;
  if (!k) return;
  if (k === 'jet') flyers.spawnJet();
  if (k === 'birds') flyers.spawnBirds();
  if (k === 'meteor') flyers.spawnMeteor();
  if (k === 'paper') planes.launch(window.innerWidth * 0.3, window.innerHeight * 0.7);
});
