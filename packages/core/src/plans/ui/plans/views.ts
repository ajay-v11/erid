// What the Plans tab and the goal screens show, worked out from the API
// data. Components render these and nothing more.

import type { Schemas } from '../../../api/client';
import {
  addDays, daysBetween, daysInMonth, describeDay, formatDayMonth, formatTaskTime, localClock, monthShortNames,
  parseCivilDate, weekdayIndex, weekdayShortNames, type CivilDate,
} from '../../logic/dates';
import { isoWeek, weekStart } from '../../logic/week';
import { countWord, movedFromLabel } from '../../logic/homeCopy';
import { goalUnitNoun } from './goalStyle';
import { roadmapOutline } from './roadmap';

type Today = Schemas['PlansToday'];
type Goal = Schemas['PlansGoal'];
type Phase = Schemas['PlansPhase'];
type Target = Schemas['PlansTarget'];
type Task = Schemas['PlansTask'];
type Activity = Schemas['PlansGoalActivity'];
type Score = Schemas['PlansScore'];

export const monthNames = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'] as const;

const capitalise = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** 'YYYY-Www' for a date, as the API writes weeks. */
export function isoWeekKey(date: CivilDate): string {
  const { year, week } = isoWeek(date);
  return `${year}-W${String(week).padStart(2, '0')}`;
}

/** 'YYYY-MM' for a date. */
export const monthKeyOf = (date: CivilDate) => date.slice(0, 7);

/** 'starts tomorrow', 'starts in 12 days' for a phase that hasn't begun. */
export function phaseStartsIn(start: CivilDate, today: CivilDate): string {
  const days = daysBetween(today, start);
  if (days <= 0) return 'starts today';
  return days === 1 ? 'starts tomorrow' : `starts in ${days} days`;
}

/** '3 Nov → 25 Jan · day 36 of 84', or '5 Jan → 1 Mar · in 17 days' before it begins. */
export function phaseRangeLabel(phase: Pick<Phase, 'start' | 'end' | 'day' | 'total_days'>, today?: CivilDate): string {
  const range = `${formatDayMonth(phase.start)} → ${formatDayMonth(phase.end)}`;
  if (phase.day < 1 && today) return `${range} · ${phaseStartsIn(phase.start, today).replace(/^starts /, '')}`;
  return `${range} · day ${Math.max(1, phase.day)} of ${phase.total_days}`;
}

/** Which week of the phase today falls in, 1-based. */
export function phaseWeek(phase: Pick<Phase, 'day' | 'weeks'>): number {
  return Math.min(phase.weeks, Math.max(1, Math.ceil(Math.max(1, phase.day) / 7)));
}

/** 'Ahead of the clock, which sits at 43%' */
export function clockLine(percent: number, clock: number): string {
  if (percent >= clock + 5) return `Ahead of the clock, which sits at ${clock}%`;
  if (percent <= clock - 5) return `Behind the clock, which sits at ${clock}%`;
  return `Level with the clock, at ${clock}%`;
}

/** Progress through the month, as the marker on the month bars: 8 Dec → 26. */
export function monthClock(date: CivilDate): number {
  const { year, month, day } = parseCivilDate(date);
  return Math.round((day / daysInMonth(year, month)) * 100);
}

export interface ProgressRow {
  key: string;
  goalId?: number;
  name: string;
  meta?: string;
  value: string;
  percent: number;
  colour: string;
}

export interface TargetRow {
  key: string;
  label: string;
  colour: string;
  achieved: number;
  count: number;
  percent: number;
  /** One segment per unit when the count is small enough to draw; otherwise a plain bar. */
  segments?: boolean[];
}

export interface PlansOverview {
  subtitle: string;
  hero: {
    badge: string;
    percent: number;
    caption: string;
    line: string;
    /** The row under the texture: the phase, or the way to start one. */
    phase?: {
      id: number; name: string; range: string;
      /** Set while the phase hasn't reached its first day: it can still change or be cancelled. */
      changeTo?: string;
    };
    action?: { label: string; meta: string; to: string };
  };
  goals: { title: [string, string]; sub: string; rows: ProgressRow[] };
  month: { title: [string, string]; sub: string; rows: TargetRow[]; clock: number; setTo?: string };
  week: { title: [string, string]; sub: string; range: string; rows: TargetRow[]; planTo: string };
}

const fallbackColour = 'muted';

function goalColourOf(goals: Goal[], id: number | undefined) {
  return goals.find((g) => g.id === id)?.colour ?? fallbackColour;
}

/** What a goal row says under its name: 'Graphs · next up Dijkstra', '3 of 5 done'. */
export function goalProgressMeta(goal: Goal): string {
  const outline = roadmapOutline(goal);
  if (!outline.total) return 'No roadmap yet';
  if (outline.current) {
    return outline.next ? `${outline.current.section.title} · next up ${outline.next.title}` : outline.current.section.title;
  }
  if (outline.next && !outline.sectioned) return `${outline.finished} of ${outline.total} done · next up ${outline.next.title}`;
  return outline.next ? `Next up ${outline.next.title}` : 'All done';
}

function targetRow(target: Target, index: number, goals: Goal[], segmentsUpTo = 20): TargetRow {
  const { committed, achieved, percent } = target.score;
  const count = target.target.count;
  return {
    key: `${index}-${target.target.goal_id}-${target.target.title}`,
    label: target.target.title,
    colour: goalColourOf(goals, target.target.goal_id),
    achieved, count: committed || count, percent,
    ...(count <= segmentsUpTo && { segments: Array.from({ length: count }, (_, i) => i < Math.min(achieved, count)) }),
  };
}

function phaseGoalRows(phase: Phase, goals: Goal[]): ProgressRow[] {
  const rows: ProgressRow[] = phase.targets.map((t, i) => {
    const goal = goals.find((g) => g.id === t.target.goal_id);
    const roadmap = t.target.metric === 'roadmap_items';
    const unit = t.target.unit ? ` ${t.target.unit}` : '';
    return {
      key: `t${i}`,
      goalId: t.target.goal_id,
      name: t.target.title,
      meta: roadmap && goal ? goalProgressMeta(goal) : `${t.score.achieved} of ${t.target.count}${unit} this phase`,
      value: roadmap ? `${t.score.percent}%` : `${t.score.achieved} / ${t.target.count}`,
      percent: t.score.percent,
      colour: goal?.colour ?? fallbackColour,
    };
  });
  const inPhase = new Set(phase.targets.map((t) => t.target.goal_id));
  for (const goal of goals) if (!goal.archived && !inPhase.has(goal.id)) rows.push(goalRow(goal));
  return rows;
}

function goalRow(goal: Goal): ProgressRow {
  return {
    key: `g${goal.id}`, goalId: goal.id, name: goal.name, meta: goalProgressMeta(goal),
    value: `${goal.progress.percent}%`, percent: goal.progress.percent, colour: goal.colour,
  };
}

/** The goal a phase is mostly about: the one holding the most of its targets. */
export function phaseMainGoal(phase: Pick<Phase, 'targets'> | undefined, goals: Goal[]): Goal | undefined {
  const counts = new Map<number, number>();
  for (const { target } of phase?.targets ?? []) counts.set(target.goal_id, (counts.get(target.goal_id) ?? 0) + 1);
  let main: Goal | undefined, most = 0;
  for (const goal of goals) {
    const count = counts.get(goal.id) ?? 0;
    if (count > most) { main = goal; most = count; }
  }
  return main;
}

/** The Plans tab. `today` is the API's view of the owner's day. */
export function plansOverview(today: Today): PlansOverview {
  const date = today.day.day;
  const { phase, month, week } = today;
  const goals = today.goals.filter((g) => !g.archived);
  const { month: m, year } = parseCivilDate(date);
  const monthName = monthNames[m - 1]!;
  const clock = monthClock(date);
  const weekNo = isoWeek(date).week;

  let hero: PlansOverview['hero'];
  if (phase) {
    const phaseClock = Math.round((Math.max(0, phase.day) / phase.total_days) * 100);
    const ended = date >= phase.end;
    const waiting = phase.day < 1;
    hero = {
      badge: waiting ? `Starts ${formatDayMonth(phase.start)}` : `Week ${phaseWeek(phase)} of ${phase.weeks}`,
      percent: phase.score.percent, caption: 'overall',
      line: waiting ? `Not started yet; it ${phaseStartsIn(phase.start, date)}` : clockLine(phase.score.percent, phaseClock),
      phase: {
        id: phase.id, name: phase.name, range: phaseRangeLabel(phase, date),
        ...(date < phase.start && { changeTo: `/rituals/phase/${phase.id}/change` }),
      },
      ...(ended && { action: { label: 'Close the phase', meta: `${phase.name} ended ${formatDayMonth(phase.end)}`, to: `/rituals/phase/${phase.id}/end` } }),
    };
  } else {
    hero = {
      badge: `${monthName} ${year}`,
      percent: month.score.percent, caption: 'this month',
      line: month.targets.length ? clockLine(month.score.percent, clock) : `The month's clock sits at ${clock}%`,
      action: { label: 'Start a phase', meta: 'A fixed stretch, four to twelve weeks', to: '/rituals/phase/new' },
    };
  }

  const goalsSection: PlansOverview['goals'] = phase && phase.targets.length
    ? { title: ['Phase', 'goals'], sub: date < phase.start
      ? `${phase.name} · ${phase.weeks} ${phase.weeks === 1 ? 'week' : 'weeks'}, fixed once it starts`
      : `${phase.name} · fixed for ${phase.weeks} ${phase.weeks === 1 ? 'week' : 'weeks'}`, rows: phaseGoalRows(phase, goals) }
    : { title: ['Your', 'goals'], sub: goals.length ? `${goals.length} ${goals.length === 1 ? 'goal' : 'goals'} · roadmap progress` : 'Nothing yet', rows: goals.map(goalRow) };

  const setDay = month.set_at !== undefined ? localClock(new Date(month.set_at * 1000), today.timezone).date : undefined;
  const monthSection: PlansOverview['month'] = {
    title: [monthName, 'goals'],
    sub: setDay ? `Set ${formatDayMonth(setDay)} · locked` : 'Not set yet',
    rows: month.targets.map((t, i) => targetRow(t, i, goals, 0)),
    clock,
    ...(!setDay && { setTo: `/rituals/month-set/${month.month}` }),
  };

  const weekday = weekdayIndex(date) + 1;
  const start = parseCivilDate(week.start), end = parseCivilDate(week.end);
  const range = start.month === end.month
    ? `${start.day}–${end.day} ${monthShortNames[end.month - 1]}`
    : `${formatDayMonth(week.start)} – ${formatDayMonth(week.end)}`;
  const weekSection: PlansOverview['week'] = {
    title: [`Week ${weekNo}`, 'targets'],
    range: `${range} · day ${weekday} of 7`,
    sub: 'flexible',
    rows: week.targets.map((t, i) => targetRow(t, i, goals)),
    planTo: `/rituals/week-plan/${week.week}`,
  };

  return {
    subtitle: `${weekdayShortNames[weekdayIndex(date)]} ${parseCivilDate(date).day} ${monthShortNames[m - 1]} · the big picture, kept simple.`,
    hero, goals: goalsSection, month: monthSection, week: weekSection,
  };
}

// ---------------------------------------------------------------- goal detail

const sumScores = (targets: Target[]): Score => {
  const committed = targets.reduce((n, t) => n + t.score.committed, 0);
  const achieved = targets.reduce((n, t) => n + Math.min(t.score.achieved, t.score.committed), 0);
  return { committed, achieved, percent: committed ? Math.round((achieved / committed) * 100) : 0 };
};

const forGoal = (targets: Target[] | undefined, id: number) => (targets ?? []).filter((t) => t.target.goal_id === id);

/** The goal's next open task, today first then tomorrow, earliest time first. */
export function nextGoalTask(today: Today, goalId: number): { task: Task; when: string } | undefined {
  for (const day of [today.day, today.tomorrow]) {
    const open = day.tasks.filter((t) => t.goal_id === goalId && t.done_at === undefined && !t.skipped);
    const timed = open.filter((t) => t.time).sort((a, b) => a.time!.localeCompare(b.time!));
    const task = timed[0] ?? open[0];
    if (task) {
      const label = describeDay(day.day, today.day.day);
      const tonight = day.day === today.day.day && task.time !== undefined && task.time >= '17:00';
      return { task, when: `${tonight ? 'Tonight' : label}${task.time ? ` ${formatTaskTime(task.time)}` : ''}` };
    }
  }
  return undefined;
}

/** A session row's meta: '3 problems', '15 min'. */
export function sessionMeta(task: Task, goal: Pick<Goal, 'icon'>): string {
  if (task.duration && task.units <= 1) return `${task.duration} min`;
  return `${task.units} ${goalUnitNoun(goal, task.units)}`;
}

export interface RoadmapDetail {
  flavour: 'roadmap';
  hero: { badge: string; percent: number; caption: string; line: string };
  focus: { title: string; meta: string; percent: number };
  tiles: [{ value: string; label: string }, { value: string; label: string }];
  sessions: Task[];
  next?: { task: Task; when: string };
}

/** GoalDSA: a roadmap goal. */
export function roadmapDetail(goal: Goal, today: Today): RoadmapDetail {
  const outline = roadmapOutline(goal);
  const phaseTargets = forGoal(today.phase?.targets, goal.id);
  const weekNo = isoWeek(today.day.day).week;
  const phase = today.phase;
  let hero: RoadmapDetail['hero'];
  if (phase && phaseTargets.length) {
    const percent = Math.round(phaseTargets.reduce((n, t) => n + t.score.percent, 0) / phaseTargets.length);
    const waiting = phase.day < 1;
    hero = {
      badge: waiting ? `${phase.name} · starts ${formatDayMonth(phase.start)}` : `${phase.name} · week ${phaseWeek(phase)}`,
      percent, caption: 'of phase goal',
      line: `${phaseTargets.map((t) => t.target.title).join(' + ')} · ${waiting
        ? phaseStartsIn(phase.start, today.day.day) : `day ${Math.max(1, phase.day)} of ${phase.total_days}`}`,
    };
  } else {
    hero = {
      badge: `${monthNames[parseCivilDate(today.day.day).month - 1]} · week ${weekNo}`,
      percent: goal.progress.percent, caption: 'of the roadmap',
      line: outline.total ? `${outline.finished} of ${outline.total} ${outline.sectioned ? 'sections' : 'done'}${outline.sectioned ? ' done' : ''}` : 'No roadmap yet',
    };
  }
  const itemNoun = (n: number) => goal.icon === 'graph' ? (n === 1 ? 'topic' : 'topics') : (n === 1 ? 'item' : 'items');
  let focus: RoadmapDetail['focus'];
  if (outline.current) {
    const c = outline.current;
    focus = { title: c.section.title, meta: `Current focus · ${c.done} of ${c.total} ${itemNoun(c.total)}`, percent: c.percent };
  } else if (outline.next) {
    focus = { title: outline.next.title, meta: `Next up · ${outline.finished} of ${outline.total} done`, percent: goal.progress.percent };
  } else {
    focus = { title: outline.total ? 'All done' : 'No roadmap yet', meta: outline.total ? `${outline.total} of ${outline.total} done` : 'Paste a list to start', percent: outline.total ? 100 : 0 };
  }
  const week = sumScores(forGoal(today.week.targets, goal.id));
  const weekTargets = forGoal(today.week.targets, goal.id);
  const unitLabel = capitalise(weekTargets[0]?.target.unit || goalUnitNoun(goal, 2));
  const weekDone = today.week.days.flatMap((d) => d.tasks).filter((t) => t.goal_id === goal.id && t.done_at !== undefined).length;
  return {
    flavour: 'roadmap',
    hero,
    focus,
    tiles: [
      weekTargets.length
        ? { value: `${week.achieved} of ${week.committed}`, label: `${unitLabel}, wk ${weekNo}` }
        : { value: `${weekDone}`, label: `Done, wk ${weekNo}` },
      { value: `${outline.finished} of ${outline.total}`, label: outline.sectioned ? 'Sections done' : `${capitalise(itemNoun(2))} done` },
    ],
    sessions: today.day.tasks.filter((t) => t.goal_id === goal.id),
    next: nextGoalTask(today, goal.id),
  };
}

export interface WeekBar { week: string; label: string; count: number; current: boolean; height: number }

export interface SessionsDetail {
  flavour: 'sessions';
  hero: { badge: string; big: string; caption: string; line: string };
  focus?: { task: Task; title: string; meta: string };
  weekPercent: number;
  tiles: [{ value: string; label: string }, { value: string; label: string }];
  split: { item: Schemas['PlansRoadmapItem']; next: boolean }[];
  bars: WeekBar[];
  barsSummary: string;
  recent: { task: Task; meta: string; date: string; done: boolean }[];
  next?: { task: Task; when: string };
}

/** The activity range the sessions screen asks for: the Monday seven weeks back to today. */
export function sessionsRange(date: CivilDate): { from: CivilDate; to: CivilDate } {
  return { from: addDays(weekStart(date), -49), to: date };
}

/** 'Four weeks of three sessions, three weeks of two. Seven weeks in, 2.6 a week on average.' */
export function weeksSummary(counts: number[], current: number, target: number | undefined, noun: (n: number) => string): string {
  if (!counts.length) return current ? 'The first week with sessions is under way.' : 'No sessions yet. They show up here week by week.';
  const freq = new Map<number, number>();
  for (const c of counts) freq.set(c, (freq.get(c) ?? 0) + 1);
  const groups = [...freq.entries()].sort((a, b) => b[1] - a[1] || b[0] - a[0]);
  const amount = (value: number) => (value === 0 ? 'no' : countWord(value));
  const parts = groups.slice(0, 3).map(([value, weeks], i) =>
    `${i === 0 ? capitalise(countWord(weeks)) : countWord(weeks)} ${weeks === 1 ? 'week' : 'weeks'} of ${amount(value)}${i === 0 ? ` ${noun(value)}` : ''}`);
  const avg = counts.reduce((a, b) => a + b, 0) / counts.length;
  const pace = Math.round(avg * 10) / 10;
  const done = target !== undefined && current >= target;
  return `${parts.join(', ')}. ${capitalise(countWord(counts.length))} ${counts.length === 1 ? 'week' : 'weeks'} in, ${pace} a week on average. ${done ? 'This week is done.' : 'This week is still taking shape.'}`;
}

/** How the rest of the week looks against the target. */
export function roomLine(remaining: number, daysLeft: number): string {
  if (remaining <= 0) return 'Target met.';
  if (remaining * 2 <= daysLeft) return 'Plenty of room.';
  if (remaining <= daysLeft) return 'Still doable.';
  return 'More than the days left.';
}

function splitIcon(title: string): 'push' | 'pull' | 'legs' | undefined {
  const t = title.toLowerCase();
  if (/\bpush\b/.test(t)) return 'push';
  if (/\bpull\b/.test(t)) return 'pull';
  if (/\blegs?\b/.test(t)) return 'legs';
  return undefined;
}
export { splitIcon as sessionSplitIcon };

/** GoalFitness: a sessions goal. `activity` covers sessionsRange(today). */
export function sessionsDetail(goal: Goal, today: Today, activity: Activity): SessionsDetail {
  const date = today.day.day;
  const thisWeek = isoWeekKey(date);
  const weekNo = isoWeek(date).week;
  const noun = (n: number) => goalUnitNoun(goal, n);
  const weekTargets = forGoal(today.week.targets, goal.id);
  const target = weekTargets.length ? weekTargets.reduce((n, t) => n + t.target.count, 0) : undefined;
  const counts = new Map(activity.weeks.map((w) => [w.week, w.achieved]));
  const thisWeekDone = weekTargets.length ? sumScores(weekTargets).achieved : (counts.get(thisWeek) ?? 0);

  const bars: WeekBar[] = Array.from({ length: 8 }, (_, i) => {
    const monday = addDays(weekStart(date), (i - 7) * 7);
    const key = isoWeekKey(monday);
    return { week: key, label: `W${isoWeek(monday).week}`, count: key === thisWeek ? thisWeekDone : (counts.get(key) ?? 0), current: key === thisWeek, height: 0 };
  });
  const scale = Math.max(target ?? 0, ...bars.map((b) => b.count), 1);
  for (const b of bars) b.height = b.count / scale;

  // A phase that hasn't started yet says nothing about pace; use recent weeks.
  const phase = today.phase && today.phase.day > 0 ? today.phase : undefined;
  const firstCounted = bars.findIndex((b) => b.count > 0);
  const past = bars.filter((b, i) => !b.current && i >= (firstCounted < 0 ? bars.length : firstCounted)
    && (!phase || b.week >= isoWeekKey(phase.start)));
  const pace = past.length ? Math.round((past.reduce((n, b) => n + b.count, 0) / past.length) * 10) / 10 : undefined;
  const daysLeft = 7 - weekdayIndex(date);
  const paceText = pace !== undefined ? `Pace ${phase ? 'this phase' : 'lately'} is ${pace} a week.` : 'No pace yet.';

  const hero: SessionsDetail['hero'] = {
    badge: target !== undefined ? `Week ${weekNo} · target ${target} ${noun(target)}` : `Week ${weekNo}`,
    big: String(thisWeekDone),
    caption: target !== undefined ? `of ${target} this week` : `${noun(thisWeekDone)} this week`,
    line: target !== undefined ? `${paceText} ${roomLine(target - thisWeekDone, daysLeft)}` : paceText,
  };

  const next = nextGoalTask(today, goal.id);
  let focus: SessionsDetail['focus'];
  if (next) {
    const moved = next.task.moved_from_day ? movedFromLabel(next.task.moved_from_day, date) : undefined;
    // The section the session belongs to ('Chest, shoulders'), not the task's own notes.
    const item = next.task.roadmap_item_id !== undefined
      ? goal.roadmap.find((row) => row.id === next.task.roadmap_item_id) : undefined;
    const section = item?.parent_id ? goal.roadmap.find((row) => row.id === item.parent_id) ?? item : item;
    const summary = section?.notes?.split('\n')[0]?.trim();
    focus = { task: next.task, title: next.task.title, meta: [moved && capitalise(moved), summary].filter(Boolean).join(' · ') || next.when };
  }

  const monthTargets = forGoal(today.month.targets, goal.id);
  const month = monthNames[parseCivilDate(date).month - 1]!;
  const monthDone = activity.tasks.filter((t) => t.done_at !== undefined && monthKeyOf(t.day) === monthKeyOf(date)).length;
  const monthScore = sumScores(monthTargets);

  const items = roadmapOutline(goal);
  const splitItems = [...items.done, ...(items.current ? [items.current.section] : []), ...items.upcoming]
    .sort((a, b) => a.order - b.order);
  const lastDone = activity.tasks.find((t) => t.done_at !== undefined && t.roadmap_item_id !== undefined
    && splitItems.some((s) => s.id === t.roadmap_item_id));
  const lastIndex = lastDone ? splitItems.findIndex((s) => s.id === lastDone.roadmap_item_id) : -1;
  const nextIndex = splitItems.length ? (lastIndex + 1) % splitItems.length : -1;

  const recent = activity.tasks.slice(0, 5).map((task) => {
    const done = task.done_at !== undefined;
    let meta = done ? 'Done' : task.skipped ? 'Skipped' : 'Planned';
    if (!done && !task.skipped && task.moved_from_day) {
      const tonight = task.day === date && task.time !== undefined && task.time >= '17:00';
      meta = `Moved to ${tonight ? 'tonight' : describeDay(task.day, date).toLowerCase()}`;
    }
    const { day } = parseCivilDate(task.day);
    return { task, meta, done, date: `${weekdayShortNames[weekdayIndex(task.day)]} ${day}` };
  });

  return {
    flavour: 'sessions',
    hero,
    ...(focus && { focus }),
    weekPercent: target ? Math.min(100, Math.round((thisWeekDone / target) * 100)) : 0,
    tiles: [
      { value: pace !== undefined ? `${pace} a week` : '–', label: phase ? `Phase pace${target !== undefined ? `, goal ${target}` : ''}` : `Recent pace${target !== undefined ? `, goal ${target}` : ''}` },
      monthTargets.length
        ? { value: `${monthScore.achieved} of ${monthScore.committed}`, label: `${capitalise(noun(2))} in ${month}` }
        : { value: String(monthDone), label: `${capitalise(noun(2))} in ${month}` },
    ],
    split: splitItems.map((item, i) => ({ item, next: i === nextIndex })),
    bars,
    barsSummary: weeksSummary(past.map((b) => b.count), thisWeekDone, target, noun),
    recent,
    ...(next && { next }),
  };
}
