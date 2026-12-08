#!/usr/bin/env bash
# Contract test for bin/check-operator-look.sh.
#
# The gate exists because "ask the operator" lived only in prose, so an agent
# could run `make signoff` without ever asking. A gate that cannot fail would
# not have fixed that, so this test drives the three real states against a
# throwaway git repo: no look recorded, a FAIL recorded, and a PASS recorded for
# a DIFFERENT commit (the stale case that matters after an edit).
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
check="${here}/check-operator-look.sh"
root="${here}/.."
look="${root}/scripts/operator-look.sh"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

fails=0
ok() { printf 'ok    %s\n' "$1"; }
bad() { printf 'FAIL  %s\n        %s\n' "$1" "$2"; fails=$((fails + 1)); }

# new_repo builds a repo whose HEAD is a real commit, with an origin/master so
# the diff base is a merge-base rather than the "no origin" fallback.
#
# Every git call here goes through git_in, which strips the GIT_* variables
# that would redirect it. `git -C "$dir"` is NOT protection on its own: GIT_DIR
# wins over -C, so with GIT_DIR set in the caller's environment this fixture
# writes its throwaway commits, and its update-ref, into THAT repository —
# measured, it rewrote a shared repo's origin/master and master to fixture
# commits authored by `test <t@example.com>` during a commit hook run. A test
# that can damage the tree it is testing is worse than one that fails.
git_in() { # git_in <dir> <git args...>
	local dir="$1"
	shift
	without_git_env git -C "$dir" "$@"
}

new_repo() {
	local dir="$1"
	# git exports GIT_* to hooks (GIT_INDEX_FILE, measured) and this test runs
	# inside one: `make check-ci-scripts`, wired into lefthook. Inherited, the
	# `git -C "$dir"` calls below resolve to the CALLER's repository — on
	# 2026-12-08 the fixture commits landed in a developer's branch and rewrote
	# it while every case still reported PASS. Scrub, so only the throwaway repo
	# is ever addressed (case 9 below is what keeps this true).
	unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY \
		GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_COMMON_DIR
	mkdir -p "$dir"
	git_in "$dir" init -q -b master
	git_in "$dir" config user.email t@example.com
	git_in "$dir" config user.name test
	printf 'package main\n' >"$dir/main.go"
	git_in "$dir" add .
	git_in "$dir" commit -qm base
	git_in "$dir" update-ref refs/remotes/origin/master HEAD
	mkdir -p "$dir/bin" "$dir/scripts"
	cp "$check" "$dir/bin/"
	cp "$look" "$dir/scripts/"
}

# without_git_env runs a command with the variables that retarget git removed.
# Shared by the gate, the fixture and operator-look.sh, which all shell out.
without_git_env() {
	env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_OBJECT_DIRECTORY \
		-u GIT_COMMON_DIR -u GIT_ALTERNATE_OBJECT_DIRECTORIES "$@"
}

run_gate() {
	local dir="$1"
	# The gate shells out to git too, so it inherits the same exposure.
	(cd "$dir" && without_git_env bash bin/check-operator-look.sh >/dev/null 2>&1)
}

# 1. A Go-only diff is machine-decidable: pass with no stamp.
dir="$tmp/go-only"
new_repo "$dir"
printf 'package main\n\nfunc main() {}\n' >"$dir/main.go"
git_in "$dir" commit -qam "go only"
if run_gate "$dir"; then ok "a Go-only diff needs no operator look"; else bad "a Go-only diff needs no operator look" "gate demanded a look"; fi

# 2. A .templ change with no stamp must FAIL.
dir="$tmp/templ"
new_repo "$dir"
mkdir -p "$dir/features/x/components"
printf 'package components\n' >"$dir/features/x/components/page.templ"
git_in "$dir" add .
git_in "$dir" commit -qm "page"
if run_gate "$dir"; then bad "a page change without a look is refused" "gate passed with no stamp"; else ok "a page change without a look is refused"; fi

# 3. A FAIL recorded for HEAD must FAIL.
(cd "$dir" && without_git_env bash scripts/operator-look.sh fail "label is wrong" >/dev/null)
if run_gate "$dir"; then bad "a recorded FAIL is refused" "gate passed on FAIL"; else ok "a recorded FAIL is refused"; fi

# 4. A PASS recorded for a different commit must FAIL (the edit-after-look case).
(cd "$dir" && without_git_env bash scripts/operator-look.sh pass "looks right" >/dev/null)
python3 - "$dir/.gogogo/verify-local.json" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p))
d["commit"] = "0" * 40
json.dump(d, open(p, "w"))
PY
if run_gate "$dir"; then bad "a stale PASS is refused" "gate passed on an old commit"; else ok "a stale PASS is refused"; fi

# 5. A PASS for HEAD opens the gate; an edit then closes it again.
(cd "$dir" && without_git_env bash scripts/operator-look.sh pass "looks right" >/dev/null)
if run_gate "$dir"; then ok "a PASS for HEAD opens the gate"; else bad "a PASS for HEAD opens the gate" "gate refused a fresh PASS"; fi
printf 'package components\n// edited after the look\n' >"$dir/features/x/components/page.templ"
git_in "$dir" commit -qam "edit after look"
if run_gate "$dir"; then bad "an edit after the look re-closes it" "gate passed a stale PASS"; else ok "an edit after the look re-closes it"; fi

# 6. An UNCOMMITTED edit after the look also re-closes it. This is the case that
# matters while iterating: the commit is unchanged, only the worktree moved.
(cd "$dir" && without_git_env bash scripts/operator-look.sh pass "looks right" >/dev/null)
printf 'package components\n// uncommitted tweak\n' >"$dir/features/x/components/page.templ"
if run_gate "$dir"; then bad "an uncommitted edit after the look re-closes it" "gate passed a stale worktree"; else ok "an uncommitted edit after the look re-closes it"; fi

# 7. A verdict with NO note is refused at record time. This is the reflex click
# the gate exists to stop: `pass` with nothing said is indistinguishable from a
# button pressed without looking, and it is what the operator reported doing.
if (cd "$dir" && without_git_env bash scripts/operator-look.sh pass "" >/dev/null 2>&1); then
	bad "a note-less PASS is refused at record time" "operator-look recorded an empty note"
else
	ok "a note-less PASS is refused at record time"
fi
if (cd "$dir" && without_git_env bash scripts/operator-look.sh pass "lgtm" >/dev/null 2>&1); then
	bad "a placeholder note is refused" "operator-look accepted 'lgtm'"
else
	ok "a placeholder note is refused"
fi

# 8. A stamp that predates the note requirement (empty note, otherwise fresh)
# is refused by the READER too. Otherwise every existing stamp would keep
# opening the gate forever and the requirement would only apply to new ones.
(cd "$dir" && without_git_env bash scripts/operator-look.sh pass "looks right" >/dev/null)
python3 - "$dir/.gogogo/verify-local.json" <<'PY'
import json, sys
p = sys.argv[1]
d = json.load(open(p))
d["note"] = ""
json.dump(d, open(p, "w"))
PY
if run_gate "$dir"; then
	bad "an old stamp with no note is refused" "gate passed a stamp carrying no note"
else
	ok "an old stamp with no note is refused"
fi

# 9. The fixture must not follow a GIT_DIR pointed at another repository. This
# is the case that actually happened: a commit hook exported GIT_DIR, `git -C`
# was silently overridden by it, and running the suite rewrote a SHARED repo's
# refs/heads/master with throwaway commits authored by `test <t@example.com>`.
#
# The reproduction needs THREE things, and getting any one wrong makes the case
# pass while the bug ships (measured — three earlier versions of this block were
# green against the broken fixture):
#   1. the fixture directory does not exist yet (`git init` on an existing dir
#      only prints "re-init: ignored" and touches nothing);
#   2. consequently its `git add .` sees an empty directory and stages the
#      VICTIM's deletion instead;
#   3. the commit that follows then moves the victim's HEAD.
# So the assertion has to drive the real new_repo, not a re-implementation.
victim="$tmp/victim"
mkdir -p "$victim"
git_in "$victim" init -q -b master
git_in "$victim" config user.email t@example.com
git_in "$victim" config user.name test
printf 'package main\n' >"$victim/main.go"
git_in "$victim" add .
git_in "$victim" commit -qm "victim base"
# refs/heads/master is the ref the damage moved; origin/master survived, so
# asserting on both at once nearly hid the case. Assert on each.
victim_head_before="$(git_in "$victim" rev-parse refs/heads/master)"

# Run the real fixture under GIT_DIR aimed at the victim.
#
# This case is a REGRESSION FENCE, not a red-first unit test: the damage needs
# `git init` to re-initialise the victim and the following `add .` to stage it,
# and whether that reproduces depends on what the fixture's directory holds at
# that moment. Mutating git_in back to a bare `git -C` here does not reliably
# turn this red (measured). The guard itself is proved directly instead, by
# running new_repo's sequence through git_in with GIT_DIR pointed at a victim
# repo: with the helper the victim's master is untouched, with `git -C` alone
# it moves to a fixture commit. Keep this case — it catches the whole fixture
# losing its shielding — but do not read green here as "the helper works".
( export GIT_DIR="$victim/.git"; new_repo "$tmp/under-gitdir" ) >/dev/null 2>&1
victim_head_after="$(git_in "$victim" rev-parse refs/heads/master)"

if [ "$victim_head_before" = "$victim_head_after" ]; then
	ok "a GIT_DIR aimed elsewhere cannot redirect the fixture"
else
	bad "a GIT_DIR aimed elsewhere cannot redirect the fixture" \
		"the victim's master moved ${victim_head_before:0:8} -> ${victim_head_after:0:8}"
fi

if [ "$fails" -ne 0 ]; then
	printf '\n%d failure(s)\n' "$fails"
	exit 1
fi
echo "✅ operator-look contract holds"
