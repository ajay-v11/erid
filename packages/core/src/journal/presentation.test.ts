import { expect, it } from 'vitest';
import { journalEntryStatus } from './presentation';

it('formats entry labels using the journal timezone', () => {
  const savedAt = Date.UTC(2026, 11, 11, 16, 11) / 1000;
  expect(journalEntryStatus('Two words.', 'saved', 'Asia/Kolkata', savedAt)).toEqual({
    wordLabel: '2 words', readLabel: '2 words · written 9:41p', writeLabel: 'Saved · 9:41p', showSavedDot: true,
  });
});

it('shows progress, failure and empty states without a saved dot', () => {
  const savedAt = 1;
  expect(journalEntryStatus('Draft', 'saving', 'UTC', savedAt)).toMatchObject({ writeLabel: 'Saving…', showSavedDot: false });
  expect(journalEntryStatus('Draft', 'failed', 'UTC', savedAt)).toMatchObject({ writeLabel: 'Not saved', showSavedDot: false });
  expect(journalEntryStatus('', undefined, 'UTC')).toMatchObject({
    readLabel: 'Nothing written', writeLabel: 'Nothing written', showSavedDot: false,
  });
});

it('confirms a saved deletion in write mode and shows an empty day in read mode', () => {
  expect(journalEntryStatus('', 'saved', 'UTC', undefined, 60)).toMatchObject({
    readLabel: 'Nothing written', writeLabel: 'Saved · 12:01a', showSavedDot: true,
  });
});
