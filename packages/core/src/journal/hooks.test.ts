import { QueryClient, useQueryClient } from '@tanstack/react-query';
import { expect, it, vi } from 'vitest';
import { createApi, type Schemas } from '../api/client';
import { useCore } from '../context';
import { journalKeys, useSaveEntry } from './hooks';

vi.mock(import('react'), async (importOriginal) => ({
  ...await importOriginal(),
  useCallback: (callback) => callback,
  useEffect: () => {},
}));
vi.mock(import('@tanstack/react-query'), async (importOriginal) => ({
  ...await importOriginal(),
  useQueryClient: vi.fn(),
}));
vi.mock(import('../context'), () => ({ useCore: vi.fn() }));

it('merges the saved entry into day detail and invalidates only the lists', async () => {
  const qc = new QueryClient();
  const api = createApi();
  vi.mocked(useQueryClient).mockReturnValue(qc);
  vi.mocked(useCore).mockReturnValue({ api, platform: {} as ReturnType<typeof useCore>['platform'] });
  vi.spyOn(api.journal, 'saveEntry')
    .mockResolvedValueOnce({ updated_at: 123 })
    .mockResolvedValueOnce({ updated_at: 124 });
  const invalidate = vi.spyOn(qc, 'invalidateQueries');
  const day = '2026-12-11';
  const detail: Schemas['JournalDay'] = {
    day,
    timezone: 'America/New_York',
    entry: { day, text: 'Old', created_at: 50, updated_at: 75 },
    mood: { day, value: 3, word: 'Calm', updated_at: 90 },
    moments: [{ id: 1, day, at: 90, text: 'Tea', created_at: 90, updated_at: 90 }],
  };
  const key = journalKeys.day(day);
  qc.setQueryData(key, detail);
  const { save, flush } = useSaveEntry(day);

  const saved = save('New text');
  await flush();
  await expect(saved).resolves.toEqual({ updated_at: 123 });
  expect(qc.getQueryData(key)).toEqual({
    ...detail,
    entry: { day, text: 'New text', created_at: 50, updated_at: 123 },
  });
  expect(invalidate.mock.calls).toEqual([
    [{ queryKey: journalKeys.days }],
    [{ queryKey: journalKeys.search }],
  ]);

  const deleted = save(' \u0085\u2003');
  await flush();
  await expect(deleted).resolves.toEqual({ updated_at: 124 });
  expect(qc.getQueryData(key)).toEqual({ ...detail, entry: undefined });
});
