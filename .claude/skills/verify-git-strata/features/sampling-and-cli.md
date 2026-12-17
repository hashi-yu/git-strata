# Sampling and CLI

Sampling and CLI covers stdout vs `--output` file writing, deterministic stratified sampling on large repositories, `--exact` full scans, `--exclude` filtering, and clear non-zero exit codes on invalid flags or non-Git paths.

## Sub-features

- `cli-stdout-and-file` writes identical SVG bytes to stdout (`git-strata`) and `--output` (`-o`).
- `cli-deterministic-sampling` produces byte-identical SVG output across repeated runs and worker counts with `--max-files` below the eligible file count and displays the sampled subtitle note.
- `cli-exact-and-exclude` scans all files under `--exact` and drops matching paths under repeatable `--exclude`.
- `cli-error-handling` exits with code `2` on invalid flags/enum values (including invalid `--theme` or `--as-of`) and code `1` on non-Git directories.

## How to get to it (user POV)

- Run `git-strata > strata.svg` or `git-strata -o strata.svg`.
- Run `git-strata --max-files 10` to sample deterministically or `--exact` to force a full scan.
- Run `git-strata --exclude docs --exclude '*.yaml'` to omit directories or globs.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded.
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Check stdout vs file parity.** Source `/tmp/git-strata-verify-$RUN_ID/state.env`. Run `"$BINARY" --repo "$TARGET_REPO" --as-of 2026-12-17 > "$EVIDENCE_DIR/svgs/stdout.svg"` and `"$BINARY" --repo "$TARGET_REPO" --as-of 2026-12-17 -o "$EVIDENCE_DIR/svgs/file.svg"`, then `diff -u "$EVIDENCE_DIR/svgs/stdout.svg" "$EVIDENCE_DIR/svgs/file.svg"`. Exit code `0` with empty diff.
- **Check deterministic sampling.** Run `"$BINARY" --repo "$TARGET_REPO" --as-of 2026-12-17 --max-files 12 --workers 1 -o "$EVIDENCE_DIR/svgs/sample-a.svg"` and `"$BINARY" --repo "$TARGET_REPO" --as-of 2026-12-17 --max-files 12 --workers 8 -o "$EVIDENCE_DIR/svgs/sample-b.svg"`, then `diff -u "$EVIDENCE_DIR/svgs/sample-a.svg" "$EVIDENCE_DIR/svgs/sample-b.svg"`. Exit code `0`, empty diff, and SVG subtitle contains `files sampled`.
- **Check exclude filter.** Run `"$BINARY" --repo "$TARGET_REPO" --as-of 2026-12-17 --exclude docs -o "$EVIDENCE_DIR/svgs/no-docs.svg"` and verify `<title>docs ` does not appear in `no-docs.svg`.
- **Check error exit codes.** Run `"$BINARY" --theme bogus` (expect exit code `2`), `"$BINARY" --as-of not-a-date` (expect exit code `2`), and `"$BINARY" --repo /tmp` (expect exit code `1`).
- **Cleanup.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"` and verify saved SVGs remain in `/tmp/git-strata-evidence/$RUN_ID/svgs/`.

## Gotchas

- Never use `--max-files` smaller than the number of modules if you expect every module to appear; tight budgets allocate round-robin by largest module first and can omit tiny modules.
- Running `--exact` on a 40k+ file monorepo takes 10+ minutes; use the fixture repo or a small `--max-files` budget for fast verification runs.
- Always pass an explicit `--as-of` when comparing byte-identical diffs across midnight UTC.
