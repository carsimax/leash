# Rewrite units for the large packages

`internal/cli` (28,289 non-test lines), `internal/reviewtransaction` (28,807) and `internal/tui` with
`internal/tui/screens` (5,608) are rewritten one unit at a time. A unit is a set of files of one package; the
rest of the package keeps compiling against the unexported identifiers the unit defines, so each unit's
specification lists that seam by name and signature. Units are listed in the order they are done. File names omit
`.go`; `review_x` in `internal/cli` means `review_x.go`.

All tests in these packages are package-internal, so unexported identifiers the tests use are part of each
unit's contract.

## internal/tui and internal/tui/screens

| Unit | Files | Lines |
|---|---|---|
| S2 | screens: upgrade, upgrade_sync, sync_screen, update_prompt, uninstall, review, review_mode, review_store_reset | 1,477 |
| S1 | screens: welcome, detection, dependency_tree, installing, complete, common, claude_model_picker, backups | 1,431 |
| U1 | tui: model, progress, router | 2,700 |

## internal/cli

| Unit | Files | Lines | Risk |
|---|---|---|---|
| C4 | restore, restore_roots, help_request, uninstall, guard, guard_floor, guard_signal, session_hook, session_features, statusline | 1,287 | goroutine in guard_signal |
| C3 | compatibility_skills, compatibility_transaction_nonwindows, compatibility_writer_unix, doctor, doctor_status, doctor_tool_probe, doctor_tool_probe_unix, codegraph | 1,537 | atomic writer |
| C2 | sync, orchestrator_mode, install_state_lock, scope, validate, retired_cleanup | 2,397 | install-state lock |
| C1 | run, dryrun, channel, install | 2,417 | filesystem writes and backups |
| R9 | review_capabilities, review_run, review_stop_hook, review_stop_hook_verifier | 1,544 | capabilities schemas; parallel goroutines |
| R8 | review, review_abandon, review_reclaim, review_reopen_results, review_inspect_authority, review_inspect_candidate, review_store_reset, review_repair, review_schema, review_asset_provenance | 1,918 | managed-asset digest check |
| R2 | review_status_contract, review_status_nonblocking, review_status_timing, review_start_contract, review_start_lineage, review_facade_new_lineage, review_start_preflight | 2,461 | status and start schemas |
| R6 | review_provider_roles, review_provider_role_capture, review_provider, review_provider_runtime, review_provider_correction, review_rejected_result, review_artifact | 2,289 | 32 pinned SHA-256 literals |
| R5 | review_mode, review_consent_contract, review_session_permission, review_narration, review_kill_switch, review_start_target_evidence, review_self_recovery_reason, review_audit_actor | 2,473 | consent schemas; security gates |
| R7 | review_lens_context, review_correction_context, review_correction_plan_capture, review_capture_unachievable, review_incident, review_last_event_closure | 1,949 | closure schema |
| R4 | review_operation_contract, review_printed_command, review_transport_admission, review_transport_capability, review_defect_report | 2,362 | operation and failure schemas; report scrubbing |
| R3 | review_next_transition, review_intended_untracked, review_escalation, review_assess, review_request_context | 2,272 | transition schemas; widest seam |
| R1 | review_facade, review_facade_input_unix | 3,383 | payload hash; goroutine; split in two halves |

## internal/reviewtransaction

| Unit | Files | Lines | Risk |
|---|---|---|---|
| T5 | targeted_validation_request, corrected_inspection, correction_plan_request (verification_contract and verification_convergence were unreachable and were deleted) | 652 | request schemas |
| T11 | target_status, target_status_projection | 1,316 | projection compatibility |
| T14 | rar_path_safety, rar_path_safety_unix, rar_path_safety_fuse_other, rar_authority_repository, rar_unsupported_filesystem, rdd_mode | 1,821 | security: path safety, private files |
| T9 | authority_disposition_execute, authority_disposition_plan, authority_repair, compact_reclaim, compact_reconcile | 2,442 | domain-separated digests; historical selectors |
| T10 | compact_abandon, compact_inspect, status, lineage_occupancy, status_phase_timings, review_session_permission | 1,901 | abandon authorization v1 and v2 |
| T7 | artifact_admission, artifact_subject, compact_reviewer_capture, advisory_disposition | 2,341 | domain-prefixed SHA-256 |
| T4 | risk, risk_dangerous_sink, correction_scope, candidate_relation, candidate_identity | 2,192 | security gating |
| T12 | repository_locator, repository_bootstrap, repository_context_open_other, store, process_liveness_unix, publish_immutable_darwin | 1,492 | repository-context v1 and v2 |
| T13 | store_lock, store_lock_unix, store_reset, secure_open, secure_open_unix, secure_open_directory_darwin, secure_open_leaf_darwin | 1,594 | locks; secure open |
| T8 | compact_result_reopen, compact_recovered_evidence, compact_target_relation, compact_unachievable_lens, compact_terminal_consumption, compact_burn, candidate_decline, acknowledged_predecessor, frozen_candidate_context | 2,209 | admitted-result v2; digests |
| T6 | transaction, receipt, gate, prepr, ledger, incident, receipt_ref, reviewer_envelope, reviewer_context_level, reviewer_context_markers, native_request, publication_range | 1,947 | transaction, receipt, gate and ledger v1 |
| T3 | snapshot, snapshot_temp_base_unix, git_identity_memo, git_process_unix, bench_fixture | 2,401 | git subprocesses and timeouts |
| T1 | compact, compact_gate, compact_recovery_binding, compact_recovery_commit_walk | 2,421 | review-state v2; payload digest |
| T2 | compact_store, compact_revision_conflict, compact_shared_lock, compact_batch_reconcile_journal | 2,506 | state-record v2; widest seam |

Compatibility with data already on disk is checked by `compact_issue2995_classification_test.go` (released
v2.2.0 fixtures), `compact_historical_compat_test.go`, `legacy_store_test.go`, `legacy_readonly_guard_test.go`,
`shadow_readonly_guard_test.go`, `legacy_history_opaque_test.go`, `projection_compatibility_test.go` and
`repository_context_test.go`. Those tests and their fixtures stay untouched through the rewrite.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/reviewtransaction/compact_historical_compat_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_issue2995_classification_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_history_opaque_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/legacy_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/projection_compatibility_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/repository_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/shadow_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
