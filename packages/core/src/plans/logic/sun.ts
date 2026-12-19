// Sunrise and sunset (NOAA's solar calculator), the Home sky variant and the
// position on Home's day arc. No dependency, no network.

import { clockMinutes, localClock, zonedInstant, type CivilDate } from './dates';

export interface SunPlace {
  lat: number;
  lon: number;
  /** IANA zone, used for local dates and the 22:00 evening cut-off. */
  timezone: string;
}

/** The owner's default location until set in config. */
export const bengaluru: SunPlace = { lat: 12.97, lon: 77.59, timezone: 'Asia/Kolkata' };

export interface SunTimes {
  /** The local date these are for. */
  date: CivilDate;
  timezone: string;
  /** Undefined during polar day or night. */
  sunrise?: Date;
  sunset?: Date;
  solarNoon: Date;
}

const rad = (d: number) => (d * Math.PI) / 180;
const deg = (r: number) => (r * 180) / Math.PI;

/** NOAA solar position at a Julian date: declination and equation of time (minutes). */
function solar(jd: number): { decl: number; eqTime: number } {
  const t = (jd - 2451545) / 36525;
  const l0 = (280.46646 + t * (36000.76983 + t * 0.0003032)) % 360;
  const m = 357.52911 + t * (35999.05029 - 0.0001537 * t);
  const e = 0.016708634 - t * (0.000042037 + 0.0000001267 * t);
  const c = Math.sin(rad(m)) * (1.914602 - t * (0.004817 + 0.000014 * t))
    + Math.sin(rad(2 * m)) * (0.019993 - 0.000101 * t) + Math.sin(rad(3 * m)) * 0.000289;
  const trueLong = l0 + c;
  const omega = 125.04 - 1934.136 * t;
  const appLong = trueLong - 0.00569 - 0.00478 * Math.sin(rad(omega));
  const meanObliq = 23 + (26 + (21.448 - t * (46.815 + t * (0.00059 - t * 0.001813))) / 60) / 60;
  const obliq = meanObliq + 0.00256 * Math.cos(rad(omega));
  const decl = deg(Math.asin(Math.sin(rad(obliq)) * Math.sin(rad(appLong))));
  const y = Math.tan(rad(obliq / 2)) ** 2;
  const eqTime = 4 * deg(
    y * Math.sin(2 * rad(l0)) - 2 * e * Math.sin(rad(m)) + 4 * e * y * Math.sin(rad(m)) * Math.cos(2 * rad(l0))
    - 0.5 * y * y * Math.sin(4 * rad(l0)) - 1.25 * e * e * Math.sin(2 * rad(m)),
  );
  return { decl, eqTime };
}

/** Minutes after 00:00 UTC of the given UTC day for an event; NaN if the sun doesn't cross. */
function eventUtcMinutes(day0: number, lat: number, lon: number, rising: boolean | null): number {
  // Two passes: estimate, then recompute the sun's position at the estimate.
  let minutes = 720 - 4 * lon;
  for (let pass = 0; pass < 2; pass++) {
    const jd = 2440587.5 + day0 + minutes / 1440;
    const { decl, eqTime } = solar(jd);
    const noon = 720 - 4 * lon - eqTime;
    if (rising === null) { minutes = noon; continue; }
    const cosH = Math.cos(rad(90.833)) / (Math.cos(rad(lat)) * Math.cos(rad(decl))) - Math.tan(rad(lat)) * Math.tan(rad(decl));
    if (cosH > 1 || cosH < -1) return NaN;
    const ha = deg(Math.acos(cosH));
    minutes = noon + (rising ? -4 : 4) * ha;
  }
  return minutes;
}

/** Sunrise, sunset and solar noon on a local date at a place (atmospheric refraction included). */
export function sunTimes(date: CivilDate, place: SunPlace): SunTimes {
  // Work from the UTC day containing local noon, then express as instants.
  const localNoon = zonedInstant(date, 720, place.timezone);
  const day0 = Math.floor(localNoon.getTime() / 86_400_000);
  const at = (minutes: number) => (Number.isNaN(minutes) ? undefined : new Date(Math.round((day0 * 1440 + minutes) * 60_000)));
  const out: SunTimes = { date, timezone: place.timezone, solarNoon: at(eventUtcMinutes(day0, place.lat, place.lon, null))! };
  const rise = at(eventUtcMinutes(day0, place.lat, place.lon, true));
  const set = at(eventUtcMinutes(day0, place.lat, place.lon, false));
  if (rise) out.sunrise = rise;
  if (set) out.sunset = set;
  return out;
}

/** Sun times for the local day containing `now`. */
export function sunTimesAt(now: Date, place: SunPlace = bengaluru): SunTimes {
  return sunTimes(localClock(now, place.timezone).date, place);
}

export type SkyVariant = 'dawn' | 'midday' | 'golden' | 'evening' | 'night';

/**
 * Windows (minutes, local):
 *  - dawn: 45 before sunrise until 90 after it
 *  - midday: until an hour before sunset
 *  - golden: the hour before sunset
 *  - evening: sunset until 22:00
 *  - night: 22:00 until dawn
 */
export const skyWindows = { dawnBefore: 45, dawnAfter: 90, golden: 60, nightFrom: '22:00' } as const;

export function skyVariant(now: Date, sun: SunTimes): SkyVariant {
  const { minutes } = localClock(now, sun.timezone);
  const local = (d: Date | undefined) => (d ? localClock(d, sun.timezone).minutes : undefined);
  const rise = local(sun.sunrise) ?? 6 * 60;
  const set = local(sun.sunset) ?? 18 * 60;
  const nightFrom = Math.max(clockMinutes(skyWindows.nightFrom), set);
  if (minutes >= nightFrom || minutes < rise - skyWindows.dawnBefore) return 'night';
  if (minutes < rise + skyWindows.dawnAfter) return 'dawn';
  if (minutes < set - skyWindows.golden) return 'midday';
  if (minutes < set) return 'golden';
  return 'evening';
}

/** Home's arc runs from 6:30a to 11:30p (the boards' end labels). */
export const dayArc = { start: '06:30', end: '23:30' } as const;

/** Where a local time sits on the day arc, 0 at its start to 1 at its end (clamped). */
export function arcFraction(minutes: number, arc: { start: string; end: string } = dayArc): number {
  const a = clockMinutes(arc.start), b = clockMinutes(arc.end);
  return Math.min(1, Math.max(0, (minutes - a) / (b - a)));
}

/** arcFraction for an instant in a zone. */
export function arcFractionAt(now: Date, timezone: string, arc: { start: string; end: string } = dayArc): number {
  return arcFraction(localClock(now, timezone).minutes, arc);
}

/**
 * A point on the arc for drawing: x runs left→left+width, y rises by `rise`
 * at the middle (a half sine), from `baseY`. Boards: left 24, width 342, baseY 330, rise 40.
 */
export function arcPoint(f: number, box: { left: number; width: number; baseY: number; rise: number }): { x: number; y: number } {
  return { x: box.left + box.width * f, y: box.baseY - box.rise * Math.sin(Math.PI * f) };
}

/** Local minutes of a SunTimes instant, for labels ('sun 6:37a – 5:33p'). */
export function sunLocalMinutes(sun: SunTimes): { sunrise?: number; sunset?: number } {
  const out: { sunrise?: number; sunset?: number } = {};
  if (sun.sunrise) out.sunrise = localClock(sun.sunrise, sun.timezone).minutes;
  if (sun.sunset) out.sunset = localClock(sun.sunset, sun.timezone).minutes;
  return out;
}
