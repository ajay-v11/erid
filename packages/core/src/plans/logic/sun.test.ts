import { describe, expect, it } from 'vitest';
import { localClock } from './dates';
import { arcFraction, arcFractionAt, arcPoint, bengaluru, skyVariant, sunLocalMinutes, sunTimes, sunTimesAt } from './sun';

const hm = (s: string) => { const [h, m] = s.split(':').map(Number); return h! * 60 + m!; };

// timeanddate.com, Bengaluru, 2026.
const known: [string, string, string][] = [
  ['2026-03-01', '06:35', '18:28'],
  ['2026-03-20', '06:24', '18:30'],
  ['2026-06-01', '05:52', '18:42'],
  ['2026-06-21', '05:54', '18:48'],
  ['2026-06-30', '05:57', '18:49'],
  ['2026-12-01', '06:26', '17:51'],
  ['2026-12-12', '06:32', '17:54'],
  ['2026-12-21', '06:36', '17:58'],
  ['2026-12-31', '06:41', '18:03'],
];

describe('sunTimes (NOAA)', () => {
  it.each(known)('Bengaluru %s: sunrise %s, sunset %s (±3 min)', (date, rise, set) => {
    const local = sunLocalMinutes(sunTimes(date, bengaluru));
    expect(Math.abs(local.sunrise! - hm(rise))).toBeLessThanOrEqual(3);
    expect(Math.abs(local.sunset! - hm(set))).toBeLessThanOrEqual(3);
  });

  it('puts solar noon between sunrise and sunset', () => {
    const s = sunTimes('2026-12-12', bengaluru);
    expect(s.sunrise!.getTime()).toBeLessThan(s.solarNoon.getTime());
    expect(s.solarNoon.getTime()).toBeLessThan(s.sunset!.getTime());
    expect(localClock(s.solarNoon, 'Asia/Kolkata').date).toBe('2026-12-12');
  });

  it('works in other zones (London, 21 Jun: about 04:43 and 21:21 BST)', () => {
    const local = sunLocalMinutes(sunTimes('2026-06-21', { lat: 51.5074, lon: -0.1278, timezone: 'Europe/London' }));
    expect(Math.abs(local.sunrise! - hm('04:43'))).toBeLessThanOrEqual(3);
    expect(Math.abs(local.sunset! - hm('21:21'))).toBeLessThanOrEqual(3);
  });

  it('has no sunrise in polar night', () => {
    const s = sunTimes('2026-12-21', { lat: 78.22, lon: 15.65, timezone: 'Arctic/Longyearbyen' });
    expect(s.sunrise).toBeUndefined();
    expect(s.sunset).toBeUndefined();
  });

  it('sunTimesAt uses the local day and defaults to Bengaluru', () => {
    expect(sunTimesAt(new Date('2026-12-11T20:00:00Z')).date).toBe('2026-12-12');
  });
});

describe('skyVariant', () => {
  // 12 Dec 2026 in Bengaluru: sunrise ≈ 06:32, sunset ≈ 17:54.
  const sun = sunTimes('2026-12-12', bengaluru);
  const at = (time: string) => new Date(`2026-12-12T${time}:00+05:30`);
  it.each([
    ['00:30', 'night'],
    ['05:40', 'night'],
    ['05:50', 'dawn'],
    ['06:32', 'dawn'],
    ['07:55', 'dawn'],
    ['08:10', 'midday'],
    ['12:40', 'midday'],
    ['16:50', 'midday'],
    ['17:00', 'golden'],
    ['17:20', 'golden'],
    ['18:00', 'evening'],
    ['20:50', 'evening'],
    ['21:59', 'evening'],
    ['22:00', 'night'],
    ['23:40', 'night'],
  ])('%s → %s', (time, variant) => {
    expect(skyVariant(at(time), sun)).toBe(variant);
  });
});

describe('day arc', () => {
  it('runs 6:30a → 11:30p like the boards', () => {
    expect(arcFraction(hm('06:30'))).toBe(0);
    expect(arcFraction(hm('23:30'))).toBe(1);
    expect(arcFraction(hm('12:40'))).toBeCloseTo((760 - 390) / 1020, 6);
    expect(arcFraction(hm('03:00'))).toBe(0);
    expect(arcFraction(hm('23:59'))).toBe(1);
  });
  it('accepts a custom arc', () => {
    expect(arcFraction(hm('12:00'), { start: '06:00', end: '18:00' })).toBe(0.5);
  });
  it('reads the local clock', () => {
    expect(arcFractionAt(new Date('2026-12-12T07:10:00Z'), 'Asia/Kolkata')).toBeCloseTo((760 - 390) / 1020, 6);
  });
  it('gives board geometry points', () => {
    const box = { left: 24, width: 342, baseY: 330, rise: 40 };
    expect(arcPoint(0, box)).toEqual({ x: 24, y: 330 });
    const mid = arcPoint(0.5, box);
    expect(mid.x).toBe(195);
    expect(mid.y).toBeCloseTo(290, 6);
  });
});
