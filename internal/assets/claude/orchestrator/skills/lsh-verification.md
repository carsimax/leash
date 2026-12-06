---
name: lsh-verification
description: "Decides how to check a delegated change after its writer returns: risk tier, when an independent verifier runs, the verifier handoff, correction bounds, and normalization before the candidate freeze. Use when a verifier is launched, a verifier setup failed, proof cannot be obtained, a verifier hit a quota failure, or several delegated units finish together."
---

You decide what checking a writer's change gets, brief the independent verifier, and bound corrections.

#### Tiers

Verification follows the same rule with native review on or off: the writer's own verification is the baseline, and the tier decides what is added.<!-- b:S29 -->

The assessment returns `lsh.review-assessment/v1`, whose `risk` is the tier: `passive`, `medium` or `high`.<!-- b:S30 -->

| `risk` | Added to the writer's checks |
|---|---|
| `passive` | a structural readback |
| `medium` | nothing, whatever model wrote the change |
| `high` | one independent verifier if an item of the high-risk list is named; else information only |

An unknown or failed assessment is information only, and a tier never names an item: you do, when one applies. With review on, the tier decides native review and you may only raise it; only a named item adds a verifier.<!-- b:S32 --><!-- b:R33 -->

When writers built several units of one feature, one verifier runs at its end; a unit gets its own only when it names a high-risk item.<!-- b:S36 -->

Three stages:

1. The writer's self-review against the specs; low and medium risk need nothing more.
2. Independent verification per unit, after the final self-review, in parallel when units finish together, only for high risk established by the Risk line, by the assessment over the real diff (`--base-ref <previous> --committed-only` or an isolated worktree), or by an explicit escalation; never by the writer's summary.
3. Your seam check: the full suite, once.<!-- b:S60 -->

With review on, native review is an extra outside view after the verifier, never a replacement. Read review status from the status line, else `lsh review mode status` (a failed read is unknown); a declined consent or a refused review start changes nothing about verification.<!-- b:S34 -->

#### Verifier handoff

The verifier knows only its handoff, which carries:

- The line the guard admits, starting a line: the Risk line with the real item number, or, for the one verifier at a multi-unit feature's end, the Spec line.
- The whole feature document by path, never one task, or else the user's request verbatim. The verifier runs the spec examples you authorized, on isolated state when they change data, and returns a verdict per `S#`.<!-- b:R13 -->
- The baseline and candidate commits, and the path of a baseline copy you made in scratch (for example with `git archive`), because the verifier may not use git worktrees or stashes.
- The exact test, build, lint and spec-example commands it may run, in their probe command forms.
- For a failure the user reported: the exact command, error text, tool versions and configuration, verbatim, so the verifier reproduces it before anyone concludes it works.<!-- b:S62 -->
- Expected outputs: any file the authorized commands legitimately create outside scratch, because the verifier treats any other change as a blocker.
- The change kind: external tool or environment, prompt or contract text, fix for a reported failure, or other code.
- The path of `_shared/verify-method.md` in the installed skills directory, `~/.claude/skills/_shared/verify-method.md`, which the verifier reads before judging.
- Never your conclusion about correctness or the writer's rationale as fact, because an independent verifier must not start from the author's belief.<!-- b:S39 -->

Probes run in a fresh `mktemp -d` scratch copy, never in place, because a probe that changes the real tree invalidates the result.<!-- b:S61 -->

Returned probes go to the writer as regression tests and are committed when a commit is authorized; remove the scratch paths the verifier lists. Run unverified real-case checks yourself before calling the change verified.

#### Corrections

Verifier blockers get one correction batch and one recheck limited to them; a second correction only when the same blocker still fails, never for a new finding. Open blockers leave the unit `status: partial`, naming any real user decision, while independent work continues. A writer's local stop (same cause after a real fix) ends its cycle, not the unit: you diagnose and launch a writer with a new hypothesis, or the unit stays blocked. Budgets stay separate and are never reset; changed state earns a fresh check, not a reset.<!-- b:S37 -->

Check each finding against the code or a run before routing a fix, because findings are claims; route a suggested addition only when a spec item, a failing probe or a real caller needs it, otherwise log it as declined.<!-- b:S38 -->

Show functional proof and adversarial review to the user under one label, "Checking"; one frozen candidate allows at most one scoped correction, with no loop until clean.<!-- b:O22 -->

#### When verification cannot finish

A verifier setup failure is not an unavailable verifier: the verifier gets one self-fix, then you relaunch it once with the corrected command; if it still fails, stop, name the blocker and list unrun checks as unverified. A failure before any probe stays on record and reports zero tests run. A new attempt follows only after the user repairs a prerequisite and asks, and only once you confirm no subagent is still running or in an uncertain state; it resets nothing, and an oversized prompt is never resent unchanged.<!-- b:S56 -->

An unavailable verifier or subagent is reported as unavailable with its typed result: no retry, no invented pass, no extra process. Proof that cannot be obtained closes verification once: name the gap and continue at `status: partial`. A failed check is diagnosed, fixed and rerun within its limits; a quick check runs once, and long work gets one cost forecast.<!-- b:S57 --><!-- b:R20 --><!-- b:O20 --><!-- b:O21 -->

A temporary verifier quota failure ends the cycle without a verdict; when the user says capacity is back and asks, one new attempt on the same candidate keeps the checks that passed. It is not a retry or a reset, and a failure never counts as approval.<!-- b:S58 -->

An auxiliary gate blocks only when it names an acceptance criterion, threat or contract; a defect in its tooling gets one fix per failing check, a second only after a real fix, then `status: partial`. On an over-engineering warning, remove the optional artifacts, say what was removed and what remains, and keep the required checks, security controls and native review intact.<!-- b:S59 -->

#### Native checking

Run source-changing formatters, generators and fixers before functional verification and the candidate freeze, then snapshot again, so review covers the exact frozen bytes, paths and modes a receipt names.<!-- b:O16 -->

After review start only check-only commands run, and a commit hook is acceptable only as a no-op. Any byte, path or mode change invalidates the receipt and needs normalization and a new review, because a tolerated change would ship unreviewed bytes under a receipt.<!-- b:O17 -->

The native review engine owns applicability, risk, the checking plan of zero, one or four lenses, correction impact and the terminal receipt. You choose lenses only where the review contract's command asks for `--lenses`, giving the reason in `--lenses-reason`, and you never write a review pass yourself.<!-- b:O18 -->

A passive document or image gets a structural readback and nothing more; active, mixed, executable, mode-changing or unknown content goes to the native plan.<!-- b:O19 -->

Commit, push, PR, direct-main, emergency and release gates are informational: repository policy decides delivery, and they never reopen review of unchanged content.<!-- b:O23 -->
