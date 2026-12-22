// What the Rocky chat screens show, as plain data: the chat list groups,
// header lines, quick replies, per-reply cost and fallback notes, the
// budget bar and the live turn. No UI here, so a native client can reuse it.

import type { Schemas } from '../api/client';
import type { RockyEvent } from './stream';
import { daysBetween, formatDayMonth, formatTaskTime, localClock, weekdayIndex, weekdayShortNames, type CivilDate } from '../plans/logic/dates';

type Chat = Schemas['RockyChat'];
type Message = Schemas['RockyMessage'];
type Budget = Schemas['ModelBudget'];

/**
 * What the current API can do. The screens hide the controls that are false
 * and the dev fixtures route shows them.
 * TODO(stage 4): the compaction summary has no endpoint yet.
 */
export const rockyCaps = {
  rename: true,
  trash: true,
  setMode: true,
  contextWindow: true,
  summary: false,
} as const;
export type RockyCaps = { [K in keyof typeof rockyCaps]: boolean };

export type RockyMode = 'goals' | 'general';
export const modeOf = (chat?: Pick<Chat, 'mode'>): RockyMode => (chat?.mode === 'general' ? 'general' : 'goals');
export const modeName = (mode: RockyMode) => (mode === 'general' ? 'General' : 'Goals');

export const modeLines: Record<RockyMode, string> = {
  goals: 'Goals knows your plans. It logs what you did and suggests changes, and nothing moves until you tap.',
  general: 'General is just a chat. Rocky can read your day but changes nothing in your plans.',
};

export type QuickReply = { label: string; /** Sent as is, or put in the box to finish. */ send: boolean; text: string };

export function quickReplies(mode: RockyMode): QuickReply[] {
  if (mode === 'general') {
    return [
      { label: 'Explain simply', send: true, text: 'Explain simply' },
      { label: 'Summarise this', send: true, text: 'Summarise this' },
      { label: 'Ideas for…', send: false, text: 'Ideas for ' },
    ];
  }
  return [
    { label: 'Plan tomorrow', send: true, text: 'Plan tomorrow' },
    { label: "How's my phase?", send: true, text: "How's my phase?" },
    { label: 'Log workout', send: false, text: 'Log workout: ' },
  ];
}

export function placeholderFor(mode: RockyMode, wide: boolean): string {
  if (wide) return 'Ask or tell me anything';
  return mode === 'general' ? 'Ask me anything' : 'Tell me what you did';
}

/** The header subtitle: "Goals · DeepSeek V4.1 Flash". */
export function chatSubtitle(chat: Pick<Chat, 'mode'> | undefined, model?: { name: string }): string {
  const mode = modeName(modeOf(chat));
  return model?.name ? `${mode} · ${model.name}` : mode;
}

// ---- the chat list ----

export type ChatRow = { id: number; title: string; mode: RockyMode; meta: string; when: string };

/** 'Goals · 14 messages', or just the mode before the first message. */
export function chatMeta(chat: Pick<Chat, 'mode' | 'messages'>): string {
  const mode = modeName(modeOf(chat));
  const n = chat.messages ?? 0;
  return n ? `${mode} · ${n} ${n === 1 ? 'message' : 'messages'}` : mode;
}
export type ChatGroup = { label: 'Today' | 'This week' | 'Earlier'; rows: ChatRow[] };

const localDate = (iso: string, timezone: string) => localClock(new Date(iso), timezone);

/** When a chat last moved: '8:02p' today, a weekday this week, '24 Nov' before. */
export function chatWhen(iso: string, today: CivilDate, timezone: string): string {
  const { date, minutes } = localDate(iso, timezone);
  const ago = daysBetween(date, today);
  if (ago <= 0) return formatTaskTime(minutes);
  if (ago < 7) return weekdayShortNames[weekdayIndex(date)]!;
  return formatDayMonth(date);
}

/** Newest first, in Today / This week (the last seven days) / Earlier. */
export function groupChats(list: Chat[], now: Date, timezone: string): ChatGroup[] {
  const today = localClock(now, timezone).date;
  const groups: ChatGroup[] = [
    { label: 'Today', rows: [] }, { label: 'This week', rows: [] }, { label: 'Earlier', rows: [] },
  ];
  const sorted = [...list].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at));
  for (const chat of sorted) {
    const ago = daysBetween(localDate(chat.updated_at, timezone).date, today);
    const mode = modeOf(chat);
    const row = { id: chat.id, title: chat.title || 'New chat', mode, meta: chatMeta(chat), when: chatWhen(chat.updated_at, today, timezone) };
    groups[ago <= 0 ? 0 : ago < 7 ? 1 : 2]!.rows.push(row);
  }
  return groups.filter((g) => g.rows.length > 0);
}

const counts = ['No', 'One', 'Two', 'Three', 'Four', 'Five', 'Six', 'Seven', 'Eight', 'Nine', 'Ten', 'Eleven', 'Twelve'];

/** "Seven chats. Rocky opens the newest." */
export function chatListLine(n: number): string {
  if (n === 0) return 'No chats yet. Start one and Rocky keeps it here.';
  const word = counts[n] ?? String(n);
  return n === 1 ? 'One chat. Rocky opens it.' : `${word} chats. Rocky opens the newest.`;
}

/** The newest active chat, which the Rocky tab opens. */
export function newestChat(list: Chat[] | undefined): Chat | undefined {
  if (!list || list.length === 0) return undefined;
  return list.reduce((a, b) => (Date.parse(b.updated_at) > Date.parse(a.updated_at) ? b : a));
}

// ---- the trash ----

export const trashDays = 30;
export type TrashItem = { id: number; title: string; meta: string; left: string };

/** 'General · deleted 3 Dec' and '14 days left' (chats go for good after 30 days). */
export function trashItems(list: Chat[], now: Date, timezone: string): TrashItem[] {
  const today = localClock(now, timezone).date;
  return list.filter((c) => c.trashed_at).map((c) => {
    const day = localDate(c.trashed_at!, timezone).date;
    const left = Math.max(0, trashDays - daysBetween(day, today));
    return {
      id: c.id, title: c.title || 'New chat',
      meta: `${modeName(modeOf(c))} · deleted ${formatDayMonth(day)}`,
      left: left === 0 ? 'goes today' : left === 1 ? '1 day left' : `${left} days left`,
    };
  });
}

export const trashCount = (n: number) => (n === 1 ? '1 chat' : `${n} chats`);

// ---- context ----

export type ContextUse = { used: string; of: string; percent: number; mark: number };

const kTokens = (n: number) => (n >= 1000 ? `${(n / 1000).toFixed(1).replace(/\.0$/, '')}k` : String(n));

/**
 * How full the last call was against the limit a call aims for: the
 * header's hairline and ChatOptions' "7.4k of 8k". Gold past 80%.
 */
export function contextUse(messages: Message[], limit: number | undefined): ContextUse | undefined {
  if (!limit) return undefined;
  const last = [...messages].reverse().find((m) => m.role === 'assistant' && (m.context ?? 0) > 0);
  if (!last) return undefined;
  const n = last.context!;
  return { used: kTokens(n), of: kTokens(limit), percent: Math.min(100, Math.round((n / limit) * 100)), mark: 80 };
}

// ---- modes ----

/**
 * General can't change plans; asked to, Rocky says it needs Goals and the
 * newest reply gets a "Switch to Goals" button.
 */
export function offersGoals(mode: RockyMode, messages: Message[], busy: boolean): boolean {
  if (mode !== 'general' || busy) return false;
  const last = messages[messages.length - 1];
  return last?.role === 'assistant' && /\bGoals\b/.test(last.text);
}

// ---- money ----

/** Rupees as the boards write them: '₹0.12' under ₹10, '₹186' above. */
export function rupees(v: number): string {
  if (v >= 10) return `₹${Math.round(v).toLocaleString('en-IN')}`;
  return `₹${v.toFixed(2)}`;
}

/** A reply's cost in rupees, converting USD at the owner's rate when known. */
export function costInRupees(m: Pick<Message, 'cost' | 'currency'>, usdInr?: number): number | undefined {
  if (m.cost === undefined || m.cost === null) return undefined;
  const cur = (m.currency ?? 'INR').toUpperCase();
  if (cur === 'INR') return m.cost;
  if (cur === 'USD' && usdInr) return m.cost * usdInr;
  return undefined;
}

export function costLabel(m: Pick<Message, 'cost' | 'currency'>, usdInr?: number): string | undefined {
  const inr = costInRupees(m, usdInr);
  if (inr !== undefined) return rupees(inr);
  if (m.cost && (m.currency ?? '').toUpperCase() === 'USD') return `$${m.cost.toFixed(4)}`;
  return undefined;
}

/** The sum of every reply in the transcript, in rupees. */
export function chatCost(messages: Message[], usdInr?: number): number {
  return messages.reduce((sum, m) => sum + (costInRupees(m, usdInr) ?? 0), 0);
}

const providerNames: Record<string, string> = { sarvam: 'Sarvam', deepseek: 'DeepSeek', xai: 'xAI', anthropic: 'Claude', openai: 'OpenAI' };
export const providerName = (p: string) => providerNames[p.toLowerCase()] ?? (p.charAt(0).toUpperCase() + p.slice(1));

export type ReplyMeta = { cost?: string; model?: string; note?: string };

/**
 * The quiet line under a reply: '₹0.31 · Grok 4.20 fast · Sarvam didn't answer,
 * so this one used the fallback'. The model shows only on a fallback reply.
 */
export function replyMeta(m: Message, opts: { usdInr?: number; provider?: string } = {}): ReplyMeta | undefined {
  if (m.role !== 'assistant') return undefined;
  const out: ReplyMeta = {};
  const cost = costLabel(m, opts.usdInr);
  if (cost) out.cost = cost;
  if (m.fallback) {
    if (m.model) out.model = m.model;
    out.note = opts.provider ? `${providerName(opts.provider)} didn't answer, so this one used the fallback` : 'The main model didn\'t answer, so this one used the fallback';
  }
  if (m.partial) out.note = out.note ? `${out.note} · stopped` : 'Stopped';
  if (m.error) out.note = m.error;
  return out.cost || out.note ? out : undefined;
}

// ---- budget ----

export type BudgetBar =
  | { kind: 'warn'; text: string; key: string }
  | { kind: 'over'; text: string };

/**
 * The bar under the chat header: a heads-up at 80% (dismissable once a
 * month) and a warm one past 100% that stays. Never blocks.
 */
export function budgetBar(budget: Budget | undefined, month: string | undefined, dismissed: string | null): BudgetBar | undefined {
  if (!budget?.monthly_inr) return undefined;
  const of = `${rupees(budget.spent_inr)} of ${rupees(budget.monthly_inr)}`;
  if (budget.over) return { kind: 'over', text: `Over budget: ${of} this month. Nothing is blocked. Change the budget on the web.` };
  if (budget.warn) {
    const key = month ?? '';
    if (dismissed === key) return undefined;
    return { kind: 'warn', key, text: `${of} used this month. Rocky keeps going; this is a heads-up.` };
  }
  return undefined;
}

export const budgetDismissKey = 'erid.rocky.budget-warn-ok';

// ---- the conversation ----

export function dayLabel(iso: string, now: Date, timezone: string): string {
  const at = localDate(iso, timezone);
  const today = localClock(now, timezone).date;
  const ago = daysBetween(at.date, today);
  const h = Math.floor(at.minutes / 60), mm = at.minutes % 60;
  const clock = `${h % 12 === 0 ? 12 : h % 12}:${String(mm).padStart(2, '0')} ${h < 12 ? 'am' : 'pm'}`;
  const day = ago <= 0 ? 'Today' : ago === 1 ? 'Yesterday' : ago < 7 ? weekdayShortNames[weekdayIndex(at.date)] : formatDayMonth(at.date);
  return `${day} · ${clock}`;
}

export type LiveTurn = {
  /** The newest message id when the turn began: newer saved messages replace the live ones. */
  after: number;
  /** The text just sent, until the transcript has it. */
  sent?: string;
  /** Reply text so far. */
  text: string;
  model?: string;
  fallback?: boolean;
  phase: 'waiting' | 'streaming' | 'done';
  /** Cards and receipts this turn made, as their receipt events came. */
  proposals?: number[];
  stopped?: boolean;
  error?: string;
};

export const startTurn = (messages: Message[], sent?: string): LiveTurn => ({
  after: messages.reduce((n, m) => Math.max(n, m.id), 0), sent, text: '', phase: 'waiting',
});

/** Folds one stream event into the live turn. */
export function applyRockyEvent(turn: LiveTurn, e: RockyEvent): LiveTurn {
  switch (e.type) {
    case 'start':
      return { ...turn, text: '', phase: 'waiting' };
    case 'round':
      return { ...turn, model: e.model ?? turn.model, fallback: e.fallback ?? turn.fallback };
    case 'delta':
      return { ...turn, text: turn.text + (e.text ?? ''), phase: 'streaming' };
    case 'message':
      // The saved assistant message has the final text.
      return e.message?.role === 'assistant' ? { ...turn, text: e.message.text, phase: 'streaming' } : turn;
    case 'receipt':
      return e.proposal && !turn.proposals?.includes(e.proposal.id)
        ? { ...turn, proposals: [...(turn.proposals ?? []), e.proposal.id] } : turn;
    case 'done':
      return { ...turn, phase: 'done', stopped: e.stopped ?? false, error: e.error };
    default:
      return turn;
  }
}

export type ChatItem =
  | { kind: 'day'; key: string; label: string }
  | { kind: 'user'; key: string; text: string; pending?: boolean }
  | { kind: 'rocky'; key: string; text: string; meta?: ReplyMeta }
  | { kind: 'thinking'; key: string }
  | { kind: 'live'; key: string; text: string }
  /** A proposal card or Logged receipt, by proposal id. */
  | { kind: 'card'; key: string; proposalId: number }
  /** A quiet divider: "Now in Goals · 1:42 pm". */
  | { kind: 'mark'; key: string; text: string };

/**
 * The conversation as rows: a day label whenever the day changes or an hour
 * passes, user and Rocky messages, then the live turn (the sent text, the
 * pebbles while waiting, the streaming reply).
 */
export function chatItems(messages: Message[], live: LiveTurn | null, opts: {
  now: Date; timezone: string; usdInr?: number; provider?: string;
  /** Dividers to show after a message id (a mode switch). */
  marks?: { after: number; text: string }[];
}): ChatItem[] {
  const out: ChatItem[] = [];
  let last = 0;
  let lastDay: CivilDate | undefined;
  for (const m of messages) {
    if (m.role !== 'user' && m.role !== 'assistant') continue;
    const at = Date.parse(m.created_at);
    const day = localDate(m.created_at, opts.timezone).date;
    const newDay = !lastDay || daysBetween(lastDay, day) !== 0;
    if (!last || newDay || at - last > 60 * 60 * 1000) out.push({ kind: 'day', key: `d${m.id}`, label: dayLabel(m.created_at, opts.now, opts.timezone) });
    last = at;
    lastDay = day;
    if (m.role === 'user') out.push({ kind: 'user', key: `m${m.id}`, text: m.text });
    else {
      const meta = replyMeta(m, opts);
      if (m.text || meta) out.push({ kind: 'rocky', key: `m${m.id}`, text: m.text, meta });
      for (const r of m.receipts ?? []) {
        if (r.proposal_id) out.push({ kind: 'card', key: `p${r.proposal_id}`, proposalId: r.proposal_id });
      }
    }
    for (const mk of opts.marks ?? []) if (mk.after === m.id) out.push({ kind: 'mark', key: `mk${mk.after}`, text: mk.text });
  }
  if (live) {
    const newer = (role: string) => messages.some((m) => m.id > live.after && m.role === role);
    if (live.sent && !newer('user')) {
      if (!last) out.push({ kind: 'day', key: 'dlive', label: dayLabel(opts.now.toISOString(), opts.now, opts.timezone) });
      out.push({ kind: 'user', key: 'live-user', text: live.sent, pending: true });
    }
    if (!newer('assistant')) {
      if (live.text) out.push({ kind: 'live', key: 'live', text: live.text });
      const shown = new Set(out.flatMap((i) => (i.kind === 'card' ? [i.proposalId] : [])));
      for (const id of live.proposals ?? []) if (!shown.has(id)) out.push({ kind: 'card', key: `p${id}`, proposalId: id });
      if (!live.text && live.phase !== 'done') out.push({ kind: 'thinking', key: 'thinking' });
    }
  }
  return out;
}
