import { describe, expect, it } from 'vitest';
import {
  addDays, clockMinutes, clockString, daysBetween, describeDay, formatDayLong, formatDayShort, formatTaskTime, localClock,
  weekdayIndex, zonedInstant, zoneOffsetMinutes,
} from './dates';
import {
  countWord, greeting, greetingText, homeSubLine, leftToday, movedFromLabel, nextInLabel, nothingNext, taskMeta, upNextMeta,
} from './homeCopy';

const hm = (s: string) => clockMinutes(s);

describe('greeting', () => {
  it('matches the Home boards', () => {
    expect(greeting('dawn', hm('06:30'))).toEqual({ lead: 'Good', rest: 'morning' });
    expect(greeting('midday', hm('09:30'))).toEqual({ lead: 'Good', rest: 'morning' });
    expect(greeting('midday', hm('12:40'))).toEqual({ lead: 'Good', rest: 'afternoon' });
    expect(greeting('golden', hm('17:20'))).toEqual({ lead: 'Good', rest: 'evening' });
    expect(greeting('evening', hm('20:50'))).toEqual({ lead: 'Good', rest: 'evening' });
    expect(greeting('night', hm('22:20'))).toEqual({ lead: 'Winding', rest: 'down' });
    expect(greeting('night', hm('02:00'))).toEqual({ lead: 'Winding', rest: 'down' });
  });
  it('says evening after 5 p.m. even before golden hour (long summer days)', () => {
    expect(greeting('midday', hm('17:10'))).toEqual({ lead: 'Good', rest: 'evening' });
  });
  it('joins as text', () => {
    expect(greetingText(greeting('midday', hm('13:00')))).toBe('Good afternoon');
  });
});

describe('left today', () => {
  it('counts what is left', () => {
    expect(leftToday(4, 1)).toEqual({ num: '3', unit: 'left today' });
    expect(leftToday(4, 4)).toEqual({ num: 'All', unit: 'done today' });
    expect(leftToday(4, 5)).toEqual({ num: 'All', unit: 'done today' });
    expect(leftToday(0, 0)).toBeNull();
  });
  it('writes the sub line', () => {
    expect(homeSubLine('2026-12-08', 4, 2)).toBe('Tuesday 8 Dec · two left');
    expect(homeSubLine('2026-12-08', 4, 4)).toBe('Tuesday 8 Dec · all done, well played');
    expect(homeSubLine('2026-12-08', 14, 1)).toBe('Tuesday 8 Dec · 13 left');
    expect(countWord(0)).toBe('nothing');
  });
  it('has the up-next copy', () => {
    expect(upNextMeta('DSA · Graphs')).toBe('Up next · DSA · Graphs');
    expect(nothingNext).toEqual({ title: 'All done for today', meta: 'Enjoy the evening', time: 'done' });
    expect(nextInLabel(65)).toBe('in 1h 05m');
    expect(nextInLabel(200)).toBe('in 3h 20m');
    expect(nextInLabel(0)).toBe('now');
    expect(nextInLabel(-5)).toBe('now');
  });
});

describe('moved from', () => {
  it('reads like the boards', () => {
    expect(movedFromLabel('2026-12-07', '2026-12-08')).toBe('moved from yesterday');
    expect(taskMeta('Gym', '2026-12-07', '2026-12-08')).toBe('Gym · moved from yesterday');
  });
  it('names a weekday earlier this week, else the date', () => {
    expect(movedFromLabel('2026-12-07', '2026-12-10')).toBe('moved from Monday');
    expect(movedFromLabel('2026-12-05', '2026-12-08')).toBe('moved from 5 Dec');
    expect(movedFromLabel('2026-11-20', '2026-12-08')).toBe('moved from 20 Nov');
  });
  it('is nothing for the same or a later day', () => {
    expect(movedFromLabel('2026-12-08', '2026-12-08')).toBeUndefined();
    expect(taskMeta('DSA · Graphs')).toBe('DSA · Graphs');
    expect(taskMeta('DSA', '2026-12-08', '2026-12-08')).toBe('DSA');
    expect(taskMeta(undefined, '2026-12-07', '2026-12-08')).toBe('moved from yesterday');
  });
});

describe('dates', () => {
  it('formats task times like the boards', () => {
    expect(formatTaskTime('07:30')).toBe('7:30a');
    expect(formatTaskTime('19:15')).toBe('7:15p');
    expect(formatTaskTime('12:00')).toBe('12:00p');
    expect(formatTaskTime('00:05')).toBe('12:05a');
    expect(formatTaskTime(hm('21:30'))).toBe('9:30p');
  });
  it('formats days', () => {
    expect(formatDayShort('2026-12-08')).toBe('Tue 8 Dec');
    expect(formatDayLong('2026-12-08')).toBe('Tuesday 8 Dec');
  });
  it('describes a day relative to today', () => {
    expect(describeDay('2026-12-12', '2026-12-12')).toBe('Today');
    expect(describeDay('2026-12-13', '2026-12-12')).toBe('Tomorrow');
    expect(describeDay('2026-12-11', '2026-12-12')).toBe('Yesterday');
    expect(describeDay('2026-12-17', '2026-12-12')).toBe('Thursday');
    expect(describeDay('2026-12-19', '2026-12-12')).toBe('19 Dec');
  });
  it('does calendar arithmetic', () => {
    expect(addDays('2026-12-31', 1)).toBe('2027-01-01');
    expect(addDays('2024-03-01', -1)).toBe('2024-02-29');
    expect(daysBetween('2026-12-01', '2027-01-01')).toBe(31);
    expect(weekdayIndex('2026-12-07')).toBe(0);
    expect(weekdayIndex('2026-12-13')).toBe(6);
    expect(weekdayIndex('1969-12-29')).toBe(0);
    expect(clockString(-30)).toBe('23:30');
  });
  it('reads clocks and instants in a zone', () => {
    expect(localClock(new Date('2026-12-12T18:45:00Z'), 'Asia/Kolkata')).toEqual({ date: '2026-12-13', minutes: 15, seconds: 0 });
    expect(zoneOffsetMinutes(new Date('2026-12-12T00:00:00Z'), 'Asia/Kolkata')).toBe(330);
    expect(zonedInstant('2026-12-12', hm('22:00'), 'Asia/Kolkata').toISOString()).toBe('2026-12-12T16:30:00.000Z');
    expect(zonedInstant('2026-07-01', hm('09:00'), 'Europe/London').toISOString()).toBe('2026-07-01T08:00:00.000Z');
    expect(zonedInstant('2026-01-15', hm('09:00'), 'America/New_York').toISOString()).toBe('2026-01-15T14:00:00.000Z');
  });
});
