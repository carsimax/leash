---
name: work-unit-commits
description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and docs with code."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Work-Unit Commits

Decide what goes into each commit so that every commit is one purpose a reviewer can read, verify and revert as a whole.

## Rules

- A work unit is one purpose that works by itself: it has a clear start and finish and its own verification. Group by purpose, not by file type; an "all tests" or "all docs" commit cannot be reverted without breaking the code it belongs to.
- Tests and docs travel in the commit of the code they cover, so each commit is reviewed and reverted whole.
- Order commits as a sequence a reader can follow, each one fit to become a PR.
- A unit that touches a high-risk item (stored data, security, a contract others consume, concurrency, delivery) gets a commit of its own, so it can be reviewed alone. Risk does not choose the delivery strategy.

## Before each commit

Confirm each point for the commit you are about to make:

1. It has one purpose.
2. The repository builds and passes with only this commit applied on top of the previous one.
3. Its tests and docs are in it.
4. The focused test command and its result are recorded.
5. The runtime harness command and its result are recorded. That is a run against the real program or agent runtime, as opposed to unit tests. Write `N/A` with the reason when the unit has no behavior a real run could show.
6. The rollback boundary is named: the files and the behavior a revert removes, and nothing unrelated among them.
7. The message describes the outcome, not a list of files.

## Example

A change holds a new export model, its tests, a rename in an unrelated package and a docs page for the export.

```text
feat(export): add export model with validation    model + its tests + its docs page
refactor(config): rename loader helpers           the unrelated rename, alone
```

A migration goes the same way: the migration, the code that needs it and its docs in one commit; the UI that uses them in a later one.

## PR Relationship

1. Plan commits as work units first.
2. Keep a running count of authored changed lines (additions plus deletions, generated files excluded).
3. Near the budget, group commits into slices that each work alone.
4. Promote each slice into one PR of a chain. The `chained-pr` skill owns the menu, the diagrams and the PR body block.

## Delivery And Budget

Delivery workload guard: slice the work to fit the review budget (about 400 authored changed lines) per PR. The other sections refer to this number.

Budget is not code-golf. The budget decides where one slice ends and the next begins; it is never a reason to delete comments, docs or tests, or to compress readable code.

Up to the budget, deliver one PR. Above it, the active `delivery_strategy` decides when the user asks to publish:

| `delivery_strategy` | What to do |
|---|---|
| `ask-on-risk` | Ask the user once, with the `chained-pr` menu. |
| `auto-chain` | Use the chain choice already recorded for this work; `chained-pr` asks only when none is recorded. |
| `single-pr` | Follow the destination's size policy. Choosing it does not accept a size exception. |
| `exception-ok` | Record the accepted exception. |

- `size:exception` is the target repository's policy. Add the label only where that policy uses it; a maintainer accepting the exception is a separate step.
- Make one honest slicing pass. If nothing cohesive fits, keep the best split and report its line count and why.

## ODD Relationship

This section applies when the work is tracked in a feature document (`lsh/tasks/<feature>.md`).

- A slice holds whole tasks; the last slice closes the feature.
- A unit whose Risk line names a high-risk item is the candidate for native review as its own commit, or as its PR slice when review is deferred, measured from the previous reviewed boundary.
- The running count from the PR Relationship section feeds the delivery-strategy decision.
- Record in the feature document the commit that holds each task and where each slice ends.

## Commands

```bash
git diff --stat            # size of unstaged work
git diff --cached --stat   # size of what the next commit holds
git log --oneline -5       # the sequence so far
```
