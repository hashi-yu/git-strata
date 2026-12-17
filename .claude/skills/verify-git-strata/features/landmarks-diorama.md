# Landmarks and diorama

Landmarks and diorama places prioritized, capped focal Landmarks (`Volcano`, `Magma chamber`, `Fault`, `Geyser`, `Survey rig`, `Cornerstone`, `Fossil`, `Survey flag`) plus Biome groundcover (`Forest`, `Glacier`, `Cacti`, `Saplings`/`Sprouts`) onto the 3D terrain and front cutaway wall, and lets users disable them cleanly with `--no-landmarks`.

## Sub-features

- `diorama-playful` renders up to 4 focal Landmark kinds (applying per-kind caps), Biome groundcover, the rotated Biome stamp, sky scenery, and landmark legend notes.
- `diorama-minimal` (`--no-landmarks`) omits all Landmarks, groundcover, clouds/ridges/sun, and the Biome stamp, keeping only the sky gradient, 3D terrain, cutaway Strata, and 6-era age legend.
- `landmark-geometry` verifies Fault step drops, sliced primary Volcano conduits, Survey rig boreholes, and wall Fossils/Cornerstones integrate cleanly with the cutaway walls without colliding with text labels.

## How to get to it (user POV)

- Run `git-strata` (playful diorama with Landmarks enabled by default).
- Run `git-strata --no-landmarks` for a minimal terrain-and-Strata SVG.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded using the default fixture repo (which classifies as `TEMPERATE FOREST` and triggers `Fault` on `src/cli`, `Survey rig` on `tests`, `Fossil` on Day-1 files, and `Forest` groundcover).
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Render playful and minimal.** Run `.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID" --variants earth,minimal`.
- **Check SVG markers.** Inspect `/tmp/git-strata-evidence/$RUN_ID/svgs/earth.svg` for `diorama-fault`, `diorama-survey-rig`, and `diorama-fossil`, and confirm no `diorama-` classes appear in `minimal.svg`.
- **Capture and visually inspect.** Run `.claude/skills/verify-git-strata/scripts/verify.sh capture --run-id "$RUN_ID" --variants earth,minimal` and open `earth.png` and `minimal.png`. Confirm the dropped Fault block aligns with the plinth underside, the Survey rig borehole drills straight through the cutaway wall, Fossils sit cleanly inside deep strata, and labels never overlap Landmarks.
- **Verify Volcano, Geyser, Cornerstone, Flag, Glacier, and Cacti.** To exercise Biome-specific Landmarks not present on the `TEMPERATE FOREST` fixture, run `verify.sh launch --repo <path>` against `stablyai/orca` (`Volcano` + `Magma chamber` + `Cornerstone`), `jqlang/jq` (`Glacier`), `antirez/sds` (`Cacti`), and `git-strata` (`Survey flag` + `Cornerstone` + `Sprouts`).
- **Cleanup.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"` and verify screenshots remain in `/tmp/git-strata-evidence/$RUN_ID/shots/`.

## Gotchas

- No single repository triggers all Landmarks because Pioneer (`Geyser`, `Cornerstone`, `Survey flag`) and Mature (`Volcano`, `Fossil`, `Glacier`) Landmarks are mutually exclusive by age/Biome, and every chart caps focal Landmarks at 4 kinds.
- When a `Fault` lands on the rightmost column, verify that the right side wall drops by the same throw and does not leave a floating seam.
