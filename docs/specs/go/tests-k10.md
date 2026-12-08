# K10: install, doctor and git edge-case tests in internal/cli

Unit K10 rewrites, clean-room, nine inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md` (row K10). A writer builds the new files from this document alone;
then the originals are deleted in the same commit. Every scenario, table row and assertion below has to survive.

**Snapshot.** Branch `feat/own-license-rewrite` at `12fa23d27`. All 43 test functions in scope pass today on macOS,
with 19 subtests, of which 2 skip on every non-Windows host (`go test -count=1 -v -run '^(<names>)$' ./internal/cli`,
about 34 s; `TestRunDoctorToolExecution` alone takes about 11 s). `TestRunDoctorToolExecution` skips as a whole under
`-short`. `TestRunInstallReturnsStatePersistenceFailure` skips when the file system refuses a symlink.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Local helpers | Proposed new file |
|---|---:|---:|---|---|
| run_integration | 1,122 | 21 | 3 shared + 4 dead + 1 const (dead) | `install_e2e_test.go` |
| install_sync_convergence | 166 | 2 (2 subtests) | 3 | `install_e2e_test.go` |
| doctor_tool_execution | 186 | 1 (9 subtests, 2 skip off Windows) | `init()` hang helper | `doctor_probe_e2e_test.go` |
| doctor_tool_probe_unix | 24 | 0 | 1 | `doctor_probe_e2e_test.go` |
| review_repository_context | 479 | 7 (4 subtests) | 2 shared + 2 (1 dead) | `review_context_e2e_test.go` |
| review_cross_repository_lifecycle_root | 239 | 1 (2 subtests) | 6 | `review_context_e2e_test.go` |
| review_unborn | 188 | 4 | 1 shared + 3 | `review_git_edges_e2e_test.go` |
| review_bare_repository | 121 | 3 | 1 var | `review_git_edges_e2e_test.go` |
| review_repository_bootstrap | 130 | 4 (2 subtests) | 1 | `review_git_edges_e2e_test.go` |
| **total** | **2,655** | **43** | | 4 new files |

No file with any of the four proposed names exists in `internal/cli`, and no spec in the repository names them
(`git grep` of each stem is empty). Every new file is `package cli` (internal: the tests touch unexported identifiers
and package seams).

**Names.** Keep every `Test…` name unchanged (no other file cites one, but the triage TSV and the C1/C3/R7 specs list
these files as the cover of unpinned paths, so the names are the stable handle). Local helper names are free **except
six that kept files call** (see "Cross-file dependencies"); keep those with the exact signature.

**Platform.** The repository is macOS-only. Nothing in these files has a `//go:build` line; `_unix` in
`doctor_tool_probe_unix_test.go` is not a suffix the Go tool interprets. Add no build constraint.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf`; "Error" means `t.Errorf` (record and continue). Everything is Fatal unless this
  spec says Error.
- "Seams" are package variables the tests replace and must restore on cleanup (`t.Cleanup`; the originals save and
  restore by hand, which is equivalent): `osUserHomeDir`, `runCommand`, `cmdLookPath`, `osStat`, `engramDownloadFn`,
  `verifyEngramVersionCommand`, `probeEngramProtocolFlagCommand`, `installCommunityToolWithHome` (all in `run.go`),
  `backup.UserHomeDirFn`, and the doctor seams `osUserHomeDirDoctor`, `httpGetFn`, `availableBytesFn` (`doctor.go`).
- "Present lookPath" means `cmdLookPath = func(name) { return "/usr/local/bin/" + name, nil }`. "Missing lookPath"
  means `missingBinaryLookPath` (below). "Quiet runner" means `runCommand = func(string, ...string) error { return nil }`.
- No test uses `t.Parallel`, and none may: they replace package seams, call `t.Setenv`, and change the process cwd
  (`t.Chdir` or `os.Chdir`).
- `V2` means `ReviewIntegrationContractV2` = `lsh.review-integration/v2`. `H(c)` means `"sha256:" + 64 × c`, e.g.
  `H(f)` = `sha256:ffff…` (64 `f`).
- Install calls use `RunInstall(args, detection)`, the test wrapper in `run_install_test.go` (`PrepareInstall` then
  `RunPreparedInstall`). "Empty detection" is `system.DetectionResult{}`.

### Production identifiers and values used

| Identifier | Value |
|---|---|
| `doctorToolProbeTimeout` (`doctor_tool_probe.go`) | `5 * time.Second` (rendered `5s`) |
| `doctorProbePipeGrace` (`cmd.WaitDelay` of a probe) | `100 * time.Millisecond` |
| `engramHealthEnvVar` | `ENGRAM_BASE_URL` |
| `diskWarnThreshold` | `100 << 20` (104,857,600) |
| `reviewImmutableTransportUnsupportedCode` | `immutable_review_transport_unsupported` |
| `ReviewMutationNotStarted` | `not_started` |
| `reviewtransaction.ReviewRepositoryContextCapability` | `review.opaque_repository_context` |
| `reviewtransaction` states and kinds | `StateReviewing` = `reviewing`, `StateApproved` = `approved`, `ProjectionWorkspace` = `workspace`, `ProjectionStaged` = `staged`, `GatePreCommit` = `pre-commit`, `GatePrePush` = `pre-push`, `GatePrePR` = `pre-pr`, `EvidenceDeterministic` = `deterministic`, `CausalIntroduced` = `introduced` |
| R7 incident codes (`review_incident.go`) | `rctx2_binding_unusable`; `rctx2_resolution_failed`, whose action text begins `inspect the underlying cause; …` |
| bare refusal (`reviewtransaction/snapshot.go`) | `review needs a working tree: <path> is a bare repository, and a review candidate is a working-tree diff; run the same command again from a checkout, or point it at one with ` + "`--cwd <path-to-a-checkout>`" |
| empty-candidate hint (`review_facade.go`) | `the candidate has no pending changes; already-committed work can be reviewed by rerunning review start with --base-ref <commit> naming the base to compare against` |
| status help detail (`review_facade_exec.go`) | `… initialize local Git only for a genuinely unversioned workspace.` |
| install errors (`run.go`, `install_engram.go`) | `execute install pipeline: …`; `persist install state: …` (and `persist install state preflight: …`); `engram setup for "<agent>": …` |
| dry-run platform line (`dryrun.go`) | `os=<os> distro=n/a package-manager=n/a status=<status>` |

Production entry points: `RunDoctor(ctx, w) error` (`doctor.go`), `RunSync(args) (SyncResult, error)` (`sync.go`,
fields `FilesChanged int`, `ChangedFiles []string`), `NormalizeInstallFlags` (`validate.go`), `ExecuteTUIInstall`,
`ResolveInstallProfile` (`run.go`), `RenderDryRun` (`dryrun.go`), `resolveAdapters(ids []model.AgentID)
[]agents.Adapter` and `componentPathsWithWorkspaceScoped(homeDir, workspaceDir string, scope InstallScope, selection
model.Selection, adapters []agents.Adapter, component model.ComponentID) []string` (`install_paths.go`), `RunReview`
(`review_facade.go`), `RunReviewCaptureResult` (`review_artifact.go`), `RunReviewMode` (`review_mode.go`),
`validReviewCapabilitySHA256` (`review_capabilities.go`), `reviewtransaction.CompactAuthoritativeStore`,
`DiscoverCompactStores`, `ResolveReviewRepositoryContext`, `DeriveReviewRepositoryContextHandle`,
`planner.NewResolver(planner.MVPGraph()).Resolve`, `statecoord.WithLock`, `state.Write`, `state.WriteReconciled`,
`state.Path`, `(*state.InstallState).SetSelection`, `communitytool.InjectCodeGraphGuidanceIfSelected`,
`communitytool.HasManagedCodeGraphGuidance`, `pathidentity.SameDirectory`. Two "entry points" are test-only wrappers
in a kept file, `review_context_entrypoints_test.go`: `RunReviewFacadeStart` and `RunReviewStatus` (the START and
STATUS commands bound to `context.Background()`).

## Package sandbox: TestMain (not part of K10; do not recreate)

`TestMain` lives in `protocol_probe_test.go` (kept scaffolding, `unsure`). What K10 relies on, in order:

1. `testenv.Isolate()` neutralises ambient runtime-dir overrides such as `XDG_CONFIG_HOME`.
2. When `LSH_TEST_CLI_STANDIN=1` the binary acts as a CLI stand-in (only `sync`) and exits. K10 never sets it.
3. Unsets `LSH_CHANNEL`, pins `GOPATH`/`GOCACHE`, then sets `HOME` and `USERPROFILE` to a fresh
   `os.MkdirTemp("", "lsh-cli-test-home-*")`. Tests that call neither `reviewModeHome` nor `reviewEnabledHome` run
   under that HOME (review mode off).
4. Stubs: `engramDownloadFn` returns error `engram download not available in tests`; `verifyEngramVersion` and
   `probeEngramProtocolFlag` (the PATH-resolved variants, not the `…Command` variants) return errors;
   `installCommunityToolWithHome` and `installCommunityToolWithOptions` only inject the managed CodeGraph guidance
   (`communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, [id])`) and return `communitytool.Result{Tool: id}`;
   `claude.LookPathOverride` reports every agent present at `/usr/local/bin/<name>`.
5. After `m.Run()`: `testsupport.Cleanup()`, removes the temp HOME, exits with the code.

Two rollback tests depend on step 4: the default `engramDownloadFn` failure is the forced component failure.

Package `init()` functions run **before** `TestMain`. The doctor hang helper (File 2) is an `init()` for that reason:
a re-executed copy of the test binary must start hanging before `TestMain` touches HOME or anything else.

The comment in `protocol_probe_test.go:31` says the engram defaults match "the exact-argv assertions in
run_integration_test.go". No such assertion is left in `run_integration_test.go` (the exact-argv checks live in
`run_engram_download_test.go` and `engram_offpath_test.go`); the comment is already stale and will name a deleted
file after K10. Doc-only follow-up.

## Shared dependencies (not part of K10; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `RunInstall(args []string, detection system.DetectionResult) (InstallResult, error)` | `run_install_test.go` (helper file) | `PrepareInstall` then `RunPreparedInstall`. |
| `installTestHome(t) string` | `testhome_test.go` (owner-written) | `t.TempDir()`; sets `APPDATA=<home>/AppData/Roaming`; seams `osUserHomeDir` → home, quiet runner, `cmdLookPath = missingBinaryLookPath`; restores on cleanup. **Calls `missingBinaryLookPath`, which K10 defines.** |
| `useMissingStandardExecutablePaths(t)` | `engram_offpath_test.go` (owner-written) | Seam `osStat` returns `(nil, os.ErrNotExist)` for every path, restored on cleanup. Makes engram invisible at its standard install paths. |
| `readOptionalFile(t, path) string`, `claudeGlobalGuidance(t, home) string`, `isClaudeOrchestratorSkill(name string) bool` | `claude_global_guidance_helpers_test.go` (owner-written) | `readOptionalFile`: file text or `""` when absent; Fatal on other errors. `claudeGlobalGuidance`: the concatenated text of the installed Claude rules followed by each `agentguidance.ClaudeGlobalSkillNames()` skill's `SKILL.md` under `<home>/.claude/skills/`. `isClaudeOrchestratorSkill`: membership in `ClaudeGlobalSkillNames()`. |
| `reviewModeHome(t) string`, `reviewEnabledHome(t) string`, `initReviewCLIRepo(t) string`, `runReviewCLIGit(t, repo, args...) string`, `decodeStrictReviewJSON(t, payload, target)`, `decodeReviewIntegrationFailure(t, payload) ReviewIntegrationFailure`, `writeReviewCLIJSON(t, path, value)`, `configureCLIReviewPublicationRemote(t, repo, branch)`, `assertEnabledUnmanagedGatePayload(t, payload, gate)` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md`. `reviewModeHome`: fresh `t.TempDir()` as HOME and USERPROFILE (review mode off). `reviewEnabledHome`: `reviewModeHome` plus install state with review mode on. `initReviewCLIRepo`: canonical (symlink-resolved) temp dir, identity `test@example.com`/`Test`, `core.autocrlf false`, one commit `base` with `tracked.txt` = `base\n`. `runReviewCLIGit` runs `git -C <repo> …`, returns combined output **untrimmed**, Fatal on error. `decodeStrictReviewJSON` refuses unknown fields. `decodeReviewIntegrationFailure` decodes strictly and Fatals unless `Validate()` passes. `writeReviewCLIJSON`: two-space indented JSON plus newline, mode 0644. `configureCLIReviewPublicationRemote`: bare clone at `<t.TempDir()>/origin.git`, `remote add origin`, branch tracking config. `assertEnabledUnmanagedGatePayload`: schema `ReviewValidateSchema`, result `GateInvalidated`, not allowed, action `reviewDeliveryPolicyAction`, delivery `RDDDeliveryUnmanaged`, context exactly `{gate: <gate>}`, and none of the receipt/approval words. |
| `writeReviewStartCandidate(t, repo, path, contents, mode)`, `runNegotiatedReviewStart(t, repo, lineage) ReviewIntegrationStartResult`, `boundNegotiatedStartArgs(t, args) []string`, `decodeNegotiatedReviewStart(t, payload) ReviewIntegrationStartResult` | `review_start_contract_test.go` (e2e unit) | `writeReviewStartCandidate` creates parent dirs, writes the file and `git add`s it when it was untracked. `boundNegotiatedStartArgs` appends `--target <snapshot identity>` and `--projection workspace` unless a projection is given. `runNegotiatedReviewStart` runs a bound negotiated START (contract V2) for the lineage and decodes it. `decodeNegotiatedReviewStart` decodes strictly. |
| `admittedReviewerPayloadForTest(t, repo, record, lens, order, evidence...) []byte` | `review_artifact_test.go` (e2e unit) | JSON of a completed-inspection reviewer result over every frozen path, no findings; evidence defaults to `["inspection: reviewed every frozen candidate path"]`. |
| `assertApprovedAcknowledgementTransition(t, transition *ReviewTransitionExecution, repo, lineage, target, revision string)`, `assertApprovedCompactAuthorityBurned(t, store, lineage)`, `captureCleanCLIReviewerResult(t, repo, started, order, stdout)` | `review_last_event_closure_test.go` (e2e unit) | The first requires operation `review.acknowledge-approved`, the binding (lineage, target, revision), exactly five arguments: `cwd`=repo, `lineage`, `target`, `expected-revision`=revision, each with its canonical token, then `token` with a 64-char value. The second acknowledges a pending approval if any, then requires the lineage's v2 record, effect markers and incidents to be gone. The third captures a zero-finding reviewer result for `order`. |
| `captureReviewCLIResultFiles(t, repo, lineage, resultPaths []string) error` | `review_captured_lens_helper_test.go` (helper file) | Requires one result file per selected lens (in lens order) and captures each; returns the first error. |
| `captureCorrectionPlanFromCurrentStatus(t, cwd, lineage string, correctionLines int)` | `review_correction_plan_request_test.go` (e2e unit) | Corroborates pending refuter claims when the record is still `reviewing`, runs negotiated STATUS for the lineage with the projection/base flags of the frozen target, and captures the correction plan it offers. |
| `captureCLIReviewerResult(t, repo string, started ReviewFacadeStartResult, order int)` | `review_capture_result_lifecycle_test.go` (e2e unit) | Preflight with `--cwd/--lineage/--target/--lens/--order`, then captures a completed-inspection, zero-finding result over the preflight's changed paths. |
| `runConsentRelayStart(t, args) *bytes.Buffer`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult`, `invocationArgs(t, invocation string) []string` | `review_consent_relay_test.go` (e2e unit) | The first Fatals unless `RunReview(args)` succeeds and returns stdout. The second decodes strictly. The third splits a printed `lsh review start …` command and returns the words from `start` on. |
| `runLegacyFacadeStartForTest(t, args, stdout) error` | `review_legacy_start_test_helper_test.go` (helper file) | The retired direct facade START (flags `--cwd`, `--lineage`, `--projection`, `--base-ref`, …), writing a `ReviewFacadeStartResult` JSON. |
| `RunReviewFacadeStart(args, stdout) error`, `RunReviewStatus(args, stdout) error` | `review_context_entrypoints_test.go` (helper file) | Package vars wrapping the context-taking commands with `context.Background()`. |
| `compileWholePublishedReviewSchema(t, version, name) *jsonschema.Schema`, `validatePublishedReviewSchema(t, schema, payload)` | `compat_published_schema_test.go` (K6, rewritten) | Compile `contracts/review-integration/<version>/schemas/<name>` with every sibling schema; validate a payload, Fatal on rejection. |

Several hosts are themselves e2e or helper files that later units rewrite. Whichever unit lands later keeps these
names, or moves them to a shared fixture file.

---

## File 1: `install_e2e_test.go`

Replaces `run_integration` and `install_sync_convergence`. Theme: the real install pipeline end to end (apply,
verification, rollback, engram setup paths, dry-run parity, idempotency) and that the first sync after an install is a
no-op.

### Shared helpers (keep the names and signatures; kept files call them)

1. **`missingBinaryLookPath(name string) (string, error)`**: returns `"", exec.ErrNotFound` for every name.
2. **`macOSDetectionResult() system.DetectionResult`**: `System: {OS: "darwin", Arch: "arm64", Shell: "/bin/zsh",
   Supported: true, Profile: {OS: "darwin", Supported: true}}`; everything else zero.
3. **`commandRecorder`** (type; used as `&commandRecorder{}`, so the zero value must work):
   - `(r *commandRecorder) record(name string, args ...string) error`: appends `name + " " + strings.Join(args, " ")`
     (exactly `fmt.Sprintf("%s %s", …)`: a call with no args records `name` plus one trailing space) and returns nil.
     Kept files match prefixes such as `<path> setup ` and exact strings such as
     `go install github.com/Gentleman-Programming/engram/cmd/engram@main`, so keep this format byte for byte.
   - `(r *commandRecorder) get() []string`: a copy of the recorded commands in call order.
   - A mutex guards both methods (the pipeline may record from more than one goroutine).

### Local helpers (names free)

4. **Install seam stub** `(t, home, lookPath, run)`: sets `osUserHomeDir` → `home`, `runCommand` → `run`,
   `cmdLookPath` → `lookPath`, restored on cleanup. Optional: the originals inline this. `installTestHome` is not a
   drop-in (it always installs missing lookPath and sets `APPDATA`).
5. **Convergence home** `(t) string`: `home := installTestHome(t)`; `t.Setenv("XDG_CONFIG_HOME", <home>/.config)`;
   then `cmdLookPath = func(name) { return <home>/bin/<name>, nil }` (every binary "installed"; the restore of
   `installTestHome` covers it). Returns home.
6. **Managed-tree snapshot** `(t, root) map[string]string`: walk `root`; skip the directory `.lsh/backups` entirely and
   the file `.lsh/state.json` (its sync timestamp moves); key = path relative to root, value = file content. Fatal
   `snapshot <root>: <err>` on any walk or read error.
7. **Same-tree assertion** `(t, step string, before, after map[string]string)`, all Error: for each path in `after`
   absent from `before`: `<step> created <path>`; present with different content: `<step> rewrote <path>` plus both
   contents; for each path in `before` absent from `after`: `<step> removed <path>`.

**Dead code, do not recreate** (no caller anywhere): `assertFileContains`, `assertFileNotContains`,
`stringSliceContains`, the const `engramInitCommandForTest` (`npm exec --yes --package gentle-engram@latest --
pi-engram init`), the type `failingPersonaInstallStep` (ID `test:fail-after-persona`, error `forced failure after
persona cleanup`). `docs/specs/go/cli-c1.md:812-826` lists these among names production code must not declare;
dropping them only makes that list longer than needed.

### Test: `TestRunInstallAppliesFilesystemChanges`

Rule: a real install of one component writes its files and verifies ready.

Setup: home = `t.TempDir()`; seams: quiet runner, missing lookPath. Step: `RunInstall(["--agent", "claude-code",
"--component", "permissions"], empty detection)`. Assert: no error; `result.Verify.Ready`; `<home>/.claude/settings.json`
exists (`os.Stat`).

### Test: `TestRunInstallReturnsStatePersistenceFailure`

Rule: when the final install-state commit fails, the install fails, the managed files it wrote are rolled back and the
previous state bytes stay unchanged.

Setup:
1. home = `t.TempDir()`; `t.Setenv` HOME and USERPROFILE to home; seams: quiet runner, missing lookPath.
2. `state.Write(home, state.InstallState{})`; read the bytes of `state.Path(home)` (= `<home>/.lsh/state.json`) as
   `original`.
3. Require `<home>/.claude/settings.json` absent (`os.IsNotExist`), else Fatal.
4. Rename `state.json` to `<home>/.lsh/persisted-state.json`, then symlink `state.json` → that target. If `os.Symlink`
   fails, `t.Skipf("state symlink unavailable: …")`.

Step: `RunInstall(["--agent", "claude-code", "--component", "permissions"], empty detection)`.

Assert: error non-nil and contains `persist install state` (today the post-apply write fails with `persist install
state: read existing file "<…>/.lsh/state.json": refusing to read symlink "<…>"`, after the apply succeeded);
`settings.json` absent again (rolled back); the bytes of `persisted-state.json` equal `original`.

### Test: `TestRunInstallRollsBackOnComponentFailure`

Rule: a component failure during apply rolls back files that existed before.

Setup: home = `t.TempDir()`; write `<home>/.claude/settings.json` = `{\n  "existing": true\n}\n` (dirs 0755, file 0644).
Seams: missing lookPath, `useMissingStandardExecutablePaths(t)`, `osUserHomeDir` → home, quiet runner. Keep the
TestMain `engramDownloadFn` stub (it fails; that is the forced failure).

Step: `RunInstall(["--agent", "claude-code", "--component", "engram"], empty detection)`.

Assert: error non-nil; message contains `execute install pipeline`; `settings.json` bytes equal the original.

### Test: `TestRunInstallWorkspaceScopeRollback_SurfacesRealError`

Rule (upstream issue 2451): a workspace-scoped install records backup entries outside the user home; when a later step
fails, rollback must handle them and surface the real failure instead of a "must be under the user home directory"
validation refusal.

Setup: `useMissingStandardExecutablePaths(t)`; home and workspace = two `t.TempDir()`s; seams: missing lookPath,
`osUserHomeDir` → home, quiet runner; chdir to workspace (restore on cleanup; `t.Chdir` is equivalent);
`engramDownloadFn = func(system.PlatformProfile) (string, error) { return "", os.ErrPermission }`, restored on cleanup.

Step: `RunInstall(["--scope", "workspace", "--agent", "claude-code", "--component", "engram"],
macOSDetectionResult())`.

Assert: error non-nil; message does **not** contain `user home directory`; message contains `permission` (from
`os.ErrPermission`, "permission denied").

### Test: `TestRunInstallMacOSDryRunSkipsVerification`

Step: `RunInstall(["--dry-run"], macOSDetectionResult())`, no seams. Assert: no error; `result.DryRun` true;
`Verify.Passed == 0` and `Verify.Failed == 0`.

### Test: `TestRunInstallMacOSDryRunPlatformDecisionRendersCorrectly`

Step: same dry-run. Assert: `RenderDryRun(result)` contains `os=darwin distro=n/a package-manager=n/a status=supported`.

### Test: `TestRunInstallMacOSDryRunPlatformDecision`

Step: same dry-run. Assert: `result.Resolved.PlatformDecision.OS == "darwin"` and `.Supported` is true.

### Test: `TestRunInstallMacOSVerificationReportsReadyOnSuccess`

Setup as `TestRunInstallAppliesFilesystemChanges`. Step: the same `permissions` install with `macOSDetectionResult()`.
Assert: no error; `Verify.Ready`; `Verify.Failed == 0`.

### Test: `TestRunInstallMacOSRollbackStillWorks`

Same as `TestRunInstallRollsBackOnComponentFailure` with `settings.json` = `{\n  "macos-original": true\n}\n` and
detection `macOSDetectionResult()`. Same assertions (`execute install pipeline`; bytes unchanged).

### Test: `TestRunInstallEngramSkipsInstallWhenAlreadyOnPath`

Setup: home temp dir; present lookPath; `runCommand = recorder.record` on a fresh `commandRecorder`. Step: `RunInstall(
["--agent", "claude-code", "--component", "engram"], macOSDetectionResult())`. Assert: no error; `Verify.Ready`; no
recorded command contains both `go install` and `engram`.

### Test: `TestRunInstallEngramFallsBackToInjectWhenSetupFails`

Rule: in default (non-strict) mode a failing `engram setup claude-code` falls back to config injection and the install
succeeds.

Setup: home temp dir; present lookPath; `engramPath` = `/usr/local/bin/engram`.
- `verifyEngramVersionCommand = func(command string) (string, error)`: Fatal `verify command = …` unless `command ==
  engramPath`; returns `"engram 1.20.0", nil`.
- `probeEngramProtocolFlagCommand = func(_ context.Context, command string) (string, error)`: Fatal unless `command ==
  engramPath`; returns `"Usage: engram setup <slug>", nil` (no protocol flag).
- `runCommand`: when `name == engramPath` and args are exactly `["setup", "claude-code"]`, set a flag and return
  `errors.New("setup failed")`; otherwise nil.

Step: `RunInstall(["--agent", "claude-code", "--component", "engram"], macOSDetectionResult())`.

Assert: no error; the flag is set (Fatal `did not execute the controlled setup failure path`); `Verify.Ready`;
`<home>/.claude/settings.json` exists.

### Test: `TestRunInstallEngramSetupStrictFailsWhenSetupFails`

Same setup plus `t.Setenv("LSH_ENGRAM_SETUP_STRICT", "1")` and `backup.UserHomeDirFn = func() { return home, nil }`
(restore validation accepts the temp home), restored on cleanup. Step: the same install. Assert, in this order: the flag
is set; error non-nil; message contains `engram setup for "claude-code"`.

### Test: `TestRunInstallEngramDefaultModeAttemptsClaudeSetup`

Setup: home; present lookPath; recorder runner (no version/probe stubs: the TestMain defaults stay). Step: the engram
install with `macOSDetectionResult()`. Assert: no error; `Verify.Ready`; some recorded command contains
`engram setup claude-code` (today `/usr/local/bin/engram setup claude-code`); Fatal lists the commands otherwise.

### Test: `TestRunInstallEngramUsesDirectDownloadNoGoRequired`

Rule: engram installs by direct binary download; Go is neither required nor installed.

Setup: home; `cmdLookPath` returns `"", exec.ErrNotFound` for everything (inline; same as missing lookPath); recorder
runner; `engramDownloadFn` → `"/tmp/fake-engram", nil`, restored. Step: the engram install with
`macOSDetectionResult()`. Assert: no error; `Verify.Ready`; no recorded command contains `apt-get install -y golang`;
none contains both `go install` and `engram`.

### Test: `TestRunInstallEngramNeverInstallsGo`

Setup as above but with `missingBinaryLookPath`. Assert: no error; `Verify.Ready`; no recorded command contains
`apt-get install -y golang` or `apt-get install -y go`.

### Test: `TestRunInstallDryRunMatchesActualInstall`

Rule: every file the dry-run plan names is created by the real install.

1. Dry run, no seams: `RunInstall(["--dry-run", "--agent", "claude-code", "--component", "permissions"], empty
   detection)`; Fatal on error; Fatal unless `DryRun`.
2. home = `t.TempDir()`. `adapters := resolveAdapters(dry.Resolved.Agents)`; expected paths = concatenation over
   `dry.Resolved.OrderedComponents` of `componentPathsWithWorkspaceScoped(home, "", ScopeGlobal, dry.Selection,
   adapters, component)`. Fatal `dry-run resolved zero file paths` when empty.
3. Seams: `osUserHomeDir` → home, quiet runner, missing lookPath. Real install with the same args minus `--dry-run`,
   empty detection; Fatal on error; Fatal unless `Verify.Ready`.
4. Every expected path must `os.Stat` without error; on misses, Error once with the count and once per missing path.

### Test: `TestRunInstallUpgradeIdempotency`

Rule: a second identical install changes nothing and never duplicates sections or MCP keys.

Setup: home; quiet runner; present lookPath. Args: `--agent claude-code --component skills --skills go-testing
--component engram --component persona`, empty detection.

Steps: run 1 (Fatal on error or not `Ready`); capture `guide1 = readOptionalFile(<home>/.claude/CLAUDE.md) +
claudeGlobalGuidance(t, home)` and `mcp1 = ` bytes of `<home>/.claude.json` (must exist, Fatal). Run 2 with the same
args (same checks); capture `guide2`, `mcp2`.

Assertions, all Error: `guide1 == guide2`; `mcp1 == mcp2`; `guide2` contains `## Agent Teams Orchestrator` at most once;
`guide2` contains `<!-- lsh:engram-protocol -->` zero times (the engram protocol lives in `rules/lsh-engram.md`);
`mcp2` contains the substring `"command"` (with quotes) exactly once.

### Test: `TestRunInstallExplicitSkillsFlagPopulatesSelection`

Rule: `--skills` installs exactly the named skills; `skills` does not pull in SDD (upstream issue 3554).

Setup: home; quiet runner; present lookPath. Step: `RunInstall(["--agent", "claude-code", "--component", "skills",
"--skills", "go-testing,work-unit-commits"], empty detection)`. Assert: no error; `Ready`;
`<home>/.claude/skills/go-testing/SKILL.md` and `…/work-unit-commits/SKILL.md` exist;
`…/sdd-init/SKILL.md` does not exist (`os.IsNotExist`); counting entries of `<home>/.claude/skills` that are
directories, are not orchestrator skills (`isClaudeOrchestratorSkill`) and contain `SKILL.md` gives exactly 2.

### Test: `TestRunInstallRepeatedOrdinarySkillsNoDuplicateSkillFiles`

Setup as above. Run the same `--skills go-testing,work-unit-commits` install twice; each must return no error and
`Ready` (one Fatal `install <i>: …` covers both). Then count entries of `<home>/.claude/skills` that are not
orchestrator skills and have `<entry>/SKILL.md` (no `IsDir` check): exactly 2.

### Test: `TestRunInstallExplicitComponentsResolveCorrectly`

Step: `RunInstall(["--agent", "claude-code", "--component", "engram", "--component", "skills", "--component",
"permissions", "--dry-run"], empty detection)`, no seams. Assert: no error; `len(Resolved.OrderedComponents) == 3`; no
element equals `model.ComponentPersona`.

### Test: `TestRunInstallWorkspaceScopeVerification`

Rule (upstream issue 785): `--scope workspace` writes skill files under the workspace, not the home, and verification
checks the workspace paths.

Setup: home and workspace temp dirs; quiet runner; present lookPath; chdir to workspace (restore on cleanup). Step:
`RunInstall(["--scope", "workspace", "--agent", "claude-code", "--component", "skills", "--skill",
"go-testing,work-unit-commits"], empty detection)` (note the singular `--skill` flag). Assert: no error (Fatal);
`Ready` (Fatal); Error unless `<workspace>/.claude/skills/go-testing/SKILL.md` exists; Error if
`<home>/.claude/skills/go-testing/SKILL.md` exists.

### Test: `TestInstallThenSyncConverges` (1 subtest)

Rule: the first sync after a full install is a no-op.

Table: one row, agent `claude-code`; subtest name = agent. Per row: `home := convergence home`; `RunInstall(["--agent",
agent], empty detection)` (Fatal on error); `installed := snapshot(home)`; `result, err := RunSync(nil)` (Fatal on
error); same-tree assertion with step `sync after install` against a fresh snapshot; Error `sync after install changed
<n> files: <list>` unless `result.FilesChanged == 0`.

### Test: `TestCodeGraphInstallThenSyncConverges` (1 subtest)

Rule: the default install path with CodeGraph keeps its managed guidance through install (injected after persona) and
through a following sync.

Table: one row `{agent: model.AgentClaudeCode, wantGuidance: true}`; subtest name = agent. Per row:
1. `home := convergence home`. Replace `installCommunityToolWithHome` (restore on cleanup) with a stub that calls
   `communitytool.InjectCodeGraphGuidanceIfSelected(homeDir, [id])` and returns `communitytool.Result{Tool: id}` with
   that error (same as the TestMain stub, set explicitly).
2. `input := NormalizeInstallFlags(InstallFlags{Agents: [agent]}, empty detection)` (Fatal on error); `selection :=
   input.Selection` with `CommunityTools = [model.CommunityToolCodeGraph]`.
3. `resolved := planner.NewResolver(planner.MVPGraph()).Resolve(selection)` (Fatal on error).
4. `execution, _ := ExecuteTUIInstall(home, selection, resolved, ResolveInstallProfile(empty detection), nil)`; Fatal
   `TUI install error = …` when `execution.Err != nil`.
5. Persist state the way the TUI does: `InstallState{InstalledAgents: [agent], CommunityTools: ["codegraph" (string of
   CommunityToolCodeGraph)], CommunityToolsConfigured: true, Persona: string(selection.Persona)}`, then
   `SetSelection(selection)`, written by `statecoord.WithLock(home, func() error { return state.WriteReconciled(home,
   s) })`; Fatal on error.
6. Fatal unless `communitytool.HasManagedCodeGraphGuidance(home) == wantGuidance`.
7. Snapshot, `RunSync(nil)`, same-tree assertion with step `sync after CodeGraph install`, Error unless
   `FilesChanged == 0`.

---

## File 2: `doctor_probe_e2e_test.go`

Replaces `doctor_tool_execution` and `doctor_tool_probe_unix`. Theme: `lsh doctor` runs each tool's version probe as a
real child process, bounded by a 5 s deadline and by the caller's context, and kills the probe's whole process group so
no descendant survives.

### Hang helper: package `init()`

When env `GENTLE_DOCTOR_HANG_HELPER` = `1`: if `GENTLE_DOCTOR_PID_FILE` is non-empty, write the decimal `os.Getpid()`
to it (mode 0600, errors ignored); then `time.Sleep(time.Minute)`; then `os.Exit(0)`. Otherwise do nothing.

It must be an `init()` (not `TestMain`, not a test): it runs before `TestMain` and before Go's flag parsing, so a copy of
the test binary started as `<copy> version` hangs at once. The env names are private to this file (no other file reads
them); a rename is allowed but must not collide with `LSH_TEST_CLI_STANDIN`. While a hanging row has set the variable,
every child copy of the test binary hangs, so the row must not start any other copy.

### Helper: descendant-exited assertion `(t, pid int)` (name free; today `assertDoctorProbeProcessExited`)

Run `/bin/ps -o stat= -p <pid>` (absolute path: `PATH` holds only the stub dir during the test), capturing stdout.
- Run error: an `*exec.ExitError` with exit code 1 means "no such process": return (pass). Any other error: Fatal
  `cannot inspect descendant <pid>: <err>`.
- Success: pass when the trimmed output starts with `Z` (a killed orphan stays a zombie until PID 1 reaps it); otherwise
  Fatal `probe descendant <pid> is still running: <output>`.

The check is a single shot with no retry. See "Timing and the known flake" below.

### Test: `TestRunDoctorToolExecution` (9 subtests)

`if testing.Short() { t.Skip("runs executable launchers") }`.

Table fields: `name, tool, arg string; broken, hangs, launcher, powershell, cancel bool`. Rows, in order (subtest names
exact):

| # | name | tool | arg | flags |
|---|---|---|---|---|
| 1 | `missing launcher target` | engram | `version` | broken |
| 2 | `valid launcher` | engram | `version` | — |
| 3 | `valid engram version subcommand` | engram | `version` | — |
| 4 | `valid installed agent` | claude | `--version` | — |
| 5 | `hanging executable` | engram | (empty) | hangs |
| 6 | `hanging launcher child` | engram | (empty) | hangs, launcher |
| 7 | `canceled launcher child` | engram | (empty) | hangs, launcher, cancel |
| 8 | `valid PowerShell launcher` | engram | `version` | powershell |
| 9 | `hanging PowerShell child` | engram | (empty) | hangs, launcher, powershell |

Rows 2 and 3 are identical today; keep both. Rows 8 and 9 begin with `if powershell && runtime.GOOS != "windows" {
t.Skip("Windows PowerShell shim") }` and so always skip on this macOS-only fork. Keeping them keeps the subtest count
(9, 2 skipped); dropping them removes no executed coverage. Decision for the caller; default: keep. Their data, for
completeness: file `engram.ps1` with content `if ($args.Count -ne 1 -or $args[0] -ne '--version') { exit 2 }; exit 0\n`,
and `PATH` extended with `<SystemRoot>\System32\WindowsPowerShell\v1.0`.

Per-row setup:
1. `home := t.TempDir()`; `bin := <another t.TempDir()>/bin with spaces & symbols` (`os.Mkdir` 0755; the name is
   exact: spaces and `&` test argument quoting).
2. Script, written to `<bin>/<tool>` with mode 0755:
   - default: `#!/bin/sh\n[ "$#" = 1 ] && [ "$1" = "<arg>" ]\n` (exit 0 only for exactly one argument equal to `arg`;
     the probe passes `version` for engram and `--version` for everything else);
   - broken: `#!/bin/sh\nexec "<bin>/missing-target" "$@"\n` (`filepath.ToSlash` of the joined path; the target does
     not exist, so the shell exits non-zero; today `exit status 126`).
3. `pidFile := <a third t.TempDir()>/child.pid`.
4. Hanging rows: read the running test binary (`os.Executable()`, then `os.ReadFile`; Fatal on error).
   `t.Setenv("GENTLE_DOCTOR_HANG_HELPER", "1")` and `t.Setenv("GENTLE_DOCTOR_PID_FILE", pidFile)`.
   - hanging, not launcher: `<bin>/engram` = the test binary bytes. The probe child itself is the hanging process.
   - launcher: write the test binary bytes to `<bin>/hanging-child` (0755); `<bin>/engram` = `#!/bin/sh\n"<bin>/hanging-child" "$@"\n`
     (no `exec`: `sh` stays the probe child, the hanging copy is its child, the grandchild of the test, in the same
     process group).
   - Cleanup (registered before the run): read `pidFile`, parse it, and if the pid is > 0, `os.FindProcess` and `Kill`,
     ignoring all errors. This is the leak guard if the assertion fails.
5. Tool `claude`: `os.Mkdir(<home>/.lsh, 0755)` and write `<home>/.lsh/state.json` = `{"installed_agents":["claude-code"]}`
   (0644), so doctor adds a `tool:claude` check.
6. `before := os.ReadDir(home)`.
7. `t.Setenv("PATH", bin)` (only the stub dir; `lsh` is therefore not found and `tool:lsh` fails, which is expected and
   not asserted). `t.Setenv("ENGRAM_BASE_URL", "http://doctor-test.invalid")`.
8. Doctor seams (restored on cleanup): `osUserHomeDirDoctor` → home; `httpGetFn = func(string, time.Duration) (int,
   error) { return 200, nil }`; `availableBytesFn = func(string) (int64, error) { return diskWarnThreshold + 1, nil }`.
   The doctor `doctorToolProbeFn` seam stays real (that is the point of this test).

Steps: `started := time.Now()`; `ctx := context.Background()`, or for cancel rows `context.WithTimeout(ctx, time.Second)`
(cancel deferred); `RunDoctor(ctx, &out)` must return nil (Fatal otherwise, even when the context expired);
`elapsed := time.Since(started)`.

Assertions:
1. `line` = the first line of `out` containing `tool:<tool> ` (with the trailing space); Fatal `missing tool check:
   <output>` when none. The report line format is `  <icon>  <name padded to 30> <detail>`, icons `[ok]`, `[!!]`, `[xx]`.
2. broken or hangs: Fatal unless the line lacks `[ok]`, contains `[!!]` and contains `version probe failed`; Fatal
   unless the whole output contains `Repair or reinstall <tool>` (the remedy line `       Remedy: Repair or reinstall
   engram at <path>, then run 'lsh doctor' again`). Otherwise (valid rows): Fatal unless the line contains `[ok]`.
3. hangs and not cancel: Fatal `unbounded or unexplained timeout` when `elapsed > doctorToolProbeTimeout + 3s` (8 s) or
   the line lacks `did not complete within 5s`.
4. cancel: Fatal `parent cancellation not honored` when `elapsed > 3s` or the line lacks `context deadline exceeded`.
5. hangs: read `pidFile` (Fatal on error), `strconv.Atoi` (Fatal on error), then the descendant-exited assertion.
6. `after := os.ReadDir(home)`: Fatal `doctor mutated isolated home` on error or when `len(after) != len(before)`.
7. Tool `claude`: `<home>/.lsh/state.json` must still read exactly `{"installed_agents":["claude-code"]}`.

Observed `tool:engram` details today (path `P` = `<bin>/engram`): row 1 `[!!] … engram found at P; version probe
failed: exit status 126`; rows 2-3 `[ok] … engram found at P`; row 4 `[ok] … claude found at <bin>/claude` (and
`tool:engram` is `[xx] engram not found in PATH`, unasserted); rows 5-6 `[!!] … version probe failed: did not complete
within 5s: context deadline exceeded`; row 7 `[!!] … version probe failed: context deadline exceeded`. Only the
substrings in the assertions above are pinned.

### Timing and the known flake

Production path (`doctor_tool_probe.go`, `doctor_tool_probe_unix.go`): `RunDoctor` runs its checks sequentially:
`tool:lsh`, `tool:engram`, then `tool:claude` when installed, then `state:json`, `installed:asset_version`,
`engram:reachable` (stubbed HTTP), `disk:space` (stubbed), then the informational Claude status section. A probe returns
`parent.Err()` at once if the caller's context is already done, otherwise runs `exec.CommandContext(ctx, path, arg)`
with `ctx = WithTimeout(parent, 5s)`, no stdio, `Setpgid: true` (own process group), `cmd.Cancel` = `SIGKILL` to the
whole group (`kill(-pid)`, `ESRCH` ignored), `cmd.WaitDelay = 100ms`. After `Run` returns it kills the group again.
Error text: parent done → the parent's error (`context deadline exceeded`); own deadline → `did not complete within 5s:
context deadline exceeded`; else the run error.

Per row:
- Rows 5 (`hanging executable`): the pid file holds the probe child itself. `cmd.Wait` reaps it before `RunDoctor`
  continues, so `ps` exits 1. Deterministic, barring pid reuse. Wall time ≈ 5.0 s (bound 8 s).
- Row 6 (`hanging launcher child`): the pid file holds the **grandchild** (the copy `sh` started). At 5 s the group
  `SIGKILL` hits `sh` and the grandchild. `Wait` reaps only `sh`. The grandchild is orphaned and reparented to PID 1
  (`launchd`), which reaps it asynchronously. The only grace between the kill and the `ps` call is the rest of
  `RunDoctor` (a few milliseconds of file reads and stubs). Wall time ≈ 5.0 s.
- Row 7 (`canceled launcher child`): same process shape; the caller's 1 s deadline fires first. Wall time ≈ 1.0 s
  (bound 3 s).

Assumptions the original makes, each a source of flakiness under heavy load:
1. **The killed grandchild has finished exiting by the time `ps` runs.** `kill(2)` only posts `SIGKILL`; teardown is
   asynchronous. Before it becomes a zombie, macOS `ps` reports the exiting process with `E` in its state ("trying to
   exit"), and the first character is not `Z`, so the single-shot check fails with `probe descendant <pid> is still
   running: …E…`. This is the observed flake (rows 6 and 7 only).
2. **The hanging copy has written its pid file before the kill.** It writes the file in `init()`, after the kernel has
   loaded a fresh copy of the full test binary (tens of MB, just written to disk; macOS also assesses the new
   executable on its first exec). Under load this can exceed 1 s in row 7, and the read or `Atoi` of the pid file then
   fails (Fatal) even though no descendant is left running.
3. **Wall-clock bounds**: rows 5-6 must finish within 8 s, row 7 within 3 s, measured around the whole `RunDoctor` call.

Recommended rewrite of the assertion, same coverage: poll `ps` until the pid is gone or a zombie, with a bounded
deadline (for example 3 s, 20 ms steps), and Fatal with the last state only after that deadline. A probe that failed to
kill its group leaves the helper sleeping for 60 s, so a 3 s wait still catches it. Treat a missing pid file in the
cancel row as "the child never ran" only if the caller accepts that relaxation; by default keep the original Fatal.
Do not raise the 8 s / 3 s bounds without the caller's decision.

---

## File 3: `review_context_e2e_test.go`

Replaces `review_repository_context` and `review_cross_repository_lifecycle_root`. Theme: the opaque `rctx2_`
repository context a negotiated START publishes: it is stable, never leaks a path, binds lineage, target and capture
revision, lets a caller capture from any cwd, and stays separate across two repositories that use the same lineage
text.

### Shared helpers (keep the names and signatures; `review_inspect_candidate_test.go` calls them)

1. **`rctx2ReviewRepositoryContextForTest(t *testing.T, repo string, binding
   reviewtransaction.ReviewRepositoryContextBinding) string`**: `handle, err :=
   reviewtransaction.DeriveReviewRepositoryContextHandle(t.Context(), repo, binding)`, Fatal on error; then
   **`t.Chdir(repo)`** (surfaces that take the handle without `--cwd` verify it against the process cwd; the kept caller
   relies on this side effect); return the handle. Deriving a handle establishes no authority.
2. **`replaceReviewContextArgument(t *testing.T, args []string, handle string) []string`**: `replaceReviewArgument(t,
   args, "--repository-context", handle)`.

### Local helpers (names free)

3. **Replace argument** `(t, args, name, value) []string`: on a clone of `args`, find the first element equal to `name`
   with a following element and replace that following element; return the clone. Fatal `review arguments omit
   "<name>": <args>` when absent.
4. Dead, do not recreate: `replaceReviewContextToken` (no caller).
5. **Cross-repo candidate** `(t, repo, marker)`: `writeReviewStartCandidate(t, repo, "internal/auth/session.go",
   "package auth\n\nfunc CheckToken(token string) bool {\n\treturn token == \"<marker>\"\n}\n", 0o644)`.
6. **Cross-repo status** `(t, cwd, lineage, runtime) ReviewTargetStatusResult`: `RunReview(["status", "--cwd", cwd,
   "--contract", V2, "--agent", runtime, "--next-transition", "--lineage", lineage])`; Fatal with output on error;
   strict decode; Fatal when `NextTransition == nil`.
7. **Assert START transition** `(t, status, root, lineage, runtime)`: `NextTransition.Execute` non-nil, `Operation ==
   "review.start"`, `Binding.LineageID == lineage`; every argument has a non-empty `Token` (Fatal per argument); some
   argument has `Name == "cwd"` and `Value == root`, and some has `Name == "agent"` and `Value == runtime`.
8. **START from transition** `(t, status, runtime) ReviewIntegrationStartResult`: Fatal unless `Execute` is a
   `review.start`; `args = ["start"] + every argument's Token` (Fatal on an empty token); `question :=
   decodeConsentQuestion(t, runConsentRelayStart(t, args).Bytes())`; Fatal unless `question.Agent == runtime`; take the
   first choice with `Answer == "granted"` and return `decodeNegotiatedReviewStart(t, runConsentRelayStart(t,
   invocationArgs(t, choice.Invocation)).Bytes())`; Fatal when no such choice.
9. **Assert continuation** `(t, status, started, lineage, label)`: Fatal `<label> START has no repository context` when
   `started.RepositoryContext == nil`; Fatal unless `status.Authority != nil`, `Authority.LineageID == lineage`,
   `status.RepositoryContext != nil` and `status.RepositoryContext.TargetIdentity ==
   started.RepositoryContext.TargetIdentity`.
10. **Assert unsupported runtime** `(t, targetNested, runtime)`: `targetRoot` = parent of parent of `targetNested`. Read
    `<targetRoot>/tracked.txt`; `RunReview(["status", "--cwd", targetNested, "--contract", V2, "--agent", runtime,
    "--next-transition"])` (no `--lineage`) must fail; `decodeReviewIntegrationFailure(stdout)` must have `Code ==
    "immutable_review_transport_unsupported"`, `MutationOutcome == "not_started"`, `AuthorityApplicability ==
    "not_evaluated"`; `tracked.txt` bytes unchanged; `reviewtransaction.DiscoverCompactStores(ctx, targetRoot)` returns
    zero stores.

### Test: `TestRepositoryContextCaptureFromUnrelatedCWDClosesOnLastCapture`

Rule: with `--cwd` and an opaque context, a capture works from an unrelated process cwd, refuses damaged bindings
without mutating authority, and the last capture closes the review.

1. `reviewEnabledHome`; `repo := initReviewCLIRepo`; candidate `candidate.go` = `package
   candidate\n\nfunc capture() {}\n` (0644). `started := runNegotiatedReviewStart(t, repo, "repository-context-capture")`;
   Fatal unless `RepositoryContext != nil` and exactly 1 selected lens.
2. `store := CompactAuthoritativeStore(ctx, repo, lineage)`; `record := store.Load()`.
3. `handle := rctx2ReviewRepositoryContextForTest(t, repo, {LineageID, TargetIdentity: RepositoryContext.TargetIdentity,
   Revision: RepositoryContext.Revision})`.
4. Write `<t.TempDir()>/reviewer.json` = `admittedReviewerPayloadForTest(t, repo, record, lens0, 0)` (0600).
5. `t.Chdir(<fresh t.TempDir()>)` (an unrelated cwd, after the helper's chdir).
6. Binding args: `--cwd repo --repository-context <handle> --lineage <l> --target <ctx target> --expected-revision <ctx
   revision> --lens <lens0> --order 0`.
7. Preflight (binding + `--preflight`) succeeds; strict decode into `reviewCapturePreflightResult`; Fatal when
   `RepositoryRoot != ""` or the output contains the repo path.
8. `beforeRefusal` = bytes of `store.StatePath()`. Two damaged variants, each with `--preflight` appended: handle
   replaced by `rctx2_not-base64`; `--expected-revision` replaced by `H(0)`. Each must fail with an error containing
   `rctx2_binding_unusable` and not containing the repo path; the state bytes must equal `beforeRefusal` after each.
9. Capture args = binding + `--input <reviewer.json>`. A copy without the `--expected-revision` pair must fail.
10. Capture with the full args succeeds; strict decode into `reviewLastEventClosureResult`: `Operation ==
    "review/capture-result"`, `LineageID` = lineage, `State == approved`; `Acknowledgement` non-nil; then
    `assertApprovedAcknowledgementTransition(t, closure.Acknowledgement, repo, lineage,
    closure.Acknowledgement.Binding.TargetIdentity, closure.StoreRevision)`.

### Test: `TestOpaqueContextErrorsDoNotExposeProviderPaths` (1 subtest)

Table: damages `["authority"]`, subtest name = damage. Per row: `home := reviewEnabledHome`; repo; candidate
`candidate.go` = `package candidate\n\nfunc opaqueFailure() {}\n`; `started := runNegotiatedReviewStart(t, repo,
"opaque-error-authority")`; delete `store.StatePath()`. `RunReviewCaptureResult(["--cwd", repo, "--repository-context",
started.RepositoryContext.Handle, "--lineage", l, "--target", ctx target, "--expected-revision", ctx revision, "--lens",
lens0, "--order", "0", "--preflight"], io.Discard)` must fail with an error that contains neither the repo path nor
`home`, and contains both `rctx2_resolution_failed` and `underlying cause`.

### Test: `TestNativeNextTransitionCarriesRepositoryContextCaptureBinding`

1. `reviewEnabledHome`; repo; candidate `candidate.go` = `package candidate\n\nfunc transition() {}\n`; `started :=
   runNegotiatedReviewStart(…, "repository-context-transition")`.
2. `RunReview(["status", "--cwd", repo, "--contract", V2, "--lineage", l, "--next-transition"])` succeeds; output must
   not contain the repo path; strict decode into `ReviewTargetStatusResult`; Fatal unless `NextTransition.Collect` has
   exactly one input.
3. Input: `CaptureOperation == "review.capture-result"` and `Arguments` equal, in this order (`slices.Equal`):
   `lineage`=l (`--lineage=<l>`), `expected-revision`=ctx revision, `target`=ctx target, `repository-context`=ctx
   handle, `lens`=lens0, `order`=`0` (`--order=0`), `subject-hash`=`input.ArtifactSubject.SubjectHash`; each `Token`
   is `--<name>=<value>`.
4. Tamper: deep-copy status → next → collect → inputs → arguments (the original must stay intact), set the `target`
   argument's Value to `H(f)`; `Validate()` on the copy must return an error.

### Test: `TestNegotiatedStatusAcceptsCorrectionSubsetDigest`

Rule: STATUS accepts a correction that touches a subset of the frozen paths, including a path restored exactly to base,
without issuing a validation request.

1. `reviewEnabledHome`; repo. Write `corrected.go` = `package candidate\n\nfunc correctedSubset() int { return 0 }\n` and
   `untouched.go` = `package candidate\n\nfunc untouchedSubset() int { return 0 }\n` (via `writeReviewStartCandidate`,
   0644); `git add` both; `git commit -qm "add correction subset fixture"`; `git config core.trustctime false`.
2. `fixed := time.Unix(1_700_000_000, 0)`. Rewrite both files with `return 1`; `os.Chtimes` both to `fixed`; `git add`
   both; index path = trimmed `git rev-parse --git-path index` (joined to repo if relative); `Chtimes` it to `fixed`.
3. `started := runNegotiatedReviewStart(…, "targeted-validation-subset")`.
4. Write `<t.TempDir()>/blocking-result.json` with `writeReviewCLIJSON`: `facadeReviewerResult{Lens: lens0, Findings:
   [{Location: "corrected.go:3", Severity: "CRITICAL", Claim: "corrected subset remains wrong", ProofRefs:
   ["corrected.go:3 changed hunk"], EvidenceClass: deterministic, CausalDisposition: introduced}], Evidence:
   ["inspected exact two-path candidate"]}`. `captureReviewCLIResultFiles(t, repo, l, [that path])` must succeed.
5. `captureCorrectionPlanFromCurrentStatus(t, repo, l, 1)`.
6. Rewrite `corrected.go` with `return 2`; `Chtimes` to `fixed`. STATUS (`status --cwd repo --contract V2 --lineage l
   --next-transition`) succeeds (Fatal `status rejected a correction-only subset digest`); strict decode;
   `ValidationRequest == nil` and `Projection.Paths == ["corrected.go", "untouched.go"]`.
7. Rewrite `corrected.go` with `return 0` (its committed base content); `Chtimes` to `fixed + 1s`. STATUS again (Fatal
   `status rejected a correction path restored exactly to base`); decode into a zeroed value; `ValidationRequest == nil`
   and `Projection.Paths == ["untouched.go"]`.

### Test: `TestNegotiatedStartPublishesStableOpaqueRepositoryContext`

1. `reviewEnabledHome`; repo; candidate `candidate.go` = `package candidate\n\nfunc value() int { return 2 }\n`.
   `args := boundNegotiatedStartArgs(t, ["--cwd", repo, "--contract", V2, "--lineage", "repository-context-start"])`.
2. `RunReviewFacadeStart(args)` succeeds; strict decode into `ReviewIntegrationStartResult`; the bytes validate against
   `compileWholePublishedReviewSchema(t, "v2", "start-v4.schema.json")`.
3. `RepositoryContext` non-nil, `Capability == "review.opaque_repository_context"`, `Handle` starts with `rctx2_`,
   `validReviewCapabilitySHA256(Revision)`.
4. `<$HOME>/.lsh/review-contexts` must not exist (`os.IsNotExist`; a retired locator store).
5. Output contains neither the repo path nor `<repo>/.git`.
6. `ResolveReviewRepositoryContext(ctx, repo, handle, {LineageID, TargetIdentity: ctx target, Revision: ctx revision})`
   returns `repo` and no error.
7. Replay: `RunReviewFacadeStart(args)` again; `Action == "replayed"`, `RepositoryContext` non-nil with the same Handle
   and Revision.
8. `RunReviewStatus(["--cwd", repo, "--contract", V2, "--lineage", l, "--next-transition"])`; strict decode; context
   non-nil with the same Handle.
9. `record := store.Load()`; Fatal unless `status.Authority != nil` and `status.RepositoryContext.Revision ==
   record.State.CapturePhaseRevision`. Then set `status.Authority.CapturePhaseRevision =
   record.State.CapturePhaseRevision` (an internal field, not on the wire; restored only for the in-memory checks).
10. Tamper checks, each on a copy with a copied context struct, each `Validate()` must fail: status with context
    Revision `H(e)`; status with context TargetIdentity `H(f)`; START result with context Revision `H(f)`.
11. `RunReviewCaptureResult(["--repository-context", status handle, "--lineage", Authority.LineageID, "--target", ctx
    target, "--expected-revision", H(f), "--lens", lens0, "--order", "0", "--preflight"], io.Discard)` must fail. There is
    no `--cwd` and the test does not chdir, so the process cwd is the package directory; only a non-nil error is pinned.

### Test: `TestNegotiatedStartRepositoryContextCoversWorkspaceStagedAndOverlay` (3 subtests)

Rows (`name`, setup returning extra args), subtest name = `name`:
- `workspace`: candidate `candidate.go` = `package candidate\n\nfunc workspace() {}\n`; no extra args.
- `staged`: candidate `…func staged() {}\n`; `git add candidate.go`; extra `["--projection", "staged"]`.
- `workspace overlay`: `base` = trimmed `git rev-parse HEAD`; `committed.go` = `package candidate\n` (written, added,
  `git commit -m "add committed candidate"`); then candidate `…func overlay() {}\n`; extra `["--base-ref", base,
  "--workspace-overlay"]`.

Per row: `reviewEnabledHome`; repo; args = `boundNegotiatedStartArgs(["--cwd", repo, "--contract", V2, "--lineage",
"repository-context-<name with spaces as ->"] + extra)` (lineages `repository-context-workspace`,
`repository-context-staged`, `repository-context-workspace-overlay`); `RunReviewFacadeStart` succeeds; strict decode;
`State == reviewing` and `RepositoryContext != nil`. When `TargetIdentity != ""`, a copy whose context TargetIdentity is
`H(f)` must fail `Validate()`.

### Test: `TestLegacyStartBytesDoNotContainRepositoryContext`

`reviewEnabledHome`; repo; candidate `…func legacy() {}\n`. `RunReviewFacadeStart(["--cwd", repo, "--lineage",
"legacy-no-context"])` (no `--contract`) succeeds; decode into `map[string]json.RawMessage`; key `repository_context`
must be absent. The same call again (to `io.Discard`) must succeed.

### Test: `TestCrossRepositoryLifecycleRootConformance` (2 subtests)

Const lineage `cross-repository-lifecycle-root`. Rows: `{name: "Claude Code", runtime: claude-code, supported: true}`,
`{name: "unsupported runtime", runtime: "unsupported-runtime"}`. Count supported rows while iterating; after the loop
Fatal unless the count is 1.

Per row:
1. `reviewEnabledHome`; `sessionRoot := initReviewCLIRepo` (A); `targetRoot := initReviewCLIRepo` (B); `targetNested :=
   <B>/nested/requested` (`MkdirAll` 0755); `t.Chdir(A)`.
2. Unsupported row: the unsupported-runtime assertion with `targetNested`, then return.
3. Candidates: A with marker `session`, B with marker `target`.
4. `sessionStatus := status(A, lineage, runtime)`; `sessionStarted := START from transition(sessionStatus)`;
   `sessionStore := CompactAuthoritativeStore(ctx, A, lineage)`; save A's state bytes and the bytes of
   `<A>/internal/auth/session.go`.
5. `t.Chdir(A)`; `targetStatus := status(targetNested, lineage, runtime)`; Fatal `selectorless B STATUS selected A
   authority` when `targetStatus.Authority != nil`; assert START transition with root = B (not the nested dir).
6. `t.Chdir(B)`; `targetStarted := START from transition(targetStatus)`. Both results have a `RepositoryContext`, and
   their Handles differ. `targetStore := CompactAuthoritativeStore(ctx, B, lineage)`; `sessionStore.Dir !=
   targetStore.Dir`.
7. `targetContinuation := status(B, lineage, runtime)` and assert continuation against `targetStarted`, label `B`;
   `t.Chdir(A)`; `sessionContinuation := status(A, …)`, assert continuation against `sessionStarted`, label `A`; the two
   continuation Handles differ.
8. `t.Chdir(B)`; build `ReviewFacadeStartResult{LineageID: targetStarted.LineageID, TargetIdentity:
   targetStarted.RepositoryContext.TargetIdentity, SelectedLenses: copy}` and run `captureCLIReviewerResult(t, B, that,
   order)` for every order; `assertApprovedCompactAuthorityBurned(t, targetStore, lineage)`.
9. `t.Chdir(A)`; A's state bytes and candidate bytes equal those saved in step 4; `sessionStore.Load()` succeeds with
   `State == reviewing`.

---

## File 4: `review_git_edges_e2e_test.go`

Replaces `review_unborn`, `review_bare_repository` and `review_repository_bootstrap`. Theme: review START and STATUS on
unusual Git layouts: unborn HEAD, an empty first commit, a bare repository, a linked worktree, an unversioned
workspace, a nested workspace, and unusable `.git` metadata.

### Shared helper (keep the name and signature; `review_intended_untracked_test.go` calls it)

1. **`initUnbornReviewCLIRepo(t *testing.T) string`**: `repo := t.TempDir()` (not symlink-resolved); `git init -q`;
   `config user.email test@example.com`; `config user.name Test` (all through `runReviewCLIGit`); no commit. Returns
   repo.

### Local helpers (names free)

2. **Empty tree** `(t, repo) string`: `git -C <repo> mktree` with empty stdin, combined output trimmed (Fatal `git
   mktree: …` on error). The repository-native empty tree (`4b825dc642cb6eb9a060e54bf8d69288fbee4904` for SHA-1).
3. **Unborn candidate** `(t, repo)`: write `candidate.go` = `package candidate\n\n// Reviewed reports the initial
   reviewed value.\nfunc Reviewed() int {\n\treturn 1\n}\n` and `candidate.md` = `reviewed\n` (0644), not staged.
4. **Close on captures** `(t, repo, started ReviewFacadeStartResult)`: `captureCleanCLIReviewerResult(t, repo, started,
   order, &bytes.Buffer{})` for every selected-lens order.
5. **Continuation pattern**: regexp `` `([^`]+)` `` (a backticked fragment).
6. **Bootstrap-preserved assertion** `(t, repo, candidate)`: `<repo>/.git` is a directory; the candidate reads exactly
   `candidate\n`; `git -C repo remote` (plain `exec.Command`, combined output) succeeds with empty trimmed output; `git
   -C repo status --short` output is exactly `?? candidate.txt\n`; `git -C repo rev-parse --verify HEAD` must fail
   (HEAD still unborn; Fatal `bootstrap created HEAD …` on success).

### Test: `TestReviewFacadeUnbornHeadDefaultProjectionStart`

Rule (community repro): `review start` with the default workspace projection on an unborn HEAD with staged files
freezes against the empty tree instead of failing on `HEAD^{tree}`.

No home helper (TestMain HOME, review mode off). Unborn repo; unborn candidate; `git add -- candidate.go candidate.md`.
`runLegacyFacadeStartForTest(t, ["--cwd", repo], &out)` succeeds; `json.Unmarshal` into `ReviewFacadeStartResult`;
`Projection == workspace` and `ChangedFiles == 2`. Load the compact record of the lineage:
`State.InitialSnapshot.BaseTree` equals the empty tree and `State.InitialSnapshot.UnbornHead` is true.

### Test: `TestReviewFacadeUnbornHeadStagedLifecycle`

1. `reviewEnabledHome`; unborn repo; `RunReviewMode(["enable", "--scope", "global", "--cwd", repo], io.Discard)` succeeds;
   unborn candidate; `git add -- candidate.go candidate.md`.
2. `runLegacyFacadeStartForTest(["--cwd", repo, "--projection", "staged"])` succeeds; `Projection == staged`,
   `ChangedFiles == 2`.
3. Load the record: BaseTree = empty tree, `UnbornHead` true, `State.GenesisPaths` deep-equals `["candidate.go",
   "candidate.md"]`.
4. Close on captures; `assertApprovedCompactAuthorityBurned(t, store, lineage)`.
5. `git commit -qm "first commit"`; trimmed `git rev-parse HEAD^{tree}` equals `record.State.CurrentSnapshot.CandidateTree`
   (the record loaded in step 3).
6. `RunReview(["validate", "--cwd", repo, "--gate", "pre-commit"])` succeeds;
   `assertEnabledUnmanagedGatePayload(t, out, pre-commit)`.

### Test: `TestReviewFacadeUnbornHeadStagedWithNothingStagedRefusesActionably`

`reviewModeHome`; unborn repo; unborn candidate (not staged). `RunReviewFacadeStart(["--cwd", repo, "--projection",
"staged"], io.Discard)` must fail with an error containing `git add`.

### Test: `TestReviewFacadeExistingRemoteEmptyCommitAllowsPublicationGates`

1. `reviewModeHome`; unborn repo; `RunReviewMode(["enable", "--scope", "global", "--cwd", repo])` succeeds; `git commit
   --allow-empty -qm "empty base"`; `branch` = trimmed `git symbolic-ref --short HEAD`;
   `configureCLIReviewPublicationRemote(t, repo, branch)`.
2. Unborn candidate; `git add -- candidate.go candidate.md`; `runLegacyFacadeStartForTest(["--cwd", repo,
   "--projection", "staged"])` succeeds; unmarshal; open the store; close on captures; assert burned.
3. `git commit -qm "deliver reviewed candidate"`.
4. For gates `pre-push`, then `pre-pr`: `RunReview(["validate", "--cwd", repo, "--gate", gate, "--base-ref",
   "origin/<branch>"])` succeeds and `assertEnabledUnmanagedGatePayload(t, out, gate)`.

### Test: `TestReviewStartInABareRepositoryNamesAWorkingTreeThatActuallyWorks`

Rule: START in a bare repository refuses without git plumbing in the message and names a continuation that, when run,
works. The test pins no wording beyond `bare`; it lifts the continuation from the message and runs it.

1. `reviewEnabledHome`; `checkout := initReviewCLIRepo`; overwrite `tracked.txt` = `candidate\n` (uncommitted);
   `bare := <t.TempDir()>/server.git`; `runReviewCLIGit(t, checkout, "clone", "--bare", "-q", checkout, bare)`.
2. `RunReview(["start", "--cwd", bare])` must fail. The message contains none of `rev-parse`, `exit code`, `must be run
   in a work tree`, `fatal:`, and contains `bare`.
3. Among all backticked fragments, the **last** that starts with `--cwd` is the continuation; Fatal when none.
   `strings.Fields` must give exactly two fields: `--cwd` and one starting with `<` (a placeholder).
4. `RunReview(["start", "--cwd", checkout])` succeeds and its output contains `"lineage_id"` (with quotes).

### Test: `TestReviewStartOutsideAnyRepositoryBootstrapsLocalGitAndContinuesToEmptyCandidateRefusal`

`reviewModeHome`; `workspace := t.TempDir()` (empty). `RunReview(["start", "--cwd", workspace])` must fail; the message
must not contain `bare` and must contain `candidate has no pending changes`. `<workspace>/.git` is a directory; trimmed
`git remote` output (via `runReviewCLIGit`) is empty.

### Test: `TestReviewStartInALinkedWorktreeIsNotTreatedAsBare`

`reviewEnabledHome`; repo; `linked := <t.TempDir()>/linked`; `git worktree add -q <linked> -b linked-branch`; write
`<linked>/tracked.txt` = `candidate\n`. `RunReview(["start", "--cwd", linked])` succeeds.

### Test: `TestReviewLifecycleBootstrapsGenuinelyUnversionedWorkspace` (2 subtests)

`reviewEnabledHome` once for the test. Operations (a map today, so subtest order is random; order does not matter):
- `negotiated status`: `RunReview(["status", "--cwd", repo, "--contract", V2, "--next-transition"])` succeeds; strict
  decode; `NextTransition != nil` and `NextTransition.ReasonCode == "intended_untracked_selection_required"`.
- `direct start`: `RunReview(["start", "--cwd", repo])` must fail with an error containing `--untracked-scope=exclude`
  (the normal untracked-selection refusal); the operation then reports success.

Per subtest: `repo := t.TempDir()` with `candidate.txt` = `candidate\n` (0644) and nothing else; run the operation
(Fatal `review operation: …` when it returns an error); then the bootstrap-preserved assertion.

### Test: `TestReviewStatusHelpDescribesLocalGitInitialization`

`RunReview(["status", "--help"])` succeeds; output does not contain `without mutation` and contains `initialize local
Git`.

### Test: `TestReviewStatusReusesContainingWorktreeWithoutNestedMetadata`

No home helper. Unborn repo; `nested := <repo>/nested/workspace` (`MkdirAll` 0755) with `candidate.txt` = `candidate\n`.
`RunReview(["status", "--cwd", nested, "--contract", V2, "--next-transition"])` succeeds; `<nested>/.git` does not exist
(`os.Lstat`, `IsNotExist`); trimmed `git rev-parse --show-toplevel` run in `nested` names the same directory as `repo`
by `pathidentity.SameDirectory` (identity, not string equality).

### Test: `TestReviewStatusLeavesUnusableGitMetadataUnchanged`

No home helper. `repo := t.TempDir()`; `<repo>/.git` is a **file** = `not a git directory\n` (0600). The same negotiated
status call must fail; the file's bytes are unchanged afterwards.

---

## Data each test reads

- `contracts/review-integration/v2/schemas/start-v4.schema.json` and its siblings (through
  `compileWholePublishedReviewSchema`): `TestNegotiatedStartPublishesStableOpaqueRepositoryContext`.
- The running test binary (`os.Executable()`), copied into the stub dir: hanging doctor rows.
- Embedded install assets (`internal/assets`), through `RunInstall`/`RunSync`: all install tests. The idempotency and
  skill-count tests depend on `agentguidance.ClaudeGlobalSkillNames()` and on the presence of the `go-testing`,
  `work-unit-commits` skills and the absence of an installed `sdd-init`.
- No file under `testdata/` and no doc is read.

## Cross-file dependencies

Checked by compiling the package with the nine originals replaced by an empty `package cli` file
(`go test -c -o /dev/null -overlay <json> -gcflags=-e ./internal/cli`). Undefined names, all in kept files:

| Name and signature | Defined today in | Used by (kept files) | Goes to |
|---|---|---|---|
| `missingBinaryLookPath(name string) (string, error)` | `run_integration` | `engram_offpath` (owner), `run_engram_download`, `testhome` (owner; inside `installTestHome`) | File 1 |
| `macOSDetectionResult() system.DetectionResult` | `run_integration` | `engram_offpath`, `run_engram_download` | File 1 |
| `type commandRecorder struct{…}` with `func (r *commandRecorder) record(name string, args ...string) error` and `func (r *commandRecorder) get() []string`; zero value usable | `run_integration` | `engram_offpath`, `run_engram_download` (both rely on the `name + " " + args` format) | File 1 |
| `rctx2ReviewRepositoryContextForTest(t *testing.T, repo string, binding reviewtransaction.ReviewRepositoryContextBinding) string` (chdirs into `repo`) | `review_repository_context` | `review_inspect_candidate` (K19) | File 3 |
| `replaceReviewContextArgument(t *testing.T, args []string, handle string) []string` | `review_repository_context` | `review_inspect_candidate` | File 3 |
| `initUnbornReviewCLIRepo(t *testing.T) string` | `review_unborn` | `review_intended_untracked` (K14); also `review_repository_bootstrap` inside K10 | File 4 |

Also process-wide and invisible to the compiler: the doctor hang-helper `init()` must live in a K10 file (File 2);
nothing else defines it, and without it the hanging rows would run the whole test suite in the child instead of
hanging.

Not used outside their own file (names free): `assertFileContains`, `assertFileNotContains`, `stringSliceContains`,
`engramInitCommandForTest`, `failingPersonaInstallStep` (all five dead), `convergenceTestHome`, `snapshotManagedTree`,
`assertSameManagedTree`, `assertDoctorProbeProcessExited`, `replaceReviewArgument`, `replaceReviewContextToken` (dead),
`writeCrossRepositoryLifecycleCandidate`, `crossRepositoryLifecycleStatus`, `assertCrossRepositoryStartTransition`,
`startCrossRepositoryLifecycleFromTransition`, `assertCrossRepositoryContinuation`,
`assertUnsupportedCrossRepositoryLifecycleRoot`, `reviewCLIEmptyTree`, `writeUnbornReviewCandidate`,
`closeUnbornReviewOnSelectedCaptures`, `reviewContinuationPattern`, `assertLocalGitBootstrapPreservedWorkspace`.
`docs/specs/go/cli-c1.md:812-826` and `cli-c3.md:618-627` list several of these among test-only names production code
must not declare; renaming or dropping them only makes those lists stale.

## References to these files elsewhere in the repo

`git grep` of the nine basenames (excluding the production files `doctor_tool_probe.go` and
`doctor_tool_probe_unix.go`, which share a stem):

- `docs/specs/go/test-triage.md:76` (the K10 row) and `docs/specs/go/test-triage.tsv` lines 112, 114, 123, 157, 191, 280,
  281, 334, 350 (one per file).
- `docs/specs/go/cli-c1.md:859, 865` (existing tests around C1: `run_integration_test.go`,
  `install_sync_convergence_test.go`).
- `docs/specs/go/cli-c3.md:685, 686, 700-701` (existing tests; "Not pinned by a test" names `doctor_tool_execution_test.go`
  and `doctor_tool_probe_unix_test.go` as the only cover of the 5 s probe deadline and descendant kill) and `:609` (cites
  `doctor_tool_probe_unix_test.go` as a file without a build constraint).
- `docs/specs/go/cli-r7.md:1014` (`review_repository_context_test.go` among existing tests).
- `docs/specs/go/statecoord.md:30, 141` (`install_sync_convergence_test.go` as a `WithLock` caller).
- `docs/specs/go/pathidentity.md:29` (`review_repository_bootstrap_test.go` as a `SameDirectory` caller).
- `docs/specs/go/tests-k0.md:699-706` (lists of K0 helper users) and `tests-k7.md:917`.
- Code comment only: `internal/cli/protocol_probe_test.go:31` names `run_integration_test.go` (already stale, see
  TestMain).

No other file cites any of the 43 test names. No Go code, script or build file reads these test files by path. The
docs references are prose; after the rewrite they should point at the new file names (a doc-only follow-up; no test
reads those lines). `cli-c3.md` "Not pinned by a test" should then name `doctor_probe_e2e_test.go`.

## Done criteria

1. The four new files compile in package `cli` with the nine originals deleted, and every kept file compiles unchanged
   (the six names above exist with the same signatures; `commandRecorder` keeps its record format).
2. `go test -count=1 ./internal/cli` passes; `go vet ./internal/cli` is clean; `internal/gofmtcheck` passes.
3. Counts: 43 test functions (21 + 2 in File 1, 1 in File 2, 8 in File 3, 11 in File 4); 19 subtests = 1 + 1
   (convergence) + 9 (doctor, 2 skipping off Windows) + 1 (opaque errors) + 3 (workspace/staged/overlay) + 2 (cross
   repository) + 2 (bootstrap).
4. `TestRunDoctorToolExecution` still skips under `-short`; `TestRunInstallReturnsStatePersistenceFailure` still skips
   only when symlinks are unavailable; nothing else skips.
5. Run `TestRunDoctorToolExecution` at least 20 times (`-count=20 -run '^TestRunDoctorToolExecution$'`), ideally with
   the machine under load (for example a parallel `go test ./...`), and report any failure with its `ps` state.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/doctor_tool_execution_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_tool_probe_unix_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/install_sync_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/review_artifact_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capture_result_lifecycle_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_captured_lens_helper_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_inspect_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_legacy_start_test_helper_test.go` | deleted; rewritten as `internal/cli/review_legacy_start_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_repository_bootstrap_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repository_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/run_engram_download_test.go` | deleted; rewritten as `internal/cli/install_engram_binary_test.go` (`tests-k24.md`) |
| `internal/cli/run_install_test.go` | deleted; rewritten as `internal/cli/install_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/run_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
