# Supported Platforms

> [!NOTE]
> These docs track `main`, which may include unreleased changes. The install commands track the latest release. For the latest release docs, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

---

| Platform | Package Manager | Status |
|----------|----------------|--------|
| macOS (Apple Silicon + Intel) | none (engram: release download, gga: git clone + `install.sh`) | Supported (install prerequisites manually) |
| Linux (Ubuntu/Debian) | apt | Supported |
| Linux (Arch) | pacman | Supported |
| Linux (Fedora/RHEL family) | dnf | Supported |
| Linux (Fedora Silverblue) | rpm-ostree | Supported |
| Linux (Alpine) | apk | Supported (install prerequisites manually) |
| Linux (openSUSE, SUSE Linux Enterprise) | zypper | Supported (install prerequisites manually) |
| Linux (NixOS) | nix | Supported (install prerequisites manually) |
| Linux (Gentoo) | emerge | Supported (install prerequisites manually) |
| Windows 10/11 | `go install` (Go toolchain) | Supported (binary distribution held) |

On Linux, support depends on which package manager is on `PATH`, not on the distribution name, so derivatives (Linux Mint, Pop!_OS, Manjaro, Rocky Linux, etc.) work too. Gentle AI checks `apt`, `dnf`, `rpm-ostree`, `pacman`, `apk`, `zypper`, `nix`, `emerge` in that order and uses the first one it finds. `rpm-ostree` is considered only on OSTree-booted systems, where it wins over `dnf` (see [Precedence](#fedora-silverblue-rpm-ostree-notes)). "Install prerequisites manually" means that when Git, curl, or Node.js is missing, `gentle-ai install` prints a hint instead of running a package-manager command. For a missing npm, it asks you to install Node.js first on every platform.

Release archives are currently produced for macOS and Linux only. Windows source compatibility remains supported, but official Windows executable/archive assets and Scoop publication are temporarily unavailable.

---

## macOS Notes

Gentle AI never uses Homebrew, on any OS. On macOS:

- **Engram** is installed and upgraded from the GitHub release archive (`darwin` asset, verified against `checksums.txt` with SHA-256) into `/usr/local/bin`, or `~/.local/bin` when that is not writable.
- **GGA** is installed and upgraded by cloning the pinned release tag and running `bash install.sh`, which installs without `sudo` or Homebrew.
- **CodeGraph** keeps its npm/pnpm install.
- **Git, Node.js and Go** are never installed for you; when missing, `gentle-ai install` prints a hint only: `xcode-select --install` for git, <https://nodejs.org/> or nvm for Node.js, <https://go.dev/dl/> for Go. curl ships with macOS.
- **Existing Homebrew copies:** if `engram` or `gga` resolves to a Homebrew-managed binary (under `/opt/homebrew`, `/usr/local/Cellar` or `/home/linuxbrew/.linuxbrew`), install and upgrade leave it alone and print a warning containing `brew uninstall engram gga` (naming the affected tools). Run it yourself, then rerun `gentle-ai install`; Gentle AI never runs `brew`.

---

## Fedora Silverblue (rpm-ostree) Notes

- **Package Layering and Live Application:** On Fedora Silverblue hosts, system dependencies are layered with `rpm-ostree install -y --apply-live <package>`. The `--apply-live` flag creates a transient overlayfs over `/usr` so newly installed binaries are immediately available in the active session without requiring a reboot.
- **Precedence:** On mutable Fedora, `dnf` takes precedence when both managers are on `PATH`. On OSTree-booted Fedora Silverblue, `rpm-ostree` takes precedence over `dnf`.
- **Degraded Path (Pending Deployments):** If an OS upgrade or prior package operation has already staged a pending deployment, `rpm-ostree` will refuse `--apply-live`. In this state, stage the installation without live-apply and reboot to apply the layered deployment:

  ```bash
  rpm-ostree install <package>
  systemctl reboot
  ```

  Alternatively, reboot the machine first to finalize the pending deployment before retrying the installation with `--apply-live`.
- **Validation Evidence:** Manually tested and verified on Fedora Linux 44.20260827.0 (Silverblue) with `rpm-ostree` 2026.2 (Git: 2a87ed0ffc35fd62bf2c0040cf372f33b139afa4).

---

## Windows Notes

- **Install from source** with Go 1.25.10+: `git clone https://github.com/carsimax/leash.git && cd leash && go build -o gentle-ai ./cmd/gentle-ai`.
- **`gentle-ai` is updated by hand.** `gentle-ai update` and `gentle-ai upgrade` never download, install or query anything for `gentle-ai` itself; they only manage `engram` and `gga`. Update from a local checkout with `git pull && go build -o gentle-ai ./cmd/gentle-ai`.
- **npm global installs** do not require `sudo` on Windows (user-writable by default).
- **curl** is pre-installed on Windows 10+ and does not require separate installation.
- **PowerShell** is the default shell when `$SHELL` is not set.
- **GGA on Windows** works from both Git Bash and PowerShell. gentle-ai installs a `gga.ps1` shim that automatically delegates to Git Bash, so no manual shell switching is required.
- **PowerShell source-installer output** is forced to UTF-8 and installs through Go's configured `GOBIN`/`GOPATH`.
- **Fresh install detection** falls back to known Engram™/GGA install locations when the running process has a stale `PATH`.

---

## Windows Config Paths

| Agent | Windows Config Path |
|-------|-------------------|
| Claude Code | `%USERPROFILE%\.claude\` |
