import { useCallback, useEffect } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { JournalApi, Schemas } from '../api/client';
import { useCore } from '../context';
import { entryAutosave, findEntryAutosave, journalKeys, refreshJournalLists } from './queries';
export { journalKeys } from './queries';

export function useDay(day: string) {
  const { api: { journal } } = useCore();
  return useQuery({ queryKey: journalKeys.day(day), queryFn: () => journal.day(day) });
}

export function useJournalDays(from: string, to: string) {
  const { api: { journal } } = useCore();
  return useQuery({ queryKey: [...journalKeys.days, from, to], queryFn: () => journal.days(from, to) });
}

export function useJournalSearch(query: string) {
  const { api: { journal } } = useCore();
  const q = query.trim();
  return useQuery({ queryKey: [...journalKeys.search, q], queryFn: () => journal.search(q), enabled: q !== '' });
}

/** Save the latest edit after a pause; flush on day change or unmount. */
export function useSaveEntry(day: string) {
  const { api: { journal } } = useCore();
  const qc = useQueryClient();
  const save = useCallback((text: string, base?: number) => {
    const result = entryAutosave(qc, journal, day).schedule(text, base);
    // Callers may handle the returned error, including when a background flush fails.
    void result.catch(() => {});
    return result;
  }, [qc, journal, day]);
  const flush = useCallback(async () => findEntryAutosave(qc, journal, day)?.flush(), [qc, journal, day]);
  useEffect(() => () => { void flush().catch(() => {}); }, [flush]);
  return { save, flush };
}

function useJournalEdit<T, V>(day: string, edit: (journal: JournalApi, input: V) => Promise<T>) {
  const { api: { journal } } = useCore();
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: V) => edit(journal, input),
    onSuccess: () => Promise.all([
      qc.invalidateQueries({ queryKey: journalKeys.day(day) }),
      refreshJournalLists(qc),
    ]),
  });
}

export function useSaveMood(day: string) {
  return useJournalEdit(day, (journal, mood: Schemas['JournalMoodInput']) => journal.saveMood(day, mood));
}

export function useDeleteMood(day: string) {
  return useJournalEdit(day, (journal, _input: void) => journal.deleteMood(day));
}

export function useCreateMoment(day: string) {
  return useJournalEdit(day, (journal, moment: Schemas['JournalMomentInput']) => journal.createMoment(day, moment));
}

export function useUpdateMoment(day: string) {
  return useJournalEdit(day, (journal, { id, changes }: { id: number; changes: Schemas['JournalMomentInput'] }) =>
    journal.updateMoment(id, changes));
}

export function useDeleteMoment(day: string) {
  return useJournalEdit(day, (journal, id: number) => journal.deleteMoment(id));
}
