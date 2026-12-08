# Package `internal/system` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/system`

## 1. Purpose

Everything the installer needs to know about the machine it runs on, and the
few process-level adjustments it makes:

- the macOS-only platform guard;
- detection of tools on `PATH`, of the agent configuration directory, and of
  prerequisite versions (git, curl, node, npm, go), plus the text that reports
  them;
- install hints (text only — the package never installs anything);
- recognising executables owned by Homebrew (it never runs `brew`);
- adding/removing a directory in the **current process's** `PATH`;
- making a child command safe to start when the current working directory
  has been deleted;
- the name of the environment variable through which a caller supplies its
  own Engram binary, which also switches the tool probes off.

Production code imports only the standard library (`context`, `errors`,
`fmt`, `os`, `os/exec`, `path/filepath`, `regexp`, `runtime`, `strconv`,
`strings`, `sync` today). It must not import `internal/agents` (cycle:
agents import this package) nor `internal/model`.

### Importers

Production: `internal/agents`, `agents/claude`, `app`, `cli`,
`components/communitytool`, `components/engram`, `installcmd`, `planner`,
`tui`, `tui/screens`, `update`, `update/upgrade`. Test-only in addition:
`components/skills`.

Usage per identifier (reference counts include tests):

| Identifier | Refs | Used by / how |
|---|---|---|
| `DetectionResult` | ~255 | Passed through app → cli/tui; built by hand in many tests with keyed literals (`System:`, `Configs:`, `Tools:`, `Dependencies:`); fields read by `tui/screens/detection.go`, `tui/model.go`, `cli/run.go`, `cli/validate.go`, `cli/dryrun.go` |
| `PlatformProfile` | ~197 | Parameter of installers, resolvers and update code; built with keyed literals, most often `{OS: "darwin", Supported: true}`; compared with `==` |
| `EngramBinEnv` | ~24 | `os.Getenv`/`t.Setenv` key in `cli`, `components/engram` and tests |
| `SystemInfo` | ~14 | Literals in tests; `.OS`, `.Arch`, `.Shell`, `.Supported`, `.Profile` read by TUI/CLI |
| `ConfigState` | ~7 | Literals in tests; `.Agent`, `.Path`, `.Exists`, `.IsDirectory` read by TUI and `cli/validate.go` |
| `EnsureCommandDir` | 5 | Called on every `*exec.Cmd` that `cli`, `installcmd`, `components/communitytool` and `update` start |
| `HomebrewManagedWarning`, `IsHomebrewManagedPath` | 4 / 3 | `cli/run.go`, `update` |
| `InstallHintForDep` | 3 | `update/instructions.go`, tests |
| `EnsureSupportedPlatform`, `EnsureSupportedOS`, `EnsureCurrentOSSupported`, `ErrUnsupportedOS` | 1–2 each | `app`, `cli`, `update/upgrade`; the error is matched with `errors.Is` |
| `Detect` | 2 | `app/app.go` (also stored in a function-typed variable, so the signature is fixed) |
| `AddToUserPath` | 2 | `cli/run.go` after installing a binary into a user directory |
| `ScanConfigs`, `RenderDependencyReport`, `FormatMissingDepsMessage`, `DependencyReport` | 1 each | `cli`; `.AllPresent`, `.MissingRequired`, `.MissingOptional`, `.Dependencies` read by cli/tui |
| `Dependency` fields (`Name`, `Installed`, `Version`, `Required`, `InstallHint`) | — | Read by `tui/screens/detection.go`, `tui/model.go`, `cli/dryrun.go` |
| `ToolStatus`, `DetectTools`, `DetectDependencies`, `IsSupportedOS`, `AddToUserPathWithResult`, `UserPathAddition`, `RemoveFromUserPath`, `RollbackUserPathAddition` | 0 outside the package | Exported API used only inside the package and its tests; must still exist |

## 2. Exported API

Totals: 8 types, 1 constant, 1 variable, 18 functions, no methods.

```go
const EngramBinEnv = "LSH_ENGRAM_BIN" // untyped string constant

var ErrUnsupportedOS = errors.New("unsupported operating system")

type ConfigState struct {
	Agent       string
	Path        string
	Exists      bool
	IsDirectory bool
}

type ToolStatus struct {
	Name      string
	Installed bool
	Path      string
}

type Dependency struct {
	Name        string
	Required    bool
	MinVersion  string
	DetectCmd   []string
	Installed   bool
	Version     string
	InstallHint string
}

type DependencyReport struct {
	Dependencies    []Dependency
	AllPresent      bool
	MissingRequired []string
	MissingOptional []string
}

type PlatformProfile struct {
	OS          string
	NpmWritable bool
	GoAvailable bool
	Supported   bool
}

type SystemInfo struct {
	OS        string
	Arch      string
	Shell     string
	Supported bool
	Profile   PlatformProfile
}

type DetectionResult struct {
	System       SystemInfo
	Tools        map[string]ToolStatus
	Configs      []ConfigState
	Dependencies DependencyReport
}

type UserPathAddition struct {
	ProcessAdded    bool
	PersistentAdded bool
}

func IsSupportedOS(goos string) bool
func EnsureCurrentOSSupported() error
func EnsureSupportedOS(goos string) error
func EnsureSupportedPlatform(profile PlatformProfile) error

func Detect(ctx context.Context) (DetectionResult, error)
func DetectTools(ctx context.Context, names []string) map[string]ToolStatus
func ScanConfigs(homeDir string) []ConfigState
func DetectDependencies(ctx context.Context, profile PlatformProfile) DependencyReport
func RenderDependencyReport(report DependencyReport) string
func InstallHintForDep(name string, _ PlatformProfile) string
func FormatMissingDepsMessage(report DependencyReport) string

func IsHomebrewManagedPath(path string) bool
func HomebrewManagedWarning(tools ...string) string

func AddToUserPath(dir string) error
func AddToUserPathWithResult(dir string) (UserPathAddition, error)
func RemoveFromUserPath(dir string) error
func RollbackUserPathAddition(dir string, addition UserPathAddition) error

func EnsureCommandDir(cmd *exec.Cmd)
```

Field names, order and types are contractual. `PlatformProfile`,
`SystemInfo`, `ConfigState`, `ToolStatus` and `UserPathAddition` must remain
comparable with `==`. No struct has tags; nothing here is JSON-encoded.

### 2.1 Unexported identifiers the existing tests compile against

The test files are in the internal package `system`. The new implementation
**must** provide these with exactly these signatures and the behavior of
section 3.12:

```go
var getwd func() (string, error)                 // initialised to os.Getwd
var runProbe func(cmd *exec.Cmd) ([]byte, error) // initialised to "run cmd, return its stdout"

func defineDependencies(profile PlatformProfile) []Dependency
func detectSingleDep(ctx context.Context, dep Dependency) Dependency
func parseVersion(name, output string) string
func versionAtLeast(version, minVersion string) bool
func parseVersionParts(version string) [3]int
func detectFromInputs(goos, arch, shell string, tools map[string]ToolStatus, configs []ConfigState) DetectionResult
func resolvePlatformProfile(goos string, tools map[string]ToolStatus) PlatformProfile
func addToProcessPath(dir string) error
```

Both variables are reassigned by tests and restored afterwards; production
code must read them at call time (never capture the initial value) and must
route **every** probe command through `runProbe` and the working-directory
lookup of `EnsureCommandDir` through `getwd`.

Because `scripts/deadcode-ratchet.sh` fails on any new function that
production code does not reach, each of the eight functions above must be
genuinely used by the production code path (not exist only for the tests).

### 2.2 Names already taken by test files (do not declare)

`agentNames`, `helperGetwdArgv`, `chdirIntoDeletedDir`, `toolsOnPath`,
`recordProbes`, `containsAll`, `contains`, `searchString`, and every
`Test…` name of section 5 (including the helper process
`TestHelperProcessGetwd`). The contract tests live in the external package
`system_test` and reserve nothing in package `system`.

## 3. Behavior

### 3.1 OS guard

- `IsSupportedOS(goos)`: true only for the exact string `darwin`.
- `EnsureSupportedOS(goos)`: `nil` for `darwin`; otherwise an error that
  wraps `ErrUnsupportedOS` (matched by `errors.Is`) with the text
  `unsupported operating system: only macOS is supported (detected <goos>)`,
  `<goos>` inserted verbatim (empty string gives `(detected )`).
- `EnsureCurrentOSSupported()`: the same check for the OS the binary was
  built for (`runtime.GOOS`).
- `EnsureSupportedPlatform(profile)`: the same check for `profile.OS`. Only
  the `OS` field is consulted; `Supported` and the other fields are ignored.

| Input | Result |
|---|---|
| `darwin` | supported / `nil` |
| `linux`, `windows`, `freebsd`, `""`, `Darwin`, `" darwin"`, `macos`, `ios` | not supported / error as above |
| profile `{OS: darwin, Supported: false}` | `nil` |
| profile `{OS: linux, Supported: true}`, zero profile | error |

### 3.2 `ScanConfigs(homeDir)`

Returns one entry per known agent — today exactly one — as a new slice:

`{Agent: "claude-code", Path: <homeDir joined with ".claude">, Exists, IsDirectory}`

The path is the cleaned join (an empty `homeDir` yields the relative path
`.claude`; `home/sub/..` yields `home/.claude`). The entry is inspected
**following symlinks**; `Path` keeps the unresolved name.

| What is at the path | `Exists` | `IsDirectory` |
|---|---|---|
| nothing, a dangling symlink, or any inspection error | false | false |
| directory, or symlink to a directory | true | true |
| regular file (or anything that is not a directory) | true | false |

Never fails, never creates anything. The agent name must equal
`model.AgentClaudeCode`'s string value and the directory must equal what the
Claude adapter reports as its global config directory (this package cannot
import either, so the values are repeated here).

### 3.3 `DetectTools(ctx, names)`

For each name, a standard executable lookup on `PATH`
(`exec.LookPath` semantics). Returns a new, non-nil map keyed by name:
found → `{Name, Installed: true, Path: <lookup result>}`; not found (missing,
or present but not executable) → `{Name, Installed: false, Path: ""}`.
Duplicate names collapse to one key. `nil`/empty `names` → empty non-nil
map. `ctx` is ignored (a cancelled context changes nothing). No process is
started.

### 3.4 `DetectDependencies(ctx, profile)`

If the environment variable `LSH_ENGRAM_BIN` is set to a non-empty value:
returns `DependencyReport{AllPresent: true}` with nil slices and performs no
lookup and runs no command.

Otherwise it probes this fixed list, and `Dependencies` holds the results **in
this order**:

| # | `Name` | `Required` | `MinVersion` | `DetectCmd` | `InstallHint` |
|---|---|---|---|---|---|
| 1 | `git` | true | — | `git --version` | hint for `git` |
| 2 | `curl` | true | — | `curl --version` | hint for `curl` |
| 3 | `node` | true | `18.0.0` | `node --version` | hint for `node` |
| 4 | `npm` | true | — | `npm --version` | hint for `npm` |
| 5 | `go` | false | — | `go version` | hint for `go` |

Hints are those of 3.7. `profile` does not influence the list today.

Per dependency (this is `detectSingleDep`, 3.12):

1. Look the first word of `DetectCmd` up on `PATH`. Not found → unchanged
   entry (`Installed` false, `Version` empty); no command runs.
2. Found → `Installed = true`. Run the command (with the given context;
   working directory made safe as in 3.11; via `runProbe`) and read its
   **standard output only**.
3. Command fails (non-zero exit, cannot start, context already cancelled) →
   stays `Installed = true`, `Version` empty.
4. Otherwise `Version` = the version extracted from the output (3.5), which
   may be empty.
5. If the entry has a `MinVersion` and a non-empty `Version` that is lower
   (3.6) → `Installed = false`; `Version` keeps the detected value.

The probes of different dependencies may run concurrently (they do today);
the result order is nevertheless the table order. `runProbe` can therefore be
called from several goroutines at once.

Report fields: `MissingRequired` = names of required entries with
`Installed == false`, in list order; `MissingOptional` = same for optional
entries; `AllPresent` = no required entry is missing. Both slices are `nil`
(not empty) when nothing is missing.

| Situation (stand-in tools on `PATH`) | Result for that tool |
|---|---|
| tool absent | not installed, no version; listed as missing |
| `node` prints `v20.11.1` | installed, `20.11.1` |
| `node` prints `v16.20.2` / `v17.99.99` / `17.9` | **not installed**, version kept (`16.20.2` / `17.99.99` / `17.9`), in `MissingRequired` |
| `node` prints `v18.0.0` / `v18.0` | installed (`18.0.0` / `18.0`) |
| `node` prints `v18` or nothing | installed, version empty (no minimum check without a version) |
| version command exits non-zero, even after printing a version | installed, version empty |
| version printed on standard error only | installed, version empty |
| context cancelled before the call | every tool on `PATH` installed, all versions empty, `AllPresent` true |

### 3.5 Version extraction (`parseVersion(name, output)`)

Trim surrounding whitespace; empty → `""`. Otherwise:

- when `name` is exactly `go`: if the text contains `go` immediately followed
  by `digits.digits` (optionally `.digits`), return that number — the first
  such occurrence, even if another version appears earlier in the text;
- in all other cases, and for `go` when the previous rule finds nothing:
  return the first occurrence of `digits.digits` optionally followed by
  `.digits`, anywhere in the text (multi-line output included);
- nothing found → `""`.

A match is at most three numeric components and at least two.

| `name` | Output | Version |
|---|---|---|
| `node` | `v18.0.0\n` | `18.0.0` |
| `npm` | `10.2.4\n` | `10.2.4` |
| `git` | `git version 2.43.0\n` | `2.43.0` |
| `curl` | `curl 8.4.0 (x86_64-apple-darwin23.0) libcurl/8.4.0\n` | `8.4.0` |
| `go` | `go version go1.22.5 darwin/arm64\n` | `1.22.5` |
| `go` | `go1.21.0\n` | `1.21.0` |
| `go` | `toolchain 3.4.5 go1.20` | `1.20` |
| `go` | `version 1.19.3` | `1.19.3` |
| `go` | `devel` | `` |
| any | `tool 1.2.3 built with 9.9.9` | `1.2.3` |
| any | `1.2.3.4` | `1.2.3` |
| any | `banner\nrelease 7.88.1` | `7.88.1` |
| any | `v18`, `some random text`, `""`, whitespace only | `` |

### 3.6 Version comparison (`versionAtLeast`, `parseVersionParts`)

`parseVersionParts(v)` yields three integers: split `v` at the first two
dots; convert each of the up-to-three pieces as a base-10 integer; a missing
or non-numeric piece is 0.

| Input | Result |
|---|---|
| `18.2.3` | `[18 2 3]` |
| `18.2` | `[18 2 0]` |
| `18` | `[18 0 0]` |
| `""`, `abc.def.ghi` | `[0 0 0]` |

Observed by reading, not pinned by any test: because only the first two dots
split, a fourth component makes the third piece non-numeric (`1.2.3.4` →
`[1 2 0]`), as does a suffix (`1.2.3-rc1` → `[1 2 0]`). Unreachable through
the public API, since extracted versions have at most three numeric parts.

`versionAtLeast(version, min)`: compare the two triples component by
component, most significant first; true when `version` ≥ `min` (equal →
true).

| `version` | `min` | Result |
|---|---|---|
| `18.0.0`, `20.0.0`, `18.5.0`, `18.0.1`, `18.0` | `18.0.0` | true |
| `16.0.0`, `17.9.0` | `18.0.0` | false |
| `18.0.0` | `18.0` | true |
| `0.0.0` | `0.0.0` | true |

### 3.7 `InstallHintForDep(name, profile)`

Exact, case-sensitive lookup; the profile argument is ignored.

| `name` | Result |
|---|---|
| `git` | `xcode-select --install` |
| `curl` | `curl ships with macOS; no install needed` |
| `node` | `install node from https://nodejs.org/ or with nvm` |
| `npm` | `npm is included with node — install node first` (the dash is U+2014) |
| `go` | `install go from https://go.dev/dl/` |
| anything else (`""`, `Git`, `brew`, …) | `""` |

No hint may mention Homebrew (`brew`, any letter case) — a test enforces it
for the hints and for the dependency list.

### 3.8 Report text

`RenderDependencyReport(report)` — multi-line text **without** a trailing
newline:

1. the line `Dependencies:`;
2. one line per entry of `report.Dependencies`, in order:
   `  <Name>: <marker> <status><suffix>` (two leading spaces) where
   - installed: marker `v`, status = `Version`, or `found` when the version is empty;
   - not installed: marker `x`, status `NOT FOUND`;
   - suffix: ` (required)` when required and not installed; ` (optional)`
     when not required (installed or not); otherwise nothing;
3. if `report.MissingRequired` is non-empty: `Missing required: ` + names joined with `, `;
4. if `report.MissingOptional` is non-empty: `Missing optional: ` + names joined with `, `.

Lines 3–4 come from the report's lists as given; they are not recomputed
from the entries. `AllPresent` is not consulted. Zero report → `Dependencies:`.

`FormatMissingDepsMessage(report)`:

- `report.AllPresent` true → exactly `All required dependencies are present.`
  (no newline), whatever else the report holds;
- otherwise, **with** a trailing newline:
  `Missing <n> required dependency(ies): <list>\n` + `\nInstall hints:\n` +
  one line `  <Name>: <InstallHint>\n` for every entry that is required and
  not installed, in order. `<n>` is the length of `MissingRequired`; `<list>`
  is its names joined with `, `, or the word `none` when it is empty. Entries
  with an empty hint still get a line (`  npm: ` followed by newline).
  Optional and installed entries get none.

Full examples are in section 4.

### 3.9 Homebrew

`IsHomebrewManagedPath(path)` — is this executable owned by Homebrew?

1. Empty or whitespace-only → false.
2. Resolve symlinks along the whole path; if resolution fails (path does not
   exist, dangling link, …) keep the path as given.
3. Clean the result lexically (collapse `//`, `.` and `..`, drop a trailing
   slash).
4. True when it contains the path element sequence `/Cellar/` anywhere, or
   starts with `/opt/homebrew/` or `/usr/local/Homebrew/`. Case-sensitive.

| Path | Result |
|---|---|
| `/opt/homebrew/bin/engram`, `/opt//homebrew//bin/x`, `/opt/other/../homebrew/bin/x` | true |
| `/usr/local/Cellar/gga/1.2.3/bin/gga`, `/custom/prefix/Cellar/x/1.0/bin/x`, `prefix/Cellar/x` | true |
| `/usr/local/Homebrew/bin/gga` | true |
| existing symlink whose target is inside a `…/Cellar/…` directory | true |
| dangling symlink located inside a `…/Cellar/…` directory | true (judged by its own path) |
| existing symlink located inside `…/Cellar/…` whose target is outside any Homebrew location | **false** (judged by the target) |
| `/opt/homebrew`, `/opt/homebrew/`, `/usr/local/Homebrew` (the roots themselves) | false |
| `/opt/homebrew-other/bin/x`, `/opt/Homebrew/bin/x`, `/usr/local/homebrew/bin/x`, `/opt/homebrew/../other/x` | false |
| `Cellar/x/bin/x` (relative, starts with it), `/usr/local/Cellar` (last element), `/usr/local/cellar/x`, `/usr/local/MyCellar/x` | false |
| `/usr/local/bin/gga`, `/home/me/.local/bin/engram`, plain existing file elsewhere | false |

Reads filesystem metadata only; never runs anything.

`HomebrewManagedWarning(tools...)` — with `N` = the tool names joined by one
space, returns the single line

``N is managed by Homebrew; lsh will not install over it or run brew. To move to the managed install, run `brew uninstall N` yourself, then rerun `lsh install`.``

(the inner backticks are literal ASCII backticks). With no tools, `N` is
empty and the text is produced anyway: it then starts with a space and
contains `brew uninstall ` directly followed by the closing backtick.

### 3.10 Process `PATH`

These functions change only the `PATH` environment variable of the current
process. Nothing persistent (shell profiles, launchd) is ever touched, and
`UserPathAddition.PersistentAdded` is always false in results. They are not
synchronised; callers use them from one goroutine.

**Entry matching.** A `PATH` entry matches a directory when their lexically
cleaned forms are equal ignoring letter case (so a trailing slash or `//`
does not matter, and `/A/Bin` matches `/a/bin`). For removal only, both sides
additionally have surrounding whitespace and surrounding double quotes
stripped before cleaning.

`AddToUserPathWithResult(dir)`:

- some entry matches → `PATH` unchanged; result `{ProcessAdded: false}`, `nil`;
- otherwise `dir` is put **first**: new `PATH` = `dir`, list separator (`:`),
  old value; when the old value is empty or unset, new `PATH` = `dir` alone.
  `dir` is written verbatim (not cleaned). Result `{ProcessAdded: true}`.
- If the environment rejects the value (observed: a NUL byte in `dir` gives
  `setenv: invalid argument`) the error is returned and `PATH` is unchanged.
  Observed but not pinned: the result still says `ProcessAdded: true` in that
  case.

`AddToUserPath(dir)`: same effect, returns only the error.

`RemoveFromUserPath(dir)`: removes the **first** matching entry and rewrites
`PATH` with the remaining entries in their original order and spelling,
joined by the list separator; later duplicates stay. No match → `PATH`
untouched (an unset `PATH` stays unset). Removing the only entry leaves
`PATH` set to the empty string. Returns the environment's error, if any.

`RollbackUserPathAddition(dir, addition)`: if `addition.ProcessAdded` is
true, behaves as `RemoveFromUserPath(dir)`; otherwise does nothing and
returns `nil` (`PersistentAdded` is never acted on).

| `PATH` before | Call | `PATH` after | `ProcessAdded` |
|---|---|---|---|
| `/a:/b` | add `/new/bin` | `/new/bin:/a:/b` | true |
| empty | add `/new/bin` | `/new/bin` | true |
| `/a:/new/bin:/b` | add `/new/bin` | unchanged | false |
| `/a:/NEW/Bin` | add `/new/bin` | unchanged | false |
| `/new/bin/:/a` | add `/new/bin` | unchanged | false |
| `/new/bin:/a` | add `/new/bin/` | unchanged | false |
| `/a` | add `/new//bin/` | `/new//bin/:/a` | true |
| `/new/bin/sub` | add `/new/bin` | `/new/bin:/new/bin/sub` | true |
| `/a:/b` | remove `/c` | unchanged | |
| `/a` | remove `/a` | empty | |
| `/a:/b:/a` | remove `/a` | `/b:/a` | |
| `/x:/A/Bin` | remove `/a/bin` | `/x` | |
| `/x:/a/` | remove `/a` | `/x` | |
| `/x: "/a" :/y` | remove `/a` | `/x:/y` | |
| `/x:/a` | remove ` "/a" ` | `/x` | |

Probed corner cases, **not pinned** (callers never do this; a rewrite may
reject them instead): the empty string and `.` are the same directory for
matching, and so is an empty `PATH` entry — adding `""` to `/a` gives `:/a`;
adding `.` to `/a::/b` changes nothing; removing `""` from `/a::/b` gives
`/a:/b`. A `dir` containing the list separator is prepended as given and so
becomes several entries.

### 3.11 `EnsureCommandDir(cmd)`

Guarantees a child process does not inherit a deleted working directory.

- `cmd == nil` → no-op (no panic).
- `cmd.Dir` already non-empty → untouched, whatever the state of the working
  directory.
- Otherwise obtain the current working directory through `getwd`. If that
  succeeds and names an existing directory → `cmd.Dir` stays empty (the child
  inherits it; relative paths keep working).
- Otherwise set `cmd.Dir` to the first of these that is an existing
  directory: the user's home directory (`os.UserHomeDir`, i.e. `$HOME`), then
  the system temporary directory (`os.TempDir`, i.e. `$TMPDIR` or `/tmp`).
  If neither exists, `cmd.Dir` stays empty.

Only `Dir` is ever modified. "Existing directory" follows symlinks; an empty
path never qualifies.

| Working directory | `$HOME` | `$TMPDIR` | `cmd.Dir` after (was empty) |
|---|---|---|---|
| healthy | anything | anything | empty |
| deleted, or `getwd` fails | existing directory | anything | `$HOME` |
| deleted | a file, missing, or empty | existing directory | the temporary directory |
| deleted | missing | missing | empty |

### 3.12 `Detect(ctx)` and its internal seams

`Detect` gathers everything:

1. Resolve the home directory (`os.UserHomeDir`). On failure return the zero
   `DetectionResult` and that error unchanged (observed with `HOME` empty:
   `$HOME is not defined`). Nothing else runs.
2. `Tools` = `DetectTools` for exactly `git`, `curl`, `node`, `go`.
3. `Configs` = `ScanConfigs(home)`.
4. `System` = from `runtime.GOOS`, `runtime.GOARCH` and `$SHELL` via
   `detectFromInputs`.
5. Unless `LSH_ENGRAM_BIN` is non-empty: `System.Profile.NpmWritable` =
   result of running `npm config get prefix` through `runProbe` — true when
   the command succeeds and its trimmed standard output **starts with** the
   home directory string; false on any failure (including npm missing). Note
   that `System.Profile` is a copy inside `System`; the flag is set on that
   copy.
6. `Dependencies` = `DetectDependencies(ctx, System.Profile)`.
7. Return the result and `nil`.

With `LSH_ENGRAM_BIN` set, no command at all is started (lookups on `PATH`
still happen), `NpmWritable` is false and `Dependencies` is
`{AllPresent: true}`.

Commands a default run passes to `runProbe` (order not guaranteed):
`git --version`, `curl --version`, `node --version`, `npm --version`,
`go version`, `npm config get prefix`. A test identifies them by the base
name of `cmd.Args[0]` plus the remaining arguments joined by spaces.

`detectFromInputs(goos, arch, shell, tools, configs)`: builds the result
from already-gathered inputs. `System.OS = goos`, `System.Arch = arch`,
`System.Shell = shell`, or the word `unknown` when `shell` is empty;
`System.Profile = resolvePlatformProfile(goos, tools)`;
`System.Supported = System.Profile.Supported`; `Tools` and `Configs` are the
arguments as given (nil stays nil); `Dependencies` is left zero.

`resolvePlatformProfile(goos, tools)`: `{OS: goos, GoAvailable, Supported}`
with `Supported` true only for `darwin`, and `GoAvailable` true only when
`tools` has a `go` entry with `Installed` true. `NpmWritable` is always
false here. Other tools (including a `brew` entry) have no influence. A nil
map is fine.

| `goos` | `tools` | Profile |
|---|---|---|
| `darwin` | `go` installed | `{darwin, NpmWritable false, GoAvailable true, Supported true}` |
| `darwin` | `go` present but not installed / no `go` key / nil | `GoAvailable` false, `Supported` true |
| `linux`, `windows`, `freebsd` | anything | `Supported` false |

`defineDependencies(profile)`: the five-entry list of 3.4 with `Installed`
false and `Version` empty.

`detectSingleDep(ctx, dep)`: steps 1–5 of 3.4 for an arbitrary entry. An
empty `DetectCmd` returns the entry unchanged. The first word may be an
absolute path (a test passes the test binary itself with one argument and
expects version `1.2.3` from the output `v1.2.3`, **while the process's
working directory is deleted** — the command must therefore be prepared with
3.11 before it runs). With `DetectCmd = ["echo", "v1.0.0"]`: installed,
version `1.0.0`; with `MinVersion = "99.0.0"` in addition: not installed,
version still `1.0.0`. Unknown binary: not installed.

`addToProcessPath(dir)`: the "add" half of 3.10 without the result value.

### 3.13 Environment, filesystem, process and concurrency summary

| Function | Reads | Writes / starts |
|---|---|---|
| `Detect` | `HOME`, `SHELL`, `PATH`, `LSH_ENGRAM_BIN`, `~/.claude` metadata, cwd | starts up to six short commands |
| `DetectDependencies` | `PATH`, `LSH_ENGRAM_BIN`, cwd | starts up to five commands |
| `DetectTools` | `PATH` | — |
| `ScanConfigs` | metadata of one path | — |
| `IsHomebrewManagedPath` | symlink resolution of one path | — |
| PATH functions | `PATH` | `PATH` of this process |
| `EnsureCommandDir` | cwd, `HOME`, `TMPDIR`, directory metadata | `cmd.Dir` |
| everything else | — | — |

Only `DetectDependencies` (and therefore `Detect`) uses goroutines. Nothing
in the package keeps state between calls apart from the two replaceable
variables of 2.1.

## 4. Data formats

No files are read or written. Observable text formats:

**`RenderDependencyReport`** for git 2.43.0, curl found without version,
node too old, go 1.22.5, plus one optional tool missing:

```text
Dependencies:
  git: v 2.43.0
  curl: v found
  node: x NOT FOUND (required)
  go: v 1.22.5 (optional)
  other: x NOT FOUND (optional)
Missing required: node
Missing optional: other
```

(no newline after the last line).

**`FormatMissingDepsMessage`** with `MissingRequired = [node, npm]`:

```text
Missing 2 required dependency(ies): node, npm

Install hints:
  node: install node from https://nodejs.org/ or with nvm
  npm: npm is included with node — install node first
```

(newline after the last line). With nothing listed and `AllPresent` false:
`Missing 0 required dependency(ies): none\n\nInstall hints:\n`.

**`HomebrewManagedWarning("engram", "gga")`** (one line):

```text
engram gga is managed by Homebrew; lsh will not install over it or run brew. To move to the managed install, run `brew uninstall engram gga` yourself, then rerun `lsh install`.
```

**Guard error**: `unsupported operating system: only macOS is supported (detected linux)`.

**`PATH`**: colon-separated list, new directory first: `/new/bin:/usr/bin:/bin`.

## 5. Test inventory

Existing files (all `package system`):

- `config_scan_test.go` — `TestScanConfigs_ReturnsAllKnownAgentsWithExistsFlag`,
  `…_AgentFieldMatchesModelAgentID`, `…_PathFieldIsNonEmpty`,
  `…_ExistsFalseWhenDirAbsent`, `…_IsDirectorySetForExistingDirs`: one
  `claude-code` entry, flags for present/absent directory. Helper `agentNames`.
- `cwd_test.go` — `TestEnsureCommandDir` (healthy cwd kept, explicit `Dir`
  kept, home fallback with a really deleted cwd, nil command),
  `TestEnsureCommandDirHandlesUnavailableWorkingDirectory` (replaces `getwd`
  with a failing function), `TestDetectSingleDepSurvivesDeletedWorkingDirectory`
  (re-executes the test binary as a child via `TestHelperProcessGetwd`,
  armed by the environment variable `LSH_WANT_GETWD_HELPER=1`). Helpers
  `helperGetwdArgv`, `chdirIntoDeletedDir`.
- `deps_test.go` — `TestParseVersionNode`, `TestVersionAtLeast`,
  `TestParseVersionParts` (tables of 3.5/3.6), `TestDefineDependenciesDarwin`,
  `TestDefineDependenciesNodeMinVersion`, `TestDetectDepsWithMockDeps` and
  `TestDependencyReportMissingRequired` (these two re-implement the summary
  rule inside the test and exercise no package code),
  `TestRenderDependencyReportAllPresent`/`…Missing` (substrings),
  `TestDetectSingleDepWithEchoTrue`, `…NonExistentBinary`, `…MinVersionFail`,
  `…EmptyDetectCmd`. Helpers `containsAll`, `contains`, `searchString`.
- `detect_test.go` — `TestDetectFromInputsMarksSupportedMacOS`,
  `TestResolvePlatformProfileRejectsNonDarwin`,
  `TestGoAvailableInPlatformProfile`, `TestDetectFromInputsShellDefaultsToUnknown`.
  Helper `toolsOnPath`.
- `guard_test.go` — `TestIsSupportedOSAcceptsOnlyDarwin`,
  `TestEnsureSupportedOSAllowsMacOS`, `TestEnsureSupportedOSRejectsNonMacOS`
  (exact message, `errors.Is`), `TestDarwinPlatformProfileUnchanged`.
- `install_deps_test.go` — `TestInstallHintForDepDarwin` (all six rows),
  `TestFormatMissingDepsMessageAllPresent`, `…WithMissing` (substrings).
- `nonbrew_test.go` — `TestDarwinProfileIgnoresHomebrew`,
  `TestDarwinDependencyHintsNeverMentionBrew`, `TestIsHomebrewManagedPath`
  (eight paths, one real symlink into a Cellar tree),
  `TestHomebrewManagedWarningNamesTools` (substrings).
- `path_test.go` — `TestAddToUserPathAlreadyPresent`,
  `TestAddToProcessPathAddsToProcessEnv`,
  `TestAddToUserPathUsesProcessPathInGoTests` (new directory is first),
  `TestRemoveFromUserPathRemovesOneProcessEntryWithoutRegistryMutation`.
- `probe_skip_test.go` — `TestDetectProbesToolsByDefault` (six commands seen
  by a replaced `runProbe`), `TestDetectRunsNoToolWithCallerSuppliedEngram`.
  Helper `recordProbes`.

Added with this specification — `system_contract_test.go`
(`package system_test`; helpers `contractStandIn`, `contractToolchain`,
`contractHealthyScripts`, `contractDeleteWorkingDir`). It drives the public
API with shell-script stand-ins on a private `PATH`:

| Test | Pins |
|---|---|
| `TestContractEngramBinEnvName` | constant value |
| `TestContractScanConfigs` | exact entries: absent, file, symlink to dir, dangling link, empty home, cleaned path, fresh slice |
| `TestContractDetectTools` | found path, absent, non-executable, duplicates, nil/empty input, context ignored |
| `TestContractDetectDependenciesHealthyToolchain` | the whole five-entry report (names, order, flags, commands with exact arguments, hints, versions), nil missing lists |
| `TestContractDetectDependenciesNothingOnPath` | missing lists and order |
| `TestContractDetectDependenciesVersionParsing` | 18 output shapes through the public API (minimum version, failing command, stderr, go rule, multi-line, four components) |
| `TestContractDetectDependenciesCancelledContext` | installed without versions |
| `TestContractDetectDependenciesSkippedWithCallerEngram` | exact empty report |
| `TestContractDetect` | full result with a healthy toolchain; empty toolchain and `unknown` shell; six npm-prefix cases; missing home → error and zero result |
| `TestContractOSGuards` | sentinel text, case/whitespace variants, `Supported` flag ignored |
| `TestContractHomebrewManagedWarningExactText` | whole string for one, two and zero tools |
| `TestContractIsHomebrewManagedPathEdges` | 18 edge paths of 3.9 |
| `TestContractInstallHintIgnoresProfile` | profile independence, unknown names |
| `TestContractFormatMissingDepsMessageExactText` | whole text, four shapes |
| `TestContractRenderDependencyReportExactText` | whole text, every row shape |
| `TestContractAddToUserPath` | 3.10 add rows, both entry points, result struct |
| `TestContractAddToUserPathReportsEnvironmentFailure` | error returned, `PATH` unchanged |
| `TestContractRemoveFromUserPath` | 3.10 remove rows |
| `TestContractRollbackUserPathAddition` | undo own addition, keep pre-existing entry, persistent flag inert |
| `TestContractEnsureCommandDirFallbackOrder` | temp fallback, nothing available, healthy cwd with broken home, only `Dir` changes |

### File-placement constraints

`.deadcode-baseline.txt` lists three functions of this package as known
unreachable, each as `file<TAB>name`:

```text
internal/system/path.go	RemoveFromUserPath
internal/system/path.go	RollbackUserPathAddition
internal/system/path.go	removeFromProcessPath
```

`scripts/deadcode-ratchet.sh` fails when an unreachable function appears
that is not in that list, and only prints a note when a listed one
disappears. Consequences for the rewrite:

- `RemoveFromUserPath` and `RollbackUserPathAddition` must be declared in a
  file named `internal/system/path.go`;
- any unexported function reachable only from those two must either be named
  `removeFromProcessPath` and live in `path.go`, or not exist (inline the
  logic, or share a helper that the reachable "add" path also uses);
- every other function, exported or not, must be reachable from `./cmd/lsh`
  — in particular the test-facing functions of 2.1 must be used by the
  production paths, and no helper may exist only for tests.

No test or script opens a source file of this package by name. Two comments
in `internal/update` mention `internal/system/deps.go` as the home of the
version parsing; keeping that file name is courteous, not required.

### Untestable today

1. `Detect` and `EnsureCurrentOSSupported` on a non-macOS host: both read
   the build-time OS directly. The non-darwin logic is covered only through
   the internal seams `detectFromInputs`/`resolvePlatformProfile` and through
   `EnsureSupportedOS`.
2. That dependency probes actually run concurrently (only order
   preservation and tolerance of concurrent `runProbe` calls are observable).
3. The three-integer conversion quirks of 3.6 for inputs with more than two
   dots or a suffix: unreachable through the public API and not covered by
   the existing internal test; left unpinned on purpose.
4. Failure of the environment write during **removal** (no input makes the
   rewritten `PATH` invalid without the original already being so).
5. Whether the npm prefix probe honours the context or the deleted-cwd
   protection (today it does neither); not pinned, see section 6.

## 6. Improvement notes

- **npm prefix check is a string prefix test.** With a home of `/Users/al`,
  an npm prefix of `/Users/alice/.npm` counts as "under home". Goal: compare
  on path-element boundaries (prefix equal to home, or below it). All six
  pinned cases keep their results under the stricter rule.
- **npm prefix probe ignores the caller's context and the deleted-cwd
  protection**, unlike the version probes. Goal: one way of preparing and
  running a probe (context, safe working directory, `runProbe`) used by all
  six commands.
- **`ProcessAdded` is reported before the write happens**, so a failed write
  returns `true` together with an error, and presence is evaluated twice per
  call (once for the flag, once for the write). Goal: decide once, report
  what actually happened.
- **`PATH` matching is case-insensitive and purely lexical.** On a
  case-sensitive volume two distinct directories can be conflated, and a
  symlinked spelling of the same directory is not recognised. Keep the pinned
  rows; do not extend the looseness.
- **Removal tolerates quotes and padding but addition does not**, so the two
  directions disagree on what "present" means for a quoted entry. Either
  unify on the removal rule or document the asymmetry; the pinned rows cover
  only unquoted additions.
- **Empty directory argument** behaves as `.` (see 3.10). Goal: treat an
  empty or whitespace-only argument as a no-op or an error rather than
  writing an empty `PATH` entry (which shells read as the current directory —
  a safety hazard).
- **Homebrew detection through a symlink is all-or-nothing**: a link inside
  a Cellar that points elsewhere is reported unmanaged, and Homebrew
  installations under a non-default prefix are recognised only through the
  `Cellar` element. Preserve the table of 3.9.
- **`EnsureSupportedPlatform` ignores `Supported`** and `SystemInfo.Supported`
  duplicates `Profile.Supported`; `PlatformProfile.NpmWritable` has a single
  writer and `UserPathAddition.PersistentAdded` has none. Keep the fields
  (they are exported and used in literals) but derive each from one place.
- **Version handling**: compile the patterns once (as today), avoid
  converting command output to a string more than once, and compare versions
  without re-splitting strings that were just produced by the extractor.
  `internal/update` carries a near-copy of the comparison; do not merge them
  as part of this rewrite (different package, outside the edit surface).
- **Report text** is built by repeated concatenation and formatting; a single
  builder with direct writes is enough. Output must stay byte-identical to
  section 4.
- **Goroutines for five sub-10 ms lookups** are justified only by the
  version commands (node/npm start slowly). Keep the fan-out bounded to the
  list, write results by index (no shared append), and keep the summary pass
  sequential so ordering is deterministic.
- **Two tests in `deps_test.go` test their own loop** rather than the
  package; the contract tests now cover the real summary rule. They must keep
  compiling but give no protection.
- **Known-agent list duplicated from the adapter registry** (`claude-code`,
  `.claude`) because of the import direction. Keep it a single declaration in
  this package; adding agents is out of scope.
- **`DetectTools` takes a context it does not use** and
  `InstallHintForDep` takes a profile it does not use; both parameters are
  part of the signature and must stay.

## Spec gaps found during implementation

No test or importer needed anything the specification does not state. The
points below are places where section 3 describes the old observable behavior
and the rewrite follows the section 6 goal instead; none is pinned by a
contract test, and each is covered by `internal/system/rewrite_test.go`.

- **3.12 step 5, npm prefix.** `NpmWritable` is true when the trimmed prefix
  equals the home directory or lies below it on a path-element boundary
  (`/Users/alice/.npm` is not under `/Users/al`); a relative or empty prefix
  is false. The probe now uses the caller's context and the 3.11 working
  directory protection, and when `npm` is not on `PATH` nothing is handed to
  `runProbe` (the specification did not say whether a replaced `runProbe`
  sees that command).
- **3.10, entry matching.** Addition and removal share one rule: surrounding
  whitespace and double quotes are stripped on both sides before cleaning, so
  a quoted `PATH` entry counts as present for addition too. An empty `PATH`
  entry names no directory and no longer matches `.`.
- **3.10, empty argument.** `AddToUserPath`/`AddToUserPathWithResult` return
  an error (`cannot add an empty directory to PATH`) for an empty,
  whitespace-only or quotes-only directory and leave `PATH` unchanged;
  `RemoveFromUserPath` is a no-op returning `nil` for the same input.
- **3.10, failed write.** `AddToUserPathWithResult` reports
  `ProcessAdded: false` together with the error when the environment rejects
  the value.
- **2.1, call direction.** `addToProcessPath` delegates to
  `AddToUserPathWithResult` (and `AddToUserPath` calls `addToProcessPath`),
  so presence is decided once and all three stay reachable for the dead-code
  ratchet.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/system/config_scan_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/cwd_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/deps_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/detect_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/guard_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/install_deps_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/nonbrew_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/path_test.go` | deleted; covered by `internal/system/system_contract_test.go` |
| `internal/system/probe_skip_test.go` | deleted; covered by `internal/system/system_contract_test.go` |

It also names 33 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAddToProcessPathAddsToProcessEnv`, `TestAddToUserPathAlreadyPresent`, `TestAddToUserPathUsesProcessPathInGoTests`, `TestDarwinDependencyHintsNeverMentionBrew`, `TestDarwinPlatformProfileUnchanged`, `TestDarwinProfileIgnoresHomebrew`, `TestDefineDependenciesDarwin`, `TestDefineDependenciesNodeMinVersion`, `TestDependencyReportMissingRequired`, `TestDetectDepsWithMockDeps`, `TestDetectFromInputsMarksSupportedMacOS`, `TestDetectFromInputsShellDefaultsToUnknown`, `TestDetectProbesToolsByDefault`, `TestDetectRunsNoToolWithCallerSuppliedEngram`, `TestDetectSingleDepSurvivesDeletedWorkingDirectory`, `TestDetectSingleDepWithEchoTrue`, `TestEnsureCommandDir`, `TestEnsureCommandDirHandlesUnavailableWorkingDirectory`, `TestEnsureSupportedOSAllowsMacOS`, `TestEnsureSupportedOSRejectsNonMacOS`, `TestFormatMissingDepsMessageAllPresent`, `TestGoAvailableInPlatformProfile`, `TestHomebrewManagedWarningNamesTools`, `TestInstallHintForDepDarwin`, `TestIsHomebrewManagedPath`, `TestIsSupportedOSAcceptsOnlyDarwin`, `TestParseVersionNode`, `TestParseVersionParts`, `TestRemoveFromUserPathRemovesOneProcessEntryWithoutRegistryMutation`, `TestRenderDependencyReportAllPresent`, `TestResolvePlatformProfileRejectsNonDarwin`, `TestScanConfigs_ReturnsAllKnownAgentsWithExistsFlag`, `TestVersionAtLeast`.
