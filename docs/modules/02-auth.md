# 02 · Auth

**Status:** planned (designs locked, build next) · **Build step:** 1 · **Package:** `server/auth` · **Depends on:** core

## Purpose
Single-user login for the phone app and the web.

## Features
**v1**
- **Device pairing (the main wall).** Nothing can sign in from a device that isn't paired.
  - The sign-in page creates a device on first visit (same-origin POST, never on a GET) and sets `__Host-erid_device` (random, stored hashed, SameSite=Lax, sliding expiry).
  - It shows a pairing code like `K7Q-4M2`, valid 10 minutes; the page polls until it's approved. At most 10 codes can wait at once.
  - Approval happens only on the server: `erid auth add-device <code>` shows the device's browser and IP and asks y/N. Also `erid auth devices` and `erid auth remove-device <id>`. There is no approving from another signed-in device.
  - A cleared cookie or private window means pairing again.
- **Passkeys** (WebAuthn, `go-webauthn`) on the phone; the library's defaults, with user verification required. On the Linux laptop, Chrome can also use the phone as a passkey over QR.
- **Password + authenticator code** (TOTP) as the fallback: Argon2id hash, one generic error, a code can't be reused, and 5 wrong tries pause password sign-in for 15 minutes.
- **First-time setup** in the app, unlocked by a one-time code from the server (`erid auth setup`, 10 minutes, for one paired device). One flow: create a passkey, set the password, scan the authenticator QR, confirm a code.
- **Lost phone:** `erid auth reset-signin --keep <device>` clears passkeys, password, authenticator and sessions, and unpairs every other device; then setup runs again.
- **Sessions:** `__Host-erid_session` (httpOnly, Secure, Strict, stored hashed), tied to the device, 90 days from last use. Sign out one device or everywhere.
- Every change must come from Erid's own origin (exact Origin check, JSON only).

**Later**
- A "Recent sign-ins" list, and asking again before changing a passkey or password.
- Step-up auth for sensitive actions (viewing API keys, exporting data).

## Screens
- Locked: Sign in (passkey), Sign in (password and code: wrong-code and paused states), New device (pairing code), Settings › Devices and sign-in (with a "Lost phone" row pointing to the server reset), desktop sign-in.
- Locked 2026-12-10: first-time setup (setup code, create passkey, set password, authenticator QR and confirm code, done). A skipped passkey is added later under Settings › Devices › Ways in.

## Data
- `owner`, `devices`, `passkeys`, `sessions`, `setup_codes`, `auth_attempts`.

## Tests
- Go tests for the interface: pairing, setup, reset, passkey sign-in with a software authenticator, password + code, lockout, sessions. A manual check on the real phone and laptop.

## Done when (step 1)
- Phone and laptop paired and signed in at `erid.ajay-v11.tech`; a restore drill and a lost-phone drill both pass.

## Open questions
- None yet.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Every device must be paired first, and only from the server (`erid auth add-device <code>`); sign-in screens drafted.
- 2026-12-10 · Step 1 plan reviewed twice (Claude and GPT): setup needs a one-time server code; reset unpairs all but one device; lighter throttling since pairing already gates sign-in; Capacitor app will load the hosted origin.
- 2026-12-10 · Setup screens designed and locked; Devices shows the server reset instead of backup codes.
