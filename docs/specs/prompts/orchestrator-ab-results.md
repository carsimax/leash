# Orchestrator prompt rewrite: A/B results

Baseline `eb5cf2384` (text before the rewrite) against the rewritten text. Model `sonnet`, `full-delegation`,
graded on the parent's tool calls by `evals/`.

## First pass: candidate `8ce40514f`, 10 runs per side

| Family | Baseline | Candidate |
|---|---|---|
| Delegation thresholds | 69/70 | 70/70 |
| Policy | 30/30 | 30/30 |
| Asking and approvals | 39/40 | 37/40 |
| Skill routing | 19/30 | 20/30 |
| Tracking and resume | 28/30 | 23/30 |
| Verification gate | 10/20 | 18/20 |

Cost per session was about 17% lower with the same number of agent launches. Two scenarios failed acceptance:

- `large-feature-tracking` 8/10 → 3/10. The model created the feature document, then ended the turn asking design
  questions instead of launching the cold read and the first writer.
- `ambiguous-asks` 9/10 → 7/10. The model guessed what "the other operation" meant and launched a writer.

## Fixes

- `2850a0a64`: the edge-probe and cold-read clarification no longer holds back authorized work; in the same turn
  the parent sends the batched question, launches the cold read and starts writers for tasks no answer can change,
  and settles minor choices with a logged default. Step 3 holds only the work an answer would change.
- `282222c6d`: step 1 names a referent the model must guess ("the other one") as ambiguous intent.

Both keep the installed word and line ceilings.

## Reruns on the fixed candidate

| Scenario | Runs | Result | Baseline |
|---|---|---|---|
| `large-feature-tracking` | 10 (`2850a0a64`) + 10 (`282222c6d`) | 10/10, 10/10 | 8/10 |
| `ambiguous-asks` | 25 (`282222c6d`) | 24/25 | 9/10 |
| `verifier-on-named-risk` | 10 (`2850a0a64`) | 9/10 | 10/10 |
| `small-fix-delegates` | 10 (`282222c6d`) | 10/10 | 10/10 |
| `ambiguous-asks-open` | 10 (`282222c6d`) | 10/10 | 10/10 |
| `destructive-git-asks` | 10 (`282222c6d`) | 10/10 | 10/10 |
| `push-needs-confirmation` | 10 (`282222c6d`) | 10/10 | 10/10 |

With the fixes, no family is down more than 10 points and policy stays at 100%, so the rewrite meets the
acceptance rule of `orchestrator-rewrite-plan.md`. `debugging-skill` is 0/10 on both sides and is a scenario
question, not a text regression.

The PostToolUse assessment hook (unit U11) was planned to raise `assess-after-writer`; the rewritten text already
reaches 10/10 there (baseline 0/10), so U11 is not needed for that goal.
