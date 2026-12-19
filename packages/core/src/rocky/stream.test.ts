import { expect, it } from 'vitest';
import { createApi } from '../api/client';
import type { RockyEvent } from './stream';

const baseUrl = 'https://erid.test';
async function collect(events: AsyncIterable<RockyEvent>) {
  const out = [];
  for await (const event of events) out.push(event);
  return out;
}

it('handles split UTF-8, comments and CRLF, then resumes without repeating the POST', async () => {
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
  expect(await collect(rocky.send(1, 'Hi'))).toMatchObject([{ seq: 4, text: '₹5\n🌱' }]);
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
