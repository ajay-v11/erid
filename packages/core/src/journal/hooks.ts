import { useCallback, useEffect } from 'react';
import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query';
import type { JournalApi, Schemas } from '../api/client';
import { useCore } from '../context';
import { createEntryAutosave } from './autosave';

export const journalKeys = {
  day: (day: string) => ['journal', 'day', day] as const,
  days: ['journal', 'days'] as const,
  search: ['journal', 'search'] as const,
};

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

async function refreshJournalLists(qc: QueryClient) {
  await Promise.all([
    qc.invalidateQueries({ queryKey: journalKeys.days }),
    qc.invalidateQueries({ queryKey: journalKeys.search }),
  ]);
}

type EntryResult = Awaited<ReturnType<JournalApi['saveEntry']>>;
type Autosave = ReturnType<typeof createEntryAutosave<EntryResult>>;
const autosaves = new WeakMap<QueryClient, WeakMap<JournalApi, Map<string, Autosave>>>();

// Share the queue across editors for the same day, including remounts
// while an earlier save is still in flight.
function entryAutosave(qc: QueryClient, journal: JournalApi, day: string): Autosave {
  let clients = autosaves.get(qc);
  if (!clients) {
    clients = new WeakMap();
    autosaves.set(qc, clients);
  }
  let days = clients.get(journal);
  if (!days) {
    days = new Map();
    clients.set(journal, days);
  }
  let autosave = days.get(day);
  if (!autosave) {
    autosave = createEntryAutosave(async (text) => {
      const saved = await journal.saveEntry(day, text);
      qc.setQueryData<Schemas['JournalDay']>(journalKeys.day(day), (current) => {
        if (!current) return undefined;
        // Match Go's TrimSpace, including Unicode whitespace.
        const entry = /^\p{White_Space}*$/u.test(text) ? undefined : {
          day,
          text,
          created_at: current.entry?.created_at ?? saved.updated_at,
          updated_at: saved.updated_at,
        };
        return { ...current, entry };
      });
      void refreshJournalLists(qc);
      return saved;
    });
    days.set(day, autosave);
  }
  return autosave;
}

/** Save the latest edit after a pause; flush on day change or unmount. */
export function useSaveEntry(day: string) {
  const { api: { journal } } = useCore();
  const qc = useQueryClient();
  const save = useCallback((text: string) => {
    const result = entryAutosave(qc, journal, day).schedule(text);
    // Callers may handle the returned error, including when a background flush fails.
    void result.catch(() => {});
    return result;
  }, [qc, journal, day]);
  const flush = useCallback(async () => autosaves.get(qc)?.get(journal)?.get(day)?.flush(), [qc, journal, day]);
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
