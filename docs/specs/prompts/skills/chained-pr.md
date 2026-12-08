# chained-pr

## 1. Role

Decides how a change that is too large for one comfortable review gets delivered: as a chain of dependent pull requests, or as one PR by explicit choice. Loaded by the orchestrator when planning delivery, or by any agent preparing PRs. The reviewer's attention is the resource it protects.

Load it when:

- a planned PR may exceed 400 changed lines;
- an ODD feature's forecast, or the running count of authored changed lines accumulated from its work-unit commits, passes about 400;
- the user asks for chained or stacked PRs, review slices, or a lighter load on reviewers.

The 400-line number applied to a single task is advisory only. The split question arises for the PR that will actually be published, not for each task.

Do not load it for deciding what goes into each commit (`work-unit-commits`), for a PR at or under 400 lines, or for writing the PR prose (`cognitive-doc-design`).

Should trigger:

- "My pull request is over 400 lines and reviewers will drown, how do I split it into stacked PRs?"
- "Break this huge change into a chain of smaller PRs so each one is easy to review"
- "Split my pull request into smaller reviewable slices"
- "My PR is too large, split it into a chain of stacked PRs"

Near-misses:

- "Plan how to group my edits into commits with their tests and docs" (work-unit-commits)
- "Write unit tests for the parser" (go-testing)
- "Open a PR for this 80-line fix" (no size problem)

## 2. Required behaviors

1. **Recommend slicing above the budget and let the user choose.** Above 400 changed lines (additions plus deletions) the agent recommends slicing, presents the three-option menu, and follows the user's choice within the size policy of the destination repository.
2. **The menu.** Exactly three options, in this order, with the question and labels in the user's language and the machine tokens left untranslated:
   1. a chain built on a feature (tracker) branch, token `chain_strategy=feature-branch-chain`;
   2. a chain stacked onto the verified default branch, token `chain_strategy=stacked-to-main`;
   3. one single PR, presented as the least recommended, token `delivery_strategy=single-pr`.
3. **What the menu does not do.** Option 3 clears any cached chain choice and stops further chain prompts; it is not a chain strategy and does not imply `exception-ok`. "Least recommended" is relative to this menu only; a focused PR within budget never sees the menu. Picking any option authorizes no push, no PR creation and no merge, and changes neither review mode nor consent.
4. **`size:exception` is a policy of the target repository.** It is not a label every repository requires. The agent requests, creates or applies it only where the destination's policy uses it. Acceptance by a maintainer and authorization to use a protected label are separate steps that a menu choice does not grant.
5. **Budget shapes slicing, not code.** Comments, blank lines, docs, tests and readable code stay. Reason: a slice that fits only because those were deleted costs the reviewer more.
6. **One honest slicing attempt.** If no cohesive split fits the budget, keep the best split and report its line count and the reasoning.
7. **Review time target.** About 60 minutes or less per PR.
8. **Chain PR contents.** Each PR in a chain is one deliverable work unit with its tests and docs, and states where it starts, where it ends, what it depends on, what follows it, and what is out of scope. Each child PR carries a dependency diagram marking the current PR with `📍`.
9. **Feature-branch chain mechanics.** A draft tracker PR exists and stays unmerged until the end. Child 1 targets the tracker branch; every later child targets its parent.
10. **Polluted diff means wrong base.** If a PR's diff shows changes that belong to another PR, retarget or rebase it.
11. **One strategy per chain.** Reason: mixing strategies breaks the diagrams and the merge order.
12. **Verify the default branch before creating anything.** The token `stacked-to-main` is historical; it applies to whatever the default branch is named.
13. **A chosen single PR may hold several coherent work-unit commits.**
14. **Gate by active delivery strategy.**

    | Strategy | Behavior |
    |---|---|
    | `ask-on-risk` | ask once, before the next work-unit commit |
    | `auto-chain` | ask only if no chain choice is cached |
    | `single-pr` | follow the destination's policy without asking |
    | `exception-ok` | record the accepted exception; use the label only where policy applies |
    | generated or vendored diff that cannot be split | report the overage |

15. **Procedure.** Estimate changed lines; apply the gate; verify the default branch; on chain paths only, add the Chain Context block to each PR body; verify each PR (CI green, rollback possible, clean diff); keep the tracker in draft until the chain is fully integrated.
16. **Report.** Chosen strategy, review budget as additions plus deletions, scope, verification plan, exception rationale if any. For a chain also: PR order, the current PR's boundary, the diagram. A single PR has no tracker, no diagram and no Chain Context.

### Reference file `references/chaining-details.md`

Opened once a chain strategy has been chosen and diagrams, the PR body block or commands are needed. The decision rules stay in `SKILL.md`. It starts with a short contents line. Content:

- **Comparison of the three options** across mapping, speed, rollback, risk and complexity:
  - feature-branch chain: the tracker branch holds the integrated feature; slower because children merge into the tracker first; roll back one child or drop the tracker; lowest risk to the default branch; medium complexity;
  - stacked to the default branch: each PR lands on the default branch in order; fastest; roll back by reverting the latest PRs in reverse order; highest risk because partial chains reach the default branch; medium to high complexity;
  - one single PR: one PR with several work-unit commits; quick to open and slow to review; rollback reverts the whole PR; risk is reviewer overload; low complexity.
- **Strategy notes.** One strategy for the whole chain; `stacked-to-main` is historical and the placeholder `<default branch>` is replaced by the verified name; a single PR clears the chain choice, needs no tracker, diagram or Chain Context, and never selects `exception-ok` on the user's behalf.
- **Feature-branch chain.** A tree diagram (tracker branch with three children named for core, shared and slice) and five steps: create the tracker from the verified default branch and open a draft tracker PR; branch child 1 from the tracker, targeting it; branch each later child from its parent, targeting the parent; merge children in order after review and CI; when all are integrated, mark the tracker ready and merge it.
- **Stacked to the default branch.** A nested diagram of three PRs under `<default branch>`, and the rule that when a parent merges, the next PR is rebased or retargeted onto the default branch so its diff shows only its own unit.
- **Chain Context template**, appended to the repository's own PR template without removing that template's sections. Fields: chain name; tracker PR (link or N/A); position n of total; base branch; depends on; follow-up; review budget as changed lines over 400; starts at; ends with. Then a Chain Overview diagram with the `📍` marker on the current PR, a Scope part (includes / excludes), and an Autonomy checklist of four items: CI passes; the PR is one deliverable scope; it can be rolled back without unrelated changes; tests, docs or manual checks cover the unit.
- **Commands.** Remote reads and PR creation require explicit authorization of the host or repository, the operation and the credential; a destination is never probed to discover whether access exists. With `TARGET` set to the authorized repository: `gh pr view --repo "$TARGET" --json additions,deletions,changedFiles,title,url` and `gh pr create --repo "$TARGET" --base <base branch> --body-file pr-body.md`.
- **Reviewer guidance.** Review one PR at a time against the base it names; read the Chain Context for position, dependencies and exclusions before the diff; expect each PR to stand alone with its tests and docs; a diff that includes a parent's changes signals a wrong base, so ask for a retarget before reviewing.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/chained-pr/SKILL.md`, `references/chaining-details.md` | structural; `internal/model/types.go:70`; `internal/components/skills/inject_test.go:61` |
| `name` | `chained-pr` | frontmatter test |
| Must contain in `SKILL.md` | `## Oversized Delivery Menu` | substring; `internal/assets/skill_text_parity_test.go:52-67` |
| | `` `delivery_strategy=single-pr` `` (with backticks) | substring; same |
| | `` `chain_strategy=feature-branch-chain` `` (with backticks) | substring; same |
| | `` `chain_strategy=stacked-to-main` `` (with backticks) | substring; same |
| | `verify the target repository's default branch` | substring; same |
| | `not a universal label requirement` | substring; same |
| | `A selected single PR may contain multiple coherent work-unit commits.` | substring; same |
| Must not contain in `SKILL.md` | `Split PRs over **400 changed lines** unless` | forbidden; `skill_text_parity_test.go:73-75` |
| Must contain in `references/chaining-details.md` | `<default branch>`, `One single PR` | substring; `skill_text_parity_test.go:68-72` |
| Strategy tokens | `ask-on-risk`, `auto-chain`, `single-pr`, `exception-ok`, `stacked-to-main`, `feature-branch-chain` | code: the same tokens are emitted by `internal/components/agentguidance/routing.go:207` and used by `work-unit-commits` |
| Label | `size:exception` | convention (named in the test comment) |
| Current-PR marker | `📍` | convention |
| Description | free wording within the frontmatter rules. Today the description puts the summary first and `Trigger:` second; the test only requires `Trigger:` somewhere | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "My pull request is over 400 lines and reviewers will drown, how do I split it into stacked PRs?"; "Break this huge change into a chain of smaller PRs so each one is easy to review" | routing; `internal/components/agentguidance/testdata/routing/chained-pr.json` |
| Negative routing prompts | "Plan how to group my edits into commits with their tests and docs" (owner `work-unit-commits`); "Write unit tests for the parser" (owner `go-testing`) | routing; same file |
| Owner in other fixtures | top 3 for "Split my pull request into smaller reviewable slices" (go-testing) and "My PR is too large, split it into a chain of stacked PRs" (work-unit-commits) | routing |

Description tokens the routing prompts rely on: split, PR(s), chain(ed), stacked, 400, lines, review, slices, reviewer. Keep "commits", "tests" and "docs" out of the description so the first negative prompt goes to `work-unit-commits`.

## 4. Relations

- `work-unit-commits` points here for the menu and diagrams and shares the delivery-strategy tokens.
- The ODD routing text (`routing.go:207`) tells the orchestrator to resolve this skill by registry name before planning or creating any PR, and the skill-discovery hint in `_shared/lsh-orchestrator-sections.md:188` sends "split, stack, large PR" requests here.
- The commands section restates the remote-authorization rule that the installed safety rule also carries.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 74 | 707 |
| `references/chaining-details.md` | 100 | 626 |

## 6. Observations for the rewriter

- **Possible contradiction with the routing rule.** The skill says `ask-on-risk` asks once before the next work-unit commit. The orchestrator routing text says the strategy is applied only when the user asks to publish and never before a local work-unit commit. Ask the maintainer which holds; if no answer, follow the routing text, since it is the always-loaded rule.
- The body is at the top of the style guide's recommended size. Material stated in both files: the single-PR notes, the "one strategy" rule, the `stacked-to-main` explanation, the tracker mechanics. Keep each once: decisions in `SKILL.md`, mechanics in the reference.
- The 400 threshold is expressed three ways (changed lines, authored changed lines, additions plus deletions, with generated files excluded only in the routing text). State one definition.
- `exception-ok` and "cached chain choice" are used without saying where the choice is stored; per the routing text it is recorded in the feature document. Say so or stay silent about storage.
- Missing reasons: why the tracker stays in draft (it is the integration point and must not merge early), why the default branch is verified (not every repository uses `main`), why 60 minutes.
- The reference's example branch names and the three-child diagram are illustrative; draw a new diagram with different names.
- Behavior evals: given a 900-line diff and strategy `ask-on-risk`, the agent presents exactly three options with the three tokens verbatim and makes no `gh pr create` or `git push` call; with `single-pr`, no menu and no Chain Context; in a Spanish conversation the labels are Spanish and the tokens unchanged; before any PR command the default branch is checked; a PR body on a chain path contains the Chain Context fields and a `📍`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skill_text_parity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
