import { QueryClient } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import { ApiError, createApi, isApiError, type Schemas } from '../api/client';
import {
  cacheRockyEvent, cantUndo, messageProposals, proposalActions, rockyKeys, upsertProposal, type RockyProposal,
} from './proposals';

const baseUrl = 'https://erid.test';
const card: Schemas['RockyCard'] = { lines: [{ title: 'Pull day', change: 'Wed 16 Dec → Thu 17 Dec' }], pace: [], checks: [] };
const proposal = (over: Partial<RockyProposal>): RockyProposal => ({
  id: 1, chat_id: 7, type: 'propose', tool: 'plans_propose_reschedule', module: 'plans', title: 'Pull day to Thu 17 Dec',
  summary: 'Pull day: Wed 16 Dec → Thu 17 Dec', status: 'pending', can_undo: true, ops: [{ op: 'task.move', task: 3, day: '2026-12-17' }],
  card, created_at: '2026-12-16T20:00:00Z', updated_at: '2026-12-16T20:00:00Z', ...over,
});

describe('proposal cards', () => {
  it('supersedes older pending cards of the same tool only', () => {
    const list = [proposal({ id: 1 }), proposal({ id: 2, tool: 'plans_propose_week' }), proposal({ id: 3, type: 'log', status: 'applied' })];
    const next = upsertProposal(list, proposal({ id: 4 }));
    expect(next.map((p) => [p.id, p.status])).toEqual([[1, 'superseded'], [2, 'pending'], [3, 'applied'], [4, 'pending']]);
    // An update replaces in place.
    expect(upsertProposal(next, proposal({ id: 4, status: 'applied' })).at(-1)?.status).toBe('applied');
  });

  it('offers the actions each state allows', () => {
    expect(proposalActions(proposal({}))).toEqual(['apply', 'tweak', 'dismiss']);
    expect(proposalActions(proposal({ status: 'applied' }))).toEqual(['undo']);
    expect(proposalActions(proposal({ status: 'applied', can_undo: false }))).toEqual([]);
    for (const status of ['stale', 'failed'] as const) {
      expect(proposalActions(proposal({ status }))).toEqual(['recheck', 'dismiss']);
    }
    for (const status of ['undone', 'dismissed'] as const) {
      expect(proposalActions(proposal({ status }))).toEqual(['recheck']);
    }
    expect(proposalActions(proposal({ status: 'superseded' }))).toEqual([]);
    expect(cantUndo(proposal({ can_undo: false }))).toBe(true);
    expect(cantUndo(proposal({ status: 'applied', can_undo: false }))).toBe(false);
  });

  it('finds a message\'s cards from its receipts', () => {
    const list = [proposal({ id: 1 }), proposal({ id: 2 })];
    const message: Schemas['RockyMessage'] = {
      id: 9, role: 'assistant', text: 'Logged.', created_at: '2026-12-16T20:00:00Z',
      receipts: [{ tool: 'plans_today', type: 'read' }, { tool: 'plans_propose_reschedule', type: 'propose', proposal_id: 2 }],
    };
    expect(messageProposals(list, message).map((p) => p.id)).toEqual([2]);
  });

  it('puts live cards in the cache and reports logs', () => {
    const qc = new QueryClient();
    const event = (p: RockyProposal): Schemas['RockyEvent'] => ({ seq: 1, epoch: 'e', chat_id: 7, turn: 1, type: 'receipt', proposal: p });
    expect(cacheRockyEvent(qc, 7, event(proposal({ id: 1 })))).toBe(false);
    expect(cacheRockyEvent(qc, 7, event(proposal({ id: 2, type: 'log', status: 'applied' })))).toBe(true);
    expect(qc.getQueryData<RockyProposal[]>(rockyKeys.proposals(7))?.map((p) => p.id)).toEqual([1, 2]);
  });
});

describe('proposal client', () => {
  it('sends apply, tweak, preview, recheck, dismiss, undo and mode to their routes', async () => {
    const seen: string[] = [];
    const rocky = createApi({
      baseUrl,
      fetch: async (input) => {
        const req = input as Request;
        const body = req.method === 'GET' ? undefined : await req.json();
        seen.push(`${req.method} ${req.url.slice(baseUrl.length)} ${JSON.stringify(body ?? null)}`);
        if (req.url.endsWith('/preview')) return Response.json({ ok: true, summary: 's', can_undo: true, card });
        if (req.url.endsWith('/chats/7')) return Response.json({ id: 7, title: 'x', mode: 'general', created_at: '', updated_at: '' });
        if (req.url.endsWith('/proposals') && req.method === 'GET') return Response.json([proposal({})]);
        return Response.json(proposal({ status: 'applied' }));
      },
    }).rocky;
    const ops = [{ op: 'task.move', task: 3, day: '2026-12-18' }];
    await rocky.apply(1);
    await rocky.apply(1, ops);
    await expect(rocky.preview(1, ops)).resolves.toMatchObject({ ok: true });
    await rocky.recheck(1);
    await rocky.dismiss(1);
    await rocky.undo(1);
    await rocky.setMode(7, 'general');
    await rocky.proposals(7);
    await rocky.create('general');
    expect(seen).toEqual([
      'POST /api/rocky/proposals/1/apply {}',
      `POST /api/rocky/proposals/1/apply ${JSON.stringify({ ops })}`,
      `POST /api/rocky/proposals/1/preview ${JSON.stringify({ ops })}`,
      'POST /api/rocky/proposals/1/recheck {}',
      'POST /api/rocky/proposals/1/dismiss {}',
      'POST /api/rocky/proposals/1/undo {}',
      'PATCH /api/rocky/chats/7 {"mode":"general"}',
      'GET /api/rocky/chats/7/proposals null',
      'POST /api/rocky/chats {"mode":"general"}',
    ]);
  });

  it('carries the stale proposal on a 409', async () => {
    const stale = proposal({ status: 'stale', error: 'Things changed since this was proposed.' });
    const rocky = createApi({
      baseUrl,
      fetch: vi.fn(async () => Response.json({ error: 'stale', message: 'Things changed since', proposal: stale }, { status: 409 })),
    }).rocky;
    const err = await rocky.apply(1).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(isApiError(err, 'stale') && err.proposal?.status).toBe('stale');
  });
});
