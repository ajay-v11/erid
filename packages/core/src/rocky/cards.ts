// Rocky's proposal and receipt cards as plain view models (boards
// ProposalsNew, ProposalStates, Receipts and the cards on AgentChat), and
// the mapping from the server's RockyProposal onto them. The web cards only
// render these; a native client can reuse them as they are.
//
// Colours are goal colour tokens ('dsa', 'fit', 'life', 'gold', 'muted') or
// hex, as goals store them; the cards turn them into CSS with goalColourCss.

import { addDays, daysBetween, formatDayMonth, formatDayShort, formatTaskTime, localClock, weekdayIndex, weekdayNames, weekdayShortNames, type CivilDate } from '../plans/logic/dates';
import { weekStart } from '../plans/logic/week';
import type { RockyCardLine, RockyProposal } from './proposals';

/** Where a proposal is. Every state has a board. */
export type ProposalState =
  | 'pending'      // Apply / Tweak
  | 'tweaking'     // rows become pickers; Apply changes / Cancel
  | 'checking'     // tweaking, while the server re-checks the edit (pebbles)
  | 'applying'     // Apply was tapped; buttons wait
  | 'applied'      // done row; Undo while undoable
  | 'undone'       // "Undone. …" with Apply again
  | 'dismissed'    // one line with Show (the owner said no in chat)
  | 'superseded'   // dimmed, "Replaced by a newer idea below."
  | 'stale'        // "Things changed since. …" with Check again / Leave it
  | 'failed';      // "Couldn't apply. … Nothing changed." with Try again / Not now

/** One line of a proposal: what moves, or a target and its value. */
export type ProposalRow = {
  /** Goal colour; omit for a plain row (no dot, aligned with dotted rows). */
  colour?: string;
  title: string;
  /** Mono value on the right: 'Wed → Thu', '3 of 3', '40'. */
  value?: string;
  /** Rows that only show the effect (e.g. 'Gym this week · 3 of 3') are muted. */
  quiet?: boolean;
  /** While tweaking: the choices and the picked one ('Thu', 'Fri', …). */
  options?: string[];
  picked?: string;
  /** While tweaking: the mono hint on the right ('from Wed'). */
  from?: string;
};

export type ProposalBlock =
  /** A panel of rows (moves, targets, effects). */
  | { type: 'rows'; rows: ProposalRow[] }
  /** A new goal with its roadmap steps. */
  | { type: 'goal'; colour: string; name: string; by?: string; meta?: string; steps: { title: string; when?: string }[] }
  /** A phase: name, length, date range and its targets. */
  | { type: 'phase'; name: string; length: string; range: string; targets: { colour: string; text: string }[] }
  /** Week placement: WeekPlan's dot grid, one column per day. */
  | {
      type: 'days';
      days: { dow: string; date: string; weekend?: boolean; dots: ({ colour: string; ring?: boolean } | null)[] }[];
      legend: { colour?: string; text: string }[];
    }
  /** A journal draft in the page's serif. */
  | { type: 'draft'; day: string; words: number; text: string };

export type ProposalCardView = {
  id: string;
  /** After "Rocky · ": 'a new week shape', 'January targets'. */
  title: string;
  /** Rocky's sentence above the rows. */
  text: string;
  blocks: ProposalBlock[];
  /** A quiet line under the blocks: the phase's "You can change it until …" (with a lock), a draft's "Goes at the end of the page". */
  note?: { text: string; lock?: boolean };
  /** The gold warning for things that lock (month targets). Implies no undo. */
  locks?: string;
  /** The primary label: 'Apply', 'Apply 3 moves', 'Set and lock', 'Add to page'. */
  applyLabel: string;
  state: ProposalState;
  /** False when Apply can't be undone ("can't undo"): no Undo in the applied row. */
  undoable: boolean;
  /** The done row: 'Applied. Pull day is on Thursday.' */
  appliedText: string;
  /** 'Undone. Pull day is back on Wednesday.' */
  undoneText?: string;
  /** The stale reason: 'Things changed since. You moved pull day yourself at 8:40p.' */
  staleText?: string;
  /** 'Couldn't apply. The server didn't answer. Nothing changed.' */
  failedText?: string;
  /** The dismissed line: 'Idea for Sunday left as it was.' */
  dismissedText?: string;
  /** While checking a tweak: 'Checking Sunday… it now has three things.' */
  checkingText?: string;
  /** Rocky's text while tweaking ('Pick a day for each. I check again before anything moves.'). */
  tweakText?: string;
};

export type ProposalActions = {
  onApply?: () => void;
  onTweak?: () => void;
  /** Tweaking: a choice for one row. */
  onPick?: (row: number, option: string) => void;
  onApplyTweak?: () => void;
  onCancelTweak?: () => void;
  onUndo?: () => void;
  /** Stale: "Check again". */
  onRecheck?: () => void;
  /** Stale "Leave it", failed "Not now". */
  onDismiss?: () => void;
  /** Failed: "Try again". */
  onRetry?: () => void;
  /** Dismissed: "Show". */
  onShow?: () => void;
};

/** A log Rocky made at once (done, skipped, roadmap tick, mood, remembered). */
export type ReceiptItem =
  | { mark: 'done'; title: string; meta?: string; colour?: string }
  | { mark: 'skipped'; title: string; meta?: string; colour?: string }
  | { mark: 'undone'; title: string; meta?: string }
  | { mark: 'remembered'; title: string; meta?: string }
  | { mark: 'mood'; title: string; meta?: string; /** 1 to 5 */ level: number };

export type ReceiptCardView = {
  id: string;
  /** The label: 'Logged', 'Mood', 'Remembered'. */
  label: string;
  /** Mono time on the right: '8:02p'. */
  time: string;
  items: ReceiptItem[];
  /** The foot line: 'Both are in Plans now.' */
  foot?: string;
  /** Undo stays in the receipt until something else changes the same items. */
  undoable: boolean;
  /** Remembered receipts link to the Memory screen instead of Undo. */
  openMemory?: boolean;
};

export type ReceiptActions = {
  onUndo?: () => void;
  onOpenMemory?: () => void;
};


// ---- mapping ----

export type CardOptions = {
  /** The owner's zone, for the receipt time. */
  timezone: string;
  /** Today in that zone: tweak never offers a past day. */
  today: CivilDate;
  /** A goal's colour token, when known. */
  goalColour?: (id: number) => string | undefined;
};

/** What the screen is doing with a card right now (not saved anywhere). */
export type CardUi = {
  mode?: 'tweaking' | 'checking' | 'applying' | 'failed';
  /** Tweak picks: card line index → the day picked. */
  picks?: Record<number, CivilDate>;
  /** Why Apply never reached the server ('failed' only). */
  problem?: string;
  /** Why a tweak was refused, shown in place of Rocky's tweak line. */
  refused?: string;
};

const toolTitles: Record<string, string> = {
  plans_propose_day: 'a plan for the day',
  plans_propose_reschedule: 'a small idea',
  plans_propose_week: 'a new week shape',
  plans_propose_goal: 'a new goal',
  plans_propose_roadmap: 'a new roadmap',
  plans_propose_phase: 'the next phase',
  plans_propose_month: 'month targets',
  journal_propose_entry: "a line for the page",
};

const paceNames = { week: 'This week', month: 'This month', phase: 'This phase' } as const;
const words = (s: string) => s.trim().split(/\s+/).filter(Boolean).length;
const sentence = (s: string) => s.trim().replace(/[.\s]+$/, '');
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const isMove = (l: RockyCardLine) => l.task_id !== undefined && !!l.day && !!l.from;

/** The days a move can go to: the rest of its week from today, at least four. */
export function tweakDays(line: RockyCardLine, today: CivilDate): CivilDate[] {
  const day = line.day ?? today;
  const monday = weekStart(day);
  const start = daysBetween(today, monday) > 0 ? monday : today;
  let end = addDays(monday, 6);
  if (daysBetween(start, end) < 3) end = addDays(start, 6);
  const out: CivilDate[] = [];
  for (let d = start; daysBetween(d, end) >= 0; d = addDays(d, 1)) out.push(d);
  return out;
}

const dayLabel = (d: CivilDate) => weekdayShortNames[weekdayIndex(d)]!;

/** 'Wed → Thu' inside one week, as the boards write it; the server's dated text across weeks. */
function moveLabel(l: RockyCardLine, status: RockyProposal['status']): string {
  if (status === 'undone') return `back on ${dayLabel(l.from!)}`;
  const text = daysBetween(weekStart(l.from!), weekStart(l.day!)) === 0 ? `${dayLabel(l.from!)} → ${dayLabel(l.day!)}` : l.change!;
  return status === 'applied' ? `${text} done` : text;
}

/** Lines a tweak can move (task moves), by card line index. */
export const tweakable = (p: RockyProposal) => p.card.lines.map((l, i) => (isMove(l) ? i : -1)).filter((i) => i >= 0);

/** The day a tweak label picks for a line. */
export function pickDay(p: RockyProposal, line: number, label: string, today: CivilDate): CivilDate | undefined {
  const l = p.card.lines[line];
  return l && tweakDays(l, today).find((d) => dayLabel(d) === label);
}

/** The proposal's ops with the tweak's picked days. */
export function tweakedOps(p: RockyProposal, picks: Record<number, CivilDate>): RockyProposal['ops'] {
  const byTask = new Map<number, CivilDate>();
  for (const [i, day] of Object.entries(picks)) {
    const id = p.card.lines[Number(i)]?.task_id;
    if (id !== undefined) byTask.set(id, day);
  }
  return p.ops.map((op) => {
    if (op.op !== 'task.move') return op;
    const task = typeof op.task === 'number' ? op.task : (op.task as { id?: number } | undefined)?.id;
    const day = task !== undefined ? byTask.get(task) : undefined;
    return day ? { ...op, day } : op;
  });
}

function blocksFor(p: RockyProposal, o: CardOptions, ui: CardUi): ProposalBlock[] {
  const { card } = p;
  const colour = (id?: number) => (id !== undefined ? o.goalColour?.(id) : undefined);
  if (card.text !== undefined && p.module === 'journal') {
    return [{ type: 'draft', day: card.day ? formatDayShort(card.day) : 'Today', words: words(card.text), text: card.text }];
  }
  const out: ProposalBlock[] = [];
  const goalAt = card.lines.findIndex((l) => l.change === 'new goal');
  const phaseAt = p.tool === 'plans_propose_phase' ? card.lines.findIndex((l) => /weeks?$/.test(l.change ?? '')) : -1;
  if (goalAt >= 0) {
    const g = card.lines[goalAt]!;
    out.push({
      type: 'goal', colour: g.meta?.split(' · ')[0] || 'muted', name: g.title,
      steps: card.lines.filter((_, i) => i !== goalAt).map((l) => ({ title: l.title, ...(l.meta ? { when: l.meta } : {}) })),
    });
  } else if (phaseAt >= 0) {
    const ph = card.lines[phaseAt]!;
    out.push({
      type: 'phase', name: ph.title, length: ph.change ?? '', range: ph.meta ?? '',
      targets: card.lines.filter((_, i) => i !== phaseAt).map((l) => ({ colour: colour(l.goal_id) ?? 'muted', text: l.change ? `${l.title} · ${l.change}` : l.title })),
    });
  } else if (card.lines.length) {
    const picking = ui.mode === 'tweaking' || ui.mode === 'checking';
    out.push({
      type: 'rows',
      rows: card.lines.map((l, i) => {
        const row: ProposalRow = { title: l.title };
        const c = colour(l.goal_id);
        if (c) row.colour = c;
        if (l.change) row.value = isMove(l) ? moveLabel(l, p.status) : l.change;
        if (picking && isMove(l)) {
          row.options = tweakDays(l, o.today).map(dayLabel);
          row.picked = dayLabel(ui.picks?.[i] ?? l.day!);
          row.from = `from ${dayLabel(l.from!)}`;
        }
        return row;
      }),
    });
  }
  const pace = card.pace.map((x) => ({
    title: paceNames[x.kind] ?? x.period,
    value: x.before.percent === x.after.percent ? `${x.after.percent}%` : `${x.before.percent}% → ${x.after.percent}%`,
    quiet: true,
  }));
  if (pace.length) out.push({ type: 'rows', rows: pace });
  return out;
}

/** A pending or settled proposal card ('propose'). */
export function proposalCardView(p: RockyProposal, o: CardOptions, ui: CardUi = {}): ProposalCardView {
  const { card } = p;
  const moves = card.lines.filter(isMove);
  const journal = p.module === 'journal';
  const month = p.tool === 'plans_propose_month';
  const phase = p.tool === 'plans_propose_phase';
  const replaces = card.checks.some((c) => /replaces/.test(c));
  const lockStart = phase ? card.lines.find((l) => /weeks?$/.test(l.change ?? ''))?.day : undefined;
  const others = card.checks.filter((c) => !/replaces|undo/i.test(c));

  let note: ProposalCardView['note'];
  // Undo was tried after the items changed: the row says why it is gone.
  if (p.status === 'applied' && p.error) note = { text: `${capital(sentence(p.error))}.` };
  else if (journal) note = { text: replaces ? 'Replaces what is on the page.' : 'Goes at the end of the page. What you wrote stays as it is.' };
  else if (lockStart && daysBetween(o.today, lockStart) > 0) note = { text: `You can change it until ${formatDayMonth(lockStart)}. From its first day it is fixed.`, lock: true };
  else if (others.length) note = { text: others.map((c) => `${capital(sentence(c))}.`).join(' ') };

  const one = moves.length === 1 ? moves[0]! : undefined;
  let applied = 'Applied. It is in Plans now.';
  if (journal) applied = replaces ? 'Done. The page has it now.' : "Added to the page.";
  else if (month) applied = p.can_undo ? 'Set.' : 'Set and locked.';
  else if (phase) applied = 'Set. The phase is in Plans.';
  else if (p.tool === 'plans_propose_goal') applied = 'Added. It is in Plans.';
  else if (one) applied = `Applied. ${one.title} is on ${weekdayNames[weekdayIndex(one.day!)]}.`;
  else if (moves.length > 1) applied = `Moved all ${moves.length}.`;

  let state: ProposalState;
  switch (p.status) {
    case 'pending': state = ui.mode ?? 'pending'; break;
    case 'applied': state = 'applied'; break;
    case 'undone': state = 'undone'; break;
    case 'dismissed': state = 'dismissed'; break;
    case 'superseded': state = 'superseded'; break;
    case 'stale': state = 'stale'; break;
    default: state = 'failed';
  }
  if (ui.mode === 'applying' && p.status !== 'pending') state = 'applying';

  const why = p.error || ui.problem;
  const view: ProposalCardView = {
    id: String(p.id),
    title: toolTitles[p.tool] ?? 'an idea',
    // One move is named from its line: a tweak changes the day, not the saved title.
    text: one && card.lines.length === 1 && p.tool === 'plans_propose_reschedule' ? `${one.title} to ${formatDayShort(one.day!)}` : p.title,
    blocks: blocksFor(p, o, ui),
    applyLabel: journal ? 'Add to page'
      : month && !p.can_undo ? 'Set and lock'
      : phase ? 'Set phase'
      : p.tool === 'plans_propose_goal' ? 'Add goal'
      : moves.length > 1 ? `Apply ${moves.length} moves` : 'Apply',
    state,
    undoable: p.can_undo,
    appliedText: applied,
    undoneText: one ? `Undone. ${one.title} is back on ${weekdayNames[weekdayIndex(one.from!)]}.` : 'Undone. Back as it was.',
    staleText: 'Things changed since. Check again and I redo it with what is there now.',
    failedText: `Couldn't apply.${why ? ` ${sentence(why)}.` : ''} Nothing changed.`,
    dismissedText: `${sentence(p.title)}: left as it was.`,
    checkingText: 'Checking…',
    tweakText: ui.refused ? `${sentence(ui.refused)}. Pick another day.` : moves.length > 1 ? 'Pick a day for each. I check again before anything moves.' : 'Pick a day. I check again before anything moves.',
  };
  if (note) view.note = note;
  if (month && !p.can_undo) view.locks = 'Month targets lock once set. There is no undo for this one.';
  return view;
}

const doneMark: Record<string, ReceiptItem['mark']> = { done: 'done', skipped: 'skipped', 'not done': 'undone', 'not skipped': 'undone' };

/** A Logged (or Mood) receipt: a log Rocky made at once. */
export function receiptCardView(p: RockyProposal, o: CardOptions): ReceiptCardView {
  const { card } = p;
  const colour = (id?: number) => (id !== undefined ? o.goalColour?.(id) : undefined);
  const undone = p.status === 'undone';
  const items: ReceiptItem[] = [];
  if (card.mood && !undone) {
    items.push({ mark: 'mood', level: card.mood.value + 1, title: card.lines[0]?.title ?? 'Mood', meta: card.mood.word || "On today's page" });
  } else {
    for (const l of card.lines) {
      if (undone) { items.push({ mark: 'undone', title: l.title, meta: 'Undone' }); continue; }
      const mark = doneMark[l.change ?? ''] ?? 'done';
      const title = mark === 'undone' || !l.change ? l.title : `${l.title}, ${l.change}`;
      const item: ReceiptItem = { mark, title, ...(l.meta ? { meta: l.meta } : mark === 'undone' && l.change ? { meta: l.change } : {}) } as ReceiptItem;
      const c = colour(l.goal_id);
      if (c && (mark === 'done' || mark === 'skipped')) (item as { colour?: string }).colour = c;
      items.push(item);
    }
  }
  const { minutes } = localClock(new Date(p.created_at), o.timezone);
  const view: ReceiptCardView = {
    id: String(p.id),
    label: card.mood ? 'Mood' : 'Logged',
    time: formatTaskTime(minutes),
    items,
    undoable: p.status === 'applied' && p.can_undo,
  };
  if (p.status === 'applied') {
    if (!p.can_undo && p.error) view.foot = `${capital(sentence(p.error))}.`;
    else view.foot = card.mood ? 'Shows on today’s page and in your year.' : p.module === 'journal' ? 'On the page now.' : 'In Plans now.';
  }
  return view;
}
