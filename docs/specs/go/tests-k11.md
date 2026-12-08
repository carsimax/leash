# K11: review START tests (part a) in internal/cli

Unit K11 rewrites, clean-room, six inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K11). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the twelve shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because 70 kept files call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `5faa98679`. All 60 test functions in scope pass today, with 51
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 42 s). One test skips under `-short`.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Local helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_start_contract | 1,137 | 19 (26 subtests) | 9 shared + 7 local | `review_start_fixtures_test.go` (shared helpers), `review_start_e2e_test.go` (9), `review_recover_scope_e2e_test.go` (7), `review_start_rules_test.go` (3) |
| review_consent_relay | 637 | 16 (4 subtests) | 3 shared + 1 local | `review_start_fixtures_test.go` (shared helpers), `review_consent_relay_e2e_test.go` (16) |
| review_start_evidence | 469 | 12 (7 subtests) | 0 | `review_start_evidence_e2e_test.go` (6), `review_start_rules_test.go` (5), `review_start_refusal_e2e_test.go` (1) |
| review_start_context | 466 | 5 (14 subtests) | 5 local | `review_start_context_e2e_test.go` (5) |
| review_start_empty_candidate | 221 | 7 | 0 | `review_start_refusal_e2e_test.go` (7) |
| review_start_direct_route_refusal | 62 | 1 | 0 | `review_start_refusal_e2e_test.go` (1) |
| **total** | **2,992** | **60** | | 8 new files |

None of the eight names exists in `internal/cli` today, and `git grep` of each stem is empty (no other spec proposes
them). Every new file is `package cli` (internal: the tests touch unexported identifiers). The grouping is a
proposal; any split is fine as long as each test and helper lands exactly once.

**Names.** Keep every `Test…` name unchanged (no file outside K11 cites one, but keeping them costs nothing and keeps
`-run` patterns in notes valid). Local helper names are free **except the twelve shared declarations** in
"Cross-file dependencies"; keep those with the exact signature.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`; every check in these files is Fatal (none uses `t.Errorf`).
- `V2` means `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. `URL(v, f)` means
  `https://lsh.dev/contracts/review-integration/<v>/schemas/<f>`.
- `RT.` abbreviates the `reviewtransaction` package (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- "Negotiated START" = `RunReview` with `start --contract V2 …` plus the arguments `boundNegotiatedStartArgs` adds.
  "Direct START" = `RunReview(["start", …])` without `--contract`, or `RunReviewFacadeStart(args, w)`.
- "No authority" means `RT.DiscoverCompactStores(context.Background(), repo)` returns no error and zero stores
  (Fatal on the error). The direct-route refusal test uses `RT.CompactAuthorityLeaves(context.Background(), repo)`
  instead (zero leaves).
- "Absent lineage `L`" means: build `RT.CompactAuthoritativeStore(context.Background(), repo, L)`; if that succeeds,
  `store.Load()` must fail with an error that `errors.Is(err, os.ErrNotExist)`. (Two tests ignore the store
  constructor's error and instead require `os.Stat(store.StatePath())` to report `os.IsNotExist`; noted where used.)
- "Load lineage `L`" means `RT.CompactAuthoritativeStore(ctx, repo, L)` then `store.Load()`, Fatal on either error
  (`t.Context()` or `context.Background()`; both are fine).
- Paths to published data are relative to the package directory: `../../contracts/review-integration/...`.
- No test sets `t.Parallel`. Tests that call `reviewEnabledHome`/`reviewModeHome` use `t.Setenv`.
- A test that does **not** call `reviewEnabledHome` or `reviewModeHome` runs under the package TestMain sandbox HOME
  (unconfigured, review mode inherits ON). Keep each test's HOME choice as stated; it is part of the behavior.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `ReviewIntegrationConsentSchemaV3` / `ReviewIntegrationConsentSchemaIDV3` | `lsh.review-integration.consent/v3` / `URL(v2, consent-v3.schema.json)` |
| `reviewConsentActionRequired` | `consent_required` |
| `reviewConsentOffPathCommand` | `lsh review mode disable` |
| `reviewConsentSkippedNotice` | `lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting.` |
| `reviewConsentMediumReason` | `this change is not purely passive documentation, so it gets one consolidated review.` |
| `reviewStartEmptyCandidateHint` (`review_facade.go`) | `the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against` |
| `ReviewStartConsentDeclinedThisCandidate` | `declined_this_candidate` |
| `reviewPreflightStaleTargetCode` | `stale_target_identity` |
| `ReviewMutationNotStarted` | `not_started` |
| `RT.RiskLow` / `RiskMedium` / `RiskHigh` | `low` / `medium` / `high` |
| `RT.LensRisk`, `LensResilience`, `LensReadability`, `LensReliability` | `review-risk`, `review-resilience`, `review-readability`, `review-reliability` |
| "full 4R" lens list (this order) | `review-risk`, `review-resilience`, `review-readability`, `review-reliability` |
| "consolidated" lens list | `[review-reliability]` |
| risk reason codes | `RiskReasonExecutableMode` = `executable_mode`, `HotPath` = `hot_path`, `ShellSource` = `shell_source`, `ServiceToken` = `service_token`, `DangerousSink` = `dangerous_sink`, `LargeChange` = `large_change`, `NonExecutableOnly` = `non_executable_only`, `ExecutableChange` = `executable_change` |
| risk signals | `SignalPermissions` = `permissions`, `Security` = `security`, `ShellProcess` = `shell_process`, `DataExposure` = `data_exposure`, `DataLoss` = `data_loss`, `DangerousSink` = `dangerous_sink`, `Auth` = `auth`, `Update` = `update` |
| `RT.RiskReason` JSON | `{"code", "signal"?, "path"?, "old_mode"?, "new_mode"?}` (`?` = omitempty) |
| target kinds / projections | `TargetCurrentChanges` = `current-changes`, `TargetBaseDiff` = `base-diff`, `TargetBaseWorkspaceOverlay` = `base-workspace-overlay`; `ProjectionWorkspace` = `workspace`, `ProjectionStaged` = `staged` |
| `RT.TargetApplicabilityCurrent` | `current_target` |
| `RT.ReplayabilityNotReplayable` / `ReplayabilityManualActionRequired` | `not_replayable` / `manual_action_required` |
| `RT.StateReviewing` / `StateApproved` | `reviewing` / `approved` |
| `RT.RDDModeOn` | `on` |
| evidence / causality | `EvidenceDeterministic` = `deterministic`, `EvidenceInferential` = `inferential`; `CausalIntroduced` = `introduced`, `CausalBehaviorActivated` = `behavior-activated`, `CausalUnknown` = `unknown` |

Production entry points and seams (non-test files unless noted): `RunReview(args, stdout) error` (`review_facade.go`),
`RunReviewRecover` (`review_facade_exec.go`), `RunReviewMode` (`review_mode.go`), `RunReviewCaptureResult`
(`review_artifact.go`), `encodeReviewJSON` (`review.go`), `SplitPrintedCommandWords(line) ([]string, error)`
(`review_printed_command.go`), `reviewTransitionShellWord(token) string` (`review_next_transition.go`, shell quoting
via `pathquote.ShellWord`), `resolveReviewMutationRoot(ctx, cwd) (string, error)` (`review_kill_switch.go`),
`reviewConsentFollowUpBase(cwd, target, evidence, projection, lineage, baseRef, policy, focus, trace, committedOnly,
workspaceOverlay, contract, runtimeAgent, locale, intendedScope)` and `validateReviewConsentInvocations(result, base)
error` (`review_facade.go`, `review_consent_contract.go`), the consent copy functions `reviewConsentPrompt`,
`reviewConsentReason`, `reviewConsentSpanishReason`, `reviewConsentEvidencePhrases`,
`reviewConsentSpanishEvidencePhrases`, `reviewConsentRiskEvidence` (`review_mode.go`), the START contract functions
`validateReviewStartRiskReasons`, `reviewStartRiskLevel`, `reviewStartAssessmentForFrozenAuthority`
(`review_start_contract.go`), `compactReviewInputFromView` (`review_facade.go`). Seams swapped by tests:
`reviewRecoverBeforePersist` (`review_facade_exec.go`, `func()`), `renderReviewStartFrozenCandidateContext`
(`review_facade.go`, `func(ctx, RT.SnapshotBuilder, RT.Snapshot) (RT.FrozenCandidateContext, error)`). Test-only
entry points in a kept helper file `review_context_entrypoints_test.go`: `RunReviewFacadeStart`, `RunReviewStatus`
(the context commands bound to `context.Background()`).

## Shared dependencies (not part of K11; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME/USERPROFILE for the package. |
| `reviewEnabledHome(t) string`, `reviewModeHome(t) string`, `initReviewCLIRepo(t) string`, `runReviewCLIGit(t, repo, args...) string`, `reviewCLIAuthorityRoot(t, repo) string`, `decodeStrictReviewJSON(t, payload, target)`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `decodeReviewModeResult(t, payload) ReviewModeResult`, `stubReviewConsole(t, interactive, answer) *bytes.Buffer`, `withoutReplayRuntimeIdentity(t, args) []string`, `reviewDefectReportDir(t, repo) string`, `writeReviewCLIJSON(t, path, value)` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md`. `initReviewCLIRepo`: one commit `base` with `tracked.txt` = `base\n` (0644). `reviewModeHome`: fresh HOME (unconfigured: mode inherits ON). `reviewEnabledHome`: fresh HOME with review mode explicitly ON. `runReviewCLIGit` returns stdout, Fatal on failure. `reviewCLIAuthorityRoot`: `<git-common-dir>/lsh/review-transactions`. `decodeReviewIntegrationFailure` decodes strictly and Fatals unless `Validate()` passes. `stubReviewConsole(t, false, "")` makes the console non-interactive and returns the buffer the console notices go to. `withoutReplayRuntimeIdentity` Fatals when an argument is `--agent` or carries the undeclared-runtime slot, else returns a copy. `reviewDefectReportDir`: `<git-common-dir>/lsh/defect-reports`. `writeReviewCLIJSON`: indented JSON + newline, 0644. |
| `compileWholePublishedReviewSchema(t, version, name) *jsonschema.Schema`, `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6, rewritten) | Compiles `URL(version, name)` with every v1 and `version` schema loaded; `name` may carry a JSON pointer fragment (`start.schema.json#/$defs/risk_reason`). Validate Fatals on rejection. |
| `assertReviewFailureMatchesPublishedSchema(t, failure)` | `compat_status_test.go` (K6, rewritten) | Fatal unless `failure.Validate()` is nil. |
| `findCapabilityForbiddenField(value any, forbidden map[string]struct{}) string` | `compat_capabilities_test.go` (K6, rewritten) | Recursive key search, case-insensitive; returns the key as written or `""`. |
| `runLegacyFacadeStartForTest(t, args, stdout) error`, `captureCompactTestReview(t, repo, store, record, findingsByOrder map[int][]RT.Finding) RT.CompactRecord` | `review_legacy_start_test_helper_test.go` (helper file) | The first runs the pre-#2447 direct START (flags `--cwd`, `--lineage`, `--base-ref`, `--workspace-overlay`, `--committed-only`, `--projection`, `--focus` default `reliability`, …) and writes a `ReviewFacadeStartResult`; it creates authority even where the CLI now refuses a direct start. The second captures one completed-inspection reviewer result per selected lens (findings per order from the map, nil = none) through store seams and returns the reloaded record. |
| `atomicStartV2(t, repo, lineage) ReviewIntegrationStartResult` | `review_atomic_start_integration_test.go` (K12) | Bound negotiated START; omits `--lineage` when `lineage` is empty (lineage derived); strict decode. |
| `negotiatedStartStatusForContract(t, repo, contract, selectors...) ReviewTargetStatusResult`, `transitionStartArgs(repo, status) []string` | `review_start_transition_test.go` (K12) | The first runs `status --contract <c> --next-transition --action-eligibility --cwd <repo> <selectors>`, strict decode, Fatal unless the next transition executes `review.start` and the only allowed action is `review.start`. The second builds `["start", "--cwd=<repo>"]` + one `--<name>=<value>` per transition argument, with the `consent` argument's value replaced by `granted`. |
| `testTargetEvidenceFromInvocation(t, invocation) string` | `review_start_target_evidence_test.go` (K12) | Returns the token after ` --target-evidence ` up to the next space; Fatal if missing or empty. |
| `admittedReviewerResultForTest(t, repo, record, lens, order) facadeReviewerResult` | `review_artifact_test.go` (K15) | A completed-inspection reviewer result over every frozen path, no findings. |
| `captureCLIReviewerResultWithFindings(t, repo, started ReviewFacadeStartResult, order, findings []facadeFinding, stdout *bytes.Buffer)`, `assertApprovedCompactAuthorityBurned(t, store, lineage)` | `review_last_event_closure_test.go` (K15) | The first runs `capture-result --preflight` then `capture-result` for `SelectedLenses[order]` with the given findings, Fatal on error. The second requires the approved compact authority of the lineage to be burned (record, effect markers and incidents gone). |

Several hosts are e2e files that later units rewrite (K12, K15) or helper files; whichever unit lands later keeps
these names.

---

## File 1: `review_start_fixtures_test.go` (shared helpers, no tests)

Holds the twelve shared declarations, plus one private helper. Exact behavior:

1. **`writeReviewStartCandidate(t *testing.T, repo, path, contents string, mode os.FileMode)`**: `t.Helper()`.
   Full path = `filepath.Join(repo, filepath.FromSlash(path))`; `MkdirAll` its directory 0755. **Before writing**,
   ask whether Git already knows the path: run `git -C <repo> ls-files --error-unmatch -- <path>` (plain
   `exec.Command`, success = known; index membership counts). Then `os.WriteFile(fullPath, contents, mode)` (the mode
   applies only when the file is created). If the path was **not** known: `runReviewCLIGit(repo, "add", "--", path)`,
   and when `mode&0o111 != 0` also `runReviewCLIGit(repo, "update-index", "--chmod=+x", "--", path)`. A known path is
   only rewritten, never staged (callers rely on tracked edits staying unstaged). Fatal on any error.
2. **`writeUndeclaredWorkspaceFile(t *testing.T, repo, path, contents string, mode os.FileMode)`**: same path
   handling and `MkdirAll` 0755, then write with `mode`. No git command at all (the file stays untracked).
3. **`boundNegotiatedStartArgs(t *testing.T, args []string) []string`**: returns a **copy** of `args` with the frozen
   target appended. Scan every token of the copy, index by index (values are scanned too; harmless):
   - A token containing `=` is split at the first `=` into name and value. Otherwise, the value is the next token
     when one exists and does not start with `--`.
   - Recognized names: `--cwd` (default `.`), `--projection` (default `workspace`; remember it was provided),
     `--base-ref` (default empty), `--workspace-overlay` (presence sets overlay true).
   - Target: `RT.Target{Kind: current-changes, Projection: <projection>, IntendedUntracked: []string{}}` (non-nil
     empty). Non-empty base ref: `Kind = base-diff`, `BaseRef = <base ref>`. Overlay: `Kind = base-workspace-overlay`
     (keeping `BaseRef`).
   - `snapshot := RT.SnapshotBuilder{Repo: <cwd>}.Build(context.Background(), target)`; Fatal on error.
   - Append `--target`, `snapshot.Identity`. Append `--projection`, `<projection>` only when it was not provided.
     Append `--committed-only` when the base ref is non-empty and overlay is false (unconditionally, even if the
     caller already passed it).
4. **`decodeNegotiatedReviewStart(t *testing.T, payload []byte) ReviewIntegrationStartResult`**: strict decode
   (`json.Decoder` with `DisallowUnknownFields`, one value), Fatal on error. (Equivalent to `decodeStrictReviewJSON`
   into the type.)
5. **`negotiatedReviewStartFailure(err error, output string) string`**: pure; returns
   `negotiated review START failed: <err>\noutput:\n<output>` (`fmt.Sprintf` with `%v` and `%s`).
6. **`runNegotiatedReviewStartWith(t *testing.T, repo, lineage string, extra ...string) ReviewIntegrationStartResult`**:
   args `["start", "--contract", V2, "--cwd", repo, "--lineage", lineage] + extra`, passed through
   `boundNegotiatedStartArgs`; `RunReview` into a buffer; on error `t.Fatal(negotiatedReviewStartFailure(err,
   output))`. Decode with `decodeNegotiatedReviewStart`; Fatal unless `result.Validate()` is nil. Return it.
7. **`runNegotiatedReviewStart(t *testing.T, repo, lineage string) ReviewIntegrationStartResult`**:
   `runNegotiatedReviewStartWith(t, repo, lineage)` with no extras.
8. **`runConsentRelayStart(t *testing.T, args []string) *bytes.Buffer`**: `RunReview(args, &buf)`; Fatal
   `negotiated START: <err>\n<output>` on error; return the buffer.
9. **`decodeConsentQuestion(t *testing.T, payload []byte) ReviewIntegrationConsentResult`**: `decodeStrictReviewJSON`
   into the type.
10. **`invocationArgs(t *testing.T, invocation string) []string`**: `SplitPrintedCommandWords(invocation)`; Fatal
    `parse consent invocation: <err>` on error. Fatal `consent invocation is not a runnable lsh review start command:
    <%q>` unless there are at least 3 words and they begin `lsh`, `review`, `start`. Return the words from `start` on
    (index 2 onwards), so the result feeds `RunReview` directly.
11. **`reviewRecoveryAuthorization(lineage, revision, identity, actor, reason string) string`**: pure; the six lines
    joined by `\n`, no trailing newline:
    `lsh.review-recovery-authorization/v1`, `predecessor_lineage=<lineage>`, `predecessor_revision=<revision>`,
    `target_identity=<identity>`, `actor=<actor>`, `reason=<reason>`.
12. **`approvedWorkspaceOverlayRecoveryPredecessor(t *testing.T, lineage string) (string, RT.CompactRecord)`**:
    builds an approved, closed workspace-overlay review to recover from. Does **not** set HOME (callers call
    `reviewEnabledHome` first).
    1. `repo := initReviewCLIRepo(t)`; `base := trim(git rev-parse HEAD)`.
    2. Write `committed.txt` = `committed\n` (0644); `git add committed.txt`; `git commit -qm branch`.
    3. Write `tracked.txt` = `overlay\n` (0644), not staged.
    4. `runLegacyFacadeStartForTest(t, ["--cwd", repo, "--base-ref", base, "--workspace-overlay", "--lineage",
       lineage], io.Discard)` (the CLI direct route would refuse; this is setup). Fatal on error.
    5. Load the lineage's store and record; `record = captureCompactTestReview(t, repo, store, record, nil)`.
    6. `state := record.State`; `view := state.CompactReviewView()`; `state.CompleteReview(
       compactReviewInputFromView(view))`; `state.CloseCleanReviewOnLastEvent()`; `store.Replace(record.Revision,
       "review/complete-review", state)`; reload. Fatal on every error.
    7. Return `repo` and the reloaded record.

Private helper (name free): the "is tracked" check of item 1.

---

## File 2: `review_start_rules_test.go`

Pure-function tests (no repository, no HOME), gathered from three originals.

### Test: `TestReviewStartContractValidatesDangerousSinkReason` (from review_start_contract)

Rule: the START contract accepts the dangerous-sink reason, ranks it high, rejects malformed variants, and speaks it
in English and Spanish.

`valid = {Code: dangerous_sink, Signal: dangerous_sink, Path: "internal/client/tls.go"}`.
1. `validateReviewStartRiskReasons([valid])` is nil.
2. `reviewStartRiskLevel([valid])` = `high`.
3. Each of these single-reason slices is rejected (non-nil error), 4 rows (map; order irrelevant):

   | name | reason |
   |---|---|
   | wrong signal | code dangerous_sink, signal `shell_process`, same path |
   | missing signal | code dangerous_sink, no signal, same path |
   | missing path | code dangerous_sink, signal dangerous_sink, no path |
   | stray modes | valid + `OldMode` `100644`, `NewMode` `100755` |

4. `reviewConsentEvidencePhrases([valid])` deep-equals `["a dangerous code pattern in internal/client/tls.go"]`;
   `reviewConsentSpanishEvidencePhrases([valid])` deep-equals `["un patrón de código peligroso en
   internal/client/tls.go"]`.

### Test: `TestNegotiatedReviewStartPreservesPrePolicyLargeDocumentationAuthority` (from review_start_contract)

Rule: aligning a fresh assessment to an already-frozen authority keeps the frozen tier.

1. `reviewStartAssessmentForFrozenAuthority(ReviewFacadeStartResult{RiskLevel: high, SelectedLenses: full 4R,
   ChangedLines: 401}, RT.RiskAssessment{Level: medium, ChangedLines: 401, DominantLens: review-readability, Reasons:
   [{Code: large_change}, {Code: non_executable_only}]})`: error nil; result `Level` = `high`, `DominantLens` = `""`,
   `Reasons` deep-equals `[{Code: large_change}]`.
2. `reviewStartAssessmentForFrozenAuthority(ReviewFacadeStartResult{Action: "replayed", RiskLevel: medium,
   SelectedLenses: [review-reliability], ChangedLines: 1}, RT.RiskAssessment{Level: high, ChangedLines: 1, Reasons:
   [{Code: shell_source, Signal: shell_process, Path: "scripts/replayed.sh"}]})`: error nil; `Level` = `medium`;
   `Reasons` deep-equals `[{Code: executable_change, Path: "scripts/replayed.sh"}]` (no signal).

### Test: `TestNegotiatedReviewStartFailurePreservesCauseDetails` (from review_start_contract)

`negotiatedReviewStartFailure(errors.New("start failed"), output)` with output =
`{"code":"operation_outcome_unknown","cause":"native START cause","details":"native START details"}`. The returned
text contains each of: `start failed`, `"cause":"native START cause"`, `"details":"native START details"`.

### Test: `TestReviewConsentRiskEvidenceMediumNamesEvidencePath` (from review_start_evidence)

Assessment `{Level: medium, Reasons: [{Code: executable_change, Path: "internal/counter/counter.go"}]}`.
1. `reviewConsentRiskEvidence` deep-equals `[reviewConsentMediumReason, "an executable change in
   internal/counter/counter.go"]`.
2. `reviewConsentReason` = `Review can help detect regressions in these changes.` and does not contain
   `internal/counter/counter.go`.

### Test: `TestReviewConsentRiskEvidenceMediumWithoutSpeakableReasonsStaysSingle` (from review_start_evidence)

Assessment `{Level: medium}` (no reasons). `reviewConsentRiskEvidence` deep-equals `[reviewConsentMediumReason]`;
`reviewConsentReason` = `Review can help detect regressions in these changes.`

### Test: `TestReviewConsentRiskEvidenceHighTierUnchanged` (from review_start_evidence)

Assessment `{Level: high, Reasons: [{Code: service_token, Signal: auth, Path: "service-token.ts"}]}`.
`reviewConsentRiskEvidence` deep-equals `["service credentials in service-token.ts"]` (no medium sentence).

### Test: `TestReviewConsentReasonUsesAuthoritativeRiskSignals` (7 subtests)

For each row, assessment `{Level, Reasons}`; `reviewConsentReason` must equal the English text and
`reviewConsentSpanishReason` the Spanish text. For **both** locales also: at most 25 words (`strings.Fields`), and
contains neither `.go` nor `.sh`.

| subtest | level | reasons | English | Spanish |
|---|---|---|---|---|
| `security signal` | high | hot_path / security / `security.go` | `Review can help identify potential security issues.` | `La revisión puede ayudar a identificar posibles problemas de seguridad.` |
| `execution signal` | high | shell_source / shell_process / `scripts/deploy.sh` | `Review can help detect execution issues in these changes.` | `La revisión puede ayudar a detectar problemas de ejecución en estos cambios.` |
| `update signal` | high | hot_path / update / `update.go` | `Review can help detect update-related issues.` | `La revisión puede ayudar a detectar problemas relacionados con las actualizaciones.` |
| `security takes precedence` | high | hot_path/update/`update.go`, then hot_path/security/`security.go` | security English | security Spanish |
| `no specific signal` | medium | executable_change / no signal / `internal/app.go` | `Review can help detect regressions in these changes.` | `La revisión puede ayudar a detectar regresiones en estos cambios.` |
| `unsupported signal` | high | hot_path / signal `unsupported` / `unknown.go` | regressions English | regressions Spanish |
| `high without evidence is not security` | high | none | regressions English | regressions Spanish |

### Test: `TestReviewFacadeStartResultOmitsAdditiveFieldsWhenAbsent` (from review_start_evidence)

`json.Marshal(ReviewFacadeStartResult{Operation: "review/start", Action: "created", LineageID: "shape-guard",
SelectedLenses: []string{}, LensBindings: []ReviewFacadeLensBinding{}, Projection: workspace, ChangedFiles: 1,
ChangedLines: 1, CorrectionBudget: 1})`. The bytes contain neither `risk_evidence` nor `hint`.

---

## File 3: `review_start_e2e_test.go`

Negotiated and direct START through `RunReview`, from review_start_contract.

### Test: `TestNegotiatedReviewStartRiskReasonsUseOnlyImmutableSnapshotEvidence` (3 subtests)

`reviewEnabledHome` once, before the subtests. Each subtest: fresh `initReviewCLIRepo`.

1. `mode-only executable transition`: `os.Chmod(tracked.txt, 0755)` (content unchanged).
   `runNegotiatedReviewStart(repo, "review-start-mode")`: `RiskLevel` = `high`, `ChangedLines` = 0, `RiskReasons`
   deep-equals `[{executable_mode, permissions, "tracked.txt", OldMode "100644", NewMode "100755"}]`.
2. `canonical stable sorting`: chmod `tracked.txt` 0755; `writeReviewStartCandidate` `scripts/deploy.sh` =
   `echo deploy\n` (0644) and `security/check.go` = `package security\n` (0644). Lineage `review-start-sorted`.
   `RiskReasons` deep-equals, in this order:
   `{executable_mode, permissions, tracked.txt, 100644, 100755}`, `{hot_path, security, security/check.go}`,
   `{shell_source, shell_process, scripts/deploy.sh}`.
3. `semantic filename near misses`: write (all 0644) `internal/model-provider-profile-data-exposure-data-loss.go` =
   `package internal\n`, `scripts/deploy.sh.txt` = `not shell source\n`, `tokens/service-tokenizer.go` =
   `package tokens\n`. Lineage `review-start-near-miss`.
   - `RiskLevel` = `medium` and `SelectedLenses` deep-equals `[review-reliability]`.
   - No reason has signal `data_exposure` or `data_loss`, nor code `shell_source` or `service_token`.
   - `json.Marshal(result)`, decode into `any`; `findCapabilityForbiddenField` with `{model, provider, profile}`
     returns `""`.

### Test: `TestNegotiatedReviewStartAcceptsDangerousSinkReason` (1 subtest)

`reviewEnabledHome` once. `want = [{dangerous_sink, dangerous_sink, "internal/client/tls.go"}]`; lenses = full 4R.

One row, subtest named after the contract (`lsh.review-integration/v2`, which Go nests as `lsh.review-integration`
/ `v2`): schema version `v2`, schema `start-v4.schema.json`.
1. `initReviewCLIRepo`; `writeReviewStartCandidate(internal/client/tls.go, "package client\n\nvar config =
   tls.Config{InsecureSkipVerify: true}\n", 0644)`.
2. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "review-start-dangerous-sink"]))`; on
   error `t.Fatal(negotiatedReviewStartFailure(err, output))`.
3. Strict decode; `Validate()` nil; `RiskLevel` = `high`, `RiskReasons` deep-equals `want`, `SelectedLenses`
   deep-equals full 4R.
4. The output validates against `compileWholePublishedReviewSchema(v2, start-v4.schema.json)`.

After the row: `json.Marshal(want[0])` (= `{"code":"dangerous_sink","signal":"dangerous_sink",
"path":"internal/client/tls.go"}`) validates against each `$defs/risk_reason`: `compileWholePublishedReviewSchema`
with (`v1`, `start-v2.schema.json#/$defs/risk_reason`), (`v2`, `start.schema.json#/$defs/risk_reason`), (`v2`,
`start-v4.schema.json#/$defs/risk_reason`).

### Test: `TestNegotiatedReviewStartRoutesLargeCandidatesByEvidence` (13 subtests, + 1 tail check)

Rule: tiers come from evidence, not size; the old 401-line escalation is gone. `reviewEnabledHome` once (comment: not
parallel because of `t.Setenv`).

Each row, at table index `i` (0-based, in this order): fresh repo; `writeReviewStartCandidate(path, prefix +
"line\n" × lines, 0644)`; args `["start", "--contract", V2, "--cwd", repo, "--lineage", "large-doc-routing-<i>"]`,
plus `--focus <focus>` when set, then bound; `RunReview` must succeed (Fatal on error); strict decode. Assert
`RiskLevel` = risk, `ChangedLines` = lines + (newlines in prefix), `SelectedLenses` deep-equals lenses (`[]` means a
non-nil empty slice: compare with `reflect.DeepEqual` against `[]string{}`).

| i | subtest | path | lines | prefix | focus | risk | lenses |
|---:|---|---|---:|---|---|---|---|
| 0 | `400 pure doc lines remain low` | `docs/guide.md` | 400 | | | low | `[]` |
| 1 | `401 pure doc lines remain low` | `docs/guide.md` | 401 | | `risk` | low | `[]` |
| 2 | `401 static MDX lines remain low` | `book/chapter.mdx` | 401 | | | low | `[]` |
| 3 | `active MDX content escalates out of tier 0` | `book/chapter.mdx` | 400 | `import Widget from './widget'\n` | | medium | consolidated |
| 4 | `SVG is one consolidated review` | `docs/diagram.svg` | 401 | | | medium | consolidated |
| 5 | `semantic doc path keeps high routing` | `docs/security/guide.md` | 401 | | | high | full 4R |
| 6 | `prompt markdown is one consolidated review` | `prompts/system.md` | 401 | | | medium | consolidated |
| 7 | `compound prompt filename is one consolidated review` | `docs/system-prompt.md` | 401 | | | medium | consolidated |
| 8 | `agent rules are one consolidated review` | `AGENTS.md` | 401 | | | medium | consolidated |
| 9 | `workflow markdown is one consolidated review` | `.github/workflows/release.md` | 401 | | | medium | consolidated |
| 10 | `runtime docs are one consolidated review` | `runtime/README.md` | 401 | | | medium | consolidated |
| 11 | `configuration is one consolidated review` | `config/settings.yaml` | 401 | | | medium | consolidated |
| 12 | `code is one consolidated review` | `internal/app.go` | 401 | | | medium | consolidated |

(Row 3 expects 401 changed lines.)

Tail: fresh repo; `internal/app.go` = `line\n` × 401; `RunReviewFacadeStart(["--cwd", repo, "--lineage",
"large-doc-invalid-focus", "--focus", "unknown"])` must fail with an error containing `unsupported review focus`.

### Test: `TestNegotiatedReviewStartAndStatusExposeWorkspaceOverlay`

Setup: `reviewEnabledHome`; repo; `base = trim(rev-parse HEAD)`; `committed.txt` = `committed\n`, add, `commit -qm
branch`; `tracked.txt` = `overlay\n` (unstaged).

1. Each of these `RunReviewFacadeStart(args, io.Discard)` calls must fail:
   `--cwd <repo> --workspace-overlay`; `--cwd <repo> --base-ref <base> --workspace-overlay --committed-only`;
   `--cwd <repo> --base-ref <base> --workspace-overlay --projection staged`.
2. `args = ["--contract", V2, "--cwd", repo, "--base-ref", base, "--workspace-overlay", "--lineage",
   "review-overlay"]`. `RunReviewFacadeStart(bound(args))` succeeds; strict decode → `start`.
3. `RunReviewStatus(args)` (the **unbound** args) succeeds; lenient `json.Unmarshal` into `ReviewTargetStatusResult`.
4. Assert: `start.TargetMode` = `base-workspace-overlay` = `status.Projection.Kind`; `start.TargetIdentity` =
   `status.TargetIdentity`; `start.BaseTree` = `status.Projection.BaseTree`; `start.CandidateTree` =
   `status.Projection.CurrentCandidateTree`.
5. Each of these `RunReviewStatus(selector, io.Discard)` calls must fail:
   - `--contract V2 --cwd <repo> --workspace-overlay`
   - `--contract V2 --cwd <repo> --base-ref <base> --base-tree <start.BaseTree> --workspace-overlay`
   - `--contract V2 --cwd <repo> --base-tree <start.BaseTree>`
   - `--contract V2 --cwd <repo> --base-tree <base> --workspace-overlay` (a commit id, not a tree)
   - `--contract V2 --cwd <repo> --base-tree HEAD --workspace-overlay`
   - `--cwd <repo> --base-ref <base> --workspace-overlay` (no contract)

### Test: `TestNegotiatedOverlayStatusUsesResolvedStartBaseAfterSymbolicRefAdvances`

Setup: `reviewEnabledHome`; repo; `baseCommit = rev-parse HEAD`; `git branch review-base <baseCommit>`; commit
`committed.txt` as above; `tracked.txt` = `overlay\n` unstaged. Lineage `review-overlay-resolved-base`.

1. `RunReviewFacadeStart(bound(["--contract", V2, "--cwd", repo, "--base-ref", "review-base",
   "--workspace-overlay", "--lineage", lineage]))` succeeds; strict decode → `start`.
2. `git update-ref refs/heads/review-base HEAD` (the symbolic base advances).
3. `RunReviewStatus(["--contract", V2, "--cwd", repo, "--base-tree", start.BaseTree, "--workspace-overlay",
   "--lineage", lineage])` succeeds; strict decode (`decodeStrictReviewJSON`): `Applicability` = `current_target`,
   `TargetIdentity` = `start.TargetIdentity`, `Projection.BaseTree` = `start.BaseTree`,
   `Projection.CurrentCandidateTree` = `start.CandidateTree`.
4. `RunReviewStatus` with `--base-ref review-base` in place of `--base-tree …` (same other args) succeeds; strict
   decode; `Applicability` must **not** be `current_target`.

### Test: `TestReviewStartContractLeavesScopeDriftAuthoritiesIndependent` (2 subtests)

Rows: `direct facade` (negotiated false), `negotiated contract` (true). Each subtest calls `reviewEnabledHome` itself,
then `initReviewCLIRepo`. Lineages: stale `scope-drift-stale`, fresh `scope-drift-fresh`.

START helper (local): args `["start", "--cwd", repo, "--lineage", L]`; when negotiated, rebuild as `bound(["start",
"--contract", V2, "--cwd", repo, "--lineage", L])`. `RunReview` must succeed; return the bytes.

1. `writeReviewStartCandidate(tracked.txt, "reviewing candidate\n", 0644)`; `staleOut = start(stale)`.
2. `writeReviewStartCandidate(added.txt, "current candidate scope\n", 0644)`; `freshOut = start(fresh)`.
3. **No-burn projection check** on `freshOut` (local helper; decode as `map[string]json.RawMessage`, Fatal on error):
   - keys `burned_stale_lineage` and `hint` absent;
   - `lineage_id` (must be present, string) = `scope-drift-fresh` (and not the stale one);
   - `action` = `created`; `state` = `reviewing`;
   - target identity of fresh is non-empty and differs from the stale output's. "Target identity" = the
     `target_identity` string key if present, else `repository_context` decoded as
     `ReviewRepositoryContextReference` and its `TargetIdentity` (Fatal if neither key exists);
   - keys `receipt_path` and `review_gate` absent.
   A missing string key is Fatal `START omitted "<name>"`.
4. Load lineage `scope-drift-stale`: `State.State` = `reviewing`. Load `scope-drift-fresh`: `State.State` = `reviewing`.

### Test: `TestReviewStartContractReplaysOnlyItsExactLineage` (2 subtests)

Same two rows and START helper. Each subtest: `reviewEnabledHome`; repo; `writeReviewStartCandidate(tracked.txt,
"same candidate\n", 0644)`; start lineage `scope-drift-resume` twice. On the second output (as a raw-field map): keys
`burned_stale_lineage` and `hint` absent; `action` = `replayed`; `lineage_id` = `scope-drift-resume`.

### Test: `TestNegotiatedReviewStartRejectsInvalidContractsBeforeAuthorityMutation` (3 subtests)

No `reviewEnabledHome`. Contracts: `""`, `lsh.review-integration/v3`, one space + V2. Subtest name = contract with
`/` replaced by `_` (Go then shows `#00`, `lsh.review-integration_v3`, `_lsh.review-integration_v2`).

Each: fresh repo; overwrite `tracked.txt` = `candidate\n` (plain write); `RunReview(["start", "--contract=" +
contract, "--cwd", repo, "--lineage", "review-invalid-contract"])` (one token `--contract=<value>`, not bound) must
fail; `decodeReviewIntegrationFailure(output).MutationOutcome` = `not_started`; no authority.

### Test: `TestExplicitReviewStartRetriesAcrossSharedCommonDirWithoutReconstruction`

Rule: an explicit lineage owned by another worktree of the same repository is refused without touching any
authority; derived lineages coexist per worktree.

Setup: `reviewEnabledHome`; repo; `linked = <t.TempDir()>/linked`; `git worktree add --detach <linked> HEAD`;
`writeReviewStartCandidate(<root>, tracked.txt, "same candidate\n", 0644)` in both `repo` and `linked`. Lineage
`review-common-dir-conflict`.

1. `runNegotiatedReviewStart(repo, lineage)`: `Action` = `created`, `LineageID` = lineage.
2. `before` = bytes of the lineage's `StatePath()`. Create `<reviewCLIAuthorityRoot(repo)>/v2/unrelated-broken/
   review-state.json` (MkdirAll 0755) with content `{\n` (0644); `beforeBroken` = its bytes.
3. `RunReview(bound(["start", "--contract", V2, "--cwd", linked, "--lineage", lineage]))` must fail. Decode the
   failure; it also validates against `compileWholePublishedReviewSchema(v2, failure.schema.json)`. Fields:
   `Code` = `atomic_start_conflict`, `Phase` = `pre_native`, `MutationOutcome` = `not_started`,
   `AuthorityApplicability` = `current_target`, `RetrySafe` true, `Replayability` = `not_replayable`, `NextAction` =
   `correct_request`, `LineageID` = lineage, `Cause` contains `worktree_identity`.
4. The state file bytes equal `before`; the broken file bytes equal `beforeBroken`.
5. `first = atomicStartV2(repo, "")`, `second = atomicStartV2(linked, "")` (derived lineages): both `Action` =
   `created`; lineages differ from each other and from the explicit lineage; `TargetIdentity` equal.
6. Load `first.LineageID` via `repo` and `second.LineageID` via `linked`: both `State.InitialAtomicStart` non-nil;
   each `InitialAtomicStart.LineageID` equals its derived lineage; their `TargetIdentity` equal; their `Selector`
   deep-equal; their `WorktreeIdentity` **differ**.

---

## File 4: `review_recover_scope_e2e_test.go`

`RunReviewRecover` scope and projection tests, from review_start_contract. All call `reviewEnabledHome` except the
help test.

Local fixture (name free) **escalated recovery projection fixture** `(t, lineage) (repo, predecessor
RT.CompactRecord, status ReviewTargetStatusResult)`:
1. repo; overwrite `tracked.txt` = `candidate\n`; `runLegacyFacadeStartForTest(["--cwd", repo, "--lineage", lineage],
   io.Discard)` (Fatal on error).
2. Load the record (constructor error ignored, `Load` error Fatal). Capture with `captureCompactTestReview(t, repo,
   store, record, {0: [finding]})` where finding = `RT.Finding{ID "R3-001", Lens "reliability", Location
   "tracked.txt:1", Severity "CRITICAL", Claim "observable failure", ProofRefs ["reproduced"], EvidenceClass
   deterministic, CausalDisposition unknown}`.
3. `state.CompactReviewView()`, `state.CompleteReview(compactReviewInputFromView(view))` (no close),
   `store.Replace(record.Revision, "review/complete-review", state)`; reload → predecessor.
4. Write `tracked.txt` = `staged successor\n`, `git add tracked.txt`, then write `tracked.txt` = `unstaged
   divergence\n` (index and workspace now differ).
5. `RunReviewStatus(["--contract", V2, "--cwd", repo, "--projection", "staged"])`, strict decode → status.

Local helper **recovery projection args** `(repo, predecessor, successor, reason, actor) []string` = `--cwd <repo>
--predecessor-lineage <predecessor lineage> --expected-predecessor-revision <predecessor revision>
--successor-lineage <successor> --disposition escalated --reason <reason> --actor <actor>`.

### Test: `TestReviewRecoverRetainsWorkspaceOverlayBaseAndScope`

1. `repo, predecessor = approvedWorkspaceOverlayRecoveryPredecessor(t, "overlay-recovery-predecessor")`.
2. args: `--cwd <repo> --predecessor-lineage <lineage> --expected-predecessor-revision <revision>
   --successor-lineage overlay-recovery-successor --disposition scope_changed --reason "scope changed" --actor
   maintainer`.
3. `RunReviewRecover(args)` fails with an error containing `scope has not changed`.
4. `writeReviewStartCandidate(new.txt, "new scope\n", 0644)`; `RunReviewRecover(args)` succeeds.
5. Load `overlay-recovery-successor`; `InitialSnapshot`: `Kind` = `base-workspace-overlay`; `BaseTree` = predecessor's
   initial `BaseTree`; `Identity` ≠ predecessor's initial `Identity`; `Paths` deep-equals `[committed.txt, new.txt,
   tracked.txt]`.

### Test: `TestReviewRecoverAdoptsExplicitWorkspaceOverlayBase`

1. `approvedWorkspaceOverlayRecoveryPredecessor(t, "overlay-explicit-base-predecessor")`.
2. `declaredBase = trim(rev-parse HEAD)` (the `branch` commit); `declaredBaseTree = trim(rev-parse
   <declaredBase>^{tree})`.
3. args as above but successor `overlay-explicit-base-successor`, reason `base advanced`, plus `--base-ref
   <declaredBase>`. `RunReviewRecover` succeeds the first time.
4. Successor `InitialSnapshot`: `Kind` = overlay; `BaseTree` = `declaredBaseTree` and ≠ predecessor's initial
   `BaseTree`; `Identity` ≠ predecessor's.

### Test: `TestReviewRecoverSelectsAuthorizedStagedProjection`

Fixture with lineage `staged-projection-success`. reason `select exact staged target`, actor `maintainer`. args =
projection args (successor `staged-projection-successor`) + `--projection staged --maintainer-authorization
<reviewRecoveryAuthorization(predecessor lineage, predecessor revision, status.TargetIdentity, actor, reason)>`.
`RunReviewRecover` succeeds; strict decode into `ReviewRecoverResult`; load `result.LineageID`:
`InitialSnapshot.Projection` = `staged` and `InitialSnapshot.Identity` = `status.TargetIdentity`.

### Test: `TestReviewRecoverProjectionFailuresDoNotMutateAuthority` (2 subtests)

`reviewEnabledHome` once. For each row: `slug` = name with spaces → `-`; fixture lineage `staged-projection-<slug>`;
successor `failed-<slug>`; reason/actor as above; args = projection args + (`--projection <p>` when set) +
`--maintainer-authorization <auth>`.

| subtest | projection | authorization | error must contain |
|---|---|---|---|
| `omitted projection defaults to predecessor` | (none) | the correct authorization for `status.TargetIdentity` | `projection=workspace` |
| `wrong authorization` | `staged` | the literal `wrong` | `projection=staged` |

`RunReviewRecover` must fail; the error contains the expected text and does **not** contain the repo path. The
successor's `StatePath()` must not exist (`os.Stat` reports `IsNotExist`; store constructor error ignored).

### Test: `TestReviewRecoverRejectsStagedIndexMutationBeforePersistence`

Fixture lineage `staged-projection-race`; successor `staged-projection-race-successor`; correct authorization;
args + `--projection staged`. Swap the seam `reviewRecoverBeforePersist` (restore at cleanup) with a function that
writes `tracked.txt` = `raced index\n` and `git add tracked.txt`. `RunReviewRecover` fails with an error containing
`repository evidence`; the successor's `StatePath()` does not exist.

### Test: `TestReviewRecoverHelpDocumentsProjectionAndCanonicalAuthorization`

No HOME setup. `RunReviewRecover(["--help"])` succeeds; output contains each of `--projection`, `default:
predecessor projection`, `lsh.review-recovery-authorization/v1`, `target_identity`.

### Test: `TestReviewRecoverReleaseScopeExpandsMergedSliceToFirstParentDiff`

1. repo; `mainBranch = trim(git branch --show-current)`; `git checkout -qb release-candidate`.
2. Write `.github/workflows/release.yml` = `name: Release\n` (MkdirAll); add; `commit -qm "release workflow"`.
3. Write `tracked.txt` = `reviewed slice\n` (unstaged).
4. `runLegacyFacadeStartForTest(["--cwd", repo, "--lineage", "release-slice-predecessor"])`; load; capture with no
   findings; complete; close on last event; replace (`review/complete-review`); reload → predecessor.
5. `git add tracked.txt`; `commit -qm "reviewed slice"`; `checkout -q <mainBranch>`; `merge --no-ff -qm "release
   candidate" release-candidate`.
6. `mergedTree = trim(rev-parse HEAD^{tree})` must equal `predecessor.State.CurrentSnapshot.CandidateTree`.
7. args: `--cwd <repo> --predecessor-lineage release-slice-predecessor --expected-predecessor-revision <rev>
   --successor-lineage release-scope-successor --disposition scope_changed --reason "prepare complete release scope"
   --actor maintainer --release-scope`.
8. args + `--base-ref HEAD^1` fails with an error containing `cannot be combined`.
9. args alone succeed. Load `release-scope-successor`: `InitialSnapshot.Kind` = `base-diff`; `BaseTree` = `trim(rev-parse
   HEAD^1^{tree})`; `CandidateTree` = `mergedTree`; `Paths` deep-equals `[.github/workflows/release.yml, tracked.txt]`;
   `State.RiskLevel` = `high`; 4 selected lenses.

---

## File 5: `review_consent_relay_e2e_test.go`

All 16 tests of review_consent_relay. Unless stated: `reviewEnabledHome`; `repo := initReviewCLIRepo`;
`stubReviewConsole(t, false, "")` (keep the buffer where the test checks it); candidate
`writeReviewStartCandidate(scripts/deploy.sh, "echo deploy\n", 0644)` ("the deploy candidate"). "Relay START for
lineage L" = `runConsentRelayStart(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", L, "--consent",
"relay"]))`.

Common consent copy (exact):
- headline `lsh can review this change before you call it done.`
- value `Reviewing takes a little longer and makes the result safer.`
- grant effect `Reviews only this change; later medium- or high-risk changes ask again, and delivery needs separate
  approval.`
- decline effect `Skips only this change; no review record is created, and future reviews stay enabled.`

Local helper **normalize consent fixture CWD** `(t, payload []byte, root string) []byte`:
1. Lenient decode of `payload` into `{choices: [{invocation}]}`; Fatal `decode consent fixture: …`.
2. For each choice: `args = invocationArgs(invocation)`; find `--cwd` (Fatal `consent invocation repeats --cwd` on a
   second one); Fatal unless found, followed by a value, and that value equals `root`. Replace the value with `/repo`.
3. Rebuild: words `lsh`, `review`, then the args, each passed through `reviewTransitionShellWord`, joined by single
   spaces.
4. `json.Marshal` the original invocation string and the rebuilt one; replace every occurrence of the first encoding
   with the second in the working copy of the payload. Fatal `consent invocation not found in fixture payload` when
   nothing changed. Return the result.

### Test: `TestInvocationArgsParsesQuotedWindowsConsentFollowUp`

No setup. root = `C:\Users\Jane Doe\repo`. `invocationArgs("lsh review start --cwd '<root>' --contract " + V2)` equals
`["start", "--cwd", root, "--contract", V2]`.

### Test: `TestConsentFixtureNormalizationStripsRenderedWindowsCWDQuoting`

No setup. Payload = `json.Marshal(ReviewIntegrationConsentResult{Choices: [{Invocation: "lsh review start --cwd
'<root>' --contract " + V2}]})` with the same root. The normalized bytes contain `--cwd /repo` and do not contain
`--cwd '/repo'`.

### Test: `TestNegotiatedHighRiskStartWithRelayDeclarationEmitsBlockingConsentQuestion`

Deploy candidate; console buffer kept. Relay START for `review-consent-question`; `decodeConsentQuestion`.
1. `Validate()` nil.
2. `Schema` = consent/v3; `Contract` = V2; `Operation` = `review.start`; `Action` = `consent_required`; `Blocking`.
3. `RiskLevel` = `high`; `ChangedFiles` = 1; `ChangedLines` = 1; `TargetIdentity` starts with `sha256:`.
4. `Headline`, `Value` = common copy; `Reason` = `Review can help detect execution issues in these changes.` and
   does not contain `scripts/deploy.sh`; `RiskEvidence` joined by `\n` contains `shell scripting in
   scripts/deploy.sh`.
5. Exactly 2 choices: `[0]` = answer `granted`, label `Review this change`, grant effect; `[1]` = answer `declined`,
   label `Skip this time`, decline effect.
6. Every choice's `Invocation` contains `--consent <answer>`, `--target <TargetIdentity>`, `--contract V2` and
   `--lineage review-consent-question`; `Effect` non-empty; lowercased `Label + " " + Effect` contains none of `frozen
   candidate`, `lineage`, `receipt`, `grant scope`.
7. `OffPath.Command` = `lsh review mode disable`; `OffPath.Note` contains `for good`.
8. Lineage `review-consent-question` is absent; `RT.RDDConsentAsked(ctx, repo)` returns `false`, nil; the console
   buffer is empty.

### Test: `TestRelayedConsentMediumRiskKeepsBriefDecisionAndRiskContext`

Candidate `internal/app.go` = `package internal\n`. Relay START for `review-consent-medium-copy`; decode.
`RiskLevel` = `medium`; headline and value common; 2 choices with the grant and decline effects; `Reason` = `Review can
help detect regressions in these changes.` and does not contain `internal/app.go`; `RiskEvidence` non-empty and its
first entry contains `consolidated review`.

### Test: `TestRelayedConsentGrantRunsTheReviewAndIsReplaySafe`

Deploy candidate. Relay START for `review-consent-grant` → question: `Contract` = V2, `Schema` = consent/v3, `Agent` =
`claude-code`.
1. `grantArgs = invocationArgs(Choices[0].Invocation)`; `runConsentRelayStart(grantArgs)`, decode with
   `decodeNegotiatedReviewStart`: `Action` = `created`, `LineageID` = `review-consent-grant`, `RiskLevel` = `high`, 4
   lenses. `RDDConsentAsked` = false, nil.
2. Run `grantArgs` again: `Action` = `replayed`, same lineage.
3. `writeReviewStartCandidate(scripts/second.sh, "echo second\n", 0644)`; relay START for `review-consent-grant-next`:
   `Action` = `consent_required` and `TargetIdentity` ≠ the first question's.

### Test: `TestPriorCloneLatchCannotSuppressNegotiatedRelay`

Deploy candidate; `RT.RecordRDDConsentAsked(ctx, repo)` (Fatal on error). Relay START for `review-consent-prior-latch`:
`Action` = `consent_required`, `Contract` = V2.

### Test: `TestGlobalReviewModeEnabledPermitsButDoesNotGrantV2Consent`

`reviewModeHome` (not enabled home); repo; console stub. `RunReviewMode(["enable", "--cwd", repo, "--json"])` succeeds;
`decodeReviewModeResult(output).Status.Effective` = `on`. Deploy candidate. `status =
negotiatedStartStatusForContract(repo, V2, "--lineage", "review-consent-global-enabled")`; `args =
transitionStartArgs(repo, status)`; replace every element equal to `--consent=granted` with `--consent=relay`.
`runConsentRelayStart(args)` → question: `Action` = `consent_required` and `Blocking`.

### Test: `TestGlobalReviewModeOffRefusesBeforeV2Consent`

Deploy candidate. `status = negotiatedStartStatusForContract(repo, V2, "--lineage", "review-consent-global-off")`
(taken while ON). Then `RunReviewMode(["disable", "--cwd", repo, "--json"])` succeeds. `startArgs =
transitionStartArgs(repo, status)`; joined with spaces it does not contain `--agent=`. `RunReview(startArgs)` must
fail and its output must not contain `consent_required`.

### Test: `TestRelayedConsentDeclineIsScopedToTheCandidate`

Deploy candidate. `relayArgs` = bound relay args for `review-consent-decline`; question = decode of
`runConsentRelayStart(relayArgs)`.
1. `declineArgs = invocationArgs(Choices[1].Invocation)`; `first = runConsentRelayStart(declineArgs)`; strict decode
   into `ReviewFacadeStartResult`: `Action` = `declined`, `Consent` = `declined_this_candidate`, `TargetIdentity` =
   question's, `LineageID` = `""`, no selected lenses.
2. Lineage `review-consent-decline` absent; `RDDConsentAsked` = false, nil.
3. Running `declineArgs` again yields bytes identical to `first`.
4. `runConsentRelayStart(relayArgs)` again → question with `Action` = `consent_required` and the same
   `TargetIdentity`.

### Test: `TestNegotiatedStartWithoutConsentDeclarationKeepsTodaysEnvelope`

Deploy candidate; console buffer kept. `runConsentRelayStart(bound(["start", "--contract", V2, "--cwd", repo,
"--lineage", "review-undeclared"]))` (no `--consent`); `decodeNegotiatedReviewStart` (strict, so consent fields would
fail it): `Action` = `created`, 4 lenses; output text does not contain `consent`; console buffer empty.

### Test: `TestLowRiskStartWithRelayDeclarationProceedsWithoutQuestion`

Candidate `docs/notes.md` = `notes\n`; console buffer kept. `status = negotiatedStartStatusForContract(repo, V2,
"--lineage", "review-consent-low")`; `runConsentRelayStart(transitionStartArgs(repo, status))`; strict start decode:
`RiskLevel` = `low`, 0 lenses, `Action` = `closed`, `State` = `approved`. Console buffer empty.

### Test: `TestConsentDeclineOnLowRiskCandidateIsRefused`

Candidate `docs/notes.md` = `notes\n`. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage",
"review-consent-low-decline", "--consent", "declined"]))` must fail, and its **output** contains `nothing to decline`
and `rerun lsh review start without --consent`.

### Test: `TestConsentFlagRequiresNegotiatedContract`

`reviewModeHome`; repo; console stub; deploy candidate.
1. `RunReview(["start", "--cwd", repo, "--consent", "relay"])` fails and the **error** text contains `--contract`.
2. Reset the buffer; `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--consent", "sometimes"]))` fails
   and the **output** contains `relay, granted, or declined`.

### Test: `TestHeadlessSkipNoticeFollowsDefaultAndExplicitOn`

1. `reviewModeHome` (inherited ON); repo; console buffer A; deploy candidate. `RunReviewFacadeStart(["--cwd", repo,
   "--lineage", "review-provenance-default"])` succeeds; A contains `reviewConsentSkippedNotice`.
2. `reviewEnabledHome` (explicit ON, a new HOME); new repo; console buffer B; deploy candidate.
   `RunReviewFacadeStart(["--cwd", repo2, "--lineage", "review-provenance-explicit"])` succeeds; B contains the notice
   and does not contain `by default`.

### Test: `TestConsentQuestionMatchesVersionedFixture` (1 subtest)

Row `v2.1`: contract V2, fixture `v2/fixtures/consent-v3.fixture.json`, schema `v2/schemas/consent-v3.schema.json`
(both under `../../contracts/review-integration/`). In the subtest: `reviewEnabledHome`; repo; `root =
resolveReviewMutationRoot(context.Background(), repo)` (Fatal on error; this is the resolved path the CLI prints);
console stub; deploy candidate.
1. Relay START for lineage `review-consent-fixture`; decode; `Validate()` nil.
2. `normalized = normalize(output, root)`.
3. When env `LSH_CONSENT_FIXTURE_UPDATE` = `1`, write `normalized` to the fixture path (0644) first.
4. The fixture bytes equal `normalized` exactly.
5. Decode the schema file into a map: `$id` = `ReviewIntegrationConsentSchemaIDV3` and `additionalProperties` =
   `false`. Decode the fixture into a map; every fixture top-level key is in the schema's `required` list, and the
   `required` count equals the fixture key count.

The fixture today (keep unchanged; it is the contract) carries: schema consent/v3, contract V2, operation
`review.start`, action `consent_required`, agent `claude-code`, blocking true, target
`sha256:1e618375397e830588fe7662c77ae72d1dad3391d4cfa7da9116a5f0de5357fc`, projection workspace, risk high, 1 file, 1
line, the common copy, reason execution, evidence `[shell scripting in scripts/deploy.sh]`, two choices whose
invocations are `lsh review start --contract lsh.review-integration/v2 --cwd /repo --target <sha> --target-evidence
v1:current-changes:workspace:3e21a205dd9b55021aeae87965092623807e455f:556e838994d4e5669ffafda7b72226598bc38297:sha256:f4363e76f7523de89cc81d974f267bd3f3482eb102ee0a35f737cdd392ea6632
--projection workspace --lineage review-consent-fixture --consent granted|declined`, and `off_path` {note `To turn
reviews off for good, run 'lsh review mode disable'.`, command `lsh review mode disable`}. The byte match proves the
identity is deterministic for this exact repo content.

### Test: `TestV21ConsentInvocationMustMatchProviderOwnedRequest` (3 subtests)

No HOME setup. Read the fixture above, lenient decode into `ReviewIntegrationConsentResult` → `question`.
`base = reviewConsentFollowUpBase("/repo", question.TargetIdentity,
testTargetEvidenceFromInvocation(question.Choices[0].Invocation), question.Projection, "review-consent-fixture", "",
"", "reliability", "", false, false, V2, "", "", reviewIntendedUntrackedScope{})`.
`validateReviewConsentInvocations(question, base)` is nil.

Rows (each mutates a copy of the question with a fresh copy of `Choices`; only `Choices[0].Invocation` changes, by
replacing the first ` --consent granted` with the text shown); each must be rejected (non-nil):

| subtest | replacement for ` --consent granted` |
|---|---|
| `unexpected Claude agent` | ` --agent claude-code --consent granted` |
| `unexpected OpenCode agent` | ` --agent claude-code --consent granted` (same as above today; keep the row) |
| `duplicate unexpected agent` | ` --agent claude-code --agent claude-code --consent granted` |

---

## File 6: `review_start_evidence_e2e_test.go`

Direct legacy START evidence and hints, from review_start_evidence. None of these tests sets a HOME (TestMain
sandbox). Each uses `runLegacyFacadeStartForTest(t, ["--cwd", repo, "--lineage", L], &out)` (Fatal on error) and a
lenient `json.Unmarshal` into `ReviewFacadeStartResult` → `started`.

"Rebuild the assessment" (used twice): `builder = RT.SnapshotBuilder{Repo: repo}`; `intended =
builder.DiscoverUnignoredUntracked(ctx)`; `snapshot = builder.Build(ctx, RT.Target{Kind: current-changes, Projection:
workspace, IntendedUntracked: intended})`; `assessment = builder.AssessSnapshotRisk(ctx, snapshot)`. Fatal on errors.

### Test: `TestReviewFacadeStartHighRiskCarriesConsentEvidencePhrases`

Candidate `service-token.ts` = `export const token = 'candidate'\n`; lineage `evidence-high`.
1. `RiskLevel` = `high`; `RiskEvidence` deep-equals `["service credentials in service-token.ts"]`.
2. Rebuild the assessment; `RiskEvidence` deep-equals `reviewConsentEvidencePhrases(assessment.Reasons)`.
3. `prompt = reviewConsentPrompt(assessment)` contains `reviewConsentReason(assessment)` and does not contain
   `service-token.ts`.

### Test: `TestReviewFacadeStartMediumRiskCarriesConsentReason`

Candidate `view.go` = `package view\n\nconst label = "candidate"\n`; lineage `evidence-medium`.
1. `RiskLevel` = `medium`; `RiskEvidence` non-empty, `[0]` = `reviewConsentMediumReason`, and `RiskEvidence[1:]`
   deep-equals `["an executable change in view.go"]`.
2. Rebuild; prompt contains the reason and does not contain `view.go`.

### Test: `TestReviewFacadeStartDocsOnlyOmitsRiskEvidence`

`MkdirAll docs`; candidate `docs/guide.md` = `passive documentation\n`; lineage `evidence-docs`. `RiskLevel` = `low`;
the raw output decoded as a field map has no `risk_evidence` key.

### Test: `TestReviewFacadeStartEmptyCandidateHintsBaseRef`

Clean repo, no candidate; lineage `evidence-empty`. The legacy start succeeds; `ChangedFiles` = 0; `Hint` =
`reviewStartEmptyCandidateHint` and contains `--base-ref`.

### Test: `TestReviewFacadeStartNonEmptyCandidateWithoutLensesHasNoHint`

As the docs-only test with lineage `evidence-nonempty`: `RiskLevel` = `low`, `LensesRequired` false, no `hint` key.

### Test: `TestReviewFacadeStartLensesRequiredHintsNegotiatedContract`

Candidate `service-token.ts` as above; lineage `evidence-hint-contract`. `LensesRequired` true and lenses non-empty.
`Hint` contains `lsh review start --contract lsh.review-integration/v2 --target <started.TargetIdentity>
--target-evidence ` (note the trailing space; no `--agent` segment) and contains ` --projection <started.Projection>`.

---

## File 7: `review_start_context_e2e_test.go`

All 5 tests of review_start_context, with its local helpers.

Local helpers (names free):
1. **Assert frozen context** `(t, repo, result ReviewIntegrationStartResult)`: Fatal if `BaseTree`, `CandidateTree`
   is empty or `ChangedPathManifest` is nil. Load `result.LineageID`; `want =
   RT.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)`; `BaseTree`,
   `CandidateTree` equal and `*ChangedPathManifest` deep-equals `want.ChangedPathManifest`.
2. **Complete negotiated review** `(t, repo, started, clean bool)`: build `ReviewFacadeStartResult{LineageID:
   started.LineageID, TargetIdentity: started.RepositoryContext.TargetIdentity, SelectedLenses:
   started.SelectedLenses}`; for each order, findings = empty, except when `!clean` and this is the last order: one
   `facadeFinding{Location "tracked.txt:1", Severity "CRITICAL", Claim "candidate requires correction", ProofRefs
   ["tracked.txt:1 changed hunk"], EvidenceClass deterministic, CausalDisposition introduced}` (no ID);
   `captureCLIReviewerResultWithFindings(t, repo, that, order, findings, &bytes.Buffer{})`. When `clean`, load the
   store and `assertApprovedCompactAuthorityBurned(t, store, lineage)`.
3. **Force context failure** `(forced error) (restore func())`: replaces the seam
   `renderReviewStartFrozenCandidateContext` with one returning a zero `FrozenCandidateContext` and `forced`; the
   returned function restores the original.
4. **Large repository history** `(t, repo) (baseCommit, firstInventoryPath string)`:
   - Blobs via `git hash-object -w --stdin` with stdin: shared `package inventory\n`; base `package main\n\nfunc
     value() int { return 1 }\n`; candidate same with `return 2`.
   - 24,000 paths `inventory-%05d-<160 × "x">.go` (index 0..23999). Two `mktree -z` inputs, each listing every path
     as `100644 blob <shared>\t<path>\x00`, then `main.go` with the base blob (base tree) or candidate blob
     (candidate tree).
   - `commit-tree <baseTree> -m "large base tree"`; `commit-tree <candidateTree> -p <base> -m "tiny candidate"`;
     `update-ref HEAD <candidateCommit>` (index and workspace untouched).
   - `git ls-tree -r -z --name-only --full-tree <baseTree>` output must be **more than** `4 << 20` bytes (Fatal
     otherwise). Return the base commit and `paths[0]`.
5. **Git with stdin** `(t, repo, input []byte, args...) string`: `git -C <repo> <args>` with stdin = input, combined
   output; Fatal `git <args>: <err>: <output>` on failure.

### Test: `TestNegotiatedReviewStartContextIsFrozenWhileLegacyBytesStayPrivate`

Setup: `reviewEnabledHome`; repo; candidates `tracked.txt` = `private tracked candidate\n`, `private.txt` = `private
intended candidate\n` (declared, so staged). Lineage `review-start-private-context`.
1. Direct START `RunReview(["start", "--cwd", repo, "--lineage", lineage])` succeeds. Its bytes contain none of
   `candidate_diff`, `changed_path_manifest`, `private tracked candidate`, `private intended candidate`.
2. Strict decode into `ReviewFacadeStartResult`; re-encode with `encodeReviewJSON`; the bytes are identical to the
   output.
3. `replayed = runNegotiatedReviewStart(repo, lineage)`: `Action` = `replayed`. Assert frozen context.
4. `before` = state file bytes. Copy the manifest. `json.Marshal(replayed)` contains neither private content string.
   Manifest has exactly 2 entries: `[0].Path` = `private.txt`, `[1].Path` = `tracked.txt`, both with
   `IntendedUntracked` false.
5. Mutate: `writeReviewStartCandidate` `tracked.txt` = `mutated live workspace\n`, `private.txt` = `mutated private
   workspace\n`. Hostile attributes: file `<tmp>/hostile-attributes` = `*.txt binary\n`; a global config file
   `<tmp>/global.gitconfig` written with `git config --file <it> core.attributesFile <hostile>`; `t.Setenv
   GIT_CONFIG_GLOBAL=<it>`; repo-local `git config core.attributesFile <hostile>`; and `.git/info/attributes` =
   `*.txt binary\n`.
6. Bound negotiated START for the same lineage must fail. Failure: `Code` = `atomic_start_conflict`, `Phase` =
   `pre_native`, `MutationOutcome` = `not_started`, `AuthorityApplicability` = `current_target`, `RetrySafe` true,
   `Replayability` = `not_replayable`, `NextAction` = `correct_request`, `LineageID` = lineage. State file bytes equal
   `before`.

### Test: `TestNegotiatedReviewStartContextCoversCreatedReuseAndRecovery` (2 subtests)

`reviewEnabledHome` once.
1. `created and closed-review restart`: repo; `tracked.txt` = `candidate\n`; lineage `review-start-context-reuse`.
   `created = runNegotiatedReviewStart`: `Action` = `created`; assert frozen context; complete review (clean).
   `recreated = runNegotiatedReviewStart` same lineage: `Action` = `created`, same `BaseTree`, `CandidateTree`, and
   manifest deep-equal.
2. `recovery selection`: repo; `tracked.txt` = `candidate before escalation\n`; lineage
   `review-start-context-recovery`; created; complete review (not clean: last lens reports the CRITICAL finding).
   `before` = state bytes. Write `tracked.txt` = `replacement target after escalation\n`. Bound negotiated START same
   lineage must fail; the output validates against the v2 `failure.schema.json`; failure fields exactly as in the
   previous test's step 6 (with this lineage). State bytes unchanged.

### Test: `TestNegotiatedReviewStartLargeRepositoryUsesBoundedReferenceAdmission`

`reviewEnabledHome`, then `t.Skip` under `testing.Short()` (`uses real git commands and a repository tree larger than
4 MiB`). repo; `baseCommit, supportingPath = largeHistory(repo)`. Lineage `review-start-large-repository`.
1. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", lineage, "--base-ref", baseCommit]))`
   (binding adds `--committed-only`) succeeds; decode: `Action` = `created`, manifest non-nil with exactly one entry
   `main.go`.
2. Load the record; at least one selected lens. `result = admittedReviewerResultForTest(repo, record, lens0, 0)`.
   `input = <tmp>/reviewer.json`. Capture args: `--cwd <repo> --lineage <lineage> --target
   <record.State.InitialSnapshot.Identity> --lens <lens0> --order 0 --input <input>`.
3. Set `result.Findings` = one `facadeFinding{ID "R3-001", Location "main.go:1", Severity "CRITICAL", Claim
   "candidate failure", ProofRefs ["fabricated proof: missing-inventory.go:1"], EvidenceClass inferential,
   CausalDisposition behavior-activated}`; `writeReviewCLIJSON(input, result)`; `RunReviewCaptureResult` fails with an
   error containing `outside the frozen repository`.
4. Set `Findings` = empty slice and `Evidence` = `["supporting proof: <supportingPath>:1"]`; write; capture succeeds.

### Test: `TestNegotiatedReviewStartContextValidationDistinguishesMissingAndEmpty` (10 subtests)

`reviewEnabledHome`; repo; candidates `tracked.txt` = `candidate\n`, `z.txt` = `second candidate\n`; `valid =
runNegotiatedReviewStart(repo, "review-start-context-validation")`.

Each row copies `valid` (slices it mutates are copied first, never the original), applies the mutation, and requires
`Validate()` to return an error:

| subtest | mutation |
|---|---|
| `missing artifact subjects` | `ArtifactSubjects = nil` |
| `artifact subject mismatch` | first subject's `SubjectHash` = `sha256:` + 64 `0` |
| `missing base tree` | `BaseTree = ""` |
| `missing candidate tree` | `CandidateTree = ""` |
| `missing manifest` | `ChangedPathManifest = nil` |
| `manifest count mismatch` | manifest = pointer to an empty slice |
| `noncanonical manifest` | `[0].Path = "../outside.txt"` |
| `manifest order mismatch` | swap `[0]` and `[1]` |
| `manifest status flags mismatch` | `[0].Deleted = true` |
| `manifest mode mismatch` | `[0].OldMode = "invalid"` |

Then, on `valid` itself: manifest = pointer to empty slice, `LensesRequired` false, `RiskLevel` low, `SelectedLenses`
= `[]`, `ArtifactSubjects` = `[]`, `ChangedFiles` 0, `ChangedLines` 0, `CorrectionBudget` 0, `RiskReasons` =
`[{Code: non_executable_only}]`. `Validate()` must be nil (present-but-empty is valid).

### Test: `TestNegotiatedReviewStartContextFailureReportsTruthfulAuthorityProvenance` (2 subtests)

`reviewEnabledHome` once.
1. `new authority remains uncreated`: repo; `tracked.txt` = `candidate\n`; lineage `review-start-context-pre-native`;
   force context failure with `forced pre-native context failure` (restore at subtest cleanup). Bound negotiated START
   must fail. Failure: `Phase` = `pre_native`, `MutationOutcome` = `not_started`, `RetrySafe` false, `Replayability` =
   `manual_action_required`, `NextAction` = `stop`, `LineageID` = lineage. No authority.
2. `existing authority remains selected and unchanged`: repo; `tracked.txt` = `candidate\n`; direct START
   `RunReview(["start", "--cwd", repo, "--lineage", "review-start-context-existing"], io.Discard)` succeeds; `before` =
   its state bytes. Force failure with `forced existing-authority context failure`. Bound negotiated START for
   `review-start-context-attempt` fails: `Phase` = `pre_native`, `MutationOutcome` = `not_started`, `RetrySafe` false,
   `AuthorityApplicability` = `not_evaluated`, `Replayability` = `manual_action_required`, `NextAction` = `stop`,
   `RequiredInputs` empty, `LineageID` = `review-start-context-attempt`. The existing state bytes equal `before`;
   lineage `review-start-context-attempt` is absent.

---

## File 8: `review_start_refusal_e2e_test.go`

Empty-candidate and direct-route refusals: the 7 tests of review_start_empty_candidate, the 1 of
review_start_direct_route_refusal and `TestReviewFacadeStartBaseDiffRefusalReplaysFrozenSelector` from
review_start_evidence. Only the tests that say so call `reviewEnabledHome`.

### Test: `TestNegotiatedReviewStartRefusesEmptyCandidateWithoutAuthority`

Clean repo (no HOME setup). `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage",
"empty-candidate"]))` must fail. Decode; `assertReviewFailureMatchesPublishedSchema`. `Code` = `empty_candidate_scope`;
`Phase` = `preflight`; `MutationOutcome` = `not_started`; `RequiredInputs` = exactly `[base_ref]`; `NextAction` =
`correct_request`. No authority. If `reviewDefectReportDir(repo)` can be read, it holds zero entries (a missing
directory passes).

### Test: `TestNegotiatedEmptyCandidateRefusalNamesBaseRefWithoutDerivingIt`

Clean repo; lineage `empty-candidate-cause`; same call fails. `Cause` = `reviewStartEmptyCandidateHint`; contains
`--base-ref`; contains neither `HEAD~1` nor `HEAD^`.

### Test: `TestNegotiatedStartWithExplicitBaseRefOverCommittedWorkStillStarts`

`reviewEnabledHome`; repo; `writeReviewStartCandidate(tracked.txt, "second commit\n")`; `git add tracked.txt`;
`commit -qm second`. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "explicit-base-ref",
"--base-ref", "HEAD~1"]))` succeeds; decode; `ChangedFiles` ≠ 0.

### Test: `TestNegotiatedStartWithPendingChangesIsUnaffected`

`reviewEnabledHome`; repo; `tracked.txt` = `pending change\n`; `runNegotiatedReviewStart(repo, "pending-changes")`;
`ChangedFiles` ≠ 0.

### Test: `TestDirectReviewStartRefusesEmptyCandidateWithoutAuthority`

Clean repo. `RunReviewFacadeStart(["--cwd", repo, "--lineage", "unnegotiated-empty"])` fails; the error contains
`reviewStartEmptyCandidateHint` and `--base-ref`. No authority.

### Test: `TestNegotiatedReviewStartRefusesEmptyBaseDiffCandidate`

Clean repo. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "empty-base-diff", "--base-ref",
"HEAD"]))` fails; `Code` = `empty_candidate_scope`, `Phase` = `preflight`. No authority.

### Test: `TestDirectReviewStartRefusesEmptyBaseDiffCandidate`

Clean repo. `RunReviewFacadeStart(["--cwd", repo, "--lineage", "unnegotiated-empty-base-diff", "--base-ref",
"HEAD"])` fails; the error contains `reviewStartEmptyCandidateHint`. No authority.

### Test: `TestReviewFacadeStartDirectRouteRefusesUncompletableReview`

Clean repo (no HOME setup). `base = trim(rev-parse HEAD)`; `checkout -qb feature/change`; write `change.go` =
`package main\n\nfunc doSomething(x int) int {\n\tif x > 10 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n`; add;
`commit -qm "add a method"`. `RunReviewFacadeStart(["--cwd", repo, "--base-ref", base, "--committed-only=true"])`
fails; the error contains `lsh review start --contract`, `--base-ref`, `--committed-only` and `--consent relay`.
`RT.CompactAuthorityLeaves(ctx, repo)` returns no error and zero leaves.

### Test: `TestReviewFacadeStartBaseDiffRefusalReplaysFrozenSelector`

`reviewEnabledHome`; repo.
1. `writeReviewStartCandidate(dependency.go, "package dependency\n")`; `git add -- dependency.go`; `commit -m "feature
   dependency"`; `git branch feature-base`. `writeReviewStartCandidate(service-token.ts, "export const token =
   'candidate'\n")`; add; `commit -m "feature candidate"`. `baseTree = trim(rev-parse feature-base^{tree})`.
2. `RunReviewFacadeStart(["--cwd", repo, "--base-ref", "feature-base", "--committed-only"])` must fail; no authority;
   the error contains `--base-ref <baseTree> --committed-only` and does **not** contain `--base-ref feature-base`.
3. The error holds a command between the first pair of backticks (Fatal if none). Split it on whitespace; the first
   three words are `lsh review start`. `args = ["start", "--cwd", repo] + withoutReplayRuntimeIdentity(words[3:])`.
4. `RunReview(args)` succeeds; `decodeConsentQuestion`: `Action` = `consent_required`, 2 choices.
5. `RunReview(invocationArgs(Choices[0].Invocation))` succeeds; strict decode into `ReviewIntegrationStartResult`:
   `RepositoryContext` non-nil. Exactly one authority store exists.
6. `writeReviewStartCandidate(service-token.ts, "export const token = 'mutated'\n")`; add; `commit -m "mutate
   candidate"`. `RunReview(args)` (the same named continuation) must fail with failure `Code` =
   `stale_target_identity`; still exactly one store.

---

## Cross-file dependencies

Checked by compiling the package with the six originals replaced by empty `package cli` files
(`go test -c -o /dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users (kept
files, basenames without `_test.go`):

| Name and signature | Defined today in | Used by | Goes to |
|---|---|---|---|
| `writeReviewStartCandidate(t *testing.T, repo, path, contents string, mode os.FileMode)` | review_start_contract | 55: cli_regression, compat_authority_history, compat_consent_envelope, compat_published_schema, compat_status, review_artifact, review_assess, review_asset_provenance, review_atomic_start_integration, review_boundary_advancement, review_budget_before_consent, review_collect_argument_token, review_committed_base_diff_acknowledgement, review_committed_base_diff_correction, review_committed_correction, review_committed_correction_pinned_base, review_committed_range_base, review_correction_plan_request, review_correction_request_unavailable, review_correction_untracked_binding, review_cross_repository_lifecycle_root, review_decline_disabled_delivery, review_due_agreement, review_escalated_committed_scope, review_frozen_status, review_git_trust, review_inspect_candidate, review_intended_untracked, review_invalidate, review_last_event_closure, review_lens_context, review_lock_contention, review_low_risk_lifecycle, review_negotiated_stderr_silence, review_next_transition, review_next_transition_empty_candidate, review_next_transition_scope_recovery, review_next_transition_terminal, review_operation_contract, review_provider_role_materialize, review_recover_convergence, review_recover_self_derivation, review_repository_context, review_restricted_process_temp, review_runtime_budget, review_selector_transition, review_start_excluded_untracked_reentry, review_start_nested_worktree, review_start_status_continuation, review_start_target_evidence, review_start_transition, review_untracked_scope, review_v2_transition_schema, review_wrong_exits, testhelpers (K0) | File 1 |
| `writeUndeclaredWorkspaceFile(t *testing.T, repo, path, contents string, mode os.FileMode)` | review_start_contract | 10: compat_published_schema, review_committed_base_diff_correction, review_committed_correction_explicit_bound, review_correction_untracked_binding, review_frozen_status, review_intended_untracked, review_recovery_collect_binding, review_selector_transition, review_start_excluded_untracked_reentry, review_untracked_scope | File 1 |
| `boundNegotiatedStartArgs(t *testing.T, args []string) []string` | review_start_contract | 20: compat_consent_envelope, compat_published_schema, review_asset_provenance, review_atomic_start_integration, review_budget_before_consent, review_committed_correction, review_decline_disabled_delivery, review_lens_context, review_lock_contention, review_low_risk_lifecycle, review_negotiated_stderr_silence, review_repository_context, review_runtime_budget, review_start_nested_worktree, review_start_oversized_candidate, review_start_status_continuation, review_start_target_evidence, review_untracked_scope, review_v2_transition_schema, review_wrong_exits | File 1 |
| `runNegotiatedReviewStart(t *testing.T, repo, lineage string) ReviewIntegrationStartResult` | review_start_contract | 15: compat_published_schema, compat_status, review_collect_argument_token, review_correction_plan_request, review_correction_request_unavailable, review_git_trust, review_inspect_candidate, review_last_event_closure, review_lens_context, review_next_transition, review_repository_context, review_runtime_budget, review_start_status_continuation, review_v2_transition_schema, review_wrong_exits | File 1 |
| `runNegotiatedReviewStartWith(t *testing.T, repo, lineage string, extra ...string) ReviewIntegrationStartResult` | review_start_contract | 3: review_assess, review_committed_correction_pinned_base, review_last_event_closure | File 1 |
| `negotiatedReviewStartFailure(err error, output string) string` | review_start_contract | 4: review_committed_correction, review_recovery_collect_binding, review_start_status_continuation, review_wrong_exits | File 1 |
| `decodeNegotiatedReviewStart(t *testing.T, payload []byte) ReviewIntegrationStartResult` | review_start_contract | 16: review_asset_provenance, review_atomic_start_integration, review_committed_correction, review_correction_context_convergence, review_correction_untracked_binding, review_cross_repository_lifecycle_root, review_intended_untracked, review_last_event_closure, review_negotiated_stderr_silence, review_recovery_collect_binding, review_runtime_budget, review_start_nested_worktree, review_start_status_continuation, review_start_transition, review_untracked_scope, review_wrong_exits | File 1 |
| `reviewRecoveryAuthorization(lineage, revision, identity, actor, reason string) string` | review_start_contract | 2: review_recover_predecessor_base, review_recover_selector_replay | File 1 |
| `approvedWorkspaceOverlayRecoveryPredecessor(t *testing.T, lineage string) (string, reviewtransaction.CompactRecord)` | review_start_contract | 1: review_recover_self_derivation | File 1 |
| `runConsentRelayStart(t *testing.T, args []string) *bytes.Buffer` | review_consent_relay | 6: compat_consent_envelope, review_budget_before_consent, review_cross_repository_lifecycle_root, review_decline_disabled_delivery, review_negotiated_stderr_silence, review_start_target_evidence | File 1 |
| `decodeConsentQuestion(t *testing.T, payload []byte) ReviewIntegrationConsentResult` | review_consent_relay | 7: compat_consent_envelope, review_budget_before_consent, review_cross_repository_lifecycle_root, review_decline_disabled_delivery, review_last_event_closure, review_negotiated_stderr_silence, review_start_target_evidence | File 1 |
| `invocationArgs(t *testing.T, invocation string) []string` | review_consent_relay | 9: review_budget_before_consent, review_correction_untracked_binding, review_cross_repository_lifecycle_root, review_decline_disabled_delivery, review_escalated_committed_scope, review_last_event_closure, review_next_transition_terminal, review_start_target_evidence, review_status_start_convergence | File 1 |

No other declaration of the six files is used elsewhere. Local only (names free): `isReviewCLITrackedPath`,
`assertReviewStartNoBurnProjection`, `reviewStartOutputFields`, `reviewStartOutputString`,
`reviewStartOutputTargetIdentity`, `escalatedRecoveryProjectionFixture`, `recoveryProjectionArgs`,
`normalizeConsentFixtureCWD`, `assertNegotiatedStartFrozenContext`, `completeNegotiatedStartReview`,
`forceReviewStartContextFailure`, `installLargeReviewRepositoryHistory`, `runReviewCLIGitInput`.

Declarations these files use from other files: see "Shared dependencies". Hosts outside K0 and K6:
`review_legacy_start_test_helper` and `review_context_entrypoints` (helper files), K12 (`review_atomic_start_integration`,
`review_start_transition`, `review_start_target_evidence`) and K15 (`review_artifact`, `review_last_event_closure`).

**Test names cited elsewhere:** none. `git grep` of all 60 names outside the six files is empty. Inside the files,
comments cite `TestNegotiatedStartWithoutConsentDeclarationKeepsTodaysEnvelope`,
`TestReviewFacadeStartLensesRequiredHintsNegotiatedContract` (both K11) and `TestNegotiatedReviewStartMatchesVersionedFixture`
(not in this repository any more); none of these is a functional dependency.

## References to these files elsewhere in the repo

`git grep` of the six basenames as test-file names (excluding the production files `review_start_contract.go` and
`review_consent_contract.go`, which appear in `.refusal-ratchet-baseline.txt:108-138`, the `cli-r*.md` symbol tables,
`large-packages-partition.md:30` and `reviewtransaction-t*.md`):

- `docs/specs/go/test-triage.md:77` (the K11 row) and `docs/specs/go/test-triage.tsv` lines 183, 295, 296, 297, 298,
  299 (one per file).
- `docs/specs/go/tests-k0.md:388, 439, 448, 474, 527, 699, 700, 701, 703, 704, 705, 707` (K0 helper users and the
  note that `stageReviewStopHookCandidate` calls `writeReviewStartCandidate` from `review_start_contract_test.go`).
- `docs/specs/go/tests-k1.md:410, 639`; `tests-k2.md:72`; `tests-k3.md:82, 83`; `tests-k6.md:91, 97, 657, 1000, 1001,
  1004`; `tests-k10.md:123, 129` (host of the shared helpers; update to `review_start_fixtures_test.go`).
- `docs/specs/go/cli-r1a.md:1326` (glob `review_start_*_test.go`, still matches the new names), `:1327, 1328`;
  `cli-r2.md:1128, 1130, 1131, 1132, 1134`; `cli-r5.md:1124`.
- `docs/specs/prompts/go-embedded/lsh-odd-rules-literals.md:694`: lists `internal/cli/review_start_evidence_test.go:415`
  as an occurrence of the literal ` --committed-only` (the base-diff refusal test). It goes stale; the new location is
  in `review_start_refusal_e2e_test.go`.
- `bench/journeys_zero_delta.go:28`: code comment saying empty-candidate coverage lives in
  `internal/cli/review_start_empty_candidate_test.go`. Point it at `review_start_refusal_e2e_test.go`.

No Go code, script or build file reads these test files by path (the source scanners skip `_test.go`). The
path-based coupling is the data file `contracts/review-integration/v2/fixtures/consent-v3.fixture.json` (read and,
with `LSH_CONSENT_FIXTURE_UPDATE=1`, rewritten) plus the v1/v2 schema files read through
`compileWholePublishedReviewSchema` and `consent-v3.schema.json` read directly.

## Done criteria

1. The eight new files compile in package `cli` with the six originals deleted, and every kept file compiles
   unchanged (the twelve names above exist with the same signatures).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. `git diff --stat -- contracts` is empty (the consent fixture is not regenerated).
4. Counts: 60 test functions; 51 subtests = 3 (risk reasons) + 1 (dangerous sink) + 13 (large routing) + 2 (recover
   projection failures) + 2 + 2 (scope drift, exact replay) + 3 (invalid contracts) + 1 (consent fixture) + 3 (v2.1
   invocation) + 2 (context reuse/recovery) + 10 (context validation) + 2 (context failure) + 7 (consent reason);
   plus 4 malformed dangerous-sink rows in a non-subtest loop.
5. `TestNegotiatedReviewStartLargeRepositoryUsesBoundedReferenceAdmission` still skips under `-short`; nothing else
   does.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_atomic_start_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_target_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNegotiatedReviewStartMatchesVersionedFixture`.
