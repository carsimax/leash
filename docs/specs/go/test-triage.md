# Triage of the inherited test files

The production Go code on this branch was rewritten clean-room from the behavior specs, and each unit has its own
`*_contract_test.go`. This plan sorts the test files the branch never changed. The covered ones are deleted. The
ones that check something no contract test pins are rewritten clean-room: compatibility with data already on disk,
reported regressions, end-to-end behavior and source scans. The per-file data (path, lines, package, category, reason) is in
`/private/tmp/claude-501/s/395677239974/test-triage.tsv`. That is a scratch location: copy it into the repository
if it should last.

**Snapshot.** Branch `feat/own-license-rewrite` at `cc4242181`. A file counts as inherited when it matches
`git ls-files '*_test.go'` (testdata excluded) and does not appear in `git diff --name-only $(git merge-base main
HEAD) HEAD`. That gives 664 files and 146,859 lines. The branch keeps moving: `6d6db7e4d` and `cc4242181` landed
while this plan was being written, and the B0 cleanup took six bench test files out of the inherited set. Recompute
before acting.

**Provenance.** "Unchanged on this branch" does not mean "upstream". 94 of these files (11,981 lines), including
`eval/orchestration`, `evals/` and most leash-only tests (`nonbrew`, `retired_*`, `lsh_manual`, `guard/*`), have
only the owner as author on `main` (`git log --format=%an main -- <file>`, without `--follow`). Their TSV reason
starts with `[owner-written, license-clean]`. They need no clean-room rewrite: keep them as they are, or delete the
covered ones only to drop duplicates.

## Totals

| Category | Files | Lines | Upstream-authored files / lines | Action |
|---|---:|---:|---:|---|
| covered | 406 | 77,732 | 340 / 69,638 | delete |
| e2e | 105 | 40,507 | 105 / 40,507 | rewrite clean-room |
| compat | 31 | 7,744 | 28 / 7,308 | rewrite clean-room |
| source-scan | 44 | 8,114 | 43 / 8,058 | rewrite clean-room |
| regression | 11 | 2,278 | 10 / 2,130 | rewrite clean-room |
| unsure | 67 | 10,484 | 44 / 7,237 | decide (see below) |
| **total** | **664** | **146,859** | | |

Keep and rewrite: 186 upstream files, 58,003 lines. The e2e bucket is large because the cli and reviewtransaction
specs leave the review lifecycle unpinned on purpose. Their "Not pinned by a test" sections say that the existing
lifecycle, status, start, recovery, store and disposition tests cover it. A clean-room rewrite can merge those
scenarios and should come out well under 40k lines.

### Per package (files/lines)

| Package | covered | e2e | compat | regression | source-scan | unsure |
|---|---|---|---|---|---|---|
| internal/cli | 154/26,856 | 79/27,022 | 15/2,676 | 6/869 | 14/4,672 | 14/1,658 |
| internal/reviewtransaction | 79/16,070 | 19/8,153 | 11/2,433 | | 5/688 | 8/1,985 |
| internal/tui (+screens, styles) | 21/6,410 | | | 1/158 | 1/23 | |
| internal/app | 6/1,096 | 3/2,060 | | 2/203 | 2/330 | 6/982 |
| internal/components/* (13 packages) | 62/14,601 | | 2/343 | | 7/751 | 5/674 |
| internal/backup, state | 7/1,458 | | 3/2,292 | 1/836 | | |
| internal/assets, catalog, agents/* | 12/1,363 | | | 1/212 | 13/1,235 | |
| other internal (24 small packages) | 63/9,852 | | | | 2/415 | 1/24 |
| e2e/organicruntime | | 4/3,272 | | | | |
| bench | 2/26 | | | | | 13/2,008 |
| evals, eval/orchestration (owner) | | | | | | 20/3,153 |

How `covered` was judged: by the unit's contract test function names (`TestContract*`) and the spec's section and
"Not pinned" headings, not by file name. Any file a spec names as the cover of an unpinned path was kept or marked
`unsure`.

## Keep and rewrite: 22 units

These are the upstream files only, grouped by theme. Each unit is about 2,000 to 3,000 lines. File names omit
`_test.go`. Paths without a package prefix are in `internal/cli` (K1 to K19) or `internal/reviewtransaction`
(K20 to K22).

| Unit | Lines | Files |
|---|---:|---|
| K1 regression | 2,130 | agents/claude/adapter (lsh#5006), app/state_lock (#1809), app/upgrade_args (#535), backup/restore (#2451, #2021), child_cwd (#2148), doctor_engram_timeout (#3068), install_state_lock (#3926), review_abandon_disabled (#2528, #3124), review_subject_boundary_regression, tui/installer_failure_reproduction |
| K2 scan, cli | 2,937 | refusal_resolution_ratchet, review_integration_contract_guard, review_next_transition_docs, review_transition_schema_drift, review_collect_transition_token |
| K3 scan, cli + small | 2,123 | guard_population, retired_workflow_text, retired_workflow_sync_ratchet, review_named_continuation, review_stop_invariant, review_offer_absence_guard, review_pre_pr_composition_deletion, review_candidate_decline_downgrade, review_due_single_truth; assets/{bundled_skills, rdd_defect_workflow_skill, retired_workflow_ratchet, skill_registry_contract, store_branching_absence}, engram/protocol_cadence, reviewassets/contract_v2, reviewtransaction/candidate_readonly_guard, tui/screens/retired_workflow_text |
| K4 scan, other | 2,998 | gofmtcheck/main, agents/adapter_forbidden_construction_guard, reviewerprovider/adapter_minimality_guard, app/{docs_inventory, documented_provenance}, catalog/agents_docs, assets/{judgment_day_standalone, runtime_identity, shared_skill_files, skill_text_parity, skills_frontmatter}, components/delivery_guarantee_installed, engram/{delivery_guarantee, protocol, startup_resolution}, reviewassets/lens_selection_contract, reviewtransaction/{compact_receipt_gate_removal_guard, gate_write_guard, legacy_readonly_guard, shadow_readonly_guard} |
| K5 compat, other | 2,546 | backup/manifest, backup/snapshot_dir_fsync, components/golden (with its testdata), state/state |
| K6 compat, cli | 2,381 | review_capabilities, review_capabilities_start_inputs, review_provider_artifact_contract, review_published_schema_conformance, review_status_contract, review_status_selectorless_untracked_schema, review_status_version_boundaries, review_consent_envelope_bytes, review_consent_runtime_identity, review_frozen_manifest_binding, review_newer_authority, review_repair_issue2995, review_validator_digest_continuity, install_claude_command_namespace |
| K7 compat, reviewtransaction | 2,381 | compact_issue2995_classification, compact_historical_compat, legacy_history_opaque, projection_compatibility, repository_context, compact_forward_authority, compact_reclaim_classified_audit, compact_floor_two_budget, compact_causality, frozen_candidate_context |
| K8 e2e, organic runtime | 2,994 | e2e/organicruntime/{organic_runtime, claude_fork_comparison, organic_runtime_real_agent_detection} |
| K9 e2e, binary | 2,338 | e2e/organicruntime/claude_subagent_tools, app/app, app/tty_boundary, app/review_validate_nondeciding |
| K10 install, doctor, git edges | 2,655 | run_integration, install_sync_convergence, doctor_tool_execution, doctor_tool_probe_unix, review_repository_context, review_cross_repository_lifecycle_root, review_unborn, review_bare_repository, review_repository_bootstrap |
| K11 START (a) | 2,992 | review_start_contract, review_consent_relay, review_start_evidence, review_start_context, review_start_empty_candidate, review_start_direct_route_refusal |
| K12 START (b) | 1,879 | review_atomic_start_integration, review_start_transition, review_start_target_evidence, review_untracked_scope, review_start_status_continuation, review_start_oversized_candidate, review_start_nested_worktree, review_start_excluded_untracked_reentry |
| K13 STATUS (a) | 2,979 | review_selector_transition, review_next_transition, review_next_transition_empty_candidate, review_next_transition_terminal |
| K14 STATUS (b), assess | 2,979 | review_intended_untracked, review_assess, review_frozen_status, review_negotiated_stderr_silence, review_restricted_process_temp, review_status_start_convergence, review_status_lineage, review_status_baseref_untracked, review_next_transition_scope_recovery, review_acknowledged_restart |
| K15 capture lifecycle (a) | 2,984 | review_last_event_closure, review_artifact, review_unachievable_lens_slot, review_incident_recapture, review_low_risk_lifecycle |
| K16 capture lifecycle (b), budgets | 2,995 | review_lens_context, review_runtime_budget, review_provider_role_materialize, review_budget_before_consent, review_slot_conflict_classification, review_binding_mismatch_recapture, review_partial_capture_deadend, review_capture_result_lifecycle, review_reopen_admitted |
| K17 correction, recovery | 2,484 | review_correction_{untracked_binding, plan_request, request_unavailable, context_convergence}, review_recover_{selector_replay, self_derivation, convergence, intended_untracked, predecessor_base}, review_recovery_{target_kind, collect_binding}, review_invalidate |
| K18 committed range | 2,124 | review_committed_correction, review_boundary_advancement, review_committed_range_base, review_committed_correction_pinned_base, review_committed_base_diff_correction, review_committed_correction_explicit_bound, review_escalated_committed_scope, review_committed_base_diff_acknowledgement |
| K19 maintenance verbs, assets | 2,951 | review_asset_provenance, review_repair, review_repair_transition, review_rejected_disposition, review_inspect_candidate, review_abandon, review_abandon_message, review_reclaim |
| K20 store and status (a) | 2,929 | target_status, compact_abandon, compact_store, status |
| K21 store (b), recovery | 3,094 | compact_inspect, compact_active_authority, compact_escalation_accounting, compact_result_reopen, compact_abandon_cascade_probe, targeted_validation_request, compact_scope_recovery, compact_scoped_walks, selectorless_committed_correction_binding, correction_plan_request, compact_forged_authorization |
| K22 disposition | 2,130 | authority_disposition_{plan, resume, execute, closure_execute} |

Owner-written files in the keep categories (`claude_rules_sync`, `engram_offpath`, `claude_global_legacy`,
`legacy_store`, `review_ledger_continuations`) stay as they are and belong to no unit.

## Unsure: decide before deleting

- **Package scaffolding that the contract tests run under** (keep; rewrite as one small unit of about 1,200 lines, plus the helpers moved out of covered files, risk 2):
  `internal/cli/protocol_probe` (TestMain: temporary HOME, `testenv.Isolate`, the #4434 CLI stand-in),
  `persona/main`, `uninstall/main`, `app/main` (owner-written), `testenv/isolate`, and the helper-only files
  `run`, `run_install`, `testhome` (owner), `doctor_tool_probe`, `review_test_helpers`, `review_captured_lens_helper`,
  `review_lock_contention`, `review_context_entrypoints`, `review_legacy_start_test_helper` (459 lines of historical
  seeding), `reviewtransaction/{canonical_temp_dir, transaction, rar_path_safety_export_unix}`,
  `uninstall/helpers` (owner). **Resolved by K25** (`tests-k25.md`) for the three `reviewtransaction` files: rewritten
  as `fixture_identity_helpers_test.go` and `rar_private_seam_export_test.go`.
- **The only check of a path the spec leaves unpinned** (probably keep): `run_engram_download` (C1),
  `review_version_consistency` (R4), `review_status_timing` (R1a), `review_git_trust` (R4, git ownership row),
  `agentguidance/orchestrator_module_{install,transaction}`, `reviewtransaction/{store_reset, snapshot_empty_tree_guard,
  risk_process_boundary}` (T13, T3, T4), and `reviewtransaction/review_mode_*_cli_unix` (R5) (**resolved by K25**,
  `tests-k25.md`: rewritten as `store_reset_{fixtures,behavior}_test.go`, `snapshot_blank_tree_refusal_test.go`,
  `risk_spawn_signal_test.go` and `review_mode_private_directory_cli_test.go`). `app/{update, upgrade,
  parity, install_modifier_preflight, install_prepared_dispatch}`: the app spec says post-detection dispatch is
  checked only by the internal tests.
- **bench** (13 files, 2,008 lines): `bench-partition.md` keeps them as behavior pins until bench units B1 to B8
  replace them.
- **evals/ and eval/orchestration** (owner-written): `evals/` is out of scope. `bench-partition.md` recommends
  deleting `eval/orchestration`, including its task fixtures.

## Deletion candidates by package

Files and lines in category `covered`. Owner-written files are listed separately; deleting them is optional.

| Package | Files | Lines | Of which owner |
|---|---:|---:|---|
| internal/cli | 154 | 26,856 | 25 / 3,745 |
| internal/reviewtransaction | 79 | 16,070 | 2 / 277 |
| internal/tui, tui/screens, tui/styles | 21 | 6,410 | 2 / 121 |
| internal/components/engram | 14 | 3,502 | 3 / 216 |
| internal/components/filemerge | 8 | 2,453 | |
| internal/update, update/upgrade | 13 | 2,701 | 3 / 158 |
| internal/components/communitytool | 5 | 1,771 | 1 / 112 |
| internal/guard | 8 | 1,491 | 8 / 1,491 (all owner) |
| internal/components/{uninstall, reviewassets, persona, permissions} | 23 | 4,676 | 10 / 1,026 |
| internal/backup, app, system | 19 | 3,355 | 1 / 94 |
| other components (agenthooks, skills, mutationjournal, agentguidance, retired) | 12 | 2,199 | 2 / 161 |
| 24 small packages (agents, planner, verify, pipeline, filecoord, skillregistry, ...) and bench | 50 | 6,248 | 9 / 693 |

## Risks

1. **TestMain lives in files marked covered.** Deleting the file deletes the sandbox the package's contract tests run
   under, and the compiler does not notice. Move these first: `reviewtransaction/snapshot` (temporary HOME and
   USERPROFILE), `communitytool/tool` (Isolate, npm/pnpm stubs, codegraph helper process), `update/check` (unsets
   `LSH_CHANNEL`, stubs `gh`, fake `GITHUB_TOKEN`), `engram/download` (fake-go re-exec), `update/upgrade/strategy`.
   Without them the contract tests can read the developer's real `~/.claude`, `~/.lsh` or GitHub credentials.
2. **Shared helpers defined in covered files.** Compiling with every covered file stubbed out (`go test -overlay`)
   fails in 6 packages. Before the deletions, move the helpers into new clean-room helper files:
   - cli, most used: `review_test` (`initReviewCLIRepo`, `runReviewCLIGit`, `reviewCLIAuthorityRoot`,
     `writeReviewCLIJSON`, ...; 89 users, including the `cli_r3` and `cli_r7` contract tests), `review_mode_test`
     (`reviewEnabledHome`, `reviewModeHome`, `stubReviewConsole`; 86 users), `review_operation_contract_test`
     (`decodeStrictReviewJSON`; 62 users), `review_failure_contract_test` (`decodeReviewIntegrationFailure`; 14 users).
   - cli, fewer users: `review_new_lineage_kill_switch` (`snapshotAuthorityTree`), `review_stop_hook`,
     `review_capture_refusal_envelope`, `review_disabled_{delivery,reach}`, `review_inspect_authority`,
     `review_opaque_typed_cause`, `doctor`, `sync_scope` (`snapshotTree`, used by the branch-changed
     `claude_module_lifecycle_test.go`).
   - reviewtransaction: `snapshot_test` (`initSnapshotRepo`, `requireSnapshotGit`, `gitSnapshot`,
     `writeSnapshotFile`; 37 users, 8 of them contract tests), `compact_fixture_test` (12 fixtures, 20 users),
     `compact_reviewer_capture`, `compact_atomic_start`, `compact_burn`, `compact_unachievable_lens`,
     `compact_recovered_evidence`, `acknowledged_predecessor`, `artifact_admission`, `repository_identity_lease`,
     `compact_damaged_store_exit`.
   - other packages: `managedownership/ledger_test` (`ledger_contract_test` needs `abcHash`, `emptyLedger`,
     `writeLedger`), `uninstall/service_test` (`stubSnapshotter`), `engram/inject_test` (`claudeAdapter`), and
     `tui/model_test` (`installingModel`).

   The full donor list is in `/private/tmp/claude-501/s/395677239974/scratchpad/donors.txt` (scratch, not durable). To recheck it, run `go test -overlay … -gcflags=-e -run '^$'
   ./...` with the covered files replaced by bare `package` clauses.
3. **A test that is the only check of a path.** The specs' "Not pinned by a test" sections name existing tests as
   the cover. Every file they name is in a keep category or in `unsure`; none is marked covered. The specs also
   name test files in their "Tests and file placement" sections, so update those references when a file is
   deleted or renamed.
4. **Judgement calls marked covered** that keep some compatibility or regression content, to recheck at deletion:
   `review_failure_contract` ("legacy errors stay compatible"), `review_wrong_exits` (v1 acknowledgement),
   `review_validation_inconclusive` (legacy absent inspection), `doctor_test` (#709, #2078 sections),
   `compact_abandon_authorization` (abandon authorization v1 and v2), `retired/lsh_prefix` (pinned by the
   `retired` contract test). **Resolved by K23** (`tests-k23.md`): all seven files, `review_operation_contract`
   included, are deleted; their KEEP tests are rewritten in `review_failure_envelope_test.go`,
   `review_status_lock_timeout_test.go`, `review_status_lineage_guard_test.go`,
   `review_targeted_validator_admission_test.go`, `doctor_boundary_test.go` and `store_abandon_binding_test.go`.
5. **Root suite and bench.** `refusal_resolution_ratchet` (K2) parses `bench/classify.go`. Rewrite K2 and the bench
   units in coordinated changes.
6. **Golden data.** `components/golden_test` and the compat tests in reviewtransaction read testdata and released
   fixtures (`testdata/issue2995`, v2.2.0 records). Rewrite the tests and leave the fixture bytes untouched.

## Order

1. **Scaffolding first, suite green.** Write clean-room helper files and TestMains per package (`internal/cli`,
   `internal/reviewtransaction`, `communitytool`, `update`, `engram`, `managedownership`, `uninstall`, `tui`). Then
   remove the moved definitions from their donor files. Run `go vet ./...` and `scripts/test.sh -count=1`.
2. **Delete covered tests package by package**, smallest blast radius first: the 24 small packages, then
   components, update, tui, backup/app/system, reviewtransaction, and internal/cli last, in partition-unit order
   (C1 to C4, then R1 to R9). After each package run `go vet`, `go test ./<pkg>`, the full suite and
   `scripts/deadcode-ratchet.sh`, then commit (`test(<pkg>): drop inherited tests the contract tests cover`).
   Update the spec references to the deleted files in the same commit.
3. **Decide the `unsure` rows** with the owner: scaffolding is rewritten in step 1, spec-named only-checks join the
   nearest K unit, bench waits for B1 to B8, and eval/orchestration goes with its module decision.
4. **Rewrite the kept files clean-room, one K unit per change.** Write each unit from the behavior its tests pin,
   with new file names, then delete the inherited originals in the same commit. Suggested order: K1, K5 to K7
   (small, data-anchored), K2 to K4 (infrastructure the suite depends on), K20 to K22 (store fixtures that the cli
   units reuse), K10 to K19, then K8 and K9 (slow, need a built binary or a real runtime).

## Progress

- **Step 1 done** (K0): shared helpers and TestMains live in new files; the donor definitions are gone.
- **Step 2 done**: every `covered` file is deleted. The last seven (the judgement calls in item 4 above and
  `cli/review_operation_contract_test.go`, kept as a donor of `assertNoPrivateReviewOperationFields`) were
  resolved by K23: deleted, with their KEEP tests rewritten in six new files (`tests-k23.md`); the helper now
  lives in `review_failure_envelope_test.go`.
- **Spec references** to deleted test files (provenance lines such as "pinned by `x_test.go`") are not yet
  rewritten. One sweep after step 4 replaces them with the contract test that now pins the behavior.
- **bench triaged** (`bench-tests-t1.md`, at `8b5bef6b8`): with B1 to B8 done, the 15 inherited bench test files
  hold 103 test functions (3,130 lines). The B1 to B8 contract tests already cover 67 of them. 3 only scan source
  text and are dropped. 33 are rewritten: 32 behaviors plus the pty helper process. The rewrites go into 9 new files:
  recorded `observations.json` classification, classifier rule gaps, metrics accounting, blank `--only`, the TTY
  goroutine and timeout pins, probe cache separation, corpus integrity (the ID-collision source map with its 30
  production file names), the manifest test, and the driven `LSH_BENCH_BINARY` pin. The manifest test keeps the name
  `TestRegisteredJourneysMatchTheManifest` and the flag `-update-journey-manifest`, because the skill cites both. All
  15 files are deleted in the same change. No contract test uses an inherited helper.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `cli/review_operation_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
