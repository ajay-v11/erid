import type { QueryClient, QueryKey } from '@tanstack/react-query';
import type { Schemas } from '../api/client';
import { scorePercent } from './logic/week';

type Day = Schemas['PlansDay'];
type Week = Schemas['PlansWeek'];
type Task = Schemas['PlansTask'];
type Today = Schemas['PlansToday'];

export const plansKeys = {
  all: ['plans'] as const,
  today: ['plans', 'today'] as const,
  goals: ['plans', 'goals'] as const,
  goal: (id: number) => ['plans', 'goal', id] as const,
  goalActivity: (id: number, from: string, to: string) => ['plans', 'goal-activity', id, from, to] as const,
  task: (id: number) => ['plans', 'task', id] as const,
  day: (day: string) => ['plans', 'day', day] as const,
  week: (week: string) => ['plans', 'week', week] as const,
  month: (month: string) => ['plans', 'month', month] as const,
  phase: (id: number) => ['plans', 'phase', id] as const,
  currentPhase: ['plans', 'current-phase'] as const,
  ritual: (kind: Schemas['PlansRitualKind'], period: string) => ['plans', 'ritual', kind, period] as const,
  history: (from: string, to: string) => ['plans', 'history', from, to] as const,
};

export type TaskChange =
  | { kind: 'done'; id: number; done: boolean }
  | { kind: 'move'; id: number; day: string }
  | { kind: 'reorder'; day: string; ids: number[] };

type TaskView = Day | Week | Today | Task;

function isTaskView(key: QueryKey) {
  return key[0] === 'plans' && ['today', 'day', 'week', 'task'].some((kind) => key[1] === kind);
}

function findTask(view: TaskView, id: number): Task | undefined {
  if ('timezone' in view) return findTask(view.day, id) ?? findTask(view.tomorrow, id) ?? findTask(view.week, id);
  if ('days' in view) {
    for (const day of view.days) {
      const task = findTask(day, id);
      if (task) return task;
    }
    return undefined;
  }
  if ('tasks' in view) return view.tasks.find((task) => task.id === id);
  return view.id === id ? view : undefined;
}

function changeTask(task: Task, change: Exclude<TaskChange, { kind: 'reorder' }>, at: number): Task {
  if (change.kind === 'done') {
    if (change.done) return { ...task, done_at: task.done_at ?? at, skipped: false };
    const reopened = { ...task };
    delete reopened.done_at;
    return reopened;
  }
  if (task.day === change.day) return task;
  return {
    ...task, day: change.day, moved_from_day: task.day,
    ...(task.moves && { moves: [...task.moves, { from: task.day, to: change.day, at }] }),
  };
}

function adjustDay(day: Day, change: TaskChange, updated: Task | undefined, at: number): Day {
  let tasks = day.tasks;
  if (change.kind === 'reorder') {
    if (day.day !== change.day || tasks.length !== change.ids.length) return day;
    const byId = new Map(tasks.map((task) => [task.id, task]));
    if (new Set(change.ids).size !== tasks.length || change.ids.some((id) => !byId.has(id))) return day;
    tasks = change.ids.map((id, order) => ({ ...byId.get(id)!, order }));
  } else if (change.kind === 'done') {
    if (!tasks.some((task) => task.id === change.id)) return day;
    tasks = tasks.map((task) => task.id === change.id ? changeTask(task, change, at) : task);
  } else if (updated && day.day === change.day) {
    if (tasks.some((task) => task.id === change.id)) return day;
    const order = tasks.reduce((max, task) => Math.max(max, task.order), -1) + 1;
    tasks = [...tasks, { ...updated, order }];
  } else if (tasks.some((task) => task.id === change.id)) {
    tasks = tasks.filter((task) => task.id !== change.id);
  } else {
    return day;
  }
  const achieved = tasks.filter((task) => task.done_at !== undefined).length;
  const committed = tasks.length;
  return { ...day, tasks, score: { committed, achieved, percent: scorePercent({ committed, achieved }) ?? 0 } };
}

function adjustWeek(week: Week, change: TaskChange, updated: Task | undefined, at: number): Week {
  const days = week.days.map((day) => adjustDay(day, change, updated, at));
  if (change.kind !== 'move' || !week.placements.some((place) => place.task_id === change.id)) {
    return { ...week, days };
  }
  const placements = change.day >= week.start && change.day <= week.end
    ? week.placements.map((place) => place.task_id === change.id ? { ...place, day: change.day } : place)
    : week.placements.filter((place) => place.task_id !== change.id);
  return { ...week, days, placements };
}

function nextTask(tasks: Task[], timezone: string, at: number): Task | undefined {
  const now = new Intl.DateTimeFormat('en-GB', {
    timeZone: timezone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).format(at * 1000);
  const open = tasks.filter((task) => task.done_at === undefined && !task.skipped);
  const timed = open.filter((task) => task.time !== undefined)
    .sort((a, b) => a.time!.localeCompare(b.time!));
  return timed.find((task) => task.time! >= now) ?? open[0];
}

function adjustView(view: TaskView, change: TaskChange, updated: Task | undefined, at: number): TaskView {
  if ('timezone' in view) {
    const day = adjustDay(view.day, change, updated, at);
    const tomorrow = adjustDay(view.tomorrow, change, updated, at);
    const week = adjustWeek(view.week, change, updated, at);
    return { ...view, day, tomorrow, week, up_next: nextTask(day.tasks, view.timezone, at) };
  }
  if ('days' in view) return adjustWeek(view, change, updated, at);
  if ('tasks' in view) return adjustDay(view, change, updated, at);
  if (change.kind === 'reorder') {
    const order = change.ids.indexOf(view.id);
    return view.day === change.day && order >= 0 ? { ...view, order } : view;
  }
  return change.id === view.id ? changeTask(view, change, at) : view;
}

export async function optimisticTaskChange(qc: QueryClient, change: TaskChange, at: number) {
  const filter = { predicate: (query: { queryKey: QueryKey }) => isTaskView(query.queryKey) };
  await qc.cancelQueries(filter);
  const entries = qc.getQueriesData<TaskView>(filter);
  let moved: Task | undefined;
  if (change.kind === 'move') {
    for (const [, view] of entries) {
      if (!view) continue;
      const task = findTask(view, change.id);
      if (task) {
        // A task's history is loaded in its detail query, not day lists.
        const { moves: _moves, ...summary } = changeTask(task, change, at);
        moved = summary;
        break;
      }
    }
  }
  const snapshots = entries.flatMap(([key, view]) => {
    if (!view) return [];
    const optimistic = qc.setQueryData(key, adjustView(view, change, moved, at));
    return optimistic === view ? [] : [{ key, view, optimistic }];
  });
  return () => {
    for (const { key, view, optimistic } of snapshots) {
      if (qc.getQueryData(key) === optimistic) qc.setQueryData(key, view);
    }
  };
}
