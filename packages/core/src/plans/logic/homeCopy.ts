// Home's words, exactly as on the locked boards (HomeDawn, HomeMidday,
// HomeGolden, EveningHome, HomeNight, DesktopHome).

import { daysBetween, formatDayLong, formatDayMonth, weekdayIndex, weekdayNames, type CivilDate } from './dates';
import type { SkyVariant } from './sun';

/** The two-part hero greeting: lead in regular weight, rest in the serif accent. */
export interface Greeting { lead: string; rest: string }

/**
 * 'Good morning' before noon, 'Good afternoon' until 5 p.m. or the golden hour,
 * 'Good evening' through golden hour and evening, 'Winding down' at night.
 */
export function greeting(variant: SkyVariant, localMinutes: number): Greeting {
  if (variant === 'night') return { lead: 'Winding', rest: 'down' };
  if (variant === 'golden' || variant === 'evening' || localMinutes >= 17 * 60) return { lead: 'Good', rest: 'evening' };
  if (localMinutes < 12 * 60) return { lead: 'Good', rest: 'morning' };
  return { lead: 'Good', rest: 'afternoon' };
}

export function greetingText(g: Greeting): string {
  return `${g.lead} ${g.rest}`;
}

/** Home's big number: '3' + 'left today', or 'All' + 'done today'. Null with no tasks. */
export function leftToday(total: number, done: number): { num: string; unit: string } | null {
  if (total <= 0) return null;
  const left = Math.max(0, total - done);
  return left > 0 ? { num: String(left), unit: 'left today' } : { num: 'All', unit: 'done today' };
}

const WORDS = ['nothing', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten'];

/** 'three' for 3; digits past ten. */
export function countWord(n: number): string {
  return WORDS[n] ?? String(n);
}

/** Home's sub line: 'Tuesday 8 Dec · two left', or '… · all done, well played'. */
export function homeSubLine(date: CivilDate, total: number, done: number): string {
  const left = Math.max(0, total - done);
  if (total > 0 && left === 0) return `${formatDayLong(date)} · all done, well played`;
  return `${formatDayLong(date)} · ${countWord(left)} left`;
}

/** The "up next" card when nothing is left. */
export const nothingNext = { title: 'All done for today', meta: 'Enjoy the evening', time: 'done' } as const;

/** 'Up next · DSA · Graphs' */
export function upNextMeta(meta: string): string {
  return `Up next · ${meta}`;
}

/** Desktop's countdown to the next task: 'in 1h 05m', 'now'. */
export function nextInLabel(minutesUntil: number): string {
  if (minutesUntil <= 0) return 'now';
  const m = Math.round(minutesUntil);
  return `in ${Math.floor(m / 60)}h ${String(m % 60).padStart(2, '0')}m`;
}

/**
 * Where a carried task came from: 'moved from yesterday', 'moved from Monday'
 * (earlier this week), 'moved from 3 Dec'. Undefined if it wasn't moved back.
 */
export function movedFromLabel(from: CivilDate, today: CivilDate): string | undefined {
  const d = daysBetween(from, today);
  if (d <= 0) return undefined;
  if (d === 1) return 'moved from yesterday';
  if (d < 7 && weekdayIndex(from) < weekdayIndex(today)) return `moved from ${weekdayNames[weekdayIndex(from)]}`;
  return `moved from ${formatDayMonth(from)}`;
}

/** A task row's meta: 'Gym · moved from yesterday', or just the goal. */
export function taskMeta(goal: string | undefined, movedFrom?: CivilDate, today?: CivilDate): string {
  const moved = movedFrom && today ? movedFromLabel(movedFrom, today) : undefined;
  return [goal, moved].filter(Boolean).join(' · ');
}
