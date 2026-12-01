# Supported Platforms

> [!NOTE]
> These docs track `main`, which may include unreleased changes. The install commands track the latest release. For the latest release docs, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

---

gentle-ai supports macOS only (Apple Silicon and Intel). Linux and Windows are not supported: the installer refuses to run there (see [Quickstart](quickstart.md#unsupported-platforms)).

| Platform | Package Manager | Status |
|----------|----------------|--------|
| macOS (Apple Silicon + Intel) | none (engram: release download, gga: git clone + `install.sh`) | Supported (install prerequisites manually) |

"Install prerequisites manually" means that when Git, curl, or Node.js is missing, `gentle-ai install` prints a hint instead of running a package-manager command. For a missing npm, it asks you to install Node.js first.

Release archives are produced for macOS (`darwin/amd64` and `darwin/arm64`).

---

## macOS Notes

Gentle AI never uses Homebrew. On macOS:

- **Engram** is installed and upgraded from the GitHub release archive (`darwin` asset, verified against `checksums.txt` with SHA-256) into `/usr/local/bin`, or `~/.local/bin` when that is not writable.
- **GGA** is installed and upgraded by cloning the pinned release tag and running `bash install.sh`, which installs without `sudo` or Homebrew.
- **CodeGraph** keeps its npm/pnpm install.
- **Git, Node.js and Go** are never installed for you; when missing, `gentle-ai install` prints a hint only: `xcode-select --install` for git, <https://nodejs.org/> or nvm for Node.js, <https://go.dev/dl/> for Go. curl ships with macOS.
- **Existing Homebrew copies:** if `engram` or `gga` resolves to a Homebrew-managed binary (under `/opt/homebrew` or `/usr/local/Cellar`), install and upgrade leave it alone and print a warning containing `brew uninstall engram gga` (naming the affected tools). Run it yourself, then rerun `gentle-ai install`; Gentle AI never runs `brew`.

---

## Updating and config paths

- **Install from source** with Go 1.25.10+: `git clone https://github.com/carsimax/leash.git && cd leash && go build -o gentle-ai ./cmd/gentle-ai`.
- **`gentle-ai` is updated by hand.** `gentle-ai update` and `gentle-ai upgrade` never download, install or query anything for `gentle-ai` itself; they only manage `engram` and `gga`. Update from a local checkout with `git pull && go build -o gentle-ai ./cmd/gentle-ai`.
- **Fresh install detection** falls back to known Engram™/GGA install locations (`~/.local/bin`) when the running process has a stale `PATH`.
- **GGA config** lives in `~/.config/gga`; Claude Code config lives in `~/.claude/`.
