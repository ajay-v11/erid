import { QueryClient, useMutation, useQueryClient } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import { createApi, type Schemas } from '../api/client';
import { useCore } from '../context';
import { useMovePlansTask, useReorderPlansTasks, useSetPlansTaskDone } from './hooks';
import { optimisticTaskChange, plansKeys } from './queries';

vi.mock(import('@tanstack/react-query'), async (importOriginal) => ({
  ...await importOriginal(),
  useMutation: vi.fn(),
  useQueryClient: vi.fn(),
}));
vi.mock(import('../context'), () => ({ useCore: vi.fn() }));

type Day = Schemas['PlansDay'];
type Task = Schemas['PlansTask'];
type Today = Schemas['PlansToday'];
type Week = Schemas['PlansWeek'];

const todayKey = '2026-12-13';
const tomorrowKey = '2026-12-14';
const now = Date.parse(`${todayKey}T10:00:00Z`) / 1000;
const gym: Task = { id: 1, day: todayKey, title: 'Push day', time: '19:15', notes: '', units: 1, skipped: false, order: 0 };
const reading: Task = { id: 2, day: todayKey, title: 'Read', time: '21:30', notes: '', units: 1, skipped: false, order: 1 };
const originalDay: Day = {
  day: todayKey,
  tasks: [gym, reading],
  score: { committed: 2, achieved: 0, percent: 0 },
  best_weekday_this_month: false,
};
const tomorrow: Day = { ...originalDay, day: tomorrowKey, tasks: [], score: { ...originalDay.score, committed: 0 } };
const week: Week = {
  week: '2026-W50', start: '2026-12-07', end: todayKey, days: [originalDay], score: originalDay.score,
  targets: [], placements: [{ task_id: gym.id, day: todayKey, target_index: 0 }],
};
const nextWeek: Week = { ...week, week: '2026-W51', start: tomorrowKey, end: '2026-12-20', days: [tomorrow], placements: [] };
const home: Today = {
  timezone: 'Asia/Kolkata', day: originalDay, tomorrow, week, up_next: gym, goals: [],
  month: { month: '2026-12', start: '2026-12-01', end: '2026-12-31', score: originalDay.score, targets: [] },
};

function fixture() {
  const qc = new QueryClient();
  qc.setQueryData(plansKeys.day(todayKey), originalDay);
  qc.setQueryData(plansKeys.day(tomorrowKey), tomorrow);
  qc.setQueryData(plansKeys.week(week.week), week);
  qc.setQueryData(plansKeys.week(nextWeek.week), nextWeek);
  qc.setQueryData(plansKeys.today, home);
  qc.setQueryData(plansKeys.task(gym.id), { ...gym, moves: [] });
  return qc;
}

describe('optimistic planning cache', () => {
  it('ticks and reopens a task across day, week, Home and detail', async () => {
    const qc = fixture();
    const cancel = vi.spyOn(qc, 'cancelQueries');
    await optimisticTaskChange(qc, { kind: 'done', id: gym.id, done: true }, now);
    expect(cancel).toHaveBeenCalledOnce();
    expect(qc.getQueryData<Task>(plansKeys.task(gym.id))?.done_at).toBe(now);
    expect(qc.getQueryData<Day>(plansKeys.day(todayKey))?.score.percent).toBe(50);
    const result = qc.getQueryData<Today>(plansKeys.today);
    expect(result?.up_next).toEqual(reading);
    expect(result?.week.days[0]?.tasks[0]?.done_at).toBe(now);
    const rollback = await optimisticTaskChange(qc, { kind: 'done', id: gym.id, done: false }, now + 60);
    expect(qc.getQueryData<Today>(plansKeys.today)?.up_next).toEqual(gym);
    expect(qc.getQueryData<Task>(plansKeys.task(gym.id))?.done_at).toBeUndefined();
    rollback();
    expect(qc.getQueryData(plansKeys.today)).toEqual(result);
  });

  it('moves between cached weeks and days, removes old placement, and rolls everything back', async () => {
    const qc = fixture();
    const rollback = await optimisticTaskChange(qc, { kind: 'move', id: gym.id, day: tomorrowKey }, now);
    const result = qc.getQueryData<Today>(plansKeys.today);
    expect(result?.day.tasks.map((task) => task.id)).toEqual([reading.id]);
    expect(result?.tomorrow.tasks[0]).toMatchObject({ id: gym.id, day: tomorrowKey, moved_from_day: todayKey, order: 0 });
    expect(result?.tomorrow.tasks[0]?.moves).toBeUndefined();
    expect(result?.week.placements).toEqual([]);
    expect(qc.getQueryData<Week>(plansKeys.week(nextWeek.week))?.days[0]?.tasks[0]?.id).toBe(gym.id);
    expect(qc.getQueryData<Task>(plansKeys.task(gym.id))?.moves).toEqual([{ from: todayKey, to: tomorrowKey, at: now }]);
    rollback();
    expect(qc.getQueryData(plansKeys.today)).toEqual(home);
    expect(qc.getQueryData(plansKeys.week(nextWeek.week))).toEqual(nextWeek);
    expect(qc.getQueryData(plansKeys.task(gym.id))).toEqual({ ...gym, moves: [] });
  });

  it('updates the task positions without changing the score and ignores stale order lists', async () => {
    const qc = fixture();
    await optimisticTaskChange(qc, { kind: 'reorder', day: todayKey, ids: [reading.id] }, now);
    expect(qc.getQueryData(plansKeys.today)).toEqual(home);
    const rollback = await optimisticTaskChange(qc, { kind: 'reorder', day: todayKey, ids: [reading.id, gym.id] }, now);
    const result = qc.getQueryData<Today>(plansKeys.today);
    expect(result?.day.tasks.map((task) => [task.id, task.order])).toEqual([[reading.id, 0], [gym.id, 1]]);
    expect(result?.week.days[0]).toEqual(result?.day);
    expect(result?.day.score).toEqual(originalDay.score);
    rollback();
    expect(qc.getQueryData(plansKeys.today)).toEqual(home);
  });

  it('does not roll back over data fetched after the optimistic write', async () => {
    const qc = fixture();
    const rollback = await optimisticTaskChange(qc, { kind: 'done', id: gym.id, done: true }, now);
    const newer = { ...originalDay, tasks: [reading] };
    qc.setQueryData(plansKeys.day(todayKey), newer);
    rollback();
    expect(qc.getQueryData(plansKeys.day(todayKey))).toEqual(newer);
    expect(qc.getQueryData(plansKeys.today)).toEqual(home);
  });
});

it('wires all three optimistic hooks through one mutation scope, rolls back a failed request, and invalidates Planning', async () => {
  const qc = fixture();
  const api = createApi();
  vi.mocked(useMutation).mockClear();
  vi.mocked(useQueryClient).mockReturnValue(qc);
  vi.mocked(useCore).mockReturnValue({ api, platform: {} as ReturnType<typeof useCore>['platform'] });
  const failed = new Error('move failed');
  const move = vi.spyOn(api.plans, 'moveTask').mockImplementation(async () => {
    expect(qc.getQueryData<Day>(plansKeys.day(tomorrowKey))?.tasks[0]?.id).toBe(gym.id);
    throw failed;
  });
  const invalidate = vi.spyOn(qc, 'invalidateQueries');
  useMovePlansTask();
  useSetPlansTaskDone();
  useReorderPlansTasks();
  expect(vi.mocked(useMutation).mock.calls.map(([opts]) => opts.scope)).toEqual([
    { id: 'plans' }, { id: 'plans' }, { id: 'plans' },
  ]);
  const [options] = vi.mocked(useMutation).mock.calls[0]!;
  await expect(options.mutationFn?.({ id: gym.id, day: tomorrowKey }, {} as never)).rejects.toBe(failed);
  expect(move).toHaveBeenCalledWith(gym.id, tomorrowKey);
  expect(qc.getQueryData(plansKeys.today)).toEqual(home);
  await options.onSettled?.(undefined, failed, undefined, undefined, {} as never);
  expect(invalidate).toHaveBeenCalledWith({ queryKey: plansKeys.all });
});
