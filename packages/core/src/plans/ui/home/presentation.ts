// Home, the task sheet and quick add: what the screens show, worked out from
// the API data and the clock. Pure: no API calls, no UI, no browser globals.

import type { Schemas } from '../../../api/client';
import { goalIcon, type GoalIcon } from '../plans/goalStyle';
import {
  addDays, arcFraction, arcPoint, bengaluru, clockMinutes, countLabel, dayOfWeek, daysBetween, describeDay, formatDayLong,
  formatDayMonth, formatDayShort, formatTaskTime, greeting, homeSubLine, leftToday, localClock, movedFromLabel,
  nextInLabel, nothingNext, parseQuickAdd, quickAddAmount, skyVariant, sunLocalMinutes, sunTimesAt, taskMeta, upNextMeta,
  weekdayIndex, weekdayNames, weekdayShortNames, weekLabel,
  type CivilDate, type Greeting, type QuickAddResult, type SkyVariant, type SunPlace,
} from '../../logic';

type Goal = Schemas['PlansGoal'];
type Task = Schemas['PlansTask'];
type Today = Schemas['PlansToday'];
type Week = Schemas['PlansWeek'];

// ---- goal colours and icons ----

/** A goal's colours: its dot in each theme, its arc dot on the sky and its up-next tile ink. */
export interface HomeGoalTint { dark: string; light: string; sky: string; tile: string }

/** The boards' goal palette. Goals store one of these names, or a CSS hex colour. */
export const homeGoalPalette: Record<string, HomeGoalTint> = {
  dsa: { dark: '#A096FF', light: '#6C5CE7', sky: '#A096FF', tile: '#5B4BD6' },
  fit: { dark: '#FF8F66', light: '#E0603A', sky: '#FF8F66', tile: '#D9472A' },
  life: { dark: '#6FA8FF', light: '#2F6FD6', sky: '#6FA8FF', tile: '#2F6FD6' },
  gold: { dark: '#D8AE62', light: '#A87B2E', sky: '#D8AE62', tile: '#A87B2E' },
  green: { dark: '#3DD27A', light: '#1F9D55', sky: '#3DD27A', tile: '#1F9D55' },
};
const paletteAliases: Record<string, string> = {
  violet: 'dsa', purple: 'dsa', indigo: 'dsa', orange: 'fit', coral: 'fit', red: 'fit', fitness: 'fit',
  blue: 'life', reading: 'life', yellow: 'gold', amber: 'gold', mint: 'green',
};
const neutralTint: HomeGoalTint = { dark: '#8C8C90', light: '#6B6B6F', sky: '#C9C9C6', tile: '#3A3A3C' };

export function homeGoalTint(colour: string | undefined): HomeGoalTint {
  if (!colour) return neutralTint;
  const key = colour.trim().toLowerCase();
  if (/^#(?:[0-9a-f]{3}|[0-9a-f]{6})$/.test(key)) return { dark: key, light: key, sky: key, tile: key };
  return homeGoalPalette[key] ?? homeGoalPalette[paletteAliases[key] ?? ''] ?? neutralTint;
}

export type HomeGoalIcon = GoalIcon;

/** The up-next tile's glyph: the goal's stored icon, the same set Plans draws. */
export function homeGoalIcon(goal: Pick<Goal, 'icon'> | undefined): HomeGoalIcon {
  return goal ? goalIcon(goal.icon) : 'spark';
}

// ---- tasks ----

function goalOf(goals: Goal[], id: number | undefined) {
  return id === undefined ? undefined : goals.find((goal) => goal.id === id);
}

function itemOf(goal: Goal | undefined, id: number | undefined) {
  return id === undefined ? undefined : goal?.roadmap.find((item) => item.id === id);
}

/** 'DSA · Graphs', 'DSA · 15 min', 'Gym · moved from yesterday'. */
export function homeTaskMeta(task: Task, goals: Goal[], today: CivilDate): string {
  const goal = goalOf(goals, task.goal_id);
  const detail = itemOf(goal, task.roadmap_item_id)?.title ?? (task.duration ? `${task.duration} min` : undefined);
  const lead = [goal?.name, detail].filter(Boolean).join(' · ');
  const meta = taskMeta(lead || undefined, task.moved_from_day, today);
  return task.skipped ? [meta, 'skipped'].filter(Boolean).join(' · ') : meta;
}

export function isTaskDone(task: Task): boolean {
  return task.done_at !== undefined;
}

export interface HomeTaskRow {
  id: number;
  title: string;
  meta: string;
  /** '7:30a', or '' without a time. */
  time: string;
  done: boolean;
  skipped: boolean;
  tint: HomeGoalTint;
  /** 'Mark done: Push day' */
  toggleLabel: string;
}

export function homeTaskRow(task: Task, goals: Goal[], today: CivilDate): HomeTaskRow {
  const done = isTaskDone(task);
  return {
    id: task.id,
    title: task.title,
    meta: homeTaskMeta(task, goals, today),
    time: task.time ? formatTaskTime(task.time) : '',
    done,
    skipped: task.skipped,
    tint: homeGoalTint(goalOf(goals, task.goal_id)?.colour),
    toggleLabel: `${done ? 'Mark not done' : 'Mark done'}: ${task.title}`,
  };
}

// ---- the sky and its arc ----

export interface HomeArcDot { id: number; f: number; done: boolean; colour: string }

export interface HomeSky {
  variant: SkyVariant;
  /** Where now sits on the arc, 0…1. */
  now: number;
  body: 'sun' | 'moon';
  /** 'sun 6:37a – 5:33p' in the day; none in the evening and night (no moon times yet). */
  centre?: string;
  dots: HomeArcDot[];
}

export function homeSky(tasks: Task[], goals: Goal[], now: Date, place: SunPlace): HomeSky {
  const sun = sunTimesAt(now, place);
  const variant = skyVariant(now, sun);
  const { minutes } = localClock(now, place.timezone);
  const { sunrise, sunset } = sunLocalMinutes(sun);
  const night = variant === 'evening' || variant === 'night';
  const out: HomeSky = {
    variant,
    now: arcFraction(minutes),
    body: night ? 'moon' : 'sun',
    dots: tasks.filter((task) => task.time && !task.skipped).map((task) => ({
      id: task.id,
      f: arcFraction(clockMinutes(task.time!)),
      done: isTaskDone(task),
      colour: homeGoalTint(goalOf(goals, task.goal_id)?.colour).sky,
    })),
  };
  if (!night && sunrise !== undefined && sunset !== undefined) {
    out.centre = `sun ${formatTaskTime(sunrise)} – ${formatTaskTime(sunset)}`;
  }
  return out;
}

/** An SVG path along the arc between two fractions (the boards sample 28 points). */
export function homeArcPath(from: number, to: number, box: { left: number; width: number; baseY: number; rise: number }): string {
  const n = 28;
  let d = '';
  for (let k = 0; k <= n; k++) {
    const f = from + ((to - from) * k) / n;
    const { x, y } = arcPoint(f, box);
    d += `${k ? 'L' : 'M'}${x.toFixed(1)} ${y.toFixed(1)}`;
  }
  return d;
}

// ---- the whole Home view ----

export interface HomeUpNext {
  id?: number;
  title: string;
  meta: string;
  time: string;
  icon: HomeGoalIcon;
  tint: HomeGoalTint;
  /** Desktop: 'in 3h 20m', 'now', or 'all done'. */
  inLabel: string;
}

export type HomeState =
  /** No goals yet: Day 1, leading to the first goals. */
  | 'first-run'
  /** Goals, but nothing planned today. */
  | 'empty'
  | 'tasks';

export interface HomeView {
  state: HomeState;
  today: CivilDate;
  greeting: Greeting;
  sub: string;
  hero: { num: string; unit: string };
  sky: HomeSky;
  rows: HomeTaskRow[];
  done: number;
  total: number;
  upNext: HomeUpNext;
  /** Evening, ritual not done yet: Home offers it in place of up next. */
  offerEvening: boolean;
  /** 'An open afternoon' for the empty day. */
  openPart: string;
  /** Desktop header: 'Tuesday, 8 Dec · Week 50 · Day 36 of 84'. */
  desktopLine: string;
}

function dayPart(g: Greeting, variant: SkyVariant): string {
  if (variant === 'night') return 'evening';
  return g.rest;
}

export function homeView(data: Today, now: Date, place: SunPlace = { ...bengaluru, timezone: data.timezone }): HomeView {
  const today = data.day.day;
  const goals = data.goals;
  const tasks = data.day.tasks;
  const counted = tasks.filter((task) => !task.skipped);
  const done = counted.filter(isTaskDone).length;
  const total = counted.length;
  const sky = homeSky(tasks, goals, now, place);
  const { minutes } = localClock(now, place.timezone);
  const g = greeting(sky.variant, minutes);
  const state: HomeState = !goals.some((goal) => !goal.archived)
    ? 'first-run' : tasks.length === 0 ? 'empty' : 'tasks';

  let sub = homeSubLine(today, total, done);
  let hero = leftToday(total, done) ?? { num: 'Clear', unit: '' };
  const firstDay = data.phase?.day === 1;
  if (state === 'first-run' || firstDay) {
    sub = `${formatDayLong(today)} · a light first day`;
    hero = { num: 'Day 1', unit: '' };
  } else if (state === 'empty') {
    sub = `${formatDayLong(today)} · nothing planned yet`;
  }

  const next = data.up_next;
  const nextGoal = goalOf(goals, next?.goal_id);
  let inLabel = 'all done';
  if (next) inLabel = next.time ? nextInLabel(clockMinutes(next.time) - minutes) : 'now';
  const upNext: HomeUpNext = next ? {
    id: next.id,
    title: next.title,
    meta: upNextMeta(homeTaskMeta(next, goals, today)),
    time: next.time ? formatTaskTime(next.time) : 'any time',
    icon: homeGoalIcon(nextGoal),
    tint: homeGoalTint(nextGoal?.colour),
    inLabel,
  } : { ...nothingNext, icon: 'spark', tint: homeGoalTint(undefined), inLabel };

  const parts = [`${weekdayNames[weekdayIndex(today)]}, ${formatDayMonth(today)}`, weekLabel(today).split(' · ')[0]!];
  if (data.phase && data.phase.day > 0) parts.push(`Day ${data.phase.day} of ${data.phase.total_days}`);
  else if (data.phase && data.phase.start > today) parts.push(`${data.phase.name} starts ${formatDayMonth(data.phase.start)}`);

  return {
    state, today, greeting: g, sub, hero, sky,
    rows: tasks.map((task) => homeTaskRow(task, goals, today)),
    done, total, upNext,
    offerEvening: sky.variant === 'evening' && state !== 'first-run' && !data.evening?.completed_at,
    openPart: `An open ${dayPart(g, sky.variant)}`,
    desktopLine: parts.join(' · '),
  };
}

// ---- today's journal page ----

export interface HomePageSummary {
  written: boolean;
  /** Words in today's entry. */
  words: number;
  /** 'Not written yet.', '214 words so far.' */
  line: string;
}

/**
 * What Home's "Today's page" card says about today's journal entry.
 * Takes only the entry, so Plans needs nothing else from Journal.
 */
export function homePageSummary(day: { entry?: { text: string } } | undefined): HomePageSummary | undefined {
  if (!day) return undefined;
  const words = day.entry?.text.match(/[\p{L}\p{N}]+(?:['’][\p{L}\p{N}]+)*/gu)?.length ?? 0;
  return words > 0
    ? { written: true, words, line: `${words} ${words === 1 ? 'word' : 'words'} so far.` }
    : { written: false, words: 0, line: 'Not written yet.' };
}

// ---- desktop: the week's targets ----

export interface HomeWeekPace {
  label: string;
  dayOf: string;
  /** Where today sits in the week, 0…100, for the tick on each bar. */
  tick: number;
  rows: { title: string; value: string; percent: number; tint: HomeGoalTint }[];
}

export function homeWeekPace(week: Week, goals: Goal[], today: CivilDate): HomeWeekPace {
  const { day, of } = dayOfWeek(today);
  return {
    label: weekLabel(today),
    dayOf: `day ${day} of ${of}`,
    tick: Math.round(((day - 0.5) / of) * 100),
    rows: week.targets.map(({ target, score }) => ({
      title: target.title,
      value: `${score.achieved} of ${score.committed}`,
      percent: score.percent,
      tint: homeGoalTint(goalOf(goals, target.goal_id)?.colour),
    })),
  };
}

// ---- the task sheet ----

export interface TaskMoveOption { day: CivilDate; label: string }

/** The sheet's "Move to" choices: tomorrow, the day after (on weekdays), the weekend. */
export function taskMoveOptions(taskDay: CivilDate, today: CivilDate): TaskMoveOption[] {
  const out: TaskMoveOption[] = [];
  const add = (day: CivilDate, label: string) => {
    if (day !== taskDay && !out.some((o) => o.day === day)) out.push({ day, label });
  };
  if (taskDay !== today && daysBetween(today, taskDay) < 0) add(today, 'Today');
  const tomorrow = addDays(today, 1);
  add(tomorrow, 'Tomorrow');
  const after = addDays(today, 2);
  if (weekdayIndex(after) < 5) add(after, weekdayNames[weekdayIndex(after)]!);
  let saturday = addDays(today, (5 - weekdayIndex(today) + 7) % 7 || 7);
  if (saturday === tomorrow) saturday = addDays(saturday, 1);
  add(saturday, 'Weekend');
  return out.slice(0, 3);
}

export interface TaskSheetView {
  /** 'Moved from yesterday', if it was carried. */
  badge?: string;
  title: string;
  /** 'Today, Tuesday 8 Dec' or 'Thursday 10 Dec'. */
  dateLine: string;
  time: string;
  goal: string;
  tint?: HomeGoalTint;
  history: { text: string; mono: string; current: boolean }[];
  done: boolean;
  skipped: boolean;
  moves: TaskMoveOption[];
}

export function taskSheetView(task: Task, goals: Goal[], today: CivilDate): TaskSheetView {
  const goal = goalOf(goals, task.goal_id);
  const item = itemOf(goal, task.roadmap_item_id);
  const when = describeDay(task.day, today);
  const moved = task.moved_from_day ? movedFromLabel(task.moved_from_day, today) : undefined;
  const moves = task.moves ?? [];
  const short = (d: CivilDate) => weekdayShortNames[weekdayIndex(d)]!;
  const history = moves.length === 0 ? [] : [
    { text: 'Planned for ', mono: formatDayShort(moves[0]!.from), current: false },
    ...moves.map((m, i) => ({ text: 'Moved ', mono: `${short(m.from)} → ${short(m.to)}`, current: i === moves.length - 1 })),
  ];
  const view: TaskSheetView = {
    title: task.title,
    dateLine: ['Today', 'Tomorrow', 'Yesterday'].includes(when) ? `${when}, ${formatDayLong(task.day)}` : formatDayLong(task.day),
    time: task.time ? formatTaskTime(task.time) : 'Any time',
    goal: goal ? [goal.name, item?.title].filter(Boolean).join(' › ') : 'No goal',
    history,
    done: isTaskDone(task),
    skipped: task.skipped,
    moves: taskMoveOptions(task.day, today),
  };
  if (moved) view.badge = moved.charAt(0).toUpperCase() + moved.slice(1);
  if (goal) view.tint = homeGoalTint(goal.colour);
  return view;
}

/** A full task input from a task (the update replaces every field), with changes. */
export function taskInputFrom(task: Task, change: Partial<Schemas['PlansTaskInput']> = {}): Schemas['PlansTaskInput'] {
  const input: Schemas['PlansTaskInput'] = { day: task.day, title: task.title, notes: task.notes, units: task.units };
  if (task.short_label !== undefined) input.short_label = task.short_label;
  if (task.goal_id !== undefined) input.goal_id = task.goal_id;
  if (task.roadmap_item_id !== undefined) input.roadmap_item_id = task.roadmap_item_id;
  if (task.time !== undefined) input.time = task.time;
  if (task.duration !== undefined) input.duration = task.duration;
  return { ...input, ...change };
}

// ---- quick add ----

export interface QuickAddAdjust {
  day?: CivilDate;
  /** 'HH:MM', or '' to clear. */
  time?: string;
  /** A goal ID, or 0 for none. */
  goalId?: number;
  count?: number;
}

/** What tapping a chip cycles through (the QuickAdd board): days, times, goals, amounts. */
export function quickAddDayChoices(today: CivilDate): CivilDate[] {
  return [today, ...taskMoveOptions(today, today).map((o) => o.day)];
}
export const quickAddTimeChoices = ['07:30', '09:00', '12:30', '16:00', '18:00', '19:15', '21:30'] as const;

/** The value after `current` in `list`, wrapping; the first if `current` isn't there. */
export function nextChoice<T>(list: readonly T[], current: T | undefined): T {
  const i = current === undefined ? -1 : list.indexOf(current);
  return list[(i + 1) % list.length]!;
}

export interface QuickAddChip {
  kind: 'day' | 'time' | 'goal' | 'count';
  label: string;
  set: boolean;
  /** 'Day: Tomorrow. Tap to change' */
  aria: string;
  tint?: HomeGoalTint;
}

export interface QuickAddView {
  parsed: QuickAddResult;
  /** The title as understood ('Dijkstra'); '' when there is nothing to add. */
  title: string;
  chips: QuickAddChip[];
  /** 'Add to Tomorrow' */
  action: string;
  input?: Schemas['PlansTaskInput'];
  day: CivilDate;
  time?: string;
  goalId?: number;
  count?: number;
}

export function quickAddAdjustment(
  kind: QuickAddChip['kind'], view: QuickAddView, data: Pick<Today, 'goals'> & { today: CivilDate },
): QuickAddAdjust {
  switch (kind) {
    case 'day':
      return { day: nextChoice(quickAddDayChoices(data.today), view.day) };
    case 'time':
      return { time: nextChoice([...quickAddTimeChoices, ''], view.time ?? '') };
    case 'goal':
      return { goalId: nextChoice([...data.goals.filter((goal) => !goal.archived).map((goal) => goal.id), 0], view.goalId ?? 0) };
    case 'count':
      return { count: (view.count ?? 0) % 5 + 1 };
  }
}

export function quickAddView(text: string, data: Pick<Today, 'goals' | 'timezone'> & { today: CivilDate }, now: Date, adjust: QuickAddAdjust = {}): QuickAddView {
  const goals = data.goals.filter((goal) => !goal.archived);
  const parsed = parseQuickAdd(text, {
    now, timezone: data.timezone,
    goals: goals.map((goal) => ({ id: String(goal.id), name: goal.name, keywords: goal.roadmap.map((item) => item.title) })),
  });
  const day = adjust.day ?? parsed.day;
  const time = adjust.time !== undefined ? adjust.time || undefined : parsed.time;
  const goalId = adjust.goalId !== undefined ? adjust.goalId || undefined : parsed.goalId ? Number(parsed.goalId) : undefined;
  const goal = goalOf(goals, goalId);
  // The roadmap item the goal was recognised by ('graphs' → DSA › Graphs).
  const span = parsed.spans.find((s) => s.kind === 'goal')?.text.toLowerCase();
  const item = adjust.goalId === undefined && goal && span
    ? goal.roadmap.find((entry) => entry.title.toLowerCase() === span || entry.title.toLowerCase().includes(span)) : undefined;

  const chip = (kind: QuickAddChip['kind'], label: string, set: boolean): QuickAddChip => ({
    kind, label, set, aria: `${{ day: 'Day', time: 'Time', goal: 'Goal', count: 'Amount' }[kind]}: ${label}. Tap to change`,
  });
  const chips: QuickAddChip[] = [
    chip('day', describeDay(day, data.today), true),
    chip('time', time ? formatTaskTime(time) : 'Any time', !!time),
  ];
  if (goals.length) {
    const g = chip('goal', goal ? [goal.name, item?.title].filter(Boolean).join(' › ') : 'Untagged', !!goal);
    if (goal) g.tint = homeGoalTint(goal.colour);
    chips.push(g);
  }
  const amount = adjust.count ?? parsed.count;
  const count = amount !== undefined && parsed.unit ? countLabel(amount, parsed.unit) : undefined;
  if (count) chips.push(chip('count', count, true));

  const title = parsed.title;
  const view: QuickAddView = { parsed, title, chips, action: `Add to ${describeDay(day, data.today)}`, day };
  if (time) view.time = time;
  if (goal) view.goalId = goal.id;
  if (amount !== undefined && count) view.count = amount;
  if (title) {
    const input: Schemas['PlansTaskInput'] = { day, title: count ? `${title}, ${count}` : title };
    if (time) input.time = time;
    if (goal) input.goal_id = goal.id;
    if (item) input.roadmap_item_id = item.id;
    if (parsed.notes) input.notes = parsed.notes;
    Object.assign(input, quickAddAmount(parsed.unit, amount));
    view.input = input;
  }
  return view;
}
