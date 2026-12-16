# git-strata verification map

This directory is the maintained source for verifying the user-facing behavior of `git-strata`. Read this index before running verification, then follow the matching feature file.

## Baseline preconditions

- Start each run with `.claude/skills/verify-git-strata/scripts/verify.sh launch --run-id "$RUN_ID"` so the binary, fixture repo, and browser tab are isolated per run.
- Confirm `.claude/skills/verify-git-strata/scripts/verify.sh doctor --run-id "$RUN_ID"` exits `0` and prints `doctor: PASS`.
- Use the seeded deterministic fixture repo (`fixture/git-strata-demo`) unless a feature explicitly calls for an external repo via `--repo <path>`.
- Never reuse a leftover browser tab or binary from another run.

## Driving conventions

- Run CLI and browser capture through `.claude/skills/verify-git-strata/scripts/verify.sh` using the literal commands in each feature file.
- For custom CLI flags, source `/tmp/git-strata-verify-$RUN_ID/state.env` and invoke `"$BINARY"` directly.
- Always run `verify.sh cleanup --run-id "$RUN_ID"` after the run, including after failed runs.
- Keep proof artifacts in `/tmp/git-strata-evidence/$RUN_ID` intact after cleanup.

## Proof and skip reporting

- Capture both the CLI command + exit code (`cli-log.txt`) and the rendered browser PNG (`shots/*.png`).
- Visually inspect every captured PNG screenshot directly; XML parsing and exit code `0` alone are not visual proof.
- Record the feature ID, sub-feature ID, and `--run-id` with every report.
- If `orca status` is unavailable, report browser capture as blocked rather than claiming visual verification passed.

## Feature entry contract

Each feature file starts with an H1 title and one summary paragraph, followed by four H2 sections in order:

1. `Sub-features`
2. `How to get to it (user POV)`
3. `Driving it with verify-git-strata`
4. `Gotchas`

## Features

- [Theme gallery](./theme-gallery.md) covers `earth`, `obsidian`, and `atlas` SVG rendering, typography, contrast, and README light/dark readability.
- [Scale and order](./scale-and-order.md) covers `elevation` (`√LOC`) vs `stratigraphic` (`100%`) height modes and `size`/`oldest`/`name` column ordering.
- [Landmarks and diorama](./landmarks-diorama.md) covers all 8 Landmarks, the classification stamp, sky legend, and `--no-landmarks` minimal mode.
- [Sampling and CLI](./sampling-and-cli.md) covers stdout vs `--output`, deterministic stratified sampling, `--exact`, `--exclude`, and error exit codes.
