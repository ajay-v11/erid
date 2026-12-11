import { describe, expect, it } from 'vitest';
import { addJournalDays, formatJournalSnippet, isJournalDay, journalDay } from './helpers';

describe('journal calendar', () => {
  it('keeps the same day at 23:30 IST and rolls over at local midnight', () => {
    expect(journalDay(Date.parse('2026-12-11T18:00:00Z'))).toBe('2026-12-11');
    expect(journalDay(Date.parse('2026-12-11T18:30:00Z'))).toBe('2026-12-12');
  });

  it('uses the timezone returned by day detail instead of the initial fallback', () => {
    const instant = Date.parse('2026-01-01T01:00:00Z');
    expect(journalDay(instant)).toBe('2026-01-01');
    expect(journalDay(instant, { timezone: 'America/New_York' })).toBe('2025-12-31');
    expect(journalDay(instant, 'America/New_York')).toBe('2025-12-31');
    expect(() => journalDay(0, { timezone: 'Not/A_Timezone' })).toThrow(RangeError);
  });

  it('adds calendar days across DST, months and leap days', () => {
    expect(addJournalDays('2026-03-08', 1)).toBe('2026-03-09');
    expect(addJournalDays('2028-03-01', -1)).toBe('2028-02-29');
    expect(addJournalDays('2026-12-31', 1)).toBe('2027-01-01');
  });

  it('rejects impossible or noncanonical days and offsets', () => {
    for (const day of ['2026-02-29', '2026-04-31', '2026-1-02', '0000-01-01', '2026-01-01Z']) {
      expect(isJournalDay(day)).toBe(false);
      expect(() => addJournalDays(day, 1)).toThrow(RangeError);
    }
    expect(() => addJournalDays('9999-12-31', 1)).toThrow(RangeError);
    expect(() => addJournalDays('2026-01-01', 1.5)).toThrow(RangeError);
  });
});

describe('journal snippets', () => {
  it('collapses whitespace and truncates without breaking a Unicode code point', () => {
    expect(formatJournalSnippet('  chai \n on\t the balcony ')).toBe('chai on the balcony');
    expect(formatJournalSnippet('🌱🌿☕!', 3)).toBe('🌱🌿…');
    expect(formatJournalSnippet('   ')).toBe('');
    expect(() => formatJournalSnippet('chai', 0)).toThrow(RangeError);
  });
});
