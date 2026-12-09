# Design board (local copy)

Live board: https://claude.ai/artifact/8Gsj29nrPv5LHdBWbamaX1 (Claude Design canvas).

- `project/` mirrors the board's files: one `.dc.html` per artboard plus `canvas.json`
  (layout and pages). The live board is the source of truth if they differ.
- `tools/genboards.py` + `tools/home-tpl.html` generate the four Home sky boards
  (dawn, midday, golden, night). Asset URLs are `/_blob/...` uploads on the board.
- `tools/build.py` validates boards against the canvas rules and assembles a publish folder.
- `tools/gensprites.mjs` generated the painted sprites via opencode + ChatGPT image gen.
- Specs: `../DESIGN-SPEC.md` (format, fixtures) and `../DESIGN-SPEC-v3.md` (current visual system).
