// Screenshots of auth and Journal, dark and light, at 390×844
// (and the desktop sign-in at 1440×900), for comparing with the locked
// boards. Run: pnpm screens [outDir]   (ERID_BIN=… to reuse a built binary).
// JOURNAL_ONLY=1 captures Journal and Devices. With BOARDS=<dir of board PNGs>
// it also writes side-by-side PNGs (needs ImageMagick).

import { chromium } from 'playwright';
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { addVirtualAuthenticator, buildBinary, codeFrom, nextStepAfter, startServer, totp, totpStep } from './lib.mjs';
import { shootJournal } from './journal-screens.mjs';

const out = resolve(process.argv[2] ?? 'e2e-screens');
mkdirSync(out, { recursive: true });
const PHONE_UA =
  'Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36';
// Generated per run so no credential-like literal sits in the repo.
const PASSWORD = `test-pw-${(await import('node:crypto')).randomBytes(12).toString('hex')}`;

const bin = buildBinary();
const srv = await startServer(bin, Number(process.env.E2E_PORT ?? 18081));
const browser = await chromium.launch();
const shots = [];
const journalOnly = process.env.JOURNAL_ONLY === '1';

async function shoot(page, name, opts = {}) {
  if (journalOnly && !['Devices', 'MoodB', 'MomentSheet'].includes(name) && !/^(Journal|EveningReview)/.test(name)) return;
  for (const scheme of ['dark', 'light']) {
    await page.emulateMedia({ colorScheme: scheme, reducedMotion: 'reduce' });
    await page.evaluate(() => document.fonts.ready);
    await page.waitForTimeout(250);
    const file = join(out, `${name}-${scheme}.png`);
    await page.screenshot({ path: file, fullPage: !!opts.fullPage, animations: 'disabled', caret: 'hide' });
    shots.push({ name, scheme, file });
  }
  console.log('·', name);
}

try {
  const context = await browser.newContext({
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    userAgent: PHONE_UA,
    hasTouch: true,
  });
  const page = await context.newPage();
  await addVirtualAuthenticator(context, page);
  const blur = () => page.evaluate(() => document.activeElement?.blur());

  await page.goto(srv.origin + '/');
  const codeEl = page.getByTestId('pairing-code');
  await codeEl.filter({ hasText: /[0-9A-Z]{3}-[0-9A-Z]{3}/ }).waitFor();
  await shoot(page, 'NewDevice');
  srv.cli(['add-device', codeFrom(await codeEl.innerText())], 'y\n');
  await page.waitForURL('**/setup', { timeout: 15_000 });

  await blur();
  await shoot(page, 'SetupCode__empty');
  await page.locator('#setupcode').fill('R4T-9WK');
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByText("That code didn't work.").waitFor();
  await blur();
  await shoot(page, 'SetupCode__wrong');
  await page.locator('#setupcode').fill('R4T-9WX');
  await blur();
  await shoot(page, 'SetupCode');
  await page.locator('#setupcode').fill(codeFrom(srv.cli(['setup'])));
  await page.getByRole('button', { name: 'Continue' }).click();

  await page.getByText('1 of 3').waitFor();
  await shoot(page, 'SetupPasskey');
  await page.getByRole('button', { name: 'Create passkey' }).click();

  await page.getByText('2 of 3').waitFor();
  await page.locator('#npw').fill(PASSWORD);
  await page.locator('#rpw').fill(PASSWORD);
  await blur();
  await shoot(page, 'SetupPassword');
  await page.locator('#rpw').fill(PASSWORD.slice(0, -1));
  await blur();
  await shoot(page, 'SetupPassword__mismatch');
  await page.locator('#rpw').fill(PASSWORD);
  await page.getByRole('button', { name: 'Continue' }).click();

  await page.getByText('3 of 3').waitFor();
  await page.waitForFunction(() => document.querySelector('[data-testid=totp-secret]')?.getAttribute('data-secret'));
  const secret = await page.getByTestId('totp-secret').getAttribute('data-secret');
  await page.getByLabel('Digit 1').fill('710352');
  await blur();
  await shoot(page, 'SetupAuthenticator');
  let wrong = totp(secret, totpStep() + 7);
  await page.getByLabel('Digit 1').fill(wrong);
  await page.getByRole('button', { name: 'Finish' }).click();
  await page.getByText("That code didn't match.").waitFor();
  await blur();
  await shoot(page, 'SetupAuthenticator__wrong');
  const setupStep = totpStep();
  await page.getByLabel('Digit 1').fill(totp(secret, setupStep));
  await page.getByRole('button', { name: 'Finish' }).click();

  await page.getByText("You're").waitFor();
  await shoot(page, 'SetupDone');
  await page.getByRole('button', { name: 'Open Erid' }).click();
  await page.getByRole('heading', { name: /^(Good (morning|afternoon|evening)|Winding down)$/ }).waitFor();
  await shootJournal(page, srv.origin, shoot);
  await page.clock.setFixedTime(Date.now());
  await page.getByRole('link', { name: /Devices and sign-in/ }).click();
  await page.getByText('this phone').first().waitFor();
  await shoot(page, 'Devices', { fullPage: !journalOnly });

  if (!journalOnly) {
    await page.getByRole('button', { name: 'Sign out everywhere' }).click();
    await page.waitForURL('**/signin');
    await page.getByRole('button', { name: 'Sign in with passkey' }).waitFor();
    await shoot(page, 'SignIn');

    const desk = await context.newPage();
    await desk.setViewportSize({ width: 1440, height: 900 });
    await desk.goto(srv.origin + '/signin');
    await desk.getByRole('button', { name: 'Sign in with passkey' }).waitFor();
    await shoot(desk, 'SignInDesktop');
    await desk.close();

    await page.getByRole('button', { name: 'Use password and code' }).click();
    await page.locator('#pw').fill('erid-river-lantern-41');
    await page.getByLabel('Digit 1').fill('482913');
    await blur();
    await shoot(page, 'SignInPassword');
    await nextStepAfter(setupStep);
    const tryWrong = async () => {
      wrong = totp(secret, totpStep() + 9);
      await page.getByLabel('Digit 1').fill(wrong);
      await page.getByRole('button', { name: 'Sign in' }).click();
    };
    await page.locator('#pw').fill(PASSWORD + '!');
    await tryWrong();
    await tryWrong();
    await tryWrong();
    await page.getByText('2 more tries').waitFor();
    await blur();
    await shoot(page, 'SignInPassword__wrong');
    await tryWrong();
    await page.getByText('1 more try').waitFor();
    await tryWrong();
    await page.getByText('Sign-in paused').waitFor();
    await shoot(page, 'SignInPassword__paused');
  }
} finally {
  await browser.close();
  srv.stop();
}

const boards = process.env.BOARDS;
if (boards) {
  const cmp = join(out, 'compare');
  mkdirSync(cmp, { recursive: true });
  for (const s of shots) {
    let board = join(boards, `${s.name}-${s.scheme}.png`);
    if (!existsSync(board) && !/^(Journal|EveningReview)/.test(s.name)) board = join(boards, `${s.name.split('__')[0]}-${s.scheme}.png`);
    if (!existsSync(board)) continue;
    const bg = s.scheme === 'dark' ? '#222' : '#ddd';
    const fg = s.scheme === 'dark' ? '#eee' : '#111';
    const label = (f, t) => ['(', f, '-background', bg, '-fill', fg, '-font', 'Helvetica', '-pointsize', '28', '-gravity', 'north', '-splice', '0x56', '-annotate', '+0+12', t, ')'];
    execFileSync('magick', [
      ...label(board, `board: ${board.split('/').pop()}`),
      ...label(s.file, `web: ${s.name}-${s.scheme}`),
      '-background', bg, '-gravity', 'north', '+append',
      join(cmp, `${s.name}-${s.scheme}.png`),
    ]);
  }
  console.log('comparisons in', cmp);
}
console.log(`${shots.length} screenshots in ${out}`);
