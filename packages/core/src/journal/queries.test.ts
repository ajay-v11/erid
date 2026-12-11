import { QueryClient } from '@tanstack/react-query';
import { expect, it, vi } from 'vitest';
import { createJournalApi, type Schemas } from '../api/client';
import { entryAutosave, journalKeys } from './queries';

it('an in-flight day refetch cannot overwrite the saved entry', async () => {
  const client = new QueryClient();
  const day = '2026-12-11';
  const key = journalKeys.day(day);
  const old: Schemas['JournalDay'] = {
    day, timezone: 'UTC', moments: [],
    entry: { day, text: 'Before', created_at: 1, updated_at: 1 },
  };
  client.setQueryData(key, old);
  let completeRefetch!: (day: Schemas['JournalDay']) => void;
  const refetch = client.fetchQuery({
    queryKey: key,
    queryFn: () => new Promise<Schemas['JournalDay']>((resolve) => { completeRefetch = resolve; }),
  }).catch(() => {});

  const journal = createJournalApi();
  vi.spyOn(journal, 'saveEntry').mockResolvedValue({ updated_at: 2 });
  const autosave = entryAutosave(client, journal, day);
  const save = autosave.schedule('After');
  await autosave.flush();
  await save;
  completeRefetch(old);
  await refetch;

  expect(client.getQueryData(key)).toEqual({
    ...old, entry: { day, text: 'After', created_at: 1, updated_at: 2 },
  });
});
