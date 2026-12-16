# git-strata

Your codebase has a geology. `git-strata` reads surviving line ages from `git blame` and recent commit activity from `git log`, then renders a geological cross-section SVG for your README. Zero external dependencies; requires Go and `git`.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="./docs/examples/orca-obsidian.svg">
  <img alt="Code strata of stablyai/orca" src="./docs/examples/orca-earth.svg">
</picture>

*Example generated from `stablyai/orca` (47.3k eligible files, 33.5k commits, 2,000-file deterministic stratified sample in ~25 seconds).*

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

Generate matching light and dark SVGs for a GitHub README:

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

## Flags

| Flag | Default | Meaning |
|---|---|---|
| `--repo` | `.` | Path to a Git working tree |
| `--output`, `-o` | stdout | Write SVG to a file path |
| `--theme` | `earth` | Palette and background (`earth`, `obsidian`, `atlas`) |
| `--scale` | `elevation` | Column height mode (`elevation` for `√LOC`, `stratigraphic` for `100%`) |
| `--order` | `size` | Column order (`size`, `oldest`, `name`) |
| `--buckets` | `auto` | Stratum time granularity (`auto`, `year`, `quarter`, `month`, `week`) |
| `--no-landmarks` | `false` | Hide Landmarks, classification stamp, and sky legend (`minimal` mode) |
| `--exact` | `false` | Blame every eligible file instead of sampling large repositories |
| `--max-files` | `2000` | Deterministic stratified sampling cap (`0` disables sampling) |
| `--workers` | `min(2*CPU, 16)` | Parallel `git blame` worker count |
| `--max-kb` | `256` | Skip files larger than this size in KiB |
| `--window-days` | `14` | Recent activity window ending at `HEAD` |
| `--exclude` | none | Repeatable glob or substring exclusion pattern |
| `--title` | repo folder name | Override the SVG title |
| `--width` | `960` | Output SVG width in pixels |
| `--version` | `false` | Print version and exit |

## How large repositories stay fast

Repositories up to `--max-files` eligible files (default `2000`) run an exact scan across every file. Larger repositories switch to deterministic stratified sampling by path hash, scaling each module by its byte ratio and noting the sample count in the SVG subtitle. Repeated runs on the same commit produce byte-identical SVGs. Pass `--exact` to scan every eligible file.

## Terminology

See [GLOSSARY.md](GLOSSARY.md) for the canonical terms used for strata, Landmarks, display modes, and scan modes.

## License

[MIT](LICENSE)
