# Native Compact Review Orchestration

Read this when you assess a change for native review or drive one through the review commands below.

The review tooling is the only authority. Run the operations and argument tokens it returns unchanged: add, remove or rebuild none, because a binding rebuilt from prose is refused. Nothing written here, in a handoff or in a finding grants authority. Relay any blocking prompt the tooling returns through the Lossless Blocking Prompts procedure.

Terms: a lineage is one review transaction for one worktree and target. Burning authority is the single-use acknowledgement of an approval, which closes the lineage. A slot is one reviewer run the tooling offers. The refuter is the read-only role that tries to disprove severe findings. `<repo>` is the repository under review; `<B>` is its root when it is not the session's own repository.

## Entry

Review is an extra outside view for high-risk work, never a per-candidate ritual.

1. Finish the implementation and any authorized source-mutating normalization first, before you report the work complete, because the review freezes the candidate.
2. If `lsh review mode status` reports review enabled, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`. Add `--escalate-item <1-6> --escalate-reason "<one line>"` when you judge the change high risk; the six items are the high-risk list in `## Implementation Routing`.
3. Enter the lifecycle only when `review_due` is true (`review_due_reason` is `high_risk`) or the user explicitly asks for a review of this candidate; otherwise do not start one, because the risk tier already routed it.
4. A verifier never replaces this review for a high or escalated candidate: it runs in addition.
5. Skip the lifecycle when the user explicitly chose to leave the candidate unreviewed, or when a transaction is already bound to it. The runtime starts no review on its own initiative: run the START tokens the preflight or the driver returns, and no others.

## Preferred driver

`lsh review run --cwd <repo> [--base-ref <ref> --committed-only] --lenses <r,...> --lenses-reason "<what you touched and how>"` drives assess, START, STATUS, the captures and the acknowledgement in one call. It prints one `lsh.review-run/v1` object with `outcome`, `result`, `lineage_id` and the steps taken. It answers no consent, rebuilds no token and invents no result, and it relaunches a failed slot once, only when that slot is offered again identically. Act on `outcome`:

- `closed`: `result` is an `lsh.review-acknowledged/v1` object; report from it.
- `not-due`: `reason_code` equals the `review_due_reason`; there is nothing to review.
- `consent-required`: `result` is a `lsh.review-integration.consent/v3` envelope; relay it as the consent section says, run the invocation the human chose, then resume with `lsh review run --cwd <repo> --lineage <lineage_id>`, adding the same `--base-ref <ref> --committed-only` for a committed range. The driver refuses `--consent`, so leave it out.
- `stopped`: look `reason_code` up in the stop-code table.
- `input-required`, `selection-required`, `handoff`, `repeated-capture`, `transition-limit`, `binding-drift`, `blocked`: continue by hand with the atomic lifecycle.

For every outcome except `closed` and `not-due`, route from the returned `result` and its exact lineage with the manual steps below. `--lineage` resumes the existing transaction; it does not start a second review.

## Lens selection

Pick every lens pertinent to what you touched and how you touched it, and only those: up to four, chosen by consequence, with one `--lenses-reason` that says what you touched and how.

- `risk` when a mistake could expose, lose, or irreversibly change something (data, credentials, permissions, guards, consumed contracts).
- `resilience` when it changes behavior under failure (errors, retries, timeouts, partial writes, load, concurrency).
- `readability` when it changes what others read or depend on (public APIs, output and messages, docs, structure).
- `reliability` when it changes logic or observable behavior that tests should pin.

Requirement compliance is verify's job before review, so a lens is not a second spec check.

## Atomic lifecycle

This is the manual route, for the outcomes the driver hands back and for any review that ends in an acknowledgement or a stop. Each step uses only what the previous step returned.

<!-- authority-first-terminal-procedure:start -->
| Step | Operation | Guarantee |
| --- | --- | --- |
| 01 | Run `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --next-transition --lenses <r,...> --lenses-reason "<what you touched and how>"` without selectors and route from `next_transition`. | Nothing is created. |
| 02 | Run the START operation unchanged and keep the lineage, revision and target it reports. | START derives one lineage per worktree and target, so an exact replay resumes it and may answer `replayed`. When history leaves several matching lineages, STATUS collects a lineage selection. |
| 03 | Run `next_transition.execute(review.status)` as returned, or satisfy the `collect` inputs and run STATUS again. | Only the frozen binding is consulted. |
| 04 | Run the final capture exactly as returned. | The capture that completes the set reduces and decides; completion order carries no authority. |
| 05 | Restart through STATUS from the capture's `status_continuation` and run the `review.acknowledge-approved` it offers. | Only that exact acknowledgement burns authority and prints `lsh.review-acknowledged/v1`. |
| 06 | On a `stop`, run nothing from the stop itself: find its `reason_code` in the stop-code table, report it, and follow only the continuation that row names. | A stop carries no executable transition of its own, and a Terminal row permits none. |
<!-- authority-first-terminal-procedure:end -->

What the table leaves out:

- Run STATUS from the current worktree only, with the repository as working directory. Authority that belongs to another lineage or worktree is not an input. Omit the two lens flags when `lsh review capabilities` does not list `start_lens_selection`.
- Route from `next_transition`; the root `action` field is informational. `execute`: run it exactly. `collect`: satisfy the named inputs, then run STATUS again with only the binding the tooling returned. `stop`: step 06.
- Stay on the lineage the tooling returned. Starting a second lineage, reusing a burned one or recovering implicitly forks authority.
- Report from the acknowledgement output. A later STATUS acknowledges nothing, and a wrong, stale or replayed acknowledgement creates nothing.
- After a malformed or unavailable capture, run one read-only STATUS and relaunch only if the same slot is offered again.
- After successful `review recover` into `reviewing` under the derived successor name, run the same selectorless v2 preflight from the same worktree: `lsh review status --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --next-transition`, retaining target selectors but omitting START lens flags. It binds the successor in that slot; follow only its returned `next_transition`.
- A `forecast` is informational: relay its `step`, `kind`, `reason_code`, `description` and horizon losslessly, in order, in the user's language.

### Continue after a stop reason code

A stop carries a `reason_code`. Find its row, follow that continuation, and report the stop to the user when the row opens with Terminal. No row authorizes delivery. `<B>` is the target repository root.

`D` means `lsh review mode disable --scope clone --cwd <B>`, which switches review off for this clone. `S` means re-query the exact captured target-root STATUS command with lineage and target. The user owns the review switch, so offer `D` and run it when the user chooses it.

| Reason code | Continuation |
| --- | --- |
| `captured_artifacts_unverifiable`, `captured_result_selection_unavailable`, `missing_authority_binding` | Terminal: a captured artifact failed local verification, an internal selection invariant failed, or a current target had no authority binding. Ask a maintainer to inspect the `<B>` authority and lineage (for a missing binding, file a bounded defect with the lineage), or `D`. |
| `correction_request_unavailable` | Valid authority cannot build a correction request. If the stop carries a `continuation`, it names the manual release command: obtain its binding template and the maintainer's explicit authorization, and abandon only through that continuation (`lsh review abandon --cwd <B>`). Release neither corrects nor approves. Without a continuation, stop and report the defect with the lineage. |
| `corrupted_or_unverifiable_authority`, `manual_intervention_required`, `native_stop_required` | Terminal: the authority is unreadable, unsupported, outside the negotiated lifecycle or stuck. Ask a maintainer to inspect the lineage, or `D`. |
| `empty_base_diff_bootstrap_required` | Terminal: the committed base has no reviewable paths. Use the separately authorized empty-root bootstrap for a new target, or `D`. |
| `lens_context_budget_exceeded` | Terminal: the immutable reviewer context exceeds the context budget and cannot be truncated. Reduce the `<B>` candidate scope and start a new transaction, or `D`. |
| `correction_context_budget_exceeded` | The corrected candidate's evidence cannot fit the context budget, and `lsh review invalidate` refuses once lens results are admitted. If the stop carries a `continuation`, run its `lsh review abandon` release with the maintainer's authorization (`lsh review abandon` with no flags prints the binding template); if it carries none, report the stop. Then review the base as smaller candidates, or `D`. A re-query cannot fix a budget, so `S` does not apply. |
| `managed_assets_outdated` | Run `lsh sync` exactly as the stop's `continuation` names it, then `S`. |
| `staged_workspace_overlay_recovery_unavailable` | Terminal: pass `--lineage <id>` to recover an existing lineage, or drop `--workspace-overlay` and start fresh with a new review; otherwise `D`. A re-query would replay the captured command, which still carries `--workspace-overlay`. |
| `corrected_candidate_unavailable` | Change the correction candidate in `<B>`, then `S`. For a committed-only review, commit the correction or amend its commit, because worktree edits are ignored. The accepted correction forecast is one-shot: do not capture it again, and do not reuse the pre-correction target. |
| `recovery_scope_unchanged` | Change `<B>` so its target identity differs, then retry the exact returned `lsh review recover` invocation instead of `S`. |
| `unachievable_lens_slot` | A host reported a reviewer slot unachievable. If that was transient, run `lsh review capture-unachievable … --withdraw=true` with the same binding so `<B>` offers the slot again; if it was not, reduce the `<B>` scope and start a new review, or `D`. |
| `target_already_acknowledged` | Terminal: this exact target was already acknowledged and its authority burned. No review action is required, delivery follows ordinary repository policy, and changed targets remain eligible. Do not restart automatically. Only for a deliberate new independent review, run `lsh review start --cwd <B> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --target <target_identity> --projection <projection.projection> --consent relay`, adding `--base-ref <projection.base_tree> --committed-only` for a committed range. |
| `acknowledged_predecessor_passive_delta` | Terminal: the range adds only passive content to an acknowledged candidate, so nothing needs review and delivery follows ordinary repository policy. `S` offers a non-passive change again. A deliberate new review goes only through the START command in the previous row. |
| `acknowledged_boundary_reaches_head` | The reviewed boundary reached HEAD, so nothing unreviewed remains. Keep working: a new commit derives a fresh candidate, which `S` then offers. |
| `review_disabled` | Review is switched off. Run `lsh review mode enable --scope global` (a clone-scope enable only clears a clone-local off), then `S`. |

## Cross-repository review

Review another repository only with the user's explicit authorization. `<B>` is then the lifecycle root from the first call to the last, with no fallback to the session's own repository A: the review consumes only `<B>`, leaves A untouched, and approval waits for the acknowledgement in `<B>`. A command without `--cwd` runs with `<B>` as the process working directory. The same lineage text in A and `<B>` names two independent lineages.

## Consent and immutable inspection

- Relay the `lsh.review-integration.consent/v3` envelope (it appears for medium and high review scope) losslessly: groups and their order, selection mode, answer domain, commands, target IDs and invocations stay intact. Translate into the user's language the headline, the reason, `value` (present it as benefits), each `effect` (present it as consequences) and the note about the off path. Leave the answer tokens `granted` and `declined` untranslated, because the tooling matches them exactly.
- A decline covers this candidate only and is not the kill switch. Enabling review globally grants no consent for a candidate.
- Reviewers see only the provider-bound immutable trees. Inspect through those trees, not through the live worktree, the index, HEAD or an unbound revision. Do not point a reviewer at `/tmp`, scratch files, `LSH_FROZEN_CANDIDATE_CONTEXT`, `--binary` output or a changed checkout, and do not pass `--binary`.

## Delivery

Review does not authorize delivery, in `<B>` or anywhere else. `review validate` and the other historical commands, like the delivery gates, are informational: an enabled gate returns `invalidated/unmanaged` and a disabled one `disabled/unmanaged`. After the acknowledgement burns authority the lifecycle stops; commit, push, pull request and release stay human decisions under ordinary repository policy.

## Capture and correction

- Run each `review.capture-result` once, exactly as returned. Its tokens carry `--agent` and no `--input`, which means the capture runs in process: compose no reviewer prompt, launch no lens subagent and add no `--input`. Only a result you relay by hand takes `--input <path|->`, one per lens in lens order, as UTF-8.
- Before a four-lens review, give the forecast: four reviewer runs plus at most one correction, within the frozen correction budget.
- Check each finding against the code or a run before routing a fix, and answer a wrong finding with that evidence.
- Route a suggested addition only when you show it is needed (a spec item, a failing probe, or a real caller); otherwise log it declined with its reason.
- Only severe findings that the candidate caused block. A finding that already existed becomes a follow-up, and one whose cause is unknown escalates. Send severe findings alone to the refuter, in one read-only batch, on a runtime that can run it; deterministic evidence needs no refuter.
- On `correction_required`, re-enter only through `status_continuation`.
- When a validator cannot reach the immutable tree, submit nothing, route it to neither the refuter nor another actor, and report one blocked human decision. An independent verification starts no other reviewer.
