import { describe, expect, it } from 'vitest';
import type { Schemas } from '../../../api/client';
import {
  appendEveningNote, arrangeTomorrow, checkinMoves, countTarget, goalResults, goalSummary, goalTargets, monthSetSections,
  monthTargets, moveTomorrowRow, moveTomorrowRowBefore, nextMonthKey, openReviewTasks, openRoadmapSections, openTasks,
  phaseDraft, phaseFormTargets, phaseTargets,
  phaseWeeks, plannedThings, quickTomorrow, sortTomorrowRows, storedChoices, storedTaskIds, targetCountTotal,
  taskMatchesTarget, toggleChoice, tomorrowRows, weekPlanDrafts, weekPlanRequest,
  type Choice, type Goal, type Task, type TomorrowRow,
} from './presentation';

const goal: Goal = {
  id: 1, name: 'DSA', colour: 'dsa', icon: 'code', order: 0, archived: false,
  progress: { committed: 0, achieved: 0, percent: 0 },
  roadmap: [
    { id: 10, goal_id: 1, title: 'Graphs', kind: 'topic', order: 0, progress: { committed: 0, achieved: 0, percent: 0 } },
    { id: 11, goal_id: 1, parent_id: 10, title: 'BFS', kind: 'topic', order: 1, progress: { committed: 0, achieved: 0, percent: 0 } },
  ],
};
const other: Goal = {
  ...goal, id: 2, name: 'Life', colour: 'life', order: 1,
  roadmap: [{ id: 20, goal_id: 2, title: 'Read', kind: 'topic', order: 0, progress: { committed: 0, achieved: 0, percent: 0 } }],
};

function task(id: number, day: string, patch: Partial<Task> = {}): Task {
  return { id, day, title: `Task ${id}`, notes: '', units: 1, skipped: false, order: 0, ...patch };
}

function today(day: string): Schemas['PlansToday'] {
  const empty: Schemas['PlansDay'] = {
    day, tasks: [], score: { committed: 0, achieved: 0, percent: 0 }, best_weekday_this_month: false,
  };
  return {
    timezone: 'Asia/Kolkata', day: { ...empty, tasks: [task(1, day), task(2, day)] },
    tomorrow: { ...empty, day: '2026-12-09' }, week: {
      week: '2026-W50', start: '2026-12-07', end: '2026-12-13', days: [], targets: [], placements: [],
      score: empty.score,
    }, month: {
      month: '2026-12', start: '2026-12-01', end: '2026-12-31', targets: [], score: empty.score,
    }, goals: [goal, other],
  };
}

describe('period keys', () => {
  it('moves from a month end to the next month key', () => {
    expect(nextMonthKey('2026-12-31')).toBe('2027-01');
    expect(nextMonthKey('2026-01-31')).toBe('2026-02');
  });

  it('reads the phase length from the search param, eight by default', () => {
    expect(phaseWeeks('4')).toBe(4);
    expect(phaseWeeks('52')).toBe(52);
    expect(phaseWeeks(null)).toBe(8);
    expect(phaseWeeks('')).toBe(8);
    expect(phaseWeeks('0')).toBe(8);
    expect(phaseWeeks('53')).toBe(8);
    expect(phaseWeeks('4.5')).toBe(8);
    expect(phaseWeeks('nope')).toBe(8);
  });
});

describe('stored evening answers', () => {
  const ritual: Schemas['PlansRitual'] = {
    kind: 'evening', period: '2026-12-08', updated_at: 1,
    answers: { choices: { 1: 'carry', 2: 'done', 3: 'nope', x: 'carry' }, carried: [1, 2, 'x'], added: [4] },
  };

  it('keeps only known choices on positive integer task ids', () => {
    expect(storedChoices(ritual)).toEqual({ 1: 'carry', 2: 'done' } satisfies Record<number, Choice>);
    expect(storedChoices(undefined)).toEqual({});
  });

  it('reads positive task ids from a saved list', () => {
    expect(storedTaskIds(ritual, 'carried')).toEqual([1, 2]);
    expect(storedTaskIds(ritual, 'added')).toEqual([4]);
    expect(storedTaskIds(undefined, 'added')).toEqual([]);
  });
});

describe('tomorrow rows', () => {
  const data = today('2026-12-08');
  data.tomorrow.tasks = [task(5, '2026-12-09', { time: '09:30' })];

  it('starts from tomorrow, then today’s carried tasks, then quick additions', () => {
    const rows = tomorrowRows(data, { 1: 'carry', 2: 'done' }, [{ day: '2026-12-09', title: 'Read' }]);
    expect(rows.map((row) => row.key)).toEqual(['task-5', 'task-1', 'new-0']);
    expect(rows[0]).toMatchObject({ id: 5, carried: false });
    expect(rows[1]).toMatchObject({ id: 1, carried: true });
    expect(rows[2]).toMatchObject({ task: { title: 'Read' } });
    expect(rows[2]?.id).toBeUndefined();
  });

  it('marks a task already moved from today as carried', () => {
    data.tomorrow.tasks = [task(7, '2026-12-09', { moved_from_day: '2026-12-08' })];
    const rows = tomorrowRows(data, { 7: 'carry' }, []);
    expect(rows[0]?.carried).toBe(true);
    data.tomorrow.tasks = [task(5, '2026-12-09', { time: '09:30' })];
  });

  it('sorts by time, untimed last, keeping typed order for ties', () => {
    const rows: TomorrowRow[] = [
      { key: 'a', task: { day: '2026-12-09', title: 'Late', time: '21:30' } },
      { key: 'b', task: { day: '2026-12-09', title: 'None' } },
      { key: 'c', task: { day: '2026-12-09', title: 'Morning', time: '07:30' } },
      { key: 'd', task: { day: '2026-12-09', title: 'Also none' } },
    ];
    expect(sortTomorrowRows(rows).map((row) => row.key)).toEqual(['c', 'a', 'b', 'd']);
  });

  it('omits, moves and drops rows without losing the rest', () => {
    const rows: TomorrowRow[] = ['a', 'b', 'c', 'd'].map((key) => ({ key, task: { day: '2026-12-09', title: key } }));
    expect(moveTomorrowRow(rows, 'c', -1)).toEqual(['a', 'c', 'b', 'd']);
    expect(moveTomorrowRow(rows, 'a', -1)).toEqual(['a', 'b', 'c', 'd']);
    expect(moveTomorrowRowBefore(rows, 'd', 'b')).toEqual(['a', 'd', 'b', 'c']);
    expect(moveTomorrowRowBefore(rows, 'd', 'nope')).toEqual(['a', 'b', 'c', 'd']);
    expect(moveTomorrowRowBefore(rows, 'a', 'b')).toEqual(['a', 'b', 'c', 'd']);
    const arranged = arrangeTomorrow(rows, ['d', 'a', 'missing'], { a: '07:30' }, ['b']);
    expect(arranged.map((row) => row.key)).toEqual(['d', 'a', 'c']);
    expect(arranged[1]?.task.time).toBe('07:30');
    expect(() => arrangeTomorrow(rows, ['d'], { c: '08:00' }, [])).not.toThrow();
  });
});

describe('quick additions', () => {
  const data = today('2026-12-08');
  it('parses a time, goal and note into tomorrow’s task', () => {
    const parsed = quickTomorrow('Read 20 pages at 9:30p', '2026-12-08', '2026-12-09', 'Asia/Kolkata', data.goals);
    expect('task' in parsed && parsed.task).toMatchObject({
      day: '2026-12-09', title: 'Read 20 pages', time: '21:30',
    });
  });

  it('refuses a day other than tomorrow and an empty title', () => {
    expect(quickTomorrow('Call mom tomorrow', '2026-12-08', '2026-12-09', 'Asia/Kolkata', [])).toMatchObject({ task: { title: 'Call mom' } });
    expect(quickTomorrow('Push day Friday', '2026-12-08', '2026-12-09', 'Asia/Kolkata', [])).toEqual({ error: 'Choose a task for tomorrow.' });
    expect(quickTomorrow('   ', '2026-12-08', '2026-12-09', 'Asia/Kolkata', [])).toEqual({ error: 'Give the task a short name.' });
  });

  it('attaches a matching goal and counts minutes as a duration', () => {
    const parsed = quickTomorrow('graph 45 min', '2026-12-08', '2026-12-09', 'Asia/Kolkata', data.goals);
    expect('task' in parsed && parsed.task).toMatchObject({ goal_id: 1, duration: 45 });
    expect('task' in parsed && parsed.task?.units).toBeUndefined();
  });

  it('never writes a count into units and a time into both', () => {
    const counted = quickTomorrow('graphs 3 problems', '2026-12-08', '2026-12-09', 'Asia/Kolkata', data.goals);
    expect('task' in counted && counted.task?.units).toBe(3);
    expect('task' in counted && counted.task?.duration).toBeUndefined();
    const hours = quickTomorrow('graph 2 hours', '2026-12-08', '2026-12-09', 'Asia/Kolkata', data.goals);
    expect('task' in hours && hours.task?.duration).toBe(120);
    expect('task' in hours && hours.task?.units).toBeUndefined();
  });
});

describe('evening choices', () => {
  it('clears a choice when the same answer is tapped again', () => {
    expect(toggleChoice({}, 4, 'done')).toEqual({ 4: 'done' });
    expect(toggleChoice({ 4: 'done' }, 4, 'done')).toEqual({});
    expect(toggleChoice({ 4: 'done' }, 4, 'carry')).toEqual({ 4: 'carry' });
  });

  it('keeps a task marked done in the ritual out of “Not yet”', () => {
    const tasks = [task(1, '2026-12-08'), task(2, '2026-12-08', { done_at: 5 }), task(3, '2026-12-08', { skipped: true })];
    expect(openReviewTasks(tasks, {}).map(({ id }) => id)).toEqual([1]);
    expect(openReviewTasks(tasks, { 1: 'done' })).toEqual([]);
    expect(openReviewTasks(tasks, { 1: 'carry' }).map(({ id }) => id)).toEqual([1]);
  });

  it('words the saved plan’s count', () => {
    expect(plannedThings(1)).toBe('One thing');
    expect(plannedThings(4)).toBe('Four things');
    expect(plannedThings(12)).toBe('12 things');
  });
});

describe('check-in moves', () => {
  const week = [
    task(1, '2026-12-09'), task(2, '2026-12-11'), task(3, '2026-12-12'),
    task(4, '2026-12-10', { done_at: 1 }), task(5, '2026-12-08', { skipped: true }),
  ];

  it('gathers still-open work into the coming weekend', () => {
    expect(checkinMoves(week, '2026-12-13', '2026-12-10', 'weekend')).toEqual([
      { id: 1, from: '2026-12-09', day: '2026-12-12' },
      { id: 2, from: '2026-12-11', day: '2026-12-12' },
    ]);
  });

  it('leaves a Sunday check-in on Sunday rather than moving work backwards', () => {
    expect(checkinMoves(week, '2026-12-13', '2026-12-13', 'weekend')).toEqual([
      { id: 1, from: '2026-12-09', day: '2026-12-13' },
      { id: 2, from: '2026-12-11', day: '2026-12-13' },
      { id: 3, from: '2026-12-12', day: '2026-12-13' },
    ]);
  });

  it('spills everything open into the Monday after the week', () => {
    expect(checkinMoves(week, '2026-12-13', '2026-12-10', 'spill')).toEqual([
      { id: 1, from: '2026-12-09', day: '2026-12-14' },
      { id: 2, from: '2026-12-11', day: '2026-12-14' },
      { id: 3, from: '2026-12-12', day: '2026-12-14' },
    ]);
  });

  it('ignores done and skipped tasks and leaves the empty list alone', () => {
    expect(checkinMoves([], '2026-12-13', '2026-12-10', 'spill')).toEqual([]);
    expect(openTasks(week).map(({ id }) => id)).toEqual([1, 2, 3]);
  });
});

describe('week targets', () => {
  it('matches tasks to a goal or to a roadmap branch', () => {
    const target = countTarget(goal);
    expect(taskMatchesTarget(task(1, '2026-12-09', { goal_id: 1 }), target, [goal])).toBe(true);
    expect(taskMatchesTarget(task(1, '2026-12-09', { goal_id: 2 }), target, [goal])).toBe(false);
    const branch = countTarget(goal, goal.roadmap[0]);
    expect(taskMatchesTarget(task(1, '2026-12-09', { goal_id: 1, roadmap_item_id: 11 }), branch, [goal])).toBe(true);
    expect(taskMatchesTarget(task(1, '2026-12-09', { goal_id: 1, roadmap_item_id: 20 }), branch, [goal])).toBe(false);
    const roadmapMetric = { ...target, metric: 'roadmap_items' as const };
    expect(taskMatchesTarget(task(1, '2026-12-09', { goal_id: 1 }), roadmapMetric, [goal])).toBe(false);
  });

  it('adds up the counts for the header', () => {
    expect(targetCountTotal([countTarget(goal, undefined, 10), countTarget(other, undefined, 3)])).toBe(13);
    expect(countTarget(goal, undefined, 0).count).toBe(0);
    expect(targetCountTotal([])).toBe(0);
  });

  it('suggests phase targets from roadmap weekly counts, then what is left', () => {
    const weekly: Goal = {
      ...goal,
      roadmap: [{ ...goal.roadmap[0]!, weekly_target: 2 }, goal.roadmap[1]!],
    };
    expect(phaseTargets([weekly], [1], 4)).toEqual([
      { goal_id: 1, title: 'Graphs', roadmap_item_id: 10, count: 8, metric: 'tasks' },
    ]);
    expect(phaseTargets([goal, other], [1, 2], 4)).toEqual([
      { goal_id: 1, title: 'DSA', roadmap_item_id: undefined, count: 2, metric: 'roadmap_items' },
      { goal_id: 2, title: 'Life', roadmap_item_id: undefined, count: 1, metric: 'roadmap_items' },
    ]);
    expect(phaseTargets([other], [], 4)).toEqual([]);
  });

  it('prefills a waiting phase and keeps its targets unless goals or length change', () => {
    const kept = { goal_id: 1, title: 'Graphs', roadmap_item_id: 10, count: 5, metric: 'tasks' as const };
    const score = { committed: 5, achieved: 0, percent: 0 };
    const phase: Schemas['PlansPhase'] = {
      id: 7, name: 'Winter', start: '2026-12-28', end: '2027-01-24', weeks: 4, day: 0, total_days: 28, score,
      targets: [{ target: kept, score }, { target: { ...kept, roadmap_item_id: 11, title: 'BFS' }, score }],
    };
    expect(phaseDraft(phase)).toEqual({ name: 'Winter', start: '2026-12-28', weeks: 4, selected: [1] });
    expect(phaseFormTargets([goal, other], [1], 4, phase)).toEqual([kept, { ...kept, roadmap_item_id: 11, title: 'BFS' }]);
    expect(phaseFormTargets([goal, other], [1], 8, phase)).toEqual(phaseTargets([goal, other], [1], 8));
    expect(phaseFormTargets([goal, other], [1, 2], 4, phase)).toEqual(phaseTargets([goal, other], [1, 2], 4));
    expect(phaseFormTargets([goal], [1], 4)).toEqual(phaseTargets([goal], [1], 4));
  });
});

describe('week plan targets', () => {
  const graphs = countTarget(goal, goal.roadmap[0], 6);
  const gym = { goal_id: 2, title: 'Gym sessions', count: 3, metric: 'tasks' as const };
  const empty = countTarget(other, undefined, 0);

  it('drops zeroed targets and moves placements onto the kept indexes', () => {
    const drafts = [
      { day: '2026-12-09', target_index: 0, task_id: 5 },
      { day: '2026-12-10', target_index: 1, task_id: 6 },
      { day: '2026-12-10', target_index: 2, task_id: 7 },
    ];
    expect(weekPlanRequest([graphs, empty, gym], drafts)).toEqual({
      targets: [graphs, gym],
      placements: [
        { day: '2026-12-09', target_index: 0, task_id: 5 },
        { day: '2026-12-10', target_index: 1, task_id: 7 },
      ],
    });
    expect(weekPlanRequest([empty], [{ day: '2026-12-09', target_index: 0, task_id: 5 }]))
      .toEqual({ targets: [], placements: [] });
  });

  it('puts saved placements back on the screen’s target list', () => {
    const targets = [graphs, empty, gym];
    const kept = [graphs, gym];
    expect(weekPlanDrafts([
      { day: '2026-12-09', target_index: 0, task_id: 5 },
      { day: '2026-12-10', target_index: 1, task_id: 7 },
      { day: '2026-12-10', target_index: 4, task_id: 8 },
    ], kept, targets)).toEqual([
      { day: '2026-12-09', target_index: 0, task_id: 5 },
      { day: '2026-12-10', target_index: 2, task_id: 7 },
    ]);
  });
});

describe('month set', () => {
  const fitness: Goal = {
    ...other, id: 3, name: 'Fitness', colour: 'fit', icon: 'dumbbell',
    roadmap: [{ id: 30, goal_id: 3, title: 'Push', kind: 'topic', order: 0, weekly_target: 2, progress: { committed: 0, achieved: 0, percent: 0 } }],
  };

  it('assembles counts per goal and chosen roadmap items, ignoring archived goals', () => {
    expect(monthTargets([goal, { ...other, archived: true }], { 1: 12 }, [10])).toEqual([
      { goal_id: 1, title: 'DSA', roadmap_item_id: undefined, count: 12, metric: 'tasks' },
      { goal_id: 1, title: 'Graphs', roadmap_item_id: 10, count: 1, metric: 'roadmap_items', item_kind: 'topic' },
    ]);
    expect(monthTargets([goal], {}, [])).toEqual([]);
  });

  it('counts a chosen section once, by its own kind, not each topic inside it', () => {
    const sectioned: Goal = { ...goal, roadmap: [{ ...goal.roadmap[0]!, kind: 'section' }, goal.roadmap[1]!] };
    expect(monthTargets([sectioned], {}, [10])).toEqual([
      { goal_id: 1, title: 'Graphs', roadmap_item_id: 10, count: 1, metric: 'roadmap_items', item_kind: 'section' },
    ]);
  });

  it('offers chips to roadmap goals and a stepper to a sessions goal with a split', () => {
    const done: Goal = { ...goal, id: 4, name: 'Reading', roadmap: [{ ...goal.roadmap[0]!, id: 40, done_at: 3 }] };
    const sections = monthSetSections([goal, fitness, done]);
    expect(sections.chips.map(({ name }) => name)).toEqual(['DSA']);
    expect(sections.steppers.map(({ name }) => name)).toEqual(['Fitness', 'Reading']);
  });

  it('offers open top-level sections, and summarizes a goal row with the first three', () => {
    const row = (id: number, title: string, extra: Partial<Schemas['PlansRoadmapItem']> = {}): Schemas['PlansRoadmapItem'] => ({
      id, goal_id: 5, title, kind: 'section', order: id, progress: { committed: 0, achieved: 0, percent: 0 }, ...extra,
    });
    const sectioned: Goal = {
      ...goal, id: 5, name: 'DSA', roadmap: [
        row(50, 'Graphs', { done_at: 9 }),
        row(51, 'BFS', { parent_id: 50, kind: 'topic' }),
        row(52, '1-D DP'),
        row(53, 'Climbing Stairs', { parent_id: 52, kind: 'topic' }),
        row(54, '2-D DP'),
        row(55, 'Greedy'),
        row(56, 'Intervals'),
      ],
    };
    expect(monthSetSections([sectioned]).chips.map(({ name }) => name)).toEqual(['DSA']);
    expect(openRoadmapSections(sectioned).map(({ title }) => title)).toEqual(['1-D DP', '2-D DP', 'Greedy', 'Intervals']);
    expect(goalSummary(sectioned)).toBe('1-D DP, 2-D DP, Greedy');
    expect(goalSummary(sectioned, 4)).toBe('1-D DP, 2-D DP, Greedy, Intervals');
    expect(goalSummary({ ...sectioned, roadmap: sectioned.roadmap.map((item) => ({ ...item, done_at: 1 })) })).toBe('');
  });
});

function target(target: Schemas['PlansTargetInput'], committed: number, achieved: number): Schemas['PlansTarget'] {
  return { target, score: { committed, achieved, percent: committed ? Math.round(achieved / committed * 100) : 0 } };
}

describe('goal results', () => {
  it('averages per-goal percentages and rolls up counts', () => {
    const groups = goalTargets([
      target({ goal_id: 1, title: 'Graphs', count: 10, metric: 'tasks', unit: 'sessions' }, 10, 7),
      target({ goal_id: 1, title: 'BFS', count: 4, metric: 'tasks', unit: 'sessions' }, 4, 4),
    ]);
    expect(groups).toHaveLength(1);
    expect(groups[0]?.percent).toBe(85);
    const [result] = goalResults([
      target({ goal_id: 1, title: 'Graphs', count: 10, metric: 'tasks', unit: 'sessions' }, 10, 7),
      target({ goal_id: 1, title: 'BFS', count: 4, metric: 'tasks', unit: 'sessions' }, 4, 4),
    ], [goal]);
    expect(result).toMatchObject({ achieved: 11, committed: 14, unit: 'sessions', percent: 85, detail: 'Graphs, BFS' });
    expect(result?.goal?.name).toBe('DSA');
  });

  it('uses the target notes or a plain remaining-count line', () => {
    const [withNotes] = goalResults([
      target({ goal_id: 1, title: 'Read', count: 2, metric: 'tasks', notes: 'One still open' }, 2, 1),
    ], []);
    expect(withNotes).toMatchObject({ percent: 50, detail: 'One still open', achieved: 1, committed: 2 });
    const [plain] = goalResults([target({ goal_id: 2, title: 'Books', count: 2, metric: 'tasks' }, 2, 1)], [other]);
    expect(plain?.detail).toBe('1 item is still open');
    const [done] = goalResults([target({ goal_id: 1, title: 'Graphs', count: 4, metric: 'roadmap_items' }, 4, 4)], [goal]);
    expect(done).toMatchObject({ percent: 100, unit: 'sections', detail: 'All done' });
  });

  it('keeps a zero-committed target from turning the percentage into NaN', () => {
    const [result] = goalResults([target({ goal_id: 1, title: 'Empty', count: 0, metric: 'tasks' }, 0, 0)], []);
    expect(result).toMatchObject({ percent: 100, achieved: 0, committed: 0, detail: 'Nothing committed' });
    expect(Number.isNaN(goalTargets([target({ goal_id: 1, title: 'Empty', count: 0, metric: 'tasks' }, 0, 0)])[0]?.percent)).toBe(false);
  });
});

describe('evening note', () => {
  it('appends one line to a page without repeating it', () => {
    expect(appendEveningNote('', ' A good finish. ')).toBe('A good finish.');
    expect(appendEveningNote('Morning.', 'A good finish.')).toBe('Morning.\n\nA good finish.');
    expect(appendEveningNote('Morning.\n\nA good finish.', 'A good finish.')).toBe('Morning.\n\nA good finish.');
    expect(appendEveningNote('Morning.', '   ')).toBe('Morning.');
  });
});
