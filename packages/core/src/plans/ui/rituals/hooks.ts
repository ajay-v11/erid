import { useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { isApiError, type AuthApi, type Schemas } from '../../../api/client';
import { useCore } from '../../../context';
import { journalKeys, refreshJournalLists } from '../../../journal/queries';
import { plansKeys } from '../../queries';
import { appendEveningNote, type Choices, type Ritual, type Task, type TaskInput, type TomorrowRow } from './presentation';

type Kind = Schemas['PlansRitualKind'];
export type PlacementDraft = {
  day: string;
  target_index: number;
  task_id?: number;
  newTask?: TaskInput;
};

export function useOptionalRitual(kind: Kind, period: string) {
  const { api } = useCore();
  return useQuery({
    queryKey: plansKeys.ritual(kind, period),
    queryFn: async () => {
      try {
        return await api.plans.ritual(kind, period);
      } catch (error) {
        if (isApiError(error, 'not_found')) return null;
        throw error;
      }
    },
  });
}

function useRitualMutation<T, V>(run: (api: AuthApi, input: V) => Promise<T>, journalDay?: string) {
  const { api } = useCore();
  const cache = useQueryClient();
  return useMutation({
    scope: { id: 'plans' },
    mutationFn: (input: V) => run(api, input),
    onSettled: async () => {
      await cache.invalidateQueries({ queryKey: plansKeys.all });
      if (journalDay) {
        await Promise.all([
          cache.invalidateQueries({ queryKey: journalKeys.day(journalDay) }),
          refreshJournalLists(cache),
        ]);
      }
    },
  });
}

export function useReviewEvening(day: string) {
  return useRitualMutation(async ({ plans }, choices: Choices) => {
    for (const task of (await plans.day(day)).tasks) {
      if (task.done_at || task.skipped) continue;
      const choice = choices[task.id];
      if (choice === 'done') await plans.setTaskDone(task.id, true);
      if (choice === 'let-go') await plans.setTaskSkipped(task.id, true);
    }
    const result = await plans.day(day);
    return plans.saveRitual('evening', day, {
      completed: false, answers: { choices, score: result.score, best: result.best_weekday_this_month },
    });
  });
}

export function useSaveEveningNote(day: string) {
  return useRitualMutation(async ({ plans, journal }, input: { ritual: Ritual; mood: number; note: string }) => {
    const current = await journal.day(day);
    const entry = current.entry?.text ?? '';
    const text = appendEveningNote(entry, input.note);
    await journal.saveMood(day, { value: input.mood, word: current.mood?.word });
    if (entry !== text) await journal.saveEntry(day, text, current.entry?.updated_at ?? 0);
    return plans.saveRitual('evening', day, {
      completed: false, note: input.note.trim(), answers: { ...input.ritual.answers, reviewSaved: true },
    });
  }, day);
}

export function useApplyTomorrow(day: string, tomorrow: string) {
  const added = useRef(new Map<string, number>());
  const changedTimes = useRef(new Map<number, string>());
  const originalOrder = useRef<number[] | null>(null);
  return useRitualMutation(async ({ plans }, input: { ritual?: Ritual; rows: TomorrowRow[] }) => {
    originalOrder.current ??= (await plans.day(tomorrow)).tasks.map(({ id }) => id);
    const carried = new Set<number>();
    const ordered = new Set<number>();
    for (const row of input.rows) {
      if (!row.id) {
        const id = added.current.get(row.key) ?? (await plans.createTask(row.task)).id;
        added.current.set(row.key, id);
        ordered.add(id);
        continue;
      }
      let current = await plans.task(row.id).catch(missingTask);
      if (!current) continue;
      if (row.carried && !current.done_at && !current.skipped) {
        if (current.day === day) current = await plans.moveTask(row.id, tomorrow);
        if (current.day === tomorrow && current.moved_from_day === day) carried.add(row.id);
      }
      if (current.day !== tomorrow) continue;
      if (row.task.time !== current.time) {
        if (!changedTimes.current.has(row.id)) changedTimes.current.set(row.id, current.time ?? '');
        await plans.updateTask(row.id, taskWithTime(current, row.task.time));
      }
      ordered.add(row.id);
    }
    const latest = (await plans.day(tomorrow)).tasks.map(({ id }) => id);
    const live = new Set(latest);
    const ids = [...new Set([...ordered, ...latest])].filter((id) => live.has(id));
    if (ids.some((id, index) => id !== latest[index])) await plans.reorderTasks(tomorrow, ids);
    const result = await plans.saveRitual('evening', day, {
      completed: true, note: input.ritual?.note,
      answers: {
        ...input.ritual?.answers, carried: [...carried], added: [...added.current.values()],
        times: Object.fromEntries(changedTimes.current), originalOrder: originalOrder.current,
      },
    });
    added.current.clear();
    changedTimes.current.clear();
    originalOrder.current = null;
    return result;
  });
}

function taskWithTime(task: Task, time?: string): TaskInput {
  const { day, title, short_label, goal_id, roadmap_item_id, duration, notes, units } = task;
  return { day, title, short_label, goal_id, roadmap_item_id, duration, notes, units, time };
}

export function useUndoTomorrow(day: string, tomorrow: string) {
  return useRitualMutation(async ({ plans }, input: { ritual: Ritual; carried: number[]; added: number[] }) => {
    const times = input.ritual.answers.times;
    if (times && typeof times === 'object' && !Array.isArray(times)) {
      for (const [id, time] of Object.entries(times)) {
        if (!/^[1-9]\d*$/.test(id) || typeof time !== 'string') continue;
        const task = await plans.task(Number(id)).catch(missingTask);
        if (task?.day === tomorrow) await plans.updateTask(task.id, taskWithTime(task, time || undefined));
      }
    }
    for (const id of input.carried) {
      const task = await plans.task(id).catch(missingTask);
      if (task?.day === tomorrow && task.moved_from_day === day && !task.done_at && !task.skipped) {
        await plans.moveTask(id, day);
      }
    }
    for (const id of input.added) {
      const task = await plans.task(id).catch(missingTask);
      if (task?.day === tomorrow && !task.done_at && !task.skipped) await plans.deleteTask(id).catch(missingTask);
    }
    const original = input.ritual.answers.originalOrder;
    if (Array.isArray(original)) {
      const latest = (await plans.day(tomorrow)).tasks.map(({ id }) => id);
      const live = new Set(latest);
      const order = [...new Set([...original.filter((id): id is number => live.has(id)), ...latest])];
      if (order.some((id, index) => id !== latest[index])) await plans.reorderTasks(tomorrow, order);
    }
    return plans.saveRitual('evening', day, {
      completed: false, note: input.ritual.note,
      answers: { ...input.ritual.answers, carried: [], added: [], times: {}, originalOrder: [] },
    });
  });
}

function missingTask(error: unknown) {
  if (isApiError(error, 'not_found')) return undefined;
  throw error;
}

export function useConfirmCheckin(week: string) {
  return useRitualMutation(async ({ plans }, input: {
    choice: 'weekend' | 'spill'; moves: { id: number; from: string; day: string }[];
  }) => {
    for (const { id, from, day } of input.moves) {
      const task = await plans.task(id).catch(missingTask);
      if (task?.day === from && !task.done_at && !task.skipped) await plans.moveTask(id, day);
    }
    return plans.saveRitual('week-checkin', week, {
      choice: input.choice, answers: { tasks: input.moves.map(({ id }) => id) },
    });
  });
}

export function usePlaceWeek(week: string) {
  const created = useRef(new Map<TaskInput, number>());
  return useRitualMutation(async ({ plans }, input: { targets: Schemas['PlansTargetInput'][]; drafts: PlacementDraft[] }) => {
    const placements: Schemas['PlansPlacement'][] = [];
    for (const { day, target_index, task_id, newTask } of input.drafts) {
      let id = task_id;
      if (newTask) {
        id = created.current.get(newTask);
        if (!id) {
          id = (await plans.createTask(newTask)).id;
          created.current.set(newTask, id);
        }
      }
      if (id) placements.push({ day, target_index, task_id: id });
    }
    return plans.setWeek(week, { targets: input.targets, placements });
  });
}

export function useFinishPhase(id: number) {
  return useRitualMutation(async ({ plans }, input: { choice: 'next' | 'later'; note: string; closed: boolean }) => {
    await plans.saveRitual('phase-end', String(id), { choice: input.choice, note: input.note, answers: {} });
    if (!input.closed) await plans.closePhase(id, { note: input.note });
  });
}

/** Keep the action single-flight while leaving input and navigation in the screen. */
export function useRitualAction() {
  const locked = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function run(work: () => Promise<void>) {
    if (locked.current) return;
    locked.current = true;
    setBusy(true);
    setError('');
    try {
      await work();
    } catch (failure) {
      setError(isApiError(failure) && failure.status < 500 ? failure.message : 'Couldn’t save. Try again.');
    } finally {
      locked.current = false;
      setBusy(false);
    }
  }
  return { busy, error, run };
}
