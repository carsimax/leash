---
name: skill-registry
description: "Trigger: update the skill registry, skill changes, actualizar skills. Rebuilds the index of available skills by trigger and path."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Skill Registry

Produces a current `.atl/skill-registry.md`: the generated index that lists each available skill by trigger text and path, so agents can find the right skill. It holds no summaries; a skill's rules are always read from its own file.

## Activation Contract

Applies after skills were added, removed or edited, or on a direct request to update the registry. Writing a skill belongs to `skill-creator`, auditing one to `skill-improver`, and picking a skill for a task to `lsh-skill-discovery`.

## Hard Rules

- Generate the index with `lsh skill-registry refresh --cwd <project>`. The command owns discovery, ordering, de-duplication and publication, so the result matches what the rest of the tooling expects, including the skills the generator leaves out on purpose.
- Scan by hand only when that command is unavailable, and then only to tell the user which skills exist. Do not write `.atl/skill-registry.md` yourself: a hand-made index would differ from the generator's rules. Report that the command was unavailable and that no index was written.
- The command is the only writer of the index. Hooks do not write it, and a copy stored in Engram does not stand in for the file, because a second source drifts from the skills on disk.
- Keep the output out of commits: `.atl/` belongs in the project's `.gitignore`. The command adds the entry unless `--no-gitignore` is passed; verify it is there afterwards.

## Decision Gates

What to expect in the result:

| Situation | Outcome |
|---|---|
| A project skill and a global skill share a name | the project skill wins |
| The same skill is in several global locations | the first in scan order wins: `~/.pi/agent/skills`, `~/.config/agents/skills`, `~/.agents/skills`, `~/.claude/skills` |
| No skills found | an empty index is valid |
| `_shared`, `skill-registry` itself, or a name with a retired workflow prefix | left out silently; not a defect |
| `--force` and the bytes would be identical | the file is left untouched |

## Execution Steps

1. Run `lsh skill-registry refresh --cwd <project>` with the project root. Add `--force` only when the user asks for a rewrite.
2. Read the command output: note `content-changed` or `unchanged`, and every skill it reports as skipped or unreadable.
3. Confirm `.atl/` is ignored by git.
4. To inspect the result without writing anything, run `lsh skill-registry list --cwd <project>`.

## Output Contract

Report the project, the path `.atl/skill-registry.md`, the number of skills indexed, whether the index changed or was already current, and each skill skipped or duplicated.

## References

- `../_shared/skill-resolver.md`: read when a skill from the index is handed to a child agent; pass the child the exact skill paths.
