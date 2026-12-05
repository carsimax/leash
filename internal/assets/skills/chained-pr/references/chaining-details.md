# Chaining details

Contents: option comparison, strategy notes, feature-branch chain, stacked chain, Chain Context template, commands, reviewer guidance. The decision rules live in `SKILL.md`; this file holds the mechanics.

## Option comparison

| | Feature-branch chain | Stacked to the default branch | One single PR |
|---|---|---|---|
| Mapping | The tracker branch holds the integrated feature | Each PR lands on the default branch in order | One PR with several work-unit commits |
| Speed | Slower: children merge into the tracker first | Fastest | Quick to open, slow to review |
| Rollback | Revert one child, or drop the tracker | Revert the latest PRs in reverse order | Revert the whole PR |
| Risk | Lowest for the default branch | Highest: a partial chain reaches the default branch | Reviewer overload |
| Complexity | Medium | Medium to high | Low |

## Strategy notes

- `<default branch>` in the diagrams and commands below is a placeholder. Replace it with the name you verified.
- One single PR needs none of the material in this file. Choosing it never selects `exception-ok` on the user's behalf.

## Feature-branch chain

```text
<default branch>
└── feat/export            (tracker, draft PR, merged last)
    ├── feat/export-schema     PR 1 → feat/export
    │   └── feat/export-writer     PR 2 → feat/export-schema
    │       └── feat/export-cli        PR 3 → feat/export-writer
```

1. Create the tracker branch from the verified default branch and open a draft tracker PR.
2. Branch child 1 from the tracker and target the tracker.
3. Branch each later child from its parent and target that parent.
4. Merge children in order, each after review and green CI.
5. When every child is integrated, mark the tracker ready and merge it.

## Stacked to the default branch

```text
<default branch>
└── PR 1  export-schema
    └── PR 2  export-writer
        └── PR 3  export-cli
```

When a parent merges, rebase or retarget the next PR onto `<default branch>` so its diff shows only its own unit.

## Chain Context template

Append this block to the repository's own PR template. Keep every section that template already has.

```markdown
## Chain Context

- Chain: <chain name>
- Tracker PR: <link or N/A>
- Position: <n> of <total>
- Base branch: <base>
- Depends on: <PR or none>
- Follow-up: <PR or none>
- Review budget: <changed lines> / 400
- Starts at: <first behavior or file this PR introduces>
- Ends with: <state the code is in after this PR>

### Chain Overview

<default branch>
└── PR 1  export-schema
    └── 📍 PR 2  export-writer   (this PR)
        └── PR 3  export-cli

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

Reading a remote PR and creating one are remote operations. Run them only after the user has authorized the host or repository, the operation and the credential. When one of the three is missing, ask; do not probe a destination to find out whether access exists.

With `TARGET` set to the authorized repository:

```bash
gh pr view --repo "$TARGET" --json additions,deletions,changedFiles,title,url
gh pr create --repo "$TARGET" --base <base branch> --body-file pr-body.md
```

## Reviewer guidance

- Review one PR at a time, against the base it names.
- Read the Chain Context before the diff: position, dependencies and exclusions.
- Expect each PR to stand alone with its tests and docs.
- A diff that includes a parent's changes means the base is wrong. Ask for a retarget before reviewing.
