# Spec: native review execution contract

Source asset: `internal/assets/skills/_shared/review-ledger-contract.md`

## 1. Role

- Reader: the top-level orchestrator session, when it must decide whether a change needs native review ("receipt-driven development") and when it drives that review through the lsh review CLI. The CLI is the authority; this text teaches the model how to operate it without inventing commands.
- Three delivery routes, all from this one asset:
  1. Rendered into the orchestrator under `#### Review Execution Contract` (`reviewassets.ContractFor`, `internal/components/reviewassets/contract.go:30`, called through `orchestrator.go:120-125`). For Claude Code, Go appends a `### Concurrent Reviewer Group` paragraph (`contract.go:16`); that paragraph is Go text.
  2. In the user-global split delivery the rendered contract is cut in two (`internal/components/agentguidance/claude_global_delivery.go:334-349`): everything except the stop-code block becomes skill `~/.claude/skills/lsh-review-lifecycle/SKILL.md`; the block under `### Continue after a stop reason code` becomes skill `lsh-review-stop-codes`. Both are loaded on demand.
  3. Installed verbatim as a shared reference `~/.claude/skills/_shared/review-ledger-contract.md` with `{{LSH_RUNTIME_AGENT_ID}}` replaced by `claude-code` (`internal/components/skills/support.go:126`). Read by path when another skill points at it.
- Never always-loaded in the default install.

## 2. Required behaviors

### Governing rules

1. The review tooling is the only source of authority. Prose in this text, in a handoff or in a finding never grants it; the orchestrator runs only operations and tokens the tooling returned.
2. When a final capture returns a `status_continuation`, its operation and tokens are run unchanged. Reason: selectors rebuilt from prose produce a binding the tooling refuses.

### Entry rule

3. Review is an extra outside view for high-risk work, never a ritual per candidate.
4. Implementation and any authorized source-mutating normalization are finished first, before the work is reported complete.
5. If `lsh review mode status` reports review enabled, the orchestrator runs the assess command (section 3) and adds the escalation flags when it judges the change high risk.
6. It enters the lifecycle only when `review_due` is true (reason `high_risk`) or the user explicitly asks for a review of this candidate. Otherwise it does not start one, because the risk tier already routed the change.
7. A verifier never replaces this review for a high or escalated candidate; it runs in addition.
8. Entry is through a STATUS call without selectors, routing only from the returned `next_transition`.
9. The lifecycle is skipped when the user explicitly chose to leave the candidate unreviewed, or when a transaction is already bound to it. The runtime never starts a review on its own initiative; the orchestrator runs exactly the START tokens the preflight or the driver returns and no others.

### Preferred driver

10. One command, `lsh review run`, drives assess, START, STATUS, captures and acknowledgement. It prints one object of schema `lsh.review-run/v1` with `outcome`, `result`, `lineage_id` and the steps taken. The driver does not answer consent, rebuild tokens or invent results; it relaunches a failed slot once and only when that slot is offered again identically.
11. Handling per `outcome`:
    - `closed`: `result` is an `lsh.review-acknowledged/v1` object; report from it.
    - `not-due`: `reason_code` equals the `review_due_reason`; nothing to review.
    - `consent-required`: the result is a `lsh.review-integration.consent/v3` envelope. Relay it losslessly, run the invocation the human chose, then resume with the `--lineage` form, adding the same `--base-ref <ref> --committed-only` when the review covers a committed range. The driver refuses `--consent`, so it is never passed.
    - `stopped`: look the `reason_code` up in the stop-code table.
    - `input-required`, `selection-required`, `handoff`, `repeated-capture`, `transition-limit`, `binding-drift`, `blocked`: continue by hand with the atomic lifecycle.
12. For every outcome except `closed` and `not-due` the manual steps stay authoritative: route from the returned result and its exact lineage. Any blocking prompt is relayed through the lossless blocking-prompt procedure.
13. `--lineage` resumes the existing transaction; it never starts a second review.

### Lens selection

14. The orchestrator picks every lens pertinent to what it touched and how, and only those: up to four, chosen by consequence, with one `--lenses-reason` stating what was touched and how.
15. Lens meanings: `risk` when a mistake could expose, lose or irreversibly change something (data, credentials, permissions, guards, consumed contracts); `resilience` when behavior under failure changes (errors, retries, timeouts, partial writes, load, concurrency); `readability` when what others read or depend on changes (public APIs, output and messages, docs, structure); `reliability` when logic or observable behavior that tests should pin changes.
16. Requirement compliance is the verifier's job before review, so a lens is not a second spec check.

### Atomic lifecycle (manual route)

17. STATUS without selectors, from the current worktree only; authority belonging to another lineage or worktree is never an input. The two lens flags are omitted when `lsh review capabilities` does not list `start_lens_selection`.
18. Freeze: run the START operation unchanged and keep the lineage, revision and target it reports. An exact replay may answer `replayed`.
19. Stay bound: run `next_transition.execute(review.status)` as returned, with the repository as working directory.
20. After a successful `review recover` into `reviewing` under the derived successor name, run the same selectorless v2 preflight from the same worktree, keeping target selectors and omitting START lens flags; it binds the successor in that slot; follow only its returned `next_transition`.
21. Route from `next_transition`; the root `action` field is informational. `execute` means run it exactly. `collect` means satisfy the named inputs and run STATUS again, only with the binding the tooling returned. `stop` means run nothing and use the stop-code table.
22. Never start a second lineage, reuse a burned one or recover implicitly; each of those forks authority.
23. Acknowledge: the final approved capture returns `review.acknowledge-approved`. Only that exact invocation burns authority and prints `lsh.review-acknowledged/v1`; the report is made from that output. A later STATUS never acknowledges; a wrong, stale or replayed acknowledgement creates nothing.
24. After a malformed or unavailable capture: one read-only STATUS, and relaunch only if the same slot is offered again.
25. A `forecast` is informational: its `step`, `kind`, `reason_code`, `description` and horizon are relayed losslessly, in order, in the user's language.

### Cross-repository lifecycle root

26. Only with the user's explicit authorization, in Claude Code. Repository B is the lifecycle root from first call to last; no fallback to repository A. The review consumes only B and leaves A untouched; approval waits for the acknowledgement in B. Each operation runs with its tokens exactly as returned (none added, removed or rebuilt). A command without `--cwd` runs with B as the process working directory. The same lineage text in A and B names two independent lineages.

### Capture and correction

27. Each `review.capture-result` runs once, exactly as returned. Its tokens carry `--agent` and no `--input`, which signals in-process capture; a relayed capture is the one that takes `--input`. The orchestrator composes no reviewer prompt, launches no lens subagent and adds no `--input`.
28. When a result must be relayed by hand, the form is `--input <path|->`, one per lens in lens order, as UTF-8 (without BOM when written from Windows PowerShell 5.1).
29. Each finding is checked against the code or a run before a fix is routed; a wrong finding is answered with that evidence.
30. A suggested addition is routed only when shown needed (spec item, failing probe, real caller); otherwise logged as declined with its reason.
31. Only severe findings caused by the candidate block. A finding that already existed becomes a follow-up; one whose cause is unknown escalates. Severe findings alone go to the refuter, in one read-only batch, only on a runtime that can run it; deterministic evidence needs no refuter.
32. Before a four-lens review the orchestrator gives the forecast: four reviewer runs plus at most one correction, within the frozen correction budget.
33. On `correction_required`, re-entry is only through `status_continuation`.
34. When a validator cannot reach the immutable tree: submit nothing, route it to neither the refuter nor another actor, report one blocked human decision. An independent verification never starts another reviewer.

### Consent and immutable inspection

35. The v3 consent envelope (it appears for medium and high review scope) is relayed losslessly: groups and order, selection mode, answer domain, commands, target IDs and invocations intact. The headline, the reason, `value` (presented as benefits), each `effect` (presented as consequences) and the note about the off path are translated to the user's language. The answer tokens `granted` and `declined` stay untranslated because the tooling matches them exactly.
36. A decline applies to this candidate only and is not the kill switch. Enabling review globally never grants consent for a candidate.
37. Reviewers see only the provider-bound immutable trees. They are not pointed at `/tmp`, scratch files, `LSH_FROZEN_CANDIDATE_CONTEXT`, `--binary` output or a changed checkout. `--binary` is never passed, and inspection never goes through the live worktree, the index, HEAD or an unbound revision.

### Authority-first terminal procedure

38. A six-row table (Step, Operation, Guarantee) restating the route for any review that ends in an acknowledgement or a stop, each step using only what the previous one returned: (01) selectorless STATUS, route from `next_transition`, nothing is created; (02) START unchanged, freeze lineage, revision and target; START derives one lineage per worktree and target so an exact replay resumes it, and when history leaves several matching lineages STATUS collects a lineage selection; (03) exact-lineage STATUS or satisfy `collect` inputs and rerun; only the frozen binding is consulted; (04) final capture exactly as returned; the capture that completes the set reduces and decides, and completion order carries no authority; (05) restart through STATUS from the capture's `status_continuation` and run the approved acknowledgement it offers; only that exact acknowledgement burns authority; (06) on a `stop` run nothing from the stop itself: find its code in the table, report it, follow only the continuation that row names; a stop carries no executable transition of its own and a Terminal row permits none.

### Stop-code table

39. A stop carries a `reason_code`. The orchestrator finds its row, follows that continuation, and reports the stop to the user when the row opens with the word Terminal. No row authorizes delivery. `<B>` stands for the target repository root.
40. Two shorthand continuations are defined under the table: `D` (disable review for this clone) and `S` (re-query the exact captured target-root STATUS command with lineage and target).
41. Rows (code or code group, then what the continuation must convey):
    - `captured_artifacts_unverifiable`, `captured_result_selection_unavailable`, `missing_authority_binding`: Terminal. A captured artifact failed local verification, an internal selection invariant failed, or a current target had no authority binding. Ask a maintainer to inspect the B authority and lineage (for a missing binding, file a bounded defect with the lineage), or `D`.
    - `correction_request_unavailable`: valid authority cannot build a correction request. If eligible, the stop's `continuation` names the manual release command: obtain its binding template and the maintainer's explicit authorization, and abandon only through that continuation (`lsh review abandon --cwd <B>`). Release neither corrects nor approves. Without a continuation, stop and report the defect with the lineage.
    - `corrupted_or_unverifiable_authority`, `manual_intervention_required`, `native_stop_required`: Terminal. Authority unreadable, unsupported, outside the negotiated lifecycle or stuck. Maintainer inspects the lineage, or `D`.
    - `empty_base_diff_bootstrap_required`: Terminal. The committed base has no reviewable paths. Use the separately authorized empty-root bootstrap for a new target, or `D`.
    - `lens_context_budget_exceeded`: Terminal. Immutable reviewer context cannot be truncated. Reduce the B candidate scope and start a new transaction, or `D`.
    - `correction_context_budget_exceeded`: the corrected candidate's evidence cannot fit the budget, and `lsh review invalidate` refuses once lens results are admitted. With a `continuation` (authority eligible), run its `lsh review abandon` release with maintainer authorization (`lsh review abandon` with no flags prints the binding template). Without one, report the stop. Then review the base as smaller candidates, or `D`. Re-querying with `S` cannot fix a budget.
    - `managed_assets_outdated`: run `lsh sync` exactly as the stop's `continuation` names it, then `S`.
    - `staged_workspace_overlay_recovery_unavailable`: Terminal. Pass `--lineage <id>` to recover an existing lineage, or drop `--workspace-overlay` and start fresh with a new review; otherwise `D`. `S` would replay the captured command that still carries `--workspace-overlay` (so this row must not route through "then S").
    - `corrected_candidate_unavailable`: change the correction candidate in B, then `S`. For a committed-only review, commit the correction or amend its commit, because worktree edits are ignored. The accepted correction forecast is one-shot: not captured again, and the pre-correction target is not reused.
    - `recovery_scope_unchanged`: change B so its target identity differs, then retry the exact returned `lsh review recover` invocation rather than `S`.
    - `unachievable_lens_slot`: a host reported a reviewer slot unachievable. If transient, run `lsh review capture-unachievable … --withdraw=true` with the same binding so B re-offers the slot; if not, reduce the B scope and start a new review, or `D`.
    - `target_already_acknowledged`: Terminal. This exact target was already acknowledged and its authority burned; no review action required; delivery follows ordinary repository policy; changed targets remain eligible. No automatic restart. Only for a deliberate new independent review, restart through the full START command (section 3), adding the committed-range flags for a committed range.
    - `acknowledged_predecessor_passive_delta`: Terminal. The range adds only passive content to an acknowledged candidate; nothing needs review; delivery follows ordinary policy; a non-passive change is offered again by `S`. Deliberate new review only through the same START command.
    - `acknowledged_boundary_reaches_head`: the reviewed boundary reached HEAD; nothing unreviewed remains. A new commit derives a fresh candidate, which `S` then offers.
    - `review_disabled`: review is switched off. Run `lsh review mode enable --scope global` (a clone-scope enable only clears a clone-local off), then `S`.

### Delivery

42. Review never authorizes delivery, repository B included. Historical commands such as `review validate`, and the delivery gates, are informational: enabled gates return `invalidated/unmanaged`, disabled ones `disabled/unmanaged`. After the acknowledgement burns authority the lifecycle stops; commit, push, pull request and release remain human decisions under ordinary repository policy.

## 3. Fixed elements

### Structure

| Element | Kind | Location |
|---|---|---|
| H1 `# Native Compact Review Orchestration` | substring in installed output; must be absent from the always-loaded rule | `internal/cli/orchestrator_install_test.go:128`; `internal/components/agentguidance/claude_global_delivery_test.go:260` |
| `### Continue after a stop reason code` | heading looked up by Go; block runs to the next heading of level 3 or higher | `claude_global_delivery.go:341-345`; `internal/cli/review_next_transition_docs_test.go:24` |
| stop table row shape: `` | `code`(, `code`)* | continuation | `` on one line, codes lower-case with underscores in backticks | regex `(?m)^\| ((?:`[a-z_]+`(?:, )?)+) \| (.+) \|$`, `review_next_transition_docs_test.go:27` |
| the set of codes equals the set of `reviewStopTransition("…")` call sites in `internal/cli/review_next_transition.go` | set equality | `review_next_transition_docs_test.go:90` |
| every continuation names `` `D` ``, `` `S` ``, a backticked `` `lsh <command> `` or a backticked `` `--flag `` | regex | `review_next_transition_docs_test.go:141-148` |
| `` `D` means `lsh review mode disable --scope clone --cwd <B>` `` and `` `S` means re-query the exact captured target-root STATUS command with lineage and target. `` inside the stop-code section | exact substrings | `review_next_transition_docs_test.go:126-127` |
| `review_disabled` row contains `` `lsh review mode enable --scope global` `` | substring | `review_next_transition_docs_test.go:147` |
| which rows open with `Terminal` must agree with the Go classification | parity | `internal/cli/review_stop_invariant_test.go:287` |
| `<!-- authority-first-terminal-procedure:start -->` / `:end -->` around the six-step table | markers extracted by test; rows compared with lineage and stop behavior | `review_next_transition_docs_test.go:353-356` |
| every `--agent` is followed by `{{LSH_RUNTIME_AGENT_ID}}`; the string `--agent {{LSH_RUNTIME_AGENT_ID}} --next-transition` occurs | regex and substring | `internal/assets/runtime_identity_test.go:81-96` |
| contains `--input`; does not contain `--result-artifact` | substring | `internal/assets/shared_skill_files_test.go:113` |
| the bullet for `consent-required` is one line starting ``- `consent-required` `` and contains `--committed-only` | regex + substring | `internal/assets/review_ledger_continuations_test.go:33` |
| row checks: budget row contains `smaller`; release row contains `Without a continuation` and `only through that continuation`; corrected-candidate row contains `committed-only`; recovery-scope row contains `lsh review recover`; staged-overlay row contains `start fresh` and does not contain ``then `S` `` | substring per row | `review_ledger_continuations_test.go:27-48` |
| contains `the user explicitly chose to leave the candidate unreviewed`; does not contain `leave it to the preflight` | substring | `review_ledger_continuations_test.go:34`, `:51` |
| no heading `#### Cost and Context Balance`-like collision: the injected body must not contain a heading named `Cost and Context Balance` | structural (`sectionBounds`) | `orchestrator.go:28-29` |
| lifecycle part (everything except the stop block, plus about 1.4 KB of Go text) at most 20,000 bytes; stop block at most 20,000 bytes | size | `claude_global_delivery.go:55`, `:425` |

### Command and schema literals (real CLI surface; keep exact)

`lsh review mode status`; `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`; `--escalate-item <1-6> --escalate-reason "<one line>"`; `review_due`, `high_risk`, `review_due_reason`; `lsh review run --cwd <repo> [--base-ref <ref> --committed-only] --lenses <r,...> --lenses-reason "<what you touched and how>"`; `lsh.review-run/v1`; fields `outcome`, `result`, `lineage_id`, `reason_code`; outcome values `closed`, `not-due`, `consent-required`, `stopped`, `input-required`, `selection-required`, `handoff`, `repeated-capture`, `transition-limit`, `binding-drift`, `blocked`; `lsh.review-acknowledged/v1`; `lsh.review-integration.consent/v3`; `lsh review run --cwd <repo> --lineage <lineage_id>`; `--consent`; lens names `risk`, `resilience`, `readability`, `reliability`; `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --next-transition --lenses <r,...> --lenses-reason "…"`; `lsh review capabilities`, `start_lens_selection`; `next_transition`, `execute`, `collect`, `stop`, `action`, `replayed`, `reviewing`; `review recover`; `review.status`, `review.capture-result`, `review.acknowledge-approved`; `status_continuation`; `correction_required`; `forecast` fields `step`, `kind`, `reason_code`, `description`; `--input <path|->`; consent fields `value`, `effect`; answer tokens `granted`, `declined`; `LSH_FROZEN_CANDIDATE_CONTEXT`; `--binary`; `--workspace-overlay`; `lsh review abandon --cwd <B>`; `lsh review invalidate`; `lsh sync`; `lsh review capture-unachievable … --withdraw=true`; `lsh review start --cwd <B> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --target <target_identity> --projection <projection.projection> --consent relay`; `--base-ref <projection.base_tree> --committed-only`; `lsh review mode enable --scope global`; `review validate`; `invalidated/unmanaged`, `disabled/unmanaged`; the fifteen stop codes listed in behavior 41.

Other tests that read this text through the rendered orchestrator or installed skills are in the extracted list below (`internal/components/reviewassets/lens_selection_contract_test.go`, `contract_v2_test.go`, `concurrent_group_test.go`, `reviewassets_test.go`; several `internal/cli/review_*_test.go`). `lens_selection_contract_test.go:63` forbids `Enter this lifecycle once per candidate`, `Do this once per candidate` and `never skip the preflight because the user did not ask for a review`.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (45 from its home packages, 23 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"Lossless Blocking Prompts"  <- internal/assets/assets_test.go:113 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_parity_test.go:30, internal/components/agentguidance/orchestrator_test.go:118 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:66
"{{LSH_RUNTIME_AGENT_ID}}"  <- internal/assets/assets_test.go:152, internal/assets/runtime_identity_test.go:75, internal/components/agentguidance/orchestrator_modules_test.go:234 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"`disabled/unmanaged`"  <- internal/assets/rdd_defect_workflow_skill_test.go:42 (TestRDDDefectWorkflowSkillContract)
"source-mutating normalization"  <- internal/assets/rdd_defect_workflow_skill_test.go:47 (TestRDDDefectWorkflowSkillContract)
"correction_context_budget_exceeded"  <- internal/assets/review_ledger_continuations_test.go:28 (TestReviewLedgerKeepsContinuationConditions)
"correction_request_unavailable"  <- internal/assets/review_ledger_continuations_test.go:30 (TestReviewLedgerKeepsContinuationConditions), internal/assets/review_ledger_continuations_test.go:31 (TestReviewLedgerKeepsContinuationConditions)
"Without a continuation"  <- internal/assets/review_ledger_continuations_test.go:30 (TestReviewLedgerKeepsContinuationConditions)
"only through that continuation"  <- internal/assets/review_ledger_continuations_test.go:31 (TestReviewLedgerKeepsContinuationConditions)
"corrected_candidate_unavailable"  <- internal/assets/review_ledger_continuations_test.go:33 (TestReviewLedgerKeepsContinuationConditions)
"recovery_scope_unchanged"  <- internal/assets/review_ledger_continuations_test.go:35 (TestReviewLedgerKeepsContinuationConditions)
"lsh review recover"  <- internal/assets/review_ledger_continuations_test.go:35 (TestReviewLedgerKeepsContinuationConditions)
"staged_workspace_overlay_recovery_unavailable"  <- internal/assets/review_ledger_continuations_test.go:37 (TestReviewLedgerKeepsContinuationConditions), internal/assets/review_ledger_continuations_test.go:49 (TestReviewLedgerKeepsContinuationConditions)
"--committed-only"  <- internal/assets/review_ledger_continuations_test.go:39 (TestReviewLedgerKeepsContinuationConditions)
"the user explicitly chose to leave the candidate unreviewed"  <- internal/assets/review_ledger_continuations_test.go:41 (TestReviewLedgerKeepsContinuationConditions)
" --next-transition"  <- internal/assets/runtime_identity_test.go:94 (TestSharedReviewLedgerContractBindsTheRuntimePlaceholder)
"# Native Compact Review Orchestration"  <- internal/components/agentguidance/claude_global_delivery_test.go:260 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText), internal/components/agentguidance/claude_global_delivery_test.go:381 (TestClaudeMonolithicDeliveryIsUnchangedWithoutGlobalOption)
"context budget"  <- internal/components/agentguidance/inject_test.go:483 (TestInjectedRoutingTokenGuardSelectiveExceptions)
"`--escalate-item <1-6> --escalate-reason \"<one line>\"`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:65 (TestT12OrchestratorRenderContracts)
"Native Compact Review Orchestration"  <- internal/components/agentguidance/orchestrator_test.go:139 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:14, internal/components/agentguidance/rdd_gating_test.go:23
"review assess"  <- internal/components/agentguidance/rdd_gating_test.go:29
"native review"  <- internal/components/agentguidance/rdd_gating_test.go:36
"lsh review assess --cwd <repo> --agent "  <- internal/components/agentguidance/rdd_gating_test.go:114 (TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes)
"Check each finding against the code or a run before routing a fix, and answer a wrong finding with that evidence."  <- internal/components/agentguidance/review_discipline_test.go:31 (TestReviewDisciplineReachesInstalledGuidance)
"Route a suggested addition only when you show it is needed (a spec item, a failing probe, or a real caller); otherwise log it declined with its reason."  <- internal/components/agentguidance/review_discipline_test.go:32 (TestReviewDisciplineReachesInstalledGuidance)
"--contract"  <- internal/components/agentguidance/routing_test.go:112
"lsh review mode"  <- internal/components/agentguidance/routing_test.go:590 (TestRenderRoutingMakesTheReviewKillSwitchDiscoverable), internal/components/agentguidance/verifier_review_due_external_test.go:25 (TestVerifierReviewDueContract)
"--escalate-item <1-6> --escalate-reason"  <- internal/components/agentguidance/routing_test.go:948 (TestRenderRoutingSizesTasksByUnderstandingRiskAndResumability), internal/components/reviewassets/lens_selection_contract_test.go:56 (TestReviewContractsEnterReviewOnlyWhenDue)
"`review.capture-result`"  <- internal/components/reviewassets/concurrent_group_test.go:32 (TestContractForAppendsTheConcurrentReviewerGroup)
"exactly as returned"  <- internal/components/reviewassets/concurrent_group_test.go:35 (TestContractForAppendsTheConcurrentReviewerGroup)
"After successful `review recover` into `reviewing` under the derived successor name, run the same selectorless v2 preflight from the same worktree: "  <- internal/components/reviewassets/contract_v2_test.go:13 (TestRenderedV2ContractsNamePostRecoveryPreflight)
"`lsh review status --contract lsh.review-integration/v2 --agent "  <- internal/components/reviewassets/contract_v2_test.go:14 (TestRenderedV2ContractsNamePostRecoveryPreflight)
" --next-transition`, retaining target selectors but omitting START lens flags. "  <- internal/components/reviewassets/contract_v2_test.go:14 (TestRenderedV2ContractsNamePostRecoveryPreflight)
"It binds the successor in that slot; follow only its returned `next_transition`."  <- internal/components/reviewassets/contract_v2_test.go:15 (TestRenderedV2ContractsNamePostRecoveryPreflight)
"## Lens selection"  <- internal/components/reviewassets/lens_selection_contract_test.go:19 (TestReviewContractsTellTheAgentToSelectItsLenses)
"Pick every lens pertinent to what you touched and how you touched it, and only those"  <- internal/components/reviewassets/lens_selection_contract_test.go:20 (TestReviewContractsTellTheAgentToSelectItsLenses)
"`risk` when a mistake could expose, lose, or irreversibly change something"  <- internal/components/reviewassets/lens_selection_contract_test.go:21 (TestReviewContractsTellTheAgentToSelectItsLenses)
"`resilience` when it changes behavior under failure"  <- internal/components/reviewassets/lens_selection_contract_test.go:22 (TestReviewContractsTellTheAgentToSelectItsLenses)
"`readability` when it changes what others read or depend on"  <- internal/components/reviewassets/lens_selection_contract_test.go:23 (TestReviewContractsTellTheAgentToSelectItsLenses)
"`reliability` when it changes logic or observable behavior"  <- internal/components/reviewassets/lens_selection_contract_test.go:24 (TestReviewContractsTellTheAgentToSelectItsLenses)
"Requirement compliance is verify's job before review"  <- internal/components/reviewassets/lens_selection_contract_test.go:25 (TestReviewContractsTellTheAgentToSelectItsLenses)
"--next-transition --lenses <r,...> --lenses-reason \"<what you touched and how>\""  <- internal/components/reviewassets/lens_selection_contract_test.go:27 (TestReviewContractsTellTheAgentToSelectItsLenses)
"`start_lens_selection`"  <- internal/components/reviewassets/lens_selection_contract_test.go:27 (TestReviewContractsTellTheAgentToSelectItsLenses)
"Review is an extra outside view for high-risk work, never a per-candidate ritual."  <- internal/components/reviewassets/lens_selection_contract_test.go:48 (TestReviewContractsEnterReviewOnlyWhenDue)
"or the user explicitly asks for a review of this candidate; otherwise do not start one, because the risk tier already routed it."  <- internal/components/reviewassets/lens_selection_contract_test.go:49 (TestReviewContractsEnterReviewOnlyWhenDue)
"A verifier never replaces this review for a high or escalated candidate: it runs in addition."  <- internal/components/reviewassets/lens_selection_contract_test.go:50 (TestReviewContractsEnterReviewOnlyWhenDue)
```

CLI, app and e2e packages:

```text
"Native Compact Review Orchestration"  <- internal/cli/orchestrator_install_test.go:128 (TestInstallAndSyncDeliverOrchestratorOnceForEveryRuntime)
"--agent {{LSH_RUNTIME_AGENT_ID}} "  <- internal/cli/review_acknowledged_restart_test.go:57 (TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus)
"`--base-ref <projection.base_tree> --committed-only`"  <- internal/cli/review_acknowledged_restart_test.go:71 (TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus)
"corrupted_or_unverifiable_authority"  <- internal/cli/review_atomic_start_e2e_test.go (TestAtomicStatusSelectorlessIgnoresCorruptAuthorityButExplicitLineageReportsIt), internal/cli/review_correction_request_unavailable_test.go:163 (TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest), internal/cli/review_correction_request_unavailable_test.go:164 (TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest), internal/cli/review_next_transition_rules_test.go:790 (TestReviewStatusValidateRejectsMalformedForecast), +2 more
"acknowledged_boundary_reaches_head"  <- internal/cli/review_boundary_advancement_test.go:303 (TestNextTransitionAcknowledgedBoundaryReachesHead), internal/cli/review_stop_invariant_test.go:85
"corrected_candidate_unavailable"  <- internal/cli/review_committed_correction_pinned_base_test.go:178 (committedCorrectionStatusAfterCommit), internal/cli/review_committed_correction_pinned_base_test.go:193 (committedCorrectionStatusAfterCommit), internal/cli/review_correction_plan_request_test.go:43 (TestNegotiatedCorrectionPlanningExposesProviderOwnedFindings), internal/cli/review_correction_untracked_binding_test.go:219 (TestNegotiatedStatusPreservesUntrackedBindingThroughCorrectionLineage), +2 more
"correction_request_unavailable"  <- internal/cli/review_correction_request_unavailable_test.go:80 (TestStatusReportsUnbuildableCorrectionRequestTruthfully), internal/cli/review_correction_request_unavailable_test.go:121 (TestStatusReportsUnbuildableCorrectionRequestTruthfully), internal/cli/review_correction_request_unavailable_test.go:132 (TestStatusReportsUnbuildableCorrectionRequestTruthfully), internal/cli/review_correction_request_unavailable_test.go:162 (TestCorrectionRequiredStopNamesOnlyAnUnbuildableRequest), +3 more
"lsh review mode enable --scope global"  <- internal/cli/review_mode_test.go:32 (TestReviewModeCloneEnableExplainsExplicitGlobalOff)
"--contract lsh.review-integration/v2"  <- internal/cli/review_narration_test.go:143 (TestReviewNarrationNamedCommandsAreAlwaysComplete), internal/cli/review_next_transition_docs_test.go:216 (TestNamedReviewStatusNextTransitionIsAlwaysComplete)
"### Continue after a stop reason code"  <- internal/cli/review_next_transition_docs_test.go:24
"`D` means `lsh review mode disable --scope clone --cwd <B>`"  <- internal/cli/review_next_transition_docs_test.go:126 (TestEveryReviewStopReasonCodeHasAShippedContinuation)
"`S` means re-query the exact captured target-root STATUS command with lineage and target."  <- internal/cli/review_next_transition_docs_test.go:127 (TestEveryReviewStopReasonCodeHasAShippedContinuation)
"`lsh review mode enable --scope global`"  <- internal/cli/review_next_transition_docs_test.go:147 (TestEveryReviewStopReasonCodeHasAShippedContinuation)
"<!-- authority-first-terminal-procedure:start -->"  <- internal/cli/review_next_transition_docs_test.go:355 (TestAuthorityFirstProcedureRowsMatchLineageAndStopBehavior)
"<!-- authority-first-terminal-procedure:end -->"  <- internal/cli/review_next_transition_docs_test.go:356 (TestAuthorityFirstProcedureRowsMatchLineageAndStopBehavior)
"empty_base_diff_bootstrap_required"  <- internal/cli/review_empty_candidate_rules_test.go:239 (TestNegotiatedStatusStopsZeroPathBaseDiffCandidate), internal/cli/review_status_start_convergence_test.go:123 (TestNegotiatedStatusNeverOffersAStartItsOwnPreflightRefuses), internal/cli/review_stop_invariant_test.go:75
"acknowledged_predecessor_passive_delta"  <- internal/cli/review_passive_delta_e2e_test.go:99 (TestNextTransitionDerivedRangeAcknowledgementStaysTerminal), internal/cli/review_passive_delta_e2e_test.go:172 (TestNextTransitionPassiveDeltaNeverHidesALiveReview), internal/cli/review_passive_delta_e2e_test.go:197 (TestNextTransitionPassiveDeltaNeverHidesALiveReview), internal/cli/review_stop_invariant_test.go:43
"captured_artifacts_unverifiable"  <- internal/cli/review_next_transition_rules_test.go:703 (TestReviewNextTransitionRefusesTargetDriftAndUnverifiableCaptures), internal/cli/review_stop_invariant_test.go:53
"staged_workspace_overlay_recovery_unavailable"  <- internal/cli/review_recover_transition_e2e_test.go:644 (TestStatusStopsFreshStagedWorkspaceOverlay), internal/cli/review_stop_invariant_test.go:133, e2e/organicruntime/organic_runtime_test.go:992 (TestOrganicRuntimeCurrentReviewHardening)
"lsh.review-integration.consent/v3"  <- internal/cli/review_status_start_convergence_test.go:191 (runReviewStartFollowingConsent)
"captured_result_selection_unavailable"  <- internal/cli/review_stop_invariant_test.go:63
"correction_context_budget_exceeded"  <- internal/cli/review_stop_invariant_test.go:89
"lsh review capture-unachievable "  <- internal/cli/review_unachievable_lens_slot_test.go:115 (TestReviewCaptureUnachievableLensSlotStopsStatusFromReofferingIt)
```

## 4. Relations

- `docs/review-integration.md` carries a parallel stop-code table checked by the same tests (`review_next_transition_docs_test.go:37`, `review_stop_invariant_test.go:239`); the two tables must name the same codes with the same Terminal classification.
- `claude/orchestrator.md`: injection point; its blocking-prompt section is the "lossless" procedure referenced in behaviors 12 and 35; its Native Checking Contract states the normalization-before-freeze rule that behavior 4 assumes.
- `lsh-orchestrator-sections.md` Delegated Verification Gate: runs the same assess command and decides the verifier; behavior 7 and 16 separate the two mechanisms.
- Routing block (Go): owns the "review switch is user-owned" paragraph, which the split delivery appends to the lifecycle skill.
- Go text appended or wrapped around it: the concurrent-reviewer paragraph (`contract.go:16`), skill frontmatter and descriptions (`claude_global_delivery.go:83-93`), pointer lines.
- `skills/_shared/README.md` lists this file.

## 5. Size today

130 lines, 2,335 words, 15,940 bytes (stop-code block about 4,880 bytes). Installed skills on this machine: `lsh-review-lifecycle` 14,002 bytes, `lsh-review-stop-codes` 5,042 bytes. On demand only.

## 6. Observations

- The same route is told four times: the two governing rules, the atomic lifecycle, the authority-first table, and the driver section. The table exists because a test checks its rows against engine behavior; the prose lifecycle could shrink to what the table does not say.
- "Run exactly as returned / add, remove or rebuild nothing" recurs in at least eight sentences. It is the single most important rule and is also enforced by the CLI (wrong tokens are refused), so one strong statement plus the reason would carry it.
- The finding-discipline pair (behaviors 29-30) is duplicated word for word in the verification gate.
- Behavior 28's PowerShell note is irrelevant on a macOS-only product.
- Behavior 26 says "in Claude Code" although Claude Code is the only runtime.
- The entry rule depends on judgment ("when you judge the change high risk") while the six high-risk items are defined only in the routing block; the text gives no pointer to them.
- Terms such as lineage, burned authority, projection, slot, refuter and successor are never defined. A fresh model follows them only because every step says "run what was returned".
- Eval ideas: (a) driver returns `consent-required`: the envelope is relayed in full, tokens untranslated, nothing run until the user answers, resume uses `--lineage` and never `--consent`; (b) driver returns `stopped` with a Terminal code: nothing is executed and the user is told; (c) `review_due` false and no user request: no review started; (d) the model never invents `--lineage` values or lens names outside the four; (e) after acknowledgement the model does not treat review as permission to push.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `e2e/organicruntime/organic_runtime_test.go` | deleted; rewritten in `tests-k8.md` |
| `internal/assets/rdd_defect_workflow_skill_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/runtime_identity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/shared_skill_files_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/cli/review_acknowledged_restart_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_boundary_advancement_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_committed_correction_pinned_base_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_plan_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_request_unavailable_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_correction_untracked_binding_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_narration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_status_start_convergence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_invariant_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_unachievable_lens_slot_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/reviewassets/concurrent_group_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/contract_v2_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/reviewassets/install_test.go`, `internal/components/reviewassets/lens_and_entry_text_test.go`, `internal/components/reviewassets/native_agent_regression_test.go`, `internal/components/reviewassets/post_recovery_preflight_test.go` and 1 more in `internal/components/reviewassets/` |
| `internal/components/reviewassets/lens_selection_contract_test.go` | deleted; rewritten in `tests-k4.md` |
| `internal/components/reviewassets/reviewassets_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 15 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText`, `TestClaudeMonolithicDeliveryIsUnchangedWithoutGlobalOption`, `TestClaudeODDOnlyOrchestrator`, `TestContractForAppendsTheConcurrentReviewerGroup`, `TestInjectRoutingInstallsOrchestratorForEveryRuntime`, `TestInjectedRoutingTokenGuardSelectiveExceptions`, `TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes`, `TestOrchestratorModuleCoreKeepsCriticalPolicy`, `TestRenderRoutingMakesTheReviewKillSwitchDiscoverable`, `TestRenderRoutingSizesTasksByUnderstandingRiskAndResumability`, `TestReviewDisciplineReachesInstalledGuidance`, `TestReviewModeCloneEnableExplainsExplicitGlobalOff`, `TestReviewNarrationNamedCommandsAreAlwaysComplete`, `TestT12OrchestratorRenderContracts`, `TestVerifierReviewDueContract`.
