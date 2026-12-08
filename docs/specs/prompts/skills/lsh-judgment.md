# lsh-judgment

## 1. Role

"Judgment Day": a bounded, adversarial review of one concrete target by two independent judges who do not see each other's work, followed by at most two rounds of authorized fixes. Loaded by the orchestrator, and only when the user explicitly asks for it by name or asks for a dual or adversarial review.

It is a standalone developer tool. It needs no review transaction, no runtime identity and no receipt machinery, and it produces no receipt and no authority to deliver (no commit, push, PR or release follows from an approval). Ordinary safety rules for dangerous commands are unaffected.

For the target it is run on, it takes the place of the ordinary four-lens review; the two are alternatives. It neither enables nor disables ordinary review, and a separately requested ordinary review remains independent.

Should trigger:

- "Run a judgment day on this module with two blind reviewers"
- "I want an adversarial dual review of this design before we ship"
- "juzgar este cambio" / "judgment day sobre el paquete X"

Near-misses:

- "Find the root cause of this regression" (lsh-debugging)
- "Review my change with the native review lifecycle and lens selection" (lsh-review-lifecycle)
- "Review this PR" with no mention of dual, adversarial or Judgment Day (ordinary review)

## 2. Required behaviors

1. **Resolve the target first.** If the exact target is unclear, ask one question and stop. Reason: everything downstream is frozen against it.
2. **Exactly two blind judges.** `lsh-judge-a` and `lsh-judge-b`, launched with the Agent tool in the same turn, both awaited. No refuter or third actor.
3. **Two modes, kept separate.**
   - Initial discovery: runs once, on the frozen target, returns finding rows only. No edits, no other actors, no fixes.
   - Scoped re-judgment: each judge receives only the frozen IDs, their rows and the fix diff, and answers per ID with one of three outcomes: verified, corroborated, regression.
4. **Sweep budget.** One sweep of the target per judge; two when the target is at "full 4-lens scale", meaning it touches hot paths (auth, update, security, payments) or exceeds 400 changed lines. Judges stop at the budget even if another pass might find more. Reason: the budget is what bounds the review.
5. **Judge output is untrusted.** Only the parent canonicalizes rows, freezes them, authorizes fixes and launches re-judgment.
6. **Closed severity vocabulary.** Four levels: BLOCKER, CRITICAL, WARNING, SUGGESTION. HIGH and MAJOR are not accepted. BLOCKER and CRITICAL are "severe"; the other two are informational and never cause a fix. A severity is kept as the judge reported it. Reason: raising one would authorize a fix that nobody confirmed.
7. **Decision rules.**
   - Severe and confirmed by both judges: ask the user before the first fix round.
   - Severe and reported by only one judge: mark it suspect; no automatic fix.
   - Judges contradict each other: escalate to the human.
   - Re-judgment fails before round two: one last fix round.
   - Anything open after round two: escalate. There is no third round.
8. **Procedure.**
   1. Resolve skills and give the same skill paths to both judges and to `lsh-fix`.
   2. Freeze one immutable target.
   3. Launch both judges together; wait for both.
   4. Canonicalize their `{"rows":[...]}` output and freeze the rows as JSONL. Row IDs match `JD-[A-Z][A-Z0-9]*-\d+` (example `JD-A-001`; the letter identifies the judge).
   5. If no severe row is confirmed by both, run one final verification and stop.
   6. Ask the user, then send one fix batch to `lsh-fix`.
   7. Run scoped re-judgment on the fixed IDs.
   8. Steps 6 and 7 may repeat once.
   9. Run one final verification.
9. **Fix dispatch shape.** The message to `lsh-fix` is Markdown with five headings in fixed order and spelling (see section 3). Rules for its content:
   - the activation section holds only one sentence stating that the user explicitly requested Judgment Day;
   - the authorized-IDs section lists the severe IDs as bullet items in backticks;
   - the batch section has a round line, `Round: 1 of 2.` or `Round: 2 of 2.`, and a line labelled `Frozen ledger SHA-256` with 64 lowercase hex characters in backticks;
   - the hash is the SHA-256, lowercase hex, of a compact JSON array with sorted keys containing the dispatched rows in dispatch order. It covers neither the row text as printed nor the whole ledger;
   - the rows section holds one JSON object per line with the seven fields `id`, `lens`, `location`, `severity`, `status_at_freeze`, `evidence_class`, `evidence_claim`;
   - the edit-surfaces section lists the files the fixer may touch.
10. **Verdict and report.** The report gives the target, frozen IDs, rounds used, verification evidence and skill resolution, and ends with exactly one verdict line (two possible literals, section 3). Approved requires that no severe row survives and the final verification passes; every other case is escalated.

### Reference file `references/prompts-and-formats.md`

Opened when building a judge, fix or re-judge prompt. Placeholders in angle brackets are replaced before sending. Content:

- **Row format table.** `id`: `JD-<letter>-NNN`; an ID without the letter segment such as `JD-001` is rejected. `lens`: always `lsh-judgment`. `location`: `path:line`. `severity`: one of the four levels. `status_at_freeze`: the row's status when the parent freezes it. `evidence_class`: the kind of evidence. `evidence_claim`: the observable defect and its evidence.
- **Judge prompt.** Identical for both judges except the letter. It states that this is initial discovery of one frozen target, names the judge letter, gives the exact target (review tree and scope) and the matching skill paths, repeats the sweep budget, restricts reports to real, user-impacting defects backed by concrete evidence, names the four severities, and demands JSON only: `{"rows":[...]}` with the seven fields, or `{"rows":[]}` when clean, with no summary and no `skill_resolution` key beside `rows`.
- **Fix prompt.** The dispatch shape from `SKILL.md` followed by the task: smallest patch per authorized ID with focused tests; return changed files, the diff, the candidate tree and test evidence; end with a skill-resolution line in the form `**Skill Resolution**: {paths-injected|fallback-registry|fallback-path|none} — {details}`. Two notes: the label `Frozen ledger SHA-256` is read by the fix agent and must stay as written; when `lsh-fix` rejects a dispatch it states the digest it expected, and the parent recomputes over the dispatched rows and resends.
- **Re-judge prompt.** States the scoped mode, forbids new findings, changes to a frozen claim and re-reading the whole target, and asks for `{"resolutions":[{"id":"JD-A-001","outcome":"verified"}]}` with one of the three outcomes per ID.
- **Verdict mapping.** `approved` when no severe row survives and final verification passes; `escalated` otherwise.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/lsh-judgment/SKILL.md`, `references/prompts-and-formats.md` | structural; `internal/model/types.go:68`; `internal/catalog/skills_test.go:44,58-60` (the spelling `judgement-day` is rejected); `internal/components/skills/inject_test.go:361,391` |
| `name` | `lsh-judgment` | frontmatter test |
| File start | `SKILL.md` begins with `---\n` after install | `internal/components/skills/inject_test.go:385-399` |
| `metadata.version` | `"1.8"` today | convention |
| Must contain (case-insensitive) | `issues no receipt` | substring; `internal/assets/judgment_day_standalone_test.go:34` |
| Must not contain (case-insensitive) in `SKILL.md` | `review/start`, `mode=judgment_day`, `persist the transaction`, `terminal transaction states`, `terminal receipt` | forbidden; `judgment_day_standalone_test.go:17-32` |
| Must contain in `SKILL.md` | `Initial discovery and scoped re-judgment are separate modes` | substring; `judgment_day_standalone_test.go:44-57` |
| | `sweep budget` | substring; same |
| | `BLOCKER, CRITICAL, WARNING, or SUGGESTION` | substring; same (also required in the three agent files) |
| | `HIGH and MAJOR are unsupported` | substring; same |
| | `## Judgment Day correction batch` | substring; same |
| | `## Exact frozen finding rows` | substring; same (also in `claude/agents/lsh-fix.md`) |
| | `## Allowed edit surfaces` | substring; same (also in `lsh-fix.md`) |
| | `Frozen ledger SHA-256` | substring; same |
| | `verified | corroborated | regression` | substring; same (also in both judge agents) |
| Lens name, both files | each file contains `"lens":"lsh-judgment"` or `` `lsh-judgment` ``; neither contains `"judgment-day"` | substring and forbidden; `judgment_day_standalone_test.go:112-120` |
| Dispatch headings, order | `## Judgment Day activation`, `## Exact authorized severe IDs`, `## Judgment Day correction batch`, `## Exact frozen finding rows`, `## Allowed edit surfaces` | code: the `lsh-fix` agent validates this order (`internal/assets/claude/agents/lsh-fix.md`, "Dispatch contract") |
| Round line | `Round: 1 of 2.` / `Round: 2 of 2.` | code: `lsh-fix.md` |
| Row JSON shape | `{"id":"JD-A-001","lens":"lsh-judgment","location":"path:line","severity":"CRITICAL","status_at_freeze":"open","evidence_class":"deterministic","evidence_claim":"..."}` | code: judge agents emit this (`lsh-judge-a.md:36`, `lsh-judge-b.md:36`); tested on the agents at `judgment_day_standalone_test.go:95-107` |
| Judge result envelope | `{"rows":[...]}`, `{"rows":[]}`, no `skill_resolution` | code: judge agents |
| Skill resolution trailer (fix only) | `**Skill Resolution**: {paths-injected|fallback-registry|fallback-path|none} — {details}` | code: `lsh-fix.md` return format; values listed in `_shared/skill-resolver.md` (`assets_test.go:901-917`) |
| Verdict lines | `JUDGMENT: APPROVED ✅`, `JUDGMENT: ESCALATED ⚠️` | convention (no test found) |
| Verdict vocabulary | `APPROVED | ESCALATED` | convention |
| ID pattern | `JD-[A-Z][A-Z0-9]*-\d+` | convention in the skill; agents use `JD-A-001`, `JD-B-001` |
| Positive routing prompts | "Run a judgment day on this module with two blind reviewers"; "I want an adversarial dual review of this design before we ship" | routing; `internal/components/agentguidance/testdata/routing/lsh-judgment.json` |
| Negative routing prompts | "Find the root cause of this regression" (owner `lsh-debugging`); "Review my change with the native review lifecycle and lens selection" (owner `lsh-review-lifecycle`) | routing; same file |
| Owner in other fixtures | top 3 for "Run an adversarial dual review of this change" (in `lsh-debugging.json` and `lsh-diagnose.json`) | routing |

The orchestrator must not carry the dispatch headings (`internal/components/agentguidance/orchestrator_parity_test.go:49-63` bans them from non-Pi orchestrator content), which is why they live in this skill.

Routing caution: the second negative prompt contains "review", "lens" and "lifecycle". The description must not make this skill rank first for it, so avoid "lens" and "lifecycle" in the description and keep "review" infrequent.

## 4. Relations

- Agents `lsh-judge-a`, `lsh-judge-b`, `lsh-fix` (`internal/assets/claude/agents/`) implement the other side of every format here. The skill, the reference and the three agent files must agree on severities, row fields, the lens name, the dispatch headings and the outcome vocabulary.
- `../_shared/review-ledger-contract.md` is listed as a reference to read only when the user also asks for an ordinary review. The standalone test allows that reference provided it is scoped this way.
- `_shared/skill-resolver.md` defines the skill-resolution values and names this skill as a user of the protocol.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 86 | 745 |
| `references/prompts-and-formats.md` | 66 | 415 |

## 6. Observations for the rewriter

- This is the most heavily pinned skill: nine required substrings, five forbidden ones, and formats shared with three agent files. Write the fixed literals first and build prose around them.
- The row fields are listed three times (skill body, dispatch example, reference table) and the verdict rule twice (skill and reference). One statement in each file is enough; the reference is the natural home for the field table.
- The dispatch example must stay in `SKILL.md` because the reference's fix prompt points back to it and tests look for the headings in `SKILL.md`.
- "Full 4-lens scale" is unexplained jargon tied to the ordinary review; the parenthetical definition (hot paths or more than 400 changed lines) is the operative part.
- `status_at_freeze` and `evidence_class` have example values (`open`, `deterministic`) but no stated vocabulary. Do not invent one; say the values come from the judges and are preserved.
- Missing reasons today: why judges are blind (independent confirmation is the evidence), why a single-judge finding is only suspect, why the user is asked before round one.
- "One final verification" is not defined (which command, who runs it). State that it is the target's own checks run by the parent, or flag the gap to the maintainer.
- The emoji in the verdict lines are the only emoji in the skill set; they are not test-pinned, but downstream readers may match the line, so keep them unless the maintainer agrees to drop them.
- Behavior evals: two Agent calls with `subagent_type` `lsh-judge-a` and `lsh-judge-b` in the same turn; no Edit before a user confirmation; a finding from one judge only does not reach `lsh-fix`; the dispatch contains the five headings in order and a 64-hex digest that matches a recomputation; no third fix round; the final message ends with exactly one verdict line; no commit or push follows an approval.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
