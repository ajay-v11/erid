// End to end: pair, set up (passkey, password, authenticator), sign out,
// sign in with the passkey, sign out, sign in with password + code (one
// wrong code first). Run: pnpm e2e  (ERID_BIN=… to reuse a built binary).

import { chromium } from 'playwright';
import { addVirtualAuthenticator, buildBinary, codeFrom, nextStepAfter, startServer, totp, totpStep } from './lib.mjs';

const PASSWORD = 'slow-river-blue-lantern';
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
  await page.getByRole('heading', { name: 'Signed in.' }).waitFor();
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
  await page.getByRole('heading', { name: 'Signed in.' }).waitFor();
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
  await page.getByRole('heading', { name: 'Signed in.' }).waitFor();
  step('signed in with password + code');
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
