// Sun / moon state and which painted plates to blend, driven by real sun altitude.
import * as SunCalcNS from 'suncalc';
const SunCalc = SunCalcNS.default ?? SunCalcNS;

const RAD = Math.PI / 180;
// suncalc 2.x reports degrees, azimuth clockwise from north. We keep altitude in degrees
// and convert azimuth to radians measured from south (+west), the convention used below.
const azFromSouth = (deg) => (deg - 180) * RAD;

// Rising half of the day: night -> dawn -> morning -> noon
const RISING = [
  [-14, 'night'], [-6, 'dawn'], [2, 'dawn'], [12, 'morning'], [32, 'noon'],
];
// Setting half: noon -> golden -> dusk -> night
const SETTING = [
  [32, 'noon'], [16, 'noon'], [5, 'golden'], [-1, 'golden'], [-6, 'dusk'], [-14, 'night'],
];

const smooth = (t) => t * t * (3 - 2 * t);

function pickPlates(alt, rising) {
  const keys = rising ? RISING : SETTING;
  // keys are ordered along time; altitude is monotonic within each half
  const inc = rising; // altitude increases along RISING, decreases along SETTING
  const first = keys[0][0], last = keys[keys.length - 1][0];
  if (inc ? alt <= first : alt >= first) return { a: keys[0][1], b: keys[0][1], t: 0 };
  if (inc ? alt >= last : alt <= last) { const k = keys[keys.length - 1][1]; return { a: k, b: k, t: 0 }; }
  for (let i = 0; i < keys.length - 1; i++) {
    const [a0, p0] = keys[i], [a1, p1] = keys[i + 1];
    const within = inc ? alt >= a0 && alt <= a1 : alt <= a0 && alt >= a1;
    if (within) return { a: p0, b: p1, t: smooth((alt - a0) / (a1 - a0 || 1)) };
  }
  return { a: 'noon', b: 'noon', t: 0 };
}

export function skyState(date, lat, lon) {
  const sun = SunCalc.getPosition(date, lat, lon);
  const alt = sun.altitude;
  const times = SunCalc.getTimes(date, lat, lon);
  const rising = date < times.solarNoon; // morning half (times are for this calendar day)
  const moon = SunCalc.getMoonPosition(date, lat, lon);
  const illum = SunCalc.getMoonIllumination(date);

  // 0 at deep night, 1 in full day
  const day = Math.min(1, Math.max(0, (alt + 8) / 18));
  // stars fade in from civil twilight to astronomical night
  const stars = Math.min(1, Math.max(0, (-alt - 3) / 12));

  return {
    alt, az: azFromSouth(sun.azimuth), rising, day, stars,
    plates: pickPlates(alt, rising),
    moon: { alt: moon.altitude, az: azFromSouth(moon.azimuth), parallactic: moon.parallacticAngle * RAD, ...illum, angle: illum.angle * RAD },
    times,
    tint: cloudTint(alt, rising),
  };
}

// Colour multiplier for the painted clouds at a given sun altitude
function cloudTint(alt, rising) {
  const stops = [
    [-14, [0.17, 0.2, 0.32], 0.75],
    [-6, rising ? [0.62, 0.52, 0.66] : [0.66, 0.46, 0.6], 0.85],
    [-1, rising ? [1.0, 0.7, 0.68] : [1.0, 0.6, 0.58], 0.95],
    [6, [1.0, 0.84, 0.66], 1],
    [16, [1, 1, 1], 1],
  ];
  if (alt <= stops[0][0]) return { c: stops[0][1], a: stops[0][2] };
  for (let i = 0; i < stops.length - 1; i++) {
    const [a0, c0, o0] = stops[i], [a1, c1, o1] = stops[i + 1];
    if (alt <= a1) {
      const t = smooth((alt - a0) / (a1 - a0));
      return { c: c0.map((v, j) => v + (c1[j] - v) * t), a: o0 + (o1 - o0) * t };
    }
  }
  return { c: [1, 1, 1], a: 1 };
}

// Map an azimuth/altitude to a screen position, as if facing the equator.
export function skyToScreen(az, altDeg, south = true) {
  const a = south ? az : az + Math.PI; // SunCalc: 0 = south, +west
  const x = 0.5 + Math.max(-1.2, Math.min(1.2, a / (Math.PI / 2))) * 0.38;
  const y = 0.6 - Math.max(-10, Math.min(75, altDeg)) / 75 * 0.5; // from top
  return { x, y };
}
