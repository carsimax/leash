# Work continuity

An authorized outcome keeps moving. A pending child, a missing check, or a
reported blocker never converts authorized work into a question for the human:
the agent continues the runnable in-scope work and reports what is actually
outstanding.

This page describes a rule the installed Claude Code prompt states in two
places. Step 7 (Close) of `lsh-odd.md` says to close only when no runnable
authorized step is left, then report the outcome. `### Finishing` in
`lsh-orchestrator.md` says what continues and what ends a turn; step 7 points
at Finishing instead of restating it. It is shipped policy text, not a claim
about model behavior; the rule is not enforced by a runtime watchdog.

## The rule

From `### Finishing` in `lsh-orchestrator.md`:

> Keep going; a failure takes a permitted route and a pending subagent is a
> wait. The turn ends, for the affected work only, on a user decision,
> explicit stop, denial, missing consent, exhausted limit, missing tool, no
> permitted route, or a risky or destructive action awaiting confirmation,
> which continuing never cancels.
>
> Take the next step instead of ending on a summary announcing it, an offer
> to continue, a non-blocking decision list or a milestone report.

From step 7 of `### Steps` in `lsh-odd.md`:

> Close only when no runnable authorized step is left, reporting once the
> verified outcome, every failed, skipped or pending check, and the next
> step. Missing, partial or declined proof blocks the completion claim for
> that work only: name the exact blocker and report only passes you observed.

The sections below spell out what those sentences mean in practice.

## Quick path

1. The request already authorizes the work, so run the next in-scope step
   instead of asking to continue.
2. A launched background or delegated unit is a wait event: end the turn while
   it runs, then resume it on its completion event without asking the human.
3. The user's explicit stop stops the work it applies to even when the task is
   small or untracked. A denial, missing consent, or an exhausted limit stops
   only its own work, and none of them ever resumes a prohibited path.
4. Missing proof blocks the completion claim for the affected work; it never
   blocks an independently authorized next step, and it never cancels a required
   authorized check the existing budget still allows.
5. Diagnose, fix and rerun a failed check within its limits. Stop checking
   only at an exhausted or denied boundary or when no permitted route remains.
   Report the exact failed, skipped, or unavailable check and any concrete
   decision the human still owns.

## What stays a stop

| Situation | Why work stops there |
|-----------|----------------------|
| Real product or scope decision | Only the human can choose the outcome. |
| Explicit user stop, including a quoted "stop", tracked or not | The human owns the objective. |
| Denied action or missing consent | The prohibition binds the work it applies to. |
| Exhausted correction, native, or user limit | The budget for that work is spent. |
| A failure with no permitted route left | Only the affected work ends incomplete; independent authorized work continues. |
| Destructive action, publishing, another repository | Separate authorization is still required. |

A tracked task may end the turn pending while launched work is still running,
for a real human decision, or for the affected work stopped by denial, missing
consent, explicit user stop, or an exhausted limit. A failure without a
permitted route is reported as incomplete, not pending. These boundaries never
hold back independent authorized work. Waiting on launched work never licenses
abandoning runnable work or presenting an unverified outcome as final.

## Where the rule ships

| Surface | Carrier |
|---------|---------|
| ODD close (step 7) | `internal/assets/claude/orchestrator/rules/lsh-odd.md`, `### Steps` |
| What continues and what ends a turn | `internal/assets/claude/orchestrator/rules/lsh-orchestrator.md`, `### Finishing` |
| Unavailable verifier, proof that cannot be obtained, correction bounds | `internal/assets/claude/orchestrator/skills/lsh-verification.md` |
| Installed rules and skills | Each asset is the whole installed file; `internal/components/agentguidance/render.go` only fills its placeholders, and the behavior checklist and installed-contract tests of that package check the result. Installed copies are never hand-edited |

## Boundaries

- No blind final-text detection and no self-reprompt loop: a report does not
  restart the same pass hoping for a different wording.
- Missing proof is never a pass, and it is not a ban on verification: a required
  authorized check the existing budget still allows keeps running, with no new
  budget and no reset. An unavailable verifier is reported as unavailable, never
  retried indefinitely.
- Measured routing stays as it is: no new thresholds, writer reasons, budgets,
  or defaults are introduced by this rule.
- Genuinely exhausted limits, denied actions, and consent boundaries keep their
  existing authority; the continuity rule never reopens them.
- The generic "Needs your decision" terminal phrase is retired from the close
  step, from native checking, and from the verifier's correction bounds: blockers still open after the bounded correction leave the
  unit `status: partial`, naming any genuine human decision, while independent
  authorized work continues.
- Worker, setup, recheck, native, and user budgets stay separate; changed state
  earns a fresh check, not a budget reset.
- A worker keeps correcting a failing check while each attempt names a cause
  from the output and makes a change to address it. It stops with `status: partial`
  when the same cause fails again after a real fix and there is no new hypothesis,
  when passing would require weakening, skipping, or rewriting the check, or
  when the fix crosses an edit surface or an explicit limit. It returns the
  failing command and output, remaining work, missing proof, and diagnosed cause.
- That worker-local stop ends the cycle, not the unit. The orchestrator owns
  the next step: give a new `lsh-work` writer the diagnosis and a new
  hypothesis, because every change goes to a writer.
  Never repeat the attempt or reset the cycle in a new session. If no route
  remains, the unit is blocked while independent work continues. Ask the user
  only for a genuine human decision.
- RED construction is separate from fixing. A harness or setup error gets one
  self-fix; if the test still cannot reproduce the failure, return `status: partial`
  with the reproduction blocker and its evidence.

## Checklist

- [ ] The authorized next step ran instead of being announced.
- [ ] A pending child yielded the turn and resumed on completion, with no human input.
- [ ] An explicit stop ended the applicable work, including on small or untracked tasks.
- [ ] Any stop names the boundary it applies to and the decision the human owns.
- [ ] A decided denial or an exhausted limit kept the affected tracking pending without resuming it.
- [ ] A missing or unavailable check blocked the completion claim only.
- [ ] A required authorized check still ran inside its existing budget.
- [ ] No pass was invented and no blind retry loop started.
