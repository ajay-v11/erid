// Things that fly, drawn on a 2D canvas above the sky and below the UI. Painted sprites
// (generated in the app's gouache style) plus code for contrails, lights and particles.
const rand = (a, b) => a + Math.random() * (b - a);
const TAU = Math.PI * 2;

function img(src) { const i = new Image(); i.src = src; return i; }
const SPR = {
  jet: img('/sky/sprites/jet.webp'),        // seen from below, nose to the right
  birds: img('/sky/sprites/birds.webp'),    // 4 frames: up, level, down, level; facing right
  balloon: img('/sky/sprites/balloon.webp'),
  prop: img('/sky/sprites/prop.webp'),      // side view, facing right
};
const ready = (i) => i.complete && i.naturalWidth > 0;

export class Flyers {
  constructor(canvas) {
    this.c = canvas;
    this.ctx = canvas.getContext('2d');
    this.dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.jets = []; this.flocks = []; this.meteors = []; this.flies = []; this.balloons = []; this.props = [];
    this.next = { jet: rand(5, 12), birds: rand(6, 16), meteor: rand(4, 10), balloon: rand(20, 60), prop: rand(40, 90) };
    this.resize();
    window.addEventListener('resize', () => this.resize());
  }

  resize() {
    this.w = window.innerWidth; this.h = window.innerHeight;
    this.c.width = this.w * this.dpr; this.c.height = this.h * this.dpr;
    this.ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    this.ctx.imageSmoothingQuality = 'high';
  }

  spawnJet() {
    const ltr = Math.random() < 0.5;
    const y = rand(0.06, 0.26) * this.h;
    const ang = rand(-0.18, 0.18);
    const sp = rand(18, 26);
    this.jets.push({ x: ltr ? -60 : this.w + 60, y, vx: Math.cos(ang) * sp * (ltr ? 1 : -1), vy: Math.sin(ang) * sp, trails: [[], []], t: 0, size: rand(30, 44) });
  }

  spawnBirds() {
    const ltr = Math.random() < 0.5;
    const n = Math.round(rand(4, 8));
    const birds = Array.from({ length: n }, (_, i) => ({
      ox: -i * rand(22, 34) * (ltr ? 1 : -1) + rand(-10, 10), oy: rand(-26, 26),
      ph: rand(0, TAU), rate: rand(7, 10), size: rand(20, 28), bob: rand(0, TAU), glide: rand(0, TAU),
    }));
    this.flocks.push({ x: ltr ? -80 : this.w + 80, y: rand(0.1, 0.34) * this.h, vx: (ltr ? 1 : -1) * rand(46, 62), t: 0, birds, ltr });
  }

  spawnMeteor() {
    const dir = Math.random() < 0.5 ? 1 : -1;
    this.meteors.push({ x: rand(0.15, 0.85) * this.w, y: rand(0.04, 0.25) * this.h, vx: dir * rand(340, 520), vy: rand(130, 220), life: 0, max: rand(0.6, 1.0) });
  }

  spawnBalloon() {
    const ltr = Math.random() < 0.5;
    this.balloons.push({ x: ltr ? -40 : this.w + 40, y: rand(0.14, 0.32) * this.h, vx: (ltr ? 1 : -1) * rand(5, 8), t: 0, size: rand(30, 42), ph: rand(0, TAU) });
  }

  spawnProp() {
    const ltr = Math.random() < 0.5;
    this.props.push({ x: ltr ? -70 : this.w + 70, y: rand(0.16, 0.3) * this.h, vx: (ltr ? 1 : -1) * rand(55, 70), t: 0, size: rand(48, 60), ltr });
  }

  setFireflies(on) {
    if (on && this.flies.length === 0) {
      for (let i = 0; i < 16; i++) this.flies.push({ x: rand(0, 1), y: rand(0.62, 0.96), ph: rand(0, TAU), sp: rand(0.4, 1.1), r: rand(1.2, 2.2), dx: rand(-1, 1) });
    } else if (!on) this.flies = [];
  }

  update(state, weather, dt, t) {
    const night = state.day < 0.25;
    const clear = weather.kind === 'clear' || weather.kind === 'cloudy';
    const rain = weather.kind === 'rain';
    const daylight = state.day > 0.55 && !rain;

    for (const k in this.next) this.next[k] -= dt;
    if (this.next.jet <= 0) { this.spawnJet(); this.next.jet = rand(45, 110); }
    if (this.next.birds <= 0) { if (!rain && state.alt > -6 && state.alt < 30) this.spawnBirds(); this.next.birds = rand(50, 140); }
    if (this.next.meteor <= 0) { if (state.stars > 0.6 && clear) this.spawnMeteor(); this.next.meteor = rand(18, 45); }
    if (this.next.balloon <= 0) { if (daylight && weather.kind === 'clear' && this.balloons.length === 0) this.spawnBalloon(); this.next.balloon = rand(120, 300); }
    if (this.next.prop <= 0) { if (daylight) this.spawnProp(); this.next.prop = rand(150, 320); }
    this.setFireflies(night && !rain && (weather.temp == null || weather.temp > 14));

    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.w, this.h);
    // sprites pick up the hour's light: warm at golden hour, dim at night
    const shade = night ? 'brightness(0.35) saturate(0.6)' : state.alt < 8 ? `sepia(${0.35 * (1 - Math.max(0, state.alt) / 8)}) brightness(${0.75 + 0.25 * state.day})` : 'none';

    // balloons (far away, slow, gently swaying)
    for (const b of this.balloons) {
      b.t += dt; b.x += b.vx * dt;
      if (!ready(SPR.balloon)) continue;
      const w = b.size, h = w * SPR.balloon.naturalHeight / SPR.balloon.naturalWidth;
      ctx.save();
      ctx.filter = shade;
      ctx.globalAlpha = 0.92;
      ctx.translate(b.x, b.y + Math.sin(b.t * 0.4 + b.ph) * 6);
      ctx.rotate(Math.sin(b.t * 0.5 + b.ph) * 0.04);
      ctx.drawImage(SPR.balloon, -w / 2, -h / 2, w, h);
      ctx.restore();
    }
    this.balloons = this.balloons.filter((b) => b.x > -120 && b.x < this.w + 120);

    // jets: twin contrails from the wings by day, nav lights at night
    for (const j of this.jets) {
      j.t += dt; j.x += j.vx * dt; j.y += j.vy * dt;
      const ang = Math.atan2(j.vy, j.vx);
      const nx = -Math.sin(ang), ny = Math.cos(ang);
      const span = j.size * 0.26;
      if (Math.floor(j.t * 24) !== Math.floor((j.t - dt) * 24)) {
        const bx = j.x - Math.cos(ang) * j.size * 0.18, by = j.y - Math.sin(ang) * j.size * 0.18;
        j.trails[0].push({ x: bx + nx * span, y: by + ny * span, age: 0 });
        j.trails[1].push({ x: bx - nx * span, y: by - ny * span, age: 0 });
      }
      if (state.day > 0.3) {
        const warm = Math.max(0, 1 - Math.abs(state.alt - 3) / 10);
        for (const tr of j.trails) {
          for (const p of tr) p.age += dt / 2;
          for (let i = 1; i < tr.length; i++) {
            const a = tr[i - 1], b = tr[i];
            const k = 1 - b.age / 10;
            if (k <= 0) continue;
            ctx.strokeStyle = `rgba(255,${Math.round(250 - warm * 45)},${Math.round(248 - warm * 70)},${0.55 * k * k * Math.min(1, state.day * 1.4)})`;
            ctx.lineWidth = 1 + (1 - k) * 7;
            ctx.lineCap = 'round';
            ctx.beginPath(); ctx.moveTo(a.x, a.y); ctx.lineTo(b.x, b.y); ctx.stroke();
          }
        }
        j.trails = j.trails.map((tr) => tr.filter((p) => p.age < 10));
      }
      if (ready(SPR.jet)) {
        const w = j.size, h = w * SPR.jet.naturalHeight / SPR.jet.naturalWidth;
        ctx.save();
        ctx.translate(j.x, j.y); ctx.rotate(ang);
        ctx.filter = shade;
        ctx.globalAlpha = night ? 0.7 : 1;
        ctx.drawImage(SPR.jet, -w / 2, -h / 2, w, h);
        ctx.filter = 'none';
        if (night) {
          ctx.globalCompositeOperation = 'lighter';
          glow(ctx, -w * 0.05, -h * 0.47, 1.2, '255,70,70', 0.95);   // port
          glow(ctx, -w * 0.05, h * 0.47, 1.2, '70,255,140', 0.95);   // starboard
          glow(ctx, 0, 0, 1.5, '255,255,255', (t % 1.2) < 0.08 ? 1 : 0.15); // strobe
        }
        ctx.restore();
      }
    }
    this.jets = this.jets.filter((j) => j.x > -300 && j.x < this.w + 300);

    // little prop plane, a happy low pass on nice days
    for (const p of this.props) {
      p.t += dt; p.x += p.vx * dt;
      if (!ready(SPR.prop)) continue;
      const w = p.size, h = w * SPR.prop.naturalHeight / SPR.prop.naturalWidth;
      ctx.save();
      ctx.filter = shade;
      ctx.translate(p.x, p.y + Math.sin(p.t * 1.6) * 5);
      ctx.rotate(Math.cos(p.t * 1.6) * 0.06);
      if (!p.ltr) ctx.scale(-1, 1);
      ctx.drawImage(SPR.prop, -w / 2, -h / 2, w, h);
      ctx.restore();
    }
    this.props = this.props.filter((p) => p.x > -150 && p.x < this.w + 150);

    // swallows, flapping through four painted frames with the odd glide
    if (ready(SPR.birds)) {
      const fw = SPR.birds.naturalWidth / 4, fh = SPR.birds.naturalHeight;
      for (const f of this.flocks) {
        f.t += dt; f.x += f.vx * dt;
        for (const b of f.birds) {
          const gliding = Math.sin(f.t * 0.7 + b.glide) > 0.55;
          const frame = gliding ? 1 : Math.floor((f.t * b.rate + b.ph) % 4);
          const x = f.x + b.ox + Math.sin(f.t * 1.2 + b.bob) * 6;
          const y = f.y + b.oy + Math.sin(f.t * 2 + b.bob) * (gliding ? 2 : 5);
          const w = b.size, h = w * fh / fw;
          ctx.save();
          ctx.filter = night ? 'brightness(0.4)' : 'none';
          ctx.translate(x, y);
          if (!f.ltr) ctx.scale(-1, 1);
          ctx.drawImage(SPR.birds, frame * fw, 0, fw, fh, -w / 2, -h / 2, w, h);
          ctx.restore();
        }
      }
      this.flocks = this.flocks.filter((f) => f.x > -400 && f.x < this.w + 400);
    }

    // shooting stars
    ctx.globalCompositeOperation = 'lighter';
    for (const m of this.meteors) {
      m.life += dt;
      const k = m.life / m.max;
      const x = m.x + m.vx * m.life, y = m.y + m.vy * m.life;
      const len = 0.16;
      const g = ctx.createLinearGradient(x, y, x - m.vx * len, y - m.vy * len);
      const a = Math.sin(Math.min(1, k) * Math.PI);
      g.addColorStop(0, `rgba(255,250,235,${0.95 * a})`);
      g.addColorStop(1, 'rgba(255,250,235,0)');
      ctx.strokeStyle = g; ctx.lineWidth = 1.6;
      ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(x - m.vx * len, y - m.vy * len); ctx.stroke();
    }
    this.meteors = this.meteors.filter((m) => m.life < m.max);

    // fireflies
    for (const f of this.flies) {
      f.ph += dt * f.sp;
      f.x += (Math.sin(t * 0.3 + f.ph) * 0.004 + f.dx * 0.0004) * dt * 6;
      f.y += Math.cos(t * 0.25 + f.ph * 1.3) * 0.0025 * dt * 6;
      if (f.x < -0.05) f.x = 1.05; if (f.x > 1.05) f.x = -0.05;
      const blink = Math.max(0, Math.sin(f.ph * 2.2)) ** 3;
      glow(ctx, f.x * this.w, f.y * this.h, f.r * 3.5, '255,238,150', 0.9 * blink);
    }
    ctx.globalCompositeOperation = 'source-over';
  }
}

function glow(ctx, x, y, r, rgb, a) {
  const g = ctx.createRadialGradient(x, y, 0, x, y, r * 4);
  g.addColorStop(0, `rgba(${rgb},${a})`);
  g.addColorStop(1, `rgba(${rgb},0)`);
  ctx.fillStyle = g; ctx.beginPath(); ctx.arc(x, y, r * 4, 0, TAU); ctx.fill();
}
