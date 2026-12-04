---
name: lsh-review-defect-workflow
description: "Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery gate). Not for using or toggling review."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill when you fix a defect in review authority, receipts and lineage, correction and recovery, or the delivery gate. The skill does not grant issue approval, label, review, exception, or merge authority; those stay with the maintainers. To use or toggle review itself, follow the review skills instead.

## Hard Rules

- Check the kill switch first. When review is off, report `disabled/unmanaged`; do not start receipt reviews or fabricate approval, because there is nothing to bind a receipt to.
- Start from an approved issue (`status:approved`) and a reproduction on current `main`.
- Audit open PRs for work that is superseded or conflicting before you begin.
- Scope one issue and one PR to one causal authority invariant and one rollback boundary.
- Inventory every operator flow: entry point, mode, environment, expectation and negative controls. Prove each flow with one truthful black-box bench journey or with actual runtime E2E proof. Synthetic proxy coverage does not count, because it can pass while the real flow fails.
- Do not use source-mutating normalization to make identity or lineage match; it rewrites the evidence that a receipt binds.
- Work CodeGraph-first in a dedicated worktree, and write behavior-first tests.
- Bind candidate identity, lineage, correction and recovery only when review is enabled.

## Decision Gates

| Situation | Action |
|---|---|
| Review is disabled or unmanaged | Report `disabled/unmanaged` and stop receipt work |
| No approved issue, or no reproduction on current `main` | Ask the maintainer; leave the code untouched |
| An open PR supersedes or conflicts with the fix | Link it and ask which one continues |
| Forecast exceeds 400 additions plus deletions | Stop for a chain or an approved exception |
| An operator flow lacks journey or E2E proof | Add the proof before publishing |

## Execution Steps

1. Check whether review is enabled.
2. Confirm the approved issue and reproduce on current `main`; list the PRs you audited.
3. Name the causal authority invariant and the rollback boundary.
4. Inventory the operator flows and choose the proof for each.
5. Forecast the changed-line budget before editing.
6. In the dedicated worktree, write the behavior-first tests, then the fix.
7. Run an independent read-only validation before publishing.
8. Communicate humanely: labels are maintainer-owned and are never evidence of blame.

## Output Contract

Return these fields:

- `rdd_mode`
- `issue_pr`
- `causal_invariant`
- `operator_flows`
- `journey_runtime_evidence`
- `changed_line_budget`
- `tests`
- `rollback`
- `unresolved_authority_decisions`

## References

This skill has no supporting files; the repository's current policy stays authoritative.
