---
name: chained-pr
description: "Split oversized changes into chained PRs that protect review focus. Trigger: PR over 400 lines, stacked PRs, review slices, reviewer load."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill when any of these holds:

- a planned PR may exceed 400 changed lines;
- an ODD feature's forecast, or its running authored changed-line count from work-unit commits, passes about 400;
- the user asks for chained or stacked PRs, review slices, or a lighter reviewer load.

The 400-line figure per task is advisory. It does not force a split by itself; the split question arises when the PR that will be published is over budget.

## Rules

- Above 400 changed lines, recommend slicing, offer the menu below, and follow the user's choice within the destination repository's size policy.
- `size:exception` is a target-repository policy, not a universal label requirement. Request, create or add it only where that policy uses it. Maintainer acceptance and protected-label authorization are separate steps; choosing a menu option grants neither.
- The budget limits how work is sliced, not how code is written. Keep comments, blank lines, docs and tests, and keep code readable, because a slice that fits only by deleting them costs the reviewer more.
- Make one honest slicing pass. If no cohesive split fits, keep the best split and report its line count with the rationale.
- Aim for a review of about 60 minutes or less per PR.
- In a chain, each PR is one deliverable work unit with its tests and docs. Each PR states its start, its end, its dependencies, its follow-up and what is out of scope.
- Each child PR carries a dependency diagram that marks the current PR with `📍`.
- A feature branch chain has a draft tracker PR that stays unmerged. Child #1 targets the tracker branch and each later child targets its parent.
- A polluted diff means the base is wrong: retarget or rebase the PR.
- Keep the strategy you chose for the whole chain, because mixed strategies break the diagrams and the merge order.
- Before creating anything, verify the target repository's default branch. `stacked-to-main` is a historical token and applies to whatever the default branch is called.
- A selected single PR may contain multiple coherent work-unit commits.

## Oversized Delivery Menu

Offer exactly these three options, in this order. Write the question and the labels in the user's language and keep the tokens untranslated.

1. Feature/tracker branch chain: `chain_strategy=feature-branch-chain`.
2. Verified default/main branch chain: `chain_strategy=stacked-to-main`.
3. One single PR, the least recommended: `delivery_strategy=single-pr`.

Notes on the menu:

- Option 3 clears any cached chain choice and stops later chain prompts. It is not a chain strategy and does not select `exception-ok`.
- "Least recommended" describes option 3 inside this menu only. A focused PR of 400 lines or fewer needs no menu.
- Choosing an option authorizes no push, PR creation or merge, and changes neither review mode nor consent.

## Decision Gates

Apply the gate for the active delivery strategy:

- `ask-on-risk`: ask once, before the next work-unit commit.
- `auto-chain`: ask only when no chain choice is cached.
- `single-pr`: follow the destination's policy and do not ask.
- `exception-ok`: record the accepted exception, and use the label only where the policy applies.
- A generated or vendored diff that cannot be split: report the overage.

## Execution Steps

1. Estimate the changed lines (additions plus deletions).
2. Apply the gate for the active strategy.
3. Verify the default branch.
4. On chain paths only, add the Chain Context to each PR body.
5. Verify each PR: CI passes, rollback is possible, and the diff is clean.
6. Keep the tracker in draft until the whole chain is integrated.

## Output Contract

Report the chosen strategy, the review budget (`additions + deletions`), the scope, the verification plan and the exception rationale if any. For a chain, add the PR order, the current PR's boundary and the diagram. A single PR has no tracker, diagram or Chain Context.

## References

- `references/chaining-details.md`: option comparison, branch diagrams, the Chain Context template, commands and reviewer guidance. Read it when you build a chain.
