# 02 · Auth

**Status:** planned · **Build step:** 1 · **Package:** `server/auth` · **Depends on:** core

## Purpose
Single-user login for the phone app and the web.

## Features
**v1**
- Passkeys (WebAuthn): fingerprint or face on the phone, Touch ID on the laptop.
- Fallback: a long password plus an authenticator-app code (TOTP).
- No signup page, no user table beyond one owner row.
- Every new device is paired before it can sign in, whatever sign-in method it will use:
  - the new device shows a short pairing code (e.g. `K7Q-4M2`) that expires after 10 minutes;
  - it is added only on the server, with `erid auth add-device <code>`. There is no approving from another signed-in device, so nothing reachable from the internet can add a device;
  - only then does it sign in, with a passkey or with password + code (e.g. the Linux laptop, where passkeys are patchy).
- Sessions: secure httpOnly cookies, a list of active devices, sign out everywhere.
- Rate limiting and lockout on failed attempts.

**Later**
- Step-up auth for sensitive actions (viewing API keys, exporting data).

## Screens
- Sign in (passkey), Sign in (password and code: wrong-code and paused states), New device (pairing code), Settings › Devices and sign-in, desktop sign-in. Drafted on the canvas's Sign in page, awaiting lock.

## Data
- `owner`, `passkeys`, `sessions`, `auth_attempts`.

## Open questions
- None yet.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Every device must be paired first, and only from the server (`erid auth add-device <code>`); sign-in screens drafted.
