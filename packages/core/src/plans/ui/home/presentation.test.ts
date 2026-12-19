import { describe, expect, it } from 'vitest';
import type { Schemas } from '../../../api/client';
import {
  homeArcPath, homeGoalIcon, homeGoalTint, homePageSummary, homeView, homeWeekPace, nextChoice, quickAddAdjustment, quickAddDayChoices, quickAddTimeChoices, quickAddView, taskInputFrom,
  taskMoveOptions, taskSheetView,
} from './presentation';

type Task = Schemas['PlansTask'];
type Today = Schemas['PlansToday'];

const score = (committed: number, achieved: number) => ({ committed, achieved, percent: committed ? Math.round((achieved / committed) * 100) : 0 });
const goals: Schemas['PlansGoal'][] = [
  { id: 1, name: 'DSA', colour: 'dsa', icon: 'graph', order: 0, archived: false, progress: score(0, 0),
    roadmap: [{ id: 11, goal_id: 1, title: 'Graphs', kind: 'topic', order: 0, progress: score(0, 0) }] },
  { id: 2, name: 'Gym', colour: 'fit', icon: 'dumbbell', order: 1, archived: false, progress: score(0, 0), roadmap: [] },
  { id: 3, name: 'Life', colour: '#6FA8FF', icon: 'book', order: 2, archived: false, progress: score(0, 0), roadmap: [] },
];
const task = (over: Partial<Task> & Pick<Task, 'id' | 'title'>): Task => ({
  day: '2026-12-08', notes: '', units: 1, skipped: false, order: over.id, ...over,
});
const tasks: Task[] = [
  task({ id: 1, title: 'BFS & DFS, 3 problems', goal_id: 1, roadmap_item_id: 11, time: '07:30', done_at: 1 }),
  task({ id: 2, title: 'Revise topological sort', goal_id: 1, time: '16:00', duration: 15 }),
  task({ id: 3, title: 'Push day', goal_id: 2, time: '19:15', moved_from_day: '2026-12-07' }),
  task({ id: 4, title: 'Read 20 pages', goal_id: 3, time: '21:30' }),
];
const week: Schemas['PlansWeek'] = {
  week: '2026-W50', start: '2026-12-07', end: '2026-12-13', placements: [], days: [], score: score(14, 4),
  targets: [
    { target: { goal_id: 1, title: 'Graph problems', count: 10, metric: 'tasks' }, score: score(10, 3) },
    { target: { goal_id: 2, title: 'Gym', count: 3, metric: 'tasks' }, score: score(3, 1) },
  ],
};
const today = (over: Partial<Today> = {}): Today => ({
  timezone: 'Asia/Kolkata',
  day: { day: '2026-12-08', tasks, score: score(4, 1), best_weekday_this_month: false },
  tomorrow: { day: '2026-12-09', tasks: [], score: score(0, 0), best_weekday_this_month: false },
  week, month: { month: '2026-12', start: '2026-12-01', end: '2026-12-31', targets: [], score: score(0, 0) },
  goals, up_next: tasks[1], ...over,
});
// 12:40 in Bengaluru on Tuesday 8 Dec.
const midday = new Date('2026-12-08T07:10:00Z');

describe('goal colours and icons', () => {
  it('reads palette names, aliases and hex', () => {
    expect(homeGoalTint('dsa').light).toBe('#6C5CE7');
    expect(homeGoalTint('Orange').dark).toBe('#FF8F66');
    expect(homeGoalTint('#123abc').sky).toBe('#123abc');
    expect(homeGoalTint('nonsense').dark).toBe('#8C8C90');
  });
  it('picks a tile glyph from the stored icon, never from the name', () => {
    expect(homeGoalIcon({ icon: 'graph' })).toBe('graph');
    expect(homeGoalIcon({ icon: 'dumbbell' })).toBe('dumbbell');
    expect(homeGoalIcon({ icon: 'pen' })).toBe('pen');
    expect(homeGoalIcon({ icon: 'spark' })).toBe('spark');
    expect(homeGoalIcon({ icon: '' })).toBe('spark');
    expect(homeGoalIcon(undefined)).toBe('spark');
  });
});

describe('homePageSummary', () => {
  it('is unknown until the journal day loads', () => {
    expect(homePageSummary(undefined)).toBeUndefined();
  });
  it('says when today is still blank', () => {
    expect(homePageSummary({})).toEqual({ written: false, words: 0, line: 'Not written yet.' });
    expect(homePageSummary({ entry: { text: '  \n\t ' } })).toEqual({ written: false, words: 0, line: 'Not written yet.' });
  });
  it('counts the words already written', () => {
    expect(homePageSummary({ entry: { text: 'A quiet day. Read thirty pages.' } })).toEqual({ written: true, words: 6, line: '6 words so far.' });
    expect(homePageSummary({ entry: { text: 'one' } })).toEqual({ written: true, words: 1, line: '1 word so far.' });
    expect(homePageSummary({ entry: { text: "It's Éirinn's first day — bright." } })?.line).toBe('5 words so far.');
  });
});

describe('homeView', () => {
  it('builds the midday Home', () => {
    const v = homeView(today(), midday);
    expect(v.state).toBe('tasks');
    expect(v.sky.variant).toBe('midday');
    expect(v.greeting).toEqual({ lead: 'Good', rest: 'afternoon' });
    expect(v.hero).toEqual({ num: '3', unit: 'left today' });
    expect(v.sub).toBe('Tuesday 8 Dec · three left');
    expect(v.done).toBe(1);
    expect(v.total).toBe(4);
    expect(v.sky.centre).toMatch(/^sun \d+:\d\da – \d+:\d\dp$/);
    expect(v.sky.body).toBe('sun');
    expect(v.sky.dots).toHaveLength(4);
    expect(v.sky.dots[0]).toMatchObject({ id: 1, done: true, colour: '#A096FF' });
    expect(v.rows.map((r) => r.meta)).toEqual(['DSA · Graphs', 'DSA · 15 min', 'Gym · moved from yesterday', 'Life']);
    expect(v.rows[0]!.toggleLabel).toBe('Mark not done: BFS & DFS, 3 problems');
    expect(v.upNext).toMatchObject({ title: 'Revise topological sort', meta: 'Up next · DSA · 15 min', time: '4:00p', icon: 'graph', inLabel: 'in 3h 20m' });
    expect(v.offerEvening).toBe(false);
    expect(v.desktopLine).toBe('Tuesday, 8 Dec · Week 50');
  });

  it('offers the evening ritual in the evening until it is done', () => {
    const evening = new Date('2026-12-08T15:20:00Z'); // 8:50p
    const v = homeView(today(), evening);
    expect(v.sky.variant).toBe('evening');
    expect(v.sky.body).toBe('moon');
    expect(v.sky.centre).toBeUndefined();
    expect(v.offerEvening).toBe(true);
    const done = homeView(today({ evening: { kind: 'evening', period: '2026-12-08', answers: {}, updated_at: 1, completed_at: 1 } }), evening);
    expect(done.offerEvening).toBe(false);
    const emptyDay = { ...today().day, tasks: [] };
    expect(homeView(today({ day: emptyDay, up_next: undefined }), evening).offerEvening).toBe(true);
    expect(homeView(today({ goals: [] }), evening).offerEvening).toBe(false);
  });

  it('says winding down at night', () => {
    const v = homeView(today(), new Date('2026-12-08T17:00:00Z')); // 10:30p
    expect(v.sky.variant).toBe('night');
    expect(v.greeting).toEqual({ lead: 'Winding', rest: 'down' });
  });

  it('handles an empty day and the first run', () => {
    const empty = homeView(today({ day: { ...today().day, tasks: [] }, up_next: undefined }), midday);
    expect(empty.state).toBe('empty');
    expect(empty.hero.num).toBe('Clear');
    expect(empty.sub).toBe('Tuesday 8 Dec · nothing planned yet');
    expect(empty.openPart).toBe('An open afternoon');
    expect(empty.upNext.title).toBe('All done for today');
    const first = homeView(today({ goals: [], day: { ...today().day, tasks: [] }, up_next: undefined }), midday);
    expect(first.state).toBe('first-run');
    expect(first.hero.num).toBe('Day 1');
    expect(first.sub).toBe('Tuesday 8 Dec · a light first day');
    const withoutGoals = homeView(today({ goals: [] }), midday);
    expect(withoutGoals.state).toBe('first-run');
    expect(withoutGoals.rows).toHaveLength(tasks.length);
  });

  it('adds the phase day to the desktop line', () => {
    const phase: Schemas['PlansPhase'] = { id: 1, name: 'P', start: '2026-11-03', end: '2027-01-25', weeks: 12, day: 36, total_days: 84, targets: [], score: score(0, 0) };
    expect(homeView(today({ phase }), midday).desktopLine).toBe('Tuesday, 8 Dec · Week 50 · Day 36 of 84');
  });

  it('names a phase that has not started yet on the desktop line', () => {
    const phase: Schemas['PlansPhase'] = { id: 1, name: 'Winter', start: '2026-12-14', end: '2027-01-10', weeks: 4, day: 0, total_days: 28, targets: [], score: score(0, 0) };
    const v = homeView(today({ phase }), midday);
    expect(v.desktopLine).toBe('Tuesday, 8 Dec · Week 50 · Winter starts 14 Dec');
    expect(v.hero.num).not.toBe('Day 1');
  });

  it('leaves skipped tasks out of the count', () => {
    const skipped = tasks.map((t) => t.id === 4 ? { ...t, skipped: true } : t);
    const v = homeView(today({ day: { ...today().day, tasks: skipped } }), midday);
    expect(v.hero.num).toBe('2');
    expect(v.rows[3]!.meta).toBe('Life · skipped');
    expect(v.sky.dots).toHaveLength(3);
  });
});

describe('arc and week', () => {
  it('draws the arc path', () => {
    const d = homeArcPath(0, 1, { left: 24, width: 342, baseY: 330, rise: 40 });
    expect(d.startsWith('M24.0 330.0L')).toBe(true);
    expect(d.endsWith('L366.0 330.0')).toBe(true);
  });
  it('shows week pace', () => {
    const pace = homeWeekPace(week, goals, '2026-12-08');
    expect(pace.label).toBe('Week 50 · 7 to 13 Dec');
    expect(pace.dayOf).toBe('day 2 of 7');
    expect(pace.tick).toBe(21);
    expect(pace.rows[0]).toMatchObject({ title: 'Graph problems', value: '3 of 10', percent: 30 });
  });
});

describe('task sheet', () => {
  it('offers moves', () => {
    expect(taskMoveOptions('2026-12-08', '2026-12-08')).toEqual([
      { day: '2026-12-09', label: 'Tomorrow' }, { day: '2026-12-10', label: 'Thursday' }, { day: '2026-12-12', label: 'Weekend' },
    ]);
    // Friday: Saturday is tomorrow, so the weekend means Sunday.
    expect(taskMoveOptions('2026-12-11', '2026-12-11')).toEqual([
      { day: '2026-12-12', label: 'Tomorrow' }, { day: '2026-12-13', label: 'Weekend' },
    ]);
    // A task already tomorrow: no "Tomorrow".
    expect(taskMoveOptions('2026-12-09', '2026-12-08').map((o) => o.label)).toEqual(['Thursday', 'Weekend']);
    // An overdue task can come back to today.
    expect(taskMoveOptions('2026-12-07', '2026-12-08')[0]).toEqual({ day: '2026-12-08', label: 'Today' });
  });

  it('describes a moved task', () => {
    const t = { ...tasks[2]!, moves: [{ from: '2026-12-07', to: '2026-12-08', at: 1 }] };
    const v = taskSheetView(t, goals, '2026-12-08');
    expect(v.badge).toBe('Moved from yesterday');
    expect(v.dateLine).toBe('Today, Tuesday 8 Dec');
    expect(v.time).toBe('7:15p');
    expect(v.goal).toBe('Gym');
    expect(v.history).toEqual([
      { text: 'Planned for ', mono: 'Mon 7 Dec', current: false },
      { text: 'Moved ', mono: 'Mon → Tue', current: true },
    ]);
    const plain = taskSheetView(tasks[0]!, goals, '2026-12-08');
    expect(plain.goal).toBe('DSA › Graphs');
    expect(plain.badge).toBeUndefined();
    expect(plain.history).toEqual([]);
    expect(taskSheetView({ ...tasks[1]!, day: '2026-12-10', time: undefined }, goals, '2026-12-08')).toMatchObject({ dateLine: 'Thursday 10 Dec', time: 'Any time' });
  });

  it('keeps every field when updating', () => {
    expect(taskInputFrom(tasks[1]!, { notes: 'x' })).toEqual({
      day: '2026-12-08', title: 'Revise topological sort', notes: 'x', units: 1, goal_id: 1, time: '16:00', duration: 15,
    });
  });
});

describe('quick add', () => {
  const data = { goals, timezone: 'Asia/Kolkata', today: '2026-12-08' };
  it('understands a line', () => {
    const v = quickAddView('graphs tomorrow morning, 2 problems', data, midday);
    expect(v.title).toBe('Graphs');
    expect(v.chips.map((c) => c.label)).toEqual(['Tomorrow', '7:30a', 'DSA › Graphs', '2 problems']);
    expect(v.action).toBe('Add to Tomorrow');
    expect(v.input).toEqual({ day: '2026-12-09', title: 'Graphs, 2 problems', time: '07:30', goal_id: 1, roadmap_item_id: 11, units: 2 });
  });
  it('reads tonight and pages', () => {
    const v = quickAddView('read 20 pages tonight', data, midday);
    expect(v.action).toBe('Add to Today');
    expect(v.input).toMatchObject({ day: '2026-12-08', title: 'Read, 20 pages', time: '21:30', units: 20 });
  });
  it('takes adjustments and minutes', () => {
    const v = quickAddView('stretch 15 min', data, midday, { day: '2026-12-10', time: '', goalId: 2 });
    expect(v.chips.map((c) => c.label)).toEqual(['Thursday', 'Any time', 'Gym', '15 min']);
    expect(v.chips[0]!.aria).toBe('Day: Thursday. Tap to change');
    expect(v.input).toEqual({ day: '2026-12-10', title: 'Stretch, 15 min', goal_id: 2, duration: 15 });
    expect(quickAddView('stretch 15 min', data, midday, { count: 3 }).input?.duration).toBe(3);
    expect(quickAddView('stretch', data, midday).chips.map((c) => c.label)).toEqual(['Today', 'Any time', 'Untagged']);
  });
  it('cycles choices', () => {
    expect(quickAddDayChoices('2026-12-08')).toEqual(['2026-12-08', '2026-12-09', '2026-12-10', '2026-12-12']);
    expect(nextChoice(quickAddTimeChoices, '21:30')).toBe('07:30');
    expect(nextChoice(quickAddTimeChoices, undefined)).toBe('07:30');
    expect(nextChoice([1, 2], 1)).toBe(2);
  });
  it('adjusts a parsed task without carrying its roadmap item into another goal', () => {
    const view = quickAddView('graphs tomorrow morning, 2 problems', data, midday);
    const update = {
      ...quickAddAdjustment('day', view, data),
      ...quickAddAdjustment('time', view, data),
      ...quickAddAdjustment('goal', view, data),
      ...quickAddAdjustment('count', view, data),
    };
    expect(quickAddView('graphs tomorrow morning, 2 problems', data, midday, update).input).toEqual({
      day: '2026-12-10', title: 'Graphs, 3 problems', time: '09:00', goal_id: 2, units: 3,
    });
    const last = quickAddView('stretch 9:30pm', data, midday);
    expect(quickAddAdjustment('time', last, data)).toEqual({ time: '' });
  });
  it('has nothing to add for an empty line', () => {
    expect(quickAddView('  ', data, midday).input).toBeUndefined();
  });
});
