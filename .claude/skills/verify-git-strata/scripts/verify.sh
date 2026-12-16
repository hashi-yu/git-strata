#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../../../.." && pwd)"

usage() {
  cat <<'EOF'
Usage: verify.sh <command> [options]

Commands:
  launch   [--run-id <id>] [--repo <path>]   Build binary and seed isolated fixture repo
  doctor   --run-id <id>                     Read-only check of tools, binary, fixture, and evidence dir
  render   --run-id <id> [--variants <csv>]  Run git-strata CLI across variants and validate SVG XML
  capture  --run-id <id> [--variants <csv>]  Open rendered SVGs in an isolated Orca browser tab and screenshot PNGs
  cleanup  --run-id <id>                     Remove scratch build/fixture and close run browser tab (keeps evidence)

Default variants: earth,obsidian,atlas,stratigraphic,minimal
EOF
}

run_dir_for() { echo "/tmp/git-strata-verify-$1"; }
evidence_dir_for() { echo "/tmp/git-strata-evidence/$1"; }

build_fixture_repo() {
  local dir="$1"
  mkdir -p "$dir"
  git -C "$dir" init -q -b main
  git -C "$dir" config user.name "fixture-bot"
  git -C "$dir" config user.email "fixture@example.com"

  commit_at() {
    local ts="$1"
    local msg="$2"
    shift 2
    for spec in "$@"; do
      local rel="${spec%%=*}"
      local content="${spec#*=}"
      mkdir -p "$dir/$(dirname "$rel")"
      printf "%s\n" "$content" > "$dir/$rel"
    done
    git -C "$dir" add -A
    GIT_AUTHOR_DATE="$ts" GIT_COMMITTER_DATE="$ts" git -C "$dir" commit -q -m "$msg"
  }

  make_lines() {
    local prefix="$1"
    local count="$2"
    local i
    for ((i = 1; i <= count; i++)); do
      printf "%s line %03d\n" "$prefix" "$i"
    done
  }

  # 2025-05: Founding bedrock (day 1 fossils in src/renderer and legacy)
  commit_at "2025-05-10T10:00:00Z" "feat: initial bedrock" \
    "src/renderer/select.tsx=$(make_lines '// renderer bedrock' 80)" \
    "legacy/engine.go=$(make_lines '// legacy bedrock' 65)" \
    "src/main/app.go=$(make_lines '// main bedrock' 70)"

  # 2025-08: Second stratum + tests + docs
  commit_at "2025-08-15T10:00:00Z" "feat: add tests and docs" \
    "tests/e2e.go=$(make_lines '// e2e test' 95)" \
    "docs/guide.md=$(make_lines 'documentation line' 75)" \
    "src/main/router.go=$(make_lines '// main router' 110)"

  # 2025-11: Third stratum + src/cli
  commit_at "2025-11-20T10:00:00Z" "feat: add cli commands" \
    "src/cli/root.go=$(make_lines '// cli root' 120)" \
    "src/renderer/canvas.tsx=$(make_lines '// renderer canvas' 140)"

  # 2026-03: Fourth stratum + cloud
  commit_at "2026-03-18T10:00:00Z" "feat: add cloud deploy" \
    "cloud/stack.yaml=$(make_lines 'service: strata' 85)" \
    "src/shared/types.go=$(make_lines '// shared types' 110)"

  # 2026-07: Fifth stratum
  commit_at "2026-07-12T10:00:00Z" "feat: expand renderer and main" \
    "src/main/worker.go=$(make_lines '// main worker' 180)" \
    "src/renderer/theme.tsx=$(make_lines '// renderer theme' 150)"

  # 2026-10: Sixth stratum
  commit_at "2026-10-08T10:00:00Z" "feat: autumn milestone" \
    "src/main/planner.go=$(make_lines '// main planner' 210)" \
    "docs/arch.md=$(make_lines 'architecture note' 65)"

  # 2026-12 (within 14-day window of HEAD 2026-12-16):
  # Heavy churn on src/main (14 commits) and src/renderer (10 commits) -> Volcano + MagmaChamber
  # High fix ratio on src/cli (10 commits, 8 fix:) -> Fault
  # Active touches on tests, cloud, docs, src/shared -> SurveyRig, Cloud+PineGrove, PineGrove
  # Zero recent commits on legacy -> Glacier
  local d
  for d in $(seq 3 16); do
    local day
    day=$(printf "2026-12-%02dT12:00:00Z" "$d")
    commit_at "$day" "feat(main): iterate step $d" \
      "src/main/hot_$d.go=$(make_lines "// main hot $d" 30)"
  done

  for d in $(seq 6 15); do
    local day
    day=$(printf "2026-12-%02dT13:00:00Z" "$d")
    commit_at "$day" "feat(renderer): polish step $d" \
      "src/renderer/ui_$d.tsx=$(make_lines "// ui $d" 26)"
  done

  for d in $(seq 7 16); do
    local day
    day=$(printf "2026-12-%02dT14:00:00Z" "$d")
    local msg="fix(cli): patch flag edge case $d"
    if (( d <= 8 )); then
      msg="feat(cli): add option $d"
    fi
    commit_at "$day" "$msg" \
      "src/cli/cmd_$d.go=$(make_lines "// cli $d" 16)"
  done

  commit_at "2026-12-15T15:00:00Z" "test: refresh fixtures" \
    "tests/smoke.go=$(make_lines '// smoke test' 25)"
  commit_at "2026-12-15T16:00:00Z" "feat(cloud): update manifest" \
    "cloud/deploy.yaml=$(make_lines 'replicas: 2' 20)"
  commit_at "2026-12-16T15:00:00Z" "docs: update readme" \
    "docs/usage.md=$(make_lines 'usage line' 20)"
  commit_at "2026-12-16T16:00:00Z" "feat(shared): update schema" \
    "src/shared/schema.go=$(make_lines '// schema' 25)"
}

cmd_launch() {
  local run_id="run-$(date +%Y%m%d-%H%M%S)-$$"
  local target_repo=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --run-id) run_id="$2"; shift 2 ;;
      --repo) target_repo="$2"; shift 2 ;;
      *) echo "Unknown flag: $1" >&2; exit 2 ;;
    esac
  done

  local rdir edir
  rdir="$(run_dir_for "$run_id")"
  edir="$(evidence_dir_for "$run_id")"
  mkdir -p "$rdir" "$edir/svgs" "$edir/shots"

  local bin="$rdir/git-strata"
  (cd "$REPO_ROOT" && go build -o "$bin" ./cmd/git-strata)

  local repo_mode="fixture"
  local repo_path="$rdir/fixture-repo"
  local repo_title="fixture/git-strata-demo"
  if [[ -n "$target_repo" ]]; then
    repo_mode="external"
    repo_path="$(cd "$target_repo" && pwd)"
    repo_title="$(basename "$repo_path")"
  else
    build_fixture_repo "$repo_path"
  fi

  local rev
  rev="$(git -C "$REPO_ROOT" rev-parse --short HEAD 2>/dev/null || echo "dirty")"
  cat > "$rdir/state.env" <<EOF
RUN_ID='$run_id'
REPO_ROOT='$REPO_ROOT'
REPO_REV='$rev'
BINARY='$bin'
TARGET_REPO='$repo_path'
TARGET_TITLE='$repo_title'
REPO_MODE='$repo_mode'
EVIDENCE_DIR='$edir'
PAGE_ID=''
EOF

  echo "RUN_ID=$run_id"
  echo "RUN_DIR=$rdir"
  echo "EVIDENCE_DIR=$edir"
  echo "BINARY=$bin"
  echo "TARGET_REPO=$repo_path ($repo_mode)"
}

load_state() {
  local run_id="$1"
  local rdir
  rdir="$(run_dir_for "$run_id")"
  if [[ ! -f "$rdir/state.env" ]]; then
    echo "ERROR: run state not found for --run-id $run_id ($rdir/state.env)" >&2
    exit 1
  fi
  # shellcheck disable=SC1090
  source "$rdir/state.env"
}

cmd_doctor() {
  local run_id=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --run-id) run_id="$2"; shift 2 ;;
      *) echo "Unknown flag: $1" >&2; exit 2 ;;
    esac
  done
  [[ -n "$run_id" ]] || { echo "ERROR: --run-id required" >&2; exit 2; }
  load_state "$run_id"

  local ok=1
  echo "run_id: $RUN_ID"
  echo "repo_rev: $REPO_REV"
  if [[ -x "$BINARY" ]]; then
    echo "binary: OK ($("$BINARY" --version))"
  else
    echo "binary: MISSING ($BINARY)"
    ok=0
  fi
  if git -C "$TARGET_REPO" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    local commits files
    commits="$(git -C "$TARGET_REPO" rev-list --count HEAD)"
    files="$(git -C "$TARGET_REPO" ls-files | wc -l | tr -d ' ')"
    echo "target_repo: OK ($TARGET_REPO, $commits commits, $files files)"
  else
    echo "target_repo: INVALID ($TARGET_REPO)"
    ok=0
  fi
  if [[ -d "$EVIDENCE_DIR" && -w "$EVIDENCE_DIR" ]]; then
    echo "evidence_dir: OK ($EVIDENCE_DIR)"
  else
    echo "evidence_dir: NOT WRITABLE ($EVIDENCE_DIR)"
    ok=0
  fi
  if command -v orca >/dev/null 2>&1 && orca status --json >/dev/null 2>&1; then
    echo "orca_browser: OK"
  else
    echo "orca_browser: UNAVAILABLE (capture requires running Orca runtime)"
    ok=0
  fi
  if [[ "$ok" -eq 1 ]]; then
    echo "doctor: PASS"
    return 0
  fi
  echo "doctor: FAIL"
  return 1
}

variant_flags() {
  case "$1" in
    earth)         echo "--theme earth --scale elevation" ;;
    obsidian)      echo "--theme obsidian --scale elevation" ;;
    atlas)         echo "--theme atlas --scale elevation" ;;
    stratigraphic) echo "--theme earth --scale stratigraphic" ;;
    minimal)       echo "--theme earth --scale elevation --no-landmarks" ;;
    *) echo "ERROR: unknown variant '$1' (expected earth,obsidian,atlas,stratigraphic,minimal)" >&2; return 2 ;;
  esac
}

cmd_render() {
  local run_id=""
  local variants_csv="earth,obsidian,atlas,stratigraphic,minimal"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --run-id) run_id="$2"; shift 2 ;;
      --variants) variants_csv="$2"; shift 2 ;;
      *) echo "Unknown flag: $1" >&2; exit 2 ;;
    esac
  done
  [[ -n "$run_id" ]] || { echo "ERROR: --run-id required" >&2; exit 2; }
  load_state "$run_id"

  IFS=',' read -r -a variants <<< "$variants_csv"
  local log_file="$EVIDENCE_DIR/cli-log.txt"
  : > "$log_file"

  local v
  for v in "${variants[@]}"; do
    local flags
    flags="$(variant_flags "$v")"
    local out_svg="$EVIDENCE_DIR/svgs/${v}.svg"
    local cmd_str="$BINARY --repo \"$TARGET_REPO\" --title \"$TARGET_TITLE\" $flags --output \"$out_svg\""
    echo "\$ $cmd_str" >> "$log_file"
    # shellcheck disable=SC2086
    "$BINARY" --repo "$TARGET_REPO" --title "$TARGET_TITLE" $flags --output "$out_svg" 2>> "$log_file"
    local bytes
    bytes="$(wc -c < "$out_svg" | tr -d ' ')"
    echo "exit=0 bytes=$bytes path=$out_svg" >> "$log_file"
  done

  # Validate well-formed XML and build HTML contact sheet
  python3 - "$EVIDENCE_DIR" "$TARGET_TITLE" "${variants[@]}" <<'PY'
import html, json, os, sys, xml.etree.ElementTree as ET

edir = sys.argv[1]
title = sys.argv[2]
variants = sys.argv[3:]
cards = []
meta = []
for v in variants:
    p = os.path.join(edir, "svgs", f"{v}.svg")
    raw = open(p, "r", encoding="utf-8").read()
    root = ET.fromstring(raw)
    assert root.tag.endswith("svg"), f"{p} root is {root.tag}"
    meta.append({"variant": v, "svg": p, "bytes": len(raw.encode("utf-8"))})
    cards.append(f'<section class="card"><h2>{html.escape(v)}</h2><div class="svg-wrap"><img src="./svgs/{html.escape(v)}.svg" alt="{html.escape(v)}"></div></section>')

sheet = f"""<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>git-strata visual verification — {html.escape(title)}</title>
<style>
  *{{box-sizing:border-box}}
  body{{margin:0;padding:20px;background:#e5e7eb;color:#111827;font-family:system-ui,-apple-system,sans-serif}}
  h1{{margin:0 0 14px;font-size:18px}}
  .grid{{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}}
  .card{{background:#fff;border:1px solid #d1d5db;border-radius:10px;padding:12px}}
  .card h2{{margin:0 0 8px;font-size:13px;font-family:ui-monospace,monospace;text-transform:uppercase;color:#374151}}
  .svg-wrap img{{display:block;width:100%;height:auto}}
</style></head><body>
<h1>git-strata verification sheet — {html.escape(title)}</h1>
<div class="grid">{''.join(cards)}</div>
</body></html>"""

sheet_path = os.path.join(edir, "contact-sheet.html")
open(sheet_path, "w", encoding="utf-8").write(sheet)
open(os.path.join(edir, "manifest.json"), "w", encoding="utf-8").write(json.dumps({"title": title, "variants": meta, "contactSheet": sheet_path}, indent=2))
print(f"Rendered and XML-validated {len(variants)} variants -> {edir}")
PY
}

cmd_capture() {
  local run_id=""
  local variants_csv="earth,obsidian,atlas,stratigraphic,minimal"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --run-id) run_id="$2"; shift 2 ;;
      --variants) variants_csv="$2"; shift 2 ;;
      *) echo "Unknown flag: $1" >&2; exit 2 ;;
    esac
  done
  [[ -n "$run_id" ]] || { echo "ERROR: --run-id required" >&2; exit 2; }
  load_state "$run_id"

  IFS=',' read -r -a variants <<< "$variants_csv"
  local rdir
  rdir="$(run_dir_for "$run_id")"

  local page_id
  page_id="$(orca tab create --url "file://$EVIDENCE_DIR/contact-sheet.html" --json | python3 -c 'import json,sys; d=json.load(sys.stdin)["result"]; print(d.get("browserPageId") or d.get("pageId") or d.get("id") or "")')"
  if [[ -z "$page_id" ]]; then
    echo "ERROR: failed to create Orca browser tab" >&2
    exit 1
  fi
  # Persist PAGE_ID immediately so cleanup can close it even if a later step fails
  sed -i '' "s|^PAGE_ID=.*|PAGE_ID='$page_id'|" "$rdir/state.env"

  capture_url() {
    local url="$1"
    local dest="$2"
    orca goto --page "$page_id" --url "$url" --json >/dev/null
    orca wait --page "$page_id" --timeout 600 >/dev/null
    local src
    src="$(orca screenshot --page "$page_id" --format png --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["result"]["path"])')"
    cp "$src" "$dest"
    echo "captured: $dest"
  }

  capture_url "file://$EVIDENCE_DIR/contact-sheet.html" "$EVIDENCE_DIR/shots/contact-sheet.png"
  local v
  for v in "${variants[@]}"; do
    capture_url "file://$EVIDENCE_DIR/svgs/${v}.svg" "$EVIDENCE_DIR/shots/${v}.png"
  done

  orca tab close --page "$page_id" --json >/dev/null 2>&1 || true
  sed -i '' "s|^PAGE_ID=.*|PAGE_ID=''|" "$rdir/state.env"
  echo "All screenshots saved in $EVIDENCE_DIR/shots"
}

cmd_cleanup() {
  local run_id=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --run-id) run_id="$2"; shift 2 ;;
      *) echo "Unknown flag: $1" >&2; exit 2 ;;
    esac
  done
  [[ -n "$run_id" ]] || { echo "ERROR: --run-id required" >&2; exit 2; }
  local rdir
  rdir="$(run_dir_for "$run_id")"
  if [[ -f "$rdir/state.env" ]]; then
    # shellcheck disable=SC1090
    source "$rdir/state.env"
    if [[ -n "${PAGE_ID:-}" ]]; then
      orca tab close --page "$PAGE_ID" --json >/dev/null 2>&1 || true
    fi
  fi
  rm -rf "$rdir"
  echo "Cleaned scratch dir: $rdir (evidence preserved at $(evidence_dir_for "$run_id"))"
}

cmd="${1:-}"
if [[ -z "$cmd" || "$cmd" == "-h" || "$cmd" == "--help" ]]; then
  usage
  exit 0
fi
shift
case "$cmd" in
  launch)  cmd_launch "$@" ;;
  doctor)  cmd_doctor "$@" ;;
  render)  cmd_render "$@" ;;
  capture) cmd_capture "$@" ;;
  cleanup) cmd_cleanup "$@" ;;
  *) echo "Unknown command: $cmd" >&2; usage >&2; exit 2 ;;
esac
