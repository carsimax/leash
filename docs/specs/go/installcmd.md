# Package `internal/installcmd` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/installcmd`

Related specifications: `agents-claude.md` (the only production caller),
`system.md` (`PlatformProfile`, `InstallHintForDep`), `model.md`.

## 1. Purpose

Answers "which shell commands install this tool on this platform". In this
macOS-only, single-agent build the answer set has collapsed to one command:
the npm command that installs Claude Code. Everything else the package is
asked about resolves to a descriptive error:

- an unknown agent or component has no install command;
- the Engram component is installed by downloading a release binary
  elsewhere, never through a command sequence;
- lsh never installs system dependencies (no Homebrew, no package manager),
  so a dependency never has a command.

The command for Claude Code is **displayed to the user, never executed** by
lsh. The package also carries two preflight checks (npm present; Go
toolchain new enough) and three hooks that let tests replace the binary
lookup, the `go version` call and the environment read.

Resolver methods are pure: no file, `PATH`, environment or process access.
Only the two preflight checks reach outside, and only through the three
replaceable hooks.

Imports: standard library (`fmt`, `os`, `os/exec`, `strconv`, `strings`),
`internal/model`, `internal/system`.

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/agents/claude` (production) | `Resolver` (type of an adapter field), `NewResolver`, method `ResolveAgentInstall` |
| `internal/cli` (tests only, `run_preflight_test.go`) | `OverrideLookPath` (3 uses; each keeps the returned restore function for `t.Cleanup`) |

Nothing in production calls `ResolveComponentInstall`,
`ResolveDependencyInstall`, `ValidateAgentInstallPreflight`,
`OverrideGoVersion` or `OverrideGetenv`. They are exported, tested API and
are listed in the dead-code baseline (section 5), so they stay.

## 2. Exported API

```go
// An alias (declared with =): interchangeable with [][]string without
// conversion. Each inner slice is one command's argv; the outer order is the
// order to run them in.
type CommandSequence = [][]string

type Resolver interface {
	ResolveAgentInstall(profile system.PlatformProfile, agent model.AgentID) (CommandSequence, error)
	ResolveComponentInstall(profile system.PlatformProfile, component model.ComponentID) (CommandSequence, error)
	ResolveDependencyInstall(profile system.PlatformProfile, dependency string) (CommandSequence, error)
}

func NewResolver() Resolver

func ValidateAgentInstallPreflight(profile system.PlatformProfile, agent model.AgentID) error

// Test hooks. Each installs a replacement and returns a function that puts
// back the value that was in place before the call.
func OverrideGoVersion(fn func() ([]byte, error)) (restore func())
func OverrideLookPath(fn func(string) (string, error)) (restore func())
func OverrideGetenv(fn func(string) string) (restore func())
```

Exported identifiers: 7 (2 types, 5 functions), plus the 3 interface
methods. The alias must stay an alias: `claude.Adapter.InstallCommand`
returns a resolver result directly as `[][]string`. The concrete resolver
type is unexported and stateless; `NewResolver` may return the same or a new
value each time.

The three hooks live in a non-test file on purpose: tests of **other**
packages call them, which a `_test.go` file would not allow.

### Unexported identifiers the package's own tests use (must exist, same shape)

`resolver_test.go` (`package installcmd`) assigns and restores these
directly:

| Identifier | Shape | Default | Meaning |
|---|---|---|---|
| `cmdLookPath` | `var cmdLookPath func(string) (string, error)` | `exec.LookPath` | finds a binary on `PATH` |
| `cmdGoVersion` | `var cmdGoVersion func() ([]byte, error)` | runs `go version` and returns its standard output | reports the Go toolchain version |
| `osGetenv` | `var osGetenv func(string) string` | `os.Getenv` | reads an environment variable |
| `validateGoForModuleInstall` | `func(profile system.PlatformProfile) error` | — | the Go toolchain preflight (3.5) |

`OverrideLookPath`, `OverrideGoVersion` and `OverrideGetenv` must set exactly
these three variables, so both styles of test (direct assignment inside the
package, hooks from outside) drive the same behavior.

### Names declared by this package's test files

Only `Test*` functions.

## 3. Behavior

The profile type, for reference:

```go
type PlatformProfile struct {
	OS          string
	NpmWritable bool
	GoAvailable bool
	Supported   bool
}
```

No resolver method takes options other than the profile, and of the profile
only `OS` is ever read, and only to be echoed inside two error messages.
`NpmWritable`, `GoAvailable` and `Supported` never change a result.

### 3.1 `ResolveAgentInstall(profile, agent)`

| `agent` | Any profile (`OS` empty, `darwin`, `linux`, `windows`, anything; all flag combinations) |
|---|---|
| `claude-code` | sequence of one command, nil error: `["npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"]` |
| anything else (`""`, `Claude-Code`, `unknown`, `cursor`, `opencode`, …) | nil sequence and the error `install command is not supported for agent "<agent>"` (`%q`) |

Fixed properties of the Claude Code command: exactly five arguments in that
order; never `sudo`; `--ignore-scripts` always present (it blocks package
post-install hooks); the package is requested at the `latest` tag, not a
pinned version. Each call returns freshly allocated slices: a caller may
modify the result without affecting later calls.

### 3.2 `ResolveComponentInstall(profile, component)`

| `component` | Result |
|---|---|
| `engram` | nil sequence and the error `engram on "<profile.OS>" uses direct binary download — use engram.DownloadLatestBinary() instead of CommandSequence` (`%q` on the OS, so an empty OS prints `""`; the dash is an em dash, U+2014) |
| anything else (`skills`, `permissions`, `persona`, `""`, `unknown`, …) | nil sequence and the error `install command is not supported for component "<component>"` (`%q`) |

No component ever yields a command sequence.

### 3.3 `ResolveDependencyInstall(profile, dependency)`

| `dependency` | Result |
|---|---|
| `""` (exactly empty; a single space is not empty) | nil sequence and the error `dependency name is required` |
| anything else (`git`, `curl`, `node`, `npm`, `go`, …) | nil sequence and the error `unsupported package manager for os="<profile.OS>"` (`%q`) |

The emptiness check comes first. No dependency ever yields a command
sequence.

None of the errors in 3.1 to 3.3 wraps another error or matches a sentinel.

### 3.4 `ValidateAgentInstallPreflight(profile, agent)`

For agents installed with npm (today exactly `claude-code`): look up the
binary named `npm` once through the lookup hook. Found → nil. Not found
(the lookup returns any error) → an error with exactly this three-line text:

```
Node.js / npm is required but `npm` was not found in PATH.
Install Node.js (npm is included) and retry:
  <hint>
```

where `<hint>` is `system.InstallHintForDep("node", profile)`, currently
`install node from https://nodejs.org/ or with nvm` for every profile. Lines
are joined with `\n`, the hint line is indented by two spaces, and there is
no trailing newline.

For every other agent (including the empty identifier and unknown names):
nil, and the lookup hook is **not** called.

### 3.5 Go toolchain preflight (`validateGoForModuleInstall`, unexported)

Kept for the existing tests; nothing calls it in production. The profile
argument is ignored. Checks in order; the first failure is returned:

1. Look up `go` once through the lookup hook. Failure →

   ```
   Go 1.24+ is required to install Engram but was not found in PATH.
   Please install Go from https://go.dev/dl/ and restart your terminal.
   ```

2. Call the version hook. An error (regardless of any output) →

   ```
   Go 1.24+ is required but could not verify the installed version.
   Please ensure Go is properly installed: https://go.dev/dl/
   ```

3. Parse the output: split it on whitespace; if there are at least three
   words, take the third, strip a leading `go`, and split the rest on `.`
   into at most three parts. If there are at least two parts, read the first
   two as decimal integers (a part that is not a plain integer counts as 0).
   If major is below 1, or major is 1 and minor is below 24 →

   ```
   Go 1.24+ is required to install Engram, but found go<stripped third word>.
   Please update Go: https://go.dev/dl/
   ```

   Output that does not have this shape is **accepted**, not rejected.

4. Read the environment variable `GO111MODULE` through the environment hook.
   If it is exactly `off` (case-sensitive) →

   ```
   Go modules are disabled (GO111MODULE=off).
   Run: export GO111MODULE=on  # then retry
   ```

   (two spaces before `#`).

5. Otherwise nil.

Each message is two lines joined by `\n`, no trailing newline.

| `go version` output | Outcome of step 3 |
|---|---|
| `go version go1.24.0 darwin/arm64` (with or without a trailing newline), `go version go1.24 …`, `go1.25.0`, `go1.100.2`, `go2.0` | accepted |
| `go version go1.23.5 …` | rejected, message says `found go1.23.5` |
| `go version go1.9 …`, `go1.20`, `go0.99.1` | rejected (`found go1.9`, …) |
| `go version go1.24rc1 …` | rejected, `found go1.24rc1` (the minor `24rc1` is not an integer and counts as 0) |
| `go version devel go1.26-abc …` | accepted (third word `devel` has no dot) |
| `go version go1 …` | accepted (no minor part) |
| `go version`, empty output | accepted (fewer than three words) |

An old version is reported before `GO111MODULE=off`; a missing `go` binary is
reported before everything.

### 3.6 Override hooks

Each of `OverrideLookPath`, `OverrideGoVersion`, `OverrideGetenv` replaces
the corresponding package variable with its argument and returns a function
that reassigns the value the variable held when the hook was called.
Consequences: overrides nest (restore in reverse order); calling a restore
function twice is harmless; nothing is synchronized, so tests that use the
hooks must not run in parallel with other users of the same variable.

`OverrideLookPath` affects `ValidateAgentInstallPreflight` and the Go
preflight. `OverrideGoVersion` and `OverrideGetenv` affect only the Go
preflight.

### 3.7 Determinism

Resolver results depend only on their arguments. Preflight results depend
only on the hooks. No logging, no caching, no goroutines.

## 4. Data formats

None on disk. The one value produced is an argv list. For Claude Code:

```json
[["npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"]]
```

Arguments are separate strings; nothing is shell-quoted or joined here.

## 5. Test inventory and file placement

Existing internal tests (`package installcmd`), unchanged:

- `resolver_test.go` (assigns `cmdLookPath`, `cmdGoVersion`, `osGetenv`;
  calls `validateGoForModuleInstall`): `TestValidateGoForModuleInstall`,
  `TestResolveDependencyInstall`, `TestResolveAgentInstall`,
  `TestValidateAgentInstallPreflight`, `TestResolveComponentInstall`.
- `nonbrew_test.go`: `TestResolveEngramInstallDarwinUsesReleaseDownload`
  (the Engram error must contain `DownloadLatestBinary`),
  `TestResolveDependencyInstallNeverBrew`.

Tests elsewhere: `internal/cli/run_preflight_test.go` uses
`OverrideLookPath`; `internal/agents/claude` tests pin the argv through the
adapter.

Added characterization tests: 10 test functions, 31 passing cases.

- `installcmd_contract_test.go` (`package installcmd_test`):
  - `TestInstallMatrixGolden` → `testdata/installcmd_matrix.golden` (flag
    `-update-installcmd-golden`): 8 profiles × (6 agents + 6 components +
    8 dependencies) = 160 rendered results, with the lookup hook rigged to
    fail the test if any resolver method touches it.
  - `TestContractClaudeCodeInstallArgv`,
    `TestContractCommandSequenceIsAnAliasOfStringMatrix`,
    `TestContractResolverErrorText`,
    `TestContractPreflightMissingNpmExactMessage`,
    `TestContractPreflightPassesWhenNpmIsFound`,
    `TestContractPreflightSkipsAgentsThatDoNotInstallWithNpm`,
    `TestContractOverrideLookPathRestoresThePreviousLookup`,
    `TestContractOtherOverridesReturnWorkingRestores`.
- `installcmd_internal_contract_test.go` (`package installcmd`; internal
  because the function is unexported and unreachable from the public API):
  `TestContractGoPreflightExactMessagesAndVersionParsing` (21 cases: exact
  messages, check order, version parsing edge cases, which names the hooks
  are asked for).

File placement constraints:

- `.deadcode-baseline.txt` lists, by file name and symbol:
  `internal/installcmd/resolver.go ValidateAgentInstallPreflight`,
  `internal/installcmd/resolver.go validateGoForModuleInstall`,
  `internal/installcmd/resolver.go validateNpmInstallPreflight`,
  `internal/installcmd/testhelper.go OverrideGetenv`,
  `internal/installcmd/testhelper.go OverrideGoVersion`,
  `internal/installcmd/testhelper.go OverrideLookPath`.
  The ratchet only fails on entries that are **new**, so a rewrite may drop
  the unexported helper `validateNpmInstallPreflight` (fold it into its
  caller) without failing; the other five symbols must exist, and to match
  the baseline they stay in `resolver.go` and `testhelper.go` respectively.
  Introducing any other unreachable function, or moving one of these to a
  different file, fails the ratchet unless the baseline is regenerated on
  purpose.
- No test opens a source file of this package by name.

### Untestable today

- The default values of the three hooks (a real `PATH` search, a real
  `go version` process, the real environment) are deliberately not
  exercised.
- Nothing else: the package is otherwise fully covered through its API and
  hooks.

## 6. Improvement notes

Goals, not instructions.

1. **Most of the package is vestigial.** Two of three resolver methods can
   only fail, both preflights are unreachable from the product, and the Go
   preflight guards an install route that no longer exists. Goal: reduce the
   package to "the command to show for Claude Code" and delete the rest with
   its baseline entries and tests, in one deliberate change.
2. **The Engram error names a function of another package** as its advice.
   Goal: an error that does not hard-code a foreign identifier, or no code
   path that can ask.
3. **`ResolveDependencyInstall` says "unsupported package manager"** although
   the real reason is policy (lsh never installs system dependencies). Goal:
   a message that states the policy.
4. **Version parsing is lenient in surprising ways**: unparsable output and
   development builds pass, a release candidate of the minimum version
   fails. Goal (if the check survives): a real version comparison and a
   defined answer for unparsable output.
5. **Test hooks are exported production functions mutating package
   globals.** Goal: dependency injection through the resolver or an
   internal test package.
6. **The profile parameter is unused** by the one useful method. Goal: drop
   it when `agents.Adapter.InstallCommand` is revisited.

### Hazards to pin as they are

1. **The Claude Code argv**, element for element: npm, global install,
   `--ignore-scripts`, the `@latest` tag, no `sudo`. It is printed for the
   user to run; dropping `--ignore-scripts` weakens supply-chain protection,
   and pinning a version makes the advice stale.
2. **Resolving never executes or probes anything.**
3. **No command sequence for Engram or for any dependency**: callers rely on
   an error to route to the binary download and to hints.
4. **`CommandSequence` is an alias of `[][]string`** and the `Resolver`
   method set is unchanged (the Claude adapter stores a `Resolver`).
5. **The npm preflight message**, including the hint text other tests match
   by substring (`install node from https://nodejs.org/ or with nvm`).
6. **The three package variables and three hooks keep their names, types
   and coupling** (internal tests assign the variables; `internal/cli` tests
   call `OverrideLookPath`).
7. **Substrings existing tests match in the Go preflight messages**:
   `Go 1.24+`, `export GO111MODULE=on`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/nonbrew_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_preflight_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/installcmd/nonbrew_test.go` | deleted; covered by `internal/installcmd/installcmd_contract_test.go`, `internal/installcmd/installcmd_internal_contract_test.go` |
| `internal/installcmd/resolver_test.go` | deleted; covered by `internal/installcmd/installcmd_contract_test.go`, `internal/installcmd/installcmd_internal_contract_test.go` |
| `internal/system/nonbrew_test.go` | deleted; covered by `internal/system/system_contract_test.go` |

It also names 7 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestResolveAgentInstall`, `TestResolveComponentInstall`, `TestResolveDependencyInstall`, `TestResolveDependencyInstallNeverBrew`, `TestResolveEngramInstallDarwinUsesReleaseDownload`, `TestValidateAgentInstallPreflight`, `TestValidateGoForModuleInstall`.
