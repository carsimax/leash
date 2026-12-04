---
name: skill-registry
description: "Trigger: update skills, skill registry, actualizar skills, after skill changes. Rebuild the project skill index with the lsh CLI."
license: MIT
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill after skills are added, removed or edited, or when the user asks to update the skill registry. The registry is an index of available skills by trigger and path; it holds no summaries or compact rules.

## Hard Rules

- Generate the index with `lsh skill-registry refresh --cwd <project>`. The command owns discovery, ordering, de-duplication and publication, so the result matches what the tooling expects.
- Scan by hand only when that command is unavailable, and do not publish a hand-made index; report the gap instead.
- Hooks do not write the index, and an Engram copy is never a substitute for the file.
- Add `.atl/` to the project's `.gitignore` so the generated index stays out of commits.

## Decision Gates

| Situation | Outcome |
|---|---|
| A project skill and a global skill share a name | The project skill wins |
| Several global locations hold the same skill | The first location in scan order wins |
| No skills are found | An empty index is a valid result |
| A skill is delegated to a child | Pass the exact skill paths |

## Execution Steps

1. Run `lsh skill-registry refresh --cwd <project>`. Add `--force` to rewrite the index; files whose bytes are identical stay untouched.
2. Check the command output for skills it skipped or failed to read, and report each.

## Output Contract

Report:

- the project;
- the path `.atl/skill-registry.md`;
- the number of skills indexed;
- whether the index changed or was already current;
- anything skipped or duplicated.

## References

- `docs/skill-style-guide.md`
- `skills/_shared/skill-resolver.md`
