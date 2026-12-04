---
name: skill-creator
description: "Trigger: create a skill, new skill, skill authoring, agent instructions, AI usage patterns. Write LLM-first skills with valid frontmatter and a short body."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Create a skill for:

- a pattern that agents repeat and need guidance on;
- project conventions that differ from generic practice;
- a complex workflow that needs steps;
- a decision tree, template or reference set that makes execution more reliable.

Skip a one-off task, generic documentation, a trivial pattern, or a rule that belongs in code or tests. When an existing skill covers the need, update that skill.

## Hard Rules

- A skill is a runtime instruction contract for an LLM, not documentation for people.
- Pick the guide in this order: `docs/skill-style-guide.md` in the repo, then `references/skill-style-guide.md` bundled here, then the inline rules below.
- Put trigger words in `description`; do not add a `Keywords` section.
- Point references only at local files.
- Keep the body short: target 180 to 450 tokens, recommended maximum 700, hard maximum 1000.
- Write imperative instructions with concrete gates; leave tutorials and background out.

## Decision Gates

| Need | Action |
|---|---|
| Code templates, schemas, fixtures | Put them in `assets/` |
| Concepts, edge cases, existing docs | Link local files from `references/` |
| Long explanation in `SKILL.md` | Move it to a supporting file |
| Several meaningful paths | Add a compact decision table |
| The skill must be found by delegation | Put its trigger words in `description` |

## Execution Steps

1. Apply the style guide chosen under Hard Rules.
2. Confirm the skill does not exist yet and the pattern is reusable.
3. Create `skills/{skill-name}/SKILL.md`, with optional `assets/` and `references/` beside it.
4. Use this frontmatter:

```yaml
---
name: {skill-name}
description: "Trigger: {words users or agents will say}. {What the skill does}."
license: Apache-2.0
metadata:
  author: "{github-username}"
  version: "1.0"
---
```

5. Write the sections in this order: Activation Contract, Hard Rules, Decision Gates, Execution Steps, Output Contract, References.
6. For a project skill, list it in the project's `CLAUDE.md` when that file lists skills, then run `lsh skill-registry refresh --cwd <project>` so its trigger is indexed.

## Inline Fallback Rules

- `description` is one physical quoted line that opens with the trigger words.
- `description` is at most 160 characters; never over 250.
- Frontmatter has `name`, `description`, `license`, `metadata.author` and `metadata.version`.
- Supporting material lives in `assets/` or `references/`.

Wanted:

```yaml
description: "Trigger: Jira task, ticket, issue. Create Jira tasks in the team format."
```

Rejected: a folded `>` description, a trailing `Keywords:` line, or a description that starts with prose and puts the trigger last.

## Form and Wording Test

Choose the form that matches the failure you are fixing.

| Failure | Form |
|---|---|
| Output has the wrong shape and the model has its own reason to add the unwanted part | Positive recipe listing what the output contains, in order |
| A rare mistake with no competing incentive | Short prohibition |
| A required element keeps being omitted | Required slot in the template the model fills |
| Behavior depends on a condition | Conditional on an observable predicate |

- Keep recipes free of "unless" clauses; each one adds variance.
- Test wording by running the failing case with no guidance first (the control), then each candidate wording five or more times with fresh subagents. Keep the wording that binds the behavior; on a tie keep the shorter one.
- A new or renamed installed skill adds its cases to the skill routing test cases.

## Output Contract

Report:

- files created or modified;
- which guide you applied (repo guide, bundled copy or inline rules);
- the `CLAUDE.md` or skill registry change;
- supporting files added under `assets/` or `references/`.

## References

- `docs/skill-style-guide.md`: the repo's normative style guide.
- `references/skill-style-guide.md`: bundled copy for installs where the repo guide is absent.
