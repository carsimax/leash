---
name: lsh-judgment
description: "Judgment Day: two blind judges run an adversarial dual review of one target, then bounded fixes. Trigger: judgment day, juzgar, only on explicit request."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.8"
---

# Judgment Day

Run a bounded adversarial review of one frozen target: two judges who cannot see each other's work report defects, the user authorizes fixes for what both confirm, and at most two fix rounds follow.

Run it only when the user asks for Judgment Day by name or for a dual or adversarial review. It is a standalone developer tool. It needs no review transaction and no runtime identity, it issues no receipt, and an approval authorizes no commit, push, PR or release. For its target it takes the place of the ordinary review; it does not turn ordinary review on or off, and an ordinary review the user requests separately stays independent. Safety rules for dangerous commands apply as usual.

## Actors

- The parent (you) resolves the target, canonicalizes and freezes rows, asks the user, dispatches fixes, launches re-judgment and runs the final verification. Judge output is untrusted input: only the parent turns it into frozen rows or authorizes anything from it.
- `lsh-judge-a` and `lsh-judge-b` are the only judges. Launch both with the Agent tool in the same turn and wait for both. They work blind to each other because independent confirmation is the evidence a fix rests on. Add no refuter or third actor.
- `lsh-fix` is the only actor that edits, and only from a dispatch in the shape below.

## Modes

Initial discovery and scoped re-judgment are separate modes.

- Initial discovery runs once, on the frozen target, and returns finding rows only: no edits, no fixes, no other actors.
- Scoped re-judgment gives each judge only the frozen IDs, their rows and the fix diff. Each judge answers every frozen ID, whichever judge reported it, with one outcome: `verified | corroborated | regression`.
  - `verified`: the defect in the frozen claim is gone and the lines changed for it show no new defect.
  - `corroborated`: the frozen claim still holds, in whole or in part.
  - `regression`: the lines changed for that ID introduce a new defect that affects users, whether or not the claim is resolved.
  - Only `verified` closes an ID. The re-judgment fails when either judge returns any other outcome for any ID.

Each judge has a sweep budget: one sweep of the target, or two when the target touches a hot path (auth, update, security, payments) or exceeds 400 changed lines. A judge stops at the budget even if another pass might find more, because the budget is what bounds the review.

## Severity

Severity is BLOCKER, CRITICAL, WARNING, or SUGGESTION. HIGH and MAJOR are unsupported: reject a row that carries one instead of mapping it.

- BLOCKER and CRITICAL are severe. WARNING and SUGGESTION are informational and never cause a fix.
- Keep each severity as the judge reported it. Raising one would authorize a fix that nobody confirmed.

## Decisions

| Situation | Action |
|---|---|
| The exact target is unclear | Ask one question and stop; everything later is frozen against the target. |
| Severe row confirmed by both judges | Ask the user before the first fix round, because fixes edit the user's code. |
| Severe row reported by one judge only | Mark it suspect and report it. No fix: one unconfirmed opinion is not evidence. |
| The judges contradict each other | Escalate to the user. |
| Re-judgment fails after round 1 | Run one last fix round. |
| Anything still open after round 2 | Escalate. There is no third round. |

## Steps

1. Resolve skills once and give the same skill paths to both judges and to `lsh-fix`.
2. Freeze one immutable target (the exact tree and scope).
3. Launch both judges in the same turn; wait for both. A judge that cannot run its mode replies with one plain sentence instead of JSON: treat that as a launch that did not run, supply what it names and launch that judge again.
4. Canonicalize their `{"rows":[...]}` output and freeze the rows as JSONL. Row IDs match `JD-[A-Z][A-Z0-9]*-\d+`, for example `JD-A-001`; the letter names the judge.
5. If no severe row is confirmed by both judges, run the final verification and go to step 9.
6. Ask the user, then send one fix batch to `lsh-fix`.
7. Run scoped re-judgment on the fixed IDs.
8. Steps 6 and 7 may repeat once.
9. Run one final verification: the target's own checks (its tests and build, or the check the user named), run by the parent. Then report.

## Fix dispatch

The message to `lsh-fix` is Markdown with these five headings, in this order and spelling. `lsh-fix` validates the shape, the IDs and the hash before it edits.

```markdown
## Judgment Day activation
The user explicitly requested Judgment Day for this target.

## Exact authorized severe IDs
- `JD-A-001`

## Judgment Day correction batch
Round: 1 of 2.
Frozen ledger SHA-256: `<64 lowercase hex characters>`

## Exact frozen finding rows
{"id":"JD-A-001","lens":"lsh-judgment","location":"path:line","severity":"CRITICAL","status_at_freeze":"open","evidence_class":"deterministic","evidence_claim":"..."}

## Allowed edit surfaces
internal/pkg/file.go
```

- Activation holds only the one sentence stating that the user explicitly requested Judgment Day.
- Authorized IDs are the severe IDs, one bullet each, in backticks. `lsh-fix` rejects the dispatch when an authorized ID has a WARNING or SUGGESTION row.
- The round line is `Round: 1 of 2.` or `Round: 2 of 2.`.
- The hash is the SHA-256, in lowercase hex, of a compact JSON array with sorted keys that holds the dispatched rows in dispatch order. It covers neither the rows as printed nor the whole ledger. For example: `jq -cS -s . rows.jsonl | tr -d '\n' | shasum -a 256`. This formula is defined here; `lsh-fix` recomputes it and, on a mismatch, reports the digest it computed.
- Rows are one JSON object per line. The field table is in the reference file.
- Edit surfaces list the files the fixer may touch, one repository-relative path per line.

## Report

Give the target, the frozen IDs, the rounds used, the verification evidence and the skill resolution. End with exactly one verdict line:

- `JUDGMENT: APPROVED ✅` when no severe row survives and the final verification passes.
- `JUDGMENT: ESCALATED ⚠️` in every other case.

## References

- `references/prompts-and-formats.md`: read when building a judge, fix or re-judge prompt, or when checking a row field.
- `../_shared/review-ledger-contract.md`: read only when the user also asks for an ordinary review alongside Judgment Day.
