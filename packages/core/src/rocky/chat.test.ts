import { describe, expect, it } from 'vitest';
import type { Schemas } from '../api/client';
import {
  applyRockyEvent, budgetBar, chatItems, chatListLine, chatSubtitle, costLabel, groupChats, newestChat,
  placeholderFor, quickReplies, replyMeta, rupees, startTurn,
  chatMeta, contextUse, offersGoals, trashItems,
} from './chat';
import type { RockyEvent } from './stream';

type Chat = Schemas['RockyChat'];
type Message = Schemas['RockyMessage'];

const tz = 'Asia/Kolkata';
const now = new Date('2026-12-08T20:10:00+05:30'); // Tuesday
const chat = (id: number, updated: string, extra: Partial<Chat> = {}): Chat =>
  ({ id, title: `Chat ${id}`, mode: 'goals', created_at: updated, updated_at: updated, ...extra }) as Chat;
const msg = (id: number, role: string, text: string, at: string, extra: Partial<Message> = {}): Message =>
  ({ id, role, text, created_at: at, ...extra }) as Message;
const ev = (e: Partial<RockyEvent>) => ({ seq: 1, chat_id: 1, turn: 1, ...e }) as RockyEvent;

describe('the chat list', () => {
  it('groups newest first into Today, This week and Earlier', () => {
    const list = [
      chat(1, '2026-11-24T10:00:00+05:30'),
      chat(2, '2026-12-08T13:40:00+05:30', { mode: 'general' }),
      chat(3, '2026-12-06T09:00:00+05:30'),
      chat(4, '2026-12-08T20:02:00+05:30'),
    ];
    const groups = groupChats(list, now, tz);
    expect(groups.map((g) => g.label)).toEqual(['Today', 'This week', 'Earlier']);
    expect(groups[0]!.rows.map((r) => [r.id, r.when, r.meta])).toEqual([[4, '8:02p', 'Goals'], [2, '1:40p', 'General']]);
    expect(groups[1]!.rows[0]!.when).toBe('Sun');
    expect(groups[2]!.rows[0]!.when).toBe('24 Nov');
    expect(newestChat(list)?.id).toBe(4);
    expect(newestChat([])).toBeUndefined();
  });

  it('counts chats in words', () => {
    expect(chatListLine(1)).toBe('One chat. Rocky opens it.');
    expect(chatListLine(7)).toBe('Seven chats. Rocky opens the newest.');
    expect(chatListLine(40)).toBe('40 chats. Rocky opens the newest.');
  });

  it('words each mode', () => {
    expect(chatSubtitle({ mode: 'goals' }, { name: 'DeepSeek V4.1 Flash' })).toBe('Goals · DeepSeek V4.1 Flash');
    expect(chatSubtitle({ mode: 'general' })).toBe('General');
    expect(placeholderFor('goals', false)).toBe('Tell me what you did');
    expect(placeholderFor('general', false)).toBe('Ask me anything');
    expect(placeholderFor('goals', true)).toBe('Ask or tell me anything');
    expect(quickReplies('goals').map((q) => q.label)).toEqual(['Plan tomorrow', "How's my phase?", 'Log workout']);
    expect(quickReplies('general').find((q) => !q.send)?.text).toBe('Ideas for ');
  });
});

describe('money', () => {
  it('writes rupees like the boards and converts USD at the owner rate', () => {
    expect(rupees(0.123)).toBe('₹0.12');
    expect(rupees(186.4)).toBe('₹186');
    expect(rupees(12500)).toBe('₹12,500');
    expect(costLabel({ cost: 0.31, currency: 'INR' })).toBe('₹0.31');
    expect(costLabel({ cost: 0.002, currency: 'USD' }, 90)).toBe('₹0.18');
    expect(costLabel({ cost: 0.002, currency: 'USD' })).toBe('$0.0020');
    expect(costLabel({})).toBeUndefined();
  });

  it('shows the model and the failing provider only on a fallback reply', () => {
    const at = '2026-12-08T20:00:00+05:30';
    expect(replyMeta(msg(1, 'assistant', 'x', at, { cost: 0.14, currency: 'INR', model: 'DeepSeek' }))).toEqual({ cost: '₹0.14' });
    expect(replyMeta(msg(2, 'assistant', 'x', at, { cost: 0.31, currency: 'INR', model: 'Grok 4.20 fast', fallback: true }), { provider: 'sarvam' }))
      .toEqual({ cost: '₹0.31', model: 'Grok 4.20 fast', note: "Sarvam didn't answer, so this one used the fallback" });
    expect(replyMeta(msg(3, 'assistant', 'x', at, { partial: true }))).toEqual({ note: 'Stopped' });
    expect(replyMeta(msg(4, 'assistant', '', at, { partial: true, error: 'Reply interrupted' }))).toEqual({ note: 'Reply interrupted' });
    expect(replyMeta(msg(5, 'user', 'x', at))).toBeUndefined();
  });

  it('warns at 80% until dismissed for the month, and stays on once over', () => {
    expect(budgetBar(undefined, '2026-12', null)).toBeUndefined();
    expect(budgetBar({ spent_inr: 50, warn: false, over: false }, '2026-12', null)).toBeUndefined();
    const warn = { monthly_inr: 500, spent_inr: 412, warn: true, over: false };
    expect(budgetBar(warn, '2026-12', null)).toEqual({ kind: 'warn', key: '2026-12', text: '₹412 of ₹500 used this month. Rocky keeps going; this is a heads-up.' });
    expect(budgetBar(warn, '2026-12', '2026-12')).toBeUndefined();
    expect(budgetBar(warn, '2027-01', '2026-12')?.kind).toBe('warn');
    const over = { monthly_inr: 500, spent_inr: 512, warn: true, over: true };
    expect(budgetBar(over, '2026-12', '2026-12')).toEqual({ kind: 'over', text: 'Over budget: ₹512 of ₹500 this month. Nothing is blocked. Change the budget on the web.' });
  });
});

describe('the conversation', () => {
  const saved = [
    msg(1, 'user', 'did push day', '2026-12-07T23:50:00+05:30'),
    msg(2, 'assistant', 'Logged it.', '2026-12-08T00:05:00+05:30', { cost: 0.02, currency: 'INR' }),
    msg(3, 'tool', '{}', '2026-12-08T00:05:00+05:30'),
    msg(4, 'user', 'and reading?', '2026-12-08T20:02:00+05:30'),
  ];

  it('labels a new day and a gap of over an hour, and skips tool rows', () => {
    const items = chatItems(saved, null, { now, timezone: tz });
    expect(items.map((i) => i.kind)).toEqual(['day', 'user', 'day', 'rocky', 'day', 'user']);
    expect(items[0]).toMatchObject({ label: 'Yesterday · 11:50 pm' });
    expect(items[4]).toMatchObject({ label: 'Today · 8:02 pm' });
    expect(items[3]).toMatchObject({ text: 'Logged it.', meta: { cost: '₹0.02' } });
  });

  it('folds stream events into the live turn', () => {
    let turn = startTurn(saved, 'hi');
    expect(turn).toMatchObject({ after: 4, sent: 'hi', text: '', phase: 'waiting' });
    turn = applyRockyEvent(turn, ev({ type: 'start' }));
    turn = applyRockyEvent(turn, ev({ type: 'round', model: 'Grok', fallback: true }));
    turn = applyRockyEvent(turn, ev({ type: 'delta', text: 'Hel' }));
    turn = applyRockyEvent(turn, ev({ type: 'delta', text: 'lo' }));
    expect(turn).toMatchObject({ text: 'Hello', phase: 'streaming', model: 'Grok', fallback: true });
    turn = applyRockyEvent(turn, ev({ type: 'done', stopped: true }));
    expect(turn).toMatchObject({ phase: 'done', stopped: true });
  });

  it('shows the sent text and pebbles, then the stream, and drops them once saved', () => {
    const live = startTurn(saved, 'hi');
    const opts = { now, timezone: tz };
    expect(chatItems(saved, live, opts).slice(-2)).toMatchObject([{ kind: 'user', text: 'hi', pending: true }, { kind: 'thinking' }]);
    const streaming = { ...live, text: 'Hel', phase: 'streaming' as const };
    expect(chatItems(saved, streaming, opts).at(-1)).toMatchObject({ kind: 'live', text: 'Hel' });
    const withUser = [...saved, msg(5, 'user', 'hi', '2026-12-08T20:09:00+05:30')];
    expect(chatItems(withUser, streaming, opts).filter((i) => i.kind === 'user' && i.pending)).toEqual([]);
    const withReply = [...withUser, msg(6, 'assistant', 'Hello', '2026-12-08T20:09:05+05:30')];
    const done = chatItems(withReply, { ...streaming, phase: 'done' }, opts);
    expect(done.filter((i) => i.kind === 'live' || i.kind === 'thinking')).toEqual([]);
    expect(done.at(-1)).toMatchObject({ kind: 'rocky', text: 'Hello' });
    // A first message in an empty chat gets a day label too.
    expect(chatItems([], startTurn([], 'hi'), opts).map((i) => i.kind)).toEqual(['day', 'user', 'thinking']);
  });
});

describe('cards, trash, context and modes', () => {
  it('puts a reply\'s cards after it, and live cards before the reply is saved', () => {
    const at = '2026-12-08T20:00:00+05:30';
    const messages = [
      msg(1, 'user', 'did push day', at),
      msg(2, 'assistant', '', at, { receipts: [{ tool: 'plans_log_done', type: 'log', proposal_id: 9 }, { tool: 'plans_today', type: 'read' }] }),
    ];
    const items = chatItems(messages, null, { now, timezone: tz, marks: [{ after: 2, text: 'Now in Goals · 8:10 pm' }] });
    expect(items.map((i) => i.kind)).toEqual(['day', 'user', 'card', 'mark']);
    let turn = startTurn(messages, 'move gym');
    turn = applyRockyEvent(turn, ev({ type: 'receipt', proposal: { id: 10 } as Schemas['RockyProposal'] }));
    turn = applyRockyEvent(turn, ev({ type: 'receipt', proposal: { id: 10 } as Schemas['RockyProposal'] }));
    turn = applyRockyEvent(turn, ev({ type: 'delta', text: 'Here is an idea' }));
    expect(turn.proposals).toEqual([10]);
    const live = chatItems(messages, turn, { now, timezone: tz });
    expect(live.slice(-2)).toEqual([{ kind: 'live', key: 'live', text: 'Here is an idea' }, { kind: 'card', key: 'p10', proposalId: 10 }]);
  });

  it('counts messages, days left in the trash and context', () => {
    expect(chatMeta({ mode: 'goals', messages: 14 })).toBe('Goals · 14 messages');
    expect(chatMeta({ mode: 'general', messages: 1 })).toBe('General · 1 message');
    expect(chatMeta({ mode: 'general' })).toBe('General');
    const trash = trashItems([
      chat(1, '2026-11-01T10:00:00Z', { mode: 'general', title: 'Gym split ideas', trashed_at: '2026-11-24T10:00:00+05:30' }),
      chat(2, '2026-11-01T10:00:00Z', { trashed_at: '2026-11-08T21:00:00+05:30' }),
    ], now, tz);
    expect(trash).toEqual([
      { id: 1, title: 'Gym split ideas', meta: 'General · deleted 24 Nov', left: '16 days left' },
      { id: 2, title: 'Chat 2', meta: 'Goals · deleted 8 Nov', left: 'goes today' },
    ]);
    const at = '2026-12-08T20:00:00+05:30';
    expect(contextUse([msg(1, 'assistant', 'x', at, { context: 7400 }), msg(2, 'user', 'y', at)], 8000))
      .toEqual({ used: '7.4k', of: '8k', percent: 93, mark: 80 });
    expect(contextUse([msg(1, 'assistant', 'x', at, { context: 7400 })], undefined)).toBeUndefined();
  });

  it('offers Goals only under General\'s newest reply that mentions it', () => {
    const at = '2026-12-08T20:00:00+05:30';
    const said = [msg(1, 'user', 'move gym', at), msg(2, 'assistant', 'That needs Goals mode. Switch?', at)];
    expect(offersGoals('general', said, false)).toBe(true);
    expect(offersGoals('general', said, true)).toBe(false);
    expect(offersGoals('goals', said, false)).toBe(false);
    expect(offersGoals('general', [msg(1, 'assistant', 'Kafka keeps a log.', at)], false)).toBe(false);
  });
});
