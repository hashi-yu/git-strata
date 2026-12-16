# Landmarks and diorama

Landmarks and diorama places real-data geological markers (`Volcano`, `Magma chamber`, `Fault`, `Fossil`, `Survey rig`, `Pine grove`, `Cloud`, `Glacier`) and the repository classification stamp onto the cross-section, and lets users disable them cleanly with `--no-landmarks`.

## Sub-features

- `diorama-playful` renders all qualifying Landmarks, the rotated classification stamp, and the sky legend pill.
- `diorama-minimal` (`--no-landmarks`) omits all Landmarks, uses the compact header pill, and reduces sky reserve height.
- `landmark-coverage` verifies every Landmark kind renders cleanly without colliding with surface strokes or axis labels.

## How to get to it (user POV)

- Run `git-strata` (playful diorama with Landmarks enabled by default).
- Run `git-strata --no-landmarks` for a minimal strata-only SVG.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded using the default fixture repo (which seeds churn for Volcano + Magma, high `fix:` ratio for Fault, Day-1 files for Fossils, `tests` for Survey rig, `cloud` for Cloud + Pine grove, `docs` for Pine grove, and dormant `legacy` for Glacier).
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Render playful and minimal.** Run `.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID" --variants earth,minimal`.
- **Check SVG markers.** Inspect `/tmp/git-strata-evidence/$RUN_ID/svgs/earth.svg` for `diorama-volcano`, `diorama-magma-chamber`, `diorama-fault`, `diorama-fossil`, `diorama-survey-rig`, `diorama-cloud`, `diorama-pine-grove`, and `diorama-glacier`, and confirm none of those classes appear in `minimal.svg`.
- **Capture and visually inspect.** Run `.claude/skills/verify-git-strata/scripts/verify.sh capture --run-id "$RUN_ID" --variants earth,minimal` and open `earth.png` and `minimal.png`. Confirm every Landmark sits on the matching module slope or bedrock floor without clipping or unreadable overlaps.
- **Cleanup.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"` and verify screenshots remain in `/tmp/git-strata-evidence/$RUN_ID/shots/`.

## Gotchas

- An external repository may not trigger all 8 Landmarks (for example, an active monorepo often has no dormant `Glacier` module). Use the default seeded fixture to verify full Landmark coverage, and an external repo like `stablyai/orca` to verify real-world density.
- `Magma chamber` and `Fault` span from surface to bedrock; check short columns to verify they do not invert or draw outside the clipped plot area.
