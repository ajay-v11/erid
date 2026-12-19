import { describe, expect, it } from 'vitest';
import type { Schemas } from '../../../api/client';
import {
  addDraftItem, addDraftSection, clockLine, goalColourCss, goalFlavour, goalProgressMeta, importPastedList, missingGoalPresets,
  monthClock, moveDraftNode, nextGoalTask, pasteSummary, phaseMainGoal, phaseRangeLabel, phaseStartsIn, plansOverview, readPastedList, removeDraftNode,
  roadmapDetail, roadmapDraft, roadmapInput, roadmapOutline, roomLine, sectionToComplete, sessionsDetail, sessionsRange,
  setDraftWeekly, toggleGoalArea, weeksSummary, isoWeekKey,
} from '.';

type Goal = Schemas['PlansGoal'];
type Item = Schemas['PlansRoadmapItem'];
type Today = Schemas['PlansToday'];
type Task = Schemas['PlansTask'];

const score = (committed: number, achieved: number) => ({ committed, achieved, percent: committed ? Math.round((achieved / committed) * 100) : 0 });
let nextId = 100;
function item(title: string, extra: Partial<Item> = {}): Item {
  const id = extra.id ?? nextId++;
  return { id, goal_id: 1, title, kind: 'topic', order: id, progress: score(1, extra.done_at ? 1 : 0), ...extra };
}
function goal(roadmap: Item[], extra: Partial<Goal> = {}): Goal {
  return { id: 1, name: 'DSA prep', colour: 'dsa', icon: 'graph', order: 0, archived: false, roadmap, progress: score(roadmap.filter((i) => !i.parent_id).length, roadmap.filter((i) => !i.parent_id && i.done_at).length), ...extra };
}
function task(id: number, day: string, extra: Partial<Task> = {}): Task {
  return { id, day, title: `Task ${id}`, notes: '', units: 1, skipped: false, order: id, ...extra };
}
const emptyDay = (day: string) => ({ day, tasks: [] as Task[], score: score(0, 0), best_weekday_this_month: false });
function today(extra: Partial<Today> = {}): Today {
  return {
    timezone: 'Asia/Kolkata', day: emptyDay('2026-12-08'), tomorrow: emptyDay('2026-12-09'),
    week: { week: '2026-W50', start: '2026-12-07', end: '2026-12-13', targets: [], placements: [], days: [], score: score(0, 0) },
    month: { month: '2026-12', start: '2026-12-01', end: '2026-12-31', targets: [], score: score(0, 0) },
    goals: [], ...extra,
  };
}

// A sectioned DSA roadmap: Arrays done, Graphs current (1 of 3 done), DP upcoming.
function dsa(): Goal {
  return goal([
    item('Arrays & Hashing', { id: 1, kind: 'section', order: 0, done_at: 1 }),
    item('Graphs', { id: 2, kind: 'section', order: 1 }),
    item('BFS', { id: 3, parent_id: 2, order: 2, done_at: 1 }),
    item('Dijkstra', { id: 4, parent_id: 2, order: 3, units: 2 }),
    item('Prim', { id: 5, parent_id: 2, order: 4 }),
    item('1-D DP', { id: 6, kind: 'section', order: 5, weekly_target: 8 }),
  ]);
}

describe('goal style', () => {
  it('picks the flavour from the icon and maps colours to theme variables', () => {
    expect(goalFlavour({ icon: 'dumbbell' })).toBe('sessions');
    expect(goalFlavour({ icon: 'graph' })).toBe('roadmap');
    expect(goalColourCss('fit')).toBe('var(--goal-fit)');
    expect(goalColourCss('#123456')).toBe('#123456');
    expect(goalColourCss('url(x)')).toBe('var(--goal-muted)');
  });
  it('keeps at most three first goals', () => {
    let picked = toggleGoalArea([], 'dsa');
    picked = toggleGoalArea(picked, 'fitness');
    picked = toggleGoalArea(picked, 'reading');
    expect(toggleGoalArea(picked, 'writing')).toEqual(['dsa', 'fitness', 'reading']);
    expect(toggleGoalArea(picked, 'dsa')).toEqual(['fitness', 'reading']);
  });
  it('skips first goals that already exist, so a retry never duplicates one', () => {
    expect(missingGoalPresets(['dsa', 'fitness'], []).map((p) => p.key)).toEqual(['dsa', 'fitness']);
    expect(missingGoalPresets(['dsa', 'fitness'], [{ name: ' dsa prep ' }]).map((p) => p.key)).toEqual(['fitness']);
    expect(missingGoalPresets(['custom'], [])).toEqual([]);
    expect(missingGoalPresets(['reading'], [{ name: 'DSA prep' }]).map((p) => p.key)).toEqual(['reading']);
  });
});

describe('roadmap outline', () => {
  it('finds done sections, the current section, the next topic and upcoming sections', () => {
    const o = roadmapOutline(dsa());
    expect(o.sectioned).toBe(true);
    expect(o.done.map((i) => i.title)).toEqual(['Arrays & Hashing']);
    expect(o.current).toMatchObject({ done: 1, total: 3, percent: 33 });
    expect(o.current?.section.title).toBe('Graphs');
    expect(o.next?.title).toBe('Dijkstra');
    expect(o.upcoming.map((i) => i.title)).toEqual(['1-D DP']);
    expect(goalProgressMeta(dsa())).toBe('Graphs · next up Dijkstra');
  });
  it('treats a list without sections as flat', () => {
    const g = goal([item('A', { done_at: 1 }), item('B'), item('C')]);
    const o = roadmapOutline(g);
    expect(o.sectioned).toBe(false);
    expect(o.next?.title).toBe('B');
    expect(o.finished).toBe(1);
    expect(goalProgressMeta(g)).toBe('1 of 3 done · next up B');
  });
  it('closes a section with its last open topic', () => {
    const g = dsa();
    expect(sectionToComplete(g, 4)).toBeUndefined();
    g.roadmap.find((i) => i.id === 4)!.done_at = 2;
    expect(sectionToComplete(g, 5)).toBe(2);
    expect(sectionToComplete(g, 6)).toBeUndefined();
  });
});

describe('roadmap editor', () => {
  it('round-trips a goal into the save request with parents, units and weekly targets', () => {
    const input = roadmapInput(roadmapDraft(dsa()));
    expect(input.text.split('\n')).toEqual(['Arrays & Hashing', 'Graphs', 'BFS', 'Dijkstra', 'Prim', '1-D DP']);
    expect(input.parents).toEqual([0, 0, 2, 2, 2, 0]);
    expect(input.kinds).toEqual(['section', 'section', 'topic', 'topic', 'topic', 'section']);
    expect(input.units).toEqual([0, 0, 0, 2, 0, 0]);
    expect(input.weekly_targets).toEqual([0, 0, 0, 0, 0, 8]);
  });
  it('adds, removes and reorders, keeping finished work in place', () => {
    let d = roadmapDraft(dsa());
    d = addDraftItem(d, '  Bellman-Ford ', 'i2');
    expect(roadmapInput(d).text.split('\n')).toEqual(['Arrays & Hashing', 'Graphs', 'BFS', 'Dijkstra', 'Prim', 'Bellman-Ford', '1-D DP']);
    d = addDraftSection(d, 'Greedy');
    d = moveDraftNode(d, 'i6', 1);
    expect(roadmapInput(d).text.split('\n').slice(-2)).toEqual(['Greedy', '1-D DP']);
    expect(moveDraftNode(d, 'i2', -1)).toBe(d); // can't move above a finished section
    expect(removeDraftNode(d, 'i3')).toBe(d); // finished topic stays
    expect(removeDraftNode(d, 'i2')).toBe(d); // a section holding finished work stays
    d = removeDraftNode(d, 'i5');
    expect(d.some((n) => n.key === 'i5')).toBe(false);
    d = setDraftWeekly(d, 'i6', 120);
    expect(d.find((n) => n.key === 'i6')?.weekly).toBe(99);
  });
});

describe('paste import', () => {
  it('reads sections from headings, colons, known names and indentation', () => {
    const lines = readPastedList('# Trees\n- Invert tree\nMisc:\n  1. Two sum\nWarmups\n  [x] Pushups\nplain');
    expect(lines.map((l) => [l.title, l.section])).toEqual([
      ['Trees', true], ['Invert tree', false], ['Misc', true], ['Two sum', false], ['Warmups', true], ['Pushups', false], ['plain', false],
    ]);
  });
  it('merges a NeetCode-style list into the board example', () => {
    const d = roadmapDraft(dsa());
    const result = importPastedList(d, 'Graphs\nNumber of Islands\nClone Graph\nCourse Schedule\nAdvanced Graphs\nNetwork Delay Time');
    expect(result.added).toBe(4);
    expect(result.sections).toBe(2);
    expect(pasteSummary(result, { one: 'problem', many: 'problems' }))
      .toBe('Found 4 problems in 2 sections. 3 join Graphs, 1 starts Advanced Graphs.');
    const text = roadmapInput(result.draft).text.split('\n');
    expect(text.indexOf('Number of Islands')).toBeGreaterThan(text.indexOf('Prim'));
    expect(text.slice(-2)).toEqual(['Advanced Graphs', 'Network Delay Time']);
  });
  it('adds a flat list to the end and skips duplicates', () => {
    const d = roadmapDraft(goal([item('Alpha')]));
    const result = importPastedList(d, 'Alpha\nBeta\nGamma');
    expect(result.added).toBe(2);
    expect(pasteSummary(result, { one: 'item', many: 'items' })).toBe('Found 2 items. 1 is already there.');
  });
});

describe('plans overview', () => {
  it('shows the phase against its clock, phase goals, month and week', () => {
    const g = dsa();
    const t = today({
      goals: [g, goal([], { id: 2, name: 'Fitness', colour: 'fit', icon: 'dumbbell' })],
      phase: {
        id: 9, name: 'DSA Sprint', start: '2026-11-03', end: '2027-01-25', weeks: 12, day: 36, total_days: 84, score: score(100, 54),
        targets: [{ target: { goal_id: 1, title: 'DSA roadmap', count: 5, metric: 'roadmap_items' }, score: score(5, 2) }],
      },
      month: { month: '2026-12', start: '2026-12-01', end: '2026-12-31', set_at: Date.UTC(2026, 10, 30, 6) / 1000, score: score(22, 14),
        targets: [{ target: { goal_id: 1, title: 'Graphs section', count: 22, metric: 'tasks' }, score: score(22, 14) }] },
      week: { week: '2026-W50', start: '2026-12-07', end: '2026-12-13', placements: [], days: [], score: score(10, 3),
        targets: [{ target: { goal_id: 2, title: 'Gym sessions', count: 3, metric: 'tasks' }, score: score(3, 1) }] },
    });
    const o = plansOverview(t);
    expect(o.subtitle).toBe('Tue 8 Dec · the big picture, kept simple.');
    expect(o.hero).toMatchObject({ badge: 'Week 6 of 12', percent: 54, line: 'Ahead of the clock, which sits at 43%' });
    expect(o.hero.phase).toEqual({ id: 9, name: 'DSA Sprint', range: '3 Nov → 25 Jan · day 36 of 84' });
    expect(o.goals.title).toEqual(['Phase', 'goals']);
    expect(o.goals.rows[0]).toMatchObject({ name: 'DSA roadmap', value: '40%', meta: 'Graphs · next up Dijkstra', goalId: 1 });
    expect(o.goals.rows[1]).toMatchObject({ name: 'Fitness', goalId: 2 }); // goals outside the phase still show
    expect(o.month.sub).toBe('Set 30 Nov · locked');
    expect(o.month.clock).toBe(26);
    expect(o.month.rows[0]).toMatchObject({ achieved: 14, count: 22, percent: 64 });
    expect(o.week.range).toBe('7–13 Dec · day 2 of 7');
    expect(o.week.rows[0]?.segments).toEqual([true, false, false]);
  });
  it('without a phase or month offers to start them and lists goals', () => {
    const o = plansOverview(today({ goals: [dsa()] }));
    expect(o.hero.action?.to).toBe('/rituals/phase/new');
    expect(o.goals.title).toEqual(['Your', 'goals']);
    expect(o.goals.rows[0]).toMatchObject({ name: 'DSA prep', value: '33%' });
    expect(o.month.setTo).toBe('/rituals/month-set/2026-12');
    expect(o.week.planTo).toBe('/rituals/week-plan/2026-W50');
  });
  it('words the clock and the month marker', () => {
    expect(clockLine(40, 43)).toBe('Level with the clock, at 43%');
    expect(clockLine(20, 43)).toBe('Behind the clock, which sits at 43%');
    expect(monthClock('2026-12-31')).toBe(100);
  });
  it('offers to close the phase on its last day, not only after it', () => {
    const phase = {
      id: 9, name: 'DSA Sprint', start: '2026-11-03', end: '2026-12-08', weeks: 5, day: 36, total_days: 36,
      score: score(10, 5),
      targets: [{ target: { goal_id: 1, title: 'DSA roadmap', count: 5, metric: 'roadmap_items' as const }, score: score(5, 2) }],
    };
    const last = today({ goals: [dsa()], phase, day: { ...emptyDay('2026-12-08'), tasks: [] } });
    expect(plansOverview(last).hero.action?.to).toBe('/rituals/phase/9/end');
    const before = plansOverview({ ...last, day: { ...emptyDay('2026-12-07'), tasks: [] } });
    expect(before.hero.action).toBeUndefined();
  });
  it('reads a phase that starts in the future honestly', () => {
    const phase = {
      id: 9, name: 'Winter Build', start: '2026-12-20', end: '2027-01-16', weeks: 4, day: 0, total_days: 28,
      score: score(5, 0),
      targets: [{ target: { goal_id: 1, title: 'DSA roadmap', count: 5, metric: 'roadmap_items' as const }, score: score(5, 0) }],
    };
    const t = today({ goals: [dsa()], phase });
    const o = plansOverview(t);
    expect(o.hero).toMatchObject({ badge: 'Starts 20 Dec', percent: 0, line: 'Not started yet; it starts in 12 days' });
    expect(o.hero.phase?.range).toBe('20 Dec → 16 Jan · in 12 days');
    expect(o.hero.phase?.changeTo).toBe('/rituals/phase/9/change');
    expect(o.goals.sub).toBe('Winter Build · 4 weeks, fixed once it starts');
    expect(plansOverview(today({ goals: [dsa()], phase: { ...phase, start: '2026-12-08', day: 1 } })).hero.phase?.changeTo).toBeUndefined();
    expect(o.hero.action).toBeUndefined();
    expect(phaseRangeLabel(phase, '2026-12-19')).toBe('20 Dec → 16 Jan · tomorrow');
    expect(phaseStartsIn('2026-12-08', '2026-12-08')).toBe('starts today');
    const d = roadmapDetail(dsa(), t);
    expect(d.hero).toMatchObject({ badge: 'Winter Build · starts 20 Dec', line: 'DSA roadmap · starts in 12 days' });
  });
  it('picks the goal holding most of the phase targets', () => {
    const fitness = goal([], { id: 2, name: 'Fitness', colour: 'fit', icon: 'dumbbell' });
    const phase = {
      targets: [
        { target: { goal_id: 1, title: 'Graphs', count: 1, metric: 'tasks' as const }, score: score(1, 0) },
        { target: { goal_id: 2, title: 'Gym sessions', count: 1, metric: 'tasks' as const }, score: score(1, 0) },
        { target: { goal_id: 2, title: 'Push', count: 1, metric: 'tasks' as const }, score: score(1, 0) },
      ],
    };
    expect(phaseMainGoal(phase, [dsa(), fitness])?.name).toBe('Fitness');
    expect(phaseMainGoal(undefined, [dsa()])).toBeUndefined();
    expect(phaseMainGoal({ targets: [] }, [dsa()])).toBeUndefined();
  });
  it('words a week with no sessions without “nothing sessions”', () => {
    const noun = (n: number) => (n === 1 ? 'session' : 'sessions');
    expect(weeksSummary([0, 0, 3], 1, 3, noun)).toBe('Two weeks of no sessions, one week of three. Three weeks in, 1 a week on average. This week is still taking shape.');
  });
});

describe('goal detail', () => {
  it('roadmap flavour: hero, focus, tiles and the next session', () => {
    const g = dsa();
    const t = today({
      goals: [g],
      day: { ...emptyDay('2026-12-08'), tasks: [task(1, '2026-12-08', { goal_id: 1, time: '16:00', title: 'Revise' }), task(2, '2026-12-08', { goal_id: 1, time: '07:30', done_at: 5 })] },
    });
    const d = roadmapDetail(g, t);
    expect(d.focus).toEqual({ title: 'Graphs', meta: 'Current focus · 1 of 3 topics', percent: 33 });
    expect(d.tiles[1]).toEqual({ value: '1 of 3', label: 'Sections done' });
    expect(d.sessions).toHaveLength(2);
    expect(d.next?.when).toBe('Today 4:00p');
    expect(nextGoalTask(t, 2)).toBeUndefined();
  });
  it('sessions flavour: week count, pace, split rotation, bars and recent', () => {
    const fit = goal([
      item('Push', { id: 11, order: 0, notes: 'Chest, shoulders' }),
      item('Pull', { id: 12, order: 1 }),
      item('Legs', { id: 13, order: 2 }),
    ], { id: 2, name: 'Fitness', colour: 'fit', icon: 'dumbbell' });
    const t = today({
      goals: [fit],
      day: { ...emptyDay('2026-12-08'), tasks: [task(30, '2026-12-08', { goal_id: 2, title: 'Push day', time: '19:15', moved_from_day: '2026-12-07', roadmap_item_id: 11, notes: 'Bench 3×8, overhead press, dips.' })] },
      week: { week: '2026-W50', start: '2026-12-07', end: '2026-12-13', placements: [], days: [], score: score(3, 1),
        targets: [{ target: { goal_id: 2, title: 'Gym sessions', count: 3, metric: 'tasks' }, score: score(3, 1) }] },
    });
    expect(sessionsRange('2026-12-08')).toEqual({ from: '2026-10-19', to: '2026-12-08' });
    const activity = {
      tasks: [
        task(30, '2026-12-08', { goal_id: 2, title: 'Push day', time: '19:15', moved_from_day: '2026-12-07' }),
        task(31, '2026-12-05', { goal_id: 2, title: 'Legs', done_at: 9, roadmap_item_id: 13 }),
        task(32, '2026-12-03', { goal_id: 2, title: 'Pull', done_at: 8, roadmap_item_id: 12 }),
      ],
      weeks: [{ week: '2026-W48', achieved: 3, units: 3 }, { week: '2026-W49', achieved: 2, units: 2 }, { week: '2026-W50', achieved: 1, units: 1 }],
    };
    const d = sessionsDetail(fit, t, activity);
    expect(d.hero).toEqual({ badge: 'Week 50 · target 3 sessions', big: '1', caption: 'of 3 this week', line: 'Pace lately is 2.5 a week. Plenty of room.' });
    expect(d.focus).toMatchObject({ title: 'Push day', meta: 'Moved from yesterday · Chest, shoulders' });
    expect(d.next?.when).toBe('Tonight 7:15p');
    expect(d.split.find((s) => s.next)?.item.title).toBe('Push');
    expect(d.bars.map((b) => b.label)).toEqual(['W43', 'W44', 'W45', 'W46', 'W47', 'W48', 'W49', 'W50']);
    expect(d.bars[7]).toMatchObject({ current: true, count: 1 });
    expect(d.recent.map((r) => [r.meta, r.date])).toEqual([['Moved to tonight', 'Tue 8'], ['Done', 'Sat 5'], ['Done', 'Thu 3']]);
    expect(d.tiles[1]).toEqual({ value: '2', label: 'Sessions in December' });
  });
  it('words the weeks and the room left', () => {
    const noun = (n: number) => (n === 1 ? 'session' : 'sessions');
    expect(weeksSummary([3, 2, 3, 2, 3, 2, 3], 1, 3, noun))
      .toBe('Four weeks of three sessions, three weeks of two. Seven weeks in, 2.6 a week on average. This week is still taking shape.');
    expect(roomLine(2, 6)).toBe('Plenty of room.');
    expect(roomLine(0, 1)).toBe('Target met.');
    expect(roomLine(4, 2)).toBe('More than the days left.');
    expect(isoWeekKey('2027-01-01')).toBe('2026-W53');
  });
});
