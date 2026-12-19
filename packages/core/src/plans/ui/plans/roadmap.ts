// Roadmaps: the outline the goal screen shows, the editor's working copy,
// the paste importer and the request that saves it. One level of sections
// (kind 'section') holding topics; a roadmap without sections is a flat list.

import type { Schemas } from '../../../api/client';

type Goal = Schemas['PlansGoal'];
type Item = Schemas['PlansRoadmapItem'];

export const isSection = (item: Pick<Item, 'kind'>) => item.kind === 'section';

function ordered(items: Item[]): Item[] {
  return [...items].sort((a, b) => a.order - b.order || a.id - b.id);
}

export interface RoadmapGroup {
  head: Item;
  children: Item[];
}

/** Top-level items in order, each with its children in order. */
export function roadmapGroups(goal: Pick<Goal, 'roadmap'>): RoadmapGroup[] {
  const items = ordered(goal.roadmap);
  const ids = new Set(items.map((item) => item.id));
  const groups = items.filter((item) => !item.parent_id || !ids.has(item.parent_id))
    .map((head) => ({ head, children: [] as Item[] }));
  const byId = new Map(groups.map((group) => [group.head.id, group]));
  for (const item of items) {
    if (item.parent_id && byId.has(item.parent_id)) byId.get(item.parent_id)!.children.push(item);
  }
  return groups;
}

const isDone = (item: Pick<Item, 'done_at'>) => item.done_at !== undefined;

/** Titles that fold into one row: 'Prim, Kruskal + 4 more'. */
export function foldTitles(titles: string[], shown = 2): string {
  if (titles.length <= shown) return titles.join(', ');
  return `${titles.slice(0, shown).join(', ')} + ${titles.length - shown} more`;
}

export interface RoadmapOutline {
  /** True when the roadmap is organised in sections. */
  sectioned: boolean;
  /** Finished top-level rows (sections, or items in a flat list), oldest first. */
  done: Item[];
  /** The section being worked through. Undefined in a flat list or when all are done. */
  current?: { section: Item; done: number; total: number; percent: number; open: Item[] };
  /** The next item to work on: the current section's first open topic, or the first open flat item. */
  next?: Item;
  /** Open top-level rows after the current section (or all open items in a flat list). */
  upcoming: Item[];
  /** Top-level counts for the 'Sections done' tile. */
  total: number;
  finished: number;
}

export function roadmapOutline(goal: Pick<Goal, 'roadmap'>): RoadmapOutline {
  const groups = roadmapGroups(goal);
  const sectioned = groups.some((group) => isSection(group.head) || group.children.length > 0);
  const done = groups.filter((group) => isDone(group.head)).map((group) => group.head);
  const open = groups.filter((group) => !isDone(group.head));
  const out: RoadmapOutline = { sectioned, done, upcoming: [], total: groups.length, finished: done.length };
  if (!sectioned) {
    out.upcoming = open.map((group) => group.head);
    out.next = out.upcoming[0];
    return out;
  }
  const currentIndex = open.findIndex((group) => isSection(group.head) || group.children.length > 0);
  const current = open[currentIndex];
  if (current) {
    const children = current.children;
    const finished = children.filter(isDone).length;
    const total = children.length;
    out.current = {
      section: current.head, done: finished, total,
      percent: total ? Math.round((finished / total) * 100) : 0,
      open: children.filter((child) => !isDone(child)),
    };
    out.next = out.current.open[0];
  }
  out.upcoming = open.filter((_, index) => index !== currentIndex).map((group) => group.head);
  if (!out.next && !current) out.next = out.upcoming[0];
  return out;
}

/**
 * After ticking a topic done: the section to tick as well when that was its
 * last open topic. Goal progress counts sections, so this keeps it honest.
 */
export function sectionToComplete(goal: Pick<Goal, 'roadmap'>, itemId: number): number | undefined {
  const item = goal.roadmap.find((i) => i.id === itemId);
  if (!item?.parent_id) return undefined;
  const section = goal.roadmap.find((i) => i.id === item.parent_id);
  if (!section || isDone(section)) return undefined;
  const siblings = goal.roadmap.filter((i) => i.parent_id === section.id && i.id !== itemId);
  return siblings.every(isDone) ? section.id : undefined;
}

// ---------------------------------------------------------------- editor

/** One row of the editor's working copy. `id` is set for rows that exist on the server. */
export interface RoadmapDraftNode {
  key: string;
  id?: number;
  title: string;
  kind: string;
  /** The parent row's key; top-level rows have none. */
  parent?: string;
  units?: number;
  weekly?: number;
  done: boolean;
}

export type RoadmapDraft = RoadmapDraftNode[];

let draftSerial = 0;
const newKey = () => `n${++draftSerial}`;

/** The editor's working copy of a goal's roadmap: parents first, children right after. */
export function roadmapDraft(goal: Pick<Goal, 'roadmap'>): RoadmapDraft {
  const out: RoadmapDraft = [];
  const node = (item: Item, parent?: string): RoadmapDraftNode => ({
    key: `i${item.id}`, id: item.id, title: item.title, kind: item.kind,
    ...(parent && { parent }), ...(item.units && { units: item.units }),
    ...(item.weekly_target && { weekly: item.weekly_target }), done: isDone(item),
  });
  for (const group of roadmapGroups(goal)) {
    const head = node(group.head);
    out.push(head);
    for (const child of group.children) out.push(node(child, head.key));
  }
  return out;
}

export interface DraftGroup { head: RoadmapDraftNode; children: RoadmapDraftNode[] }

export function draftGroups(draft: RoadmapDraft): DraftGroup[] {
  const groups: DraftGroup[] = [];
  const byKey = new Map<string, DraftGroup>();
  for (const node of draft) {
    if (!node.parent) {
      const group = { head: node, children: [] };
      groups.push(group);
      byKey.set(node.key, group);
    }
  }
  for (const node of draft) if (node.parent) byKey.get(node.parent)?.children.push(node);
  return groups;
}

const flatten = (groups: DraftGroup[]): RoadmapDraft => groups.flatMap((group) => [group.head, ...group.children]);

export const isDraftSection = (group: DraftGroup) => group.head.kind === 'section' || group.children.length > 0;

/** The section the editor expands: the first open one. */
export function draftCurrentKey(draft: RoadmapDraft): string | undefined {
  return draftGroups(draft).find((group) => isDraftSection(group) && !group.head.done)?.head.key;
}

export const maxRoadmapTitle = 240;
const cleanTitle = (title: string) => title.replace(/\s+/g, ' ').trim().slice(0, maxRoadmapTitle);

export function addDraftSection(draft: RoadmapDraft, title: string): RoadmapDraft {
  const t = cleanTitle(title);
  if (!t) return draft;
  return [...draft, { key: newKey(), title: t, kind: 'section', done: false }];
}

/** Adds an item at the end of a section, or at the end of the top level. */
export function addDraftItem(draft: RoadmapDraft, title: string, parent?: string, units?: number): RoadmapDraft {
  const t = cleanTitle(title);
  if (!t) return draft;
  const node: RoadmapDraftNode = { key: newKey(), title: t, kind: 'topic', done: false, ...(parent && { parent }), ...(units && { units }) };
  if (!parent) return [...draft, node];
  const groups = draftGroups(draft);
  const group = groups.find((g) => g.head.key === parent);
  if (!group) return draft;
  group.children = [...group.children, node];
  return flatten(groups);
}

/** Removes an open row (and a section's children). Finished work stays put. */
export function removeDraftNode(draft: RoadmapDraft, key: string): RoadmapDraft {
  const node = draft.find((n) => n.key === key);
  if (!node || node.done) return draft;
  const kids = draft.filter((n) => n.parent === key);
  if (kids.some((n) => n.done)) return draft;
  return draft.filter((n) => n.key !== key && n.parent !== key);
}

/**
 * Moves a row up (−1) or down (+1) among its open siblings. Finished rows are
 * locked in place, so nothing moves above them.
 */
export function moveDraftNode(draft: RoadmapDraft, key: string, delta: -1 | 1): RoadmapDraft {
  const node = draft.find((n) => n.key === key);
  if (!node || node.done) return draft;
  const groups = draftGroups(draft);
  const swap = <T extends { done: boolean }>(list: T[], index: number, get: (x: T) => RoadmapDraftNode) => {
    const to = index + delta;
    if (to < 0 || to >= list.length || get(list[to]!).done) return false;
    [list[index], list[to]] = [list[to]!, list[index]!];
    return true;
  };
  if (!node.parent) {
    const list = groups.map((g) => ({ ...g, done: g.head.done }));
    const index = list.findIndex((g) => g.head.key === key);
    if (!swap(list, index, (g) => g.head)) return draft;
    return flatten(list);
  }
  const group = groups.find((g) => g.head.key === node.parent)!;
  const index = group.children.findIndex((n) => n.key === key);
  const children = [...group.children];
  if (!swap(children, index, (n) => n)) return draft;
  group.children = children;
  return flatten(groups);
}

export const weeklyRange = { min: 1, max: 99 } as const;

export function setDraftWeekly(draft: RoadmapDraft, key: string, weekly: number): RoadmapDraft {
  const value = Math.max(weeklyRange.min, Math.min(weeklyRange.max, Math.round(weekly)));
  return draft.map((n) => n.key === key ? { ...n, weekly: value } : n);
}

/** The request that saves the draft. Notes are left out, so the server keeps them. */
export function roadmapInput(draft: RoadmapDraft): Schemas['PlansRoadmapInput'] {
  const rows = draft.filter((n) => cleanTitle(n.title));
  const index = new Map(rows.map((n, i) => [n.key, i + 1]));
  return {
    text: rows.map((n) => cleanTitle(n.title)).join('\n'),
    kinds: rows.map((n) => n.kind || 'topic'),
    parents: rows.map((n) => (n.parent && index.get(n.parent)) || 0),
    units: rows.map((n) => n.units ?? 0),
    weekly_targets: rows.map((n) => n.weekly ?? 0),
  };
}

// ---------------------------------------------------------------- paste import

/** Section names from the NeetCode lists, so a pasted list sorts itself. */
export const knownSectionNames = [
  'Arrays & Hashing', 'Two Pointers', 'Sliding Window', 'Stack', 'Binary Search', 'Linked List', 'Trees', 'Tries',
  'Heap / Priority Queue', 'Backtracking', 'Graphs', 'Advanced Graphs', '1-D DP', '2-D DP', '1-D Dynamic Programming',
  '2-D Dynamic Programming', 'Greedy', 'Intervals', 'Math & Geometry', 'Bit Manipulation',
];

export interface PastedLine { title: string; section: boolean; indent: number }

const fold = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();

/**
 * Reads a pasted list. A line is a section when it is a Markdown heading,
 * ends with a colon, names an existing or well-known section, or has
 * indented lines under it. Bullets, numbers and checkboxes are dropped.
 */
export function readPastedList(text: string, sectionNames: string[] = []): PastedLine[] {
  const names = new Set([...knownSectionNames, ...sectionNames].map(fold));
  const raw = text.replace(/\t/g, '  ').split('\n')
    .map((line) => ({ line, indent: line.length - line.trimStart().length }))
    .filter(({ line }) => line.trim());
  return raw.map(({ line, indent }, i) => {
    let t = line.trim();
    const heading = /^#{1,6}\s+/.test(t);
    t = t.replace(/^#{1,6}\s+/, '').replace(/^([-*•+]|\d+[.)])\s+/, '').replace(/^\[[ xX]?\]\s*/, '');
    const colon = /:\s*$/.test(t);
    t = cleanTitle(t.replace(/:\s*$/, ''));
    const next = raw[i + 1];
    const parentOfIndented = indent === 0 && next !== undefined && next.indent > 0;
    return { title: t, section: heading || colon || names.has(fold(t)) || parentOfIndented, indent };
  }).filter((l) => l.title);
}

export interface PasteImport {
  draft: RoadmapDraft;
  /** New items added (sections not counted). */
  added: number;
  /** Lines skipped because that title is already there. */
  skipped: number;
  /** Sections the new items went into, in order, with how many each got and whether it is new. */
  into: { title: string; count: number; isNew: boolean }[];
  /** Sections that were named in the paste, new or existing. */
  sections: number;
}

/** Merges a pasted list into the draft: items join a matching section, new sections go at the end. */
export function importPastedList(draft: RoadmapDraft, text: string): PasteImport {
  const groups = draftGroups(draft);
  const lines = readPastedList(text, groups.filter(isDraftSection).map((g) => g.head.title));
  let out = draft;
  let section: string | undefined;
  let added = 0, skipped = 0;
  const into: PasteImport['into'] = [];
  const named = new Set<string>();
  const childrenOf = (key: string | undefined) => out.filter((n) => (key ? n.parent === key : !n.parent));
  const intoEntry = (title: string, isNew: boolean) => {
    let entry = into.find((e) => e.title === title);
    if (!entry) { entry = { title, count: 0, isNew }; into.push(entry); }
    return entry;
  };
  for (const line of lines) {
    if (line.section) {
      const existing = out.find((n) => !n.parent && fold(n.title) === fold(line.title));
      named.add(fold(line.title));
      if (existing) {
        section = existing.key;
        if (existing.kind !== 'section' && !childrenOf(existing.key).length) {
          out = out.map((n) => n.key === existing.key ? { ...n, kind: 'section' } : n);
        }
      } else {
        out = addDraftSection(out, line.title);
        section = out[out.length - 1]!.key;
      }
      continue;
    }
    if (childrenOf(section).some((n) => fold(n.title) === fold(line.title))) { skipped++; continue; }
    out = addDraftItem(out, line.title, section);
    added++;
    const head = section ? out.find((n) => n.key === section)! : undefined;
    if (head) intoEntry(head.title, !head.id && !draft.some((n) => n.key === head.key)).count++;
  }
  return { draft: out, added, skipped, into, sections: named.size };
}

const counted = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

/** 'Found 4 problems in 2 sections. 3 join Graphs, 1 starts Advanced Graphs.' */
export function pasteSummary(result: PasteImport, noun: { one: string; many: string }): string {
  if (!result.added && !result.sections) {
    return result.skipped ? `Everything here is already on the roadmap.` : 'Paste a list, one item per line.';
  }
  let s = `Found ${counted(result.added, noun.one, noun.many)}`;
  if (result.sections) s += ` in ${counted(result.sections, 'section', 'sections')}`;
  s += '.';
  const parts = result.into.map((e) => `${e.count} ${e.isNew ? (e.count === 1 ? 'starts' : 'start') : (e.count === 1 ? 'joins' : 'join')} ${e.title}`);
  if (parts.length) s += ` ${parts.slice(0, 3).join(', ')}${parts.length > 3 ? ', and more' : ''}.`;
  if (result.skipped) s += ` ${counted(result.skipped, 'is', 'are')} already there.`;
  return s;
}
