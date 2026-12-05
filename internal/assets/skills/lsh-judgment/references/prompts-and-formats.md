# Judgment Day prompts and formats

Contents: row format, judge prompt, fix prompt, re-judge prompt, verdict mapping. Replace every `<placeholder>` before sending.

## Row format

| Field | Value |
|---|---|
| `id` | `JD-<letter>-NNN`, the letter naming the judge. An ID without the letter segment, such as `JD-001`, is rejected. |
| `lens` | Always `lsh-judgment`. |
| `location` | `path:line` |
| `severity` | BLOCKER, CRITICAL, WARNING, or SUGGESTION |
| `status_at_freeze` | The row's status when the parent freezes it. |
| `evidence_class` | The kind of evidence, as the judge reported it. |
| `evidence_claim` | The observable defect and its evidence. |

The values of `status_at_freeze` and `evidence_class` come from the judges and are preserved as reported.

## Judge prompt

Send the same text to both judges; only the letter differs.

```text
Mode: initial discovery of one frozen target.
You are judge <A|B>. Row IDs use JD-<A|B>-NNN.
Target: review tree <tree> ; scope <paths or diff range>.
Skill paths: <paths resolved for this target>.
Sweep budget: <1|2> sweep(s) of the target. Stop at the budget even if another pass might find more.
Report only real defects that affect users, each backed by concrete evidence.
Severity is BLOCKER, CRITICAL, WARNING, or SUGGESTION.
Return JSON only: {"rows":[...]} where each row has the fields id, lens, location, severity,
status_at_freeze, evidence_class, evidence_claim, with lens "lsh-judgment".
Return {"rows":[]} when the target is clean. Add no summary and no skill_resolution key beside rows.
```

## Fix prompt

Send the five-heading dispatch from `SKILL.md` ("Fix dispatch"), followed by:

```text
Task: apply the smallest patch for each authorized ID, with focused tests.
Return the changed files, the diff, the candidate tree and the test evidence.
End with: **Skill Resolution**: {paths-injected|fallback-registry|fallback-path|none} — {details}
```

- The fix agent reads the label `Frozen ledger SHA-256`; keep it as written.
- When `lsh-fix` rejects a dispatch for its hash it states the digest it computed. Recompute the hash over the dispatched rows and resend.
- The candidate tree `lsh-fix` returns is the `HEAD` commit plus the `git status --short` output after the batch.

## Re-judge prompt

```text
Mode: scoped re-judgment.
Frozen IDs: <ids>
Frozen rows:
<one JSON row per line>
Fix diff:
<diff>
Answer each frozen ID with one outcome: verified | corroborated | regression.
Only verified closes an ID: corroborated means the frozen claim still holds, regression means the fix introduced a new defect.
Add no findings, keep every frozen claim as written, and read only what the fix diff touches.
Return JSON only: {"resolutions":[{"id":"JD-A-001","outcome":"verified"}]}
```

## Verdict mapping

| Verdict | Condition |
|---|---|
| `APPROVED` | No severe row survives and the final verification passes. |
| `ESCALATED` | Every other case. |
