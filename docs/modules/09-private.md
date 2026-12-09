# 09 · Private space

**Status:** planned · **Build step:** 6 · **Package:** `server/private` · **Depends on:** core, auth

## Purpose
An encrypted, separately unlocked area for private notes, files, and private Rocky's chats and images.

## Features
**v1**
- Separate unlock: a passphrase or a second passkey. The key is derived per session, and it auto-locks after inactivity.
- Everything encrypted at rest: chats, images, notes, files.
- Private Rocky (see 07) lives here.
- Never mirrored to the vault, never in main Rocky's context, never in unencrypted backups.

**Later**
- Private notes and files browser.
- Panic lock, which locks it now from any screen.

## Screens
- Unlock, private home, private chat. Not designed yet.

## Data
- `private_blobs` (encrypted), with its own key check.

## Open questions
- What a forgotten passphrase means: data is unrecoverable by design, or a recovery key is kept offline.

## Changelog
- 2026-12-09 · Doc created.
- 2026-12-09 · Build order: private space and image generation (step 6) now come before Obsidian (step 7).
