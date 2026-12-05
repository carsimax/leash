---
name: lsh-review-defect-workflow
description: "Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery gate). Not for using or toggling review."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Review defect workflow

Fix one defect in leash's review engine with proof that the real operator path works.

## Activation Contract

Follow this workflow for a defect in review authority, receipts or lineage, correction or recovery, or the delivery gate. It describes how to work; it does not grant issue approval, label, review, exception, or merge authority. Those stay with the maintainers.

## Hard Rules

- Check the kill switch first with `lsh review mode status`. When review is off, report `disabled/unmanaged` and do not start receipt reviews or fabricate approval, because a receipt has nothing to bind to.
- Start from an issue labelled `status:approved` and a reproduction on current `main`, since the defect may already be fixed there.
- One issue and one PR cover one causal authority invariant (the single property about who may authorize what, whose violation causes the defect) and one rollback boundary. This keeps the cause reviewable and the revert clean.
- Prove every operator flow, meaning a path a person takes through the CLI, with one truthful black-box bench journey or actual runtime E2E proof. Synthetic proxy coverage does not count: it can pass while the real flow fails.
- Do not make identity or lineage match through source-mutating normalization, which rewrites the evidence a receipt binds. Fix the code that computes the mismatch.
- Work CodeGraph-first for navigation, in a dedicated worktree, with behavior-first tests.
- Bind candidate identity, lineage, correction and recovery only while review is enabled.

## Decision Gates

| Condition | Action |
|---|---|
| Review is off | Report the mode; run no receipt operation. |
| No approved issue, or no reproduction | Ask the maintainer; edit nothing. |
| An open PR makes this work superseded or conflicting | Link it and ask which one continues. |
| Forecast exceeds 400 additions plus deletions | Stop; move to a chain or an approved exception. |
| A flow has no journey or E2E proof | Add the proof before publishing. |

## Execution Steps

1. Read the review mode.
2. Confirm the approved issue, reproduce the defect, and list the open PRs you audited.
3. Name the invariant and the rollback boundary.
4. Inventory the flows: entry point, mode, environment, expectation and negative controls for each, then choose its proof.
5. Forecast the changed-line budget before editing.
6. In the worktree, write the tests, then the fix.
7. Before publishing, get an independent read-only validation; a validator that cannot edit reports what it sees instead of repairing it.
8. Communicate with care: labels are maintainer-owned and are never evidence of blame.

## Output Contract

Return these fields:

- `rdd_mode`: the review mode from step 1, enabled or `disabled/unmanaged`
- `issue_pr`
- `causal_invariant`
- `operator_flows`
- `journey_runtime_evidence`
- `changed_line_budget`
- `tests`
- `rollback`
- `unresolved_authority_decisions`

## References

This skill has no supporting files. The repository's current policy remains authoritative.
