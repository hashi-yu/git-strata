# git-strata

Generate a geological cross-section SVG from surviving Git line ages (`git blame`) and recent repository activity (`git log`). Zero external dependencies; requires Go and `git`.

## Build and run

```sh
go build ./cmd/git-strata
./git-strata > strata.svg
```

Generate light and dark themes for a GitHub README:

```sh
./git-strata --theme earth --output strata-light.svg
./git-strata --theme obsidian --output strata-dark.svg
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

Repositories up to `--max-files` eligible files (default `2000`) run an exact scan across every file. Larger repositories switch to deterministic stratified sampling by path hash, scaling each module by its byte ratio and noting the sample count in the SVG subtitle. Pass `--exact` to scan every eligible file.

## Terminology

See [GLOSSARY.md](GLOSSARY.md) for the canonical terms used for strata, Landmarks, display modes, and scan modes.
