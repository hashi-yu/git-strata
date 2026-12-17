# Theme gallery

Theme gallery lets a user render the same Git repository as a 3D isometric Biome diorama in `earth` (light README), `obsidian` (dark README with night sky), and `atlas` (white geological survey plate) and verify readability, facet shading, and contrast in a real browser.

## Sub-features

- `theme-earth` renders the warm daylight diorama card with biome sky, sunlit facets, and geological bedding patterns.
- `theme-obsidian` renders the `#0D1117` dark canvas with night sky (stars, moon or blood moon, aurora in Alpine), mineral strata palette, and luminance-adapted inline labels.
- `theme-atlas` renders the white survey-plate aesthetic with muted cartographic colors and crisp stratum contact lines.
- `theme-contact-sheet` displays `earth`, `obsidian`, `atlas`, and `minimal` side by side via `<img>` tags so `<defs>` IDs stay isolated.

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
- **Inspect proof visually.** Open `contact-sheet.png`, `earth.png`, `obsidian.png`, and `atlas.png` directly. Confirm no text clipping in the Biome stamp or header subtitle, legible inline stratum labels on dark and light bands, clean front-wall and right-depth labels, and an aligned 6-era bottom legend bar.
- **Cleanup and verify persistence.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"`. Confirm `/tmp/git-strata-verify-$RUN_ID` is removed while `/tmp/git-strata-evidence/$RUN_ID/shots/` retains all 4 PNGs.

## Gotchas

- Inspecting only the SVG source text misses font-width truncation (such as module names, peak labels, or Biome stamp text overflowing their box); always inspect the rendered PNG.
- On `obsidian`, mid-tone amber/ochre strata can lose contrast if luminance thresholds change; check inline labels on every band in `obsidian.png`.
- Browser screenshots require a running Orca runtime (`orca status --json`). If `doctor` fails on `orca_browser`, stop and report capture blocked instead of skipping visual inspection.
