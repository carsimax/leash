# Module `bench`, unit B6: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `journeys_atomic_review.go`,
`journeys_capture_evidence_v5.go`, `journeys_capture_result_dry_run.go`,
`journeys_finding_id_prefix.go`, `journeys_frozen_lineage_resume.go`,
`journeys_scope_changed_fixture.go` (1,519 lines). The rest of the package
(B1 to B5, B7, B8, see `docs/specs/go/bench-partition.md`) is not part of the
unit and must keep compiling against it; section 5 lists that seam.

## 1. Purpose

The unit holds the map that retires the pre-#3417 review journeys and the
filter `Journeys()` applies with it, the atomic burn journey j111, the v5
capture-evidence descriptor journeys (j66, j67, j95), the capture-result dry
run (j77), the finding-ID prefix journey (j78), the frozen-lineage resume
journey (j90) and the scope-changed four-lens journey (j76), plus a few
checks other units reuse. Only j111, j77 and j78 survive the map into
`Journeys()`; the other five are built and then dropped (7.2).

| Surface | Entry points | What it does |
|---|---|---|
| retirement | `retiredAtomicJourneyReplacements`, `removeRetiredAtomicJourneys` | the retired-ID map and the filter B3's `Journeys()` applies |
| journey constructors | `atomicReviewJourneys`, `captureEvidenceDescriptorJourneys`, `captureResultDryRunJourneys`, `findingIDPrefixJourneys`, `frozenLineageResumeJourneys`, `scopeChangedFixtureJourneys` | the journeys B3's `Journeys()` concatenates |
| shared checks | `requirePendingApproval`, `requireUnmanagedShippedGate`, `frozenAuthorityInventory` | used by B3, B7, B8 |
| shared fixture | `stageCaptureEvidenceDescriptorCorrection` | used by B5 |
| j111 drive | `atomicBurnLineageFor`, `startAtomicBurnFromSelectorlessStatus`, `captureAtomicBurnReviewerSlots`, `requireAllUnmanagedShippedGates`, `requireAtomicBurnSelectorlessStatusTerminal`, `requireExplicitAtomicFourLensStatusFor` | multi-invocation steps |
| descriptor drives | `finalizeV5NormalReview`, `captureV5NormalEvidenceDescriptor`, `captureV5CorrectionEvidenceDescriptor(For)`, `captureJ95Evidence`, `executeV5CaptureEvidenceDescriptor`, `captureEvidenceDescriptorArguments`, `completeV5DescriptorCorrection`, `completeJ95Correction`, `completeBurnedV5DescriptorCorrectionFor`, `completeV5DescriptorCorrectionFor`, `inspectJ95CorrectedCandidate` | j66, j67, j95 |
| dry run | `exerciseCaptureResultDryRun`, `readCaptureResultDryRunStatus` | j77 |
| finding IDs | `rememberFindingIDPrefixes`, `captureDisclosedFindingIDPrefixes` | j78 |
| frozen lineage | `frozenLineageStatus`, `frozenLineageSelectedStatus`, `requireFrozenReviewerBinding`, `requireSameFrozenBinding`, `captureFrozenReviewerResult`, `startFrozenLineageWithConsent`, `exerciseFrozenLineageResume` | j90 |
| scope changed | `scopeChangedFixtureBinding` (method `equals`), `scopeChangedFixtureStatus`, `scopeChangedFixtureNextBinding`, `scopeChangedFixtureBindingKey`, `requireScopeChangedFixtureFourLensSlots`, `scopeChangedFixturePayload`, `captureScopeChangedFixtureResult`, `requireScopeChangedFixtureCapture`, `captureScopeChangedFixturePredecessor`, `applyScopeChangedFixtureCorrection`, `recoverScopeChangedFixtureSuccessor`, `assertScopeChangedFixtureSlotUnconsumed`, `rejectScopeChangedFixtureNegativeControls`, `captureScopeChangedFixtureSuccessor` | j76 |
| capabilities | 4 `*Capability` vars | the CLI surface each step declares |

Dependencies: standard library only (`bytes`, `encoding/json`, `errors`,
`fmt`, `io/fs`, `os`, `path/filepath`, `reflect`, `strconv`, `strings`).
Everything else comes from B1 to B5 (5.2).

### 1.1 Constants and fixed values

All constants are untyped strings.

| Name | Value |
|---|---|
| `captureEvidenceDescriptorNormalLineage` | `capture-evidence-v5-normal` |
| `captureEvidenceDescriptorCorrectionLineage` | `capture-evidence-v5-correction` |
| `targetedInspectionLineage` | `targeted-validator-inspection` |
| `statusSchemaV6` | `lsh.review-integration.status/v6` (never read, 7.4) |
| `statusSchemaV9` | `lsh.review-integration.status/v9` |
| `verificationEvidenceSchemaV1` | `https://lsh.dev/schema/review/verification-evidence/v1` |
| `verificationEvidenceRecordSchemaV2` | `lsh.review-verification-evidence/v2` |
| `captureResultDryRunLineage` | `capture-result-dry-run` |
| `findingIDPrefixScratchKey` | `finding-id-prefix:` |
| `findingIDPrefixLineage` | `finding-id-prefix-discovery` |
| `frozenLineageTracked` | `internal/frozen.go` |
| `frozenLineageUntracked` | `docs/frozen-input.txt` |
| `frozenLineageDrift` | `docs/live-drift.txt` |
| `frozenLineageSource` | `package frozen\n\nfunc Value() int { return 1 }\n` |
| `frozenLineageChanged` | `package frozen\n\nfunc Value() int { return 2 }\n` |
| `scopeChangedFixturePredecessor` | `issue-2618-high-risk-predecessor` |
| `scopeChangedFixtureSuccessor` | `issue-2618-scope-changed-successor` |

`scopeChangedFixtureLenses` is a `[]string` var, in this order:
`review-risk`, `review-resilience`, `review-readability`,
`review-reliability`. (B5's canonical order puts resilience second as well.)

The unit also uses B5's `atomicBurnInitialKey` (`atomic-burn-initial-binding`).

### 1.2 Capability declarations

Every one is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `captureEvidenceDescriptorCapability` | `review capture-evidence` | `--repository-context --lineage --target --expected-revision --outcome --input` |
| `targetedInspectionCapability` | `review inspect-candidate` | `--repository-context --lineage --target --expected-revision --purpose --request-hash --operation --path-index --side` |
| `frozenLineageStatusCapability` | `review status` | `--cwd --contract --agent --lineage --next-transition --untracked-scope --expected-untracked-inventory --intended-untracked` |
| `scopeChangedFixtureCaptureCapability` | `review capture-result` | `--repository-context --lineage --target --expected-revision --lens --order --input` |

`frozenLineageStatusCapability` is the eight-flag capability that B4
(`journeys_lens_context_budget.go`) and B8 (`journeys_repository_context.go`)
also declare; steps must reference this var itself, not a copy.

### 1.3 The retirement map

`retiredAtomicJourneyReplacements` is a `map[string]string` from a retired
journey ID to the live journey that replaces its evidence. It has exactly 56
entries:

Replaced by `j111-approved-transaction-burns-and-shipped-gates-are-unmanaged`
(35): `j01-docs-happy-path`, `j06-pre-push-after-publication`,
`j07-disabled-with-stale-receipts`, `j32-recovery-of-a-recovery`,
`j33-escalate-then-recover`,
`j43-recovery-guard-rails-as-an-operator-meets-them`,
`j44-corrected-current-changes-delivery`,
`j45-completed-final-verification-retry`,
`j46-correction-required-staged-recovery`,
`j48-recovered-workspace-preserves-full-candidate-scope`,
`j50-candidate-decline-denies-generically-then-disabled`,
`j61-pre-pr-multi-segment-delivery-denies-without-composition`,
`j65-selectorless-committed-correction-continuation`,
`j76-scope-changed-four-lens-successor`,
`j82-reviewed-superset-pre-push-allows-unpublished-subset`,
`j83-pre-pr-moving-advertised-base-binds-merge-base`,
`j86-approved-base-diff-local-parent-merge-preserves-approved-receipt`,
`j90-explicit-frozen-reviewing-lineage-resumes-after-drift`,
`j94-escalated-changed-scope-negotiates-recovery`,
`j97-pre-push-preserves-ls-remote-failure`,
`j100-pre-push-unqualified-selector-ignores-unreachable-remote`,
`j03-kill-switch`, `j04-size-does-not-escalate`,
`j30-kill-switch-flipped-mid-review`, `j35-correction-budget-exactly-zero`,
`j67-v5-capture-evidence-correction-descriptor-executes`,
`j91-audited-abandon-preplan-over-budget-correction`,
`j95-targeted-validator-inspects-provider-bound-corrected-tree`,
`j47-disabled-mode-archives-discovered-scope-changed-authority`,
`j49-status-without-cwd-honors-kill-switch`,
`j96-sdd-same-parent-repository-edit-authority`,
`j107-sdd-approved-active-change-allows-shared-openspec-scaffolding`,
`j128-historical-verification-does-not-block-apply`,
`j108-sdd-post-review-verify-report-is-natively-bound`,
`j109-sdd-legacy-post-review-report-requires-current-attestation`.

Replaced by `j114-last-reviewer-capture-closes-and-burns` (18):
`j08-finalize-without-reviewer-results`, `j09-finalize-without-evidence`,
`j16-detached-head`, `j18-space-and-non-ascii-path`,
`j19-submodule-gitlink`, `j20-symlink-candidate`, `j21-mode-only-change`,
`j22-pure-rename`, `j23-deletion-only`, `j24-empty-file`,
`j25-no-trailing-newline`, `j26-crlf-content`, `j27-merge-in-progress`,
`j28-rebase-in-progress`, `j29-cherry-pick-in-progress`,
`j66-v5-capture-evidence-descriptors-execute`,
`j85-review-parse-refusals-are-preflight`,
`j99-issue-2906-finalize-missing-contract`.

Replaced by `j59-current-status-and-start-ignore-sibling-worktree-transaction`
(2): `j15-linked-worktree`, `j98-sdd-flat-root-spec-is-discovered`.

Replaced by `j110-untracked-terminal-burn-and-unmanaged-staged-validation`
(1): `j11-unborn-head` (j110 exists nowhere, 7.2).

Source comments may group the entries (the original groups the #3417
receipt and gate journeys, then the #3587 FINALIZE/evidence/retry journeys
with a comment that #3587 removed that public path); grouping and order are
free.

## 2. Formats

### 2.1 Decoded subsets

Every product output is decoded through an ad hoc struct or one of B3's and
B5's types. Field names and order show in `%+v` messages, so they are part of
the contract. Unknown JSON fields are ignored.

```go
// requirePendingApproval
struct {
	Action      string `json:"action"`
	LineageID   string `json:"lineage_id"`
	State       string `json:"state"`
	ReceiptPath string `json:"receipt_path"`
}

// requireUnmanagedShippedGate
struct {
	Result   string         `json:"result"`
	Allowed  bool           `json:"allowed"`
	Delivery string         `json:"delivery"`
	Context  map[string]any `json:"context"`
}

// executeV5CaptureEvidenceDescriptor: the verification-evidence record
struct {
	Schema            string `json:"schema"`
	Version           int    `json:"version"`
	LineageID         string `json:"lineage_id"`
	AuthorityRevision string `json:"authority_revision"`
	TargetIdentity    string `json:"target_identity"`
	Outcome           string `json:"outcome"`
	RawPayloadSHA256  string `json:"raw_payload_sha256"`
	RawPayloadBytes   int64  `json:"raw_payload_bytes"`
	RecordDigest      string `json:"record_digest"`
}

// rememberFindingIDPrefixes: the review start result
struct {
	LensBindings []struct {
		Lens            string `json:"lens"`
		FindingIDPrefix string `json:"finding_id_prefix"`
	} `json:"lens_bindings"`
}

// captureDisclosedFindingIDPrefixes: each capture result
struct {
	Schema            string `json:"schema"`
	Operation         string `json:"operation"`
	LineageID         string `json:"lineage_id"`
	State             string `json:"state"`
	AdmissionDecision string `json:"admission_decision"`
}

// requireFrozenReviewerBinding: the "frozen" and "projection" members
struct {
	Tier                 string `json:"tier"`
	OriginalChangedLines int    `json:"original_changed_lines"`
	CorrectionBudget     int    `json:"correction_budget"`
}
struct {
	BaseTree               string   `json:"base_tree"`
	InitialReviewTree      string   `json:"initial_review_tree"`
	CurrentCandidateTree   string   `json:"current_candidate_tree"`
	Paths                  []string `json:"paths"`
	IntendedUntracked      []string `json:"intended_untracked"`
	IntendedUntrackedProof string   `json:"intended_untracked_proof"`
}

// exerciseFrozenLineageResume: the "receipt" member
struct {
	Status string `json:"status"`
}

// requireScopeChangedFixtureCapture
struct {
	AdmissionDecision string `json:"admission_decision"`
}

// the j76 binding, a named type with one method
type scopeChangedFixtureBinding struct {
	lens     string
	subject  string
	context  string
	lineage  string
	target   string
	revision string
	order    string
	paths    []string
}
```

The capture-result dry-run response is decoded into a `map[string]any`
(3.5). STATUS reads use B3's `statusEnvelope`, B5's `waveCorrectionStatus`
and, for the frozen drive, a `map[string]json.RawMessage` of the same bytes.

### 2.2 Files written under the sandbox root

All through B3's `writeScratch` (the sandbox `Root` joined with the name,
mode 0644). JSON objects are written with `encoding/json`, so keys are
sorted and there is no whitespace.

| Name | Written by | Content |
|---|---|---|
| `normal-v5-evidence.txt` | j66 capture | `go test ./... passed\nraw verification evidence\n` |
| `correction-v5-evidence.txt` | j67 and j95 capture | the same text |
| `v5-targeted-validation.json` | j67/j95 completion | 2.3, then `\n` |
| `j95-validation.json` | j95 inspection | 2.3 with j95's evidence lines, no trailing newline |
| `dry-run-invalid.json` | j77 | B3's synthesized result for the subject with no paths |
| `dry-run-valid.json` | j77 | B3's synthesized result for the subject and the envelope `paths()` |
| `mapped-reviewer-<round>.json` | j78, round 0 to 3 | 2.4 |
| `frozen-reviewer.json` | j90 | B3's synthesized result for the slot |
| `frozen-evidence.txt` | j90 | `focused verification passed\n` |
| `predecessor-<i>.json`, `successor-<i>.json` | j76, i = lens index | 2.5 |
| `malformed-successor.json` | j76 | the single byte `{` |
| `unbound-successor.json` | j76 | 2.5 with subject `sha256:` plus 64 `0`s |

B5's `captureAtomicReviewerSlotsWithTerminalVerifier` and
`captureExactSelectedReviewerSlots` write their own files
(`atomic-reviewer-<n>.json`, `exact-selected-reviewer-<n>.json`).

### 2.3 Targeted validation payload

An object with exactly these members (shown in the sorted order the encoder
writes):

```json
{"correction_regression":{"evidence":["targeted regression check passed"],"passed":true},
 "correction_target_identity":"<validation_request.correction_target_identity>",
 "follow_ups":[],
 "original_criteria":{"evidence":["original acceptance check passed"],"passed":true},
 "targeted_validation_request_hash":"<validation_request.request_hash>"}
```

j95's inspection writes the same shape with the evidence lines
`regression passed` and `acceptance passed`.

### 2.4 Mapped finding-ID reviewer payload (j78)

```json
{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],
 "findings":[{"claim":"the mapped finding ID reaches native admission","id":"<prefix>bench-<round+1>",
   "location":"<first path>:1","proof_refs":["<first path>:1"],"severity":"WARNING"}],
 "inspection":{"paths":[<envelope paths() in order>],"status":"completed"},
 "subject_hash":"<first collect input subject hash>"}
```

### 2.5 Scope-changed reviewer payload (j76)

```json
{"evidence":["inspected the complete frozen candidate scope named by the capture binding"],
 "findings":[<the critical finding, or nothing>],
 "inspection":{"paths":<paths as given, null when nil>,"status":"completed"},
 "lens":"<lens form>","subject_hash":"<binding subject>"}
```

The critical finding is
`{"causal_disposition":"introduced","claim":"the reviewed authentication path accepts an unsafe token","evidence_class":"deterministic","location":"internal/auth/session.go:5","proof_refs":["internal/auth/session.go:5"],"severity":"CRITICAL"}`.
Without it `findings` is `[]`.

### 2.6 Scratch keys

| Key | Set by | Value |
|---|---|---|
| `atomic-burn-initial-binding` (B5's `atomicBurnInitialKey`) | j111 START | the started lineage |
| `atomic-burn-target-identity` | j111 START | the started transaction's target identity |
| `finding-id-prefix:<lens>` | j78 start check | that lens's prefix |
| `scope-changed-fixture-predecessor-target` | j76 predecessor capture | the first slot's target |
| `scope-changed-fixture-predecessor-subject-<lens>` | j76 predecessor capture | that slot's subject hash |
| `scope-changed-fixture-predecessor-context-<lens>` | j76 predecessor capture | that slot's repository context |

`scopeChangedFixtureBindingKey(kind, lens)` returns
`scope-changed-fixture-<kind>-<lens>`.

## 3. Behavior

Conventions. Every product invocation goes through B2's `journeyRun`:
`run` is a counted invocation in `Repo`, `runAt` one in a given directory;
the boolean marks a **model run**. Only reviewer captures (capture-result)
are model runs. "First line of stderr" means B1's `firstLine(stderr)`. A
`%+v` in a message is Go's formatting of the value named after it. B3's
`productArgs` and B4's `productArgsFor` append `--cwd <Repo>` to the parts.
B5's `readAtomicReviewStatus(r, lineage)` runs
`review status --contract lsh.review-integration/v2 --next-transition --cwd <Repo> [--lineage <lineage>]`;
B5's `readCorrectionStatusForContract(r, lineage, contract)` runs
`review status --contract <contract> --next-transition [--lineage <lineage>] --cwd <Repo>`
unless a carried STATUS exists for the lineage; B3's
`readStatusForContract(r, contract, selectors...)` runs
`review status --cwd <Repo> --contract <contract> --next-transition <selectors...>`
and ignores the exit code. B5's `requireAtomicLineageAcknowledged(r, lineage)`
is seven invocations when it succeeds (`bench-b5.md` 3.5).

### 3.1 Retirement filter

`removeRetiredAtomicJourneys(journeys)` returns a new slice (never nil, even
for nil input) holding, in their original order, the journeys whose ID is
not a key of the map. Duplicated IDs are kept as they come. The input slice
is not modified and the result does not share its backing array.

### 3.2 Shared checks

**`requirePendingApproval(lineage)`** returns an After check that ignores
the sandbox and the exit code. It decodes the stdout (untrimmed) into the
approval subset; failure: `parse burned approval: <json error>` (wrapped).
It passes only when the lineage equals `lineage`, the state is `approved`,
the lowercased action contains `burn`, and the receipt path is empty;
otherwise
`burned approval = %+v, want approved #3417 terminal action without a receipt path`.

**`requireUnmanagedShippedGate(observation, wantGate)`** decodes the
untrimmed stdout into the gate subset; failure
`parse informational shipped gate: <json error>` (wrapped). It requires exit
code 0, result `invalidated`, `allowed` false, delivery `unmanaged`, and a
context with exactly one member, `gate`, equal to `wantGate`; otherwise
`shipped gate = exit %d payload=%+v, want informational unmanaged <wantGate>`.
Then, for `receipt`, `lineage`, `approval` in that order, a lowercased stdout
containing the word anywhere (keys included) fails with
`shipped unmanaged gate retained deciding %q: <stdout>`.

**`frozenAuthorityInventory(r) ([]byte, int, error)`**, no product
invocation:

1. B4's `gitOut` in `Repo` for
   `rev-parse --path-format=absolute --git-common-dir` (its error returned
   with a nil snapshot and 0).
2. The store root is `<trimmed common dir>/lsh/review-transactions/v2`. Its
   top-level entries are listed; a listing error (for example the root does
   not exist) is returned as is. The count is the number of top-level
   entries, directories and `LOCK` included.
3. The tree is walked in lexical order. A symlink anywhere fails with
   `authority inventory contains symlink %q` (its path). Directories and any
   file named `LOCK` at any depth are skipped. For every other file the
   snapshot gets its path relative to the root, a newline, its byte length
   in decimal, a newline, then its bytes.
4. Returns the snapshot, the count and the walk error.

A linked worktree reads the store of its common git directory.

**`stageCaptureEvidenceDescriptorCorrection(sandbox)`** (fixture): writes
`candidate.go` in `Repo` with `package candidate\n\nfunc value() int { return 3 }\n`,
stages it, and reads the staged path list through `gitOut`
(`diff --cached --name-only`). Unless that list is exactly `candidate.go`
and the read succeeded:
`v5 correction fixture paths = %q, %v` (list, error).

### 3.3 j111 drive

**`atomicBurnLineageFor(r)`**: the sandbox lineage, or the error
`atomic burn journey has no selectorless START lineage` when it is empty.

**`startAtomicBurnFromSelectorlessStatus(r)`**:

1. B5's `startAtomicTransactionFromSelectorlessStatus(r)` (no forbidden
   lineages); its error is wrapped as `initial selectorless START: %w`.
2. Stores the lineage as the sandbox lineage and under
   `atomic-burn-initial-binding`, before anything else is checked.
3. `readAtomicReviewStatus(r, lineage)` (error returned). An empty target
   identity: `initial transaction has no target identity`. Otherwise stores
   it under `atomic-burn-target-identity`.
4. `requireExplicitAtomicFourLensStatusFor(r, lineage)`, a second read of
   the same lineage.

**`requireExplicitAtomicFourLensStatusFor(r, lineage)`**:
`readAtomicReviewStatus(r, lineage)` (error returned). Unless the authority
is `lineage` in state `reviewing` and the transition is `collect` with
reason `reviewer_results_required` and exactly four inputs:
`post-burn STATUS = authority=%+v transition=%+v, want a new active four-lens transaction`
(7.8).

**`captureAtomicBurnReviewerSlots(r)`**: `atomicBurnLineageFor` (error
returned), then B5's `captureAtomicReviewerSlotsWithTerminalVerifier(r,
lineage, false, requireAtomicLastCaptureReviewerResults)`: four status
reads and four model-run captures with clean synthesized results, the last
capture judged by B5's canonical-result readback.

**`requireAllUnmanagedShippedGates(r)`**: for the gates `post-apply`,
`pre-commit`, `pre-push`, `pre-pr`, `release`, in order, one invocation
`review validate --gate <gate> --cwd <Repo>` judged by
`requireUnmanagedShippedGate(observation, gate)`; the first failure is
returned and later gates are not run.

**`requireAtomicBurnSelectorlessStatusTerminal(r)`**: when
`atomic-burn-initial-binding` or `atomic-burn-target-identity` is empty,
fails with
`atomic burn journey did not record the burned selectorless binding and target`
without invoking anything. Otherwise `readAtomicReviewStatus(r, "")` (no
`--lineage`; error returned). It passes only when the status target is the
recorded target, the transition kind is `stop` with reason
`target_already_acknowledged`, the authority lineage, state and revision are
all empty, the execute operation and command are empty, there are no
execute arguments and no collect inputs, and there is no continuation;
otherwise
`selectorless STATUS after burn = %+v, want authority-free terminal target_already_acknowledged for %q without START`
(the whole envelope, the target). It never executes a START.

### 3.4 Capture-evidence descriptor drives (j66, j67, j95)

**`captureEvidenceDescriptorArguments(status, outcome, input) ([]string, error)`**,
pure. Let the descriptor be the first collect input's submission.

1. It must be non-nil with operation token `capture-evidence`, no single
   `value`, exactly six argument tokens and exactly two `values`, where
   token 0 is `--lineage=<authority lineage>`, token 1 is
   `--expected-revision=<authority revision>`, token 2 starts with
   `--target=`, token 3 starts with `--repository-context=`, token 4 is
   exactly `--outcome={{outcome}}` and token 5 exactly `--input={{input}}`;
   otherwise `capture-evidence descriptor is not provider-bound: %+v` (the
   descriptor pointer, so the message prints an address).
2. An empty value after `--target=` or after `--repository-context=`:
   `capture-evidence descriptor omitted target or repository context: %+v`
   (the token list).
3. Any token containing a space, tab, CR or LF, or starting with `--cwd=`:
   `capture-evidence descriptor leaked a caller-owned token: %q`.
4. `values[0]` must be slot `outcome`, domain `verification_outcome`, no
   schema, location 4, allowed values exactly `passed`,
   `verification_failed`, `procedural_tooling_failed` in that order;
   `values[1]` slot `input`, domain `artifact_path_or_stdin`, schema
   `https://lsh.dev/schema/review/verification-evidence/v1`, no allowed
   values, location 5; otherwise
   `capture-evidence descriptor values are invalid: %+v` (the values).
5. The result is `review`, the operation token, then the six tokens (a copy;
   the descriptor is not modified), with the first `{{outcome}}` in the
   outcome slot's token replaced by `outcome` and the first `{{input}}` in
   the input slot's token replaced by `input`. If either token still holds
   its placeholder afterwards:
   `capture-evidence descriptor did not substitute outcome and input: %v`.

**`executeV5CaptureEvidenceDescriptor(r, lineage, evidenceName) (waveCorrectionStatus, error)`**:

1. `readCorrectionStatusForContract(r, lineage, reviewContractV2)` (error
   returned with an empty status). Unless the schema is
   `lsh.review-integration.status/v9`, the authority and the transition are
   present, the kind is `collect`, the collect block is present with exactly
   one input, and that input's capture operation is
   `review.capture-evidence`:
   `v5 status did not publish capture-evidence: %+v`.
2. Writes the evidence file `evidenceName` (2.2), builds the argv with
   outcome `passed` and the file's path, and runs it **in `Root`** (no
   `--cwd` added). Nonzero exit:
   `execute v5 capture-evidence descriptor: <first line of stderr>`.
3. Decodes the trimmed stdout as the record (failure
   `decode captured verification-evidence record: <err>`, wrapped). The
   record must have schema `lsh.review-verification-evidence/v2`, version 2,
   the authority lineage and revision, the target named by the
   descriptor's `--target=` token, outcome `passed`, a non-empty payload
   digest, a positive byte count and a non-empty record digest; otherwise
   `capture-evidence did not publish a bound v2 record: %+v`.
4. Returns a second `readCorrectionStatusForContract` for the same lineage.

**`captureV5NormalEvidenceDescriptor(r)`**: the drive above for
`capture-evidence-v5-normal` with `normal-v5-evidence.txt`. The returned
status must have a transition of kind `execute` whose execute block names
`review.finalize`; otherwise
`normal capture evidence did not advance to review.finalize: %+v` (the
transition pointer).

**`captureV5CorrectionEvidenceDescriptorFor(r, lineage)`**: the drive for
`lineage` with `correction-v5-evidence.txt`. The returned transition must be
`collect` with reason `targeted_validation_required`, one input, and a
submission whose operation token is `finalize`; otherwise
`correction capture evidence did not advance to a review.finalize descriptor: %+v`.
`captureV5CorrectionEvidenceDescriptor` uses
`capture-evidence-v5-correction`; `captureJ95Evidence` uses
`targeted-validator-inspection`.

**`finalizeV5NormalReview(r)`**: runs
`review finalize --lineage capture-evidence-v5-normal --captured-evidence=true --cwd <Repo>`.
Nonzero exit: `finalize normal v5 evidence: <first line of stderr>`. Then
`requirePendingApproval(capture-evidence-v5-normal)` on that observation,
then `requireAtomicLineageAcknowledged(r, capture-evidence-v5-normal)`.

**`completeV5DescriptorCorrectionFor(r, lineage)`**:

1. `readCorrectionStatusForContract(r, lineage, reviewContractV2)` (error
   returned). No validation request:
   `v5 correction has no targeted validation request: %+v`.
2. Writes `v5-targeted-validation.json` (2.3 plus a newline).
3. B5's `correctionSubmissionArguments(r, status,
   "targeted_validation_required", "validation", <path>)` (error returned).
4. Runs that argv **in `Root`** and decodes it with B5's
   `decodeWaveOperation` under the label
   `v5 correction finalize descriptor`. An error, a state other than
   `approved`, or a lineage other than `lineage`:
   `v5 correction finalize descriptor result = %+v, %v`.

`completeBurnedV5DescriptorCorrectionFor(r, lineage)` runs it and then
`requireAtomicLineageAcknowledged(r, lineage)`.
`completeV5DescriptorCorrection` and `completeJ95Correction` are the burned
variant for `capture-evidence-v5-correction` and
`targeted-validator-inspection`.

**`inspectJ95CorrectedCandidate(r)`**:

1. `readCorrectionStatusForContract(r, targeted-validator-inspection,
   reviewContractV2)`. An error, no validation request, no transition, no
   collect block, or not exactly one input:
   `targeted inspection status = %+v, %v`.
2. The input's capture operation must be
   `external.run_targeted_validation` with exactly six arguments, else
   `targeted inspection binding = %+v` (the input).
3. The inspection argv is `review inspect-candidate`, then for each argument
   in order `--<name>` and its value as two words, then
   `--operation object --path-index 0 --side candidate`.
4. Live drift: writes the reviewed bytes
   `package candidate\n\nfunc value() int { return 3 }\n` back to
   `candidate.go` in `Repo` (sandbox write).
5. Runs the inspection **in `Root`**. A nonzero exit or a stdout without
   `func value() int { return 2 }`:
   `provider-bound corrected inspection = %q: <first line of stderr>`.
6. Writes `j95-validation.json` (2.3, j95 wording, no newline), builds the
   submission argv with `correctionSubmissionArguments(r, status,
   "targeted_validation_required", "validation", <path>)` (error returned),
   runs it **in `Root`**; exit 0 fails with
   `drifted FINALIZE consumed the correction: <stdout>`.
7. Restores the correction with B5's `writeCorrectedCandidate`.

### 3.5 Capture-result dry run (j77)

**`readCaptureResultDryRunStatus(r, lineage) (statusEnvelope, any, error)`**:
one invocation
`review status --cwd <Repo> --contract lsh.review-integration/v2 --next-transition --lineage <lineage>`,
exit code ignored. The trimmed stdout is decoded into a `statusEnvelope`
(failure `parse review status: <err> (stderr: <first line of stderr>)`,
wrapped, returning the partial envelope and a nil document) and into a
generic value (failure `parse complete review status: <err>`).

**`exerciseCaptureResultDryRun(r)`**:

1. Reads the status (error returned). The transition must be `collect` and
   the first input named `reviewer_result`, else
   `expected a reviewer-result collect transition` (the first input is
   indexed without a length check, 7.7).
2. Snapshots git: B4's `gitOut` in `Repo` for `status --porcelain=v1`
   (error returned).
3. The dry-run argv is
   `review capture-result --cwd <Repo> --lineage <lineage> --target <target> --expected-revision <rev> --lens <lens> --order <order> --preflight`,
   the values being B3's `argument(...)` of the envelope.
4. Invalid input: B3's synthesized result for the first input's subject
   with no paths, written as `dry-run-invalid.json`, run with
   `--input <path>` appended; exit 0 fails with
   `invalid dry-run reviewer result was accepted`.
5. Valid input: the synthesized result for the subject and the envelope's
   `paths()`, written as `dry-run-valid.json`, run the same way; nonzero:
   `valid dry run failed: <first line of stderr>`. The stdout (untrimmed)
   is decoded into a `map[string]any` (failure
   `decode dry-run response: <err>`). The `order` argument is parsed as a
   decimal (failure `decode collect order: <err>`).
6. The response must have exactly these eight members with these values,
   else `unexpected dry-run response: %#v`: `schema`
   `lsh.review-capture-result-dry-run/v1`, `operation`
   `review/capture-result`, `validation` `accepted`, `lineage_id` the
   `lineage` argument, `lens` the `lens` argument, `selected_order` the
   order as a JSON number, `subject_hash` the input's subject,
   `admission_decision` `completed`. (A later
   `dry-run response exposed forbidden field %q` check cannot fire once the
   count and the eight values matched.)
7. A second porcelain snapshot must equal the first, else
   `dry run changed Git state: before %q, after %q`.
8. A second status read; its generic document must deep-equal the first,
   else `dry run changed the public status envelope`.
9. The real capture: the dry-run argv without its last word
   (`--preflight`) plus `--input <valid path>`, as a **model run**; nonzero:
   `real capture after dry run failed: <first line of stderr>`.
10. `readAtomicReviewStatus(r, capture-result-dry-run)` (error returned).
    If its transition is still `collect` with the same `lens` and `order`
    arguments: `real capture did not persist and advance the collect binding`.

All invocations run in `Repo`; only step 9 is a model run.

### 3.6 Finding-ID prefixes (j78)

**`rememberFindingIDPrefixes(sandbox, observation)`** (After check):

1. Nonzero exit: `review start exited %d: <first line of stderr>`.
2. B3's `rememberLineage`; a sandbox lineage other than
   `finding-id-prefix-discovery` fails with
   `review start lineage = %q, want exact active lineage %q`.
3. Decodes the trimmed stdout as the start subset (failure
   `parse review start: <err>`, wrapped).
4. The canonical map is `review-risk` `R1-`, `review-readability` `R2-`,
   `review-reliability` `R3-`, `review-resilience` `R4-`. A binding count
   other than four:
   `review start lens bindings = %#v, want all four canonical mappings`.
5. For each binding in order: an unknown lens, a prefix differing from the
   canonical one, or a lens already seen fails with
   `review start lens binding = %#v, want unique canonical mapping`;
   otherwise its prefix is stored under `finding-id-prefix:<lens>` at once
   (earlier bindings stay stored when a later one fails).

**`captureDisclosedFindingIDPrefixes(r, lineage)`**: at most four rounds
(`round` from 0). Each round:

1. `readAtomicReviewStatus(r, lineage)` (error returned). Unless the
   authority is `lineage`, the transition `collect` with at least one input
   and that first input named `reviewer_result`:
   `capture round %d did not publish a reviewer-result collection` (round
   plus one).
2. The lens is the `lens` argument; an empty stored prefix:
   `capture lens %q has no prefix disclosed by review start`. No `paths()`:
   `capture lens %q has no frozen inspection paths`.
3. Writes `mapped-reviewer-<round>.json` (2.4) and runs, as a **model
   run**, `review capture-result --cwd <Repo> --lineage … --target … --expected-revision … --lens <lens> --order … --input <path>`
   (values from the envelope's arguments). Nonzero:
   `capture mapped ID for %q exited %d: <first line of stderr>`.
4. Decodes the trimmed stdout (failure
   `decode mapped-ID capture for %q: <err>`, wrapped). Schema
   `lsh.review-last-event-closure/v1` means terminal: it must come in round
   3 with operation `review/capture-result`, lineage `lineage` and state
   `approved`, else
   `terminal mapped-ID acknowledgement capture for %q = %+v`; then the
   result is `requireAtomicLineageAcknowledged(r, lineage)`. Any other
   result must have admission decision `completed`, else
   `capture mapped ID for %q = %q; want an admitted result or terminal closure`
   (lens, raw stdout).

After four rounds without a terminal closure:
`mapped finding-ID captures never produced terminal last-event closure`.

### 3.7 Frozen-lineage resume (j90)

**`frozenLineageStatus(r, lineage, selectors...) (statusEnvelope, map[string]json.RawMessage, error)`**:
one invocation
`review status --cwd <Repo> --contract lsh.review-integration/v2 --agent claude-code --next-transition [--lineage <lineage>] <selectors...>`
(`--lineage` only when non-empty). Nonzero exit:
`STATUS exited %d: <first line of stderr>`. The trimmed stdout is decoded
into the envelope (failure `parse STATUS: <err>`, wrapped, returning the
partial envelope) and into a raw-member map (failure
`parse complete STATUS: <err>`).

**`frozenLineageSelectedStatus(r, lineage, intended...)`**: a first
`frozenLineageStatus(r, lineage)` (error returned with empties). Unless it
collects with reason `intended_untracked_selection_required`:
`STATUS did not collect intended untracked selection: %+v` (the
transition). Then a second read with the selectors
`--untracked-scope=select`,
`--expected-untracked-inventory=<argument expected_untracked_inventory of the first read>`
and one `--intended-untracked=<path>` per intended path, in order.

**`requireFrozenReviewerBinding(status, document, lineage)`**:

1. Authority `lineage` in `reviewing` with a non-empty revision, a
   non-empty target identity, transition `collect` with reason
   `reviewer_results_required` and exactly one input; else
   `frozen reviewer STATUS = authority=%+v target=%q transition=%+v`.
2. The input must be named `reviewer_result` with capture operation
   `review.capture-result` and a non-empty subject hash; `paths()` must
   have two entries; the arguments `lineage` = `lineage`, `target` = the
   target identity, `expected-revision` = the revision, a non-empty `lens`,
   `order` = `0`, a non-empty `repository-context`; else
   `frozen reviewer collect binding = %+v` (the input).
3. For `authority`, `frozen`, `target_identity`, `projection`,
   `next_transition` in that order, a member missing from the document:
   `frozen reviewer STATUS omitted <name>`.
4. Decodes `frozen` and then `projection` (the second only when the first
   decoded, 7.13). Any decode error, a tier other than `medium`, a
   non-positive changed-line count or correction budget, an empty base,
   initial-review or current-candidate tree, an empty intended-untracked
   proof, a path count other than two, or an intended-untracked list other
   than exactly `docs/frozen-input.txt`:
   `frozen authority/projection binding = frozen=%+v projection=%+v`.

**`requireSameFrozenBinding(before, after)`**: for the same five members
in the same order, the raw bytes must be identical, else
`live drift changed frozen <name> binding`.

**`captureFrozenReviewerResult(r, status)`**: B3's synthesized result for
the first input's subject and `paths()`, written as `frozen-reviewer.json`;
one **model run**
`review capture-result --cwd <Repo> --lineage … --target … --expected-revision … --lens … --order … --input <path>`;
nonzero: `capture frozen result exited %d: <first line of stderr>`.

**`startFrozenLineageWithConsent(r, status)`**: B3's
`printedCommandArguments` of the execute command (error returned). Every
word exactly `--consent=relay` becomes `--consent=granted`; none:
`printed START did not request consent: %q` (the command). Runs the words
in `Repo` (no `--cwd` added). A nonzero exit, then (only on exit 0) B3's
`rememberLineage`, then an empty sandbox lineage, fail with
`granted printed START = exit %d lineage %q: <first line of stderr>`.

**`exerciseFrozenLineageResume(r)`**, in order (all reads are
`frozenLineageStatus`; files are written with the sandbox writer and git
runs through `Sandbox.git`):

1. Writes `internal/frozen.go` = `frozenLineageSource`, stages it
   (`add -- internal/frozen.go`), writes `docs/frozen-input.txt` =
   `frozen\n`.
2. Selectorless read; an error or anything but `collect` /
   `intended_untracked_selection_required`:
   `initial selectorless STATUS = %+v, %v`. Its
   `expected_untracked_inventory` argument is kept as the initial inventory.
3. `frozenLineageSelectedStatus(r, "", docs/frozen-input.txt)`; an error or
   anything but `execute` / `review.start`:
   `selected v2 Claude Code START = %+v, %v`.
4. `startFrozenLineageWithConsent` (error returned); the sandbox lineage
   is now the started lineage `L`.
5. Explicit read of `L` (error returned) checked with
   `requireFrozenReviewerBinding`; `frozenAuthorityInventory` (error
   returned) kept as the before snapshot and count.
6. Drift: `internal/frozen.go` = `frozenLineageChanged`, staged;
   `docs/live-drift.txt` = `live drift\n`.
7. Selectorless read; an error or anything but the intended-selection
   collect: `drifted selectorless STATUS = %+v, %v`.
8. Explicit read of `L` (error returned), `requireFrozenReviewerBinding`,
   then `requireSameFrozenBinding` against step 5's document.
9. `frozenAuthorityInventory` again; an error, a different count or
   different bytes:
   `read-only frozen STATUS mutated authority inventory: count %d/%d err=%v`.
10. `captureFrozenReviewerResult` of step 8's envelope.
11. Explicit read of `L`; unless `stop` / `native_stop_required`:
    `drifted occupied frozen status = %+v`.
12. Runs `review finalize --cwd <Repo> --lineage L --captured-results=true`;
    exit 0: `drifted frozen finalize must refuse, got exit 0`.
13. Restores `internal/frozen.go` = `frozenLineageSource`, staged; removes
    `docs/live-drift.txt` (error returned).
14. Explicit read of `L` with `--untracked-scope=select`,
    `--expected-untracked-inventory=<the initial inventory of step 2>`,
    `--intended-untracked=docs/frozen-input.txt`; an error or anything but
    `execute` / `review.finalize`: `restored frozen finalize = %+v, %v`.
15. B3's `runPrintedTransition`; an error or nonzero exit:
    `finalize captured result = %+v, %v` (observation, error).
16. `frozenLineageSelectedStatus(r, L, docs/frozen-input.txt)`; an error or
    anything but `collect` / `verification_evidence_required`:
    `frozen verification evidence = %+v, %v`.
17. Writes `frozen-evidence.txt`; runs
    `review capture-evidence --cwd <Repo> --lineage … --target … --expected-revision … --outcome passed --input <path>`
    (values from step 16's arguments); nonzero:
    `capture frozen evidence exited %d: <first line of stderr>`.
18. `frozenLineageSelectedStatus(r, L, docs/frozen-input.txt)`; unless
    `execute` / `review.finalize`: `frozen approval finalize = %+v, %v`.
19. `runPrintedTransition`; an error or nonzero exit:
    `finalize frozen evidence = %+v, %v`.
20. Drift again exactly as in step 6.
21. `frozenLineageSelectedStatus(r, L, docs/frozen-input.txt,
    docs/live-drift.txt)` (error returned). The `receipt` member is decoded
    (errors ignored). Unless the receipt status is `not_applicable`, the
    transition is `execute` / `review.start`, and the execute argument
    `lineage` differs from `L`:
    `drifted receipt applicability = %+v receipt=%q err=%v` (the error is
    always nil here, 7.13).
22. Runs `review validate --cwd <Repo> --lineage L --gate post-apply`;
    exit 0: `drifted delivery was authorized: <trimmed stdout>`.

Twenty-one invocations when it succeeds; only step 10 is a model run.

### 3.8 Scope-changed successor (j76)

**`scopeChangedFixtureStatus(r, lineage)`**: B3's
`readStatusForContract(r, reviewContractV2, "--lineage", lineage)`.

**`scopeChangedFixtureNextBinding(r, lineage, wantLens)`**: reads the status
(error returned). Unless the authority is `lineage` in `reviewing` and the
transition is `collect` with at least one input:
`%s does not offer reviewing capture slots: %+v` (lineage, envelope). Then,
in input order, skipping inputs not named `reviewer_result` with capture
operation `review.capture-result`, it builds a binding from the subject
hash, the envelope's `paths()` and the arguments `lens`,
`repository-context`, `lineage`, `target`, `expected-revision`, `order` (a
later argument with the same name wins); inputs whose lens is not
`wantLens` are skipped. The first match must have every field non-empty,
lineage `lineage` and at least one path, else
`%s capture binding = %+v, want complete exact %q slot` (lineage, input,
lens); it is returned. No match: `%s does not offer exact %q capture slot`.

**`requireScopeChangedFixtureFourLensSlots(envelope)`**: the collect inputs
must be exactly four, else
`high-risk status publishes %d reviewer slots, want %d`. Each input's lens
(the last `lens` argument) must be one of the four lenses and not seen
before, and the input must be a `reviewer_result` /
`review.capture-result`, else
`high-risk capture slot = %+v, want each canonical lens exactly once`.
Input order is free.

**`scopeChangedFixturePayload(binding, lensForm, paths, critical)`**: 2.5.

**`captureScopeChangedFixtureResult(r, binding, payload, name)`**: writes the
payload as `name` (error returned with an empty observation, nothing run),
then one **model run**
`review capture-result --repository-context <context> --lineage <lineage> --target <target> --expected-revision <revision> --lens <lens> --order <order> --input <path>`
in `Repo` (no `--cwd`), returning its observation.

**`binding.equals(other)`**: every field equal, paths compared in order.

**`requireScopeChangedFixtureCapture(observation)`**: nonzero exit:
`capture successor slot: <first line of stderr>`; the trimmed stdout must
decode with admission decision `completed`, else
`capture successor slot result = %q, %v; want completed` (raw stdout,
decode error).

**`captureScopeChangedFixturePredecessor(r)`**: for each lens of
`scopeChangedFixtureLenses` (index `i`): the next binding for the
predecessor (error returned); for `i` = 0 a second status read checked by
`requireScopeChangedFixtureFourLensSlots` and the binding's target stored
under `scope-changed-fixture-predecessor-target`; the subject and context
stored under the predecessor keys of 2.6; the payload with the full lens
name, the binding's paths and a critical finding for `i` < 3; captured as
`predecessor-<i>.json` and judged by `requireScopeChangedFixtureCapture`.

**`applyScopeChangedFixtureCorrection(sandbox)`** (fixture): writes
`internal/auth/session.go` =
`package auth\n\n// CheckToken reports whether a session token is long enough.\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n`
and `internal/auth/policy.go` = `package auth\n\nconst minimumTokenLength = 16\n`,
stages both, and requires the staged path list (`diff --cached --name-only`
through `gitOut`) to be exactly `internal/auth/policy.go\ninternal/auth/session.go`,
else `scope-changed correction paths = %q, %v`.

**`recoverScopeChangedFixtureSuccessor(r)`**: reads the predecessor status
(error returned); unless its authority is the predecessor in
`correction_required`: `scope-changed recovery predecessor = %+v` (the
authority). Runs
`review recover --predecessor-lineage issue-2618-high-risk-predecessor --expected-predecessor-revision <revision> --successor-lineage issue-2618-scope-changed-successor --disposition scope_changed --cwd <Repo>`,
decoded by `decodeWaveOperation` with label
`scope-changed fixture recovery`. An error, a lineage other than the
successor, a state other than `reviewing`, or a target equal to the stored
predecessor target: `scope-changed fixture successor = %+v, %v`.

**`assertScopeChangedFixtureSlotUnconsumed(r, lineage, want)`**: the next
binding for `want`'s lens (error returned) must equal `want`, else
`rejected %s capture consumed or changed its slot: got %+v, want %+v`.

**`rejectScopeChangedFixtureNegativeControls(r)`**: the successor's
`review-risk` binding (error returned), then:

1. Captures the malformed payload `{` as `malformed-successor.json`. Exit 0,
   a stderr without `incomplete`, or a stderr with `out_of_scope`:
   `malformed successor output = exit %d stderr %q; want incomplete, not out_of_scope`
   (whole stderr). Then the slot must be unconsumed.
2. Captures, with the real binding, a clean payload whose subject is
   `sha256:` plus 64 `0`s (full lens name, the binding's paths) as
   `unbound-successor.json`. Exit 0, a stderr without `binding_mismatch`,
   or one with `out_of_scope`:
   `unbound successor output = exit %d stderr %q; want binding_mismatch, not out_of_scope`.
   Then the slot must be unconsumed.

**`captureScopeChangedFixtureSuccessor(r)`**: like the predecessor loop
for the successor lineage, except that: each binding whose subject equals
the stored predecessor subject for its lens, **or** whose context equals the
stored predecessor context, fails with
`successor <lens> binding did not receive new subject and repository context`;
nothing is stored; no payload is critical; the lens form is `resilience`
for `review-resilience` and `readability` for `review-readability`, the full
name otherwise; files are `successor-<i>.json`.

### 3.9 Journeys

Notation as in `bench-b5.md` 3.6: one line per step,
`name | Requires | Args (Repo /R) | markers`; markers `fixture=`,
`composite=`, `after=` name the function the field references directly,
`closure` means an inline or factory-built function described after the
journey. No step sets `Skip`, `DeadEnd`, `ModelRun`, `AbortOnBlock`,
`ByDesign` or `Stdin`. Every `Args` is B3's `productArgs(...)` (the parts,
then `--cwd <Repo>`). Capabilities are B3's (`captureResultCapability`
`[--lineage --target --expected-revision --lens --order --input]`,
`captureEvidenceCapability` `[--lineage --target --expected-revision --input]`,
`finalizeResultsCapability` `[--cwd --captured-results]`,
`finalizeEvidenceCapability` `[--cwd --captured-evidence]`,
`statusCapability` `[--next-transition --contract --cwd]`,
`validateCapability` `[--cwd --gate]`, `modeCapability` `[--cwd --json]`),
B4's (`recoverCapability`, `finalizeCorrectionCapability`
`[--cwd --correction-lines]`), B5's (`startNamedCapability`
`[--cwd --lineage]`, `finalizeValidationCapability`
`[--cwd --lineage --validation --captured-evidence]`,
`atomicReviewStatusCapability` `[--cwd --contract --lineage --next-transition]`)
or this unit's (1.2), always by the var itself. The exact tables are
`contractB6Declarations`. `requireReviewState` is B5's. Every constructor
builds a fresh slice on each call.

**`atomicReviewJourneys()`**, one journey with **no `Review` set** (7.1):
`j111-approved-transaction-burns-and-shipped-gates-are-unmanaged` — Title
`#3797/#4453/#4405: initial printed START and canonical reviewer results end in acknowledgement; unchanged selectorless STATUS is terminal`;
Source
`#3797 compact binding and #4453 terminal readback preserve canonical results before acknowledgement; #4405 replaces automatic post-burn START with target_already_acknowledged for the exact unchanged target. Explicit START is only for an intentionally independent review; delivery gates remain informational and unmanaged`.

- `fixture: repository` (fixture=baseRepo)
- `fixture: high-risk candidate` (fixture=stageAtomicHighRiskCorrectionCandidate)
- `selectorless STATUS renders and executes the initial printed START | atomicReviewStatusCapability | composite=startAtomicBurnFromSelectorlessStatus`
- `capture every exact four-lens result; the last response exposes canonical results before acknowledgement | captureResultCapability | composite=captureAtomicBurnReviewerSlots`
- `the exact acknowledgement leaves no reusable authority, receipt, or evidence | statusCapability | closure`: `requireAtomicLineageAcknowledged(r, <sandbox lineage when it runs>)`
- `all shipped gates are informational, non-deciding, and unmanaged | validateCapability | composite=requireAllUnmanagedShippedGates`
- `repeat selectorless STATUS for the exact unchanged target: terminal STOP target_already_acknowledged without START | atomicReviewStatusCapability | composite=requireAtomicBurnSelectorlessStatusTerminal`

**`captureEvidenceDescriptorJourneys()`**, three journeys, each
`Review: reviewOptedIn`. `N` = `capture-evidence-v5-normal`, `C` =
`capture-evidence-v5-correction`, `T` = `targeted-validator-inspection`.

1. `j66-v5-capture-evidence-descriptors-execute` — Title
   `#3417: a normal STATUS v5 evidence descriptor captures the full selected lens set for its exact active lineage`;
   Source `issue #2248 under #3417: provider-owned capture-evidence advances normal verification, then finalization burns the exact transaction`.
   - `fixture: repo` (baseRepo); `fixture: stage normal code candidate` (B5's stageWaveCandidate)
   - `start normal review with an exact active lineage | startNamedCapability | review start --lineage N --cwd /R`
   - `capture the full selected lens set in STATUS order for the exact active lineage | captureResultCapability | closure`: B5's `captureExactSelectedReviewerSlots(r, N, false)`
   - `finalize exact active-lineage reviewer results into validation | finalizeResultsCapability | review finalize --lineage N --captured-results=true --cwd /R | after: requireReviewState("validating", N)`
   - `execute the exact active-lineage normal STATUS v5 capture-evidence descriptor | captureEvidenceDescriptorCapability | composite=captureV5NormalEvidenceDescriptor`
   - `final evidence burns the advanced normal transaction | finalizeEvidenceCapability | composite=finalizeV5NormalReview`
2. `j67-v5-capture-evidence-correction-descriptor-executes` — Title
   `#3417: a STATUS v5 correction evidence descriptor continues only the exact active lineage`;
   Source `issue #2248 under #3417: provider-owned capture-evidence advances correction verification without selectorless authority reuse`.
   - `fixture: repo` (baseRepo); `fixture: stage correction candidate` (stageCaptureEvidenceDescriptorCorrection)
   - `start correction review with an exact active lineage | startNamedCapability | review start --lineage C --cwd /R`
   - `capture correction finding and the full selected lens set for the exact active lineage | captureResultCapability | closure`: `captureExactSelectedReviewerSlots(r, C, true)`
   - `finalize reviewer results into correction-required | finalizeResultsCapability | review finalize --lineage C --captured-results=true --cwd /R | after: requireReviewState("correction_required", C)`
   - `forecast the bounded correction | finalizeCorrectionCapability | review finalize --lineage C --correction-lines 2 --cwd /R`
   - `fixture: correct the reviewed candidate` (B5's writeCorrectedCandidate)
   - `execute the correction STATUS v5 capture-evidence descriptor | captureEvidenceDescriptorCapability | composite=captureV5CorrectionEvidenceDescriptor`
   - `execute the advanced targeted-validation finalize descriptor | finalizeValidationCapability | composite=completeV5DescriptorCorrection`
3. `j95-targeted-validator-inspects-provider-bound-corrected-tree` — Title
   `#3417: a targeted validator inspects an exact active-lineage corrected tree through live worktree drift`;
   Source `issue #2945 under #3417: corrected targeted validation inspects only the provider-bound immutable candidate of its exact active lineage`.
   - `fixture: repo` (baseRepo); `fixture: stage correction candidate` (stageCaptureEvidenceDescriptorCorrection)
   - `start correction review with an exact active lineage | startNamedCapability | review start --lineage T --cwd /R`
   - `capture correction finding and the full selected lens set for the exact active lineage | captureResultCapability | closure`: `captureExactSelectedReviewerSlots(r, T, true)`
   - `finalize reviewer results into correction-required | finalizeResultsCapability | review finalize --lineage T --captured-results=true --cwd /R` (no After)
   - `forecast the bounded correction | finalizeCorrectionCapability | review finalize --lineage T --correction-lines 2 --cwd /R`
   - `fixture: correct the reviewed candidate` (writeCorrectedCandidate)
   - `execute the correction STATUS v5 capture-evidence descriptor | captureEvidenceDescriptorCapability | composite=captureJ95Evidence`
   - `inspect frozen correction after live drift and refuse drifted FINALIZE | targetedInspectionCapability | composite=inspectJ95CorrectedCandidate`
   - `finalize after restoring the corrected candidate | finalizeValidationCapability | composite=completeJ95Correction`

**`captureResultDryRunJourneys()`**: one journey,
`j77-capture-result-input-preflight-is-read-only`, `reviewOptedIn` — Title
`#3417: capture-result preflight validates an exact active-lineage admission without persistence`;
Source `issue #2630 under #3417: preflight validates the exact active lineage, revision, target, and reviewer input without persistence`.
`fixture: repo` (baseRepo); `fixture: stage ordinary code` (B3's
stageOrdinaryCode);
`review start with an exact active lineage | startNamedCapability | review start --lineage capture-result-dry-run --cwd /R | after=rememberLineage`;
`exact active-lineage dry-run admission then real capture | captureResultCapability | composite=exerciseCaptureResultDryRun`.

**`findingIDPrefixJourneys()`**: one journey,
`j78-lens-finding-id-prefix-discovery`, `reviewOptedIn` — Title
`#3587: an exact active-lineage reviewer discovers lens finding-ID prefixes before native admission`;
Source `issue #1844 under #3587: exact active-lineage STATUS binds every discovered finding-ID prefix before native admission`.
`fixture: repo` (baseRepo); `fixture: stage high-risk code` (B3's
stageAuthCode);
`review start with an exact active lineage discloses canonical prefixes | startNamedCapability | review start --lineage finding-id-prefix-discovery --cwd /R | after=rememberFindingIDPrefixes`;
`capture explicit IDs from the exact active-lineage STATUS prefixes | captureResultCapability | closure`:
`captureDisclosedFindingIDPrefixes(r, finding-id-prefix-discovery)`.

**`frozenLineageResumeJourneys()`**: one journey,
`j90-explicit-frozen-reviewing-lineage-resumes-after-drift`,
`reviewOptedIn` — Title
`Explicit frozen reviewing lineage resumes its pending slot after live workspace drift`;
Source `issue #2016: explicit compact-v2 selection resumes only immutable pending review input, never live workspace drift`.
`fixture: repository` (baseRepo);
`clear any clone-local review override (a clone may only ever assert off) | modeCapability | review mode enable --scope clone --json --cwd /R`;
`v2 Claude Code frozen review resumes after tracked and intended-untracked drift | frozenLineageStatusCapability | composite=exerciseFrozenLineageResume`.

**`scopeChangedFixtureJourneys()`**: one journey,
`j76-scope-changed-four-lens-successor`, `reviewOptedIn` — Title
`Scope-changed high-risk successor: all four exact lens slots admit and reach approval`;
Source `issue #2618: a bounded correction recovery must not strand resilience or readability capture slots`.
`P` = predecessor, `S` = successor lineage.

- `fixture: repository` (baseRepo); `fixture: stage high-risk auth candidate` (stageAuthCode)
- `start original high-risk four-lens review | startNamedCapability | review start --lineage P --cwd /R`
- `capture three critical findings and the fourth original lens | scopeChangedFixtureCaptureCapability | composite=captureScopeChangedFixturePredecessor`
- `finalize original review into correction-required | finalizeResultsCapability | review finalize --lineage P --captured-results=true --cwd /R | after: requireReviewState("correction_required", P)`
- `forecast one bounded correction | finalizeCorrectionCapability | review finalize --lineage P --correction-lines 2 --cwd /R | after: requireReviewState("correction_required", P)`
- `fixture: apply bounded correction and expand its scope` (applyScopeChangedFixtureCorrection)
- `recover scope-changed successor | recoverCapability | composite=recoverScopeChangedFixtureSuccessor`
- `reject malformed and unbound successor output without consuming its slot | scopeChangedFixtureCaptureCapability | composite=rejectScopeChangedFixtureNegativeControls`
- `capture all four exact successor slots | scopeChangedFixtureCaptureCapability | composite=captureScopeChangedFixtureSuccessor`
- `finalize successor reviewer results | finalizeResultsCapability | review finalize --lineage S --captured-results=true --cwd /R | after: requireReviewState("validating", S)`
- `capture successor verification evidence | captureEvidenceCapability | closure`: B3's `captureFinalEvidenceFor(r, "--lineage", S)`
- `approve the recovered successor | finalizeEvidenceCapability | review finalize --lineage S --captured-evidence=true --cwd /R | after: requireReviewState("approved", S)`
- `terminal post-apply gate allows successor | validateCapability | review validate --lineage S --gate post-apply --cwd /R` (no After)

Closures read the sandbox when they run, not when the journey is built.

### 3.10 Fixture outcomes

Running a journey's fixtures against real git (B2 sandbox, B3's `baseRepo`
first) leaves (pinned by the fixture tests):

| Fixtures | Index state | Worktree |
|---|---|---|
| j111: `stageAtomicHighRiskCorrectionCandidate` (B5) | `A  candidate.go`, `A  scripts/atomic-review.sh` | same |
| j66: `stageWaveCandidate` (B5) | `A  candidate.go` (`return 1`) | same |
| j67, j95: `stageCaptureEvidenceDescriptorCorrection` | `A  candidate.go` (`return 3`) | same |
| + `writeCorrectedCandidate` (B5) | unchanged | `candidate.go` `return 2` (`AM`) |
| j77: `stageOrdinaryCode` (B3) | `A  internal/format/text.go`, `A  internal/format/whitespace.go` | same |
| j78, j76: `stageAuthCode` (B3) | `A  internal/auth/session.go` | same |
| j76 + `applyScopeChangedFixtureCorrection` | `A  internal/auth/policy.go`, `A  internal/auth/session.go` (new contents) | same |
| j90 after a successful drive | `A  internal/frozen.go` (`return 2`) | plus untracked `docs/frozen-input.txt`, `docs/live-drift.txt` |

## 4. Invariants

- All eight journeys pass B2's `validateCorpus` once B3's review-mode
  table is applied; IDs are unique across the corpus
  (`journeys_id_collision_test.go`).
- `Journeys()` keeps j111, j77 and j78 (B3's manifest pins their
  positions); j66, j67, j95, j90 and j76 are built and removed by this
  unit's own map.
- Every replacement named by the map is live, except j110 (7.2).
- Every START and finalize the frozen and burn drives run is the command
  the product printed; only consent is rewritten (`relay` to `granted`).
- Descriptor submissions and the targeted inspection run in the sandbox
  root, never in `Repo`.
- Reviewer captures are model runs; every other invocation is not.
- `requireAtomicBurnSelectorlessStatusTerminal` never runs a START.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b6-spec/`), counting identifiers
declared in the six unit files and used in other files of the module (tests
included, `bench_b6_contract_test.go` not yet present). **13 identifiers
flow out, 131 flow in.** Fields of anonymous structs count separately.

### 5.1 Identifiers the unit defines and others use

```go
// journeys_atomic_review.go
var retiredAtomicJourneyReplacements map[string]string
func removeRetiredAtomicJourneys(journeys []Journey) []Journey
func requirePendingApproval(lineage string) func(*Sandbox, Observation) error
func requireUnmanagedShippedGate(observation Observation, wantGate string) error
func atomicReviewJourneys() []Journey

// journeys_capture_evidence_v5.go
func stageCaptureEvidenceDescriptorCorrection(sandbox *Sandbox) error
func captureEvidenceDescriptorJourneys() []Journey

// journeys_capture_result_dry_run.go
func captureResultDryRunJourneys() []Journey

// journeys_finding_id_prefix.go
func findingIDPrefixJourneys() []Journey

// journeys_frozen_lineage_resume.go
var frozenLineageStatusCapability *Capability
func frozenAuthorityInventory(r *journeyRun) ([]byte, int, error)
func frozenLineageResumeJourneys() []Journey

// journeys_scope_changed_fixture.go
func scopeChangedFixtureJourneys() []Journey
```

Users by unit:

- **B1, B2**: none.
- **B3** (`journeys.go`): the six constructors and
  `removeRetiredAtomicJourneys` (`Journeys()` filters before applying its
  review-mode table), `requirePendingApproval` (j04's finalize After) and
  `requireUnmanagedShippedGate` (a core journey's pre-commit After).
  `bench_b3_contract_test.go` drives both checks.
- **B4** (`journeys_lens_context_budget.go`): `frozenLineageStatusCapability`.
- **B5** (`journeys_wave3.go`): `stageCaptureEvidenceDescriptorCorrection`.
- **B7** (`journeys_issue1800.go`): `frozenAuthorityInventory`,
  `requireUnmanagedShippedGate`.
- **B8** (`journeys_repository_context.go`, `journeys_staged_delivery.go`):
  `frozenLineageStatusCapability`, `requireUnmanagedShippedGate`.
- **Tests**: `journeys_id_collision_test.go` (the six constructors mapped to
  their **file names**, and `removeRetiredAtomicJourneys`),
  `journeys_atomic_review_test.go` (`atomicReviewJourneys`,
  `retiredAtomicJourneyReplacements`), `bench_b5_contract_test.go`,
  `bench_b7_contract_test.go`, `bench_b8_contract_test.go`
  (`retiredAtomicJourneyReplacements`; B7's also
  `frozenAuthorityInventory`).

`retiredAtomicJourneyReplacements` is read only by tests; production code
reaches it through `removeRetiredAtomicJourneys`.

Not used outside the unit (internal; **`bench_b6_contract_test.go` refers
to nearly all of them**, so keep names and signatures or update that test
with them): every constant of 1.1, `scopeChangedFixtureLenses`,
`captureEvidenceDescriptorCapability`, `targetedInspectionCapability`,
`scopeChangedFixtureCaptureCapability`, `scopeChangedFixtureBinding` and its
unexported fields and `equals`, and every function of 3.2 to 3.8 not listed
in 5.1. The partition's earlier claim that the capture-evidence capability
vars are used elsewhere was wrong.

### 5.2 Identifiers the unit uses from the rest of the module (131)

- **B1** (5; `classify.go`, `metrics.go`): `Observation` (`ExitCode`,
  `Stdout`, `Stderr`), `firstLine`.
- **B2** (28; `runner.go`): `Sandbox` (`Repo`, `Root`, `Scratch`,
  `Lineage`; methods `git`, `write`), `journeyRun` (`sandbox`; `run`,
  `runAt`), `Journey` (`ID`, `Title`, `Source`, `Review`, `Steps`), `Step`
  (`Name`, `Fixture`, `Requires`, `Args`, `Composite`, `After`),
  `Capability` (`Verb`, `Flags`), `reviewOptedIn`.
- **B3** (44; `journeys.go`, `journeys_review_helpers.go`): the capability
  vars `captureEvidenceCapability`, `captureResultCapability`,
  `finalizeEvidenceCapability`, `finalizeResultsCapability`,
  `modeCapability`, `statusCapability`, `validateCapability`;
  `statusEnvelope` (`Authority`, `TargetIdentity`, `NextTransition` and
  their nested fields including `Continuation`, methods `argument`,
  `executeArgument`, `paths`); `baseRepo`, `stageAuthCode`,
  `stageOrdinaryCode`, `productArgs`, `rememberLineage`,
  `readStatusForContract`, `captureFinalEvidenceFor`,
  `synthesizeReviewerResult`, `writeScratch`, `printedCommandArguments`,
  `runPrintedTransition`.
- **B4** (4; `journeys_edge.go`): `gitOut`, `productArgsFor`,
  `recoverCapability`, `finalizeCorrectionCapability`.
- **B5** (50; `journeys_wave1.go`, `journeys_wave3.go`): `reviewContractV2`,
  `atomicBurnInitialKey`, `startNamedCapability`,
  `finalizeValidationCapability`, `atomicReviewStatusCapability`,
  `waveCorrectionStatus` (`Schema`, `Authority`, `ValidationRequest`,
  `NextTransition` with `Collect.Inputs` `CaptureOperation`, `Arguments`
  `Name`/`Value`, `Submission`), `waveSubmissionDescriptor` (all four
  fields), `waveSubmissionValue` (`Slot`, `Domain`, `Schema`,
  `AllowedValues`, `SubstitutionLocation`), `waveOperationResult`
  (`LineageID`, `State`, `TargetIdentity`), `decodeWaveOperation`,
  `readCorrectionStatusForContract`, `correctionSubmissionArguments`,
  `requireReviewState`, `stageWaveCandidate`, `writeCorrectedCandidate`,
  `readAtomicReviewStatus`, `startAtomicTransactionFromSelectorlessStatus`,
  `stageAtomicHighRiskCorrectionCandidate`,
  `captureAtomicReviewerSlotsWithTerminalVerifier`,
  `requireAtomicLastCaptureReviewerResults`,
  `captureExactSelectedReviewerSlots`, `requireAtomicLineageAcknowledged`.

B5 and B6 call each other in both directions (B6 defines
`stageCaptureEvidenceDescriptorCorrection`; B5 defines the atomic helpers B6
drives), so they compile only together.

### 5.3 File names and build tags

No file carries a build constraint. `journeys_id_collision_test.go` maps
each constructor to its file name (`atomicReviewJourneys` to
`journeys_atomic_review.go`, `captureEvidenceDescriptorJourneys` to
`journeys_capture_evidence_v5.go`, `captureResultDryRunJourneys` to
`journeys_capture_result_dry_run.go`, `findingIDPrefixJourneys` to
`journeys_finding_id_prefix.go`, `frozenLineageResumeJourneys` to
`journeys_frozen_lineage_resume.go`, `scopeChangedFixtureJourneys` to
`journeys_scope_changed_fixture.go`), and
`TestJourneySourcesCoverTheWholeCorpus` requires them: keep the mapping or
update that test with it. `TestRetiredLifecycleImplementationsArePhysicallyRemoved`
(`journeys_atomic_review_test.go`) opens `journeys_atomic_review.go` by
name and fails if it is missing or contains any of
`atomicBurnFinalizeCapability`, `finalizeAtomicBurnReviewerSlots`,
`captureAtomicFinalEvidenceDescriptorFor`, `captureAtomicBurnEvidence`,
`captureJ02FinalEvidence`, `finalizeAtomicBurnEvidence` (comments
included).

### 5.4 Names declared by test files

Non-test code must not declare names starting with `contractB6`, nor
`allDeclaredJourneys` (`journeys_atomic_review_test.go`),
`portableReviewAuthorityJourneyIDs`, `portableReviewAuthorityJourneySet`
(`journeys_review_authority_test.go`), `journeySource`, `journeySources`,
`journeyIDOwner`, `journeyIDCollisions` (`journeys_id_collision_test.go`),
nor the lists of `bench-b1.md` to `bench-b5.md` 5.4.

### 5.5 Documents and other modules

- The partition (`bench-partition.md`) lists the unit; its B6 row reflects
  5.1.
- `bench-b3.md`, `bench-b4.md`, `bench-b5.md`, `bench-b7.md` and
  `bench-b8.md` name the B6 identifiers they use; those names are kept.
- No other module imports the bench module.

## 6. Tests

Existing tests that cover B6:

| Test file | What of B6 | Superseded by the contract test? |
|---|---|---|
| `journeys_atomic_review_test.go` | `TestRetiredSDDReplacementsRemainActive` (six SDD keys map to live replacements); `TestAtomicBurnFinalStepPinsTerminalSelectorlessStatus` (j111's last step); the j111 and j78 parts of `TestFinalAtomicMigrationJourneysRatifyIssue3417`, `TestCurrentTerminalJourneysRequireAcknowledgementBeforeBurn`, `TestAtomicReviewJourneysRatifyAcknowledgementContract` (phrases, j111 opted in) | The first two fully (`TestContractB6RetirementMap`, `…JourneyDeclarations`); the j111/j78 phrase checks are implied by the full Title, Source and step-name pins, but the same tests also pin B3's j12, B5's j59 and B8's j89/j105/j114, so the file stays. Corpus-wide tests in it (`TestCorpusJourneysDeclareReviewMode`, `TestCorpusRejectsRetiredOrdinaryPathReviewJourneys`, `TestCorpusDoesNotReintroduceRetiredReceiptAndGatePins`, `TestActiveJourneyAndAxisDeclarationsExcludeRetiredLifecyclePins`, `TestHistoricalCompatibilityJourneysAreNarrowlyNamed`) are not B6's and stay. `TestRetiredLifecycleImplementationsArePhysicallyRemoved` and `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation` read source text; the partition lists them for removal (5.3). |
| `journeys_review_authority_test.go` | `TestPortableReviewAuthorityJourneysAreRegistered` and `TestIndependentReviewAuthorityProofRemains` (j111 and B5's j59 registered); the driven `TestPortableReviewAuthorityJourneys` (only with `LSH_BENCH_BINARY`) | Registration of j111: yes (`TestContractB6LiveJourneys`), but the tests also cover j59, so keep them. The driven test is not superseded: it is the driven pin for B5 and B6. `TestRetiredSDDSourceAbsent` and `TestReviewRecoveryGuardRailsPreserved` are not B6's. |
| `journeys_id_collision_test.go` | the six constructors by file name, unique IDs, `removeRetiredAtomicJourneys` applied per source | No: corpus-wide. |
| `journeys_manifest_test.go`, `bench_b3_contract_test.go` | j111, j77, j78 IDs and positions; `requirePendingApproval` and `requireUnmanagedShippedGate` through B3's j04 and j89-style Afters | No: B3's and corpus-wide pins. |
| `bench_b5_contract_test.go`, `bench_b7_contract_test.go`, `bench_b8_contract_test.go` | `retiredAtomicJourneyReplacements` to decide liveness; B7 also `frozenAuthorityInventory` | No: other units' pins. |

Added: `bench/bench_b6_contract_test.go`, 38 tests (`TestContractB6…`). A
scripted shell stand-in replaces the binary: it answers the n-th process
start (counted or not) with a scripted stdout, stderr and exit code, and
records each start's working directory and argv, so argv, order, cwd and
model-run marks are observed through `journeyRun`'s accumulator; its
sandbox is B2's `newSandbox`, so drives that need git get a real repository
from B3's `baseRepo`. Coverage: constants, `scopeChangedFixtureLenses` and
the four capabilities; the whole retirement map, the filter and which of the
unit's journeys are live; all eight journeys field by field with each `Args`
evaluated, the function each Fixture, Composite and After references, and
the capability pointers; each inline closure driven to its first invocation
and the six `requireReviewState` arguments; the two shared checks and the
inventory (real store files, a linked worktree, `LOCK`, symlink, missing
store); every j111 composite; descriptor argument building with each
refusal; the v5 capture, finalize, completion and j95 inspection drives
with exact argv, cwd, scratch files and their main failures; the dry run
including a stand-in that dirties the worktree; the finding-ID check and
loop; the frozen reads, bindings, consent rewrite and a complete 21-call
frozen resume with its file states, plus every step's failure and a
stand-in that writes into the store; and the scope-changed bindings,
payloads, captures, fixture, recovery and negative controls.

### Not pinned by a test

- Real journeys against a built `lsh` (the partition's per-unit driven run).
  Done once for this spec:
  `lsh-bench run --binary <lsh built from this tree> --only j111-approved-transaction-burns-and-shipped-gates-are-unmanaged,j77-capture-result-input-preflight-is-read-only,j78-lens-finding-id-prefix-discovery`
  completed all three (26, 7 and 16 commands). The five retired journeys
  are not in `Journeys()` and cannot be selected.
- `parse complete review status` and `parse complete STATUS`: unreachable
  once the envelope decode succeeded. `decode collect order` (a
  non-numeric `order` argument) is not sent by the tests.
- Messages whose `%+v` includes a non-nil pointer (B5's
  `waveCorrectionStatus` authority, transition, collect and descriptor
  pointers print addresses): only prefixes are pinned for
  `v5 status did not publish capture-evidence`, the descriptor drive's
  transition messages, `capture-evidence descriptor is not provider-bound`,
  `v5 correction has no targeted validation request`,
  `targeted inspection status`.
- Failures of git, of file writes and of directory walks other than a
  missing store or a symlink.
- The duplicate-argument rule of the scope-changed binding (a later
  argument wins) and of `requireScopeChangedFixtureFourLensSlots`.

## 7. Defects and oddities (pinned as-is)

1. **j111 declares no review mode.** `atomicReviewJourneys` leaves `Review`
   empty; only B3's table in `Journeys()` makes it opted in. The other seven
   journeys set `reviewOptedIn`, which B3's table overwrites anyway.
2. **The map retires five of this unit's own eight journeys** (j66, j67,
   j95, j90, j76), yet their constructors still run inside `Journeys()`
   and keep their helpers compiled. Eight keys name journeys no constructor
   builds (`j47`, `j49`, `j96`, `j98`, `j107`, `j108`, `j109`, `j128`, the
   retired SDD set), and `j11-unborn-head` points at `j110-…`, which exists
   nowhere.
3. **Retired journeys still declare retired verbs** (`review finalize`,
   `review capture-evidence`, `review inspect-candidate`); the corpus check
   against those verbs only looks at live journeys.
4. **`statusSchemaV6` is never read**, and the "v5" descriptor drive
   requires the v9 status schema.
5. **`requirePendingApproval` is named for a pending approval but asserts a
   burned one**, ignores the exit code, and accepts any action containing
   `burn` in any case.
6. **`requireUnmanagedShippedGate` scans the whole stdout for its forbidden
   words**, keys included, so an empty `lineage_id` member fails; the
   context must have exactly one member.
7. **`exerciseCaptureResultDryRun` indexes the first collect input without a
   length check**: a `collect` transition with no inputs panics, and the
   runner does not recover panics. Its "advanced" check passes whenever the
   new transition is not `collect`. The real capture drops the last word of
   the dry-run argv, relying on `--preflight` being last.
8. **`requireExplicitAtomicFourLensStatusFor` says "post-burn"** but runs
   right after the initial START, before any capture; j111 reads the same
   lineage twice in a row there.
9. **`captureEvidenceDescriptorArguments`' leak check is mostly
   unreachable**: tokens 0, 1, 4 and 5 are fixed and 2 and 3 prefixed by
   then, so `--cwd=` can never match; only whitespace inside a value can.
10. **j67 and j95 write the same evidence file name**; j95's validation file
    has no trailing newline and different evidence wording from j67's.
11. **j95's "live drift" writes the reviewed bytes back** (`return 3`), not
    new bytes; any nonzero exit counts as the drifted FINALIZE refusal.
12. **Capability declarations do not match the argv.** j111 declares a
    STATUS capability for steps that START and acknowledge, and
    `statusCapability` for the acknowledgement drive; capture steps declare
    `captureResultCapability` (no `--cwd`) while the captures pass `--cwd`;
    finalize steps declaring `finalizeResultsCapability` or
    `finalizeEvidenceCapability` pass `--lineage`; j76's evidence step
    declares B3's `captureEvidenceCapability` (no `--cwd`) while its read
    passes `--cwd`, and its last validate passes an undeclared `--lineage`;
    j90 declares the eight-flag STATUS capability for a drive that also
    starts, captures, finalizes, captures evidence and validates.
13. **Frozen drive quirks**: the restored read reuses the very first
    selectorless inventory token rather than a fresh one; the receipt
    decode ignores errors and the applicability message always prints
    `err=<nil>`; a failing START is not remembered, so its message names no
    lineage; a `frozen` decode error skips the `projection` decode, so the
    message shows an empty projection; the inventory count covers
    top-level entries only while the snapshot covers every file except any
    named `LOCK`; and the step named
    `clear any clone-local review override (a clone may only ever assert off)`
    runs `review mode enable --scope clone`.
14. **j78 accepts the terminal closure only in the fourth round**; an earlier
    closure fails, and a fourth admitted capture fails with "never
    produced". `rememberFindingIDPrefixes` stores prefixes before it has
    seen every binding.
15. **Scope-changed quirks**: negative-control captures are counted as model
    runs; `requireScopeChangedFixtureCapture` says "successor" for
    predecessor captures too; the successor check fails when either the
    subject or the context is reused although its message names both; a nil
    path list encodes as `null`.
16. **Several reads ignore the exit code**: the dry-run status read, B3's
    `readStatusForContract` behind every scope-changed read, and
    `requirePendingApproval`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (`bench-tests-t1.md`) |

It also names 16 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestActiveJourneyAndAxisDeclarationsExcludeRetiredLifecyclePins`, `TestAtomicBurnFinalStepPinsTerminalSelectorlessStatus`, `TestAtomicReviewJourneysRatifyAcknowledgementContract`, `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation`, `TestCorpusDoesNotReintroduceRetiredReceiptAndGatePins`, `TestCorpusJourneysDeclareReviewMode`, `TestCorpusRejectsRetiredOrdinaryPathReviewJourneys`, `TestCurrentTerminalJourneysRequireAcknowledgementBeforeBurn`, `TestFinalAtomicMigrationJourneysRatifyIssue3417`, `TestHistoricalCompatibilityJourneysAreNarrowlyNamed`, `TestIndependentReviewAuthorityProofRemains`, `TestPortableReviewAuthorityJourneysAreRegistered`, `TestRetiredLifecycleImplementationsArePhysicallyRemoved`, `TestRetiredSDDReplacementsRemainActive`, `TestRetiredSDDSourceAbsent`, `TestReviewRecoveryGuardRailsPreserved`.
