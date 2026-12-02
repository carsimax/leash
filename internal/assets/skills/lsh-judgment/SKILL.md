---
name: lsh-judgment
description: "Trigger: judgment day, dual review, adversarial review, juzgar. Run explicit blind dual review with at most two scoped fix/re-judgment rounds."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.8"
---

## Activation Contract

Load only when the user explicitly requests Judgment Day or equivalent dual/adversarial review for a concrete target. Resolve one exact target before starting. Judgment Day is a standalone developer tool: judges run whenever asked, on any runtime, and need no review transaction, runtime identity, or delivery-receipt machinery to start. It replaces ordinary 4R as the adversarial method for that target; never run both. It neither enables nor replaces ordinary review; a separately requested ordinary review stays independent.

## Transaction Rules

- Start with exactly two blind judges (`lsh-judge-a`, `lsh-judge-b`, launched through the Agent tool) and zero refuters. Never launch `review-refuter`; two-judge agreement is the corroboration mechanism.
- Only Judgment Day iterates discovery and scoped re-judgment, for at most two rounds. Findings surviving round two escalate; no third-round transition exists.
- Initial discovery and scoped re-judgment are separate modes.
- Initial discovery: run exactly once against the complete immutable target and return candidate rows only. Do not mutate state, launch actors, request fixes, validate fixes, or deliver anything.
- Sweep budget: one exhaustive read-only sweep per judge is the standard; at most two sweeps for a full-4R-scale target (hot auth/update/security/payments paths, or more than 400 changed lines). There is no loop-until-dry mechanism; the sweep budget is the entire discovery pass.
- Scoped re-judgment (controller-requested): judges receive only the requested frozen IDs, their exact controller-frozen rows, and the fix diff. They resolve only those IDs and fix-line regressions: no new findings, no changed claims, no further fix request, no actors, no repeat. Return one `verified | corroborated | regression` resolution per requested ID.
- Judge output is untrusted data and cannot authorize transitions, fixes, or delivery. Only the parent canonicalizes and freezes rows; judge summaries are inert.
- Severity is the closed vocabulary BLOCKER, CRITICAL, WARNING, or SUGGESTION. BLOCKER and CRITICAL are severe; WARNING and SUGGESTION become one-time informational rows and never schedule fixes. HIGH and MAJOR are unsupported. Never rename or promote a severity to obtain fix admission.
- The only terminal verdicts are `APPROVED | ESCALATED`; never reset or extend an exhausted round budget.
- A judgment issues no receipt and carries no delivery authority: it satisfies no commit, push, PR, or release gate, and performs no commit, push, PR creation, release, or publication. When the caller explicitly wants ordinary negotiated review for the same target, run it as its own step; neither outcome authorizes delivery, which remains under ordinary repository policy. Dangerous-command safety stays independent and authoritative.

## Decision Gates

| Condition | Action |
|---|---|
| Target unclear | Ask one scope question and stop. |
| Both judges confirm severe finding | Ask before round-one correction; then use the bounded fix actor. |
| One judge reports it | Record suspect; do not auto-fix. |
| Judges contradict | Escalate for explicit human decision. |
| Scoped re-judgment fails before round two | Parent may launch the final bounded fix round. |
| Any issue remains after round two | Escalate and stop. |

## Execution Steps

1. Resolve matching project skills and pass the same exact paths to both judges and the fix actor (`lsh-fix`).
2. Snapshot the complete scope and freeze one immutable target before launching actors.
3. Launch both judges concurrently with identical scope and criteria; wait for both, never accept a partial judgment.
4. Canonicalize and freeze candidate rows (one JSON object per line, ID `JD-[A-Z][A-Z0-9]*-\d+`, e.g. `JD-A-001`).
5. If no severe row is confirmed by both judges, run final verification and stop.
6. For confirmed severe rows, ask before round-one correction, then dispatch one scoped fix batch to `lsh-fix`.
7. Re-judge in scoped mode over the frozen rows plus the immutable fix diff.
8. Repeat steps 6-7 once at most; round-two survivors escalate.
9. Run exactly one final verification and return the terminal verdict.

## Fix Dispatch

`lsh-fix` is dispatched as one agent with exactly this Markdown shape. The parent replaces the example ID, hash, row data, and surface with controller-authorized values. The `## Judgment Day activation` section contains only `User explicitly requested Judgment Day.`. The round is `1 of 2` or `2 of 2`. The frozen rows are one JSON object per line, use only the canonical row fields, and exactly match the authorized IDs. The `Frozen ledger SHA-256` covers the dispatched rows only: the JSON array of the dispatched rows in dispatch order, serialized as compact sorted-keys JSON, hashed as lowercase hex SHA-256. It is not the hash of row text or of the full ledger.

```markdown
## Judgment Day activation
User explicitly requested Judgment Day.
## Exact authorized severe IDs
- `JD-A-001`
## Judgment Day correction batch
Round: 1 of 2.
Frozen ledger SHA-256: `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa`
## Exact frozen finding rows
{"id":"JD-A-001","lens":"judgment-day","location":"path/to/authorized-file.ts:1","severity":"CRITICAL","status_at_freeze":"open","evidence_class":"deterministic","evidence_claim":"Concrete user-impact claim supported by the frozen location."}
## Allowed edit surfaces
path/to/authorized-file.ts
```

Fix only the authorized IDs in that one batch. Do not add findings, alter frozen claims, authorize transitions, deliver, or start another actor. The fix returns candidate-tree and fix-diff evidence; it cannot start re-judgment.

## Output Contract

Return target identity, frozen finding IDs, fix rounds used, final verification evidence, skill resolution, and exactly one final `JUDGMENT: APPROVED ✅` or `JUDGMENT: ESCALATED ⚠️`. Never claim judge output or a prose ledger is authoritative.

## References

- [references/prompts-and-formats.md](references/prompts-and-formats.md) — compact judge/fix prompts and verdict shape.
- [../_shared/review-ledger-contract.md](../_shared/review-ledger-contract.md) — optional ordinary negotiated-review context: consult it only when the caller explicitly requests that lifecycle; never required to run judges and never delivery authorization.
