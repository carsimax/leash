# Module `bench`, unit B3: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `journeys.go`, `axis.go`,
`review_declarations.go`, `journeys_review_helpers.go`,
`journeys_transition.go`, `axis_compatibility.go`,
`axis_compatibility_runtime_identity.go`. The rest of the package (B1, B2,
B4 to B8, see `docs/specs/go/bench-partition.md`) is not part of the unit and
must keep compiling against it; section 5 lists that seam.

## 1. Purpose

The unit is the corpus layer of `lsh-bench`: it assembles the journey list,
owns the opt-in axis seam and its two axes, declares every core journey's
review precondition, and provides the status, capture and printed-command
helpers that the journey files of B4 to B8 call.

| Surface | Entry points | What it does |
|---|---|---|
| corpus assembly | `Journeys`, `coreJourneys` | the ordered core corpus (manifest), retired IDs removed, review modes stamped |
| review declarations | `coreJourneyReviewModes`, `declareCoreJourneyReviewModes`, `declareAxisJourneyReviewMode` | the explicit `opted-in`/`untouched` declaration of each core journey and axis |
| axis seam | `Axis`, `registeredAxes`, `RegisterAxis`, `Axes`, `axisNames`, `selectAxes`, `validateAxes`, `AxisRecord`, `axisRecord` | `--axis` selection, validation and the provenance written to results `axes[]` |
| axes | `transitionJourneys` (`transition`), `compatibilityJourneys`, `compatibilityRuntimeIdentityJourneys` (`compatibility`) | the two registered opt-in axes |
| status | `statusEnvelope` (+ `argument`, `executeArgument`, `paths`), `readStatus`, `readStatusFor`, `readStatusForContract`, `proveJSON` | one `review status --next-transition` read, decoded |
| capture | `synthesizeReviewerResult`, `writeScratch`, `captureAllLenses*`, `captureFinalEvidence*`, `rejectedThenRecaptureFor`, correction continuation helpers | the collect loops the product dictates |
| printed commands | `splitPrintedCommandWords`, `printedCommandArguments`, `printedTransitionArguments`, `runPrintedTransition`, `runPrintedTransitionAt`, `runNextTransitionVerbatim`, `executeNextTransitionVerbatim` | run exactly what the product printed |
| fixtures and builders | `baseRepo`, `withRemote`, `baseRepoWithRemote`, `stageDocs`, `stageAuthCode`, `stageOrdinaryCode`, `stageLargeDocs`, `commitStaged`, `pushHead`, `unbornRepo`, issue 1890 helpers, `productArgs`, `rememberLineage`, `compat*` | git fixtures and argv builders |
| capabilities | 13 `*Capability` vars | the CLI surface each step declares |

Dependencies: standard library only (`encoding/json`, `errors`, `fmt`, `os`,
`path/filepath`, `sort`, `strings`). Everything else comes from B1, B2, B4,
B5 and B6 (5.2).

`validateCorpus` is **not** in this unit: it lives in B2's `runner.go`
(`bench-b2.md` 3.8). B3 only has to produce a corpus that passes it.

### 1.1 Constants

| Name | Value |
|---|---|
| `rejectedRecaptureLineage` | `rejected-capture-recapture` |
| `correctionPlanStatusContinuationKeyPrefix` | `last-event-correction-plan-status:` |
| `compatibilityAxis` | `compatibility` |
| `transitionAxis` | `transition` |

All are untyped string constants. Literals used by the helpers: the scratch
names `reviewer-<round>.json`, `reviewer-rejected.json`,
`final-evidence.txt`, `compat-reviewer-<round>.json`; the scratch key
`compat-base`; the actor `bench` and reason `operator_disposition`.

### 1.2 Capability declarations

Every one is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `statusCapability` | `review status` | `--next-transition --contract --cwd` |
| `captureResultCapability` | `review capture-result` | `--lineage --target --expected-revision --lens --order --input` |
| `captureEvidenceCapability` | `review capture-evidence` | `--lineage --target --expected-revision --input` |
| `startCapability` | `review start` | `--cwd` |
| `startParseRefusalCapability` | `review start` | `--cwd --contract --committed-only` |
| `finalizeParseRefusalCapability` | `review finalize` | `--cwd --contract --captured-results` |
| `finalizeCapability` | `review finalize` | `--cwd` |
| `finalizeResultsCapability` | `review finalize` | `--cwd --captured-results` |
| `finalizeEvidenceCapability` | `review finalize` | `--cwd --captured-evidence` |
| `validateCapability` | `review validate` | `--cwd --gate` |
| `validateBaseRefCapability` | `review validate` | `--cwd --gate --base-ref --lineage` |
| `modeCapability` | `review mode` | `--cwd --json` |
| `abandonCapability` | `review abandon` | `--lineage --expected-revision --reason --actor --maintainer-authorization` |

Capabilities declare only the flags the step uses (over-declaring would mark
an older binary `unsupported` for a step it can run).

## 2. Formats

### 2.1 Status envelope (`statusEnvelope`)

The subset of `review status --next-transition` JSON the corpus reads.
Unknown fields are ignored. Field names and tags (all are read by other
units, so the Go field names are part of the contract):

```go
type statusEnvelope struct {
	rawJSON string // unexported; set only by correctionStatusFromLastEventCapture

	Schema                     string `json:"schema"`
	EligibleUntrackedInventory string `json:"eligible_untracked_inventory"`
	Authority struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	TargetIdentity string `json:"target_identity"`
	Projection struct {
		BaseTree             string   `json:"base_tree"`
		CurrentCandidateTree string   `json:"current_candidate_tree"`
		PathsDigest          string   `json:"paths_digest"`
		Paths                []string `json:"paths"`
	} `json:"projection"`
	NextTransition struct {
		Kind       string `json:"kind"`
		ReasonCode string `json:"reason_code"`
		Collect struct {
			Inputs []struct {
				Name             string `json:"name"`
				CaptureOperation string `json:"capture_operation"`
				Arguments        []struct{ Name, Value, Token string } // tags name, value, token
				ArtifactSubject  struct{ SubjectHash string }         // tag artifact_subject / subject_hash
				ChangedPathManifest []struct{ Path string }           // tag changed_path_manifest / path
			} `json:"inputs"`
		} `json:"collect"`
		Execute struct {
			Operation string `json:"operation"`
			Command   string `json:"command"`
			Arguments []struct{ Name, Value, Token string } // tags name, value, token
		} `json:"execute"`
		Continuation *struct {
			Operation   string   `json:"operation"`
			Command     string   `json:"command"`
			Agent       string   `json:"agent"`
			StaleAssets []string `json:"stale_assets"`
		} `json:"continuation"`
	} `json:"next_transition"`
}
```

The nested types are anonymous structs; other units only use them through
field selectors, so a named type with identical fields would also do.

### 2.2 Synthesized reviewer result

`synthesizeReviewerResult(subjectHash, paths)` marshals a map with
`encoding/json`, so the bytes are compact with sorted keys and HTML escaping:

```text
{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],"findings":[],"inspection":{"paths":[<paths reversed>],"status":"completed"},"subject_hash":"<hash>"}
```

`paths` is the caller's list in **reverse order** (a copy; the caller's
slice is untouched); nil prints `[]`. An empty hash returns
`nil, errors.New("collect envelope carried no subject hash")`.

### 2.3 Axis provenance (`AxisRecord`)

```go
type AxisRecord struct {
	Name       string   `json:"name"`
	Title      string   `json:"title"`
	BlackBox   bool     `json:"black_box"`
	Properties []string `json:"properties"`
	JourneyIDs []string `json:"journey_ids"`
}
```

B2 writes one per selected axis into results `axes[]` (`bench-b1.md` 2.1).
`axisRecord(axis, journeys)` copies name, title, black-box flag and the
same `Properties` slice, and appends each journey ID in order; no journeys
leaves `JourneyIDs` nil (`"journey_ids": null`).

## 3. Behavior

### 3.1 Corpus assembly (`Journeys()`)

`Journeys()` concatenates, in this order, the results of: `coreJourneys`,
`edgeJourneys`, `reviewRecoveryJourneys`,
`captureEvidenceDescriptorJourneys`, `scopeChangedFixtureJourneys`,
`waveOneJourneys`, `waveThreeJourneys`, `atomicReviewJourneys`,
`waveFiveJourneys`, `zeroDeltaJourneys`, `lensContextBudgetJourneys`,
`localGateBaseAdvanceJourneys`, `captureResultDryRunJourneys`,
`issue2031Journeys`, `findingIDPrefixJourneys`, `reviewedSupersetJourneys`,
`stagedDeliveryJourneys`, `frozenLineageResumeJourneys`, `issue1800Journeys`,
`issue2879Journeys`, `issue2906Journeys`, `issue3565Journeys`,
`repositoryContextJourneys`, `providerCaptureRetryJourneys`,
`issue3587Journeys`, `issue3772Journeys`, `issue3776Journeys`,
`issue3813Journeys`, `stopHookJourneys`, `issue2995Journeys`. It then drops
every journey whose ID is a key of B6's retirement map
(`removeRetiredAtomicJourneys`) and finally stamps each survivor's `Review`
from `coreJourneyReviewModes` (`declareCoreJourneyReviewModes`). Every call
builds a fresh slice.

The result today is 27 journeys, in this order (review mode after the ID):

```text
j05-gate-without-any-review opted-in
j10-invalid-flag-combination opted-in
j12-rejected-capture-then-recapture opted-in
j13-next-transition-runs-verbatim opted-in
j14-abandon-needs-a-hand-built-token opted-in
j17-bare-repository opted-in
j31-nonsense-mode-value untouched
j34-abandon-then-start-again opted-in
j36-contract-right-name-wrong-version opted-in
j59-current-status-and-start-ignore-sibling-worktree-transaction opted-in
j111-approved-transaction-burns-and-shipped-gates-are-unmanaged opted-in
j72-direct-review-start-refuses-empty-candidate opted-in
j101-zero-path-base-diff-stops-before-start opted-in
j102-status-stops-oversized-lens-context opted-in
j77-capture-result-input-preflight-is-read-only opted-in
j78-lens-finding-id-prefix-discovery opted-in
j89-staged-validation-is-informational-and-unmanaged opted-in
j92-released-compact-history-quarantines-without-compatibility opted-in
j3565-skill-registry-dot-cwd untouched
j104-repository-context-survives-fresh-process opted-in
j105-compiled-provider-capture-retries-same-binding opted-in
j114-last-reviewer-capture-closes-and-burns opted-in
j119-global-review-mode-status-reports-persisted-source untouched
j120-welcome-tui-runs-under-a-real-tty untouched
j122-global-review-mode-from-non-git-cwd untouched
j125-claude-code-stop-hook-reminds-once-per-candidate opted-in
j2995-selector-scoped-historical-disposition-quarantine opted-in
```

`testdata/journeys.manifest` is this ID list sorted bytewise, one per line
with a trailing newline. Keep it byte-identical; it is regenerated only by
`go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest`.
Report order is not this order: B1's `sortJourneys` sorts results.

### 3.2 Review declarations

`coreJourneyReviewModes` is a `map[string]ReviewPrecondition` with **75**
entries. Each live journey above maps to the mode shown. The other 48
entries name retired or removed journeys and are never looked up by a live
journey; they are pinned verbatim by the contract test
(`contractB3CoreReviewModes`). `untouched` entries: `j3565-skill-registry-dot-cwd`,
`j03-kill-switch`, `j31-nonsense-mode-value`,
`j50-candidate-decline-denies-generically-then-disabled`,
`j119-global-review-mode-status-reports-persisted-source`,
`j120-welcome-tui-runs-under-a-real-tty`,
`j122-global-review-mode-from-non-git-cwd`; every other entry is
`opted-in`.

`declareCoreJourneyReviewModes(journeys)` overwrites `Review` of every
journey in place with the map value, so an ID that is not in the map gets
the empty (undeclared) mode, which B2's `validateCorpus` rejects. The
inline `Review` that journey literals carry is therefore ignored for the
core corpus. `declareAxisJourneyReviewMode(journeys, review)` overwrites
every journey's `Review` in place with `review`. Both return the same slice.

### 3.3 Axis seam

```go
type Axis struct {
	Name       string
	Title      string
	BlackBox   bool
	Properties []string
	Review     ReviewPrecondition
	Journeys   func() []Journey
}
var registeredAxes []Axis
```

- `RegisterAxis(axis)`: when `Journeys` is non-nil, wraps it so every call
  returns the original function's journeys with `Review` stamped to the
  axis's `Review`; then appends to `registeredAxes` (registration order is
  kept in the registry). Called only from axis files' `init()`.
- `Axes()`: a new slice copy of the registry sorted by `Name` (ties keep no
  defined order).
- `axisNames()`: the names of `Axes()`, in that order; empty non-nil slice
  when none.
- `selectAxes(value)`: split on `,`, trim each part, drop empty parts. No
  parts: `nil, nil` (the default core-only run). Exactly one part equal to
  `all`: `Axes()` (an empty registry gives an empty non-nil slice). Otherwise
  each part is looked up by exact name in `Axes()`; the result keeps request
  order and duplicates. `all` mixed with other names is looked up as a name.
  The first unknown name returns `nil` and
  `unknown axis "<name>" (registered: <names joined by ", ">, or `all`)`,
  or, with an empty registry,
  `unknown axis "<name>" (none are registered in this build, or `all`)`.
- `validateAxes(axes, core)`: seeds an ID-owner map with every core ID
  (owner `the core corpus`). For each axis in order it adds, in this order:
  `<name>: declares no title` when the title is blank after trimming;
  `<name>: declares no properties; an axis exists because it differs from the black-box core, and one that will not say how differs silently`
  when there are none; `<name>: declares no review mode; set Review to reviewOptedIn or reviewUntouched`
  unless `Review` is `opted-in` or `untouched`; `<name>: contributes no journeys`
  when `Journeys` is nil (and skips the ID check). Otherwise, for each
  journey of `Journeys()`: an ID already owned adds
  `<name>: journey id <id> is already used by <owner>` (owner
  `the core corpus` or `axis <name>`, including the axis itself) and keeps
  the first owner; a new ID is owned by `axis <name>`. No problems: nil.
  Else `axis declaration errors:\n  ` + problems joined by `\n  `.
- `axisRecord`: 2.3.

### 3.4 Registered axes

**`transition`** (`journeys_transition.go`, registered in `init`): Title
`Mode changes during a live review`, `BlackBox` true, `Review` opted-in,
Properties exactly one line:
`The sequence is produced through the CLI; disabling review leaves ordinary delivery available.`
Journeys: `transitionJourneys()` (3.10).

**`compatibility`** (`axis_compatibility.go`, registered in `init`): Title
`Non-negotiated, legacy-facing surfaces a real user (or a script, or an old integration) can still reach directly`,
`BlackBox` true, `Review` opted-in, Properties exactly these six lines, in
order (byte-exact copies are in `TestContractB3RegisteredAxes`):

1. `Black-box: every journey drives the product's own CLI only, exactly like the core corpus; nothing product-owned is read or written.`
2. `Opt-in anyway: the core and every prior axis measure the NEGOTIATED lifecycle exclusively. This axis measures the DIRECT/manual compatibility surfaces the execution contract explicitly keeps alongside it. "N core journeys" and "N plus compatibility" must never look alike, because the whole point of #2447 is that the two populations are not interchangeable.`
3. `` cw01 pins the issue #2447 fix: a direct `review start --base-ref ... --committed-only` over a candidate large enough to select a reviewer lens now refuses before creating any lineage, naming the negotiated form. Before the fix (verified by running this exact journey against a pre-fix binary) it exited 0, created a lineage, and no reviewer lens could ever complete it -- the trap the issue reports. The journey also proves the refusal is idempotent (repeating the identical call produces byte-identical output), which is this benchmark's only black-box way to show nothing was persisted on the first attempt. ``
4. `` cw03 proves the surface #2447's fix deliberately leaves open still completes a review end to end: `review capture-result --cwd` (review-ledger-contract.md: "Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd") drives a negotiated-started review through the terminal capture WITHOUT ever supplying --repository-context. This is the direct/manual capture path the execution contract still names as supported, and #3797 makes its final capture expose an exact acknowledgement before burn. ``
5. `cw04 reproduces issue #2885 at the public direct-route boundary, extracts the exact unbound recovery command from the refusal, and executes it without an agent guess or transport-admission failure.`
6. `` Surveyed from internal/app/app.go: no hyphenated review verbs remain (`review-resume`, the bundle verbs and `review-validate` were removed with legacy v1). The hyphenated `review-start` and `review-step` verbs no longer exist (legacy v1 is unsupported). The retired `--result` finalize flag no longer exists in the flag set at all (internal/cli/review_facade.go), so it is not a surface a caller can reach and is not a corpus member. ``

Journeys: `compatibilityJourneys()` (3.10), which appends
`compatibilityRuntimeIdentityJourneys()` (cw04). `axisNames()` is therefore
`compatibility, transition`.

### 3.5 Status reads

- `readStatusForContract(r, contract, selectors...)`: one counted, non-model
  invocation in `Repo` of
  `review status --cwd <Repo> --contract <contract> --next-transition <selectors...>`.
  The trimmed stdout is decoded into a `statusEnvelope`; the exit code is
  not checked (a nonzero exit with valid JSON succeeds). Decode failure:
  `parse review status: <json error> (stderr: <firstLine(stderr)>)`
  (wrapped), with the partially decoded envelope.
- `readStatusFor(r, selectors...)` uses contract `lsh.review-integration/v2`
  (B5's `reviewContractV2`); `readStatus(r)` uses no selectors.
- `proveJSON(sandbox, target, args...)`: one `readBack` (uncounted,
  untraced; B2) of `args`, trimmed stdout decoded into `target`. Failure:
  `<args joined by " ">: <json error> (stderr: <firstLine(stderr)>)`.
- `statusEnvelope.argument(name)`: the `Value` of the first argument named
  `name` in the **first** collect input; `""` when there are no inputs or no
  match. `executeArgument(name)`: same over `Execute.Arguments`.
  `paths()`: a copy of `Projection.Paths` when non-empty; else nil when
  there are no collect inputs; else the first input's
  `ChangedPathManifest` paths in order (an empty non-nil slice when the
  manifest is empty).

### 3.6 Capture loops

`writeScratch(sandbox, name, content)` writes `Root/<name>` with mode 0644
(overwriting) and returns that path; on error it returns `""` and the
`os.WriteFile` error.

`captureAllLensesWithLastCaptureFor(r, selectors...) (Observation, error)`
runs at most 8 rounds. Each round reads status with `readStatusFor(r,
selectors...)` (error: return it with an empty observation). If the
transition kind is not `collect` or the first input's name is not
`reviewer_result`, it returns the last capture observation (empty if none)
and nil. Otherwise it synthesizes a reviewer result from the first input's
subject hash and `paths()`, writes it as `reviewer-<round>.json` (round
from 0), and runs one counted **model-run** invocation in `Repo`:

```text
review capture-result --cwd <Repo> --lineage <argument lineage> --target <argument target> --expected-revision <argument expected-revision> --lens <argument lens> --order <argument order> --input <scratch path>
```

Selectors are not passed to the capture. A nonzero exit returns
`capture reviewer result: <firstLine(stderr)>` with an empty observation.
When the capture's trimmed stdout decodes as a closure whose `state` is
`correction_required`, it returns that observation and nil without another
read. After 8 rounds: `lens capture loop did not converge`. Synthesis and
scratch errors are returned unwrapped. `captureAllLensesFor` drops the
observation; `captureAllLenses(r)` passes no selectors.

`captureFinalEvidenceFor(r, selectors...)`: reads status (error returned);
returns nil when the kind is not `collect`; otherwise writes
`final-evidence.txt` with exactly
`go build ./... ok\ngo test ./... ok\nall packages passed\n` and runs one
counted, non-model invocation
`review capture-evidence --cwd <Repo> --lineage <arg> --target <arg> --expected-revision <arg> --outcome passed --input <path>`,
ignoring its result. `captureFinalEvidence(r)`: no selectors.

`rejectedThenRecaptureFor(r, lineage)`: reads status with B5's
`readAtomicReviewStatus(r, lineage)` (error returned). Unless the authority
lineage equals `lineage`, the kind is `collect`, there is at least one input
and the first is `reviewer_result`, it fails with
`expected an exact active-lineage reviewer-result collect transition`. It
then synthesizes a result with the subject hash and **no paths**, writes
`reviewer-rejected.json`, and runs the same capture-result argv as above
(counted, model run). Exit 0 fails with
`incomplete exact active-lineage reviewer inspection was accepted`; a
refusal continues with B5's `captureExactSelectedReviewerSlots(r, lineage, false)`
and returns its result.

### 3.7 Correction-plan continuation

`lastEventClosure` decodes `{"lineage_id", "state", "status_continuation":
{"operation", "arguments": [{"token"}]}}` (continuation is a pointer).

`correctionStatusFromLastEventCapture(r, capture) (statusEnvelope, bool, error)`:

1. Capture exit nonzero: `terminal reviewer capture failed: <firstLine(stderr)>`.
2. Trimmed stdout not a closure: `decode last-event closure: <json error>`.
3. `state` other than `correction_required`: zero envelope, false, nil; no
   invocation.
4. Blank lineage, missing continuation, or continuation operation other than
   `review.status`: `correction closure omitted its status continuation: %+v`
   of the closure.
5. Any empty token: `correction status continuation omitted an argument token`
   (checked before running anything).
6. One counted, non-model invocation in `Repo` of `review status` followed
   by the tokens in order (no `--cwd` added). Nonzero exit:
   `execute correction status continuation: <firstLine(stderr)>`.
7. Untrimmed stdout decoded: failure `decode correction status continuation: <json error>`.
   The envelope's `rawJSON` is set to the exact stdout.
8. Unless authority lineage equals the closure lineage, authority state is
   `correction_required` and reason code is `correction_plan_required`:
   `correction status continuation = authority=%+v transition=%+v, want lineage %q and correction_plan_required`.
9. Success: envelope, true, nil.

`rememberCorrectionStatusContinuation(r, lineage, status)` fails with
`correction status continuation omitted raw STATUS JSON` when `rawJSON` is
empty, else stores it in `Scratch[correctionPlanStatusContinuationKeyPrefix + lineage]`.
`readCorrectionPlanStatusContinuation(r, lineage)` returns the stored bytes
and true, or `""` and false; its error is always nil.

### 3.8 Printed commands

`splitPrintedCommandWords(line) ([]string, error)` reads the line rune by
rune into shell words:

- Outside quotes: space, tab, `\n`, `\r` end the current word (if one was
  started); `\` escapes the next rune and starts a word; `'` or `"` opens
  that quote and starts a word (so `''` yields one empty word); any other
  rune is literal and starts a word.
- Inside single quotes every rune is literal until the next `'`.
- Inside double quotes: `"` closes; `\` escapes the next rune: `\$`, `` \` ``,
  `\"` and `\\` yield the second rune, `\<newline>` yields nothing, and any
  other `\x` yields both runes; everything else is literal.
- An escaped newline outside quotes also yields nothing (line continuation).
- End of line: an open quote fails with
  `printed a command with an unterminated quote: %q` (the whole line), a
  pending escape with `printed a command with a trailing escape: %q`; both
  return a nil list. Otherwise the last started word is appended. The result
  is never nil on success (`[]` for a blank line).

For lines without double quotes and without backslash-newline the result is
identical to `cli.SplitPrintedCommandWords` (`cli-r4.md` 2.11), which is the
grammar the product emits (POSIX single quotes, `'\''` for an embedded
quote). The two differ on double quotes and backslash-newline (7.1).

`printedCommandArguments(command)`: split errors are returned unchanged;
no words: `carried no command to run`; first word not `lsh` (B1's
`productName`): `printed a command that starts with %q, not %q`; only
`lsh`: `printed a command that names no arguments: %q` (the raw command);
B1's `HasRunnableCommand(command)` false:
`printed a command that is not runnable as printed: %q`. Success: the words
after `lsh`.

`printedTransitionArguments(envelope)`: kind not `execute`:
`expected an execute transition, got %q`; otherwise the printed arguments
of `Execute.Command`, an error wrapped as
`execute transition for %q <error>` with the operation.
`runPrintedTransition(r, envelope)` runs them as one counted, non-model
invocation in `Repo`; `runPrintedTransitionAt(r, cwd, envelope)` in `cwd`.
Errors come before any invocation (a nil run is safe then). The verb is
never re-derived from the operation name.
`runNextTransitionVerbatim(r)` = `readStatus` then `runPrintedTransition`;
`executeNextTransitionVerbatim(r)` drops the observation.

### 3.9 Fixtures, builders and assertions

Git calls go through B2's `Sandbox.git` (untraced fixture work);
`initRepo` (B2) creates `main` with the bench identity and a `.gitignore`.

| Function | Effect |
|---|---|
| `baseRepo` | `initRepo(Repo)`; `README.md` = `# demo\n\nhello\n`; `add -A`; `commit -qm initial` |
| `withRemote` | `Remote = Home/demo-remote.git`; `init --bare -q <Remote>` (in Home); `remote add origin <Remote>`; `push -q -u origin HEAD` |
| `baseRepoWithRemote` | `baseRepo` then `withRemote` |
| `stageDocs(marker)` | `docs/<marker>.md` = `# <marker>\n\nplain prose, no executable content.\n`; `add -A` |
| `stageAuthCode` | `internal/auth/session.go` (content below); `add -A` |
| `stageOrdinaryCode` | `internal/format/text.go` and `internal/format/whitespace.go` (below); `add -A` |
| `stageLargeDocs` | `docs/chapter-<i>.md` for i 0..3: `# chapter <i>\n\n` + 300 lines `Paragraph <l> of chapter <i>, ordinary prose with no executable content.\n`; `add -A` |
| `commitStaged(message)` | `commit -qm <message>` |
| `pushHead` | `push -q origin HEAD` |
| `breakRemoteForIssue1890` | `remote set-url origin <Root>/missing-remote.git` |
| `addUnreachableRemoteForIssue1890` | `remote add backup <Root>/missing-remote.git` |
| `unbornRepo` | `Repo = Home/unborn`; `initRepo`; `main.go` = `package main\n\nfunc main() {\n\tprintln("hello")\n}\n`; `add -A` (no commit) |
| `compatBaseDiffCandidate` | `baseRepo`; `Scratch["compat-base"]` = B4 `gitOut(rev-parse HEAD)`; `checkout -q -b feature/change`; `feature.go` = `package feature\n\nfunc Compute(x int) int {\n\tif x > 10 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n`; `add -A`; `commit -qm "add a method"` |

`session.go`:
`package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != ""\n}\n`.
`text.go`:
`package format\n\n// Title upper-cases the first rune of a label.\nfunc Title(label string) string {\n\tif label == "" {\n\t\treturn label\n\t}\n\treturn strings.ToUpper(label[:1]) + label[1:]\n}\n`.
`whitespace.go`:
`package format\n\n// IsBlank reports whether a label contains no characters.\nfunc IsBlank(label string) bool {\n\treturn label == ""\n}\n`.
Each fixture returns the first error.

Builders and checks:

- `productArgs(parts...)`: an `Args` builder returning a new slice of
  `parts` followed by `--cwd <Repo>`; never errors.
- `rememberLineage(sandbox, observation)`: for the top-level string keys
  `lineage_id`, `target_identity`, `store_revision` of the stdout (B2's
  `envelopeString`), sets `Lineage`, `Target`, `Revision` respectively,
  each only when present as a string. Always nil.
- `issue1890PrePushArgs(baseRef)`: blank (trimmed) `Lineage` fails with
  `review start did not leave a lineage for the pre-push gate`; else
  `review validate --lineage <Lineage> --gate pre-push --base-ref <baseRef> --cwd <Repo>`.
- `assertIssue1890RemoteFailure`: passes when exit is nonzero and stderr
  contains `git ls-remote --heads origin main failed`; else
  `pre-push did not preserve the qualified ls-remote failure: <stderr>`.
- `assertIssue1890ValidRemoteWins`: passes on exit 0; else
  `pre-push did not use the valid advertised remote: <stderr>`.
- `compatDirectBaseDiffStartArgs(sandbox)`:
  `review start --cwd <Repo> --base-ref <Scratch["compat-base"]> --committed-only=true`.
- `compatAssertNamedRefusal(observation, what)`: exit 0 →
  `<what> succeeded, want an up-front refusal: <stdout>`; no
  `HasRunnableCommand(stdout + "\n" + stderr)` →
  ``<what> refused but named no runnable `lsh` continuation: stdout=%q stderr=%q``.
- `compatAssertNoRepositoryContext(_, observation)`: any argument equal to
  `--repository-context` or starting with `--repository-context=` →
  `capture used --repository-context (args %v); this journey must complete on --cwd alone`.

### 3.10 Journeys of the unit

Notation: steps in order as *name* — what it does. "start" means
`Requires startCapability, Args productArgs("review","start"), After rememberLineage`.
Every `Args` below ends with `--cwd <Repo>` (via `productArgs`). Exact
titles, sources, names, capabilities and argv are also pinned by
`contractB3Declarations` and the fixture outcomes by
`contractB3FixtureStates`.

**Live core journeys**

`j05-gate-without-any-review` — Title `#3417: lifecycle validation before review is informational and unmanaged`;
Source `#3417 removes ordinary-path receipt gates; delivery remains under repository policy`.
1. `fixture: repo` — `baseRepo`. 2. `fixture: stage docs` — `stageDocs("ungated")`.
3. `pre-commit validation is informational without a review` — `validateCapability`,
`review validate --gate pre-commit`, After = B6 `requireUnmanagedShippedGate(observation, "pre-commit")`.

`j10-invalid-flag-combination` — Title `Failure path: staged projection combined with a base ref`; Source `guide flow 13`.
1. `fixture: repo` — `baseRepo`. 2. `fixture: stage docs` — `stageDocs("ambiguous")`.
3. `start with staged projection and base ref` — inline capability verb
`review start`, flags `--projection --base-ref`;
`review start --projection staged --base-ref HEAD`; `AbortOnBlock`.

`j12-rejected-capture-then-recapture` — Title `#3587: an exact active-lineage reviewer result is rejected, then the full selected set recaptures`;
Source `#2614 under #3587: incomplete inspection coverage refuses on its exact active lineage, then an unordered complete manifest recaptures`.
1. `fixture: repo` — `baseRepo`. 2. `fixture: stage ordinary code` — `stageOrdinaryCode`.
3. `review start with an exact active lineage` — B5 `startNamedCapability`
(`review start`, `--cwd --lineage`), `review start --lineage rejected-capture-recapture`, After `rememberLineage`.
4. `exact active-lineage rejected capture then full selected-set recapture` — `captureResultCapability`,
Composite `rejectedThenRecaptureFor(r, rejectedRecaptureLineage)`.
5. `the final accepted capture exposes acknowledgement before the exact active-lineage transaction burns` —
`statusCapability`, Composite B5 `requireAtomicLineageAcknowledged(r, rejectedRecaptureLineage)`.

`j13-next-transition-runs-verbatim` — Title `Agent path: the printed transition executes exactly as printed`; Source `guide flow 11`.
1. `fixture: repo` — `baseRepo`. 2. `fixture: stage auth code` — `stageAuthCode`. 3. `review start` — start.
4. `capture every lens` — `captureResultCapability`, Composite `captureAllLenses`.
5. `run the printed transition verbatim` — `statusCapability`, Composite `executeNextTransitionVerbatim`.

`j14-abandon-needs-a-hand-built-token` — Title `Maintainer path: abandoning a non-terminal lineage binds its discarded work`; Source `review abandon contract`.
1. `fixture: repo`. 2. `fixture: stage high-risk code` — `stageAuthCode`. 3. `review start` — start.
4. `abandon a non-terminal lineage with its V2 binding` — `abandonCapability`, Composite `abandonNonTerminalLineage`.

`abandonNonTerminalLineage(r)`: one counted invocation `review status --cwd <Repo>`;
trimmed stdout decoded as B4's `authorityHead` (failure:
`parse review status: <json error> (stderr: <firstLine(stderr)>)`); unless it
lists exactly one entry: `review status listed %d authorities, want exactly one`.
Then two counted invocations whose results are ignored:
`review abandon --cwd <Repo> --lineage <entry lineage> --expected-revision <entry revision> --reason operator_disposition --actor bench`,
and the same followed by `--maintainer-authorization <B4 renderAbandonAuthorization(entry, "bench", "operator_disposition")>`.
Returns nil.

**Retired core journeys.** `coreJourneys()` also returns eleven journeys
that `Journeys()` removes because B6's retirement map names them; they
never run. In `coreJourneys()` order (live ones in brackets):
`j01-docs-happy-path`, `j03-kill-switch`, `j04-size-does-not-escalate`,
[`j05`], `j06-pre-push-after-publication`,
`j97-pre-push-preserves-ls-remote-failure`,
`j100-pre-push-unqualified-selector-ignores-unreachable-remote`,
`j07-disabled-with-stale-receipts`, `j08-finalize-without-reviewer-results`,
`j09-finalize-without-evidence`, [`j10`], `j11-unborn-head`, [`j12`],
[`j13`], [`j14`], `j85-review-parse-refusals-are-preflight`. Their data:

- j01: `baseRepoWithRemote`; `stageDocs("intro")`; start; finalize (`finalizeCapability`, After `rememberLineage`); validate post-apply, pre-commit; `commitStaged("docs: intro")`; validate pre-push.
- j03 (inline `untouched`): `baseRepo`; mode status/disable/status (`--json`); `stageDocs("switch")`; start without After; mode enable; start; finalize.
- j04: `baseRepo`; `stageLargeDocs`; start; finalize whose After is B6 `requirePendingApproval(sandbox.Lineage)` evaluated at check time.
- j06: `baseRepoWithRemote`; `stageDocs("published")`; start; finalize; pre-commit; `commitStaged("docs: published")`; pre-push; `pushHead`; pre-push with `AbortOnBlock`.
- j97: `baseRepoWithRemote`; `stageDocs("remote-failure")`; start; finalize; pre-commit; `commitStaged("docs: remote failure")`; `breakRemoteForIssue1890`; `validateBaseRefCapability` with `issue1890PrePushArgs("origin/main")`, After `assertIssue1890RemoteFailure`, `AbortOnBlock`.
- j100: same shape with `stageDocs("unqualified-remote-failure")`, `commitStaged("docs: unqualified remote failure")`, `addUnreachableRemoteForIssue1890`, `issue1890PrePushArgs("main")`, After `assertIssue1890ValidRemoteWins`.
- j07: `baseRepoWithRemote`; for `first` and `second`: `stageDocs`, start and finalize without After, `commitStaged("docs: <name>")`; mode disable; `stageDocs("third")`; `commitStaged("docs: third")`; pre-push `AbortOnBlock`.
- j08: `baseRepo`; `stageAuthCode`; start; finalize `AbortOnBlock`.
- j09: `baseRepo`; `stageAuthCode`; start; `captureAllLenses`; finalize `--captured-results=true` (`finalizeResultsCapability`); finalize `AbortOnBlock`.
- j11: `unbornRepo`; start; `captureAllLenses`; finalize `--captured-results=true`; `captureFinalEvidence` (`captureEvidenceCapability`); finalize `--captured-evidence=true` (`finalizeEvidenceCapability`).
- j85: `baseRepo`; composite `assertReviewParseRefusalsPreflight(run, "start", "committed-only")` (`startParseRefusalCapability`); composite with `"finalize", "captured-results"` (`finalizeParseRefusalCapability`).

`assertReviewParseRefusalsPreflight(run, operation, booleanFlag)` tries two
cases in order, each first negotiated then plain:

| Case | Extra args | Cause | Usage printed |
|---|---|---|---|
| `unknown flag` | `--unknown-<op>-flag` | `flag provided but not defined: -unknown-<op>-flag` | yes |
| `detached boolean` | `--<flag> true` | `boolean flag --<flag> takes --<flag> or --<flag>=true, not a separate value; got "true"` | no |

The argv is `review <op> [--contract lsh.review-integration/v2] <extra> --cwd <Repo>`
(B4's `productArgsFor`), one counted invocation each. Mode word:
`negotiated` or `plain`. Exit 0: `<op> <case> <mode> accepted a parser refusal`.
Negotiated: trimmed stdout decoded as `{code, phase, mutation_outcome, retry_safe, replayability, next_action, cause}`
(failure `decode <op> <case> <mode> envelope: <err> (stderr: <firstLine>)`), and it must be
`invalid_request`, `preflight`, `not_started`, true, `not_replayable`,
`correct_request`, the cause; else
`<op> <case> <mode> failure = code=%q phase=%q mutation_outcome=%q retry_safe=%t replayability=%q next_action=%q cause=%q`.
Plain: trimmed stderr must equal `Error: <cause>`
(`<op> <case> plain diagnostic = %q, want %q`) and whether stdout contains
`Usage: lsh review <op> [flags]` must match the table
(`<op> <case> plain usage %t, want %t`). After each attempt
`<Repo>/.git/lsh/defect-reports` must not exist:
`<op> <case> <mode> refusal wrote a defect report`, or for any other stat
error `inspect <op> <case> <mode> defect reports: <err>`.

**Transition axis.** `tr09-mode-flip-while-a-review-lineage-is-open` —
Title `Turn review off while a review lineage is open`; Source
`Standalone review mode changes preserve ordinary delivery`.
1. `fixture: repo with remote` — `baseRepoWithRemote`. 2. `fixture: stage docs` — `stageDocs("transition")`.
3. `start a review and leave it open` — start.
4. `turn review off with the lineage still open` — `modeCapability`, `review mode disable --scope clone`.
5. `review status still answers` — `statusCapability`, `review status`.
6. `and the delivery gate answers under ordinary policy` — `validateCapability`, `review validate --gate pre-commit`.

**Compatibility axis.**

`cw01-direct-start-refuses-uncompletable-base-diff` — Title
``Direct `review start --base-ref ... --committed-only` over a real candidate refuses up front and names the negotiated exit``;
Source `issue #2447: the direct route created a lineage no reviewer lens could ever capture a result against, because its own response type never carries repository_context and the negotiated facade never rediscovers a lineage it did not create`.
1. `fixture: base commit, feature branch, committed candidate` — `compatBaseDiffCandidate`.
2. `direct base-diff start refuses twice, identically, naming the negotiated form` — `startCapability`,
Composite `compatDirectBaseDiffRefusesTwice`: runs the direct start argv
(counted), checks it with `compatAssertNamedRefusal(…, "direct base-diff start with a real candidate")`,
runs it again, and unless exit, stdout and stderr are identical fails with
`repeating the identical refused start changed the result, which means the first attempt left something behind:\nfirst:  exit=%d stdout=%q stderr=%q\nsecond: exit=%d stdout=%q stderr=%q`.

`cw03-negotiated-start-then-direct-cwd-capture-completes` — Title
`#3587: a negotiated-started review closes on the final direct --cwd capture, never touching a repository-context handle`;
Source `review-ledger-contract.md: "Capture follows the native transition; opaque handles are cwd-independent and legacy bindings need --cwd"; #3587 makes that final capture the terminal event for direct/manual callers`.
1. `fixture: repo`. 2. `fixture: stage auth code` — `stageAuthCode`.
3. `negotiated review start, run verbatim from next-transition` — `statusCapability`, `executeNextTransitionVerbatim`.
4. `capture every lens directly via --cwd, never --repository-context; the last capture closes` — `captureResultCapability`, `compatCaptureAllLensesDirectCwd`.
5. `the direct final capture exposes acknowledgement before the negotiated lineage burns` — `statusCapability`, B5 `requireAtomicLineageAcknowledged(r, r.sandbox.Lineage)`.

`compatCaptureAllLensesDirectCwd(r)`: like the capture loop of 3.6 with
`readStatus` (no selectors), but it stops (nil) when there are no collect
inputs, names the scratch `compat-reviewer-<round>.json`, fails with
`direct --cwd capture-result failed: <full stderr>`, checks each capture
with `compatAssertNoRepositoryContext`, never stops on a
`correction_required` closure, and after 8 rounds fails with
`direct --cwd capture loop did not converge`.

`cw04-unbound-recovery-executes-without-agent-guess` — Title
`An unbound direct-route refusal emits and executes a negotiated recovery without an agent guess`;
Source `https://github.com/Gentleman-Programming/gentle-ai/issues/2885`.
1. `fixture: base commit, feature branch, committed candidate` — `compatBaseDiffCandidate`.
2. `extract and execute the exact unbound recovery without transport admission` — `startCapability`, `compatExecuteUnboundRecovery`:
runs the direct start argv (counted) and checks it with
`compatAssertNamedRefusal(…, "unbound direct base-diff start")`; in
`stdout + "\n" + stderr` finds the first ``` `lsh review start ``` (missing:
`direct refusal named no backtick-delimited review start command: %q` of the
combined text); the command is the text after that backtick up to the next
backtick (none: `direct refusal did not close its recovery command: %q`);
a command containing `--agent` or `<your-runtime-identity>` fails with
`unbound recovery guessed a runtime identity: %q`; `printedCommandArguments`
errors are returned unchanged; the argv runs as one counted invocation;
nonzero exit: `exact printed recovery command failed: exit=%d stdout=%q stderr=%q`;
output containing `review_transport_capability_unsupported`:
`unbound recovery reached transport admission: stdout=%q stderr=%q`.

All journeys of this unit carry inline `Review: reviewOptedIn` except j03
(`reviewUntouched`); the map (core) and `RegisterAxis` (axes) decide the
effective value.

## 4. Invariants

- The live corpus is exactly the 27 IDs of 3.1 in that order; the manifest
  is their sorted list.
- Every journey of `Journeys()` and of every registered axis passes B2's
  `validateCorpus`; every registered axis passes `validateAxes` against the
  core.
- Axes stay opt-in: `selectAxes("")` selects none, and an unknown name is an
  error, never a fallback.
- Both registered axes are black-box: their journeys touch the product only
  through the CLI.
- A printed transition runs exactly the printed bytes; the corpus never
  assembles a command the product did not print.
- Status reads and evidence captures are not model runs; every reviewer
  capture is.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b3-spec/`), counting identifiers
declared in the seven unit files and used in other files of the module
(tests included, `bench_b3_contract_test.go` not yet present). **93
identifiers flow out, 90 flow in.** Fields of `statusEnvelope`'s anonymous
structs count as separate identifiers.

### 5.1 Identifiers the unit defines and others use

```go
// journeys.go
type statusEnvelope struct { /* 2.1; all exported fields are used outside */ }
func (e statusEnvelope) argument(name string) string
func (e statusEnvelope) executeArgument(name string) string
func (e statusEnvelope) paths() []string
var statusCapability, captureResultCapability, captureEvidenceCapability, startCapability,
	finalizeCapability, finalizeResultsCapability, finalizeEvidenceCapability,
	validateCapability, modeCapability, abandonCapability *Capability
func readStatus(r *journeyRun) (statusEnvelope, error)
func readStatusFor(r *journeyRun, selectors ...string) (statusEnvelope, error)
func readStatusForContract(r *journeyRun, contract string, selectors ...string) (statusEnvelope, error)
func synthesizeReviewerResult(subjectHash string, paths []string) ([]byte, error)
func writeScratch(sandbox *Sandbox, name string, content []byte) (string, error)
func captureAllLenses(r *journeyRun) error
func captureAllLensesFor(r *journeyRun, selectors ...string) error
func captureAllLensesWithLastCaptureFor(r *journeyRun, selectors ...string) (Observation, error)
const correctionPlanStatusContinuationKeyPrefix = "last-event-correction-plan-status:"
func correctionStatusFromLastEventCapture(r *journeyRun, capture Observation) (statusEnvelope, bool, error)
func rememberCorrectionStatusContinuation(r *journeyRun, lineage string, status statusEnvelope) error
func readCorrectionPlanStatusContinuation(r *journeyRun, lineage string) (string, bool, error)
func captureFinalEvidence(r *journeyRun) error
func captureFinalEvidenceFor(r *journeyRun, selectors ...string) error
func runPrintedTransition(r *journeyRun, envelope statusEnvelope) (Observation, error)
func runPrintedTransitionAt(r *journeyRun, cwd string, envelope statusEnvelope) (Observation, error)
func printedCommandArguments(command string) ([]string, error)
func baseRepo(sandbox *Sandbox) error
func withRemote(sandbox *Sandbox) error
func baseRepoWithRemote(sandbox *Sandbox) error
func stageDocs(marker string) func(*Sandbox) error
func stageAuthCode(sandbox *Sandbox) error
func stageOrdinaryCode(sandbox *Sandbox) error
func commitStaged(message string) func(*Sandbox) error
func productArgs(parts ...string) func(*Sandbox) ([]string, error)
func rememberLineage(sandbox *Sandbox, observation Observation) error
func Journeys() []Journey
func coreJourneys() []Journey
func abandonNonTerminalLineage(r *journeyRun) error

// journeys_review_helpers.go
func proveJSON(sandbox *Sandbox, target any, args ...string) error

// axis.go
type Axis struct { Name, Title string; BlackBox bool; Properties []string; Review ReviewPrecondition; Journeys func() []Journey }
var registeredAxes []Axis
func Axes() []Axis
func axisNames() []string
func selectAxes(value string) ([]Axis, error)
func validateAxes(axes []Axis, core []Journey) error
type AxisRecord struct { Name, Title string; BlackBox bool; Properties, JourneyIDs []string }
func axisRecord(axis Axis, journeys []Journey) AxisRecord

// axis_compatibility.go, journeys_transition.go
const compatibilityAxis = "compatibility"
func compatAssertNamedRefusal(observation Observation, what string) error
func compatAssertNoRepositoryContext(_ *Sandbox, observation Observation) error
func transitionJourneys() []Journey
```

Users by unit. **B1** (`metrics.go`): `AxisRecord`. **B2** (`main.go`,
`report.go`): `Journeys`, `Axis.Name`/`Journeys`, `axisNames`, `selectAxes`,
`validateAxes`, `axisRecord`, `AxisRecord` fields. **B4** (`journeys_edge.go`,
`journeys_review_recovery.go`, `journeys_zero_delta.go`,
`journeys_lens_context_budget.go`, `journeys_wave5.go`, `journeys_issue3772/3776.go`,
`journeys_stop_hook.go`): fixtures, `productArgs`, `rememberLineage`, the
capabilities, `captureAllLenses`, `captureFinalEvidence`,
`abandonNonTerminalLineage`, `writeScratch`, `readStatusForContract`,
`printedCommandArguments`, `statusEnvelope`. **B5** (`journeys_wave1.go`,
`journeys_wave3.go`): nearly every helper, including the correction
continuation functions, `withRemote`, `readStatus`,
`captureAllLensesWithLastCaptureFor`, `runPrintedTransitionAt`.
**B6** (`journeys_atomic_review.go`, `journeys_capture_evidence_v5.go`,
`journeys_capture_result_dry_run.go`, `journeys_finding_id_prefix.go`,
`journeys_frozen_lineage_resume.go`, `journeys_scope_changed_fixture.go`):
`statusEnvelope` (including `NextTransition.Continuation`), capture and
status helpers, `stageOrdinaryCode`. **B7** (`store_record.go`,
`journeys_issue1800/2879/2995.go`): `proveJSON` (its only user),
`baseRepo`, `productArgs`, capabilities. **B8**: fixtures, status, capture
and printed-transition helpers. Tests: `axis_test.go`,
`axis_compatibility_test.go`, `journeys_transition_test.go`,
`journeys_manifest_test.go`, `journeys_id_collision_test.go` (`coreJourneys`),
`journeys_printed_command_test.go` (`printedCommandArguments`,
`runPrintedTransition`, `statusEnvelope`), `journeys_wave1_test.go`
(correction continuation, `correctionPlanStatusContinuationKeyPrefix`),
`journeys_atomic_review_test.go` and `journeys_review_authority_test.go`
(`Journeys`, `Axes`), `classify_test.go` (`Journeys`, `productArgs`),
`bench_b1_contract_test.go`, `bench_b2_contract_test.go` (`Axis`,
`AxisRecord`, `registeredAxes`, `selectAxes`, `axisNames`).

Not used outside the unit by production code or older tests: `RegisterAxis`,
`declareCoreJourneyReviewModes`, `declareAxisJourneyReviewMode`,
`coreJourneyReviewModes`, `lastEventClosure`, `rejectedThenRecaptureFor`,
`executeNextTransitionVerbatim`, `runNextTransitionVerbatim`,
`printedTransitionArguments`, `splitPrintedCommandWords`,
`stageLargeDocs`, `pushHead`, the issue 1890 helpers, `unbornRepo`,
`assertReviewParseRefusalsPreflight`, `startParseRefusalCapability`,
`finalizeParseRefusalCapability`, `validateBaseRefCapability`,
`rejectedRecaptureLineage`, `transitionAxis`, `compatibilityJourneys`,
`compatibilityRuntimeIdentityJourneys`, `compatBaseDiffCandidate`,
`compatDirectBaseDiffStartArgs`, `compatDirectBaseDiffRefusesTwice`,
`compatCaptureAllLensesDirectCwd`, `compatExecuteUnboundRecovery`.
**`bench_b3_contract_test.go` refers to all of these** (and to every name in
5.1): keep the names and signatures or update that test in the same change.
The contract test does not use the unexported `rawJSON` field directly.

### 5.2 Identifiers the unit uses from the rest of the module

- B1: `Observation` (`Args`, `ExitCode`, `Stdout`, `Stderr`),
  `HasRunnableCommand`, `firstLine`, `productName`.
- B2: `Sandbox` (`Home`, `Lineage`, `Remote`, `Repo`, `Revision`, `Root`,
  `Scratch`, `Target`; methods `git`, `initRepo`, `write`, `readBack`),
  `journeyRun` (`sandbox`; `run`, `runAt`), `Journey`, `Step` (`Name`,
  `Fixture`, `Requires`, `Args`, `Composite`, `After`, `AbortOnBlock`),
  `Capability` (`Verb`, `Flags`), `ReviewPrecondition`, `reviewOptedIn`,
  `reviewUntouched`, `envelopeString`.
- B4 (`journeys_edge.go`): `edgeJourneys`, `gitOut`, `productArgsFor`,
  `authorityHead` (`Entries`), `authorityEntry` (`LineageID`, `Revision`),
  `renderAbandonAuthorization`; also the journey constructors of B4's files.
- B5 (`journeys_wave1.go`, `journeys_wave3.go`): `reviewContractV2`,
  `startNamedCapability`, `readAtomicReviewStatus`,
  `captureExactSelectedReviewerSlots`, `requireAtomicLineageAcknowledged`,
  `waveOneJourneys`, `waveThreeJourneys`.
- B6 (`journeys_atomic_review.go`): `removeRetiredAtomicJourneys`,
  `requirePendingApproval`, `requireUnmanagedShippedGate`,
  `atomicReviewJourneys`, and the constructors of B6's other files.
- B7, B8: their journey constructors (listed in 3.1).

### 5.3 File names and build tags

No file carries a build constraint. No test reads a B3 file by name, so file
names are free, but the axis files should stay separate so deleting an axis
file removes the axis whole (the seam's stated property;
`axis_compatibility_test.go` documents `rm bench/axis_compatibility*.go`).

### 5.4 Names declared by test files

Non-test code must not declare: names starting with `contractB3`,
`contractB2`, `contractB1`, any `Test…` name, `withAxes`, `stubAxis`,
`journeySource`, `journeySources`, `journeyIDOwner`, `journeyIDCollisions`,
`updateJourneyManifest`, `journeyManifestPath`, `allDeclaredJourneys`,
`correctionPlanStatusJSON`, `correctionPlanStatusTestRun`,
`rememberCorrectionPlanStatusForTest`, and the lists in `bench-b1.md` 5.4
and `bench-b2.md` 5.4.

### 5.5 Documents and other modules

- `cli-r4.md` requires the splitter to keep the grammar of
  `cli.SplitPrintedCommandWords` (see 7.1 for where it does not).
- The `lsh-bench` skill (`skills/lsh-bench/SKILL.md`, installed copy
  `internal/assets/skills/lsh-bench/SKILL.md`, spec
  `docs/specs/prompts/skills/lsh-bench.md`) cites `validateCorpus` (B2),
  `reviewOptedIn`/`reviewUntouched` and the
  `-update-journey-manifest` command; `CLAUDE.md` cites the latter too.
- `README.md` documents the "Opt-in axes" seam.

## 6. Tests

Existing tests that cover B3:

| Test file | What of B3 | Superseded by the contract test? |
|---|---|---|
| `journeys_manifest_test.go` | `Journeys()` IDs vs the manifest; the `-update-journey-manifest` regeneration | No: keep. It owns the regeneration flag the skill documents. The contract test also pins order and modes. |
| `journeys_id_collision_test.go` | ID and numeric-prefix uniqueness across files; `coreJourneys` | No: corpus-wide, spans B3 to B8. |
| `axis_test.go` | `selectAxes`, `validateAxes`, registered axes pass validation; `sortJourneys` (B1) | Yes for its B3 tests; keep `TestSortJourneysKeepsTheCoreAndTheAxesApart` (B1) and the `withAxes`/`stubAxis` helpers. |
| `journeys_printed_command_test.go` | `printedCommandArguments`, `runPrintedTransition`; dead execute transitions (B1) | Yes for the first two tests; the two `DeadExecuteTransitions` tests belong to B1. |
| `journeys_transition_test.go` | tr09 registered | Yes. |
| `axis_compatibility_test.go` | compatibility axis declarations, `compatAssertNamedRefusal`, `compatAssertNoRepositoryContext` | Yes. |
| `journeys_wave1_test.go` | correction continuation keeps exact raw STATUS bytes | Partly: the B3 half is superseded; the file mainly tests B5. |
| `journeys_atomic_review_test.go`, `journeys_review_authority_test.go` | declarations of the whole corpus via `Journeys()`/`Axes()` | No: B6 and B5 pins. |

Added: `bench/bench_b3_contract_test.go`, 34 tests (`TestContractB3…`). A
scripted shell stand-in replaces the binary (it answers the n-th invocation
with a scripted stdout, stderr and exit code and records its working
directory), so argv, order, cwd, counting and model-run marks are observed
through `journeyRun`'s accumulator. Coverage: the constants and the 13
capabilities; `Journeys()` order and modes, freshness and the manifest; the
full review-mode map and both stamping functions; every journey of the unit
field by field with each `Args` evaluated (`contractB3Declarations`); every
journey's fixtures run against real git with the resulting repository pinned
(`contractB3FixtureStates`); exact fixture file contents, remotes, upstream,
push, unborn repo and the compat base; `productArgs`; `rememberLineage`;
the issue 1890 helpers; which steps run `rememberLineage` and that the j05,
j04, j97, j100 After checks equal their named functions; the registered axes
with their exact properties; `RegisterAxis`, `Axes`, `selectAxes`,
`validateAxes` (every message and its order), `axisRecord` and its JSON; the
splitter (shared and bench-only grammar); `printedCommandArguments` and
printed-transition errors, cwd and counting; envelope decoding and helpers;
reviewer-result bytes; `writeScratch`; `proveJSON` (uncounted); status
reads; both capture loops, evidence capture, the correction continuation
(every branch); j13/cw03 verbatim drives; j12 rejected capture; j14
abandon; j85 parse refusals; the three compat composites (every message).

### Not pinned by a test

- Real journeys against a built `lsh` (the partition's per-unit driven run:
  `lsh-bench run --binary <lsh> --only <ids>`, and `--axis compatibility,transition`).
- The success path of `rejectedThenRecaptureFor` and the acknowledgement
  checks beyond their first STATUS read (they continue in B5's helpers).
- The `%+v` text of `correctionStatusFromLastEventCapture`'s closure and
  mismatch errors when they contain pointers (only nil-pointer forms and
  prefixes are pinned).
- The panic on a `collect` transition with no inputs in the capture loop
  (7.3).
- Concurrent or repeated `RegisterAxis` calls with equal names (sort order of
  ties).
- Write failures of fixtures other than through git errors.

## 7. Defects and oddities (pinned as-is)

1. **The splitter is not the CLI grammar.** `cli.SplitPrintedCommandWords`
   treats `"` as a literal rune and keeps `\<newline>` as a newline; the
   bench copy parses double quotes with POSIX backslash rules and drops
   `\<newline>`. So `"a b"` is one word here and two there, `x"y` is an
   unterminated quote here and a word there. They agree on everything the
   product actually emits (single quotes only), which is why no journey
   notices. `cli-r4.md`'s "must stay identical" is not true today.
2. **Most of `coreJourneys()` is dead data.** Eleven of its sixteen journeys
   are removed by `Journeys()`, so their helpers (issue 1890,
   `assertReviewParseRefusalsPreflight`, `stageLargeDocs`, `unbornRepo`,
   `pushHead`, three capabilities) run only in tests. 48 of the 75
   review-mode entries name journeys that no longer exist.
3. **`captureAllLensesWithLastCaptureFor` indexes the first input without a
   length check**: a `collect` transition with no inputs panics. The compat
   loop checks the length.
4. **The two capture loops differ**: the core loop stops on a
   `correction_required` closure and reports `firstLine(stderr)`; the compat
   loop never stops on a closure and reports the whole stderr.
5. **Inline `Review` values are ignored**: the core map and `RegisterAxis`
   overwrite them; a core journey missing from the map becomes undeclared.
6. **Reviewer results reverse the path list** on purpose (j12's
   "unordered complete manifest"), and `rejectedThenRecaptureFor` sends no
   paths at all.
7. **Status reads ignore the exit code**; only JSON decoding decides.
   `captureFinalEvidence*` and `abandonNonTerminalLineage` ignore the
   results of their product calls entirely.
8. **`selectAxes` treats `all` as a name when combined**, and keeps duplicate
   names, so `--axis a,a` would run an axis twice.
9. **`compatAssertNoRepositoryContext` can never fire in the journey**: the
   loop builds the argv itself without that flag.
10. **`readStatusForContract` decodes trimmed stdout, the correction
    continuation decodes it untrimmed** (to keep the raw bytes).
11. **`stageOrdinaryCode` writes Go that does not compile** (`strings` is not
    imported in `text.go`); only its paths matter to the journeys.
12. **`compatBaseDiffCandidate` joins `Repo + "/feature.go"`** with a string
    instead of `filepath.Join`; harmless on macOS.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/axis_compatibility_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |
| `bench/axis_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |
| `bench/classify_test.go` | deleted; rewritten as `bench/classifier_recorded_bytes_test.go`, `bench/classifier_rule_gaps_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_transition_test.go` | deleted; its tests are covered by the bench contract tests (`bench-tests-t1.md`) |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestSortJourneysKeepsTheCoreAndTheAxesApart`.
