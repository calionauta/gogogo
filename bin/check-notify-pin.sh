#!/bin/bash
# check-notify-pin.sh — docs/notify.md and docs/stack-tradeoffs.md quote what the
# embedded delivery engine costs and which engine it attaches to. Both statements
# are only true for the pinned module, and notify is pinned by COMMIT (it has no
# tags yet), so a `go get` bump can move it silently.
#
# Pure local check (grep on go.mod + docs): deterministic, no network, safe in
# pre-commit and CI alike. On mismatch it fails with the update procedure —
# re-measure the linked weight, re-read the notify CHANGELOG, adjust both docs.
set -uo pipefail

want=$(grep -E 'github\.com/danmestas/notify v' go.mod | head -n 1 | grep -oE 'v[0-9][0-9A-Za-z.+-]*' | head -n 1)
have=$(grep -E '^Pinned: notify v' docs/notify.md | head -n 1 | grep -oE 'v[0-9][0-9A-Za-z.+-]*' | head -n 1)

if [ -z "$want" ]; then
    echo "check-notify-pin: no notify require found in go.mod"
    exit 1
fi
if [ -z "$have" ]; then
    echo "check-notify-pin: no '^Pinned: notify v...' line in docs/notify.md"
    exit 1
fi
if [ "$want" != "$have" ]; then
    echo "check-notify-pin: go.mod pins $want but docs/notify.md claims $have"
    echo "  1. re-read the notify CHANGELOG between the two commits"
    echo "  2. re-measure the linked weight (see docs/notify.md, Cost)"
    echo "  3. update docs/notify.md and docs/stack-tradeoffs.md, move the pin"
    exit 1
fi
echo "check-notify-pin: docs/notify.md matches go.mod ($want)"
