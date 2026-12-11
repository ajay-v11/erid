import { describe, expect, it } from 'vitest';
import { memoryStorage } from '../ports';
import { persistJournalDraft, restoreJournalDraft } from './drafts';

const day = '2026-12-11';
const entry = { day, text: 'Server copy', created_at: 10, updated_at: 11 };

describe('journal drafts', () => {
  it('restores the newer draft, including a deletion, only for its own day', () => {
    const storage = memoryStorage();
    const draft = { text: '', editedAt: 11_500 };
    persistJournalDraft(storage, day, draft);
    expect(restoreJournalDraft(storage, day, entry)).toEqual(draft);
    expect(restoreJournalDraft(storage, '2026-12-12')).toBeUndefined();
  });

  it('ignores a stale draft or one already saved to the server', () => {
    const storage = memoryStorage();
    persistJournalDraft(storage, day, { text: 'Stale', editedAt: 10_999 });
    expect(restoreJournalDraft(storage, day, entry)).toBeUndefined();
    persistJournalDraft(storage, day, { text: entry.text, editedAt: 11_500 });
    expect(restoreJournalDraft(storage, day, entry)).toBeUndefined();
  });

  it('retains edits until success, and an earlier success cannot clear a newer edit', () => {
    const storage = memoryStorage();
    const clearFirst = persistJournalDraft(storage, day, { text: 'First', editedAt: 11_001 });
    const second = { text: 'Second', editedAt: 11_002 };
    const clearSecond = persistJournalDraft(storage, day, second);
    clearFirst();
    expect(restoreJournalDraft(storage, day)).toEqual(second);
    clearSecond();
    expect(restoreJournalDraft(storage, day)).toBeUndefined();
  });

  it('ignores invalid stored data', () => {
    const storage = memoryStorage();
    storage.set(`journal.draft.${day}`, '{"text":"bad time"}');
    expect(restoreJournalDraft(storage, day)).toBeUndefined();
  });
});
