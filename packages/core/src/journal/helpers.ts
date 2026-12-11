import type { Schemas } from '../api/client';

export const DEFAULT_JOURNAL_TIMEZONE = 'Asia/Kolkata';

/** Owner-local date for an instant in milliseconds. Pass day detail or its timezone once loaded. */
export function journalDay(instant: number, serverDay?: Pick<Schemas['JournalDay'], 'timezone'> | string): string {
  const timezone = typeof serverDay === 'string' ? serverDay : serverDay?.timezone;
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: timezone ?? DEFAULT_JOURNAL_TIMEZONE, calendar: 'gregory', numberingSystem: 'latn',
    year: 'numeric', month: '2-digit', day: '2-digit', era: 'short',
  }).formatToParts(instant);
  const part = (type: Intl.DateTimeFormatPartTypes) => parts.find((p) => p.type === type)?.value;
  const day = `${part('year')?.padStart(4, '0')}-${part('month')}-${part('day')}`;
  if (part('era') !== 'AD' || !isJournalDay(day)) throw new RangeError('Instant is outside the journal calendar');
  return day;
}

export function isJournalDay(day: string): boolean {
  if (!/^[0-9]{4}-[0-9]{2}-[0-9]{2}$/.test(day) || day.startsWith('0000')) return false;
  const date = new Date(`${day}T00:00:00.000Z`);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === day;
}

/** Add calendar days, independent of the owner's daylight-saving transitions. */
export function addJournalDays(day: string, count: number): string {
  if (!isJournalDay(day) || !Number.isInteger(count)) throw new RangeError('Invalid journal day or offset');
  const date = new Date(`${day}T00:00:00.000Z`);
  date.setUTCDate(date.getUTCDate() + count);
  const shifted = date.toISOString().slice(0, 10);
  if (!isJournalDay(shifted)) throw new RangeError('Date is outside the journal calendar');
  return shifted;
}

/** Collapse whitespace and cap a plain-text preview without splitting Unicode code points. */
export function formatJournalSnippet(text: string, limit = 160): string {
  if (!Number.isInteger(limit) || limit < 1) throw new RangeError('Invalid snippet length');
  const chars = Array.from(text.trim().replace(/\s+/gu, ' '));
  return chars.length <= limit ? chars.join('') : `${chars.slice(0, limit - 1).join('').trimEnd()}…`;
}
