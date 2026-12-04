# Chaining details

Read this when you have chosen a chain strategy and need diagrams, the PR body template or commands. The decision rules live in `SKILL.md`.

Contents: comparison, feature branch chain, stacked to the default branch, Chain Context template, commands, reviewer guidance.

## Comparison

| Option | Mapping | Speed | Rollback | Risk | Complexity |
|---|---|---|---|---|---|
| Feature branch chain | Tracker branch holds the integrated feature | Slower; children merge into the tracker first | Revert one child, or drop the tracker | Lowest for the default branch | Medium |
| Stacked to the default branch | Each PR lands on `<default branch>` in order | Fastest | Revert the most recent PRs in reverse order | Highest; partial chains reach the default branch | Medium to high |
| One single PR | One PR, several work-unit commits | Fast to open, slow to review | Revert the whole PR | Reviewer overload | Low |

Strategy notes:

- Choose one strategy and keep it for the whole chain.
- `stacked-to-main` is a historical token. Replace `<default branch>` with the name you verified for the target repository.
- One single PR clears the chain choice and takes no tracker, diagram or Chain Context. It never selects `exception-ok` for you.

## Feature branch chain

```text
feat/my-feature            (draft tracker PR, stays unmerged until the end)
├── feat/my-feature-1-core     child #1, targets feat/my-feature
├── feat/my-feature-2-shared   child #2, targets child #1
└── feat/my-feature-3-slice    child #3, targets child #2
```

Steps:

1. Create the tracker branch from the verified default branch and open a draft tracker PR.
2. Branch child #1 from the tracker and target the tracker.
3. Branch each later child from its parent and target its parent.
4. Merge children in order after each passes review and CI.
5. When every child is integrated, mark the tracker ready and merge it.

## Stacked to the default branch

```text
<default branch>
└── PR 1 (core)
    └── PR 2 (shared)
        └── PR 3 (slice)
```

When a parent merges, rebase or retarget the next PR onto `<default branch>` so its diff shows only its own unit.

## Chain Context template

Append this block to the repository's PR template. Keep the template's own sections.

```markdown
## Chain Context

- Chain: <chain name>
- Tracker PR: <link or N/A>
- Position: <n> of <total>
- Base: <branch>
- Depends on: <PR or none>
- Follow-up: <PR or none>
- Review budget: <changed lines> / 400
- Starts at: <first change in this PR>
- Ends with: <last change in this PR>

### Chain Overview

feat/my-feature
├── 1 core
├── 2 shared  📍 (this PR)
└── 3 slice

### Scope

- Includes: <what this PR delivers>
- Excludes: <what later PRs deliver>

### Autonomy

- [ ] CI passes
- [ ] The PR is one deliverable scope
- [ ] It can be rolled back without unrelated changes
- [ ] Tests, docs or manual checks cover the unit
```

## Commands

Remote reads and PR creation need explicit authorization for the host or repository, the operation and the credential. Do not probe a destination to find out whether access exists. Set `TARGET` to the authorized repository first.

```bash
gh pr view --repo "$TARGET" --json additions,deletions,changedFiles,title,url
gh pr create --repo "$TARGET" --base <base branch> --body-file pr-body.md
```

## Reviewer guidance

- Review one PR at a time against the base it names.
- Check the Chain Context for position, dependencies and out-of-scope items before reading the diff.
- Expect each PR to stand alone: tests and docs are in the same PR as the code they cover.
- A diff that includes a parent's changes points to a wrong base. Ask the author to retarget before reviewing.
