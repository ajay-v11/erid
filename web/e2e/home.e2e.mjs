// Home on a throwaway server. Set HOME_SCREENS to also capture both themes.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, startServer, totp } from './lib.mjs';

const bin = buildBinary();
const srv = await startServer(bin, Number(process.env.HOME_E2E_PORT ?? 18083));
const browser = await chromium.launch();
const out = process.env.HOME_SCREENS;
const phone = { width: 390, height: 844 };
const password = `test-pw-${randomBytes(12).toString('hex')}`;
const steps = [];
const step = (name) => { steps.push(name); console.log('·', name); };

try {
  if (out) await mkdir(out, { recursive: true });
  const context = await browser.newContext({ viewport: phone, reducedMotion: 'reduce' });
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

  async function api(path, data, method = 'GET') {
    const response = await page.request.fetch(`${srv.origin}/api/plans${path}`, {
      method, headers: { Origin: srv.origin }, data,
    });
    assert.ok(response.ok(), `${method} ${path}: ${response.status()} ${await response.text()}`);
    return response.json();
  }

  async function capture(board) {
    if (!out) return;
    await page.evaluate(() => { document.activeElement?.blur(); return document.fonts.ready; });
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: join(out, `${board}-${theme}.png`), animations: 'disabled' });
    }
  }

  async function visitAt(time, date = '2026-12-08') {
    await page.clock.setFixedTime(new Date(`${date}T${time}:00+05:30`));
    await page.goto(srv.origin);
  }

  const first = await api('/today');
  const today = first.day.day;
  await visitAt('12:40');
  const choose = page.getByRole('link', { name: 'Choose goals' });
  await choose.waitFor();
  assert.equal(await choose.getAttribute('href'), '/welcome/goals');
  await capture('HomeDay1');
  step('first-run Home links to the goal picker');

  const goal = (name, colour, icon) => api('/goals', { name, colour, icon }, 'POST');
  const dsa = await goal('DSA', 'dsa', 'graph');
  const fit = await goal('Fitness', 'fit', 'dumbbell');
  const life = await goal('Life', 'life', 'book');
  const dsaRoadmap = await api(`/goals/${dsa.id}/roadmap`, { text: 'Graphs\nDijkstra' }, 'PUT');
  const fitnessRoadmap = await api(`/goals/${fit.id}/roadmap`, { text: 'Push' }, 'PUT');
  const create = (data) => api('/tasks', { day: today, ...data }, 'POST');
  const bfs = await create({
    title: 'BFS & DFS, 3 problems', goal_id: dsa.id, roadmap_item_id: dsaRoadmap.roadmap[0].id,
    short_label: 'Graphs', time: '07:30', units: 3,
  });
  const topo = await create({ title: 'Revise topological sort', goal_id: dsa.id, time: '16:00', duration: 15 });
  const yesterday = new Date(Date.parse(today) - 86_400_000).toISOString().slice(0, 10);
  const push = await create({
    day: yesterday, title: 'Push day', goal_id: fit.id, roadmap_item_id: fitnessRoadmap.roadmap[0].id, time: '19:15',
    notes: 'Bench 3×8, overhead press, dips. Start lighter than before the break.',
  });
  await api(`/tasks/${push.id}/move`, { day: today }, 'PUT');
  await create({ title: 'Read 20 pages', goal_id: life.id, time: '21:30', units: 20 });
  await api(`/weeks/${first.week.week}`, {
    targets: [
      { title: 'Graph problems', goal_id: dsa.id, count: 22 },
      { title: 'Gym sessions', goal_id: fit.id, count: 3 },
      { title: 'Pages', goal_id: life.id, count: 80 },
    ],
  }, 'PUT');

  for (const [variant, time, board] of [
    ['dawn', '07:05', 'HomeDawn'],
    ['midday', '12:40', 'HomeMidday'],
    ['golden', '17:00', 'HomeGolden'],
    ['evening', '20:50', 'EveningHome'],
    ['night', '22:30', 'HomeNight'],
  ]) {
    await api(`/tasks/${bfs.id}/done`, { done: variant !== 'dawn' }, 'PUT');
    await visitAt(time);
    await page.locator(`.h-sky-${variant}`).waitFor();
    await page.getByRole('region', { name: variant === 'evening' ? 'Today so far' : "Today's tasks" }).waitFor();
    assert.equal(await page.locator('.h-sky :is(.h-far, .h-prop, .h-jet)').count(), 1);
    assert.equal(await page.locator('.h-arc-dot').count(), 4);
    if (variant === 'evening') {
      const start = page.getByRole('region', { name: 'Plan tomorrow' }).getByRole('link', { name: 'Start' });
      assert.equal(await start.getAttribute('href'), '/rituals/evening');
    }
    await capture(board);
    if (variant === 'midday' && out) {
      await page.evaluate(() => {
        const scroller = document.querySelector('.h-scroll');
        scroller?.scrollTo({ top: scroller.scrollHeight });
      });
      await page.getByRole('link', { name: "Today's page in the Journal" }).waitFor();
      for (const theme of ['dark', 'light']) {
        await page.emulateMedia({ colorScheme: theme });
        await page.screenshot({ path: join(out, `HomeMiddayPage-${theme}.png`), animations: 'disabled' });
      }
      await page.evaluate(() => document.querySelector('.h-scroll')?.scrollTo({ top: 0 }));
      await page.emulateMedia({ colorScheme: null });
    }
    if (variant === 'evening') {
      await page.getByRole('button', { name: 'Later' }).click();
      await page.getByText("Okay. I'll nudge you at 9:15p.").waitFor();
      await page.getByRole('button', { name: 'Undo' }).click();
      await page.getByRole('region', { name: 'Plan tomorrow' }).getByRole('link', { name: 'Start' }).waitFor();
    }
  }
  step('all five sky variants, one ambient plane each, and evening ritual entry with Later and Undo');

  const todayPage = page.getByRole('link', { name: "Today's page in the Journal" });
  assert.equal(await todayPage.getAttribute('href'), '/journal');
  await todayPage.getByText('Not written yet.').waitFor();
  step("Home offers today's journal page and says it is still blank");

  await page.setViewportSize({ width: 1440, height: 900 });
  await visitAt('12:40');
  await page.locator('.h-week').getByText('Graph problems').waitFor();
  await page.getByRole('link', { name: "Today's page in the Journal" }).waitFor();
  const plans = page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Plans' });
  assert.equal(await plans.getAttribute('href'), '/plans');
  assert.equal(await page.getByText('Chat with Rocky').count(), 0);
  await capture('DesktopHome');
  if (out) {
    await page.evaluate(() => window.scrollTo({ top: document.body.scrollHeight }));
    for (const theme of ['dark', 'light']) {
      await page.emulateMedia({ colorScheme: theme });
      await page.screenshot({ path: join(out, `DesktopHomePage-${theme}.png`), animations: 'disabled' });
    }
    await page.evaluate(() => window.scrollTo({ top: 0 }));
    await page.emulateMedia({ colorScheme: null });
  }
  await page.setViewportSize({ width: 1024, height: 768 });
  await page.locator('.h-desk .h-week').waitFor();
  await page.setViewportSize({ width: 1023, height: 768 });
  await page.locator('.h-screen .j-nav').waitFor();
  step('desktop week panel and Plans link');

  await page.setViewportSize(phone);
  await visitAt('12:40', today);
  await page.getByRole('link', { name: /Push day/ }).last().click();
  await page.waitForURL(`**/task/${push.id}`);
  const task = page.getByRole('dialog', { name: 'Task: Push day' });
  await task.getByText('Moved from yesterday').waitFor();
  await capture('TaskSheet');
  await task.getByRole('button', { name: 'Done', exact: true }).click();
  await task.getByRole('button', { name: 'Done. Nicely done' }).waitFor();
  assert.equal(await page.locator('.h-flights:popover-open').count(), 0);
  await task.getByRole('button', { name: 'Done. Nicely done' }).click();
  await task.getByRole('button', { name: 'Skip this week' }).click();
  await task.getByText('It stays on this day, marked skipped. Tap to undo').waitFor();
  await task.getByRole('button', { name: /^Skipped for this week/ }).click();
  await task.getByRole('textbox', { name: 'Notes' }).fill('Keep the first set light.');
  await page.keyboard.press('Escape');
  await page.waitForURL(`${srv.origin}/`);
  assert.equal((await api(`/tasks/${push.id}`)).notes, 'Keep the first set light.');
  await page.goto(`${srv.origin}/task/${push.id}`);
  await task.getByRole('button', { name: 'Tomorrow', exact: true }).click();
  await task.getByText('Tap again to confirm.').waitFor();
  await task.getByRole('button', { name: 'Tomorrow', exact: true }).click();
  await task.getByText('Moved to Tomorrow. Nothing else changes.').waitFor();
  assert.equal((await api(`/tasks/${push.id}`)).skipped, false);
  assert.notEqual((await api(`/tasks/${push.id}`)).day, today);
  await task.getByRole('button', { name: 'Close' }).click();
  step('task sheet: done/undo, skip/undo, notes on close, history and confirmed move');

  await page.getByRole('button', { name: 'Add a task' }).click();
  const quick = page.getByRole('dialog', { name: 'Quick add' });
  await quick.getByRole('textbox', { name: 'Quick add a task' }).fill('dijkstra tomorrow morning, 2 problems');
  await quick.getByText('Understood as').waitFor();
  await quick.getByRole('button', { name: /Goal: DSA › Dijkstra/ }).waitFor();
  await capture('QuickAdd');
  await quick.getByRole('button', { name: /Time: 7:30a/ }).click();
  await quick.getByRole('button', { name: /Time: 9:00a/ }).waitFor();
  await quick.getByRole('button', { name: 'Add to Tomorrow' }).click();
  await quick.waitFor({ state: 'detached' });
  const added = (await api('/today')).tomorrow.tasks.find((row) => row.title === 'Dijkstra, 2 problems');
  assert.equal(added.time, '09:00');
  assert.equal(added.units, 2);
  assert.equal(added.roadmap_item_id, dsaRoadmap.roadmap[1].id);
  step('Quick Add previews, adjusts and persists the parsed task');

  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await page.getByRole('button', { name: 'Mark done: Revise topological sort' }).click();
  await page.locator('.h-flights:popover-open .h-tf').waitFor();
  assert.equal(await page.locator('.h-flights:popover-open .h-tf').count(), 1);
  if (out) {
    await page.waitForFunction(() => {
      const flight = document.querySelector('.h-tf');
      const duration = flight?.getAnimations()[0]?.currentTime;
      return typeof duration === 'number' && duration >= 700;
    });
    await page.screenshot({ path: join(out, 'MotionTaskDone.png') });
  }
  await page.locator('.h-flights:popover-open').waitFor({ state: 'detached' });
  assert.ok((await api(`/tasks/${topo.id}`)).done_at);
  step('task completion launches a single folding plane and removes it afterward');

  await page.goto(`${srv.origin}/journal`);
  await page.getByRole('link', { name: 'Write', exact: true }).waitFor();
  assert.equal(await page.getByRole('navigation', { name: 'Main' }).getByRole('link', { name: 'Plans' }).getAttribute('href'), '/plans');
  assert.deepEqual(errors, []);
  step('Journal Today is reachable at /journal with mobile Plans navigation');

  const entry = await page.request.fetch(`${srv.origin}/api/journal/days/${today}/entry`, {
    method: 'PUT', headers: { Origin: srv.origin }, data: { text: 'A quiet morning. Three graph problems, then a walk.' },
  });
  assert.ok(entry.ok(), `PUT journal entry: ${entry.status()}`);
  await visitAt('22:30', today);
  await page.getByRole('link', { name: "Today's page in the Journal" }).getByText('9 words so far.').waitFor();
  step("Home's journal card turns honest once the page is written");
  console.log(`${steps.length} Home checks passed.`);
} catch (error) {
  console.error(`Home failed after ${steps.length} checks:`, error);
  console.error(srv.log());
  process.exitCode = 1;
} finally {
  await browser.close();
  srv.stop();
}
