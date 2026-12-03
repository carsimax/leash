# Quickstart

## Prerequisites

### macOS

- No package manager is needed. Engram comes from the GitHub release download.
- `git` available (`xcode-select --install` if missing). When Node.js or Go is missing, `lsh install` prints a hint only (<https://nodejs.org/> or nvm; <https://go.dev/dl/>).

### Existing Homebrew copy of Engram

lsh never runs `brew`. If `engram` already resolves to a
Homebrew-managed binary, install and upgrade do not touch it and print a
warning containing `brew uninstall engram` (naming the affected tool). Run
that yourself, then rerun `lsh install` to switch to the release download
(Engram).

### Requirements

- Git.
- Go 1.25.10+ (for building from source).
- Node.js 18+ and npm: `lsh install` checks these as required prerequisites and prints a warning with an install hint if either is missing (npm's hint asks you to install Node.js first) — regardless of which agents/components you select. It does not install them for you, and it does not install Claude Code either: install it yourself. Node.js/npm are strictly required if you select the CodeGraph community tool, which lsh does install via `npm install -g`.

## Version Policy

`lsh` is built and updated from a local clone; neither `lsh update` nor `lsh upgrade` touches it.

### Install from the clone

```bash
git clone https://github.com/carsimax/leash.git && cd leash && go install ./cmd/lsh
lsh version
```

To update, run `git pull && go install ./cmd/lsh`, then `lsh sync` to refresh the managed assets. `LSH_CHANNEL=beta` only affects how `lsh upgrade` installs `engram`.

## Run

```bash
lsh install --dry-run
```

Use `--dry-run` first to validate selections and execution plan without applying changes. The dry-run output includes a `Platform decision` line showing the detected OS and support status.

From a source clone, run `go run ./cmd/lsh install` (with or without `--dry-run`) instead.

## First real install

```bash
lsh install
```

The installer detects your platform automatically; see [Supported Platforms](platforms.md).

For a beta install that selects Engram, Go must be on `PATH`. If it is missing, dependency preflight stops before the backup snapshot or component apply and prints an installation hint.

Stable Engram installs and beta plans without Engram do not gain a Go requirement.

After completion, verify that agent configs and selected components were installed to their expected paths.

The agents you select during install become the default scope for future `lsh sync` runs. lsh records that selection in `~/.lsh/state.json` and does not automatically sync every agent config directory that exists on your machine. To check what will be updated after an upgrade, run:

```bash
lsh sync --dry-run
```

To target the agent explicitly:

```bash
lsh sync --agent claude-code
```

## Verification outcome

When checks pass, the installer prints a ready message that names the agent commands you installed, for example:

``You're ready. Run `claude` and start building.``

If something looks wrong after install, run `lsh doctor` for a read-only health check. It verifies tool binaries, `state.json` validity, Engram™ MCP reachability, and disk space — each check reports pass/warn/fail with a remedy hint.

For `state.json` read errors, inspect the file and parent directory; check permissions and ownership when access is denied, and keep the existing state. For invalid JSON, restore a valid backup or repair the content while preserving your installation settings. Re-run `lsh doctor` afterward; it never changes the file or its permissions.

## Start working with ODD

Open your agent in the project and describe an outcome, for example: "Add CSV export using the existing report filters." [Organic Driven Development (ODD)](usage.md#organic-driven-development-odd) is the development workflow: explore, implement authorized work, and check it. Substantial work keeps one recoverable feature document; small/read-only work avoids durable artifacts.

## Hardening recommendations for users

lsh pins versions and disables postinstall scripts on every npm install it generates. When you install the `permissions` component, a sensitive-paths `ask` list is applied to Claude Code, and the `lsh guard` hook asks too, so a human must confirm any read or edit of `~/.ssh/*`, `**/*.pem`, `**/*.key`, `**/.env*`, `~/.aws/credentials`, and other credential paths. The `rm -rf` rules for `/` and `~` stay in `deny`. See [Components](../docs/components.md) for the full list.

For broader protection across npm packages you install yourself, set these once on your machine:

- `npm config set ignore-scripts true` — blocks postinstall scripts globally; the primary supply-chain attack vector.
- `npm config set min-release-age 3` — skip packages published in the last 3 days; catches malicious typosquats before you install them.
- `npm config set allow-git none` — block git: dependencies, which can be moving targets.

Optional wrapper tools for extra defense:

- [`npq`](https://github.com/lirantal/npq) — audits a package against several heuristics before it installs.
- [`sfw`](https://socket.dev/) (Socket Firewall) — runtime guard that intercepts suspicious behavior at install/run time.

## Unsupported platforms

lsh supports macOS only. If you run the installer on any other OS, it exits immediately with an error:

- `unsupported operating system: only macOS is supported (detected <os>)`
