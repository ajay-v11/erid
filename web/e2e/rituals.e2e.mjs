// End to end: the evening ritual (review, mood, note, plan tomorrow), the
// week check-in, review and plan, the month review and set, and the phase
// end and create flows — all through the real API.
// Run: pnpm e2e  (ERID_BIN=… to reuse a built binary).

import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, startServer, totp, totpStep } from './lib.mjs';

// Generated per run so no credential-like literal sits in the repo.
const PASSWORD = `test-pw-${(await import('node:crypto')).randomBytes(12).toString('hex')}`;
const port = Number(process.env.E2E_PORT ?? 18082);
const bin = buildBinary();
const srv = await startServer(bin, port);
const browser = await chromium.launch();
let ok = false;
const steps = [];
const step = (s) => {
  steps.push(s);
  console.log('·', s);
};

function addDays(day, count) {
  const date = new Date(`${day}T12:00:00Z`);
  date.setUTCDate(date.getUTCDate() + count);
  return date.toISOString().slice(0, 10);
}

/** ISO week key (Monday start) for a civil date. */
function isoWeekKey(day) {
  const date = new Date(`${day}T12:00:00Z`);
  const weekday = (date.getUTCDay() + 6) % 7;
  const thursday = new Date(date);
  thursday.setUTCDate(date.getUTCDate() + 3 - weekday);
  const jan4 = new Date(Date.UTC(thursday.getUTCFullYear(), 0, 4));
  const firstThursday = new Date(jan4);
  firstThursday.setUTCDate(jan4.getUTCDate() + 3 - ((jan4.getUTCDay() + 6) % 7));
  const week = 1 + Math.round((thursday - firstThursday) / 604_800_000);
  return `${thursday.getUTCFullYear()}-W${String(week).padStart(2, '0')}`;
}

try {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  page.on('pageerror', (error) => console.error('page error:', error.message));
  await addVirtualAuthenticator(context, page);

  // Pair and set up, as in the sign-in suite.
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

  async function api(path, method = 'GET', body) {
    const result = await page.evaluate(async ({ path, method, body }) => {
      const response = await fetch(path, {
        method,
        headers: body ? { 'content-type': 'application/json' } : undefined,
        body: body ? JSON.stringify(body) : undefined,
      });
      return { status: response.status, text: await response.text() };
    }, { path, method, body });
    if (result.status >= 300) throw new Error(`${method} ${path} → ${result.status} ${result.text}`);
    return result.text ? JSON.parse(result.text) : null;
  }
  const createTask = (task) => api('/api/plans/tasks', 'POST', task);

  // Seed: goals with roadmap items, today's work, this week's and month's
  // commitments, and a phase that has already ended.
  const today = await api('/api/plans/today');
  const day = today.day.day;
  const tomorrow = today.tomorrow.day;
  const dsa = await api('/api/plans/goals', 'POST', { name: 'DSA', colour: 'dsa', icon: 'code', archived: false });
  const fitness = await api('/api/plans/goals', 'POST', { name: 'Fitness', colour: 'fit', icon: 'gym', archived: false });
  const life = await api('/api/plans/goals', 'POST', { name: 'Life', colour: 'life', icon: 'book', archived: false });
  const roadmap = await api(`/api/plans/goals/${dsa.id}/roadmap`, 'PUT', {
    text: 'Graphs\nTrees\nHeap', weekly_targets: [3, 2, 2],
  });
  await api(`/api/plans/goals/${life.id}/roadmap`, 'PUT', { text: 'Books' });
  const graphs = roadmap.roadmap[0];
  const bfs = await createTask({ day, title: 'BFS & DFS, 3 problems', time: '07:30', goal_id: dsa.id, roadmap_item_id: graphs.id });
  const revise = await createTask({ day, title: 'Revise topological sort', time: '16:00', goal_id: dsa.id, roadmap_item_id: graphs.id });
  const read = await createTask({ day, title: 'Read 20 pages', time: '21:30', goal_id: life.id });
  const push = await createTask({ day, title: 'Push day', time: '19:15', goal_id: fitness.id });
  await api(`/api/plans/tasks/${bfs.id}/done`, 'PUT', { done: true });
  const weekTargets = [
    { goal_id: dsa.id, title: 'Graph problems', roadmap_item_id: graphs.id, count: 6, metric: 'tasks' },
    { goal_id: fitness.id, title: 'Gym sessions', unit: 'sessions', count: 3, metric: 'tasks' },
  ];
  await api(`/api/plans/weeks/${today.week.week}`, 'PUT', { targets: weekTargets });
  await api(`/api/plans/months/${today.month.month}`, 'PUT', {
    targets: [
      { goal_id: dsa.id, title: 'Graphs', count: 4, metric: 'roadmap_items' },
      { goal_id: fitness.id, title: 'Gym sessions', unit: 'sessions', count: 12, metric: 'tasks' },
    ],
  });
  const past = await api('/api/plans/phases', 'POST', {
    name: 'Astro Sprint', start: addDays(day, -60), weeks: 8,
    targets: [{ goal_id: dsa.id, title: 'Graphs', count: 4, metric: 'roadmap_items' }],
  });
  step('seeded goals, today’s work, week, month and an ended phase');

  // 1. Evening review.
  await page.goto(srv.origin + '/rituals/evening');
  await page.getByRole('heading', { name: 'A steady', exact: false }).waitFor();
  await page.getByText('BFS & DFS, 3 problems').waitFor();
  const carryRevise = page.getByRole('group', { name: `What to do with ${revise.title}` })
    .getByRole('button', { name: 'Carry to tomorrow' });
  await carryRevise.click();
  assert.equal(await carryRevise.getAttribute('aria-pressed'), 'true');
  await carryRevise.click(); // tapping the same answer again clears it
  assert.equal(await carryRevise.getAttribute('aria-pressed'), 'false');
  await carryRevise.click();
  await page.getByRole('group', { name: `What to do with ${read.title}` }).getByRole('button', { name: 'Let it go' }).click();
  await page.getByRole('button', { name: `Done: ${push.title}` }).click();
  // A task marked done in the ritual leaves "Not yet".
  await page.getByRole('button', { name: `Done: ${push.title}` }).waitFor({ state: 'detached' });
  await page.getByRole('button', { name: 'Continue to mood' }).click();
  await page.getByRole('heading', { name: 'How are you, really?' }).waitFor();
  await page.getByRole('button', { name: 'Good', exact: true }).click();
  await page.getByLabel('Anything on your mind?').fill('A good finish.');
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.waitForURL('**/rituals/evening/plan');
  step('evening review saved choices and the mood note');

  // 2. Plan tomorrow.
  await page.getByRole('heading', { name: 'Here’s tomorrow.' }).waitFor();
  await page.getByText('carried from today').waitFor();
  await page.getByLabel('Quick add').fill('Read 30 pages at 9:30p');
  await page.getByRole('button', { name: 'Add to tomorrow' }).click();
  await page.getByText('Read 30 pages').waitFor();
  await page.getByRole('button', { name: `Reorder Read 30 pages` }).focus();
  await page.keyboard.press('ArrowUp');
  await page.getByRole('button', { name: 'Apply plan' }).click();
  await page.getByRole('heading', { name: 'Tomorrow’s set. Sleep well.' }).waitFor();
  const planned = await api(`/api/plans/days/${tomorrow}`);
  assert.deepEqual(planned.tasks.map((task) => task.title).sort(), ['Read 30 pages', 'Revise topological sort']);
  assert.ok(planned.tasks.some((task) => task.moved_from_day === day));
  step('tomorrow’s plan carried one task and added a quick one');

  const evening = await api(`/api/plans/rituals/evening/${day}`);
  assert.ok(evening.note.includes('A good finish.'));
  const journal = await api(`/api/journal/days/${day}`);
  assert.match(journal.entry?.text ?? '', /A good finish\./);
  assert.equal(journal.mood?.value, 3);
  step('the note reached the journal entry and the mood was saved');

  // 3. Week check-in, review, plan.
  await page.goto(srv.origin + '/rituals/week-checkin');
  await page.getByRole('heading', { name: 'The week, so far' }).waitFor();
  // Arrow keys move the radiogroup, as a radio group should.
  await page.getByRole('radio', { name: /Use the weekend/ }).focus();
  await page.keyboard.press('ArrowDown');
  assert.equal(await page.getByRole('radio', { name: /Spill into next week/ }).getAttribute('aria-checked'), 'true');
  await page.getByRole('button', { name: 'Confirm' }).click();
  await page.getByRole('link', { name: 'Week review' }).waitFor();
  const checkin = await api(`/api/plans/rituals/week-checkin/${today.week.week}`);
  assert.equal(checkin.choice, 'spill');
  assert.ok(checkin.completed_at);
  step('week check-in kept the spill choice');

  await page.getByRole('link', { name: 'Week review' }).click();
  await page.waitForURL(`**/rituals/week-review/${today.week.week}`);
  await page.getByRole('heading', { name: 'A steady week' }).waitFor();
  await page.getByRole('button', { name: /^Plan week \d+$/ }).click();
  await page.waitForURL(/\/rituals\/week-plan\/\d{4}-W\d{2}$/);
  const nextWeek = page.url().split('/').pop();
  await page.getByRole('heading', { name: 'Set the week' }).waitFor();
  await page.getByRole('button', { name: 'Add another target' }).click();
  await page.getByLabel('Choose weekly target').selectOption({ label: 'Graphs' });
  await page.getByRole('button', { name: 'Add', exact: true }).click();
  await page.getByRole('button', { name: 'More: Graphs' }).click();
  await page.getByRole('button', { name: /^Lock week \d+$/ }).click();
  await page.getByRole('button', { name: /^Week \d+ locked$/ }).waitFor();
  const week = await api(`/api/plans/weeks/${nextWeek}`);
  assert.ok(week.set_at, 'week is set');
  assert.equal(week.targets.find(({ target }) => target.title === 'Graphs').target.count, 4);
  // A locked week opens locked, with its steppers disabled.
  await page.reload();
  await page.getByRole('button', { name: /^Week \d+ locked$/ }).waitFor();
  assert.equal(await page.getByRole('button', { name: 'More: Graphs' }).isDisabled(), true);
  assert.equal(await page.getByRole('button', { name: /^Week \d+ locked$/ }).isDisabled(), true);
  step(`week plan locked ${nextWeek} with the extra graph problem, and stays locked on reload`);

  // 4. Month review and set.
  await page.goto(srv.origin + `/rituals/month-review/${today.month.month}`);
  await page.getByRole('heading', { name: /^[A-Z][a-z]+, in full$/ }).waitFor();
  await page.getByRole('button', { name: /^On to [A-Z][a-z]+$/ }).click();
  await page.waitForURL(/\/rituals\/month-set\/\d{4}-\d{2}$/);
  const nextMonth = page.url().split('/').pop();
  await page.getByRole('heading', { name: /^What is .+ for\?$/ }).waitFor();
  // Nothing chosen yet, so the month cannot lock.
  const lockMonth = page.getByRole('button', { name: /^Lock [A-Z][a-z]+$/ });
  assert.equal(await lockMonth.isDisabled(), true);
  await page.getByRole('button', { name: 'Graphs' }).click();
  await page.getByRole('button', { name: 'More: Fitness' }).click();
  assert.equal(await lockMonth.isDisabled(), false);
  await lockMonth.click();
  await page.getByRole('link', { name: 'Done' }).waitFor();
  const month = await api(`/api/plans/months/${nextMonth}`);
  assert.ok(month.set_at, 'month is set');
  assert.equal(month.targets.length, 2);
  assert.ok(month.targets.some(({ target }) => target.title === 'Graphs' && target.metric === 'roadmap_items'));
  assert.equal(month.targets.find(({ target }) => target.title === 'Fitness').target.count, 1);
  step(`month set locked ${nextMonth} with a roadmap section and one gym session`);

  // 5. Phase end, then create.
  await page.goto(`${srv.origin}/rituals/phase/${past.id}/end`);
  await page.getByText('Astro Sprint · phase complete').waitFor();
  await page.getByRole('button', { name: 'Not now' }).click();
  await page.getByText('Rest first. It will be here when you are.').waitFor();
  const closed = await api(`/api/plans/phases/${past.id}`);
  assert.ok(closed.closed_at, 'phase closed');
  const endRitual = await api(`/api/plans/rituals/phase-end/${past.id}`);
  assert.equal(endRitual.choice, 'later');
  step('phase end closed the phase and saved the choice');

  await page.goto(srv.origin + '/rituals/phase/new');
  await page.getByRole('heading', { name: 'Shape a season' }).waitFor();
  await page.getByText('Le vent se lève, il faut tenter de vivre.').waitFor();
  // No ?weeks= means the board's eight.
  assert.equal(await page.getByRole('button', { name: '8 weeks' }).getAttribute('aria-pressed'), 'true');
  await page.locator('#ritual-phase-name').fill('Winter Build');
  await page.getByRole('button', { name: '4 weeks' }).click();
  await page.getByRole('checkbox', { name: /DSA/ }).click();
  // The start defaults to today; choosing a future day moves the end with it.
  const short = (date) => {
    const d = new Date(`${date}T00:00:00Z`);
    return `${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][d.getUTCDay()]} ${d.getUTCDate()} ${['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'][d.getUTCMonth()]}`;
  };
  const dates = page.getByRole('region', { name: 'Dates' });
  await dates.getByRole('button', { name: `Starts ${short(day)}, today. Change the start date` }).waitFor();
  const later = addDays(day, 10);
  await page.locator('.ritual-date-input').fill(later, { force: true });
  await dates.getByText(short(later), { exact: true }).waitFor();
  await dates.getByText(short(addDays(later, 27)), { exact: true }).waitFor();
  await page.getByRole('button', { name: 'Start phase' }).click();
  await page.waitForURL('**/plans');
  const current = await api('/api/plans/phases/current');
  assert.equal(current.phase?.name, 'Winter Build');
  assert.equal(current.phase?.weeks, 4);
  assert.equal(current.phase?.start, later);
  assert.equal(current.phase?.end, addDays(later, 27));
  assert.equal(current.phase?.day, 0);
  assert.ok(current.phase?.targets.length > 0);
  await page.getByText('starts in 10 days', { exact: false }).first().waitFor();
  step('phase create started Winter Build in ten days with DSA targets; Plans says when it starts');

  // 6. A phase that hasn't started can change and be cancelled from Plans.
  const hero = page.getByRole('region', { name: 'Phase: Winter Build, overall progress' });
  assert.equal(await hero.getByRole('img', { name: 'Phase is fixed' }).count(), 0);
  await hero.getByRole('link', { name: 'Change' }).click();
  await page.waitForURL(`**/rituals/phase/${current.phase.id}/change`);
  assert.equal(await page.locator('#ritual-phase-name').inputValue(), 'Winter Build');
  assert.equal(await page.getByRole('button', { name: '4 weeks' }).getAttribute('aria-pressed'), 'true');
  assert.equal(await page.getByRole('checkbox', { name: /DSA/ }).getAttribute('aria-checked'), 'true');
  await dates.getByText(short(later), { exact: true }).waitFor();
  await page.locator('#ritual-phase-name').fill('Deep Winter');
  await page.getByRole('button', { name: '8 weeks' }).click();
  const sooner = addDays(day, 3);
  await page.locator('.ritual-date-input').fill(sooner, { force: true });
  await page.getByRole('button', { name: 'Save phase' }).click();
  await page.waitForURL('**/plans');
  const changed = (await api('/api/plans/phases/current')).phase;
  assert.equal(changed.id, current.phase.id);
  assert.equal(changed.name, 'Deep Winter');
  assert.equal(changed.start, sooner);
  assert.equal(changed.end, addDays(sooner, 55));
  assert.equal(changed.weeks, 8);
  await page.getByText('starts in 3 days', { exact: false }).first().waitFor();
  step('Change reopened the phase prefilled and saved a new name, start and length');

  const waiting = page.getByRole('region', { name: 'Phase: Deep Winter, overall progress' });
  await waiting.getByRole('button', { name: 'Cancel phase' }).click();
  await waiting.getByText('Its targets go too. Weeks and months stay.').waitFor();
  await waiting.getByRole('button', { name: 'Keep it' }).click();
  await waiting.getByRole('button', { name: 'Cancel phase' }).click();
  assert.equal((await api('/api/plans/phases/current')).phase?.id, changed.id, 'one tap keeps the phase');
  await waiting.getByRole('button', { name: 'Yes, cancel it' }).click();
  await page.getByText('Start a phase').waitFor();
  assert.equal((await api('/api/plans/phases/current')).phase, undefined);
  step('Cancel phase asks for a second tap, then removes the waiting phase');

  ok = true;
} catch (error) {
  console.error('FAILED:', error);
  console.error(srv.log().split('\n').slice(-20).join('\n'));
} finally {
  await browser.close();
  srv.stop();
}
console.log(ok ? `rituals e2e passed (${steps.length} checks)` : 'rituals e2e failed');
process.exit(ok ? 0 : 1);
