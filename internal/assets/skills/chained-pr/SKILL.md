---
name: chained-pr
description: "Split a pull request over 400 lines into a chain of stacked PRs that reviewers can handle. Trigger: large PR, chain, stacked PRs, review slices."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Chained PR

Decide how a change too large for one comfortable review gets published: as a chain of dependent PRs, or as one PR by the user's explicit choice. The reviewer's attention is the resource this skill protects.

## Review budget

- The budget is 400 changed lines per PR, counted as additions plus deletions that a person authored. Generated and vendored output is reported separately.
- The number stands for a review of about 60 minutes or less, roughly how long a reviewer stays accurate on one diff.
- Measure the PR that will be published. Applied to a single task or commit, 400 is advisory.
- The budget shapes how work is sliced, not how code is written. Keep comments, blank lines, docs, tests and readable code, because a slice that fits only after removing them costs the reviewer more than the extra lines.
- Make one honest slicing attempt. If no cohesive split fits, keep the best split and report its line count and why it cannot go lower.

## When to ask

The question belongs to publishing. Apply it when the user asks to plan or open PRs, not before a local work-unit commit. A PR at or under budget is one PR and never sees the menu.

Above budget, the active delivery strategy decides:

| Strategy | What to do |
|---|---|
| `ask-on-risk` | Recommend slicing and present the menu below, once for this delivery. |
| `auto-chain` | Use the chain choice already recorded for this work (in the feature document when one exists). Present the menu only when none is recorded. |
| `single-pr` | Publish one PR under the destination's size policy, without asking. |
| `exception-ok` | Record the accepted exception. Use the `size:exception` label only where the destination's policy uses it. |
| Generated or vendored diff that cannot be split | Report the overage; do not slice it. |

## Oversized Delivery Menu

Present exactly these three options, in this order. Write the question and the labels in the user's language and leave the tokens as written, because other prompts match them.

1. A chain built on a feature branch with a tracker PR: `chain_strategy=feature-branch-chain`
2. A chain stacked onto the verified default branch: `chain_strategy=stacked-to-main`
3. One single PR, shown as the least recommended of the three: `delivery_strategy=single-pr`

Then follow the user's choice within the destination repository's size policy.

- Option 3 clears any recorded chain choice and ends chain prompts for this delivery. It is not a chain strategy and does not select `exception-ok`.
- A choice selects a shape and nothing else: pushing, creating a PR and merging each still need the user's request, and review mode and consent stay as they were.
- `size:exception` is a policy of the target repository, not a universal label requirement. Request, create or apply the label only where that policy uses it. A maintainer accepting the exception and permission to use a protected label are separate steps that the menu does not grant.

## Chain rules

- Before creating any branch or PR, verify the target repository's default branch, because not every repository uses `main`. The token `stacked-to-main` is historical and applies to whatever that branch is called.
- Use one strategy for the whole chain; mixing them breaks the diagrams and the merge order.
- Each PR in a chain is one deliverable work unit with its tests and docs. Its body states where it starts, where it ends, what it depends on, what follows and what is out of scope, and carries a dependency diagram that marks the current PR with `📍`.
- Feature-branch chain: a draft tracker PR holds the integrated feature. Child 1 targets the tracker branch; each later child targets its parent. The tracker stays in draft and unmerged until every child is integrated, because it is the integration point and merging it early lands a partial feature.
- A PR whose diff shows another PR's changes has the wrong base. Retarget or rebase it before asking for review.
- A selected single PR may contain multiple coherent work-unit commits. It has no tracker, no diagram and no Chain Context block.

## Steps

1. Estimate the changed lines of the PR to be published.
2. Apply the strategy table; present the menu only where it says so.
3. Verify the default branch.
4. On a chain path, add the Chain Context block to each PR body.
5. Check each PR: CI green, rollback possible without touching unrelated work, diff shows only its own unit.
6. Keep the tracker in draft until the chain is fully integrated.

## Report

- Always: chosen strategy, review budget as additions plus deletions, scope, verification plan, and the exception rationale when there is one.
- For a chain, also: PR order, the current PR's boundary and the diagram.

## References

- `references/chaining-details.md`: read once a chain strategy is chosen and you need the option comparison, branch diagrams, the Chain Context template, `gh` commands or reviewer guidance.
