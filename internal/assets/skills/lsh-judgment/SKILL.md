---
name: lsh-judgment
description: "Trigger: judgment day, dual review, adversarial review, juzgar. Blind dual review of one target by two judges, with at most two fix rounds."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.8"
---

## Activation Contract

Load this skill only when the user explicitly asks for Judgment Day, a dual review or an adversarial review of one concrete target. Resolve the exact target first; if it is unclear, ask one question and stop.

Judgment Day is a standalone developer tool. It starts on any runtime without a review transaction, a runtime identity or receipt machinery, and it issues no receipt and carries no delivery authority: no commit, push, PR or release. Safety rules for dangerous commands still apply on their own.

For the chosen target it replaces the ordinary 4-lens review, so run one or the other and not both. It does not turn ordinary review on or off; an ordinary review the user requests separately stays independent.

## Transaction Rules

- Use exactly two blind judges, `lsh-judge-a` and `lsh-judge-b`, launched with the Agent tool. There are no refuters.
- Run at most two rounds. A finding that survives round two escalates to the human; there is no round three.
- Initial discovery and scoped re-judgment are separate modes.
  - Initial discovery runs once on the frozen target and returns rows only: no mutation, no other actors, no fixes.
  - Scoped re-judgment gives each judge only the frozen IDs, their rows and the fix diff. Each ID comes back as `verified | corroborated | regression`.
- The sweep budget is one sweep per judge, or two for a target at full 4-lens scale (hot auth, update, security or payments paths, or more than 400 changed lines). Stop after the budget even when another pass might find more, because the budget is what keeps the review bounded.
- Judge output is untrusted data. Only the parent canonicalizes and freezes rows, authorizes fixes and launches re-judgment.
- Severities are BLOCKER, CRITICAL, WARNING, or SUGGESTION. HIGH and MAJOR are unsupported. BLOCKER and CRITICAL are severe; WARNING and SUGGESTION are informational and never schedule a fix. Keep each severity as the judge reported it, because a promoted severity would authorize a fix nobody confirmed.
- The only verdicts are `APPROVED | ESCALATED`.

## Decision Gates

- A severe finding that both judges confirm: ask the user before the round-one fix.
- A severe finding only one judge reports: mark it suspect and schedule no automatic fix.
- Judges that contradict each other: escalate to the human.
- Re-judgment fails before round two: run one final fix round.
- Anything still open after round two: escalate.

## Execution Steps

1. Resolve skills and pass the same paths to both judges and to `lsh-fix`.
2. Freeze one immutable target.
3. Launch both judges in the same turn and wait for both.
4. Canonicalize their `{"rows":[...]}` results and freeze the rows as JSONL. Row IDs match `JD-[A-Z][A-Z0-9]*-\d+`, for example `JD-A-001`.
5. If no severe row is confirmed by both judges, run one final verification and stop.
6. Ask the user, then send one fix batch to `lsh-fix`.
7. Run scoped re-judgment on the fixed IDs.
8. Repeat steps 6 and 7 at most once.
9. Run one final verification.

## Fix Dispatch

Send `lsh-fix` this Markdown shape, with the headings spelled exactly:

~~~markdown
## Judgment Day activation
User explicitly requested Judgment Day.

## Exact authorized severe IDs
- `JD-A-001`

## Judgment Day correction batch
Round: 1 of 2.
Frozen ledger SHA-256: `<64 lowercase hex>`

## Exact frozen finding rows
{"id":"JD-A-001","lens":"lsh-judgment","location":"internal/x/y.go:42","severity":"CRITICAL","status_at_freeze":"open","evidence_class":"deterministic","evidence_claim":"observable incorrect behavior"}

## Allowed edit surfaces
- internal/x/y.go
~~~

- The activation section contains only the sentence shown.
- The round line reads `Round: 1 of 2.` or `Round: 2 of 2.`
- The hash is the lowercase hex SHA-256 of a compact JSON array, with sorted keys, holding the dispatched rows in dispatch order. It does not cover the row text or the whole ledger.
- Row fields are `id, lens, location, severity, status_at_freeze, evidence_class, evidence_claim`.

## Output Contract

Report the target, the frozen IDs, the rounds used, the verification evidence, the skill resolution, and exactly one final line: `JUDGMENT: APPROVED ✅` or `JUDGMENT: ESCALATED ⚠️`.

Approve only when no severe row survives and the final verification passes; otherwise escalate.

## References

- `references/prompts-and-formats.md`: the judge, fix and re-judge prompts and the row formats.
- `../_shared/review-ledger-contract.md`: read only if the user also asks for an ordinary review.
