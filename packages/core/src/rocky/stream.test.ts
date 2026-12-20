import { expect, it } from 'vitest';
import { createApi } from '../api/client';
import { followRocky, IncompleteStream, type RockyEvent } from './stream';

const baseUrl = 'https://erid.test';
async function collect(events: AsyncIterable<RockyEvent>) {
  const out = [];
  for await (const event of events) out.push(event);
  return out;
}

it('handles split UTF-8, comments and CRLF; a cut before done throws, then resumes without repeating the POST', async () => {
  const requests: string[] = [];
  const { rocky } = createApi({ baseUrl, fetch: async (input) => {
    const request = input as Request;
    requests.push(`${request.method} ${request.url}`);
    const send = request.method === 'POST';
    if (send) expect(await request.json()).toEqual({ text: 'Hi' });
    const data = send ? { seq: 4, type: 'delta', text: '₹5\n🌱' } : { seq: 5, type: 'done' };
    const frame = `: connected\r\n\r\nid: ${data.seq}\r\ndata: ${JSON.stringify({ ...data, chat_id: 1, turn: 1 })}\r\n\r\n`;
    return new Response(new ReadableStream({
      start(stream) {
        for (const byte of new TextEncoder().encode(frame)) stream.enqueue(Uint8Array.of(byte));
        stream.close();
      },
    }), { headers: { 'Content-Type': 'text/event-stream' } });
  } });
  const got: RockyEvent[] = [];
  const cut = await (async () => { for await (const e of rocky.send(1, 'Hi')) got.push(e); })().catch((e) => e);
  expect(got).toMatchObject([{ seq: 4, text: '₹5\n🌱' }]);
  expect(cut).toBeInstanceOf(IncompleteStream);
  expect(cut.lastSeq).toBe(4);
  expect(await collect(rocky.live(1, 4))).toMatchObject([{ seq: 5, type: 'done' }]);
  expect(requests).toEqual([
    `POST ${baseUrl}/api/rocky/chats/1/messages`,
    `GET ${baseUrl}/api/rocky/chats/1/live?after=4`,
  ]);
});

it('reports stream errors without treating them as model text', async () => {
  const { rocky } = createApi({ baseUrl, fetch: async () =>
    Response.json({ error: 'conflict', message: 'Busy' }, { status: 409 }) });
  await expect(collect(rocky.send(1, 'Hi'))).rejects.toMatchObject({ status: 409, code: 'conflict' });
});

const sse = (events: object[]) => {
  const body = ': connected\n\n' + events.map((e: any) => `id: ${e.seq}\ndata: ${JSON.stringify(e)}\n\n`).join('');
  return new Response(body, { headers: { 'Content-Type': 'text/event-stream' } });
};
const ev = (seq: number, type: string, extra: object = {}) => ({ seq, epoch: 'b1', chat_id: 1, turn: 1, type, ...extra });

it('resumes a stream cut before done from the last seq, without repeating the POST', async () => {
  const requests: string[] = [];
  let lives = 0;
  const { rocky } = createApi({ baseUrl, fetch: async (input) => {
    const request = input as Request;
    requests.push(`${request.method} ${new URL(request.url).pathname}${new URL(request.url).search}`);
    if (request.method === 'POST') return sse([ev(1, 'start'), ev(2, 'delta', { text: 'Hel' })]);
    lives++;
    if (lives === 1) return sse([]); // cut again before anything arrived
    return sse([ev(3, 'delta', { text: 'lo' }), ev(4, 'done')]);
  } });
  const seen: RockyEvent[] = [];
  let reloads = 0;
  await followRocky({
    open: () => rocky.send(1, 'Hi'),
    resume: (after, epoch) => rocky.live(1, after, undefined, epoch),
    reload: async () => { reloads++; return { running: true }; },
    onEvent: (e) => seen.push(e),
    delay: () => 0,
  });
  expect(seen.map((e) => e.seq)).toEqual([1, 2, 3, 4]);
  expect(requests).toEqual([
    'POST /api/rocky/chats/1/messages',
    'GET /api/rocky/chats/1/live?after=2&epoch=b1',
    'GET /api/rocky/chats/1/live?after=2&epoch=b1',
  ]);
  expect(reloads).toBe(1);
});

it('gives up after bounded retries and surfaces the error', async () => {
  let calls = 0;
  const { rocky } = createApi({ baseUrl, fetch: async (input) => {
    calls++;
    return sse((input as Request).method === 'POST' ? [ev(1, 'start')] : []);
  } });
  const err = await followRocky({
    open: () => rocky.send(1, 'Hi'),
    resume: (after, epoch) => rocky.live(1, after, undefined, epoch),
    reload: async () => ({ running: true }),
    onEvent: () => {},
    retries: 2,
    delay: () => 0,
  }).catch((e) => e);
  expect(err).toBeInstanceOf(IncompleteStream);
  expect(calls).toBe(3); // the POST, then two resumes

});

it('reloads instead of following when the server restarted', async () => {
  const { rocky } = createApi({ baseUrl, fetch: async () => sse([{ ...ev(1, 'start'), epoch: 'b2', turn: 1 }]) });
  let reloads = 0;
  const seen: RockyEvent[] = [];
  await followRocky({
    open: () => rocky.live(1, 40, undefined, 'b1'),
    follow: true, after: 40, epoch: 'b1',
    resume: (after, epoch) => rocky.live(1, after, undefined, epoch),
    reload: async () => { reloads++; return { running: false }; },
    onEvent: (e) => seen.push(e),
    delay: () => 0,
  });
  expect(reloads).toBe(1);
  expect(seen).toEqual([]);
});

it('treats an empty follow of an idle chat as finished after a reload', async () => {
  let reloads = 0;
  const { rocky } = createApi({ baseUrl, fetch: async () => sse([]) });
  await followRocky({
    open: () => rocky.live(1, 0), follow: true,
    resume: (after, epoch) => rocky.live(1, after, undefined, epoch),
    reload: async () => { reloads++; return { running: false }; },
    onEvent: () => {},
    delay: () => 0,
  });
  expect(reloads).toBe(1);
});
