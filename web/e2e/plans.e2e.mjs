// End to end: first goals, the Plans overview, a DSA roadmap (paste, tick,
// queue for tomorrow), a Fitness split, and a new goal. Run: pnpm e2e.
// (ERID_BIN=… to reuse a built binary.)

import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, startServer, totp, totpStep } from './lib.mjs';

// Generated per run so no credential-like literal sits in the repo.
const PASSWORD = `test-pw-${(await import('node:crypto')).randomBytes(12).toString('hex')}`;
const port = Number(process.env.E2E_PORT ?? 18094);
const bin = buildBinary();
const srv = await startServer(bin, port);
const browser = await chromium.launch();
let ok = false;
const steps = [];
const step = (s) => {
  steps.push(s);
  console.log('·', s);
};

try {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => console.error('page error:', e.message));
  const { cdp, authenticatorId } = await addVirtualAuthenticator(context, page);

  // Pair and set up (the same path as signin.e2e.mjs).
  await page.goto(srv.origin + '/');
  const codeEl = page.getByTestId('pairing-code');
  await codeEl.filter({ hasText: /[0-9A-Z]{3}-[0-9A-Z]{3}/ }).waitFor();
  srv.cli(['add-device', codeFrom(await codeEl.innerText())], 'y\n');
  await page.waitForURL('**/setup', { timeout: 15_000 });
  await page.locator('#setupcode').fill(codeFrom(srv.cli(['setup'])));
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByText('1 of 3').waitFor();
  await page.getByRole('button', { name: 'Create passkey' }).click();
  await page.getByText('2 of 3').waitFor();
  await page.locator('#npw').fill(PASSWORD);
  await page.locator('#rpw').fill(PASSWORD);
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByText('3 of 3').waitFor();
  await page.waitForFunction(() => document.querySelector('[data-testid=totp-secret]')?.getAttribute('data-secret'));
  const secret = await page.getByTestId('totp-secret').getAttribute('data-secret');
  await page.getByLabel('Digit 1').fill(totp(secret, totpStep()));
  await page.getByRole('button', { name: 'Finish' }).click();
  await page.getByText("You're").waitFor();
  await page.getByRole('button', { name: 'Open Erid' }).click();
  await page.waitForURL(srv.origin + '/');
  step('paired and set up');

  // 1. No goals: Plans sends the owner to FirstGoals.
  await page.goto(srv.origin + '/plans');
  await page.waitForURL('**/welcome/goals');
  await page.getByRole('heading', { name: 'What are you working on?' }).waitFor();
  const continueButton = page.getByRole('button', { name: 'Continue' });
  assert.equal(await continueButton.isDisabled(), true);
  assert.equal(await page.getByText('0 / 3').isVisible(), true);
  await page.getByRole('checkbox', { name: /DSA prep/ }).click();
  await page.getByRole('checkbox', { name: /Fitness/ }).click();
  await page.getByText('2 / 3').waitFor();
  assert.equal(await continueButton.isDisabled(), false);
  await continueButton.click();
  // FirstGoals hands the chosen length to the phase screen.
  await page.waitForURL(/\/rituals\/phase\/new\?weeks=8$/, { timeout: 10_000 });
  await page.getByRole('heading', { name: 'Shape a season' }).waitFor();
  assert.equal(await page.getByRole('button', { name: '8 weeks' }).getAttribute('aria-pressed'), 'true');
  step('FirstGoals created two goals and moved on with eight weeks');

  // 2. The Plans overview lists the goals and offers a phase and a month.
  await page.goto(srv.origin + '/plans');
  await page.getByRole('heading', { name: 'Your plans' }).waitFor();
  await page.getByRole('link', { name: /DSA prep/ }).waitFor();
  await page.getByRole('link', { name: /Fitness/ }).waitFor();
  await page.getByText('Start a phase').waitFor();
  await page.getByText('Your goals').waitFor();
  step('Plans shows the goals, and ways to start a phase and set the month');

  // 3. The DSA goal: no roadmap yet, so add one by pasting a list.
  await page.getByRole('link', { name: /DSA prep/ }).click();
  await page.waitForURL(/\/plans\/goals\/\d+$/);
  await page.getByText('No roadmap yet. Paste a list, one item per line.').waitFor();
  await page.getByRole('link', { name: 'Add a roadmap' }).click();
  await page.waitForURL(/\/roadmap$/);
  await page.getByRole('heading', { name: /DSA prep roadmap/ }).waitFor();
  await page.getByLabel('List to import').fill('Graphs\nBFS\nDijkstra\nAdvanced Graphs\nNetwork Delay Time');
  await page.getByText('Found 3 problems in 2 sections. 2 start Graphs, 1 starts Advanced Graphs.').waitFor();
  await page.getByRole('button', { name: 'Import 3 problems' }).click();
  await page.getByRole('button', { name: 'Imported. Check Graphs' }).waitFor();
  // Topics move down as well as up, by honest buttons.
  const topics = page.locator('ul.p-ed-topics > li > .p-ed-title');
  assert.equal(await topics.first().innerText(), 'BFS');
  await page.getByRole('button', { name: 'Move BFS down' }).click();
  assert.equal(await topics.first().innerText(), 'Dijkstra');
  await page.getByRole('button', { name: 'Move BFS up' }).click();
  assert.equal(await topics.first().innerText(), 'BFS');
  await page.getByRole('button', { name: 'Save' }).click();
  await page.waitForURL(/\/plans\/goals\/\d+$/);
  await page.getByText('Graphs').first().waitFor();
  await page.getByText('0 / 2 topics · 0%').waitFor();
  step('pasted a list into the roadmap and saved it');

  // 4. Queue the next topic for tomorrow, then undo.
  await page.getByRole('button', { name: 'Add BFS to tomorrow' }).click();
  await page.getByText("On tomorrow's plan").waitFor();
  await page.getByText('Undo').click();
  await page.getByRole('button', { name: 'Add BFS to tomorrow' }).waitFor();
  step('queued a roadmap topic for tomorrow and undid it');

  // 5. Tick both topics; the section closes on its last open topic.
  await page.getByRole('checkbox', { name: 'Mark BFS done' }).click();
  await page.getByRole('checkbox', { name: 'Mark BFS done' }).waitFor({ state: 'detached' });
  await page.getByRole('checkbox', { name: 'Mark Dijkstra done' }).click();
  await page.getByText('1 section done').waitFor();
  await page.getByRole('button', { name: 'Add Network Delay Time to tomorrow' }).waitFor();
  step('ticked the last topic and the section closed, with the next one queued');

  // 6. Fitness: a sessions goal with a split, not a roadmap.
  await page.goto(srv.origin + '/plans');
  await page.getByRole('link', { name: /Fitness/ }).click();
  await page.waitForURL(/\/plans\/goals\/\d+$/);
  await page.getByText('No split yet. One session per line, like Push, Pull, Legs.').waitFor();
  await page.getByRole('link', { name: 'Add your split' }).click();
  await page.waitForURL(/\/roadmap$/);
  await page.getByRole('heading', { name: /Fitness split/ }).waitFor();
  assert.equal(await page.getByRole('button', { name: 'Add section' }).count(), 0);
  await page.getByLabel('List to import').fill('Push\nPull\nLegs');
  await page.getByText('Found 3 sessions.').waitFor();
  await page.getByRole('button', { name: 'Import 3 sessions' }).click();
  await page.getByRole('button', { name: 'Save' }).click();
  await page.waitForURL(/\/plans\/goals\/\d+$/);
  await page.getByText('Your split').waitFor();
  await page.getByText('Push', { exact: true }).waitFor();
  await page.getByText('Next', { exact: true }).waitFor();
  await page.getByText('No sessions in the last eight weeks.').waitFor();
  step('the Fitness goal uses a split and shows the next session');

  // 7. A new goal from Plans: name, colour, icon, then its detail screen.
  await page.goto(srv.origin + '/plans');
  await page.getByRole('link', { name: 'New goal' }).click();
  await page.waitForURL('**/plans/goals/new');
  await page.getByLabel('Name').fill('Reading');
  await page.getByRole('radio', { name: 'Blue' }).click();
  await page.getByRole('radio', { name: 'Book' }).click();
  await page.getByRole('button', { name: 'Create goal' }).click();
  await page.waitForURL(/\/plans\/goals\/\d+$/);
  await page.getByText('Reading', { exact: true }).waitFor();
  step('created a third goal from the new-goal screen');

  // 8. The DSA goal still has its roadmap after a reload.
  await page.goto(srv.origin + '/plans');
  await page.getByRole('link', { name: /DSA prep/ }).click();
  await page.getByText('1 section done').waitFor();
  await page.getByText('Advanced Graphs').first().waitFor();
  step('the saved roadmap survived a reload');

  // 9. FirstGoals is still reachable directly, and a retry does not duplicate goals.
  await page.goto(srv.origin + '/welcome/goals');
  await page.getByRole('heading', { name: 'What are you working on?' }).waitFor();
  await page.getByRole('checkbox', { name: /DSA prep/ }).click();
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.waitForURL(/\/rituals\/phase\/new\?weeks=8$/);
  await page.goto(srv.origin + '/plans');
  assert.equal(await page.getByRole('link', { name: /DSA prep/ }).count(), 1);
  step('FirstGoals opens directly and a second run skips the goal that already exists');

  await cdp.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId });
  ok = true;
} catch (e) {
  console.error('FAILED:', e);
  console.error(srv.log().split('\n').slice(-20).join('\n'));
} finally {
  await browser.close();
  srv.stop();
}
console.log(ok ? `plans e2e passed (${steps.length} checks)` : 'plans e2e failed');
process.exit(ok ? 0 : 1);
