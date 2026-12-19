// Civil dates ('YYYY-MM-DD') and local clock times, computed without any
// browser API. Intl is used only to read a wall clock in a time zone.

/** A calendar date, 'YYYY-MM-DD'. */
export type CivilDate = string;

export const weekdayNames = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'] as const;
export const weekdayShortNames = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as const;
export const monthShortNames = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'] as const;

const pad = (n: number) => String(n).padStart(2, '0');

export function civilDate(year: number, month: number, day: number): CivilDate {
  return `${String(year).padStart(4, '0')}-${pad(month)}-${pad(day)}`;
}

export function parseCivilDate(date: CivilDate): { year: number; month: number; day: number } {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) throw new Error(`not a date: ${date}`);
  return { year: Number(m[1]), month: Number(m[2]), day: Number(m[3]) };
}

/** Days since 1970-01-01 for a civil date (proleptic Gregorian). */
export function dayNumber(date: CivilDate): number {
  const { year, month, day } = parseCivilDate(date);
  return Math.floor(Date.UTC(year, month - 1, day) / 86_400_000);
}

export function fromDayNumber(n: number): CivilDate {
  const d = new Date(n * 86_400_000);
  return civilDate(d.getUTCFullYear(), d.getUTCMonth() + 1, d.getUTCDate());
}

export function addDays(date: CivilDate, days: number): CivilDate {
  return fromDayNumber(dayNumber(date) + days);
}

/** Whole days from a to b (b − a). */
export function daysBetween(a: CivilDate, b: CivilDate): number {
  return dayNumber(b) - dayNumber(a);
}

/** 0 = Monday … 6 = Sunday. */
export function weekdayIndex(date: CivilDate): number {
  return (((dayNumber(date) + 3) % 7) + 7) % 7; // 1970-01-01 was a Thursday
}

export function isValidCivilDate(year: number, month: number, day: number): boolean {
  if (month < 1 || month > 12 || day < 1) return false;
  return day <= daysInMonth(year, month);
}

/** True for a real calendar day written 'YYYY-MM-DD' (what a date input gives, or '' when cleared). */
export function isCivilDate(value: string): value is CivilDate {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
  return !!m && isValidCivilDate(Number(m[1]), Number(m[2]), Number(m[3]));
}

export function daysInMonth(year: number, month: number): number {
  return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

const formatters = new Map<string, Intl.DateTimeFormat>();
function formatter(timeZone: string): Intl.DateTimeFormat {
  let f = formatters.get(timeZone);
  if (!f) {
    f = new Intl.DateTimeFormat('en-GB', {
      timeZone, hourCycle: 'h23', year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
    });
    formatters.set(timeZone, f);
  }
  return f;
}

/** The wall clock in a time zone: the civil date and minutes since local midnight. */
export function localClock(now: Date, timeZone: string): { date: CivilDate; minutes: number; seconds: number } {
  const parts: Record<string, number> = {};
  for (const p of formatter(timeZone).formatToParts(now)) if (p.type !== 'literal') parts[p.type] = Number(p.value);
  const hour = (parts.hour ?? 0) % 24;
  return {
    date: civilDate(parts.year ?? 1970, parts.month ?? 1, parts.day ?? 1),
    minutes: hour * 60 + (parts.minute ?? 0),
    seconds: parts.second ?? 0,
  };
}

/** The UTC offset of a zone at an instant, in minutes (Asia/Kolkata → 330). */
export function zoneOffsetMinutes(at: Date, timeZone: string): number {
  const { date, minutes, seconds } = localClock(at, timeZone);
  const localMs = dayNumber(date) * 86_400_000 + minutes * 60_000 + seconds * 1000;
  return Math.round((localMs - Math.floor(at.getTime() / 1000) * 1000) / 60_000);
}

/** The instant of a local wall-clock time on a date in a zone. */
export function zonedInstant(date: CivilDate, minutes: number, timeZone: string): Date {
  const guess = dayNumber(date) * 86_400_000 + minutes * 60_000;
  let offset = zoneOffsetMinutes(new Date(guess), timeZone);
  const second = zoneOffsetMinutes(new Date(guess - offset * 60_000), timeZone);
  if (second !== offset) offset = second;
  return new Date(guess - offset * 60_000);
}

/** 'HH:MM' → minutes since midnight. */
export function clockMinutes(time: string): number {
  const m = /^(\d{1,2}):(\d{2})$/.exec(time);
  if (!m) throw new Error(`not a time: ${time}`);
  return Number(m[1]) * 60 + Number(m[2]);
}

/** Minutes since midnight → 'HH:MM'. */
export function clockString(minutes: number): string {
  const m = ((Math.round(minutes) % 1440) + 1440) % 1440;
  return `${pad(Math.floor(m / 60))}:${pad(m % 60)}`;
}

/** The boards' compact clock: '07:30' → '7:30a', '19:15' → '7:15p', '12:00' → '12:00p'. */
export function formatTaskTime(time: string | number): string {
  const total = typeof time === 'number' ? ((Math.round(time) % 1440) + 1440) % 1440 : clockMinutes(time);
  const h = Math.floor(total / 60), m = total % 60;
  const h12 = h % 12 === 0 ? 12 : h % 12;
  return `${h12}:${pad(m)}${h < 12 ? 'a' : 'p'}`;
}

/** 'Tue 8 Dec' */
export function formatDayShort(date: CivilDate): string {
  const { month, day } = parseCivilDate(date);
  return `${weekdayShortNames[weekdayIndex(date)]} ${day} ${monthShortNames[month - 1]}`;
}

/** 'Tuesday 8 Dec' (Home's sub line) */
export function formatDayLong(date: CivilDate): string {
  const { month, day } = parseCivilDate(date);
  return `${weekdayNames[weekdayIndex(date)]} ${day} ${monthShortNames[month - 1]}`;
}

/** '8 Dec' */
export function formatDayMonth(date: CivilDate): string {
  const { month, day } = parseCivilDate(date);
  return `${day} ${monthShortNames[month - 1]}`;
}

/**
 * How a task's day reads next to today: 'Today', 'Tomorrow', 'Yesterday',
 * a weekday name within the next six days, otherwise '15 Dec'.
 */
export function describeDay(date: CivilDate, today: CivilDate): string {
  const d = daysBetween(today, date);
  if (d === 0) return 'Today';
  if (d === 1) return 'Tomorrow';
  if (d === -1) return 'Yesterday';
  if (d > 1 && d < 7) return weekdayNames[weekdayIndex(date)]!;
  return formatDayMonth(date);
}
