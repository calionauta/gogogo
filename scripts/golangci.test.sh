#!/usr/bin/env bash
# Contract test for scripts/golangci.sh.
#
# The script exists because `golangci-lint run ./...` hides findings instead of
# reporting them (cmd/desktop cannot load without the Wails webview headers, and
# the failure swallows every other result). A gate whose job is "report what is
# wrong" is only useful if its failure modes are themselves loud, so the test
# pins the three ways it must refuse or run:
#
#   1. an empty package list must be an ERROR, not `golangci-lint run` (which is
#      ./... again — the exact bug this script prevents);
#   2. it must pass the package list through to golangci-lint;
#   3. bare invocation must mean `run`.
#
# A fake golangci-lint on PATH records its argv, so this asserts on what the
# real tool would have received without needing the real tool.
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="${here}/golangci.sh"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fails=0
report() { # want_exit, description, [detail]
  local want="$1" desc="$2" got="$3"
  if [ "$got" -ne "$want" ]; then
    printf 'FAIL  %s\n        exit %s, want %s\n' "$desc" "$got" "$want"
    fails=$((fails + 1))
  else
    printf 'ok    %s\n' "$desc"
  fi
}

# A golangci-lint stand-in that writes its argv, one arg per line.
mkdir -p "$tmp/bin"
cat >"$tmp/bin/golangci-lint" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$@" >"$STUB_LOG"
STUB
chmod +x "$tmp/bin/golangci-lint"

# A web-packages.sh stand-in, so the test does not depend on this checkout's
# real package list.
mkdir -p "$tmp/scripts"
cat >"$tmp/scripts/web-packages.sh" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "${STUB_PKGS:-}"
STUB
chmod +x "$tmp/scripts/web-packages.sh"
mkdir -p "$tmp/scripts"
cp "$script" "$tmp/scripts/golangci.sh"

run() { # stub_pkgs, args...
  local pkgs="$1"
  shift
  : >"$tmp/log"
  STUB_PKGS="$pkgs" STUB_LOG="$tmp/log" PATH="$tmp/bin:$PATH" \
    bash "$tmp/scripts/golangci.sh" "$@" >/dev/null 2>&1
}

run ""; report 2 "an empty package list is refused, not run bare" $?

run "/a/one
/b/two"
# The stub exits 0, so the script's own exit is 0; what matters is argv.
if diff -q <(printf 'run\n/a/one\n/b/two\n') "$tmp/log" >/dev/null; then
  printf 'ok    %s\n' "the package list reaches golangci-lint, after a bare 'run'"
else
  printf 'FAIL  argv was:\n'; sed 's/^/        /' "$tmp/log"
  fails=$((fails + 1))
fi

run "/a/one" -v
if diff -q <(printf 'run\n-v\n/a/one\n') "$tmp/log" >/dev/null; then
  printf 'ok    %s\n' "a flag without a subcommand still gets 'run'"
else
  printf 'FAIL  argv was:\n'; sed 's/^/        /' "$tmp/log"
  fails=$((fails + 1))
fi

if [ "$fails" -ne 0 ]; then
  printf '\n%d case(s) failed\n' "$fails"
  exit 1
fi
echo "✅ golangci.sh contract holds"
