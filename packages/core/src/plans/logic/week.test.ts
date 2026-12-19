import { describe, expect, it } from 'vitest';
import {
  bestWeekdayLabel, compareWeekday, dayOfWeek, doneOfLabel, isoWeek, isoWeekMonday, isoWeeksInYear, phaseDay, phaseEnd,
  scorePercent, sumTallies, weekDays, weekLabel, weekRange, weekStart,
} from './week';
import { isCivilDate } from './dates';

describe('ISO weeks', () => {
  it.each([
    ['2026-12-08', 2026, 50],
    ['2026-12-12', 2026, 50],
    ['2026-12-13', 2026, 50],
    ['2026-12-14', 2026, 51],
    ['2026-01-01', 2026, 1],
    ['2024-12-30', 2025, 1],
    ['2021-01-03', 2020, 53],
    ['2020-12-31', 2020, 53],
    ['2027-01-01', 2026, 53],
    ['2027-01-04', 2027, 1],
    ['2015-12-31', 2015, 53],
    ['2016-01-03', 2015, 53],
  ])('%s is %i-W%i', (date, year, week) => {
    expect(isoWeek(date)).toEqual({ year, week });
  });

  it('knows 53-week years', () => {
    expect(isoWeeksInYear(2020)).toBe(53);
    expect(isoWeeksInYear(2026)).toBe(53);
    expect(isoWeeksInYear(2025)).toBe(52);
    expect(isoWeeksInYear(2027)).toBe(52);
    expect(isoWeeksInYear(2015)).toBe(53);
  });

  it('starts weeks on Monday', () => {
    expect(weekStart('2026-12-08')).toBe('2026-12-07');
    expect(weekStart('2026-12-07')).toBe('2026-12-07');
    expect(weekStart('2026-12-13')).toBe('2026-12-07');
    expect(isoWeekMonday({ year: 2026, week: 50 })).toBe('2026-12-07');
    expect(isoWeekMonday({ year: 2026, week: 53 })).toBe('2026-12-28');
    expect(isoWeekMonday({ year: 2021, week: 1 })).toBe('2021-01-04');
    expect(isoWeekMonday({ year: 2020, week: 53 })).toBe('2020-12-28');
  });

  it('lists the days of a week', () => {
    expect(weekDays('2026-12-10')).toEqual(['2026-12-07', '2026-12-08', '2026-12-09', '2026-12-10', '2026-12-11', '2026-12-12', '2026-12-13']);
    expect(weekDays({ year: 2026, week: 53 })).toEqual(['2026-12-28', '2026-12-29', '2026-12-30', '2026-12-31', '2027-01-01', '2027-01-02', '2027-01-03']);
  });

  it('labels a week like desktop Home', () => {
    expect(weekLabel('2026-12-08')).toBe('Week 50 · 7 to 13 Dec');
    expect(weekLabel('2026-12-30')).toBe('Week 53 · 28 Dec to 3 Jan');
    expect(weekRange('2026-11-30', '2026-12-06')).toBe('30 Nov to 6 Dec');
  });

  it('counts the day of the week', () => {
    expect(dayOfWeek('2026-12-08')).toEqual({ day: 2, of: 7 });
    expect(dayOfWeek('2026-12-13')).toEqual({ day: 7, of: 7 });
  });
});

describe('phase days', () => {
  it('accepts only real calendar days from a date input', () => {
    expect(isCivilDate('2027-02-28')).toBe(true);
    expect(isCivilDate('2027-02-29')).toBe(false);
    expect(isCivilDate('')).toBe(false);
    expect(isCivilDate('2027-2-1')).toBe(false);
  });
  it('recalculates the last day from a future start', () => {
    expect(phaseEnd('2027-01-04', 4 * 7)).toBe('2027-01-31');
    expect(phaseEnd('2028-02-01', 7)).toBe('2028-02-07');
  });
  it('reads "Day 36 of 84"', () => {
    expect(phaseDay('2026-11-03', 84, '2026-12-08')).toEqual({ day: 36, of: 84, status: 'during' });
    expect(phaseDay('2026-11-03', 84, '2026-11-03')).toEqual({ day: 1, of: 84, status: 'during' });
    expect(phaseDay('2026-11-03', 84, phaseEnd('2026-11-03', 84))).toEqual({ day: 84, of: 84, status: 'during' });
  });
  it('clamps before and after', () => {
    expect(phaseDay('2026-11-03', 84, '2026-11-01')).toEqual({ day: 1, of: 84, status: 'before' });
    expect(phaseDay('2026-11-03', 84, '2027-03-01')).toEqual({ day: 84, of: 84, status: 'after' });
  });
  it('crosses DST-free calendar edges', () => {
    expect(phaseEnd('2026-12-20', 14)).toBe('2027-01-02');
    expect(phaseDay('2024-02-28', 3, '2024-03-01').day).toBe(3);
  });
});

describe('scores', () => {
  it.each([
    [{ committed: 4, achieved: 3 }, 75],
    [{ committed: 4, achieved: 4 }, 100],
    [{ committed: 3, achieved: 1 }, 33],
    [{ committed: 3, achieved: 2 }, 67],
    [{ committed: 200, achieved: 199 }, 99],
    [{ committed: 300, achieved: 1 }, 1],
    [{ committed: 4, achieved: 0 }, 0],
    [{ committed: 4, achieved: 6 }, 100],
    [{ committed: 8, achieved: 1 }, 13],
  ])('%o → %i%%', (t, p) => {
    expect(scorePercent(t)).toBe(p);
  });
  it('is null with nothing committed', () => {
    expect(scorePercent({ committed: 0, achieved: 0 })).toBeNull();
  });
  it('sums tallies without extra credit', () => {
    expect(sumTallies([{ committed: 4, achieved: 3 }, { committed: 2, achieved: 5 }, { committed: 0, achieved: 0 }])).toEqual({ committed: 6, achieved: 5 });
    expect(sumTallies([])).toEqual({ committed: 0, achieved: 0 });
  });
  it('labels done counts', () => {
    expect(doneOfLabel(3, 4)).toBe('3 of 4 done');
  });
});

describe('best weekday this month', () => {
  // Tuesdays in Dec 2026: 1, 8, 15, 22, 29.
  const days = [
    { date: '2026-11-24', committed: 1, achieved: 1 },
    { date: '2026-12-01', committed: 4, achieved: 2 },
    { date: '2026-12-02', committed: 2, achieved: 2 },
    { date: '2026-12-08', committed: 4, achieved: 3 },
    { date: '2026-12-15', committed: 4, achieved: 4 },
  ];
  it('is best when it beats every earlier same weekday', () => {
    expect(compareWeekday('2026-12-08', days)).toEqual({ best: true, count: 2, percent: 75, previousBest: 50 });
    expect(bestWeekdayLabel('2026-12-08')).toBe('Your best Tuesday this month');
  });
  it('ignores later days, other weekdays and other months', () => {
    expect(compareWeekday('2026-12-08', days).count).toBe(2);
  });
  it('is not best on a tie or a lower score', () => {
    const tie = [...days.slice(0, 4), { date: '2026-12-15', committed: 4, achieved: 3 }];
    expect(compareWeekday('2026-12-15', tie).best).toBe(false);
    expect(compareWeekday('2026-12-15', days).best).toBe(true);
  });
  it('needs something to compare with', () => {
    expect(compareWeekday('2026-12-01', days)).toEqual({ best: false, count: 1, percent: 50, previousBest: null });
    expect(compareWeekday('2026-12-22', days)).toEqual({ best: false, count: 3, percent: null, previousBest: 100 });
  });
  it('skips days with nothing committed', () => {
    const withEmpty = [{ date: '2026-12-01', committed: 0, achieved: 0 }, { date: '2026-12-08', committed: 2, achieved: 1 }];
    expect(compareWeekday('2026-12-08', withEmpty)).toEqual({ best: false, count: 1, percent: 50, previousBest: null });
  });
});
