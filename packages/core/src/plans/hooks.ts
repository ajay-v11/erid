import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { PlansApi, Schemas } from '../api/client';
import { useCore } from '../context';
import { optimisticTaskChange, plansKeys, type TaskChange } from './queries';

export { plansKeys } from './queries';

export function usePlansToday() {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.today, queryFn: plans.today });
}

export function usePlansGoals() {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.goals, queryFn: plans.goals });
}

export function usePlansGoal(id: number) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.goal(id), queryFn: () => plans.goal(id) });
}

export function usePlansGoalActivity(id: number, from: string, to: string) {
  const { api: { plans } } = useCore();
  return useQuery({
    queryKey: plansKeys.goalActivity(id, from, to), queryFn: () => plans.goalActivity(id, from, to),
  });
}

export function usePlansTask(id: number) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.task(id), queryFn: () => plans.task(id) });
}

export function usePlansDay(day: string) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.day(day), queryFn: () => plans.day(day) });
}

export function usePlansWeek(week: string) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.week(week), queryFn: () => plans.week(week) });
}

export function usePlansMonth(month: string) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.month(month), queryFn: () => plans.month(month) });
}

export function usePlansPhase(id: number) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.phase(id), queryFn: () => plans.phase(id) });
}

export function usePlansCurrentPhase() {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.currentPhase, queryFn: plans.currentPhase });
}

export function usePlansRitual(kind: Schemas['PlansRitualKind'], period: string) {
  const { api: { plans } } = useCore();
  return useQuery({
    queryKey: plansKeys.ritual(kind, period), queryFn: () => plans.ritual(kind, period),
  });
}

export function usePlansHistory(from: string, to: string) {
  const { api: { plans } } = useCore();
  return useQuery({ queryKey: plansKeys.history(from, to), queryFn: () => plans.history(from, to) });
}

function usePlansMutation<T, V>(
  edit: (plans: PlansApi, input: V) => Promise<T>,
  optimistic?: (input: V) => TaskChange,
) {
  const { api: { plans } } = useCore();
  const qc = useQueryClient();
  return useMutation({
    scope: { id: 'plans' },
    // Apply the optimistic transaction when the scoped mutation starts.
    // Concurrent clicks then cannot snapshot or roll back over one another.
    mutationFn: async (input: V) => {
      const rollback = optimistic && await optimisticTaskChange(qc, optimistic(input), Math.floor(Date.now() / 1000));
      try {
        return await edit(plans, input);
      } catch (error) {
        rollback?.();
        throw error;
      }
    },
    onSettled: () => qc.invalidateQueries({ queryKey: plansKeys.all }),
  });
}

export function useCreatePlansGoal() {
  return usePlansMutation((plans, input: Schemas['PlansGoalInput']) => plans.createGoal(input));
}

export function useUpdatePlansGoal(id: number) {
  return usePlansMutation((plans, input: Schemas['PlansGoalInput']) => plans.updateGoal(id, input));
}

export function useArchivePlansGoal() {
  return usePlansMutation((plans, id: number) => plans.archiveGoal(id));
}

export function useReplacePlansRoadmap(id: number) {
  return usePlansMutation((plans, input: Schemas['PlansRoadmapInput']) => plans.replaceRoadmap(id, input));
}

export function useSetPlansRoadmapDone() {
  return usePlansMutation((plans, { id, done }: { id: number; done: boolean }) => plans.setRoadmapDone(id, done));
}

export function useCreatePlansTask() {
  return usePlansMutation((plans, input: Schemas['PlansTaskInput']) => plans.createTask(input));
}

export function useUpdatePlansTask(id: number) {
  return usePlansMutation((plans, input: Schemas['PlansTaskInput']) => plans.updateTask(id, input));
}

export function useDeletePlansTask() {
  return usePlansMutation((plans, id: number) => plans.deleteTask(id));
}

export function useSetPlansTaskDone() {
  return usePlansMutation(
    (plans, { id, done }: { id: number; done: boolean }) => plans.setTaskDone(id, done),
    (input) => ({ kind: 'done', ...input }),
  );
}

export function useSetPlansTaskSkipped() {
  return usePlansMutation((plans, { id, skipped }: { id: number; skipped: boolean }) => plans.setTaskSkipped(id, skipped));
}

export function useMovePlansTask() {
  return usePlansMutation(
    (plans, { id, day }: { id: number; day: string }) => plans.moveTask(id, day),
    (input) => ({ kind: 'move', ...input }),
  );
}

export function useReorderPlansTasks() {
  return usePlansMutation(
    (plans, { day, ids }: { day: string; ids: number[] }) => plans.reorderTasks(day, ids),
    (input) => ({ kind: 'reorder', ...input }),
  );
}

export function useSetPlansWeek(week: string) {
  return usePlansMutation((plans, input: Schemas['PlansWeekInput']) => plans.setWeek(week, input));
}

export function useSetPlansMonth(month: string) {
  return usePlansMutation((plans, input: Schemas['PlansTargetsInput']) => plans.setMonth(month, input));
}

export function useCreatePlansPhase() {
  return usePlansMutation((plans, input: Schemas['PlansPhaseInput']) => plans.createPhase(input));
}

/** Changes a phase that hasn't reached its first day; the server answers 409 once it has. */
export function useUpdatePlansPhase(id: number) {
  return usePlansMutation((plans, input: Schemas['PlansPhaseInput']) => plans.updatePhase(id, input));
}

/** Cancels a phase that hasn't reached its first day; the server answers 409 once it has. */
export function useCancelPlansPhase() {
  return usePlansMutation((plans, id: number) => plans.cancelPhase(id));
}

export function useClosePlansPhase(id: number) {
  return usePlansMutation((plans, input: Schemas['PlansClosePhaseInput']) => plans.closePhase(id, input));
}

export function useSavePlansRitual(kind: Schemas['PlansRitualKind'], period: string) {
  return usePlansMutation((plans, input: Schemas['PlansRitualInput']) => plans.saveRitual(kind, period, input));
}
