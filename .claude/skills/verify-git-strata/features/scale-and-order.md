# Scale and order

Scale and order lets a user switch column height between `elevation` (`√LOC`, default) and `stratigraphic` (`100%`) and reorder X-axis modules by `size`, `oldest`, or `name`.

## Sub-features

- `scale-elevation` scales module height by `√LOC` with organic undulation and sky headroom, showing `√LOC` on the left axis.
- `scale-stratigraphic` normalizes every module column to `100%` age composition so small modules remain readable, showing `100%` on the left axis.
- `order-variants` sorts columns by `size` (largest left), `oldest` (earliest fossil left), or `name` (alphabetical).

## How to get to it (user POV)

- Run `git-strata --scale elevation --order size` (default).
- Run `git-strata --scale stratigraphic` to compare age composition across small and large modules.
- Run `git-strata --order oldest` or `git-strata --order name` to reorder columns.

## Driving it with verify-git-strata

Preconditions:

- `verify.sh launch --run-id "$RUN_ID"` succeeded.
- `verify.sh doctor --run-id "$RUN_ID"` reports `doctor: PASS`.

- **Render elevation and stratigraphic.** Run `.claude/skills/verify-git-strata/scripts/verify.sh render --run-id "$RUN_ID" --variants earth,stratigraphic`. Both SVGs validate as XML.
- **Render order variants.** Source `/tmp/git-strata-verify-$RUN_ID/state.env` and run `"$BINARY" --repo "$TARGET_REPO" --order oldest --output "$EVIDENCE_DIR/svgs/order-oldest.svg"` and `"$BINARY" --repo "$TARGET_REPO" --order name --output "$EVIDENCE_DIR/svgs/order-name.svg"`. Confirm `data-col` ordering in XML matches oldest-first and alphabetical order.
- **Capture and inspect screenshots.** Run `.claude/skills/verify-git-strata/scripts/verify.sh capture --run-id "$RUN_ID" --variants earth,stratigraphic` and open `earth.png` and `stratigraphic.png`. Confirm `earth.png` displays the `√LOC` slope from largest module downward and `stratigraphic.png` fills the vertical profile across all columns with `100%` on the Y-axis.
- **Cleanup.** Run `.claude/skills/verify-git-strata/scripts/verify.sh cleanup --run-id "$RUN_ID"` and verify screenshots remain in `/tmp/git-strata-evidence/$RUN_ID/shots/`.

## Gotchas

- In `stratigraphic` mode, volcanoes and trees sit close to the top of the plot box; inspect `stratigraphic.png` to confirm smoke plumes do not clip at the plot top border.
- Comparing only 1-module repos makes `elevation` and `stratigraphic` look nearly identical; always verify on the multi-module fixture or a real multi-directory repo.
