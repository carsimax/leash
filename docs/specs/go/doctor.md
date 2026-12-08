# Package `internal/doctor` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/doctor`

## 1. Purpose

The presentation-independent core of `lsh doctor`: the vocabulary of health
checks (check IDs, statuses, remedies and their classification) and a runner
that executes caller-supplied checks in order and survives a crashing check.
The checks themselves and all output formatting live in `internal/cli`. The
package performs no filesystem, network, environment or process access and
never executes a remedy; a remedy is a description only.

Imports: standard library only (`context`).

### Importers

| Importer | Identifiers used |
|---|---|
| `internal/cli/doctor.go` | types `Check`, `CheckID`, `Result`, `Report`, `Runner`, `Status` (three of them re-exported there as type aliases); `StatusPass`, `StatusWarn`, `StatusFail`; `CheckStateJSON`, `CheckInstalledAssetVersion`, `CheckEngramReachable`, `CheckDiskSpace`, `ToolCheckID`; `NewRemedy` with `RemedyInstallTool`, `RemedyRemoveDuplicates`, `RemedyInstall`, `RemedyRepairState`, `RemedyInspectStateAccess`, `RemedySync`, `RemedyStartEngram`, `RemedyInspectEngram`, `RemedyFreeDiskSpace`; `Runner.Run`; reads `Result.Remedy.Description` |
| `internal/cli/doctor_boundary_test.go`, `cli_c3_contract_test.go`, `doctor_state_errors_test.go`, `doctor_invoked_binary_test.go` | `NewRemedy`, `RemedyID`, `RemedyInstall`, `RemedyRemoveDuplicates`, `RemedyRepairState`, `RemedySync`, `RemedyFreeDiskSpace`, `CheckDiskSpace`, `ActionManualOnly` |

Because `internal/cli` aliases `Status`, `Result` and `Report`, their names,
field names and field types are part of that package's API too. Nothing
serializes these types to JSON today; they have no struct tags.

## 2. Exported API

```go
type CheckID string
const (
	CheckStateJSON             CheckID = "state:json"
	CheckInstalledAssetVersion CheckID = "installed:asset_version"
	CheckEngramReachable       CheckID = "engram:reachable"
	CheckDiskSpace             CheckID = "disk:space"
)
func ToolCheckID(tool string) CheckID

type Status string
const (
	StatusPass Status = "pass"
	StatusWarn Status = "warn"
	StatusFail Status = "fail"
)

type RemedyID string
const (
	RemedyInstallTool        RemedyID = "install-tool"
	RemedyRemoveDuplicates   RemedyID = "remove-duplicate-tools"
	RemedyInstall            RemedyID = "install"
	RemedyRepairState        RemedyID = "repair-state"
	RemedyInspectStateAccess RemedyID = "inspect-state-access"
	RemedySync               RemedyID = "sync"
	RemedyStartEngram        RemedyID = "start-engram"
	RemedyInspectEngram      RemedyID = "inspect-engram"
	RemedyFreeDiskSpace      RemedyID = "free-disk-space"
)

type RemedyCategory string
const (
	RemedyCategoryInstall       RemedyCategory = "install"
	RemedyCategoryConfiguration RemedyCategory = "configuration"
	RemedyCategoryEnvironment   RemedyCategory = "environment"
	RemedyCategoryService       RemedyCategory = "service"
	RemedyCategoryStorage       RemedyCategory = "storage"
)

type ActionMode string
const (
	ActionAutomatic    ActionMode = "automatic"
	ActionConfirmation ActionMode = "confirmation"
	ActionManualOnly   ActionMode = "manual-only"
)

type Platform string
const (
	PlatformWindows Platform = "windows"
	PlatformMacOS   Platform = "macos"
	PlatformLinux   Platform = "linux"
	PlatformWSL     Platform = "wsl"
)

type Remedy struct {
	ID                 RemedyID
	Description        string
	Category           RemedyCategory
	ActionMode         ActionMode
	Eligible           bool
	EligibilityReason  string
	SupportedPlatforms []Platform
}
func NewRemedy(id RemedyID, description string) *Remedy

type Result struct {
	Name   CheckID
	Status Status
	Detail string
	Remedy *Remedy
}

type Report struct {
	Checks []Result
}

type Check struct {
	ID  CheckID
	Run func(context.Context) Result
}

type Runner struct {
	Checks []Check
}
func (r Runner) Run(ctx context.Context) Report
```

`Runner.Run` has a value receiver; importers call it on a composite literal.
`ActionAutomatic` and the four `Platform` constants are not produced or
consumed selectively anywhere today, but are exported vocabulary.

Existing tests (`package doctor`) use no unexported identifier of the
implementation. They declare the package-level helper `recordingCheck`;
non-test code must not define that name. Contract tests are in
`package doctor_test` and declare `contextKey` there.

## 3. Behavior

### 3.1 `ToolCheckID(tool)`

Returns `tool:` followed by the argument, byte for byte. No trimming,
lower-casing or validation.

| Input | Output |
|---|---|
| `lsh` | `tool:lsh` |
| empty | `tool:` |
| `Claude Code` | `tool:Claude Code` |
| `tool:x` | `tool:tool:x` |

### 3.2 `NewRemedy(id, description)`

Returns a pointer to a new `Remedy`; never nil, never an error. `ID` and
`Description` are stored verbatim (empty, multi-line, any text).
`SupportedPlatforms` is always the four platforms in the order
`windows, macos, linux, wsl`, in a slice that belongs to that remedy alone:
changing one remedy's fields or platform list never affects another remedy,
past or future.

Classification by `id` (exact, case-sensitive match):

| `id` | `Category` | `ActionMode` | `Eligible` | `EligibilityReason` |
|---|---|---|---|---|
| `install-tool` | `install` | `manual-only` | false | `no bounded managed install was identified` |
| `install` | `install` | `manual-only` | false | `no bounded managed install was identified` |
| `remove-duplicate-tools` | `environment` | `manual-only` | false | `binary ownership is unknown` |
| `repair-state` | `configuration` | `manual-only` | false | `no safe recovery source was identified` |
| `inspect-state-access` | `configuration` | `manual-only` | false | `file access and ownership require manual inspection` |
| `sync` | `configuration` | `confirmation` | **true** | `requires managed state and existing sync safeguards` |
| `start-engram` | `service` | `manual-only` | false | `external process and log ownership is unknown` |
| `inspect-engram` | `service` | `manual-only` | false | `external process and log ownership is unknown` |
| `free-disk-space` | `storage` | `manual-only` | false | `disk cleanup is user-owned` |
| anything else (unknown, empty, different case such as `SYNC`) | empty string | `manual-only` | false | `remedy is not allowlisted` |

Only `sync` is eligible and only it uses `confirmation`. No remedy is
classified `automatic`. The function has no side effects.

### 3.3 `Runner.Run(ctx)`

Calls each check's `Run` exactly once, in slice order, synchronously, passing
`ctx` unchanged. The runner never inspects `ctx`: cancellation and deadlines
are the checks' business, and an already-cancelled context still runs every
check. One check's outcome never prevents later checks from running.

`Report.Checks` has one entry per check in the same order and is **non-nil
and empty** when the runner has no checks (nil or empty list).

Each entry:

| Check behavior | Entry |
|---|---|
| returns a `Result` | that result with all fields kept as returned (any status string, any detail, the same `Remedy` pointer) except `Name`, which is **always replaced by the check's `ID`** |
| panics with any value (string, error, runtime error such as a nil-map write) | `{Name: <check ID>, Status: "fail", Detail: "check failed unexpectedly"}` with a nil `Remedy`; the panic value is discarded and never appears in the report |
| has a nil `Run` function | the same failure entry as a panic |

Check IDs need not be unique or non-empty. The runner does not modify its
`Checks` slice and can be run repeatedly; each run calls every check again.

### 3.4 Concurrency and effects

No goroutines, locks, global mutable state, I/O or clock access. A `Runner`
value may be used from several goroutines if its checks allow it.

## 4. Data formats

None read or written. The constant values in section 2 are stable
identifiers that `internal/cli` prints (check names such as `tool:engram`,
`state:json`) and compares. Example report for three checks where the second
panics:

```text
Report{Checks: [
  {Name: "state:json",       Status: "pass"},
  {Name: "engram:reachable", Status: "fail", Detail: "check failed unexpectedly"},
  {Name: "disk:space",       Status: "warn", Detail: "...", Remedy: &{ID: "free-disk-space", Description: "Consider freeing disk space", Category: "storage", ActionMode: "manual-only", Eligible: false, EligibilityReason: "disk cleanup is user-owned", SupportedPlatforms: [windows macos linux wsl]}},
]}
```

## 5. Test inventory

`doctor_test.go` (`package doctor`):

- `TestToolCheckID`: two tool names.
- `TestRunnerPreservesDeclarationOrderAndStableIDs`: order, `Name`
  overwritten, panic turned into the fixed failure without leaking the panic
  text, later check still runs, empty runner gives a non-nil empty list.
- `TestNewRemedyClassifiesCurrentRemedies`: category, mode and eligibility
  for the nine known IDs; reason non-empty; four platforms.

`doctor_contract_test.go` (`package doctor_test`, added with this spec, 9
tests): every constant value; `ToolCheckID` as a plain prefix; the complete
remedy table with exact reasons, platform order and the unknown-ID fallback;
description kept verbatim; remedies independent of each other; results
passed through verbatim except `Name`, same remedy pointer, duplicate and
empty IDs; nil and empty check lists; panic isolation for string, error and
runtime panics and for a nil `Run`; context identity with a cancelled
context, exactly-once execution, runner reuse.

Related coverage in `internal/cli` (`doctor_boundary_test.go`, `cli_c3_contract_test.go`
and siblings) exercises
the real checks and the rendered output; it depends on the constant values
and on `NewRemedy`'s classification.

File placement: no file of this package is in `.deadcode-baseline.txt` and no
test names a source file. `scripts/deadcode-ratchet.sh` fails on new
unreachable functions; everything exported here is reached from
`internal/cli/doctor.go`.

Untestable today:

- A check that ends its goroutine without returning or panicking
  (`runtime.Goexit`) is not converted into a failure entry and would end the
  caller too; this cannot be exercised safely in a test and no caller does
  it.
- Nothing else needs a missing seam.

## 6. Improvement notes

- The classification is a fixed table keyed by remedy ID. Goal: express it
  as data in one place so that adding a remedy is one row, and so the
  fallback for unknown IDs is obviously the default.
- Every remedy gets its own four-element platform slice. Sharing one would
  save an allocation per remedy but would let one caller's write leak into
  others; independence is pinned by the contract test. Keep the allocation
  unless the field is made impossible to mutate.
- The platform list includes Windows, Linux and WSL although the tool is
  macOS-only now. It is observable data (count and order are tested), so
  trimming it is a product decision, not a refactor.
- A panicking check loses its diagnostic entirely. Goal: keep the panic
  value out of the user-visible report (tested) but consider giving the
  caller a way to log it; that needs a new seam and a new test.
- A nil `Run` is reported exactly like a crash. Goal: consider a clearer
  detail for a misconfigured check; today's text is pinned.
- The runner ignores context cancellation between checks. Goal: decide
  whether a cancelled context should stop early; today's "run everything"
  behavior is pinned, so a change must be deliberate.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/doctor_invoked_binary_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_state_errors_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/doctor/doctor_test.go` | deleted; covered by `internal/doctor/doctor_contract_test.go` |

It also names 3 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestNewRemedyClassifiesCurrentRemedies`, `TestRunnerPreservesDeclarationOrderAndStableIDs`, `TestToolCheckID`.
