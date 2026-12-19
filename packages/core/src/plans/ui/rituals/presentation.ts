import type { Schemas } from '../../../api/client';
import {
  addDays, countLabel, countWord, parseQuickAdd, quickAddAmount, scorePercent, weekdayIndex, zonedInstant,
} from '../../logic';
import { goalFlavour } from '../plans/goalStyle';

export type Goal = Schemas['PlansGoal'];
export type Target = Schemas['PlansTargetInput'];
export type Task = Schemas['PlansTask'];
export type TaskInput = Schemas['PlansTaskInput'];
export type Ritual = Schemas['PlansRitual'];
export type Choice = 'done' | 'carry' | 'let-go';
export type Choices = Record<number, Choice>;
export type TomorrowRow = { key: string; id?: number; task: TaskInput; carried?: boolean };

/** One placement on the week plan screen, while it is still being drafted. */
export interface PlacedDraft {
  day: string;
  target_index: number;
  task_id?: number;
  newTask?: TaskInput;
}

export function nextMonthKey(end: string) {
  return addDays(end, 1).slice(0, 7);
}

export function openTasks(tasks: Task[]) {
  return tasks.filter((task) => !task.done_at && !task.skipped);
}

/** The evening's "Not yet": open tasks the owner has not just marked done in the ritual. */
export function openReviewTasks(tasks: Task[], choices: Choices) {
  return openTasks(tasks).filter((task) => choices[task.id] !== 'done');
}

/** Tapping a chosen answer again clears it, so a mistake can be undone before saving. */
export function toggleChoice(choices: Choices, id: number, choice: Choice): Choices {
  const next = { ...choices };
  if (next[id] === choice) delete next[id];
  else next[id] = choice;
  return next;
}

/** 'Four things' on the saved plan, or 'One thing'. */
export function plannedThings(count: number): string {
  const word = countWord(count);
  return `${word.charAt(0).toUpperCase()}${word.slice(1)} ${count === 1 ? 'thing' : 'things'}`;
}

export function storedChoices(ritual?: Ritual): Choices {
  const raw = ritual?.answers.choices;
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {};
  const choices: Choices = {};
  for (const [id, choice] of Object.entries(raw)) {
    if (/^[1-9]\d*$/.test(id) && (choice === 'done' || choice === 'carry' || choice === 'let-go')) {
      choices[Number(id)] = choice;
    }
  }
  return choices;
}

export function storedTaskIds(ritual: Ritual | undefined, key: 'carried' | 'added') {
  const raw = ritual?.answers[key];
  return Array.isArray(raw) ? raw.filter((id): id is number => Number.isSafeInteger(id) && id > 0) : [];
}

export function tomorrowRows(today: Schemas['PlansToday'], choices: Choices, additions: TaskInput[]): TomorrowRow[] {
  const carry = openTasks(today.day.tasks).filter((task) => choices[task.id] === 'carry');
  return [
    ...today.tomorrow.tasks.map((task) => ({ key: `task-${task.id}`, id: task.id, task, carried: choices[task.id] === 'carry' && task.moved_from_day === today.day.day })),
    ...carry.map((task) => ({ key: `task-${task.id}`, id: task.id, task, carried: true })),
    ...additions.map((task, index) => ({ key: `new-${index}`, task })),
  ];
}

export function arrangeTomorrow(rows: TomorrowRow[], order: string[], times: Record<string, string>, omitted: string[]) {
  const byKey = new Map(rows.map((row) => [row.key, row]));
  return [...new Set([...order, ...byKey.keys()])].flatMap((key) => {
    const row = byKey.get(key);
    if (!row || omitted.includes(key)) return [];
    return [{ ...row, task: key in times ? { ...row.task, time: times[key] || undefined } : row.task }];
  });
}

export function moveTomorrowRow(rows: TomorrowRow[], key: string, offset: -1 | 1) {
  const order = rows.map((row) => row.key);
  const from = order.indexOf(key);
  const to = from + offset;
  if (from < 0 || to < 0 || to >= order.length) return order;
  [order[from], order[to]] = [order[to]!, order[from]!];
  return order;
}

/** Insert one row before another (drag and drop); an unknown target appends. */
export function moveTomorrowRowBefore(rows: TomorrowRow[], key: string, before?: string) {
  const keys = rows.map((row) => row.key);
  if (!keys.includes(key) || key === before) return keys;
  const order = keys.filter((item) => item !== key);
  const at = before ? order.indexOf(before) : -1;
  if (at < 0) order.push(key);
  else order.splice(at, 0, key);
  return order;
}

/** Tomorrow's list in clock order; a time is more useful than the order it was typed in. */
export function sortTomorrowRows(rows: TomorrowRow[]) {
  return rows.map((row, index) => ({ row, index }))
    .sort((a, b) => (a.row.task.time ?? '24:00').localeCompare(b.row.task.time ?? '24:00') || a.index - b.index)
    .map(({ row }) => row);
}

/** Sum of the week's target counts ('19 targets' on the header). */
export function targetCountTotal(targets: Target[]) {
  return targets.reduce((total, target) => total + target.count, 0);
}

/**
 * What the week plan saves: targets with a count, and the placements moved onto
 * those kept targets' new indexes (a zeroed target no longer holds a place).
 */
export function weekPlanRequest(targets: Target[], drafts: PlacedDraft[]) {
  const kept = targets.filter(({ count }) => count > 0);
  const placements = drafts.flatMap((draft): PlacedDraft[] => {
    const target = targets[draft.target_index];
    const index = target ? kept.indexOf(target) : -1;
    return target?.count && index >= 0 ? [{ ...draft, target_index: index }] : [];
  });
  return { targets: kept, placements };
}

/** After a save: the server's placements, re-indexed onto the screen's target list. */
export function weekPlanDrafts(placements: PlacedDraft[], kept: Target[], targets: Target[]): PlacedDraft[] {
  return placements.flatMap((draft) => {
    const target = kept[draft.target_index];
    const index = target ? targets.indexOf(target) : -1;
    return index >= 0 ? [{ ...draft, target_index: index }] : [];
  });
}

/** The month's targets from the screen: a count per goal, and chosen roadmap items. */
export function monthTargets(goals: Goal[], counts: Record<number, number>, roadmapIds: number[]): Target[] {
  return goals.filter((goal) => !goal.archived).flatMap((goal): Target[] => [
    ...(counts[goal.id] ? [countTarget(goal, undefined, counts[goal.id])] : []),
    // A chosen section is one completion: the section itself. Without the kind
    // filter the server credits every finished topic inside it, so the first
    // topic would already read 1 of 1.
    ...goal.roadmap.filter((item) => roadmapIds.includes(item.id))
      .map((item): Target => ({ ...countTarget(goal, item), metric: 'roadmap_items', item_kind: item.kind })),
  ]);
}

/** A goal's open top-level roadmap rows: the sections of a sectioned roadmap, or a flat list's items. */
export function openRoadmapSections(goal: Goal): Schemas['PlansRoadmapItem'][] {
  const ids = new Set(goal.roadmap.map((item) => item.id));
  return [...goal.roadmap]
    .sort((a, b) => a.order - b.order || a.id - b.id)
    .filter((item) => (!item.parent_id || !ids.has(item.parent_id)) && !item.done_at);
}

/** '1-D DP, 2-D DP, Greedy': the first few open sections, for a goal row. */
export function goalSummary(goal: Goal, shown = 3): string {
  return openRoadmapSections(goal).slice(0, shown).map((item) => item.title).join(', ');
}

/**
 * How the month set screen offers a goal: a roadmap goal with open sections
 * picks them as chips (the MonthSet board's "DSA sections"); a sessions goal,
 * or a roadmap goal with nothing open, gets a count stepper ("Gym sessions").
 */
export function monthSetSections(goals: Goal[]): { chips: Goal[]; steppers: Goal[] } {
  const active = goals.filter((goal) => !goal.archived);
  const chips = active.filter((goal) => goalFlavour(goal) === 'roadmap' && openRoadmapSections(goal).length > 0);
  return { chips, steppers: active.filter((goal) => !chips.includes(goal)) };
}

/** Weeks from the ?weeks= search param; the board's eight when it is missing or out of range. */
export function phaseWeeks(value: string | null | undefined): number {
  const weeks = Number(value);
  return value && Number.isInteger(weeks) && weeks >= 1 && weeks <= 52 ? weeks : 8;
}

export function appendEveningNote(entry: string, note: string) {
  const line = note.trim();
  const page = entry.trimEnd();
  if (!line || page === line || page.endsWith(`\n\n${line}`)) return entry;
  return page ? `${page}\n\n${line}` : line;
}

export function quickTomorrow(text: string, today: string, tomorrow: string, timezone: string, goals: Goal[]) {
  const parsed = parseQuickAdd(text, {
    now: zonedInstant(today, 12 * 60, timezone), timezone,
    goals: goals.filter((goal) => !goal.archived).map((goal) => ({
      id: String(goal.id), name: goal.name, keywords: goal.roadmap.map((item) => item.title),
    })),
  });
  if (parsed.spans.some(({ kind }) => kind === 'day') && parsed.day !== tomorrow) {
    return { error: 'Choose a task for tomorrow.' } as const;
  }
  const count = parsed.count && parsed.unit ? countLabel(parsed.count, parsed.unit) : '';
  const title = [parsed.title || count, parsed.title && count].filter(Boolean).join(' ');
  if (!title || title.length > 240) return { error: 'Give the task a short name.' } as const;
  return {
    task: {
      day: tomorrow, title, time: parsed.time, goal_id: parsed.goalId ? Number(parsed.goalId) : undefined,
      notes: parsed.notes,
      ...quickAddAmount(parsed.unit, parsed.count),
    } satisfies TaskInput,
  } as const;
}

export function checkinMoves(tasks: Task[], end: string, today: string, choice: 'weekend' | 'spill') {
  const saturday = addDays(end, -1);
  return openTasks(tasks).flatMap((task) => {
    const day = choice === 'spill' ? addDays(end, 1) : today > saturday ? end : saturday;
    return task.day < day || (choice === 'spill' && task.day !== day) ? [{ id: task.id, from: task.day, day }] : [];
  });
}

export function taskMatchesTarget(task: Task, target: Target, goals: Goal[]) {
  if (task.goal_id !== target.goal_id || target.metric === 'roadmap_items') return false;
  if (!target.roadmap_item_id) return true;
  const roadmap = goals.find(({ id }) => id === target.goal_id)?.roadmap ?? [];
  let id = task.roadmap_item_id;
  while (id) {
    if (id === target.roadmap_item_id) return true;
    id = roadmap.find((item) => item.id === id)?.parent_id;
  }
  return false;
}

export function goalTargets(targets: Schemas['PlansTarget'][]) {
  const grouped = new Map<number, Schemas['PlansTarget'][]>();
  for (const target of targets) {
    const group = grouped.get(target.target.goal_id) ?? [];
    group.push(target);
    grouped.set(target.target.goal_id, group);
  }
  return [...grouped.entries()].map(([id, rows]) => ({
    id, rows,
    percent: scorePercent({
      achieved: rows.reduce((total, { score }) => total + (score.committed > 0 ? Math.min(1, score.achieved / score.committed) : 1), 0),
      committed: rows.length,
    }) ?? 0,
  }));
}

export interface GoalResult {
  id: number; goal?: Goal; rows: Schemas['PlansTarget'][]; achieved: number; committed: number;
  unit?: string; percent: number; detail: string;
}

/**
 * One row per goal on a month or phase review: totals, a unit when every target
 * agrees on one, and a quiet detail line (the target titles, or what is left).
 */
export function goalResults(targets: Schemas['PlansTarget'][], goals: Goal[]): GoalResult[] {
  return goalTargets(targets).map(({ id, rows, percent }) => {
    const achieved = rows.reduce((total, { score }) => total + score.achieved, 0);
    const committed = rows.reduce((total, { score }) => total + score.committed, 0);
    const units = new Set(rows.map(({ target }) => target.unit ?? (target.metric === 'roadmap_items' ? 'sections' : ''))
      .filter(Boolean));
    const only = rows.length === 1 ? rows[0]!.target : undefined;
    const detail = rows.length > 1 ? rows.map(({ target }) => target.title).join(', ')
      : only?.notes || (committed === 0 ? 'Nothing committed'
        : achieved >= committed ? 'All done' : `${committed - achieved} ${committed - achieved === 1 ? 'item is' : 'items are'} still open`);
    return {
      id, goal: goals.find((goal) => goal.id === id), rows, achieved, committed,
      unit: units.size === 1 ? [...units][0] : undefined,
      percent, detail,
    };
  });
}

export function countTarget(goal: Goal, item?: Goal['roadmap'][number], count = 1): Target {
  return { goal_id: goal.id, title: item?.title ?? goal.name, roadmap_item_id: item?.id, count, metric: 'tasks' };
}

export function phaseTargets(goals: Goal[], selected: number[], weeks: number): Target[] {
  return goals.filter((goal) => selected.includes(goal.id)).flatMap((goal): Target[] => {
    const suggested = goal.roadmap.filter((item) => !item.done_at && item.weekly_target);
    if (suggested.length) return suggested.map((item) => countTarget(goal, item, Math.min(10000, item.weekly_target! * weeks)));
    const remaining = goal.roadmap.filter((item) => !item.done_at).length;
    return remaining ? [{ ...countTarget(goal, undefined, remaining), metric: 'roadmap_items' }] : [countTarget(goal)];
  });
}

/** The phase form, prefilled from a waiting phase when changing it. */
export interface PhaseDraft { name: string; start: string; weeks: number; selected: number[] }

export function phaseDraft(phase: Schemas['PlansPhase']): PhaseDraft {
  return { name: phase.name, start: phase.start, weeks: phase.weeks, selected: [...new Set(phase.targets.map((t) => t.target.goal_id))] };
}

/**
 * Targets for a phase write. A change that keeps the same goals and length
 * keeps the phase's targets as they were; otherwise they are drawn again.
 */
export function phaseFormTargets(goals: Goal[], selected: number[], weeks: number, original?: Schemas['PlansPhase']): Target[] {
  if (original) {
    const was = phaseDraft(original);
    const same = was.weeks === weeks && was.selected.length === selected.length && selected.every((id) => was.selected.includes(id));
    if (same) return original.targets.map((t) => t.target);
  }
  return phaseTargets(goals, selected, weeks);
}

export function dayLetter(date: string) {
  return 'MTWTFSS'[weekdayIndex(date)];
}

