// View models for Rocky's proposal and receipt cards (boards ProposalsNew,
// ProposalStates, Receipts and the cards on AgentChat).
//
// The cards only render these. Stage 3 sends proposals and receipts as JSON
// (see api/openapi.yaml after the merge); map that JSON onto these types in
// one function (planned: packages/core/src/rocky/cards.ts) and pass the
// actions in as callbacks. Nothing here calls the server.
//
// Colours are goal colour tokens ('dsa', 'fit', 'life', 'gold', 'muted') or
// hex, as goals store them; the cards turn them into CSS with goalColourCss.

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
