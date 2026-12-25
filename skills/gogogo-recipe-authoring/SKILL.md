---
name: gogogo-recipe-authoring
description: "Authoring and owning a gogogo recipe — the copy-and-evolve recipe model. Triggers when: adding a feature to a gogogo project, installing or editing a recipe, filling a slot (dashboard card, settings section, row actions), declaring routes/tables/jobs in a receipt, updating a recipe after editing it, or submitting one to the catalog. Covers what a recipe may own, what it must never touch, and how to stay upgradeable once you have changed the code."
---

# gogogo recipe authoring

A gogogo recipe is **not a package you depend on**. It is a working slice — pages,
handlers, components, tables, a queue job, policy rows — copied into your repository,
with a receipt recording where it came from, and **intended to be edited**. You own the
code the moment it is written.

That single fact decides everything below. Read this before creating a recipe, before
editing a recipe's copied code, and before declaring anything in a receipt.

**Two axes, two words.** A recipe answers *how code is distributed and owned*. It never
answers *what disappears if this is deleted* — that is the removal class, `Kind`
(`core`/`servant`/`feature`), owned by `internal/capabilities`. A recipe can ship a
`feature` (the normal case) and a `servant` never ships as one. The boundary and the
single name per level: [`docs/scope-taxonomy.md`](../../docs/scope-taxonomy.md).

## When to Use

Activate when: adding a feature to a gogogo project, installing or editing a recipe,
filling a slot (dashboard card, settings section, row actions), declaring routes/tables/
jobs in a receipt, updating a recipe after editing it, submitting one to the catalog.

Do NOT activate for: dependency bumps, DaisyUI styling (use `gogogo-ui`), Go concurrency
or lint gates (use `gogogo-coding-standards`), supply-chain or research questions.

## The three parts of a recipe, and who owns each

| Part | Lives in | Owner | Edit it? |
|---|---|---|---|
| **Code** — handlers, components, domain | your tree (`features/<id>/`, or wherever you put it) | **you** | yes, freely — this is the point |
| **Receipt** — `.recipes/<id>.yml` | your tree, committed | you, but it mirrors facts | only through tooling |
| **Declaration** — routes, tables, jobs, slots, policy | inside the receipt | the engine applies it | never hand-edit |
| **DDL** — `migrations/**.sql` in your package | your tree, committed | you | yes, like any code you own |

The rule that follows, and it is the one thing to get right:

> **Code and schema are both copied; ownership is declared.** A recipe ships its own DDL
> under `migrations/` and the ledger applies it under the recipe id, so two recipes may
> both number from `0001`. The declaration must match that SQL in both directions: a
> declared table with no `CREATE` fails the gate, and a `CREATE` the declaration omits
> fails it too. Never own a core table or a column on one — a side table is the answer.

## Before you write: does it already exist?

Measure first: `gogogo profile --dir <proj>` (MCP `tree_profile`) reports each
unit's state (`present`, `partial`, `trimmed`, `absent`, `unmeasured`), the
`dependsOn` neighbours it is still missing and `next` (what can be added now) —
on a foreign tree, state counts plus a `note` instead of rows.

Check in this order, and stop at the first hit. **READ before you copy** — these are
three different acts and only the last two write anything:

1. **Read a slice** — `gogogo recipe source <id>` prints a recipe's code file by file
   (receipt file set, or a catalog entry, or `--src <bundle>`), and says which files
   still match the reviewed bytes. No receipt, no copy, nothing to update later. Use
   this to learn the shape and then write your own. MCP: `recipe_source`.
2. **The reference slice** — `features/todo` is the living in-tree example every recipe
   is derived from: handler shape, page shape, signals, policy rows, the receipt.
   `features/kiosk` is the worked instrumentation example — one table, one page, one
   declared outcome. Read either with `recipe source`.
3. **The official catalog** — `recipe install <id>` copies it and writes a receipt you
   can update. Do this only when the operator wants the copy OWNED: a receipt is an
   update debt, and copying code you are about to rewrite is worse than reading it.
4. **The scaffold** — `go run ./cmd/gogogo new feature <name>` writes a handler, a page,
   the wiring, the capability entry, the policy rows, locale stubs for every language
   this product ships, then proves the build. Use it as the starting point; a hand-rolled
   slice will miss a gate.

A bundle (a directory with `.recipe.yml`) is what you point `recipe install` at when the
code must travel to ANOTHER tree; the template ships none.

When a recipe is derived from others, record `basedOn: [id, …]` in the receipt and the
manifest. It is provenance, not a dependency: one primary slice is copied, and the others
contribute patterns (a component, a slot, a query shape), never a second registration.
Two copied routing slices collide by construction; the seam refuses the duplicate route.

Installing a recipe is a *build* operation, not a runtime one: nothing is resolved at
run time, so nothing drifts on a running host.

## What a recipe may own — and the four things it may never do

**May own:** its directories; its own tables (prefixed with its id); its own routes
(absolute patterns); its own job types (prefixed `ext:<id>:`); its content in a declared
slot; its own policy rows.

**May never:**

1. **Own a column on a core table.** Need extra data about a core entity? Own a side table
   keyed by the entity's id. `todos` (the legacy seed), `users`, `sessions`, `security_events`,
   `schema_migrations` and `config` are core, and a declaration naming one is refused.
   The built-in `todo` unit is the one deliberate exception: it ships its
   own `ext_todo_todos` table through the same declaration gate, so runtime
   queries may only target that table and a recipe can never claim `todos`.
   The check reads your SQL too, not only the declaration: a migration that `ALTER`s,
   `DROP`s, indexes, seeds or triggers a core table is refused at boot, while a foreign key
   that merely *references* one (`REFERENCES users(id)`) is the correct way to scope your rows.
2. **Add a step inside a core handler.** No hook that runs "when the user saves a todo".
   If you need that, the hook belongs in the recipe surface as a real seam — or the
   feature does not belong in a recipe yet.
3. **Render a page's frame.** Fill a slot with content; the owning page owns the card,
   the grid and the layout. A recipe that draws its own frame breaks when the page changes
   its layout, which is exactly what the slot contract exists to prevent.
4. **Ship a migration the user is expected to edit.** See above.

## Slots: the four declared shapes, three of them rendered

A slot has a **declared shape**, because a slot without a container contract means
"somewhere in this page" and that is where layout rots. A shape is not an offer:
only a slot with a **host page in this build** can be filled.

| Slot | Shape | Rendered in | You supply |
|---|---|---|---|
| `settings.section` | `section` — a block in the settings column | the settings page | a form section plus its **own** save endpoint |
| `nav.sidebar` | `entries` — a list of destinations | the shell rail | a label, a root-relative href and an optional `internal/icon` catalog key, not a fragment |
| `record.row-actions` | `actions` — declarative data | the todo row | label, href, verb, optional confirmation — **not** a component |
| `dashboard.card` | `cell` — one grid cell, narrow | the dashboard page (`features/dashboard`, GET `/dashboard`) | a title and rendered content; the dashboard owns the card and the grid |

`record.row-actions` is data on purpose. A component would need the owning recipe's entity
and its authorization decisions, which is the hook-inside-a-core-handler failure arriving
through the UI. Declared as data, the owning page keeps its authority.

A slot with no host page is refused like an unknown id — at registration, by `recipe install`
before a single file is copied, and by the catalog review. It is never accepted and then
dropped, because a contribution nothing draws is indistinguishable from a feature nobody built.

## Declaring, so the drift check can work

The receipt is what makes "is this still what it claims" answerable. It records:

- `upstream{repo, ref, path}` — where the pristine baseline lives
- `files{path → sha256 of the pristine content}` — **hashes, not a version string**: a
  version cannot tell you which lines you changed, and its absence is why shadcn's diff is
  only two-way
- `declaration{tables, routes, jobs, slots}` — the append-only surface

Keep the declaration in step with the code. A declared route the code does not register is
a drift **failure**, not a warning: it ships a nav entry that leads nowhere. A declared job
the code does not register burns CPU forever.

The **hashes** are a separate record from the declaration, and they rot quietly in the one
place nobody looks: the template's own receipts. `gogogo recipe receipts` answers "do the
declared hashes still describe the tree?" and `--write` re-hashes in place (the lines only;
the files stay yours). It is a different question from `recipe status`: `modified` is *your*
edit and is fine in a fork, but a migrated or mechanically-rewritten tree can leave the
record behind, and then `recipe install` copies wrong, `--recipes` prunes wrong and
`recipe test` derives the wrong package scope. It runs in `make check-recipes`.

### Metrics: one list, two kinds

A **metric** is one `COUNT(*)` over a table the recipe owns. Both readings are
metrics — the `kind` says how strong the claim is:

- `activity` (default): how much happened. No denominator, no claim.
- `outcome`: whether the job got done, for whom, and how often it went wrong —
  the same list, with `kind: outcome`.

```yaml
metrics:
  - label: Orders confirmed
    query: "SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ?"
```

An **outcome** is that same list with `kind: outcome` — declared as a **pair of
counts** plus the counterMetrics readings that qualify the ratio:

```yaml
metrics:
  - label: Orders confirmed
    query: "SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ?"
  - kind: outcome
    id: order_without_repair
    job: Receive the order you asked for without fixing a misread order
    beneficiary: user            # user | operator — never both
    success: { label: Orders without repair, query: "SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ? AND corrected = 0" }
    total:   { label: Orders confirmed,     query: "SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ?" }
    counterMetrics:              # a COUNT, not a token — shown beside the ratio
      - { label: Orders corrected, query: "SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ? AND corrected = 1" }
    window: session              # session | day | none
```

Four rules, and the reference has the rest (field-by-field gates, denominator
pitfalls, the questions to ask the operator, the tests, non-goals):

- **Do not invent one.** Propose the job, the beneficiary, the pair and the
  counterMetrics reading; wait for the operator before declaring.
- **Every count is `COUNT(*)`** over `declaration.tables` — an outcome query on
  a table you do not own is refused, and there is no event stream or log query
  to fall back on.
- **A counterMetrics is a column you write** (`corrected`), so the ratio cannot
  drift from the rows. One reading; two usually means two outcomes.
- **Zero denominator is "no data"**, rendered `—`; never manufacture a `1`.

`kind: activity` (or no `kind`) is the cheaper half — declare one when the
surface shows a number, an outcome when it shows a ratio.

Read `references/metrics.md` (relative to this skill) before declaring or
changing either.

### Strings: ship them with the recipe

A recipe's UI text lives in the recipe, under `locale/<tag>.json` — the same
flat map the core catalog uses, read through the optional `Translations() fs.FS`
seam (beside `Migrations()`). Keys are **unprefixed**: a key `title` in
`features/kiosk/locale/en-US.json` is looked up as `kiosk.title`, because the engine
prefixes every recipe key with its id. That is what lets two recipes both say
`title` and lets deleting the recipe delete its strings with no core edit.

```json
// features/kiosk/locale/pt-BR.json
{ "title": "Quiosque", "confirm": "Confirmar" }
```

Rules:

- **Ship every supported locale, or accept a warning.** A missing `pt-BR.json`
  falls back to English (the page still works) and logs a coverage gap. Do not
  translate half a page and call it done.
- **A JS label is a data attribute.** When a script rewrites `textContent`, put
  the translation in `data-label-*` and have the script read it — hardcoding the
  word in JS is the one string the catalog cannot reach.
- **Keep the core keys out of the recipe.** `nav.*`, `prefs.*`, `login.*` belong
  to the app; a recipe translating them would shadow core copy the operator owns.
- **Declared labels are strings too.** A metric `label` is data the declaration
  shows on the dashboard, so it does not live in `locale/*.json` (that map is
  for page copy). Translate it in the declaration's own `translations:` block,
  one entry per shipped tag:

  ```yaml
  metrics:
    - label: Orders confirmed
      query: SELECT COUNT(*) FROM ext_kiosk_orders WHERE owner = ?
  translations:
    - locale: pt-BR
      metrics:
        Orders confirmed: Pedidos confirmados
  ```

  `en` needs no entry — the declared label *is* the English spelling. Every
  other tag this product ships does: `recipe check` blocks a declaration that
  translates one language and not another (a mixed-language metric grid is the
  failure the check exists for), and `make check-locales` runs that gate on the
  tree. The wording travels with the slice, so an uninstall takes the words
  with the code and a third-party recipe keeps its own language.

### The chat panel is yours; the shared catalog is not

A recipe's chat surface is its own `PanelProvider` over `comp.SlicePanel`, and
its `View` must return the component the feature's page renders — never a copy.
Do **not** add a feature-shaped component to `features/genui/components`: that
catalog is advertised to every model in every install, and the flat-deps gate
forbids the cross-feature import it would need. Reuse the generic leaves
(`data_table`, `text_note`, `plan_cards`, `section`) and declare your own name as
a panel.

## After you edit the code — this is the part people get wrong

Editing is expected. Losing the ability to update is the cost, and it is manageable:

| What you did | What an update does |
|---|---|
| Changed nothing | fast-forwards silently |
| Edited a file upstream did not touch | **your bytes are kept**, never overwritten |
| Edited a file upstream also changed | a real conflict, resolved by git — not guessed |
| Deleted a file | stays deleted; not resurrected |
| Upstream dropped a file you never touched | cleaned up |

So: **keep your changes in commits, not in one giant uncommitted blob.** The update path
uses git as the arbiter, and the receipt supplies the third input git does not have — the
pristine baseline. A user who edits and never commits has thrown away the only thing that
makes an honest merge possible.

If you diverge substantially, say so in the recipe's own README: what you changed and why.
That note is what a future you (or a successor) reads before deciding whether to take an
upstream fix.

## Submitting to the catalog — optional, always

A recipe is usable the moment it builds. A catalog entry is **a review, not a licence
to exist**. Submit when you want the claim "this was read, its declaration matches its
code, and it behaves under these installed sets".

A reviewed entry records the version, the file hashes, the dependency closure, the slots,
and the installed sets the review actually exercised. Two consequences worth knowing before
you submit:

- **The review is per version.** A new version needs a new review; do not expect an entry
  to carry forward.
- **The dependency closure is part of the cost.** A recipe that drags a model framework
  costs every operator tens of megabytes of binary; the same recipe using only the
  standard library costs almost nothing. Declare it, because it is invisible in your diff.

## Actions: which routes need a headless verb

A user who builds on gogogo does not open your UI to work — an agent does,
headless. Two different agents, two different binaries:

- **The builder's agent** runs `gogogo recipe invoke` / MCP `recipe_invoke`,
  from a checkout. Developer client: it validates your verb against your
  receipt, so it can only call what you declared.
- **The product's user's agent** runs the product's own `cmd/product-mcp`,
  which ships with the product and asks the server
  (`GET /api/ext/descriptors`) what exists. It has no checkout and cannot
  install or rewrite anything. Never ship the installer MCP to them — it
  rewrites source trees.

Both are thin callers of `internal/productapi`, so both see the same
session, the same loopback rule and the same status codes. A verb you
declare is reachable from either; a verb you omit is reachable from neither.

Every mutating route (POST/PUT/PATCH/DELETE) your recipe declares — and every
GET create page, bound through `browserPath` as described below — must either:

- appear as an `InvokeAction` (closed verb, declared route, closed `Params`
  set, a one-sentence `description`, and `paramHelp` for the params) so the
  call can be discovered and chosen, or
- appear under `omitted:` with the declared route and a **non-empty reason**.
  Auth endpoints, streaming routes (`/stream`, `/events` — they never
  complete headless), async/demo-only routes, and destructive-only endpoints
  are the normal cases. An unexplained omission is the gap the check reports.

Placeholders are the handler's own names (`{id}`, `{docID}`, …), declared in
`pathParams`, and every value must be a UUID (the repository's id shape).
Declare them explicitly:

```yaml
actions:
  - verb: toggle
    description: Toggle one row; the caller must own it.
    route: {method: POST, pattern: "/api/items/{id}/toggle"}
    pathParams: [id]
    paramHelp: {id: The item's UUID.}
```

The dispatcher removes each declared path param from the body, validates it as
a UUID, and substitutes it into the URL before the handler runs. The declared
set must match the pattern exactly; a slug is still a future typed-format
decision, not something to guess.

Two more locations exist because real handlers read more than a form body, and
the bridge never guesses which:

```yaml
  - verb: edit
    description: Apply one batch of text ops to a note.
    route: {method: POST, pattern: "/api/notes/{docID}/op"}
    params: [body]
    pathParams: [docID]
    query: [clientID]          # handler reads r.URL.Query(), not the form
    rawBody: body              # param sent verbatim as application/json
```

`query` names params forwarded on the URL instead of the body. `rawBody` names
the one param whose value is the raw request document — the escape hatch for a
handler that decodes nested JSON; with it set, every other param must travel in
the path or the query, because the body slot holds one document. Both stay
inside the closed param set, so an undeclared key is still refused.

Read routes (GET `/api/...`) may be declared when an agent needs structured
read access; a UI page GET is not an affordance and is never required. A read
that an agent needs after an async write is required, not optional: chat's
answer arrives on the stream, so the recipe also declares a JSON history route
rather than leaving the result readable only by a browser.

### Create pages: a GET that mints a record

A `/new` page (the template's create-page convention: `GET /notes/new`,
`GET /whiteboard/new`) writes a row and answers a redirect. It is a mutation the
method rule cannot see, and a headless caller cannot use it — the id it needs is
in a `Location` header, not in a reply body. Such a page must be bound to the
action that creates the same record:

```yaml
actions:
  - verb: create
    description: Create an empty note and return its id and page path.
    route: {method: POST, pattern: "/api/notes"}
    browserPath: /notes/new      # the human face of the same capability
```

`browserPath` must name a declared GET route, and every declared GET route
whose last segment is `new` must be named by one action: an unbound create page
is refused by `recipe check --strict-headless` and by the catalog review. The
POST route answers the new id as JSON (`{"docID": "…", "path": "…"}`) so the
agent can chain the write; a redirect is not a headless contract.

A second GET-write shape is allowed and is **not** coverage-visible: claim-on-open,
where opening a doc id with no row registers it to the first signed-in visitor
so a shared link works. Two bounds keep it honest, and both need a test: it is
insert-only (`ON CONFLICT DO NOTHING`, never an author rewrite), and it only
creates the caller's own authorship of a row that did not exist — it never
changes an existing record. Anything else that writes behind a GET is a create
page (bind it) or a defect.
The gate enforces the structural half in both directions: an action whose
route is not declared is uncallable, and a receipt whose verbs drift from
the code is a failure. Coverage is enforced, not suggested: the catalog
review **refuses** an entry whose mutating route is neither an action nor an
omission, and `make check-recipes` runs `recipe check --strict-headless`, so
a bundled slice cannot ship a mutation no agent can call. That run reads
`.recipes/<id>.yml`; `assertDeclarationsMatchMounts` in `internal/server` runs
the same rule over the compiled `Declaration()` as well, which is what covers
a slice with no receipt at all (`config-view` is one — its three admin
mutations are declared omissions because letting an agent change a role or
toggle a capability is an agent authoring its own permissions). A verb with no
description, and an installed recipe with no `summary`, are graded by the same
strict run. `recipe describe` shows the omissions and their reasons, which is
how a reviewer tells a decision from a forgotten route.

The mount is where this starts: `MountFeature` takes a `recipe.Provider`, so a
unit cannot put routes on the tree without a declaration to grade. Three shapes
are legitimate, and picking the wrong one is the mistake to avoid:

| shape | when | example |
|---|---|---|
| `Declaration` with actions/omits | a product surface | notes, todo, config-view |
| `Roles() == [RoleAuthServer]` | the unit ISSUES the credential | `auth` — see below |
| `MountInfra(owner, reason, router)` | serves files or tooling, claims no surface | sign-in forms, pprof |

`auth` is the one that reads as an exception and is not. Its 22 routes are the
grant machinery, not forgotten product actions: per draft-klrc-aiagent-auth-02,
"OAuth negates the need for the Agent to have access to a User's credentials",
and MCP 2026-07-28 gives user interaction to the authorization server. An agent
never signs in — it arrives holding a bearer this unit minted. What it MAY do
with its own session (read it, sign it out) is declared as real verbs;
sign-out-everywhere is an omission because it is step-up. Declaring those two as
omissions instead would forbid what the standard model allows.

### When the deferred pieces become necessary

| Piece | Trigger to build it | Signal that does **not** trigger it |
|---|---|---|
| **Typed param values** | A handler genuinely needs non-string input (int/bool/list) that form parsing mishandles. | Wanting JSON-schema aesthetics; names-only is enough until then. |
| **Machine identity (API token)** | An external client must act headless without a browser login, and the threat model in `docs/mcp.md` is accepted. Reuse the `Role` subject verbatim. | "I'll need auth later" with no external consumer yet. One auth pillar only. |
| **Remote client (non-loopback)** | An operator must drive a deployed server from another host. | Adding a public URL before the machine-identity policy exists. Loopback is the v1 trust boundary; use SSH/Tailscale. |

## The install contract

An installable recipe directory carries a manifest beside the tree it copies:

```yaml
# .recipe.yml — the installable half. The receipt (.recipes/<id>.yml) is
# written by the installer; this file is what you author.
id: timer
summary: A timer with one page and one owner-scoped session table.
version: v1.0.0
author: {name: Your Name, email: you@example.com}   # credit travels with the copy
released: "2026-11-13"                              # the date this version shipped
basedOn: [todo]                                     # the slice(s) this was derived from
upstream:
  repo: github.com/calionauta/gogogo
  ref: v0.56.0
module: github.com/calionauta/gogogo
register: features/timer/handlers
declaration:
  routes:
    - {method: GET, pattern: /timer}
    - {method: POST, pattern: /api/timer/start}
  tables: [ext_timer_session]
  actions:
    - verb: start
      description: Start a timer session for the calling owner.
      route: {method: POST, pattern: /api/timer/start}
      params: [secs]
      paramHelp:
        secs: Seconds to run; omit for the default.
```

`author` is whose work this is — it survives the copy, so a reader of the
installed slice can credit and contact the author. `released` dates the version
and is recorded by the CATALOG review (a bundled recipe has no separate release
date: its release is the template's); on install it is copied into the receipt,
so "which release is installed?" is answerable without a changelog. A catalog
entry requires `author.name` and `released`; a local manifest may omit them
while drafting. `summary` is what `recipe list` / `recipe_describe` show; without it an
installed recipe falls back to the upstream repo path. `go run ./cmd/gogogo
new feature <name>` writes both the summary and one described action, so a
scaffold starts with a complete discovery surface; replace the scaffolded
`ping` as the slice grows.

`version` is the author's version claim (`vMAJOR.MINOR.PATCH`). Install
records it in the receipt, and `recipe outdated` compares it with the latest
reviewed catalog entry (`catalog/<id>/<version>.yaml`) — omitting it means
the freshness check honestly reports unknown.

`register` names the copied package that exports the one function the composition
root knows:

```go
func Register(reg *recipe.Registry, d register.Deps) {
	reg.Add(NewHandler(d.Cfg, d.Auth, d.Queries).Recipe())
}
```

`module` is the module your imports were written against; the installer rewrites
it to the target tree's own module in copied `.go`/`.templ` files (never in
prose). `register.Deps` is the seam's promise (config, auth, store, SSE hub). A
field appears there by a core decision, not by request: needing something else is
a conversation about the contract, never a local workaround.

A recipe that publishes a domain fact does it **after its write commits**, on
the shared bus: `d.Events.Emit(ctx, events.Event{Name: "<id>.<fact>", ...})`.
`Emit` is nil-safe, the bus is best-effort (not an audit trail — `security_events`
stays the durable record), and a name is prefixed with the recipe id. The receipt
does not declare `events:` yet, so there is no gate to lean on: keep the
taxonomy small and documented in the recipe's own page. Contract:
[`docs/hooks-analytics.md`](../../docs/hooks-analytics.md).

The installer turns receipts into `internal/server/recipes.gen.go` — the one
generated file `buildChiMux` calls. Never edit it by hand: `gogogo recipe
install|update|uninstall` regenerates it, and a removed recipe is skipped so the
file never imports a package that is gone. The receipt keeps the record after an
uninstall, because the data still needs an owner.

**Install finishes the job the tree needs to build.** It does not hand you a list
of follow-up commands:

- **Pages.** The copied `.templ` files are generated with the module's own pinned
generator (`go tool templ generate`), so the tree compiles without you running
`make templ`.
- **Queries.** A recipe that declares tables gets its DDL mirrored flat into
`internal/db/recipe_schema/<id>__<migration>.sql`, which is where `sqlc` reads it,
and install then runs `sqlc generate`. `sqlc` is a standalone binary, so when it is
not on `PATH` the install says so and names `make sqlc` — that is the one step an
install can defer, never a step it leaves you to discover.
- **Policy.** The declared routes get their rows in `internal/rbac/casbin/policy.csv`,
inside a block marked with the recipe id. Without it every signed-in user gets a 403
in production: the policy decides reachability by path, and a route it has never seen
is denied. `recipe uninstall` removes exactly that block, and a re-install rewrites it
from the declaration — so never hand-edit inside the markers, and never add a row
beside them for a route the recipe declares.

Ship the migrations at `<your package>/migrations/**.sql` — the path segment is the
only anchor the installer has, since it cannot see inside your `Migrations()` call —
and leave the mirror alone: `recipe status` reports a migration edited after install,
and `recipe install` is what refreshes the copy.

A recipe that contributes a sidebar entry **moves the shell's page digests**, so
the page-structure gates go red on install and again on uninstall. That is the gate
working, and the installer prints the command that re-blesses them
(`PAGES_DIGEST=update go test ./internal/server -run TestPagesDigest`); read the
diff before you run it.

## Tests travel with the recipe — and they are not optional

Tests are **files like any other**: `_test.go` files live inside the copied tree, are
hashed in the receipt, and run with `go test ./...` after install. That answers the
grouping question without a new mechanism — an uninstalled recipe has no files, so it
has no tests to skip; nothing needs a runtime filter.

Three rules make that useful rather than decorative:

1. **A recipe that mounts routes must ship at least one test.** `recipe check` reports
   zero test files as an **error** for a route-owning or code-registering recipe (a
   warning for a data-only one: tables and metrics, no routes). `make check-recipes`
   runs the checker in `ci-local-fast`, so this blocks the gate, not a review comment.
2. **A test that cannot fail is not a test.** `go run ./cmd/check-test-value` blocks a
   vacuous `Test` (no assertion at all) tree-wide, in pre-commit and in CI — so an
   installed recipe gets the same guard as core code for free. A test that only asserts
   `err == nil` is reported as a warning.
3. **Assert the wire symptom, not the plumbing.** Status code, body, the row on the page,
   the other account's view. "It called the function" is the failure mode both gates
   cannot see, and the one reviewers read as coverage.

The shape to copy is `features/kiosk/handlers/recipe_test.go`:
declaration vs mounted routes in both directions, the write asserted at the wire, owner
scoping asserted from a second account, and the session check pinned from an anonymous
request. Run them without guessing paths:

```bash
make test-recipe R=timer                 # package scope derived from the receipt
go run ./cmd/gogogo recipe test timer --race=false --run OwnerScoped
```

**Why no `tests:` field in the declaration.** The declaration is the append-only half the
engine *applies* (tables, routes, jobs, slots, actions, metrics, panel); tests are applied
by nobody. The receipt already enumerates every installed file with its SHA-256, so a
second list could only disagree with the first — and both disagreements are silent: a
declared test that was deleted, or a real test nobody remembered to declare. "How to run
this suite" (build tags, a required NATS/browser) stays in the test itself, where the
`Skip` reason is, not in a manifest.

Red-proofing is still yours to claim, because no machine can verify that a test was red
before the code existed. The RED/GREEN/PROVE ritual (`AGENTS.md`) is the author's
obligation; the gates verify the part that is checkable — the test exists, it can fail,
and it names the behavior. The catalog review is where "is this test worth anything" gets
judged by a human, which is why a receipt is pinned to a reviewed version.

## Checklist before calling it done

- [ ] The declaration names every route, table, job and slot the code actually provides
- [ ] Every table is prefixed with the recipe id; no core table or core column is claimed by a
      declaration OR acted on by a statement (`ALTER`/`DROP`/index/seed/trigger)
- [ ] Every declared slot is one this build renders, and your code contributes it (`recipe status`
      reports a declaration that names a slot nothing contributes)
- [ ] Every job type is prefixed `ext:<id>:`
- [ ] No route collides with an installed recipe (the seam refuses this before the build,
      naming both owners — read the message, it tells you both)
- [ ] Slot content renders inside the owner's frame, with the declared shape
- [ ] `features/todo` was consulted before inventing a structure
- [ ] At least one `_test.go` ships with the recipe, it asserts a wire symptom, and you
      hand-mutated the code once to watch it fail (`make test-recipe R=<id>` is green)
- [ ] An outcome, if declared, is a success/total pair over a declared table, and every counter signal appears in the code
- [ ] `version: vX.Y.Z` declared in `.recipe.yml` (`recipe outdated` compares it against the reviewed catalog entry — without it the freshness check honestly reports unknown)
- [ ] Your deliberate edits are committed, and the recipe README says why you diverged
- [ ] The build is green, including the gates the project already enforces; on a tree
      scaffolded with the fast default, `--verify` (or `gogogo verify --dir <proj>`) closes
      the deferred gates

## When the recipe model does not fit

Say so rather than bending it. Three cases where it genuinely does not:

- **You need a hook inside a core handler.** That is a request for a new seam, not a recipe.
- **You need to add a column to a core table.** Own a side table instead.
- **You need install without a rebuild.** Then you need an out-of-process seam, which this
  project deliberately does not ship as the default: a local socket round trip measures
  ~22 µs, which is unusable in a per-row render path. Ask before building it.

## Examples

### Example 1: Scaffold a new recipe

**Input:** "Add a timer timer recipe."

**Steps:**
1. Run `gogogo new feature timer` — writes handler, page, wiring, capability row, RBAC rows, proves the build.
2. Declare `metrics` (COUNT) and `panel` (PanelSpec) if the recipe has a list slice; add
   `genui_panel.go` on `comp.SlicePanel` (the scaffold emits the skeleton).
3. Run `gogogo recipe check timer --format json` — fix errors before boot.

**Output:** "timer installed with dashboard metric + chat panel; recipe check healthy (score 100)."

### Example 2: Declare a metric and panel

**Input:** "My recipe stores `ext_notes` rows; show a count on /dashboard and a `notes_list` in chat."

**Steps:**
1. Add to `Declaration`: `Metrics: [{Label: "Notes", Query: "SELECT COUNT(*) FROM ext_notes WHERE owner = ?"}]`
   and `Panel: &PanelSpec{Component: "notes_list", Prompt: "notes_list {scope: all|mine} …", Writable: []string{"scope"}}`.
2. Implement `genui_panel.go` calling the feature's own page component (never a copy).
3. Mirror the same in `.recipes/<id>.yml` so drift check passes.

**Output:** "dashboard card appears with zero dashboard edits; chat can emit notes_list."

## Edge Cases

### Declared route the code never registers
- `recipe status` / drift reports a **failure** (nav entry to nowhere). Fix the code or the
  declaration — do not downgrade to a warning.

### Table claimed but no CREATE in the recipe's SQL
- The gate fails: a declared table must appear in the recipe's own SQL. Add the migration
  under `migrations/` or drop the claim.

### Core table claimed (`users`, `sessions`, `todos`…)
- Refused. Own a side table keyed by the core entity's id instead. The built-in `todo`
  exception (`ext_todo_todos`) is the only sanctioned shape — runtime queries may target
  only that table.

### Slot with no host page in this build
- Refused at registration and by `recipe install` before any file is copied. Check the slot
  list against the build's rendered surfaces.

### Non-COUNT metric or multi-writable panel
- `MetricProblems` / `PanelProblems` fail fast at boot: use `SELECT COUNT(*)` with exactly
  one `?` when owner-scoped, a snake_case component, and exactly one writable prop (the slice).

### Uncommitted edits before `recipe update`
- The update path needs commits as the merge base. Commit first; an uncommitted blob
  throws away the only honest three-way input.

### Page digests go red after sidebar install
- Expected. Reinstall moved shell markup — re-bless with
  `PAGES_DIGEST=update go test ./internal/server -run TestPagesDigest` after reading the diff.

## Test Cases

### Should activate
- "Add a feature to a gogogo project"
- "Install this recipe into my checkout"
- "Override the todo list in my fork"
- "Declare routes/tables/jobs for my slice"
- "Fill the dashboard.card slot"
- "Submit my recipe to the catalog"

### Should NOT activate
- "Bump a Go dependency" (dependency principles, not recipes)
- "Render a new DaisyUI component style" (use `gogogo-ui`)
- "Add a goroutine in an existing handler" (use `gogogo-coding-standards`)
- "Explain the supply-chain scan" (research, not recipe authoring)
