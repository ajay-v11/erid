import type { Schemas } from '../api/client';

export type RockyEvent = Schemas['RockyEvent'];

/** The stream ended (or broke) before the turn's done event. Resume after lastSeq. */
export class IncompleteStream extends Error {
  readonly lastSeq: number;
  readonly epoch?: string;
  constructor(lastSeq: number, epoch?: string, cause?: unknown) {
    super('Rocky stream ended before the reply finished', { cause });
    this.name = 'IncompleteStream';
    this.lastSeq = lastSeq;
    this.epoch = epoch;
  }
}

const aborted = (err: unknown) => err instanceof Error && err.name === 'AbortError';

// Erid sends one JSON data line per event. Keep partial UTF-8 and partial
// frames between reads. Only advance the caller's cursor for complete frames.
// A turn's stream ends with done; ending (or breaking) sooner throws
// IncompleteStream (lastSeq 0 when nothing came, e.g. an idle chat).
export async function* readRockyEvents(response: Promise<ReadableStream<Uint8Array> | null>) {
  const reader = (await response)?.getReader();
  if (!reader) throw new Error('Missing Rocky stream');
  const decoder = new TextDecoder();
  let pending = '';
  let lastSeq = 0;
  let epoch: string | undefined;
  try {
    for (;;) {
      let chunk: ReadableStreamReadResult<Uint8Array>;
      try {
        chunk = await reader.read();
      } catch (err) {
        if (aborted(err)) throw err;
        throw new IncompleteStream(lastSeq, epoch, err);
      }
      if (chunk.done) throw new IncompleteStream(lastSeq, epoch);
      pending += decoder.decode(chunk.value, { stream: true });
      const frames = pending.split(/\r?\n\r?\n/);
      pending = frames.pop()!;
      for (const frame of frames) {
        const line = frame.split(/\r?\n/).find((s) => s.startsWith('data:'));
        if (!line) continue;
        const event: RockyEvent = JSON.parse(line.slice(5));
        lastSeq = event.seq;
        epoch = event.epoch;
        yield event;
        if (event.type === 'done') return;
      }
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

export type FollowOptions = {
  /** The first stream: the POST that sends a message, or a live follow. */
  open: () => AsyncIterable<RockyEvent>;
  /** Resume the latest turn after a seq. Must never repeat the POST. */
  resume: (after: number, epoch?: string) => AsyncIterable<RockyEvent>;
  onEvent: (event: RockyEvent) => void;
  /** open is a live follow, not a POST: an empty stream may mean idle. */
  follow?: boolean;
  /** The cursor open starts from, when following. */
  after?: number;
  epoch?: string;
  /** Reload the transcript; resolves whether a turn is still running. */
  reload: () => Promise<{ running: boolean }>;
  signal?: AbortSignal;
  retries?: number;
  delay?: (attempt: number) => number;
};

const backoff = (attempt: number) => Math.min(500 * 2 ** (attempt - 1), 8000);

function sleep(ms: number, signal?: AbortSignal) {
  return new Promise<void>((resolve, reject) => {
    if (signal?.aborted) return reject(signal.reason);
    const t = setTimeout(() => { signal?.removeEventListener('abort', stop); resolve(); }, ms);
    const stop = () => { clearTimeout(t); reject(signal!.reason); };
    signal?.addEventListener('abort', stop, { once: true });
  });
}

/**
 * Follows one turn to its done event. A cut stream resumes from the last
 * seq with backoff; after `retries` failed attempts in a row it throws. If
 * the server restarted (new epoch) or a newer turn shows up, the cursor
 * means nothing: reload the transcript and stop.
 */
export async function followRocky(o: FollowOptions): Promise<void> {
  const retries = o.retries ?? 5;
  const delay = o.delay ?? backoff;
  let after = o.after ?? 0;
  let epoch = o.epoch;
  let turn: number | undefined;
  let events = o.open();
  let resumed = o.follow ?? false;
  for (let attempt = 0; ;) {
    let progressed = false;
    try {
      for await (const event of events) {
        if ((epoch !== undefined && event.epoch !== epoch) || (turn !== undefined && event.turn !== turn)) {
          await o.reload();
          return;
        }
        epoch = event.epoch;
        turn = event.turn;
        after = event.seq;
        progressed = true;
        o.onEvent(event);
      }
      return;
    } catch (err) {
      const retryable = err instanceof IncompleteStream || (resumed && err instanceof TypeError);
      if (!retryable || o.signal?.aborted) throw err;
      if (progressed) attempt = 0;
      // Nothing to replay and nothing running: the turn ended where we
      // can't see it (restart, or a newer turn replaced its log).
      else if (resumed && !(await o.reload()).running) return;
      if (++attempt > retries) throw err;
      await sleep(delay(attempt), o.signal);
      events = o.resume(after, epoch);
      resumed = true;
    }
  }
}
