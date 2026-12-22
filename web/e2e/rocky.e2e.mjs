// Rocky chat on a throwaway server with a fake model (fake-model.mjs):
// Rocky off before a model exists, then send, see the streamed reply and
// its cost, stop a long reply (partial text kept), a log and its Undo,
// proposal cards in every state, the mode switch, the context, rename,
// trash and restore, the over-budget bar and the desktop chat page. ROCKY_SCREENS=<dir> also
// captures dark and light screenshots.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, startServer, totp } from './lib.mjs';
import { startFakeModel } from './fake-model.mjs';

const bin = buildBinary();
const fake = await startFakeModel(Number(process.env.ROCKY_FAKE_PORT ?? 18095));
const srv = await startServer(bin, Number(process.env.ROCKY_E2E_PORT ?? 18086), { models: true });
const browser = await chromium.launch();
const out = process.env.ROCKY_SCREENS;
const password = `test-pw-${randomBytes(12).toString('hex')}`;
const step = (name) => console.log('·', name);

try {
  if (out) await mkdir(out, { recursive: true });
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, reducedMotion: 'reduce' });
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.message));
  await addVirtualAuthenticator(context, page);

  await page.goto(srv.origin);
  const pair = page.getByTestId('pairing-code');
  await pair.filter({ hasText: /[0-9A-Z]{3}-[0-9A-Z]{3}/ }).waitFor();
  srv.cli(['add-device', codeFrom(await pair.innerText())], 'y\n');
  await page.waitForURL('**/setup');
  await page.locator('#setupcode').fill(codeFrom(srv.cli(['setup'])));
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByRole('button', { name: 'Create passkey' }).click();
  await page.locator('#npw').fill(password);
  await page.locator('#rpw').fill(password);
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.waitForFunction(() => document.querySelector('[data-testid=totp-secret]')?.getAttribute('data-secret'));
  const secret = await page.getByTestId('totp-secret').getAttribute('data-secret');
  await page.getByLabel('Digit 1').fill(totp(secret));
  await page.getByRole('button', { name: 'Finish' }).click();
  await page.getByRole('button', { name: 'Open Erid' }).click();
  await page.waitForURL(`${srv.origin}/`);

  async function capture(name) {
    if (!out) return;
    await page.evaluate(() => { document.activeElement?.blur(); return document.fonts.ready; });
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme, reducedMotion: 'reduce' });
      await page.waitForTimeout(200);
      await page.screenshot({ path: join(out, `${name}-${theme}.png`), animations: 'disabled' });
    }
  }

  // Rocky off: no model yet. The tab stays and says so.
  await page.getByRole('link', { name: 'Rocky' }).click();
  await page.getByRole('heading', { name: 'Rocky is off' }).waitFor();
  await page.getByText('Plans, rituals and your journal all work without Rocky.').waitFor();
  await capture('RockyOff');
  step('Rocky off without a model');

  // A fake provider over loopback HTTP, a model, and the main default.
  srv.models(['add-provider', 'fake', 'openai', fake.url], `fake-key-${randomBytes(8).toString('hex')}\n`);
  srv.models(['add-model', 'fake', 'fake-chat', '--name', 'Fake Chat', '--context', '12000', '--currency', 'INR', '--input', '14', '--output', '55']);
  srv.models(['set-default', 'main', 'fake', 'fake-chat']);
  await page.reload();
  const box = page.getByLabel('Message Rocky');
  await box.waitFor();
  await page.waitForURL('**/rocky/new');
  await page.getByText('Goals · Fake Chat').waitFor();
  step('Rocky on: the tab opens a new chat');

  // Send: the reply streams in, then shows its cost.
  await box.fill('did push day and 2 graph problems');
  await page.getByRole('button', { name: 'Send message' }).click();
  await page.getByText('did push day and 2 graph problems', { exact: true }).waitFor();
  await page.getByText('Logged it. You said: did push day and 2 graph problems').waitFor();
  await page.waitForURL(/\/rocky\/\d+$/);
  await page.getByRole('button', { name: 'Send message' }).waitFor();
  await page.locator('.r-meta').filter({ hasText: '₹0.02' }).waitFor();
  assert.ok(fake.requests.length >= 1, 'the fake model was called');
  assert.equal(fake.requests.at(-1).stream, true);
  await capture('AgentChat');
  step('send and see the streamed reply with its cost');

  // Stop a long reply: partial text stays, marked stopped.
  await box.fill('tell me something slow');
  await box.press('Enter');
  await page.getByText(/word3 /).waitFor();
  await page.getByRole('button', { name: 'Stop the reply' }).click();
  await page.getByRole('button', { name: 'Send message' }).waitFor({ timeout: 10_000 });
  await page.locator('.r-meta').filter({ hasText: 'Stopped' }).waitFor();
  const kept = await page.locator('.r-rocky .r-text').last().innerText();
  assert.match(kept, /word3/);
  assert.doesNotMatch(kept, /word80/);
  await page.reload();
  await page.locator('.r-rocky .r-text').filter({ hasText: 'word3' }).waitFor();
  step('stop keeps the partial reply, also after a reload');

  // A task to log and move, made through the Plans API.
  const api = (method, path, body) => page.evaluate(async ([m, u, b]) => {
    const r = await fetch(u, { method: m, headers: { 'Content-Type': 'application/json' }, body: b ? JSON.stringify(b) : undefined });
    return { status: r.status, body: r.status === 204 ? null : await r.json() };
  }, [method, path, body]);
  const today = (await api('GET', '/api/plans/today')).body;
  const goal = (await api('POST', '/api/plans/goals', { name: 'Gym', colour: 'fit', icon: 'dumbbell' })).body;
  assert.ok(goal.id, 'goal created');
  const task = (await api('POST', '/api/plans/tasks', { day: today.day.day, title: 'Pull day', goal_id: goal.id })).body;
  assert.ok(task.id, 'task created');

  // A log: Rocky marks it done at once, with a Logged receipt and Undo.
  fake.script.push({ tool: 'plans_log_done', args: { task_ids: [task.id] }, reply: 'Logged pull day.' });
  await box.fill('did pull day');
  await box.press('Enter');
  const receipt = page.getByRole('region', { name: 'Logged' }).last();
  await receipt.getByText('Pull day, done').waitFor();
  await page.getByText('Logged pull day.').waitFor();
  assert.ok((await api('GET', `/api/plans/tasks/${task.id}`)).body.done_at, 'the log marked the task done');
  await receipt.getByRole('button', { name: 'Undo' }).click();
  await receipt.getByText('Undone').waitFor();
  assert.equal((await api('GET', `/api/plans/tasks/${task.id}`)).body.done_at, undefined, 'Undo reopened the task');
  step('a log receipt and its Undo');

  // A proposal: the card shows, Apply moves the task, and Planning has it.
  const tomorrow = today.tomorrow.day;
  fake.script.push({ tool: 'plans_propose_reschedule', args: { moves: [{ task_id: task.id, day: tomorrow }] }, reply: 'Here is an idea.' });
  await box.fill('move pull day to tomorrow');
  await box.press('Enter');
  const proposal = page.getByRole('region', { name: 'a small idea' }).last();
  await proposal.getByText('Pull day to').waitFor();
  await page.getByText('Here is an idea.').waitFor();
  await capture('ChatCards');
  // Planning's views refetch once the change is applied.
  const refetched = page.waitForResponse((r) => r.url().endsWith('/api/plans/today') && r.request().method() === 'GET');
  await proposal.getByRole('button', { name: 'Apply', exact: true }).click();
  await proposal.getByText(/^Applied\. Pull day is on /).waitFor();
  await refetched;
  await capture('ChatCardsApplied');
  assert.equal((await api('GET', `/api/plans/tasks/${task.id}`)).body.day, tomorrow, 'Apply moved the task');
  const day = (await api('GET', `/api/plans/days/${tomorrow}`)).body;
  assert.ok(day.tasks.some((t) => t.id === task.id), 'Planning has the task on its new day');
  step('a proposal card: Apply moves the task, Planning refreshes');

  const dayOf = async () => (await api('GET', `/api/plans/tasks/${task.id}`)).body.day;
  await proposal.getByRole('button', { name: 'Undo' }).click();
  await proposal.getByText(/^Undone\. Pull day is back on /).waitFor();
  assert.equal(await dayOf(), today.day.day, 'Undo moved it back');
  await proposal.getByRole('button', { name: 'Apply again' }).click();
  await proposal.getByText(/^Applied\. Pull day is on /).waitFor();
  assert.equal(await dayOf(), tomorrow, 'Apply again moved it');
  step('Undo and Apply again');

  // Stale: the task moved elsewhere, so Apply is a 409 with the updated card.
  const later = (n) => new Date(Date.parse(`${today.day.day}T00:00:00Z`) + n * 86_400_000).toISOString().slice(0, 10);
  fake.script.push({ tool: 'plans_propose_reschedule', args: { moves: [{ task_id: task.id, day: later(2) }] }, reply: 'One more idea.' });
  await box.fill('push it one more day');
  await box.press('Enter');
  await page.getByText('One more idea.').waitFor();
  const idea = page.getByRole('region', { name: 'a small idea' }).last();
  assert.equal((await api('PUT', `/api/plans/tasks/${task.id}/move`, { day: later(3) })).status, 200);
  await idea.getByRole('button', { name: 'Apply', exact: true }).click();
  await idea.getByText(/^Things changed since\./).waitFor();
  assert.equal(await dayOf(), later(3), 'a stale card changes nothing');
  await capture('ChatCardsStale');
  await idea.getByRole('button', { name: 'Check again' }).click();
  await idea.getByRole('button', { name: 'Tweak' }).waitFor();
  step('a stale card and Check again');

  // Failed: the server never answers. Nothing changed; Try again is offered.
  await page.route('**/api/rocky/proposals/*/apply', (r) => r.abort());
  await idea.getByRole('button', { name: 'Apply', exact: true }).click();
  await idea.getByText("Couldn't apply. The server didn't answer. Nothing changed.").waitFor();
  await capture('ChatCardsFailed');
  await page.unroute('**/api/rocky/proposals/*/apply');
  await idea.getByRole('button', { name: 'Not now' }).click();
  step('a failed Apply says so');

  // Tweak: pick another day, checked first, then applied.
  await idea.getByRole('button', { name: 'Tweak' }).click();
  const picked = await idea.locator('.rc-options button[aria-pressed=false]').first();
  await capture('ChatCardsTweak');
  await picked.click();
  const previewed = page.waitForResponse((r) => /proposals\/\d+\/preview$/.test(r.url()));
  await idea.getByRole('button', { name: 'Apply changes' }).click();
  assert.equal((await previewed).status(), 200);
  await idea.getByText(/^Applied\. Pull day is on /).waitFor();
  assert.notEqual(await dayOf(), later(2), 'the tweaked day was applied, not the first one');
  assert.notEqual(await dayOf(), later(3), 'the task moved');
  await capture('ChatCardsTweaked');

  // Dismiss is "Leave it" on a stale card; Show brings the idea back.
  fake.script.push({ tool: 'plans_propose_reschedule', args: { moves: [{ task_id: task.id, day: later(5) }] }, reply: 'Last idea.' });
  await box.fill('any other day?');
  await box.press('Enter');
  await page.getByText('Last idea.').waitFor();
  assert.equal((await api('PUT', `/api/plans/tasks/${task.id}/move`, { day: later(4) })).status, 200);
  await idea.getByRole('button', { name: 'Apply', exact: true }).click();
  await idea.getByRole('button', { name: 'Leave it' }).click();
  await page.getByRole('region', { name: 'Dismissed idea' }).getByRole('button', { name: 'Show' }).click();
  await idea.getByRole('button', { name: 'Apply', exact: true }).waitFor();
  step('Tweak, and dismissing a card');

  // Saying no in chat: Rocky closes the card, and nothing moves.
  const before = await dayOf();
  fake.script.push({ tool: 'close_proposal', args: {}, reply: 'Closed that one.' });
  await box.fill('no, leave it as it is');
  await box.press('Enter');
  await page.getByText('Closed that one.').waitFor();
  await page.getByRole('region', { name: 'Dismissed idea' }).last().waitFor();
  assert.equal(await dayOf(), before, 'closing a card changes no plans');
  await page.getByRole('region', { name: 'Dismissed idea' }).last().getByRole('button', { name: 'Show' }).click();
  await idea.getByRole('button', { name: 'Apply', exact: true }).waitFor();
  step('saying no in chat closes the card, and Show reopens it');

  // Mode: the settings sheet switches to General; Switch to Goals comes back.
  await page.getByRole('button', { name: 'Mode and model' }).click();
  await page.getByRole('dialog', { name: 'Mode and model' }).getByRole('button', { name: 'General' }).click();
  await page.getByText('General is just a chat.').waitFor();
  await capture('ChatSettings');
  await page.keyboard.press('Escape');
  await page.getByText('General · Fake Chat').waitFor();
  await box.fill('that needs Goals then');
  await box.press('Enter');
  await page.getByRole('button', { name: 'Switch to Goals' }).click();
  await page.getByText('Goals · Fake Chat').waitFor();
  await page.getByText(/^Now in Goals · /).waitFor();
  await page.getByRole('button', { name: 'Switch to Goals' }).waitFor({ state: 'detached' });
  step('the mode switch, both ways');

  // Context: the options sheet shows the last call against the limit.
  await page.getByRole('button', { name: 'Chat options' }).click();
  await page.getByRole('dialog', { name: 'Chat options' }).getByText(/of 8k$/).waitFor();
  await capture('ChatOptions');
  await page.keyboard.press('Escape');
  step('the context in ChatOptions');

  // The chat list.
  await page.getByRole('button', { name: 'Chats' }).click();
  await page.waitForURL('**/rocky/chats');
  await page.getByText('One chat. Rocky opens it.').waitFor();
  await page.locator('.r-chat-row').first().waitFor();
  await capture('ChatList');

  // Rename and trash from a long-press (right-click here), then restore.
  await page.locator('.r-chat-row').first().click({ button: 'right' });
  const actions = page.getByRole('dialog', { name: 'This chat' });
  await actions.getByLabel('Name').fill('Evening check-in');
  await actions.getByRole('button', { name: 'Save' }).click();
  await page.locator('.r-chat-row').filter({ hasText: 'Evening check-in' }).waitFor();
  await page.locator('.r-chat-row').first().click({ button: 'right' });
  await actions.getByRole('button', { name: /Move to trash/ }).click();
  await page.getByText('No chats yet. Start one and Rocky keeps it here.').waitFor();
  await page.getByRole('button', { name: /^Trash/ }).click();
  await page.waitForURL('**/rocky/trash');
  await page.getByText('Evening check-in').waitFor();
  await page.getByText(/30 days left|29 days left/).waitFor();
  await page.getByRole('button', { name: 'Delete forever' }).click();
  await page.getByText('Delete it for good?').waitFor();
  await capture('ChatTrash');
  await page.getByRole('button', { name: 'Keep it' }).click();
  await page.getByRole('button', { name: 'Restore' }).click();
  await page.getByText('Restored. It is back in Chats.').waitFor();
  await page.getByText('0 chats').waitFor();
  await page.getByRole('button', { name: 'Chats' }).click();
  await page.locator('.r-chat-row').filter({ hasText: 'Evening check-in' }).waitFor();
  await page.getByText('One chat. Rocky opens it.').waitFor();
  step('rename, trash and restore');

  await page.getByRole('button', { name: 'New chat' }).click();
  await page.waitForURL('**/rocky/new');
  // A new chat can start in General.
  await page.getByRole('button', { name: 'Mode and model' }).click();
  await page.getByRole('dialog', { name: 'Mode and model' }).getByRole('button', { name: 'General' }).click();
  await page.keyboard.press('Escape');
  await box.fill('hello there');
  await box.press('Enter');
  await page.getByText('Logged it. You said: hello there').waitFor();
  await page.waitForURL(/\/rocky\/\d+$/);
  await page.getByText('General · Fake Chat').waitFor();
  const second = Number(page.url().split('/').at(-1));
  assert.equal((await api('GET', `/api/rocky/chats/${second}`)).body.chat.mode, 'general');
  assert.equal((await api('DELETE', `/api/rocky/chats/${second}`)).status, 204);
  step('the chat list and New chat');

  // Over budget: a warm bar that stays, and nothing is blocked.
  srv.models(['set-budget', '0.01']);
  await page.goto(`${srv.origin}/rocky`);
  await page.getByText(/Over budget: ₹0\.\d\d of ₹0\.01 this month/).waitFor();
  await capture('BudgetOver');
  step('the over-budget bar');

  // Desktop: the full chat page and the Home panel.
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${srv.origin}/rocky`);
  await page.getByRole('complementary', { name: 'Chats' }).waitFor();
  await page.getByText('Logged it. You said: did push day and 2 graph problems').waitFor();
  await page.getByRole('region', { name: 'a small idea' }).last().getByRole('button', { name: 'Apply', exact: true }).waitFor();
  await capture('DesktopChat');
  await page.getByRole('link', { name: 'Trash' }).click();
  await page.getByRole('heading', { name: 'Trash' }).waitFor();
  await page.getByText('1 chat', { exact: true }).waitFor();
  await capture('DesktopTrash');
  await page.getByRole('button', { name: 'Empty trash' }).click();
  await page.getByText('Delete everything here for good?').waitFor();
  assert.equal((await api('GET', '/api/rocky/trash')).body.length, 1, 'Empty trash asks first');
  await page.getByRole('button', { name: 'Yes, delete all' }).click();
  await page.getByText('0 chats').waitFor();
  assert.deepEqual((await api('GET', '/api/rocky/trash')).body, []);
  await page.goto(srv.origin);
  await page.getByRole('region', { name: 'Chat with Rocky' }).waitFor();
  await capture('DesktopHome');
  step('the desktop chat page and the Home panel');

  assert.deepEqual(errors, []);
  console.log('rocky e2e: ok');
} catch (err) {
  if (out) await browser.contexts()[0]?.pages()[0]?.screenshot({ path: join(out, 'failure.png') }).catch(() => {});
  console.error(srv.log());
  throw err;
} finally {
  await browser.close();
  srv.stop();
  await fake.stop();
}
