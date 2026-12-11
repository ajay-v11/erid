# 02 · Auth

**Status:** building · **Build step:** 1 · **Package:** `server/auth` · **Depends on:** core

## Purpose
Single-user login for the phone app and the web.

## Features
**v1 (built 2026-12-10, server side; UI comes separately)**
- **Device pairing (the main wall).** Nothing can sign in from a device that isn't paired.
  - The page calls `POST /api/auth/device` (never a GET) to create a device. That sets `__Host-erid_device`: 32 random bytes, stored SHA-256-hashed, HttpOnly, Secure, Path=/, SameSite=Lax. It slides to 400 days (the browser cap) from last use, refreshed at most once an hour, and only by same-origin POSTs or signed-in requests (never by `GET /api/auth/device`).
  - It returns a pairing code like `K7Q-4M2` (6 characters from `23456789ABCDEFGHJKMNPQRSTVWXYZ`, valid 10 minutes). At most 10 codes wait at once across all devices, and 2 per client IP (an IPv6 /64 counts as one); past that, `too_many_pending`. Posting again after expiry gives the same device a fresh code, under the same limits.
  - The POST is rate limited in memory per client IP (/64 for IPv6): a burst of 5, refilling 5 per 10 minutes, then 429 `rate_limited` with `retryAfterSeconds`, before any database work. Refusals are logged with their reason at most once a minute per client.
  - The page polls `GET /api/auth/device` (needs the device cookie; read-only). It answers `pending`, `expired` or `paired`, plus `setupNeeded`, `signedIn` and any password pause; setup and pause details go only to paired devices.
  - Approval happens only on the server: `erid auth add-device <code>` shows the browser, IP and time and asks y/N, then approves that exact device (by id and code, still waiting and unexpired). Also `erid auth devices` and `erid auth remove-device <id>` (which ends that device's session). There is no approving from another signed-in device.
  - A cleared cookie or private window means pairing again. Unpaired devices are refused (401 `no_device` or 403 `not_paired`) before any hashing or counting.
- **Passkeys** (`go-webauthn` v0.18): RP ID is the host of `ERID_ORIGIN`, the origin must match it exactly. Discoverable credentials (resident key required), user verification required, attestation `none`. Challenges are single use, held in memory for 5 minutes, bound to the device that asked (device and session ids are never reused). A sign-in challenge is void if the ways in changed since it began; an add-passkey challenge is bound to the session that began it, which must still be valid, on a paired device, when the passkey is saved. A sign count of 0 (synced passkeys) is fine; a non-zero count that goes backwards is refused. More passkeys can be added while signed in (`/api/auth/passkeys/begin|finish`, for "add one later in Settings").
- **Password + authenticator code** (TOTP) as the fallback:
  - Argon2id (m=64 MiB, t=3, p=1, random 16-byte salt, PHC string, constant-time compare), at most 2 hashes at once (1 GB VM), with at most 8 requests waiting (beyond that 429 `busy`); a waiting request that is cancelled gives up its place, and the pause is checked again once a slot is held. Passwords are 10–256 characters.
  - TOTP: SHA-1, 6 digits, 30 s, ±1 step. The last accepted step is stored and anything at or below it is refused, so a code can't be reused.
  - Both are always checked; any failure is the same `wrong` error with `triesLeft`. 5 failures in a row (one counter for everything) pause password sign-in for 15 minutes: 429 `paused` with `retryAfterSeconds`. Passkeys keep working.
  - The ways in carry a generation (`owner.cred_gen`), bumped by setup, adding a passkey and reset. A sign-in commits only if the generation it read is unchanged and its device is still paired and unexpired.
  - **The TOTP secret is stored unencrypted for now** (tagged `plain:`), behind the `SecretBox` interface. Step 4 brings the master key and swaps in an encrypting `SecretBox` that can still read `plain:` values; re-seal the row then.
- **First-time setup** in the app, unlocked by a one-time code from the server: `erid auth setup` prints a code like `R4T-9WX`, valid 10 minutes, stored hashed; a newer code replaces an unredeemed older one. It is refused once any way in exists.
  - Redeeming needs a paired device and binds the code to it. Wrong codes are counted in the database; the 5th drops every outstanding setup code (run `erid auth setup` again, which starts a fresh count). It opens a 15-minute window to finish.
  - Steps: optional passkey → password → authenticator (returns the `otpauth://` URI and the secret) → confirm a code.
  - Every step is staged on the setup row and re-checks "no ways in yet" inside its transaction. Confirm saves the passkey, password and authenticator in one transaction, uses up the code and issues a session.
- **Lost phone:** `erid auth reset-signin --keep <device-id>` (asks y/N) clears passkeys, password, authenticator and every session, and unpairs every device except the one kept, which must be paired and unexpired. Then `erid auth setup` again.
- **Sessions:** `__Host-erid_session` (32 random bytes stored hashed, HttpOnly, Secure, Path=/, SameSite=Strict), one per device. A session is valid only with its own device's cookie, while that device is still paired. It lasts 90 days from last use (refreshed at most every 5 minutes). Endpoints: list devices with session state, sign out one device, sign out this device, sign out everywhere (this device included). `auth.RequireSession` is the middleware other modules use; `auth.SessionFrom(ctx)` gives the session.
- **CSRF:** `auth.CSRF` wraps the whole server. Any POST/PUT/PATCH/DELETE needs `Origin` exactly equal to `ERID_ORIGIN` (missing is refused) and a JSON content type. Bodies with nothing to say send `{}`.
- **Client IP:** from `X-Forwarded-For` (last hop only) when the request comes from loopback (Caddy); otherwise the socket address.
- **Log:** `auth_attempts` records pairing requests and approvals, sign-ins and failures, setup codes, redeems and completions, sign-outs, removals and resets. It never holds a secret, code or password. A ticker (every 10 minutes) prunes expired sessions, devices, codes, and log rows older than 180 days.
- **API:** described in `api/openapi.yaml`; Go types generated into `server/api` (`make gen`).
- **Running the CLI on the server:** it needs the service's env and file access, e.g. `sudo -u erid sh -c 'set -a; . /etc/erid/erid.env; erid auth devices'`.

**Later**
- A "Recent sign-ins" list (the Devices board shows one; `auth_attempts` already holds the data), and asking again before changing a passkey or password.
- Removing a passkey, and changing the password, from Settings.
- Step-up auth for sensitive actions (viewing API keys, exporting data).
- Encrypting the TOTP secret (step 4, see above).

## Screens
- Locked: Sign in (passkey), Sign in (password and code: wrong-code and paused states), New device (pairing code), Settings › Devices and sign-in (with a "Lost phone" row pointing to the server reset), desktop sign-in.
- Locked 2026-12-10: first-time setup (setup code, create passkey, set password, authenticator QR and confirm code, done). A skipped passkey is added later under Settings › Devices › Ways in.

## Data
Migrations in `server/auth/migrations`; times are Unix seconds.
- `owner`: one row. WebAuthn user handle, password hash, sealed TOTP secret, last TOTP step, failure count, pause, credential generation, wrong setup codes.
- `devices` (ids never reused): hashed device token, user agent, IP, pairing code, its expiry and the client IP key that asked for it, paired time, sliding expiry.
- `passkeys`: credential ID, the `webauthn.Credential` as JSON, the device it was made on, last use.
- `sessions` (ids never reused): hashed token, device (unique), method, last use, expiry.
- `setup_codes`: hashed code, expiry, the device that redeemed it, and the staged passkey, password hash and TOTP secret until confirm.
- `auth_attempts`: time, event, ok, device, IP, a short non-secret detail.

## Tests
- Go tests (`server/auth`, `server/cmd/erid`) with an injected clock: pairing (create, approve, expiry, cap, unpaired refusal); setup (code expiry and one use, the atomic "no ways in" check, the full flow, no secrets in logs); reset keeping one device; password + code (success, generic failure, replayed code, lockout and its expiry); sessions (sliding expiry, sign out one and all, removed device, session on the wrong device); CSRF; client IP; a full WebAuthn registration and sign-in with a software P-256 authenticator; the CLI prompts; the review fixes (`review_test.go`: races with reset and removal, per-IP pairing limits and IPv6 /64, setup code budget, hash queue, read-only GET, id reuse, approving the shown device).
- Web: Vitest for the setup state machine, password pause and formatting (`packages/core`); `pnpm e2e` drives pairing, setup, passkey and password sign-in in Chromium with a virtual authenticator.
- Still to do: a manual check on the real phone and laptop.

## Done when (step 1)
- Phone and laptop paired and signed in at `erid.ajay-v11.tech`; a restore drill and a lost-phone drill both pass.

## Open questions
- None yet.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Every device must be paired first, and only from the server (`erid auth add-device <code>`); sign-in screens drafted.
- 2026-12-10 · Step 1 plan reviewed twice (Claude and GPT): setup needs a one-time server code; reset unpairs all but one device; lighter throttling since pairing already gates sign-in; Capacitor app will load the hosted origin.
- 2026-12-10 · Setup screens designed and locked; Devices shows the server reset instead of backup codes.
- 2026-12-10 · Building: server side done (tables, pairing, passkeys, password + TOTP with pause, setup, sessions, CSRF, CLI, pruning, tests); API in `api/openapi.yaml`. TOTP secret stored unencrypted behind `SecretBox` until step 4. Added: a 15-minute window to finish setup after redeeming, adding passkeys while signed in, 10–256 character passwords.
- 2026-12-10 · Review fixes: add-passkey bound to its live session; a credential generation voids in-flight sign-ins across a reset; pairing rate limited and capped per IP (`rate_limited`); 5 wrong setup codes drop them all; bounded, cancellable hash queue (`busy`); reset keeps only an unexpired device; `GET /api/auth/device` is read-only; real refusal reasons in the log; device and session ids never reused; `add-device` approves the device shown.
- 2026-12-10 · Web sign-in screens: pairing, first-time setup (code, passkey, password, authenticator QR, done), passkey and password + code sign-in (wrong and paused states from the API), an empty signed-in page and Settings › Devices and sign-in (live devices and ways in, sign out one or everywhere, add a passkey). Logic and hooks in `packages/core`, screens in `web/`, served from the binary by `server/webui`. "Recent" on Devices stays for later. Playwright e2e (`pnpm e2e`) covers the full flow.
