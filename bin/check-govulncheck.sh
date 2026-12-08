#!/bin/bash
if [ ! -f go.mod ]; then
  echo "→ not a Go project, skipping govulncheck"
  exit 0
fi
echo "→ govulncheck (${GOVULNCHECK_WHEN:-pre-push})..."
# `go tool govulncheck`, not `go install ...@latest`: the scanner version is
# pinned by the `tool` directive in go.mod, so this gate runs the version the
# repo declares. Two reasons, both learned the hard way:
#
#   1. An unpinned scanner is an unpinned attack surface inside the step that
#      decides whether a push is safe. The AGENTS.md rule ("NO
#      `go install <tool>@latest` for the gates") exists because an unpinned
#      tool can be OLDER than the toolchain and then misread the module
#      graph — deadcode once reported type-check errors as dead code that way.
#   2. `go tool` builds the scanner from the module cache, so there is nothing
#      to install and nothing to keep warm, and the scanner can never disagree
#      with the toolchain about the module (the same reason `deadcode` and
#      `templ` are pinned this way).
#
# --- cost and headroom: measured, never assumed ------------------------------
# MEASURED on the deployment host (4 vCPU, 7.7 GB, 119 packages, 2026-12-08):
# PEAK RSS 4710 MB, 90-160s. That measurement is why this gate has to be
# careful about WHERE it runs, and it also disproves the guard that shipped
# before it:
#
#   1. GOMEMLIMIT is SOFT. It is a GC target, not a ceiling. Both combinations
#      were measured on that host: GOMEMLIMIT=2048MiB alone still reached
#      2.5 GB RSS, and GOMEMLIMIT=2048MiB inside MemoryMax=3500M was
#      OOM-killed at 108s with the cgroup pinned at exactly 3500 MB. There is
#      no heap setting that makes the scan fit: it genuinely needs ~4.7 GB.
#      So "a smaller heap and fewer procs only makes the scan slower" was
#      never true — it makes the scan FAIL. The only bound that behaves like a
#      ceiling is a cgroup MemoryMax, which kills it inside that cgroup instead
#      of dragging the whole box into reclaim.
#   2. MemAvailable is the WRONG signal inside a cgroup. That host runs the bb
#      daemon under MemoryHigh=3500M / MemoryMax=4500M. A host-only probe reads
#      ~5 GB available and launches a 4.7 GB scan; the kernel then sleeps every
#      allocation the daemon makes (memory.pressure full avg10 = 68%, :38886
#      timing out past 20s, 99 sockets stuck in CLOSE-WAIT) and the UI reports
#      the daemon as hung at 99% CPU when it is not computing anything at all.
#   3. Cheaper scan levels are NOT a substitute: measured on this tree,
#      `-scan=module` (0.4s) and `-scan=package` (3.4s) both reported "No
#      vulnerabilities found" while the symbol scan reported GO-2026-7029
#      (go-smtp v0.25.0). Neither loads the call graph that decides reachability,
#      so both go quiet on a real finding. A gate that goes quiet is worse than
#      no gate, so the expensive level is the only correct one.
#
# So this gate (a) sizes itself from the headroom that actually applies to THIS
# process and (b) runs the scan in its own transient scope, the same way
# scripts/lint-safe.sh does — a runaway then dies in its own cgroup instead of
# eating the daemon's budget.
#
# Overrides (env):
#   GOVULNCHECK_FORCE=1        run even when this box lacks the headroom
#   GOVULNCHECK_MIN_RAM_MB=N   usable memory required to attempt it. Default is
#                              the measured peak: below it the scan is OOM-killed
#                              (measured at MemoryMax=3500M), so attempting it
#                              would only burn 100s to report a false failure.
#   GOVULNCHECK_PEAK_MB=N      measured need, sizes the scope's MemoryMax (4800)
#   GOVULNCHECK_NO_CGROUP=1    skip the transient scope even when available
#   GOVULNCHECK_HOST_AVAIL_MB=N  override the host probe (0 = unknown). Needed
#                              because macOS has no MemAvailable, and "unknown"
#                              must not read as "plenty" in a test.
GOVULNCHECK_PEAK_MB=${GOVULNCHECK_PEAK_MB:-4800}
GOVULNCHECK_MIN_RAM_MB=${GOVULNCHECK_MIN_RAM_MB:-$GOVULNCHECK_PEAK_MB}

# Isolate first, because isolation decides whose budget the scan spends. A
# transient user scope is a SIBLING of the daemon's cgroup (verified: it lands
# in user@1000.service/app.slice/, not inside bb-daemon.service), so inside a
# scope the daemon's MemoryHigh no longer binds the scan — the host does.
# Without systemd-run (macOS, CI containers) there is nothing to isolate from
# and the daemon's cgroup, if any, is the binding ceiling.
scope_ok=0
if [ "${GOVULNCHECK_NO_CGROUP:-0}" != "1" ] \
  && command -v systemd-run >/dev/null 2>&1 \
  && systemd-run --user --scope --quiet true >/dev/null 2>&1; then
  scope_ok=1
fi

# Host headroom. macOS has no MemAvailable; hw.memsize is total, so a laptop
# leaves this at 0 (unknown) and takes the unbounded path rather than refusing
# to run its own gate. GOVULNCHECK_HOST_AVAIL_MB makes that measurement
# overridable, so the refusal path is reachable — and testable — on any OS.
host_avail_mb=0
if [ -n "${GOVULNCHECK_HOST_AVAIL_MB:-}" ]; then
  host_avail_mb=$GOVULNCHECK_HOST_AVAIL_MB
elif [ -r /proc/meminfo ]; then
  host_avail_mb=$(awk '/^MemAvailable:/{printf "%d", $2/1024}' /proc/meminfo)
fi

# Cgroup headroom only binds when the scan cannot escape this cgroup: the
# kernel throttles at memory.high and kills at memory.max regardless of what
# the host has free.
cg_headroom_mb=0
if [ "$scope_ok" = 0 ] && [ -r /proc/self/cgroup ]; then
  cg_rel=$(awk -F: '$1=="0"{print $3}' /proc/self/cgroup)
  cg_dir="/sys/fs/cgroup${cg_rel}"
  if [ -n "$cg_rel" ] && [ -r "$cg_dir/memory.max" ]; then
    cg_limit_bytes=$(cat "$cg_dir/memory.max" 2>/dev/null)
    # memory.high is where throttling starts, so it is the real budget; fall
    # back to memory.max when this cgroup carries no soft limit.
    cg_high_bytes=$(cat "$cg_dir/memory.high" 2>/dev/null)
    [ "${cg_high_bytes:-max}" != "max" ] && cg_limit_bytes=$cg_high_bytes
    cg_cur_bytes=$(cat "$cg_dir/memory.current" 2>/dev/null)
    if [ "${cg_limit_bytes:-max}" != "max" ] && [ -n "${cg_cur_bytes:-}" ]; then
      cg_headroom_mb=$(( (cg_limit_bytes - cg_cur_bytes) / 1048576 ))
      [ "$cg_headroom_mb" -lt 0 ] && cg_headroom_mb=0
    fi
  fi
fi

# The scan may use whatever the host can spare, never more than an inescapable
# cgroup would allow before throttling the work around it.
effective_mb=$host_avail_mb
if [ "$cg_headroom_mb" -gt 0 ] && { [ "$effective_mb" -eq 0 ] || [ "$cg_headroom_mb" -lt "$effective_mb" ]; }; then
  effective_mb=$cg_headroom_mb
fi

# A security gate fails CLOSED: it never reports "no vulnerabilities" for a scan
# it did not run. Refusing here is loud and reversible (free memory, or FORCE),
# which is the opposite of the silent pass a skip would produce.
#
# FORCE must read as FORCE, not as a refusal. Printing "this box cannot carry the
# scan" and then running anyway tells the reader two opposite things about the
# same run, and CI caught exactly that.
if [ "$effective_mb" -gt 0 ] && [ "$effective_mb" -lt "$GOVULNCHECK_MIN_RAM_MB" ]; then
  if [ "${GOVULNCHECK_FORCE:-0}" = "1" ]; then
    echo "  ⚠️ forcing past capacity: ${effective_mb}MB usable, the scan peaks at"
    echo "     ~${GOVULNCHECK_PEAK_MB}MB — the OOM killer decides whether it finishes."
  else
    echo "  ✗ this box cannot carry the scan right now: ${effective_mb}MB usable"
    echo "    (needs ${GOVULNCHECK_MIN_RAM_MB}MB — host ${host_avail_mb}MB, cgroup ${cg_headroom_mb}MB,"
    echo "     $( [ "$scope_ok" = 1 ] && echo 'isolated: the host binds' || { [ "$cg_headroom_mb" -gt 0 ] && echo 'in-place: the cgroup binds' || echo 'in-place: no cgroup limit found'; } ))"
    echo "    The scan peaks at ~${GOVULNCHECK_PEAK_MB}MB. Free memory, or set"
    echo "    GOVULNCHECK_FORCE=1 to run it anyway and let the OOM killer decide."
    exit 1
  fi
fi

export GOMAXPROCS="${GOMAXPROCS:-2}"
# A soft target below the measured peak still helps the GC work incrementally
# instead of ballooning; the HARD bound is the scope's MemoryMax below.
if [ "$effective_mb" -gt 0 ]; then
  gc_target_mb=$(( effective_mb - 512 ))
  [ "$gc_target_mb" -lt 512 ] && gc_target_mb=512
  export GOMEMLIMIT="${gc_target_mb}MiB"
fi

# web-packages.sh prints one package per line. This gate also runs under `sh`
# (lefthook invokes hooks without bash), so bash-only `mapfile` is out, and
# interpolating the list into `bash -c "... $PKGS"` is out too: that makes bash
# read every line after the first as its own COMMAND (measured:
# ".../internal/rbac: Is a directory"). `set --` with globbing off builds a real
# argument vector in POSIX sh and bash alike, so nothing can be re-split.
# Everything above is a decision; everything below spends the 4.7 GB. The list
# is built before the dry-run exit on purpose: building it IS the part that broke
# under sh, so a test that skips it would bless a gate that cannot push.
set -f
set -- $(bash scripts/web-packages.sh)
set +f
if [ "$#" -eq 0 ]; then
  echo "  ✗ web-packages.sh listed no packages — refusing to report a scan as clean"
  exit 1
fi

if [ "${GOVULNCHECK_DRY_RUN:-0}" = "1" ]; then
  echo "  ✓ would scan $# package(s) — dry run, nothing executed"
  exit 0
fi

printf '  (peak ~%sMB | host %s, cgroup %s usable | %s)\n' \
  "$GOVULNCHECK_PEAK_MB" \
  "$([ "$host_avail_mb" -eq 0 ] && echo 'unbounded probe' || echo "${host_avail_mb}MB")" \
  "$cg_headroom_mb" \
  "$([ "$scope_ok" = 1 ] && echo isolated || echo in-place)"

if [ "$scope_ok" = 1 ]; then
  # MemoryMax is the measured need, not the whole host: the point is that the
  # scanner dies on its own if it overshoots, instead of throttling the daemon.
  systemd-run --user --scope --quiet \
    -p MemoryMax="${GOVULNCHECK_PEAK_MB}M" \
    -p MemorySwapMax=1G \
    -p CPUQuota="$(( GOMAXPROCS * 100 ))%" \
    -- go tool govulncheck "$@" || { echo "❌ Vulnerability scan failed"; exit 1; }
else
  go tool govulncheck "$@" || { echo "❌ Vulnerability scan failed"; exit 1; }
fi
echo "  ✓"
