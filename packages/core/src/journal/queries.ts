import type { QueryClient } from '@tanstack/react-query';
import type { JournalApi, Schemas } from '../api/client';
import { createEntryAutosave } from './autosave';

export const journalKeys = {
  day: (day: string) => ['journal', 'day', day] as const,
  days: ['journal', 'days'] as const,
  search: ['journal', 'search'] as const,
};

export async function refreshJournalLists(qc: QueryClient) {
  await Promise.all([
    qc.invalidateQueries({ queryKey: journalKeys.days }),
    qc.invalidateQueries({ queryKey: journalKeys.search }),
  ]);
}

type EntryResult = Awaited<ReturnType<JournalApi['saveEntry']>>;
type Autosave = ReturnType<typeof createEntryAutosave<EntryResult>>;
const autosaves = new WeakMap<QueryClient, WeakMap<JournalApi, Map<string, Autosave>>>();

export function findEntryAutosave(qc: QueryClient, journal: JournalApi, day: string) {
  return autosaves.get(qc)?.get(journal)?.get(day);
}

// Share the queue across editors, including remounts while a save is in flight.
export function entryAutosave(qc: QueryClient, journal: JournalApi, day: string): Autosave {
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
    autosave = createEntryAutosave(async (text, base) => {
      const saved = await journal.saveEntry(day, text, base);
      text = saved.text ?? text;
      const queryKey = journalKeys.day(day);
      await qc.cancelQueries({ queryKey });
      qc.setQueryData<Schemas['JournalDay']>(queryKey, (current) => {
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
