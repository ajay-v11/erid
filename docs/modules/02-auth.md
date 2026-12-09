# 02 · Auth

**Status:** planned · **Build step:** 1 · **Package:** `server/auth` · **Depends on:** core

## Purpose
Single-user login for the phone app and the web.

## Features
**v1**
- Passkeys (WebAuthn): fingerprint or face on the phone, Touch ID on the laptop.
- Fallback: a long password plus an authenticator-app code (TOTP).
- No signup page, no user table beyond one owner row. Devices are registered once with a server command (`erid auth add-device`), or from an already logged-in device.
- Sessions: secure httpOnly cookies, a list of active devices, sign out everywhere.
- Rate limiting and lockout on failed attempts.

**Later**
- Step-up auth for sensitive actions (viewing API keys, exporting data).

## Screens
- Login (not in the locked design set yet: a simple screen in the v4 style).

## Data
- `owner`, `passkeys`, `sessions`, `auth_attempts`.

## Open questions
- None yet.

## Changelog
- 2026-12-09 · Doc created.
