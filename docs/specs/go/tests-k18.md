# K18: committed-range review tests in internal/cli

Unit K18 rewrites, clean-room, eight inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K18). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the two shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because the already rewritten K14 file `review_untracked_selection_e2e_test.go` calls them.

**Snapshot.** Branch `feat/own-license-rewrite` at `1898dbea6`. All eight files resolve with `git ls-files
internal/cli/<name>_test.go`; none is missing. 22 test functions, 34 subtests (`go test -count=1 -v -run
'^(<names>)$' ./internal/cli`, about 47 s; the slowest are
`TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds` 9.8 s, `TestReviewCommittedRangeBoundaryMatrix`
6.4 s, `TestReviewCommittedRangeBoundaryBranchPointOutsideWindow` 4.8 s,
`TestNextTransitionCommittedRangeBaseStaleFork` 4.2 s, `TestReviewStatusAncestryDoesNotRepeatGitIdentityResolution`
4.2 s). All 22 pass. None skips, none checks `testing.Short()`, none calls `t.Parallel()`.

Parallelism and process state:
- 20 tests set HOME through `reviewEnabledHome` (K0, `t.Setenv`), directly or through a fixture, so none of them may
  be parallel. In `TestCommittedBaseDiffCorrectionReentryRunsReturnedContinuationForAdvertisedLanes`,
  `TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds`,
  `TestExplicitCommittedRangeStatusPreservesFrozenUntrackedExclusion` and
  `TestNextTransitionCommittedRangeBaseStaleFork` the call is inside each subtest; in
  `TestSelectorlessStatusResumesCommittedRangeCorrectionRequired` it is made once in the parent, before the subtests.
- Two tests are pure (no HOME, no repo): `TestCorrectionStatusContinuationUsesFrozenTargetSelectors` and
  `TestCorrectionStatusContinuationRefusesUnsupportedTargetKind`. The originals are not parallel; making them parallel
  is safe but not required.
- Other process state: the package seam `reviewProviderAdapterFor` (production var, `review_provider_runtime.go`) is
  swapped in two tests and restored at cleanup; `TestReviewStatusAncestryDoesNotRepeatGitIdentityResolution` also sets
  `PATH` with `t.Setenv` and swaps the production var `reviewStatusPhaseTimingsWriter` (`review_status_timing.go`),
  restoring it at cleanup. `TestBaseRefWithoutCommittedOnlyCannotFreezeTrackedWorkspace` builds and runs the real
  `lsh` binary as a child process.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_committed_correction | 520 | 7 (1 + 3 + 3 subtests) | 8 local + 1 dead | `review_range_correction_continuation_test.go` (4), `review_range_correction_fail_closed_e2e_test.go` (3) |
| review_boundary_advancement | 427 | 6 (2 + 4 subtests) | 6 local functions + 1 local enum | `review_range_boundary_e2e_test.go` (6) |
| review_committed_range_base | 278 | 4 (6 subtests) | 1 local | `review_range_base_derivation_e2e_test.go` (4) |
| review_committed_correction_pinned_base | 269 | 1 (7 subtests) | 1 local | `review_range_correction_binding_e2e_test.go` (1) |
| review_committed_base_diff_correction | 223 | 1 (4 subtests) | 2 K18-internal | `review_range_correction_binding_e2e_test.go` (helpers + 1) |
| review_committed_correction_explicit_bound | 158 | 1 (4 subtests) | 2 local | `review_range_correction_binding_e2e_test.go` (1) |
| review_escalated_committed_scope | 142 | 1 | 2 shared | `review_probe_binary_fixtures_test.go` (helpers), `review_range_scope_e2e_test.go` (1) |
| review_committed_base_diff_acknowledgement | 107 | 1 | none | `review_range_scope_e2e_test.go` (1) |
| **total** | **2,124** | **22 (34 subtests)** | | 7 new files |

Subtest count: 2 + 4 (boundary matrix: two rows, each with two nested subtests) + 4 (selectorless correction) + 4
(explicit bound) + 7 (pinned base) + 1 (re-entry lane) + 3 (frozen selectors) + 3 (unsupported kinds) + 6 (stale
fork) = 34.

None of the seven names exists in `internal/cli` today, none is proposed in `tests-k0.md` to `tests-k17.md` or
`tests-k20.md` to `tests-k22.md`, and `git grep` of each stem (`review_range_`, `review_probe_binary`) is empty. No name
contains an original stem (`committed_correction`, `boundary_advancement`, `committed_range_base`,
`committed_correction_pinned_base`, `committed_base_diff_correction`, `committed_correction_explicit_bound`,
`escalated_committed_scope`, `committed_base_diff_acknowledgement`), and none is a prefix of one, so searches for old
and new names never overlap. Every new file is `package cli` (internal: the tests touch unexported identifiers). The
grouping is a proposal; any split is fine as long as each test and helper lands exactly once. Do not reuse an original
basename: the originals are deleted.

**Names.** Keep every `Test…` name unchanged (one is cited by `docs/specs/prompts/core/review-ledger-contract.md`, see
References). Keep the two shared declarations with their exact signatures (File 1). Names of K18-internal helpers
(used across two original K18 files) and local helpers are free; the names given below are the originals, reuse them
or not. Keep the literal reason codes `acknowledged_boundary_reaches_head` and `corrected_candidate_unavailable` as
string literals in the tests that use them (the ledger contract cites those locations).

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal unless marked "Error" (`t.Error`/`t.Errorf`, the test goes
  on). "Log" means `t.Log`/`t.Logf` (informational, keep or drop). Quoted messages are the original Fatal texts;
  keep their wording, the formatting verbs may differ.
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. `RT.` abbreviates package `reviewtransaction`.
  `ctx` is `context.Background()` or `t.Context()`; either is fine. `n×"c"` means `strings.Repeat("c", n)`.
- `initReviewCLIRepo` (K0) gives a fresh repo with one commit `base` holding `tracked.txt` = `base\n`, identity
  `Test <test@example.com>`. "git X" means `runReviewCLIGit(t, repo, X...)` (K0; Fatal on error, returns stdout).
  "trim" = `strings.TrimSpace`. "HEAD sha" = trim of `git rev-parse HEAD`; "HEAD tree" = trim of `git rev-parse
  HEAD^{tree}`.
- `writeReviewStartCandidate(t, repo, path, contents, mode)` (K11) writes the file and runs `git add` when Git did not
  know the path; a known path is only rewritten. "(new)" / "(known)" marks which case applies. "Write `p` = `c`"
  without that helper means a plain `os.WriteFile(<repo>/p, c, 0o644)` (Fatal on error).
  `writeUndeclaredWorkspaceFile` (K11) writes a file without any Git command (stays untracked).
- "Commit `p` = `c` as `m`" = `writeReviewStartCandidate(p, c, 0o644)`, then `git add p` (or `git add -- p` where
  stated), then `git commit -qm m`.
- "Run `args`" = `RunReview(args, &buf)` (production dispatcher; first word is the verb). Unless stated, an error is
  Fatal and the message includes the output. "Strict decode" = `decodeStrictReviewJSON` (K0, unknown fields refused).
  "Lenient decode" = `json.Unmarshal`, Fatal on error.
- "Status tokens of `e`" for a `*ReviewTransitionExecution` `e` = the verb (`e.Operation` with the `review.` prefix
  removed, or the verb from `reviewTransitionCommandVerb(e.Operation)` where stated) followed by every
  `e.Arguments[i].Token` in order.
- "Store/load `L`" = `RT.CompactAuthoritativeStore(ctx, repo, L)` then `store.Load()`, both Fatal on error.
- "Legacy START `args`" = `runLegacyFacadeStartForTestBytes(t, args)` (kept helper; Fatal on error) then strict
  decode into `ReviewFacadeStartResult` (`LineageID`, `TargetIdentity`, `SelectedLenses`, `State`, …).
- Finding shapes (all `facadeFinding`, `Severity: "CRITICAL"`):
  - "R3 finding" = `{ID: "R3-001", Location: "candidate.go:3", Claim: "candidate is wrong", ProofRefs:
    ["candidate.go:3 changed hunk"], EvidenceClass: RT.EvidenceDeterministic, CausalDisposition:
    RT.CausalIntroduced}`. "R3 finding without ID" = the same with no `ID`.
  - "Wrong-behavior finding" = `{Location: "candidate.go:1", Claim: "candidate exposes the wrong behavior",
    ProofRefs: ["exact changed hunk", "reproduced candidate failure"], EvidenceClass: deterministic,
    CausalDisposition: introduced}` (no `ID`).
- "Candidate v1" = `package candidate\nfunc value() int {\n\treturn 1\n}\n`; "candidate v2" = the same with `return 2`.
  "One-line candidate vN" = `package candidate\n\nfunc value() int { return N }\n`.
- "Origin-tracking repo" = `initReviewCLIRepo`, then `git update-ref refs/remotes/origin/main HEAD` and `git
  symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main`.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `reviewLastEventClosureSchema` | `lsh.review-last-event-closure/v1` |
| `reviewCaptureValidationCaptureOperation` | `review.capture-validation` |
| `ReviewMutationNotStarted` | `not_started` |
| `RT.TargetCurrentChanges` / `TargetBaseDiff` / `TargetBaseWorkspaceOverlay` | `current-changes` / `base-diff` / `base-workspace-overlay` |
| `RT.TargetExactRevision` / `TargetFixDiff` | `commit-range` / `fix-diff` |
| `RT.ProjectionWorkspace` / `ProjectionStaged` | `workspace` / `staged` |
| `RT.StateCorrectionRequired` / `StateEscalated` / `StateApproved` | `correction_required` / `escalated` / `approved` |
| `RT.EvidenceDeterministic` / `EvidenceInferential` / `EvidenceInsufficient` | `deterministic` / `inferential` / `insufficient` |
| `RT.CausalIntroduced` / `CausalBehaviorActivated` / `CausalUnknown` | `introduced` / `behavior-activated` / `unknown` |
| `RT.TargetStatusActionRecover` | `recover` |
| `RT.RecoveryScopeChanged` | `scope_changed` |
| `RT.TargetApplicabilityCurrent` | `current_target` |
| `model.AgentClaudeCode` | `claude-code` |

Production functions the tests call directly (non-test files of `internal/cli` unless `RT.`): `RunReview`,
`RunReviewCaptureResult(args, w) error`, `RunReviewCaptureCorrectionPlan(args, w) error`,
`RunReviewCaptureValidation(args, w) error`, `runReviewStopHook(args []string, stdin io.Reader, stdout, stderr
io.Writer) error` (`review_stop_hook.go`), `reviewTransitionArgumentMap(arguments []ReviewTransitionArgument, operation
...string) (map[string]string, error)` (`review_status_contract.go`), `reviewTransitionCommandVerb(operation string)
(string, bool)` and `reviewTransitionCommandLine(operation string, arguments []ReviewTransitionArgument) string`
(`review_next_transition.go`), `reviewCorrectionStatusContinuation(repo string, state RT.CompactState, revision string,
runtime model.AgentID) *ReviewTransitionExecution` (`review_last_event_closure.go`),
`reviewAuthorityTargetIdentity(status ReviewTargetStatusResult) string`, and the package vars
`reviewProviderAdapterFor func(reviewerprovider.Contract, model.AgentID) (reviewerprovider.Adapter, error)` and
`reviewStatusPhaseTimingsWriter io.Writer`. `RT.`: `CompactAuthoritativeStore`, `CompactTargetConsumed(ctx, repo,
target string) (bool, error)`, `SnapshotBuilder{Repo}.IntendedUntrackedInventory(ctx) (inventory []string, digest
string, err error)`, error types `*RT.GitCommandError` and `*RT.CorrectionBudgetExceededError{Actual, Remaining int}`.
`testsupport.Build(root, pkg string, flags ...string) (binary string, output []byte, err error)` (package
`internal/testsupport`; cached per process, cleaned by the package TestMain).

JSON shapes the tests reach (Go field → key): `ReviewTargetStatusResult` (`Action`, `ActionDisposition`,
`Applicability`, `TargetIdentity`, `Authority{LineageID, Revision, State}`, `Projection{Kind, Paths,
IntendedUntracked, CurrentCandidateTree, InitialSnapshotIdentity}`, `RepositoryContext{TargetIdentity}`,
`ValidationRequest{LineageID, RequestHash, CorrectionTargetIdentity, CorrectionCandidateTree, CorrectionPaths}`,
`NextTransition`, `Validate()`); `ReviewNextTransition` (`Kind`, `ReasonCode`, `Execute`, `Collect{Inputs}`,
`CorrectionRequest{TargetIdentity}`, `Continuation`); `ReviewTransitionExecution` (`Operation`, `Command`,
`Arguments`, `Binding{LineageID, TargetIdentity}`); `ReviewTransitionArgument{Name, Value, Token}`;
`ReviewTransitionInput{CaptureOperation, Arguments}`; `reviewLastEventClosureResult` (`LineageID`, `State`,
`StatusContinuation`, `Acknowledgement *ReviewTransitionExecution`); `reviewCorrectionPlanCaptureResult` (`LineageID`,
`TargetIdentity`, `State`); `ReviewRecoverResult` (`LineageID`, `TargetIdentity`); `ReviewIntegrationStartResult`
(`LineageID`, `SelectedLenses`, `RepositoryContext{Handle, TargetIdentity, Revision}`); `ReviewAssessmentResult`
(`ChangedPaths`, `Candidate{BaseRef, Consumed}`, `ReviewDue`, `ReviewDueReason`, `NextTransition`);
`ReviewIntegrationFailure` (`Code`, `Cause`, `MutationOutcome`); compact record (`Revision`, `State.State`,
`State.InitialSnapshot{Kind, BaseTree, IntendedUntracked}`, `State.CurrentSnapshot{Kind, Identity, BaseTree}`,
`State.ProposedCorrectionLines *int`).

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME; calls `testsupport.Cleanup()` after the run. |
| `reviewEnabledHome`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `writeReviewCLIJSON(t, path, value)`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `reviewCLICompactStoreDir(repo, lineage string) string`, `reviewStopHookTestPayload(t, sessionID, cwd string, stopHookActive bool, extra map[string]any) string` | `testhelpers_test.go` (K0) | `decodeReviewIntegrationFailure` strict-decodes and validates a failure envelope. `reviewCLICompactStoreDir` = `<repo>/.git/lsh/review-transactions/v2/<lineage>`. `reviewStopHookTestPayload` returns a JSON Stop-hook event with that session, cwd and flag. |
| `writeReviewStartCandidate`, `writeUndeclaredWorkspaceFile`, `boundNegotiatedStartArgs(t, args []string) []string`, `runNegotiatedReviewStartWith(t, repo, lineage string, extra ...string) ReviewIntegrationStartResult`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult`, `negotiatedReviewStartFailure(err, output string) string`, `invocationArgs(t, invocation string) []string` | `review_start_fixtures_test.go` (K11) | `boundNegotiatedStartArgs` adds the `--target` the request selects. `runNegotiatedReviewStartWith` runs `["start", "--contract", V2, "--cwd", repo, "--lineage", lineage] + extra` bound, and validates the envelope. `invocationArgs` returns the words of a printed `lsh review …` command from the verb on. |
| `startTransitionArgumentValue(t, status, name string) string`, `negotiatedStartStatusForContract(t, repo, contract string, selectors ...string) ReviewTargetStatusResult` | `review_start_transition_fixtures_test.go` (K12) | The first returns the `Value` of the execute argument `name` (Fatal when absent). The second runs STATUS with `--action-eligibility` and Fatals unless it offers a single allowed `review.start`. |
| `selectorTransitionArguments(t, status) map[string]string`, `executeSelectorTransition(t, repo string, status) []byte`, `derivedRangeTerminalStatus(t, repo string) ReviewTargetStatusResult`, `derivedRangeAssess(t, repo, base string) ReviewAssessmentResult`, `grantedDerivedRangeStart(t, repo string, offered ReviewTargetStatusResult) ReviewFacadeStartResult` | `review_status_transition_fixtures_test.go` (K13) | `derivedRangeTerminalStatus` runs selectorless `status --cwd repo --contract V2 --next-transition`, strict-decodes and validates against `status-v9.schema.json`. `derivedRangeAssess` runs `assess --cwd repo --base-ref base --committed-only --json`. `grantedDerivedRangeStart` runs the offered START (and a granted consent invocation when one comes back). `executeSelectorTransition` runs the execute transition's tokens with `--cwd=repo`. |
| `intendedUntrackedStatus(t, repo string, args ...string) ReviewTargetStatusResult`, `runTransitionTokens(t, verb string, arguments []ReviewTransitionArgument)` | `review_status_shared_fixtures_test.go` (K14) | The first runs `RunReviewStatus(["--contract", V2, "--next-transition", "--cwd", repo] + args)` and strict-decodes. The second runs `[verb] + tokens` (Fatal on error). |
| `admittedReviewerResultForTest(t, repo string, record RT.CompactRecord, lens string, order int) facadeReviewerResult`, `captureCleanCLIReviewerResult(t, repo string, started ReviewFacadeStartResult, order int, stdout *bytes.Buffer)`, `captureCLIReviewerResultWithFindings(t, repo, started, order int, findings []facadeFinding, stdout *bytes.Buffer)`, `assertApprovedCompactAuthorityBurned(t, store RT.CompactStore, lineage string)`, `writeZeroLensDocumentationCandidate(t, repo string)` | `review_capture_fixtures_test.go` (K15) | See `tests-k15.md` File 1. `writeZeroLensDocumentationCandidate` writes (new) `docs/ordinary-guide.md`, a passive 129-line document that closes approved with zero lenses. `assertApprovedCompactAuthorityBurned` acknowledges a pending approval if any, then requires the lineage's store, effect markers and incidents to be gone. |
| `captureCorrectionPlanFromCurrentStatus(t, cwd, lineage string, correctionLines int)`, `closeReviewLineageIntoCorrectionRequired(t, repo, lineage string) string`, `negotiatedReviewStatusForLineage(t, repo, lineage string) ReviewTargetStatusResult`, `reviewTransitionInputTokens(t, repo string, input ReviewTransitionInput) []string` | K17 (`review_correction_plan_request_test.go` today; K17's rewrite keeps these exact names in `review_correction_chain_fixtures_test.go`) | See `tests-k17.md` File 1. The first corroborates a reviewing lineage, runs its bound STATUS and captures the offered correction plan with that many lines. The second closes a current-changes review of a new `candidate.go` into `correction_required` (no plan) and returns the lineage. The third runs `status --cwd repo --contract V2 --next-transition --lineage L`, strict-decodes and validates. The fourth returns `["--cwd=" + repo]` + each input argument's token. |
| `corroborateRefuterClaimsForTest(t, repo, lineage string) reviewLastEventClosureResult`, `providerTargetedValidationPayload(t, request RT.TargetedValidationRequest) []byte`, `stubClaudeProviderResult(t, raw []byte)`, `providerTestAdapter{raw []byte; err error}`, `providerTestAdapterFunc func(context.Context, reviewerprovider.Invocation) ([]byte, error)`, `reviewProviderRequestHashForTest(t, prompt []byte) string` | `review_test_helpers_test.go` (kept helper) | `stubClaudeProviderResult` makes the adapter return `raw` for `claude-code` and the error `unexpected runtime` for any other agent, restored at cleanup. `reviewProviderRequestHashForTest` extracts the request hash from a provider prompt. |
| `captureReviewCLIResultFiles(t, repo, lineage string, resultPaths []string) error` | `review_captured_lens_helper_test.go` (kept helper) | One result file per lens, in order. |
| `runLegacyFacadeStartForTestBytes(t, args) ([]byte, error)` | `review_legacy_start_test_helper_test.go` (kept helper) | Test-only legacy START creating compact authority directly. |

---

## File 1: `review_probe_binary_fixtures_test.go` (shared helpers, no tests)

Both come from review_escalated_committed_scope and are also used by the rewritten K14 file
`review_untracked_selection_e2e_test.go` (1 call and 5 calls). Keep the exact names and signatures; each starts with
`t.Helper()`.

1. **`buildReviewProbeBinary(t *testing.T) string`**. Builds the CLI with `testsupport.Build(filepath.Join("..",
   ".."), "./cmd/lsh", "-buildvcs=false")` and returns the binary path. A build error is Fatal `build CLI:
   <err>\n<build output>`.
2. **`invokeReviewProbe(t *testing.T, binary, repo string, args ...string) ([]byte, string, int)`**. Runs
   `<binary> review <args…>` as a child process bound to `t.Context()`, with working directory `repo`, inheriting the
   test's environment (so the HOME set by the caller applies), and capturing stdout and stderr separately. It returns
   stdout bytes, stderr as a string and the exit code. A non-zero exit is not an error here: it Fatals (`run review
   <q args>: <err>`) only when the process could not be started at all (no process state).

---

## File 2: `review_range_boundary_e2e_test.go` (6 tests from review_boundary_advancement)

### Local helpers (names free)

- **Boundary repo**: `reviewEnabledHome`, then an origin-tracking repo.
- **Boundary STATUS (repo, selectors…)**: Run `["status", "--cwd", repo, "--contract", V2, "--next-transition"] +
  selectors` (Fatal `STATUS <selectors>: <err>\n<output>`) and strict-decode a `ReviewTargetStatusResult`.
- **Start scope (result, base, paths…) → (actual, matches)**: when the result has no execute transition it returns
  `("", false)`. Otherwise `actual` is the START's `base-ref` argument (`startTransitionArgumentValue`, which Fatals
  when absent) and `matches` holds when `actual == base` and `result.Projection.Paths` equals `paths` exactly, in
  order.
- **Assert fresh START (result, base, paths…)**: Fatal `expected a fresh START without authority for <paths>; got
  action <Action>, transition <…>, authority <…>` unless `Authority` is nil and the transition is non-nil with
  `ReasonCode == "fresh_target_ready"`, a non-nil `Execute`, and `Execute.Operation == "review.start"`. Then, as
  Errors (not Fatal): the start scope must match (`START base-ref=<actual> paths=<Projection.Paths>; want
  base-ref=<base> paths=<paths>`), and the `committed-only` argument must be `"true"` (`START committed-only=<v>; want
  true`).
- **Acknowledge (repo, lineage, target, mode, base)**, with three modes: *matrix*, *overlap*, *window*. It reads the
  boundary STATUS with `--lineage <lineage>` and requires an execute transition. In matrix and overlap mode the
  reason must also be `approved_acknowledgement_required`; in matrix mode the STATUS `TargetIdentity` must also equal
  `target`. Window mode checks neither. The failure message depends on the mode: matrix `no acknowledgement for
  <target>: <transition>`, overlap `no acknowledgement for <base>..HEAD: <transition>`, window `no acknowledgement
  offered: <transition>`. It then runs `runTransitionTokens(t, "acknowledge-approved", <execute arguments>)`. In
  matrix mode only, a selectorless boundary STATUS must then report `TargetIdentity == target`, no authority, and a
  transition with reason `target_already_acknowledged` (Fatal `acknowledged target <target> not terminal: …`).
- **Acknowledge range (repo, offered, mode, base)**: runs `grantedDerivedRangeStart(t, repo, offered)`, overwrites the
  returned `TargetIdentity` with `offered.TargetIdentity`, captures a clean result for lens order 0
  (`captureCleanCLIReviewerResult`, output discarded), then Acknowledge (`started.LineageID`,
  `offered.TargetIdentity`, mode, base).
- **Commit and return sha**: in the tests that need it, "commit `p` with `c`" writes `p` (new) through
  `writeReviewStartCandidate`, runs `git add -- p` and `git commit -qm "update <p>"`, and returns the HEAD sha.

### Test: `TestReviewCommittedRangeBoundaryMatrix`

Pins: an explicit committed range differs from the provider's automatic (selectorless) range across successive real
acknowledgements; an acknowledged range advances the selectorless boundary to its end, any acknowledged boundary (not
only the latest) can start the next one, and an unresolved escalation does not advance it.

Rows (subtest name = name): `successive acknowledgements` (no escalation) and `unresolved escalation` (escalation).
Each row builds its own boundary repo and records `origin` = HEAD sha. Then, sharing state in sequence:

- Commit `README.md` with `# Fixture\n\nA sample project.\n` → `a`. Selectorless boundary STATUS must be a fresh START
  from `origin` over `["README.md"]`. Run `grantedDerivedRangeStart` on it and Acknowledge (its lineage, that STATUS's
  `TargetIdentity`, matrix mode); no capture happens here.
- Commit `runtime/README.md` with `# Example runtime\n\nThe sample uses mode A.\n` → `b`. Selectorless STATUS must be a
  fresh START from `a` over `["runtime/README.md"]`.
  - Escalation row: start it with `grantedDerivedRangeStart`, overwrite the target identity with the STATUS one,
    capture lens order 0 with the single finding `{Location: "runtime/README.md:3", Severity: "CRITICAL", Claim:
    "Sample mode could be documented incorrectly; attribution is unresolved", ProofRefs: ["runtime/README.md:3 does
    not establish which revision changed the mode"], EvidenceClass: insufficient, CausalDisposition: unknown}` (no
    ID). The capture output strict-decodes to a closure with `State == escalated` and no `Acknowledgement` (Fatal
    `unresolved reviewer verdict = <state>, want escalated without acknowledgement: <output>`).
  - Other row: Acknowledge range on that STATUS (matrix mode).
- Commit `prompts/README.md` with `# Example prompts\n\nA greeting example.\n` → `c`. Two subtests, both in every row,
  in this order:
  - `explicit branch point`: boundary STATUS with `--base-ref <origin> --committed-only` must be a fresh START from
    `origin` over `["README.md", "prompts/README.md", "runtime/README.md"]`. `derivedRangeAssess(t, repo, origin)`
    must report `Candidate.BaseRef == origin`, `ChangedPaths == 3`, `Candidate.Consumed == false`, `ReviewDue ==
    false`, `ReviewDueReason == "under_budget"` and a nil `NextTransition` (Fatal `explicit ASSESS did not classify
    the full unconsumed range: …`).
  - `selectorless`: selectorless STATUS must be a fresh START from `a` over `["prompts/README.md",
    "runtime/README.md"]` in the escalation row, and from `b` over `["prompts/README.md"]` in the other.
- Only in the non-escalation row, after the subtests, in the parent:
  - Explicit STATUS `--base-ref <a> --committed-only` must be a fresh START from `a` over `["prompts/README.md",
    "runtime/README.md"]`; Acknowledge range on it (matrix).
  - Commit `runtime/example/README.md` with `# Another sample\n` → `d`. Selectorless START from `c` over
    `["runtime/example/README.md"]` (the acknowledged `a..c` covers `c`).
  - Explicit `--base-ref <b> --committed-only` must start from `b` over `["prompts/README.md",
    "runtime/example/README.md"]`; Acknowledge range on it.
  - Commit `runtime/follow-up.md` with `# Follow-up\n` → `e`. Selectorless START from `d` over
    `["runtime/follow-up.md"]`.
  - Explicit `--base-ref <a> --committed-only` must start from `a` over `["prompts/README.md", "runtime/README.md",
    "runtime/example/README.md", "runtime/follow-up.md"]`; Acknowledge range on it.
  - Commit `runtime/later.md` with `# Later\n`. Selectorless START from `e` over `["runtime/later.md"]`.

### Test: `TestNextTransitionDerivedRangeAdvancesAcknowledgedBoundary`

Pins (#4815/#5638): after a committed candidate is approved and acknowledged, the reviewed boundary advances to that
commit, so a non-passive follow-up is offered as the delta since the boundary, not from the original branch point.

`reviewEnabledHome`; origin-tracking repo; `originalBase` = trim of `git rev-parse refs/remotes/origin/main`. Write the
zero-lens documentation candidate, `git add docs/ordinary-guide.md`, commit `documentation candidate`. The derived
STATUS (`derivedRangeTerminalStatus`) must offer an execute transition (Fatal `no committed-range START for the first
work unit: …`) whose `base-ref` is `originalBase` (Fatal `first work unit base-ref = <got>, want the branch point
<originalBase>`). Run `start` with that transition's tokens (Fatal `execute offered START: …`). The derived STATUS must
then carry reason `approved_acknowledgement_required` (Fatal `first work unit did not reach pending acknowledgement:
…`); run `acknowledge-approved` with its execute tokens. `RT.CompactTargetConsumed(ctx, repo, <first STATUS's
TargetIdentity>)` must return `true` with no error (Fatal `first work unit consumption = …`). Record `boundary` = HEAD
sha. Write `cmd/app/main.go` = `package main\n\nfunc main() {}\n` (new), `git add`, commit `code follow-up`. The derived
STATUS must offer `review.start` (Fatal `non-passive follow-up after the boundary not offered: …`) with `base-ref ==
boundary` (Fatal `follow-up base-ref = <got>, want the acknowledged boundary commit <boundary>; re-reviewing the
acknowledged range is the #4815 boundary drift (issue #5638)`).

### Test: `TestNextTransitionAcknowledgedBoundaryReachesHead`

Pins (#4628): when every commit after the acknowledged boundary is empty, the boundary reaches HEAD: STATUS stops
truthfully without authority or continuation, and the Stop hook stays silent.

Same first work unit as the previous test (zero-lens documentation candidate committed, derived STATUS must offer an
execute transition, Fatal `no committed-range START: …`; START it; acknowledge with the pending STATUS's execute
tokens; no reason or consumption check here). Then `git commit --allow-empty -qm "empty follow-up"`. The derived
STATUS must have a transition with `Kind == stop` and `ReasonCode == "acknowledged_boundary_reaches_head"` (keep this
literal; Fatal `empty commits after the acknowledgement did not stop at the boundary: …`), a nil `Continuation`, and
a nil `Authority` (Fatal `boundary stop carries authority or continuation: …`). Build the hook event with
`reviewStopHookTestPayload(t, "reaches-head-session", repo, false, nil)`, run `runReviewStopHook(["--agent",
"claude-code"], <event as reader>, &out, &errOut)` (Fatal on error with both outputs), and require trimmed `out` to be
empty (Fatal `stop hook reminded for a boundary that reaches HEAD: …`).

### Test: `TestReviewCommittedRangeBoundaryOverlapsFromBranchPoint`

Pins: acknowledged ranges that overlap at the branch point (`origin..a` and `origin..b`), plus `a..c` starting at a
boundary the longest prefix skips, leave the selectorless offer starting at `c`.

Boundary repo; `origin` = HEAD sha. Here "commit `p`" writes `p` = `# <p>\n` (new), `git add -- p`, commits `update
<p>`, and returns the sha. Commit `runtime/README.md` → `a`; Acknowledge range (overlap mode, base `origin`) on the
explicit STATUS `--base-ref <origin> --committed-only`. Commit `prompts/README.md`; Acknowledge range again on the same
explicit origin STATUS (overlap, base `origin`). Commit `runtime/example/README.md` → `c`; Acknowledge range on the
explicit STATUS `--base-ref <a> --committed-only` (overlap, base `a`). Commit `runtime/follow-up.md`. The selectorless
boundary STATUS must offer an execute transition with reason `fresh_target_ready` (Fatal `expected a fresh START:
…`), and its start scope must match base `c` with paths `["runtime/follow-up.md"]` (Fatal `START base-ref=<actual>
paths=<paths>; want base-ref=<c> paths=[runtime/follow-up.md]`).

### Test: `TestReviewStatusAncestryDoesNotRepeatGitIdentityResolution`

Pins: selectorless STATUS walking a 63-commit unacknowledged slice resolves the Git repository identity a fixed,
small number of times, not once per commit, and still offers the slice.

Boundary repo. Write `runtime/README.md` = `# Runtime\n` (new) and commit `acknowledged slice`; Acknowledge range on
the selectorless boundary STATUS (overlap mode, base `""`). `boundary` = HEAD sha. Write `runtime/impl.go` =
`package runtime\n` (new) and commit `start next slice`; then 62 times, for `i` from 0 to 61, rewrite it to
`package runtime\nconst Value = <i>\n` (known) and run `git commit -qam "advance next slice"`.

Install a counting Git shim: find the real `git` with `exec.LookPath` (Fatal on error); in a fresh temp dir write an
executable (`0o700`) `/bin/sh` script named `git` that, when any argument equals `--git-common-dir`, appends one line
`.` to a trace file in that dir and sleeps 0.45 s, then always `exec`s the real git (path single-quoted for the
shell) with all arguments unchanged. Prepend the dir to `PATH` with `t.Setenv`. Swap `reviewStatusPhaseTimingsWriter`
for a buffer (restored at cleanup).

Run `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--phase-timings"]`, timing it. Read the trace
file (Fatal on read error, so at least one resolution must have happened); `resolutions` = number of newlines. Log the
elapsed time, the count and the phase timings. The run must have succeeded (Fatal `STATUS did not offer the
unacknowledged slice within its unchanged budget: …`); strict-decode the output and Assert fresh START from
`boundary` over `["runtime/impl.go"]`. Finally `resolutions` must be at least 1 and below 30 (Fatal `Git identity
resolutions = <n>; want a fixed number well below the 63-commit slice`).

### Test: `TestReviewCommittedRangeBoundaryBranchPointOutsideWindow`

Pins: an exact acknowledgement whose branch point is older than the first-parent window still advances the boundary.

Boundary repo. 65 commits: for `i` from 0 to 64 write `runtime/part-<i as %02d>.md` = `# part\n` (new), `git add --
.`, `git commit -qm "part <i>"`. `reviewed` = HEAD sha. Acknowledge range on the selectorless boundary STATUS (window
mode, base `""`). Write `runtime/after.md` = `# after\n` (new), `git add -- .`, commit `after`. The selectorless
STATUS start scope must match base `reviewed` with paths `["runtime/after.md"]` (Fatal `want START from <reviewed>
with only runtime/after.md; got <transition> paths=<paths>`).

---

## File 3: `review_range_base_derivation_e2e_test.go` (4 tests from review_committed_range_base)

### Local helper: trunk/integration split repo (original `buildTrunkIntegrationSplitRepo(t) (repo, develop string)`)

Reproduces the #4639 shape: `refs/remotes/origin/HEAD` names a default branch that stays at the base commit while work
lands on an integration branch `develop`. It does not set HOME (callers call `reviewEnabledHome` first). Starting
from `initReviewCLIRepo`, it records the default branch name (`git symbolic-ref --short HEAD`, trimmed) **before**
creating `develop`, then `git checkout -qb develop` and adds two commits on it with plain writes: `integration.md` =
`integration work\n` (commit `integration work one`) and `integration-two.md` = `integration work two\n` (commit
`integration work two`), each with `git add <file>`. `develop` = trim of `git rev-parse refs/heads/develop`. It points
`refs/remotes/origin/<default>` at the default branch (still the base commit), `refs/remotes/origin/develop` at
`develop`, and makes `refs/remotes/origin/HEAD` a symbolic ref to `refs/remotes/origin/<default>`. HEAD is left on
`develop`. Returns `(repo, develop)`.

"Feature commit" below = plain write `feature.txt` = `the change under review\n`, `git add feature.txt`, commit
`feature work`. "Derived START offered" = `derivedRangeTerminalStatus` has a non-nil execute transition with
`Operation == "review.start"`.

### Test: `TestNextTransitionCommittedRangeBasePrefersBranchUpstream`

Pins (#4639): a feature branch tracking the integration branch derives its committed range from the merge-base with
its upstream, not from the stale default branch.

`reviewEnabledHome`; split repo; `git checkout -qb feature`; feature commit; `git config remote.origin.fetch
+refs/heads/*:refs/remotes/origin/*`, `git config branch.feature.remote origin`, `git config branch.feature.merge
refs/heads/develop`. Derived START offered (Fatal `no derived committed-range START for the tracked feature branch:
…`). `reviewTransitionArgumentMap(Execute.Arguments, Execute.Operation)` (no error) must have `base-ref == develop`
(Fatal `derived START base-ref = <got>, want the merge-base with the branch's upstream (integration tip <develop>); a
base on the stale default branch spans unrelated merged work (issue #4639)`).

### Test: `TestNextTransitionCommittedRangeBaseRetainsDefaultBranchForLevelUpstream`

Pins (#4412): a branch level with its own upstream (empty upstream range) keeps the default-branch derivation and still
offers an executable START rather than an unroutable collect.

`reviewEnabledHome`; split repo; `git checkout -qb feature`; feature commit; `feature` = trim of `git rev-parse
refs/heads/feature`; `git update-ref refs/remotes/origin/feature <feature>`; `git config branch.feature.remote
origin`; `git config branch.feature.merge refs/heads/feature` (no fetch refspec). Derived START offered (Fatal
`level-upstream branch lost the derived committed-range START (must not regress #4412): …`); the argument map (with
operation, no error) must have a non-empty `base-ref` (Fatal `derived START carries no base-ref: …`).

### Test: `TestNextTransitionCommittedRangeBaseCrissCrossUpstreamKeepsDefaultBranch`

Pins: when the upstream has several merge-bases with HEAD, the upstream refinement declines and the default-branch
derivation still offers START.

`reviewEnabledHome`; split repo (HEAD on `develop`). Build a criss-cross: `git checkout -qb side`, plain write
`side.txt` = `side\n`, add, commit `side work`; `git checkout develop`, plain write `develop-side.txt` = `develop
side\n`, add, commit `develop side work`; record `preMerge` = trim of `git rev-parse develop`; `git merge --no-ff -qm
"merge side into develop" side`; `git checkout side`; `git merge --no-ff -qm "merge pre-merge develop into side"
<preMerge>`; `git checkout -B feature side`; feature commit. `git merge-base --all HEAD develop` (trimmed) must hold
exactly two lines (Fatal `fixture is not criss-cross: merge-base --all returned <q>`). Then `git config
remote.origin.fetch +refs/heads/*:refs/remotes/origin/*`, `git update-ref refs/remotes/origin/develop develop`, `git
config branch.feature.remote origin`, `git config branch.feature.merge refs/heads/develop`. Derived START offered
(Fatal `criss-cross upstream lost the derived committed-range START (must keep the default-branch derivation): …`).

### Test: `TestNextTransitionCommittedRangeBaseStaleFork`

Pins: in a fork whose own default branch is stale, selectorless STATUS derives the range from the upstream fork point
when that tip is in HEAD's history and subsumes the origin range; otherwise it keeps the origin default. A reversal
authored on the feature stays visible; an explicit STATUS freezes the caller's base as a tree.

Six subtests, in this order: `fresh_upstream`, `shorter_incomparable_range`, `upstream_not_in_head`,
`reverted_upstream_format`, `chained_tips`, `incomparable_tips`. Each: `reviewEnabledHome`; repo; `git branch -M main`.
Here "commit `f` = `c`" writes `f` through `writeReviewStartCandidate` (0o644, new or known), `git add f`, `git commit
-qm f` (the message is the file name). `originRef` = `refs/remotes/origin/main`, `upstreamRef` =
`refs/remotes/upstream/main`; "rev X" = trim of `git rev-parse X`.

Shared shape, with per-row variations in brackets:
1. [`reverted_upstream_format`: first commit `format.txt` = `base\n`.] `root` = rev HEAD. [`shorter_incomparable_range`:
   commit `fork-default.txt` = `fork-only default work\n`.] `origin` = rev HEAD.
2. `git remote add origin origin.git`, `git remote add upstream upstream.git`, `git update-ref <originRef> <origin>`,
   `git symbolic-ref refs/remotes/origin/HEAD <originRef>`.
3. `git switch -qc upstream-default <root>`; twelve commits of `upstream.txt` = `upstream change <i>\n` for `i` 1..12.
   [`reverted_upstream_format`: commit `tracked.txt` = `    base\n` then `format.txt` = `    base\n` (four leading
   spaces each). `chained_tips`: commit `tracked.txt` = `    base\n`, `git remote add mirror mirror.git`, `git
   update-ref refs/remotes/mirror/main HEAD`, then commit `tracked.txt` = `base\n` (the earlier tip sorts first; both
   tips differ from the feature only in `tracked.txt`). `incomparable_tips`: commit `upstream-extra.txt` = `extra
   upstream path\n`.] `upstream` = rev HEAD; `git update-ref <upstreamRef> <upstream>`.
4. `git switch -qc feature --no-track <upstreamRef>`. [`chained_tips`: commit `tracked.txt` = `base\nthe change under
   review\n`; every other row: commit `feature.txt` = `the change under review\n`.]
5. The expected base `want` is `upstream`, except:
   - `shorter_incomparable_range`: `git merge --no-ff -qm "merge fork default" <origin>`; `git merge-base <origin>
     <upstream>` (trimmed) must be `root` (Fatal `fixture merge-base = <got>, want common root <root>`); the number of
     commits in `git rev-list <ref>..HEAD` (whitespace-separated fields) for `upstream` must be lower than for
     `origin` (Fatal `fixture upstream has <n> commits to review, want fewer than origin's <m>`); `want = origin`.
   - `upstream_not_in_head`: `git switch -q upstream-default`, commit `upstream.txt` = `upstream moved after the fork
     point\n`, `git update-ref <upstreamRef> HEAD`, `git switch -q feature`; `want = origin`.
   - `reverted_upstream_format`: `git revert --no-commit <origin>..<upstream>` then `git commit -qm "revert upstream
     changes"`; `want` stays `upstream`.
   - `incomparable_tips`: a remote named `mirror` + U+3000 (ideographic space) + `copy` (Git accepts it; it must not be
     split). `git switch -qc mirror-default <origin>`, commit `mirror.txt` = `independent mirror path\n`, `git remote
     add <that name> mirror.git`, `git update-ref refs/remotes/<that name>/main HEAD`, `git switch -q feature`, `git
     merge --no-ff -qm "merge mirror default" mirror-default`; `want = origin`.
6. Make the feature fully pushed: `git update-ref refs/remotes/origin/feature HEAD`, `git branch
   --set-upstream-to=origin/feature`.

Assertions: `derivedRangeTerminalStatus` must offer `review.start` (Fatal `selectorless STATUS did not offer START:
…`). As Errors: the START's `committed-only` argument is `"true"`; its `base-ref` equals `want` (`offered START base-ref
= <got>, want <want> (origin <origin>, upstream fork point <upstream>)`). In `reverted_upstream_format` only, as an
Error, `Projection.Paths` equals `["feature.txt", "format.txt", "tracked.txt", "upstream.txt"]`. In `fresh_upstream`
only: `negotiatedStartStatusForContract(t, repo, V2, "--base-ref", <originRef>, "--committed-only")`, and as an Error
its START `base-ref` must equal rev `<originRef>^{tree}` (the explicitly selected tree).

---

## File 4: `review_range_correction_continuation_test.go` (4 tests from review_committed_correction)

### Test: `TestCommittedBaseDiffLastReviewerCapturePublishesExactStatusContinuation`

Pins: the last reviewer capture of a committed base-diff review that closes `correction_required` publishes an exact,
runnable `review.status` continuation bound to the frozen base tree, which still answers after the named base branch
moves.

Setup: `reviewEnabledHome`; repo; `git branch frozen-base HEAD`; write `candidate.go` = candidate v1 with mode
**0o755** (new); `git add candidate.go`; commit `wrong candidate`. Lineage `committed-last-capture-continuation`.
Legacy START `["--cwd", repo, "--lineage", L, "--base-ref", "frozen-base", "--committed-only"]`; store/load the record
right after START. Capture a clean result for every lens order except the last (output discarded), and the last order
with the single R3 finding, keeping that capture's output.

Assertions:
- The closure output lenient-decodes into an object with keys `schema`, `operation`, `lineage_id`, `state`,
  `status_continuation` (Fatal `decode committed final capture closure: …`). It must have `schema ==
  reviewLastEventClosureSchema`, `operation == "review/capture-result"`, `lineage_id == L`, `state ==
  correction_required` (Fatal `committed final capture closure = …, want correction-required public closure`), and a
  non-nil `status_continuation` (Fatal `committed correction closure lacks required status_continuation: …`).
- The continuation's `Operation` is `review.status` and its `Command` is non-empty.
- Its argument map has exactly six entries: `cwd` = repo, `contract` = V2, `next-transition` = `true`, `lineage` = L,
  `base-ref` = the record's `InitialSnapshot.BaseTree`, `committed-only` = `true` (count mismatch: Fatal `status
  continuation arguments = …, want exactly …`; value mismatch: Fatal `status continuation argument <q name> = <got>,
  want <want>; all=…`).
- Every argument's `Token` is `--<Name>=<Value>`; the `Command` equals `reviewTransitionCommandLine(Operation,
  Arguments)`.
- Then `git branch -f frozen-base HEAD` (the named base moves). Running the continuation's status tokens unchanged must
  succeed (Fatal `run closure status continuation unchanged: …`); the strict-decoded STATUS must have a transition with
  reason `correction_plan_required`.

### Test: `TestCommittedBaseDiffCorrectionReentryRunsReturnedContinuationForAdvertisedLanes`

Pins: for every advertised in-process capture lane, a negotiated committed START whose single lens is captured with a
blocking finding returns a continuation that carries the lane's agent and frozen committed selectors and re-enters
the same lineage at the correction plan.

One subtest per runtime in the list `[claude-code]` (subtest name = the agent ID, `claude-code`). Each: `reviewEnabledHome`;
repo; `baseTree` = HEAD tree; write `candidate.go` = candidate v1 (0o644, new); `git add`; commit `candidate`. Lineage
`committed-<agent>-closure` (= `committed-claude-code-closure`). Run the bound negotiated START
`boundNegotiatedStartArgs(t, ["start", "--contract", V2, "--cwd", repo, "--lineage", L, "--base-ref", baseTree])`
(Fatal with `negotiatedReviewStartFailure`), decode with `decodeNegotiatedReviewStart`; `LineageID == L` and at least
one lens (Fatal `committed negotiated START = …`). Store/load; `InitialSnapshot.BaseTree == baseTree` (Fatal
`committed START base tree = <got>, want frozen <baseTree>`). `RepositoryContext` non-nil and exactly one lens (Fatal
`committed START = …, want one provider-owned lens`).

Build the reviewer payload: `admittedReviewerResultForTest(t, repo, record, lens0, 0)` with `Findings` replaced by
the R3 finding, marshalled. Make the provider adapter answer that payload for this agent and fail with `unexpected
runtime` for any other (`stubClaudeProviderResult` does exactly this for `claude-code`). Run
`RunReviewCaptureResult(["--cwd", repo, "--repository-context", ctx.Handle, "--lineage", L, "--target",
ctx.TargetIdentity, "--expected-revision", ctx.Revision, "--lens", lens0, "--order", "0", "--agent", <agent>])` (Fatal
`<agent> final capture: …`).

Assertions: the output strict-decodes into `reviewLastEventClosureResult` with `LineageID == L`, `State ==
correction_required` and a non-nil `StatusContinuation` (Fatal `<agent> terminal committed closure = …`). The
continuation operation is `review.status`. Its argument map has `agent` = the agent ID, `base-ref` = `baseTree`,
`committed-only` = `true` (Fatal `<agent> continuation selectors = …`). `reviewTransitionCommandVerb(Operation)` must
find a verb (Fatal `… has no dispatched verb`). Running that verb with the continuation tokens must succeed; the
strict-decoded STATUS has `Authority.LineageID == L` and a transition with reason `correction_plan_required` (Fatal
`<agent> closure re-entry = authority=… transition=…`).

### Test: `TestCorrectionStatusContinuationUsesFrozenTargetSelectors` (pure)

Pins: the correction STATUS continuation names exactly the selectors that apply to the frozen target kind and
projection, and no agent when the runtime is empty.

Fixed base tree `0123456789abcdef0123456789abcdef01234567`. Rows (subtest name = name):

| name | kind | projection | required arguments | absent arguments |
|---|---|---|---|---|
| `workspace` | `current-changes` | `workspace` | none | `agent`, `base-ref`, `committed-only`, `workspace-overlay`, `projection` |
| `staged` | `current-changes` | `staged` | `projection` = `staged` | `agent`, `base-ref`, `committed-only`, `workspace-overlay` |
| `workspace-overlay` | `base-workspace-overlay` | `workspace` | `base-ref` = the tree, `workspace-overlay` = `true` | `agent`, `committed-only`, `projection` |

Each calls `reviewCorrectionStatusContinuation("/frozen/repository", RT.CompactState{LineageID: "correction-status-" +
name, InitialSnapshot: {Kind, Projection, BaseTree: <tree>, Identity: "sha256:" + 64×"a"}}, "sha256:" + 64×"b", "")`
(empty runtime) and builds its argument map (no error). Each required argument has that value (Fatal `<name> selector
<q> = <got>, want <want>`); each absent argument is missing (Fatal `<name> continuation added non-applicable selector
<q>: …`).

### Test: `TestCorrectionStatusContinuationRefusesUnsupportedTargetKind` (pure)

Pins: target kinds outside the three supported ones produce no continuation at all rather than a selector-incomplete
one.

Subtests named after the kind: `commit-range` (`RT.TargetExactRevision`), `fix-diff` (`RT.TargetFixDiff`),
`malformed-target-kind` (a literal `RT.TargetKind`). Each calls `reviewCorrectionStatusContinuation("/frozen/repository",
RT.CompactState{LineageID: "unsupported-correction-status", InitialSnapshot: {Kind: kind, Identity: "sha256:" +
64×"a"}}, "sha256:" + 64×"b", claude-code)`; the result must be nil (Fatal `unsupported target kind <q> emitted
selector-incomplete continuation …`).

---

## File 5: `review_range_correction_fail_closed_e2e_test.go` (3 tests from review_committed_correction)

### Local fixtures (names free)

- **Forecast committed correction → (repo, base, lineage)** (original `forecastCommittedCorrection`). Calls
  `reviewEnabledHome` itself. Repo; `base` = `frozen-base`, created with `git branch frozen-base HEAD`; write
  `candidate.go` = candidate v1 with mode **0o755** (new), `git add`, commit `wrong candidate`. Lineage
  `committed-correction`; legacy START `["--cwd", repo, "--lineage", L, "--base-ref", "frozen-base",
  "--committed-only"]`. For each selected lens (index order) write, with `writeReviewCLIJSON`, a result file
  `<fresh t.TempDir()>/reviewer-<index>.json` holding `facadeReviewerResult{Lens, Findings, Evidence: ["reviewed frozen
  committed candidate"]}`, where `Findings` is an empty non-nil list except index 0, which holds the R3 finding
  without ID. `captureReviewCLIResultFiles` must return nil. Then `captureCorrectionPlanFromCurrentStatus(t, repo, L,
  2)`. Store/load: the state must be `correction_required` with `ProposedCorrectionLines` non-nil and equal to 2
  (Fatal `committed correction fixture = …, want an open two-line compact correction`). Returns `(repo,
  "frozen-base", L)`.
- **Commit the correction** (original `writeCommittedCorrection(t, repo, amend bool)`; only ever called with `false`,
  so the amend branch need not be kept): `candidate.go` = candidate v2 (known), `git add candidate.go`, commit
  `correct candidate`.
- **Start a second committed correction (repo, lineage, baseRef, intendedUntracked, correctionLines)** (original
  `startCommittedCorrectionFixture`). Legacy START `["--cwd", repo, "--lineage", lineage, "--base-ref", baseRef,
  "--committed-only"]`, extended when `intendedUntracked` is non-empty with `"--untracked-scope", "select",
  "--expected-untracked-inventory", <inventory digest of repo>` and then `"--intended-untracked", p` for each path in
  order. Capture every lens with `captureCLIReviewerResultWithFindings` (output discarded): order 0 with the R3 finding
  without ID, the others with an empty list. Then `captureCorrectionPlanFromCurrentStatus(t, repo, lineage,
  correctionLines)`.

### Test: `TestSelectorlessCommittedCorrectionFailsClosedForUnreadableAuthority`

Pins: a lineage whose authority state file cannot be read makes a lineage-bound committed STATUS fail with an
operational path error instead of selecting some recoverable lineage.

Forecast committed correction; store/load the `committed-correction` record. Commit the correction; `git branch -f
frozen-base HEAD`. Create a **directory** at `<reviewCLICompactStoreDir(repo, "unreadable-authority")>/review-state.json`
(`os.MkdirAll`, 0o755). Run `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage",
"unreadable-authority", "--base-ref", <record InitialSnapshot.BaseTree>, "--committed-only"]`: it must fail (Fatal
`selector-less status selected a recoverable lineage despite unreadable authority: <output>`), and the error must
wrap an `*os.PathError` (`errors.As`; Fatal `selector-less status error = <type> <err>, want operational path
error`).

### Test: `TestSelectorlessCommittedCorrectionFailsClosedForOperationalReconstruction`

Pins: when rebuilding a second committed correction fails operationally (a frozen intended-untracked file is gone),
selectorless STATUS fails with that Git command error rather than picking an authority.

Fixture: forecast committed correction; commit the correction; store/load the `committed-correction` record (after
the correction commit). Plain-write untracked `missing-reconstruction.txt` = `reconstruction fixture\n`. Start a
second committed correction with lineage `operational-reconstruction`, base = that record's `InitialSnapshot.BaseTree`,
intended untracked `["missing-reconstruction.txt"]`, 2 correction lines. Then remove `missing-reconstruction.txt`.

Run `["status", "--cwd", repo, "--contract", V2]` (no `--next-transition`, no lineage). It must fail (Fatal
`selector-less correction selected an authority despite operational reconstruction failure: <output>`) with an error
wrapping `*RT.GitCommandError` (Fatal `selector-less correction error = <type> <err>, want operational Git command
error`).

### Test: `TestSelectorlessCommittedCorrectionFailsClosedForOverBudgetReconstruction`

Pins: when a rebuilt committed correction exceeds its remaining budget, selectorless STATUS fails with the rebuilt
budget error (3 actual lines against 2 remaining) before naming any lineage.

Fixture: forecast committed correction (keep `base` = `frozen-base`, still at the initial commit). Rewrite
`candidate.go` (known) to `package candidate\nfunc value() int {\n\treturn 2\n}\nvar repaired = true\nvar extraOne =
1\nvar extraTwo = 2\nvar extraThree = 3\nvar extraFour = 4\nvar extraFive = 5\n`, `git add`, commit `large candidate`.
Start a second committed correction with lineage `healthy-reconstruction`, base `frozen-base` (the branch name), no
intended untracked, 5 correction lines. Rewrite `candidate.go` to `package candidate\nfunc value() int {\n\treturn
2\n}\nvar repaired = true\n`, `git add`, commit `over-budget correct candidate`. `git branch -f frozen-base HEAD`.

Run `["status", "--cwd", repo, "--contract", V2]`. The error must wrap `*RT.CorrectionBudgetExceededError` with
`Actual == 3` and `Remaining == 2` (Fatal `selector-less correction error = <type> <err>, want rebuilt 3/2 budget
failure`), and the output must contain neither `committed-correction` nor `healthy-reconstruction` (Fatal
`selector-less correction exposed a lineage before budget refusal: …`).

**Dead code, do not recreate:** `committedCorrectionStatus(t, repo, lineage, baseTree string)
ReviewTargetStatusResult` (review_committed_correction) has no caller.

---

## File 6: `review_range_correction_binding_e2e_test.go` (3 tests and 2 K18-internal helpers)

### K18-internal helpers (used by two original files; names free, each defined once)

- **Close committed base-diff lineage into correction_required (repo, lineage) → closure pointer** (original
  `closeCommittedBaseDiffLineageIntoCorrectionRequired(t, repo, lineage string, scope ...string)
  *reviewLastEventClosureResult`; no caller passes `scope`, so it may be dropped). Does not set HOME. `git branch
  frozen-base HEAD`; write `candidate.go` = one-line candidate v1 (0o644, new); `git add candidate.go`; commit
  `candidate`. Legacy START `["--cwd", repo, "--lineage", L, "--base-ref", "frozen-base", "--committed-only"]`; at
  least one lens (Fatal `committed base-diff START selected no lenses: …`). Capture every lens order with
  `captureCLIReviewerResultWithFindings`: order 0 with the wrong-behavior finding, the others with an empty list; the
  last order's output strict-decodes into the returned closure. Then `corroborateRefuterClaimsForTest(t, repo, L)` and
  `git branch -f frozen-base HEAD` (the named base moves; only the frozen tree must matter). The lineage is left in
  `correction_required` with no plan captured; the returned closure is the last reviewer capture's (its
  `StatusContinuation` is the bound `review.status` continuation).
- **Load record (repo, lineage) → RT.CompactRecord** (original `loadCompactReviewRecordForTest`): store/load,
  Fatal on either error.

"Frozen identity" below = the loaded record's `State.CurrentSnapshot.Identity`.

### Test: `TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds` (from review_committed_correction_pinned_base)

Pins (#3961, #3375): a committed-only lineage started through the in-process `claude-code` lane with a pinned base
commit, driven through its last capture, the correction plan and a committed correction, keeps answering its own
lineage-bound STATUS with the transition its repository context binds: a targeted validation for an ordinary or
companion-test correction, native RECOVER for an over-budget contraction. With unrelated dirty tracked content, an
accepted forecast is not re-offered or re-captured, the validation subject stays stable, and the validator approves.

Rows (subtest name = name; every row's flags not listed are false):

| name | evidence | causal | flags |
|---|---|---|---|
| `deterministic/continuation-tokens` | deterministic | introduced | none |
| `deterministic/pinned-commit-sha` | deterministic | introduced | pinned |
| `deterministic/companion-test-added` | deterministic | introduced | companion |
| `inferential/companion-test-added/pinned-commit-sha` | inferential | behavior-activated | pinned, companion |
| `deterministic/over-budget-contraction` | deterministic | introduced | contraction |
| `dirty-tracked/commit` | deterministic | introduced | pinned, dirty |
| `dirty-tracked/amend` | deterministic | introduced | pinned, dirty, amend |

Setup (one helper or inline; the original is the local `committedCorrectionStatusAfterCommit` with these seven
parameters). `reviewEnabledHome`; repo. Dirty rows first add a base note: `unrelated.md` = `base note\n` (new), `git
add`, commit `base note`. `baseCommit` = HEAD sha. Write `candidate.go` = candidate v1 (0o644, new); contraction rows
also write `helper.go` = `package candidate\nvar one = 1\nvar two = 2\nvar three = 3\n` (new); `git add .`; commit
`wrong candidate`. Lineage `committed-pinned-base-correction`; `started = runNegotiatedReviewStartWith(t, repo, L,
"--agent", "claude-code", "--base-ref", baseCommit)`. Store/load; the record's `InitialSnapshot.Kind` must be
`base-diff` and `started.RepositoryContext` non-nil (Fatal `pinned-base START = kind=… context=…, want a committed base
diff with a repository context`).

Provider stub: swap `reviewProviderAdapterFor` (restored at cleanup) so that any agent other than `claude-code` gets
the error `unexpected runtime`, and `claude-code` gets a `providerTestAdapterFunc` that inspects the invocation prompt:
when the prompt contains the bytes `"claims"` (with the quotes) it answers the refuter with
`{"refuter_request_hash":"<reviewProviderRequestHashForTest(t, prompt)>","results":[{"finding_id":"R3-001","outcome":"corroborated","proof_refs":["independent reproduction"]}]}`;
otherwise it answers the current reviewer/validator payload, a value the test replaces as it goes.

Captures: for each lens in order, set the payload to `admittedReviewerResultForTest(t, repo, record, lens, order)`
marshalled, where the last order's `Findings` is the single finding `{ID: "R3-001", Location: "candidate.go:3",
Severity: "CRITICAL", Claim: "candidate is wrong", ProofRefs: ["candidate.go:3 changed hunk"], EvidenceClass:
<row evidence>, CausalDisposition: <row causal>}`; then `RunReviewCaptureResult(["--cwd", repo,
"--repository-context", ctx.Handle, "--lineage", L, "--target", ctx.TargetIdentity, "--expected-revision",
ctx.Revision, "--lens", lens, "--order", <order>, "--agent", "claude-code"])` (Fatal `capture lens <q>: …`). The last
capture's output strict-decodes into a closure with `State == correction_required` and a non-nil `StatusContinuation`
(Fatal `final capture closure = …, want correction_required with a status continuation`).

The bound STATUS command is the continuation's verb from `reviewTransitionCommandVerb` (Fatal when not found) followed
by its tokens, except that in pinned rows the `base-ref` argument is replaced by `--base-ref=<baseCommit>` (the commit
START was pinned to instead of the frozen tree). "Bound STATUS (label)" runs it (Fatal `bound STATUS <label>: <err>
(cause: <errors.Unwrap(err)>)\n<output>`), strict-decodes and requires `Validate()` to be nil (Fatal `bound STATUS
<label> validate: …`).

Flow and assertions:
1. Bound STATUS `before the correction plan` must be a collect with reason `correction_plan_required` and exactly one
   collect input (Fatal `… want correction_plan_required`). The plan arguments are `reviewTransitionInputTokens(t,
   repo, input0)` plus `--correction-lines`, `2`; `RunReviewCaptureCorrectionPlan` with them must succeed.
2. Dirty rows only: bound STATUS `after the accepted forecast without a correction` must be a stop with reason
   `corrected_candidate_unavailable` (keep the literal) and no `Collect` (Fatal `unchanged correction must not reoffer
   its accepted forecast: …`). Capturing the same plan arguments again must fail (Fatal `the already accepted forecast
   was captured again`). Bound STATUS `after rejected forecast replay` must report the same `Authority.Revision` as the
   previous one (Fatal `rejected forecast replay changed authority`).
3. Rewrite `candidate.go` = candidate v2 (known, not committed). Bound STATUS `with the uncommitted correction` must be
   a stop with reason `corrected_candidate_unavailable` (keep the literal).
4. Companion rows: write `candidate_test.go` = `package candidate\n` (new). Contraction rows: `git rm -q helper.go`.
   Then `git add .` and either `git commit --amend --no-edit -q` (amend row) or `git commit -qm "correct candidate"`.
   Dirty rows then rewrite `unrelated.md` = `dirty note outside review scope\n` (known, left unstaged).
5. Bound STATUS `after the committed correction`:
   - Contraction row: `Action == recover`, `ValidationRequest == nil`, `RepositoryContext` non-nil with
     `TargetIdentity == reviewAuthorityTargetIdentity(status)`, transition `Kind == execute` with `Execute.Operation ==
     "review.recover"`, `Execute.Binding.LineageID == L` and `Execute.Binding.TargetIdentity == status.TargetIdentity`
     (Fatal `bound STATUS after the over-budget contraction = …, want native recovery with the selected target and
     unchanged authority context`). Strict-decode `executeSelectorTransition(t, repo, status)` into a
     `ReviewRecoverResult`; reloading the predecessor store must succeed with `Revision == status.Authority.Revision`
     (predecessor unchanged), `recovered.TargetIdentity == status.TargetIdentity` and `recovered.LineageID ==
     selectorTransitionArguments(t, status)["successor-lineage"]` (Fatal `printed contraction recovery lost its binding
     or changed predecessor: …`). The row ends here.
   - Every other row: `ValidationRequest` non-nil and a collect with reason `targeted_validation_required`, exactly one
     input whose `CaptureOperation` is `review.capture-validation` (Fatal `… want the review.capture-validation
     collect`). That input's argument map (no error) has `agent == "claude-code"` and `target ==
     ValidationRequest.CorrectionTargetIdentity` (Fatal `targeted validation input = …`).
6. Dirty rows only: bound STATUS `with the same committed correction and unrelated dirt` must report the same
   `ValidationRequest.RequestHash` and `CorrectionCandidateTree`, and `CorrectionPaths` joined by `,` equal to
   `candidate.go` (Fatal `repeated STATUS changed the committed correction subject or admitted unrelated dirt`). Set the
   payload to `providerTargetedValidationPayload(t, <step 5 ValidationRequest>)`; `RunReviewCaptureValidation(
   reviewTransitionInputTokens(t, repo, input0))` must succeed (Fatal `exact offered validator: …`); its output
   strict-decodes to a closure with `State == approved` (Fatal `validator state = …, want approved`).
   `assertApprovedCompactAuthorityBurned(t, store, L)`. `git diff -- unrelated.md` must still contain `dirty note
   outside review scope` (Fatal `unrelated dirt changed: …`).

### Test: `TestSelectorlessStatusResumesCommittedRangeCorrectionRequired` (from review_committed_base_diff_correction)

Pins (#2379/#1596, #4094): a committed-range lineage in `correction_required` keeps offering its own correction plan
on a lineage-bound STATUS without selectors; committed drift outside the frozen manifest routes to recovery; drift
inside it routes exactly like the explicit selector; and a new current-changes companion joins a correction only once
tracked.

`reviewEnabledHome` once in the parent. Four subtests, each with its own repo:

1. `clean committed range resumes its frozen correction target`: lineage `committed-range-correction-selectorless`;
   close it into correction_required; then add an untracked `scratch.txt` = `local-only notes\n`
   (`writeUndeclaredWorkspaceFile`). The loaded record must be `correction_required`, with `CurrentSnapshot.Kind ==
   base-diff` and an empty `InitialSnapshot.IntendedUntracked` (Fatal `fixture authority = state … kind … untracked
   …, want correction_required base-diff with no untracked`). `negotiatedReviewStatusForLineage` must report
   `Applicability == current_target` and an authority with this lineage in `correction_required` (Fatal
   `selectorless committed-range correction status = …`); a collect transition with reason `correction_plan_required`
   and a non-nil `CorrectionRequest` (Fatal `selectorless committed-range correction transition = …`); and both
   `status.TargetIdentity` and `CorrectionRequest.TargetIdentity` equal to the frozen identity (Fatal `selectorless
   committed-range bindings = …`). Capturing the offered plan (input 0 tokens plus `--correction-lines`, `1`) must
   succeed (Fatal `capture status-offered correction plan: …`).
2. `committed drift outside the frozen manifest routes to recovery`: lineage `committed-range-correction-drift`; close;
   load. Plain-write `unrelated.go` = `package unrelated\n`, `git add unrelated.go`, commit `drift outside the reviewed
   range`. The lineage STATUS must not keep the frozen identity (Fatal `drifted committed range kept the frozen
   identity …`), must not offer `correction_plan_required` (Fatal `drifted committed range was offered the frozen
   correction plan: …`), and must have `Action == recover`, `ActionDisposition == scope_changed`, an authority with
   this lineage, and an execute transition with operation `review.recover` (Fatal `drifted committed range status = …,
   want review.recover for scope_changed`).
3. `committed drift inside the frozen manifest matches the explicit selector`: lineage
   `committed-range-correction-in-manifest`; close; load. Rewrite `candidate.go` = one-line candidate v2 (known) and
   `git commit -qam "edit the reviewed path"`. Read the lineage STATUS, and an explicit one: Run `["status", "--cwd",
   repo, "--contract", V2, "--next-transition", "--lineage", L, "--base-ref", <record CurrentSnapshot.BaseTree>,
   "--committed-only"]` (Fatal `explicit committed-range status: …`), strict-decoded. The lineage STATUS must not keep
   the frozen identity, and both must agree on `TargetIdentity`, `Applicability`, `Action`, and on the transition
   `ReasonCode`, with both transitions non-nil (Fatal `selectorless status = …, explicit = …, want identical
   routing`).
4. `current-changes correction admits a new companion only once tracked`: `lineage =
   closeReviewLineageIntoCorrectionRequired(t, repo, "current-changes-correction-selectorless")` (K17); add untracked
   `candidate_test.go` = `package candidate\n` (`writeUndeclaredWorkspaceFile`). The lineage STATUS must have an
   authority with this lineage in `correction_required` and a collect with reason `correction_plan_required` and
   exactly one input (Fatal `STATUS with the untracked companion = …; want the same correction plan`), and
   `Projection.Paths == ["candidate.go"]` with an empty `Projection.IntendedUntracked` (Fatal `untracked companion
   entered the frozen scope: …`). Capture the plan with input 0 tokens plus `--correction-lines=1` (Fatal `capture
   correction plan: …`). Then `git add -- candidate_test.go`; `intendedUntrackedStatus(t, repo, "--lineage=" + L,
   "--agent=claude-code")` must report an authority with this lineage in `correction_required`, a transition with
   reason `targeted_validation_required`, a non-nil `ValidationRequest` with `LineageID == L` and `CorrectionPaths ==
   ["candidate_test.go"]`, and an empty `Projection.IntendedUntracked` (Fatal `tracking the companion did not bring
   it into this correction: …`).

### Test: `TestExplicitCommittedRangeStatusPreservesFrozenUntrackedExclusion` (from review_committed_correction_explicit_bound)

Pins (#6058): a committed-range correction that froze an empty intended-untracked exclusion keeps it when the bound
STATUS names the same committed base (the exact returned continuation, the pinned starting commit, or no selector),
even with an unrelated untracked file present; a different base never inherits the frozen decision and moves nothing.

Rows (subtest name = name): `exact-returned-continuation` (mode continuation, correction wanted),
`pinned-starting-commit` (mode pinned commit, wanted), `selectorless-re-entry` (mode selectorless, wanted),
`conflicting-base-does-not-inherit` (literal base `HEAD`, not wanted).

Each: `reviewEnabledHome`; repo; lineage `committed-range-correction-explicit-bound-6058`; close it into
correction_required, keeping the closure; load the record. The record must be `correction_required`, `CurrentSnapshot.Kind
== base-diff`, empty `InitialSnapshot.IntendedUntracked` (Fatal `fixture authority = … want correction_required
base-diff with a frozen empty selection`). The closure must be non-nil with a `StatusContinuation` whose operation is
`review.status` (Fatal `final reviewer capture closure = …, want the bound review.status continuation`). The
continuation command is its status tokens (verb `status` from the operation, then every token).

The STATUS arguments by mode:
- continuation: the continuation command unchanged; it must itself contain the exact tokens `--base-ref=<record
  CurrentSnapshot.BaseTree>` and `--committed-only=true` (Fatal `provider-issued continuation = …, want the frozen
  committed selector`).
- pinned commit: the continuation command with its base replaced by trim of `git rev-parse HEAD~1` (the commit START
  was pinned to).
- selectorless: `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage", L]`.
- literal base: the continuation command with its base replaced by `HEAD`.

"Replace the base" (original `replaceReviewStatusBaseRef(args []string, baseRef string) []string`, pure, works on a
copy): the first token starting with `--base-ref=` becomes `--base-ref=<baseRef>`; when there is none, append
`--base-ref=<baseRef>` and `--committed-only`. (The original's `reviewArgsContain` is a plain membership test.)

Then add an untracked `unrelated-scratch.txt` = `local-only notes\n` (`writeUndeclaredWorkspaceFile`) and Run the
arguments.

- Not wanted (conflicting base): an error is acceptable. When the run succeeds, the strict-decoded STATUS must not offer
  `correction_plan_required` (Fatal `conflicting base inherited the frozen correction decision: …`) and its
  `TargetIdentity` must differ from the frozen identity (Fatal `conflicting base resolved to the frozen target
  identity …`). Either way, reloading the record must give the same `Revision` (Fatal `rejected conflicting base
  changed authority revision <a> -> <b>`).
- Wanted: the run must succeed (Fatal `bound committed-range STATUS: …`); strict-decode; `Validate()` nil. The
  authority has this lineage, state `correction_required` and `Revision == record.Revision` (Fatal `bound
  committed-range STATUS authority = …`). The transition is a collect with reason `correction_plan_required` and a
  non-nil `CorrectionRequest`. `status.TargetIdentity` and `CorrectionRequest.TargetIdentity` both equal the frozen
  identity (Fatal `bound committed-range bindings = …`). Capturing the offered plan (input 0 tokens plus
  `--correction-lines`, `1`) must succeed (Fatal `capture the offered correction plan: …`), and its output
  strict-decodes into a `reviewCorrectionPlanCaptureResult` with `LineageID == L`, `TargetIdentity` = the frozen
  identity and `State == correction_required` (Fatal `accepted correction plan = …`).

---

## File 7: `review_range_scope_e2e_test.go` (2 tests)

### Test: `TestBaseRefWithoutCommittedOnlyCannotFreezeTrackedWorkspace` (from review_escalated_committed_scope)

Pins: the base-diff kind denotes HEAD (plus selected untracked paths), never a workspace overlay. Omitting
`--committed-only` from STATUS changes nothing; a negotiated START without it is refused as an invalid request; a plain
START without it is refused on a dirty worktree; only `--workspace-overlay` projects tracked workspace content; on a
clean worktree a plain START without the flag still freezes a base-diff at HEAD.

Process: everything goes through the real binary: `reviewEnabledHome`; `binary = buildReviewProbeBinary(t)`; calls
use `invokeReviewProbe(t, binary, <repo>, …)` (no `--cwd`; the child runs in the repo). "Probe-run `args`" requires
exit 0 and empty stderr (Fatal `review <q args>: exit=<n> stderr=<q>\n<stdout>`) and returns stdout.

Dirty repo: repo; `base` = HEAD sha; write `docs/committed.md` = `# Committed\n` (new) and commit `committed range`;
`head` = HEAD tree; write `tracked.txt` = `staged workspace content\n` (known) and `git add tracked.txt`; then write
`tracked.txt` = `unstaged workspace content\n` (known, unstaged on top of the staged change).

1. `before` = probe-run `status`.
2. `args` = `["status", "--contract=" + V2, "--next-transition=true", "--agent=claude-code", "--base-ref=" + base]`.
   Probe-run `args` and `args + "--committed-only=true"`: the two stdouts must be byte-identical (Fatal `omitting
   --committed-only changed the response:\nwithout: …\nwith: …`).
3. Strict-decode the first: `Authority == nil`, `Projection.Kind == base-diff`, `Projection.CurrentCandidateTree ==
   head`, `Projection.Paths == ["docs/committed.md"]`, a transition with reason `fresh_target_ready` and an `Execute`
   with operation `review.start` (Fatal `base-ref STATUS did not offer a committed-only START: …`). Log.
4. Take `invocationArgs(t, Execute.Command)`; keep its first word and drop every later token equal to
   `--committed-only` or `--committed-only=true`. Exactly one token must have been dropped (Fatal `base-ref STATUS did
   not render exactly one --committed-only option: …`). Invoke the reduced START: `decodeReviewIntegrationFailure(t,
   stdout)` must have `Code == "invalid_request"`, `MutationOutcome == not_started`, `Cause == "negotiated base-diff
   START requires exactly --base-ref and --committed-only"`, with exit 1 and stderr exactly `Error: The negotiated
   review request is invalid. [invalid_request]\n` (Fatal `negotiated START without --committed-only: …`). Log.
5. Invoke `start`, `--base-ref=<base>`. Take stderr without its trailing newline and cut it at the first ` A defect
   report was saved at ` (the dispatcher may append a report path); the part before must be exactly `Error: review
   start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review
   scope`, with exit 1 and empty stdout (Fatal `plain START without --committed-only: …`). Log.
6. Probe-run `args + "--workspace-overlay=true"` and strict-decode: `Authority == nil`, `Projection.Kind ==
   base-workspace-overlay`, `Projection.CurrentCandidateTree != head`, `Projection.Paths == ["docs/committed.md",
   "tracked.txt"]` (Fatal `explicit overlay did not project tracked workspace content: …`). Log.
7. Probe-run `status` again: as an **Error** (not Fatal), it must equal `before` byte for byte (`scope probes changed
   the authority inventory:\nbefore: …\nafter: …`).

Clean repo: a second `initReviewCLIRepo`; `cleanBase` = its HEAD sha; write `docs/committed.md` = `# Committed\n` (new)
and commit `clean committed range`; `cleanHead` = HEAD tree.

8. Invoke `start`, `--base-ref=<cleanBase>`: exit 0, empty stderr (Fatal `plain START on a clean worktree: …`).
   Strict-decode a `ReviewFacadeStartResult`: non-empty `LineageID` and `State == approved` (Fatal `plain START
   without --committed-only did not approve the clean committed range: …`).
9. Invoke `status`, `--contract=<V2>`, `--next-transition=true`, `--agent=claude-code`, `--base-ref=<cleanBase>`,
   `--lineage=<started.LineageID>`: exit 0, empty stderr (Fatal `bound STATUS after plain START: …`). Strict-decode:
   authority with that lineage in `approved`, `TargetIdentity == started.TargetIdentity`,
   `Projection.InitialSnapshotIdentity == started.TargetIdentity`, `Projection.Kind == base-diff`,
   `Projection.CurrentCandidateTree == cleanHead` (Fatal `plain START without --committed-only did not freeze a
   base-diff at HEAD: …`). Log.

### Test: `TestSelectorlessStatusResumesCommittedRangeApprovedAcknowledgement` (from review_committed_base_diff_acknowledgement)

Pins (#569): an approved committed-range lineage still offers its exact `review.acknowledge-approved` continuation on
a lineage-bound STATUS without selectors (the shape the public acknowledgement issues), even after the named base
branch moved, and that acknowledgement succeeds and burns the authority.

Setup: `reviewEnabledHome`; repo; `git branch frozen-base HEAD`; write `candidate.go` = candidate v1 (0o644, new), `git
add candidate.go`, commit `candidate`. Lineage `committed-range-approved-acknowledgement`; legacy START `["--cwd",
repo, "--lineage", L, "--base-ref", "frozen-base", "--committed-only"]`; at least one lens (Fatal `committed base-diff
START selected no lenses: …`). Capture every lens clean, keeping the last order's output.

Assertions:
- The last output strict-decodes to a closure with `State == approved` and a non-nil `Acknowledgement` (Fatal
  `committed base-diff final capture closure = …, want approved with a pending acknowledgement`). Its argument map (no
  error) is the expected acknowledgement.
- `git branch -f frozen-base HEAD`. Run `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage",
  L]` (Fatal `selectorless committed-range approved status: …`); strict-decode. Authority with this lineage in
  `approved` (Fatal `selectorless committed-range status authority = …`); an execute transition with operation
  `review.acknowledge-approved` (Fatal `selectorless committed-range status next transition = …`).
- Its argument map agrees with the closure's on `lineage`, `target`, `expected-revision` and `token` (Fatal
  `selectorless status acknowledge-approved argument <q> = <got>, want <want> (from the terminal capture closure)`).
- Running its status tokens (verb `acknowledge-approved`) must succeed (Fatal `run status-offered acknowledge-approved:
  …`). Then, with the lineage's store (`RT.CompactAuthoritativeStore`, Fatal on error),
  `assertApprovedCompactAuthorityBurned(t, store, L)`.

---

## Cross-file dependencies

Found by compiling the package with the eight originals emptied (`go test -c -o /dev/null -gcflags=-e -overlay
<overlay> ./internal/cli`, each original replaced by a file holding only `package cli`). The only undefined names
are:

| Declaration | Defined in | Used by (calls) | Proposed home |
|---|---|---|---|
| `buildReviewProbeBinary(t *testing.T) string` | review_escalated_committed_scope | review_untracked_selection_e2e (1; K14, rewritten) | File 1 |
| `invokeReviewProbe(t *testing.T, binary, repo string, args ...string) ([]byte, string, int)` | review_escalated_committed_scope | review_untracked_selection_e2e (5; K14, rewritten) | File 1 |

Keep both with these exact signatures. `tests-k14.md:153` already names `review_escalated_committed_scope_test.go`
(K18) as their host.

K18-internal (used across two original K18 files; names free, defined once, File 6):
`closeCommittedBaseDiffLineageIntoCorrectionRequired` and `loadCompactReviewRecordForTest`
(review_committed_base_diff_correction → review_committed_correction_explicit_bound).

Used inside one original only (names free): `forecastCommittedCorrection`, `writeCommittedCorrection`,
`writeOverBudgetCommittedCorrection`, `startCommittedCorrectionFixture`,
`committedCorrectionWithOperationalReconstructionAuthority`, `committedCorrectionWithOverBudgetReconstructionAuthority`,
`assertOperationalReconstructionFailure`, `assertReconstructedBudgetFailure` (review_committed_correction);
`committedBoundaryRepo`, `boundaryChecks` with `boundaryMatrixChecks`/`boundaryOverlapChecks`/`boundaryWindowChecks`,
`committedBoundaryStatus`, `committedBoundaryStartScope`, `assertCommittedBoundaryStart`,
`acknowledgeCommittedBoundaryRange`, `acknowledgeCommittedBoundary` (review_boundary_advancement);
`buildTrunkIntegrationSplitRepo` (review_committed_range_base); `committedCorrectionStatusAfterCommit`
(review_committed_correction_pinned_base); `replaceReviewStatusBaseRef`, `reviewArgsContain`
(review_committed_correction_explicit_bound). Dead (drop): `committedCorrectionStatus` (review_committed_correction).

Declarations K18 uses from other files: K0, K11, K12, K13, K14, K15 and K17 (the four K17 shared names above, kept by
K17's rewrite) and the kept helper files `review_test_helpers`, `review_captured_lens_helper`,
`review_legacy_start_test_helper`, `protocol_probe` (see "Shared dependencies"). K18 uses nothing defined by K16 or K19.

## References to these files elsewhere in the repo

`git grep` of the eight basenames outside `internal/cli/*_test.go` (all hits are docs; no Go code, script or build
file reads these test files by path):
- `docs/specs/go/test-triage.md:84` (the K18 row) and `docs/specs/go/test-triage.tsv` rows 162
  (boundary_advancement), 175 (committed_base_diff_acknowledgement), 176 (committed_base_diff_correction), 177
  (committed_correction_explicit_bound), 178 (committed_correction_pinned_base), 179 (committed_correction), 180
  (committed_range_base), 201 (escalated_committed_scope).
- "Existing tests around the unit" lists: `docs/specs/go/cli-r7.md:1009` (`review_committed_correction_test.go` and
  its siblings) → Files 4 to 6; `docs/specs/go/reviewtransaction-t4.md:1103-1104`
  (`review_committed_correction_pinned_base_test.go`, `review_committed_base_diff_correction_test.go`, which add a
  companion `candidate_test.go`) → File 6.
- Unit specs naming these files as hosts or users of shared helpers: `tests-k14.md:153` (`buildReviewProbeBinary`,
  `invokeReviewProbe` hosted in `review_escalated_committed_scope_test.go`) → File 1. User lists that mention K18
  originals (not locations to update): `tests-k0.md:386` (`reviewCLICompactStoreDir`), `:522`, `:699`, `:701-706`;
  `tests-k11.md:976-982, 987`; `tests-k12.md:725, 728`; `tests-k13.md:192-219, 1069-1073`; `tests-k14.md:7, 1032,
  1036`; `tests-k15.md:1024, 1027-1029, 1032`; `tests-k17.md:7, 35, 935-943, 958, 1006`.
- `docs/specs/go/tests-k21.md` (File 10, `selectorless_committed_correction_binding`) is an unrelated
  `internal/reviewtransaction` file despite the similar name.

**Test and helper names cited elsewhere** (all in `docs/specs/prompts/core/review-ledger-contract.md`, as locations of
literal reason codes; keep the names and literals, and update each location to the new file and line):
- `:201` `acknowledged_boundary_reaches_head` ← `review_boundary_advancement_test.go:303`
  (`TestNextTransitionAcknowledgedBoundaryReachesHead`) → File 2.
- `:202` `corrected_candidate_unavailable` ← `review_committed_correction_pinned_base_test.go:178` and `:193` (cited
  under the local helper name `committedCorrectionStatusAfterCommit`; the test is
  `TestCommittedCorrectionStatusAfterCommitAnswersTheTransitionItBinds`) → File 6. If the rewrite drops the helper, cite
  the test name instead.

No other `Test…` name of the 22 appears outside the eight files (`git grep` including `docs/specs/prompts/**`,
`bench/`, `e2e/`, `skills/`, `internal/assets/`). Issue numbers in the original comments (#4639, #4412, #4628, #4815,
#5638, #3961, #3375, #6058, #569, #2379, #1596, #4094) are context only; keep them in comments or drop them.

## Done criteria

1. The seven new files compile in package `cli` with the eight originals deleted, and every other file (notably the
   K14 `review_untracked_selection_e2e_test.go`) compiles unchanged: `buildReviewProbeBinary` and `invokeReviewProbe`
   exist with the same signatures.
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 22 test functions (File 2: 6, File 3: 4, File 4: 4, File 5: 3, File 6: 3, File 7: 2); 34 subtests =
   6 (`successive_acknowledgements`, `unresolved_escalation`, each with `explicit_branch_point` and `selectorless`) + 4
   (selectorless correction rows) + 4 (`exact-returned-continuation`, `pinned-starting-commit`,
   `selectorless-re-entry`, `conflicting-base-does-not-inherit`) + 7 (pinned-base rows, names containing `/`) + 1
   (`claude-code`) + 3 (`workspace`, `staged`, `workspace-overlay`) + 3 (`commit-range`, `fix-diff`,
   `malformed-target-kind`) + 6 (stale-fork rows).
4. No test skips or calls `t.Parallel()` except, optionally, the two pure continuation tests; no test that uses
   `reviewEnabledHome`, `t.Setenv`, `reviewProviderAdapterFor` or `reviewStatusPhaseTimingsWriter` is parallel.
5. `review-ledger-contract.md:201, 202` point at the new files and lines; the `test-triage.tsv` rows and the K18 row
   are left for the triage owner to update when the originals are deleted.
6. The dead helper `committedCorrectionStatus` is not recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_boundary_advancement_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_committed_base_diff_correction_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_committed_correction_pinned_base_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_committed_correction_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_escalated_committed_scope_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
