# Desktop & Mobile

The same Go backend (flat stack: Turso + owned auth + queue + handlers) runs as a
**native desktop app** via Wails v3. The desktop build reuses 100% of the
business logic — it boots `internal/server.StartChi`, serves the flat stack in a
goroutine, and opens a webview window on it over loopback HTTP.

It is a **separate build target**, not part of the default web build/test loop,
and **no CI job compiles it**. It pulls in Wails v3, which requires GTK + WebKit
dev libs (`libgtk-4-dev libwebkitgtk-6.0-dev`) that only exist on desktop build
hosts. `cmd/desktop` carries **no build tag**, so `go build ./...` and
`go test ./...` from the repo root *do* compile it and will fail without those
libs. What excludes it is the package list: `scripts/web-packages.sh` filters out
`/cmd/desktop`, `/cmd/gui` and `/cmd/mobile`, and that list is what `make build`, `make test`,
`make lint` and web CI use. So the exclusion is explicit in the tooling, not
implicit in the Go toolchain — run `make test`, not a bare `go test ./...`, on a
box without the desktop headers.

The build recipe is `make desktop`, documented below. It is the only gate: a
change that breaks the shell compiles nowhere else, so run it before pushing if
you touched `cmd/desktop` or one of its direct imports.

## Build commands

Building them means installing GTK/WebKit (Linux) or having the macOS SDK, and a
gate on that install is not worth the minutes when the binary ships nowhere. The
build is local, and the commands below are the whole recipe.

**Prerequisites, by host:**

| Host | Needs |
|---|---|
| macOS | Xcode Command Line Tools (`xcode-select --install`) — the SDK, CGO on. Nothing else. |
| Linux (Debian/Ubuntu) | `build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev` |
| Windows | WebView2 runtime (ships with Windows 11) plus a C toolchain for CGO |

```bash
# Native desktop binary — plain go build, no wails CLI needed
make desktop            # → build/desktop/gogogo-desktop
make desktop-smoke      # THE GATE: build, open the window, prove it loaded
make run-desktop        # build, then open the window
# MyGo peer shell — plain go build, no mygo CLI needed (packaging only)
make mygo               # → build/mygo/gogogo-mygo (loopback webview over StartChi)
make mygo-smoke         # THE GATE: build, open the window, prove it loaded
make run-mygo           # build, then open the MyGo window
# or, with the output under build/ and cross targets available:
./scripts/desktop-build.sh              # native (host OS/arch)
./scripts/desktop-build.sh cross-windows
./scripts/desktop-build.sh cross-darwin
./scripts/desktop-build.sh cross-linux
```

`make desktop` only compiles, and a shell can compile, boot, serve — and never
show a window (`app.Run()` creates none). **`make desktop-smoke`** is the gate
that observes the window: it launches with a temp database, waits for the
webview's own `GET /` and `/static/app.min.css` in the flat stack's access log,
then checks first-run signup and the single-instance lock. Run it before pushing
any `cmd/desktop` change. `SKIP_BUILD=1` reuses the binary; `KEEP=1` keeps the
temp dir. `make mygo` is the compile gate for the MyGo shell (vet + build, no
window needed); the E2E proof (cookie + SSE, `ENVIRONMENT=dev` + isolated DB)
lives in [MyGo: the spike and the shell](research/mygo-2026-11.md).

The Wails v3 shell is an ordinary Go program importing `pkg/application`, so
the CLI is not required to compile it. `make desktop` runs
`go build -o build/desktop/gogogo-desktop ./cmd/desktop`.

> **`wails3 build` does not work in this repo.** It takes no `-o` flag, and it
delegates to `wails3 task build`, which needs a `Taskfile.yml` at the repo root
— this repo uses `make` instead. `make wails-build` is kept only as an explicit
"why not" target that exits with the reason.

> **Version pin.** The pin lives in `go.mod`
> (`github.com/wailsapp/wails/v3`). Nothing else carries a copy, because nothing
> else builds it — no CI job, no Makefile variable. Bump it by editing `go.mod`.

## Cross-platform previews (wails-cross, opt-in)

One Linux/macOS machine builds all three OS targets through the `wails-cross`
Docker image (Zig + macOS SDK, one-time ~800 MB). The image is built from the
wails source checkout — `wails3 task setup:docker` cannot be used here because
it needs a `Taskfile.yml` at the repo root:

```bash
make desktop-setup-cross   # one-time: clones wails + builds the image
make desktop-cross         # win+mac+linux previews into build/cross/
./scripts/desktop-build.sh cross-windows   # or cross-darwin | cross-linux
```

`cross-universal` (macOS amd64+arm64 via lipo) is **not** wired: it needs
`wails3 task darwin:build:universal`. Build both arches individually and combine
with `wails3 tool lipo` instead — the script's error message says exactly this.

Use previews for smoke tests without paying for three native machines. **macOS
cross binaries are unsigned** — sign + notarize on a Mac before distributing.
Nothing in this repository signs or notarizes, and nothing ships these previews:
they are a local convenience.

**Nothing runs any of this in CI.** The cross image is an ~800 MB download plus a
Docker build, and the native build needs GTK/WebKit or the macOS SDK — both are
costs a shared runner should not pay for a binary no release attaches. Run the
commands above on your own host; if you distribute the shell, add signing as your
own step.

## The other native-shell option: nanoui (Zig)

Wails is the full-app desktop path: same Go binary, webview front end. When
the requirement is a *native* UI instead (drawn by the OS/GPU, not HTML in a
webview), the named direction is [`justrach/nanoui`](https://github.com/justrach/nanoui)
— desktop apps in Zig, immediate-mode views, Metal on macOS and a CPU
rasterizer on Linux/Windows, optional webview pages with a generated typed TS
client, headless `ui.Tester`, ~0.7 MB, MIT.

```zig
const Counter = struct {
    n: i64 = 0,
    fn view(s: *Counter, c: *ui.Context) void {
        const col = ui.div(c).column().sizeFull().center().gap(16);
        defer col.end();
        ui.textf(c, .{ .size = 56, .weight = .bold }, "{d}", .{s.n});
        if (ui.button(c, "Increment", .{ .variant = .primary }).clicked) s.n += 1;
    }
};
```

Relation to the Wails path, so the two are not confused:

- **Both are separate binaries.** nanoui is a peer of `cmd/desktop`, not a
  library linked into `cmd/web` — nothing crosses a C ABI, and the Go
  binary stays the product.
- **Wails reuses the whole Go app; nanoui would not.** A nanoui shell talks
  to the Go server over HTTP (it can serve a page from it), so it does not
  pull `internal/server` in-process the way `cmd/desktop` does.
- **Pinning.** nanoui is 0.x; pin a release tag in `build.zig.zon`, the same
  discipline as the `wails/v3` pin in `go.mod`.
- **Not wired here.** No Zig toolchain in this repo (see
  [exception-to-go](exception-to-go.md)); adopting it is a project with its
  own justification, starting from `zig build run-gallery` on a clone.

## Mobile (Android): opt-in target, not supported

Wails v3 targets Android from a Go shared library plus a WebView frontend.
**`make mobile` is the opt-in packaging path**: it runs the pinned Wails CLI's
`android:build` + `android:assemble:apk` against the `Taskfile.yml` and the
Gradle project under `build/android/`. No CI job compiles it (the SDK/NDK/
emulator is ~10 GB), and `./scripts/desktop-build.sh android` still exits with
that explanation rather than a cryptic error.

The 2026-10-30 emulator spike proved a working path and the constraint that
decides it: **tursogo has no Android library**, so
the data layer must swap to a pure-Go driver (`ncruces/go-sqlite3`) behind
`android` build tags. With a separate mobile entrypoint, a fixed loopback
origin and that driver matrix, the real UI rendered and a todo created through
the API appeared in the list. The web build still opens tursogo; the opt-in
`cmd/mobile` target swaps to ncruces. Evidence, screenshots and the strategy:
[Mobile Android: the database is the gate](research/mobile-android-2026-10.md).

**Build it locally (opt-in, no CI).** Prerequisites: Android command-line
tools, `platforms;android-35`, `build-tools;35.0.0`, `ndk;27.2.12479018`,
`emulator`, an API 35 arm64 system image, JDK 21, and the pinned Wails CLI
(v3.0.0-beta.24, the version in `go.mod`). Then:

```bash
export ANDROID_HOME=/opt/homebrew/share/android-commandlinetools
export ANDROID_SDK_ROOT=$ANDROID_HOME
export ANDROID_NDK_HOME=$ANDROID_HOME/ndk/27.2.12479018
export JAVA_HOME=/opt/homebrew/opt/openjdk@21

# one-time: install the CLI (the library is pinned in go.mod)
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-beta.24

make mobile                       # wails3 task android:build + assemble:apk
adb install -r bin/gogogo.apk
adb shell am start -n com.wails.app/.MainActivity
```

`cmd/mobile` boots the same chi stack on `127.0.0.1:18080`; `MainActivity`
loads that origin after the bridge boots (retries, cleartext, system-bar
insets). The database driver is selected by build tag: tursogo on
web/desktop, `ncruces/go-sqlite3` on Android (see the research page). `cmd/gui`
uses ncruces explicitly; the desktop shell itself stays on tursogo. The
APK is a spike-quality target: open auth, fixed port, no Keystore, no deep-link
activation, no TLS. It is never built in CI; the SDK/NDK/emulator is ~10 GB.
`cmd/mobile` disables GoAkt, so whiteboard/notes presence uses the in-process
`PeerSet` fallback; the desktop and web builds get the actor-backed roster.

iOS is analogous but needs Xcode and a Keychain-backed token.

## Edge sync

If `NATS_LEAFNODE_URL` is set, the desktop boots as a **NATS Leaf Node** that
attaches to your central server. Live CRUD ops cross the leaf on **core NATS**
(the hub's `APP_CRUD` stream captures them, its consumer applies them); each
side's JetStream stream stays in its own domain, because NATS does not
replicate streams across a leaf without a mirror/source configuration.
Consequence: **live sync works; offline CRUD replay on reconnect is not wired
yet** — the edge's local stream is local history, and a queued write is not
replayed to the hub automatically. Without a leaf URL the desktop runs a
standalone embedded NATS for local realtime.

On top of that transport, **Loro CRDT** collaboration (`internal/collab`)
publishes whiteboard updates on `app.sync.<docID>`. The central server persists
resolved Loro snapshots to the shared store, so an edge that reconnects
rehydrates from the snapshot rather than replaying every update.

Presence does **not** travel this way. Cursors, typing and drafts are relayed
over the volatile HTTP path (`POST /api/whiteboard/{docID}/presence`, and the
same relay for notes), fanned out through the SSE hub; the roster itself is the
`collab.PresenceSeam` (in-process `PeerSet`, actor-backed when GoAkt runs,
`FederatedPresence` when several instances must agree on a count). Because
`cmd/desktop` boots the same `internal/server.StartChi`, it serves that relay
itself — which is why the desktop needs no presence code of its own.

## Which backend `cmd/desktop` boots

`cmd/desktop` boots the **flat stack** (`internal/server.StartChi`) and opens a
Wails window on it over **loopback HTTP** (`http://127.0.0.1:<port>`), so the
desktop and the web frontend share the same business logic. It sets
`cfg.ChiAddr` to `<host>:0` itself — an **ephemeral port**, because the default
`:8080` is taken by any dev server and the shell must not refuse to open because
of it — and `StartChi` returns the address the listener actually holds, which is
what the window loads. An explicit `PORT` still pins the port.

Loopback HTTP, not a Wails asset handler (`wails://`): WebKit does not persist
cookies set on a custom scheme, so the session cookie never came back and every
page rendered logged out. A real loopback origin keeps cookies, `SameSite=Lax`,
CSP nonces, the service worker and SSE behaving exactly as they do in the
browser. The phone shell has no loopback to fall back on and answers the same
cookie problem with `SchemeCookieJar` instead — see the MyGo section.

Four consequences follow, all handled in `cmd/desktop`:

- **The window is created explicitly** (`app.Window.NewWithOptions`).
  `app.Run()` alone starts NSApplication with no window: the process looks
  healthy and serves normally while the screen stays empty.
- **`SecureCookies` is cleared.** WebKit also drops a `Secure` cookie set over
  `http://127.0.0.1` (verified with a `WKWebView` harness), so a production
  config would leave every page logged out. Loopback is the only hop the cookie
  crosses, where `Secure` protects nothing.
- **The listener binds `127.0.0.1` by default.** The shell has exactly one
  client, its own webview; `HOST` still overrides for an operator who wants the
  desktop served on the network.
- **One instance per profile.** The Wails single-instance lock is taken before
  the backend boots, scoped by the database path so two profiles can coexist.
  Without it a duplicate launch reaches the database and dies on Turso's
  `File is locked by another process` error instead of exiting quietly.

`cfg.Host` is the *listen* address; a webview cannot navigate to the wildcard
`0.0.0.0`, so `webviewURL` maps it to `127.0.0.1`.

**First run.** A desktop build carries production defaults (no build tag sets
`ENVIRONMENT`), so `SIGNUP_ENABLED` and the demo accounts are off. With no
operator to create user #1 that is a locked door, so `bootstrapSignup` opens
signup **only while the `users` table is empty**; the next boot closes it again.

**Same-host identity.** The CRUD wire tags every op with `APP_INSTANCE_ID` and
drops an op that carries the receiver's own id (that is how an instance ignores
its own echo). The default id is the hostname, so a server and a desktop on the
same machine would share it and the server would discard the desktop's writes.
`cmd/desktop` therefore scopes the id to its profile (a hash of
`TURSO_DB_PATH`) unless the operator set `APP_INSTANCE_ID` explicitly.

## Accounts and signup

`SIGNUP_ENABLED=true` adds a **Create account** link to `/login` and serves a
standalone `/signup` page (email, optional name, password, confirm). A
successful form submission creates the account, sets the `gogogo_auth` cookie
and redirects to `/`. `SIGNUP_ENABLED=false` makes `/signup` answer 404 and
removes the link; `AUTH_MODE=open` redirects both pages to `/`, because there is
no account to create.

The JSON API (`POST /api/auth/signup/credential`) answers precisely so a form
can point at the fix:

| case | status | `error` |
|---|---|---|
| password shorter than 8 | 422 | `password_too_short` |
| malformed email | 422 | `invalid_email` |
| email already registered | 409 | `email_taken` |
| success | 200 | — (sets `gogogo_auth`) |

Every failure body is `{"error":"code","message":"human sentence"}`. This is a
deliberate product decision: **signup may reveal that an address exists**,
because a form that cannot say "sign in instead" is a dead end. **Login stays
indistinguishable** — unknown address, wrong password and malformed input all
answer the same 401, so signup is not an enumeration oracle for the login path.
`REQUIRE_EMAIL_VERIFICATION=true` sends the verification link and does not
leave the new account signed in.

**A broken leaf node degrades to embedded NATS**, not to nothing: losing
cross-instance sync must not cost local realtime.

Everything else in the file — the Leaf Node / embedded NATS choice, the
collab demo publish, the presence ticker, the window, `OnShutdown` — is
backend-agnostic and unchanged. The previous command-line passthrough
(the old `RootCmd.SetArgs(os.Args[1:])` for `serve --http …`) is gone with it:
there is no subcommand to forward, the stack serves on the configured
address.

## Activation (distribution gate)

The owner decides per release with `LICENSE_MODE`:

| mode | who can use it | what the user does |
|---|---|---|
| `none` (default) | anyone with the build | installs and uses it; local accounts only |
| `license` | buyers | pastes an owner-minted token at `/activate`, once |
| `account` | invited users | pastes an account-bound token; activation adopts the server id and signs in |

Tokens are Ed25519-signed (`gogogo1.<payload>.<sig>`) and verified locally, with
no phone-home. `go run ./cmd/license keygen` prints the public key that ships in
`LICENSE_PUBLIC_KEY`; the private key stays with the owner, who mints with
`mint -email … -plan … [-days N] [-sync URL]`. Expiry is optional (no `exp` =
perpetual). A stored token that fails verification boots **gated**, never
half-open.

The gate runs **on the shell**, not on the issuer: a web deploy in `account`
mode needs to stay reachable for login and device-token issuance, so it
verifies nothing locally and serves normally. `LICENSE_GATE` is set by
`cmd/desktop`; the server only needs the private key.

`AUTH_MODE=open` is the other owner choice: no login at all, one fixed local
owner, every request already signed in. It is independent of the gate (`open` +
`license` is a valid pair) and it refuses a non-loopback `HOST` unless
`AUTH_OPEN_ALLOW_REMOTE=true`, because a no-login app on the network is an
unauthenticated instance for anyone who can reach the port.

## Cloud sync (connect this device)

The connection is configured at **`/account`**, not `/config`. `/config` is the
operator surface: it needs an admin session **and** an `ADMIN_EMAILS` match, so
on a fresh desktop it is closed — and the person connecting a device is the
user, not the operator. `/account` already owns the user's security settings;
"Cloud sync" sits next to them.

The form takes a server URL (`nats://`, `tls://`, `ws://`, `wss://`) and an
optional device token, writes `<DATA_DIR>/sync.json` (0600) and applies on the
**next launch**, because the NATS transport is built at boot. A token minted
with `cmd/license mint -sync nats://…` writes the same file during activation,
so an invited user never types the endpoint. `CLOUD_SYNC_ALLOW` can pin the
hosts the form accepts.

**Getting a token without the owner.** In `account` mode the signed-in user
opens `/account` → *Device token*: the server signs a token bound to their id
(with `CLOUD_SYNC_URL` inside) and shows it once. That is the server-side
issuance path; the owner's CLI remains for `license` mode and offline sales.

### Sync prerequisites (one place)

A device can only sync when **all** of these are true:

| requirement | where it is set | why |
|---|---|---|
| the hub accepts leaf nodes | `NATS_LEAFNODE_LISTEN=host:port` | NATS serves the leaf protocol on its own listener; the client port (`NATS_LISTEN`) cannot accept it. |
| clients and leafs authenticate | `NATS_TOKEN=…` | the guard refuses a non-loopback client **or** leaf listener without a token. The same token is the leaf credential (username in `nats://token@host`). |
| the device knows the endpoint | `CLOUD_SYNC_URL=nats://…` on the server, or the `/account` form | it rides in the device token, so the user does not type it. |
| the device can reach it | network path | the lean path is a private overlay (Tailscale/WireGuard): it already encrypts the wire, so `NATS_LEAFNODE_LISTEN=100.x.y.z:7422` + `NATS_TOKEN` is enough. |

`make desktop-sync-smoke` is the end-to-end proof of this table: it starts a
server in `LICENSE_MODE=account`, issues a device token, activates a desktop,
restarts it as a leaf, creates a todo on the desktop and asserts the row is on
the server under the same user id.

Public exposure is a different bar: TLS per connection type, per-device
credentials (NKey/JWT), and subject permissions so a device sees only its own
tenant. The NATS docs are explicit about each of those; do not open a plaintext
port. **Never point a build at `gogogo.calionauta.com`** — that host is only the
public demo, and a real deployment owns its own endpoint.

**Mobile (Wails Android/iOS).** The transport and activation code is portable —
HTTP + signed token — but the shell is not: loopback/cookie behavior in the
Android/iOS WebView must be verified, the token belongs in the Keystore/Keychain
(not a 0600 file), and activation should arrive by deep link/QR instead of a
paste. `make mobile` now builds an opt-in APK locally (no CI), and the
2026-10-30 spike validated the ncruces driver path and the `cmd/mobile`
entrypoint on an emulator; it is still not a supported target until a device
smoke and the Keystore/deep-link work exist. See
[Mobile Android: the database is the gate](research/mobile-android-2026-10.md).

**Self-contained by design.** No template instance talks to
`gogogo.calionauta.com`; that host is only the public demo. `CLOUD_SYNC_URL`,
`APP_URL` and every endpoint are operator config, empty by default.

**Revocation.** A token is verified offline, so revocation cannot be instant.
Bound it with `DEVICE_TOKEN_DAYS` and re-issue; a deleted `sync.json`/
`license.token` re-gates the device. Short-lived tokens plus re-issue is the
2026-accepted trade-off for offline activation.

**Switching modes.** Activation is meant to happen before use: the account gate
blocks the app, so there is no pre-existing data to migrate. Running `none`
first and switching to `account` later adopts a new user id and leaves the old
rows owned by the old local user — export/import them deliberately. An explicit
`NATS_LEAFNODE_URL` always wins over the file, so an operator's environment is
never overridden by a UI setting.

Identity is the catch: the CRUD wire skips any op whose owner id is unknown
locally, so rows converge only when the account id matches on both sides.
`LICENSE_MODE=account` activation creates the local row with the token's `sub`,
which is the supported way to reach that state; a purely local account never
joins the server's rows.

## Desktop authentication strategy (own backend vs federated)

### When login lives inside the desktop app

The desktop shell already authenticates inside itself — and that is correct for
**first-party auth** of the gogogo backend. The shell boots the flat stack
(`StartChi`) on loopback and the webview loads `http://127.0.0.1:<port>/`. The
session cookie is `gogogo_auth` (`HttpOnly + SameSite=Lax`, `Secure` cleared by
`desktopConfig` because WKWebView drops a `Secure` cookie over `http`). Routes
`/login`, `/signup`, `POST /api/auth/signup/credential`, `POST /api/auth/signin/credential`
are served by the same process, so no credential ever leaves the machine to a
third party. The phishing risk that bans WebView login for OAuth does not apply:
the app is not intercepting someone else's identity — it is the identity
provider.

First-run bootstrap (`bootstrapSignup`) opens signup only while `users` is empty,
so a fresh profile is not a locked door; the next boot closes it again.

Keep this. Do not add a second "desktop login feature" that duplicates
`/login`. One backend, one session, two frontends (web + desktop) that share
it.

### When auth must open the system browser

For **federated OAuth** (Google, GitHub, etc. via `internal/auth/oauth.go`),
the rule for desktop in 2026 is **RFC 8252 — OAuth 2.0 for Native Apps**:

> Open the authorization URL in the **system browser**, never in an embedded
> `WKWebView`. The app must never see the user's password or second factor.

Reasons, all 2026-verified:

- An embedded WebView is controlled by the app: it can capture credentials
  and cookies — the shape of phishing. Google rejects `disallowed_useragent`
  for OAuth in embedded user-agents.
- The system browser gives SSO (the user is already logged in) and keeps the
  session in the browser's jar, not the app's.
- The desktop must therefore use **Authorization Code + PKCE (S256)** and a
  **loopback redirect** (`http://127.0.0.1:<port>/callback`, opened only for
  the sign-in duration, per [Google for Developers](https://developers.google.com/identity/protocols/oauth2/native-app)
  and [RFC 8252 §7.3]).

What this means for gogogo:

- Existing `/api/auth/oauth/{provider}` handlers (`OAuthStart` → redirect,
  `OAuthCallback` → `code` exchange + `Set-Cookie gogogo_auth` + `303 /todo`)
  already do the right thing **when run in a browser**. In the desktop shell,
  do **not** load that redirect inside the Wails/MyGo webview.
- Instead, the desktop triggers the flow with `openBrowser(...)` (system
  default), not the webview: `GET /api/auth/oauth/google` in the system
  browser sets the `oauthBindCookie` and `302`s to Google; Google redirects
  back to `APP_URL` (or the loopback callback in loopback mode), the callback
  exchanges `code`+`code_verifier` (S256), creates/links the local user, sets
  `gogogo_auth` and redirects to `/todo` in the **system browser**.
- Back in the desktop, the shell polls `GET /api/auth/me` on the loopback
  stack (or receives a `BrowserWindow` notification) and reloads `/todo` once
  the cookie exists. No password ever passes through the desktop webview for
  federated providers.

Sketch (loopback-only, one ephemeral listener):

```go
// desktop: isOAuthProviderEnabled(provider) ?
start := newLoopbackListener("127.0.0.1:0") // next free port, this process only
defer start.Close()
openBrowser("http://127.0.0.1:"+port+"/api/auth/oauth/"+provider) // system browser
// callback on start: state/nonce check, Exchange with PKCE verifier,
// openSession(user), Set-Cookie gogogo_auth (Secure=false over loopback),
// 303 /todo (or mini "You can close this window" page)
```

Rules that carry over from `OAuthStart`/`OAuthCallback`:

- `state` + `nonce` (anti-CSRF/replay), `code_challenge_method=S256` —
  single-use, short-lived.
- Callback rejects `Sec-Fetch-Site: cross-site` (403) and verifies `state`
  against `oauthBindCookie` with constant-time compare.
- Desktop never logs `client_secret` or tokens; local success is just the
  presence of the `gogogo_auth` cookie on the next poll.

Rule of thumb for new features:

| scenario | where credentials are typed | cookie home |
|---|---|---|
| Own email+password (`/api/auth/signup`, `/signin`) | Desktop webview (loopback) | `gogogo_auth` in that webview (today) |
| Google / GitHub OAuth | **System browser only** | Exchange at loopback, then `gogogo_auth` in desktop webview |
| Device pairing (RFC 8628, future) | System browser for approval | Local row adopts server `user.id`, token in OS keychain |

## Choosing a desktop strategy — ask the operator

An LLM working in gogogo **must confirm with the operator** before adding or
removing a native shell, and must not assume the answer:

| operator choice | what to build | what to drop / keep |
|---|---|---|
| **PWA only** (no Wails, no gogpu/ui, no MyGo) | Web + PWA manifest (`/static/manifest.webmanifest`), service worker, offline outbox | Drop `cmd/desktop`, `cmd/gui`, `cmd/mobile`, `cmd/mygo` (see Dropping note) |
| **Wails default** (today) | Web + Wails loopback shell on `127.0.0.1` | Keep `cmd/desktop`; `cmd/gui` opt-in native mirror |
| **MyGo alternative** (opt-in, ships `cmd/mygo`) | Same web via MyGo loopback window (`make mygo` → `build/mygo/gogogo-mygo`); native `ui.View` + `Bind` is the follow-up in [MyGo research](research/mygo-2026-11.md) | Keep web; MyGo is peer shell, not replacement for Templ/DaisyUI |

Ask exactly this, in the operator's language:

> *"Deseja apenas PWA (sem Wails/gogpu/ui/MyGo), ou também um shell nativo?"*
> Options: (a) PWA only, (b) Wails + web (default), (c) Wails + gogpu/ui native, (d) MyGo + web loopback.

Default if unanswered: **PWA + Wails default** (current template). Mobile
native (APK/IPA, Keychain/Keystore, deep links) requires explicit operator
consent — it is opt-in and not built in CI. Never silently add a native
shell or remove one to "simplify" — confirm first.

## Native window (gogpu/ui)

`cmd/gui` is a **second frontend over the same backend** (Turso +
sqlc queries + `internal/auth` (`Login` / `SessionByToken`) — no
`*core.RequestEvent`, no cookies, no HTTP router, no webview. It proves the
domain layer is transport-agnostic: login + todo add/toggle/delete through the
exact store the web handlers use, with cross-frontend visibility on a 2s poll
tick.

```bash
make gui      # headless: go test -race ./cmd/gui + CGO_ENABLED=0 build
make run-gui  # build, then open the window (needs a display + GPU)
```

Like `cmd/desktop` it is a separate target: excluded from `web-packages.sh`
(web CI) and **built by no CI job**. `make gui` is the gate — it runs the race
tests and the build, both headless. Full `golangci-lint` is a **manual local step
by design** — linting wgpu/naga is minutes-cold per push and only catches style.
Run `make lint-gui` before committing any `cmd/gui` change. Unlike the Wails
shell below, gui is pure Go (`CGO_ENABLED=0`), so it ships in the release
archives next to the CLI (`gogogo-gui`, all six OS×arch, installed by
`install.sh`). That purity is now enforced rather than asserted: `make
release-build-guard` builds every release binary (`gogogo`, `gogogo-mcp`,
`gogogo-gui`) with cgo off across the shipped matrix, in `ci-local` and in CI's
cheap block. It exists because the claim above was false for nine releases —
the shell imported `features/todo/handlers` to read one recipe id, and that
package reaches `internal/collab` and its cgo CRDT. The shell now spells the id
as a local literal pinned by `TestTodoRecipeIDMatchesTheUnit` (a test file is
not compiled into the released binary), so the cgo boundary holds without a
convention exception. See `docs/local-ci.md` → "The release binaries are built
here too".

**Realtime:** unlike `cmd/desktop` (which serves the real web UI in a webview,
so it already uses SSE end to end), `cmd/gui` renders natively and has no HTTP
tier of its own. When a server is reachable it holds `GET /api/todos/events`
open — JSON record frames from the same event bus, scoped to the session — and
re-lists on each frame; the 2s local poll stays as the standalone fallback
(no server, or the stream is down, with exponential backoff up to 30s). It
must not parse Datastar DOM patches. Its own writes still go straight to the
shared store, so they are locally visible on the next refresh but are not
published to the web tabs; an embedded GUI (`Bus.Subscribe`) or thin-client
writes are the follow-ups.

**Outbox vs poll (writes vs reads):** the 2s poll above is a *read* fallback, not
a write queue. The offline outbox is the *write* queue — `web/resources/static/offline-outbox.js`
stores intent before the request leaves, replays with `Idempotency-Key` when
the app is open (Background Sync does not exist in Safari/Firefox). For `cmd/gui`,
today there is **no outbox**: `add()`/`toggle()`/`remove()` run synchronously
against the local DB and fail visibly when unreachable (`cmd/gui/main.go`
header: online-only). Adding an outbox there would mean persisting intents
locally and replaying — worthwhile only when offline edits must converge
without the server; until then the poll + SSE fallback is the right minimal
realtime (2026 research: SSE for 1-way push, WebSocket only for bidirectional,
polling only for infrequent/fallback).

**Rules for `cmd/gui`:** the UI tree is only touched on the UI thread
(`uiMu` serializes `SetRoot`); background poll produces data under `stateMu`
while views read `snapshot()` copies; lock order is always `uiMu → stateMu`.

**Cross-frontend rule:** todo writes go through the transport-free
`features/todo/service` (docs/service-layer.md) — the HTTP handlers
and the native window call the same `Create/Toggle/Delete`, so the
onboarding resume and Bus publish happen on both. Fresh-read toggle
(never snapshot-based), idempotent create and `canDeleteRow` live
there once. Boot for both shells goes through `internal/desktopboot`
(auth+TOTP, demo, instance-id, single-instance, webview-URL), and
`MigrateAll` applies whatever migration sets the SHELL passes — a shell that
renders todos names that slice, one that does not passes nothing.

**Deliberate limits** (see the `cmd/gui/main.go` header): online-only (no
outbox/replay), no JetStream push (poll only), session token in a `0600` file
(no OS keyring). Native `add()` now triggers the onboarding workflow via the
service.

**To remove:** delete `cmd/gui/`, drop the `gui`, `gui-build`, `gui-test`,
`run-gui` and `lint-gui` Makefile targets. No script change needed — it is
already excluded from web CI.

## MyGo shell (peer shell over the flat stack)

`cmd/mygo` is a **third peer shell**, beside `cmd/desktop` (Wails) and
`cmd/gui` (gogpu/ui). It boots the same flat stack (`StartChi`) on an
ephemeral loopback port and opens a MyGo webview window on
`desktopboot.WebviewURL` — same Templ/Datastar frontend, same
`gogogo_auth` (`SecureCookies=false` over loopback), same SSE. It is
deliberately **not** the native `ui.View` shell: the spike proved the
webview E2E (`ENVIRONMENT=dev` + isolated DB → cookie persists,
`GET /api/todos` 200, SSE patch), while native view + `Bind(store)` over
`Service` is the tracked follow-up. Full evidence, automation limits
(web windows have no element tree — use `eval`/`screenshot`), and the
driver matrix (tursogo `CGO=1` loopback vs `ncruces` `CGO=0` native):
[MyGo: the spike and the shell](research/mygo-2026-11.md).

Phones use the **scheme transport**, because a loopback origin cannot work
there: Android (API 28+) blocks cleartext for the WebView unless the app's
network-security config names the host, and MyGo generates `AndroidManifest.xml`
from `mygo.json` with no field for one (`cmd/mygo/android.go: androidManifest`
emits permissions and URL schemes only). On `android`/`ios` the shell therefore
registers `gogogo://localhost/` on `mygo.Protocol` and hands the webview the
stack's own mux (`internal/server`'s `Handler`): no port opens, no cleartext hop
exists, and every route, guard and SSE stream is the one `cmd/web` serves. The
session cookie is carried in process by `desktopboot.SchemeCookieJar`, since
WebKit does not persist cookies set on a custom scheme — the same reason the
desktop path keeps its loopback origin, where a real origin keeps cookies,
SameSite, CSP nonces and the service worker. `make mygo-mobile PLATFORM=android`
builds it; that gate is the operator's, since it needs the NDK or Xcode. To
exercise the phone transport without a device, force it on a desktop:
`MYGO_TRANSPORT=scheme go run ./cmd/mygo` (`MYGO_TRANSPORT=loopback` goes the
other way).
Wails has the weaker story on the same axis: its one `networkSecurityConfig` is
written to `app/src/debug/`, so a **release** APK cannot reach loopback at all.

```bash
make mygo-smoke # proves the window loaded the app (webview + signup + single-instance)
make run-mygo  # build, then open the window (needs a display)
```

Like `cmd/desktop` it is excluded from `web-packages.sh` (web CI) and
**built by no CI job**. `make mygo-smoke` is the window gate (webview +
signup + single-instance); `make mygo` is the compile gate. Packaging
(`mygo.json` → `.app`/`.dmg`) rides the opt-in `mygo` CLI
(`go tool github.com/egoist/mygo/cmd/mygo`, `doctor` check `tool.mygo`
is warn-only); `make mygo` is plain `go build` and needs no CLI.

Single-instance is `mygo.App.RequestSingleInstanceLock()` before boot
(app-wide by name+identifier, not DB-scoped like Wails): a second launch
exits cleanly and hands its args to the first instance via
`OnSecondInstance`. Two profiles (different `TURSO_DB_PATH`) share one
lock in v1.

**To remove:** delete `cmd/mygo/`, drop the `mygo`, `mygo-test`,
`mygo-build`, `run-mygo` and `mygo-smoke` Makefile targets, `go mod tidy` drops
`egoist/mygo`. `go build ./cmd/web` must stay green (proven: `cmd/web`
never imports the shell).

## Dropping the Wails shell (opt-out)

The Wails desktop is opt-in weight: beta framework, CGO + system headers,
signing/notarization swamp if you ever distribute. If your product is
web-deployed, drop it — `gui` remains the native story and keeps shipping:

```bash
rm -rf cmd/desktop/          # the shell (nothing outside imports wails)
# then drop the desktop* and run-desktop Makefile targets
go mod tidy                   # drops wails from go.mod
go build ./...                # must stay green (proven clean)
```

No script change is required for the drop itself; `scripts/desktop-build.sh`
serves only these targets, so delete it alongside when nothing references
them anymore.

## Related

- [Seven async layers](async-layers.md) — where Leaf Node and CRDT fit.
- [Configuration](configuration.md) — `NATS_LEAFNODE_URL`.