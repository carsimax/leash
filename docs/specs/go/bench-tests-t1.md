# Bench T1: retire the inherited bench test files

Unit T1 removes the last 15 inherited test files in `bench/` (package `main`, module `bench/go.mod`). Units B1 to B8
rewrote the production code and added `bench/bench_b1_contract_test.go` … `bench_b8_contract_test.go`. Those contract
tests already pin most of what the inherited files check. This document sorts every inherited test function into one of
three groups and specifies the rest for one writer:

- **COVERED**: a contract test pins the same behavior. Delete it.
- **DROP**: it scans source text or file names and pins no behavior (`bench-partition.md`, "Drop or rewrite as
  declaration checks"). Delete it.
- **REWRITE**: nothing else pins it. Rewrite it clean-room in a new file, using this document only.

All 15 files are deleted in one change, and their REWRITE tests land in 9 new files in the same change.

**Snapshot.** Branch `feat/own-license-rewrite` at `8b5bef6b8`, Go 1.27.3 on darwin/arm64. All 103 test functions
in scope pass. `cd bench && go test -count=1 .` takes about 140 s in total, and the inherited TTY tests take about 5 s
of that. `TestPortableReviewAuthorityJourneys` skips unless `LSH_BENCH_BINARY` is set.

## Summary

| Inherited file (`_test.go` omitted) | Lines | Tests | COVERED | DROP | REWRITE | Goes to |
|---|---:|---:|---:|---:|---:|---|
| `axis_compatibility` | 94 | 3 | 3 | | | deleted |
| `axis` | 108 | 7 | 7 | | | deleted |
| `classify` | 499 | 18 | 6 | | 12 | `classifier_recorded_bytes_test.go`, `classifier_rule_gaps_test.go` |
| `journeys_atomic_review` | 247 | 12 | 8 | 2 | 2 | `corpus_integrity_test.go` |
| `journeys_id_collision` | 212 | 5 | 1 | | 4 | `corpus_integrity_test.go` |
| `journeys_manifest` | 106 | 1 | | | 1 | `corpus_manifest_test.go` |
| `journeys_printed_command` | 198 | 4 | 4 | | | deleted |
| `journeys_review_authority` | 114 | 5 | 3 | 1 | 1 | `driven_authority_journeys_test.go` |
| `journeys_transition` | 10 | 1 | 1 | | | deleted |
| `journeys_wave1` | 175 | 5 | 5 | | | deleted |
| `main` | 198 | 5 | 3 | | 2 | `run_selection_test.go` |
| `metrics` | 303 | 10 | 7 | | 3 | `metrics_accounting_test.go` |
| `report_dead_end` | 114 | 3 | 3 | | | deleted |
| `report` | 110 | 3 | 3 | | | deleted |
| `runner` | 642 | 21 | 13 | | 8 | `tty_exchange_test.go` (7, helper process included), `capability_probe_cache_test.go` (1) |
| **total** | **3,130** | **103** | **67** | **3** | **33** | 9 new files |

The 33 REWRITE entries are 32 behaviors plus the pty helper process. In `corpus_integrity_test.go` the writer may merge
the three retired-surface policy checks (R-C5) into one test.

**Build constraints.** None of the inherited files has a `//go:build` line, and the new files need none either. The
module builds on macOS only (`xpty`, `flock`).

## Dependencies checked

- **No contract test uses an inherited helper.** A grep of `bench_b*_contract_test.go` for every helper the 15 files
  declare finds no match. The helpers are `withAxes`, `stubAxis`, `fixture`, `loadFixtures`, `allDeclaredJourneys`,
  `journeySource`, `journeySources`, `journeyIDOwner`, `journeyIDCollisions`, `updateJourneyManifest`,
  `journeyManifestPath`, `portableReviewAuthorityJourneyIDs`, `portableReviewAuthorityJourneySet`,
  `correctionPlanStatusJSON`, `correctionPlanStatusTestRun`, `rememberCorrectionPlanStatusForTest`, `resultsWith`,
  `benchmarkTestBinary`, `assertDimension`, `byDesignResults`, `deadEndColumnCell`, `fakeBinary`, `startTTYHelper`,
  the fake terminal types, `reviewModeStubBinary`, `stubJourney` and `argvLines`. All of them can go.
- **The regeneration flag.** `-update-journey-manifest` and the test name `TestRegisteredJourneysMatchTheManifest` are
  a user-facing contract. They appear in `skills/lsh-bench/SKILL.md` and its installed copy
  `internal/assets/skills/lsh-bench/SKILL.md`, in `CLAUDE.md`, `bench-partition.md` and `bench-b3.md`, all as
  `go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest` run inside `bench/`. **Keep the
  flag name and the test name exactly.** No document cites the file name, so the new file name is free.
- **`journeys_id_collision_test.go` and production file names.** That test maps each journey constructor to its
  production source file, and specs `bench-b4.md` to `bench-b8.md` (section 5.3) say "keep the mapping or update that
  test with it". The mapping names production files, not the test file, so the test file can be renamed. **The
  rewritten map (R-C2) must name the same 30 production files**, listed below.
- **`runner.go` no longer has to keep its name.** `bench-b2.md` 5.3 required it only because
  `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation` read the file. That test is DROPPED. The same goes for
  `journeys_atomic_review.go` and `journeys_provider_capture.go`, which
  `TestRetiredLifecycleImplementationsArePhysicallyRemoved` read (`bench-b6.md` 5.3).
- **`testdata/observations.json`** (18 recorded records) is read only by `classify_test.go`. The REWRITE tests in
  `classifier_recorded_bytes_test.go` must keep reading it, so that no fixture becomes orphaned. Leave the file's
  bytes untouched.
- **Root module.** `internal/cli/refusal_ratchet_test.go` (`TestRefusalRatchetVocabularyMatchesBenchClassifier`)
  parses `bench/classify.go`, not a test file, so it is unaffected. `internal/gofmtcheck` checks the new files.
- **Name collisions.** Prefix every new helper, type, var and const with `t1` (for example `t1LoadRecorded`,
  `t1JourneySources`, `t1Terminal`). Test names are free. They must not clash with a `TestContractB…` name. Reusing
  an inherited test name is fine once its file is gone. The new helper process must not reuse the environment
  variable `GO_WANT_TTY_HELPER` or the B2 contract helper's variable. Use `T1_TTY_HELPER` and `T1_TTY_HELPER_MODE`.

## COVERED and DROP (delete, nothing to write)

| Inherited test | Pinned by |
|---|---|
| `axis_compatibility`: `TestCompatibilityAxisDeclaresItselfAndItsJourneys` | `TestContractB3RegisteredAxes` (black-box, properties, cw01/cw03/cw04 IDs), `TestContractB3JourneyDeclarations` (cw04 Source `…/issues/2885`, steps) |
| `TestCompatAssertNamedRefusalFiresOnSuccessAndOnDeadEnd`, `TestCompatAssertNoRepositoryContextFiresOnEitherSpelling` | `TestContractB3CompatAssertions` |
| `axis`: `TestSelectAxesDefaultsToNone`, `…ByNameAndAll`, `…RefusesAnUnknownName` | `TestContractB3SelectAxes` |
| `TestValidateAxesRejectsAnAxisThatDeclaresNothing`, `…AJourneyIDTheCoreAlreadyOwns` | `TestContractB3ValidateAxes` |
| `TestEveryRegisteredAxisPassesCorpusValidation` | `TestContractB3RegisteredAxes` (calls `validateAxes` and `validateCorpus` per axis) |
| `TestSortJourneysKeepsTheCoreAndTheAxesApart` | `TestContractB1SortJourneys` |
| `classify`: `TestEnvelopeContinuationMakesABlockInBand` | `TestContractB1ClassifyOrder` ("envelope continuation outranks by_design") |
| `TestDeclaredDeadEndOnlyAppliesWhenNothingIsNamed` | first half: `TestContractB1ClassifyOrder` ("unverified by_design falls to dead_end"); second half: R-K11 below |
| `TestCorpusDeclarationsAreValid` | `TestContractB3JourneysOrderAndReviewModes` (`validateCorpus(Journeys())`) |
| `TestValidateCorpusFailsLoudly` | `TestContractB2ValidateCorpusMessages` (every message, exact) |
| `TestIsBlockCoversZeroExitDenials` | `TestContractB1BlockAndUnsupportedRules` |
| `TestUndeclaredStepsCarryNoDeadEndOutcome` | `TestContractB1DeclarationOutcomeReasons` (last check) |
| `journeys_atomic_review`: `TestCorpusJourneysDeclareReviewMode` | `TestContractB3JourneysOrderAndReviewModes` (every live ID with its mode), `TestContractB3RegisteredAxes` (axis journeys' modes) |
| `TestRetiredSDDReplacementsRemainActive`, `TestCorpusRejectsRetiredOrdinaryPathReviewJourneys` | `TestContractB6RetirementMap` and the B5/B6 liveness checks over `retiredAtomicJourneyReplacements` |
| `TestHistoricalCompatibilityJourneysAreNarrowlyNamed` | `TestContractB3JourneyDeclarations` (j85 Title and Source in full) |
| `TestFinalAtomicMigrationJourneysRatifyIssue3417`, `TestCurrentTerminalJourneysRequireAcknowledgementBeforeBurn`, `TestAtomicBurnFinalStepPinsTerminalSelectorlessStatus`, `TestAtomicReviewJourneysRatifyAcknowledgementContract` | full Title, Source, step names and review modes of j12 (B3), j59 (B5), j78 and j111 (B6), and j89, j105, j114 (B8) contract declaration tables. They contain every phrase these tests search for. |
| **DROP** `TestRetiredLifecycleImplementationsArePhysicallyRemoved` | Source-text scan for function names that no longer exist. No behavior. |
| **DROP** `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation` | Source-text scan of `runner.go`. The behavior (no `LSH_RDD_NEW_LINEAGE` in a child's environment) is pinned by `TestContractB2SandboxEnvExactOrder` and `TestContractB2ChildSeesOnlyTheSandboxEnvironment`. |
| `journeys_id_collision`: `TestRetiredSDDJourneysAreAbsent` | `TestContractB3JourneysOrderAndReviewModes` (the exact live corpus) plus the B6 retirement map |
| `journeys_printed_command`: `TestPrintedCommandArguments` | `TestContractB3SplitPrintedCommandWords`, `TestContractB3PrintedCommandArguments` |
| `TestRunPrintedTransitionRefusesATransitionWithNothingToRun` | `TestContractB3PrintedTransitionArguments` |
| `TestDeadExecuteTransitionsSeesWhatTheClassifierCannot`, `…AcceptsWhatIsGenuinelyRunnable` | `TestContractB1DeadExecuteTransitions`, `TestContractB1ObserveRecordsAndRecovery` (an exit-0 dead transition is not a block and is recorded) |
| `journeys_review_authority`: `TestReviewRecoveryGuardRailsPreserved` | B4 contract (j43 ID and step names, per `bench-b4.md` 6) |
| `TestPortableReviewAuthorityJourneysAreRegistered`, `TestIndependentReviewAuthorityProofRemains` | `TestContractB3JourneysOrderAndReviewModes` (j59 and j111 are live) |
| **DROP** `TestRetiredSDDSourceAbsent` | Checks only that `journeys_sdd.go` does not exist. No behavior. |
| `journeys_transition`: `TestTransitionCorpusPreservesStandaloneReviewModeChange` | `TestContractB3RegisteredAxes` (tr09) |
| `journeys_wave1`: all five | `TestContractB5WaveReviewInvocationArgs`, `…ResultTypes`, `…CaptureCorrectableFinding`, `…ReadCorrectionStatusForContract`, `…CorrectionSubmissionArguments`, `…GateChecks`; raw-byte carry also `TestContractB3CorrectionStatusContinuation` (`bench-b5.md` 6) |
| `main`: `TestRunExitsNonzeroWhenAnyJourneyFailed`, `…ZeroWhenJourneysAreOnlyUnsupported`, `…ZeroWhenEverythingCompleted` | `TestContractB2RunWritesResultsReportAndExitCode`, `TestContractB2WriteJSONReadResultsAndExecutable` (`runExitCode`) |
| `metrics`: `TestUnsupportedCommandsAreNeitherBlockNorRecovery`, `TestUncapturedStderrMakesTheDimensionNull` | `TestContractB1ObserveRecordsAndRecovery` |
| `TestModelRunProxyIsLabelled` | `TestContractB1MetricsLabels` |
| `TestAggregateKeepsNullNull`, `TestAggregatePropagatesProxyLabel` | `TestContractB1AggregateDetails` |
| `TestCompareRendersUnsupportedDistinctlyFromZero`, `TestCompareTotalsCoverOnlyTheComparableSubset` | `TestContractB2DimensionRowsAndCells` (`unsup` cell), `TestContractB2CompareGolden` (comparable `[a]`, excluded `[c, d]`, totals over `a` only, `null -> unsup`) |
| `report`: all three; `report_dead_end`: all three | `TestContractB2RunReportGolden` (by-design section with shape and quote, stale by-design, stale dead end printed `0`, minimal report without a by-design section and with `n/a` dead end and its legend note), `TestContractB2DimensionRowsAndCells` (`deadEndUnexercised`, dead-end note) |
| `runner`: `TestRunTTYCleansUpAfterARealExchangeFailure` | `TestContractB2RunTTYTranscriptAndExitCodes` (a failed exchange kills the child) |
| `TestRunTTYOverallCapKillsAForeverChatteringExchange`, `TestRunTTYInactivityBudgetStillKillsASilentExchange` | `TestContractB2RunTTYBudgetsAndCleanup` |
| `TestInvokeTTYReportsPromptStartFailure` | `TestContractB2InvokeTTYAndJourneyRunRecords` |
| `TestProbeCapabilityAcceptsAStateFailure`, `…RejectsAMissingFlag`, `TestHelpProbeRejectsALegacySurface` | `TestContractB2CapabilityProbe` |
| `TestReadBackBlanksGitTrace` | `TestContractB2InvokeObservations` (`readBackAt` trace blank, `invoke` trace set) |
| `TestOptedInJourneyEnablesReviewModeFirst`, `TestOptedInJourneyFailsWhenTheSwitchDoesNotComeOn` | `TestContractB2ReviewPreconditionFailures` |
| `TestUntouchedJourneyNeverTouchesTheSwitch` | `TestContractB2RunJourneyStepSemantics` (untouched journeys, exact invocation log) |
| `TestSandboxEnvKeepsTempFilesInsideTheSandbox`, `TestSandboxEnvKeepsWindowsHomeInsideTheSandbox` | `TestContractB2SandboxEnvExactOrder`, `TestContractB2NewSandboxLayout` |

## REWRITE: behavior to pin

The procedures below are prose. The writer chooses the structure: tables, subtests, helpers. Literals that an
assertion depends on are exact. A suggested test name follows each ID, and the writer may rename it.

### `classifier_recorded_bytes_test.go` (reads `testdata/observations.json`)

The file holds a JSON array of records. Each record has `name` plus the `Observation` fields (`args`, `exit_code`,
`stdout`, `stderr`, `stdout_captured`, `stderr_captured`). A `t1` loader indexes the records by name. It fails the
test if the file is missing, cannot be parsed, or yields no records. These tests guard the classifier against bytes a
real `lsh` once emitted. They do not guard the product. A comment should say so, and should say that a fixed refusal is
added as a new record rather than by editing an old one.

- **R-K1 `TestClassifyRecordedObservations`**: `Classify` of each named record returns the class below. Each case
  should report its name and the reason on failure.

  | Record | Class | Why |
  |---|---|---|
  | `low_risk_start`, `low_risk_finalize` | `NotABlock` | exit 0, no denial |
  | `gate_allow` | `NotABlock` | `allowed: true` |
  | `status_collect` | `NotABlock` | read-only status, exit 0 |
  | `mode_disable` | `NotABlock` | turning the switch off is not a block |
  | `high_risk_start` | `NotABlock` | the consent-skipped notice is a prompt, not a block |
  | `gate_disabled_unmanaged` | `NotABlock` | delivery disabled/unmanaged hands off to repository policy |
  | `gate_unmanaged_switch_on` | `BlockInBand` | exit 1, stderr names `lsh review start` |
  | `finalize_without_evidence` | `BlockInBand` | stderr names `lsh review capture-evidence` and the follow-up |
  | `invalid_flag_combination` | `BlockInBand` | stderr names both escapes |
  | `gate_without_receipt` | `BlockOutOfBand` | nothing runnable named |
  | `finalize_without_results` | `BlockOutOfBand` | names the requirement, no command |
  | `rejected_capture` | `BlockOutOfBand` | no recapture command |
  | `start_while_disabled` | `BlockOutOfBand` | does not name `lsh review mode enable` |
  | `abandon_without_token` | `BlockOutOfBand` | lists flags, no command that makes the token |
  | `bare_repository_start` | `BlockOutOfBand` | names an action but no command; any exemption comes from the corpus, not the bytes |

- **R-K2 `TestRecordedUnsupportedIsNeitherPassNorBlock`**: for `undefined_flag` and `unknown_verb`, `IsUnsupported`
  is true, `IsBlock` is false and `Classify` is `NotABlock`. This is the cross-version guard.
- **R-K3 `TestByDesignNeedsItsQuoteInTheRecordedBytes`**: the declaration is shape `ByDesignOperatorKnowledge`, next
  action `run the same command again from a checkout`.
  - (a) A synthetic observation (exit 1, stderr `Error: no.`, both streams captured) carrying that declaration
    classifies `BlockOutOfBand`. Its `byDesignOutcome` is non-nil, not applied, and has a non-empty reason.
  - (b) The recorded `bare_repository_start` with the same declaration attached classifies `BlockByDesign`, and its
    outcome is applied with that shape.
- **R-K4 `TestConsentNoticeCountedFromRecordedStderr`**: `countConsentNotices` of `high_risk_start`'s stderr is 1, and
  of `low_risk_start`'s stderr is 0.

### `classifier_rule_gaps_test.go` (synthetic rows the B1 contract does not carry)

- **R-K5 `TestRunnableCommandPhrasings`**: `HasRunnableCommand` returns:

  | Text | Result |
  |---|---|
  | ``capture it first with `lsh review capture-evidence`, then`` | true |
  | `rerun with "lsh review start --projection staged"` (double quotes) | true |
  | `run lsh review mode disable to turn reviews off` | true |
  | `validate delivery with lsh review validate --gate <gate>` | false |
  | `lsh could not read an answer` | true (pin as-is: see Defects) |
  | `reported by lsh` | false |
  | `review finalize requires all 4 original reviewer result(s)` | false |
  | `run lsh review status --json or lsh review repair --lineage <id>` | true |

- **R-K6 `TestEnvelopeContinuationThroughNextTransition`**: `HasEnvelopeContinuation` returns:

  | stdout | Result |
  |---|---|
  | `{"next_transition":{"kind":"collect","collect":{"inputs":[{"capture_operation":"review.capture-result"}]}}}` | true |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.finalize","command":"lsh review finalize --lineage=review-1"}}}` | true |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.recover"}}}` | false |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.recover","command":""}}}` | false |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.validate","command":"lsh review validate --gate <gate>"}}}` | false |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.status","command":"lsh"}}}` | false |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"","command":"lsh review status --cwd=."}}}` | false |
  | `{"next_transition":{"kind":"execute","execute":{"operation":"review.recover","binding":{"recovery_operation":"review.recover"}}}}` | false (a key nested in a dead execute does not rescue it) |
  | `{"next_action":"review.repair"}` | true |
  | `{"context":{"recovery_operation":"review.recover"}}` | true |
  | `{"next_action":"stop"}` | false |
  | `{"next_action":""}` | false |
  | `{"action":"explicit-maintainer-action"}` | false (`action` is not a continuation key) |
  | `Error: something went wrong` | false |

- **R-K7 `TestNamedRunnableCommandOutranksByDesign`**: exit 1, both streams captured, stderr
  `Error: nothing to review; run the same command again from a checkout, or rerun lsh review start --projection staged`,
  and the R-K3 declaration attached. The quote is present, but a runnable command is named, so the class is
  `BlockInBand`. `byDesignOutcome(…, BlockInBand)` is not applied and has the reason
  `the product named a runnable continuation, and mechanical evidence outranks the declaration`.
- **R-K8 `TestUnrecognisedShapeNeverBuysTheExemption`**: exit 1, both streams captured, stderr `Error: do the thing`,
  and a declaration with shape `because-i-said-so` and next action `do the thing`. The quote is present in the bytes,
  yet the class is `BlockOutOfBand`. A corpus error can only make a block look worse.
- **R-K9 `TestSelfRecoveredOutranksANamedCommand`**: exit 1, stderr `Error: rerun lsh review start`, `SelfRecovered`
  true. The class is `BlockSelfRecovered`.
- **R-K10 `TestArgvProbeSpellings`**:
  - `hasManualAuthorization` is true for `review abandon --maintainer-authorization "schema\nlineage=x"`, for
    `review abandon --maintainer-authorization=schema\nlineage=x` and for `review abandon -maintainer-authorization
    token`.
  - It is false for a blank value (`"  "`), when the flag is absent (`review abandon --lineage x`) and for a trailing
    flag with no value.
  - `isCaptureResult` is true for `review capture-result --lens review-risk --input r.json`, false for
    `review capture-result --preflight --lens review-risk`, and false for `review capture-evidence --input e.txt`.
- **R-K11 `TestStaleDeadEndDeclarationIsReported`**: `DeclaredDeadEnd` true, exit 1, stderr
  ``review abandon refused: capture the diagnosis with `lsh review inspect-authority --cwd "/repo"` and escalate that report``.
  - `Classify` returns `BlockInBand`: a named continuation beats the declaration.
  - `deadEndOutcome` is non-nil and not applied, and its reason contains `stale`. The full reason is
    `the product named a runnable continuation, so the declaration is stale and should be removed`.

### `metrics_accounting_test.go`

- **R-M1 `TestAccumulatorCountsEveryDimension`**: one fresh accumulator observes six invocations in order. Both streams
  are captured unless stated otherwise.
  1. `review start`: stdout `{"state":"reviewing"}`, stderr `lsh reviewed this change without asking, because this
     session has no terminal to answer on.\n`, git count pointer to `3`.
  2. `review capture-result --lens review-risk --input r.json`: stdout `{"admission_decision":"completed"}`.
  3. `review finalize`: exit 1, stderr `Error: review finalize requires all 4 original reviewer result(s)\n`.
  4. `review status`: exit 1, stderr `Error: still stuck\n`.
  5. `review finalize --captured-results=true`: stdout `{"state":"approved"}`.
  6. `review abandon --maintainer-authorization` with the value `schema\nlineage=x`: stdout
     `{"operation":"review/abandon"}`.

  Only call 1 passes a git count. No call passes the model-run flag. Expected `metrics("")`:

  | Dimension | Value |
  |---|---|
  | human_prompts | 1 |
  | manual_tokens | 1 |
  | commands_to_completion | 6 |
  | model_runs | 1 |
  | git_subprocesses | 3 |
  | blocks | total 2, both out_of_band |
  | recovery_round_trips | 2 (calls 4 and 5, after the block at 3) |
  | human_surface_bytes | the summed byte length of the three stderr strings |

  Every one of these is a measured, non-null value.
- **R-M2 `TestAggregateExcludesUnsupportedAndFailedJourneys`**: `aggregate` over four journeys:

  | ID | Status | Metrics |
  |---|---|---|
  | `a` | completed | prompts 2, tokens 1, commands 9, blocks in_band 1 and out_of_band 2, recovery 3, model 4, surface 500, git 10 |
  | `b` | unsupported | every dimension 99, blocks dead_end 99 |
  | `c` | failed | none |
  | `d` | completed | prompts 1, tokens 0, commands 3, blocks out_of_band 1, recovery 0, model 1, surface 100, git 5 |

  Expected: counted, unsupported and failed are 2, 1 and 1. Totals are prompts 3, commands 12, model 5, surface 600,
  block total 4 and dead_end 0. Nothing from `b` leaks into the totals.
- **R-M3 `TestAnalyzeSessionUsesTheSameClassifier`**: `analyzeSession` over three records. None carries a git count,
  and every record has both streams captured.
  1. `review start`: exit 0, stdout `{"state":"reviewing"}`, stderr the R-M1 consent notice.
  2. `review finalize`: exit 1, stderr ``Error: capture it first with `lsh review capture-evidence`\n``.
  3. `review capture-result --input r.json`: exit 0, stdout `{"admission_decision":"completed"}`.

  Expected:
  - in_band blocks 1, human_prompts 1, commands_to_completion 3.
  - model_runs has derivation `DerivedProxy` and value 1.
  - git_subprocesses is null.

### `run_selection_test.go`

- **R-R1 `TestBlankOnlySelectorRunsTheDefaultCorpus`**:
  - The stub is a real executable (a `t1` helper writes it in a temp dir). It appends its joined argv to a log, prints
    `test` and exits 0 for `--version`, and otherwise prints `unknown review command "review"` to stderr and exits 1.
    A shell script is enough. The original built a Go program, and the Go build is not part of the behavior.
  - The corpus is one journey: ID `known`, `reviewUntouched`, and one step named `invoke test binary`. The step's
    fixture creates `sandbox.Repo`, and its args are `review`.
  - Call `commandRunWith` with `--binary <stub> --out <tmp>/results.json` and an always-true executable check, in two
    cases: the `--only` flag omitted, and `--only " , "`. Both exit 0, and both write results holding exactly one
    journey, `known`. A selector made only of commas and blanks means the default corpus, not an empty selection.
- **R-R2 `TestExecutableNeedsAnExecuteBit`**: a regular file written with mode `0o644` is not `executable`. After
  `chmod 0o755` it is.

### `tty_exchange_test.go` (the goroutine and timeout pins of B2)

- **Helper process.** `TestT1TTYHelperProcess` returns immediately unless `T1_TTY_HELPER=1`. It reads
  `T1_TTY_HELPER_MODE`:
  - `hang`: sleeps forever.
  - `burst`: prints `ready\n`, reads one byte from stdin, then prints 128×1024 `x` bytes followed by `done\n`.
  - any other mode fails.

  A `t1` starter opens an `xpty.NewPty(80, 24)`, starts `os.Args[0] -test.run=TestT1TTYHelperProcess` with the two
  variables added, and returns the command and the terminal.
- **R-T1 `TestRunTTYClosesTheTerminalToReleaseABlockedExchange`**: a fake terminal whose Read blocks until Close.
  After Close, it returns `ready\n` once and EOF afterwards. Its Close blocks until the exchange has finished. The
  exchange reads one line and then signals that it has finished. Call `runTTYWithTimeout` with args `welcome`, a 1 s
  budget, and a wait that returns nil immediately. It returns no error. Proves that when the child is done but the
  exchange is still blocked on a read, the runner closes the terminal after the cleanup grace, and does not deadlock
  even though Close waits on the exchange.
- **R-T2 `TestRunTTYWaitsForTheTranscriptDrain`**: a fake terminal whose Read blocks until Close, then signals
  "drain started" and blocks until the test releases it, then returns EOF. The exchange and the wait both return nil.
  Run `runTTYWithTimeout` (1 s) in a goroutine.
  - It must not return within `ttyCleanupGrace + 100ms` after the drain started.
  - After the release it returns nil.
- **R-T3 `TestRunTTYInactivityKillsAndReapsARealChild`**: a real `hang` helper, a 100 ms budget, and an exchange that
  returns nil at once. The wait wrapper counts its calls and returns the error `WaitProcess context has a deadline`
  if its context has one. Otherwise it delegates to `xpty.WaitProcess`. Expected:
  - the error matches `context.DeadlineExceeded`;
  - the call returns within 1 s;
  - the wait was called once;
  - `cmd.ProcessState` is set (the child was reaped);
  - the exit code is -1.
- **R-T4 `TestRunTTYDrainsOutputAfterTheExchange`**: a real `burst` helper, a 5 s budget and `xpty.WaitProcess`. The
  exchange reads one line, which must be `ready\r\n` (the pty turns `\n` into CRLF), and writes `q\n`. Expected: no
  error, stdout contains `done` and is at least 128×1024 bytes long, and the child is reaped.
- **R-T5 `TestRunTTYTreatsPTYBytesAsProgress`**: a scripted fake terminal plays frames, each a silence followed by text:
  1. 400 ms, then `\x1b[2J\x1b[HReceipt-Driven Development\r\n`
  2. 400 ms, then `review is currently `
  3. 700 ms, then `ENABLED globally.\r\n`

  Close interrupts a pending read with `os.ErrClosed`. A Write containing `q` "quits" the fake child, and the fake
  wait returns on quit or Close. The exchange reads byte by byte until the screen contains
  `review is currently ENABLED globally.` and then writes `q`. The inactivity budget is 1 s. The total of 1.5 s is
  longer than the budget, but no single silence is. Expected: no error, the transcript holds the banner, exit 0.
  This is issue #3971 with every duration scaled down.
- **R-T6 `TestRunTTYJoinsCloseAndWaitFailures`**:
  - Setup: a real `hang` helper whose terminal is wrapped so that Close counts its calls, closes the real pty and
    returns the error `close failed`. The exchange returns `exchange failed`. The wait calls `xpty.WaitProcess` and
    then returns the error `wait failed`. The budget is 1 s.
  - The returned error matches both `wait failed` and `close failed` through `errors.Is`.
  - The exit code is -1, and stderr contains `wait failed`.
  - The wait was called once and Close once, and the child is reaped.

### `capability_probe_cache_test.go`

- **R-P1 `TestHelpReadAndProbeUseSeparateCacheEntries`**:
  - A sandbox from `newSandbox(<root>/fake, <root>)` with its `Repo` created. Its binary is a shell script: when the
    joined argv contains `--help`, it prints `Error: flag provided but not defined: -help` to stderr and exits 1.
    Otherwise it prints `Error: fixture requires --cwd` and exits 1.
  - With one `newCapabilityProbe`, `supported(&Capability{Verb: legacy finish})` is false.
  - Then the same probe's `supported` with `Verb: legacy finish` and `Probe: legacy finish --expected-revision=probe`
    is true. The probe answer must not come from the help read's cache entry for the same verb.

### `corpus_integrity_test.go`

- **R-C1 `TestJourneyIDCollisionsNameBothOffenders`**: a `t1` collision function walks a list of (file, journeys)
  sources in order and returns one message per collision.
  - A full ID seen before reports
    `journey ID "<id>" is defined in both <first file> and <second file>; pick an ID no journeys_*.go file uses yet`,
    and that journey is not then checked for a prefix clash.
  - Otherwise, the prefix is the ID up to its first `-` (the whole ID when there is none). A prefix seen before
    reports
    `journey numeric prefix "<prefix>" is shared by "<first id>" in <first file> and "<second id>" in <second file>; pick a number no journeys_*.go file uses yet`.
  - Both cases are pinned with sources `journeys_alpha.go` and `journeys_beta.go`. The same full ID `j110-alpha`
    yields exactly the first message. `j110-alpha` against `j110-beta` yields exactly the second.
- **R-C2 `TestJourneyIDsAreUniqueAcrossSourceFiles`**: the `t1` source map below, with each constructor's output
  passed through `removeRetiredAtomicJourneys`, yields no collisions. Each collision is reported as its own error.

  | File | Constructor |
  |---|---|
  | `journeys.go` | `coreJourneys` |
  | `journeys_edge.go` | `edgeJourneys` |
  | `journeys_review_recovery.go` | `reviewRecoveryJourneys` |
  | `journeys_stop_hook.go` | `stopHookJourneys` |
  | `journeys_capture_evidence_v5.go` | `captureEvidenceDescriptorJourneys` |
  | `journeys_scope_changed_fixture.go` | `scopeChangedFixtureJourneys` |
  | `journeys_wave1.go` | `waveOneJourneys` |
  | `journeys_wave3.go` | `waveThreeJourneys` |
  | `journeys_atomic_review.go` | `atomicReviewJourneys` |
  | `journeys_wave5.go` | `waveFiveJourneys` |
  | `journeys_zero_delta.go` | `zeroDeltaJourneys` |
  | `journeys_lens_context_budget.go` | `lensContextBudgetJourneys` |
  | `journeys_local_gate_advance.go` | `localGateBaseAdvanceJourneys` |
  | `journeys_capture_result_dry_run.go` | `captureResultDryRunJourneys` |
  | `journeys_issue_2031.go` | `issue2031Journeys` |
  | `journeys_finding_id_prefix.go` | `findingIDPrefixJourneys` |
  | `journeys_reviewed_superset.go` | `reviewedSupersetJourneys` |
  | `journeys_staged_delivery.go` | `stagedDeliveryJourneys` |
  | `journeys_frozen_lineage_resume.go` | `frozenLineageResumeJourneys` |
  | `journeys_issue1800.go` | `issue1800Journeys` |
  | `journeys_issue2879.go` | `issue2879Journeys` |
  | `journeys_issue2906.go` | `issue2906Journeys` |
  | `journeys_issue_3565.go` | `issue3565Journeys` |
  | `journeys_repository_context.go` | `repositoryContextJourneys` |
  | `journeys_provider_capture.go` | `providerCaptureRetryJourneys` |
  | `journeys_issue3587.go` | `issue3587Journeys` |
  | `journeys_issue3772.go` | `issue3772Journeys` |
  | `journeys_issue3776.go` | `issue3776Journeys` |
  | `journeys_issue3813.go` | `issue3813Journeys` |
  | `journeys_issue2995.go` | `issue2995Journeys` |

- **R-C3 `TestJourneySourcesCoverTheWholeCorpus`**: the IDs from the source map and the IDs from `Journeys()` are
  equal as multisets: each ID appears the same number of times in both. On failure, the message names each
  disagreeing ID with its signed difference, sorted. It also says that every `journeys_*.go` file must be registered
  in the source map so that the collision check covers it.
- **R-C4 `TestRetiredSurfacesStayOutOfTheCorpus`** (merging the R-C5 checks is allowed): the scope is `Journeys()`
  plus the journeys of every registered axis (`Axes()`).
  - (a) Except for `j85-review-parse-refusals-are-preflight`, no journey's lowercased Title or step names contain any
    of: `receipt survives`, `receipt preserves`, `receipt allows`, `pre-push allows`, `pre-pr binds`, `gate allows`,
    `gate denies`, `gate blocks`, `delivery is discovered selector-free`, `staged delivery candidate can validate`.
  - (b) No step's `Requires.Verb`, joined with spaces, equals `review finalize`, `review capture-evidence` or
    `review retry-final-verification`.
  - (c) No step's `Requires.Verb[0]` starts with `sdd-`.

  The current corpus passes all three checks. They guard future additions. The B3 to B8 contract tests pin today's
  declarations exactly but do not state these rules.

### `corpus_manifest_test.go`

- **R-C6 `TestRegisteredJourneysMatchTheManifest`** (keep this name): a package-level `flag.Bool` named exactly
  `update-journey-manifest` (a `t1` variable). Its usage text says it rewrites `bench/testdata/journeys.manifest` from
  the registered corpus.
  - The test collects the IDs of `Journeys()` and reports an error for any duplicate. It then sorts them.
  - **With the flag:** it writes the sorted IDs, each followed by `\n`, to `testdata/journeys.manifest` with mode
    `0o644`, logs how many it wrote, and passes.
  - **Without the flag:** it reads the manifest. If the file is missing, the test fails with a message that includes
    the regeneration command. It trims the content, splits it into lines, and ignores blank lines.
  - Each registered ID absent from the manifest is reported as an error, and so is each manifest ID that is no longer
    registered.
  - When the two sets agree, the manifest lines must already be sorted. Otherwise the test reports that sorting is
    what makes concurrent additions merge cleanly.
  - Whenever it reports a difference, it logs the regeneration command. Write the command the way the skill does:
    `go test . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest`, run from inside `bench/`. See
    Defects.

  Running the test with the flag on today's tree must leave `testdata/journeys.manifest` byte-identical (27 lines).

### `driven_authority_journeys_test.go`

- **R-D1 `TestPortableReviewAuthorityJourneys`** (keep this name, since `bench-partition.md`, `bench-b5.md` and
  `bench-b6.md` cite it):
  - When `LSH_BENCH_BINARY` is empty, it skips with `set LSH_BENCH_BINARY to run the native review authority journeys`.
  - Otherwise, for each registered journey whose ID is `j59-current-status-and-start-ignore-sibling-worktree-transaction`
    or `j111-approved-transaction-burns-and-shipped-gates-are-unmanaged`, it runs `runJourney(binary, journey)` in a
    subtest named by the ID. The result's status must be `StatusCompleted`.
  - Either ID missing from `Journeys()` is an error.

  This is the driven pin for B5 and B6. It runs a real `lsh`.

## Pre-existing defects

- **Wrong regeneration hint** (fixed in the rewrite: message text only, no assertion depends on it). The inherited
  manifest test tells the reader to run `go test ./bench -run TestRegisteredJourneysMatchTheManifest
  -update-journey-manifest`. `bench/` is its own module, so that command works neither from the repository root nor
  from inside `bench/`. R-C6 uses the skill's form.
- **Pin as-is: prose beginning with `lsh` counts as a runnable command.** `HasRunnableCommand("lsh could not read an
  answer")` is true, because the product name followed by any word passes the grammar. The inherited test pins this
  on purpose ("bare product name"), and R-K5 keeps it. Tightening the grammar is a separate product decision for B1.
- **Pin as-is: flag spellings differ between the two argv probes.** `hasManualAuthorization` accepts
  `-maintainer-authorization` (R-K10). `isCaptureResult` does not treat `-preflight` as a preflight
  (`TestContractB1ArgvHelpers`). Both behaviors are pinned as they are today.
- **Comment drift** (not carried over). A comment in the inherited `TestAccumulatorCountsEveryDimension` says three
  commands were spent recovering, but the assertion (correctly) says 2. R-M1 states 2.
- **Leftovers not carried over.** The stub binary named `lsh-test.exe`, the Windows wording in
  `TestSandboxEnvKeepsWindowsHomeInsideTheSandbox`, and the unused helper modes `exit` and `quit`.

## Writer steps

1. Create the 9 new files in `bench/` (package `main`): `classifier_recorded_bytes_test.go`,
   `classifier_rule_gaps_test.go`, `metrics_accounting_test.go`, `run_selection_test.go`, `tty_exchange_test.go`,
   `capability_probe_cache_test.go`, `corpus_integrity_test.go`, `corpus_manifest_test.go`,
   `driven_authority_journeys_test.go`. None of these names exists today.
2. Delete the 15 inherited files: `axis_compatibility_test.go`, `axis_test.go`, `classify_test.go`,
   `journeys_atomic_review_test.go`, `journeys_id_collision_test.go`, `journeys_manifest_test.go`,
   `journeys_printed_command_test.go`, `journeys_review_authority_test.go`, `journeys_transition_test.go`,
   `journeys_wave1_test.go`, `main_test.go`, `metrics_test.go`, `report_dead_end_test.go`, `report_test.go`,
   `runner_test.go`.
3. Do not touch production `.go` files, `testdata/`, the skill or `CLAUDE.md`. The spec references to the deleted
   file names (`bench-partition.md`, `bench-b1.md` to `bench-b8.md`, `test-triage.md`) are left for the
   post-step-4 reference sweep that `test-triage.md` Progress describes.

## Acceptance

```
cd bench && go vet ./... && go test -count=1 ./...
cd bench && go test -count=1 . -run TestRegisteredJourneysMatchTheManifest -update-journey-manifest && git diff --exit-code testdata/journeys.manifest
gofmt -l bench/          # prints nothing
scripts/deadcode-ratchet.sh   # from the repository root
go test -count=1 ./internal/gofmtcheck
go test -count=1 ./internal/cli -run '^TestRefusalRatchetVocabularyMatchesBenchClassifier$'
```

`ls bench/*_test.go` lists only the eight `bench_b*_contract_test.go` files and the nine new files. Grepping
`bench/*_test.go` for `GO_WANT_TTY_HELPER`, `journeySources(` or `allDeclaredJourneys` finds nothing.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/axis_compatibility_test.go` | deleted; its tests are covered by the bench contract tests (this unit) |
| `bench/axis_test.go` | deleted; its tests are covered by the bench contract tests (this unit) |
| `bench/classify_test.go` | deleted; rewritten as `bench/classifier_recorded_bytes_test.go`, `bench/classifier_rule_gaps_test.go` (this unit) |
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (this unit) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (this unit) |
| `bench/journeys_review_authority_test.go` | deleted; rewritten as `bench/driven_authority_journeys_test.go` (this unit) |
| `bench/journeys_transition_test.go` | deleted; its tests are covered by the bench contract tests (this unit) |
| `bench/metrics_test.go` | deleted; rewritten as `bench/metrics_accounting_test.go` (this unit) |
| `bench/report_dead_end_test.go` | deleted; its tests are covered by the bench contract tests (this unit) |

It also names 52 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAggregateKeepsNullNull`, `TestAggregatePropagatesProxyLabel`, `TestAtomicBurnFinalStepPinsTerminalSelectorlessStatus`, `TestAtomicReviewJourneysRatifyAcknowledgementContract`, `TestBenchRunnerDoesNotRestoreNewLineageEnvironmentActivation`, `TestCompareRendersUnsupportedDistinctlyFromZero`, `TestCompareTotalsCoverOnlyTheComparableSubset`, `TestCompatAssertNamedRefusalFiresOnSuccessAndOnDeadEnd`, `TestCompatAssertNoRepositoryContextFiresOnEitherSpelling`, `TestCompatibilityAxisDeclaresItselfAndItsJourneys`, `TestCorpusDeclarationsAreValid`, `TestCorpusJourneysDeclareReviewMode`, `TestCorpusRejectsRetiredOrdinaryPathReviewJourneys`, `TestCurrentTerminalJourneysRequireAcknowledgementBeforeBurn`, `TestDeadExecuteTransitionsSeesWhatTheClassifierCannot`, `TestDeclaredDeadEndOnlyAppliesWhenNothingIsNamed`, `TestEnvelopeContinuationMakesABlockInBand`, `TestEveryRegisteredAxisPassesCorpusValidation`, `TestFinalAtomicMigrationJourneysRatifyIssue3417`, `TestHelpProbeRejectsALegacySurface`, `TestHistoricalCompatibilityJourneysAreNarrowlyNamed`, `TestIndependentReviewAuthorityProofRemains`, `TestInvokeTTYReportsPromptStartFailure`, `TestIsBlockCoversZeroExitDenials`, `TestModelRunProxyIsLabelled`, `TestOptedInJourneyEnablesReviewModeFirst`, `TestOptedInJourneyFailsWhenTheSwitchDoesNotComeOn`, `TestPortableReviewAuthorityJourneysAreRegistered`, `TestPrintedCommandArguments`, `TestProbeCapabilityAcceptsAStateFailure`, `TestReadBackBlanksGitTrace`, `TestRetiredLifecycleImplementationsArePhysicallyRemoved`, `TestRetiredSDDJourneysAreAbsent`, `TestRetiredSDDReplacementsRemainActive`, `TestRetiredSDDSourceAbsent`, `TestReviewRecoveryGuardRailsPreserved`, `TestRunExitsNonzeroWhenAnyJourneyFailed`, `TestRunPrintedTransitionRefusesATransitionWithNothingToRun`, `TestRunTTYCleansUpAfterARealExchangeFailure`, `TestRunTTYInactivityBudgetStillKillsASilentExchange`, `TestRunTTYOverallCapKillsAForeverChatteringExchange`, `TestSandboxEnvKeepsTempFilesInsideTheSandbox`, `TestSandboxEnvKeepsWindowsHomeInsideTheSandbox`, `TestSelectAxesDefaultsToNone`, `TestSortJourneysKeepsTheCoreAndTheAxesApart`, `TestTransitionCorpusPreservesStandaloneReviewModeChange`, `TestUncapturedStderrMakesTheDimensionNull`, `TestUndeclaredStepsCarryNoDeadEndOutcome`, `TestUnsupportedCommandsAreNeitherBlockNorRecovery`, `TestUntouchedJourneyNeverTouchesTheSwitch`, `TestValidateAxesRejectsAnAxisThatDeclaresNothing`, `TestValidateCorpusFailsLoudly`.
