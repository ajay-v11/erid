# 13 · Android app + widgets (client)

**Status:** planned · **Build step:** any time after 3 (the shell can come earlier) · **Folder:** `android/` (Capacitor project + Kotlin widgets) · **Depends on:** `web/`, `packages/core`, the server API, notify (for push)

## Purpose
Erid as a real Android app with its own home-screen widgets, without compromising on feel.

## Approach
- **Now:** Capacitor runs the `web/` UI inside a native Android app, with native plugins.
- **Widgets:** always native Kotlin (Jetpack Glance), whichever UI path is used.
- **Fallback:** if the feel isn't good enough once the app is built to a decent point, rewrite the phone UI in React Native (Expo). That's cheap because all logic lives in `packages/core` (see ARCHITECTURE §2).

## Features
**v1 (app shell)**
- Installable APK (sideloaded) with the Erid icon and the Rocky splash.
- Plugins:
  - push notifications (FCM)
  - biometric unlock (app, private space, key screens)
  - haptics on ticks and completions
  - share sheet: send text, a link or a photo to Erid as a journal moment or a task
  - status bar matched to the sky
- Background sync of today's data, so the app opens instantly and widgets stay fresh.
- Back button and Android gestures behave natively.

**Widgets (first set, to confirm)**
- **Today:** the next tasks with tick-off; the sky colour follows the time of day.
- **Journal:** "how was today?" opens the evening ritual; shows today's mood once logged.
- **Phase ring:** phase progress and days left.
- **Rocky:** Rocky with one line for today (needs main Rocky, build step 5).

**Later**
- Quick-capture tile in Quick Settings.
- Lock-screen and glanceable surfaces.
- Wear OS (maybe).

## Screens
- The widgets are not designed yet. Design them before building, in the v4 style.

## Open questions
- Which widgets and sizes come first?
- Keep the PWA install as a fallback, or Android app only?

## Changelog
- 2026-12-09 · Doc created. Decision: Capacitor + native widgets first; React Native (Expo) as the fallback if the feel isn't good enough.
