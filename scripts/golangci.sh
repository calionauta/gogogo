#!/usr/bin/env bash
# golangci.sh — the ONE way to run golangci-lint here, so local, CI, the hooks
# and the docs cannot disagree about the package set.
#
# Why this exists: `golangci-lint run ./...` is a trap, not merely slow. ./...
# includes cmd/desktop, whose Wails build needs webview CGO headers this host
# does not have, so the run dies with exactly ONE reported issue —
#
#     1 issues:
#     * typecheck: 1
#
# — and every other finding is lost. Because the bug also ABORTS analysis, a
# bare ./... run is not "complete plus one problem", it is "nothing plus a
# misleading total": measured here, `./...` reported 0 exhaustive findings while
# `web-packages.sh` reported 9. A run that looks like a verdict and is not.
#
# It printed the CI package list by hand in .github/workflows/ci.yml as
# `./cmd/web/ ./config/ ./features/... ./internal/... ./web/...`, a second copy
# of a contract whose only authority is scripts/web-packages.sh. A package
# added to features/ outside that glob (or one the shards move) would silently
# leave the lint gate. Now every caller runs this file.
#
# Deliberate: an empty package list is an ERROR. `set -e` plus an empty $pkgs
# used to mean `golangci-lint run` with no arguments — which is ./... again,
# the very thing this script exists to prevent.
#
# Usage: bash scripts/golangci.sh [golangci-lint args...]   (default: run)
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
pkgs=$(bash "$here/web-packages.sh")
if [ -z "${pkgs//[[:space:]]/}" ]; then
  echo "golangci.sh: web-packages.sh returned no packages — refusing to lint, because an" >&2
  echo "  empty argument list is 'golangci-lint run', i.e. ./..., which hides findings." >&2
  exit 2
fi

# No args means the ordinary `run`; a first arg that is not a subcommand is
# taken as a run argument, so `bash scripts/golangci.sh --fix` still works.
if [ "$#" -eq 0 ]; then
  set -- run
elif [ "${1#-}" != "$1" ]; then
  set -- run "$@"
fi

exec golangci-lint "$@" $pkgs
