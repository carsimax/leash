---
name: skill-creator
description: "Trigger: create or write a new skill, agent instructions as an LLM-first skill, skill frontmatter. Builds the skill file and its supporting files."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Skill Creator

Produces a new skill: a `SKILL.md` that a model follows at run time, plus any supporting files.

## Activation Contract

Applies when a new skill is to be written. Auditing or refactoring existing skills belongs to `skill-improver`; rebuilding the index belongs to `skill-registry`.

## Hard Rules

- Apply the first style guide that exists, in this order: the repository's `docs/skill-style-guide.md`, the bundled `references/skill-style-guide.md`, the fallback rules below. The repository's guide wins because it records that project's decisions.
- Write runtime instructions for a model, not documentation for people: imperative sentences with concrete gates (a command, a path, a count), no tutorial, no background.
- Put the trigger words in the description only, because it is the one text read before a skill is chosen. Add no keywords section.
- Reference local files only, so every pointer resolves wherever the skill is installed.
- Body size: target 180 to 450 tokens (about 140 to 340 words); recommended maximum 700 (about 525 words); limit 1000 (about 750 words).

## Decision Gates

| Situation | Action |
|---|---|
| A pattern agents repeat, a project convention that differs from generic practice, a workflow that needs steps, or a decision tree, template or reference set that makes execution reliable | create a skill |
| A one-off task, generic documentation, a trivial pattern, or a rule that code or a test can enforce | decline and say which of these it is |
| An existing skill covers the need | update that skill |
| Code templates, schemas, fixtures | put them in `assets/` |
| Concepts, edge cases, pointers to existing docs | link local files under `references/` |
| A long explanation in the body | move it to a supporting file |
| Several meaningful paths | add a compact decision table |
| The skill must be found by delegation | put its trigger words in the description |
| Choosing an instruction's form or comparing wordings | follow "Form and wording" in the style guide |

## Execution Steps

1. Read the style guide chosen above.
2. Confirm that no existing skill covers the need and that the pattern is reusable.
3. Create `skills/{skill-name}/SKILL.md`, with `assets/` and `references/` beside it when needed.
4. Write the frontmatter from this template:

   ```yaml
   ---
   name: {skill-name}
   description: "Trigger: {words users or agents will say}. {What the skill does}."
   license: MIT
   metadata:
     author: "{author-name}"
     version: "1.0"
   ---
   ```

5. Write the body sections in this order: Activation Contract, Hard Rules, Decision Gates, Execution Steps, Output Contract, References.
6. For a project skill: add it to the project's `CLAUDE.md` when that file lists skills, then run `lsh skill-registry refresh --cwd <project>` so its trigger is indexed.
7. For a new or renamed skill that leash itself installs, add its cases to the skill routing test cases; a project skill has none.

## Fallback Rules

Only when neither style guide can be read:

- The frontmatter carries `name`, `description`, `license`, `metadata.author` and `metadata.version`.
- The description is one quoted physical line that opens with the trigger words: 160 characters or fewer, never above 250.
- Supporting material goes in `assets/` or `references/`.

<example>
description: "Trigger: Jira task, ticket, backlog item. Creates a Jira task from the current change."
</example>

Rejected, because a parser or the skill listing misreads each: a folded `>` description; a trailing `Keywords:` line; a description that opens with prose and puts the trigger words last.

## Output Contract

Report the files created or modified, the style guide applied (repository, bundled or fallback), the `CLAUDE.md` or registry change, and the supporting files added.

## References

- `references/skill-style-guide.md`: read when the repository has no `docs/skill-style-guide.md`, and for "Form and wording" when choosing or testing an instruction's wording.
