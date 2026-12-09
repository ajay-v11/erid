// WebGL sky: painted plates blended by sun altitude, procedural stars, phased moon,
// sun glow, and drifting painted cloud sprites tinted for the hour.
import { Renderer, Program, Mesh, Triangle, Plane, Texture, Transform } from 'ogl';
import { skyToScreen } from './astro.js';

const PLATES = ['dawn', 'morning', 'noon', 'golden', 'dusk', 'night', 'overcast', 'rain'];
const CLOUDS = ['cumulus', 'puff1', 'puff2', 'puff3', 'puff4', 'puff5', 'wisps'];
const PLATE_ASPECT = 941 / 1672;

const skyVert = /* glsl */ `
attribute vec2 position; attribute vec2 uv; varying vec2 vUv;
void main(){ vUv = uv; gl_Position = vec4(position, 0., 1.); }`;

const skyFrag = /* glsl */ `
precision highp float;
uniform sampler2D tA, tB, tW;
uniform float uMix, uWMix, uWDark, uTime, uStars, uAspect, uPA;
uniform vec3 uMoon;   // x, y (0..1 from top-left), radius in height units
uniform vec4 uMoonL;  // light dir xyz, visibility
uniform vec3 uSun;    // x, y, visibility
varying vec2 vUv;

vec2 cover(vec2 uv){
  vec2 s = vec2(1.);
  if (uAspect > uPA) s.y = uPA / uAspect; else s.x = uAspect / uPA;
  return (uv - .5) * s + .5;
}
float hash(vec2 p){ return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453); }
float noise(vec2 p){ vec2 i=floor(p), f=fract(p); f=f*f*(3.-2.*f);
  return mix(mix(hash(i),hash(i+vec2(1,0)),f.x), mix(hash(i+vec2(0,1)),hash(i+vec2(1,1)),f.x), f.y); }

vec3 starLayer(vec2 p, float scale, float density, float t){
  vec2 g = p * scale, id = floor(g), f = fract(g) - .5;
  float h = hash(id);
  if (h > density) return vec3(0.);
  vec2 off = vec2(hash(id + 3.1), hash(id + 7.7)) - .5;
  float d = length(f - off * .7);
  float mag = hash(id + 1.3);
  float size = mix(.03, .11, mag * mag);
  float tw = .55 + .45 * sin(t * (.6 + 2.4 * hash(id + 5.)) + h * 60.);
  float core = smoothstep(size, 0., d);
  float glow = smoothstep(size * 3.2, 0., d) * .25;
  vec3 tint = mix(vec3(.75, .85, 1.), vec3(1., .88, .72), hash(id + 9.));
  // a few bright stars get a soft four-point glint
  float glint = 0.;
  if (mag > .93) { vec2 q = abs(f - off * .7); glint = (smoothstep(.015, 0., q.y) * smoothstep(.35, 0., q.x) + smoothstep(.015, 0., q.x) * smoothstep(.35, 0., q.y)) * .5; }
  return tint * (core + glow + glint) * tw * (.35 + mag);
}

void main(){
  vec2 uv = cover(vUv);
  vec3 col = mix(texture2D(tA, uv).rgb, texture2D(tB, uv).rgb, uMix);
  vec3 w = texture2D(tW, uv).rgb * mix(vec3(.12, .14, .22), vec3(1.), uWDark);
  col = mix(col, w, uWMix);

  vec2 sp = vec2(vUv.x * uAspect, 1. - vUv.y);          // screen space, y from top, height units
  float clear = 1. - uWMix;

  // sun glow
  vec2 sunP = vec2(uSun.x * uAspect, uSun.y);
  float sd = length(sp - sunP);
  col += vec3(1., .86, .62) * (exp(-sd * 9.) * .55 + exp(-sd * 2.6) * .18) * uSun.z * clear;
  col = mix(col, vec3(1., .97, .88), smoothstep(.026, .018, sd) * uSun.z * clear);

  // stars, fading toward the horizon
  if (uStars > .001) {
    float mask = smoothstep(.78, .25, sp.y) * uStars * clear;
    vec3 s = starLayer(sp, 34., .55, uTime) + starLayer(sp + 11.3, 70., .45, uTime * 1.3) * .7 + starLayer(sp + 4.7, 140., .35, uTime * 1.7) * .45;
    // keep stars off the moon halo
    col += s * mask;
  }

  // moon
  if (uMoonL.w > .001) {
    vec2 mp = vec2(uMoon.x * uAspect, uMoon.y);
    vec2 p = (sp - mp) / uMoon.z;
    float r = length(p);
    float halo = exp(-max(r - 1., 0.) * 2.2) * .22 + exp(-max(r - 1., 0.) * .6) * .08;
    float lit = 0., l = 0.;
    vec3 mcol = vec3(0.);
    if (r < 1.02) {
      vec3 n = vec3(p.x, -p.y, sqrt(max(0., 1. - r * r)));
      l = smoothstep(-.04, .1, dot(n, uMoonL.xyz));
      float mottle = noise(p * 3.1 + 7.) * .55 + noise(p * 7.3) * .3;
      vec3 bright = mix(vec3(1., .96, .86), vec3(.86, .84, .8), mottle * .5);
      mcol = mix(vec3(.10, .12, .18) + bright * .05, bright, l);
      lit = smoothstep(1.02, .97, r);
    }
    float phaseGlow = clamp(dot(uMoonL.xyz, vec3(0., 0., 1.)) * .5 + .5, .15, 1.);
    // lit part is painted on; the dark side only dims the sky a touch, and only at night
    float vis = uMoonL.w * clear;
    col = mix(col, mcol, lit * vis * l);
    col *= 1. - lit * (1. - l) * vis * uStars * .35;
    col += vec3(.85, .88, 1.) * halo * phaseGlow * vis * (1. - lit);
  }

  // gentle film grain to stop gradient banding
  vec2 fc = gl_FragCoord.xy;
  float paper = noise(fc * .42) * .55 + noise(fc * 1.3) * .45;
  float brush = noise(vec2(fc.x * .035 + fc.y * .012, fc.y * .22));
  col *= .975 + paper * .035 + brush * .02;
  col += (hash(fc + fract(uTime) * 91.) - .5) * .008;
  gl_FragColor = vec4(col, 1.);
}`;

const cloudVert = /* glsl */ `
attribute vec3 position; attribute vec2 uv; uniform vec4 uRect; varying vec2 vUv;
void main(){ vUv = uv; gl_Position = vec4(uRect.xy + position.xy * uRect.zw, 0., 1.); }`;

const cloudFrag = /* glsl */ `
precision highp float;
uniform sampler2D tMap; uniform vec3 uTint; uniform float uAlpha; varying vec2 vUv;
void main(){
  vec4 c = texture2D(tMap, vUv);
  // lift shadows slightly at night so silhouettes keep some shape
  vec3 col = c.rgb * uTint;
  gl_FragColor = vec4(col, c.a * uAlpha);
}`;

function loadTex(gl, src) {
  const tex = new Texture(gl, { generateMipmaps: false, minFilter: gl.LINEAR });
  const img = new Image();
  img.onload = () => { tex.image = img; tex.aspect = img.width / img.height; };
  img.src = src;
  return tex;
}

const rand = (a, b) => a + Math.random() * (b - a);

export class Sky {
  constructor(canvas) {
    this.dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.renderer = new Renderer({ canvas, dpr: this.dpr, alpha: false, antialias: false, powerPreference: 'low-power' });
    const gl = (this.gl = this.renderer.gl);
    this.scene = new Transform();
    this.tex = Object.fromEntries(PLATES.map((p) => [p, loadTex(gl, `/sky/plates/${p}.webp`)]));
    this.cloudTex = Object.fromEntries(CLOUDS.map((c) => [c, loadTex(gl, `/sky/clouds/${c}.webp`)]));

    this.program = new Program(gl, {
      vertex: skyVert, fragment: skyFrag, depthTest: false, depthWrite: false,
      uniforms: {
        tA: { value: this.tex.night }, tB: { value: this.tex.night }, tW: { value: this.tex.overcast },
        uMix: { value: 0 }, uWMix: { value: 0 }, uWDark: { value: 1 }, uTime: { value: 0 }, uStars: { value: 0 },
        uAspect: { value: 1 }, uPA: { value: PLATE_ASPECT },
        uMoon: { value: [0.7, 0.2, 0.05] }, uMoonL: { value: [0, 0, 1, 0] }, uSun: { value: [0.5, 0.6, 0] },
      },
    });
    this.bg = new Mesh(gl, { geometry: new Triangle(gl), program: this.program });
    this.bg.setParent(this.scene);

    this.cloudGeo = new Plane(gl);
    this.clouds = [];
    this.coverage = -1;
    this.resize();
    window.addEventListener('resize', () => this.resize());
  }

  resize() {
    const w = window.innerWidth, h = window.innerHeight;
    this.renderer.setSize(w, h);
    this.w = w; this.h = h;
    this.program.uniforms.uAspect.value = w / h;
  }

  // Build cloud sprites for a coverage 0..1. Clouds live in the upper ~65% of the screen.
  setCoverage(cov) {
    if (Math.abs(cov - this.coverage) < 0.05) return;
    this.coverage = cov;
    this.clouds.forEach((c) => c.mesh.setParent(null));
    this.clouds = [];
    const n = Math.round(2 + cov * 9);
    for (let i = 0; i < n; i++) {
      const depth = i / Math.max(1, n - 1);       // 0 far .. 1 near
      const name = i === n - 1 && cov > 0.25 ? 'cumulus' : (Math.random() < 0.18 ? 'wisps' : CLOUDS[1 + (i % 5)]);
      const program = new Program(this.gl, {
        vertex: cloudVert, fragment: cloudFrag, transparent: true, depthTest: false, depthWrite: false,
        uniforms: { tMap: { value: this.cloudTex[name] }, uRect: { value: [0, 0, 0.1, 0.1] }, uTint: { value: [1, 1, 1] }, uAlpha: { value: 1 } },
      });
      const mesh = new Mesh(this.gl, { geometry: this.cloudGeo, program });
      mesh.setParent(this.scene);
      this.clouds.push({
        mesh, program, name, depth,
        x: rand(-0.2, 1.2),
        y: rand(0.06, 0.62) * (0.55 + 0.45 * (1 - depth)) + depth * 0.08,
        width: (name === 'cumulus' ? rand(0.85, 1.15) : name === 'wisps' ? rand(0.8, 1.2) : rand(0.28, 0.55)) * (0.55 + depth * 0.7),
        speed: (0.004 + depth * 0.01) * (Math.random() < 0.5 ? 1 : 1),
        alpha: (0.55 + depth * 0.45) * (name === 'wisps' ? 0.8 : 1),
      });
    }
  }

  update(state, weather, t, dt) {
    const u = this.program.uniforms;
    u.uTime.value = t;
    u.tA.value = this.tex[state.plates.a];
    u.tB.value = this.tex[state.plates.b];
    u.uMix.value = state.plates.t;

    const rain = weather.kind === 'rain';
    const overcast = weather.kind === 'overcast' || rain;
    u.tW.value = rain ? this.tex.rain : this.tex.overcast;
    u.uWMix.value += ((overcast ? 0.88 : 0) - u.uWMix.value) * Math.min(1, dt * 2);
    u.uWDark.value = 0.15 + 0.85 * state.day;
    u.uStars.value = state.stars;

    const south = (weather.lat ?? 20) >= 0;
    const sun = state.sunScreen ?? skyToScreen(state.az, state.alt, south);
    u.uSun.value = [sun.x, sun.y, Math.max(0, Math.min(1, (state.alt + 4) / 6))];

    const m = state.moon;
    const mp = state.moonScreen ?? skyToScreen(m.az, m.alt, south);
    // lit side direction on screen, then a 3D light vector from the phase
    const z = m.angle - m.parallactic;
    const dx = -Math.sin(z), dy = Math.cos(z);
    const a = m.phase * Math.PI * 2;
    const hz = Math.abs(Math.sin(a));
    u.uMoon.value = [mp.x, state.moonScreen ? mp.y : Math.min(0.26, Math.max(0.08, mp.y)), state.moonScreen ? 0.03 : 0.045];
    u.uMoonL.value = [dx * hz, dy * hz, -Math.cos(a), (state.moonScreen || m.alt > -2) && m.fraction > 0.02 ? Math.min(1, (1 - state.day) * 1.6) : 0];

    // clouds
    const tint = state.tint;
    const cov = weather.cover;
    this.setCoverage(cov);
    const aspect = this.w / this.h;
    for (const c of this.clouds) {
      c.x += c.speed * dt * (rain ? 2 : 1);
      const tex = this.cloudTex[c.name];
      const ar = tex.aspect || 2;
      const wN = c.width; // in screen-width units
      if (c.x - wN / 2 > 1.15) c.x = -wN / 2 - rand(0.05, 0.3);
      const wNdc = wN * 2, hNdc = (wN / ar) * aspect * 2;
      c.program.uniforms.uRect.value = [c.x * 2 - 1, 1 - c.y * 2, wNdc, hNdc];
      const near = 0.82 + c.depth * 0.18;
      c.program.uniforms.uTint.value = tint.c.map((v) => v * near);
      c.program.uniforms.uAlpha.value = c.alpha * tint.a * (overcast ? 0.55 : 1);
    }
  }

  render() { this.renderer.render({ scene: this.scene }); }
}
