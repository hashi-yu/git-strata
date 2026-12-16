# Theme gallery

Theme gallery lets a user render the same Git repository in `earth` (light README), `obsidian` (dark README), and `atlas` (editorial geological survey) themes and verify readability, texture patterns, and contrast in a real browser.

## Sub-features

- `theme-earth` renders the warm light cross-section with mossy horizon stroke and sedimentary patterns.
- `theme-obsidian` renders the `#0D1117` dark canvas with mineral bands and luminance-adapted inline labels.
- `theme-atlas` renders the white survey-plate aesthetic with crisp dark contours and sharp corners.
- `theme-contact-sheet` displays all rendered themes side by side for visual diffing.

## How to get to it (user POV)

- Run `git-strata --theme earth --output earth.svg` in a terminal.
- Run `git-strata --theme obsidian --output obsidian.svg` in a terminal.
- Run `git-strata --theme atlas --output atlas.svg` in a terminal.
- Open the generated `.svg` files (or embed `earth` + `obsidian` in a GitHub README `<picture>` block) in a browser.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded.
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Render all three themes.** Run `.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID" --variants earth,obsidian,atlas`. Exit code `0`, `cli-log.txt` records all 3 commands with non-zero byte counts, and `manifest.json` lists valid XML SVGs.
- **Capture browser screenshots.** Run `.claude/skills/verify-git-strata/scripts/verify.sh capture --run-id "$RUN_ID" --variants earth,obsidian,atlas`. Exit code `0` and PNGs appear at `/tmp/git-strata-evidence/$RUN_ID/shots/{contact-sheet,earth,obsidian,atlas}.png`.
- **Inspect proof visually.** Open `contact-sheet.png`, `earth.png`, `obsidian.png`, and `atlas.png` directly. Confirm no text clipping in the header stamp or sky key pill, legible inline stratum labels on dark and light bands, intact module names on the X-axis, and aligned multi-row legend entries.
- **Cleanup and verify persistence.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"`. Confirm `/tmp/git-strata-verify-$RUN_ID` is removed while `/tmp/git-strata-evidence/$RUN_ID/shots/` retains all 4 PNGs.

## Gotchas

- Inspecting only the SVG source text misses font-width truncation (such as module names or stamp text overflowing their box); always inspect the rendered PNG.
- On `obsidian`, mid-tone amber/brown strata can lose contrast if luminance thresholds change; check inline labels on every band in `obsidian.png`.
- Browser screenshots require a running Orca runtime (`orca status --json`). If `doctor` fails on `orca_browser`, stop and report capture blocked instead of skipping visual inspection.
