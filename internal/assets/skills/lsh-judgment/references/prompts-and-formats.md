# Judgment Day prompts and formats

Read this when you build a judge, fix or re-judge prompt for `lsh-judgment`. Replace each placeholder in angle brackets before you send the prompt.

## Row format

A row is one JSON object with these seven fields:

| Field | Value |
|---|---|
| `id` | `JD-<letter>-NNN`, for example `JD-A-001`. The letter names the judge. `JD-001` is rejected because the lens-letter segment is required. |
| `lens` | `lsh-judgment` |
| `location` | `path:line` |
| `severity` | BLOCKER, CRITICAL, WARNING, or SUGGESTION |
| `status_at_freeze` | status of the row when the parent freezes it |
| `evidence_class` | kind of evidence behind the claim |
| `evidence_claim` | the observable defect and the evidence for it |

## Judge prompt

Send the same prompt to `lsh-judge-a` and `lsh-judge-b`, changing only the letter.

~~~markdown
Initial discovery of one frozen target. You are judge <letter>.

Target: <exact initial review tree and scope>
Skills: <matching SKILL.md paths>

Sweep the whole target within the sweep budget: one sweep, or two when the target is at full 4-lens scale (hot auth, update, security or payments paths, or more than 400 changed lines).
Report only real, user-impacting defects that you can back with concrete evidence.
Use the severities BLOCKER, CRITICAL, WARNING, or SUGGESTION.

Return only this JSON, with `{"rows":[]}` when the target is clean:

{"rows":[{"id":"JD-<letter>-001","lens":"lsh-judgment","location":"path:line","severity":"CRITICAL","status_at_freeze":"open","evidence_class":"deterministic","evidence_claim":"observable incorrect behavior and its evidence"}]}

Add no summary and no `skill_resolution` beside `rows`.
~~~

## Fix prompt

Build it from the dispatch shape in `SKILL.md` (`## Judgment Day activation`, `## Exact authorized severe IDs`, `## Judgment Day correction batch`, `## Exact frozen finding rows`, `## Allowed edit surfaces`), then add the task:

~~~markdown
Apply the smallest patch that fixes each authorized ID, with focused tests.
Return the changed files, the diff, the candidate tree and the test evidence.
End with: **Skill Resolution**: {paths-injected|fallback-registry|fallback-path|none} — {details}
~~~

- The label `Frozen ledger SHA-256` is read by the fix agent; keep it as written.
- If `lsh-fix` rejects the dispatch, it states the digest it expected. Recompute the digest over the dispatched rows and resend.

## Re-judge prompt

~~~markdown
Scoped re-judgment. You receive only the frozen IDs, their frozen rows and the fix diff.
Do not add findings, change a frozen claim or re-read the full target.
Return, for each ID, one outcome from `verified | corroborated | regression`:

{"resolutions":[{"id":"JD-A-001","outcome":"verified"}]}
~~~

## Verdict mapping

- `approved`: no severe row survives and the final verification passes.
- `escalated`: any other case.
