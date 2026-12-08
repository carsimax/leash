# Package `internal/update` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/update`

Source files today: `check.go`, `cooldown.go`, `detect.go`, `github.go`,
`instructions.go`, `registry.go`, `render.go`, `types.go`. Package name
`update`. The subpackage `internal/update/upgrade` has its own specification
(`docs/specs/go/update-upgrade.md`).

## 1. Purpose

Read-only update check for the external tools lsh manages. Today that is one
tool, `engram`. For each tool the package:

1. finds the installed version by running the tool's version command;
2. asks the GitHub REST API for the latest release;
3. compares the two and reports a status with a hint on how to update.

It also offers a time-based gate so the check runs at most once per TTL
across launches, and plain-text rendering of the results.

`lsh` itself is **never** checked: this fork is built from source and updated
by hand with the command in `LshManualUpdateHint`.

The package installs nothing and changes no file except
`last_update_check` in `state.json` (3.6).

Dependencies:

| Package | Used for |
|---|---|
| `internal/system` | `PlatformProfile`, `IsHomebrewManagedPath`, `HomebrewManagedWarning` |
| `internal/state` | `Read`, `WriteReconciled`, `InstallState.LastUpdateCheck` |
| `internal/statecoord` | `WithLock` |

External effects: HTTPS GET requests to `api.github.com`; running the tool's
detect command; optionally running `gh auth token`.

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/app.go` | `CheckAll`, `CheckFiltered` (both stored in package variables), `CheckFailures`, `HasCheckFailures`, `RenderCLI`, `UpdateResult` |
| `internal/tui/model.go` | `CheckAll`, `CheckAllWithCooldownReport`, `CheckReport` fields `Results`/`State`, `CheckState`, `CheckCompleted`, `CheckSkipped`, `CheckUnsuccessful`, `CheckFailed`, `HasUpdates`, `UpdateAvailable`, `UpdateCheckTTL`, `UpdateResult`, `UpdateSummaryLine` |
| `internal/tui/screens/*.go` | `UpdateResult`, `HasUpdates`, `UpdateAvailable`, `UpToDate`, `DevBuild`, `NotInstalled` |
| `internal/update/upgrade` | `UpdateResult`, `ToolInfo`, `InstallMethod`, `InstallBinary`, `UpdateAvailable`, `DevBuild`, `VersionUnknown`, `LshManualUpdateHint`; tests also `Tools`, `UpdateStatus`, `UpToDate`, `NotInstalled`, `CheckFailed` |
| tests in `internal/app`, `internal/tui` | keyed literals of `UpdateResult` and `ToolInfo`, all status constants, `InstallBinary`, `UpdateStatus` |

`internal/app` and `internal/tui` keep `CheckAll` / `CheckFiltered` in
variables of the matching function types and replace them in tests, and
`internal/tui` passes `CheckAll` (or a stub) as the last argument of
`CheckAllWithCooldownReport`. Signatures must not change.

## 2. Exported API

```go
type UpdateStatus string
const (
	UpToDate        UpdateStatus = "up-to-date"
	UpdateAvailable UpdateStatus = "update-available"
	NotInstalled    UpdateStatus = "not-installed"
	VersionUnknown  UpdateStatus = "version-unknown"
	CheckFailed     UpdateStatus = "check-failed"
	DevBuild        UpdateStatus = "dev-build"
)

type InstallMethod string
const InstallBinary InstallMethod = "binary"

type ToolInfo struct {
	Name              string
	Owner             string
	Repo              string
	DetectCmd         []string
	VersionPrefix     string
	ReleaseTagPattern string
	InstallMethod     InstallMethod
	FallbackPaths     func(homeDir string) []string
}

type UpdateResult struct {
	Tool             ToolInfo
	InstalledVersion string
	LatestVersion    string
	Status           UpdateStatus
	ReleaseURL       string
	UpdateHint       string
	Err              error
}

var Tools []ToolInfo // section 3.1

const LshManualUpdateHint = "git pull && go install ./cmd/lsh"

func CheckAll(ctx context.Context, currentVersion string, profile system.PlatformProfile) []UpdateResult
func CheckFiltered(ctx context.Context, currentVersion string, profile system.PlatformProfile, toolNames []string) []UpdateResult

const UpdateCheckTTL = 6 * time.Hour

type CheckState int
const (
	CheckCompleted    CheckState = iota // 0
	CheckSkipped                        // 1
	CheckUnsuccessful                   // 2
)
type CheckReport struct {
	Results []UpdateResult
	State   CheckState
}
func CheckAllWithCooldownReport(ctx context.Context, currentVersion string, profile system.PlatformProfile,
	homeDir string, ttl time.Duration, nowFn func() time.Time, checkFn checkAllFn) CheckReport

func RenderCLI(results []UpdateResult) string
func UpdateSummaryLine(results []UpdateResult) string
func HasUpdates(results []UpdateResult) bool
func CheckFailures(results []UpdateResult) []string
func HasCheckFailures(results []UpdateResult) bool
```

`checkAllFn` is an **unexported** named type
`func(ctx context.Context, currentVersion string, profile system.PlatformProfile) []UpdateResult`;
callers pass `CheckAll` or a function literal. `ToolInfo` holds a function
field, so `ToolInfo` and `UpdateResult` are not comparable.

Error message strings (`UpdateResult.Err`; all `fmt.Errorf`, no sentinels).
`<o>/<r>` is owner and repository:

| Message | When |
|---|---|
| `build github request: <cause>` | the request could not be built |
| `github API request failed: <cause>` | transport error (wraps the cause) |
| `github API rate limit exceeded (HTTP 403)` | status 403 |
| `no releases found for <o>/<r> (HTTP 404)` | status 404 |
| `github API returned HTTP <code> for <o>/<r>` | any other status than 200 |
| `decode github release: <cause>` | latest-release body is not a JSON object |
| `read github releases: <cause>` | release-list body could not be read |
| `decode github releases: <cause>` | release-list body is neither a JSON array nor a JSON object |
| `compile release tag pattern for <o>/<r>: <cause>` | `ReleaseTagPattern` is not a valid regular expression |
| `github releases pagination loop detected for <o>/<r>` | a next-page link points at a page already fetched |
| `no release matching "<pattern>" found for <o>/<r>` | pages exhausted; the pattern is quoted with `%q` |

### Unexported identifiers the package's own tests use (must exist, same shape)

Package variables that tests reassign and restore:

| Variable | Type and default | Contract |
|---|---|---|
| `httpClient` | `*http.Client`, default a client with a 5-second timeout | Every GitHub request goes through `httpClient.Do`. Tests replace the pointer or its `Transport`. |
| `execCommand` | `func(name string, arg ...string) *exec.Cmd`, default `exec.Command` | Builds the detect command. |
| `lookPath` | `func(file string) (string, error)`, default `exec.LookPath` | Every PATH lookup of a tool (detection, status, Homebrew hint). |
| `userHomeDir` | `func() (string, error)`, default `os.UserHomeDir` | Home passed to `FallbackPaths`. |
| `osStat` | `func(name string) (os.FileInfo, error)`, default `os.Stat` | Existence check of a fallback path. |
| `ghLookPath` | `func(file string) (string, error)`, default `exec.LookPath` | Lookup of the `gh` binary for the token (3.3). |

Functions and types tests call directly:

| Identifier | Signature | Contract |
|---|---|---|
| `githubRelease` | struct with fields `TagName string` (`json:"tag_name"`), `HTMLURL string` (`json:"html_url"`), `Draft bool` (`json:"draft"`), `Prerelease bool` (`json:"prerelease"`) | Tests build and encode it. |
| `resolveGitHubToken` | `func() string` | 3.3 |
| `fetchLatestRelease` | `func(ctx context.Context, owner, repo string) (githubRelease, error)` | 3.4, latest endpoint |
| `fetchLatestReleaseMatchingPattern` | `func(ctx context.Context, owner, repo, tagPattern string) (githubRelease, error)` | 3.4, list endpoint |
| `nextGitHubPage` | `func(linkHeader string) string` | 3.4, Link header |
| `detectInstalledVersion` | `func(ctx context.Context, tool ToolInfo, currentBuildVersion string) string` | 3.2 |
| `parseVersionFromOutput` | `func(output string) string` | 3.2 |
| `checkSingleTool` | `func(ctx context.Context, tool ToolInfo, currentBuildVersion string, profile system.PlatformProfile) UpdateResult` | 3.5 for one tool |
| `updateHint` | `func(tool ToolInfo, profile system.PlatformProfile) string` | 3.5 |
| `engramHint` | `func(profile system.PlatformProfile) string` | 3.5 |
| `normalizeVersion` | `func(raw string) string` | 3.5 |
| `isSemver` | `func(v string) bool` | 3.5 |
| `compareVersions` | `func(local, remote string) UpdateStatus` | 3.5 |
| `parseVersionParts` | `func(version string) [3]int` | 3.5 |
| `checkAllWithCooldownReport` | same parameters as the exported function plus a last parameter `persistTimestamp func(string, time.Time) error` | The exported function calls it with `persistLastUpdateCheck`. |
| `persistLastUpdateCheck` | `func(homeDir string, timestamp time.Time) error` | 3.6 step 4, with `state.WriteReconciled` as the writer |
| `persistLastUpdateCheckWithWriter` | `func(homeDir string, timestamp time.Time, write func(string, state.InstallState) error) error` | Same, with the state writer injected. |
| `checkSucceeded` | `func(results []UpdateResult) bool` | True unless some result is `CheckFailed` (true for an empty list). |

A variable `osGetenv` (`os.Getenv`) exists next to the others and is used by
nothing; it need not survive.

### Names declared by test files (do not reuse in non-test code)

All test files are in package `update`: `awaitSignal`, `buildCandidateBinary`,
`repositoryRoot`, `unsetUpdateChannelEnv`, `simulateStrayForeignRequest`,
`testTransport`, `assertResult`, `contains`, `mockCmd`, `manualFooter`,
`wantLshManualHint`, `recordingTransport`, `readRepositoryFile`, and in
`update_contract_test.go` everything prefixed `contract`/`newContract` plus
`TestContractUpdateHelper`.

`cooldown_concurrency_test.go` builds the real `lsh` binary from the
repository and runs it against a temporary home, so the cooldown write must
keep cooperating with the state lock used by the CLI.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 Registry

`Tools` has exactly one entry:

| Field | Value |
|---|---|
| `Name` | `engram` |
| `Owner` / `Repo` | `Gentleman-Programming` / `engram` |
| `DetectCmd` | `engram version` (`["engram", "version"]`) |
| `VersionPrefix` | `v` (informational; nothing reads it) |
| `ReleaseTagPattern` | `^v[0-9]+\.[0-9]+\.[0-9]+$` |
| `InstallMethod` | `InstallBinary` |
| `FallbackPaths(home)` | nil when `home` is empty, otherwise `[<home>/.local/bin/engram]` |

### 3.2 Installed version

For a tool and the caller's build version:

1. `DetectCmd == nil` → the build version, unchanged (no command runs).
   No registered tool uses this; it is the shape for a built-in tool.
2. An empty, non-nil `DetectCmd` → `""`.
3. Look the first element up with `lookPath`. If that fails, try each of
   `FallbackPaths(userHomeDir())` in order and take the first for which
   `osStat` succeeds; with none, → `""`. A fallback hit is run by its full
   path.
4. Run `execCommand(<binary>, <remaining elements>...)` capturing standard
   output only, under a 10-second timeout derived from `ctx`. If the context
   is already done, do not start it. On timeout or cancellation the process
   is killed. A start error, a non-zero exit or a kill → `""`.
5. Parse the trimmed output:
   - empty → `""`;
   - the word `dev` present as a whole whitespace-delimited word, in any
     letter case (`engram dev`, `version: DEV`, `1.2.3 dev`) → `dev`. This
     wins over any number in the output. `devel` and `developer` do not count;
   - otherwise the first substring of the form `N.N` or `N.N.N`
     (`\d+\.\d+(?:\.\d+)?`) → that substring (`engram 1.2.3 (go 1.22.0)` →
     `1.2.3`; `1.2.3-rc1` → `1.2.3`);
   - otherwise `""`.

### 3.3 GitHub token

First non-empty of, each trimmed:

1. `$GITHUB_TOKEN`;
2. `$GH_TOKEN`;
3. when `ghLookPath("gh")` succeeds: the standard output of
   `<that path> auth token`, if the command exits zero.

Otherwise no token. The token is resolved again for every request.

### 3.4 Latest release

Every request is a `GET` with headers `Accept: application/vnd.github+json`,
`User-Agent: lsh-update-check` and, when a token is available,
`Authorization: Bearer <token>`. It carries the caller's context. Status
handling is the table in section 2; only 200 is success (204 or 3xx are
errors).

**Tool with a non-blank `ReleaseTagPattern`** (engram):

1. Compile the pattern.
2. Fetch `https://api.github.com/repos/<o>/<r>/releases?per_page=100`.
3. The body is a JSON array of releases; a single JSON object is accepted as
   a one-element list.
4. Walk the releases **in the order listed**. Skip drafts and prereleases.
   The first whose `tag_name`, trimmed, matches the pattern is the answer.
   No version comparison is made between releases.
5. No match on this page → follow the `Link` response header to the next
   page and repeat; a URL fetched before → the pagination-loop error; no
   next page → the no-match error.

Link header parsing: split on commas; in each part the target is the text
before the first `;` with spaces and angle brackets stripped, and the part
qualifies when one of its later `;`-separated parameters is, after trimming,
exactly `rel="next"` (so `rel=next` and `rel="next prev"` do not qualify).
The target must parse as a URL with a scheme and a host; otherwise that part
is skipped. The first qualifying part wins; none → no next page.

**Tool without a pattern** (blank after trimming):
`https://api.github.com/repos/<o>/<r>/releases/latest`, decoded as one
release object. Draft and prerelease flags are not looked at.

### 3.5 `CheckAll` and `CheckFiltered`

`CheckAll(ctx, v, p)` is `CheckFiltered(ctx, v, p, nil)`.

`CheckFiltered`: with no names, the targets are all of `Tools`; otherwise the
tools of `Tools`, in registry order, whose `Name` is in the list (exact,
case-sensitive; unknown names and duplicates are ignored). The result is a
non-nil slice with one entry per target, in target order. All tools are
checked concurrently, and within one tool the local detection and the remote
fetch run concurrently. A name list matching nothing returns an empty slice
without any request.

Per tool:

1. `Tool` = the registry entry; `InstalledVersion` = 3.2; `UpdateHint` =
   the hint below. These are set whatever happens next.
2. Fetch fails → `Status = CheckFailed`, `Err` = the error, `LatestVersion`
   and `ReleaseURL` empty.
3. `LatestVersion` = the tag normalized; `ReleaseURL` = the release's
   `html_url`.
4. Installed version empty:
   - `DetectCmd == nil` → `VersionUnknown`;
   - `lookPath(DetectCmd[0])` fails → `NotInstalled` (even when a fallback
     path exists on disk but did not yield a version);
   - otherwise → `VersionUnknown`.
5. Installed version, normalized, is `dev` → `DevBuild`.
6. It does not contain an `N.N` / `N.N.N` number → `VersionUnknown`.
7. Otherwise compare → `UpToDate` or `UpdateAvailable`.

`Err` is nil in every status except `CheckFailed`.

Version helpers:

- **normalize**: trim spaces, drop one leading `v`, then return the first
  `N.N` / `N.N.N` substring if there is one, else the remaining text
  (`release-1.2.3-beta` → `1.2.3`, `1.2.3.4` → `1.2.3`, `nightly` →
  `nightly`).
- **is semver**: the text contains an `N.N` or `N.N.N` substring anywhere.
- **parts**: split on `.` into at most three pieces and read each as a
  decimal integer; a piece that is not a plain integer is 0 (`1.2` →
  `[1,2,0]`, `1.x.3` → `[1,0,3]`, `1.2.3.4` → `[1,2,0]` because the third
  piece is `3.4`).
- **compare** local against remote part by part: local greater → `UpToDate`;
  smaller → `UpdateAvailable`; all equal → `UpToDate`. So `1.9.9` < `1.10.0`
  and `1.2` equals `1.2.0`.

Update hint, by tool name (the profile is not consulted):

- `engram`: if `lookPath("engram")` succeeds and the path is
  Homebrew-managed (`system.IsHomebrewManagedPath`), the text of
  `system.HomebrewManagedWarning("engram")`; otherwise
  `lsh upgrade (downloads pre-built binary)`.
- any other name: empty.

### 3.6 `CheckAllWithCooldownReport`

Parameters beyond the check's own: `homeDir` (where `state.json` lives),
`ttl`, `nowFn` (called once), `checkFn` (the check to run).

1. `now = nowFn()`.
2. When `homeDir` is not empty: read the install state. If it reads and has a
   `LastUpdateCheck`, let `elapsed = now - LastUpdateCheck`. If
   `0 <= elapsed < ttl` → return `CheckReport{State: CheckSkipped}` with nil
   `Results`; `checkFn` is not called and nothing is written. A read error
   (missing or corrupt state), a missing timestamp, a timestamp in the
   future, `elapsed == ttl`, or a zero or negative `ttl` all fall through.
3. `results = checkFn(ctx, currentVersion, profile)`.
4. The check **succeeded** when no result is `CheckFailed` (an empty or nil
   list succeeds). When it succeeded and `homeDir` is not empty, record the
   timestamp: under `statecoord.WithLock(homeDir, ...)`, read the state
   (a missing file starts from an empty state; any other read error aborts),
   set `LastUpdateCheck = now`, and write it with `state.WriteReconciled`.
   Every other member of the state is preserved. A failure here is ignored.
5. Return `Results = results` and `State = CheckCompleted` when the check
   succeeded, `CheckUnsuccessful` otherwise.

With `homeDir == ""` no state is read or written and the check always runs.
An unsuccessful check never moves the timestamp, so the next launch retries.
A corrupt `state.json` is left as found. Results are never cached: a skipped
report carries none.

### 3.7 Rendering

`RenderCLI(results)` returns plain text:

```text
Update Check
============

  [UP] engram        installed: 1.0.0       latest: 1.1.0       lsh upgrade (downloads pre-built binary)

1 update(s) available.
lsh is updated manually: git pull && go install ./cmd/lsh
```

- Header: `Update Check`, a line of twelve `=`, a blank line.
- One line per result: two spaces, the icon, a space, the tool name
  left-justified to 12 columns, two spaces, `installed: ` + the installed
  version left-justified to 10, two spaces, `latest: ` + the latest version
  left-justified to 10. An empty version is shown as `-`. Longer values are
  not truncated. Then a suffix:
  - `UpdateAvailable` with a non-empty hint: two spaces + the hint;
  - `CheckFailed`: `  check failed`, plus `: <error>` when `Err` is set;
  - nothing otherwise (the padded line keeps its trailing spaces).
- A blank line, then the summary, choosing the first that applies:
  1. updates and failures: `<u> update(s) available. <f> check(s) failed.`
  2. updates only: `<u> update(s) available.`
  3. failures only: `Update check incomplete: <f> tool(s) failed to check.`
  4. no `VersionUnknown` result: `All tools are up to date!`
  5. otherwise no line.
- When any result is `VersionUnknown`, one more line:
  `Update state could not be determined for <n> tool(s).`
- Always last: `lsh is updated manually: ` + `LshManualUpdateHint`.

Every line ends with a newline. `NotInstalled`, `DevBuild` and unknown
statuses count as neither update, failure nor unknown.

Icons: `UpToDate` `[ok]`, `UpdateAvailable` `[UP]`, `NotInstalled` `[--]`,
`VersionUnknown` `[??]`, `CheckFailed` `[!!]`, `DevBuild` `[dev]`, anything
else `[  ]`.

`UpdateSummaryLine(results)`: for each `UpdateAvailable` result,
`<name> <installed> -> <latest>`, joined with `, `; empty when there is none.

`HasUpdates`: some result is `UpdateAvailable`.
`CheckFailures`: the names of `CheckFailed` results in order; a non-nil empty
slice when there are none. `HasCheckFailures`: that list is not empty.

## 4. Data formats

GitHub release objects: only `tag_name`, `html_url`, `draft` and
`prerelease` are read.

```json
[{"tag_name":"v1.4.0","html_url":"https://github.com/Gentleman-Programming/engram/releases/tag/v1.4.0","draft":false,"prerelease":false}]
```

`state.json` (`docs/specs/go/state.md`): this package reads and writes only
`last_update_check`.

## 5. Tests and file placement

Existing internal tests: `check_test.go`, `cooldown_test.go`,
`cooldown_concurrency_test.go`, `cooldown_report_test.go`,
`instructions_test.go`, `lsh_manual_test.go`, `render_test.go`.
`instructions_test.go` reads repository documentation and checks it against
the hints, so reword hints and docs together.

Added: `update_contract_test.go` (**internal** package `update`, 18 tests
plus `TestContractUpdateHelper`, a stand-in for the detected tool that the
tests re-execute; it does nothing unless `LSH_CONTRACT_UPDATE_HELPER` is
set). It is internal because the HTTP client, the command launcher and the
lookups are unexported variables. GitHub is answered by an in-memory
transport; no request leaves the process.

### Not pinned by a test

- The 5-second HTTP timeout and the 10-second detect timeout, and the kill
  on timeout.
- A context that is already cancelled when detection starts.
- `build github request` and `read github releases` (need a malformed URL or
  a failing body reader).
- The real `api.github.com` and the real `gh`; the `gh` path is pinned with a
  shell script written by the test.
- Concurrency of the checks (only result order is pinned).
- A tool with an empty, non-nil `DetectCmd` (section 6, item 1).

## 6. Defects and oddities (pinned as-is)

1. **An empty, non-nil `DetectCmd` panics** (index out of range) when the
   fetch succeeds: the status step indexes the first element without checking
   the length. No registered tool has this shape.
2. **The newest release is chosen by listing order, not by version**: the
   first stable matching tag wins even when a later entry has a higher
   version.
3. **Owner, repository and the upgrade hint point at upstream**
   (`Gentleman-Programming/engram`).
4. **"Is semver" is a substring test**: `x1.2y` passes; normalization then
   extracts the number.
5. **Suffixes are ignored in comparison**: `1.2.3-rc1` equals `1.2.3`.
6. **A fallback binary that yields no version is reported `NotInstalled`**,
   because the status step looks only at PATH.
7. **`VersionPrefix` and the profile argument of the hint functions are
   unused**, as is the variable `osGetenv`.
8. **Only 200 is success**, so a 301/302 that the client does not follow, or
   a 204, is reported as `github API returned HTTP <code>`.
9. **Every 403 is reported as a rate limit**, including permission errors.
10. **The token is resolved per request**, which may run `gh auth token` once
    per page.
11. **`CheckAllWithCooldownReport` exposes an unexported parameter type** in
    its exported signature.
12. **The up-to-date summary is printed when every tool is `NotInstalled` or
    a dev build.**

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/update/check_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/cooldown_concurrency_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/cooldown_report_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/cooldown_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/instructions_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/lsh_manual_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/render_test.go` | deleted; covered by `internal/update/update_contract_test.go` |
| `internal/update/upgrade/lsh_manual_test.go` | deleted; covered by `internal/update/upgrade/upgrade_contract_test.go` |
