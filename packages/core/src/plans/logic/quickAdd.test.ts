import { describe, expect, it } from 'vitest';
import { countLabel, parseQuickAdd, quickAddAmount, type QuickAddGoal } from './quickAdd';

// Saturday 12 Dec 2026, 10:00 in Bengaluru.
const now = new Date('2026-12-12T04:30:00Z');
const timezone = 'Asia/Kolkata';
const goals: QuickAddGoal[] = [
  { id: 'dsa', name: 'DSA', keywords: ['dijkstra', 'graphs', 'bfs', 'dfs', 'leetcode', 'topological sort'] },
  { id: 'fit', name: 'Fitness', keywords: ['gym', 'push day', 'pull day', 'legs', 'run'] },
  { id: 'life', name: 'Reading', keywords: ['read', 'book', 'pages'] },
];
const parse = (text: string, extra: Partial<Parameters<typeof parseQuickAdd>[1]> = {}) =>
  parseQuickAdd(text, { now, timezone, goals, ...extra });

describe('parseQuickAdd: the board example', () => {
  it('reads "dijkstra tomorrow morning, 2 problems"', () => {
    const r = parse('dijkstra tomorrow morning, 2 problems');
    expect(r).toMatchObject({ title: 'Dijkstra', day: '2026-12-13', time: '07:30', goalId: 'dsa', count: 2, unit: 'problems' });
    expect(r.spans.map((s) => [s.kind, s.text])).toEqual([
      ['goal', 'dijkstra'], ['day', 'tomorrow'], ['time', 'morning'], ['count', '2 problems'],
    ]);
  });
  it('gives spans that index the original text', () => {
    const text = 'Dijkstra tomorrow morning, 2 problems';
    for (const s of parse(text).spans) expect(text.slice(s.start, s.end)).toBe(s.text);
  });
});

describe('parseQuickAdd: days', () => {
  const day = (text: string) => parse(text).day;
  it.each([
    ['call mom', '2026-12-12'],
    ['call mom today', '2026-12-12'],
    ['call mom tomorrow', '2026-12-13'],
    ['call mom tmrw', '2026-12-13'],
    ['call mom day after tomorrow', '2026-12-14'],
    ['call mom monday', '2026-12-14'],
    ['call mom on tuesday', '2026-12-15'],
    ['call mom thursday', '2026-12-17'],
    ['call mom saturday', '2026-12-12'],
    ['call mom sunday', '2026-12-13'],
    ['call mom fri', '2026-12-18'],
    ['call mom this friday', '2026-12-18'],
    ['call mom next monday', '2026-12-14'],
    ['call mom next friday', '2026-12-18'],
    ['call mom on wed', '2026-12-16'],
    ['call mom 15 dec', '2026-12-15'],
    ['call mom 15th december', '2026-12-15'],
    ['call mom on 15th of dec', '2026-12-15'],
    ['call mom dec 20', '2026-12-20'],
    ['call mom 3 jan', '2027-01-03'],
    ['call mom 1 dec', '2027-12-01'],
    ['call mom 12 dec', '2026-12-12'],
    ['call mom 15 dec 2027', '2027-12-15'],
    ['call mom 25/12', '2026-12-25'],
    ['call mom in 3 days', '2026-12-15'],
    ['call mom in two weeks', '2026-12-26'],
    ['call mom next week', '2026-12-14'],
    ['call mom this weekend', '2026-12-12'],
    ['call mom next weekend', '2026-12-19'],
  ])('%s → %s', (text, expected) => {
    expect(day(text)).toBe(expected);
    expect(parse(text).title).toBe('Call mom');
  });

  it('reads "next <weekday>" as next week from a Monday', () => {
    const monday = new Date('2026-12-07T04:30:00Z');
    expect(parse('gym next friday', { now: monday }).day).toBe('2026-12-18');
    expect(parse('gym friday', { now: monday }).day).toBe('2026-12-11');
    expect(parse('gym this friday', { now: monday }).day).toBe('2026-12-11');
    expect(parse('gym weekend', { now: monday }).day).toBe('2026-12-12');
  });

  it('uses the local date, not UTC', () => {
    // 23:30 UTC on the 11th is already the 12th in Bengaluru.
    expect(parse('gym', { now: new Date('2026-12-11T23:30:00Z') }).day).toBe('2026-12-12');
    expect(parse('gym tomorrow', { now: new Date('2026-12-11T23:30:00Z') }).day).toBe('2026-12-13');
  });

  it('leaves impossible dates in the title', () => {
    const r = parse('call mom 31 feb');
    expect(r.day).toBe('2026-12-12');
    expect(r.title).toBe('Call mom 31 feb');
  });

  it('reads ambiguous abbreviations only after on/this/next', () => {
    expect(parse('sun salutations').day).toBe('2026-12-12');
    expect(parse('sun salutations').title).toBe('Sun salutations');
    expect(parse('sat exam prep').title).toBe('Sat exam prep');
    expect(parse('picnic on sun').day).toBe('2026-12-13');
    expect(parse('picnic on sun').title).toBe('Picnic');
  });

  it('takes only the first day; later ones stay in the title', () => {
    const r = parse('move monday stuff tomorrow');
    expect(r.day).toBe('2026-12-14');
    expect(r.title).toBe('Move stuff tomorrow');
  });
});

describe('parseQuickAdd: times', () => {
  const time = (text: string) => parse(text).time;
  it.each([
    ['gym morning', '07:30'],
    ['gym in the morning', '07:30'],
    ['gym this afternoon', '16:00'],
    ['gym evening', '18:00'],
    ['read tonight', '21:30'],
    ['read at night', '21:30'],
    ['lunch at noon', '12:00'],
    ['gym 7pm', '19:00'],
    ['gym 7 pm', '19:00'],
    ['gym 7:30pm', '19:30'],
    ['gym 7.30pm', '19:30'],
    ['gym 7p', '19:00'],
    ['gym 7:30a', '07:30'],
    ['gym 12am', '00:00'],
    ['gym 12pm', '12:00'],
    ['gym 19:15', '19:15'],
    ['gym 07:30', '07:30'],
    ['gym 7:30', '07:30'],
    ['gym at 7', '07:00'],
    ['gym at 3', '15:00'],
    ['gym 2:30', '14:30'],
    ['gym 7:30 evening', '19:30'],
    ['gym tomorrow evening at 7', '19:00'],
    ['gym tonight 9', '21:30'],
    ['gym tonight at 9', '21:00'],
    ['gym morning 9:15', '09:15'],
  ])('%s → %s', (text, expected) => {
    expect(time(text)).toBe(expected);
  });

  it('has no time unless one is said', () => {
    expect(parse('call mom tomorrow').time).toBeUndefined();
  });

  it('"tonight" sets today and the night time', () => {
    const r = parse('read 20 pages tonight');
    expect(r).toMatchObject({ day: '2026-12-12', time: '21:30', count: 20, unit: 'pages', title: 'Read', goalId: 'life' });
  });

  it('"tomorrow night" keeps tomorrow', () => {
    expect(parse('read tomorrow night')).toMatchObject({ day: '2026-12-13', time: '21:30' });
  });

  it('leaves non-times alone', () => {
    expect(parse('chapter 7.3 review').title).toBe('Chapter 7.3 review');
    expect(parse('chapter 7.3 review').time).toBeUndefined();
    expect(parse('gym 25:00').time).toBeUndefined();
    expect(parse('gym 13pm').time).toBeUndefined();
    expect(parse('top 7 tips').time).toBeUndefined();
  });

  it('reads the board suggestions', () => {
    expect(parse('Pull day thursday evening')).toMatchObject({ title: 'Pull day', day: '2026-12-17', time: '18:00', goalId: 'fit' });
    expect(parse('Call Mom tomorrow 6pm')).toMatchObject({ title: 'Call Mom', day: '2026-12-13', time: '18:00' });
    expect(parse('Call Mom tomorrow 6pm').goalId).toBeUndefined();
  });
});

describe('parseQuickAdd: counts', () => {
  it.each([
    ['bfs 3 problems', 3, 'problems'],
    ['bfs 1 problem', 1, 'problems'],
    ['bench 3 sets', 3, 'sets'],
    ['read 20 pages', 20, 'pages'],
    ['squats 12 reps', 12, 'reps'],
    ['run 5 km', 5, 'km'],
    ['run 5km', 5, 'km'],
    ['revise topological sort 15 min', 15, 'min'],
    ['bfs two problems', 2, 'problems'],
  ])('%s → %d %s', (text, count, unit) => {
    expect(parse(text)).toMatchObject({ count, unit });
  });

  it('needs a unit', () => {
    expect(parse('top 3 tips').count).toBeUndefined();
    expect(parse('a problem with the sink').count).toBeUndefined();
  });

  it('labels counts', () => {
    expect(countLabel(2, 'problems')).toBe('2 problems');
    expect(countLabel(1, 'problems')).toBe('1 problem');
    expect(countLabel(1, 'sets')).toBe('1 set');
    expect(countLabel(15, 'min')).toBe('15 min');
    expect(countLabel(3, 'widgets')).toBe('3 widgets');
  });
});

describe('parseQuickAdd: goals', () => {
  it('matches keywords and keeps them in the title', () => {
    expect(parse('bfs practice')).toMatchObject({ goalId: 'dsa', title: 'Bfs practice' });
    expect(parse('push day')).toMatchObject({ goalId: 'fit', title: 'Push day' });
  });
  it('matches multi-word keywords', () => {
    expect(parse('revise topological sort').goalId).toBe('dsa');
  });
  it('matches plurals both ways', () => {
    expect(parse('graph revision').goalId).toBe('dsa');
    expect(parse('books shelf').goalId).toBe('life');
  });
  it('matches the goal name and takes it out of the title', () => {
    expect(parse('two sum dsa')).toMatchObject({ goalId: 'dsa', title: 'Two sum' });
    expect(parse('#fitness stretch')).toMatchObject({ goalId: 'fit', title: 'Stretch' });
  });
  it('keeps the name when it is the whole title', () => {
    expect(parse('fitness tomorrow')).toMatchObject({ goalId: 'fit', title: 'Fitness' });
  });
  it('allows one typo on longer words', () => {
    expect(parse('dijkstar tomorrow').goalId).toBe('dsa');
    expect(parse('dikjstra').goalId).toBe('dsa');
  });
  it('is safe: no typo matching on short words, no partial words', () => {
    expect(parse('rum cake').goalId).toBeUndefined(); // not 'run'
    expect(parse('legsy').goalId).toBeUndefined();
    expect(parse('gymnastics show').goalId).toBeUndefined();
    expect(parse('reader app').goalId).toBeUndefined();
  });
  it('does not guess between two equally likely goals', () => {
    const tied: QuickAddGoal[] = [{ id: 'a', name: 'Alpha', keywords: ['shared'] }, { id: 'b', name: 'Beta', keywords: ['shared'] }];
    expect(parse('shared thing', { goals: tied }).goalId).toBeUndefined();
    expect(parse('shared alpha thing', { goals: tied }).goalId).toBe('a');
  });
  it('prefers a name over a keyword', () => {
    expect(parse('gym dsa').goalId).toBe('dsa');
  });
  it('uses a count unit as a hint', () => {
    const r = parse('20 pages tonight');
    expect(r.goalId).toBe('life');
    expect(r.spans.find((s) => s.kind === 'goal')?.text).toBe('pages');
  });
  it('works without goals', () => {
    expect(parse('dijkstra tomorrow', { goals: [] }).goalId).toBeUndefined();
    expect(parseQuickAdd('dijkstra', { now, timezone }).goalId).toBeUndefined();
  });
});

describe('parseQuickAdd: title and notes', () => {
  it('keeps unknown text, cleans punctuation and capitalises', () => {
    expect(parse('  buy   milk , tomorrow ,  ').title).toBe('Buy milk');
    expect(parse('call mom at 6pm').title).toBe('Call mom');
    expect(parse('gym on friday').title).toBe('Gym');
  });
  it('takes notes after a spaced dash', () => {
    expect(parse('dijkstra tomorrow - heap version this time')).toMatchObject({ title: 'Dijkstra', day: '2026-12-13', notes: 'heap version this time' });
    expect(parse('dijkstra — tomorrow is not parsed here')).toMatchObject({ title: 'Dijkstra', day: '2026-12-12', notes: 'tomorrow is not parsed here' });
    expect(parse('well-known trick').title).toBe('Well-known trick');
    expect(parse('well-known trick').notes).toBeUndefined();
  });
  it('returns an empty title when everything was understood', () => {
    expect(parse('tomorrow 7pm').title).toBe('');
    expect(parse('').title).toBe('');
  });
  it('is deterministic', () => {
    expect(parse('dijkstra tomorrow morning, 2 problems')).toEqual(parse('dijkstra tomorrow morning, 2 problems'));
  });
});

describe('quickAddAmount', () => {
  it('turns minutes and hours into a duration only', () => {
    expect(quickAddAmount('min', 45)).toEqual({ duration: 45 });
    expect(quickAddAmount('hours', 2)).toEqual({ duration: 120 });
    expect(quickAddAmount('min', 2000)).toEqual({ duration: 1440 });
  });
  it('turns any other unit into units only', () => {
    expect(quickAddAmount('problems', 3)).toEqual({ units: 3 });
    expect(quickAddAmount('pages', 20000)).toEqual({ units: 10000 });
  });
  it('adds nothing without an amount or a unit', () => {
    expect(quickAddAmount('problems', undefined)).toEqual({});
    expect(quickAddAmount(undefined, 3)).toEqual({});
  });
});
