# Rewrite units for bench/ and eval/orchestration

This plan covers the two separate Go modules outside the root module that are still candidates for the clean-room
rewrite: `bench/` (15,637 non-test lines in 46 files, 3,461 test lines in 21 files) and `eval/orchestration`
(1,013 non-test lines). `evals/` is the project's own harness and is out of scope. The approach is the same as in
`large-packages-partition.md`. `bench/` is a single `package main`, so every unit is a set of files of one package.
The rest of the package keeps compiling against the unexported identifiers a unit defines, and each unit's
specification lists that seam by name and signature. All bench tests are package-internal, so the unexported
identifiers the tests use belong to each unit's contract.

## What the two modules are

**bench/** (`lsh-bench`, module `github.com/gentleman-programming/gentle-ai/bench`, depends on
`charmbracelet/x/xpty`) is an offline, deterministic friction benchmark for the `lsh review` lifecycle. `run`
(driven mode) runs a built `lsh` binary given by `--binary` as a subprocess through a fixed corpus of scripted
journeys (`--only`, `--axis`). Each journey gets a fresh sandbox: temp `HOME` and `XDG_*`, a throwaway git repo and,
when needed, a bare remote. Some journeys drive the TUI under a real pty. `record` + `analyze` (observed mode)
install a recording shim in front of a real agent session. Both modes push every invocation through one mechanical
classifier (`classify.go`: block, in-band and out-of-band recovery, unsupported, by-design, dead end) and aggregate
seven dimensions into `lsh-bench.results/v1` JSON. `compare` diffs two driven results files. The corpus currently
has 27 journeys, listed in `testdata/journeys.manifest`, plus the opt-in axes `compatibility` and `transition`.

**eval/orchestration** (module `leash/eval/orchestration`, standard library only) is a behavioral eval of the
installed orchestrator guidance. It copies a fixture Go module into a temp dir, runs `claude -p` with stream-json
output, grades the transcript (parent edits, `lsh-work`/explorer launches, whether it asked a question, cost and
tokens) against `tasks/<id>/task.json`, and `report` compares run directories. It spends real tokens.

## Who depends on them

`bench/`:

- No root-module package imports it; it cannot be imported because it is `package main` in its own module.
- `internal/cli/refusal_resolution_ratchet_test.go` (`TestRefusalRatchetVocabularyMatchesBenchClassifier`) parses
  `bench/classify.go` with `go/parser` and collects every single-name string `const` whose name starts with
  `ByDesign`. The rewrite must keep that file name and those constants (`ByDesignOperatorKnowledge`,
  `ByDesignWorldAction`, `ByDesignHumanAuthority` and their string values), or the root suite fails.
- `docs/specs/go/cli-r4.md` requires the printed-command word splitter in `bench/journeys.go` to keep the same
  grammar as `cli.SplitPrintedCommandWords`.
- `internal/reviewtransaction/bench_fixture.go` (`-tags bench_fixture`, spec `reviewtransaction-t3.md` 4.14) reads
  `LSH_BENCH_CRASH_AT_PHASE`. In bench, only `Sandbox.BenchCrashAtPhase` in `runner.go` sets that variable, and only
  the retired damaged-store axis sets that field. That axis is unregistered and unreachable, so nothing live uses
  the hook any more (see Surprises).
- The installed skill `internal/assets/skills/lsh-bench/SKILL.md` (its spec is `docs/specs/prompts/skills/lsh-bench.md`)
  documents the CLI: `run --binary --out`, `--only`, `go build -o lsh-bench .`, `validateCorpus`,
  `reviewOptedIn`/`reviewUntouched`, the collision and dead-execute guards, and
  `go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest`. These names are a user-facing
  contract, so keep them or update the skill and its spec in the same change.
- Prose references: `CLAUDE.md` (layout, `-update-journey-manifest`, repo skill table),
  `docs/testing/organic-review-testing-guide.md` (around line 340),
  `internal/reviewtransaction/compact_damaged_store_exit_test.go` and
  `authority_disposition_closure_execute_test.go` (comments only). No script in `scripts/` invokes bench.

`eval/orchestration`: **nothing uses it.** No code, script or test refers to it. Its only references are
historical evidence in `lsh/tasks/orchestration-eval.md`, `rules-rewrite.md`, `worker-config.md` and
`claude-md-split.md`. `evals/` (added 2026-12-04) superseded it for real-model A/B runs. The owner wrote it in this
fork on 2026-12-02 to 2026-12-03 (commits a6fa470df..a40337d2c, module path `leash/...`). It is not inherited code,
so it needs no clean-room rewrite. **Recommendation: delete it**, keeping the `lsh/tasks` entries as history. If it
is kept anyway, it is one unit (E1 below).

## bench units

Lines are current non-test lines. File names omit `.go`. Units are listed in the order they are done: shared types
and runner first, journeys later. Journey units depend on B3's helpers and on whichever earlier journey units
define the shared fixtures named in their seam column.

### B0: dead-code removal (before any rewrite, not a spec unit)

`deadcode` (golang.org/x/tools v0.30.0, run in `bench/`) reports 99 functions unreachable from `main`, about 1,860
lines:

- The retired damaged-store axis: 61 functions, about 1,360 lines in `axis_damaged_store` and
  `axis_damaged_store_closure`.
- `normalize` (all 81 lines, used only by `normalize_test`). Removed in B0 together with `normalize_test`, so B1 no longer lists it.
- Unused helpers in `journeys` (also `anchoredContinuationArguments`, used only by `journeys_printed_command_test`),
  `journeys_wave1`, `journeys_wave3`, `journeys_atomic_review`, `journeys_staged_delivery`, `runner`
  (`invokeInteractive`, `runInteractive`, `unavailableProcessTemp`) and `review_declarations`
  (`allDeclaredJourneys`, used only by tests).

`axis_real_world.go` is a one-line `package main` file that exists only because
`TestRetiredLifecycleImplementationsArePhysicallyRemoved` reads it.

Remove the dead code first. Delete `axis_real_world.go` and the retirement tests that read source files (see
Tests). Move the roughly 1,085 surviving store-record helpers (`storeRecord`, `loadStoreRecord`, the ordered-JSON
codec, `dispositionAuthorization`, `reviewTransactionsBase`, `storeStatePath`, `scratchValue`,
`requireDispositionPlanEligible`, `proveStoreStatus`, `abandonArgs`) into a file named for what they do, for example
`store_record.go`. This shrinks the work by about 12% and keeps the writers from respecifying behavior nothing runs.
After B0 the module is about 14,280 lines.

### Units

| Unit | Files | Lines | Risk | Seam |
|---|---|---|---|---|
| B1 | classify, metrics, lock_unix, analyze, record | 1,413 | `lsh-bench.results/v1` schema (`Results`, `JourneyResult`, `MetricSet`, `Dimension` JSON tags); session JSONL format; `ByDesign*` constants parsed by the root ratchet test; `record` runs a shim subprocess and appends to the session log under a file lock | Exports `Observation`, `Classify`/`IsBlock`/`IsUnsupported`, `HasRunnableCommand`, `HasEnvelopeContinuation`, `DeadExecuteTransitions`, `ByDesignDeclaration`, `DeadEndOutcome`, `accumulator`, `aggregate`, `sortJourneys`, `firstLine`, `SessionRecord` and the recording entry points to every other unit (spec: `bench-b1.md`) |
| B2 | runner, main, report | 1,975 | Subprocesses with a closed sandbox env (`PATH` plus `HOME`, `USERPROFILE`, `XDG_*`, `TMP`/`TEMP`/`TMPDIR`, `GIT_*`, `NO_COLOR`, `TERM`, `LANG`; `SHELL` only on request); pty exchange through `xpty` with goroutines, an inactivity timeout (10s), an overall cap (2m) and a 250ms cleanup grace; git trace counting; exit codes of every mode; the `compare` JSON; `runner.go` is read by `journeys_atomic_review_test` | Defines `Sandbox` (fields; methods `env`, `git`, `initRepo`, `write`, `readBack` used by journeys, `invoke`/`invokeTTY` by tests), `newSandbox`, `Step`, `Journey`, `Capability`, `ReviewPrecondition` with `reviewOptedIn`/`reviewUntouched`, `journeyRun` (fields and `run`/`runAt`/`runTTY`), `newCapabilityProbe`, `validateCorpus`, `runJourney`, `envelopeString` (also used by B1), `runTTYWithTimeout`/`runTTYWithDeadlines` (tests), `CompareReport` and `buildComparison`; calls B3's `Journeys()`, `axisNames`, `selectAxes`, `validateAxes`, `axisRecord` and B1's metrics, record and analyze entry points (spec: `bench-b2.md`) |
| B3 | journeys, axis, review_declarations, journeys_review_helpers, journeys_transition, axis_compatibility, axis_compatibility_runtime_identity | 1,703 | Journey order and IDs (manifest); axis provenance written into results `axes[]`; the word splitter that `cli-r4.md` says must match `cli.SplitPrintedCommandWords` (it diverges on double quotes and backslash-newline); a corpus that passes B2's `validateCorpus` (defined in `runner.go`, not here) | 93 identifiers out, 90 in. Defines `Journeys()`, `coreJourneys`, the axis seam (`Axis`, `registeredAxes`, `Axes`, `axisNames`, `selectAxes`, `validateAxes`, `AxisRecord`, `axisRecord`) used by B1/B2, and the shared fixtures (`baseRepo`, `stageDocs`, ...), `productArgs`, `rememberLineage`, capability vars, `statusEnvelope`, status and capture helpers (`readStatus*`, `captureAllLenses*`, `captureFinalEvidence*`, correction continuation, `synthesizeReviewerResult`, `writeScratch`, `printedCommandArguments`, `runPrintedTransition*`) that B4 to B8 call; `proveJSON` is used only by B7's `store_record.go`. `RegisterAxis` and `declareCoreJourneyReviewModes` are internal. Uses B4's `gitOut`/`productArgsFor`/`authorityHead`/`renderAbandonAuthorization`, B5's atomic STATUS helpers and B6's `removeRetiredAtomicJourneys` (spec: `bench-b3.md`) |
| B4 | journeys_edge, journeys_review_recovery, journeys_zero_delta, journeys_stop_hook, journeys_lens_context_budget, journeys_wave5, journeys_issue3772, journeys_issue3776, journeys_issue3813 | 1,926 | Git fixtures (linked worktree, detached HEAD, bare repo, submodule, symlink, mode-only change, awkward paths); TTY journeys (3776, 3813) depend on B2's pty runner | 38 identifiers out, 93 in. Defines the nine journey constructors (`edgeJourneys` and eight more) that B3's `Journeys()` calls, `gitOut` (B3, B5 to B8) and `gitCommonDir` (B7 only), `productArgsFor` (B3, B5 to B8), the `authorityHead`/`authorityEntry`/`authorityDiscardedWork` types and `renderAbandonAuthorization` (B3, B5, B7), `gateDenial`, `linkedWorktree` and `statusOnlyCapability` (B5), `recoverCapability`/`finalizeCorrectionCapability` (B5, B6), `stageProse` (B7), `finalizeAsFailedVerification`/`finalizeFailedCapability` (B8). `gitDir`, `globalModeRecord` and `startContractCapability` stay internal. Uses B5's `waveGateResult`/`reviewContractV2`/`startNamedCapability` and B6's `frozenLineageStatusCapability` (spec: `bench-b4.md`) |
| B5 | journeys_wave1, journeys_wave3 | 2,050 | Exact raw status JSON carried between steps (`journeys_wave1_test` pins it); correction descriptors | 70 identifiers out, 102 in. Defines `waveOneJourneys`/`waveThreeJourneys` (B3's `Journeys()`), `reviewContractV2` and `startNamedCapability` (B3, B4, B6 to B8), the `wave*` result types (`waveGateResult` for B4/B8, `waveOperationResult`/`decodeWaveOperation` for B6/B8, `waveCorrectionStatus` and the submission descriptor types, `readCorrectionStatusForContract`, `correctionSubmissionArguments` for B6/B7), `decodeWaveObservation` (B7), `stageWaveCandidate` (B6 to B8), `writeCorrectedCandidate`, `requireReviewState`, `finalizeValidationCapability` (B6), and the atomic helpers `readAtomicReviewStatus`, `captureExactSelectedReviewerSlots`, `requireAtomicLineageAcknowledged` (B3, B6 to B8), `startAtomicTransactionFromSelectorlessStatus`, `captureAtomicReviewerSlotsWithTerminalVerifier`, `requireAtomicLastCaptureReviewerResults`, `stageAtomicHighRiskCorrectionCandidate`, `atomicReviewStatusCapability`, `atomicBurnInitialKey` (B6). `retryFinalVerificationCapability`, `readAtomicReviewStatusAt` and `startAtomicTransactionFromSelectorlessStatusAt` stay internal. Uses B4's `gitOut`/`productArgsFor`/`linkedWorktree`/`gateDenial`/`authorityHead` and B6's `stageCaptureEvidenceDescriptorCorrection` (spec: `bench-b5.md`) |
| B6 | journeys_atomic_review, journeys_capture_evidence_v5, journeys_capture_result_dry_run, journeys_finding_id_prefix, journeys_frozen_lineage_resume, journeys_scope_changed_fixture | 1,519 | Retired-journey replacement map (`retiredAtomicJourneyReplacements`, 56 entries); frozen reviewer bindings; a 21-invocation frozen-lineage drive over real git and the authority store | 13 identifiers out, 131 in. Defines the six journey constructors (B3's `Journeys()`, `journeys_id_collision_test` by file name), `removeRetiredAtomicJourneys` (B3's `Journeys()`) and the map it reads (tests only), `requirePendingApproval` (B3), `requireUnmanagedShippedGate` (B3, B7, B8), `frozenLineageStatusCapability` (the eight-flag STATUS capability; B4, B8), `frozenAuthorityInventory` (B7) and `stageCaptureEvidenceDescriptorCorrection` (B5). The capture-evidence, inspection and scope-changed capability vars stay internal. Only j111, j77 and j78 survive the unit's own map. Uses B4's `gitOut`/`productArgsFor`/`recoverCapability`/`finalizeCorrectionCapability` and 50 B5 identifiers (atomic STATUS, capture and acknowledgement helpers, correction descriptors) (spec: `bench-b6.md`) |
| B7 | store_record (the B0 survivors of axis_damaged_store and axis_damaged_store_closure), journeys_issue1800, journeys_issue2879, journeys_issue2995 | 1,294 | Byte-exact rewrite of `review-state.json` through the ordered-JSON codec, with the revision re-derived by SHA-256 to match the product's; `go:embed` of the released v2.2.x fixtures (whose digest constants no longer match the files, so j92 and j2995 stop at their fixture step) | 3 identifiers out, 72 in. Defines only the three constructors that B3's `Journeys()` calls; every `store_record.go` helper stays inside the unit. Uses B4's `authorityEntry`/`authorityDiscardedWork`, `renderAbandonAuthorization`, `gitCommonDir`, `gitOut`, `productArgsFor`, `stageProse`; B3's `proveJSON` (only here), `baseRepo`, `productArgs` and capability vars; B5's `reviewContractV2`, `startNamedCapability`, `decodeWaveObservation`, `readCorrectionStatusForContract`, `stageWaveCandidate`, `captureExactSelectedReviewerSlots`; B6's `frozenAuthorityInventory` and `requireUnmanagedShippedGate`. It is the only bench consumer of `testdata/issue2879` and `testdata/issue2995` (spec: `bench-b7.md`) |
| B8 | journeys_local_gate_advance, journeys_provider_capture, journeys_repository_context, journeys_reviewed_superset, journeys_staged_delivery, journeys_issue2906, journeys_issue_2031, journeys_issue_3565, journeys_issue3587 | 1,414 | Local bare-remote pushes and moving bases; the repository-context opacity check (no path leaks); project-skill fixture (3565); a fake Claude launcher on `PATH` (j105); only j89, j3565, j104, j105 and j114 survive B6's retirement map | 12 identifiers out, 110 in. Leaf journeys: no other unit's non-test code uses them. Out: the nine constructors (B3's `Journeys()`, `journeys_id_collision_test` by file name) and, for `journeys_reviewed_superset_test` only, `reviewedSupersetLineage`, `reviewedSupersetPathB`, `requireReviewedSupersetPrePushAllow`. Uses B4's `gitOut`, `productArgsFor`, `finalizeAsFailedVerification`, `finalizeFailedCapability`, B5's `reviewContractV2`, `startNamedCapability`, `stageWaveCandidate`, `decodeWaveOperation`, `waveGateResult`, `requireAtomicLineageAcknowledged` and B6's `frozenLineageStatusCapability`, `requireUnmanagedShippedGate` (spec: `bench-b8.md`) |

Totals: 8 units and about 14,280 lines after B0 (15,637 before). B7 and B8 can run in parallel once B4 is done.
B5 must land before B6.

Each unit's contract test runs `go test ./...` inside `bench/` and builds `lsh-bench`. For B2 to B8 it also does one
driven run of `--only` the unit's journeys against `go build ./cmd/lsh`, because the unit tests check journey
declarations only, never that a journey runs.

## Data files

| File | Origin | Handling |
|---|---|---|
| `results.json` | Generated: a full driven run (27 journeys, `binary_version lsh 5.0.0-20261201…+dirty`, binary path `/tmp/ci-runner-temp/lsh`). No test reads it. | Regenerate after the rewrite with the `lsh-bench run` from the skill, against the current `lsh`. Treat it as a comparison baseline: run the old bench (pre-B1 commit) and the new bench against the same binary, and `compare` must show identical dimensions. |
| `testdata/journeys.manifest` | Generated by `-update-journey-manifest` from `Journeys()` | Keep byte-identical through the rewrite. It is the pin that no journey was added, dropped or reordered. Regenerate only for a deliberate corpus change. |
| `testdata/observations.json` | Recorded real `lsh` output, sandbox paths normalized, adjusted by the 2026-12 rename commits | Keep as the classifier fixture. Re-record only if a journey proves the product output changed. |
| `testdata/issue2879/*.json`, `testdata/issue2995/*.json` + `PROVENANCE.md` | Byte copies of records written by released gentle-ai v2.2.x binaries, SHA-256 pinned | Keep untouched (forensic fixtures, `go:embed`ded). PROVENANCE.md stays as is. |
| `README.md` (807 lines) | Hand-written, partly stale: it cites `results-after.json`, "14 journeys", version 1.49.1, the retired `axis_damaged_store`/`axis_real_world`, and CI | Rewrite after B8 from the new code, much shorter. Keep the parts other files point to: the by-design vocabulary (the skill cites it), the Opt-in axes heading, and "Its own module". |
| `go.mod`/`go.sum` | Module path still upstream | Rename the module (for example `leash/bench`, like `leash/eval/orchestration`) in B2, since nothing imports it. |
| `bench/bench`, `lsh-bench` | Build outputs, gitignored | None. |

## Existing tests worth keeping as behavior pins

Keep these through the rewrite. They test behavior through package functions or recorded bytes:

- `classify_test` (recorded `observations.json`: block, unsupported, by-design, dead-end, envelope continuation),
  `metrics_test` (dimensions, null vs zero, proxy labels, unsupported excluded from aggregates),
  `report_test`, `report_dead_end_test`, `bench_b1_contract_test` (spec `bench-b1.md`): the measurement contract
  and output format.
- `main_test`: `run` exit codes (nonzero on any failed journey, zero when only unsupported) and `--only` selection.
- `runner_test`: the pty exchange (timeout kills and reaps, transcript drain, overall cap, slow first frame). This
  is the goroutine and timeout pin for B2.
- `journeys_manifest_test`, `journeys_id_collision_test` (unique IDs across files; `journeySources` must cover
  `Journeys()`), `axis_test` (axis selection, an axis cannot claim a core ID, default is none): corpus integrity.
- `journeys_printed_command_test` (printed-command words, dead-execute guard), `journeys_wave1_test`,
  `journeys_reviewed_superset_test`, `journeys_transition_test`, `journeys_issue_3565_test`,
  `axis_compatibility_test`: journey-helper behavior.
- `journeys_review_authority_test`: the registry checks. `TestPortableReviewAuthorityJourneys` runs real journeys
  only with `LSH_BENCH_BINARY` set; use it as the driven pin for B5 and B6.

Drop or rewrite as declaration checks: tests that pin retirement by reading source text rather than behavior.
`TestRetiredLifecycleImplementationsArePhysicallyRemoved` reads `axis_damaged_store.go` and `axis_real_world.go` by
name. `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation` greps `runner.go`. `axes_test`,
`axis_damaged_store_test` and `axis_real_world_test` only assert that something stays unregistered. A clean-room
rewrite with different file layout breaks these without any behavior change.

## eval/orchestration (only if kept)

| Unit | Files | Lines | Risk | Seam |
|---|---|---|---|---|
| E1 | main, runner, grade, report | 1,013 | `claude -p` subprocess with a 15-minute timeout; `git init` in a temp work dir; the per-run result JSON that `report` must still load (older files lack `workdir_changed_files`) | None outside the module |

Pins: `grade_test` (recorded `testdata/tiny.jsonl` and `delegate.jsonl`), `report_test`, `runner_test`. The
`tasks/*` fixtures are hand-written by the owner; keep them. `runs/` is gitignored local output.

## Surprises

- `eval/orchestration` is not inherited: the owner wrote it in this fork. Nothing uses it, and `evals/` replaces
  it.
- About 12% of bench is unreachable. The damaged-store axis is retired but its 2,446-line source is still there,
  partly reused by the issue 1800/2879/2995 journeys. `axis_real_world.go` is an empty file that a test requires.
- Because that axis is retired, the `bench_fixture` crash hook in `internal/reviewtransaction` has no live
  consumer. The owner may drop the hook, its build tag and its T3 contract-test case in a separate change.
- The root suite depends on bench source text (`bench/classify.go` constants). A bench rewrite can break
  `go test ./...` at the root.
- `README.md` and the installed `lsh-bench` skill describe a CI run and file names (`results-after.json`) that no
  longer exist.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/reviewtransaction/authority_disposition_closure_execute_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_damaged_store_exit_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation`, `TestRetiredLifecycleImplementationsArePhysicallyRemoved`.
