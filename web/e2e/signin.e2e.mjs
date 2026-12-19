// End to end: pair, set up (passkey, password, authenticator), sign out,
// sign in with the passkey, sign out, sign in with password + code (one
// wrong code first), then use the signed-in Journal.
// Run: pnpm e2e  (ERID_BIN=… to reuse a built binary).

import assert from 'node:assert/strict';
import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, nextStepAfter, startServer, totp, totpStep } from './lib.mjs';

// Generated per run so no credential-like literal sits in the repo.
const PASSWORD = `test-pw-${(await import('node:crypto')).randomBytes(12).toString('hex')}`;
const port = Number(process.env.E2E_PORT ?? 18080);
const bin = buildBinary();
const srv = await startServer(bin, port);
const browser = await chromium.launch();
let ok = false;
const steps = [];
const step = (s) => {
  steps.push(s);
  console.log('·', s);
};
const home = (page) => page.getByRole('heading', { name: /^(Good (morning|afternoon|evening)|Winding down)$/ });

try {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const page = await context.newPage();
  page.on('pageerror', (e) => console.error('page error:', e.message));
  const { cdp, authenticatorId } = await addVirtualAuthenticator(context, page);

  // 1. Pairing
  await page.goto(srv.origin + '/');
  await page.waitForURL('**/pair');
  const codeEl = page.getByTestId('pairing-code');
  await codeEl.filter({ hasText: /[0-9A-Z]{3}-[0-9A-Z]{3}/ }).waitFor();
  const pairing = codeFrom(await codeEl.innerText());
  await page.getByText(`erid auth add-device ${pairing}`).waitFor();
  step(`pairing code shown: ${pairing}`);
  srv.cli(['add-device', pairing], 'y\n');
  await page.waitForURL('**/setup', { timeout: 15_000 });
  step('paired; the page moved on to setup by itself');

  // 2. Setup code
  const setupCode = codeFrom(srv.cli(['setup']));
  await page.locator('#setupcode').fill('AAA-AAA');
  await page.getByRole('button', { name: 'Continue' }).click();
  await page.getByText("That code didn't work.").waitFor();
  step('wrong setup code refused');
  await page.locator('#setupcode').fill(setupCode.toLowerCase().replace('-', ''));
  await page.getByRole('button', { name: 'Continue' }).click();

  // 3. Passkey
  await page.getByText('1 of 3').waitFor();
  await page.getByRole('button', { name: 'Create passkey' }).click();
  await page.getByText('2 of 3').waitFor();
  step('setup passkey created');

  // 4. Password
  await page.locator('#npw').fill(PASSWORD);
  await page.locator('#rpw').fill(PASSWORD.slice(0, -1) + 'x');
  await page.getByText("These two don't match yet.").waitFor();
  await page.locator('#rpw').fill(PASSWORD);
  await page.getByRole('button', { name: 'Continue' }).click();

  // 5. Authenticator
  await page.getByText('3 of 3').waitFor();
  const secretEl = page.getByTestId('totp-secret');
  await page.waitForFunction(() => document.querySelector('[data-testid=totp-secret]')?.getAttribute('data-secret'));
  const secret = await secretEl.getAttribute('data-secret');
  if (!(await page.locator('.qr svg path').getAttribute('d'))) throw new Error('no QR drawn');
  await page.getByLabel('Digit 1').fill(totp(secret, totpStep() + 5)); // a wrong code
  await page.getByRole('button', { name: 'Finish' }).click();
  await page.getByText("That code didn't match.").waitFor();
  step('wrong authenticator code refused');
  const setupStep = totpStep();
  await page.getByLabel('Digit 1').fill(totp(secret, setupStep));
  await page.getByRole('button', { name: 'Finish' }).click();
  await page.getByText("You're").waitFor();
  await page.getByText('Not set · add one later').waitFor({ state: 'detached', timeout: 100 }).catch(() => {});
  step('setup confirmed');
  await page.getByRole('button', { name: 'Open Erid' }).click();
  await page.waitForURL(srv.origin + '/');
  await home(page).waitFor();
  step('signed in after setup');

  // 6. Devices: live data, add a second passkey
  await page.getByRole('link', { name: /Devices and sign-in/ }).click();
  await page.waitForURL('**/settings/devices');
  await page.getByText('This computer · active now').waitFor();
  await page.getByText('1 · this computer').waitFor();
  await page.getByRole('button', { name: 'Add a passkey' }).click();
  await page.getByText('This device already has one.').waitFor();
  step('a second passkey on the same authenticator is refused');
  // A second authenticator (think: a security key) takes the new passkey.
  await cdp.send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled: false });
  const second = await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'usb', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });
  await page.getByRole('button', { name: 'Add a passkey' }).click();
  await page.getByText('2 · this computer').waitFor();
  await cdp.send('WebAuthn.removeVirtualAuthenticator', { authenticatorId: second.authenticatorId });
  await cdp.send('WebAuthn.setAutomaticPresenceSimulation', { authenticatorId, enabled: true });
  step('second passkey added from Settings');

  // 7. Sign out, then passkey sign-in
  await page.getByRole('button', { name: 'Sign out everywhere' }).click();
  await page.waitForURL('**/signin');
  step('signed out everywhere');
  await page.getByRole('button', { name: 'Sign in with passkey' }).click();
  await page.waitForURL(srv.origin + '/');
  await home(page).waitFor();
  step('signed in with passkey');

  // 8. Sign out, then password + code (one wrong code first)
  await page.goto(srv.origin + '/settings/devices');
  await page.getByRole('button', { name: 'Sign out everywhere' }).click();
  await page.waitForURL('**/signin');
  await page.getByRole('button', { name: 'Use password and code' }).click();
  await page.waitForURL('**/signin/password');
  await page.locator('#pw').fill(PASSWORD);
  const now = await nextStepAfter(setupStep);
  const good = totp(secret, now);
  const bad = String((Number(good) + 1) % 1_000_000).padStart(6, '0');
  await page.getByLabel('Digit 1').fill(bad);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.getByText("That didn't match. 4 more tries, then sign-in pauses for 15 minutes.").waitFor();
  step('wrong code: 4 tries left shown');
  await page.getByLabel('Digit 1').fill(totp(secret, totpStep()));
  await page.getByRole('button', { name: 'Sign in' }).click();
  await page.waitForURL(srv.origin + '/');
  await home(page).waitFor();
  step('signed in with password + code');

  await page.goto(srv.origin + '/journal');
  const text = 'Graphs finally clicked. A **quiet** evening.';
  await page.getByRole('link', { name: 'Write', exact: true }).click();
  const dayURL = new URL(page.url());
  const entry = page.getByRole('textbox', { name: 'Entry for this day' });
  await entry.fill('Graphs finally clicked. A quiet evening.');
  await entry.evaluate((field) => {
    const start = field.value.indexOf('quiet');
    field.setSelectionRange(start, start + 'quiet'.length);
  });
  await page.getByRole('button', { name: 'Bold', exact: true }).click();
  await page.getByRole('status').filter({ hasText: /Saved · \d/ }).waitFor();
  await page.reload();
  await page.waitForFunction((expected) => document.querySelector('.j-paper')?.value === expected, text);
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await page.getByRole('article', { name: 'Entry' }).locator('strong', { hasText: 'quiet' }).waitFor();
  step('today’s entry autosaved, survived reload, and rendered Markdown');

  await page.getByRole('link', { name: 'Back to Today' }).click();
  await page.getByRole('link', { name: 'Keep writing' }).click();
  const draftText = `${text}\n\nThese words survived going offline.`;
  const entryRoute = '**/api/journal/days/*/entry';
  await page.route(entryRoute, (route) => route.abort('internetdisconnected'));
  await entry.fill(draftText);
  await page.goBack();
  const saveAlert = page.getByRole('alert').filter({ hasText: 'Couldn’t save the entry.' });
  await saveAlert.getByRole('button', { name: 'Retry' }).waitFor();
  assert.equal(page.url(), dayURL.href);
  assert.equal(await entry.inputValue(), draftText);
  step('browser Back stayed on the editor when the offline save failed');

  page.once('dialog', (dialog) => void dialog.accept());
  await page.reload();
  await saveAlert.waitFor();
  assert.equal(await entry.inputValue(), draftText);
  await page.unroute(entryRoute);
  await saveAlert.getByRole('button', { name: 'Retry' }).click();
  await page.getByRole('status').filter({ hasText: /Saved · \d/ }).waitFor();
  await page.reload();
  await entry.waitFor();
  assert.equal(await entry.inputValue(), draftText);
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await page.getByRole('article', { name: 'Entry' }).getByText('These words survived going offline.').waitFor();
  step('offline draft survived reload, saved on Retry, and loaded from the server');

  await page.getByRole('link', { name: 'Back to Today' }).click();
  await page.getByRole('button', { name: 'Open the mood dial' }).click();
  await page.getByRole('heading', { name: 'How are you, really?' }).and(page.locator(':focus')).waitFor();
  await page.getByRole('button', { name: 'Good', exact: true }).click();
  await page.getByLabel('Anything on your mind?').fill('Calm');
  await page.getByRole('button', { name: 'Save mood' }).click();
  await page.getByRole('button', { name: /Mood: Good/ }).and(page.locator(':focus')).waitFor();
  step('mood saved through the dial');

  await page.getByRole('button', { name: 'Add a moment' }).click();
  await page.getByLabel('One line about this moment').and(page.locator(':focus')).waitFor();
  await page.getByLabel('One line about this moment').fill('Chai on the balcony');
  await page.getByLabel('Photo from library').setInputFiles({
    name: 'chai.png', mimeType: 'image/png',
    buffer: Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAIAAAD91JpzAAAAEUlEQVR4nGMo8tY40ePDAKEAIq8FC7/HS4YAAAAASUVORK5CYII=', 'base64'),
  });
  const preview = page.getByRole('img', { name: 'Selected photo' });
  const previewUrl = await preview.getAttribute('src');
  assert.match(previewUrl, /^blob:/);
  assert.equal(await page.evaluate(async (url) => (await fetch(url)).headers.get('content-type'), previewUrl), 'image/jpeg');
  const photosRoute = '**/api/journal/photos';
  await page.route(photosRoute, (route) => route.fulfill({ status: 413, body: 'Request Entity Too Large' }));
  await page.getByRole('button', { name: 'Save moment' }).click();
  await page.getByRole('alert').filter({ hasText: 'That photo is too large' }).waitFor();
  await page.unroute(photosRoute);
  step('small PNG used a JPEG object URL and the upload reported HTTP 413');
  await page.getByRole('button', { name: 'Save moment' }).click();
  const moments = page.getByRole('region', { name: 'Moments' });
  await moments.getByText('Chai on the balcony').waitFor();
  await moments.getByRole('img', { name: 'Moment photo' }).scrollIntoViewIfNeeded();
  await page.waitForFunction(() => document.querySelector('.j-moment-photo')?.naturalWidth > 0);
  await page.waitForFunction(async (url) => {
    try { await fetch(url); return false; } catch { return true; }
  }, previewUrl);
  step('moment with a PNG saved; the authenticated thumbnail loaded');

  await page.getByRole('button', { name: 'Add a moment' }).click();
  const widePhoto = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 2700;
    canvas.height = 12;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = 'teal';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    return canvas.toDataURL('image/png').split(',')[1];
  });
  await page.getByLabel('Photo from library').setInputFiles({
    name: 'wide.png', mimeType: 'image/png', buffer: Buffer.from(widePhoto, 'base64'),
  });
  await page.getByRole('img', { name: 'Selected photo' }).waitFor();
  await page.getByRole('button', { name: 'Save moment' }).click();
  await moments.getByRole('img', { name: 'Moment photo' }).nth(1).scrollIntoViewIfNeeded();
  await page.waitForFunction(() => [...document.querySelectorAll('.j-moment-photo')].some((image) => image.naturalWidth === 2560));
  step('a large photo was resized and saved without a caption');

  await page.getByRole('button', { name: 'Add a moment' }).click();
  const landscape = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 300;
    canvas.height = 120;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = 'teal';
    ctx.fillRect(0, 0, 300, 120);
    return canvas.toDataURL('image/jpeg').split(',')[1];
  });
  const jpeg = Buffer.from(landscape, 'base64');
  // APP1 with big-endian TIFF orientation 6 (90° clockwise).
  const exif = Buffer.from('ffe100224578696600004d4d002a00000008000101120003000000010006000000000000', 'hex');
  await page.getByLabel('Photo from library').setInputFiles({
    name: 'rotated.jpg', mimeType: 'image/jpeg',
    buffer: Buffer.concat([jpeg.subarray(0, 2), exif, jpeg.subarray(2), Buffer.alloc(2 * 1024 * 1024)]),
  });
  const rotatedUrl = await preview.getAttribute('src');
  const prepared = await page.evaluate(async (url) => {
    const blob = await (await fetch(url)).blob();
    const bitmap = await createImageBitmap(blob, { imageOrientation: 'none' });
    const dimensions = [bitmap.width, bitmap.height];
    bitmap.close();
    return { dimensions, size: blob.size, type: blob.type };
  }, rotatedUrl);
  assert.deepEqual(prepared.dimensions, [120, 300]);
  assert.equal(prepared.type, 'image/jpeg');
  assert.ok(prepared.size < 2 * 1024 * 1024);
  await page.getByRole('dialog', { name: 'New moment' }).getByRole('button', { name: 'Close' }).click();
  step('JPEG over 2 MiB was re-encoded with EXIF rotation applied to the pixels');

  await page.getByRole('link', { name: 'Read today’s page' }).click();
  await page.waitForURL(srv.origin + dayURL.pathname);
  await page.getByRole('article', { name: 'Entry' }).getByText(/Graphs finally clicked/).waitFor();
  await page.getByRole('link', { name: 'Previous day' }).click();
  const yesterday = new URL(page.url()).pathname;
  await page.getByRole('button', { name: 'Edit this day' }).click();
  await entry.fill('An older entry from the lake.');
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await page.getByRole('article', { name: 'Entry' }).getByText('An older entry from the lake.').waitFor();
  await page.getByRole('link', { name: 'Next day' }).click();
  await page.waitForURL(srv.origin + dayURL.pathname);
  step('opened today, edited the previous day with the pen, and navigated back');

  await page.getByRole('link', { name: 'Memories' }).click();
  await page.getByRole('link', { name: 'Search entries and moments' }).click();
  await page.getByRole('textbox', { name: 'Search entries and moments' }).fill('gra');
  const hit = page.getByRole('link', { name: /Graphs finally clicked/ });
  await hit.locator('mark', { hasText: /Graph/i }).waitFor();
  await hit.click();
  await page.waitForURL(srv.origin + dayURL.pathname);
  step('prefix search highlighted the match and opened the day');

  await page.getByRole('link', { name: 'Memories' }).click();
  await page.getByRole('link', { name: /An older entry/ }).click();
  await page.waitForURL(srv.origin + yesterday);
  await page.getByRole('link', { name: 'Memories' }).click();
  await page.getByRole('button', { name: 'Calendar', exact: true }).click();
  const calendar = page.getByRole('region', { name: 'Calendar' });
  if (yesterday.slice(5, 12) !== dayURL.pathname.slice(5, 12)) {
    await calendar.getByRole('button', { name: 'Previous month' }).click();
  }
  await calendar.getByRole('button', { name: /, no mood$/ }).click();
  await calendar.getByRole('link', { name: 'Open day' }).click();
  await page.waitForURL(srv.origin + yesterday);
  step('opened the past day from both list and calendar');

  // Fix only the browser clock, in the owner's default zone, to reach the evening card
  // regardless of when this suite runs. The auth and Journal server stay on real time.
  const evening = new Date(`${dayURL.pathname.slice(5)}T15:30:00Z`);
  await page.clock.setFixedTime(evening);
  await page.goto(srv.origin + '/journal');
  await page.getByRole('button', { name: 'Start' }).click();
  await page.getByRole('heading', { name: 'How was today?' }).and(page.locator(':focus')).waitFor();
  await page.getByRole('button', { name: 'Continue to mood' }).click();
  await page.getByRole('heading', { name: 'How are you, really?' }).and(page.locator(':focus')).waitFor();
  await page.getByRole('button', { name: 'Bright', exact: true }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByRole('heading', { name: 'One line about today.' }).and(page.locator(':focus')).waitFor();
  await page.getByLabel('Anything on your mind?').fill('A good finish.');
  await page.getByRole('button', { name: 'Done', exact: true }).click();
  await page.getByRole('button', { name: /Mood: Bright/ }).getByText('A good finish.').waitFor();
  await page.getByRole('button', { name: 'Start' }).and(page.locator(':focus')).waitFor();
  step('journal-only evening ritual saved the mood and one-line note');
  ok = true;
} catch (e) {
  console.error('FAILED:', e);
  console.error(srv.log().split('\n').slice(-20).join('\n'));
} finally {
  await browser.close();
  srv.stop();
}
console.log(ok ? `e2e passed (${steps.length} checks)` : 'e2e failed');
process.exit(ok ? 0 : 1);
