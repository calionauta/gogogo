APP_NAME    := gogogo
APP_DIR     := cmd/web
PORT        ?= 8080
VERSION     := $(shell v=$$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'); echo $${v:-dev})
COMMIT      := $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILDTIME   := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS     := -ldflags="-w -X main.Version=$(VERSION) -X main.CommitHash=$(COMMIT) -X main.BuildTime=$(BUILDTIME)"
# Smoke artifacts live in the OS temp dir, never in the repo and never
# hardcoded to /tmp (wrong on Windows, ignores $TMPDIR elsewhere). node
# resolves the per-OS dir; the assignment is recursive (=) so non-node
# users never pay for it, falling back to $TMPDIR then /tmp.
OS_TMPDIR = $(shell node -e "process.stdout.write(require('os').tmpdir())" 2>/dev/null || echo $${TMPDIR:-/tmp})
# Prebuilt binary the smoke tests boot. Overridable via environment or
# command line (SMOKE_BIN=... make ci-local); otherwise the default above.
SMOKE_BIN ?= $(OS_TMPDIR)/gogogo-ci-local-web
# The Wails v3 pin lives in go.mod (github.com/wailsapp/wails/v3). The desktop
# build does not use the wails3 CLI at all — it is a plain `go build` — so no
# copy of the version belongs here to drift from the module graph.

.PHONY: check-typed-states check-surface check-surface-methods check-product-boundary check-operator-look operator-look-pass operator-look-fail all build desktop desktop-smoke desktop-sync-smoke mobile run-desktop sqlc sqlc-check desktop-setup-cross desktop-cross-windows desktop-cross-darwin desktop-cross-linux desktop-cross-universal desktop-cross wails-build run clean templ fmt css css-install datastar-lint test test-recipe test-scaffold-chain verify-local verify-local-share lint check-sizes deadcode ci-local signoff check-skill-frontmatter deps dev docker-image setup rename help smoke smoke-prod-image smoke-clean gui gui-build gui-test run-gui lint-gui mygo mygo-build mygo-test run-mygo mygo-smoke check-generated install-sh-guard release-build-guard check-classes check-ci-scripts daisyui-lint vocabulary check-docs docs-index check-mcp site site-check check-shape check-domains check-prompts

all: build

templ:
	@echo "→ Generating templ files..."
	@go tool templ generate

build: templ
	@echo "→ Building $(APP_NAME) v$(VERSION)..."
	@go build $(LDFLAGS) -o $(APP_NAME) ./$(APP_DIR)

# desktop builds the Wails v3 shell. It is a local target only: no CI job
# compiles it (the GTK4/WebKit install is not worth a gate nobody ships), so
# the build is proven by whoever runs this. Output goes to build/ — never the
# repo root, where a 115 MB binary once landed by accident.
desktop: templ
	@echo "→ Building desktop shell (Wails v3 + Leaf Node) v$(VERSION)..."
	@mkdir -p build/desktop
	@go build $(LDFLAGS) -o build/desktop/gogogo-desktop ./cmd/desktop
	@echo "  → build/desktop/gogogo-desktop"

# desktop-smoke is the GATE: build, open the window, and prove the webview
# loaded the app (its requests reach the flat stack's access log) plus first-run
# signup and the single-instance lock. `make desktop` only compiles.
desktop-smoke:
	@./scripts/desktop-smoke.sh

# desktop-sync-smoke is the distribution GATE: server in account mode issues a
# device token, the desktop activates, restarts as a leaf node, and a todo it
# creates appears on the server for the same user id.
desktop-sync-smoke:
	@./scripts/desktop-sync-smoke.sh

# mobile builds the Android APK. Local only: no CI job carries the SDK/NDK/
# emulator (~10 GB), and the target is opt-in like desktop/gui. Prerequisites
# and the driver matrix: docs/desktop-mobile.md + references/mobile-android.md.
# The Wails CLI is external (the library is pinned in go.mod); install it with
# `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.24` and keep
# it on PATH. Override with WAILS3=/path/to/wails3.
WAILS3 ?= wails3
mobile: templ
	@command -v $(WAILS3) >/dev/null || { \
		echo "wails3 not found: go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.24"; \
		exit 1; }
	@echo "→ Building Android APK (opt-in, local only) v$(VERSION)..."
	@$(WAILS3) task android:build
	@$(WAILS3) task android:assemble:apk
	@echo "  → bin/gogogo.apk"

# run-desktop opens the window. Wails boots the flat stack itself (embedded
# NATS unless NATS_LEAFNODE_URL is set), so there is nothing else to start.
run-desktop: desktop
	@./build/desktop/gogogo-desktop

# NOTE: `wails3 build` cannot be used in this repo — it takes no `-o` flag and
# delegates to `wails3 task build`, which needs a Taskfile.yml at the root
# (make is the task runner here). `make desktop` is the real build; this target
# is kept only as an explicit "why not" so nobody re-adds it by mistake.
wails-build:
	@echo "✗ Not available: 'wails3 build' needs a Taskfile.yml (this repo uses make)."
	@echo "  Use: make desktop   (plain 'go build -o gogogo-desktop ./cmd/desktop')"
	@exit 1

# Cross-preview via wails-cross (opt-in, NOT a gate). One Linux runner generates
# previews for all three platforms; darwin binaries come out UNSIGNED (test only).
# Worth it for: PR preview / multi-OS smoke without three native runners.
# Final release still happens on native runners (macOS signing). Needs Docker.
desktop-setup-cross:
	@echo "→ One-time wails-cross setup (~800MB, macOS SDK via wailsapp/macosx-sdks)..."
	@echo "  Building from the wails source (no wails3 CLI / Taskfile needed)..."
	@rm -rf /tmp/wails-src
	@git clone --depth 1 https://github.com/wailsapp/wails /tmp/wails-src
	@docker build -t wails-cross \
		-f /tmp/wails-src/build/docker/Dockerfile.cross \
		/tmp/wails-src/build/docker/

desktop-cross-windows: templ
	@echo "→ Cross preview Windows/amd64 (wails-cross, unsigned preview)..."
	@./scripts/desktop-build.sh cross-windows

desktop-cross-darwin: templ
	@echo "→ Cross preview macOS/arm64 (wails-cross, UNSIGNED, test only)..."
	@./scripts/desktop-build.sh cross-darwin

desktop-cross-linux: templ
	@echo "→ Cross preview Linux/amd64 (wails-cross)..."
	@./scripts/desktop-build.sh cross-linux

desktop-cross-universal: templ
	@echo "→ Cross preview macOS universal (amd64+arm64, UNSIGNED, test only)..."
	@./scripts/desktop-build.sh cross-universal

desktop-cross: desktop-cross-windows desktop-cross-darwin desktop-cross-linux
	@echo "✅ cross previews in build/cross/ (darwin binaries UNSIGNED)"

run:
	@echo "→ Starting $(APP_NAME) on port $(PORT)..."
	@PORT=$(PORT) ./$(APP_NAME)

clean:
	@echo "→ Cleaning..."
	@rm -f $(APP_NAME)
	@find . -name '*.log' -delete

test:
	# Plain parallel run across packages (scripts/test-web.sh). It used to be
	# `-p 1` because the DagNats tests bound FIXED ports and two packages
	# grabbed the same 18099; that looked like engine starvation but was a
	# port collision. All DagNats tests now bind ephemeral HTTP ports and read
	# the address back, so nothing needs serializing: ~110s vs ~255s.
	# cmd/desktop is a separate Wails target (needs GTK/WebKit libs only on
	# desktop build hosts); web-packages.sh excludes it as CI does.
	@bash scripts/test-web.sh -race -count=1

# test-fast is the tight TDD loop. Same run as `test` but drops -race,
# which is the dominant cost of the full gate. Use it for red/green
# iteration; run `test` (or `make ci-local`) before commit.
test-fast:
	@bash scripts/test-web.sh -count=1

# test-recipe runs the tests ONE installed recipe owns, with the package scope
# derived from its receipt (`.recipes/<id>.yml`), so nobody guesses paths and no
# one pays for the whole suite to check one slice:
#
#   make test-recipe R=todo
#   make test-recipe R=todo DIR=/path/to/other/checkout
#
# Why derived and not declared in the recipe: the receipt already hashes every
# installed file (tests included), and a second list would be a second truth.
# A recipe with no test files fails the run — that is `recipe check`'s error,
# surfaced at the moment you asked for the tests.
# The second hop: the template's binary scaffolds a product, then the product's
# OWN binary scaffolds the next one. Slow (two build proofs, ~1 min), so it runs
# in `ci-local` and CI, never in `ci-local-fast`. What it guards: the rename's
# identity (a fork renames nothing and clones the template's org if its
# constants are stale) and AGENTS.md's command examples (rendered from the
# embedded prompt, so a fork used to advertise the fork's binary).
test-scaffold-chain:
	@echo "→ scaffold of a scaffold (two hops, real binaries)"
	@RUN_SCAFFOLD_CHAIN=1 go test -count=1 -timeout 600s -run TestScaffoldChain ./internal/installer/

test-recipe:
	@test -n "$(R)" || { echo "usage: make test-recipe R=<recipe-id> [DIR=<checkout>]"; exit 2; }
	@go run ./cmd/gogogo recipe test $(R) --dir $(or $(DIR),.)

# check-operator-look refuses a signoff when the diff touches a page the gates
# cannot judge and the operator never said PASS. The stamp it reads is written
# by operator-look-pass|fail; the rules (when to ask) are docs/local-ci.md.
check-operator-look:
	@bash bin/check-operator-look.sh

# operator-look-pass records the operator's verdict for HEAD. Agents run it
# ONLY after the human answered about the build `make verify-local` booted.
operator-look-pass:
	@bash scripts/operator-look.sh pass

operator-look-fail:
	@bash scripts/operator-look.sh fail

# verify-local boots the REAL binary on a fresh data dir and prints a URL plus
# the routes the diff touched, so the operator can click for a minute. Use it at
# the moment a rejection is cheapest: after ci-local-fast is green, before
# ci-local/signoff/push. The rule for WHEN to ask lives in docs/local-ci.md
# ("When the operator must click").
verify-local:
	@bash scripts/verify-local.sh

# verify-local-share is the same run plus a Tailscale URL, for a second machine
# or a phone (tailnet-only, never public).
verify-local-share:
	@bash scripts/verify-local.sh --share

# css-install installs the npm dev dependencies (Tailwind CLI + DaisyUI
# v5). Idempotent. Run once after cloning; CI calls this in the
# Docker build stage so contributors don't need to.
#
# It does NOT trust a bare `node_modules` directory. A stale tree (cloned
# from an older lockfile, or left by an earlier session) has a DIFFERENT
# Tailwind/DaisyUI version than package-lock.json, so `make css` emits a
# bundle that differs from the committed one and `css-check` fails with no
# source change — a false alarm that reads as "the repo is broken". Compare
# the installed versions against the lockfile and reinstall on mismatch;
# without this, correctness of the whole CSS gate depends on a one-time
# manual `npm ci` nobody remembers to run.
css-install:
	@if ! node -e 'const fs=require("fs");const lock=JSON.parse(fs.readFileSync("package-lock.json","utf8"));const want=n=>lock.packages["node_modules/"+n]?.version;let bad=[];for(const n of ["tailwindcss","@tailwindcss/cli","daisyui"]){const w=want(n);let g;try{g=JSON.parse(fs.readFileSync("node_modules/"+n+"/package.json","utf8")).version}catch{}if(w&&g!==w)bad.push(n+" "+(g||"absent")+" -> "+w)}process.exit(bad.length?1:0)' 2>/dev/null; then \
		echo "→ CSS deps missing or stale vs package-lock.json — installing (npm ci)..."; \
		npm ci --silent; \
		echo "  ✓ installed"; \
	else \
		echo "  ✓ CSS deps match package-lock.json"; \
	fi

# css runs the Tailwind v4 CLI to build web/resources/static/app.min.css
# from src/css/input.css. Run this whenever you add new utility
# classes in .templ files; the pre-commit hook also runs it on
# .templ changes to catch stale CSS before commit.
css: css-install
	@echo "→ Building CSS (Tailwind v4 + DaisyUI v5)..."
	@npm run build --silent
	@echo "  ✓ built web/resources/static/app.min.css"

# css-all is kept as an alias for css: one bundle ships, but CI, the Docker build
# and the pre-commit hook still call css-all, and a rename would have to touch
# all three. (Visual variants are DaisyUI themes, not bundles — docs/ui-themes.md.)
css-all: css

# css-check fails if the generated CSS is out-of-date. Used by the
# pre-commit hook and CI to catch forgotten rebuilds.
css-check: css-all
	@git diff --quiet --exit-code web/resources/static/app.min.css || (echo "  ❌ app.min.css out of date. Run \`make css\` and re-commit."; exit 1)
	@echo "  ✓ CSS is up to date"

# fmt checks formatting with gofumpt + goimports (no --fast shortcuts).
fmt:
	@echo "→ Checking formatting (gofumpt + goimports)..."
	@test -z "$$(gofumpt -l .)" || (echo "  ❌ gofumpt issues:"; gofumpt -l .; exit 1)
	@test -z "$$(goimports -l -local github.com/calionauta/gogogo $$(find . -name '*.go' ! -name '*_templ.go'))" || (echo "  ❌ goimports issues"; goimports -l -local github.com/calionauta/gogogo $$(find . -name '*.go' ! -name '*_templ.go'); exit 1)
	@echo "  ✅ formatting clean"

# datastar-lint checks the Datastar surface: .templ/.html attributes and Go
# backend SDK calls (sse.PatchElements and friends).
#
# -only-errors: real issues fail the gate; warnings (intentional custom attrs
# like data-tool/data-doc-id/data-test) are reported but do not block. Those go
# in .datastar-lint.yaml under attributes.allowed instead of being silenced.
#
# Scoped to ./features and ./internal so the every-save Air pre_cmd does not
# walk node_modules. NOTE: a finding only fails this target when its severity is
# ERROR — warnings alone exit 0.
datastar-lint:
	@echo "→ Running datastar-lint..."
	@bin/datastar-lint -only-errors -r ./features ./internal

lint:
	@echo "→ go vet..."
	@PKGS=$$(bash scripts/web-packages.sh); go vet $$PKGS
	@echo "→ golangci-lint (full, no --fast)..."
	@if which golangci-lint >/dev/null 2>&1; then bash scripts/golangci.sh; else echo "  ❌ golangci-lint not installed (brew install golangci-lint)"; exit 1; fi

# lint-safe is the host-aware lint. It measures the machine at run time (free
# RAM + cores) and sizes the run to what that evidence supports: full repo only
# when there is headroom, otherwise changed packages; always memory-capped in a
# cgroup when the platform offers one; never clears the cache. Prefer it over
# `make lint` on any host that also runs other work (agents, production, a
# co-tenant daemon). Rationale + overrides live in scripts/lint-safe.sh.
lint-safe:
	@bash scripts/lint-safe.sh

check-sizes:
	@mkdir -p .githooks
	@[ -f .githooks/check-sizes.sh ] || bin/setup-hooks.sh >/dev/null 2>&1
	@.githooks/check-sizes.sh

# check-host-capacity is the T4 pre-flight. It measures this machine (free
# RAM, cores, 5-min load, free disk) and refuses `make ci-local` when the box
# cannot carry the full gate — full-repo lint + full race suite + four
# parallel Playwright suites pins a small shared host at 99% CPU and stops it
# answering (production and co-tenants starve). Same evidence-over-labels
# approach as lint-safe, one level up. Override with CI_LOCAL_FORCE=1.
check-host-capacity:
	@bash scripts/check-host-capacity.sh

# check-fast-capacity is the T4 pre-flight with the lighter budget
# (see the --fast thresholds in scripts/check-host-capacity.sh). A big
# changeset on a wedged box degrades further below via -p 1 instead of
# wedging it.
check-fast-capacity:
	@bash scripts/check-host-capacity.sh --fast

# check-site-deployed answers "is the published docs site on master?" from the
# Pages deployment record instead of by reading the rendered HTML. The trigger
# only fires on docs/ and site/ paths, so a tip that touches neither is behind
# on purpose and reports clean. Needs network and gh auth; not in ci-local.
check-site-deployed:
	@bash scripts/check-site-deployed.sh

# check-ci-scripts runs the contract tests of the shell scripts that DECIDE what
# CI does: the changeset classifier (which gates skip) and the race-suite shard
# split. They are pure functions over synthetic path lists — no repo, no git,
# milliseconds — and CI runs both in the `checks` job. Wired here too so a
# wrong verdict is caught before a push rather than in the run it wasted.
check-ci-scripts:
	@echo "→ check-ci-scripts (changeset classifier + shard split + release-deploy + workflow-shell + browser-suite + toolchain + cache-budget + golangci-scope contracts)..."
	@bash scripts/ci-changes-classifier.test.sh > /dev/null
	@bash scripts/ci-shard-packages.test.sh > /dev/null
	@bash bin/install-browser_test.sh > /dev/null
	@bash bin/install-go-toolchain_test.sh > /dev/null
	@bash bin/cache-budget_test.sh > /dev/null
	@bash bin/check-deploy-release_test.sh > /dev/null
	@bash bin/check-workflow-shell_test.sh > /dev/null
	@bash scripts/check-run-browser-suite.test.sh > /dev/null
	@bash bin/check-operator-look_test.sh > /dev/null
	@bash scripts/golangci.test.sh > /dev/null
	@node --test scripts/lib/features.test.mjs > /dev/null
	@echo "✅ CI script contracts hold"

# check-classes makes the UI rules executable: every app-*/ui-*/is-* class in
# a class attribute must be defined in chrome.css, every selector there must be
# used somewhere, every class in docs/ui-shell.md's kit table must exist, and
# the DaisyUI part rules (toggle on an <input>, join-item inside a join,
# dropdown-content inside a dropdown) are enforced. The three failures it was
# written for — .ui-field-group (used, never defined), the phantom .ui-btn doc
# table, and a daisyUI component on the wrong element — all passed every other
# gate in this repo.
check-classes:
	@echo "→ check-classes (markup ↔ stylesheet ↔ doc)..."
	@go run ./cmd/check-classes --strict
	@echo "✅ classes and DaisyUI parts agree"

# check-prompts makes "a prompt is a file, not a Go string" executable: every
# .prompt file in internal/prompts/files must parse (frontmatter name matching
# its path, description, version, declared variables matching the body), and a
# prompt-shaped literal in Go fails the gate. The separation is what lets a
# prompt be instrumented by id/version and optimized (GEPA, promptfoo) without
# parsing code.
check-prompts:
	@echo "→ check-prompts (prompt files valid, no inline prompts)..."
	@go run ./cmd/check-prompts -quiet
	@echo "✅ prompts are files, not code"

# daisyui-lint dogfoods the published linter on this repo. The version is pinned
# by the `tool` directive in go.mod (same rule as templ/deadcode/govulncheck);
# upgrading it is a reviewed dependency bump.
daisyui-lint:
	@echo "→ daisyui-lint (pinned tool, dogfood)..."
	@go tool daisyui-lint --strict \
		--css "web/resources/static/chrome.css,web/resources/static/app.css" \
		features internal

# vocabulary regenerates the snapshot EMBEDDED in cmd/daisyui-lint from the
# vendored skill. The snapshot is committed (the binary must work in a project
# with no vendored skill) and TestBundledVocabularyMatchesSkill fails when it is
# stale — the same rule as _templ.go and app.min.css: commit the artifact, let CI
# prove regeneration produces no diff.
vocabulary:
	@echo "→ regenerating internal/daisyui/vocabulary.json from the vendored skill..."
	@tmp=$$(mktemp) && \
		if go run ./cmd/daisyui-lint --emit-vocabulary > "$$tmp" && [ -s "$$tmp" ]; then \
			mv "$$tmp" internal/daisyui/vocabulary.json && \
			echo "✅ $$(grep -c 'base' internal/daisyui/vocabulary.json) components"; \
		else \
			rm -f "$$tmp"; echo "❌ generation failed; the committed snapshot is untouched"; exit 1; \
		fi

# check-quarantine fails when the known-flaky registry (internal/hostgate)
# holds an entry that is malformed or EXPIRED — the part that keeps a
# quarantine from becoming a silent deletion. Empty is the healthy state.
check-quarantine:
	@echo "→ check-quarantine (expired or malformed quarantines)..."
	@go test ./internal/capabilities/ -run TestQuarantineRegistryIsValid -count=1
	@echo "✅ no stale quarantines"

# check-naps fails on a fixed wait in a Playwright harness that has no written
# reason: a long sleep is an attempted synchronization, and the proxy-vs-effect
# version of that mistake is the flake this repo has actually shipped. See
# docs/ci-triage.md and internal/capabilities/nap_guard_test.go.
check-naps:
	@echo "→ check-naps (unjustified fixed waits in the browser harnesses)..."
	@go test ./internal/capabilities/ -run TestNoFixedNapsInBrowserHarnesses -count=1
	@echo "✅ no unjustified fixed waits"

# check-flatdeps proves the flat-stack invariant without booting anything:# no banned framework in the closure, no cross-feature domain imports
# (shared UI leaves excepted), sql.Open only in owner packages. Same
# implementation the pre-commit flatdeps-lint job runs — not a parallel
# bash reimplementation.
# check-shape proves .gogogo/shape.yml agrees with the tree: the shape is one of
# the closed enum, every entrypoint it keeps is a `package main` that exists, and
# every path it says it dropped is gone. A tree with no file is `full`, so a
# checkout that never declared one still passes. The build proof (CI builds the
# declared entrypoints) stays out: a gate that compiles cannot run per commit.
check-shape:
	@echo "→ check-shape (the app-shape record matches the tree)..."
	@go run ./cmd/check-shape -dir . -quiet
	@echo "✅ the shape record matches the tree"

# check-domains proves every feature slice carries its written boundary: what it
# owns, what it does not, the words it uses and the rules its code keeps. Text
# only — the gate checks that the parts exist and are non-empty; review judges
# the prose, because a gate that guessed at meaning would be a second truth.
# check-locales is the language gate: every installed recipe must ship the tags
# this product declares in locales.yml (or SUPPORTED_LOCALES). `recipe check
# --strict-locales` already grades one recipe; this runs it over all of them, so
# a slice that renders an English word inside a Portuguese page fails the branch.
check-locales:
	@echo "→ check-locales (a recipe that ships translations ships ALL declared languages)..."
	@go run ./cmd/gogogo locales
	@go run ./cmd/gogogo recipe check
	@go run ./cmd/gogogo recipe check --strict-locales --format json 2>/dev/null | \
		node -e 'let s="";process.stdin.on("data",d=>s+=d).on("end",()=>{const rs=[].concat(JSON.parse(s));const bad=rs.filter(r=>r.locales&&r.locales.missing);if(bad.length){console.log("  ⚠ "+bad.length+" recipe(s) ship no catalog for the declared languages: "+bad.map(r=>r.id).join(", ")+" (run `make check-locales-strict` to require them)");}})' || true
	@echo "✅ no recipe ships a partial translation (untagged slices are listed above)"

# check-locales-strict is the opt-in the operator takes when every slice must be
# translated: it fails on a recipe that ships no catalog at all.
check-locales-strict:
	@go run ./cmd/gogogo recipe check --strict-locales

check-domains:
	@echo "→ check-domains (every feature has its card)..."
	@go run ./cmd/check-domains -dir . -quiet
	@echo "✅ feature cards present and complete"

check-flatdeps:
	@echo "→ check-flatdeps (flat-stack dependency guard)..."
	@go run ./cmd/check-flatdeps
	@echo "✅ flat-stack dependencies within bounds"

# check-product-boundary proves gogogo stays a scaffold, not a framework: the
# product binary (cmd/web) must build after the evolution tools are deleted, so
# it may not import them, and the installer reads the tree instead of linking
# the server. It is the executable form of the "we are not a framework" claim.
check-product-boundary:
	@echo "→ check-product-boundary (product ⟂ evolution tools)..."
	@go run ./cmd/check-product-boundary -dir .
	@echo "✅ product binary is free of the evolution tools"

# check-typed-states makes "one spelling per state" executable: a named string
# type compared against a literal (`if d.State == "removed"`) compiles and falls
# through silently, so the compiler cannot catch it. Type-aware, ~1.5s.
check-typed-states:
	@echo "→ check-typed-states (states are compared through their constants)..."
	@go run ./cmd/check-typed-states -dir .
	@echo "✅ no state is compared against a string literal"

# check-surface is the other half of "narrow interface": a name is exported so
# another package can call it, and nothing outside ever does. `unused` skips
# exported names on purpose, and `deadcode` answers a different question (is it
# reachable from a main?) about functions only — measured on this tree it
# reports no type, const or var at all. The baseline in .surface-allow is the
# accept list; an entry that stops matching is an error, so it cannot rot.
# -include-internal adds the exports only their own package calls, for review —
# deliberately not a gate.
#
# -methods closes the sibling gap on METHODS: an exported method nothing selects
# and no interface requires is invisible to all three other owners — `unused`
# skips exported names, `deadcode` only answers for functions, and `iface` reads
# interface method sets, not concrete ones. Measured on this tree it found two
# orphaned refactor leftovers on the first run.
check-surface:
	@echo "→ check-surface (no export promises a caller that never comes)..."
	@go run ./cmd/check-surface -dir .
	@echo "✅ every export has a consumer outside its package"

# check-surface-methods is the method half, kept SEPARATE because it is 3.5x
# the cost: proving an exported method is unreachable needs the interfaces from
# the dependencies, and type-checking those is 2.5s of the 4s (measured: 1.03s
# plain vs 3.55s with NeedDeps). The fast gate must not pay that, so this runs
# in ci-local and CI, never in the pre-commit path.
check-surface-methods:
	@echo "→ check-surface-methods (no exported method without a caller or an interface)..."
	@go run ./cmd/check-surface -dir . -methods
	@echo "✅ every exported method is selected or satisfies an interface"

# check-secrets-env proves secret env plumbing stays on the rails without
# booting anything: os.Getenv/LookupEnv/Setenv with secret-shaped names
# (*_KEY, *_TOKEN, *_SECRET, *_PASSWORD, …) may only run in owner files
# (config loader, secrets loader, narrow allowlist). Same implementation
# the pre-commit secrets-env job runs — not a parallel bash
# reimplementation. Values stay gitleaks' job (pre-commit + CI).
check-secrets-env:
	@echo "→ check-secrets-env (secret env site guard)..."
	@go run ./cmd/check-secrets-env
	@echo "✅ secret env stays on the rails"

# check-mcp runs the MCP server's tests. It shares the root module (so
# `go install github.com/calionauta/gogogo/cmd/gogogo-mcp@latest` works without a
# checkout), but the tools are the surface a third party drives, so they keep a
# scoped gate: a flag the subcommand does not define fails every call silently.
# Measured 9.5s warm (5.6s of it the test binary), so it stays on ci-local only:
# the fast gate runs scoped race tests already and is budgeted at ~2-30s.
check-mcp:
	@echo "→ check-mcp (MCP tool tests)..."
	@go test -count=1 ./cmd/gogogo-mcp/...
	@echo "✅ MCP tool tests pass"

# check-dagnats-pin keeps docs/dagnats.md honest: the capability table is
# verified against the go.mod pin, so a version bump without a doc update
# fails here instead of shipping stale bounds. Pure grep, no network.
check-dagnats-pin:
	@echo "→ check-dagnats-pin (DagNats doc pin vs go.mod)..."
	@bash bin/check-dagnats-pin.sh
	@bash bin/check-notify-pin.sh
	@echo "✅ DagNats + notify docs match the go.mod pins"

# check-test-value is the executable half of "does the test pin the
# behavior": every Test must be able to fail (vacuous = exit 1), and an
# err-only Test (pins plumbing, not behavior) prints as a warning unless
# -fail-err-only. AST-only, stdlib-only, ~1s for the whole tree — no
# coverage run, no race detector. Same implementation the pre-commit
# test-value job and CI run. Loud locally (warnings visible); the hook and
# CI pass -quiet so only vacuous fails there — the warning list is the
# review aid in `make cover-diff`, not a gate.
# A Playwright suite that throws before its happy-path close() abandons a
# Chromium tree (~600 MB per renderer) in swap, which on this shared host parks
# co-tenant daemons in D-state. Two suites had that defect; this gate keeps a
# third from shipping. See scripts/lib/browser.mjs.
check-browser-cleanup:
	@node scripts/check-browser-cleanup.mjs --self-test
	@node scripts/check-browser-cleanup.mjs scripts

check-test-value:
	@echo "→ check-test-value (every Test pins behavior beyond err==nil)..."
	@go run ./cmd/check-test-value -quiet
	@echo "✅ no vacuous tests"

# cover-diff is the review aid for "is the test new work": of the lines THIS
# change adds, how many does no test execute (production lines via a
# coverage profile) and can every changed Test fail (test lines via
# check-test-value). Advisory by design (always exits 0): the race suite in
# ci-local is the gate, this is what the reviewer reads. Not in any hook or
# CI — a coverage run per commit would tax the shared box for a signal only
# a human review consumes.
cover-diff:
	@bash bin/check-diff-cover.sh

# go-bump moves the pinned Go toolchain — in every file that names it — and then
# proves none was skipped. The same command .github/workflows/go-auto-bump.yml
# runs on a schedule; this target is for when the human is already in the loop.
# The network calls are go.dev/dl only (the release feed, then a HEAD on the
# target's tarball so an unpublished version cannot be pinned). A MINOR bump
# needs MINOR=1 on purpose: it changes language semantics and the doc claims that
# speak at minor granularity, and the tool refuses it without the flag.
#
#   make go-bump              # newest patch of the tree's line
#   make go-bump DRY=1        # report what would move, write nothing
#   make go-bump TO=1.27.4    # name the target explicitly
#   make go-bump TO=1.28.0 MINOR=1  # move to a newer minor line deliberately
.PHONY: test-value test-value-pkg check-locales check-locales-strict all build desktop desktop-smoke desktop-sync-smoke mobile run-desktop sqlc sqlc-check desktop-setup-cross desktop-cross-windows desktop-cross-darwin desktop-cross-linux desktop-cross-universal desktop-cross wails-build run clean restart templ fmt css css-install datastar-lint test lint vet check-sizes deadcode ci-local signoff check-skill-frontmatter deps dev docker-image setup rename help smoke smoke-prod-image smoke-clean gui gui-build gui-test run-gui lint-gui check-generated install-sh-guard release-build-guard check-classes check-ci-scripts check-docs docs-index
go-bump:
	@if [ -n "$(MINOR)" ] && [ -z "$(TO)" ]; then echo "go-bump: MINOR=1 needs TO=x.y.0 — a minor target cannot be found by this tool from the tree's own line (that is what -detect-minor reports)" >&2; exit 2; fi
	@go run ./cmd/bump-go-toolchain $(if $(TO),--to $(TO)) $(if $(DRY),--dry-run) $(if $(MINOR),-allow-minor)

# check-skill-frontmatter validates every SKILL.md frontmatter with a real
# YAML parser. The repo's build never reads that YAML — the skill *host* does —
# so an unquoted ": " in a description ships silently and only shows up as
# "Error in user YAML" in the host UI. This gate is what stops it.
check-skill-frontmatter:
	@echo "→ check-skill-frontmatter (SKILL.md frontmatter linter)..."
	@go run ./cmd/check-skill-frontmatter
	@echo "✅ SKILL.md frontmatter valid"

# check-stelow-drift verifies the vendored stelow-workflow-coding-standards copy
# against its pinned upstream commit and against upstream main. Advisory by
# default (never blocks a commit on a network call); the scheduled stelow-drift
# workflow runs it with --strict.
check-stelow-drift:
	@echo "→ check-stelow-drift (vendored stelow standards vs upstream)..."
	@bin/check-stelow-drift.sh --strict

# refresh-stelow updates the vendored stelow-workflow-coding-standards copy to
# upstream and bumps UPSTREAM_SHA, then re-runs the strict drift check. Fetches
# each file from raw.githubusercontent at the target commit — no stelow clone
# needed. Review with `git diff` before committing.
refresh-stelow:
	@scripts/refresh-stelow.sh $(ARGS)

# check-daisyui-drift verifies the vendored daisyui copy against its pinned
# sha256 and against https://daisyui.com/SKILL.md. Same contract as
# check-stelow-drift: advisory by default, strict in the scheduled workflow.
check-daisyui-drift:
	@echo "→ check-daisyui-drift (vendored daisyui vs upstream)..."
	@bin/check-daisyui-drift.sh --strict

# refresh-daisyui updates the vendored daisyui copy to the current upstream
# file and bumps UPSTREAM_SHA, then re-runs the strict drift check. Review
# with `git diff` before committing.
refresh-daisyui:
	@scripts/refresh-daisyui.sh $(ARGS)

deadcode:
	@PKGS=$$(bash scripts/web-packages.sh) && go tool deadcode -test $$PKGS

# check is the single quality gate. Run it after EVERY significant edit,
# not just before commit. It formats, lints .templ, vets, lints, sizes,
# scans dead code, runs the full race test suite, and verifies the
# generated CSS is up to date. make setup installs the blocking
# pre-commit hook that enforces the same gate on every commit.
# ci-local runs the same quality gate as CI but locally, so you can
# catch issues before pushing. Runs lint, tests (parallel across packages —
# see scripts/test-web.sh), and a single unified build — no more tag matrix.
# check-generated is the generated-artifact drift guard: regenerate the
# checked-in artifacts and fail if any of them DIFFERS from what is committed.
#
# The `_templ.go` files are committed (71 of them) so a checkout builds without
# the templ toolchain. That means editing a `.templ` and forgetting to commit
# its regeneration ships a binary that renders the OLD markup — and both CI and
# the browser smoke test pass anyway, because they build from the committed
# `_templ.go`. This is the `css-check` mistake in a second place.
#
# Deterministic: `templ generate` is idempotent (verified — a second run
# produces a byte-identical tree), unlike the Tailwind/Astro generators that
# motivated disabling actions/cache.
check-generated: templ sqlc-check
	@if ! git diff --quiet --exit-code -- '*_templ.go'; then \
		echo "  ❌ committed _templ.go does not match the .templ sources."; \
		echo "     Run \`make templ\` and COMMIT the regenerated files."; \
		git --no-pager diff --stat -- '*_templ.go'; \
		exit 1; \
	fi
	@echo "  ✓ generated templ files match their sources"

# sqlc-check regenerates internal/db/sqlcgen and fails on drift. Unlike templ,
# sqlc is a standalone binary (not a `go tool` dependency — pulling sqlc's own
# module graph into go.mod is not worth it), so a machine without sqlc skips the
# check with a warning instead of a false red. `make sqlc` is the fix.
sqlc-check:
	@if command -v sqlc >/dev/null 2>&1; then \
		(cd internal/db && sqlc generate); \
		if ! git diff --quiet --exit-code -- internal/db/sqlcgen; then \
			echo "  ❌ committed sqlcgen does not match internal/db/queries."; \
			echo "     Run \`make sqlc\` and COMMIT the regenerated files."; \
			git --no-pager diff --stat -- internal/db/sqlcgen; \
			exit 1; \
		fi; \
		echo "  ✓ generated sqlc files match their queries"; \
	else \
		echo "  ⚠ sqlc not on PATH — skipped the internal/db/sqlcgen freshness check"; \
	fi

# sqlc regenerates the flat data layer from internal/dbschema/migrations + queries.
sqlc:
	@command -v sqlc >/dev/null 2>&1 || { \
		echo "  ❌ sqlc not found on PATH."; \
		echo "     Install it with: go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest"; \
		exit 1; \
	}
	@echo "→ Generating sqlc queries..."
	@cd internal/db && sqlc generate

# check-recipes validates installed recipes' declarations, wiring, tests,
# documentation, panels, metrics, and complexity without running recipe code.
# --strict-headless is the enforcement half of the headless promise: a mutating
# route with no action and no declared omission is a capability no agent can
# call, and a GET create page no action binds has no headless twin. Without the
# flag both stay warnings and the gate reports success over a real gap.
check-recipes:
	@go run ./cmd/gogogo recipe check --dir . --format json >/dev/null
	@go run ./cmd/gogogo recipe receipts --dir .
	@go run ./cmd/gogogo recipe check --dir . --strict-headless >/dev/null
	@echo "  ✓ recipes pass gogogo recipe check"

ci-local: check-host-capacity reap-stale check-browser-cleanup check-generated check-shape check-recipes check-sizes datastar-lint css-check check-no-jsx check-ci-scripts check-classes daisyui-lint check-flatdeps check-product-boundary check-typed-states check-surface check-surface-methods check-domains check-secrets-env check-dagnats-pin check-skill-frontmatter install-sh-guard release-build-guard check-prompts check-docs check-mcp
	@echo "→ lint (golangci-lint, same as CI)"
	@if which golangci-lint >/dev/null 2>&1; then bash scripts/golangci.sh; else echo "  ❌ golangci-lint not installed (brew install golangci-lint)"; exit 1; fi
	@echo "→ build (single build, reused by the smoke tests)"
	@go build $(LDFLAGS) -o $(SMOKE_BIN) ./cmd/web/
	@echo "→ binary boot smoke test (cheap gate: fail here, not after minutes)"
	@RUN_SMOKE=1 SMOKE_BIN=$(SMOKE_BIN) go test -count=1 -timeout 180s -run TestSmoke_BootedBinaryServesAndSyncs ./cmd/web/
	@$(MAKE) --no-print-directory test-scaffold-chain
	@npx playwright install chromium
	@echo "→ race tests + browser smokes (parallel fan-out, one log per suite)"
	@CI_LOG_DIR=$(OS_TMPDIR)/gogogo-ci-logs SMOKE_BIN=$(SMOKE_BIN) bash scripts/ci-fanout.sh
	@rm -f $(SMOKE_BIN)
	@echo "✅ ci-local passed"

# install-sh-guard is the install.sh bootstrap contract (never plant a `go`
# entry in $BIN_DIR, keep the toolchain reachable). Cheap grep + `sh -n`.
install-sh-guard:
	@bash bin/check-install-sh.sh

# release-build-guard builds every binary the release ships (the `main:`
# entries of .goreleaser.yaml) with CGO_ENABLED=0 for the shipped OS x arch
# matrix. A cgo dependency anywhere in a release binary's import graph is a
# release that cannot build — v0.63.0 .. v0.71.2 shipped zero assets for this
# reason, and a host-native `go build ./...` cannot see it.
release-build-guard:
	@bash bin/check-release-build.sh

# check-no-jsx fails on the JSX idioms templ passes through silently:
# className in .templ (compiles clean, renders verbatim, unstyled) and CDN
# links in app markup (a second bundle css-check cannot see). Everything else
# JSX fails loudly via `templ generate`. Same scan roots as input.css.
check-no-jsx:
	@echo "→ check-no-jsx (no JSX idioms in app markup)..."
	@bash bin/check-no-jsx.sh
	@echo "✅ no JSX idioms in app markup"

# Fast local gate: the same cheap-but-decisive checks as ci-local (templ,
# datastar-lint, css-check, scoped lint) PLUS race tests for ONLY
# the packages your change touches. Skips the full test sweep and the browser
# smoke. Use it every few edits; run the full `ci-local` (and `make signoff`)
# before pushing.
#
# Why: the full suite is dominated by features/todo (~90s+, >60% of the run),
# so a CSS or installer tweak would otherwise pay for the whole suite. This
# narrows on the changed packages, falling back to all packages when a shared
# file (go.mod, config/, db/) changed.
ci-local-fast: check-fast-capacity reap-stale check-generated check-shape check-recipes check-locales check-sizes datastar-lint css-check check-no-jsx check-ci-scripts check-classes daisyui-lint check-flatdeps check-product-boundary check-typed-states check-surface check-surface-methods check-domains check-secrets-env check-dagnats-pin check-skill-frontmatter install-sh-guard release-build-guard check-prompts check-docs site-check
# Pre-flight: check-fast-capacity refuses a wedged box (use CI instead).
# Budget: more than $FAST_MAX_PARALLEL_PKGS (default 8) changed packages
# runs serially (-p 1) to bound shared-host load.
	@echo "→ lint (golangci-lint, scoped to changed packages)"
	@if which golangci-lint >/dev/null 2>&1; then PKGS=$$(bash scripts/changed-packages.sh); if [ -z "$$PKGS" ]; then echo "  (no Go packages changed)"; else golangci-lint run $$PKGS; fi; else echo "  ❌ golangci-lint not installed (brew install golangci-lint)"; exit 1; fi
	@echo "→ tests (race, changed packages only)"
	@PKGS=$$(bash scripts/changed-packages.sh); if [ -z "$$PKGS" ]; then echo "  (no Go packages changed — ran cheap checks only)"; else N=$$(echo $$PKGS | wc -w); if [ "$$N" -gt "$${FAST_MAX_PARALLEL_PKGS:-8}" ]; then echo "  ($$N changed packages > $${FAST_MAX_PARALLEL_PKGS:-8}: serial -p 1 to bound shared-host load)"; go test -race -count=1 -p 1 $$PKGS; else go test -race -count=1 $$PKGS; fi; fi
	@echo "✅ ci-local-fast passed (full gate before push: make ci-local)"

# test-value measures whether the tests ASSERT, which coverage cannot see:
# `go test -cover` on a package with 90% coverage and almost no assertions
# passes every hand-made mutant (n > 100 -> n >= 100, n == 0 -> n != 0). Mutation
# testing makes that gap visible by re-running the tests against a mutated
# source; a mutant no test kills is an assertion nobody wrote.
#
# Report by default, on purpose. A threshold nobody baselined fails the first PR
# that touches any package and teaches people to bypass the check. Read the
# trend, then enforce with MUTATION_GATE=1 once a package has a baseline.
#
# Scope: changed packages (scripts/changed-packages.sh), capped at 3, so this is
# a pre-push / periodic audit rather than part of ci-local-fast — gremlins costs
# ~75-150s per package.
#
# Not in doctor: doctor asks "is this checkout healthy", mutation asks "are the
# assertions real" — a slow, opinion-bearing question that does not belong in a
# pre-flight someone runs before every command.
test-value:
	@bash bin/check-mutation-drift.sh

# test-value-pkg runs the same measurement against one package, which is how to
# get a baseline before wiring the trend into a gate:
#   make test-value-pkg P=./internal/i18n
test-value-pkg:
	@test -n "$(P)" || { echo "  ❌ P is required: make test-value-pkg P=./internal/i18n"; exit 2; }
	@PKGS="$(P)" bash bin/check-mutation-drift.sh

# smoke boots the built binary in a headless browser, fails on uncaught client
# errors, and exercises offline todo add/delete through IndexedDB + reconnect
# replay. This catches both script-rendering and offline-queue regressions.
# Requires `npx playwright install chromium` (run automatically here).
mailpit:
	@docker compose -f deploy/docker-compose.mailpit.yml up -d
	@echo "  Mailpit UI: http://127.0.0.1:8025 (SMTP 127.0.0.1:1025)"

smoke:
	@echo "→ Browser smoke test (Playwright)…"
	@npx playwright install chromium
	@node scripts/smoke.mjs

# smoke-prod-image builds the production image, boots it, and asserts
# /health → 200. The gate the 0.44.0 outage was missing: nothing ever
# booted the final image, so a scratch runtime that cannot dlopen the
# tursogo library reached production. Run after any change to
# deploy/Dockerfile.prod, deploy/docker-compose.prod.yml, internal/db,
# or the tursogo pin. CI runs it too (ci.yml, after the client smokes).
smoke-prod-image:
	@echo "→ Production image boot smoke test…"
	@bash scripts/smoke-prod-image.sh

# smoke-clean removes smoke/debug artifacts no test cleans up by itself.
# The suite removes the binary and its tmp dirs on the happy path only; a
# failed run, an interrupted run, or a manual `go build -o` leaves them
# behind. Scoped to our own fixed names and the test-run prefixes — never
# touch live dirs (gogogo-live-*) or the Playwright browser cache (shared,
# GBs to re-download). Run when no smoke is running.
smoke-clean:
	@echo "→ Removing smoke artifacts…"
	@rm -f $(SMOKE_BIN)
	@rm -rf $(OS_TMPDIR)/gogogo-smoke-* $(OS_TMPDIR)/gogogo-prod-smoke-* $(OS_TMPDIR)/wb-client-test-* $(OS_TMPDIR)/notes-caret-test-* $(OS_TMPDIR)/gogogo-docwatch-* $(OS_TMPDIR)/gogogo-ci-logs
	@# verify-local builds a 125 MB binary into a mktemp dir and removes it via
	@# an EXIT trap. A Ctrl-C or a closed terminal kills the shell before the
	@# trap runs, so those dirs accumulate silently — six of them had banked
	@# 747 MB. They are always disposable: the script rebuilds on next run.
	@# Same for gremlins (test-value), which copies the whole module per run and
	@# panics instead of reporting when the copy fails.
	@stale=$$(du -skc $(OS_TMPDIR)/gogogo-verify.* $(OS_TMPDIR)/gremlins-* 2>/dev/null | tail -1 | cut -f1); \
	if [ -n "$$stale" ] && [ "$$stale" -gt 0 ]; then \
		echo "  → removing $$((stale / 1024)) MB left by an interrupted verify-local/test-value run"; \
		rm -rf $(OS_TMPDIR)/gogogo-verify.* $(OS_TMPDIR)/gremlins-*; \
	fi
	@echo "  ✓ smoke artifacts removed (Playwright browsers kept: shared cache)"

# signoff runs the full local CI then stamps the current commit green via
# the gh-signoff extension (basecamp/gh-signoff). This lets you skip
# waiting on remote runners for the common case. NOTE: our deploy triggers
# on push to master (not PR merge), so the signoff status is ADVISORY
# here — we deliberately do NOT run `gh signoff install` (which would
# require the status for PR merge and is meaningless for push-to-deploy).
# If/when we move to a PR-based flow, enable `gh signoff install` too.
signoff: check-operator-look ci-local
	@echo "→ stamping commit green via gh signoff..."
	@gh signoff -f
	@echo "✅ signed off — safe to push"

# verify-ci confirms what push-to-master shipped: default-branch CI plus
# the live /health endpoint, bounded wait, JSON out, exit 0/1. Post-push
# only (PR branches verify through the PR's own CI gate instead).
verify-ci:
	@bash bin/verify-ci.sh

# reap-stale removes OUR smoke corpses older than SMOKE_STALE_MIN (default
# 360) at gate start — kills and -9s skip every happy-path rm. Age-gated so a
# concurrent gate's fresh artifacts are never touched; caches (go build,
# golangci, npm, Playwright browsers) are never listed, so nothing rebuilds.
reap-stale:
	@echo "→ reaping stale smoke artifacts (6h+)..."
	@bash scripts/reap-stale-smoke.sh

.PHONY: all build desktop desktop-smoke desktop-sync-smoke mobile run-desktop sqlc sqlc-check desktop-setup-cross desktop-cross-windows desktop-cross-darwin desktop-cross-linux desktop-cross-universal desktop-cross wails-build run clean restart templ fmt css css-install datastar-lint test lint vet check-sizes deadcode ci-local signoff check-skill-frontmatter deps dev docker-image setup rename help smoke smoke-prod-image smoke-clean gui gui-build gui-test run-gui lint-gui check-generated install-sh-guard release-build-guard check-classes check-ci-scripts check-docs docs-index

.PHONY: all build desktop desktop-smoke desktop-sync-smoke mobile run-desktop sqlc sqlc-check desktop-setup-cross desktop-cross-windows desktop-cross-darwin desktop-cross-linux desktop-cross-universal desktop-cross wails-build run clean restart templ fmt css css-install datastar-lint test lint vet check-sizes deadcode ci-local signoff check-skill-frontmatter deps dev docker-image setup rename help smoke smoke-prod-image smoke-clean gui gui-build gui-test run-gui lint-gui check-generated install-sh-guard release-build-guard check-classes check-ci-scripts check-docs docs-index

deps:
	@go mod tidy

setup:
	@bin/setup-hooks.sh
	@bash bin/check-agent-tools.sh

# check-agent-tools enforces the AGENTS.md tooling section (ripwire,
# cymbal, xerj, sem): fails with install lines when any is missing.
# Runs inside `setup`; run standalone on a fresh machine first.
check-agent-tools:
	@bash bin/check-agent-tools.sh

# Rename the project identity (module path, binary, container, titles, deploy
# paths). This repo is a GitHub template, so a fresh copy still says gogogo
# everywhere — the script prints the current count, never trust a number
# written here. Doing that by hand invites a half-renamed tree that compiles but
# deploys to the wrong directory, so the script does the whole pass and then
# builds to prove it. See scripts/rename-project.py for exactly what is and is
# not touched.
rename:
	@test -n "$(NAME)" || { echo "usage: make rename NAME=my-app [OWNER=myorg] [DRY=1]"; exit 1; }
	@python3 scripts/rename-project.py $(NAME) \
		--owner "$(or $(OWNER),calionauta)" $(if $(DRY),--dry-run,)

dev:
	@echo "→ Starting Air live reload (ENVIRONMENT=development unless already set)..."
	@ENVIRONMENT=$${ENVIRONMENT:-development} air

docker-image: templ
	@echo "→ Building Docker image v$(VERSION) (commit $(COMMIT))..."
	# Pass build metadata into the image so the navbar version badge
	# reflects exactly what was built. The Dockerfile consumes these
	# as ARG VERSION / ARG COMMIT / ARG BUILDTIME.
	docker buildx build --platform=linux/amd64,linux/arm64 \
		--build-arg VERSION=$(VERSION) \
		--build-arg COMMIT=$(COMMIT) \
		--build-arg BUILDTIME=$(BUILDTIME) \
		-t ghcr.io/calionauta/$(APP_NAME):latest \
		-t ghcr.io/calionauta/$(APP_NAME):$(VERSION) \
		--push .

coverage:
	@echo "→ Running tests with coverage..."
	# -p 1 here on purpose: a single coverage.out needs every package's profile
	# merged, and `go test` with -coverprofile writes one file per invocation.
	@PKGS=$$(bash scripts/web-packages.sh); go test -race -p 1 $$PKGS -count=1 -coverprofile=coverage.out -covermode=atomic
	@go tool cover -func=coverage.out | sort -k3 -r | head -30
	@echo "---"
	@go tool cover -html=coverage.out -o coverage.html
	@echo "→ Full report: coverage.html"
	@rm -f coverage.out

help:
	@echo "Usage: make <target>"
	@echo ""
	@echo "Targets:"
	@echo "  build          Build binary (unified: everything included)"
	@echo "  desktop        Build desktop shell (Wails v3) → build/desktop/ (local only, no CI)"
	@echo "  run-desktop    Build then open the desktop window"
	@echo "  mobile         Build the Android APK (opt-in, local only) → bin/gogogo.apk"
	@echo "  gui            Race tests + build the gogpu/ui window → build/gui/ (local only, no CI)"
	@echo "  run-gui        Open the native gogpu/ui window"
	@echo "  lint-gui       Full lint on cmd/gui (manual gate, never in CI)"
	@echo "  mygo           Build the MyGo loopback shell → build/mygo/ (local only, no CI)"
	@echo "  mygo-smoke     Build + prove the MyGo window loaded the app (local only)"
	@echo "  run-mygo       Build then open the MyGo window"
	@echo "  desktop-cross  Cross previews win+mac+linux via wails-cross (opt-in, unsigned)"
	@echo "  desktop-setup-cross  One-time wails-cross Docker setup (~800MB)"
	@echo "  fmt            Check formatting (gofumpt + goimports)"
	@echo "  check-prompts  Validate .prompt files; fail on prompt text in Go"
	@echo "  datastar-lint  Lint .templ files for Datastar anti-patterns"
	@echo "  test           Run tests with race detector"
	@echo "  coverage       Run tests with coverage report (HTML)"
	@echo "  lint           Run go vet + golangci-lint (full)"
	@echo "  lint-safe      Host-aware lint: scoped + memory-capped (safe on shared hosts)"
	@echo "  check-host-capacity  Pre-flight: refuse make ci-local when this box cannot carry it"
	@echo "  reap-stale         Delete mtime-stale smoke artifacts (safe beside live runs)"
	@echo "  check-sizes    Check file/function size limits"
	@echo "  check-flatdeps Enforce flat-stack deps (no banned framework, no cross-feature imports, owned sql.Open)"
	@echo "  check-dagnats-pin  Keep docs/dagnats.md pin in sync with go.mod"
	@echo "  check-test-value   Every Test pins behavior beyond err==nil (AST, blocking on vacuous)"
	@echo "  cover-diff         Advisory: uncovered added lines + test-value on the changed packages"
	@echo "  check-skill-frontmatter  Validate SKILL.md YAML frontmatter (host-parsed, build-invisible)"
	@echo "  deadcode       Scan for dead code"
	@echo "  go-bump        Move the pinned Go toolchain (patch automatic; DRY=1 / TO=x.y.z / TO=x.y.0 MINOR=1)"

	@echo "  css            Build app.min.css from src/css/input.css (Tailwind v4 + DaisyUI v5)"
	@echo "  ci-local       Full pre-push gate (= CI): lint, race tests, build, browser smoke"
	@echo "  ci-local-fast  Fast gate: cheap checks + race tests for changed packages only (~2-30s)"
	@echo "  signoff        ci-local + gh signoff stamp (safe to push)"
	@echo "  verify-ci      Post-push check: default-branch CI + live /health (bounded, JSON)"
	@echo "  check-agent-tools  Verify ripwire/cymbal/xerj/sem installed (AGENTS.md tooling)"
	@echo "  css-install    Install CSS build dependencies (npm)"
	@echo "  dev            Live reload with Air"
	@echo "  templ          Generate Templ components"
	@echo "  deps           go mod tidy"
	@echo "  setup          Install git hooks"
	@echo "  rename         Rename the project (NAME=my-app [OWNER=myorg] [DRY=1])"
	@echo "  docker-image   Build and push Docker image"

# gui is the gate: the race tests, then the build. No CI job compiles this
# target, so this is the only thing between a change and a broken window.
gui: gui-test gui-build

# gui-test runs the headless race suite (no window, no GPU).
gui-test:
	@echo "→ Testing native gogpu/ui window v$(VERSION) (headless)..."
	@go test -race -count=1 ./cmd/gui

# gui-build compiles without the tests — what opening the window needs.
gui-build:
	@echo "→ Building native gogpu/ui window v$(VERSION)..."
	@mkdir -p build/gui
	@CGO_ENABLED=0 go build $(LDFLAGS) -o build/gui/gogogo-gui ./cmd/gui
	@echo "  → build/gui/gogogo-gui"

# lint-gui runs the full 27-linter gate on cmd/gui. Never in CI (linting
# the wgpu/naga tree is minutes-cold per push and only catches style —
# breakage is caught by vet+tests+build in `make gui`). Run this before
# committing any cmd/gui change; keep it at zero issues.
lint-gui:
	@echo "→ golangci-lint on cmd/gui (manual gate, see gui NOTE)..."
	@golangci-lint run ./cmd/gui/...

run-gui: gui-build
	@echo "→ Starting the native gogpu/ui window (window + GPU required)..."
	@./build/gui/gogogo-gui

# mygo builds the MyGo peer shell (loopback webview over the same flat
# stack). Pure-Go shell name, but the backend links tursogo — CGO stays
# on (macOS CLT / GTK-WebKit headers, like desktop). No CI job compiles
# it; docs/research/mygo-2026-11.md carries the proof. Needs go 1.27+.
mygo: mygo-test mygo-build

# mygo-test runs the headless vet (no window needed).
mygo-test:
	@echo "→ Testing MyGo shell v$(VERSION) (headless)..."
	@go vet ./cmd/mygo/...

# mygo-build compiles without the tests — what opening the window needs.
mygo-build: templ
	@echo "→ Building MyGo shell v$(VERSION)..."
	@mkdir -p build/mygo
	@go build $(LDFLAGS) -o build/mygo/gogogo-mygo ./cmd/mygo
	@echo "  → build/mygo/gogogo-mygo"

run-mygo: mygo-build
	@echo "→ Starting the MyGo window (window required)..."
	@./build/mygo/gogogo-mygo

# mygo-smoke is the GATE: build, open the window, and prove the webview
# loaded the app (its requests reach the flat stack's access log) plus
# first-run signup and the single-instance lock. `make mygo` only compiles.
mygo-smoke:
	@./scripts/mygo-smoke.sh

# mygo-mobile builds the shell for a phone. A phone's webview cannot load the
# loopback origin (Android refuses cleartext to 127.0.0.1 unless the generated
# manifest names the host, and MyGo's generated manifest has no field for it),
# so cmd/mygo defaults to the scheme transport there: the webview asks this
# process for gogogo://localhost/, with no port and no cleartext hop.
#
# PLATFORM=android (default) or ios. Needs the mygo CLI plus the platform's
# toolchain (Android SDK+NDK+Gradle+JDK 17, or Xcode) — no CI runner has them,
# and CGO needs the NDK's clang for android, so this is an operator gate:
# `mygo doctor` names what is missing. Grants the phones path without a TCP
# listener anywhere.
mygo-mobile:
	@command -v mygo >/dev/null 2>&1 || { \
		echo "mygo-mobile: the mygo CLI is not on PATH."; \
		echo "  install it once:  go install github.com/egoist/mygo/cmd/mygo@$$(grep -oE 'egoist/mygo v[^ ]+' go.mod | cut -d' ' -f2)"; \
		exit 1; }
	@mygo doctor || true
	@echo "→ Building the shell for $(or $(PLATFORM),android)..."
	@mygo build -platform $(or $(PLATFORM),android) cmd/mygo

# --- Docs site (GitHub Pages) ----------------------------------------------
# site/index.html + descent.css + official.css + assets/ are hand-written sources; everything
# under site/docs/ plus llms*.txt and sitemap.xml is generated from docs/*.md.
# CI (.github/workflows/pages.yml) runs `site-check` then `site` before
# publishing, so a broken internal link fails the deploy instead of shipping.
site:
	@echo "→ Building docs site from docs/*.md..."
	@node site/build.mjs

site-check:
	@echo "→ Checking docs links and heading anchors..."
	@node site/build.mjs --check
	@echo "→ Checking the per-page markdown copies against their pages..."
	@node scripts/markdown-mirror.test.mjs
	@echo "→ Checking the landing catalog against the unit contracts..."
	@node site/build-landing.mjs --check

# The prose-claim gate: no hand-written counts, dead repo paths, invented
# `gogogo` subcommands, an unpublished page, or a Client weight row that no
# longer matches the bytes it names. Measured 1.4s warm, so it is on BOTH
# ci-local and ci-local-fast. Same implementation the pre-commit
# docs-claims job and CI run (they call `go run ./cmd/check-docs` directly).
check-docs:
	@node --check site/docsite.config.mjs
	@go run ./cmd/check-docs

# Rewrites what is generated instead of checking it: the README page index
# from the site MANIFEST, and the MCP tool tables from the catalog the server
# serves. Run it after adding or renaming a page, and after changing a tool
# description in cmd/gogogo-mcp/catalog.go.
docs-index:
	@go run ./cmd/check-docs -write
