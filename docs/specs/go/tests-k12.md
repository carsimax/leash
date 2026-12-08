# K12: review START tests (part b) in internal/cli

Unit K12 rewrites, clean-room, eight inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K12). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive, and
the fourteen shared declarations listed under "Cross-file dependencies" must keep their exact names and signatures,
because kept files (and the K11 rewrite) call them.

**Snapshot.** Branch `feat/own-license-rewrite` at `0442108cf`. All 37 test functions in scope pass today, with 33
subtests (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`, about 32 s). None skips, none is parallel.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| review_atomic_start_integration | 421 | 9 (2 subtests) | 3 shared + 3 local | `review_start_transition_fixtures_test.go` (shared), `review_atomic_start_e2e_test.go` (9) |
| review_start_transition | 461 | 9 (28 subtests) | 5 shared + 2 local | `review_start_transition_fixtures_test.go` (shared), `review_start_transition_e2e_test.go` (9) |
| review_start_target_evidence | 443 | 10 | 1 shared + 3 local | `review_start_transition_fixtures_test.go` (shared), `review_target_evidence_e2e_test.go` (8), `review_target_evidence_rules_test.go` (2) |
| review_untracked_scope | 143 | 3 | 4 shared (3 constants, `startedChangedPathManifest`) + 2 local (one used by the reentry file too) | `review_start_transition_fixtures_test.go` (shared), `review_start_untracked_e2e_test.go` (3) |
| review_start_excluded_untracked_reentry | 73 | 1 | 0 (2 closures) | `review_start_untracked_e2e_test.go` (1) |
| review_start_status_continuation | 137 | 1 (3 subtests) | 1 shared | `review_start_transition_fixtures_test.go` (shared), `review_start_continuation_e2e_test.go` (1) |
| review_start_nested_worktree | 96 | 3 | 0 | `review_start_worktree_e2e_test.go` (3) |
| review_start_oversized_candidate | 105 | 1 | 2 local | `review_start_large_candidate_e2e_test.go` (1) |
| **total** | **1,879** | **37** | | 9 new files |

None of the nine names exists in `internal/cli` today, none is proposed in `tests-k11.md` (which proposes
`review_start_fixtures_test.go`, `review_start_e2e_test.go`, `review_recover_scope_e2e_test.go`,
`review_start_rules_test.go`, `review_consent_relay_e2e_test.go`, `review_start_evidence_e2e_test.go`,
`review_start_refusal_e2e_test.go`, `review_start_context_e2e_test.go`), and `git grep` of each stem is empty. Every
new file is `package cli` (internal: the tests touch unexported identifiers). The grouping is a proposal; any split is
fine as long as each test and helper lands exactly once.

**Names.** Keep every `Test…` name unchanged: one is cited by `docs/specs/prompts/core/review-ledger-contract.md:200`
(see "References"). Local helper names are free **except the fourteen shared declarations**; keep those with the
exact signature.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`; every check in these files is Fatal (none uses `t.Errorf`).
- `V2` means `ReviewIntegrationContractV2` = `lsh.review-integration/v2`.
- `RT.` abbreviates the `reviewtransaction` package (`github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`).
- `bound(args)` = `boundNegotiatedStartArgs(t, args)` (K11): appends `--target <live identity>`, `--projection
  workspace` when no projection was given, and `--committed-only` for a plain base diff.
- "Negotiated START" = `RunReview(bound(["start", "--contract", V2, "--cwd", repo, …]))`. "Direct START" =
  `RunReviewFacadeStart(args, w)` (args without the `start` word).
- "Strict decode" = `decodeStrictReviewJSON` (K0) or `decodeNegotiatedReviewStart` (K11) for a START result.
- "Load lineage `L`" means `RT.CompactAuthoritativeStore(context.Background(), repo, L)` then `store.Load()`.
- "No authority" means `RT.DiscoverCompactStores(context.Background(), repo)` returns no error (Fatal) and zero stores.
- "Workspace snapshot" means `RT.SnapshotBuilder{Repo: repo}.Build(context.Background(), RT.Target{Kind:
  current-changes, Projection: workspace, IntendedUntracked: []string{}})`, Fatal on error.
- A "corrupt sibling" `(version, lineage)` is the file `<reviewCLIAuthorityRoot(repo)>/<version>/<lineage>/review-state.json`
  with content `{\n` (0644; directory created 0755).
- `t.TempDir()` paths are used as given unless the spec says `canonicalReviewCLITempDir` (symlinks resolved).
- Tests that do not call `reviewEnabledHome`/`reviewModeHome` run under the package TestMain sandbox HOME
  (unconfigured, review mode inherits ON). Keep each test's HOME choice as stated.

### Production identifiers and values used

| Identifier | Value / meaning |
|---|---|
| `ReviewIntegrationStartSchema` = `ReviewIntegrationStartSchemaV4` | `lsh.review-integration.start/v4` |
| `reviewLastEventClosureSchema` | `lsh.review-last-event-closure/v1` |
| `reviewNextTransitionCollect` / `reviewNextTransitionStop` | `collect` / `stop` |
| `RT.AuthorityVersionCompact` | `compact-v2` |
| `RT.StateReviewing` / `StateApproved` | `reviewing` / `approved` |
| `RT.TargetApplicabilityCorrupted` | `corrupted` |
| `RT.TargetBaseWorkspaceOverlay`, `RT.TargetCurrentChanges` | `base-workspace-overlay`, `current-changes` |
| `RT.ProjectionWorkspace` / `ProjectionStaged` | `workspace` / `staged` |
| `reviewPreflightStaleTargetCode` | `stale_target_identity` |
| `reviewIntegrationInvalidRequestCode` | `invalid_request` |
| `ReviewMutationNotStarted` | `not_started` |
| `reviewStatusTargetSelectorsRequireContractReason` | `review status target selectors require --contract lsh.review-integration/v2` |
| `reviewConsentStaleMarkerSchema` | `lsh.review-consent-stale-marker/v1` |
| `reviewConsentModeGranted` | `granted` (type `reviewStartConsentMode`) |

Production functions the tests call directly (non-test files): `RunReview(args, stdout) error` (`review_facade.go`),
`RunReviewMode` (`review_mode.go`), `reviewAtomicStartLineage(ctx, root, targetIdentity) (string, error)`
(`review_start_lineage.go`), `reviewTransitionShellWord(token) string`, `reviewStatusTargetEvidenceToken(status)
string`, `reviewTokenizedTransitionArguments(args) []ReviewTransitionArgument`, `reviewStartArguments(status, lineage,
runtime model.AgentID, intended reviewIntendedUntrackedScope) []ReviewTransitionArgument`,
`reviewTransitionCommandLine(operation, args) string` (all `review_next_transition.go`), `validReviewGitTree(value)
bool` (`review_status_contract.go`; 40 or 64 lowercase hex), `reviewNegotiatedStartCommand(snapshot, runtimeAgent)
string`, `facadeProjection(projection)` (`review_facade.go`; empty → `workspace`), and from
`review_start_target_evidence.go`: `formatReviewTargetEvidence(snapshot) string` (token
`v1:<kind>:<projection>:<base_tree>:<candidate_tree>:<paths_digest>`), `parseReviewTargetEvidenceToken(token)
(reviewTargetEvidence, error)`, type `reviewTargetEvidence{Kind, Projection, BaseTree, CandidateTree, PathsDigest
string}` with method `identity() string`, `reviewTargetEvidenceDifferences(expected, actual) []string`,
`readReviewConsentStaleMarker(repo) (reviewConsentStaleMarker, bool, error)` (fields `Schema`,
`RefusedTargetIdentity`, `LastRefusedAt time.Time`), `reviewNegotiatedStaleTargetRefusal(targetIdentity,
evidenceToken, snapshot, consentMode, repo) error`; `*reviewIntegrationPreflightError` with method `classification()`
returning a reason with fields `Code`, `NextAction`, `RetrySafeFalse` (`review_operation_contract.go`);
`RT.IdentityForComponents(kind, projection, baseTree, candidateTree, pathsDigest) string`,
`RT.ResolveReviewRepositoryContext(ctx, repo, handle, RT.ReviewRepositoryContextBinding{LineageID, TargetIdentity,
Revision}) (string, error)`, `RT.SnapshotBuilder.IntendedUntrackedInventory(ctx) ([]string, digest string, error)`.
`ReviewTargetStatusResult` has the unexported field `intendedUntracked reviewIntendedUntrackedScope` (`{Inventory,
Intended []string; Digest string; NeedsSelection, Declared bool}`).

## Shared dependencies (defined elsewhere; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| TestMain | `protocol_probe_test.go` (kept helper) | Sandboxes HOME for the package. |
| `reviewEnabledHome(t) string`, `reviewModeHome(t) string`, `initReviewCLIRepo(t) string`, `runReviewCLIGit(t, repo, args...) string`, `reviewCLIAuthorityRoot(t, repo) string`, `decodeStrictReviewJSON(t, payload, target)`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `canonicalReviewCLITempDir(t) string`, `snapshotAuthorityTree(t, root) string` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md`. `initReviewCLIRepo`: one commit `base` with `tracked.txt` = `base\n`, identity `Test <test@example.com>`. `reviewModeHome`: fresh unconfigured HOME. `reviewEnabledHome`: fresh HOME, review mode explicitly ON. `reviewCLIAuthorityRoot` = `<git-common-dir>/lsh/review-transactions` (shared by linked worktrees). `canonicalReviewCLITempDir` = `EvalSymlinks(t.TempDir())`. `snapshotAuthorityTree` returns a string digest of every path and content under `root` (`""` when absent), so string equality means "unchanged". |
| `writeReviewStartCandidate`, `writeUndeclaredWorkspaceFile`, `boundNegotiatedStartArgs`, `decodeNegotiatedReviewStart`, `negotiatedReviewStartFailure`, `runNegotiatedReviewStart`, `runConsentRelayStart`, `decodeConsentQuestion`, `invocationArgs` | K11 (`review_start_fixtures_test.go` once K11 lands; today `review_start_contract_test.go` / `review_consent_relay_test.go`) | Specified in `tests-k11.md` "File 1". Key facts: `writeReviewStartCandidate(t, repo, path, contents, mode)` writes the file and, when Git did not know the path, `git add`s it (and `update-index --chmod=+x` when `mode&0111 != 0`); a known path is only rewritten, never staged. `writeUndeclaredWorkspaceFile` writes without any git command. `runNegotiatedReviewStart(t, repo, lineage)` is a bound negotiated START that must succeed and `Validate()`. `invocationArgs(t, invocation)` parses a printed `lsh review start …` line into args starting at `start`. |
| `RunReviewFacadeStart(args, w) error`, `RunReviewStatus(args, w) error` | `review_context_entrypoints_test.go` (kept helper) | Direct START and `review status` bound to `context.Background()`. |
| `startHighRiskCLIReview(t, repo) ReviewFacadeStartResult`, `captureCLIReviewerResult(t, repo, started ReviewFacadeStartResult, order int)` | `review_capture_result_lifecycle_test.go` (K16) | The first writes `internal/auth/session.go` (a token checker), `git add -A`, runs the legacy direct START with only `--cwd` (derived lineage) and Fatals unless risk is `high` with 4 lenses. The second runs `capture-result --preflight` then `capture-result` with a clean completed-inspection result for `SelectedLenses[order]` (uses `LineageID`, `TargetIdentity`, `SelectedLenses`). |
| `captureCleanCLIReviewerResult(t, repo, started ReviewFacadeStartResult, order int, stdout *bytes.Buffer)`, `assertApprovedCompactAuthorityBurned(t, store RT.CompactStore, lineage string)` | `review_last_event_closure_test.go` (K15) | The first captures a clean result for one lens, writing the capture output to `stdout`. The second acknowledges a pending approved acknowledgement if one exists, then requires `v2/<lineage>`, `effect-markers/v1/<lineage>` and `incidents/<lineage>` under the authority root to be absent. |
| `lensContextBlock(t, args []string, lens string) string` | `review_lens_context_test.go` (K16) | Runs `review lens-context` with the `--cwd`, `--repository-context`, `--lineage`, `--target`, `--expected-revision` values picked from `args` (first occurrence of each) plus `--lens <lens>`; returns stdout; Fatal on error. |

---

## File 1: `review_start_transition_fixtures_test.go` (shared helpers, no tests)

Holds the fourteen shared declarations (exact names and signatures):

1. **`atomicStartV2(t *testing.T, repo, lineage string) ReviewIntegrationStartResult`**: `t.Helper()`. Args
   `["start", "--contract", V2, "--cwd", repo]`, plus `"--lineage", lineage` only when `lineage != ""` (empty means
   the derived lineage). `RunReview(bound(args), &buf)`; on error Fatal `atomic START: <err>\n<output>`. Return
   `decodeNegotiatedReviewStart(t, buf)` (no `Validate` call).
2. **`atomicCompactStartStore(t *testing.T, repo, lineage string) reviewtransaction.CompactStore`**: returns
   `RT.CompactAuthoritativeStore(context.Background(), repo, lineage)`; Fatal on error. (Does not load.)
3. **`writeAtomicStartCorruptSibling(t *testing.T, repo, version, lineage string)`**: creates the corrupt sibling
   `(version, lineage)` (see Conventions); Fatal on error.
4. **`negotiatedStartStatusForContract(t *testing.T, repo, contract string, selectors ...string) ReviewTargetStatusResult`**:
   `t.Helper()`. Args `["status", "--contract", contract, "--next-transition", "--action-eligibility", "--cwd", repo]
   + selectors`; `RunReview` must succeed (Fatal with the error). Strict decode into `ReviewTargetStatusResult`.
   Fatal unless `NextTransition != nil`, `NextTransition.Execute != nil` and `Execute.Operation == "review.start"`.
   Fatal unless `Eligibility.AllowedActions` has exactly one entry whose `Action == "review.start"`. Return it.
5. **`transitionStartArgs(repo string, status ReviewTargetStatusResult) []string`**: pure (no `t`). Starts with
   `["start", "--cwd=" + repo]`, then, for each `status.NextTransition.Execute.Arguments` in order, appends
   `"--" + Name + "=" + Value`, except that the argument named `consent` gets the value `granted` (answering the
   relayed question as a human would). The transition's own `cwd` row is appended too (so `--cwd=` appears twice).
6. **`executeStartTransition(t *testing.T, repo string, status ReviewTargetStatusResult) ReviewIntegrationStartResult`**:
   `RunReview(transitionStartArgs(repo, status))` must succeed (Fatal with the error); return
   `decodeNegotiatedReviewStart` of the output.
7. **`startTransitionArgumentValue(t *testing.T, status ReviewTargetStatusResult, name string) string`**: returns the
   `Value` of the first `Execute.Arguments` entry whose `Name == name`; Fatal `START transition lacks "<name>"` when
   none.
8. **`negotiatedStartTarget(started ReviewIntegrationStartResult) string`**: pure. `started.TargetIdentity` when
   non-empty; else `started.RepositoryContext.TargetIdentity` when the context is non-nil; else `""`.
9. **`testTargetEvidenceFromInvocation(t *testing.T, invocation string) string`**: finds the first occurrence of
   ` --target-evidence ` (leading and trailing space); Fatal when absent. The token is the rest up to (excluding) the
   next space, or to the end. Fatal when the token is empty. Return it.
10. **`unrelatedCredentialPath`** (untyped string const) = `unrelated-credentials.env`.
11. **`unrelatedCredentialContents`** (untyped string const) = `EXAMPLE_API_TOKEN=synthetic-placeholder-value-0000\n`
    + `EXAMPLE_SECRET_KEY=synthetic-placeholder-value-1111\n` (two lines, each newline-terminated). Synthetic on
    purpose: credential-shaped for the risk classifier, never a real secret.
12. **`unrelatedCredentialMarker`** (untyped string const) = `synthetic-placeholder-value-0000`.
13. **`startedChangedPathManifest(t *testing.T, started ReviewIntegrationStartResult) []reviewtransaction.ChangedPathManifestEntry`**:
    Fatal `negotiated start published no changed path manifest` when `started.ChangedPathManifest == nil`; else
    returns `*started.ChangedPathManifest`.
14. **`startStatusContinuationExecution(t *testing.T, started ReviewIntegrationStartResult, wantSelectors []ReviewTransitionArgument) *ReviewTransitionExecution`**:
    asserts the shape every reviewing start/v4 continuation shares and returns `started.NextTransition.Execute`.
    All Fatal, in this order:
    1. `started.Schema == ReviewIntegrationStartSchemaV4` and `started.State == reviewing`.
    2. `NextTransition` non-nil, `Kind == "execute"`, `ReasonCode == "review_status_required"`, `Execute` non-nil,
       `Execute.Operation == "review.status"`.
    3. For each argument in order: `Name` is not `cwd` (no filesystem path); `Token == "--" + Name + "=" + Value`.
       Collect the tokens.
    4. `Execute.Command == "lsh review status " + strings.Join(tokens, " ")`.
    5. The first four argument names are, in order, `contract`, `next-transition`, `lineage`, `repository-context`.
    6. Their values: `[0]` = V2, `[1]` = `true`, `[2]` = `started.LineageID`; `started.RepositoryContext` is non-nil
       and `[3]` = `started.RepositoryContext.Handle`.
    7. `tokenized := reviewTokenizedTransitionArguments(wantSelectors)`; the last `len(tokenized)` arguments
       deep-equal `tokenized`.
    8. `Execute.SelectorArguments` is non-nil and `*SelectorArguments` deep-equals `tokenized`.
    9. `RepositoryContext` non-nil, `Execute.Binding.LineageID == started.LineageID`, `Binding.TargetIdentity ==
       RepositoryContext.TargetIdentity`, `Binding.Revision == RepositoryContext.Revision`.
    10. `Execute.Preconditions` is exactly `[{Name: "state", Value: "reviewing"}]` (struct equality, empty `Token`).

Two shared START helpers that are only used inside K12 may also live here (names free, but keeping them avoids churn):
**`runNegotiatedReviewStartExcludingUntracked(t, repo, lineage) ReviewIntegrationStartResult`**: `_, digest, err :=
RT.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())` (Fatal on error);
`RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", lineage, "--untracked-scope=exclude",
"--expected-untracked-inventory=" + digest]))` must succeed (Fatal with the error); return
`decodeNegotiatedReviewStart`. Users: `review_untracked_scope`, `review_start_excluded_untracked_reentry` (both K12).

---

## File 2: `review_atomic_start_e2e_test.go` (from review_atomic_start_integration)

Local helpers (names free):
- **documentation candidate** `(t, repo)`: `writeReviewStartCandidate(t, repo, "docs/atomic-start.md", <129 ×
  "ordinary documentation line\n">, 0o755)` (note mode 0755: the file is staged and marked executable).
- **assert repository context** `(t, wantRoot, started ReviewIntegrationStartResult)`: Fatal unless `started.Schema ==
  ReviewIntegrationStartSchema` and `RepositoryContext != nil`. Write the corrupt sibling `("v3", started.LineageID)`
  under `wantRoot`. `RT.ResolveReviewRepositoryContext(context.Background(), wantRoot, RepositoryContext.Handle,
  {LineageID: started.LineageID, TargetIdentity: RepositoryContext.TargetIdentity, Revision:
  RepositoryContext.Revision})` must succeed, and `filepath.Clean(resolved) == filepath.Clean(wantRoot)`.
- **status start lineage** `(t, repo) (string, []byte)`: `RunReview(["status", "--contract", V2, "--next-transition",
  "--cwd", repo])` must succeed; strict decode into `ReviewTargetStatusResult`; Fatal unless `NextTransition`,
  `Execute` non-nil and `Execute.Operation == "review.start"`. Return `Execute.Binding.LineageID` and the raw output
  bytes.

### Test: `TestAtomicStartIgnoresSiblingAuthorityAcrossVersions`

Rule: START creates compact (v2) authority even when v1/v3 siblings of the same lineage are corrupt, and ignores
unrelated corrupt siblings.

1. `reviewEnabledHome`; repo; documentation candidate.
2. Corrupt siblings `("v1", "shared-lineage")`, `("v3", "shared-lineage")`.
3. `started = atomicStartV2(repo, "shared-lineage")`; load its store (via `atomicCompactStartStore`): load succeeds;
   `State.InitialAtomicStart` non-nil; its `WorktreeIdentity` non-empty.
4. Corrupt siblings `("v1", "corrupt-v1")`, `("v2", "corrupt-v2")`, `("v3", "corrupt-v3")`.
5. `unrelated = atomicStartV2(repo, "atomic-target")`; loading `unrelated.LineageID` succeeds.

### Test: `TestOrdinaryCompactLifecycleIgnoresHistoricalSiblings`

1. `reviewEnabledHome`; repo; `started = startHighRiskCLIReview(repo)` (4 lenses).
2. Corrupt siblings `("v1", started.LineageID)` and `("v3", started.LineageID)`.
3. `RunReview(["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage", started.LineageID])`
   succeeds; strict decode. Assert: `Authority` non-nil, `Authority.Version == "compact-v2"`, `Authority.State ==
   reviewing`, `NextTransition` non-nil, `Kind == "collect"`, `ReasonCode == "reviewer_results_required"`.
4. `captureCLIReviewerResult(repo, started, order)` for orders `0 … len(lenses)-2`; then
   `captureCleanCLIReviewerResult(repo, started, last, &buf)`; strict decode `buf` into `reviewLastEventClosureResult`:
   `Schema == "lsh.review-last-event-closure/v1"`, `Operation == "review/capture-result"`, `LineageID ==
   started.LineageID`, `State == approved`.
5. `assertApprovedCompactAuthorityBurned(atomicCompactStartStore(repo, started.LineageID), started.LineageID)`.

### Test: `TestAtomicStartPlainRouteAlwaysCreatesCompact`

1. `reviewEnabledHome`; repo; documentation candidate.
2. `RunReviewFacadeStart(["--cwd", repo, "--lineage", "plain-compact"])` succeeds (Fatal on error); strict decode into
   `ReviewFacadeStartResult`: `Operation == "review/start"`, `Action == "created"`, `LineageID == "plain-compact"`,
   `State == reviewing`.
3. Loading `plain-compact` succeeds.
4. `os.Stat(<repo>/.git/lsh/review-transactions/v1)` fails with `errors.Is(err, os.ErrNotExist)` (no legacy v1
   authority).

### Test: `TestAtomicStartLinkedWorktreesAreIndependentAndReplayExactly`

1. `reviewEnabledHome`; repo; `linked = <canonicalReviewCLITempDir>/linked`; `git worktree add --detach <linked>
   HEAD`. In both `repo` and `linked`, plain `os.WriteFile(tracked.txt, "same overlapping candidate\n", 0644)`.
2. `first = atomicStartV2(repo, "")`, `second = atomicStartV2(linked, "")`.
3. Both `Action == "created"`; `first.LineageID != second.LineageID`; both `RepositoryContext` non-nil.
4. Load `first` via `repo` and `second` via `linked` (Fatal on error). Both `State.InitialAtomicStart` non-nil; their
   `WorktreeIdentity` differ.
5. Assert repository context `(repo, first)` and `(linked, second)` (each resolves to its own worktree root).
6. `before` = bytes of first store's `StatePath()`; `replayed = atomicStartV2(repo, "")`; `after` = same bytes.
   `replayed.Action == "replayed"`, `replayed.LineageID == first.LineageID`, `before == after` (byte-equal).

### Test: `TestAtomicStartBurnRecreateAndCrossWorktreeConflictStayScoped`

1. `reviewEnabledHome`; repo; `linked` as above (`canonicalReviewCLITempDir`, `worktree add --detach`). Documentation
   candidate in both roots.
2. `first = atomicStartV2(repo, "")`, `second = atomicStartV2(linked, "")`; stores `firstStore` (repo, first) and
   `secondStore` (linked, second). Fatal unless `first.RepositoryContext` non-nil.
3. `firstCapture = ReviewFacadeStartResult{LineageID: first.LineageID, TargetIdentity:
   first.RepositoryContext.TargetIdentity, SelectedLenses: first.SelectedLenses}`. **When** it has at least one lens:
   `captureCLIReviewerResult(repo, firstCapture, order)` for orders `0 … n-2`, then `captureCleanCLIReviewerResult`
   for the last into a buffer; strict decode as `reviewLastEventClosureResult` with the same four assertions as in
   the previous lifecycle test (`LineageID == first.LineageID`, `State == approved`).
4. `assertApprovedCompactAuthorityBurned(firstStore, first.LineageID)`.
5. `secondStore.Load()` succeeds and `State.State == reviewing` (the sibling worktree's authority is untouched).
6. `recreated = atomicStartV2(repo, first.LineageID)`: `Action == "created"`, `LineageID == first.LineageID`;
   `firstStore.Load()` succeeds.
7. `before` = bytes of `secondStore.StatePath()`. `RunReview(bound(["start", "--contract", V2, "--cwd", repo,
   "--lineage", second.LineageID]))` **must fail** (the explicit lineage belongs to the other worktree). `after` =
   same bytes; `before == after`.

### Test: `TestAtomicStartStatusLineageIsPureAndStableBeforeExecution`

1. `reviewEnabledHome`; repo; documentation candidate. Corrupt siblings `("v1", "unrelated-corrupt-v1")`, `("v2",
   "unrelated-corrupt-v2")`, `("v3", "unrelated-corrupt-v3")`.
2. `before = snapshotAuthorityTree(reviewCLIAuthorityRoot(repo))`.
3. `(first, firstOut)` and `(second, secondOut)` = status start lineage twice.
4. `after = snapshotAuthorityTree(…)`.
5. Assert `first != ""` and `first == second`; `firstOut` byte-equals `secondOut`; `before == after` (STATUS mutates
   no authority storage).

### Test: `TestAtomicStatusSelectorlessIgnoresCorruptAuthorityButExplicitLineageReportsIt`

Rule: selectorless STATUS stays bound to the fresh candidate and neither reads nor mutates unrelated corrupt
authority; naming the corrupt lineage explicitly reports it.

1. `reviewEnabledHome`; repo; documentation candidate.
2. `(_, fresh)` = status start lineage.
3. Corrupt sibling `("v2", "selectorless-status-corrupt")`; `before` = bytes of
   `<authority root>/v2/selectorless-status-corrupt/review-state.json`.
4. `(_, selectorless)` = status start lineage again; it byte-equals `fresh`. The corrupt file's bytes still equal
   `before`.
5. `RunReview(["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage",
   "selectorless-status-corrupt"])` **succeeds**; strict decode. `Applicability == "corrupted"`, `NextTransition`
   non-nil, `Kind == "stop"`, `ReasonCode == "corrupted_or_unverifiable_authority"`.

### Test: `TestAtomicStartExplicitStatusCollectsCompactMediumAndHighLenses` (2 subtests)

Each subtest: `reviewEnabledHome` (inside the subtest); repo; `writeReviewStartCandidate(path, contents, 0o644)`;
`started = atomicStartV2(repo, "compact-status-<name>")`; `len(started.SelectedLenses) == wantLenses`. Then
`RunReview(["status", "--contract", V2, "--next-transition", "--cwd", repo, "--lineage", started.LineageID])`
succeeds; strict decode: `Authority` non-nil with `State == reviewing`; `NextTransition` non-nil, `Kind == "collect"`,
`ReasonCode == "reviewer_results_required"`, `len(NextTransition.Collect.Inputs) == wantLenses`.

| subtest | path | contents | wantLenses |
|---|---|---|---:|
| `medium` | `internal/atomic.go` | `package atomic\n` | 1 |
| `high` | `scripts/atomic.sh` | `#!/bin/sh\necho atomic\n` | 4 |

### Test: `TestAtomicStartDisabledPersistsNothing`

1. `reviewModeHome`; repo; documentation candidate.
2. `RunReviewMode(["disable", "--scope", "global", "--cwd", repo], &bytes.Buffer{})` succeeds.
3. `RunReviewFacadeStart(["--cwd", repo, "--lineage", "disabled-compact-start"])` **must fail**.
4. `atomicCompactStartStore(repo, "disabled-compact-start").Load()` fails with `errors.Is(err, os.ErrNotExist)`.

---

## File 3: `review_start_transition_e2e_test.go` (from review_start_transition)

Local helpers (names free):
- **negotiated start status** `(t, repo, selectors...)` = `negotiatedStartStatusForContract(t, repo, V2, selectors...)`.
- **assert start transition** `(t, status, names []string)`: the list of `Execute.Arguments[i].Name` deep-equals
  `names` (exact order), `Execute.Preconditions` has exactly one entry equal to `{Name: "target_identity", Value:
  status.TargetIdentity}` (empty `Token`); and no argument is named `base-tree` (Fatal `START transition emitted
  unsupported base-tree`).

Argument-name lists used below:
- `WS` = `[cwd, contract, target, target-evidence, projection, lineage, consent]`
- `BD` = `[cwd, contract, target, target-evidence, projection, base-ref, committed-only, lineage, consent]`
- `OV` = `[cwd, contract, target, target-evidence, projection, base-ref, workspace-overlay, lineage, consent]`

### Test: `TestNegotiatedStatusStartLineageSelection` (3 subtests)

Each subtest: `reviewEnabledHome`; repo; `writeReviewStartCandidate(tracked.txt, "candidate\n", 0o644)`. Selectors:
`--lineage <lineage>` when set, then `--recovery-successor-lineage <successor>` when set. `status = negotiated start
status(selectors)`. `got = startTransitionArgumentValue(status, "lineage")`. `derived = reviewAtomicStartLineage(
t.Context(), repo, status.TargetIdentity)` (Fatal on error). Expected `want` = `derived`, except when `wantExact`:
the successor if set, else the lineage. Assert `got == want` and `Execute.Binding.LineageID == want`. Then
`started = executeStartTransition(repo, status)`: `started.LineageID == want` and `negotiatedStartTarget(started) ==
status.TargetIdentity`.

| subtest | lineage | successor | wantExact |
|---|---|---|---|
| `explicit free lineage` | `status-start-free` | | true |
| `free recovery successor` | `status-start-predecessor` | `status-start-successor` | true (want = successor) |
| `no explicit lineage` | | | false (want = derived) |

### Test: `TestStatusStartTransitionPreservesFrozenTarget` (4 subtests)

`reviewEnabledHome` once, before the subtests.

1. `workspace and explicit lineage`: repo; candidate `tracked.txt` = `workspace\n`; status with `--lineage
   status-start-workspace`; assert transition `WS`; execute: `negotiatedStartTarget(started) == status.TargetIdentity`
   and `started.LineageID == "status-start-workspace"`.
2. `symbolic base movement`: repo; `git branch moving-base HEAD`; `writeReviewStartCandidate(tracked.txt,
   "committed\n")` (known path: only rewritten); `git add tracked.txt`; `git commit -qm candidate`. Status with
   `--base-ref moving-base --committed-only`; assert transition `BD`; argument `committed-only` value = `true`;
   argument `base-ref` value = `status.Projection.BaseTree` (the resolved tree, not the branch name). Then `git
   update-ref refs/heads/moving-base HEAD` (the branch moves). Execute: `negotiatedStartTarget(started) ==
   status.TargetIdentity`.
3. `workspace overlay`: repo; `base = trim(git rev-parse HEAD^{tree})`; candidate `committed.txt` = `committed\n`
   (staged by the helper), `git add committed.txt`, `git commit -qm candidate`; candidate `tracked.txt` =
   `overlay\n` (unstaged). Status with `--base-tree <base> --workspace-overlay`; assert transition `OV`; execute:
   `started.TargetIdentity == status.TargetIdentity` and `started.TargetMode == base-workspace-overlay`.
4. `staged unborn`: `repo = t.TempDir()`; `git init -q`; `git config user.email test@example.com`; `git config
   user.name Test` (no commit). Candidate `first.txt` = `first\n`; `git add first.txt`. Status with `--projection
   staged`; assert transition `WS`; execute: `negotiatedStartTarget(started) == status.TargetIdentity` and
   `started.Projection == staged`.

### Test: `TestNegotiatedStatusStartReplayCanonicalBaseDiffStaged`

`reviewEnabledHome`; repo; candidate `tracked.txt` = `committed\n`; `git add tracked.txt`; `git commit -qm
candidate`. Status with `--base-ref HEAD~1 --committed-only --projection staged`.
1. `status.Projection.Projection == workspace` (committed-only canonicalizes the staged request).
2. Assert transition `BD`; argument `projection` value = `workspace`.
3. Execute: `negotiatedStartTarget(started) == status.TargetIdentity`.

### Test: `TestNegotiatedStatusInterpretsCommittedOnlyValue` (5 subtests)

`reviewEnabledHome`; repo (clean, no candidate). Three table rows, each `RunReviewStatus(args, io.Discard)`: when
`want` is empty the call must succeed; otherwise it must fail with an error containing `want`.

| subtest | args | want |
|---|---|---|
| `true without base` | `--contract V2 --next-transition --cwd <repo> --committed-only` | `--committed-only requires --base-ref` |
| `false without base` | `--contract V2 --next-transition --cwd <repo> --committed-only=false` | (success) |
| `false without contract` | `--cwd <repo> --committed-only=false` | `reviewStatusTargetSelectorsRequireContractReason` |

Two more subtests:
- `omitted with base preserves compatibility`: `RunReviewStatus(["--contract", V2, "--next-transition", "--cwd",
  repo, "--base-ref", "HEAD"])` succeeds.
- `false with base refuses like START`: `RunReviewStatus([… same …, "--base-ref", "HEAD", "--committed-only=false"])`
  fails; and `RunReviewFacadeStart(["--contract", V2, "--cwd", repo, "--target", "sha256:" + 64×"0", "--projection",
  "workspace", "--base-ref", "HEAD", "--committed-only=false"])` fails.

### Test: `TestNegotiatedV2FreshStatusIncludesExactConsentRelay`

`reviewEnabledHome`; repo; candidate `scripts/deploy.sh` = `echo deploy\n` (0644).
1. `status = negotiatedStartStatusForContract(repo, V2, "--lineage", "status-v2-consent-relay")`; assert transition
   `WS`.
2. The last argument equals exactly `{Name: "consent", Value: "relay", Token: "--consent=relay"}`.
3. `Execute.Command` equals exactly: `lsh review start` + ` ` + `reviewTransitionShellWord("--cwd=" + repo)` +
   ` --contract=lsh.review-integration/v2` + ` --target=<status.TargetIdentity>` + ` --target-evidence=` +
   `reviewStatusTargetEvidenceToken(status)` + ` --projection=workspace` + ` --lineage=status-v2-consent-relay` +
   ` --consent=relay`.
4. `status.Validate()` is nil.
5. Copy the status, its `NextTransition` and `Execute` (shallow copies; `Arguments` re-sliced into a fresh slice
   without the last element, i.e. without consent). `invalid.Validate()` must fail.

### Test: `TestNegotiatedStartRejectsIncompleteBindingsWithoutAuthority` (16 subtests)

`reviewEnabledHome`; repo; candidate `tracked.txt` = `candidate\n`; `status = negotiated start status()` (no
selectors). `valid` = `[v0 "--contract=lsh.review-integration/v2", v1 "--cwd=<repo>", v2 "--target=<status.TargetIdentity>",
v3 "--projection=workspace", v4 "--lineage=invalid-start-binding"]`; `other = "sha256:" + 64×"0"`.

Each table row: `RunReviewFacadeStart(args, io.Discard)` must fail; when `want` is set the error contains it; then no
authority.

| subtest | args | want |
|---|---|---|
| `missing target` | v0 v1 v3 v4 | |
| `missing contract` | v1 v2 v3 v4 | |
| `missing projection` | v0 v1 v2 v4 | |
| `mixed contract aliases` | `-contract=unsupported` then v0…v4 | `repeats --contract` |
| `mixed target aliases` | v0…v4, `-target=<other>` | `repeats --target` |
| `mixed projection aliases` | v0…v4, `-projection=staged` | `repeats --projection` |
| `mixed lineage aliases` | v0…v4, `-lineage=other-lineage` | `repeats --lineage` |
| `mixed base-ref aliases` | v0…v4, `--base-ref=HEAD`, `-base-ref=HEAD^` | `repeats --base-ref` |
| `mixed committed-only aliases` | v0…v4, `--committed-only=true`, `-committed-only=false` | `repeats --committed-only` |
| `mixed workspace-overlay aliases` | v0…v4, `--workspace-overlay=true`, `-workspace-overlay=false` | `repeats --workspace-overlay` |
| `malformed target` | v0 v1 `--target=not-a-target` v3 v4 | |
| `malformed lineage` | v0 v1 v2 v3 `--lineage=Not_Canonical` | |
| `mismatched target` | v0 v1 `--target=<other>` v3 v4 | |
| `partial base diff` | v0…v4, `--base-ref=HEAD` | |
| `partial overlay` | v0…v4, `--workspace-overlay` | |

Extra subtest `failure envelope preserves lineage`: `RunReview(["start"] + valid + ["-target=<other>"])` must fail;
`decodeReviewIntegrationFailure(output)`: `LineageID == "invalid-start-binding"`, `MutationOutcome == not_started`.

### Test: `TestLegacyStartPreservesDuplicateNonBindingFlags`

`reviewEnabledHome`; repo; candidate `tracked.txt` = `candidate\n`. `RunReviewFacadeStart(["--cwd", repo, "--cwd",
repo, "--policy=", "--policy=", "--focus=risk", "--focus=reliability", "--trace=", "--trace=", "--lineage",
"legacy-duplicate-flags"], io.Discard)` succeeds (repeated non-binding flags stay accepted on the direct route).

### Test: `TestNegotiatedStartRevalidatesFrozenTargetBeforeCreate`

Rule: START rebuilds the live target after rendering the frozen context and refuses, before creating authority, when
it drifted.

1. `reviewEnabledHome`; repo; candidate `tracked.txt` = `candidate\n`; `status = negotiated start status("--lineage",
   "start-live-revalidation")`.
2. `before = snapshotAuthorityTree(reviewCLIAuthorityRoot(repo))`.
3. Swap the seam `renderReviewStartFrozenCandidateContext` (restore in `t.Cleanup`) with a wrapper that calls the
   original and, when it succeeded, writes `<repo>/tracked.txt` = `drifted\n` (0644), returning the original result
   (or the write error).
4. `RunReview(transitionStartArgs(repo, status))` **must fail**. `decodeReviewIntegrationFailure`: `Phase ==
   "preflight"`, `Code == "stale_target_identity"`, `MutationOutcome == not_started`, `AuthorityApplicability ==
   "not_evaluated"`.
5. `snapshotAuthorityTree(…)` equals `before`.

### Test: `TestStatusRejectsNonCanonicalStartTransition`

`reviewEnabledHome`; repo; candidate `tracked.txt` = `candidate\n`; `valid = negotiated start status()`.
1. For each mutation below, build `invalid` as a copy of `valid` whose `NextTransition` and `Execute` are copies and
   whose `Arguments` and `Preconditions` are fresh slice copies (so `valid` is never touched); apply the mutation;
   `invalid.Validate()` must fail. Mutations, in order:
   - drop the first argument (`Arguments[1:]`);
   - append `{Name: "base-tree", Value: valid.Projection.BaseTree}` (no token);
   - set `Preconditions[0].Value = "sha256:" + 64×"0"`.
2. Set `valid.intendedUntracked = reviewIntendedUntrackedScope{Declared: true, Digest: "untracked", Intended:
   ["note--cwd.txt"]}`.
3. `lineage = reviewAtomicStartLineage(context.Background(), repo, valid.TargetIdentity)` (Fatal on error).
   `Execute.Binding.LineageID == lineage` and `Binding.TargetIdentity == valid.TargetIdentity`.
4. Rebuild in place: `Execute.Arguments = reviewTokenizedTransitionArguments(reviewStartArguments(valid, lineage, "",
   valid.intendedUntracked))`; `Execute.Command = reviewTransitionCommandLine(Execute.Operation, Execute.Arguments)`.
   `valid.Validate()` must be nil (a value containing `--cwd`, here `note--cwd.txt`, is not mistaken for a flag).

---

## File 4: `review_target_evidence_e2e_test.go` (from review_start_target_evidence, 8 tests)

Rule family (issue #4494): the consent answer re-enters negotiated START, which rebuilds the live snapshot. The
negotiated evidence token travels beside the identity hash; a stale refusal decomposes the mismatch into a truthful
cause; `next_action` branches between re-derive and stop.

Local helpers (names free):
- **relay setup** `(t) (repo string, question ReviewIntegrationConsentResult)`: `reviewEnabledHome`; repo;
  `writeReviewStartCandidate(scripts/deploy.sh, "echo deploy\n", 0o755)`; `runConsentRelayStart(bound(["start",
  "--contract", V2, "--cwd", repo, "--lineage", "review-target-evidence", "--consent", "relay"]))`;
  `decodeConsentQuestion` of its bytes. `Choices[0]` is the grant, `Choices[1]` the decline.
- **strip flag** `(t, invocation, flag) string`: find ` <flag> ` (spaces both sides); when absent return the
  invocation unchanged; otherwise remove the flag and its value: result = text before the match + the rest after the
  value starting at the space that ends the value (or nothing when the value runs to the end).
- **decode failure map** `(t, payload) map[string]any`: lenient `json.Unmarshal`; Fatal on error.
- "Mover": `writeReviewStartCandidate(scripts/second.sh, "echo more\n", 0o755)` (a concurrent write, staged).

### Test: `TestReviewConsentAnswerNamesMovedCandidate`

1. Relay setup. `granted = Choices[0].Invocation`; `token = testTargetEvidenceFromInvocation(granted)`. `declined =
   Choices[1].Invocation` contains ` --target-evidence <token> ` (spaces both sides).
2. Mover.
3. `RunReview(invocationArgs(granted))` **must fail**. Decode failure map:
   - `code` = `stale_target_identity`; `next_action` = `review.status`; `retry_safe` = `true` (JSON bool);
   - `cause` (string) contains `moved between negotiation and answer`;
   - `context` is an object; `context.target_drift` is an object; `target_drift.expected` and `.actual` are objects;
   - `strings.SplitN(token, ":", 6)` has 6 parts; `expected.candidate_tree` = part 4 (0-based);
     `actual.candidate_tree` ≠ `expected.candidate_tree`;
   - `target_drift.differing_components` (array) contains `candidate_tree`.

### Test: `TestReviewStaleWithoutTargetEvidenceKeepsLegacyEnvelope`

Relay setup; `granted` = strip flag(`Choices[0].Invocation`, `--target-evidence`); mover. `RunReview(invocationArgs(
granted))` must fail. Failure map: `code` = `stale_target_identity`; `cause` = exactly `review start target does not
match the freshly built snapshot`; key `context` absent.

### Test: `TestReviewStartRejectsTargetEvidenceIdentityMismatch`

`reviewEnabledHome`; repo; `writeReviewStartCandidate(scripts/deploy.sh, "echo deploy\n", 0o755)`; workspace
snapshot; `token = formatReviewTargetEvidence(snapshot)`; `tampered = "sha256:" + 64×"b"`. `RunReview(["start",
"--contract", V2, "--cwd", repo, "--lineage", "review-target-evidence", "--target", tampered, "--projection",
"workspace", "--target-evidence", token, "--consent", "relay"])` (not bound) must fail. Failure map: `code` =
`invalid_request`; `cause` contains `--target-evidence`.

### Test: `TestReviewStartRejectsMalformedTargetEvidence`

Same setup and snapshot. Args as above but `--target <snapshot.Identity>` and `--target-evidence garbage`. Must fail;
`code` = `invalid_request`.

### Test: `TestReviewNegotiatedStartCommandCarriesTargetEvidence`

Same setup and snapshot. `command = reviewNegotiatedStartCommand(snapshot, "claude-code")`. It contains
` --target-evidence `; the token is the text after it up to the next space. `parseReviewTargetEvidenceToken(token)`
succeeds and: `Kind == string(snapshot.Kind)`, `Projection == string(facadeProjection(snapshot.Projection))`,
`BaseTree`, `CandidateTree`, `PathsDigest` equal the snapshot's; `token.identity() == snapshot.Identity`.

### Test: `TestReviewConsentStaleMarkerRecordsMovedConsentRefusal`

Relay setup; mover; `RunReview(invocationArgs(Choices[0].Invocation))` must fail. `readReviewConsentStaleMarker(repo)`:
no error; `ok` true; `Schema == "lsh.review-consent-stale-marker/v1"`; `RefusedTargetIdentity ==
question.TargetIdentity`; `LastRefusedAt` non-zero.

### Test: `TestReviewConsentStaleMarkerSkipsNonConsentStale`

`reviewEnabledHome`; repo; deploy candidate (0755); workspace snapshot; token = format(snapshot); mover. `RunReview(
["start", "--contract", V2, "--cwd", repo, "--lineage", "review-target-evidence", "--target", snapshot.Identity,
"--projection", "workspace", "--target-evidence", token])` (no `--consent`) must fail. `readReviewConsentStaleMarker`:
no error, `ok` false.

### Test: `TestReviewNegotiatedStaleIdentityOnlyDriftStopsInsteadOfRetrying`

Rule: when every evidence component matches but the identity hash alone drifted, refuse with `next_action` stop,
retry refused, a cause naming a derivation defect, and no marker.

1. `reviewEnabledHome`; repo; deploy candidate (0755); workspace snapshot.
2. `honest = RT.IdentityForComponents(snapshot.Kind, facadeProjection(snapshot.Projection), snapshot.BaseTree,
   snapshot.CandidateTree, snapshot.PathsDigest)`. `corrupted` = copy of snapshot with `Identity = "sha256:" +
   64×"9"`. `token = formatReviewTargetEvidence(corrupted)`.
3. `err = reviewNegotiatedStaleTargetRefusal(honest, token, corrupted, reviewConsentModeGranted, repo)`: non-nil;
   `errors.As(err, &preflight)` with `*reviewIntegrationPreflightError`; `preflight.classification()` has `Code ==
   "stale_target_identity"`, `NextAction == "stop"`, `RetrySafeFalse == true`; `err.Error()` contains `derivation
   defect`.
4. `readReviewConsentStaleMarker(repo)`: no error, `ok` false.

## File 5: `review_target_evidence_rules_test.go` (pure, 2 tests from review_start_target_evidence)

### Test: `TestReviewTargetEvidenceTokenRoundTrip`

`snapshot = RT.Snapshot{Kind: current-changes, Projection: workspace, BaseTree: 40×"a", CandidateTree: 40×"b",
PathsDigest: "sha256:" + 64×"c", Identity: "sha256:" + 64×"d"}`. `token = formatReviewTargetEvidence(snapshot)`:
starts with `v1:`; after removing the `v1:` prefix it does not contain `::`. Parse succeeds and the five components
equal the snapshot's (`Kind`, `Projection` as strings). `parseReviewTargetEvidenceToken("v1:wrong")` fails.

### Test: `TestReviewTargetEvidenceDifferences`

`n = reviewTargetEvidence{Kind: "current-changes", Projection: "workspace", BaseTree: 40×"a", CandidateTree: 40×"b",
PathsDigest: 64×"c"}`.
1. `reviewTargetEvidenceDifferences(n, n)` has length 0.
2. `moved` = n with `CandidateTree = 40×"e"`, `PathsDigest = 64×"f"`: result is exactly `[candidate_tree,
   paths_digest]`.
3. `rebased` = n with `BaseTree = 40×"1"`: result is exactly `[base_tree]`.

---

## File 6: `review_start_untracked_e2e_test.go` (4 tests)

From review_untracked_scope (issue #2394: an untracked, unignored file is not a declaration of review scope) and
review_start_excluded_untracked_reentry (issue #3120).

Local helper **start with unrelated credential** `(t, lineage) (repo, ReviewIntegrationStartResult)`:
`reviewEnabledHome`; repo; `writeReviewStartCandidate(tracked.txt, "reviewed candidate\n", 0o644)` (known path:
rewritten, unstaged); `writeUndeclaredWorkspaceFile(unrelatedCredentialPath, unrelatedCredentialContents, 0o600)`;
return repo and `runNegotiatedReviewStartExcludingUntracked(repo, lineage)`.

### Test: `TestNegotiatedStartKeepsUndeclaredUntrackedFileOutOfCandidate`

`reviewEnabledHome` (then the helper calls it again). Start with unrelated credential, lineage
`untracked-scope-excluded`. `manifest = startedChangedPathManifest(started)`: no entry has `Path ==
unrelated-credentials.env`; no entry has `IntendedUntracked` true; the manifest has exactly one entry, `tracked.txt`.

### Test: `TestNegotiatedStartKeepsDeclaredUntrackedFileInCandidate`

`reviewEnabledHome`; repo; candidates `tracked.txt` = `reviewed candidate\n` and `declared-helper.txt` = `declared new
file\n` (both via `writeReviewStartCandidate`, 0644; the new file is staged by the helper); undeclared credential file
(0600); then `git add declared-helper.txt` explicitly. `started = runNegotiatedReviewStartExcludingUntracked(repo,
"untracked-scope-declared")`. Manifest: no entry is the credential path; some entry is `declared-helper.txt`.

### Test: `TestReviewerLensContextOmitsUndeclaredUntrackedBytes`

`reviewEnabledHome`; start with unrelated credential, lineage `untracked-scope-delivery`. `block = lensContextBlock(
["--cwd", repo, "--cwd", repo, "--repository-context", started.RepositoryContext.Handle, "--lineage",
started.LineageID, "--target", started.RepositoryContext.TargetIdentity, "--expected-revision",
started.RepositoryContext.Revision], started.SelectedLenses[0])`. Assert: `block` does not contain
`synthetic-placeholder-value-0000`; does not contain `unrelated-credentials.env`; and `os.Stat(<repo>/
unrelated-credentials.env)` succeeds (the fixture really is on disk).

### Test: `TestExcludedUntrackedDeclarationSurvivesReviewingReentry`

Rule: a lineage frozen with `--untracked-scope exclude` and re-entered through three routes never asks for the
untracked selection again.

1. `reviewEnabledHome`; repo; `writeReviewStartCandidate(candidate.go, "package candidate\n\nfunc Candidate() int {
   return 1 }\n", 0o644)`; `writeUndeclaredWorkspaceFile(scratch/mockup.txt, "kept outside the candidate\n", 0o644)`.
2. `started = runNegotiatedReviewStartExcludingUntracked(repo, "excluded-untracked-reentry")`: `Action == "created"`,
   `State == reviewing`.
3. Change the process working directory to `repo` (`os.Chdir`; restore the previous one with `defer`). The routes
   below carry no `--cwd`.
4. **Re-entry check** `(route, args)`: `RunReview(args)` succeeds; strict decode into `ReviewTargetStatusResult`;
   `Authority` non-nil with `LineageID == started.LineageID`; `NextTransition` non-nil with `ReasonCode ==
   "reviewer_results_required"`.
5. **Continuation args** `(result)`: Fatal unless `NextTransition` and `Execute` are non-nil; split
   `Execute.Command` with `strings.Fields`; Fatal unless at least 3 fields and the first two are `lsh`, `review`;
   return fields from index 2.
6. Routes, in order: `START-published continuation` = continuation args(started); `exact-lineage STATUS` =
   `["status", "--contract", V2, "--next-transition", "--lineage", started.LineageID]`.
7. `replayed = runNegotiatedReviewStartExcludingUntracked(repo, started.LineageID)`: `Action == "replayed"`,
   `LineageID == started.LineageID`. Route `replayed START continuation` = continuation args(replayed).

---

## File 7: `review_start_continuation_e2e_test.go` (from review_start_status_continuation)

### Test: `TestReviewingStartPublishesExecutableStatusContinuation` (3 subtests)

Rule (issue #3894): a reviewing start/v4 publishes one executable `review.status` continuation. `reviewEnabledHome`
once, before the subtests. Each subtest uses a fresh repo and `startStatusContinuationExecution` (File 1).

1. `current projection`: `writeReviewStartCandidate(candidate.go, "package candidate\n\nfunc Candidate() int {
   return 1 }\n", 0o644)`; `started = runNegotiatedReviewStart(repo, "continuation-current")`; wanted selectors
   `[{projection, workspace}]`.
2. `committed base-ref`: plain write `candidate.go` = `package candidate\n\nfunc Candidate() int { return 2 }\n`; `git
   add candidate.go`; `git commit -qm candidate`. `RunReview(bound(["start", "--contract", V2, "--cwd", repo,
   "--lineage", "continuation-committed", "--base-ref", "HEAD~1"]))`; on error `t.Fatal(negotiatedReviewStartFailure(
   err, output))`. Decode with `decodeNegotiatedReviewStart`; `Validate()` nil. Wanted selectors `[{base-ref,
   started.BaseTree}, {committed-only, true}]`. Then `validReviewGitTree` of the second-to-last argument's value is
   true (the base-ref row carries the frozen base tree).
3. `workspace overlay`: plain write `candidate.go` (`… return 3 }\n`), add, `commit -qm candidate`; plain write
   `tracked.txt` = `base\noverlay\n`. Bound START with `--lineage continuation-overlay --base-ref HEAD~1
   --workspace-overlay`; same failure message; decode; `Validate()` nil. Wanted selectors `[{base-ref,
   started.BaseTree}, {workspace-overlay, true}]`.

---

## File 8: `review_start_worktree_e2e_test.go` (from review_start_nested_worktree)

Issue #1881: a nested, non-gitignored linked worktree used to make START fail with `logical path is not canonical`.
Issue #2394: START no longer enumerates untracked workspace content.

### Test: `TestReviewStartExcludesNestedWorktreeFromFrozenManifest`

1. `reviewEnabledHome`; repo; `git worktree add -q -b nested-1881 <repo>/.wt/test`.
2. `writeReviewStartCandidate` (0644): `tracked.txt` = `candidate\n`; `extra-notes.txt` = `declared candidate file\n`;
   `.wt/stray-note.txt` = `beside the worktree, not inside it\n` (the latter two are staged by the helper).
3. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "nested-worktree-1881"]))` succeeds;
   `decodeNegotiatedReviewStart`; `ChangedPathManifest` non-nil.
4. No manifest path equals `.wt/test` or starts with `.wt/test/`. The manifest contains `tracked.txt`,
   `extra-notes.txt` and `.wt/stray-note.txt`.

### Test: `TestNegotiatedReviewStartRejectsEmbeddedForeignRepository`

No HOME setup (sandbox HOME). Repo; `git init -q <repo>/vendor/embedded`; candidate `tracked.txt` = `candidate\n`.
`RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "embedded-repository-2394"]))` **must
fail**; `decodeReviewIntegrationFailure`: `Code == "invalid_request"` and `Cause` contains `another Git repository`.

### Test: `TestReviewStartKeepsSiblingLinkedWorktreeWorking`

`reviewEnabledHome`; repo; `sibling = <t.TempDir()>/sibling-worktree`; `git worktree add -q -b sibling-1881
<sibling>`; candidate `tracked.txt` = `candidate\n`. `RunReviewFacadeStart(["--cwd", repo, "--lineage",
"sibling-worktree-1881"])` succeeds; lenient `json.Unmarshal` into `ReviewFacadeStartResult`; `State` is `reviewing`
or `approved`.

---

## File 9: `review_start_large_candidate_e2e_test.go` (from review_start_oversized_candidate)

Local helpers (names free):
- **large candidate** `(t, repo, lines int) []byte`: write `<repo>/big.txt` (0644) made of `lines` lines, line `i`
  (0-based) = `fmt.Sprintf("line %08d payload aaaaaaaaaaaaaaaaaaaa\n", i)` (20 `a`); `git add big.txt`; return the
  stdout of `git diff --cached --binary --full-index --no-color --no-renames --no-ext-diff --no-textconv`.
- **assert no eager diff** `(t, surface, payload, fullDiff)`: Fatal `<surface> eagerly contains the full candidate diff
  or its Base64 encoding` when `payload` contains the bytes `"candidate_diff"` (with quotes), or `fullDiff`, or
  `base64.StdEncoding.EncodeToString(fullDiff)`.

### Test: `TestLargeCandidateSTARTAndStatusCarryOnlyNativeGitReferences`

1. `reviewEnabledHome`; repo; `fullDiff = large candidate(repo, 110000)`; Fatal unless `len(fullDiff) > 4<<20`
   (larger than the retired 4 MiB inline limit).
2. `RunReview(bound(["start", "--contract", V2, "--cwd", repo, "--lineage", "review-start-large-native-git"]))`
   succeeds; assert no eager diff (`START`). Lenient `json.Unmarshal` into `ReviewIntegrationStartResult`: `BaseTree`
   and `CandidateTree` non-empty; `ChangedPathManifest` non-nil with exactly one entry `big.txt`.
3. `RunReview(["status", "--contract", V2, "--cwd", repo, "--lineage", start.LineageID, "--next-transition"])`
   succeeds; assert no eager diff (`STATUS`). Lenient decode into `ReviewTargetStatusResult`: `NextTransition` and
   `Collect` non-nil with at least one input. Every input has `BaseTree == start.BaseTree`, `CandidateTree ==
   start.CandidateTree`, `ChangedPathManifest == nil` (no longer inlined; the artifact subject commits to it) and
   `ArtifactSubject != nil`.
4. Native Git recipe against the frozen trees (via `runReviewCLIGit`):
   - `--no-pager diff --name-status --no-renames <base> <candidate>` trimmed equals `A\tbig.txt`;
   - `--no-pager diff --numstat --no-renames <base> <candidate>` contains `big.txt`;
   - `--no-pager diff --no-ext-diff --no-textconv --full-index --no-renames --diff-algorithm=myers <base> <candidate>
     -- :(literal)big.txt`: length `> 4<<20` and contains `line 00000000 payload` and `line 00109999 payload`.

---

## Cross-file dependencies

Checked by compiling the package with the eight originals replaced by empty `package cli` files
(`go test -c -o /dev/null -gcflags=-e -overlay <map> ./internal/cli`). Every undefined name, with its users
(basenames without `_test.go`; "K11" = an original K11 file that its rewrite keeps calling):

| Name and signature | Defined today in | Used by | Goes to |
|---|---|---|---|
| `atomicStartV2(t *testing.T, repo, lineage string) ReviewIntegrationStartResult` | review_atomic_start_integration | cli_regression (rewritten), review_frozen_status (K14), review_start_contract (K11; `TestExplicitReviewStartRetriesAcrossSharedCommonDirWithoutReconstruction`) | File 1 |
| `atomicCompactStartStore(t *testing.T, repo, lineage string) reviewtransaction.CompactStore` | review_atomic_start_integration | cli_regression, review_frozen_status | File 1 |
| `writeAtomicStartCorruptSibling(t *testing.T, repo, version, lineage string)` | review_atomic_start_integration | review_frozen_status | File 1 |
| `negotiatedStartStatusForContract(t *testing.T, repo, contract string, selectors ...string) ReviewTargetStatusResult` | review_start_transition | review_committed_range_base (K18), review_negotiated_stderr_silence (K14), review_consent_relay (K11) | File 1 |
| `transitionStartArgs(repo string, status ReviewTargetStatusResult) []string` | review_start_transition | review_consent_relay (K11) | File 1 |
| `executeStartTransition(t *testing.T, repo string, status ReviewTargetStatusResult) ReviewIntegrationStartResult` | review_start_transition | review_negotiated_stderr_silence | File 1 |
| `startTransitionArgumentValue(t *testing.T, status ReviewTargetStatusResult, name string) string` | review_start_transition | review_boundary_advancement (K18), review_committed_range_base (K18), review_last_event_closure (K15), review_recover_convergence (K17) | File 1 |
| `negotiatedStartTarget(started ReviewIntegrationStartResult) string` | review_start_transition | review_intended_untracked (K14), review_recover_convergence (K17) | File 1 |
| `testTargetEvidenceFromInvocation(t *testing.T, invocation string) string` | review_start_target_evidence | review_consent_relay (K11) | File 1 |
| `startedChangedPathManifest(t *testing.T, started ReviewIntegrationStartResult) []reviewtransaction.ChangedPathManifestEntry` | review_untracked_scope | review_correction_untracked_binding (K17) | File 1 |
| const `unrelatedCredentialPath`, `unrelatedCredentialContents`, `unrelatedCredentialMarker` (untyped strings) | review_untracked_scope | review_intended_untracked (K14) | File 1 |
| `startStatusContinuationExecution(t *testing.T, started ReviewIntegrationStartResult, wantSelectors []ReviewTransitionArgument) *ReviewTransitionExecution` | review_start_status_continuation | review_wrong_exits | File 1 |

Note for K11: `tests-k11.md` lists only `atomicStartV2`, `negotiatedStartStatusForContract`, `transitionStartArgs` and
`testTargetEvidenceFromInvocation` from K12; the other ten above are used by kept files of other units.

Used only inside K12 (names free): `runNegotiatedReviewStartExcludingUntracked` (review_untracked_scope and
review_start_excluded_untracked_reentry), `negotiatedStartStatus`, `assertStartTransition`,
`assertAtomicStartRepositoryContext`, `atomicStatusStartLineage`, `writeAtomicStartDocumentationCandidate`,
`reviewTargetEvidenceRelaySetup`, `testStripFlagFromInvocation`, `decodeReviewFailureMap`,
`startWithUnrelatedUntrackedCredential`, `writeReviewStartLargeCandidate`, `assertNoEagerCandidateDiff`.

Declarations these files use from other files: see "Shared dependencies". Hosts outside K0: K11 (fixtures),
`review_context_entrypoints` (helper file), K15 `review_last_event_closure`, K16 `review_capture_result_lifecycle` and
`review_lens_context`; whichever unit lands later keeps those names.

**Test names cited elsewhere:** `TestAtomicStatusSelectorlessIgnoresCorruptAuthorityButExplicitLineageReportsIt` is
cited by `docs/specs/prompts/core/review-ledger-contract.md:200` together with the location
`internal/cli/review_atomic_start_integration_test.go:292` (as an occurrence of the literal
`corrupted_or_unverifiable_authority`); keep the name and update the location to `review_atomic_start_e2e_test.go`.
No other name among the 37 is cited outside the eight files.

## References to these files elsewhere in the repo

`git grep` of the eight basenames as test-file names. Hits on the production file `review_start_target_evidence.go`
(`.refusal-ratchet-baseline.txt:139-146`, `large-packages-partition.md:32`, `reviewtransaction-t3.md:1033, 1055`) are
not about tests and stay valid.

- `docs/specs/go/test-triage.md:78` (the K12 row) and `docs/specs/go/test-triage.tsv` lines 155, 300, 301, 302, 305,
  306, 307, 336 (one per file).
- `docs/specs/go/cli-r2.md:1129-1136` (list of start test files; names `review_start_status_continuation`,
  `review_start_transition`, `review_start_target_evidence`, `review_start_oversized_candidate`,
  `review_start_nested_worktree`, `review_start_excluded_untracked_reentry`, `review_atomic_start_integration`);
  `cli-r5.md:1127` (`review_start_target_evidence_test.go`).
- `docs/specs/go/tests-k0.md:369` (`canonicalReviewCLITempDir` users), `:699-705, 707` (K0 helper user lists).
- `docs/specs/go/tests-k1.md:409, 639` (`atomicStartV2`/`atomicCompactStartStore` host).
- `docs/specs/go/tests-k11.md:107-109, 976-982, 996-997` (K12 hosts of shared helpers and K12 as user of K11 helpers).
- `docs/specs/prompts/core/review-ledger-contract.md:200` (test location, see above).

No Go code, script or build file reads these test files by path. No published data file is read or written by them.

## Done criteria

1. The nine new files compile in package `cli` with the eight originals deleted, and every kept file compiles
   unchanged (the fourteen names above exist with the same signatures and types).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 37 test functions; 33 subtests = 2 (compact medium/high) + 3 (lineage selection) + 4 (frozen target) + 5
   (committed-only value) + 16 (incomplete bindings) + 3 (status continuation). The 3 non-canonical mutations in
   `TestStatusRejectsNonCanonicalStartTransition` stay a plain loop, not subtests.
4. No test skips; none calls `t.Parallel`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_atomic_start_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_result_lifecycle_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_lens_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_target_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
