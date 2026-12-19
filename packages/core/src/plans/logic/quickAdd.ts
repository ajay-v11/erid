// Quick add: a small rule-based parser for "dijkstra tomorrow morning, 2 problems".
// Deterministic: the same text, now, zone and goals give the same result.
// Rocky replaces this later; until then it only understands what it's sure of
// and leaves everything else in the title.

import {
  addDays, civilDate, clockString, daysBetween, isValidCivilDate, localClock, parseCivilDate, weekdayIndex,
  type CivilDate,
} from './dates';

export interface QuickAddGoal {
  id: string;
  /** e.g. 'DSA', 'Fitness', 'Reading'. A match on the name (or #name) is taken out of the title. */
  name: string;
  /** Words that point at the goal ('dijkstra', 'graphs', 'push day'). A keyword match stays in the title. */
  keywords?: string[];
}

export interface QuickAddOptions {
  now: Date;
  /** IANA zone, e.g. 'Asia/Kolkata'. "today" is the date there. */
  timezone: string;
  goals?: QuickAddGoal[];
}

export type QuickAddSpanKind = 'day' | 'time' | 'count' | 'goal';

/** A piece of the input that was understood. Offsets index the original text. */
export interface QuickAddSpan {
  kind: QuickAddSpanKind;
  start: number;
  end: number;
  text: string;
}

export interface QuickAddResult {
  /** What's left once the understood parts are taken out; '' if nothing is. */
  title: string;
  day: CivilDate;
  /** 'HH:MM', 24-hour. */
  time?: string;
  goalId?: string;
  count?: number;
  /** Plural unit for count: 'problems', 'sets', 'pages', 'km', 'min'… */
  unit?: string;
  /** Text after a spaced dash (' - ', ' -- ', ' — '). */
  notes?: string;
  /** Sorted by start. A goal span can sit inside a count span ('20 pages' → Reading). */
  spans: QuickAddSpan[];
}

/** Default times for parts of the day (from the QuickAdd and Home boards). */
export const quickAddPeriodTimes = {
  morning: '07:30',
  noon: '12:00',
  afternoon: '16:00',
  evening: '18:00',
  tonight: '21:30',
  night: '21:30',
} as const;

type Period = keyof typeof quickAddPeriodTimes;

interface Token { text: string; lower: string; start: number; end: number; used: boolean }

const WEEKDAYS: Record<string, number> = {
  monday: 0, tuesday: 1, wednesday: 2, thursday: 3, friday: 4, saturday: 5, sunday: 6,
  // Abbreviations that aren't ordinary words.
  mon: 0, tue: 1, tues: 1, thu: 3, thur: 3, thurs: 3, fri: 4,
};
/** Abbreviations that are also words; only read as days after on/this/next. */
const WEEKDAYS_GUARDED: Record<string, number> = { wed: 2, sat: 5, sun: 6 };

const MONTHS: Record<string, number> = {
  jan: 1, january: 1, feb: 2, february: 2, mar: 3, march: 3, apr: 4, april: 4, may: 5, jun: 6, june: 6,
  jul: 7, july: 7, aug: 8, august: 8, sep: 9, sept: 9, september: 9, oct: 10, october: 10,
  nov: 11, november: 11, dec: 12, december: 12,
};

const TOMORROW = new Set(['tomorrow', 'tmrw', 'tmr', 'tomorow', 'tommorow', 'tommorrow']);

const NUMBER_WORDS: Record<string, number> = {
  a: 1, an: 1, one: 1, two: 2, three: 3, four: 4, five: 5, six: 6, seven: 7, eight: 8, nine: 9, ten: 10,
  eleven: 11, twelve: 12, fifteen: 15, twenty: 20, thirty: 30,
};

/** Unit spellings → [singular, plural]. */
const UNITS: Record<string, [string, string]> = {};
for (const [singular, plural, ...more] of [
  ['problem', 'problems', 'prob', 'probs'], ['set', 'sets'], ['page', 'pages', 'pg', 'pgs'], ['rep', 'reps'],
  ['question', 'questions', 'qs'], ['chapter', 'chapters', 'ch'], ['lap', 'laps'], ['video', 'videos'],
  ['lecture', 'lectures'], ['exercise', 'exercises'], ['lesson', 'lessons'], ['round', 'rounds'],
  ['km', 'km', 'kms'], ['min', 'min', 'mins', 'minute', 'minutes'], ['hour', 'hours', 'hr', 'hrs'],
] as string[][]) {
  for (const spelling of [singular!, plural!, ...more]) UNITS[spelling] = [singular!, plural!];
}

/** Time units on quick add, in minutes per unit. */
export const quickAddTimeUnits: Record<string, number> = { min: 1, hours: 60 };

/**
 * How a quick-add amount lands on a task: minutes and hours become a duration,
 * any other unit becomes the task's units. Never both, so "20 pages" is not
 * also 20 minutes of work.
 */
export function quickAddAmount(unit: string | undefined, amount: number | undefined): { duration?: number; units?: number } {
  if (amount === undefined || !unit) return {};
  const perUnit = quickAddTimeUnits[unit];
  if (perUnit) return { duration: Math.min(1440, amount * perUnit) };
  return { units: Math.min(10000, amount) };
}

/** '2 problems', '1 set', '15 min'. */
export function countLabel(count: number, unit: string): string {
  const entry = UNITS[unit];
  if (!entry) return `${count} ${unit}`;
  return `${count} ${count === 1 ? entry[0] : entry[1]}`;
}

function tokenize(text: string, offset: number): Token[] {
  const out: Token[] = [];
  for (const m of text.matchAll(/#?[\p{L}\p{N}]+(?:[:./][\p{N}]+)*[\p{L}]*/gu)) {
    out.push({ text: m[0], lower: m[0].toLowerCase(), start: offset + m.index, end: offset + m.index + m[0].length, used: false });
  }
  return out;
}

interface DayHit { len: number; day: CivilDate; period?: Period }
interface TimeHit { len: number; minutes: number; meridiem?: 'a' | 'p'; loose: boolean }

/** Reads a day phrase at tokens[i]. */
function readDay(t: Token[], i: number, today: CivilDate): DayHit | null {
  const w = (k: number) => t[i + k]?.lower;
  let lead = 0;
  if (w(0) === 'on') lead = 1;
  const a = w(lead), b = w(lead + 1), c = w(lead + 2);
  if (a === undefined) return null;
  const hit = (len: number, day: CivilDate, period?: Period): DayHit => ({ len: lead + len, day, period });

  if (!lead) {
    if (a === 'today') return hit(1, today);
    if (a === 'tonight') return hit(1, today, 'tonight');
    if (a === 'day' && b === 'after' && c !== undefined && TOMORROW.has(c)) return hit(3, addDays(today, 2));
    if (TOMORROW.has(a)) return hit(1, addDays(today, 1));
    if (a === 'in' && c !== undefined && /^(days?|weeks?)$/.test(c)) {
      const n = b !== undefined ? (/^\d+$/.test(b) ? Number(b) : NUMBER_WORDS[b]) : undefined;
      if (n !== undefined && n > 0 && n <= 365) return hit(3, addDays(today, c.startsWith('week') ? 7 * n : n));
    }
    const monday = addDays(today, 7 - weekdayIndex(today));
    if (a === 'next' && b === 'week') return hit(2, monday);
    const weekend = weekdayIndex(today) >= 5 ? today : nextWeekday(today, 5, false);
    if (a === 'next' && b === 'weekend') return hit(2, addDays(monday, 5));
    if (a === 'this' && b === 'weekend') return hit(2, weekend);
    if (a === 'weekend') return hit(1, weekend);
  }

  // [on] [this|next] weekday
  let k = lead, which: 'this' | 'next' | undefined;
  if (w(k) === 'this' || w(k) === 'next') { which = w(k) as 'this' | 'next'; k++; }
  const name = w(k);
  if (name !== undefined) {
    const wd = WEEKDAYS[name] ?? ((lead || which) ? WEEKDAYS_GUARDED[name] : undefined);
    if (wd !== undefined) {
      const len = k - lead + 1;
      if (which === 'next') {
        // The weekday in next (Monday-start) week.
        const monday = addDays(today, 7 - weekdayIndex(today));
        return hit(len, addDays(monday, wd));
      }
      return hit(len, nextWeekday(today, wd, false));
    }
  }

  // [on] 15 dec [2027] · 15th of december · dec 15 · 15/12[/2027]
  const p = w(lead), q = w(lead + 1), r = w(lead + 2), s = w(lead + 3);
  if (p !== undefined) {
    const slash = /^(\d{1,2})\/(\d{1,2})(?:\/(\d{2}|\d{4}))?$/.exec(p);
    if (slash) {
      const year = slash[3] ? (slash[3].length === 2 ? 2000 + Number(slash[3]) : Number(slash[3])) : undefined;
      const d = dateFrom(today, Number(slash[1]), Number(slash[2]), year);
      if (d) return hit(1, d);
    }
    const dayNum = (x: string | undefined) => (x !== undefined ? /^(\d{1,2})(?:st|nd|rd|th)?$/.exec(x)?.[1] : undefined);
    const yearOf = (x: string | undefined) => (x !== undefined && /^20\d\d$/.test(x) ? Number(x) : undefined);
    const dn = dayNum(p);
    if (dn !== undefined) {
      const ofShift = q === 'of' ? 1 : 0;
      const month = MONTHS[(ofShift ? r : q) ?? ''];
      if (month !== undefined) {
        const year = yearOf(ofShift ? s : r);
        const d = dateFrom(today, Number(dn), month, year);
        if (d) return hit(2 + ofShift + (year ? 1 : 0), d);
      }
    }
    const month = MONTHS[p];
    const dn2 = dayNum(q);
    if (month !== undefined && dn2 !== undefined) {
      const year = yearOf(r);
      const d = dateFrom(today, Number(dn2), month, year);
      if (d) return hit(2 + (year ? 1 : 0), d);
    }
  }
  return null;
}

/** The next date with weekday wd; today counts unless strictlyAfter. */
function nextWeekday(today: CivilDate, wd: number, strictlyAfter: boolean): CivilDate {
  let d = (wd - weekdayIndex(today) + 7) % 7;
  if (d === 0 && strictlyAfter) d = 7;
  return addDays(today, d);
}

/** A day and month without a year means the next one from today. */
function dateFrom(today: CivilDate, day: number, month: number, year?: number): CivilDate | null {
  if (year !== undefined) return isValidCivilDate(year, month, day) ? civilDate(year, month, day) : null;
  const y = parseCivilDate(today).year;
  for (const candidate of [y, y + 1, y + 2, y + 3, y + 4]) {
    if (!isValidCivilDate(candidate, month, day)) continue;
    const d = civilDate(candidate, month, day);
    if (d >= today) return d;
  }
  return null;
}

function readPeriod(t: Token[], i: number): { len: number; period: Period } | null {
  const w = (k: number) => t[i + k]?.lower;
  let lead = 0;
  if (w(0) === 'this') lead = 1;
  else if (w(0) === 'in' && w(1) === 'the') lead = 2;
  else if (w(0) === 'at' && (w(1) === 'night' || w(1) === 'noon')) lead = 1;
  const word = w(lead);
  if (word === 'morning' || word === 'afternoon' || word === 'evening' || word === 'night' || word === 'noon') {
    if (word === 'noon' && lead === 2) return null;
    return { len: lead + 1, period: word };
  }
  if (word === 'tonight' && lead === 0) return { len: 1, period: 'tonight' };
  return null;
}

function readTime(t: Token[], i: number): TimeHit | null {
  const w = (k: number) => t[i + k]?.lower;
  const at = w(0) === 'at' ? 1 : 0;
  const a = w(at);
  if (a === undefined) return null;
  // 7pm · 7:30pm · 7.30p · 19:15 · 7:30
  const m = /^(\d{1,2})(?:([:.])(\d{2}))?(am|pm|a|p)?$/.exec(a);
  if (!m) return null;
  let hour = Number(m[1]);
  const minute = m[3] ? Number(m[3]) : 0;
  let meridiem = m[4]?.[0] as 'a' | 'p' | undefined;
  let len = at + 1;
  const next = w(at + 1);
  if (!meridiem && next !== undefined && /^(am|pm|a\.?m|p\.?m)$/.test(next)) { meridiem = next[0] as 'a' | 'p'; len++; }
  if (minute > 59) return null;
  // A bare number is a time only with "at" or am/pm; a dot needs am/pm or "at".
  if (!m[2] && !meridiem && !at) return null;
  if (m[2] === '.' && !meridiem && !at) return null;
  if (meridiem) {
    if (hour < 1 || hour > 12) return null;
    hour = (hour % 12) + (meridiem === 'p' ? 12 : 0);
    return { len, minutes: hour * 60 + minute, meridiem, loose: false };
  }
  if (hour > 23) return null;
  // '07:30', '19:15', '0:30' are exact; '7:30' and 'at 7' get read with the period.
  const loose = hour >= 1 && hour <= 12 && !/^0/.test(m[1]!);
  return { len, minutes: hour * 60 + minute, loose };
}

function readCount(t: Token[], i: number): { len: number; count: number; unit: string } | null {
  const a = t[i]?.lower, b = t[i + 1]?.lower;
  if (a === undefined) return null;
  // '2problems' as one token, or '2 problems' / 'two problems'
  const glued = /^(\d{1,4})([\p{L}]+)$/u.exec(a);
  if (glued && UNITS[glued[2]!]) return { len: 1, count: Number(glued[1]), unit: UNITS[glued[2]!]![1] };
  if (b === undefined || !UNITS[b]) return null;
  const n = /^\d{1,4}$/.test(a) ? Number(a) : a !== 'a' && a !== 'an' ? NUMBER_WORDS[a] : undefined;
  if (n === undefined || n <= 0) return null;
  return { len: 2, count: n, unit: UNITS[b]![1] };
}

function normalizeWord(s: string): string {
  let w = s.replace(/^#/, '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
  if (w.length > 3 && w.endsWith('s') && !w.endsWith('ss')) w = w.slice(0, -1);
  return w;
}

function within1(a: string, b: string): boolean {
  if (a === b) return true;
  if (Math.abs(a.length - b.length) > 1) return false;
  // One edit (insert, delete, substitute or swap neighbours).
  let i = 0;
  while (i < a.length && i < b.length && a[i] === b[i]) i++;
  if (a.length === b.length) {
    if (a.slice(i + 1) === b.slice(i + 1)) return true;
    return a[i] === b[i + 1] && a[i + 1] === b[i] && a.slice(i + 2) === b.slice(i + 2);
  }
  const [long, short] = a.length > b.length ? [a, b] : [b, a];
  return long.slice(i + 1) === short.slice(i);
}

function wordsMatch(input: string, term: string): 'exact' | 'fuzzy' | null {
  if (input === term) return 'exact';
  // Typos only on longer words, same first letter: 'dijkstr' → dijkstra, never 'set' → 'sit'.
  if (input.length >= 5 && term.length >= 5 && input[0] === term[0] && within1(input, term)) return 'fuzzy';
  return null;
}

interface GoalHit { goal: QuickAddGoal; score: number; tokens: Token[]; byName: boolean }

function matchGoals(tokens: Token[], goals: QuickAddGoal[]): GoalHit | null {
  const words = tokens.map((tk) => normalizeWord(tk.text));
  const best: GoalHit[] = [];
  for (const goal of goals) {
    let top: GoalHit | null = null;
    const terms: { words: string[]; byName: boolean }[] = [
      { words: goal.name.split(/[^\p{L}\p{N}]+/u).filter(Boolean).map(normalizeWord), byName: true },
      ...(goal.keywords ?? []).map((k) => ({ words: k.split(/[^\p{L}\p{N}]+/u).filter(Boolean).map(normalizeWord), byName: false })),
    ];
    for (const term of terms) {
      if (term.words.length === 0) continue;
      for (let i = 0; i + term.words.length <= words.length; i++) {
        let fuzzy = false, ok = true;
        for (let j = 0; j < term.words.length && ok; j++) {
          const r = wordsMatch(words[i + j]!, term.words[j]!);
          if (!r) ok = false;
          else if (r === 'fuzzy') fuzzy = true;
        }
        // A #tag must match exactly.
        if (ok && fuzzy && tokens[i]!.text.startsWith('#')) ok = false;
        if (!ok) continue;
        const score = (fuzzy ? 1 : term.byName ? 3 : 2) * 100 + term.words.length;
        if (!top || score > top.score) top = { goal, score, tokens: tokens.slice(i, i + term.words.length), byName: term.byName && !fuzzy };
      }
    }
    if (top) best.push(top);
  }
  if (best.length === 0) return null;
  best.sort((a, b) => b.score - a.score);
  // Two goals equally likely: don't guess.
  if (best.length > 1 && best[1]!.score === best[0]!.score && best[1]!.goal.id !== best[0]!.goal.id) return null;
  return best[0]!;
}

function cleanTitle(text: string): string {
  let s = text
    .replace(/\s+/g, ' ')
    .replace(/\s+([,;.!?])/g, '$1')
    .replace(/([,;])(?:\s*[,;])+/g, '$1')
    .replace(/^[\s,;:·.\-–—]+|[\s,;:·\-–—]+$/g, '')
    .trim();
  if (s) s = s.charAt(0).toUpperCase() + s.slice(1);
  return s;
}

/** Parses one line of quick add. */
export function parseQuickAdd(text: string, { now, timezone, goals = [] }: QuickAddOptions): QuickAddResult {
  const today = localClock(now, timezone).date;

  let head = text, notes: string | undefined;
  const dash = /\s+(?:-{1,2}|—|–)\s+/.exec(text);
  if (dash && dash.index > 0) {
    head = text.slice(0, dash.index);
    notes = text.slice(dash.index + dash[0].length).trim() || undefined;
  }

  const tokens = tokenize(head, 0);
  const spans: QuickAddSpan[] = [];
  const take = (kind: QuickAddSpanKind, from: number, len: number) => {
    const span = tokens.slice(from, from + len);
    span.forEach((tk) => (tk.used = true));
    spans.push({ kind, start: span[0]!.start, end: span[span.length - 1]!.end, text: text.slice(span[0]!.start, span[span.length - 1]!.end) });
  };

  let day: DayHit | null = null;
  let period: Period | undefined;
  let time: TimeHit | null = null;
  let count: { count: number; unit: string } | null = null;

  for (let i = 0; i < tokens.length;) {
    if (!day) {
      const d = readDay(tokens, i, today);
      if (d) { day = d; period ??= d.period; take('day', i, d.len); i += d.len; continue; }
    }
    if (!period) {
      const p = readPeriod(tokens, i);
      if (p) { period = p.period; take('time', i, p.len); i += p.len; continue; }
    }
    if (!count) {
      const c = readCount(tokens, i);
      if (c) { count = c; take('count', i, c.len); i += c.len; continue; }
    }
    if (!time) {
      const tm = readTime(tokens, i);
      if (tm) { time = tm; take('time', i, tm.len); i += tm.len; continue; }
    }
    i++;
  }

  // Combine a loose clock time with the part of the day.
  let minutes: number | undefined;
  if (time) {
    minutes = time.minutes;
    if (time.loose) {
      const h = Math.floor(minutes / 60);
      const pm = period === 'afternoon' || period === 'evening' || period === 'tonight' || period === 'night';
      if (pm && h < 12) minutes += 720;
      else if (!period && h >= 1 && h <= 5) minutes += 720; // nobody plans 3 a.m.
    }
  } else if (period) {
    const [hh, mm] = quickAddPeriodTimes[period].split(':').map(Number);
    minutes = hh! * 60 + mm!;
  }

  // Goal: from what's left of the title, plus a count's unit ('20 pages').
  let goalId: string | undefined;
  const free = tokens.filter((tk) => !tk.used);
  const unitTokens = spans.filter((s) => s.kind === 'count').flatMap((s) => tokenize(text.slice(s.start, s.end), s.start).slice(-1));
  const goal = goals.length ? matchGoals([...free, ...unitTokens].sort((a, b) => a.start - b.start), goals) : null;
  if (goal) {
    goalId = goal.goal.id;
    const first = goal.tokens[0]!, last = goal.tokens[goal.tokens.length - 1]!;
    spans.push({ kind: 'goal', start: first.start, end: last.end, text: text.slice(first.start, last.end) });
    const fromTitle = goal.tokens.every((tk) => free.includes(tk));
    const removable = (goal.byName || first.text.startsWith('#')) && fromTitle;
    if (removable && free.some((tk) => !goal.tokens.includes(tk))) goal.tokens.forEach((tk) => (tk.used = true));
  }

  // Rebuild the title from the original text without the understood ranges.
  let title = '', cursor = 0;
  for (const tk of tokens) {
    if (!tk.used) continue;
    title += head.slice(cursor, tk.start) + ' ';
    cursor = tk.end;
  }
  title += head.slice(cursor);
  // Fillers left stranded at the ends ('call mom at', 'gym on').
  title = cleanTitle(title).replace(/\s+(?:at|on|by|for|in)$/i, '');
  title = cleanTitle(title);

  spans.sort((a, b) => a.start - b.start || a.end - b.end);
  const result: QuickAddResult = { title, day: day?.day ?? today, spans };
  if (minutes !== undefined) result.time = clockString(minutes);
  if (goalId !== undefined) result.goalId = goalId;
  if (count) { result.count = count.count; result.unit = count.unit; }
  if (notes !== undefined) result.notes = notes;
  return result;
}
