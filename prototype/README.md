# Sky prototype (reference only)

**Status:** frozen, 8 Dec 2026. Not updated to the locked v4 design and not part of the app.

This was a throwaway built during the design phase to prove the **living sky**: a sky that follows the real sun and weather at your location. The look around it (paper-plane mascot, glass cards) is from the earlier v3 direction, which v4 replaced. For how screens should look, use the locked gallery: [`../design/locked/v1-2026-12-09/index.html`](../design/locked/v1-2026-12-09/index.html).

## What's worth keeping
These move into `web/` when Home is built (build step 3, Planning). Port them; don't copy the prototype's UI.

| File | What it does | Keep? |
|---|---|---|
| `src/astro.js` | Sun position and sun times from location and time (`suncalc`) | Yes |
| `src/sky.js` | WebGL sky gradient through the day: dawn, midday, golden hour, night (`ogl`) | Yes, as the base of the Home sky |
| `src/weather.js` | Current weather from Open-Meteo (free, no key) | Yes |
| `src/flyers.js` | Things crossing the sky on a 2D canvas: jets with contrails, birds, balloons, prop planes, meteors, fireflies. Painted sprites live in `public/sky/sprites/` | Yes, in a quieter form |
| `src/paperplane.js` | Paper-plane launch when a task is done | No (the paper-plane brand is retired; Rocky replaces it) |
| `src/main.js`, `src/styles.css`, `index.html` | Prototype UI, the debug panel and the font picker | No |

## Run it
```sh
pnpm i
npm run dev        # https://localhost:5180 and your LAN IP (self-signed cert)
npm run dev:http   # plain http://localhost:5180
```
- **Why HTTPS by default:** browsers only allow location on secure pages, and a phone on your network reaches the prototype through its LAN IP. With `dev:http`, location works on `localhost` only; elsewhere the sky uses its default location.
- **Accept the certificate on your phone:** open the Network URL and accept the warning once.
- **ngrok** hosts are allowed in `vite.config.js`, if you want to tunnel it.

## Debug panel
Add `?debug` to the URL (for example `https://localhost:5180/?debug`). It has:
- a time scrubber, to see the sky at any hour
- weather: live from Open-Meteo, or forced clear, cloudy, overcast or rain
- a font picker (the chosen pair, Gambetta + General Sans, is the default; your choice is saved in localStorage)

## Stack
Vite 8, `ogl` (WebGL), `suncalc`. No framework.
