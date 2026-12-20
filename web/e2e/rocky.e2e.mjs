// Rocky chat on a throwaway server with a fake model (fake-model.mjs):
// Rocky off before a model exists, then send, see the streamed reply and
// its cost, stop a long reply (partial text kept), the chat list, the
// over-budget bar and the desktop chat page. ROCKY_SCREENS=<dir> also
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

  // The chat list.
  await page.getByRole('button', { name: 'Chats' }).click();
  await page.waitForURL('**/rocky/chats');
  await page.getByText('One chat. Rocky opens it.').waitFor();
  await page.locator('.r-chat-row').first().waitFor();
  await capture('ChatList');
  await page.getByRole('button', { name: 'New chat' }).click();
  await page.waitForURL('**/rocky/new');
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
  await capture('DesktopChat');
  await page.goto(srv.origin);
  await page.getByRole('region', { name: 'Chat with Rocky' }).waitFor();
  await capture('DesktopHome');
  step('the desktop chat page and the Home panel');

  assert.deepEqual(errors, []);
  console.log('rocky e2e: ok');
} catch (err) {
  console.error(srv.log());
  throw err;
} finally {
  await browser.close();
  srv.stop();
  await fake.stop();
}
