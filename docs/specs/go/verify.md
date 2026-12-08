# Package `internal/verify` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/verify`

## 1. Purpose

Runs a caller-supplied list of post-install checks, summarizes the outcomes
into a report (counters, readiness, whether the install should be rolled
back, a closing sentence) and renders that report as plain text. It also
owns the closing sentences shown at the end of install and sync. The package
does not know what any check verifies and has no filesystem, environment,
process or clock access of its own.

Imports: standard library only (`context`, `fmt`, `strings`).

### Importers

| Importer | Identifiers used |
|---|---|
| `internal/cli/run.go` | `Check`, `RunChecks`, `BuildReport`, `Report`, `RenderReport`, `ReadyMessage`, `ReadyMessageForCommands`, `VerificationIssuesMessage`, `VerificationIssuesMessageForCommand` |
| `internal/cli/sync.go` | `Check`, `RunChecks`, `BuildReport`, `Report`, `RenderReport`, `CheckStatusWarning`, `VerificationIssuesMessage`, `VerificationIssuesMessageForCommand` |
| `internal/app/app.go` | `RenderReport` |
| tests in `internal/cli` | `Report`, `RenderReport`, `ReadyMessage`, `VerificationIssuesMessage` |

Importers compare `Report.FinalNote` against the two exported message
constants to decide whether to replace it, read and write all `Report` and
`CheckResult` fields, and build `Check` values with keyed literals.

## 2. Exported API

```go
type CheckStatus string
const (
	CheckStatusPassed  CheckStatus = "passed"
	CheckStatusFailed  CheckStatus = "failed"
	CheckStatusSkipped CheckStatus = "skipped"
	CheckStatusWarning CheckStatus = "warning"
)

type Check struct {
	ID          string
	Description string
	Run         func(context.Context) error
	Soft        bool
	NoRollback  bool
}

type CheckResult struct {
	ID          string
	Description string
	Status      CheckStatus
	Error       string
	NoRollback  bool
}

func RunChecks(ctx context.Context, checks []Check) []CheckResult

type Report struct {
	Checks           []CheckResult
	Passed           int
	Failed           int
	Skipped          int
	Warnings         int
	Ready            bool
	RollbackRequired bool
	FinalNote        string
}

func BuildReport(results []CheckResult) Report
func RenderReport(report Report) string

const ReadyMessage = "You're ready. Start building."
const VerificationIssuesMessage = "Installation completed with verification issues."

func ReadyMessageForCommands(commands []string) string
func VerificationIssuesMessageForCommand(command string) string
```

`ReadyMessage` and `VerificationIssuesMessage` are untyped string constants.
`CheckResult` must stay comparable with `==`.

Unexported identifiers required by existing tests (internal package), with
the same values as the exported pair:

```go
const readyMessage = "You're ready. Start building."
const verificationIssuesMessage = "Installation completed with verification issues."
```

Existing tests declare the package-level helper `containsRepair`; non-test
code must not define that name. Contract tests are in `package verify_test`
and declare `contextKey` there.

## 3. Behavior

### 3.1 `RunChecks(ctx, checks)`

Runs every check once, in slice order, synchronously. A failing check does
not stop later checks. `ctx` is handed to each check unchanged; the package
never inspects it (an already-cancelled context still runs every check).
Returns one result per check in the same order; **non-nil and empty** for
nil or empty input.

Each result copies `ID`, `Description` and `NoRollback` from the check, then:

| Check | `Status` | `Error` |
|---|---|---|
| `Run` is nil (whatever `Soft` is) | `skipped` | `check not implemented` |
| `Run` returns nil | `passed` | empty |
| `Run` returns an error, `Soft` false | `failed` | the error's message |
| `Run` returns an error, `Soft` true | `warning` | the error's message |

An error whose message is empty still fails the check and leaves `Error`
empty. IDs need not be unique or non-empty. A panic in a check is not
recovered (not pinned by a test).

### 3.2 `BuildReport(results)`

| Field | Value |
|---|---|
| `Checks` | an independent copy of `results`, same order; **nil** when `results` is empty |
| `Passed`, `Failed`, `Skipped`, `Warnings` | number of results with that status; any other status value (including empty) is counted nowhere |
| `Ready` | `Failed == 0` (warnings and skips do not block readiness) |
| `RollbackRequired` | true when at least one result is `failed` **and** has `NoRollback == false`; `NoRollback` on non-failed results is irrelevant |
| `FinalNote` | `ReadyMessage` when ready, otherwise `VerificationIssuesMessage` |

| Results | Failed | Ready | RollbackRequired |
|---|---|---|---|
| none | 0 | true | false |
| one warning | 0 | true | false |
| one skipped | 0 | true | false |
| one failed | 1 | false | true |
| one failed with `NoRollback` | 1 | false | false |
| one failed with `NoRollback` + one plain failed | 2 | false | true |

The generic failure note never names a command (in particular not a
`repair` command, which does not exist).

### 3.3 `RenderReport(report)`

Builds text from the report's fields as they are; nothing is recomputed, so
the header shows the stored counters even if they disagree with `Checks`.

1. Header line: `Verification checks: <Passed> passed, <Failed> failed, <Warnings> warnings, <Skipped> skipped` + newline. Note the order: warnings before skipped.
2. One line per check, in order: `<marker> <ID>`, then ` - <Description>` if
   the description is non-empty, then ` (<Error>)` if the error is
   non-empty, then newline.

   | Status | Marker |
   |---|---|
   | `passed` | `[ok]` |
   | `failed` | `[!!]` |
   | `warning` | `[??]` |
   | `skipped` | `[--]` |
   | anything else | `[ ]` |

3. `FinalNote`, followed by a newline unless the note already ends with one.
   An empty note therefore yields an empty last line.

The output always ends with exactly the note's own trailing newline or one
added newline. See section 4 for a full example.

### 3.4 `ReadyMessageForCommands(commands)`

Names the commands the user can run, each wrapped in backticks, in the given
order, with no trimming, de-duplication or validation. The input is not
modified.

| `commands` | Result |
|---|---|
| nil or empty | `You're ready. Start building.` |
| `[claude]` | ``You're ready. Run `claude` and start building.`` |
| `[a, b]` | ``You're ready. Run `a` or `b` and start building.`` |
| `[a, b, c]` | ``You're ready. Run `a`, `b` or `c` and start building.`` |
| `[d, c, b, a]` | ``You're ready. Run `d`, `c`, `b` or `a` and start building.`` |
| `[""]` | ``You're ready. Run `` and start building.`` (two backticks) |

Rule: all but the last joined with `, `; the last attached with ` or ` (no
comma before "or").

### 3.5 `VerificationIssuesMessageForCommand(command)`

| `command` | Result |
|---|---|
| empty or only whitespace | `Installation completed with verification issues.` |
| `lsh sync` | ``Installation completed with verification issues. Run `lsh sync` to retry the failed checks.`` |
| `  lsh sync ` | the same sentence with the command inserted verbatim, spaces included |

Whitespace is used only to decide whether a command was given; the command
text itself is never trimmed or escaped (a `%` in it is printed literally).

### 3.6 Concurrency

No goroutines, locks or shared mutable state. All functions are safe to call
concurrently as long as the supplied checks are.

## 4. Data formats

Only the rendered text. Full example (results: passed `a` "first", failed
`b` "second" with error "boom", warning `c` with error "careful", skipped
`d`, unknown status `e` "unknown status", and one all-empty result):

```text
Verification checks: 1 passed, 1 failed, 1 warnings, 1 skipped
[ok] a - first
[!!] b - second (boom)
[??] c (careful)
[--] d
[ ] e - unknown status
[ ] 
Installation completed with verification issues.
```

(The line for the all-empty result is `[ ]` followed by one space.) A zero
`Report` renders as the header with four zeros followed by an empty line.

## 5. Test inventory

Existing tests are `package verify`.

- `scenario_test.go`: all pass → ready with the ready note; any failure →
  not ready; nil `Run` reported as skipped; mixed counts; rendered lines for
  passed/failed/skipped (substring checks); empty list is ready; result
  order follows input order.
- `rollback_test.go`: `NoRollback` survives `RunChecks`; matrix of
  hard/soft × `NoRollback` for `RollbackRequired`; reports built directly
  from results.
- `ready_message_test.go`: zero, one, two and three commands.
- `failure_message_test.go`: empty command, install command, sync command;
  the generic failure note is the constant and never contains "repair".
- `verify_contract_test.go` (`package verify_test`, added with this spec, 9
  tests): constant values; full `RunChecks` result table including soft and
  nil-run combinations and empty error text; non-nil empty result; context
  identity, cancelled context and continue-after-failure; counters with
  unknown statuses and input copy; readiness/rollback table and nil
  `Checks`; byte-exact rendering for every marker, optional part, stale
  counters and note newline handling; command sentence tables including
  whitespace and verbatim insertion.

File placement: no file of this package is in `.deadcode-baseline.txt` (the
`internal/components/engram/verify.go` entries there belong to another
package) and no test names a source file of this package. Tests in
`internal/cli` compare rendered output and notes, so the strings in section
3 are fixed across packages.

Untestable today: nothing needs a missing seam.

## 6. Improvement notes

- The two exported message constants duplicate two unexported ones only
  because internal tests use the lowercase names. Keep both pairs until
  those tests can be changed; they must never diverge.
- The retry sentence inserts the command untrimmed. Goal: decide whether a
  padded command should be trimmed; today's behavior is pinned by the
  contract test, so a change must be deliberate.
- Commands containing a backtick would produce confusing output; callers
  pass fixed binary names today. No change needed, but do not add escaping
  silently.
- The header can disagree with the check list when a caller edits a
  `Report` by hand (callers do replace `FinalNote`, not counters). Leave
  rendering as a pure function of the fields.
- "1 warnings" is not pluralized; importer tests match the header text, so
  keep it.
- A panic in a check aborts verification and therefore the caller's
  rollback decision. Goal: consider reporting it as a failed check; this
  would be new behavior and needs its own test.
- Build the rendered text in one buffer sized from the number of checks and
  avoid intermediate strings per line.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/verify/failure_message_test.go` | deleted; covered by `internal/verify/verify_contract_test.go` |
| `internal/verify/ready_message_test.go` | deleted; covered by `internal/verify/verify_contract_test.go` |
| `internal/verify/rollback_test.go` | deleted; covered by `internal/verify/verify_contract_test.go` |
| `internal/verify/scenario_test.go` | deleted; covered by `internal/verify/verify_contract_test.go` |
