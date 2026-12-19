// ISO weeks (Monday start), phase days and the plain percentage scores.

import {
  addDays, civilDate, daysBetween, formatDayMonth, monthShortNames, parseCivilDate, weekdayIndex, weekdayNames,
  type CivilDate,
} from './dates';

export interface IsoWeek { year: number; week: number }

/** ISO 8601 week of a date: weeks start Monday, week 1 holds the year's first Thursday. */
export function isoWeek(date: CivilDate): IsoWeek {
  const thursday = addDays(date, 3 - weekdayIndex(date));
  const year = parseCivilDate(thursday).year;
  const week = Math.floor(daysBetween(civilDate(year, 1, 1), thursday) / 7) + 1;
  return { year, week };
}

/** 52 or 53. */
export function isoWeeksInYear(year: number): number {
  return isoWeek(civilDate(year, 12, 28)).week;
}

/** The Monday starting the week that holds date. */
export function weekStart(date: CivilDate): CivilDate {
  return addDays(date, -weekdayIndex(date));
}

/** The Monday of an ISO week. */
export function isoWeekMonday({ year, week }: IsoWeek): CivilDate {
  const jan4 = civilDate(year, 1, 4);
  return addDays(weekStart(jan4), (week - 1) * 7);
}

/** Monday … Sunday of an ISO week, or of the week holding a date. */
export function weekDays(week: IsoWeek | CivilDate): CivilDate[] {
  const monday = typeof week === 'string' ? weekStart(week) : isoWeekMonday(week);
  return Array.from({ length: 7 }, (_, i) => addDays(monday, i));
}

/** 'Week 50 · 7 to 13 Dec' (desktop Home); across months '28 Dec to 3 Jan'. */
export function weekLabel(date: CivilDate): string {
  const days = weekDays(date);
  return `Week ${isoWeek(date).week} · ${weekRange(days[0]!, days[6]!)}`;
}

export function weekRange(from: CivilDate, to: CivilDate): string {
  const a = parseCivilDate(from), b = parseCivilDate(to);
  return a.month === b.month ? `${a.day} to ${b.day} ${monthShortNames[b.month - 1]}` : `${formatDayMonth(from)} to ${formatDayMonth(to)}`;
}

/** Monday is day 1 of 7: 'day 2 of 7' on a Tuesday. */
export function dayOfWeek(date: CivilDate): { day: number; of: 7 } {
  return { day: weekdayIndex(date) + 1, of: 7 };
}

export interface PhaseDay {
  /** 1-based; clamped to 1…length. */
  day: number;
  of: number;
  status: 'before' | 'during' | 'after';
}

/** 'Day 36 of 84' for a phase starting on `start` that runs `length` days. */
export function phaseDay(start: CivilDate, length: number, date: CivilDate): PhaseDay {
  const n = daysBetween(start, date) + 1;
  if (n < 1) return { day: 1, of: length, status: 'before' };
  if (n > length) return { day: length, of: length, status: 'after' };
  return { day: n, of: length, status: 'during' };
}

/** A phase's last day (inclusive). */
export function phaseEnd(start: CivilDate, length: number): CivilDate {
  return addDays(start, length - 1);
}

export interface Tally { committed: number; achieved: number }

/**
 * Achieved as a whole percent of committed. Rounds to nearest, but never shows
 * 100 until everything is done and never 0 once anything is; capped at 100
 * (no extensions). Null when nothing was committed.
 */
export function scorePercent({ committed, achieved }: Tally): number | null {
  if (committed <= 0) return null;
  const done = Math.max(0, Math.min(achieved, committed));
  let p = Math.round((done / committed) * 100);
  if (p === 100 && done < committed) p = 99;
  if (p === 0 && done > 0) p = 1;
  return p;
}

/** Sums tallies (a week from its days, a month from its weeks). */
export function sumTallies(tallies: Tally[]): Tally {
  return tallies.reduce((a, t) => ({ committed: a.committed + t.committed, achieved: a.achieved + Math.min(t.achieved, t.committed) }), { committed: 0, achieved: 0 });
}

/** '3 of 4 done' */
export function doneOfLabel(done: number, total: number): string {
  return `${done} of ${total} done`;
}

export interface DayTally extends Tally { date: CivilDate }

export interface WeekdayComparison {
  /** True when this day beats every earlier same weekday this month (strictly). */
  best: boolean;
  /** Same weekdays this month up to and including this one that had anything committed. */
  count: number;
  percent: number | null;
  /** The best earlier same-weekday percent, if any. */
  previousBest: number | null;
}

/**
 * EveningReview's "Your best Tuesday this month": compares a day with the
 * earlier same weekdays of its month. Needs at least one earlier one to compare.
 */
export function compareWeekday(date: CivilDate, days: DayTally[]): WeekdayComparison {
  const { year, month } = parseCivilDate(date);
  const wd = weekdayIndex(date);
  const same = days.filter((d) => {
    const p = parseCivilDate(d.date);
    return p.year === year && p.month === month && weekdayIndex(d.date) === wd && d.date <= date && d.committed > 0;
  });
  const today = same.find((d) => d.date === date);
  const percent = today ? scorePercent(today) : null;
  const earlier = same.filter((d) => d.date < date).map((d) => scorePercent(d)!);
  const previousBest = earlier.length ? Math.max(...earlier) : null;
  return {
    best: percent !== null && previousBest !== null && percent > previousBest,
    count: same.length,
    percent,
    previousBest,
  };
}

/** 'Your best Tuesday this month' */
export function bestWeekdayLabel(date: CivilDate): string {
  return `Your best ${weekdayNames[weekdayIndex(date)]} this month`;
}
