# Erid — design, locked 9 Dec 2026

An offline copy of the 67 live design boards (46 at lock, plus the 5 sign-in boards added the same day, the 7 Wind & motion boards and 5 sign-in setup boards added on 2026-12-10, and the 4 Journal boards added on 2026-12-11). It needs no Claude and no network (Google Fonts links stay as they are; boards fall back to system fonts without them).

## Open it

Double-click `index.html`. It opens in Chrome from disk.

- Each section shows one page of boards in MANIFEST order. Click a board to open it full size in a new tab.
- Use **Dark / Light** at the top right to switch the board theme. Boards without a theme stay dark.
- To open one board directly, use `viewer/boards/<Name>.html`. Add `?theme=light` to the URL to see it light.

## Layout

- `boards/`: the locked source boards (`*.dc.html`) and `canvas.json`. The build never changes these.
- `assets/`: the fonts and images the boards use.
- `MANIFEST.tsv`: the live boards, in order (page, title, file).
- `viewer/runtime.js`: a small runtime that renders the boards. It stands in for the canvas `support.js`.
- `viewer/build.mjs`: generates `viewer/boards/*.html`, `viewer/boards.json` and `index.html`.
- `viewer/index.template.html`: the source for the gallery page. Edit this file, not `index.html`.
- `viewer/export.mjs`: the PNG exporter.
- `png/<page>/<Name>-dark.png` and `-light.png`: exported screenshots at 2x.

## Rebuild after editing a board

Edit `boards/<Name>.dc.html`. To add or remove a board, edit `MANIFEST.tsv`; its size comes from `boards/canvas.json`. Then run:

```sh
node viewer/build.mjs
```

The build needs Node 18 or newer and has no dependencies.

## Re-export the PNGs

```sh
node viewer/build.mjs
node viewer/export.mjs                      # every board
node viewer/export.mjs HomeMidday PhaseEnd  # only these boards
```

The exporter uses Playwright's Chromium. It looks for Playwright in `$PW_DIR/node_modules` first. If it can't find it there, it installs Playwright once into `<system temp>/erid-viewer-pw`, never into this folder. It serves this folder on `127.0.0.1` and waits 1.5 s on each board so animations settle. It then writes the PNGs and lists any board that logged errors or still shows `{{holes}}`.
