---
name: work-unit-commits
description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and docs with code."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## When to Use

Use this skill when you decide what belongs in each commit or PR: before committing, when splitting a large change, or when planning slices for a feature.

## Critical Rules

- Commit by work unit, not by file type. A unit is one purpose that works on its own.
- Put tests and docs in the commit with the code they cover, so each commit can be reviewed and reverted whole.
- Make the commits tell a story: each one is ready to become a PR.
- Delivery workload guard: when the change grows above 400 authored changed lines, follow the active `delivery_strategy` (see Delivery And Budget).
- Budget is not code-golf: slice the work to fit the review budget (about 400 authored changed lines), and keep comments, docs, tests and readable code rather than squeezing lines.

## Work Unit Checklist

Before each commit, confirm:

1. The commit has one purpose.
2. The repository works with only this commit applied.
3. Tests and docs are included.
4. The focused test command and its result are recorded.
5. The runtime harness command and its result are recorded, or an explicit `N/A`.
6. The rollback boundary names the files and the behavior it covers.
7. The rollback is reasonable: reverting removes nothing unrelated.
8. The message explains the outcome, not the file list.

## Split Examples

- `feat(auth): add token validation domain model and tests`: domain code and its tests in one commit.
- A migration, its code and its docs travel together; a later commit adds the UI that uses them.

## PR Relationship

1. Plan the commits as work units first.
2. Count authored changed lines as the units accumulate.
3. Near 400 lines, group the commits into slices that each work on their own.
4. Promote each slice into one PR of a chain; see the `chained-pr` skill for the menu and diagrams.

## Delivery And Budget

- Up to about 400 authored changed lines: one PR.
- Above that, act by `delivery_strategy`:
  - `ask-on-risk`: ask the user once which strategy to use.
  - `auto-chain`: use the cached chain choice.
  - `single-pr`: follow the destination's size policy. Choosing it does not accept a size exception.
  - `exception-ok`: record the accepted exception.
- Risk does not pick the strategy. A unit that touches a high-risk item gets its own commit.
- `size:exception` is a target-repository policy. Add the label only where that policy uses it; maintainer acceptance is a separate step.
- Make one honest slicing pass. If no cohesive split fits, keep the best one and report the line count and why.
- Each unit has a clear start and finish, its own verification, and a rollback that removes nothing unrelated.

## ODD Relationship

- Slice the feature into pieces of about 400 authored lines, each holding whole tasks. The last slice closes the feature.
- A unit whose Risk line names a high-risk item gets its own commit.
- The native review candidate is that commit, or its PR slice when review is deferred, measured from the previous reviewed boundary.
- The running line count feeds the delivery-strategy choice.
- The feature document records the commit for each task and the slice boundaries.

## Commands

```bash
git diff --stat
git diff --cached --stat
git log --oneline -5
```
