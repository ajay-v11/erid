import type { Schemas } from '../api/client';

export type RockyEvent = Schemas['RockyEvent'];

// Erid sends one JSON data line per event. Keep partial UTF-8 and partial
// frames between reads. Only advance the caller's cursor for complete frames.
export async function* readRockyEvents(response: Promise<ReadableStream<Uint8Array> | null>) {
  const reader = (await response)?.getReader();
  if (!reader) throw new Error('Missing Rocky stream');
  const decoder = new TextDecoder();
  let pending = '';
  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) {
        if (pending.trim()) throw new Error('Incomplete Rocky event');
        return;
      }
      pending += decoder.decode(value, { stream: true });
      const frames = pending.split(/\r?\n\r?\n/);
      pending = frames.pop()!;
      for (const frame of frames) {
        const line = frame.split(/\r?\n/).find((s) => s.startsWith('data:'));
        if (!line) continue;
        const event: RockyEvent = JSON.parse(line.slice(5));
        yield event;
        if (event.type === 'done') return;
      }
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}
