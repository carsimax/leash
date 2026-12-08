# K24: package scaffolding and helper files of `internal/cli`

Unit K24 rewrites the thirteen inherited `internal/cli` files that `test-triage.md` ("Unsure: decide before
deleting") classes as package scaffolding or as the only check of a path. Most of them hold no test at all: they host
the package `TestMain` or helpers that about 70 kept test files call. A writer who never sees the originals replaces
them from this document alone; the originals are then deleted in the same commit. Nothing here is dropped as covered:
every test function is specified, and every helper that has a caller keeps its exact name and signature.

**Snapshot.** Branch `feat/own-license-rewrite` at `f2fe1755c`. All 12 test functions in scope pass today:

```
go test -count=1 -run '^(TestOpaqueRepositoryContextSurfacesGitTrustRefusal|TestUnrelatedRepositoryContextFailureIsNotLabelledUntrusted|TestReviewStatusPhaseTimingsEnabledDetection|TestRunReviewStatusPhaseTimingsOptInAndSilence|TestRunReviewStatusTimeoutIncludesPhaseTimingsInCause|TestLshVersionMatchesTheStampedAppVersion|TestLshVersionFallsBackWhenNotStamped|TestRunInstallDarwinEngramUsesDownloadNotGoInstall|TestRunInstallEngramDownloadAddsBinDirToPath|TestRunInstallFreshEngramDownloadUsesDownloadedBinaryForVersionProbeAndSetup|TestRunInstallBetaEngramUsesMainGoInstallAndInstalledBinary|TestRunInstallClaudeGuidanceDoesNotAutoInstallEngram)$' ./internal/cli   # ~4 s
```

## Summary

| Original file (`internal/cli/…_test.go`) | Lines | Tests | Content | Proposed new file |
|---|---:|---:|---|---|
| `protocol_probe` | 154 | 0 | `TestMain`, `pinGoCachesBeforeHomeIsolation` | `testmain_test.go` |
| `doctor_tool_probe` | 29 | 0 | `stubDoctorToolProbe`; dead `checkToolBinaries`, `checkOneTool` | `doctor_boundary_test.go` (append; its only user) |
| `review_captured_lens_helper` | 80 | 0 | `captureReviewCLIResultFiles` (+ private step) | `review_entrypoint_fixtures_test.go` |
| `review_context_entrypoints` | 21 | 0 | `RunReviewFacadeStart`, `RunReviewFacadeValidate`, `RunReviewStatus`; dead `RunReviewRepair` | `review_entrypoint_fixtures_test.go` |
| `review_lock_contention` | 33 | 0 | `startLowRiskFacadeReview` | `review_entrypoint_fixtures_test.go` |
| `review_test_helpers` | 184 | 0 | facade START, provider stubs, refuter corroboration | `review_entrypoint_fixtures_test.go` and `review_provider_fixtures_test.go` |
| `review_legacy_start_test_helper` | 459 | 0 | legacy START, compact capture, historical approval seeding | `review_legacy_start_fixtures_test.go` |
| `review_git_trust` | 148 | 2 | Git ownership refusal on the opaque repository context | `review_git_trust_refusal_test.go` |
| `review_status_timing` | 102 | 3 | STATUS phase timings | `review_status_phase_timings_test.go` |
| `review_version_consistency` | 42 | 2 | stamped version | `review_version_stamp_test.go` |
| `run_engram_download` | 310 | 5 | Engram binary acquisition during install | `install_engram_binary_test.go` |
| `run_install` | 12 | 0 | `RunInstall` | `install_fixtures_test.go` |
| `run` | 28 | 0 | `stubEngramLookPath`; dead `fmtRollbackCase` | `install_fixtures_test.go` |
| **total** | **1,602** | **12** | | 9 files (8 new, 1 appended) |

None of the eight new names exists in `internal/cli` or is named by any document as an `internal/cli` file (`ls`,
`git grep` checked). `testmain_test.go` follows the convention K0 used in `internal/reviewtransaction`,
`internal/update`, `internal/update/upgrade` and `internal/components/communitytool`; documents that name it mean those
packages. `doctor_boundary_test.go` is the K23 file (owner-clean); appending `stubDoctorToolProbe` there is the
preferred home. If the writer may not touch it, use `doctor_probe_stub_test.go` (free).

Test function names: reuse the twelve originals (no document cites them, so renaming is allowed but buys nothing).
Helper names with callers outside K24 **must** keep their exact names and signatures (see "Shared declarations").
`go vet ./internal/cli` reports any collision.

---

## Package sandbox: `TestMain` (from `protocol_probe_test.go`)

Safety-critical. Every test in the package (about 290 files) runs under it, and child processes re-executed from the
test binary run it again. Write it in `testmain_test.go`. The steps run in exactly this order.

**Step 1. Clear ambient runtime-dir overrides, before anything else.** Call `testenv.Isolate()` (package
`internal/testenv`, kept, owner-written). It unsets `XDG_CONFIG_HOME`, `LSH_HOME` and `LSH_ENGRAM_BIN` (removes them,
does not set them empty) and panics if an unset fails. It must run before the stand-in branch too: a developer shell
exporting these would otherwise redirect even the stand-in child into real configuration.

**Step 2. CLI stand-in branch (#4434).** If `os.Getenv("LSH_TEST_CLI_STANDIN")` is exactly `"1"`, the binary is not a
test run but a stand-in for the `lsh` CLI, re-executed with the arguments of an emitted continuation command. In that
case, and never calling `m.Run`:

1. Unset `LSH_CHANNEL` (panic on error).
2. Set `claude.LookPathOverride` (package `internal/agents/claude`) to a function that returns
   `"/usr/local/bin/" + name, nil` for every name (every agent runtime "present").
3. Take the arguments after the program name (`os.Args[1:]`). If the first is `sync`, call `RunSync(<the remaining
   arguments>)` and keep its error (the result value is ignored). This mirrors what `app.RunArgs` does for `sync`
   (`cli.RunSync(args[1:])`), which cannot be imported here without an import cycle.
4. Any other argument list (including none): write `stand-in: unsupported CLI arguments %q\n` (the argument slice)
   to stderr and exit 1.
5. If `RunSync` failed: write the error and a newline to stderr and exit 1. Otherwise exit 0.

The stand-in does **not** move HOME, pin Go caches or stub anything else: it must run against the environment the
continuation was emitted for, which the parent test already sandboxed (the parent's `t.Setenv` HOME is inherited).
Users: `review_managed_assets_gate_test.go:475` (`exec.CommandContext(argv[0], argv[1:]...)` with
`os.Environ()` + `LSH_TEST_CLI_STANDIN=1`) and `:609` (`sh -c <command>` with the same environment). Keep the variable
name and the value `1`; `tests-k19.md:28,146,393,457` and `tests-k10.md:93,414` name them.

**Step 3. Unset `LSH_CHANNEL`** (panic on error), so an ambient release channel never turns an install into a beta
`go install`.

**Step 4. Pin the Go caches before HOME moves** (`pinGoCachesBeforeHomeIsolation`, keep the name: `cli-c1.md:821`
reserves it). Go derives `GOPATH` and `GOCACHE` from HOME, so tests that build the real CLI
(`review_probe_binary_fixtures_test.go` through `testsupport.Build`, and any `go` subprocess) would otherwise need the
network and a cold cache:
- if `os.UserHomeDir()` succeeds and `GOPATH` is empty, set `GOPATH=<home>/go`;
- if `GOCACHE` is empty and `os.UserCacheDir()` succeeds, set `GOCACHE=<cache dir>/go-build`;
- a failing `Setenv` panics; explicit values are kept; `GOMODCACHE` is not touched (it follows `GOPATH`).

**Step 5. Move HOME.** `os.MkdirTemp("", "lsh-cli-test-home-*")` (panic on error), then set both `HOME` and
`USERPROFILE` to it (panic on error). Tests that call no home helper (`reviewModeHome`, `reviewEnabledHome`,
`installTestHome`, …) run under this directory with review mode off; the helpers move HOME again per test with
`t.Setenv`.

**Step 6. Stub the seams that reach the outside world** (package variables of `run.go`):

| Seam | Stub | Why |
|---|---|---|
| `engramDownloadFn func(system.PlatformProfile) (string, error)` | returns `"", errors.New("engram download not available in tests")` | never reach GitHub (the real one reads `GITHUB_TOKEN`). Two K10 rollback tests rely on this exact failure as their forced component failure. |
| `verifyEngramVersion func() (string, error)` | returns `"", errors.New("engram version not available in tests")` | the PATH-resolved `engram --version`; empty version falls back to the full protocol section |
| `probeEngramProtocolFlag func(context.Context) (string, error)` | returns `"", errors.New("engram setup --help not available in tests")` | the PATH-resolved `engram setup --help`; a failed probe means `--protocol` is omitted |
| `installCommunityToolWithHome func(id model.CommunityToolID, _ string, homeDir string, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error)` | calls `communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, []model.CommunityToolID{id})`, returns `communitytool.Result{Tool: id}` and that call's error | every install selects codegraph by default; never run its real installer (`npm install -g …`) |
| `installCommunityToolWithOptions func(id model.CommunityToolID, _ string, options communitytool.InstallOptions, _ communitytool.Runner, _ communitytool.Detector) (communitytool.Result, error)` | same, with `options.HomeDir` | same |
| `claude.LookPathOverride` | `"/usr/local/bin/" + name, nil` for every name | lsh refuses instead of installing a missing agent runtime; tests about forwarding, provisioning or injection must not depend on the developer's PATH |

The `…Command` variants (`verifyEngramVersionCommand`, `probeEngramProtocolFlagCommand`), `runCommand`, `cmdLookPath`,
`osUserHomeDir`, `addUserPath`, `goEnv` and `installCommunityTool` are **not** stubbed here; tests stub them locally.
Tests that need the real behavior of a stubbed seam replace it and restore it in `t.Cleanup`.

**Step 7. Run and clean up.** `code := m.Run()`; then `testsupport.Cleanup()` (removes binaries built by
`testsupport.Build`); then `os.RemoveAll(<temp home>)` (error ignored); then `os.Exit(code)`.

**What TestMain does not do** (state it in a short comment so nobody assumes otherwise): it does not clear `PATH`,
`GOFLAGS`, `GITHUB_TOKEN`/`GH_TOKEN`, `ENGRAM_BASE_URL`, `LSH_INSTALL_SCOPE` or `LSH_STATUS_PHASE_TIMINGS`; tests that
read those set them with `t.Setenv`. GitHub and npm are kept out by the stubs above, not by environment.

**Other re-executions of the binary** run this TestMain too and must keep working: the getwd child of
`cli_regression_test.go` (`-test.run=^TestHelperProcessGetwd$`, armed by `LSH_WANT_GETWD_HELPER=1`; it goes through
steps 1–7 and creates its own temp HOME) and the doctor hang helper of `doctor_probe_e2e_test.go`, which is an
`init()` (armed by `GENTLE_DOCTOR_HANG_HELPER=1`) and so exits before TestMain runs.

Comment hygiene: the original's comment cites `run_integration_test.go`, `TestCursorJudgmentDayCLISmoke`,
`TestRunInstallRefusesMissingKimiRegardlessOfUVPresence` and qwen/kilocode/openclaw overrides; none of these exists any
more (`tests-k10.md:109-111`, `tests-k8.md:934`). Do not carry those references over.

---

## Shared declarations

**Overlay compile.** The package was compiled with all thirteen originals replaced by a bare `package cli` clause:

```
go test -c -o /dev/null -gcflags=-e -overlay <overlay.json> ./internal/cli
```

It fails with 162 `undefined:` errors and nothing else, naming 23 declarations. Counts are call sites per file.

### Entry points and review fixtures → `review_entrypoint_fixtures_test.go`

| Declaration | Users (162 sites in total across all tables) |
|---|---|
| `RunReviewFacadeStart`, `RunReviewFacadeValidate`, `RunReviewStatus` (package vars) | Start 40: `review_untracked_selection_e2e` 8, `review_context_e2e` 5, `review_start_e2e` 4, `review_start_refusal_e2e` 4, `review_start_transition_e2e` 3, `review_store_residue` 3, `review_atomic_start_e2e` 2, `review_consent_relay_e2e` 2, `review_zero_lens_lifecycle_e2e` 2, 1 each in `cli_regression`, `review_git_edges_e2e`, `review_negotiated_silence_e2e`, `review_process_temp_e2e`, `review_recover_transition_e2e`, `review_start_worktree_e2e`, `testhelpers`. Validate 1: `review_decline_disabled_delivery`. Status 21: `review_status_routing_e2e` 6, `review_start_e2e` 4, `review_start_transition_e2e` 3, `compat_published_schema` 2, 1 each in `review_capture_admission_e2e`, `review_context_e2e`, `review_next_transition_e2e`, `review_recover_scope_e2e`, `review_slot_occupancy_e2e`, `review_status_shared_fixtures` |
| `startLowRiskFacadeReview` | 3: `compat_published_schema`, `review_assess_e2e`, `review_terminal_closure_e2e` |
| `startFacadeReview` | 4: `compat_authority_history`, `review_capture_fixtures`, `review_role_evidence_e2e`, `review_status_lock_timeout` |
| `prepareReviewFacadeCompactAtomicStart` | 1: `review_lens_block_fixtures` (plus `startFacadeReview` and `runLegacyFacadeStartForTest`) |
| `captureReviewCLIResultFiles` | 7: `review_correction_offer_e2e` 2, 1 each in `review_context_e2e`, `review_correction_chain_fixtures`, `review_correction_handle_probe_e2e`, `review_range_correction_fail_closed_e2e`, `review_zero_lens_lifecycle_e2e` |

**`RunReviewFacadeStart`, `RunReviewFacadeValidate`, `RunReviewStatus`.** Package-level variables of type
`func(args []string, stdout io.Writer) error`. Each calls one context-taking production command with
`context.Background()` and the given arguments and writer, returning its error unchanged (no envelope, no wrapping):
Start → `runReviewFacadeStart`, Validate → `runReviewFacadeValidateNonDeciding`, Status → `runReviewStatus`. The
original builds them through a private adapter type and function (`reviewContextCommandForTest`,
`reviewContextEntrypointForTest`; `cli-r1a.md:1221` lists both names as reserved). Keeping those two names is optional.
The fourth variable, `RunReviewRepair` (→ `runReviewRepair`), has no caller: drop it.

**`startLowRiskFacadeReview(t *testing.T, repo string) string`.** Creates a candidate that START classifies low risk
with zero lenses and closes at once; returns the lineage. Write `docs/ordinary-guide.md` with
`writeReviewStartCandidate(t, repo, path, contents, 0o644)` (`review_start_fixtures_test.go`): 129 lines
`ordinary documentation line 001` … `ordinary documentation line 129` (three-digit, zero-padded), joined by `\n`, plus a
trailing `\n`. Run `RunReview(boundNegotiatedStartArgs(t, []string{"start", "--contract",
ReviewIntegrationContractV2, "--cwd", repo}), &buf)`; on error Fatal `low-risk START: %v\n%s` (error, output). Decode
strictly (`decodeStrictReviewJSON`) into `ReviewIntegrationStartResult`. Fatal `low-risk START = %#v` unless
`RiskLevel` is `reviewtransaction.RiskLow` (`low`), `State` is `reviewtransaction.StateApproved` (`approved`) and
`Action` is `closed`. Return `LineageID`.

**`startFacadeReview(t *testing.T, repo string) ReviewFacadeStartResult`.** Starts a reviewing lineage over the
current changes through the atomic START boundary, with the manual route (no runtime agent):
1. Resolve the repository root with `reviewtransaction.SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)`
   (Fatal `resolve facade review repository root: %v`); from here use a builder on the root.
2. Target: kind `TargetCurrentChanges`, projection `ProjectionWorkspace`, `IntendedUntracked` an empty non-nil slice.
   `Build` the snapshot (Fatal `build facade review target: %v`), `AssessSnapshotRisk` (Fatal `classify facade review
   target: %v`), `facadeSelectedLenses(assessment, "reliability")` (Fatal `select facade review lenses: %v`).
3. `prepareReviewFacadeCompactAtomicStart(ctx, root, "", "", target, snapshot, assessment, assessment.ChangedLines,
   lenses, "")` (Fatal `prepare facade review compact atomic fixture: %v`), then
   `runReviewFacadeCompactAtomicStart(ctx, root, request)` (Fatal `start facade review compact atomic fixture: %v`).
4. Return `reviewFacadeStartResultFor(action, <record has at least one selected lens>, record.State)` where action is
   `replayed` when the start result says replayed, else `created`.

The original routes this through `startFacadeReviewForRuntime(t, repo, runtime model.AgentID)` with runtime `""`; no
other caller passes a runtime, so the parameter is dead. Folding it in is allowed (the name is only listed as reserved
in `cli-r1a.md:1218`).

**`prepareReviewFacadeCompactAtomicStart(ctx context.Context, root, explicitLineage, policySource string, target
reviewtransaction.Target, snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment, changedLines
int, lenses []string, runtimeAgent model.AgentID) (reviewtransaction.CompactAtomicStartRequest, error)`.** The
tier-default form: calls `prepareReviewFacadeCompactAtomicStartFor` with the same arguments and `""` as the agent lens
selection (inserted between `lenses` and `runtimeAgent`), returning its result.

**`captureReviewCLIResultFiles(t *testing.T, repo, lineage string, resultPaths []string) error`.** Admits one reviewer
result per selected lens through the public `capture-result` command, using each file's findings and evidence
verbatim:
1. Resolve the repository root (as above; Fatal `resolve review repository root: %v`). Load the authority with
   `discoverCompactFacadeReview(context.Background(), root, lineage, false)`; return its error.
2. If `len(resultPaths)` differs from the number of selected lenses, return
   `fmt.Errorf("capture reviewer results requires %d --result files for the selected lenses, got %d", lenses, files)`.
3. For each lens in order (index `order`), with `resultPaths[order]`: read the file (Fatal `read reviewer result %q:
   %v`); decode it **strictly** with `decodeFacadeJSONBytes` into `facadeReviewerResult` and return the error (an
   unknown field is refused here exactly as capture-result refuses it). Binding arguments: `--cwd <root> --lineage
   <state lineage> --target <initial snapshot identity> --lens <lens> --order <order>`. Run
   `RunReviewCaptureResult(binding + "--preflight", &buf)`, returning its error; `json.Unmarshal` the output into
   `reviewCapturePreflightResult` (Fatal on error). Set the result's `SubjectHash` to the preflight's
   `ArtifactSubject.SubjectHash` and its `Inspection` to status `ArtifactInspectionCompleted` (`completed`) with paths =
   the preflight's `ChangedPathManifest` paths in order. Do **not** fill findings or evidence: a payload that omits them
   must be refused by admission. Write it with `writeReviewCLIJSON` to `<t.TempDir()>/bound-<order>.json` and return
   the error of `RunReviewCaptureResult(binding + "--input <that path>", io.Discard)`.
4. Return the first error; nil when every lens is captured.

### Provider stubs and refuter → `review_provider_fixtures_test.go`

| Declaration | Users |
|---|---|
| `type providerTestAdapter struct{ raw []byte; err error }` | 2: `review_range_correction_continuation`, `review_terminal_closure_e2e` (+ `stubClaudeProviderResult`) |
| `type providerTestAdapterFunc func(context.Context, reviewerprovider.Invocation) ([]byte, error)` | 4: `review_range_correction_binding_e2e`, `review_recovery_successor_e2e`, `review_terminal_closure_e2e`, `testhelpers` |
| `stubClaudeProviderResult(t *testing.T, raw []byte)` | 2: `review_escalated_predecessor_fixtures`, `review_rejected_release_e2e` (+ `corroborateRefuterClaimsForTest`) |
| `corroborateRefuterClaimsForTest(t *testing.T, repo, lineage string) reviewLastEventClosureResult` | 14: `review_recover_transition_e2e` 3, `review_correction_chain_fixtures` 2, `review_correction_offer_e2e` 2, 1 each in `review_capture_fixtures`, `review_collect_closure_e2e`, `review_correction_frozen_scope_e2e`, `review_lens_block_e2e`, `review_next_transition_e2e`, `review_range_correction_binding_e2e`, `review_terminal_closure_e2e` |
| `reviewProviderRequestHashForTest(t *testing.T, prompt []byte) string` | 3: `review_range_correction_binding_e2e`, `review_recovery_successor_e2e`, `review_terminal_closure_e2e` |
| `providerTargetedValidationPayload(t *testing.T, request reviewtransaction.TargetedValidationRequest) []byte` | 8: `review_targeted_validator_admission` 4, `review_terminal_closure_e2e` 2, `review_escalated_predecessor_fixtures` 1, `review_range_correction_binding_e2e` 1 |

- `providerTestAdapter` implements `reviewerprovider.Adapter`: `Review(context.Context, reviewerprovider.Invocation)
  ([]byte, error)` returns `raw, err`. Callers construct it with the field names `raw` (and could use `err`; none does
  today, so the `err` field is dead but harmless; keep it or drop it).
- `providerTestAdapterFunc` implements the same interface by calling itself.
- `stubClaudeProviderResult`: replaces `reviewProviderAdapterFor` (signature `func(reviewerprovider.Contract,
  model.AgentID) (reviewerprovider.Adapter, error)`) with one that returns `providerTestAdapter{raw: raw}` for
  `model.AgentClaudeCode` and `nil, errors.New("unexpected runtime")` for any other agent; restores the previous value
  in `t.Cleanup`. Effect: every role capture with `--execute` answers `raw` without spawning a reviewer.
- `reviewProviderRequestHashForTest`: splits the prompt once at `\n\nInput:\n` (Fatal `provider prompt does not
  contain input: %s` without it), then the remainder once at `\n\nOutput schema:\n` (Fatal `provider prompt does not
  contain output schema: %s`), `json.Unmarshal`s the part between into `reviewProviderRefuterRequest` (Fatal on error)
  and returns its `RequestHash` (Fatal `provider refuter request hash is empty` when empty).
- `providerTargetedValidationPayload`: `json.Marshal` of a `facadeValidationResult` with
  `TargetedValidationRequestHash` = `request.RequestHash`, `CorrectionTargetIdentity` =
  `request.CorrectionTargetIdentity`, `OriginalCriteria` = passed with evidence `["original criteria passed"]`,
  `CorrectionRegression` = passed with evidence `["correction regression passed"]`, `FollowUps` an empty non-nil
  slice. Fatal on marshal error. (`tests-k23.md:92` describes it the same way.)
- `corroborateRefuterClaimsForTest`: submits the one refuter batch a reviewing lineage needs once every lens is
  captured with a severe candidate-caused finding, corroborating every claim, and returns the terminal closure.
  1. Resolve the root (Fatal `resolve refuter repository root: %v`); `discoverCompactFacadeReview(t.Context(), root,
     lineage, false)` (Fatal `discover refuter authority: %v`).
  2. If the record's state is not `reviewing` **and** `reviewProviderRefutesDeterministic(record.State.RuntimeAgent)`
     is false, return the zero `reviewLastEventClosureResult` (without a refuter runtime the last capture already
     closed the review). Keep this exact condition.
  3. `reviewProviderNewRefuterRequest(t.Context(), root, store.Dir, record.State, record.State.CapturePhaseRevision)`
     (Fatal `build required refuter request: %v`).
  4. Build one `facadeRefuterOutcome` per claim, in claim order: `FindingID` = the claim's, `Outcome` =
     `reviewtransaction.OutcomeCorroborated` (`corroborated`), `ProofRefs` = `["independent reproduction of <finding
     id>"]`. Marshal `facadeRefuterResult{RequestHash: request.RequestHash, Results: …}` (Fatal on error) and
     `stubClaudeProviderResult(t, <those bytes>)`.
  5. `RunReview([]string{"capture-refuter", "--cwd", root, "--lineage", lineage, "--target", <initial snapshot
     identity>, "--expected-revision", <CapturePhaseRevision>, "--agent", "claude-code", "--execute=true"}, &buf)`;
     Fatal `capture corroborating refuter: %v\n%s` on error. Strictly decode the output into
     `reviewLastEventClosureResult` and return it.

### Legacy START and historical seeding → `review_legacy_start_fixtures_test.go`

| Declaration | Users |
|---|---|
| `runLegacyFacadeStartForTest(t *testing.T, args []string, stdout io.Writer) error` | 11: `review_recover_scope_e2e` 2, `review_recover_transition_e2e` 2, 1 each in `review_capture_lifecycle_fixtures`, `review_escalated_predecessor_fixtures`, `review_git_edges_e2e`, `review_start_evidence_e2e`, `review_start_fixtures`, `review_status_routing_e2e`, `review_successor_self_binding_e2e` |
| `runLegacyFacadeStartForTestBytes(t *testing.T, args []string) ([]byte, error)` | 6: 1 each in `review_escalated_predecessor_fixtures`, `review_process_temp_e2e`, `review_range_correction_continuation`, `review_status_transition_fixtures`, `review_successor_route_e2e`, `testhelpers` |
| `captureCompactTestReview(t *testing.T, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, findingsByOrder map[int][]reviewtransaction.Finding) reviewtransaction.CompactRecord` | 3: `review_recover_scope_e2e` 2, `review_start_fixtures` 1 |
| `type historicalCompatibilityCompactReceiptFixture struct{ Record reviewtransaction.CompactRecord; Store reviewtransaction.CompactStore }` | returned by the three seeders; callers read `.Record.State…` and `.Store.StatePath()` |
| `seedHistoricalApprovalForRepo(t *testing.T, repo, lineage string, startExtra ...string) historicalCompatibilityCompactReceiptFixture` | 3: `compat_status`, `review_status_routing_e2e`, `review_successor_route_e2e` (none passes `startExtra`) |
| `seedHistoricalCompatibilityApprovedCompactReceipt(t *testing.T, repo, lineage string, target reviewtransaction.Target) historicalCompatibilityCompactReceiptFixture` | 1: `review_successor_route_e2e` |
| `seedHistoricalApprovalForLineage(t *testing.T, repo, lineage string) historicalCompatibilityCompactReceiptFixture` | 1: `review_successor_route_e2e` (return value ignored) |

**`runLegacyFacadeStartForTest`.** The retired direct facade START, rebuilt on the current atomic START boundary; it
writes a `ReviewFacadeStartResult` as JSON so callers keep exercising status, correction and capture flows. Not
supported (no caller uses them; the negotiated surface is reached through the real `RunReviewFacadeStart`):
`--contract`, `--target`, `--agent`, `--consent`, `--locale`, `--trace`.

1. Parse `args` with a `flag.FlagSet` in `ContinueOnError` mode whose output is discarded. Flags and defaults: `--cwd`
   `.`; `--lineage` ``; `--policy` ``; `--focus` `reliability`; `--base-ref` ``; `--projection` `workspace`;
   booleans `--committed-only`, `--workspace-overlay`, `--allow-duplicate-authority`; and the production flag values
   `--untracked-scope` (`reviewSingleValueFlag`), `--intended-untracked` (`reviewRepeatedPathFlag`, repeatable),
   `--expected-untracked-inventory` (`reviewSingleValueFlag`). Return the parse error. A leftover positional returns
   `unexpected review start argument %q` (the first one). Call sites today use `--cwd`, `--lineage`, `--base-ref`,
   `--committed-only`, `--projection`, `--workspace-overlay`, `--untracked-scope`, `--expected-untracked-inventory`,
   `--intended-untracked`; keep all flags anyway.
2. Resolve the root from `--cwd` (error `resolve review repository root: %w`). Trimmed base ref = `strings.TrimSpace`.
3. Validation, in order:
   - projection (trimmed) other than `workspace`/`staged` → `unsupported review projection %q` (the raw flag value);
   - `--workspace-overlay` with an empty base ref, or with `--committed-only`, or with a non-workspace projection →
     `--workspace-overlay requires --base-ref with workspace projection and is incompatible with --committed-only`;
   - projection `staged` with a base ref and no overlay → ``review start with --projection staged and --base-ref is
     refused because intent is ambiguous: for a staged-index review rerun with "lsh review start --projection staged";
     for a base-diff review rerun with "lsh review start --base-ref <ref> --committed-only"`` (both commands `%q`-quoted);
   - a base ref without overlay: `HasDirtyTrackedChanges` on the root (error `detect dirty tracked changes for
     committed review: %w`); dirty and not `--committed-only` → `review start with --base-ref omits dirty tracked
     changes; rerun with --committed-only to acknowledge committed-only review scope`.
4. Target: kind `current-changes`, the projection, empty non-nil intended list; with a base ref, kind `base-diff` and
   `BaseRef` = trimmed ref; with overlay, kind `base-workspace-overlay`.
5. `reviewIntendedUntrackedScopeForTarget(ctx, rootBuilder, untrackedScope, intendedUntracked, expectedInventory)`
   (return its error); if the scope `NeedsSelection`, return `reviewIntendedUntrackedSelectionRequired(scope)`;
   otherwise set the target's intended list to the scope's `Intended`.
6. Build the snapshot (`build facade review target: %w`), assess risk (`classify facade review target: %w`),
   `facadeSelectedLenses(assessment, <focus>)` (return error). Trim the lineage; `--allow-duplicate-authority` without
   a lineage → `--allow-duplicate-authority requires --lineage` (the flag has no other effect).
7. `prepareReviewFacadeCompactAtomicStart(ctx, root, lineage, policy, target, snapshot, assessment,
   assessment.ChangedLines, lenses, "")` (error `prepare compact atomic test fixture: %w`), then
   `runReviewFacadeCompactAtomicStart` (error `start compact atomic test fixture: %w`).
8. Result = `reviewFacadeStartResultFor(created|replayed, <has lenses>, record.State)`. When the record's initial
   snapshot identity equals the snapshot just built: set `RiskEvidence` = `reviewConsentRiskEvidence(assessment)`
   (`review_start_evidence_e2e_test.go` asserts it); then if `ChangedFiles` is 0 and the kind is `current-changes`,
   `Hint` = `reviewStartEmptyCandidateHint`; else if `LensesRequired`, `Hint` = ``this response's selected lenses require
   the frozen Git trees, changed-path manifest, and artifact subjects, which only the negotiated contract form returns;
   rerun with `<reviewNegotiatedStartCommand(initial snapshot, "")>` to receive them`` (backticks literal).
9. Write it with `encodeReviewJSON(stdout, result)` and return that error.

`runLegacyFacadeStartForTestBytes` runs it into a fresh buffer and returns the bytes and the error.

**Compact capture.** `captureCompactTestReview` captures one reviewer result per selected lens directly through the
store and returns the reloaded record:
1. `FrozenCandidateContext(t.Context(), state.InitialSnapshot)` on a builder for `repo` (Fatal on error). Inspection =
   status `completed`, paths = the frozen `ChangedPathManifest` paths in order.
2. For each lens order, with findings `findingsByOrder[order]` (nil = none): artifact subject =
   `reviewtransaction.NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, "")` (Fatal on error);
   candidate-causal IDs = the IDs of findings whose severity is `CRITICAL` or `BLOCKER` and whose causal disposition is
   `introduced`, `behavior-activated` or `worsened`; lens result = lens, a copy of the findings (empty non-nil when
   none), evidence `["historical compatibility review completed"]`. Call `store.CaptureAdmittedReviewerResult(t.Context(),
   CompactAdmittedReviewerResultRequest{ExpectedRevision: CapturePhaseRevision, TargetIdentity: initial snapshot
   identity, FrozenContext, ArtifactSubject, Inspection, Result, CandidateCausalFindingIDs, RawPayload: []byte("historical
   reviewer output\n")})` (Fatal on error). All lenses use the same `state` (the record passed in).
3. `store.Load()` (Fatal on error) and return it.

**Historical approval seeding.** Persists an approved compact authority directly, bypassing current last-event
closure, for tests whose premise is a receipt minted before closure burned approvals.

- `seedHistoricalApprovalForLineage(t, repo, lineage)`: open `CompactAuthoritativeStore(ctx, repo, lineage)` (Fatal
  `open historical compatibility review store: %v`), `Load` (Fatal `load historical compatibility reviewing authority:
  %v`); Fatal `historical compatibility reviewing precondition failed: %#v` unless the lineage matches and the state is
  `reviewing`. Capture every lens with no findings (`captureCompactTestReview(t, repo, store, record, nil)`). On the
  captured state: `CompactReviewView()` (Fatal), `CompleteReview(compactReviewInputFromView(view))` (Fatal `complete
  historical compatibility review: %v`), `CloseCleanReviewOnLastEvent()` (Fatal `close historical compatibility review:
  %v`). Persist (below) with operation `review/complete-review`, expected = the captured record.
- Persist step: Fatal `historical compatibility terminal state = %q, want approved` unless the new state is `approved`.
  `store.Replace(expected.Revision, operation, state)` (Fatal `persist historical compatibility approved review: %v`);
  `Load`; Fatal `historical compatibility approved record = %#v, %v` unless no error, the revision equals the one
  returned, the state is approved and the initial snapshot identity is unchanged. Recovery provenance: if the expected
  record had none, the approved one must have none (Fatal `historical compatibility direct approval acquired unexpected
  recovery provenance: %#v`); if it had one, the approved one must keep the same predecessor lineage and revision (Fatal
  `historical compatibility recovery provenance changed: %#v`). Return `{Record: approved, Store: store}`.
- `seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, lineage, target)`: resolve the root; build the snapshot
  for `target`, assess risk, lenses for focus `reliability`, policy = `facadePolicyBytes("")` (each Fatal on error with
  `… historical compatibility …` wording). `reviewtransaction.NewCompactState(Start{LineageID: lineage, Mode:
  ModeOrdinaryBounded, Generation: 1, Snapshot, PolicyHash: facadePayloadHash(policy), RiskLevel: assessment.Level,
  SelectedLenses: lenses, OriginalChangedLines: &assessment.ChangedLines})` (Fatal), open the store on the root (Fatal),
  `store.Replace("", "review/start", state)` (Fatal), then return `seedHistoricalApprovalForLineage(t, root, lineage)`.
  The caller prepares the candidate first; nothing dispatches terminal closure.
- `seedHistoricalApprovalForRepo(t, repo, lineage, startExtra...)`: the above with the target parsed from
  `startExtra` by a flag set (`--base-ref`, `--projection` default `workspace`, `--committed-only`,
  `--workspace-overlay`) that Fatals on a parse error, a positional, a projection other than workspace/staged, the
  overlay rule of the legacy START, or a base ref without `--committed-only` (`historical base-diff fixture requires
  --committed-only`); target shapes as in the legacy START. No caller passes `startExtra` today, so the target is always
  current changes, workspace projection, empty intended list. A writer may reduce the parser to "Fatal on any extra
  argument" without losing coverage; keep the variadic signature.

### Git trust → `review_git_trust_refusal_test.go`

| Declaration | Users |
|---|---|
| `startedOpaqueCaptureBinding(t *testing.T, lineage string) ([]string, string, string)` | 2: `review_slot_occupancy_e2e` (both ignore the second value) + the 2 tests below |

`startedOpaqueCaptureBinding` returns (binding arguments, reviewer-input path, repository root). Steps:
`reviewEnabledHome(t)`; `repo := initReviewCLIRepo(t)`; `writeReviewStartCandidate(t, repo,
"internal/auth/session.go", "package auth\n\nfunc Trust() {}\n", 0o644)` (an auth path, so START selects lenses);
`started := runNegotiatedReviewStart(t, repo, lineage)`; Fatal `START result = %#v` if `RepositoryContext` is nil or
no lens is selected. Write `{"findings":[],"evidence":[]}\n` (mode 0600) to `<t.TempDir()>/reviewer.json`. Then
`t.Chdir(t.TempDir())` so the working directory is not the repository. Return the binding `--cwd <repo>
--repository-context <RepositoryContext.Handle> --lineage <LineageID> --target <RepositoryContext.TargetIdentity>
--expected-revision <RepositoryContext.Revision> --lens <first selected lens> --order 0`, the input path and `repo`.

### Install → `install_fixtures_test.go`

| Declaration | Users |
|---|---|
| `RunInstall(args []string, detection system.DetectionResult) (InstallResult, error)` | 20: `install_e2e` 13, `run_component_paths` 2, `sdd_retirement_collateral` 2, 1 each in `compat_claude_commands`, `engram_offpath`, `review_contract_wiring` (+ 5 in the K24 engram tests) |
| `stubEngramLookPath(t *testing.T, home string)` | 3: `sdd_retirement_collateral` 2, `run_component_paths` 1 |

- `RunInstall`: `PrepareInstall(args, detection)`; on error return the zero `InstallResult` and the error; otherwise
  return `RunPreparedInstall(prepared, detection)`. Production reuses a prepared plan; this argument-based form exists
  for tests only. Keep the name: `cli-c1.md:814` forbids non-test code from declaring it.
- `stubEngramLookPath`: `t.Setenv("LSH_ENGRAM_SETUP_MODE", "off")`; wrap `cmdLookPath` so `engram` resolves to
  `<home>/test-engram-not-executed` (never executed) and every other name goes to the previous `cmdLookPath`; restore
  in `t.Cleanup`. Effect: the Engram component only merges its settings.

### Doctor → `doctor_boundary_test.go` (append)

| Declaration | Users |
|---|---|
| `stubDoctorToolProbe(t *testing.T)` | 2: `doctor_boundary_test.go` |

Replaces `doctorToolProbeFn` (`func(context.Context, string, string) error`) with one that always returns nil, restored
in `t.Cleanup`. Resolution and shadowing tests fake binaries, so they fake execution too; the public execution
regression leaves the seam real.

### Dead declarations (no caller; drop them)

| Declaration | File | Note |
|---|---|---|
| `checkToolBinaries(pathDirs, installedAgents []string) []CheckResult`, `checkOneTool(tool string, pathDirs []string) CheckResult` | `doctor_tool_probe` | Only deleted doctor tests used them; K23's "Done when" item 1 asked for their removal and it did not happen. |
| `RunReviewRepair` | `review_context_entrypoints` | never called |
| `startFacadeReviewForRuntime` (as a separate function) | `review_test_helpers` | only caller passes `""`; fold into `startFacadeReview` |
| `providerTestAdapter.err` (field) | `review_test_helpers` | never set |
| `seedHistoricalCapturedApprovalForLineage`, `seedHistoricalCorrectionApprovalForLineage`, `completeHistoricalCompatibilityApprovedRecoveryReceipt` | `review_legacy_start_test_helper` | never called |
| the flag branches of `historicalFacadeReviewTarget` | same | no caller passes `startExtra` (see above; optional simplification) |
| `fmtRollbackCase(flow string, existing bool, edit string) string` | `run` | never called |
| `var _ = engram.DownloadLatestBinary` | `run_engram_download` | compile-time reference only; drop it (and the `engram` import) |
| the second return value of `startedOpaqueCaptureBinding` | `review_git_trust` | no caller reads it; keep the three-value signature so `review_slot_occupancy_e2e` compiles unchanged |

Private helpers used only inside K24 and rewritten freely: `captureReviewCLIResultFile`,
`reviewContextCommandForTest`, `reviewContextEntrypointForTest`, `historicalFacadeReviewTarget`,
`captureHistoricalCompactReviewerResults` (identical to `captureCompactTestReview` with no findings; merge them),
`captureCompactTestReviewerResult`, `persistHistoricalCompatibilityCompactApproval`, `installFailingGitShim`,
`gitDubiousOwnershipStderr`, `gitMissingRepositoryStderr`, `verifyReportRequiresFile`, `pinGoCachesBeforeHomeIsolation`.

**Helpers the K24 tests reuse (kept elsewhere; do not recreate).**

| Name | Defined in |
|---|---|
| `reviewEnabledHome`, `initReviewCLIRepo`, `decodeStrictReviewJSON`, `decodeReviewIntegrationFailure`, `writeReviewCLIJSON` | `testhelpers_test.go` (K0; `tests-k10.md:122` summarises them) |
| `writeReviewStartCandidate`, `runNegotiatedReviewStart`, `boundNegotiatedStartArgs` | `review_start_fixtures_test.go` |
| `commandRecorder` (`record(name string, args ...string) error` appends `"<name> <args joined by space>"`; `get() []string` returns a copy), `missingBinaryLookPath` (always `"", exec.ErrNotFound`), `macOSDetectionResult()` (darwin/arm64, shell `/bin/zsh`, supported, profile OS `darwin`) | `install_e2e_test.go` |
| `useMissingStandardExecutablePaths(t)` (`osStat` returns `nil, os.ErrNotExist` for every path, restored on cleanup) | `engram_offpath_test.go` (owner-written) |

---

## Test specifications

Every test that swaps a package variable (`osUserHomeDir`, `runCommand`, `cmdLookPath`, `engramDownloadFn`,
`addUserPath`, `goEnv`, `verifyEngramVersionCommand`, `probeEngramProtocolFlagCommand`, `reviewFacadeCommandRunner`,
`reviewFacadeOperationTimeout`, `reviewStatusPhaseTimingsWriter`, `AppVersion`) saves the original and restores it in
`t.Cleanup`. None of these tests is parallel.

### File `review_git_trust_refusal_test.go` (2 tests)

Local declarations:
- the ownership refusal text, byte-exact as git 2.55.0 writes it when a repository belongs to another account (captured
  from `LC_ALL=C git --no-replace-objects -C <repo> rev-parse --show-toplevel`, exit 128), with the repository path
  `%s` interpolated twice:
  `fatal: detected dubious ownership in repository at '%s'` `\n` `To add an exception for this directory, call:` `\n`
  `\n` `\tgit config --global --add safe.directory %s` (no trailing newline);
- an unrelated setup failure that also exits 128: `fatal: not a git repository (or any of the parent directories):
  .git`;
- the git shim installer `(t, stderr string)`: find the real git with `exec.LookPath("git")` (skip the test with `git is
  unavailable` if absent); write an executable POSIX `sh` script named `git` (mode 0700) into a fresh `t.TempDir()`. The
  script fails only the repository-directory resolution that `ResolveReviewRepositoryContext` runs (`rev-parse
  --show-toplevel --git-common-dir --git-dir`): if **any** argument equals exactly `--git-common-dir`, it prints
  `$LSH_TEST_GIT_STDERR` plus a newline to stderr and exits 128; otherwise it `exec`s `$LSH_TEST_REAL_GIT` with all
  arguments. With `t.Setenv`: `LSH_TEST_REAL_GIT` = real git, `LSH_TEST_GIT_STDERR` = `stderr`, `PATH` = shim dir +
  `os.PathListSeparator` + the current PATH. (The two variable names are local to this file;
  `internal/reviewtransaction/compat_frozen_candidate_test.go` uses `LSH_TEST_REAL_GIT` independently.)

#### G1. `TestOpaqueRepositoryContextSurfacesGitTrustRefusal`

Behavior: a Git ownership refusal inherited from the host process is reported as its own typed, path-free code with an
instruction the caller can carry out, not as "refresh the exact native next_transition" (which cannot change a running
process's Git trust).

Setup: `reviewEnabledHome(t)`. One table row, subtest `capture-result-preflight`, whose operation runs
`RunReviewCaptureResult(<copy of binding> + "--preflight", io.Discard)`. In the subtest:
`binding, _, repo := startedOpaqueCaptureBinding(t, "git-trust-capture-result-preflight")` (START runs with the real
git), then install the shim with the ownership text with both `%s` replaced by `repo`.

Assertions on the operation's error:
1. non-nil (`operation succeeded despite a Git ownership refusal`);
2. the message contains `git_repository_untrusted` (`failure does not carry the typed Git trust code: %s`);
3. it does not contain `next_transition` (`failure still advises refreshing the transition, which cannot change Git
   trust: %s`);
4. it contains `Restart the host process` (`failure carries no instruction the caller can carry out: %s`);
5. it contains neither `repo` nor the current `HOME` value (`failure leaked a private path: %s`);
6. `reviewScrubDefectReportField(message)` returns the message unchanged (`failure is not path-safe; privacy gate
   rewrote it to %q`).

Keep the table shape so further operations can be added as rows.

#### G2. `TestUnrelatedRepositoryContextFailureIsNotLabelledUntrusted`

Behavior: an ordinary repository-context failure, even another git failure that exits 128, keeps its V2 resolution
code.

Setup: `reviewEnabledHome(t)`; `binding, _, repo := startedOpaqueCaptureBinding(t, "git-trust-unrelated")`; install
the shim with the not-a-repository text. Run the preflight as in G1.

Assertions: error non-nil (`preflight succeeded despite an unresolvable repository`); the message does not contain
`git_repository_untrusted` (`an unrelated git failure was mislabelled as a Git trust refusal: %s`); it contains
`rctx2_resolution_failed` (`unrelated Git failure lost its V2 resolution code: %s`); it does not contain `repo`
(`failure leaked a private path: %s`).

### File `review_status_phase_timings_test.go` (3 tests)

Production names: env var `reviewStatusPhaseTimingsEnvVar` = `LSH_STATUS_PHASE_TIMINGS`; writer seam
`reviewStatusPhaseTimingsWriter io.Writer` (default `os.Stderr`); detector `reviewStatusPhaseTimingsEnabled(args
[]string) bool`. The four STATUS phases print as `repository_identity_resolution=`, `snapshot_construction=`,
`implicit_base_range_derivation=`, `predecessor_consumption_ancestry=`; a phase that never started prints
`<phase>=[not measured]`; the line starts with `status_phase_timings:`.

#### P1. `TestReviewStatusPhaseTimingsEnabledDetection`

Behavior: the environment sets the default, flags override it in order (last wins), and `--` stops flag scanning.
For each row, `t.Setenv(LSH_STATUS_PHASE_TIMINGS, env)` then compare (`t.Errorf("args=%v env=%q got %v, want %v")`,
all rows run):

| # | Args | Env | Want |
|---:|---|---|---|
| 1 | none | `` | false |
| 2 | `--phase-timings` | `` | true |
| 3 | `--phase-timings=true` | `` | true |
| 4 | `--phase-timings=false` | `` | false |
| 5 | none | `1` | true |
| 6 | none | `true` | true |
| 7 | none | `0` | false |
| 8 | `--phase-timings=false --phase-timings` | `` | true |
| 9 | `--phase-timings --phase-timings=false` | `` | false |
| 10 | `--phase-timings=false` | `true` | false |
| 11 | `--phase-timings -- --phase-timings=false` | `` | true |
| 12 | `--phase-timings=false -- --phase-timings` | `` | false |

#### P2. `TestRunReviewStatusPhaseTimingsOptInAndSilence`

Behavior: STATUS writes the timing line only when the effective flag is on, and is silent otherwise.

Setup: `repo := initReviewCLIRepo(t)` (no review home: runs under the TestMain HOME). Point the writer seam at a
buffer. **Add** `t.Setenv("LSH_STATUS_PHASE_TIMINGS", "")`: the original does not, so an ambient value would break row
1 (hardening only; same coverage). Rows, each with the base arguments `status --contract <v2> --cwd <repo>` plus:

| # | Extra args | Output expected |
|---:|---|---|
| 1 | none | no |
| 2 | `--phase-timings --phase-timings=false` | no |
| 3 | `--phase-timings=false --phase-timings` | yes |
| 4 | `--phase-timings` | yes |

For each: reset both buffers; `RunReview(args, &stdout)` returns nil (Fatal `RunReview status: %v`). If no output is
expected, the timing buffer is empty (Fatal `expected silent stderr for %v, got %q`). If output is expected, it
contains each of the four `<phase>=` prefixes (`t.Errorf("missing phase %q in %s")`).

#### P3. `TestRunReviewStatusTimeoutIncludesPhaseTimingsInCause`

Behavior: when STATUS hits the facade timeout, the failure cause carries the phase timings, and phases that never
started read `[not measured]`.

Setup: writer seam → buffer; `reviewFacadeOperationTimeout` = 25 ms; `reviewFacadeCommandRunner` (`func(ctx,
[]string, io.Writer) error`) replaced by one that starts phase
`reviewtransaction.StatusPhasePredecessorConsumptionAncestry` with `reviewtransaction.StartStatusPhase(ctx, …)`
(ending it on return), waits for `ctx.Done()` and returns `ctx.Err()`.

Entry point: `RunReview([]string{"status", "--contract", <v2>, "--phase-timings"}, &stdout)` (no `--cwd`; the stub
never reads it). Assertions: an error is returned (`expected timeout error`); `decodeReviewIntegrationFailure` on
stdout gives code `operation_timeout`, phase `pre_native`, a cause containing `predecessor_consumption_ancestry=`, and
the timing buffer contains `status_phase_timings:` (one Fatal `unexpected failure: %+v`). Then for each of
`repository_identity_resolution=[not measured]`, `snapshot_construction=[not measured]`,
`implicit_base_range_derivation=[not measured]`: both the cause and the timing buffer contain it (Fatal `expected
unmeasured marker %q in cause/stderr`).

### File `review_version_stamp_test.go` (2 tests)

Background: a tester saw `lsh --version` say `2.2.0-rc.1` while `doctor` on the same binary reported a pseudo-version
with `+dirty`. Doctor and the defect report must name the stamped `AppVersion`.

#### V1. `TestLshVersionMatchesTheStampedAppVersion`

Set `AppVersion = "2.2.0-rc.1"`. `reviewLshVersionAndCommit()` returns version `2.2.0-rc.1` (Fatal `resolved version =
%q, want the stamped %q`). `doctorInvokedLshClause("")` (real `osExecutableDoctor`, i.e. the test binary): if the
clause is non-empty it must contain `2.2.0-rc.1` (Fatal `doctor names a different version than --version: %s`).

#### V2. `TestLshVersionFallsBackWhenNotStamped`

For `AppVersion` = `""` and then `dev`: `reviewLshVersionAndCommit()` returns a non-empty version (Fatal `AppVersion %q
resolved to an empty version`). (Under `go test` the fallback is `dev` or the build-info module version; the test only
pins non-empty.)

### File `install_engram_binary_test.go` (5 tests)

Theme: how `lsh install --component engram` acquires the Engram binary on macOS (download for stable, `go install …@main`
for beta) and that the acquired binary, not a PATH `engram`, is what the version gate, the protocol probe and `engram
setup` run. Local helper `verifyReportRequiresFile(report verify.Report, path string) bool` (true when any check ID is
`verify:file:<path>`, whatever its status; `cli-c1.md:825` reserves the name).

**PATH hygiene (hardening, same coverage).** The download path and the beta path prepend a directory to the process
`PATH` (`addUserPath` → `system.AddToUserPath`, and `osSetenv` for beta). The original restores PATH only in E2 and E4,
so E1 leaks `/tmp` and E3 nothing (its `addUserPath` is stubbed). In every test, start with
`t.Setenv("PATH", os.Getenv("PATH"))` so the value is restored. In E1 also call `useMissingStandardExecutablePaths(t)`
so a Homebrew `engram` on the developer's machine cannot bypass the download (the original relies on there being
none).

Common setup for E1–E3 and E5: `home := t.TempDir()`; `osUserHomeDir` → `home`; `cmdLookPath` =
`missingBinaryLookPath`; detection = `macOSDetectionResult()`. Install arguments are
`--agent claude-code --component engram` unless stated.

#### E1. `TestRunInstallDarwinEngramUsesDownloadNotGoInstall`

Behavior: stable macOS install downloads Engram, never `go install`s it.
Setup: common; `runCommand` = a `commandRecorder`'s `record`; `engramDownloadFn` returns `/tmp/fake-engram`, nil.
`RunInstall` returns no error (Fatal `RunInstall() error = %v`); `result.Verify.Ready` is true (Fatal `verification
ready = false, report = %#v`); no recorded command contains both `go install` and `engram` (Fatal `macOS engram install
should NOT use go install, got command: %s`).

#### E2. `TestRunInstallEngramDownloadAddsBinDirToPath`

Behavior: after a download, the binary's directory is on PATH so later steps find it.
Setup: `useMissingStandardExecutablePaths(t)`; common; recorder as `runCommand`; create `<home>/engram-bin` (0755);
`engramDownloadFn` returns `<home>/engram-bin/engram`. `RunInstall` succeeds; then `os.Getenv("PATH")` contains
`<home>/engram-bin` (Fatal `PATH should contain engram bin dir %q after download, got PATH=%q`). `addUserPath` is the
real seam here.

#### E3. `TestRunInstallFreshEngramDownloadUsesDownloadedBinaryForVersionProbeAndSetup`

Behavior: with a fresh download, the version gate, the protocol probe and `engram setup` all use the downloaded path,
even when adding it to the user PATH fails.
Setup: `useMissingStandardExecutablePaths(t)`; common; recorder; binary path `B` = `<home>/engram-bin/engram` (the
directory is not created); `addUserPath` Fatals `addUserPath() dir = %q, want %q` unless called with
`<home>/engram-bin`, and returns `os.ErrPermission` (the install must tolerate it); `verifyEngramVersionCommand`
records its argument and returns `engram 1.18.0`; `probeEngramProtocolFlagCommand` records its command argument and
returns `Usage: engram setup <slug> [--protocol=slim|full]\n`; `engramDownloadFn` returns `B`.
Assertions after a successful `RunInstall`: some recorded command starts with `B + " setup "` (Fatal `expected setup to
use downloaded binary %q, got commands: %v`); no recorded command starts with `engram setup ` (Fatal `engram setup
should use downloaded binary %q, got commands: %v`); the version command was `B` (`expected version gate to use
downloaded binary %q, got %q`); the probe command was `B` (`expected protocol probe to use downloaded binary %q, got
%q`).

#### E4. `TestRunInstallBetaEngramUsesMainGoInstallAndInstalledBinary`

Behavior: the beta channel builds Engram from `main` with `go install` even when an `engram` is already on PATH, and
then uses the installed binary in `GOBIN`.
Setup: `home := t.TempDir()`; `gobin` = `<home>/go-bin`; `B` = `<gobin>/engram`. `osUserHomeDir` is **not** stubbed
(TestMain HOME). `cmdLookPath`: `engram` → `/usr/local/bin/engram`, `go` → `/usr/local/bin/go`, anything else
`missingBinaryLookPath`. `goEnv` returns `{"GOBIN": gobin, "GOPATH": <home>/go}`. Recorder as `runCommand`; version and
probe `…Command` seams recording as in E3. Restore PATH.
`RunInstall([]string{"--agent", "claude-code", "--component", "engram", "--channel", "beta"}, macOSDetectionResult())`
succeeds. Assertions: one recorded command equals exactly `go install
github.com/Gentleman-Programming/engram/cmd/engram@main` (Fatal `expected beta engram go install from main, got
commands: %v`); some command starts with `B + " setup "` (`expected setup to use beta engram binary %q, got commands:
%v`); the version command was `B`; the probe command was `B` (messages as E3 with `beta engram binary`).

#### E5. `TestRunInstallClaudeGuidanceDoesNotAutoInstallEngram`

Behavior: Engram is user-owned; installing ordinary guidance never downloads it or writes its MCP entry.
Setup: common (with `home`); `runCommand` returns nil for everything; `engramDownloadFn` Fatals `ordinary guidance must
not download Engram`. `RunInstall([]string{"--agent", "claude-code", "--components", "persona"}, macOSDetectionResult())`
returns no error and a ready report (Fatal `install: %v, report: %#v`). The report requires the file
`claude.RulePath(home, claude.RuleCommits)` (the lsh-owned commits rule, Claude's global persona guidance;
Fatal `guidance not verified at %q: %#v`). `<home>/.claude.json` does not exist (Fatal `implicit Engram MCP config:
%v` unless `os.IsNotExist`).

---

## References

### To the file basenames (`git grep`, outside the files themselves)

| File | References |
|---|---|
| `protocol_probe_test.go` | Go: `internal/cli/testhelpers_test.go:31` (comment). Docs: `cli-c1.md:826`, `cli-c4.md:660`, `test-triage.md:96`, `test-triage.tsv:131`, `tests-k0.md:363`, `tests-k1.md:48`, `tests-k10.md:90,109,910`, `tests-k11.md:101`, `tests-k12.md:102`, `tests-k13.md:127`, `tests-k14.md:135`, `tests-k15.md:173`, `tests-k16.md:202`, `tests-k17.md:178`, `tests-k18.md:159,937`, `tests-k19.md:28,146,1221`, `tests-k6.md:89`, `tests-k8.md:934` |
| `doctor_tool_probe_test.go` | `cli-c3.md:686`, `test-triage.tsv:113`, `tests-k23.md:85,96,767` (do not confuse with production `doctor_tool_probe.go` and the kept `doctor_tool_probe_unix_test.go`) |
| `review_captured_lens_helper_test.go` | `cli-r6.md:822`, `test-triage.md:98`, `test-triage.tsv:173`, `tests-k0.md:706`, `tests-k10.md:126`, `tests-k15.md:176`, `tests-k17.md:187,957`, `tests-k18.md:168,936` |
| `review_context_entrypoints_test.go` | `cli-r1a.md:1221,1326`, `test-triage.md:99`, `test-triage.tsv:185`, `tests-k10.md:85,131`, `tests-k11.md:94,996`, `tests-k12.md:105,745`, `tests-k13.md:131`, `tests-k14.md:54,146`, `tests-k15.md:51,178`, `tests-k16.md:206,1095`, `tests-k3.md:87`, `tests-k6.md:83` |
| `review_git_trust_test.go` | `test-triage.md:103`, `test-triage.tsv:211`, `tests-k16.md:208,1093`, `tests-k23.md:740` (cites the tsv row) |
| `review_legacy_start_test_helper_test.go` | `cli-r1a.md:1217`, `test-triage.md:99`, `test-triage.tsv:221`, `tests-k0.md:514`, `tests-k10.md:130`, `tests-k11.md:106,996`, `tests-k13.md:132`, `tests-k14.md:147`, `tests-k15.md:179`, `tests-k16.md:207,1096`, `tests-k17.md:189,957`, `tests-k18.md:169,937`, `tests-k6.md:96` |
| `review_lock_contention_test.go` | `test-triage.md:99`, `test-triage.tsv:225`, `tests-k14.md:148`, `tests-k15.md:177`, `tests-k6.md:93` |
| `review_status_timing_test.go` | `cli-r1a.md:1325,1366`, `cli-r2.md:1124`, `test-triage.md:103`, `test-triage.tsv:315` |
| `review_test_helpers_test.go` | `cli-r1a.md:1216`, `cli-r8.md:1144`, `test-triage.md:98`, `test-triage.tsv:326`, `tests-k0.md:507`, `tests-k13.md:133`, `tests-k15.md:175`, `tests-k16.md:205,1095`, `tests-k17.md:188,957`, `tests-k18.md:167,936`, `tests-k19.md:156,1221`, `tests-k23.md:87,92`, `tests-k6.md:100` |
| `review_version_consistency_test.go` | `cli-c3.md:688`, `cli-r4.md:1251,1288`, `test-triage.md:103`, `test-triage.tsv:341` |
| `run_engram_download_test.go` | `cli-c1.md:860`, `test-triage.md:102`, `test-triage.tsv:347`, `tests-k10.md:111,873-874` |
| `run_install_test.go` | `cli-c1.md:814,858`, `test-triage.tsv:349`, `tests-k10.md:52,118`, `tests-k6.md:82` |
| `run_test.go` (internal/cli) | `cli-c1.md:858`, `test-triage.tsv:356` (`tests-k4.md` means `internal/gofmtcheck/run_test.go`; `review_run_test.go` is another file) |

No reference in `CLAUDE.md`, `docs/specs/prompts/**`, scripts or other Go packages.

### To test and helper names

No document or Go file cites any of the twelve test names. Helper names cited by documents:

| Name | Cited by | Action |
|---|---|---|
| `LSH_TEST_CLI_STANDIN` | `tests-k10.md:93,414`, `tests-k19.md:28,146,393,457`, `tests-k1.md:48`; Go `review_managed_assets_gate_test.go:475,609` | Keep name and value `1`. |
| `pinGoCachesBeforeHomeIsolation`, `RunInstall`, `verifyReportRequiresFile` | `cli-c1.md:813-826` (names non-test code must not declare) | Keep the names. |
| `checkToolBinaries`, `checkOneTool`, `stubDoctorToolProbe` | `cli-c3.md:624-625` (same kind of list), `tests-k23.md:85,96,767`, `test-triage.tsv:113` | Drop the first two; the list stays a harmless reservation. |
| `startFacadeReview`, `startFacadeReviewForRuntime`, `prepareReviewFacadeCompactAtomicStart`, `runLegacyFacadeStartForTest(Bytes)`, `stubClaudeProviderResult`, `providerTargetedValidationPayload`, `reviewContextCommandForTest`, `reviewContextEntrypointForTest` | `cli-r1a.md:1216-1222` (reserved list) | Keep the names with callers; the others may go. |
| `RunReviewFacadeStart`, `RunReviewStatus`, `RunReviewFacadeValidate`, `captureReviewCLIResultFiles`, `runLegacyFacadeStartForTest`, `seedHistorical*`, `captureCompactTestReview`, `startLowRiskFacadeReview`, `corroborateRefuterClaimsForTest`, `reviewProviderRequestHashForTest`, `providerTestAdapter`, `startedOpaqueCaptureBinding` | the "Shared dependencies" tables of `tests-k0`, `k1`, `k3`, `k6`, `k10`–`k19`, `k23` | Same names, new host files (update the "Defined in" column, below). |

### Spec edits in the rewrite commit

- `test-triage.md:96-103` and `test-triage.tsv` rows 113, 131, 173, 185, 211, 221, 225, 315, 326, 341, 347, 349, 356:
  K24 resolved these files (rewritten into the files of the Summary, originals deleted).
- The "Defined in" columns and prose that name the deleted basenames (`tests-k0`, `k1`, `k3`, `k6`, `k10`–`k19`,
  `k23`, `cli-c1.md:814,826,858,860`, `cli-c3.md:686,688`, `cli-c4.md:660`, `cli-r1a.md:1216-1221,1325-1326,1366`,
  `cli-r2.md:1124`, `cli-r4.md:1251,1288`, `cli-r6.md:822`, `cli-r8.md:1144`): point them at the new files.
- `tests-k23.md:85`: `stubDoctorToolProbe` now lives in `doctor_boundary_test.go`.
- `internal/cli/testhelpers_test.go:31`: its comment names `protocol_probe_test.go`; change to `testmain_test.go`
  (a one-line comment edit in a kept file; include it in the writer's edit surfaces).

## Done when

1. The eight new files exist, `stubDoctorToolProbe` is in `doctor_boundary_test.go`, and the thirteen originals are
   deleted; the 12 tests pass under their original names.
2. The overlay check of this document, rerun against the new tree with the new files emptied, names exactly the
   declarations in the users tables (proof that no shared helper was renamed).
3. A stand-in smoke still works: `go test -count=1 -run '^(TestNegotiatedBoundStatusResumesSameCaptureAfterManagedAssetsConverge|TestManagedAssetsContinuationUsesInvokingExecutable)$' ./internal/cli`
   (the two `LSH_TEST_CLI_STANDIN` users) passes.
4. `go vet ./...`, `scripts/test.sh -count=1` (or `go test ./...`) and `scripts/deadcode-ratchet.sh` pass.
5. The spec references above are updated in the same commit.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/doctor_tool_probe_test.go` | deleted; rewritten as `internal/cli/doctor_boundary_test.go` (this unit) |
| `internal/cli/doctor_tool_probe_unix_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (this unit) |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (this unit) |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (this unit) |
| `internal/cli/review_git_trust_test.go` | deleted; rewritten as `internal/cli/review_git_trust_refusal_test.go` (this unit) |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (this unit) |
| `internal/cli/review_lock_contention_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (this unit) |
| `internal/cli/review_run_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_timing_test.go` | deleted; rewritten as `internal/cli/review_status_phase_timings_test.go` (this unit) |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (this unit) |
| `internal/cli/review_version_consistency_test.go` | deleted; rewritten as `internal/cli/review_version_stamp_test.go` (this unit) |
| `internal/cli/run_engram_download_test.go` | deleted; rewritten as `internal/cli/install_engram_binary_test.go` (this unit) |
| `internal/cli/run_install_test.go` | deleted; rewritten as `internal/cli/install_fixtures_test.go` (this unit) |
| `internal/cli/run_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestCursorJudgmentDayCLISmoke`, `TestRunInstallRefusesMissingKimiRegardlessOfUVPresence`.
