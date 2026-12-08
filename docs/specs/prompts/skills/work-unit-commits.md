# work-unit-commits

## 1. Role

Decides what belongs in each commit (and, by extension, each PR) so that every commit is a self-contained, reviewable, revertible unit. Loaded by the orchestrator when it commits ODD work units, or by any agent before committing, when splitting a large change, or when planning slices for a feature. It also exists as a repository maintainer skill at the repo root.

It is deliberately not triggered by implementation work in general; a test forbids the description from triggering on bare "implementation".

Should trigger:

- "How should I split my work into commits that keep tests and docs with the code?"
- "Plan commit splitting so every commit is a reviewable work unit"
- "Plan how to group my edits into commits with their tests and docs"
- "Before I commit, what should go together?"

Near-misses:

- "My PR is too large, split it into a chain of stacked PRs" (chained-pr)
- "Why does this test fail? Find the root cause" (lsh-debugging)
- "Implement the parser" (plain implementation)
- "Write a commit message for this diff" (message wording only; the commit-format rule covers it)

## 2. Required behaviors

1. **Commit by purpose.** A work unit is one purpose that works by itself. Commits are not grouped by file type (all tests in one commit, all docs in another).
2. **Tests and docs travel with their code.** Reason: each commit can then be reviewed and reverted as a whole.
3. **Commits form a readable sequence.** Each one is fit to become a PR.
4. **Workload guard.** When the change grows beyond 400 authored changed lines, the active `delivery_strategy` decides what happens (behavior 8).
5. **The budget is for slicing, not for compressing code.** Slice to fit about 400 authored changed lines; keep comments, docs, tests and readable code.
6. **Pre-commit checklist.** Before each commit the agent confirms eight things: one purpose; the repository works with only this commit applied; tests and docs are included; the focused test command and its result are recorded; the runtime harness command and its result are recorded, or an explicit `N/A`; the rollback boundary names the files and the behavior covered; reverting removes nothing unrelated; the message describes the outcome, not a file list.
7. **From commits to PRs.** Plan commits as units first; keep a running count of authored changed lines; near 400, group commits into slices that each work alone; promote each slice into one PR of a chain, using `chained-pr` for the menu and diagrams.
8. **Delivery by strategy.** Up to about 400 authored changed lines: one PR. Above:

   | `delivery_strategy` | Behavior |
   |---|---|
   | `ask-on-risk` | ask the user once which strategy to use |
   | `auto-chain` | use the cached chain choice |
   | `single-pr` | follow the destination's size policy; choosing it does not accept a size exception |
   | `exception-ok` | record the accepted exception |

9. **Risk does not select the strategy**, but a unit touching a high-risk item gets a commit of its own.
10. **`size:exception`** is a target-repository policy; the label is added only where that policy uses it, and maintainer acceptance is separate.
11. **One honest slicing pass.** If nothing cohesive fits, keep the best split and report the line count and why.
12. **Unit properties.** A clear start and finish, its own verification, a rollback that removes nothing unrelated.
13. **Relation to ODD features.** Slices of about 400 authored lines hold whole tasks; the last slice closes the feature; a unit whose Risk line names a high-risk item gets its own commit; the native review candidate is that commit, or its PR slice when review is deferred, measured from the previous reviewed boundary; the running count feeds the delivery-strategy decision; the feature document records the commit for each task and the slice boundaries.
14. **Examples of a good split.** A commit that adds a domain model together with its tests under a conventional message such as `feat(auth): ...`; a migration with its code and docs in one commit and the UI that uses them in a later one.
15. **Inspection commands.** `git diff --stat`, `git diff --cached --stat`, `git log --oneline -5`.

No reference files.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/work-unit-commits/SKILL.md` and root `skills/work-unit-commits/SKILL.md` | structural; `internal/model/types.go:72`; install paths asserted in `internal/cli/run_component_paths_test.go:371-422`, `internal/cli/run_integration_test.go:940-959` |
| Root copy | Only the description line is compared, but keep both files byte-identical | substring on both files; `internal/assets/skill_text_parity_test.go:21-34` |
| `name` | `work-unit-commits` | frontmatter test |
| Description line, exact, followed by a newline | `description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and docs with code."` | substring (whole line) in embedded and root; `skill_text_parity_test.go:22-28` |
| Must not contain (both copies) | `Trigger: implementation` | forbidden; `skill_text_parity_test.go:30-32` |
| Must contain | `to fit the review budget (about 400 authored changed lines)` | substring; `skill_text_parity_test.go:10-14` |
| Must not contain | `review_budget_lines` | forbidden; `skill_text_parity_test.go:15-17` |
| Must contain | `## Delivery And Budget` | substring; `skill_text_parity_test.go:79-93` |
| | `Delivery workload guard` | substring; same |
| | `` `ask-on-risk` ``, `` `auto-chain` ``, `` `single-pr` ``, `` `exception-ok` `` (each with backticks) | substring; same |
| Must contain | `## PR Relationship`, `## ODD Relationship`, `400`, `Budget is not code-golf` | substring; `internal/assets/assets_test.go:498-514` |
| Must not contain (case-insensitive) | `sdd-tasks`, `sdd relationship`, `review ledger contract`, `openspec/changes/`, `sdd/{change-name}/review-ledger` | forbidden; `assets_test.go:499-506` |
| Positive routing prompts | "How should I split my work into commits that keep tests and docs with the code?"; "Plan commit splitting so every commit is a reviewable work unit" | routing; `internal/components/agentguidance/testdata/routing/work-unit-commits.json` |
| Negative routing prompts | "My PR is too large, split it into a chain of stacked PRs" (owner `chained-pr`); "Why does this test fail? Find the root cause" (owner `lsh-debugging`) | routing; same file |
| Owner in other fixtures | top 3 for "Plan how to group my edits into commits with their tests and docs" (chained-pr) | routing |

Because the description is pinned in full, routing behavior for this skill is fixed; other skills must avoid colliding with it.

Section headings today do not follow the six-section style-guide order (they are: When to Use, Critical Rules, Work Unit Checklist, Split Examples, PR Relationship, Delivery And Budget, ODD Relationship, Commands). No test requires the style-guide order here, and three of the existing headings are pinned.

## 4. Relations

- Refers to `chained-pr` for the oversized-delivery menu and diagrams, and shares its strategy tokens.
- Mirrors the commit rule in the orchestrator's ODD protocol (slices of about 400 authored changed lines, own commit for a high-risk unit) and the delivery line in `internal/components/agentguidance/routing.go:207`, which tells the orchestrator to resolve this skill by registry name before planning any PR.
- Listed in the repo `CLAUDE.md` skill table (root copy).

## 5. Size today

`SKILL.md`: 74 lines, 585 words (embedded and root identical).

## 6. Observations for the rewriter

- Repetition: the 400-line budget appears in five places; the own-commit rule for high-risk units appears twice; the `size:exception` and "one honest pass" rules duplicate `chained-pr`. Keep the budget where the pinned substring sits and refer to it elsewhere.
- Checklist items 6 and 7 (rollback boundary, reasonable rollback) and the "unit properties" bullet say the same thing three times.
- "Runtime harness command" is not explained; it means a run against the real program or agent runtime as opposed to unit tests. Explain it or give the `N/A` condition.
- "Cached chain choice" has the same storage gap as in `chained-pr`.
- The ODD section assumes knowledge of Risk lines, the native review candidate and the feature document. It is useful only inside leash's ODD flow; mark it as applying when a feature document exists.
- `ask-on-risk` here asks "which strategy to use", while `chained-pr` presents a three-option menu; the two should describe the same single question.
- The pinned phrase "Budget is not code-golf" is an idiom; keep the literal and follow it with a plain explanation.
- Behavior evals: given a diff mixing a feature, its tests, an unrelated refactor and docs, the proposed plan puts tests and docs with the feature and the refactor in a separate commit; no proposed commit is "all tests"; each planned commit lists a verification command; at 600 authored lines with `ask-on-risk`, exactly one question is asked; with `single-pr`, the agent does not claim an exception was accepted.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skill_text_parity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/cli/run_integration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
