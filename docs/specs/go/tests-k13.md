# K13: review STATUS tests (part a) in internal/cli

Unit K13 rewrites, clean-room, four inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K13). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the ten shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept files and already rewritten files (K2, K3, K6) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `e6d581645`. All 44 test functions in scope pass today, with 81
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 124 s; the accounting-only recovery test alone
takes about 70 s). None skips. Five call `t.Parallel()` at the top level (marked below); no subtest is parallel.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_next_transition | 1,000 | 18 (46 subtests) | 4 shared (schema) + 3 local + 1 type | `review_status_schema_helpers_test.go` (shared), `review_next_transition_rules_test.go` (15), `review_next_transition_e2e_test.go` (3) |
| review_selector_transition | 1,182 | 12 (18 subtests) | 3 shared + 8 local, 1 type | `review_status_transition_fixtures_test.go` (shared), `review_recover_transition_e2e_test.go` (11), `review_next_transition_rules_test.go` (1) |
| review_next_transition_empty_candidate | 565 | 12 (17 subtests) | 5 local | `review_empty_candidate_rules_test.go` (9), `review_empty_candidate_e2e_test.go` (3) |
| review_next_transition_terminal | 232 | 2 | 3 shared + 1 local | `review_status_transition_fixtures_test.go` (shared), `review_passive_delta_e2e_test.go` (2) |
| **total** | **2,979** | **44** | | 8 new files |

None of the eight names exists in `internal/cli` today, none is proposed in `tests-k11.md` or `tests-k12.md`, and
`git grep` of each stem is empty. Every new file is `package cli` (internal: the tests touch unexported identifiers
and unexported struct fields). The grouping is a proposal; any split is fine as long as each test and helper lands
exactly once. `cli-r1b.md:1015` refers to `review_next_transition*_test.go` as a glob; the two proposed
`review_next_transition_*` names keep matching it.

**Names.** Keep every `Test…` name unchanged: six are cited by `docs/specs/prompts/core/review-ledger-contract.md`
(see "References"). Keep the ten shared declarations with the exact signature. Local helper names are free, but
`docs/specs/go/cli-r3.md` §4.4 lists most of them by name as test-only identifiers that non-test code must not
declare; keeping the names avoids touching that list (renaming only makes the list stale, nothing fails).

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`. Every check is Fatal except one `t.Errorf` (stated where it occurs).
- `V2` = `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates package `reviewtransaction` (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `n×"c"` means `strings.Repeat("c", n)`. `H(c)` = `"sha256:" + 64×c` (for example `H(b)` = `sha256:bbbb…`, 64 `b`).
- "Strict decode" = `decodeStrictReviewJSON` (K0). "Lenient decode" = `json.Unmarshal`, Fatal on error.
- "Run STATUS `args`" = `RunReview(args, &buf)`; the args always start with `"status"`.
- "Status (selectors)" = `selectorTransitionStatus(t, repo, selectors...)` (File 2).
- "Arguments of `s`" = `selectorTransitionArguments(t, s)` (File 2): a name → value map of the execute arguments.
- "Argument map (with op)" = `reviewTransitionArgumentMap(args, Execute.Operation)`, Fatal on error. "Argument map"
  without op = the same call without the operation.
- "Predecessor bytes" = `os.ReadFile(store.StatePath())` (read errors ignored unless stated). "Unchanged" = byte equal.
- "Store count" = `len` of `RT.DiscoverCompactStores(ctx, repo)` (error ignored unless stated).
- "CRITICAL finding `(loc, claim)`" = `facadeFinding{Location: loc, Severity: "CRITICAL", Claim: claim, ProofRefs:
  []string{loc + " changed hunk"}, EvidenceClass: RT.EvidenceDeterministic, CausalDisposition: RT.CausalIntroduced}`.
- "Capture all lenses, finding on order k `(loc, claim)`" = for `order` in `0 … len(started.SelectedLenses)-1`:
  `captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &bytes.Buffer{})` where `findings` is
  `[]facadeFinding{}` (empty, non-nil) except at `order == k`, where it is `[CRITICAL finding (loc, claim)]`.
- "Legacy start `args`" = `runLegacyFacadeStartForTestBytes(t, args)` (Fatal on error), strict decode into
  `ReviewFacadeStartResult`.
- `writeReviewStartCandidate` (K11) stages a path Git did not know (`git add`), and only rewrites a known path. This
  matters for every candidate below; "(new)" / "(known)" marks which case applies.
- Origin setup "bare origin": `origin := t.TempDir()`; `git init --bare -q` in `origin`; in repo `remote add origin
  <origin>`, `push -q origin HEAD:refs/heads/main`, `fetch -q origin`, `symbolic-ref refs/remotes/origin/HEAD
  refs/remotes/origin/main` (all via `runReviewCLIGit`).
- "Fake origin": `update-ref refs/remotes/origin/main HEAD` then `symbolic-ref refs/remotes/origin/HEAD
  refs/remotes/origin/main` (no remote).

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `reviewNextTransitionExecute` / `Collect` / `Stop` | `execute` / `collect` / `stop` |
| `reviewCaptureResultCaptureOperation` | `review.capture-result` |
| `reviewCaptureCorrectionPlanOperation` | `review.capture-correction-plan` |
| `ForecastHorizonPartial` / `ForecastHorizonTerminal` (type `ReviewForecastHorizon`) | `partial` / `terminal` |
| `ReviewIntegrationStatusSchemaV3 … V7`, `ReviewIntegrationStatusSchema` (= V9) | `lsh.review-integration.status/v3` … `/v7`, `/v9` |
| `ReviewIntegrationProjectionSchema` | `lsh.review-integration.projection/v1` |
| `RT.TargetApplicabilityCurrent` / `Unrelated` / `Ambiguous` / `Corrupted` | `current_target` / `unrelated` / `ambiguous` / `corrupted` |
| `RT.TargetStatusActionStart` / `Validate` / `Recover` / `SelectLineage` / `RepairAuthority` / `Stop` | `start` / `validate` / `recover` / `select_lineage` / `repair_authority` / `stop` |
| `RT.ReplayabilityNotReplayable` / `StatusRequired` / `ManualActionRequired` | `not_replayable` / `status_required` / `manual_action_required` |
| `RT.StateReviewing` / `CorrectionRequired` / `Validating` / `Approved` / `Invalidated` / `Escalated` | `reviewing` / `correction_required` / `validating` / `approved` / `invalidated` / `escalated` |
| `RT.RecoveryScopeChanged` / `Invalidated` / `Escalated` (type `RecoveryDisposition`) | `scope_changed` / `invalidated` / `escalated` |
| `RT.TargetCurrentChanges` / `TargetBaseDiff` / `TargetBaseWorkspaceOverlay` / `TargetFixDiff` | `current-changes` / `base-diff` / `base-workspace-overlay` / `fix-diff` |
| `RT.ProjectionWorkspace` / `ProjectionStaged` | `workspace` / `staged` |
| `RT.RiskLow` / `RiskMedium` / `RiskHigh` | `low` / `medium` / `high` |
| `RT.LensReliability` / `RT.LensRisk` | `review-reliability` / `review-risk` |
| `RT.GatePrePR` | `pre-pr` |
| `RT.CandidatePathModified` | `M` |
| `RT.AuthorityVersionCompact` | `compact-v2` |
| `RT.EvidenceDeterministic` / `RT.CausalIntroduced` | `deterministic` / `introduced` |

Production functions and unexported fields the tests reach directly (non-test files of `internal/cli` unless
`RT.`):
- `review_next_transition.go`: `newReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string,
  artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition`;
  type `reviewNextTransitionInput` (fields used: `StartLineage`, `RepositoryContext`, `CaptureContext
  *reviewCaptureContext`, `Successor`, `Reason`, `Actor`, `Authorization`, `Selector *reviewTransitionSelector`,
  `Gate RT.GateKind`); type `reviewTransitionSelector` (fields `Kind`, `Projection`, `BaseRef`, `PrePRRepresentable`,
  `Recovery *RT.Target`); `reviewTransitionBinding(authority *ReviewTargetStatusAuthority, target, repositoryRoot
  string, repositoryContext ...string) ReviewTransitionBinding`; `reviewTransitionRecoveryAuthorization(binding,
  successor, actor, reason string) string` (lines `lsh.review-recovery-authorization/v1`, `predecessor_lineage=`,
  `predecessor_revision=`, `target_identity=`, then `successor_lineage=<s>` only when `s != ""`, then `actor=`,
  `reason=`, joined by `\n`); `reviewExecuteTransition(reason, operation string, arguments, preconditions
  []ReviewTransitionArgument, binding ReviewTransitionBinding, artifacts []ReviewTransitionArtifact)
  ReviewNextTransition`; `newReviewForecast(head ReviewNextTransition) ReviewForecast`;
  `newReviewCaptureContext(state RT.CompactState, revision string, frozen RT.FrozenCandidateContext)
  (*reviewCaptureContext, error)`; `reviewTransitionArgumentToken(argument ReviewTransitionArgument) string`.
- `review_status_contract.go`: `reviewTransitionArgumentMap(arguments []ReviewTransitionArgument, operation
  ...string) (map[string]string, error)` (errors on a repeated name; with operation `review.start`/`review.recover`
  a repeated `intended-untracked` is allowed); method `(ReviewTargetStatusResult) validateNextTransitionTargets()
  error`; `newReviewTargetStatusResultForContract(native RT.TargetStatusResult, contract string)
  ReviewTargetStatusResult`; `reviewAuthorityTargetIdentity(status) string`; unexported fields of
  `ReviewTargetStatusResult`: `repositoryRoot string`, `committedRangeBaseRef string`.
- `review_facade.go`: `validateReviewTransitionSelectorFlagCounts(args []string, operation string) error`,
  `facadePayloadHash(payload []byte) string`.
- `review_facade_exec.go`: `RunReviewRecover`, `RunReviewInvalidate` (`(args, stdout) error`),
  `reviewStatusRecoverySuccessor(ctx, root string, binding ReviewTransitionBinding, requested string) (string, error)`.
- `review_artifact.go`: `RunReviewCaptureResult(args, stdout) error`. `review_stop_hook.go`: `runReviewStopHook(args
  []string, stdin io.Reader, stdout, stderr io.Writer) error`. `review_facade.go`: `RunReview(args, stdout) error`.
- `RT.`: `IdentityForComponents`, `CompactAuthoritativeStore`, `DiscoverCompactStores`, `CompactTargetConsumed(ctx,
  repo, identity) (bool, error)`, `SnapshotBuilder{Repo}` methods `Build`, `ChangedLines`, `FrozenCandidateContext`,
  `AssessSnapshotRisk`; `BuildTargetedValidationRequestFromSnapshot`, `CompactStore.CaptureAdmittedTargetedValidatorResult`,
  `FixDeltaHashForSnapshot`, `CompactRevisionForState`, `AssessTargetStatus`, `ChangedPathManifestDigest`,
  `IsCompactAuthorityOperationalFailure`; `CompactStore.LoadContext`, `.StatePath()`, `.Dir`.
- Schema library: `jsonschema "github.com/santhosh-tekuri/jsonschema/v6"` (`NewCompiler`, `UseRegexpEngine`,
  `AddResource`, `Compile`, `*Schema.Validate`, interface `Regexp` = `String() string` + `MatchString(string) bool`).

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package. |
| `reviewEnabledHome`, `initReviewCLIRepo`, `runReviewCLIGit`, `decodeStrictReviewJSON`, `reviewShellWords(t, line) []string`, `reviewStopHookTestPayload(t, sessionID, cwd string, stopHookActive bool, extra map[string]any) string` | `testhelpers_test.go` (K0) | See `tests-k0.md`. `initReviewCLIRepo`: one commit `base` with `tracked.txt` = `base\n`. `reviewShellWords` splits a printed command the way a POSIX shell would (single quotes, backslash). |
| `writeReviewStartCandidate`, `writeUndeclaredWorkspaceFile`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `invocationArgs(t, invocation) []string` | `review_start_fixtures_test.go` (K11, rewritten) | See `tests-k11.md` File 1. `writeUndeclaredWorkspaceFile` writes without any git command. |
| `validatePublishedReviewSchema(t, schema *jsonschema.Schema, payload []byte)` | `compat_published_schema_test.go` (rewritten, K6) | Lenient-decodes `payload` to `any`, Fatal unless `schema.Validate` accepts it. |
| `RunReviewFacadeStart(args, w) error`, `RunReviewStatus(args, w) error` | `review_context_entrypoints_test.go` (kept helper) | Direct START and `review status` bound to `context.Background()`. |
| `runLegacyFacadeStartForTest(t, args []string, stdout io.Writer) error`, `runLegacyFacadeStartForTestBytes(t, args []string) ([]byte, error)` | `review_legacy_start_test_helper_test.go` (kept helper) | Test-only legacy START seam; accepts `--cwd`, `--lineage`, `--base-ref`, `--committed-only`, `--focus`, `--policy` and creates compact-v2 authority directly. |
| `corroborateRefuterClaimsForTest(t, repo, lineage string) reviewLastEventClosureResult` | `review_test_helpers_test.go` (kept helper) | Captures the pending refuter batch for a severe finding, when one exists. |
| `captureCLIReviewerResultWithFindings(t, repo string, started ReviewFacadeStartResult, order int, findings []facadeFinding, stdout *bytes.Buffer)`, `writeZeroLensDocumentationCandidate(t, repo)` | `review_last_event_closure_test.go` (K15) | The first runs `capture-result` for `SelectedLenses[order]` (uses `LineageID`, `TargetIdentity`, `SelectedLenses`). The second writes `docs/ordinary-guide.md` (new) = 129 lines `ordinary documentation line %03d` (1…129), each `\n`-terminated: a zero-lens candidate. |
| `newArtifactReview(t, high bool) (string, ReviewFacadeStartResult, RT.CompactStore, RT.CompactRecord)`, `admittedReviewerPayloadForTest(t, repo string, record RT.CompactRecord, lens string, order int, evidence ...string) []byte` | `review_artifact_test.go` (K15) | `newArtifactReview(true)`: repo with `service-token.ts` = `candidate\n` (new), direct START, loaded record (high risk, several lenses). The second returns a clean admissible reviewer result JSON for one lens. |
| `captureCorrectionPlanFromCurrentStatus(t, cwd, lineage string, correctionLines int)` | `review_correction_plan_request_test.go` (K17) | Captures any pending refuter batch, then the correction plan STATUS offers, proposing `correctionLines` lines. |
| `invalidatedRecoverySelfDerivationPredecessor(t, lineage string) (string, RT.CompactRecord)` | `review_recover_self_derivation_test.go` (K17) | New repo, `docs/predecessor.md` (new), legacy start with `lineage`, `RunReviewInvalidate`; returns repo and the loaded invalidated record. |
| `captureReviewProcessStderr(t) func() string` | `review_negotiated_stderr_silence_test.go` (K14) | Redirects `os.Stderr` to a pipe; the returned func restores it and returns what was written. |

Whichever unit lands later keeps those names.

---

## File 1: `review_status_schema_helpers_test.go` (shared helpers, no tests)

From review_next_transition. All paths are relative to the package directory: `root = filepath.Abs("../../contracts/
review-integration")` (Fatal on error). `URL(v, name)` = `https://lsh.dev/contracts/review-integration/<v>/schemas/<name>`.

1. **`compileWholeNativeStatusSchema(t *testing.T, name string) *jsonschema.Schema`** (shared). `t.Helper()`. New
   compiler with `UseRegexpEngine(reviewSchemaRegexpEngine)`. For version `v1` then `v2`, every file matching
   `<root>/<v>/schemas/*.schema.json` (`filepath.Glob` order): read, lenient-decode as `map[string]any`, and
   `AddResource(document["$id"].(string), document)`. Compile `URL("v2", name)` and return it. Fatal on any error.
   `name` may carry a JSON pointer fragment: `review_intended_untracked` calls it with
   `status-v9.schema.json#/$defs/intended_untracked_submission` and `intended-untracked-selection.schema.json`; every
   other caller passes `status-v9.schema.json`.
2. **`reviewSchemaRegexpEngine(pattern string) (jsonschema.Regexp, error)`** (shared; `compat_published_schema` passes
   it to `UseRegexpEngine`). When `pattern` is exactly the Go string `"^(?!/)(?!.*(?:^|/)\\.\\.(?:/|$)).+$"` (the
   relative-path pattern of `v1/schemas/projection.schema.json`, which RE2 cannot compile), return a matcher with no
   compiled regex whose `MatchString(v)` is true iff `v != ""`, `v` does not start with `/`, `v` has no `\n`, and no
   `/`-separated segment of `v` equals `..`. Otherwise `regexp.Compile(pattern)` (return its error) and return a
   matcher that delegates `MatchString`. `String()` returns `pattern` in both cases. The matcher type is
   `reviewSchemaRegexp` (`{pattern string; re *regexp.Regexp}`; name free, listed in cli-r3 §4.4).
3. **`validateAgainstPublishedStatusNextTransitionSchema(t *testing.T, version, schemaFile string, payload []byte)`**
   (shared; K2 `review_v2_transition_schema` calls it with `("v2", name, payload)` for `status.schema.json`,
   `status-v4.schema.json`, `status-v5.schema.json`). Validates `payload` against the `$defs.next_transition` subtree
   of a published status schema, without compiling the top-level `projection` property:
   1. Read and lenient-decode `<root>/<version>/schemas/<schemaFile>`. Fatal `<schemaFile> has no $defs object` when
      `$defs` is not an object; Fatal `<schemaFile> $defs.next_transition is missing or not an object` likewise.
   2. `location = URL(version, "_test-next-transition.schema.json")`. Synthetic root = `{"$schema": <file's $schema>,
      "$id": location, "$defs": <file's $defs>}`, then every key of `next_transition` copied over it.
   3. New compiler with the **default** regexp engine. Add resources (each read and lenient-decoded, added under
      `URL(v, name)`): `v1`: `status-v2.schema.json` (reduced to only its `$schema`, `$id`, `$defs`),
      `transition-execution.schema.json`, `targeted-validation-request.schema.json`,
      `correction-plan-request.schema.json`, `artifact-subject.schema.json`, `start-v2.schema.json`; and, only when
      `version == "v2"`, also `v2`: `artifact-subject.schema.json`, `start.schema.json`,
      `transition-binding.schema.json`, `transition-execution.schema.json`. Then add the synthetic root at `location`.
   4. Compile `location`; lenient-decode `payload` to `any`; Fatal `published next_transition schema (<schemaFile>)
      rejected the emitted transition: <err>` on rejection. Fatal on any other error.
4. Wrappers (each `t.Helper()`, signature `(t *testing.T, payload []byte)`):
   **`validateAgainstPublishedNextTransitionSchemaV2`** → `("v1", "status-v2.schema.json")`;
   **`validateAgainstPublishedNextTransitionSchemaV4`** → `("v2", "status-v4.schema.json")` (no caller today; keep or
   drop; cli-r3 §4.4 lists it); **`validateAgainstPublishedNextTransitionSchemaV5`** (shared; K17
   `review_correction_plan_request`) → `("v2", "status-v5.schema.json")`.

## File 2: `review_status_transition_fixtures_test.go` (shared helpers, no tests)

From review_selector_transition and review_next_transition_terminal.

1. **`selectorTransitionStatus(t *testing.T, repo string, selectors ...string) ReviewTargetStatusResult`** (shared;
   K17 `review_recover_selector_replay`). `t.Helper()`. Run STATUS `["status", "--cwd", repo, "--contract", V2,
   "--next-transition"] + selectors`; Fatal `STATUS: <err>\n<output>` on error; strict decode; return.
2. **`selectorTransitionArguments(t *testing.T, status ReviewTargetStatusResult) map[string]string`** (shared; K18
   `review_committed_correction_pinned_base`). `t.Helper()`. Fatal `status lacks execute transition` unless
   `NextTransition` and `Execute` are non-nil; return the argument map **without** operation (Fatal on error).
3. **`executeSelectorTransition(t *testing.T, repo string, status ReviewTargetStatusResult) []byte`** (shared; K17
   `review_recover_selector_replay`, K18 `review_committed_correction_pinned_base`). `t.Helper()`.
   `runSelectorTransition(repo, status)`; Fatal `execute selector transition: <err>\n<payload>` on error; return
   the payload.
4. `runSelectorTransition(repo string, status) ([]byte, error)` (K13-internal): build args with
   `selectorTransitionCommandArguments` (on error return `nil, err`); `RunReview(args, &buf)`; return `buf` bytes and
   the error (bytes are returned on failure too).
5. `selectorTransitionCommandArguments(repo string, status) ([]string, error)` (K13-internal): when `NextTransition`
   or `Execute` is nil, error `selector transition is not executable: <reason>; collect recovery authorization and
   re-query STATUS before execution`, where `<reason>` is `<no transition>` or `<Kind>/<ReasonCode>`. Otherwise
   `[op, "--cwd=" + repo]` where `op` = `Execute.Operation` without the `review.` prefix, then each argument's
   `Token` in order; an empty `Token` is error `selector transition argument "<name>" has no executable token`.
6. `setSelectorTransitionArgument(arguments []ReviewTransitionArgument, name, value string) []ReviewTransitionArgument`
   (K13-internal, used by File 3 and File 7): in place, for **every** entry named `name`: set `Value`, and when its
   `Token` is non-empty recompute `Token = reviewTransitionArgumentToken(entry)`. Return the slice.
7. **`derivedRangeTerminalStatus(t *testing.T, repo string) ReviewTargetStatusResult`** (shared; K3
   `review_due_agreement`, K14 `review_status_baseref_untracked`, `review_acknowledged_restart`, K18
   `review_boundary_advancement`, `review_committed_range_base`). `t.Helper()`. Run STATUS `["status", "--cwd", repo,
   "--contract", V2, "--next-transition"]`; Fatal `derived range STATUS: <err>\n<output>`; strict decode;
   `validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), output)`; return.
8. **`derivedRangeAssess(t *testing.T, repo, base string) ReviewAssessmentResult`** (shared; K18
   `review_boundary_advancement`). `t.Helper()`. `RunReview(["assess", "--cwd", repo, "--base-ref", base,
   "--committed-only", "--json"])`; Fatal `review assess: …`; lenient decode (Fatal `decode review assess: …`).
9. **`grantedDerivedRangeStart(t *testing.T, repo string, offered ReviewTargetStatusResult) ReviewFacadeStartResult`**
   (shared; K18 `review_boundary_advancement`). `t.Helper()`. Executes STATUS's offered START and, for a medium or
   high candidate, the consent envelope's granted invocation:
   1. `args = ["start"]` + every `offered.NextTransition.Execute.Arguments[i].Token`; `RunReview` must succeed
      (Fatal `execute offered START: …`).
   2. Lenient-decode the output into `{choices: [{answer, invocation}]}` (JSON keys `choices`, `answer`,
      `invocation`). For the first choice with `answer == "granted"`: `RunReview(invocationArgs(t, invocation))` into
      the reset buffer, must succeed (Fatal `granted START: …`); stop looking.
   3. Lenient-decode the buffer (the granted output, or the first output when no granted choice existed) into
      `ReviewFacadeStartResult`; Fatal `START created no lineage` when `LineageID == ""`. Return it.
   Its lenient decoder is the local `decodeStrictReviewJSONLoose(t, payload, target)` (plain `json.Unmarshal`, Fatal
   `decode <payload>: <err>`; name listed in cli-r3 §4.4).

---

## File 3: `review_next_transition_rules_test.go` (16 pure tests)

15 tests from review_next_transition plus `TestTransitionSelectorFlagsRejectMixedAliases` from
review_selector_transition. None touches git or HOME.

Local helper **`nextTransitionTestCaptureContext(t, status ReviewTargetStatusResult, lenses []string)
*reviewCaptureContext`** (name free; listed in cli-r3 §4.4): `frozen = RT.FrozenCandidateContext{BaseTree: 40×"c",
CandidateTree: 40×"d", ChangedPathManifest: [{Path: "tracked.txt", Status: "M", OldMode: "100644", NewMode:
"100644"}]}`; `state = RT.CompactState{LineageID: status.Authority.LineageID, InitialSnapshot: RT.Snapshot{Identity:
status.TargetIdentity, BaseTree: 40×"c", CandidateTree: 40×"d", Paths: ["tracked.txt"]}, SelectedLenses: <copy of
lenses>}`; return `newReviewCaptureContext(state, status.Authority.Revision, frozen)` (Fatal on error).

"Repo root" below means setting `status.repositoryRoot = "/review-next-transition-repo"` before calling
`newReviewNextTransition`. "NT(status, lenses, artifacts, err, input)" = `newReviewNextTransition(...)`.

### Test: `TestReviewNextTransitionStateTable` (parallel; 16 subtests)

Status builder `S(applicability, state, action, replayability)` = `ReviewTargetStatusResult{Applicability, Action,
Replayability, TargetIdentity: H(b), Candidates: ["first", "second"], Authority: &{LineageID:
"review-next-transition", Revision: H(a), State: state}, Frozen: &{Tier: medium}, Projection: {Projection: workspace,
BaseTree: 40×"c", CurrentCandidateTree: 40×"d"}}` (Authority is always set, even with an empty state).

Per row: `input = reviewNextTransitionInput{}`; when `Authority.State == reviewing`: `input.RepositoryContext =
"rctx1_" + 64×"d"`, `input.CaptureContext = nextTransitionTestCaptureContext(status, lenses)`. When `Action ==
recover`: `input` is replaced by `{Successor: "review-next-successor", Reason: "authorized recovery", Actor:
"maintainer", Authorization: "lsh.review-recovery-authorization/v1\npredecessor_lineage=review-next-transition\n
predecessor_revision=<H(a)>\ntarget_identity=<H(b)>\nactor=maintainer\nreason=authorized recovery"}` (no successor
line; no spaces around `\n`). Repo root. `got = NT(status, lenses, artifacts, nil, input)`. Assert: `got.Kind ==
wantKind`; when `got.Execute != nil`, `Execute.Operation == wantOp`; `got.Validate()` nil; when `Kind == stop`,
`Execute` and `Collect` are nil. (The original also handles an empty `wantKind` by requiring a zero-value
transition; no row uses it.)

| subtest | applicability | state | action | replayability | lenses | artifacts | kind | op |
|---|---|---|---|---|---|---|---|---|
| `unreviewed workspace` | unrelated | | start | not_replayable | | | execute | review.start |
| `unreviewed staged` | (same as above) | | | | | | execute | review.start |
| `unreviewed base ref` | (same) | | | | | | execute | review.start |
| `unreviewed overlay` | (same) | | | | | | execute | review.start |
| `reviewing low partial` | current_target | reviewing | | not_replayable | [review-reliability] | | collect | |
| `reviewing all captured` | current_target | reviewing | | not_replayable | [review-reliability] | `[{}]` (one zero artifact) | stop | |
| `reviewing high partial` | current_target | reviewing | | not_replayable | [review-reliability] | | collect | |
| `correction required without provider request` | current_target | correction_required | | not_replayable | | | stop | |
| `unchanged corrected authority` | current_target | correction_required | stop | manual_action_required | | | stop | |
| `validating` | current_target | validating | | not_replayable | | | stop | |
| `reviewing without selected lenses is terminal` | current_target | reviewing | | status_required | | | stop | |
| `approved authority is terminal` | current_target | approved | validate | not_replayable | | | stop | |
| `invalidated` | current_target | invalidated | recover | manual_action_required | | | execute | review.recover |
| `escalated unchanged` | current_target | escalated | stop | manual_action_required | | | stop | |
| `ambiguous` | ambiguous | | select_lineage | status_required | | | collect | |
| `corrupt` | corrupted | | repair_authority | manual_action_required | | | stop | |

### Test: `TestReviewNextTransitionDefaultWorkspaceOverlayCollectsTargetBeforeAuthorization`

Status `{Applicability: current_target, Action: recover, ActionDisposition: escalated, TargetIdentity: H(b),
AuthorityTargetIdentity: H(a), Authority: &{LineageID: "review-overlay", Revision: H(c), State: escalated},
Projection: {Kind: base-workspace-overlay, Projection: workspace}}`. Input `{Successor: "review-overlay-successor",
Reason: "recover workspace overlay", Actor: "maintainer", Selector: &{Kind: base-workspace-overlay, Projection:
workspace, BaseRef: "main", Recovery: &RT.Target{Kind: base-workspace-overlay, Projection: workspace, BaseRef:
"main"}}}`; `input.Authorization = reviewTransitionRecoveryAuthorization(reviewTransitionBinding(status.Authority,
status.TargetIdentity, ""), successor, actor, reason)` (computed before the repo root is set). Repo root. `got =
NT(status, nil, nil, nil, input)`: `Kind == collect`, `ReasonCode == "recovery_target_unrepresentable"`, `Collect`
has exactly one input named `recovery_target_selector`.

### Test: `TestReviewTransitionArgumentToken` (parallel; 2 subtests)

Rule: execute arguments are literal argv tokens; preconditions are assertions without tokens. Per row: repo root;
`got = NT(status, nil, nil, nil, input)`; `Kind == execute`, `Execute` non-nil. For every argument: when its name is
in `wantTokens`, `Token` equals the wanted token exactly; every `Token` is non-blank (`strings.TrimSpace != ""`).
Every wanted name must have been seen. Every precondition has an empty `Token`.

| subtest | status | input | wantTokens |
|---|---|---|---|
| `fresh start token` | `{Applicability: unrelated, TargetIdentity: H(b), Projection: {Projection: workspace}}` | `{StartLineage: "review-token-start"}` | `target` → `--target=<H(b)>`; `lineage` → `--lineage=review-token-start` |
| `recovery token` | `{Applicability: current_target, Action: recover, TargetIdentity: H(b), Authority: &{LineageID: "review-token", Revision: H(a), State: invalidated}, Frozen: &{Tier: medium}, Projection: {Projection: workspace}}` | `{Successor: "review-token-successor", Reason: "authorized recovery", Actor: "maintainer", Authorization: "lsh.review-recovery-authorization/v1\npredecessor_lineage=review-token\npredecessor_revision=<H(a)>\ntarget_identity=<H(b)>\nactor=maintainer\nreason=authorized recovery"}` | `predecessor-lineage` → `--predecessor-lineage=review-token`; `successor-lineage` → `--successor-lineage=review-token-successor` |

### Test: `TestReviewCaptureTransitionArgumentToken` (parallel)

Status `{Applicability: current_target, TargetIdentity: H(b), Authority: &{LineageID: "review-capture", Revision:
H(a), State: reviewing}, Frozen: &{Tier: medium}, Projection: {Projection: workspace}}`; lenses
`[review-reliability]`; repo root; input `{CaptureContext: nextTransitionTestCaptureContext(status, lenses)}`. `got`:
`Kind == collect`, exactly one collect input; every argument of that input has a non-blank `Token`.

### Test: `TestNewReviewNextTransitionEscalatedRouting` (parallel; 3 subtests)

Rule: an escalated authority whose status action is `recover` always routes to recovery with disposition forced to
`escalated`, whether or not the target changed; only the generic same-target selector guard stops it.

Base status `B(target, authorityTarget)` = `{Applicability: current_target, Action: recover, Replayability:
manual_action_required, TargetIdentity: target, AuthorityTargetIdentity: authorityTarget, Authority: &{LineageID:
"review-escalated", Revision: H(a), State: escalated}, Frozen: &{Tier: medium}, Projection: {Projection: workspace,
BaseTree: 40×"c", CurrentCandidateTree: 40×"d"}}`. `unchanged = H(b)`, `changed = H(e)`. `Auth(t)` =
`"lsh.review-recovery-authorization/v1\npredecessor_lineage=review-escalated\npredecessor_revision=<H(a)>\n
target_identity=<t>\nactor=maintainer\nreason=authorized recovery"`. Repo root in every subtest.

1. `changed target routes to recovery with disposition forced to escalated`: `B(changed, unchanged)`; input
   `{Successor: "review-escalated-successor", Reason: "authorized recovery", Actor: "maintainer", Authorization:
   Auth(changed)}`. `Kind == execute`, `Operation == "review.recover"`; argument map (no op) `disposition ==
   "escalated"`; `got.Validate()` nil.
2. `unchanged target without a selector still routes to recovery (accounting-only edge)`: `B(unchanged, unchanged)`;
   same input with `Auth(unchanged)`. Same kind/operation and `disposition == "escalated"` (no Validate call).
3. `unchanged target with a selector still stops via the generic recovery_scope_unchanged guard`: `B(unchanged,
   unchanged)`; input `{Selector: &{Recovery: &RT.Target{Kind: current-changes}}}`. `Kind == stop`, `Execute` and
   `Collect` nil, `ReasonCode == "recovery_scope_unchanged"`.

### Test: `TestReviewRecoveryCollectionSameTargetSelectorGuard` (parallel; 3 subtests)

Status (no repo root set) `{Applicability: current_target, Action: recover, Replayability: manual_action_required,
Authority: &{LineageID: "same-target-selector", Revision: H(a), State: invalidated}, TargetIdentity: H(b),
AuthorityTargetIdentity: H(b), ActionDisposition: invalidated, Frozen: &{Tier: medium}, Projection: {Projection:
workspace}}`. Per row: `got = NT(status, nil, nil, nil, {Selector: &{Recovery: &recovery}, Successor:
"native-successor"})`; `Kind == wantKind` and `ReasonCode == wantReason`.

| subtest | recovery target kind | kind | reason |
|---|---|---|---|
| `invalidated current changes executes native recovery` | current-changes | execute | `recovery_authorized` |
| `unchanged base diff stops` | base-diff | stop | `recovery_scope_unchanged` |
| `unchanged workspace overlay stops` | base-workspace-overlay | stop | `recovery_scope_unchanged` |

For the execute row only (the others end here): `got.Validate()` nil and exactly 4 arguments. Define `V(args)` =
`reviewExecuteTransition(got.ReasonCode, got.Execute.Operation, args, got.Execute.Preconditions, got.Execute.Binding,
nil).Validate()` (rebuilding tokens and command so rejection tests argument semantics). Always work on
`slices.Clone(got.Execute.Arguments)`.
1. Appending any one of `{actor, maintainer}`, `{reason, partial}`, `{maintainer-authorization, wrong}`, `{extra,
   extraneous}` (no tokens) → `V` fails (partial or extraneous tuple).
2. `explicit` = the 4 arguments + `{actor, maintainer}`, `{reason, compatibility}`, `{maintainer-authorization,
   reviewTransitionRecoveryAuthorization(got.Execute.Binding, "", "maintainer", "compatibility")}` → `V` nil (the
   seven-argument compatibility form).
3. `explicit` with `maintainer-authorization` set (via `setSelectorTransitionArgument`) to `""`, then to `wrong` → `V`
   fails each time.
4. The 4 arguments with one value replaced: `predecessor-lineage` = `wrong`; `expected-predecessor-revision` =
   `wrong`; `successor-lineage` = `same-target-selector` (the predecessor itself); `disposition` = `wrong` → `V` fails
   each time.

### Test: `TestReviewNextTransitionCollectArgumentsValidateAgainstPublishedSchema`

Reviewing status `R(lineage)` = `{Applicability: current_target, Replayability: not_replayable, TargetIdentity: H(b),
Authority: &{LineageID: lineage, Revision: H(a), State: reviewing}, Frozen: &{Tier: medium}, Projection: {Projection:
workspace, BaseTree: 40×"c", CurrentCandidateTree: 40×"d"}}`. Here `R("review-schema")`; lenses
`[review-reliability]`; repo root; input `{CaptureContext: nextTransitionTestCaptureContext(...)}`. `got`: `Kind ==
collect`, exactly one input with `CaptureOperation == "review.capture-result"`. `json.Marshal(got)` passes
`validateAgainstPublishedNextTransitionSchemaV5`.

### Test: `TestReviewNextTransitionCollectContextValidatesAgainstPublishedSchema`

`R("review-context-schema")`, same lenses/input. `got.Collect` non-nil with one input whose `ArtifactSubject` is
non-nil and `ChangedPathManifest` is nil (the per-lens manifest is no longer inlined; the artifact subject commits
to it). Marshal; V5 validation.

### Test: `TestReviewNextTransitionRecoverySelectorArgumentsValidateAgainstPublishedSchema` (1 subtest)

Subtest `authorized recovery selector executes and validates`: status `{Applicability: current_target, Action:
recover, ActionDisposition: scope_changed, Replayability: not_replayable, TargetIdentity: H(b),
AuthorityTargetIdentity: H(c), Authority: &{LineageID: "review-selector-schema", Revision: H(a), State: approved},
Frozen: &{Tier: medium}, Projection: {Projection: workspace, Kind: base-diff, BaseTree: 40×"d", CurrentCandidateTree:
40×"e"}}`. Input `{Gate: pre-pr, Successor: "review-selector-successor", Reason: "expand approved scope", Actor:
"maintainer", Selector: &{Kind: base-diff, BaseRef: "main", PrePRRepresentable: true, Recovery: &RT.Target{Kind:
base-diff, BaseRef: "main", Projection: workspace}}}`; `Authorization = reviewTransitionRecoveryAuthorization(
reviewTransitionBinding(status.Authority, status.TargetIdentity, ""), successor, actor, reason)`. Repo root. `got`:
`Kind == execute`, `Operation == "review.recover"`, `SelectorArguments` non-nil and deep-equal to `[{Name:
"base-ref", Value: "main"}, {Name: "committed-only", Value: "true"}]` (no tokens). Marshal; pass
`validateAgainstPublishedNextTransitionSchemaV2` (v1 status-v2 subtree).

### Test: `TestReviewNextTransitionCollectArgumentsValidateAgainstPublishedV2Schema`

`R("review-schema-v2")` with `Contract: V2`; same lenses/input. `Kind == collect`, exactly one input; marshal; V5
validation.

### Test: `TestReviewNextTransitionRefusesTargetDriftAndUnverifiableCaptures`

Status `{Applicability: current_target, Authority: &{LineageID: "target-drift", Revision: H(a), State: reviewing},
TargetIdentity: H(b), Frozen: &{Tier: high}}`; repo root. `got = NT(status, [review-risk], nil,
errors.New("tampered capture"), {})`: `Kind == stop`, `ReasonCode == "captured_artifacts_unverifiable"`, `Execute`
and `Collect` nil.

### Test: `TestReviewForecastMirrorsExactlyOneNextTransition` (2 subtests)

Per row (no repo root): `head = NT(status, nil, nil, nil, {})`; `forecast = newReviewForecast(head)`: `Horizon ==
horizon` and exactly one step; the step has `Step == 1`, `Kind == head.Kind`, `ReasonCode == head.ReasonCode`, and a
non-blank `Description`.

| subtest | status | horizon |
|---|---|---|
| `stop` | `{Applicability: corrupted}` | `terminal` |
| `execute` | `{Applicability: unrelated, TargetIdentity: H(a)}` | `partial` |

### Test: `TestReviewStatusValidateRejectsMalformedForecast` (10 subtests)

Base status: `newReviewTargetStatusResultForContract(RT.TargetStatusResult{Applicability: corrupted,
AuthorityVersion: compact-v2, Action: stop, Replayability: not_replayable}, V2)`; then `TargetIdentity = H(a)` and
`Projection = {Schema: "lsh.review-integration.projection/v1", Projection: workspace, BaseTree: 40×"a",
InitialReviewTree: 40×"b", CurrentCandidateTree: 40×"c", PathsDigest: H(a), IntendedUntrackedProof: H(b),
InitialSnapshotIdentity: H(a), CurrentSnapshotIdentity: H(a), Paths: ["tracked.txt"], IntendedUntracked: []}`.
`item` = `{Step: 1, Kind: "stop", ReasonCode: "corrupted_or_unverifiable_authority", Description: "desc"}`.

Per row: copy the status; `Forecast = &forecast`; when `next`, `NextTransition = &{Kind: "stop", ReasonCode:
"corrupted_or_unverifiable_authority"}`; `Validate()` must return an error containing `wantErr`.

| subtest | forecast (horizon; steps) | next | wantErr |
|---|---|---|---|
| `missing next` | terminal; [item] | false | `forecast without next_transition is invalid` |
| `invalid horizon` | `invalid_horizon`; [item] | true | `invalid forecast horizon "invalid_horizon"` |
| `complete horizon` | `complete`; [item] | true | `invalid forecast horizon "complete"` |
| `multiple steps` | terminal; [item, item] | true | `forecast must contain exactly one step` |
| `step is not one` | terminal; [item with Step 2] | true | `forecast step must be 1, got 2` |
| `invalid kind` | terminal; [item with Kind `invalid_kind`] | true | `forecast step 1 has invalid kind "invalid_kind"` |
| `empty reason` | terminal; [item without ReasonCode] | true | `forecast step 1 has empty reason_code` |
| `empty description` | terminal; [item without Description] | true | `forecast step 1 has empty description` |
| `head divergence` | terminal; [item with Kind `execute`] | true | `forecast head (execute/corrupted_or_unverifiable_authority) diverges` |
| `stop partial` | partial; [item] | true | `stop transition requires a terminal forecast` |

### Test: `TestReviewStatusEscalationRequiresCurrentSchema` (7 subtests)

`identity = H(a)`. Native `RT.TargetStatusResult{Applicability: current_target, AuthorityVersion: compact-v2,
LineageID: "compact-escalated", State: escalated, Generation: 1, Revision: identity, Action: stop, Replayability:
manual_action_required, OriginalChangedLines: 1, Tier: low, TargetIdentity: identity, Escalation:
&RT.CompactEscalationEvidence{Cause: "correction_budget_exceeded", FindingIDs: ["finding-1"]}}`. `status =
newReviewTargetStatusResultForContract(native, V2)`; `Projection = {Schema: projection/v1, Kind: current-changes,
Projection: workspace, BaseTree: 40×"a", InitialReviewTree: 40×"b", CurrentCandidateTree: 40×"c", PathsDigest,
IntendedUntrackedProof, InitialSnapshotIdentity, CurrentSnapshotIdentity: identity (all four), Paths: [],
IntendedUntracked: []}`. First: `json.Marshal(status)` passes `validatePublishedReviewSchema(compileWhole(
status-v9))`.

Per row: copy; set `Schema`, `Contract` (= V2 in every row), `Action`, `ActionDisposition`, `Escalation`;
`Validate()`: with `wantErr` it must fail containing it; otherwise it must be nil.

| subtest | schema | action | disposition | escalation | wantErr |
|---|---|---|---|---|---|
| `v3` | status/v3 | stop | | native's | `status escalation requires review status schema v7` |
| `v4` | status/v4 | stop | | native's | same |
| `v5` | status/v5 | stop | | native's | same |
| `v6` | status/v6 | stop | | native's | same |
| `v7 terminal` | status/v7 | stop | | native's | (nil) |
| `v7 terminal missing escalation` | status/v7 | stop | | nil | `status escalation must match escalated authority` |
| `v7 recovery` | status/v7 | recover | escalated | native's | (nil) |

### Test: `TestNativeStatusSchemasValidateWholeForecastEnvelope` (2 subtests)

Read `../../contracts/review-integration/v2/fixtures/status-v5.fixture.json` once. Subtests `status-v4.schema.json`
and `status-v5.schema.json`, each: fresh lenient decode to `map[string]any`; set `schema` =
`lsh.review-integration.status/v4` (resp. `/v5`); for v4 only, set `receipt` = `{"status": "expected_missing"}`;
`compileWholeNativeStatusSchema(name).Validate(document)` succeeds; then set `unknown = true` and validation must fail
(the whole envelope forbids unknown properties).

### Test: `TestTransitionSelectorFlagsRejectMixedAliases` (5 subtests; from review_selector_transition)

Each row: `validateReviewTransitionSelectorFlagCounts(args, operation)` must return an error.

| subtest | operation | args |
|---|---|---|
| `validate base` | review.validate | `--base-ref=origin/release`, `-base-ref`, `origin/main` |
| `recover base` | review.recover | `-base-ref=HEAD^`, `--base-ref=HEAD` |
| `recover committed` | review.recover | `--committed-only`, `-committed-only=true` |
| `recover projection` | review.recover | `-projection=workspace`, `--projection`, `staged` |
| `recover workspace overlay` | review.recover | `--workspace-overlay`, `-workspace-overlay=true` |

---

## File 4: `review_next_transition_e2e_test.go` (3 tests from review_next_transition)

### Test: `TestCorrectionPlanStatusIsStableAcrossRestart`

Rule: the correction-plan STATUS is read-only and byte-stable across repeated runs.

1. `reviewEnabledHome`; repo; `candidate.go` (new) = `package candidate\n\nfunc value() int { return 1 }\n` (0644).
   `started = runNegotiatedReviewStart(repo, "correction-routing")`.
2. `legacy = ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity:
   started.RepositoryContext.TargetIdentity, SelectedLenses: started.SelectedLenses}`. Capture all lenses of
   `legacy`, finding on the **last** order `("candidate.go:3", "candidate value is wrong")`.
   `corroborateRefuterClaimsForTest(repo, lineage)`.
3. Store for the lineage; `before` = predecessor bytes (Fatal on read error).
4. Run STATUS `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage", lineage]` twice; both
   succeed; outputs are string-equal.
5. Strict decode the first: `NextTransition` non-nil, `Kind == collect`, `ReasonCode == "correction_plan_required"`,
   `Collect` non-nil with exactly one input whose `CaptureOperation == "review.capture-correction-plan"`.
6. Predecessor bytes (no read error) equal `before`.

### Test: `TestNegotiatedRestartStatusSuppliesFrozenContextForEveryMissingReviewer`

No HOME call in the test itself. `(repo, started, _, record) = newArtifactReview(t, true)`.
1. Run STATUS `["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage", started.LineageID]`;
   strict decode. `NextTransition` and `Collect` non-nil; inputs count == `len(record.State.SelectedLenses)`.
2. `want = RT.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)`;
   `digest = RT.ChangedPathManifestDigest(want.ChangedPathManifest)` (Fatal on errors).
3. For each input at index `order`: marshal it and decode to `map[string]json.RawMessage`. Keys `artifact_subject`,
   `base_tree`, `candidate_tree` are present and non-empty; key `changed_path_manifest` is absent. Decode
   `artifact_subject` into `RT.ArtifactSubject`: `LineageID == record.State.LineageID`, `AuthorityRevision ==
   record.State.CapturePhaseRevision`, `TargetIdentity == record.State.InitialSnapshot.Identity`, `Lens ==
   SelectedLenses[order]`, `SelectedOrder == order`, `BaseTree`/`CandidateTree` == `want`'s,
   `ChangedPathManifestSHA256 == digest`. The input's own `BaseTree`/`CandidateTree` == `want`'s.

### Test: `TestNegotiatedStatusForecastStaysStructural`

1. `reviewEnabledHome`; repo; plain `os.WriteFile(<repo>/tracked.txt, "forecast\n", 0644)` (unstaged).
2. `stderr := captureReviewProcessStderr(t)` (starts capturing).
3. `RunReviewStatus(["--cwd", repo, "--contract", V2, "--next-transition"], &stdout)` succeeds. Lenient decode (Fatal
   `stdout is not JSON`); `status.Validate()` nil.
4. `NextTransition` and `Forecast` non-nil, one forecast step; `Forecast.Horizon == partial`, step `Step == 1`,
   `Kind`/`ReasonCode` equal the transition's, non-blank `Description`.
5. `stderr()` must be `""` — checked with **`t.Errorf`** (the only non-fatal check): a successful negotiated STATUS
   writes zero bytes to stderr.

---

## File 5: `review_empty_candidate_rules_test.go` (9 pure tests from review_next_transition_empty_candidate)

Issues #2584 (an empty workspace candidate used to offer a START that preflight refuses), #4412 (derive an
unambiguous committed range instead), #3102 (zero-path base diff stops).

Local fixtures (names free; all listed in cli-r3 §4.4):
- **`emptyWorkspaceCandidateStatus() ReviewTargetStatusResult`**: `{Contract: V2, Applicability: unrelated, Action:
  start, Replayability: not_replayable, TargetIdentity: H(b), Projection: {Kind: current-changes, Projection:
  workspace, BaseTree: 40×"c", CurrentCandidateTree: 40×"c", Paths: nil}}` (base and candidate trees equal: zero
  paths).
- **`derivedCommittedRangeBaseCommit`** (untyped string const) = 40×"1" (commit-shaped, distinct from any tree).
- **`derivedCommittedRangeStatus() *ReviewTargetStatusResult`**: `base = 40×"c"`, `cand = 40×"d"`, `digest = H(e)`;
  `{Schema: ReviewIntegrationStatusSchema, Contract: V2, Operation: "review.status", Applicability: unrelated,
  Action: start, Replayability: not_replayable, TargetIdentity: RT.IdentityForComponents(base-diff, workspace, base,
  cand, digest), repositoryRoot: "/review-empty-candidate-repo", committedRangeBaseRef:
  derivedCommittedRangeBaseCommit, Projection: {Kind: base-diff, Projection: workspace, BaseTree: base,
  CurrentCandidateTree: cand, PathsDigest: digest, Paths: ["internal/cli/review_next_transition.go"]}}`.

`L` = input `reviewNextTransitionInput{StartLineage: "review-empty-candidate"}`. "Attach" = `result.NextTransition =
&ReviewNextTransition{}` then `*result.NextTransition = NT(result, nil, nil, nil, L)`.

### Test: `TestNegotiatedStatusDerivesCommittedRangeStartForEmptyWorkspaceCandidate`

`derived = derivedCommittedRangeStatus()`; `got = NT(*derived, nil, nil, nil, L)`: `Kind == execute`, `ReasonCode ==
"fresh_target_ready"`; `Execute` non-nil with `Operation == "review.start"`. Argument map (with op): `base-ref ==
derivedCommittedRangeBaseCommit` (the commit, never the tree); `committed-only == "true"`; `target ==
derived.TargetIdentity`. `Execute.Binding.TargetIdentity == derived.TargetIdentity`. `got.Validate()` nil.

### Test: `TestNegotiatedStatusCollectsBaseRefForAmbiguousCommittedRange`

`got = NT(emptyWorkspaceCandidateStatus(), nil, nil, nil, L)`: `Kind == collect`; `ReasonCode ==
"empty_candidate_base_ref_required"`; `Execute` nil; `Collect` with exactly one input: `Name == "base_ref"`,
`CaptureOperation == "external.select_base_ref"`, `Submission` nil; no argument of that input is named `base_ref`
or `base-ref` (the caller chooses the base).

### Test: `TestNegotiatedEmptyCandidateCollectionIsRepresentable`

Same `got`; `got.Validate()` nil.

### Test: `TestNegotiatedEmptyCandidateCollectionSatisfiesStatusTargetValidation`

`result = emptyWorkspaceCandidateStatus()`; attach; `result.validateNextTransitionTargets()` nil.

### Test: `TestNegotiatedDerivedCommittedRangeSatisfiesStatusTargetValidation`

`result = *derivedCommittedRangeStatus()`; attach; `NextTransition.Kind == execute`; `validateNextTransitionTargets()`
nil.

### Test: `TestNegotiatedEmptyCandidateCollectionRejectsMalformedStatusTarget` (6 subtests)

Each: `result = emptyWorkspaceCandidateStatus()`; attach; apply the mutation to `result.NextTransition`;
`validateNextTransitionTargets()` must fail.

| subtest | mutation |
|---|---|
| `missing collection` | `Collect = nil` |
| `wrong input name` | `Collect.Inputs[0].Name = "lineage_selection"` |
| `wrong target arguments` | `Collect.Inputs[0].Arguments[0].Value = H(a)` |
| `missing target arguments` | `Collect.Inputs[0].Arguments = nil` |
| `multiple inputs` | append a copy of `Inputs[0]` |
| `unexpected submission descriptor` | `Collect.Inputs[0].Submission = &ReviewTransitionSubmission{}` |

### Test: `TestNegotiatedDerivedCommittedRangeRejectsMalformedStatusTarget` (5 subtests)

Local closure `setArgument(transition, name, value)`: sets `Value` of the first execute argument named `name` (token
untouched); Fatal `derived execute has no "<name>" argument to mutate` when none. Each subtest: `result =
*derivedCommittedRangeStatus()`; attach; mutate `&result`; `validateNextTransitionTargets()` must fail.

| subtest | mutation |
|---|---|
| `execute paired with the empty workspace projection` | `result.Projection = emptyWorkspaceCandidateStatus().Projection` |
| `wrong base-ref` | `base-ref` = 40×"2" |
| `wrong target` | `target` = H(a) |
| `dropped committed-only` | `committed-only` = `false` |
| `wrong operation` | `Execute.Operation = "review.validate"` |

### Test: `TestNegotiatedStatusKeepsStartForNonEmptyWorkspaceCandidate`

`status = emptyWorkspaceCandidateStatus()` with `Projection.Paths = ["internal/cli/review_next_transition.go"]` and
`CurrentCandidateTree = 40×"d"`; `got = NT(status, nil, nil, nil, L)`: `Kind == execute`, `ReasonCode ==
"fresh_target_ready"`, `Execute.Operation == "review.start"`.

### Test: `TestNegotiatedStatusStopsZeroPathBaseDiffCandidate`

`status = emptyWorkspaceCandidateStatus()` with `Projection.Kind = base-diff`, `Action = stop`, `Replayability =
manual_action_required`. `got = NT(status, nil, nil, nil, {StartLineage: "review-empty-base-diff"})`: `Kind == stop`,
`ReasonCode == "empty_base_diff_bootstrap_required"`, `Execute` and `Collect` nil. Then `status.NextTransition =
&got`; `validateNextTransitionTargets()` nil.

## File 6: `review_empty_candidate_e2e_test.go` (3 e2e tests from review_next_transition_empty_candidate)

Local fixtures (names free; listed in cli-r3 §4.4):
- **`committedRangeReviewRepo(t) string`**: `initReviewCLIRepo`; bare origin (Conventions; `main` = the `base`
  commit); `writeReviewStartCandidate(tracked.txt, "base\ncommitted\n", 0644)` (known); `git add tracked.txt`;
  `commit -qm "committed candidate"`. HEAD is one commit above `origin/main`; the workspace is clean.
- **`crissCrossReviewRepo(t) string`**: `initReviewCLIRepo`; `base = trim(rev-parse HEAD)`; `checkout -q -b x`;
  `x.txt` = `x\n` (new), `add x.txt`, `commit -qm x`; `xCommit = trim(rev-parse HEAD)`; `checkout -q -b y <base>`;
  `y.txt` = `y\n` (new), add, `commit -qm y`; `yCommit`; `checkout -q x`; `merge -q --no-ff -m "merge y into x"
  <yCommit>`; `checkout -q y`; `merge -q --no-ff -m "merge x into y" <xCommit>`; origin `t.TempDir()` with `init
  --bare -q`; `remote add origin`; `push -q origin y:refs/heads/main`; `fetch -q origin`; `symbolic-ref
  refs/remotes/origin/HEAD refs/remotes/origin/main`; `checkout -q x`. Fatal unless `strings.Fields(merge-base --all
  HEAD refs/remotes/origin/main)` has exactly 2 entries.

"Agent STATUS `extra`" = Run STATUS `["status", "--cwd", repo, "--contract", V2, "--agent", "claude-code",
"--next-transition"] + extra`, must succeed; strict decode.

### Test: `TestNegotiatedStatusExplicitBaseRefPreservesCommitForStart` (2 subtests)

Rule (issue #4924): an explicit 40-hex commit id is echoed verbatim in START; an explicit symbolic ref falls back to
the frozen base tree.

`reviewEnabledHome`; `repo = committedRangeReviewRepo`; `baseCommit = trim(rev-parse refs/remotes/origin/main)`;
`baseTree = trim(rev-parse <baseCommit>^{tree})`; Fatal `fixture commit and tree must differ` when equal. Each
subtest: agent STATUS `["--base-ref", baseRef, "--committed-only"]`; `Projection.BaseTree == baseTree`;
`NextTransition`, `Execute` non-nil, `Operation == "review.start"`; argument map (with op): `base-ref == want` and
`committed-only == "true"`.

| subtest | baseRef | want |
|---|---|---|
| `explicit commit id is echoed verbatim` | baseCommit | baseCommit |
| `explicit symbolic ref keeps the frozen base tree` | `origin/main` | baseTree |

### Test: `TestNegotiatedStatusDerivedCommittedRangePayloadValidatesAgainstPublishedSchema`

`reviewEnabledHome`; `repo = committedRangeReviewRepo`; `expectedBase = trim(merge-base HEAD
refs/remotes/origin/main)`. Agent STATUS with no extra selectors:
1. `Projection.Kind == base-diff` and `Projection.Paths` non-empty (the envelope is the effective committed range).
2. `NextTransition.Kind == execute`, `ReasonCode == "fresh_target_ready"`, `Execute` non-nil.
3. Argument map (with op): `target == status.TargetIdentity` and `Execute.Binding.TargetIdentity ==
   status.TargetIdentity`; `base-ref == expectedBase`; `committed-only == "true"`; `base-ref !=
   Projection.BaseTree`.
4. The raw output validates against whole `status-v9.schema.json` (`validatePublishedReviewSchema`).

### Test: `TestNegotiatedStatusAmbiguousCommittedRangeFallsBackToCollect` (4 subtests)

Each subtest: `reviewEnabledHome` (inside the subtest); `repo = arrange(t)`; agent STATUS (no extra):
`NextTransition` non-nil, `Kind == collect`, `ReasonCode == "empty_candidate_base_ref_required"`; `Execute` nil; the
raw output validates against whole `status-v9.schema.json`.

| subtest | arrange |
|---|---|
| `no origin/HEAD` | `initReviewCLIRepo` only |
| `empty committed range` | `initReviewCLIRepo` + bare origin (HEAD == origin/main) |
| `origin/HEAD names a missing branch` | `initReviewCLIRepo`; `remote add origin <t.TempDir()>` (not a repository, no fetch); `symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/does-not-exist` |
| `criss-cross merge bases` | `crissCrossReviewRepo` |

---

## File 7: `review_recover_transition_e2e_test.go` (11 e2e tests from review_selector_transition)

Local helpers (names free):
- **reject mutation** `(t, status, mutate func([]ReviewTransitionArgument) []ReviewTransitionArgument)`: copy the
  status, its `NextTransition` and `Execute`; `Arguments = mutate(<fresh copy of the arguments>)`; the copy's
  `Validate()` must fail (Fatal `status accepted invalid transition arguments`). The original stays untouched.
- **remove argument** `(arguments, name)`: filter out every entry named `name`, keeping order (in place).
- **recovery authorization from status** `(t, status, successor, actor, reason) string`: `a = arguments of status`;
  `b = Execute.Binding`. Fatal `recovery provider binding` unless `status.Action == recover`, `Authority` non-nil,
  `b.LineageID == Authority.LineageID`, `b.Revision == Authority.Revision`, `b.TargetIdentity ==
  status.TargetIdentity`, and `a["disposition"] == string(status.ActionDisposition)`. Return the 7 lines
  `lsh.review-recovery-authorization/v1`, `predecessor_lineage=<b.LineageID>`, `predecessor_revision=<b.Revision>`,
  `target_identity=<b.TargetIdentity>`, `successor_lineage=<successor>`, `actor=<actor>`, `reason=<reason>` joined
  by `\n`.
- **requested correction snapshot** `(t, repo, state RT.CompactState) RT.Snapshot`: `RT.SnapshotBuilder{Repo:
  repo}.Build(ctx, RT.Target{Kind: fix-diff, Projection: state.InitialSnapshot.Projection, BaseRef:
  state.CurrentSnapshot.CandidateTree, IntendedUntracked: state.InitialSnapshot.IntendedUntracked, LedgerIDs:
  state.FixFindingIDs})`; Fatal on error.
- "Recovery flags `(s, reason, actor, auth)`" = `"--recovery-successor-lineage", s, "--recovery-reason", reason,
  "--recovery-actor", actor, "--recovery-authorization", auth`.
- "Auth6(lineage, revision, target, actor, reason)" = the 6-line text `lsh.review-recovery-authorization/v1\n
  predecessor_lineage=<lineage>\npredecessor_revision=<revision>\ntarget_identity=<target>\nactor=<actor>\n
  reason=<reason>` (no successor line); "Auth7" adds `successor_lineage=<s>` after `target_identity`.

### Test: `TestStatusRecoverTransitionExecutesExactBaseDiffSelectors`

1. `reviewEnabledHome`; repo; `base = trim(rev-parse HEAD)` (a commit id). `candidate.go` (new) = `package
   candidate\n\nfunc value() int { return 1 }\n`; `git add candidate.go`; `commit -qm "add candidate"`.
2. Legacy start `["--cwd", repo, "--lineage", "selector-recover", "--base-ref", base, "--committed-only"]`. Capture
   all lenses, finding on order 0 `("candidate.go:3", "candidate requires a helper")`;
   `corroborateRefuterClaimsForTest`. Store; `predecessor = Load()`.
3. `helper.go` (new) = `package candidate\n`; add; `commit -qm "expand candidate scope"`.
4. `probe` = status (`--lineage <L> --base-ref <base>`). `reason = "approved scope expansion"`, `actor =
   "maintainer"`; `auth` = recovery authorization from status (`probe`, `selector-recovered`, actor, reason).
5. `status` = status (`--lineage <L> --base-ref "  <base>  "` (two spaces each side), recovery flags
   (`selector-recovered`, reason, actor, auth)). Assert `TargetIdentity == probe.TargetIdentity`,
   `NextTransition.Kind == execute`, `Execute.Operation == "review.recover"`, `Binding.TargetIdentity ==
   probe.TargetIdentity`. Arguments: `base-ref == base` (trimmed), `committed-only == "true"`, `projection` absent.
6. Reject mutation, for each (in order): set `committed-only` = `false`; set `base-ref` = `HEAD`; set `base-ref` =
   `" " + base`; append `{base-ref, base}` (no token); remove `committed-only`; set `predecessor-lineage` =
   `wrong-lineage`; append `{projection, staged}`; remove `reason`. ("set" = `setSelectorTransitionArgument`.)
7. `before` = predecessor bytes; `storesBefore` = store count. Successor substitution: copy of `status` whose
   arguments have `successor-lineage` set to `selector-substituted`; `runSelectorTransition(repo, copy)` must fail.
   Store count and predecessor bytes unchanged.
8. Mixed aliases: `selectorTransitionCommandArguments(repo, status)` (Fatal on error) + `-base-ref=HEAD`;
   `RunReview` must fail with an error containing `repeats --base-ref`. Store count and bytes unchanged.
9. `native` = status (`--lineage <L> --base-ref <base> --recovery-successor-lineage selector-recovered`): exactly 6
   execute arguments (the authorization tuple is omitted). `executeSelectorTransition(repo, native)`; strict decode
   into `ReviewRecoverResult`: `LineageID == "selector-recovered"`, `TargetIdentity == status.TargetIdentity`.
10. Predecessor bytes unchanged and `predecessor.Revision == probe.Authority.Revision`.

### Test: `TestStatusRecoverTransitionExecutesAccountingOnlyRecoveryWithoutSelectors` (12 subtests)

Rule: an accounting-only escalation (a legacy correction that overflowed its budget on the same target) recovers
through negotiated STATUS without any target selector, keeping frozen policy and lenses and refreshing risk; bad
overrides are refused read-only with a runnable continuation.

Scenario type (name `accountingRecoveryScenario`, free): `name, focus string`; booleans `customPolicy, implicit,
compatible, conflictFocus, conflictPolicy, changedTarget, hashOnly, emptyFocus, wrongAuthorization,
emptyAuthorization`. Each subtest runs the shape below (local function, name free).

| subtest | focus | flags |
|---|---|---|
| `default` | | |
| `nondefault-focus` | resilience | |
| `custom-policy` | | customPolicy |
| `implicit-frozen-shape` | resilience | customPolicy, implicit |
| `compatible-overrides` | resilience | customPolicy, compatible |
| `incompatible-focus` | resilience | conflictFocus |
| `incompatible-policy` | | customPolicy, conflictPolicy |
| `changed-target` | resilience | customPolicy, changedTarget |
| `nullable-policy` | resilience | hashOnly |
| `empty-focus` | resilience | emptyFocus |
| `wrong-authorization` | resilience | customPolicy, wrongAuthorization |
| `empty-authorization` | resilience | customPolicy, emptyAuthorization |

Shape (`L` = `selector-accounting-only`):
1. `reviewEnabledHome`; repo; `candidate.go` (new) = `package candidate\n\nfunc value() int { return 1 }\n\n//
   historical candidate\n`. Start args `["--cwd", repo, "--lineage", L]` + `["--focus", focus]` when focus is set.
   `policyPath = t.TempDir() + "/policy.txt"` (always computed); with customPolicy write it = `private fixture policy
   bytes\n` (0600) and append `["--policy", policyPath]`. Legacy start.
2. Capture all lenses, finding on order 0 `("candidate.go:3", "candidate requires a larger correction")` (no
   corroborate call). Store; `predecessor = Load()`.
3. `captureCorrectionPlanFromCurrentStatus(repo, L, predecessor.State.CorrectionBudget)`; reload.
4. Rewrite `candidate.go` (known) = `package candidate\n\nfunc value() int { return 2 }\n\n// historical
   candidate\n// corrected candidate\n`. `correction` = requested correction snapshot(repo, predecessor.State).
   `lines = SnapshotBuilder.ChangedLines(ctx, correction)`: Fatal unless no error and `0 < lines <=
   CorrectionBudget`.
5. `request = RT.BuildTargetedValidationRequestFromSnapshot(ctx, repo, predecessor.State,
   predecessor.State.CapturePhaseRevision, correction)`; `store.CaptureAdmittedTargetedValidatorResult(ctx,
   RT.CompactAdmittedTargetedValidatorResultRequest{ExpectedRequest: request, Payload: {"outcome":"passed"}})`; Fatal
   on errors; reload.
6. Seed the historical over-budget state directly (current completion refuses it): remember `policyHash` and
   `policyContent` (pointer) from the state. `actual = CorrectionBudget + 1`; `fixHash =
   RT.FixDeltaHashForSnapshot(correction)`; `original = RT.ValidationCheck{EvidenceHash: facadePayloadHash("historical
   acceptance"), FixDeltaHash: fixHash, Passed: true}`; `regression` = same with `historical regression`. Set:
   `CorrectionAttempts = [{Snapshot: correction, ProposedLines: *ProposedCorrectionLines, ActualLines: actual,
   FixDeltaHash: fixHash, OriginalCriteria: original, CorrectionRegression: regression,
   TargetedValidationRequestHash: request.RequestHash, CorrectionTargetIdentity: correction.Identity}]`;
   `CumulativeCorrectionLines = actual`; `CurrentSnapshot = correction`; `FixDeltaHash = fixHash`;
   `ActualCorrectionLines = &actual`; `OriginalCriteria = &original`; `CorrectionRegression = &regression`; `State =
   escalated`. `State.Validate()` nil. Fatal `historical/legacy fixture changed frozen policy content` when
   `policyHash != ""` and (the hash changed, or `policyContent != nil` and the state's content is nil or differs).
   With hashOnly: `FrozenPolicyContent = nil`.
7. `revision = RT.CompactRevisionForState(state)`; write `json.MarshalIndent(RT.CompactRecord{Schema:
   "lsh.review-state-record/v2", Revision: revision, State: state}, "", "  ") + "\n"` to `StatePath()` (0644).
   Reload: no error, `State == escalated`. `RT.AssessTargetStatus(ctx, repo, RT.TargetStatusRequest{Target:
   {Kind: current-changes, IntendedUntracked: []string{}}, LineageID: L})` returns no error.
8. With changedTarget: rewrite `candidate.go` = `package candidate\n\nfunc value() int { return 3 }\n`.
   `before` = predecessor bytes (Fatal on read error).
9. **hashOnly** (then return): Run STATUS `["status", "--cwd", repo, "--contract", V2, "--next-transition",
   "--lineage", L]`; strict decode the output into `ReviewIntegrationFailure`; Fatal unless the call failed and
   `Cause` contains `no frozen policy content`. `RunReviewRecover(["--cwd", repo, "--predecessor-lineage", L,
   "--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", "hash-only-successor",
   "--disposition", "escalated"], io.Discard)` must fail with `no frozen policy content`. Predecessor bytes unchanged
   and store count == 1.
10. `probe` = status (`--lineage <L>`): `NextTransition`, `Execute` non-nil; `Action == recover`,
    `ActionDisposition == escalated`. Constants: `S = "selector-accounting-successor"`, `actor = "maintainer"`,
    `reason = "recover accounting-only escalation"`.
11. **changedTarget** (then return): `RunReviewRecover(["--cwd", repo, "--predecessor-lineage", L,
    "--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", S, "--disposition",
    "escalated"], io.Discard)` succeeds. Load `S`: no error; `State.Recovery.Evidence == nil`; `PolicyHash !=`
    predecessor's; `SelectedLenses` **not** deep-equal predecessor's; predecessor bytes unchanged (a changed target
    does not inherit the frozen shape).
12. `status` = status (`--lineage <L>`, recovery flags (S, reason, actor, Auth6(L, probe.Authority.Revision,
    probe.TargetIdentity, actor, reason))). Arguments contain none of `base-ref`, `committed-only`, `projection`,
    `workspace-overlay`; `Execute.SelectorArguments == nil`. `recoverArgs =
    selectorTransitionCommandArguments(repo, status)` (Fatal on error).
13. implicit: `status` = status (`--lineage <L> --recovery-successor-lineage S`); recompute `recoverArgs`; Fatal
    unless no error and exactly 4 execute arguments.
14. compatible: append `--focus <focus> --policy <policyPath>`.
15. conflictFocus: append `--focus reliability`; `conflictFlag = "--focus"`. conflictPolicy: append `--policy ""`;
    `conflictFlag = "--policy"`. emptyFocus: `t.Chdir(repo)`; remove the first element starting with `--cwd=`;
    append `--focus ""`; `conflictFlag = "--focus"`.
16. For conflictFocus, conflictPolicy or emptyFocus: Run STATUS `["status", "--cwd", repo, "--contract", V2,
    "--projection", "workspace"]` (succeeds); strict decode; `inventory = EligibleUntrackedInventory`, Fatal `v2
    STATUS must provide the explicit-selection inventory` when empty. Append `--projection workspace
    --untracked-scope exclude --expected-untracked-inventory <inventory>`.
17. wrongAuthorization / emptyAuthorization: from a copy of `status`'s execute arguments, set
    `maintainer-authorization` to `""` (and then to `wrong` for wrongAuthorization). `recoverArgs = ["recover",
    "--cwd", repo]` + for each argument `"--" + Name`, `Value` (two separate words). `conflictFlag =
    "--maintainer-authorization"`, or `maintainer authorization` for emptyAuthorization.
18. `err = RunReview(recoverArgs, &output)`. Predecessor bytes unchanged (Fatal `RECOVER changed predecessor
    authority`).
19. With `conflictFlag` set: `err` non-nil, contains `conflictFlag`, and does **not** contain `private fixture policy
    bytes`. Store count (no error) == 1. For the authorization rows, stop here (return). For conflictFocus,
    conflictPolicy, emptyFocus: the continuation is the text after `re-run: ` in the error; fallback: the text after
    ``rerun ` `` with a trailing backtick trimmed; Fatal `conflict refusal names no continuation` when neither.
    `words = reviewShellWords(command)`: at least 3, `words[0] == "lsh"`, `words[1] == "review"`. `recoverArgs =
    words[2:]`; `RunReview` into the reset buffer succeeds. `recoverArgs` must deep-equal `["recover",
    "--predecessor-lineage", L, "--expected-predecessor-revision", predecessor.Revision, "--successor-lineage", S,
    "--disposition", "escalated"]` + (`"--cwd", repo` unless emptyFocus) + `"--expected-untracked-inventory=" +
    inventory, "--projection=workspace", "--untracked-scope=exclude"` (bindings and selectors kept, overrides
    dropped). Predecessor bytes unchanged.
    Without `conflictFlag`: `err` must be nil.
20. Strict decode `output` into `ReviewRecoverResult`: `LineageID == S`, `State == validating`,
    `Recovery.Evidence` non-nil.
21. Load `S` (Fatal on errors). `assessment = SnapshotBuilder.AssessSnapshotRisk(ctx,
    successor.State.InitialSnapshot)`: no error; `RiskLevel == assessment.Level`; `OriginalChangedLines ==
    assessment.ChangedLines`; and `OriginalChangedLines !=` predecessor's (fresh risk and lines).
22. `PolicyHash ==` predecessor's; `FrozenPolicyContent` and `SelectedLenses` deep-equal predecessor's.
23. `len(AdmittedRoleResults) ==` predecessor's. For each index `i` of `recovered.Recovery.Evidence.
    AdmittedRoleReferences`: `successor.AdmittedRoleResults[i]` matches the reference on `Role`, `Lens`,
    `SelectedOrder`, `TargetIdentity`, `CapturePhaseRevision`, `RequestHash`, `ArtifactDigest`.
24. Replay: `beforeReplay` = successor state bytes; `RunReview(recoverArgs)` again succeeds; strict decode;
    `StoreRevision` equal to the first result's, and successor bytes unchanged.

Paths per subtest: `default`, `nondefault-focus`, `custom-policy`, `implicit-frozen-shape`, `compatible-overrides`
succeed at step 18; `incompatible-*` and `empty-focus` refuse then run the printed continuation; `changed-target` ends
at 11; `nullable-policy` at 9; the two authorization rows at 19. (The original also sets `conflictFlag = "no frozen
policy content"` for hashOnly after step 17; that line is unreachable.)

### Test: `TestStatusStopsFreshStagedWorkspaceOverlay`

`reviewEnabledHome`; repo; `base = trim(rev-parse HEAD)`; `docs/fresh.md` (new) = `# Fresh\n`; `git add
docs/fresh.md`. `status` = status (`--action-eligibility --base-ref <base> --projection staged --workspace-overlay`):
`Applicability == unrelated`, `Action == stop`, `Replayability == manual_action_required`, `NextTransition.Kind ==
stop`, `ReasonCode == "staged_workspace_overlay_recovery_unavailable"`, `Eligibility` non-nil and
`Eligibility.AllowedActions[0].Action == "stop"`.

### Test: `TestStatusRecoverTransitionExecutesCorrectionRequiredStagedScopeExpansion`

1. `reviewEnabledHome`; repo; `base` = HEAD commit. `candidate.go` (new) = `package candidate\n\nfunc value() int
   {\n\treturn 1\n}\n`; add; `commit -qm "add reviewed candidate"`.
2. `P = "correction-staged-root"`. Legacy start `["--cwd", repo, "--lineage", P, "--base-ref", base,
   "--committed-only"]`; Fatal `base-diff fixture selected no reviewer lenses` when zero lenses. Capture all lenses,
   finding on order 0 `("candidate.go:4", "candidate returns the wrong value")`.
   `captureCorrectionPlanFromCurrentStatus(repo, P, 3)`.
3. Store; `predecessor = Load()`; `stateBefore` = predecessor bytes.
4. `candidate.go` (known) = `…{\n\treturn 2\n}\n` (same text with 2); `migration.sql` (new) = `CREATE TABLE
   recovered (id INTEGER);\n`; `git add candidate.go migration.sql`; `tracked.txt` (known, unstaged) = `unstaged
   divergence\n`; `writeUndeclaredWorkspaceFile(scratch.txt, "untracked noise\n", 0644)`. `wantTree = trim(git
   write-tree)`.
5. `sel = ["--lineage", P, "--base-ref", base, "--projection", "staged", "--workspace-overlay"]`. `probe` = status
   (sel): `Action == recover`, `ActionDisposition == scope_changed`, `NextTransition`, `Execute` non-nil.
6. `S = "correction-staged-successor"`, actor `maintainer`, reason `authorize staged correction scope expansion`;
   `auth` = recovery authorization from status (probe, S, actor, reason). `status` = status (sel + recovery flags):
   same four transition assertions as step 5 of the base-diff test. Arguments: `base-ref == base`, `projection ==
   "staged"`, `workspace-overlay == "true"`, `committed-only` absent.
7. `native` = status (sel + `--recovery-successor-lineage S`): exactly 7 execute arguments (4 core + 3 selectors).
   Execute; strict decode `ReviewRecoverResult`: `TargetIdentity == status.TargetIdentity`.
8. Load `S` (store error ignored, Load Fatal). State: `State == reviewing`; `InitialSnapshot.Kind ==
   base-workspace-overlay`; `InitialSnapshot.Projection == staged`; `InitialSnapshot.CandidateTree == wantTree`;
   `GenesisPaths` deep-equals `["candidate.go", "migration.sql"]`.
9. `CorrectionBudget ==` predecessor's; `CorrectionAttemptConsumed()` true; `len(CorrectionAttempts) == 0`;
   `CumulativeCorrectionLines == 0`; `Recovery` non-nil with `ConsumedCorrectionAttempts == 1` and
   `ConsumedCorrectionLines == 3`.
10. `len(AdmittedRoleResults) == 0`, `EvidenceHash == ""`, `ProposedCorrectionLines == nil`, `ActualCorrectionLines
    == nil` (no review or verification evidence inherited).
11. Predecessor bytes equal `stateBefore` and `git write-tree` still equals `wantTree` (index untouched).

### Test: `TestCurrentChangesRecoverSelectorPresenceSurvivesJSONRoundTrip`

1. `reviewEnabledHome`; repo; `candidate.go` (new) = `package candidate\n\nfunc value() int { return 1 }\n`. Legacy
   start `["--cwd", repo, "--lineage", "selector-current"]`. Capture all lenses, finding on order 0
   `("candidate.go:3", "candidate requires a helper")`; corroborate. Store; `record = Load()`.
2. `helper.go` (new, staged, not committed) = `package candidate\n`.
3. `probe` = status (`--lineage <record.State.LineageID>`): `Authority` non-nil; `Action == recover`.
4. `reason = "approved current scope"`, `actor = "maintainer"`, `S = "selector-current-successor"`. `status` = status
   (`--lineage <L>`, recovery flags (S, reason, actor, Auth7(L, probe.Authority.Revision, probe.TargetIdentity, S,
   actor, reason))). `Execute.Operation == "review.recover"`; `SelectorArguments` non-nil with length 0.
5. `payload = json.Marshal(status)` contains the bytes `"selector_arguments":[]`. Lenient-unmarshal into `decoded`:
   `SelectorArguments` non-nil, length 0; `decoded.Validate()` nil.
6. `before` = predecessor bytes; `executeSelectorTransition(repo, decoded)`; strict decode `ReviewRecoverResult`:
   `LineageID == S`, `TargetIdentity == decoded.TargetIdentity`. Predecessor bytes unchanged.

### Test: `TestStatusExecutesInvalidatedSameTargetCurrentChangesRecovery`

1. `reviewEnabledHome`; repo; `candidate.go` (new, return 1). `RunReviewFacadeStart(["--cwd", repo, "--lineage",
   "selector-current-invalidated"], &out)` succeeds; strict decode `ReviewFacadeStartResult`. Store; `record`.
2. `RunReviewInvalidate(["--cwd", repo, "--lineage", L, "--expected-revision", record.Revision, "--reason", "replace
   invalidated current-changes review"])` succeeds; reload. `before` = predecessor bytes; `storesBefore`.
3. `status` = status (`--lineage <L>`): `Action == recover`, `ActionDisposition == invalidated`, `TargetIdentity ==
   reviewAuthorityTargetIdentity(status)`; `NextTransition.Kind == execute`, `Operation == "review.recover"`.
4. Arguments: exactly 4 entries; `actor`, `reason`, `maintainer-authorization` absent (self-derived recovery).
5. `repeated` = status (`--lineage <L>`): `NextTransition` deep-equals `status.NextTransition`.
6. Bytes unchanged; store count unchanged.
7. Execute `status`; strict decode: `LineageID == arguments["successor-lineage"]`, `TargetIdentity ==
   status.TargetIdentity`; predecessor bytes unchanged.

### Test: `TestStatusStopsUnrepresentableRecoveryWithoutMutation`

1. `reviewEnabledHome`; repo; `base` = HEAD commit; `candidate.go` (new, return 1). Legacy start `["--cwd", repo,
   "--lineage", "selector-unrepresentable"]` (current-changes). Capture all lenses, finding on order 0
   `("candidate.go:3", "candidate requires a helper")`; corroborate. Store; `record`.
2. `helper.go` (new) = `package candidate\n`; `git add candidate.go helper.go`; `commit -qm "commit candidate"`.
3. `before`, `storesBefore`. `status` = status (`--lineage <L> --base-ref <base>`): `Action == recover`;
   `NextTransition.Kind == collect`, `ReasonCode == "recovery_target_unrepresentable"`, exactly one collect input
   named `recovery_target_selector`.
4. Bytes and store count unchanged.

### Test: `TestStatusStopsUnchangedBaseDiffRecoveryWithoutSuccessor`

1. `reviewEnabledHome`; repo; `base` = HEAD commit; `candidate.go` (new) = `package candidate\n`; add; `commit -qm
   "add candidate"`. `runLegacyFacadeStartForTest(["--cwd", repo, "--lineage", "selector-unchanged", "--base-ref",
   base, "--committed-only"], io.Discard)` succeeds. Store; `record`. `RunReviewInvalidate(["--cwd", repo,
   "--lineage", L, "--expected-revision", record.Revision, "--reason", "invalidate unchanged target"])` succeeds;
   reload (error ignored); `before`.
2. `probe` = status (`--lineage <L> --base-ref <base>`). `status` = status (`--lineage <L> --base-ref <base>`,
   recovery flags (`selector-unchanged-successor`, `unchanged recovery`, `maintainer`, Auth6(L, record.Revision,
   probe.TargetIdentity, `maintainer`, `unchanged recovery`))).
3. `NextTransition.Kind == stop`, `ReasonCode == "recovery_scope_unchanged"`.
4. Bytes unchanged; store count == 1.

### Test: `TestNativeRecoveryIgnoresUnrelatedAuthorityDamage` (1 subtest)

`reviewEnabledHome` before the subtest. Subtest `malformed-compact-record` (row: version `v2`, file
`review-state.json`):
1. `(repo, predecessor) = invalidatedRecoverySelfDerivationPredecessor(t, "healthy-recovery")`. Store (via
   `t.Context()`); `before` (Fatal on read error).
2. `foreignDir = <Dir(Dir(store.Dir))>/v2/unrelated-damaged` (mkdir 0755); write `review-state.json` = `not-json\n`
   (0600). `foreign = CompactAuthoritativeStore(t.Context(), repo, "unrelated-damaged")`; `foreign.LoadContext`
   must fail and the failure must **not** be operational (`!RT.IsCompactAuthorityOperationalFailure`).
3. `status` = status (`--lineage <predecessor.State.LineageID>`): `Action == recover`, `Execute` non-nil, exactly 4
   arguments.
4. Execute it; strict decode `ReviewRecoverResult`. Predecessor bytes unchanged, foreign file still `not-json\n`,
   `TargetIdentity == status.TargetIdentity` (read errors Fatal).
5. Run STATUS `["status", "--cwd", repo, "--contract", V2, "--next-transition", "--lineage", L]` must fail; strict
   decode `ReviewIntegrationFailure`; `Cause` contains `predecessor already has successor <recovered.LineageID>`.

### Test: `TestNativeRecoveryPropagatesOperationalAuthorityFailure`

1. `reviewEnabledHome`; `(repo, predecessor) = invalidatedRecoverySelfDerivationPredecessor(t,
   "healthy-operational-probe")`; `status` = status (`--lineage <L>`).
2. `store = CompactAuthoritativeStore(t.Context(), repo, "unobservable-foreign")`; `os.MkdirAll(store.StatePath(),
   0755)` (a directory where the record file belongs makes reads fail reliably). `store.LoadContext` must fail with
   an operational failure.
3. `reviewStatusRecoverySuccessor(t.Context(), repo, status.NextTransition.Execute.Binding, "")` returns `""` and a
   non-nil operational failure.

### Test: `TestNativeRecoveryStatusRefusalsAreReadOnlyAndDiagnosticRuns`

1. `reviewEnabledHome`; `(repo, predecessor) = invalidatedRecoverySelfDerivationPredecessor(t,
   "native-recovery-refusals")`; `t.Chdir(repo)`; store; `before`.
2. **Assert refusal** `(extra...)`: `RunReview(["status", "--contract", V2, "--next-transition", "--lineage", L] +
   extra)` (no `--cwd`) must fail; strict decode `ReviewIntegrationFailure`; `failure.Validate()` nil, `Code ==
   "invalid_request"`, `Phase == "preflight"`; the text after `re-run: ` in `Cause` is exactly `lsh review
   inspect-authority`; `RunReview(reviewShellWords(command)[2:], io.Discard)` (= `["inspect-authority"]`) succeeds;
   predecessor bytes unchanged.
3. Refusals, in order: `--recovery-authorization=`; `--recovery-authorization=wrong`; `--recovery-actor=maintainer`;
   `--recovery-reason=only-reason`; `--recovery-actor=`; `--recovery-successor-lineage=<L>` (each a single extra
   argument).
4. `status` = status (`--lineage <L>`); `derived = arguments of status["successor-lineage"]`.
   `runLegacyFacadeStartForTest(["--cwd", repo, "--lineage", derived], io.Discard)` succeeds (an unrelated authority
   now occupies the derived name; no suffix search may happen).
5. Assert refusal with no extra; then with `--recovery-successor-lineage=<derived>`.
6. `available` = status (`--lineage <L>`, `--recovery-successor-lineage=explicit-available`); execute it.
7. Assert refusal with `--recovery-successor-lineage=another-name` (the predecessor already has a successor).
8. `RT.DiscoverCompactStores`: no error and exactly 3 stores (predecessor, derived-name start, explicit-available).

---

## File 8: `review_passive_delta_e2e_test.go` (2 tests from review_next_transition_terminal)

Issue #4739: after an acknowledged committed range, a later commit that only adds passive content stops without
authority, but a live review on it is never hidden.

"Stop hook `(session)`" = `runReviewStopHook(["--agent", "claude-code"], strings.NewReader(
reviewStopHookTestPayload(t, session, repo, false, nil)), &out, &diag)` with `out` reset first.

### Test: `TestNextTransitionDerivedRangeAcknowledgementStaysTerminal`

1. `reviewEnabledHome`; repo; fake origin; `writeZeroLensDocumentationCandidate(repo)`; `git add
   docs/ordinary-guide.md`; `commit -qm "documentation candidate"`.
2. `offered = derivedRangeTerminalStatus(repo)`: `NextTransition`, `Execute` non-nil (a committed-range START).
3. `RunReview(["start"] + every offered execute argument's Token)` succeeds.
4. `pending = derivedRangeTerminalStatus`: `TargetIdentity == offered.TargetIdentity`; `NextTransition.ReasonCode
   == "approved_acknowledgement_required"`.
5. `RunReview(["acknowledge-approved"] + every pending execute argument's Token)` succeeds.
6. Stop hook (`derived-range-session`): no error and empty stdout (a fresh session has no reminder history).
7. `after = derivedRangeTerminalStatus`: `TargetIdentity == offered.TargetIdentity`, `NextTransition.ReasonCode ==
   "target_already_acknowledged"`, `Authority == nil`. `RT.CompactTargetConsumed(ctx, repo, offered.TargetIdentity)`
   is `(true, nil)`.
8. Passive follow-up: `writeReviewStartCandidate(docs/ordinary-guide.md, "new committed range\n", 0644)` (known);
   add; `commit -qm "passive follow-up"`. `passive = derivedRangeTerminalStatus`: `TargetIdentity !=
   offered.TargetIdentity`; `NextTransition` non-nil with `Execute == nil` and `ReasonCode ==
   "acknowledged_predecessor_passive_delta"`; `Authority == nil`.
9. Stop hook (`derived-range-passive-session`): no error, empty stdout. `CompactTargetConsumed(passive.TargetIdentity)`
   is `(false, nil)`.
10. `base = trim(rev-parse refs/remotes/origin/main)`. `derivedRangeAssess(repo, base)`: `ReviewDue == false`,
    `ReviewDueReason == "already_reviewed"`, `Candidate.Consumed == false`.
11. Code follow-up: `cmd/app/main.go` (new) = `package main\n\nfunc main() {}\n`; add; `commit -qm "code
    follow-up"`. `changed = derivedRangeTerminalStatus`: `TargetIdentity != passive.TargetIdentity`; `Execute`
    non-nil with `Operation == "review.start"`. `derivedRangeAssess(repo, base).ReviewDueReason !=
    "already_reviewed"`.

### Test: `TestNextTransitionPassiveDeltaNeverHidesALiveReview`

1. `reviewEnabledHome`; repo; fake origin; `writeReviewStartCandidate(tracked.txt, "candidate\n", 0644)` (known);
   `commit -qam "medium candidate"`.
2. `started = grantedDerivedRangeStart(repo, derivedRangeTerminalStatus(repo))`. Store; `record = Load()`.
3. `input = <t.TempDir()>/result.json` = `admittedReviewerPayloadForTest(repo, record,
   record.State.SelectedLenses[0], 0)` (0600). `RunReviewCaptureResult(["--cwd", repo, "--lineage",
   started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", SelectedLenses[0], "--order",
   "0", "--input", input], &out)` succeeds; strict decode into `reviewLastEventClosureResult` `terminal`.
4. `RunReview(["acknowledge-approved", "--cwd", repo, "--lineage", started.LineageID, "--target",
   record.State.InitialSnapshot.Identity, "--expected-revision", terminal.StoreRevision, "--token",
   terminal.Acknowledgement.Arguments[4].Value], io.Discard)` succeeds.
5. `docs/notes.md` (new) = `Tracking note.\n`; add; `commit -qm "passive follow-up"`. `passive =
   derivedRangeTerminalStatus`: `NextTransition.ReasonCode == "acknowledged_predecessor_passive_delta"`.
6. Deliberate review of the full range (the exact command the ledger row documents for this stop): `deliberate` =
   copy of `passive` with `NextTransition = &{Kind: execute, Execute: &{}}` whose `Arguments` are token-only entries,
   in order: `--cwd=<repo>`, `--contract=lsh.review-integration/v2`, `--agent=claude-code`,
   `--target=<passive.TargetIdentity>`, `--projection=<passive.Projection.Projection>`,
   `--base-ref=<passive.Projection.BaseTree>`, `--committed-only`, `--consent=relay`. `live =
   grantedDerivedRangeStart(repo, deliberate)`.
7. `status = derivedRangeTerminalStatus`: `NextTransition` non-nil and `ReasonCode !=
   "acknowledged_predecessor_passive_delta"`.
8. Stop hook (`live-review-session`, stderr `io.Discard`): no error and **non-empty** stdout.

---

## Cross-file dependencies

Checked by compiling the package with the four originals replaced by an empty `package cli` file
(`go test -c -o /dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users
(basenames without `_test.go`):

| Name and signature | Defined today in | Used by | Goes to |
|---|---|---|---|
| `compileWholeNativeStatusSchema(t *testing.T, name string) *jsonschema.Schema` | review_next_transition | compat_published_schema (rewritten, K6), review_v2_transition_schema (rewritten, K2), review_asset_provenance (K19), review_rejected_disposition (K19), review_intended_untracked (K14), review_status_baseref_untracked (K14), review_next_transition_scope_recovery (K14), review_unachievable_lens_slot (K15), review_runtime_budget (K16), review_correction_request_unavailable (K17) | File 1 |
| `reviewSchemaRegexpEngine(pattern string) (jsonschema.Regexp, error)` | review_next_transition | compat_published_schema (K6) | File 1 |
| `validateAgainstPublishedStatusNextTransitionSchema(t *testing.T, version, schemaFile string, payload []byte)` | review_next_transition | review_v2_transition_schema (K2) | File 1 |
| `validateAgainstPublishedNextTransitionSchemaV5(t *testing.T, payload []byte)` | review_next_transition | review_correction_plan_request (K17) | File 1 |
| `selectorTransitionStatus(t *testing.T, repo string, selectors ...string) ReviewTargetStatusResult` | review_selector_transition | review_recover_selector_replay (K17) | File 2 |
| `selectorTransitionArguments(t *testing.T, status ReviewTargetStatusResult) map[string]string` | review_selector_transition | review_committed_correction_pinned_base (K18) | File 2 |
| `executeSelectorTransition(t *testing.T, repo string, status ReviewTargetStatusResult) []byte` | review_selector_transition | review_recover_selector_replay (K17), review_committed_correction_pinned_base (K18) | File 2 |
| `derivedRangeTerminalStatus(t *testing.T, repo string) ReviewTargetStatusResult` | review_next_transition_terminal | review_due_agreement (rewritten, K3), review_status_baseref_untracked (K14), review_acknowledged_restart (K14), review_boundary_advancement (K18), review_committed_range_base (K18) | File 2 |
| `grantedDerivedRangeStart(t *testing.T, repo string, offered ReviewTargetStatusResult) ReviewFacadeStartResult` | review_next_transition_terminal | review_boundary_advancement (K18) | File 2 |
| `derivedRangeAssess(t *testing.T, repo, base string) ReviewAssessmentResult` | review_next_transition_terminal | review_boundary_advancement (K18) | File 2 |

That is ten names. The `reviewSchemaRegexp` type that `reviewSchemaRegexpEngine` returns is reached only through the
`jsonschema.Regexp` interface, so its name is free (cli-r3 §4.4 lists it). K2's spec (`tests-k2.md:76`), K3's (`tests-k3.md:84`) and K6's (`tests-k6.md:92`) name
`review_next_transition_test.go` / `review_next_transition_terminal_test.go` as the host; the host file changes, the
names do not.

Used across K13 files only (names free): `setSelectorTransitionArgument` (selector_transition → next_transition),
`runSelectorTransition` and `selectorTransitionCommandArguments` (selector_transition; behind
`executeSelectorTransition`), `validateAgainstPublishedNextTransitionSchemaV2` (next_transition). Used inside one
original only (names free): `nextTransitionTestCaptureContext`, `validateAgainstPublishedNextTransitionSchemaV4`
(unused), `decodeStrictReviewJSONLoose`, `emptyWorkspaceCandidateStatus`, `derivedCommittedRangeBaseCommit`,
`derivedCommittedRangeStatus`, `committedRangeReviewRepo`, `crissCrossReviewRepo`, `accountingRecoveryScenario`,
`testAccountingOnlyRecoveryShape`, `assertSelectorTransitionMutationRejected`, `removeSelectorTransitionArgument`,
`recoveryAuthorizationFromStatus`, `requestedCorrectionSnapshot`.

K13 uses no K12 helper. Declarations K13 uses from other files: see "Shared dependencies".

**Test names cited elsewhere** (all in `docs/specs/prompts/core/review-ledger-contract.md`, as the location of a
literal stop code; keep the names and update each location to the new file and line):
- `:200` `corrupted_or_unverifiable_authority` ← `review_next_transition_test.go:790`
  (`TestReviewStatusValidateRejectsMalformedForecast`) → File 3.
- `:212` `empty_base_diff_bootstrap_required` ← `review_next_transition_empty_candidate_test.go:338`
  (`TestNegotiatedStatusStopsZeroPathBaseDiffCandidate`) → File 5.
- `:213` `acknowledged_predecessor_passive_delta` ← `review_next_transition_terminal_test.go:83`
  (`TestNextTransitionDerivedRangeAcknowledgementStaysTerminal`), `:210` and `:224`
  (`TestNextTransitionPassiveDeltaNeverHidesALiveReview`) → File 8.
- `:214` `captured_artifacts_unverifiable` ← `review_next_transition_test.go:761`
  (`TestReviewNextTransitionRefusesTargetDriftAndUnverifiableCaptures`) → File 3.
- `:215` `staged_workspace_overlay_recovery_unavailable` ← `review_selector_transition_test.go:528`
  (`TestStatusStopsFreshStagedWorkspaceOverlay`) → File 7.

No other name among the 44 is cited outside the four files.

## References to these files elsewhere in the repo

`git grep` of the four basenames. Hits on the production file `review_next_transition.go` (`cli-r1a.md`,
`cli-r1b.md:918`, `cli-r2.md` field lists, `cli-r3.md` §2.8 and §4.5, `review-ledger-contract.md:118-119` for the
docs test) are not about these tests and stay valid.

- `docs/specs/go/test-triage.md:79` (the K13 row) and `docs/specs/go/test-triage.tsv` lines 243, 245, 246, 291.
- `docs/specs/go/cli-r2.md:1136` and `cli-r3.md:1499-1500` (lists of existing test files around R2/R3);
  `cli-r1b.md:1015` (`review_next_transition*_test.go` glob, still matches); `cli-r3.md:1405-1432` (§4.4 list of
  test-only helper names, see "Names").
- `docs/specs/go/large-packages-partition.md:35`, `reviewtransaction-t3.md:1033, 1037` (`review_next_transition` as a
  user of production types; ambiguous between the production file and this test, no change needed).
- `docs/specs/go/tests-k0.md:478` (`reviewShellWords` users), `:522` (`reviewStopHookTestPayload` users), `:701,
  703, 704, 705` (K0 helper user lists).
- `docs/specs/go/tests-k11.md:976, 977, 979, 987` (K11 helper user lists).
- `docs/specs/go/tests-k2.md:76`, `tests-k3.md:84`, `tests-k6.md:92, 1001` (hosts of the shared helpers above and
  `validatePublishedReviewSchema` users).
- `docs/specs/prompts/core/review-ledger-contract.md:200, 212-215` (test locations, see above).

No Go code, script or build file reads these test files by path. The tests read published data files only:
`contracts/review-integration/v1/schemas/*.schema.json`, `v2/schemas/*.schema.json` and
`v2/fixtures/status-v5.fixture.json` (relative `../../contracts/review-integration`); none is written.

## Done criteria

1. The eight new files compile in package `cli` with the four originals deleted, and every kept or already rewritten
   file compiles unchanged (the ten shared names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 44 test functions; 81 subtests = 16 (state table) + 2 (argument token) + 3 (escalated routing) + 3
   (same-target guard) + 1 (recovery selector schema) + 2 (forecast mirror) + 10 (malformed forecast) + 7 (escalation
   schema) + 2 (whole envelope) + 5 (mixed aliases) + 12 (accounting-only) + 1 (unrelated damage) + 6 + 5 (malformed
   status targets) + 2 (explicit base-ref) + 4 (ambiguous range). The 8 mutations of the base-diff test and the
   refusal list of the refusals test stay plain sequences, not subtests.
4. No test skips. Exactly the five tests marked "parallel" call `t.Parallel()`; tests that use `t.Chdir`,
   `reviewEnabledHome` or `captureReviewProcessStderr` must not.
5. `review-ledger-contract.md:200, 212-215` point at the new files and lines.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_negotiated_stderr_silence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_terminal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_recover_self_derivation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_selector_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
