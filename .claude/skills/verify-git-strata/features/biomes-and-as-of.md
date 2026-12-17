# Biomes and reference date

Biomes and reference date verifies that `git-strata` classifies repositories into the 5 Biomes (`ARID BADLANDS`, `YOUNG MEADOW`, `ALPINE HIGHLAND`, `ACTIVE VOLCANO`, `TEMPERATE FOREST`), renders the universal 6-era age scale (with real-date Ribbons on young repos), and respects `--as-of` (`today`, `head`, or `YYYY-MM-DD`).

## Sub-features

- `biome-classification` classifies repositories according to the ordered rules (idle days -> young meadow -> alpine 3y+ share -> volcanic recent churn -> temperate fallback) and stamps the Biome and reason in the top-right badge.
- `as-of-reference-date` shifts age calculations and dormancy (`ARID BADLANDS`) when `--as-of` is set to `head` or a fixed `YYYY-MM-DD` date, and prints `as of YYYY-MM-DD` in the subtitle.
- `universal-age-scale-and-ribbons` keeps the 6 fixed eras in the bottom legend (faint when absent) and subdivides active young bands into real ISO weeks or 2-week/month Ribbons only when surviving dates span at least 7 days.

## How to get to it (user POV)

- Run `git-strata` (defaults to `--as-of today` in UTC).
- Run `git-strata --as-of head` to anchor ages to the `HEAD` commit date.
- Run `git-strata --as-of 2026-12-17` for reproducible builds or backdating tests.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded (or launched with `--repo <path>` for an external repository).
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Verify default fixture Biome and fixed date.** Run `.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID" --variants earth` and confirm `earth.svg` contains `TEMPERATE FOREST` and `as of 2026-12-17`.
- **Verify `--as-of` dormancy shift.** Source `/tmp/git-strata-verify-$RUN_ID/state.env` and run `"$BINARY" --repo "$TARGET_REPO" --as-of 2027-07-01 --output "$EVIDENCE_DIR/svgs/arid.svg"`. Confirm `arid.svg` classifies as `ARID BADLANDS` (idle >= 180 days) and shows `as of 2027-07-01`.
- **Verify `--as-of head` determinism.** Run `"$BINARY" --repo "$TARGET_REPO" --as-of head --output "$EVIDENCE_DIR/svgs/head-a.svg"` and `"$BINARY" --repo "$TARGET_REPO" --as-of head --output "$EVIDENCE_DIR/svgs/head-b.svg"`, then `diff -u`. Exit code `0` with empty diff and subtitle matches the `HEAD` commit day (`2026-12-16` on the default fixture).
- **Inspect visually across external Biomes.** When changing Biome visuals, run `verify.sh launch --repo <path>` against representative repos (for example `stablyai/orca` for `ACTIVE VOLCANO`, `jqlang/jq` for `ALPINE HIGHLAND`, `antirez/sds` for `ARID BADLANDS`, `git-strata` for `YOUNG MEADOW`) and inspect rendered PNGs.
- **Cleanup.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"` and verify saved SVGs remain in `/tmp/git-strata-evidence/$RUN_ID/svgs/`.

## Gotchas

- The default seeded fixture spans 19 months with ~40 recent commits, so it classifies as `TEMPERATE FOREST` on `2026-12-17`. Use `--as-of` shifts or external repos to verify `ACTIVE VOLCANO`, `ALPINE HIGHLAND`, `ARID BADLANDS`, and `YOUNG MEADOW`.
- A 1-day-old repository (all surviving lines within 7 days) must show a single bright `Topsoil` band without synthetic Ribbons.
