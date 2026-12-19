import { useCallback, useEffect, useRef, useState } from 'react';
import { isApiError, type Schemas } from '../api/client';
import { addJournalDays, DEFAULT_JOURNAL_TIMEZONE, journalDay } from './helpers';
import { useCore } from '../context';
import { useCreateMoment, useDay, useSaveEntry, useSaveMood } from './hooks';
import { persistJournalDraft, restoreJournalDraft } from './drafts';

export const journalMoods = [
  { word: 'Heavy', caption: 'A lot to carry today.' },
  { word: 'Low', caption: 'Quiet and a bit flat.' },
  { word: 'Okay', caption: 'Steady. Nothing to fix.' },
  { word: 'Good', caption: 'Warm, mostly.' },
  { word: 'Bright', caption: 'Lit up from inside.' },
];

export function formatJournalDate(day: string, options: Intl.DateTimeFormatOptions) {
  return new Intl.DateTimeFormat('en-GB', { ...options, timeZone: 'UTC' }).format(new Date(`${day}T00:00:00Z`));
}

export function formatJournalTime(seconds: number, timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-US', { timeZone, hour: 'numeric', minute: '2-digit', hour12: true })
    .formatToParts(seconds * 1000);
  return parts.map((part) => part.type === 'literal' && part.value.trim() === '' ? ''
    : part.type === 'dayPeriod' ? part.value.charAt(0).toLowerCase() : part.value).join('');
}

export function useJournalToday() {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 15_000);
    return () => clearInterval(timer);
  }, []);
  // Bootstrap against a valid date, then resolve today using the server clock's zone.
  const probe = useDay(journalDay(now));
  const timezone = probe.data?.timezone ?? DEFAULT_JOURNAL_TIMEZONE;
  const today = journalDay(now, timezone);
  const hour = Number(new Intl.DateTimeFormat('en-GB', { timeZone: timezone, hour: 'numeric', hourCycle: 'h23' }).format(now));
  return { today, timezone, now, greeting: hour >= 17 || hour < 5 ? 'evening' : hour >= 12 ? 'afternoon' : 'morning' };
}

export const journalWordCount = (text: string) => text.match(/[\p{L}\p{N}]+(?:['’][\p{L}\p{N}]+)*/gu)?.length ?? 0;
export const journalDayCount = (count: number) => `${count} ${count === 1 ? 'day' : 'days'}`;
export const journalMomentCount = (count: number) => `${count} ${count === 1 ? 'moment' : 'moments'}`;
export const firstOfJournalMonth = (day: string) => `${day.slice(0, 7)}-01`;
export const journalPhotoPath = (id: string) => `/api/journal/photos/${encodeURIComponent(id)}`;

export function shiftJournalMonth(month: string, direction: -1 | 1) {
  if ((month === '0001-01-01' && direction < 0) || (month === '9999-12-01' && direction > 0)) return undefined;
  return firstOfJournalMonth(addJournalDays(month, direction < 0 ? -1 : 32));
}

export function journalMonthGrid(month: string) {
  const end = shiftJournalMonth(month, 1);
  const lastDay = end ? Number(addJournalDays(end, -1).slice(-2)) : 31;
  const leading = (new Date(`${month}T00:00:00Z`).getUTCDay() + 6) % 7;
  return [...Array<undefined>(leading).fill(undefined), ...Array.from({ length: lastDay }, (_, index) => addJournalDays(month, index))];
}

export function useJournalCalendar(days: Schemas['JournalDaySummary'][], today: string) {
  const currentMonth = firstOfJournalMonth(today);
  const [shown, setShown] = useState<string>();
  const [picked, setPicked] = useState<string>();
  const month = shown ?? currentMonth;
  const previous = shiftJournalMonth(month, -1);
  const next = month < currentMonth ? shiftJournalMonth(month, 1) : undefined;
  const monthDays = days.filter((day) => firstOfJournalMonth(day.day) === month);
  const byDate = new Map(monthDays.map((day) => [day.day, day]));
  const selected = (picked && byDate.get(picked)) || monthDays[0];
  function showMonth(date?: string) {
    setShown(date);
    setPicked(undefined);
  }
  return {
    month, previous, next, count: monthDays.length, selected, setPicked, showMonth,
    cells: journalMonthGrid(month).map((date) => ({ date, summary: date ? byDate.get(date) : undefined })),
  };
}

export function groupJournalMonths<T extends { day: string }>(days: readonly T[]) {
  const months = new Map<string, T[]>();
  for (const day of [...days].sort((a, b) => b.day.localeCompare(a.day))) {
    const month = firstOfJournalMonth(day.day);
    const group = months.get(month);
    if (group) group.push(day);
    else months.set(month, [day]);
  }
  return [...months];
}

type EntryStatus = 'saving' | 'failed' | 'saved';

export function journalEntryStatus(
  text: string, status: EntryStatus | undefined, timezone: string, writtenAt?: number, savedAt?: number,
) {
  const writtenTime = writtenAt === undefined ? undefined : formatJournalTime(writtenAt, timezone);
  const savedTime = savedAt === undefined || savedAt === writtenAt ? writtenTime : formatJournalTime(savedAt, timezone);
  const wordLabel = `${journalWordCount(text)} words`;
  return {
    wordLabel,
    readLabel: writtenTime ? `${wordLabel} · written ${writtenTime}` : 'Nothing written',
    writeLabel: status === 'saving' ? 'Saving…' : status === 'failed' ? 'Not saved' : savedTime ? `Saved · ${savedTime}` : 'Nothing written',
    showSavedDot: !!savedTime && status !== 'saving' && status !== 'failed',
  };
}

export function useJournalEntryEditor(day: string, timezone: string, entry?: Schemas['JournalEntry']) {
  const { platform: { storage, now = Date.now } } = useCore();
  const [restored] = useState(() => restoreJournalDraft(storage, day, entry));
  const [draft, setDraft] = useState(restored?.text);
  const [status, setStatus] = useState<EntryStatus | undefined>(draft === undefined ? undefined : 'failed');
  const [savedAt, setSavedAt] = useState<number>();
  const latest = useRef<{ text: string; base: number; result?: Promise<boolean> } | undefined>(
    restored && { text: restored.text, base: restored.base ?? 0 });
  const { save, flush } = useSaveEntry(day);
  const text = draft ?? entry?.text ?? '';

  const saveDraft = useCallback((value: string, base: number) => {
    const clearDraft = persistJournalDraft(storage, day, { text: value, editedAt: now(), base });
    const edit: NonNullable<typeof latest.current> = { text: value, base };
    latest.current = edit;
    setDraft(value);
    setStatus('saving');
    edit.result = save(value, base).then((saved) => {
      clearDraft();
      if (latest.current === edit) {
        latest.current = undefined;
        setDraft(undefined);
        setSavedAt(saved.updated_at);
        setStatus('saved');
      }
      return true;
    }, () => {
      edit.result = undefined;
      if (latest.current === edit) setStatus('failed');
      return false;
    });
    return edit.result;
  }, [day, now, save, storage]);

  // A refetch or earlier queued save may include text this draft hasn't seen.
  const change = useCallback((value: string) =>
    saveDraft(value, latest.current?.base ?? entry?.updated_at ?? 0), [saveDraft, entry?.updated_at]);

  const finish = useCallback(async () => {
    const edit = latest.current;
    if (!edit) return true;
    const result = edit.result ?? saveDraft(edit.text, edit.base);
    void flush().catch(() => {}); // The edit's result reports the write failure.
    return await result && latest.current === undefined;
  }, [saveDraft, flush]);

  return { text, change, flush, finish, status, ...journalEntryStatus(text, status, timezone, entry?.updated_at, savedAt) };
}

type RecentSearch = { query: string; count: number };
const recentSearches = new WeakMap<object, RecentSearch[]>();

export function useJournalSearchInput() {
  const { api } = useCore();
  const [input, setInput] = useState('');
  const [query, setQuery] = useState('');
  const [recent, setRecent] = useState(() => recentSearches.get(api) ?? []);
  useEffect(() => {
    const timer = setTimeout(() => setQuery(input.trim()), 250);
    return () => clearTimeout(timer);
  }, [input]);

  function remember(value: string, count: number) {
    if (!value) return;
    const items = recentSearches.get(api) ?? [];
    const next = [{ query: value, count }, ...items.filter((item) => item.query !== value)].slice(0, 5);
    recentSearches.set(api, next);
    setRecent(next);
  }

  function clearRecent() {
    recentSearches.delete(api);
    setRecent([]);
  }

  return {
    input, setInput, query: input.trim() ? query : '', recent, remember, clearRecent,
    pending: input.trim() !== '' && input.trim() !== query,
    suggestion: /^(\S+)\s+\S/.exec(input.trim())?.[1] ?? '',
  };
}

export function useMomentDraft(day: Schemas['JournalDay']) {
  const { api } = useCore();
  const create = useCreateMoment(day.day);
  const saveMood = useSaveMood(day.day);
  const [text, setText] = useState('');
  const [mood, setMood] = useState<number>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [created, setCreated] = useState(false);
  const uploaded = useRef<{ file: Blob; id: string } | undefined>(undefined);
  const saving = useRef(false);
  const count = Array.from(text).length;
  const changeText = (value: string) => setText(Array.from(value).slice(0, 140).join(''));

  async function save(file?: Blob, filename?: string) {
    if (saving.current || (!created && !text.trim() && !file)) return false;
    saving.current = true;
    setBusy(true);
    setError('');
    let momentSaved = created;
    try {
      if (!momentSaved) {
        if (file && uploaded.current?.file !== file) {
          uploaded.current = { file, id: (await api.journal.uploadPhoto(file, filename)).id };
        }
        await create.mutateAsync({ text: text.trim(), photo_id: file ? uploaded.current?.id : undefined });
        momentSaved = true;
        setCreated(true);
      }
      if (mood !== undefined) await saveMood.mutateAsync({ value: mood, word: day.mood?.word });
      return true;
    } catch (error) {
      setError(momentSaved ? 'The moment was saved, but the mood wasn’t. Try saving the mood again.'
        : file && uploaded.current?.file !== file && isApiError(error) && error.status === 413 ? 'That photo is too large'
        : 'Couldn’t save the moment. Try again.');
      return false;
    } finally {
      saving.current = false;
      setBusy(false);
    }
  }

  return { text, changeText, count, mood, setMood, busy, error, created, save };
}

export function useJournalRitual(day: Schemas['JournalDay'], standalone: boolean, onClose: () => void) {
  const [step, setStep] = useState(standalone ? 2 : 1);
  const [mood, setMood] = useState(day.mood?.value ?? 2);
  const [note, setNote] = useState(day.mood?.word ?? '');
  const [tags, setTags] = useState<string[]>([]);
  const mutation = useSaveMood(day.day);
  const word = [note.trim(), ...tags].filter(Boolean).join(' · ');
  const tooLong = Array.from(word).length > 500;

  function back() {
    if (mutation.isPending) return;
    if (standalone || step === 1) onClose();
    else setStep(step - 1);
  }

  function toggleTag(tag: string) {
    setTags((selected) => selected.includes(tag) ? selected.filter((item) => item !== tag) : [...selected, tag]);
  }

  async function proceed() {
    if (!standalone && step < 3) {
      setStep(step + 1);
      return;
    }
    if (tooLong || mutation.isPending) return;
    try {
      await mutation.mutateAsync({ value: mood, word });
      onClose();
    } catch {
      // Leave the selection and note available to retry.
    }
  }

  return { step, mood, setMood, note, setNote, tags, toggleTag, back, proceed, tooLong, busy: mutation.isPending, failed: mutation.isError };
}
