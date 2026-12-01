# macos-only

Objective: remove Windows and Linux client support; gentle-ai targets macOS only (darwin amd64/arm64). Branch: `chore/macos-only`. Delivery: local work-unit commits. Test runner: `go test ./...` on macOS; also `GOOS=darwin GOARCH=amd64 go build ./...` and `GOARCH=arm64`.

## Specs

- S1 (CI and Linux e2e): "Borrar el CI entero" and "Borrarlo (recomendado)" for claude-network-none. Delete `.github/workflows/ci.yml` (the last workflow), CI-only scripts (`scripts/darwin-release-blockers.sh`, `scripts/darwin-release-blockers.manifest`), Docker e2e (`e2e/Dockerfile.ubuntu`, `Dockerfile.arch`, `Dockerfile.fedora`, `Dockerfile.claude-network-none`, `e2e/docker-test.sh`, `.dockerignore`, `docs/docker-e2e-testing.md`) and the code/tests that only serve them (tests that read ci.yml or the manifest, e.g. `internal/assets/formatter_ordering_test.go`, `internal/update/ci_release_blocker_names_test.go`, any claude-network-none harness). Keep `scripts/test.sh`, `scripts/deadcode-ratchet.sh` (local use), `scripts/crosslane/`, `scripts/cross-lane-battery.sh`. Keep `deploy/telemetry/` ("Conservarlo (recomendado)": server infrastructure, not client platform). Risk: item 5.
- S2 (build-tagged platform files): delete files that compile only on windows or linux or on non-darwin unix (`*_windows.go`, `*_linux.go`, `unix && !darwin`, `aix|freebsd|solaris`, `!unix` fallbacks) and their tests. Files darwin compiles (`*_unix.go`, `!windows`, `*_darwin.go`, `rar_path_safety_fuse_other.go`, `atomic_parent_other.go`) stay; drop their now-redundant build tags only where no alternative variant remains. darwin behavior must not change. Risk: item 2 (reviewtransaction secure-open/path-safety and filemerge atomic writes are guard code).
- S3 (runtime OS branches): remove `runtime.GOOS == "windows"/"linux"` branches and non-darwin profiles: `internal/system` (Linux distros, linux package managers apt/dnf/rpm-ostree/pacman/apk/zypper/nix/emerge, Windows npm, `path.go` user PATH registry, `powershell*`), `internal/installcmd/resolver.go` per-OS cases (apt/pacman/dnf/zypper/winget, PowerShell/Git Bash), `internal/cli/run.go` Windows engram shadowing/refresh, `internal/components/gga` PowerShell shim plus `internal/assets/gga/gga.ps1`, `gga.cmd`, `docs/gga-powershell-shim.md`, `internal/components/engram/registry.go` LOCALAPPDATA fallback, `internal/update` Windows/PowerShell paths, `internal/reviewerprovider` Windows `.cmd` launcher (`windows_batch_cmdline.go`), `internal/backup/restore.go` Windows roots, `IsSupportedOS` and its message (macOS only). Adapt shared tests with linux/windows table cases to darwin; remove windows/linux-only tests and dead GOOS guards. darwin config paths must not change. Docs: README badge and install text, `docs/platforms.md`, `docs/architecture.md`, `docs/codebase/*`, quickstart/usage sections about Windows/Linux. `go mod tidy` if `golang.org/x/sys/windows` becomes unused. Risk: item 3 (install behavior, supported-OS guard).

## Tasks

- T1 — S1 — delegated writer — done (commit `chore: remove CI and Linux Docker e2e`)
- T2 — S2 — delegated writer + verifier — in progress
- T3 — S3 — delegated writer + verifier — pending (after T2; shares packages)

## Log

- L1 (user): "Ahora necesito que borremos el soporte a otras plataformas al ser de uso personal solo va estar en mac y si se ocupa para un colaborador, todos tenemos mac"
- L2 (user decisions): CI — "Borrar el CI entero"; claude-network-none — "Borrarlo (recomendado)"; deploy/telemetry — "Conservarlo (recomendado)".
- L3 (explorer inventory): ~85 build-tagged files (reviewtransaction ~50 is the largest); runtime branches in system/detect.go, system/path.go, powershell, installcmd/resolver.go, cli/run.go:1420-1563, gga shim, engram/registry.go:27-38, update/registry.go:54-64, reviewerprovider/claude_adapter.go:78, backup/restore.go:82-138. Caution: `rar_path_safety_fuse_other.go` (!windows && !linux) and `atomic_parent_other.go` compile on darwin. Fork CI never ran.
- L4 (evidence T1): removed ci.yml, CI-only scripts, Docker e2e files, the claude-network-none test, and tests that read ci.yml. go vet OK; assets/update/app/organicruntime tests OK. e2e/e2e_test.sh and lib.sh were the Docker payload and now have no launcher (candidate for T3 or a decision). bench SKILL.md now lists local commands.
