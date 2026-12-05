# Skill style guide

The standard a skill is written and audited against when the repository has no `docs/skill-style-guide.md` of its own. `skill-creator` writes to it and `skill-improver` audits against it.

Contents: structure, frontmatter, body size, do, do not, supporting files, form and wording, registry behavior, quality gates, refactor checklist.

## Structure

A `SKILL.md` has these parts in this order:

1. Frontmatter.
2. `## Activation Contract`: the work the skill covers and the nearest work it does not, with the skill that owns that instead.
3. `## Hard Rules`: few, each with its scope and a one-clause reason.
4. `## Decision Gates`: a table or list that maps a situation to an action.
5. `## Execution Steps`: numbered where order matters.
6. `## Output Contract`: what the agent reports or delivers.
7. `## References`: local files only, each with the condition for reading it.

Leave out a section that would be empty instead of padding it; keep the order of those that remain. A `## Compact Rules` section is not required, because the registry indexes triggers and the body is read in full when the skill loads.

## Frontmatter

- `name` equals the directory name.
- `description` is one quoted scalar on one physical line. It contains `Trigger:` followed by the words users or agents say, and one sentence on what the skill does. Put `Trigger:` first by preference; a skill that leads with its summary still passes. Aim for 160 characters or fewer.
- `license`, and `metadata` with `author` and a quoted `version`.
- The only other keys allowed are `user-invocable` and `disable-model-invocation`.

There is no lint command outside the leash repository: check frontmatter by reading it against these rules.

## Body size

| Level | Tokens | About, in words |
|---|---|---|
| Target | 180 to 450 | 140 to 340 |
| Recommended maximum | 700 | 525 |
| Limit | 1000 | 750 |

Count the body without the frontmatter (`wc -w` is close enough). Explanation that does not fit moves to `references/`.

## Do

- Write imperative sentences a model can follow literally.
- Give each absolute rule its scope and its reason, so the model can tell where the rule stops.
- Put the activation condition and the two or three most important rules at the top, because compaction keeps the top of a skill.
- Use a table for a choice and a checklist for a multi-step flow.
- Say whether a supporting script is to be run or only read.
- Keep references one level deep from `SKILL.md`, because a nested reference may only be previewed.

## Do not

Each of these costs tokens or misleads the model.

| Avoid | Instead |
|---|---|
| A keywords section, or trigger words repeated in the body | keep them in the description |
| Tutorials, history, background | state the rule and its reason |
| Large templates pasted into the body | put them in `assets/` |
| Links to files that do not exist locally | link a local file or drop the link |
| Stacked emphasis words to raise priority | state the rule once, plainly |

## Supporting files

- `assets/`: templates, schemas, fixtures, generated examples.
- `references/`: concepts, edge cases, pointers to repository docs.
- A reference longer than 100 lines opens with a contents list.

## Form and wording

Choose the form of an instruction from the failure it fixes:

| Failure being fixed | Form to use |
|---|---|
| Output has the wrong shape, and the model has its own reason to add the unwanted part | a positive recipe that lists what the output contains, in order |
| A rare mistake with no competing incentive | a short prohibition |
| A required element keeps being omitted | a required slot in a template the model fills |
| Behavior depends on a condition | a conditional on a predicate the model can observe |

Keep recipes free of "unless" clauses, because each exception adds variance; a real exception becomes its own row or conditional.

Test wording empirically instead of arguing about it:

1. Run the failing case with no guidance. This is the control; if it passes, no wording is needed.
2. Run each candidate wording at least five times, each run in a fresh subagent.
3. Keep the wording that reliably produces the behavior; on a tie keep the shorter.

When the skill is one that leash itself installs (it lives under `internal/assets/skills/` in the leash repository) and it is new or renamed, add its cases to the skill routing test cases in `internal/components/agentguidance/testdata/routing/`. A user's project skill has no such fixtures; skip this step there.

## Registry behavior

- `lsh skill-registry refresh --cwd <project>` rebuilds the index of name, trigger text, scope and path. `lsh skill-registry list --cwd <project>` reads it and writes nothing.
- A delegating agent passes exact skill paths to the child instead of pasting skill text.
- `skill-improver` audits skills against this guide.

## Quality gates

- [ ] The frontmatter passes the rules above.
- [ ] The body is within budget and its sections are in order.
- [ ] Every reference resolves to a local file.
- [ ] The description is distinct from the descriptions of neighbouring skills.

## Refactor checklist

- [ ] Fix the frontmatter first, because a skill that does not load or route makes every other fix moot.
- [ ] Turn tutorial prose into rules, tables or a reference file.
- [ ] Trim by moving detail to `references/` or `assets/`, not by deleting it.
- [ ] Expose branching hidden in prose as a decision table.
- [ ] Report a conflict between two skills for a human to resolve.
