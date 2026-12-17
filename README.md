# git-strata

Your codebase has a geology, and a biome. `git-strata` reads surviving line ages from `git blame` and recent commit history from `git log`, then renders a 3D isometric geological diorama SVG for your README. Zero external dependencies; requires Go and `git`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/orca-obsidian.svg">
  <img alt="Code strata of stablyai/orca (ACTIVE VOLCANO)" src="./docs/examples/orca-earth.svg">
</picture>

*Example generated from `stablyai/orca` (`ACTIVE VOLCANO`, 47.3k eligible files, 33.5k commits, 2,000-file deterministic stratified sample in ~25 seconds).*

## This repository's strata

Generated directly from `hashi-yu/git-strata` (`YOUNG MEADOW` — automatically switches between `earth` and `obsidian` with your GitHub theme):

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/git-strata-obsidian.svg">
  <img alt="Code strata of hashi-yu/git-strata (YOUNG MEADOW)" src="./docs/examples/git-strata-earth.svg">
</picture>

## Five Biomes, one world per repository

`git-strata` is a playful diorama generator rather than a strict analytics dashboard. It uses your repository's Git history as DNA: a universal 6-era age palette (`6y+` Precambrian rock to `<1mo` Topsoil), an absolute elevation curve so large repos stand taller than small ones, and deterministic repo-seeded skies and horizons so even two repositories in the same Biome (`jqlang/jq` and `BurntSushi/ripgrep`) grow their own world.

| Biome | Trigger | Real repository example |
|---|---|---|
| **ACTIVE VOLCANO** | `>=50%` of lines under 6 months and `>=300` commits in 90 days | `stablyai/orca` (top) |
| **YOUNG MEADOW** | Repository span under 90 days and under 10,000 lines | `hashi-yu/git-strata` (above) |
| **TEMPERATE FOREST** | Active multi-era repository without extreme churn or dormancy | `charmbracelet/bubbletea` |
| **ALPINE HIGHLAND** | `>=50%` of surviving lines are 3+ years old | `jqlang/jq`, `BurntSushi/ripgrep` |
| **ARID BADLANDS** | No commits in 180+ days | `antirez/sds` |

<table>
  <tr>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/bubbletea-obsidian.svg">
        <img alt="charmbracelet/bubbletea — TEMPERATE FOREST" src="./docs/examples/bubbletea-earth.svg">
      </picture>
    </td>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/jq-obsidian.svg">
        <img alt="jqlang/jq — ALPINE HIGHLAND" src="./docs/examples/jq-earth.svg">
      </picture>
    </td>
  </tr>
  <tr>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/sds-obsidian.svg">
        <img alt="antirez/sds — ARID BADLANDS" src="./docs/examples/sds-earth.svg">
      </picture>
    </td>
    <td>
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/ripgrep-obsidian.svg">
        <img alt="BurntSushi/ripgrep — ALPINE HIGHLAND" src="./docs/examples/ripgrep-earth.svg">
      </picture>
    </td>
  </tr>
</table>

## Install

```sh
go install github.com/hashi-yu/git-strata/cmd/git-strata@latest
```

Or build from source:

```sh
go build ./cmd/git-strata
./git-strata > strata.svg
```

## Usage

Generate matching light (`earth`) and dark (`obsidian`) SVGs for a GitHub README:

```sh
git-strata --theme earth --output strata-light.svg
git-strata --theme obsidian --output strata-dark.svg
```

Embed both in Markdown with `<picture>`:

```html
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./strata-dark.svg">
  <img alt="Code strata" src="./strata-light.svg">
</picture>
```

For reproducible CI or archive snapshots, pin the reference date with `--as-of`:

```sh
git-strata --as-of head --theme earth --output strata-light.svg
git-strata --as-of 2026-12-17 --theme obsidian --output strata-dark.svg
```

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | `.` | Path to a Git working tree |
| `--output`, `-o` | stdout | Write SVG to a file path |
| `--theme` | `earth` | Palette and sky mood (`earth`, `obsidian`, `atlas`) |
| `--as-of` | `today` | Reference date in UTC (`today`, `head`, or `YYYY-MM-DD`) |
| `--no-landmarks` | `false` | Render only terrain and Strata (`minimal` mode) |
| `--exact` | `false` | Blame every eligible file instead of sampling large repositories |
| `--max-files` | `2000` | Deterministic stratified sampling cap (`0` disables sampling) |
| `--workers` | `min(2*CPU, 16)` | Parallel `git blame` worker count |
| `--max-kb` | `256` | Skip files larger than this size in KiB |
| `--exclude` | none | Repeatable glob or substring exclusion pattern |
| `--title` | repo folder name | Override the SVG title |
| `--width` | `830` | Output SVG width in pixels |
| `--version` | `false` | Print version and exit |

## Landmarks

Focal Landmarks are placed from real Git signals in priority order and capped at **4 distinct kinds per chart** so the diorama stays legible:

- **Volcano + Magma chamber** (max 2 cones, 1 sliced magma cutaway): hottest modules in an `ACTIVE VOLCANO` repo.
- **Fault** (max 1): dropped block where a module has `>=10` commits in 30 days and `>=55%` `fix:` messages.
- **Geyser** (max 1): busiest module in a young (`7d–1y`) non-volcanic repo.
- **Survey rig** (max 1): drilling tower and borehole on a test module (`tests`, `testdata`, `spec`, etc.).
- **Cornerstone** (max 1, repos `<1y`) or **Fossil** (max 2, repos `>=1y`): oldest surviving lines along the front cutaway wall.
- **Survey flag** (max 1): highest peak in a `YOUNG MEADOW` repo.

Ambient groundcover (`Forest`, `Glacier`, `Cacti`, `Saplings`/`Sprouts`) dresses each Biome without taking focal Landmark slots.

## How large repositories stay fast

Repositories up to `--max-files` eligible files (default `2000`) run an exact scan across every file. Larger repositories switch to deterministic stratified sampling by path hash, scaling each module by its byte ratio and noting the sample count in the SVG subtitle. Repeated runs on the same commit and `--as-of` date produce byte-identical SVGs. Pass `--exact` to scan every eligible file.

## Terminology

See [GLOSSARY.md](GLOSSARY.md) for the canonical terms used for Biomes, Strata, Ribbons, Landmarks, themes, and scan modes.

## License

[MIT](LICENSE)
