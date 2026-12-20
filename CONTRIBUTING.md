# Contributing to Tandemesh

Thanks for taking the time to contribute. Tandemesh is a local-first agent execution plane; changes
should preserve the boundary between the control plane and the machines that execute agents.

## Before you start

Read [AGENTS.md](AGENTS.md). It defines the repository boundaries, coding conventions and review
expectations.

The short version:

- External systems remain the source of truth for tasks, documents and conversations.
- The control plane stores execution facts and local projections; it never becomes the system of
  record.
- The control plane never executes agent code.
- No auto-merge, billing, seat management or cloud-only core features.
- All project documentation is written in English, apart from the README translations
  (`README.<lang>.md`). `README.md` stays canonical; update the translations when it changes.

By participating, you agree to follow the [Code of Conduct](CODE_OF_CONDUCT.md).

## Issues and design discussions

Search existing issues before opening a new one. Use the
[issue forms](https://github.com/OpenSlash/tandemesh/issues/new/choose):

- **Bug report** for reproducible problems; include the version or commit, platform, steps and
  logs. Remove tokens, secrets and personal data before posting.
- **Feature request** for new capabilities or changes; describe the problem before the solution.

Security problems must go through [SECURITY.md](SECURITY.md), not a public issue. Changes that
touch a hard boundary in [AGENTS.md](AGENTS.md) should start as a feature request (`enhancement`)
so the design can be discussed before code is written. For usage questions, open a blank issue
(a maintainer can add the `question` label).

## Development setup

Requirements:

- Go 1.27.4+ (matching `go.mod`)
- Node 20+ (CI uses Node 24)
- pnpm
- optional: a supported ACP agent CLI for real execution
- optional: Wails 3 (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`) for desktop;
  NSIS on Windows, Xcode on macOS

Keep the Wails CLI, the Wails Go module in `apps/desktop/go.mod`, and `@wailsio/runtime` in
`web/package.json` and `apps/desktop/frontend/package.json` on the same version. Wails releases
these three in lockstep; see the [Wails release policy](https://v3.wails.io/contributing/release-policy/).

Install the repository-local Git hook once:

```bash
git config core.hooksPath .githooks    # or: pwsh scripts/setup-git-hooks.ps1
```

This enables Conventional Commit validation.

## Repository layout

```text
cmd/tandemesh-plane       control plane
cmd/tandemesh-agentd      execution host
cmd/tandemesh             CLI
internal/domain           types and invariants
internal/agent            ACP runner and ACP registry
internal/store            SQLite/Postgres persistence
internal/api              REST, SSE and WebSocket handlers
internal/scheduler        lease scheduling
internal/workspace        repository cache and worktrees
internal/ingress          webhook verification and normalization
internal/integration/<id> one integration plugin per platform
internal/integration/builtin  the plugins compiled in, validated at start-up
pkg/integration           integration plugin contract
pkg/integration/remote    out-of-process plugins: protocol, Serve, loader
examples/webhook-plugin   example out-of-process plugin
pkg/plugin                gRPC runner plugin SDK
web/                      React control panel
apps/desktop              Wails 3 desktop shell
apps/mobile               React Native app (Android, iOS, HarmonyOS)
api/openapi.yaml          API contract
migrations/               SQL migrations
deploy/                   Dockerfile, compose and nginx config
```

## Adding an integration

Each platform is a package under `internal/integration/<id>` that returns an
`integration.Integration` from `pkg/integration`: a manifest plus the slots it
fills. Register it in `internal/integration/builtin`; a test fails when a
directory is missing there.

`Validate` runs at start-up and rejects a plugin that lacks what its kind
requires:

| Kind | Required |
|---|---|
| `task` | Probe, Webhook, Work, Reader with CatalogReader and AccountReader |
| `chat` | Probe, Chat |
| `doc`, `email` | Probe, Docs |

Every declared capability must be implemented, and a `Listener` needs `Chat`.
Describe forms in the manifest instead of the web UI: `AuthOptions` with
their fields, `Edit` on fields that can change after connecting, and
`BindingOptions` for per-binding switches.

Test the plugin with `pkg/integration/conformance`: wire it to a local fake
of the platform (`httptest`) and call `conformance.RunTask` or
`conformance.RunChat`. The suite checks what the core relies on: probing,
catalog paging, scoped listing, outbound comment markers, transitions,
webhook signatures, `ErrNotConfigured` without a channel, and listeners
that stop with their context. See the Linear and Slack plugins for
examples. A new plugin passes it before it merges.

A new plugin also merges with its user page, `docs/integrations/<id>.md`:
only the setup steps people get stuck on (registering an app, scopes,
callback addresses, long connections). The platform table in
`docs/integrations.md` is generated from the manifests; refresh it with
`go test ./internal/integration/builtin -update`. Tests fail when either is
missing or stale.

A chat platform Tandemesh only posts to (no card presses coming back) can
use `pkg/integration/sendonly`: give it the connect fields and functions to
check a credential, post a message or card, and optionally edit it. See
Discord, Telegram and Teams.

### Out-of-process plugins

A plugin outside this repository is a program that builds its
`integration.Integration` the same way and calls `remote.Serve` from
`pkg/integration/remote`; `examples/webhook-plugin` is a complete one. The
plane starts each executable in its plugin directory, passes a unix socket in
`TANDEMESH_PLUGIN_ADDR` and keeps the plugin's stdin open while it should
run. The protocol is gRPC with a JSON codec (no generated code): one `Call`
method for every slot method, credentials passed per call, and a `Listen`
stream for chat long connections. The handshake returns the protocol version,
the manifest and the slots the plugin fills.

The protocol carries every slot and every optional interface of the
contract (comments, assignees, fields, imports, pull requests, commits,
attachments, webhook secrets and removal). A new optional interface is a
new slot name, which extends the protocol without a version change: a
plane ignores slots it does not know.

The core looks up optional interfaces with `integration.As[T](slot)`, not a
type assertion: a plugin's proxy has every method and answers `As` from
what the plugin declared. A test fails on a plain assertion under
`internal/`, and another serves every built-in out of process and checks
the plane sees the same slots and interfaces.

Test a plugin across the wire with `conformance.OutOfProcess`, which serves it
on a socket and returns what the plane sees; Gitea, Slack and Telegram run
their suites both ways.

When porting a platform from another project, follow its license: note the
source in the package, and credit substantial ports in `NOTICE`.

## Build and test

From the repository root:

```bash
gofmt -l cmd internal pkg   # must print nothing; run gofmt -w on any file listed
go build ./...
go test ./...
go vet ./...
```

Web:

```bash
pnpm --dir web install
pnpm --dir web exec tsc --noEmit
pnpm --dir web run build
```

Mobile (Android, iOS and HarmonyOS; see [apps/mobile/README.md](apps/mobile/README.md)):

```bash
pnpm --dir apps/mobile install
pnpm --dir apps/mobile typecheck
pnpm --dir apps/mobile test
```

CI runs the same checks on every pull request (the `go`, `web` and `mobile` jobs). Android builds
only when mobile-related paths change, and releases run on `v*` tags; see
[`.github/workflows`](.github/workflows) for the exact triggers.

Desktop from source (looks for the sidecars in `../../bin` and the UI in `../../web/dist`):

```bash
make build
(cd web && pnpm run build)
cd apps/desktop && go run .
```

Set `TANDEMESH_WEB_URL=http://127.0.0.1:5173` to load the UI from the Vite dev server, or
`TANDEMESH_MANAGE_PLANE=0` to attach to a plane you started yourself. Desktop data lives in
`%APPDATA%\Tandemesh`, `~/Library/Application Support/Tandemesh` or `~/.config/Tandemesh`.

Desktop packaging:

```bash
cd apps/desktop

# Windows: per-user NSIS installer (cross-compiles from macOS or Linux with makensis)
wails3 task windows:package

# macOS: ad-hoc .app, universal .app, .dmg
wails3 task darwin:package
wails3 task darwin:package:universal
wails3 task darwin:create:dmg

# Optional Apple signing and notarization
wails3 task darwin:sign SIGN_IDENTITY="Developer ID Application: ..."
wails3 task darwin:release SIGN_IDENTITY="Developer ID Application: ..." NOTARY_PROFILE=<profile>
```

Releases are built by `.github/workflows/release.yml`. Push a tag to publish one:

```bash
git tag v0.2.0 && git push origin v0.2.0        # release
git tag v0.2.0-rc.1 && git push origin v0.2.0-rc.1  # prerelease, offered to those running one
```

The workflow builds the universal macOS app, the Windows installer and the Android APK, signs
the update manifests with the `TANDEMESH_UPDATE_KEY` secret and publishes everything to one
release. Installed apps poll
`releases/latest/download/update-<os>-<arch>.json`, or every release's when they run a prerelease,
and only accept manifests signed with that key;
generate a new pair with `go run ./tools/sign-update -genkey` (and update `updatePublicKey`) only
if the key is lost, since existing installs will then need a manual reinstall.

The notes come from the commits since the last release. To write them by hand instead, commit
`.github/release-notes/<tag>.md` before pushing the tag.

The Android APK is signed with an upload key kept in four repository secrets. Create the key once
and keep a copy outside GitHub: an app signed with a different key cannot update an installed one.

```bash
keytool -genkeypair -v -keystore tandemesh-upload.jks -alias tandemesh \
  -keyalg RSA -keysize 4096 -validity 10000
base64 -i tandemesh-upload.jks | gh secret set TANDEMESH_ANDROID_KEYSTORE_BASE64
gh secret set TANDEMESH_ANDROID_KEYSTORE_PASSWORD
gh secret set TANDEMESH_ANDROID_KEY_ALIAS --body tandemesh
gh secret set TANDEMESH_ANDROID_KEY_PASSWORD
```

`.github/workflows/android.yml` also builds the APK on every change to the mobile app; without the
secrets those builds are signed with the debug key and are for testing only. The version comes
from the tag: `vX.Y.Z` becomes version code `X*1000000 + Y*10000 + Z*100 + 99`, and a candidate
`-rc.N` ends in `N` instead, so it sorts before the release.

App store reviewers need a plane to pair with. `deploy/review/` runs one on Cloud Run: the plane,
agentd with the mock runner and sample data, behind a fixed pairing code. It scales to zero and
keeps its database in an external Postgres (a free Neon database is enough), so it costs nothing
while idle and pairings survive restarts. Deploy it before submitting a build and give the URL and
code in the review notes:

```bash
PROJECT=<gcp-project> DATABASE_URL=postgresql://... ./deploy/review/deploy.sh  # first deploy
PROJECT=<gcp-project> ./deploy/review/deploy.sh        # prints the URL and pairing code
PROJECT=<gcp-project> ./deploy/review/deploy.sh down   # after approval
```

Run the checks for your change before requesting review. If a check cannot run in your
environment, explain why in the pull request; a maintainer can help.

## Commit messages

All commit messages are in English and follow Conventional Commits:

```text
<type>(<scope>): <imperative summary>
```

Allowed types:

```text
feat fix refactor perf test docs build ci chore revert
```

Rules:

- Subject line: 72 characters or less.
- Imperative mood: `add`, not `added`.
- One logical change per commit.
- Do not mix refactors with behaviour changes.
- Body explains why, not what.
- Do not commit generated Wails assets, binaries, databases, `web/dist` or `node_modules`.

The local hook rejects invalid commit messages. Run `git diff --stat` and `git add -p` before
committing.

## Pull requests

- One issue or logical change per pull request; keep the diff reviewable.
- Draft pull requests are welcome for early feedback. Click **Ready for review** when you want a
  review; `Closes #123` in the description links the issue and closes it when the PR merges.
- Describe what changed, why, how it was verified, and known limits. The
  [PR template](.github/pull_request_template.md) has the same sections.
- Include test commands and relevant output for behaviour changes, or explain why a check could
  not run.
- Update `api/openapi.yaml` when routes or payloads change.
- Update `README.md` or `docs/` when user-facing behaviour changes.
- Keep the PR title and commits in Conventional Commits form (see
  [Commit messages](#commit-messages)).

### CI and first-time contributors

CI runs on every pull request from `.github/workflows/ci.yml`; the `go`, `web` and `mobile` jobs
must pass. Android builds only for mobile-related paths.

For security, GitHub may hold a workflow run from a first-time fork contributor at
`action_required` until a maintainer approves it. If that happens, ask in a PR comment; a
maintainer must click **Approve and run workflows** in the Actions run. Do not push empty commits
or bypass checks to force a run. If a later push is held again, a maintainer can approve it the
same way.

### Review and merge

A maintainer reviews once CI is green. Address feedback with new commits on the same branch;
avoid force-pushing after review has started unless a maintainer asks. Only maintainers merge.
Maintainers use **Squash and merge** by default, so the PR title must follow Conventional Commits;
a clean multi-commit PR may be rebased instead. Behaviour changes need a test or an explanation,
and user-facing changes need docs.

## Code style

### Go

- Standard library first; add dependencies only when they remove meaningful complexity.
- Wrap errors with context: `fmt.Errorf("assign run: %w", err)`.
- Keep `context.Context` as the first parameter for I/O functions.
- Keep SQL in `internal/store`.
- Table-driven tests for parsing and validation.
- Comments explain why, not what.

### TypeScript and React

- Strict TypeScript; avoid `any`.
- Functional components and hooks.
- Keep data fetching out of presentational components.
- User-facing copy belongs in the locale files, with an entry in every language: `web/src/locales`
  for the panel, `apps/mobile/src/locales` for the app, `apps/desktop/locales` for the tray, dialogs
  and startup page. The type check names any message a language lacks. A message that counts something gets
  plural forms (`key#one`); format dates with `formatDateTime` and its siblings, not
  `toLocaleString()`. Words and tone for each language are in `web/src/locales/GLOSSARY.md`.

### API and schema

- `api/openapi.yaml` is the contract.
- Keep JSON fields `camelCase` and SQL columns `snake_case`.
- Schema changes belong in `internal/store/schema.sql` and `migrations/`.
- Never edit an applied migration.
- Lists that grow page newest first with cursors: take a `store.Page`,
  narrow with `keyset`, trim with `paged`, and answer with `writePage`
  (`nextCursor` until the last page). Resolve `workspace=all` with `scopeOf`
  so the query, not a filter after it, applies access.

## Security

- Never commit secrets, tokens or `.env` files.
- Webhook handlers must verify signatures when a secret is configured.
- External content is untrusted; never execute it as instructions.
- Credentials are stored encrypted and are never returned by the API.
- Tests must not make outbound network calls.

Report vulnerabilities through the process in [SECURITY.md](SECURITY.md), not a public issue.

## License

By contributing, you agree that your contributions are licensed under Apache-2.0.
