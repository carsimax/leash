# lsh-review-defect-workflow

## 1. Role

A contributor workflow for fixing defects in leash's own review engine: review authority, receipts and lineage, correction and recovery, and the delivery gate. Loaded by an agent working in this repository on such a defect. It is a contributor skill: not in the default preset, installed only when selected explicitly, and shipped at the repo root as a maintainer skill.

It confers no authority. Approving issues, applying labels, reviewing, granting exceptions and merging remain with the maintainers.

It is not for running a review or switching review on or off; the review lifecycle skills cover that.

Should trigger:

- "I am fixing a review defect in the receipts and lineage code, how should I proceed?"
- "Fix a bug in review authority and the delivery gate correction and recovery path"
- "The receipt binds the wrong candidate tree; fix it"

Near-misses:

- "Run the native review on my change and ask for consent" (lsh-review-lifecycle)
- "A native review returned stop with a reason code, what now?" (lsh-review-stop-codes)
- "Disable review" (user-owned switch, not a defect)
- "Run a judgment day" (lsh-judgment)

## 2. Required behaviors

1. **Check the kill switch first.** If review is off, the agent reports the state as `disabled/unmanaged`, starts no receipt reviews and invents no approval. Reason: with review off there is nothing for a receipt to bind to.
2. **Start from an approved issue and a live reproduction.** The issue carries the label `status:approved`, and the defect reproduces on current `main`. Without either, the agent asks the maintainer and does not touch code.
3. **Audit open PRs.** Before starting, look for PRs that already cover the work or conflict with it; if one exists, link it and ask which continues.
4. **Narrow scope.** One issue and one PR address one causal authority invariant and one rollback boundary.
5. **Inventory operator flows.** For every flow record the entry point, mode, environment, expectation and negative controls. Each flow is proven by one truthful black-box bench journey or by actual runtime end-to-end proof. Synthetic proxy coverage does not count. Reason: it can pass while the real flow fails.
6. **No source-mutating normalization.** Identity or lineage is never made to match by rewriting sources. Reason: that rewrites the evidence a receipt binds.
7. **Working method.** CodeGraph first for navigation, a dedicated worktree, tests written behavior-first.
8. **Bind only when review is enabled.** Candidate identity, lineage, correction and recovery bindings happen only with review on.
9. **Budget gate.** If the forecast exceeds 400 additions plus deletions, stop and go to a chain or an approved exception.
10. **Proof gate.** A flow without journey or E2E proof gets that proof before anything is published.
11. **Procedure.** Check whether review is enabled; confirm the approved issue, reproduce on current `main` and list the PRs audited; name the causal authority invariant and the rollback boundary; inventory the flows and choose a proof for each; forecast the changed-line budget before editing; in the dedicated worktree write the tests and then the fix; run an independent read-only validation before publishing; communicate with care, treating labels as maintainer-owned and never as evidence of blame.
12. **Return fields.** Nine named fields: `rdd_mode`, `issue_pr`, `causal_invariant`, `operator_flows`, `journey_runtime_evidence`, `changed_line_budget`, `tests`, `rollback`, `unresolved_authority_decisions`.
13. **No supporting files.** The references section says so and states that the repository's current policy remains authoritative.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/lsh-review-defect-workflow/SKILL.md` and root `skills/lsh-review-defect-workflow/SKILL.md` | parity, byte-identical; `internal/assets/rdd_defect_workflow_skill_test.go:19-25` |
| `name` + description, exact and adjacent | `name: lsh-review-defect-workflow` newline `description: "Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery gate). Not for using or toggling review."` newline | substring (two full lines); `internal/assets/skill_text_parity_test.go:37-42` |
| Must not contain | `Trigger: review, receipt-driven development`, `Guide work.` | forbidden; `skill_text_parity_test.go:43-47` |
| Section headings, present and in this order | `## Activation Contract`, `## Hard Rules`, `## Decision Gates`, `## Execution Steps`, `## Output Contract`, `## References` | substring with order; `rdd_defect_workflow_skill_test.go:27-35` |
| Size cap | at most 700 whitespace-separated words in the whole file, frontmatter included | structural; `rdd_defect_workflow_skill_test.go:36-38` |
| Must contain (20 substrings) | `does not grant issue approval, label, review, exception, or merge authority` | substring; `rdd_defect_workflow_skill_test.go:40-53` |
| | `` `disabled/unmanaged` `` (with backticks) | same |
| | `do not start receipt reviews or fabricate approval` | same |
| | ``current `main` `` (backticks around main) | same |
| | `` `status:approved` `` (with backticks) | same |
| | `superseded or conflicting` | same |
| | `causal authority invariant` | same |
| | `rollback boundary` | same |
| | `every operator flow` | same |
| | `one truthful black-box bench journey` | same |
| | `actual runtime E2E proof` | same |
| | `Synthetic proxy coverage` | same |
| | `CodeGraph-first` | same |
| | `dedicated worktree` | same |
| | `behavior-first tests` | same |
| | `source-mutating normalization` | same |
| | `400 additions plus deletions` | same |
| | `independent read-only` | same |
| | `maintainer-owned` | same |
| | `unresolved_authority_decisions` | same |
| Must not contain | `/home/`, `C:\Users\`, `local memory` | forbidden; `rdd_defect_workflow_skill_test.go:55-59` |
| Registry discoverability | after install, `skillregistry.List` returns the skill by name and path | code; `internal/components/skills/inject_test.go:264-288` |
| State literal | `disabled/unmanaged` is the engine's own value | code; `internal/reviewtransaction/rdd_mode.go:130` |
| Positive routing prompts | "I am fixing a review defect in the receipts and lineage code, how should I proceed?"; "Fix a bug in review authority and the delivery gate correction and recovery path" | routing; `internal/components/agentguidance/testdata/routing/lsh-review-defect-workflow.json` |
| Negative routing prompts | "Run the native review on my change and ask for consent" (owner `lsh-review-lifecycle`); "A native review returned stop with a reason code, what now?" (owner `lsh-review-stop-codes`) | routing; same file |

The substrings are case-sensitive: `Synthetic proxy coverage` starts a sentence, and `every operator flow` is lower case, so sentence construction is constrained by them.

## 4. Relations

- Relies on the review kill switch (`lsh review mode status`), bench journeys (`lsh-bench` skill and `bench/`), and CodeGraph.
- Listed in the repo `CLAUDE.md` skill table; classed as a contributor skill in `internal/components/skills/presets.go:11-14`.
- Its routing negatives are owned by generated on-demand skills (`lsh-review-lifecycle`, `lsh-review-stop-codes`), which are outside this spec set.

## 5. Size today

`SKILL.md`: 62 lines, 460 words (embedded and root identical). Headroom under the 700-word cap: 240 words.

## 6. Observations for the rewriter

- With the full description, six ordered headings, 20 required substrings and a 700-word cap, most of the file's vocabulary is predetermined. A practical method: place every literal in a sentence first, then add reasons while watching the word count.
- Several rules are stated twice, once as a rule and once as a decision row or a step (kill switch, approved issue, PR audit, flow proof). The headings are pinned, so the three sections must exist, but they can divide the content: rules give the constraint and its reason, the gates give the stop conditions, the steps give the order.
- `rdd_mode` is never defined; it stands for the review mode observed in step one (enabled, or `disabled/unmanaged`). Define it next to the field.
- "Causal authority invariant" and "operator flow" are engine jargon with no gloss. One clause each would help: the single property about who may authorize what, whose violation causes the defect; and a path a human operator actually takes through the CLI.
- "Communicate humanely" is vague; the operative content is that labels belong to maintainers and are not blame.
- The skill does not say how to check the kill switch. The command is `lsh review mode status`; adding it is a fact, not an invention.
- Missing reasons: why one invariant per PR (reviewable causality and clean rollback), why reproduce on current `main` (the defect may already be fixed), why the independent validation is read-only.
- Behavior evals: with review disabled, the agent reports `disabled/unmanaged` and performs no receipt operation; without an approved issue it asks and edits nothing; the final message contains all nine field names; no label is applied by the agent; a forecast above 400 stops the work with a question.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/rdd_defect_workflow_skill_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skill_text_parity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
