---
name: lsh-verification
description: "Trigger: a writer returned and the verification tier must be chosen (risk assessment, verifier occasions, correction bounds, verify handoff), choosing how to check a delegated change (native checking contract, normalization before candidate freeze), a verifier setup failing, proof that cannot be obtained, a verifier hitting a temporary quota failure, or several delegated units finishing together or going to an independent verifier."
---

#### Delegated Verification Gate

<!-- b:S29 -->Verification of a delegated change follows the same rule whether receipt-driven review is on or off. The writer's own verification is the baseline; this gate decides what is added to it.

- <!-- b:S30 -->**Risk tier**: after a writer returns, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`. It returns `lsh.review-assessment/v1`, whose `risk` is one of `passive`, `medium` or `high`.
- <!-- b:S31 -->**Verifier occasions**: The independent verifier is for concrete occasions only. Add one only when you name a Task Size high-risk item with `--escalate-item <1-6> --escalate-reason "<one line>"`; size, a native tier alone, a failed assessment, or the model or effort that wrote the change never adds one.
- **Tiers**:
  - <!-- b:S32 -->passive: structural readback.
  - medium: the writer's self-verification stands, with no separate verifier, whatever model wrote the change.
  - high through a named high-risk item: writer self-verification plus one independent verifier.
  - native high without a named item, an unknown or failed assessment, or an unrecognized verb: informational only. A native high tier never names the item by itself; you name the high-risk item when one applies, and touching a named high-risk item still escalates to the independent verifier.
- <!-- b:S33 -->**Writer commands**: The writer receives `## Verification` from you, runs each command in the foreground and reports `<command>: <observed result>`. It may also receive `## Known environmental failures` (exact test names or commands that already fail on the base); any other failing required command forces `status: partial`.
- <!-- b:S34 -->**Review on**: native review is an extra outside view through the relevant lenses. It never replaces or skips the tier's verification, and the verifier runs first. Read review status from the runtime status line, otherwise from `lsh review mode status` (read-only); a failed read counts as `unknown`. Declined consent, a disabled clone, or a refused START or STATUS changes nothing about verification.
- <!-- b:S35 -->The parent spot check — re-running one reported command before delivery — stays in every tier.
- <!-- b:S36 -->**Verification timing**: when several deliveries of one feature were written by writers, run one independent verifier at the feature's end; verify per unit only when that unit names a high-risk item (its Risk line or the escalation over its actual diff), never because of the model or effort that wrote the code.
- <!-- b:S37 -->**Correction bounds**: verifier blockers get one correction batch that fixes every reported blocker, then one recheck limited to those blockers, never a new full sweep. A second correction runs only when the recheck shows the same blocker still failing; a new finding never earns one. Blockers still open after that leave the unit `status: partial`, naming any genuine human decision; independent authorized work continues. A worker-local stop (same cause after a real fix, no new hypothesis) ends its cycle, not the unit. You diagnose, not the user: launch a bounded writer with the cause and new hypothesis. Never repeat or reset. Without a new route, the unit stays blocked. Worker, setup, recheck, native, and user budgets stay separate; changed state earns a fresh check, not a reset.
- <!-- b:S38 -->**Finding discipline**: Check each finding against the code or a run before routing a fix; route a suggested addition only when it is shown needed (a spec item, a failing probe, or a real caller), else log it declined.
- <!-- b:S39 -->**Verify handoff**: give the verifier the whole feature document (every `S#`, never one task), the baseline commit, and the probe command forms; never the parent's conclusion or hypothesis about whether the change is right. The parent names the change kind and pastes or references `_shared/verify-method.md` from the runtime's installed skills directory. It hands returned probes to the writer. The writer adds the probes as regression tests; the parent commits them when authorized.

#### Native Checking Contract

- <!-- b:O16 -->Normalization ordering rule: formatters, generators and fixers that change source run before functional verification and before the candidate is frozen. So, before review START and its identity freeze, run every source-mutating normalizer, re-snapshot the candidate, and review the exact bytes, paths, and modes that were frozen.
- <!-- b:O17 -->After START, only check-only formatting, typechecking, tests, and native gates may run. A commit hook that mutates is allowed only when it is already convergent and therefore a no-op: any byte, path, or mode change invalidates the receipt and requires normalization followed by a new review, never formatter-only tolerance, because tolerated changes would ship unreviewed bytes under a receipt.
- <!-- b:O18 -->Native RAR owns verification applicability, risk, the bounded zero/one/four-lens plan, correction impact and the terminal receipt. The orchestrator and its adapters never select lenses or author PASS.
- <!-- b:O19 -->A passive ordinary document or image gets a structural readback, not a semantic-verification subagent. Active, mixed, operational, executable, mode-changing or unknown content fails closed into the native plan. For a trivial passive documentation-only edit the structural readback is the complete proportional check, so do not open a separate semantic-verification or heavy review ceremony.
- <!-- b:O20 -->When an applicable verifier is unavailable, preserve the typed unavailable result; never invent PASS, retry indefinitely, or escalate into extra ceremony.
- <!-- b:O21 -->A failed check is diagnosed, fixed and rerun within its limits. An applicable quick check runs once. Long or very-long work gets one cost/side-effect forecast. Continuity and missing proof follow the ODD Close (step 7).
- <!-- b:O22 -->Functional proof and adversarial review both project as **Checking**. One immutable candidate permits at most one scoped correction; there is no loop-until-clean behavior.
- <!-- b:O23 -->Commit, push, PR, direct-main, emergency, and release gates are informational and unmanaged; ordinary repository policy decides delivery and they never reopen review for unchanged content.

## Verifier recovery and proportionality

- <!-- b:S56 -->**Verifier preparation failure.** A setup failure is not an unavailable capability. The verifier gets one self-fix; when it made none, relaunch it once with the corrected command, without asking the human. If it still fails, stop, name the blocker and list the unrun checks as unverified, with no further repair and no automatic relaunch. A failure before any probe keeps the attempt on record and reports zero tests, because a setup failure is not a code finding. After the human repairs a prerequisite and explicitly asks, one new bounded attempt is allowed: it is not a retry and it resets nothing, and you first confirm that no child is active or in an uncertain state. Do not bypass consent, denials, run-once or no-retry limits, and do not repeat an oversized prompt unchanged.
- <!-- b:S57 -->**Proof that cannot be obtained.** Close verification once, name the gap, and continue at `status: partial`, never PASS.
- <!-- b:S58 -->**Temporary verifier quota failure.** Without a verdict the cycle ends. After the human reports that availability is back and asks, allow one new attempt on the same candidate, keeping the checks that already passed and not replaying suites. It is not a retry, not a provider or model fallback and not a limit reset, and a failure never counts as approval.
- <!-- b:S59 -->**Proportionality.** An auxiliary gate needs a named acceptance criterion, threat or contract, or it cannot block; build no framework for a capability probe. For a defect in auxiliary tooling, make one fix per failing check and a second only after a real fix, then report `partial` with the command and its output. On an over-engineering warning, remove the optional artifacts, say what was removed and what remains, and keep the required checks, the security controls and native review intact.

## Parallel review protocol

1. <!-- b:S60 -->Self-review in the writer's own session: specs by reference, authorized examples, tests, typecheck. Fix by naming the cause, and report requirement by requirement. Low and medium risk need nothing more.
2. Independent verification per unit:
   - once, after the final self-review, never per cycle;
   - in parallel when several units finish together;
   - only for high risk, established by the unit's Risk line or, with review on, by `lsh review assess` over the real diff or an explicit `--escalate-item`; never from the worker's summary;
   - for assess, use `--base-ref <previous> --committed-only` or an isolated worktree.
3. Seam check: one full-suite run by the parent.

- <!-- b:S61 -->Probes run in a fresh `mktemp -d` scratch copy, never "read-only" in place, because a probe that mutates the real tree invalidates the result.
- <!-- b:S62 -->A failure the user reported is handed over with the exact command, error text, tool versions and configuration verbatim. The parent runs any unverified real-case checks before calling a change verified.
