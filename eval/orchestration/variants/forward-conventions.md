# Forward project conventions to workers

Workers (`lsh-work`, `lsh-verify`, `lsh-fix`) start without this project's CLAUDE.md or rules.
When delegating to one of them, add a `## Project conventions` section to the handoff.
Copy verbatim, never paraphrase, the build/test commands and rules from the project's
CLAUDE.md and `.claude/rules/` that are relevant to the unit: how to run tests, how to
regenerate generated or golden files, documentation and changelog requirements, and
forbidden actions.
If the project has no CLAUDE.md or rules, say so in the section instead of leaving it out.
