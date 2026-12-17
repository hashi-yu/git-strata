---
name: verify-git-strata
description: "Build git-strata, render multi-theme 3D Biome SVG variants against an isolated fixture or real Git repo, capture browser PNG screenshots via Orca, and verify CLI/visual behavior after design or rendering changes."
disable-model-invocation: true
---

# Verify git-strata

Drive the compiled `git-strata` Go CLI and inspect its rendered 3D isometric Biome SVG output in a real browser across themes (`earth`, `obsidian`, `atlas`) and diorama modes (`playful`, `minimal`).

Before driving a feature, read [features/README.md](features/README.md) and the matching feature file.

## Launch

Build the binary from the current checkout and create an isolated verification run directory with a deterministic multi-month, multi-module fixture repository:

```sh
RUN_ID="design-$(date +%H%M%S)"
.claude/skills/verify-git-strata/scripts/verify.sh launch --run-id "$RUN_ID"
```

To verify against an external repository instead of the deterministic fixture (for example, a local clone of `stablyai/orca`, `jqlang/jq`, or `antirez/sds`):

```sh
.claude/skills/verify-git-strata/scripts/verify.sh launch --run-id "$RUN_ID" --repo /path/to/repo
```

Ready means `launch` exits `0`, prints `RUN_ID`, `BINARY`, `TARGET_REPO`, and `EVIDENCE_DIR`, and `doctor` reports `doctor: PASS`. Scratch build state lives in `/tmp/git-strata-verify-$RUN_ID`; proof artifacts live in `/tmp/git-strata-evidence/$RUN_ID`. Multiple runs with distinct `--run-id` values do not share files or browser tabs.

## Doctor

Run this read-only check before driving or whenever anything looks off:

```sh
.claude/skills/verify-git-strata/scripts/verify.sh doctor --run-id "$RUN_ID"
```

`doctor` checks:
- The built `git-strata` binary exists, is executable, and prints its version (`--version`).
- `TARGET_REPO` is a valid Git working tree with commit count and file count.
- `EVIDENCE_DIR` exists and is writable.
- `orca status --json` succeeds so browser screenshot capture can run.

Do not continue to `capture` if `doctor` exits non-zero.

## Drive

Render SVGs and validate well-formed XML across the default variant set (`earth,obsidian,atlas,minimal`), or pass `--variants` for a subset:

```sh
.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID"
```

Open the rendered contact sheet and each variant SVG in an isolated Orca browser tab and capture PNG screenshots:

```sh
.claude/skills/verify-git-strata/scripts/verify.sh capture --run-id "$RUN_ID"
```

For custom flag combinations (such as `--as-of head`, `--as-of YYYY-MM-DD`, `--exact`, `--width`, or `--exclude`), invoke the built binary directly from the run directory:

```sh
source "/tmp/git-strata-verify-$RUN_ID/state.env"
"$BINARY" --repo "$TARGET_REPO" --theme obsidian --as-of head --output "$EVIDENCE_DIR/svgs/custom.svg"
```

## Evidence

Proof artifacts are stored under `/tmp/git-strata-evidence/$RUN_ID/`:

- `svgs/<variant>.svg` — raw SVG files written by the compiled CLI binary.
- `contact-sheet.html` — side-by-side comparison page embedding all rendered SVGs via `<img>`.
- `shots/contact-sheet.png` and `shots/<variant>.png` — real browser PNG screenshots captured via Orca.
- `cli-log.txt` — exact CLI commands, stderr, exit codes, and output byte counts.
- `manifest.json` — variant inventory and paths.

Proof standards:
- Exercise the compiled `git-strata` binary, never unit-test helpers or mocked render calls.
- Open every captured PNG screenshot directly with your file-reading tool and inspect text contrast, label truncation, clipping, 6-era age legend alignment, Fault wall seams, and Landmark placement. Do not declare visual success from XML validity or exit code alone.
- Verify side effects alongside visual output: check output file existence, non-zero byte size, well-formed XML, and byte-identical determinism across repeated runs when testing sampling or CLI behavior.

## Cleanup

Tear down the temporary binary, fixture repository, and any open Orca browser tab created by this run:

```sh
.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"
```

Cleanup deletes only `/tmp/git-strata-verify-$RUN_ID` and closes only the `PAGE_ID` recorded in that run's `state.env`. Never kill `orca` or browser processes by name. Proof artifacts in `/tmp/git-strata-evidence/$RUN_ID` survive cleanup; verify they remain present after running `cleanup`.

## Helpers

- [scripts/verify.sh](scripts/verify.sh) — executable harness supporting `launch`, `doctor`, `render`, `capture`, and `cleanup`. Run `.claude/skills/verify-git-strata/scripts/verify.sh --help` for full syntax.
