# Getting started

This repository is a **GitHub template**. The recommended path is the guided
installer — it asks for a project name, clones the template and renames it.
(The old interactive keep/drop menus are retired: the installer drops the demo
slices by itself (`--recipes`, default `none`), gated on real imports, and
leaves the rest of the tree alone. A servant still goes by hand, guided by the
registry's per-unit `Reason`.)
Manual `gh repo create` + `make rename` still works and is documented below
as the fallback.

## 0. Recommended: the installer

One line, on a machine with only curl + git. It installs `gogogo` and
`gogogo-mcp`, asks, scaffolds, proves, and hands the terminal to `make dev`
(Ctrl-C stops dev):

```bash
curl -sSfL https://raw.githubusercontent.com/calionauta/gogogo/master/install.sh | sh -s -- --run
```

**Prefer your agent?** Install without `--run`, wire the MCP, and let the agent
drive. Same engine, same plans, same proofs — and the agent will read the
`instructions` the server sends before its first tool call:

```bash
curl -sSfL https://raw.githubusercontent.com/calionauta/gogogo/master/install.sh | sh

# Claude Code — the other clients, and the config-file form, are in mcp.md.
claude mcp add gogogo -- $HOME/.local/bin/gogogo-mcp
```

Use `$HOME`, not `~`: the shell expands `$HOME` before the client stores it,
while a config is read literally and a client spawns without a shell — a stored
`~` fails to spawn with `ENOENT`. See [MCP](mcp.md) for Codex, OpenCode, Pi
and the JSON/TOML forms.

Then ask for what you want built. The intended order is `advise_stack` →
`scaffold_plan` → **the agent asks you** for name, owner, directory, shape and
languages → `scaffold_apply`. `confirm:true` guards against an accidental
write; it is not your consent. Skills that teach this end to end:
[`skills/gogogo-adopt`](https://github.com/calionauta/gogogo/tree/master/skills/gogogo-adopt).

**This is a product foundation, not a page builder.** `GET /` redirects a guest
to `/login` and no marketing page ships: a static, landing or conversion page
is another tool's job. A public page **plus** an app behind login does fit —
decide by shape (accounts and state behind a session), not by the word the user
chose.

- No checkout needed: missing directories are cloned first (asks, or `--yes`).
- No Go needed: a user-space toolchain is bootstrapped when missing.
- With Go installed: `go run github.com/calionauta/gogogo/cmd/gogogo@latest --run`
  instead (tracks master; releases pin a version).
- Agents: skip `--run` (it never returns) — the installer prints
  `cd <name> && make dev` for the scripted path.

What it asks (2 questions):

1. **Project name** (`my-app`) — validates like `make rename` does.
2. **GitHub owner** — for the module path (`github.com/<owner>/<name>`).

Realtime (NATS), LLM, and offline sync disable at runtime via env
(`NATS_ENABLED=false`, unset `GOAI_API_KEY`, `OFFLINE_SYNC_ENABLED=false`),
and every removable unit records its manual removal in the registry `Reason`.

What it does, in order: shows the plan with every consequence (never
silent), and on confirmation clones the template when the directory is
missing, renames the product shell and consumer pair (`cmd/<product>` and
`cmd/<product>-mcp`) while keeping `cmd/gogogo` and `cmd/gogogo-mcp` as
developer-only tooling for the tree's Makefile and recipe proof, writes
`AGENTS.md`, then proves it with templ/sqlc, `go mod tidy`, the generated
docs, `go build ./cmd/web` and the toolchain pin surface read from the tree's
files without compiling the pin test (fast path; `--verify` runs the tree's own
pin test and full gate suite when it carries it, and
`gogogo verify --dir <proj>` finishes that suite later on an existing tree);
the fast path prints one line saying so (`verify with --verify or make ci-local-fast`),
and prints the exact next commands
(`cd <name> && make dev` — a child process cannot `cd` its parent, which
is why every scaffolder from `create-vite` to `create-t3-app` prints the
`cd` instead of doing it).

The generated `AGENTS.md` names only the units that survived the trim: a slice
dropped by `--recipes` or a unit trimmed by `--without` is omitted from its
upstream-first sentence, and `docs/unit-contracts.md` is the full inventory for
the tree.

Removal details: [Scope taxonomy](scope-taxonomy.md#removing-a-component).

Non-interactive (CI/scripted) — preview first, then pin `--yes`:

```bash
go run ./cmd/gogogo --name my-app --owner myorg \
  --no-tui --dry-run --format json --dir ./my-app
go run ./cmd/gogogo --name my-app --owner myorg \
  --no-tui --yes --dir ./my-app
```

Scaffold ships every capability. Recipes install on demand
(`gogogo recipe install <dir> --dir ./my-app --yes`); servants opt out at
runtime with their env vars (`NATS_ENABLED=false`, etc.).

### Print the lean preset

The lean preset is one line: a web shape, no demo slices, every optional
servant trimmed, core kept (auth/sessions/RBAC, queue, server, database,
shell, recipe state). It is a dry-run preview; switch `--dry-run` to `--yes`
to apply. `gogogo --help` and `gogogo advise --need lean` print the same line:

```bash
gogogo --name my-app --owner myorg --shape web --recipes none --without dagnats,credits,sounds,search,perf,offline-sync,analytics,graph --no-tui --dry-run --format json --dir ./my-app
```

In this checkout use `go run ./cmd/gogogo` in place of `gogogo`. Add a unit
back later with `gogogo advise` (optional `--without` ids and their removal
paths are listed in `docs/cli.md`).

`--no-tui` without `--yes` prints the plan and stops — the installer never
deletes on an assumption. Exit codes: 0 ok/plan-only, 1 usage error,
2 proof build failed.

TUI tech: the installer is stdlib-only today so `go run` needs nothing else.
The interactive form is structured so it can move to Charm `Huh` + `Bubbletea`
(a 2026-standard, performative Go TUI stack) without changing the removal engine —
see `cmd/gogogo/README.md`.

On success the installer prints the exact next commands — it cannot run
them for you (`go run @latest` executes from an ephemeral module, so the new
project's dev loop stays yours):

```text
gogogo: done — next:
  cd my-app && make dev
  app:       http://localhost:8080 (PORT overrides)
  login:     demo1@demo.app / demo1234456 (prefilled; demo2 same password — second browser for contention)
  app:       http://localhost:8080/ (the flat stack — sign up on first visit)
  workflows: http://localhost:8080/dagnats/ (DagNats console; requires ADMIN_EMAILS)
```

On a host that has a production secrets file (it sets `ENVIRONMENT=production`),
run the dev loop with `ENVIRONMENT=development DEMO_ACCOUNTS_ENABLED=true
SIGNUP_ENABLED=true make dev` so the demo pair is seeded and the login form
advertises it.

### Your agent's skills after scaffolding

The scaffold copies `skills/` (renamed: `<project>-coding-standards`, plus
`gogogo-ui`, `gogogo-adopt` and the vendored pins) but **does not re-register
them**: a host loads a skill by name from `.agents/skills/<name>`, and the
template's symlinks point at template names. So after the scaffold, do one of:

```bash
npx skills add <owner>/<repo>          # the host installs what it understands
ln -sfn ../../skills/gogogo-ui .agents/skills/gogogo-ui   # or link by hand
```

Keep the directory name and the link name identical, or
`make check-skill-frontmatter` fails. Without this the tree's rules exist and
nothing reads them.

## 0b. Opinions before changes: `advise`

When you (or your agent) want guidance instead of a scaffold — which units
for which use-case, how each capability switches off, whether Zig is ever
justified — ask first, install nothing:

```bash
go run github.com/calionauta/gogogo/cmd/gogogo@latest advise --need "offline-first todo with AI"
go run github.com/calionauta/gogogo/cmd/gogogo@latest advise --need "realtime whiteboard" --format json
```

What each core/servant/recipe is *for*, in business language, lives in
[use-cases](use-cases.md) — read it before deciding what to keep.

No `--yes`, nothing written: it reads the capability
registry and prints use-case presets (the units each case exercises), every
capability with its removal note or runtime off-switch, and the three global
rules (Go-first with the profiled-kernel Zig exception, runtime switches
before removal, upstream-first).

Two optional flags turn the opinion into a route. `--intent
update|port|new-feature|scaffold` prints the ordered commands for that
goal (omitted, it is inferred from `--need` and the answer says which it used).
`--dir <path>` adds one stat, and the answer follows the tree: a path that is
not a gogogo checkout gets its own scope — the owned paths worth copying plus
the [`export`](porting-into-an-existing-app.md) route — instead of a table you
cannot install. The `port` route starts with the exact `git clone --depth 1`
command for the template checkout `export` copies out of; pointed at a foreign
tree, `export` refuses with that same command.

The MCP server exposes the same document as `advise_stack` — agents deciding
what to use start there, not at `scaffold_plan`.

Strategy for LLMs: empty `--need` returns the full map (cheapest correct
first call — the document is small). A filtered call that matches nothing
is not a dead end: the capabilities table is always complete, so decide
from it or retry with broader terms — and the scaffold first-run is
withheld until something matches, so a miss never invites scaffolding the
wrong thing. This tool only knows the Go template plus its Zig exception:
an unmatched need gets the full map plus the preset names to retry with,
never a stack label. A Zig-shaped need gets the exception-to-go gate instead
of removal mechanics. Keyword matching is deliberately dumb (exact hits, stem
prefixes, 5+ letter abbreviations — short words never prefix-match) —
phrase the need with template vocabulary (`whiteboard`, `dagnats`,
`offline`, `credits`) when a first attempt misses. Matching is English
plus international loanwords (`site`, `blog`, `email`, `chat`, `wifi`,
`internet` fire in PT/ES/FR/DE too); anything else falls back to the full
map, unfiltered but complete. Then preview
with `scaffold_plan --dry-run` before any `scaffold_apply`.

## 0c. Adding to an existing project

Two cases, sharply different:

**Scaffolded checkout (this template).** The old `add` command is retired
(phase 4: one-way removal beats anchor-patching that cannot see a moved
core): a scaffolded project already carries every unit, and a capability
that does not exist yet is built by `new`, below.

**A feature that does not exist yet.** `new` scaffolds one from the todo
skeleton: handler + page, composition-root wiring, capability unit, RBAC rows,
then templ generate, generated docs, registry conformance, `check-flatdeps` and a
build proof. It works on a tree that already removed units too (the anchors it edits are core):

```bash
go run ./cmd/gogogo new feature reports --dir ./my-app --dry-run
go run ./cmd/gogogo new feature reports --dir ./my-app --yes
```

**Foreign Go codebase (not scaffolded).** There is no auto-adoption:
the installer cannot know your router, module layout, or auth, so it
will not guess. Do instead:

1. Run `advise` (above) for the opinionated shortlist.
2. Read the upstream pattern via `llms.txt` (`AGENTS.md` has the map) —
   Todo is the reference implementation for jobs, SSE, and realtime.
3. Copy the capability's dirs (the registry lists owned paths per
   capability) and wire the handler in `BootChi` + the routes in `buildChiMux`.

## 0d. Keeping it current

The scaffolded `AGENTS.md` records the template revision the project came from,
which is what makes "am I behind?" answerable later:

```bash
gogogo --check-update --dir ./my-app   # tool + project vs the latest release
gogogo migrate --dir ./my-app          # what changed since that base
```

Both are read-only, opt-in, and never run on their own. `migrate` prints a list
to apply deliberately plus the gates that prove the result — the template never
merges into your tree. Details: [Upgrading](upgrading.md).

## 1. Manual fallback: create your repository

```bash
# GitHub UI: click "Use this template" -> "Create a new repository"
# or from the CLI:
gh repo create my-app --template calionauta/gogogo --clone
cd my-app
```

## 2. Rename the project

A fresh copy still says `gogogo` in ~670 places across ~200
files (module path, binary name, container, titles, deploy paths). One command
rewrites all of it and then builds to prove it worked:

```bash
make rename NAME=my-app            # module path + every reference
make rename NAME=my-app OWNER=myorg  # if the repo is not under calionauta
make rename NAME=my-app DRY=1      # preview without writing
```

Then regenerate the published docs, which are built from the markdown:

```bash
make site                          # rewrites site/docs/, llms.txt, sitemap.xml
```

> The rename touches **only this project's** identity. Sibling repositories
> under the same owner (`ai-credits`, `datastar-lint`, `pi-leakguard`) are real
> dependencies and are left untouched — the script shields them explicitly.

## 3. Run it

```bash
make dev
```

Open `http://localhost:8080` — a guest is sent to the login page, a session to
its home — then `http://localhost:8080/todo` for the demo. Sign in with a seeded account
(`demo1@demo.app` / `demo1234456`; `demo2@demo.app` takes the same password).

> The default port is `8080` (override with `PORT`). The default branch is
> `master`.

`make dev` regenerates the Templ components and runs Air for live reload (Air's
`pre_cmd` also runs `bin/datastar-lint`). It does **not** rebuild CSS — run
`make css` when you change Tailwind classes. The committed bundle
(`app.min.css`) is embedded in the binary, so an un-rebuilt bundle ships stale
styles; the pre-commit hook and CI rebuild and diff it.
It is the only command you need on day one.

## Prerequisites

- **Via `go run` (above): Go + git.** Any Go ≥ 1.21 — newer toolchains
  download themselves (`GOTOOLCHAIN=auto`).
- **Via binary (`install.sh`): curl + git.** The script bootstraps a
  user-space Go toolchain (`~/.local/go`, no sudo, existing installs
  untouched) when none is found — or install from https://go.dev/dl/.
  It never links `go` into `~/.local/bin` (that directory is on your PATH, so
  the link would shadow a system Go); it puts `~/.local/go/bin` on PATH for the
  install itself and prints the one line to add to your shell.

Either way the installer verifies tools before touching anything and fails
fast with the exact install command when something is missing. `make setup` (optional
but recommended) — activates the lefthook git hooks so
formatting, lint, and the CSS staleness check run on every commit, and verifies
the agent tooling (`make check-agent-tools`: ripwire, cymbal, xerj, sem). Requires
`go install github.com/evilmartians/lefthook@latest`.

There is no build-tag matrix. `make build` and `go build ./cmd/web` compile
everything — the unified build era means you never pass `-tags`.

## First five minutes

1. `make dev` — the binary boots the flat stack (Turso + owned auth + goqite + SSE Hub) + DagNats +
   NATS, and seeds the demo users on first run.
2. Open `/` — a guest lands on `/login`; there is no public marketing page in the tree.
3. Open `/todo` — sign in as `demo1@demo.app` / `demo1234456`, add a todo, and watch it
   stream through the SSE hub. (`demo2@demo.app`, same password, keeps
   a separate private list, plus shared todos both logins see live — verify in a second browser.)
4. Open `/config` — admin-only view of what the binary decided: env-decrypted
   values, masked secrets, runtime constants, users, sessions and the audit panel.
5. Open `/whiteboard` — collaborative canvas; open it in a second window to
   see presence cursors and CRDT convergence.
6. Open `/notes` — shared plain-text note; type in two windows to see
   concurrent keystrokes merge, with presence and typing indicators.

## Commands

```bash
make build         # Build binary (unified: everything included)
make dev           # Live reload with Air (also re-runs templ + vet)
make templ         # Regenerate .templ Go files after a .templ edit
make css           # Rebuild app.min.css from src/css/input.css (DaisyUI only)
make css           # Rebuild the committed bundle (DaisyUI + its themes)
make lint          # go vet + golangci-lint, full repo
make datastar-lint # Datastar attribute / signal anti-patterns in .templ
make fmt           # gofumpt + goimports check (CI gate; apply via gofumpt -w)
make test          # Race tests, parallel across packages
make ci-local      # Full local gate (= CI): templ + datastar-lint + css-check + golangci-lint + race tests + build
make gui           # Native gogpu/ui window: headless race tests + CGO_ENABLED=0 build → build/gui/
make run-gui       # Open the native window (needs a display + GPU; no CI job builds it)
make signoff       # `make ci-local` + `gh signoff -f` stamp. Default pre-push gate
make setup         # Activate lefthook git hooks + verify agent tooling
make docker-image  # Build and push multi-arch image to ghcr.io
```

> `make check` was removed — it was a redundant subset of `make ci-local`. If a
> doc or muscle memory mentions it, use `make ci-local`.

`make test` is discouraged locally: the remote CI runs the same suite and it
takes minutes. For fast feedback while iterating, scope the tests:
`go test -race -count=1 ./features/todo/...`.

## Adding your own feature

Every feature follows the same pattern — use the Todo feature as the reference
implementation.

1. Create `features/<name>/` with its HTTP handlers + Templ components.
2. Wire it in `internal/server/chi.go` — build the handler in `BootChi` and
   pass its router to one `MountFeature` call in `buildChiMux`.
3. Use **goqite** for async work, the **SSE Hub** for user-facing feedback
   (toasts, progress), and **Datastar** for the reactive frontend.
4. Add the unit's row in `internal/capabilities` (kind, owned dirs/files) so
   agents and the installer know what can be removed together.
5. Add a `Routes()` method on your handler and mount it in `buildChiMux`.

The contract to imitate, in four rules:

1. **Pure HTTP + Datastar** for the user-facing surface.
2. **goqite job** for any work that takes more than ~50ms (LLM, email, exports).
3. **SSE toast** for async feedback to the originating client via `clientID`
   routing.
4. **age-encrypted secret** if the feature needs a credential.

Every existing feature — toast on create, AI suggest, admin unlock, DagNats
onboarding — follows this exact shape.

## Secrets setup

Secrets are read from the environment. For local development there is a helper
that keeps them encrypted at rest with [age](https://age-encryption.org) and
decrypts them into the process environment at boot. **Production does not use
age** — see [Production](#production-secrets-come-from-github) below.

### Two files, two roles

The helper writes two files in `~/.secrets/`. They are not interchangeable, and
only one of them is read by the app:

| File | Mode | Role |
|------|------|------|
| `<project>.env.age` | 600 | **Encrypted. This is the file the app reads at boot.** |
| `<project>.env` | 600 | Plaintext working copy. Source for `--reencrypt`. Not read by the app. |
| `key.txt` | 600 | The age identity (secret key). Never committed. |

The directory itself is mode 700.

```bash
bin/init-secrets
# Generates ~/.secrets/key.txt, writes a template at ~/.secrets/<project>.env,
# and encrypts it to <project>.env.age. Then add the printed export to your
# shell profile:
export AGE_SECRET_KEY=AGE-SECRET-KEY-1...
```

Edit `<project>.env`, then re-encrypt:

```bash
bin/init-secrets --reencrypt
```

`secrets.Load()` runs from `config.Load()`, before anything else reads the
environment: it decrypts `<project>.env.age`, parses `KEY=value` lines, and
re-exports them with `os.Setenv` so the rest of the app sees them via
`os.Getenv`. The project name must match what the app derives from `APP_NAME`
(or the binary name) — otherwise it looks for a different file and boots with no
secrets.

> **The plaintext trade-off.** Keeping `<project>.env` in plaintext is what makes
> `--reencrypt` possible without an editor that understands the encrypted
> format. It is protected by mode 600 inside a mode 700 directory, and it never
> goes to git (`.gitignore` covers `.env`). If you would rather never have
> plaintext on disk, delete the working copy after encrypting and edit by
> decrypting to a temp file — or use
> [SOPS](https://github.com/getsops/sops), which edits the encrypted file
> in place. SOPS is deliberately not a dependency here: it is a large module
> and its `dotenv` store has known round-trip bugs with multi-line values
> ([#965](https://github.com/getsops/sops/issues/965),
> [#1435](https://github.com/getsops/sops/issues/1435)).

`bin/init-secrets` uses the `age` CLI when installed, and otherwise falls back to
`scripts/agehelper`, which uses the same `filippo.io/age` library the app
already depends on — so Go alone is enough.

### Production: secrets come from GitHub

**age is a local-development mechanism only.** In production the secrets file is
rendered on every deploy from GitHub Actions secrets and consumed by the
container through Compose's `env_file` — the encrypted file is not involved.

```
GitHub Actions secrets
  → written to /home/deploy/services/<app>/secrets/<app>.env (mode 600, umask 077)
  → read by the container via deploy/docker-compose.prod.yml: env_file
```

So there is no age key to manage on the server, and nothing to rotate there: the
runner is the vault. `AGE_SECRET_KEY` is only needed on a machine doing local
development.

Full env-var reference in [Configuration](configuration.md).

## Related

- [Features](features.md) — what you get out of the box, and how to remove it.
- [Security model](security.md) — what is enforced, what the production defaults are, and what to review before exposing the app.
- [Scope taxonomy](scope-taxonomy.md) — the rule for deciding what is safe to delete.
- [Upgrading](upgrading.md) — when upstream moves and you want the diff, not a merge.
- [Deploy to your own box](deploy.md) — when you're ready to ship.