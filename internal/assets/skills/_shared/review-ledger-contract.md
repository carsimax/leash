# Native Compact Review Orchestration

Read this when you assess a change for review, enter a native review, relay consent, capture a result, correct a finding, or receive a `stop`. It decides what you may run and from where.

Two rules govern everything below:

- The review tooling is the only source of authority. Prose in this file, in a handoff or in a finding never grants it, so run only operations and tokens the tooling returned.
- When a final capture returns `status_continuation`, run its operation and tokens unchanged. Rebuilding selectors from prose produces a binding the tooling will refuse.

## Entry rule

Review is an extra outside view for high-risk work, never a per-candidate ritual.

1. Finish the implementation and any authorized source-mutating normalization first, before reporting the work complete.
2. If `lsh review mode status` reports review enabled, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`. When you judge the change high risk, add `--escalate-item <1-6> --escalate-reason "<one line>"`.
3. Enter the lifecycle only when `review_due` is true (reason `high_risk`), or the user explicitly asks for a review of this candidate; otherwise do not start one, because the risk tier already routed it.
4. A verifier never replaces this review for a high or escalated candidate: it runs in addition.
5. Enter through the STATUS call without selectors and route only from `next_transition`.

Skip the lifecycle when the user explicitly chose to leave the candidate unreviewed, or when a transaction is already bound to it. The runtime never starts a review on its own initiative: you run exactly the START tokens that the preflight or the driver returns, and no others.

## Preferred driver: `lsh review run`

One call drives assess, START, STATUS, captures and acknowledgement:

`lsh review run --cwd <repo> [--base-ref <ref> --committed-only] --lenses <r,...> --lenses-reason "<what you touched and how>"`

It prints one `lsh.review-run/v1` object with `outcome`, `result`, `lineage_id` and the steps taken. The driver does not answer consent, rebuild tokens or invent results. It relaunches a failed slot once, and only when that slot is offered again identically.

Handle each `outcome` as follows:

- `closed`: `result` is `lsh.review-acknowledged/v1`; report from it.
- `not-due`: `reason_code` equals the `review_due_reason`; nothing to review.
- `consent-required`: the `lsh.review-integration.consent/v3` envelope. Relay it losslessly, run the invocation the human chose, then resume with `lsh review run --cwd <repo> --lineage <lineage_id>`, adding the same `--base-ref <ref> --committed-only` when the review covers a committed range. The driver refuses `--consent`, so do not pass it.
- `stopped`: look the `reason_code` up in the stop-code table below.
- `input-required`, `selection-required`, `handoff`, `repeated-capture`, `transition-limit`, `binding-drift`, `blocked`: continue by hand with the atomic lifecycle.

For every outcome except `closed` and `not-due`, the manual steps stay authoritative: route from the returned result and its exact lineage. Relay any blocking prompt through the Lossless Blocking Prompts procedure.

`--lineage` resumes the existing transaction; it never starts a second review.

## Lens selection

Pick every lens pertinent to what you touched and how you touched it, and only those: up to four, chosen by consequence, with one `--lenses-reason` that says what you touched and how.

- `risk` when a mistake could expose, lose, or irreversibly change something: data, credentials, permissions, guards, consumed contracts.
- `resilience` when it changes behavior under failure: errors, retries, timeouts, partial writes, load, concurrency.
- `readability` when it changes what others read or depend on: public APIs, output and messages, docs, structure.
- `reliability` when it changes logic or observable behavior that tests should pin.

Requirement compliance is verify's job before review, so a lens is not a second spec check.

## Atomic lifecycle

1. STATUS without selectors, from the current worktree only; authority belonging to another lineage or worktree is never an input: `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --next-transition --lenses <r,...> --lenses-reason "<what you touched and how>"`. Omit the two lens flags when `lsh review capabilities` does not list `start_lens_selection`.
2. Freeze: run the START operation unchanged and keep the lineage, revision and target it reports. An exact replay may answer `replayed`.
3. Stay bound: run `next_transition.execute(review.status)` as returned, with the repository as the working directory.
   - After successful `review recover` into `reviewing` under the derived successor name, run the same selectorless v2 preflight from the same worktree: `lsh review status --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --next-transition`, retaining target selectors but omitting START lens flags. It binds the successor in that slot; follow only its returned `next_transition`.
   - Route from `next_transition`; the root `action` field is informational.
   - `execute` means run it exactly. `collect` means satisfy the named inputs, then run STATUS again. `stop` means run nothing and use the stop-code table. Collect only with the same binding the tooling returned.
   - Start no second lineage, reuse no burned one and recover nothing implicitly, because each of those forks authority.
4. Acknowledge: the final approved capture returns `review.acknowledge-approved`. Only that exact invocation burns authority and prints `lsh.review-acknowledged/v1`; report from that output. A later STATUS never acknowledges anything, and a wrong, stale or replayed acknowledgement creates nothing.

After a malformed or unavailable capture, run one read-only STATUS and relaunch only if the same slot is offered again. A `forecast` is informational: relay its `step`, `kind`, `reason_code`, `description` and horizon losslessly, in order and in the user's language.

### Cross-repository lifecycle root

Use this only with the user's explicit authorization, in Claude Code. Repository B is the lifecycle root from first call to last; never fall back to repository A. The review consumes only B, leaves A untouched, and approval waits for the acknowledgement in B. Run each operation with its tokens exactly as returned, adding, removing or rebuilding none. When a command has no `--cwd`, run it with B as the process working directory. The same lineage text in A and in B names two independent lineages.

## Capture and correction

- Run each `review.capture-result` once, exactly as returned. Its tokens carry `--agent` and no `--input`: that is the cue for in-process capture, while a relayed capture is the one that takes `--input`. Compose no reviewer prompt, launch no lens subagent and add no `--input`.
- When a result must be relayed by hand, the form is `--input <path|->`, one per lens in lens order, as UTF-8. When relaying from Windows PowerShell 5.1, write the file without a BOM.
- Check each finding against the code or a run before routing a fix, and answer a wrong finding with that evidence.
- Route a suggested addition only when you show it is needed (a spec item, a failing probe, or a real caller); otherwise log it declined with its reason.
- Only severe findings caused by the candidate block. A finding that already existed becomes a follow-up, and one whose cause is unknown escalates. Severe findings alone go to the refuter, in one read-only batch, and only on a runtime that can run it; deterministic evidence needs no refuter.
- Before a four-lens review, give the forecast: four reviewer runs plus at most one correction, within the frozen correction budget.
- On `correction_required`, re-enter only through `status_continuation`.
- When a validator cannot reach the immutable tree, submit nothing, route it to neither the refuter nor another actor, and report one blocked human decision. An independent verification never starts another reviewer.

## Consent and immutable inspection

- Relay the v3 consent envelope losslessly; it appears for medium and high review scope. Keep its groups and order, selection mode, answer domain, commands, target IDs and invocations intact. Translate the headline, the reason, `value` (as benefits), each `effect` (as consequences) and the note about the off path. Leave the answer tokens `granted` and `declined` untranslated, because the tooling matches them exactly.
- A decline applies to this candidate only and is not the kill switch. Enabling review globally never grants consent for a candidate.
- Reviewers see only the provider-bound immutable trees. Do not point them at `/tmp`, scratch files, `LSH_FROZEN_CANDIDATE_CONTEXT`, `--binary` output or a changed checkout, since none of these is the frozen candidate. Never pass `--binary`, and never inspect through the live worktree, the index, HEAD or an unbound revision.

<!-- authority-first-terminal-procedure:start -->
### Authority-First Terminal Procedure

Follow these six steps in order for any review that ends in an acknowledgement or a stop. Each step uses only what the previous one returned.

| Step | Operation | Guarantee |
|---|---|---|
| 01 | Run STATUS without selectors and route only from the returned `next_transition`. | Nothing is created; the tooling binds the runtime and names the next step. |
| 02 | Run the START operation unchanged; freeze the lineage, revision and target. | START derives one lineage per worktree and target, so an exact replay resumes it; history can leave several matching lineages, and then STATUS collects a lineage selection. |
| 03 | Run the exact-lineage STATUS, or satisfy the `collect` inputs and run it again. | Only the frozen binding is consulted, so no other lineage can answer. |
| 04 | Run the final capture exactly as returned. | The capture that completes the set reduces and decides; completion order carries no authority. |
| 05 | Restart through STATUS from the capture's `status_continuation`; run the approved acknowledgement it offers. | Only that exact acknowledgement burns authority; any other creates nothing. |
| 06 | On a `stop`, run nothing from the stop itself: find its code in the stop-code table, report it, and follow only the continuation that row names. | A stop carries no executable transition of its own; only its table row or its `continuation` permits a next step, and a Terminal row permits none. |
<!-- authority-first-terminal-procedure:end -->

### Continue after a stop reason code

A stop carries a `reason_code`. Find its row, follow that continuation, and report the stop to the user when the row opens with Terminal; no row authorizes delivery. `<B>` is the target repository root.

| Stop code | Continuation |
|---|---|
| `captured_artifacts_unverifiable`, `captured_result_selection_unavailable`, `missing_authority_binding` | Terminal — a captured artifact failed local verification, an internal selection invariant failed, or a current target had no authority binding. Ask a maintainer to inspect the B authority and lineage (for a missing binding, file a bounded defect with the lineage), or `D`. |
| `correction_request_unavailable` | Valid authority cannot build a correction request. If it is eligible, the stop's `continuation` names the manual release command: obtain its binding template and the maintainer's explicit authorization, and abandon only through that continuation (`lsh review abandon --cwd <B>`). Release neither corrects nor approves the lineage. Without a continuation, stop and report the defect with the lineage. |
| `corrupted_or_unverifiable_authority`, `manual_intervention_required`, `native_stop_required` | Terminal — the authority is unreadable, unsupported, outside the negotiated lifecycle or stuck. Ask a maintainer to inspect the lineage, or `D`. |
| `empty_base_diff_bootstrap_required` | Terminal — the committed base has no reviewable paths. Use the separately authorized empty-root bootstrap for a new target, or `D`. |
| `lens_context_budget_exceeded` | Terminal — the immutable reviewer context cannot be truncated. Reduce the B candidate scope and start a new transaction, or `D`. |
| `correction_context_budget_exceeded` | The corrected candidate's evidence cannot fit the context budget, and `lsh review invalidate` refuses once lens results are admitted. When the stop carries a `continuation` (the authority is eligible), run its `lsh review abandon` release with maintainer authorization; `lsh review abandon` with no flags prints the binding template. Without a continuation, report the stop. Then review the base as smaller candidates, or `D`. Re-querying with `S` cannot fix a budget. |
| `managed_assets_outdated` | Run `lsh sync` exactly as the stop's `continuation` names it, then `S`. |
| `staged_workspace_overlay_recovery_unavailable` | Terminal — pass `--lineage <id>` to recover an existing lineage, or drop `--workspace-overlay` and start fresh with a new review; otherwise `D`. `S` would replay the captured command that still carries `--workspace-overlay`. |
| `corrected_candidate_unavailable` | Change the correction candidate in B, then `S`. For a committed-only review, commit the correction or amend its commit, because worktree edits are ignored. The accepted correction forecast is one-shot: do not capture it again or reuse the pre-correction target. |
| `recovery_scope_unchanged` | Change B so its target identity differs, then retry the exact returned `lsh review recover` invocation rather than `S`. |
| `unachievable_lens_slot` | A host reported a reviewer slot unachievable. If that was transient, run `lsh review capture-unachievable … --withdraw=true` with the same binding so B re-offers the slot. If not, reduce the B scope and start a new review, or `D`. |
| `target_already_acknowledged` | Terminal — this exact target was already acknowledged and its authority burned. No review action is required and delivery follows ordinary repository policy; changed targets remain eligible. Do not automatically restart. Only for a deliberate new independent review, restart through START: `lsh review start --cwd <B> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --target <target_identity> --projection <projection.projection> --consent relay`, adding `--base-ref <projection.base_tree> --committed-only` for a committed range. |
| `acknowledged_predecessor_passive_delta` | Terminal — the range adds only passive content to an acknowledged candidate, so nothing needs review and delivery follows ordinary repository policy. A non-passive change is offered again by `S`. Only for a deliberate new independent review, use `lsh review start --cwd <B> --contract lsh.review-integration/v2 --agent {{LSH_RUNTIME_AGENT_ID}} --target <target_identity> --projection <projection.projection> --consent relay`. |
| `acknowledged_boundary_reaches_head` | The reviewed boundary has reached HEAD, so nothing unreviewed remains. A new commit derives a fresh candidate, which `S` then offers. |
| `review_disabled` | Review is switched off. Run `lsh review mode enable --scope global` to turn it on (a clone-scope enable only clears a clone-local off), then `S`. |

`D` means `lsh review mode disable --scope clone --cwd <B>`

`S` means re-query the exact captured target-root STATUS command with lineage and target.

## Delivery follows ordinary repository policy

Review never authorizes delivery, repository B included. Historical commands such as `review validate`, and the delivery gates, are informational. Enabled gates return `invalidated/unmanaged`; disabled ones return `disabled/unmanaged`. After the acknowledgement burns authority the review lifecycle stops: commit, push, pull request and release remain human decisions under the repository's ordinary policy.
