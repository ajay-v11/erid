import { describe, expect, it } from 'vitest';
import type { Schemas } from '../api/client';
import { pickDay, proposalCardView, receiptCardView, tweakable, tweakDays, tweakedOps } from './cards';
import type { RockyProposal } from './proposals';

const card = (over: Partial<Schemas['RockyCard']> = {}): Schemas['RockyCard'] => ({ lines: [], pace: [], checks: [], ...over });
const proposal = (over: Partial<RockyProposal>): RockyProposal => ({
  id: 4, chat_id: 7, type: 'propose', tool: 'plans_propose_reschedule', module: 'plans', title: 'Pull day to Thursday',
  summary: '', status: 'pending', can_undo: true, ops: [{ op: 'task.move', task: 3, day: '2026-12-17' }],
  card: card({ lines: [{ title: 'Pull day', change: 'Wed 16 Dec → Thu 17 Dec', task_id: 3, goal_id: 2, from: '2026-12-16', day: '2026-12-17' }] }),
  created_at: '2026-12-16T14:32:00Z', updated_at: '2026-12-16T14:32:00Z', ...over,
});
// Wednesday 16 Dec 2026.
const o = { timezone: 'Asia/Kolkata', today: '2026-12-16', goalColour: (id: number) => (id === 2 ? 'fit' : undefined) };

describe('proposal cards', () => {
  it('maps a move with its colour, label and texts', () => {
    const v = proposalCardView(proposal({}), o);
    expect(v).toMatchObject({
      id: '4', title: 'a small idea', text: 'Pull day to Thu 17 Dec', applyLabel: 'Apply', state: 'pending', undoable: true,
      appliedText: 'Applied. Pull day is on Thursday.', undoneText: 'Undone. Pull day is back on Wednesday.',
    });
    expect(v.blocks).toEqual([{ type: 'rows', rows: [{ title: 'Pull day', colour: 'fit', value: 'Wed → Thu' }] }]);
    expect(proposalCardView(proposal({ status: 'applied' }), o).blocks[0]).toMatchObject({ rows: [{ value: 'Wed → Thu done' }] });
    // Across weeks a weekday alone is unclear: keep the dates.
    const far = proposal({ card: card({ lines: [{ title: 'Pull day', change: 'Wed 16 Dec → Tue 22 Dec', from: '2026-12-16', day: '2026-12-22', task_id: 3 }] }) });
    expect(proposalCardView(far, o).blocks[0]).toMatchObject({ rows: [{ value: 'Wed 16 Dec → Tue 22 Dec' }] });
  });

  it('follows the status, and the screen state while pending', () => {
    for (const status of ['applied', 'undone', 'dismissed', 'superseded', 'stale', 'failed'] as const) {
      expect(proposalCardView(proposal({ status }), o).state).toBe(status);
    }
    expect(proposalCardView(proposal({}), o, { mode: 'applying' }).state).toBe('applying');
    expect(proposalCardView(proposal({ status: 'failed', error: 'Server did not answer.' }), o).failedText)
      .toBe("Couldn't apply. Server did not answer. Nothing changed.");
    // Apply never got through: still pending on the server, failed on screen.
    expect(proposalCardView(proposal({}), o, { mode: 'failed', problem: "The server didn't answer" }))
      .toMatchObject({ state: 'failed', failedText: "Couldn't apply. The server didn't answer. Nothing changed." });
  });

  it('tweaks a move to another day of its week and sends the edited ops', () => {
    const p = proposal({});
    expect(tweakable(p)).toEqual([0]);
    expect(tweakDays(p.card.lines[0]!, o.today)).toEqual(['2026-12-16', '2026-12-17', '2026-12-18', '2026-12-19', '2026-12-20']);
    const day = pickDay(p, 0, 'Sat', o.today)!;
    expect(day).toBe('2026-12-19');
    const v = proposalCardView(p, o, { mode: 'tweaking', picks: { 0: day } });
    expect(v.blocks[0]).toMatchObject({ rows: [{ options: ['Wed', 'Thu', 'Fri', 'Sat', 'Sun'], picked: 'Sat', from: 'from Wed' }] });
    expect(tweakedOps(p, { 0: day })).toEqual([{ op: 'task.move', task: 3, day: '2026-12-19' }]);
    expect(proposalCardView(p, o, { mode: 'tweaking', refused: 'Sunday is full.' }).tweakText).toBe('Sunday is full. Pick another day.');
    // Near the end of a week, the next days are offered too.
    expect(tweakDays({ title: 'x', day: '2026-12-20', from: '2026-12-19' }, '2026-12-19')).toHaveLength(7);
  });

  it('shows month locks, goals, phases, pace and journal drafts', () => {
    const month = proposalCardView(proposal({ tool: 'plans_propose_month', can_undo: false, ops: [],
      card: card({ lines: [{ title: 'Gym sessions', change: '12', goal_id: 2 }] }) }), o);
    expect(month).toMatchObject({ applyLabel: 'Set and lock', locks: expect.stringContaining('no undo'), undoable: false });
    expect(tweakable(proposal({ card: card({ lines: [{ title: 'Gym', change: '12' }] }) }))).toEqual([]);

    const goal = proposalCardView(proposal({ tool: 'plans_propose_goal', ops: [], card: card({ lines: [
      { title: 'System design', change: 'new goal', meta: 'life · book' }, { title: 'Caching', meta: 'wk 1' },
    ] }) }), o);
    expect(goal.applyLabel).toBe('Add goal');
    expect(goal.blocks[0]).toEqual({ type: 'goal', colour: 'life', name: 'System design', steps: [{ title: 'Caching', when: 'wk 1' }] });

    const phase = proposalCardView(proposal({ tool: 'plans_propose_phase', ops: [], card: card({ lines: [
      { title: 'Winter Build', change: '12 weeks', meta: 'Mon 4 Jan → Sun 28 Mar', day: '2027-01-04' },
      { title: 'Gym', change: '36', goal_id: 2 },
    ], pace: [{ kind: 'week', period: '2026-W51', before: { committed: 4, achieved: 1, percent: 25 }, after: { committed: 4, achieved: 1, percent: 50 }, targets: [] }] }) }), o);
    expect(phase.blocks[0]).toEqual({ type: 'phase', name: 'Winter Build', length: '12 weeks', range: 'Mon 4 Jan → Sun 28 Mar', targets: [{ colour: 'fit', text: 'Gym · 36' }] });
    expect(phase.blocks[1]).toEqual({ type: 'rows', rows: [{ title: 'This week', value: '25% → 50%', quiet: true }] });
    expect(phase.note).toEqual({ text: 'You can change it until 4 Jan. From its first day it is fixed.', lock: true });

    const draft = proposalCardView(proposal({ tool: 'journal_propose_entry', module: 'journal', ops: [],
      card: card({ day: '2026-12-16', text: 'Push day felt heavy.' }) }), o);
    expect(draft).toMatchObject({ applyLabel: 'Add to page', blocks: [{ type: 'draft', day: 'Wed 16 Dec', words: 4 }] });
    expect(draft.note?.text).toMatch(/end of the page/);
  });
});

describe('receipts', () => {
  const log = (over: Partial<RockyProposal>) => proposal({ type: 'log', tool: 'plans_log_done', status: 'applied', ...over });
  it('shows a log with its time, marks and Undo', () => {
    const v = receiptCardView(log({ card: card({ lines: [
      { title: 'Push day', change: 'done', meta: 'Gym · Wed 16 Dec', goal_id: 2, task_id: 1 },
      { title: 'Read', change: 'skipped', task_id: 2 },
    ] }) }), o);
    expect(v).toMatchObject({ label: 'Logged', time: '8:02p', undoable: true, foot: 'In Plans now.' });
    expect(v.items).toEqual([
      { mark: 'done', title: 'Push day, done', meta: 'Gym · Wed 16 Dec', colour: 'fit' },
      { mark: 'skipped', title: 'Read, skipped' },
    ]);
  });

  it('shows a mood, an undone log and a log that can no longer be undone', () => {
    const mood = receiptCardView(log({ tool: 'journal_log_mood', module: 'journal', card: card({ mood: { value: 3, word: 'tired but good' }, lines: [{ title: 'Good', change: 'mood' }] }) }), o);
    expect(mood).toMatchObject({ label: 'Mood', items: [{ mark: 'mood', level: 4, title: 'Good', meta: 'tired but good' }] });
    const undone = receiptCardView(log({ status: 'undone', card: card({ lines: [{ title: 'Push day', change: 'done' }] }) }), o);
    expect(undone).toMatchObject({ undoable: false, items: [{ mark: 'undone', title: 'Push day', meta: 'Undone' }] });
    expect(undone.foot).toBeUndefined();
    const stuck = receiptCardView(log({ can_undo: false, error: 'You changed it since', card: card({ lines: [{ title: 'Push day', change: 'done' }] }) }), o);
    expect(stuck).toMatchObject({ undoable: false, foot: 'You changed it since.' });
  });
});
