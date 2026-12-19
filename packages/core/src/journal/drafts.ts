import type { Schemas } from '../api/client';
import type { StoragePort } from '../ports';

type Draft = { text: string; editedAt: number; base?: number };
const keyFor = (day: string) => `journal.draft.${day}`;

export function restoreJournalDraft(storage: StoragePort, day: string, entry?: Schemas['JournalEntry']): Draft | undefined {
  try {
    const raw = storage.get(keyFor(day));
    if (raw === null) return;
    const draft: Partial<Draft> | null = JSON.parse(raw);
    if (typeof draft?.text !== 'string' || typeof draft.editedAt !== 'number' || !Number.isFinite(draft.editedAt)) return;
    if (!entry || (draft.text !== entry.text && draft.editedAt > entry.updated_at * 1000)) {
      return { text: draft.text, editedAt: draft.editedAt,
        ...(typeof draft.base === 'number' ? { base: draft.base } : {}) };
    }
  } catch {
    // Storage may be unavailable or contain an invalid record.
  }
}

export function persistJournalDraft(storage: StoragePort, day: string, draft: Draft) {
  const key = keyFor(day);
  const record = JSON.stringify(draft);
  try {
    storage.set(key, record);
  } catch {
    // Keep editing and saving even if local storage is full or unavailable.
  }
  return () => {
    try {
      // An older save can finish after a new edit or after the editor remounts.
      if (storage.get(key) === record) storage.remove(key);
    } catch {
      // The server save has already succeeded.
    }
  };
}
