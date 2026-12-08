# Agent Instructions

Read `README.md` and `QUICKSTART.md` before changing behavior. `docs/` holds the design notes for larger areas. `docs/development.md` covers running from a checkout; `CLAUDE.md` is a symlink to this file.

## Architecture

One binary does the serving: `herdr-mobile-relay serve` runs the relay, serves the phone app, and (since 0.28) serves the browser console at `/#admin`.

- **Backends.** `HERDR_RELAY_BACKEND=hc` drives herdr-app/herdr-core and appears as `<hostname> (core)`; the default drives the Herdr TUI. A machine runs one relay per backend, each with its own runtime directory, launchd label and port (TUI 8375, core 8377).
- **Runtime directory.** Holds `relay.env`, `device-auth/devices.json`, `support-state.json` and `tunnel-url`; the cache directory (`XDG_CACHE_HOME`) holds the audit log and history. `relay.env` is the source of truth for transport settings and is read at startup.
- **Transports.** Cloudflare tunnel, Tailscale Serve, and a gateway (community or self-hosted). `relay/common.sh` derives the transport from the environment (`HERDR_TAILSCALE_PORT` → Tailscale, gateway URLs → gateway, otherwise Cloudflare); `internal/app/admin_transport.go` (`transportState`, `applyTransport`) mirrors that rule in Go, so both must change together. Only the Cloudflare quick tunnel gets a new hostname on every start, which is why it re-arms the bootstrap invitation.
- **Release layout.** A release directory holds the binary next to `web/` and `relay/`, with `current` symlinked to it. The binary derives its release root from `os.Executable()` and reads `web/` from the directory *above* the binary, which is what a scratch instance has to reproduce.
- **Pairing.** A one-use invitation is exchanged during the E2EE handshake for a per-device credential with role `controller` or `reader`. `HERDR_RELAY_REARM_BOOTSTRAP=1` makes the next start reset the whole device list; only the shell's temporary-tunnel start may set it, and the console's transport switch deliberately does not. Prefer `ArmBootstrapInvitation`, which replaces the invitation and keeps the paired devices.
- **Admin API.** `internal/adminapi` and `internal/app/admin*.go` back `/#admin`. Two ways in: a direct loopback request, or `Authorization: Bearer <token>` derived from a paired credential (`internal/deviceauth/admin_token.go`, mirrored in `frontend/src/lib/admin-client.ts`) and only for `controller`. The console is served by the relay it controls, so actions that restart it answer first and restart afterwards (`respondThenAct`), and the frontend waits for it to come back.

## Running a scratch instance

`go run` cannot find `web/`, so build into a stage directory that mirrors a release (`herdr-mobile-relay` in a subdirectory, `web/` and `relay/` next to it) and start it with an isolated environment:

```bash
HERDR_RELAY_ENV=<stage>/rt/relay.env HERDR_RELAY_PORT=18377 XDG_CACHE_HOME=<stage>/cache <stage>/bin/herdr-mobile-relay serve
```

The relay caches `web/version.json`, so copying a new bundle into `web/` needs a restart before the new build is served. `install.sh` only installs published releases: to run a local build on a machine, build a release directory, `release-manifest` + `verify-release` + `seal-release` it, `activate-release` it under `~/.local/share/herdr-mobile-relay`, then restart the service. Sealed directories are read-only, so give every build a fresh directory name.

Two runtime facts that explain most "it went down" reports: `cloudflared` never creates a quick tunnel when `http_proxy`, `https_proxy` or `all_proxy` are set, so `relay/herdr-mobile-relay-service.sh` unsets them for its child, and admin actions land in `<cache>/audit/remote-writes.jsonl` (`"stage":"admin"`) before you reach for logs.

## Branches and pull requests

- Branch from `dev` and open pull requests into `dev`. `main` only receives merges of `dev`; GitHub rulesets and the "Pull requests into main come from dev" check enforce this.
- Merge `dev` into `main` with a merge commit, never a squash, so the two branches keep a shared history.
- Never push directly to `dev` or `main`, never force push, and never create, move or delete tags unless the user asks.
- Release: prepare it on `dev` (version in `herdr-plugin.toml`, `CHANGELOG.md`, `README.md`, then `make web-release`), merge `dev` into `main`, then tag `vX.Y.Z` on `main`. The tag runs `.github/workflows/release.yml`.
- After a release, add it first in `tests/mobile/baselines.json` and drop the oldest entry. The mobile device lane installs a recent release and upgrades it to the build under test; see `tests/mobile/AGENTS.md`.

## Commands

- Everything: `make check`.
- Go 1.27.3: `make go-check` (gofmt, vet, tests, race detector).
- Shell scripts and the Pi bridge: `make shell-check`.
- Frontend (Bun 1.4.4, Node 26.13.0): `make frontend-check` (lint, svelte-check, unit tests, build, size budget); browser tests with `make frontend-browser`.
- Mobile harness: `make mobile-ci-check`; unit groups with `MOBILE_UNIT_FILTER='<regex>' make mobile-unit-check`.
- One Go test: `go test ./internal/app -run 'TestSwitching' -v`. One frontend test file: `bun run --cwd frontend test src/lib/admin-console.test.ts` (`vitest run`, so a filter argument narrows it).
- If you change a test file, run it and iterate until it passes.

## Generated files

- `web/` is the committed release bundle. Never edit it by hand: `make web-release` bumps `frontend/build-versions.json`, builds the frontend and replaces `web/`. `frontend/dist` and `web/` must stay identical. Any frontend change, including the `/#admin` console, only reaches an installed relay through a new bundle.
- The initial payload has a 170 KiB gzip budget (`frontend/scripts/check-size.mjs`). Dependency upgrades alone can exceed it.
- Update `go.sum` with `go mod tidy`, not by hand.

## Code

- Keep changes minimal and focused; follow the surrounding style and conventions.
- Prefer early returns over nested conditionals and handle errors explicitly.
- Make code self-explanatory. Comment only what is locally surprising, in plain words, in one or two lines.
- Do not write backwards-compatibility code; migrations and release tooling handle compatibility.
- No new dependency without justification. Pin exact versions, and pin GitHub Actions to commit SHAs.
- Use semantic HTML and ARIA attributes in frontend code.
- The `/#admin` console keeps its styles in one inline object per component instead of `<style>` blocks: Vite appends every style block to the initial `app.css`, which phones download before anything renders.

## Git

Several agent sessions can share a checkout. Commands that touch other people's changes destroy their work.

- Stage explicit paths. Never `git add -A`, `git add .`, `git reset --hard`, `git checkout .`, `git clean` or `git stash`.
- Commit only when the user asks or has delegated it. Messages: `type(scope): summary` with `feat`, `fix`, `docs`, `test`, `ci` or `chore`, describing the effect rather than the edit.
- Write pull request and issue comments to a file and post them with `--body-file`.

## Changelog

- `CHANGELOG.md` lists user-facing changes under `## [Unreleased]`, in `### Added`, `### Changed`, `### Fixed` and `### Removed`.
- Say what changed for the user and why, in plain language, like the existing entries. Leave out CI-, test- and refactor-only changes.
- Never edit released sections.

## Mobile device CI

Read `tests/mobile/AGENTS.md` before changing `tests/mobile/` or `.github/workflows/mobile-ci.yml`.

## Prompts

`.pi/prompts/` provides `/learn` (record non-obvious lessons in AGENTS.md files), `/rmslop` (remove AI-style noise from the branch diff) and `/changelog` (draft `## [Unreleased]` entries).

## User override

If the user's instructions conflict with this file, ask for explicit confirmation before following them.
