// The paper-plane mascot's launch: finishing a task sends one looping up into the sky.
// Drawn on a top canvas above the UI so it can leave the card it was launched from.
const TAU = Math.PI * 2;
const bez = (p0, p1, p2, p3, t) => {
  const u = 1 - t;
  return [
    u * u * u * p0[0] + 3 * u * u * t * p1[0] + 3 * u * t * t * p2[0] + t * t * t * p3[0],
    u * u * u * p0[1] + 3 * u * u * t * p1[1] + 3 * u * t * t * p2[1] + t * t * t * p3[1],
  ];
};
const easeInOut = (t) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);

export class PaperPlanes {
  constructor(canvas) {
    this.c = canvas; this.ctx = canvas.getContext('2d');
    this.dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.planes = [];
    this.resize();
    window.addEventListener('resize', () => this.resize());
  }
  resize() {
    this.w = window.innerWidth; this.h = window.innerHeight;
    this.c.width = this.w * this.dpr; this.c.height = this.h * this.dpr;
    this.ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
  }
  get busy() { return this.planes.length > 0; }

  launch(x, y) {
    const w = this.w, h = this.h;
    const right = x < w * 0.55;
    const s = right ? 1 : -1;
    // one quick swoop and a climb out of view
    const segs = [
      [[x, y], [x + 60 * s, y + 6], [x + 120 * s, y - 60], [x + 150 * s, y - 130]],
      [[x + 150 * s, y - 130], [x + 180 * s, y - 210], [x + 260 * s, y - 320], [right ? w + 60 : -60, Math.min(y - 380, h * 0.12)]],
    ];
    this.planes.push({ segs, t: 0, dur: 1.4, trail: [] });
  }

  update(dt) {
    const ctx = this.ctx;
    ctx.clearRect(0, 0, this.w, this.h);
    for (const p of this.planes) {
      p.t += dt / p.dur;
      const k = easeInOut(Math.min(1, p.t));
      const n = p.segs.length, si = Math.min(n - 1, Math.floor(k * n)), st = k * n - si;
      const pos = bez(...p.segs[si], st);
      const ahead = bez(...p.segs[si], Math.min(1, st + 0.02));
      let ang = Math.atan2(ahead[1] - pos[1], ahead[0] - pos[0]);
      if (!isFinite(ang)) ang = p.ang ?? 0;
      p.ang = ang;
      p.trail.push({ x: pos[0], y: pos[1], age: 0 });
      for (const d of p.trail) d.age += dt;
      p.trail = p.trail.filter((d) => d.age < 0.7);

      // dotted trail
      p.trail.forEach((d, i) => {
        if (i % 3) return;
        ctx.fillStyle = `rgba(255,255,255,${0.7 * (1 - d.age / 0.7)})`;
        ctx.beginPath(); ctx.arc(d.x, d.y, 1.6, 0, TAU); ctx.fill();
      });

      const bank = Math.sin(k * Math.PI * 2) * 0.4;
      const scale = 1.25 - k * 0.55; // shrinks as it climbs away
      ctx.save();
      ctx.translate(pos[0], pos[1]);
      ctx.rotate(ang);
      ctx.scale(scale, scale * Math.cos(bank));
      ctx.shadowColor = 'rgba(20,30,60,0.25)'; ctx.shadowBlur = 8; ctx.shadowOffsetY = 4;
      ctx.fillStyle = '#FFFFFF';
      ctx.beginPath(); ctx.moveTo(13, 0); ctx.lineTo(-11, -8); ctx.lineTo(-5, 0); ctx.closePath(); ctx.fill();
      ctx.shadowColor = 'transparent';
      ctx.fillStyle = '#DCE3F2';
      ctx.beginPath(); ctx.moveTo(13, 0); ctx.lineTo(-11, 7); ctx.lineTo(-5, 0); ctx.closePath(); ctx.fill();
      ctx.fillStyle = '#AEBBDA';
      ctx.beginPath(); ctx.moveTo(13, 0); ctx.lineTo(-5, 0); ctx.lineTo(-9, 3.5); ctx.closePath(); ctx.fill();
      ctx.restore();
    }
    this.planes = this.planes.filter((p) => p.t < 1 || p.trail.length);
    this.planes.forEach((p) => { if (p.t >= 1) p.done = true; });
  }
}
