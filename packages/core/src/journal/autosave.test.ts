import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createEntryAutosave } from './autosave';

describe('entry autosave', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('waits after each keystroke and saves only the latest text', async () => {
    const write = vi.fn(async (text: string) => text.length);
    const autosave = createEntryAutosave(write, 100);
    const first = autosave.schedule('cha');
    await vi.advanceTimersByTimeAsync(90);
    const second = autosave.schedule('chai');
    await vi.advanceTimersByTimeAsync(99);
    expect(write).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);
    expect(write).toHaveBeenCalledExactlyOnceWith('chai');
    await expect(Promise.all([first, second])).resolves.toEqual([4, 4]);
  });

  it('never overlaps requests, even when flushing a deletion', async () => {
    let finish!: () => void;
    const firstRequest = new Promise<void>((resolve) => { finish = resolve; });
    const write = vi.fn(async (_text: string) => {}).mockReturnValueOnce(firstRequest);
    const autosave = createEntryAutosave(write, 100);
    const first = autosave.schedule('chai');
    await vi.advanceTimersByTimeAsync(100);
    const second = autosave.schedule('chai on balcony');
    const third = autosave.schedule('');
    const flushed = autosave.flush();
    expect(write).toHaveBeenCalledExactlyOnceWith('chai');
    finish();
    await Promise.all([first, second, third, flushed]);
    expect(write.mock.calls).toEqual([['chai'], ['']]);
  });

  it('lets the newest edit save after an earlier request fails', async () => {
    const failure = new Error('offline');
    const write = vi.fn(async (text: string) => text).mockRejectedValueOnce(failure);
    const autosave = createEntryAutosave(write);
    const first = autosave.schedule('first');
    const rejected = expect(first).rejects.toBe(failure);
    const flushed = expect(autosave.flush()).rejects.toBe(failure);
    const second = autosave.schedule('second');
    await vi.advanceTimersByTimeAsync(400);
    await Promise.all([rejected, flushed]);
    await expect(second).resolves.toBe('second');
    expect(write.mock.calls).toEqual([['first'], ['second']]);
  });
});
