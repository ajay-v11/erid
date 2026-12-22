// A fake OpenAI-compatible model for the Rocky e2e and screenshots: GET
// /models and a streaming POST /chat/completions on loopback. Erid allows
// plain HTTP for loopback providers only, so no server change is needed.
// The reply depends on the last user message:
//   contains "slow"  → a long reply, one word every 150 ms (for Stop)
//   otherwise        → "Logged it. <echo>" in a few quick chunks (without
//                      the server's bracketed note about card taps)
// A test can queue tool calls in `script`: the next user message gets
// { tool, args } as a tool call, and the call after the tool result gets
// `reply` as text.

import { createServer } from 'node:http';

export async function startFakeModel(port) {
  const requests = [];
  const script = [];
  let after = null;
  const server = createServer(async (req, res) => {
    let body = '';
    for await (const chunk of req) body += chunk;
    if (req.method === 'GET' && req.url.endsWith('/models')) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ data: [{ id: 'fake-chat' }] }));
      return;
    }
    if (req.method !== 'POST' || !req.url.endsWith('/chat/completions')) {
      res.writeHead(404).end();
      return;
    }
    const input = JSON.parse(body || '{}');
    requests.push(input);
    const last = [...(input.messages ?? [])].reverse().find((m) => m.role === 'user');
    const said = typeof last?.content === 'string' ? last.content
      : (last?.content ?? []).map((p) => p.text ?? '').join(' ');
    if (!input.stream) {
      res.writeHead(200, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ choices: [{ message: { role: 'assistant', content: 'OK' } }], usage: { prompt_tokens: 10, completion_tokens: 1, total_tokens: 11 } }));
      return;
    }
    const lastRole = input.messages?.at(-1)?.role;
    const send = (chunks) => {
      res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' });
      for (const c of chunks) res.write(`data: ${JSON.stringify(c)}\n\n`);
      res.write(`data: ${JSON.stringify({ choices: [], usage: { prompt_tokens: 2400, completion_tokens: 40, total_tokens: 2440 } })}\n\n`);
      res.write('data: [DONE]\n\n');
      res.end();
    };
    if (lastRole === 'user' && script.length) {
      const next = script.shift();
      after = next.reply ?? 'Done.';
      send([
        { choices: [{ delta: { role: 'assistant', tool_calls: [{ index: 0, id: `call_${requests.length}`, type: 'function', function: { name: next.tool, arguments: JSON.stringify(next.args) } }] } }] },
        { choices: [{ delta: {}, finish_reason: 'tool_calls' }] },
      ]);
      return;
    }
    if (lastRole === 'tool' && after !== null) {
      const text = after;
      after = null;
      send([{ choices: [{ delta: { content: text } }] }, { choices: [{ delta: {}, finish_reason: 'stop' }] }]);
      return;
    }
    const slow = /slow/i.test(said);
    const words = slow
      ? Array.from({ length: 80 }, (_, i) => `word${i + 1} `)
      : ['Logged ', 'it. ', 'You said: ', said.replace(/^\[[^\n]*\]\s*/, '').slice(0, 80)];
    res.writeHead(200, { 'Content-Type': 'text/event-stream', 'Cache-Control': 'no-store' });
    let closed = false;
    req.on('close', () => { closed = true; });
    res.on('close', () => { closed = true; });
    for (const w of words) {
      if (closed) return;
      res.write(`data: ${JSON.stringify({ choices: [{ delta: { content: w } }] })}\n\n`);
      await new Promise((r) => setTimeout(r, slow ? 150 : 40));
    }
    res.write(`data: ${JSON.stringify({ choices: [], usage: { prompt_tokens: 1200, completion_tokens: 40, total_tokens: 1240 } })}\n\n`);
    res.write('data: [DONE]\n\n');
    res.end();
  });
  await new Promise((r) => server.listen(port, '127.0.0.1', r));
  return {
    url: `http://127.0.0.1:${port}/v1`,
    requests,
    script,
    stop: () => new Promise((r) => { server.closeAllConnections?.(); server.close(r); }),
  };
}
