import { QueryClient, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { expect, it, vi } from 'vitest';
import { ApiError, createApi, type Schemas } from '../api/client';
import { useCore } from '../context';
import { useRockyProposals } from './hooks';
import { rockyKeys, type RockyProposal } from './proposals';

vi.mock(import('@tanstack/react-query'), async (importOriginal) => ({
  ...await importOriginal(),
  useMutation: vi.fn(),
  useQuery: vi.fn(),
  useQueryClient: vi.fn(),
}));
vi.mock(import('../context'), () => ({ useCore: vi.fn() }));

const card: Schemas['RockyCard'] = { lines: [], pace: [], checks: [] };
const pending: RockyProposal = {
  id: 1, chat_id: 7, type: 'propose', tool: 'plans_propose_reschedule', module: 'plans', title: 'Move', summary: '',
  status: 'pending', can_undo: true, ops: [], card, created_at: '', updated_at: '',
};

it('keeps the card in the cache through apply, stale and undo, and refreshes Planning and Journal', async () => {
  const qc = new QueryClient();
  qc.setQueryData(rockyKeys.proposals(7), [pending]);
  const invalidate = vi.spyOn(qc, 'invalidateQueries');
  const api = createApi();
  vi.mocked(useQueryClient).mockReturnValue(qc);
  vi.mocked(useCore).mockReturnValue({ api, platform: {} as ReturnType<typeof useCore>['platform'] });
  vi.mocked(useQuery).mockReturnValue({} as ReturnType<typeof useQuery>);
  vi.mocked(useMutation).mockImplementation((opts) => opts as unknown as ReturnType<typeof useMutation>);

  const hook = useRockyProposals(7) as unknown as Record<string, {
    onSuccess?: (p: RockyProposal) => void; onError?: (e: unknown) => void; onSettled?: () => Promise<unknown>;
  }>;
  hook.apply!.onError!(new ApiError(409, { error: 'stale', message: 'x', proposal: { ...pending, status: 'stale' } }));
  expect(qc.getQueryData<RockyProposal[]>(rockyKeys.proposals(7))?.[0]?.status).toBe('stale');
  hook.apply!.onSuccess!({ ...pending, status: 'applied' });
  expect(qc.getQueryData<RockyProposal[]>(rockyKeys.proposals(7))?.[0]?.status).toBe('applied');
  await hook.undo!.onSettled!();
  expect(invalidate.mock.calls.map(([f]) => f?.queryKey)).toEqual([['plans'], ['journal']]);
});
