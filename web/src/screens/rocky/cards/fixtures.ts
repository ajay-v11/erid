// Card fixtures from the boards (ProposalsNew, ProposalStates, Receipts).
// Used by the dev gallery (/dev/rocky) only; never by the app.

import type { ProposalCardView, ReceiptCardView } from './cardView';

const pullDay = (state: ProposalCardView['state'], value: string, extra: Partial<ProposalCardView> = {}): ProposalCardView => ({
  id: `pull-${state}`,
  title: 'pull day to Thursday',
  text: 'Give pull day to Thursday instead?',
  blocks: [{ type: 'rows', rows: [{ colour: 'fit', title: 'Pull day', value }] }],
  applyLabel: 'Apply',
  state,
  undoable: true,
  appliedText: 'Applied. Pull day is on Thursday.',
  undoneText: 'Undone. Pull day is back on Wednesday.',
  staleText: 'Things changed since. You moved pull day yourself at 8:40p.',
  failedText: "Couldn't apply. The server didn't answer. Nothing changed.",
  ...extra,
});

export const newCards: ProposalCardView[] = [
  {
    id: 'week', title: 'a new week shape',
    text: 'Wednesday and Friday are full. Three moves keep every target and free Friday night.',
    blocks: [
      { type: 'rows', rows: [
        { colour: 'fit', title: 'Pull day', value: 'Wed → Thu' },
        { colour: 'life', title: 'Read 20 pages', value: 'Thu → Sat' },
        { colour: 'dsa', title: 'Mock interview', value: 'Fri → Sun 10a' },
      ] },
      { type: 'rows', rows: [
        { title: 'Gym this week', value: '3 of 3', quiet: true },
        { title: 'Graph problems', value: '10 of 10', quiet: true },
      ] },
    ],
    applyLabel: 'Apply 3 moves', state: 'pending', undoable: true, appliedText: 'Moved all three.',
  },
  {
    id: 'goal', title: 'a new goal',
    text: 'You keep asking about system design. Make it a goal for the next six weeks?',
    blocks: [{
      type: 'goal', colour: 'life', name: 'System design basics', by: 'by 31 Jan', meta: 'Learning · 3 hours a week · Saturdays',
      steps: [
        { title: 'Caching and CDNs', when: 'wk 1' }, { title: 'Load balancers, queues', when: 'wk 2' },
        { title: 'Databases and sharding', when: 'wk 3–4' }, { title: 'Design a URL shortener', when: 'wk 5' },
        { title: 'Two mock rounds', when: 'wk 6' },
      ],
    }],
    applyLabel: 'Add goal', state: 'pending', undoable: true, appliedText: 'Added. It is in Plans with five steps.',
  },
  {
    id: 'phase', title: 'the next phase',
    text: 'DSA Sprint ends 25 Jan. Here is a twelve-week phase to follow it.',
    blocks: [{
      type: 'phase', name: 'Winter Build', length: '12 weeks', range: '26 Jan → 19 Apr',
      targets: [{ colour: 'dsa', text: 'Ship one side project' }, { colour: 'fit', text: 'Squat 1.25× body weight' }, { colour: 'life', text: 'Read 6 books' }],
    }],
    note: { text: 'You can change it until 26 Jan. From its first day it is fixed.', lock: true },
    applyLabel: 'Set phase', state: 'pending', undoable: true, appliedText: 'Set. Winter Build starts 26 Jan.',
  },
  {
    id: 'month', title: 'January targets',
    text: 'From your phase pace, this is a steady January.',
    blocks: [{ type: 'rows', rows: [
      { colour: 'dsa', title: 'Graph and DP problems', value: '40' },
      { colour: 'fit', title: 'Gym sessions', value: '12' },
      { colour: 'life', title: 'Books finished', value: '2' },
    ] }],
    locks: 'Month targets lock once set. There is no undo for this one.',
    applyLabel: 'Set and lock', state: 'pending', undoable: false, appliedText: 'January is set and locked.',
  },
  {
    id: 'place', title: 'week 51 days',
    text: 'Your targets for week 51, spread so no evening has more than two things.',
    blocks: [{
      type: 'days',
      days: [
        { dow: 'M', date: '14', dots: [{ colour: 'dsa' }, null, { colour: 'life' }, null] },
        { dow: 'T', date: '15', dots: [{ colour: 'dsa' }, { colour: 'fit' }, null, null] },
        { dow: 'W', date: '16', dots: [{ colour: 'dsa' }, null, { colour: 'life' }, null] },
        { dow: 'T', date: '17', dots: [{ colour: 'dsa' }, { colour: 'fit' }, { colour: 'life' }, null] },
        { dow: 'F', date: '18', dots: [{ colour: 'dsa' }, null, null, null] },
        { dow: 'S', date: '19', weekend: true, dots: [null, { colour: 'fit' }, { colour: 'life' }, null] },
        { dow: 'S', date: '20', weekend: true, dots: [null, null, { colour: 'life' }, { colour: 'life', ring: true }] },
      ],
      legend: [{ colour: 'dsa', text: 'Graphs 5' }, { colour: 'fit', text: 'Gym 3' }, { colour: 'life', text: 'Read 5' }, { text: 'Outing Sun' }],
    }],
    applyLabel: 'Place them', state: 'pending', undoable: true, appliedText: 'Placed. Your days are filled in.',
  },
  {
    id: 'journal', title: "a line for today's page",
    text: 'You told me a lot tonight. Want it on the page?',
    blocks: [{
      type: 'draft', day: 'Tue 8 Dec', words: 34,
      text: 'Push day felt heavy but I finished it. Two graph problems before dinner. The sky from the balcony went pink after the sun had already gone. Mom called; we laughed about the old house.',
    }],
    note: { text: 'Goes at the end of the page. What you wrote stays as it is.' },
    applyLabel: 'Add to page', state: 'pending', undoable: true, appliedText: "Added to today's page.",
  },
];

export const stateCards: { label: string; card: ProposalCardView }[] = [
  {
    label: 'Tweak · edit in place',
    card: {
      id: 'tweak', title: 'a new week shape',
      text: 'Wednesday and Friday are full. Three moves keep every target.',
      tweakText: 'Pick a day for each. I check again before anything moves.',
      checkingText: 'Checking Sunday… it now has three things.',
      blocks: [{ type: 'rows', rows: [
        { colour: 'fit', title: 'Pull day', value: 'Wed → Thu', from: 'from Wed', options: ['Thu', 'Fri', 'Sat', 'Sun'], picked: 'Thu' },
        { colour: 'life', title: 'Read 20 pages', value: 'Thu → Sun', from: 'from Thu', options: ['Thu', 'Fri', 'Sat', 'Sun'], picked: 'Sun' },
        { colour: 'dsa', title: 'Mock interview', value: 'Fri → Sun', from: 'from Fri', options: ['Thu', 'Fri', 'Sat', 'Sun'], picked: 'Sun' },
      ] }],
      applyLabel: 'Apply 3 moves', state: 'checking', undoable: true, appliedText: 'Moved all three.',
    },
  },
  {
    label: 'Superseded · a newer idea replaced it',
    card: {
      id: 'superseded', title: 'a new week shape',
      text: 'Wednesday and Friday are full. Three moves keep every target.',
      blocks: [{ type: 'rows', rows: [
        { colour: 'fit', title: 'Pull day', value: 'Wed → Thu' },
        { colour: 'life', title: 'Read 20 pages', value: 'Thu → Sat' },
      ] }],
      applyLabel: 'Apply', state: 'superseded', undoable: true, appliedText: '',
    },
  },
  {
    label: 'Dismissed · you said no in chat',
    card: { ...pullDay('dismissed', 'Wed → Thu'), dismissedText: 'Idea for Sunday left as it was.' },
  },
  {
    label: 'Stale · things changed since',
    card: pullDay('stale', 'Wed → Thu', { text: 'Wednesday already has Mom at six and reading. Give pull day to Thursday instead?' }),
  },
  { label: "Failed · couldn't apply", card: pullDay('failed', 'Wed → Thu') },
  { label: 'Applied · Undo stays until something else changes it', card: pullDay('applied', 'Wed → Thu done') },
  { label: 'Undone', card: pullDay('undone', 'back on Wed') },
  { label: "Applied · can't undo", card: { ...newCards[3]!, id: 'month-applied', state: 'applied' } },
  { label: 'Applying', card: { ...pullDay('applying', 'Wed → Thu'), id: 'applying' } },
];

export const receiptCards: { label: string; before?: string; card: ReceiptCardView; after?: string }[] = [
  {
    label: 'Mood', before: 'feeling good today, tired but good',
    card: {
      id: 'mood', label: 'Mood', time: '8:04p', undoable: true,
      items: [{ mark: 'mood', level: 4, title: 'Good', meta: 'Warm, mostly · on today’s page' }],
      foot: 'Shows on today’s page and in your year.',
    },
  },
  {
    label: 'Remembered', before: 'remember I lift in the evening, never before work',
    card: {
      id: 'remembered', label: 'Remembered', time: '8:05p', undoable: false, openMemory: true,
      items: [{ mark: 'remembered', title: 'Lifts in the evening, not before work', meta: 'Preferences · you said so just now' }],
      foot: 'Change or remove it any time.',
    },
  },
  {
    label: 'Skip and roadmap tick',
    card: {
      id: 'logged', label: 'Logged', time: '8:06p', undoable: true,
      items: [
        { mark: 'skipped', title: 'Read 20 pages, skipped', meta: 'Life · stays on today, marked skipped' },
        { mark: 'done', title: 'Topological sort, done', meta: 'DSA roadmap · Graphs 15 of 22' },
      ],
      foot: 'Both are in Plans now.',
    },
  },
  {
    label: 'After Undo',
    card: { id: 'undone', label: 'Logged', time: '8:02p', undoable: false, items: [{ mark: 'undone', title: 'Push day', meta: 'Undone · open again for today' }] },
    after: 'Undone. Push day is open again; tell me when it is done.',
  },
];
