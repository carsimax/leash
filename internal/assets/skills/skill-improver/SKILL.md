---
name: skill-improver
description: "Trigger: improve skills, audit skills, refactor skills, skill quality. Audit existing skills against the style guide and propose fixes without losing intent."
license: Apache-2.0
metadata:
  author: gentleman-programming
  version: "1.0"
---

## Activation Contract

Use this skill to audit or upgrade skills that already exist: weak frontmatter, tutorial prose, bodies over budget, hidden branching. For a brand-new skill use `skill-creator`.

## Hard Rules

- Audit only, unless the user explicitly asks you to edit; an audit report is the default deliverable because rewrites change what agents do.
- Pick the guide in this order: `docs/skill-style-guide.md` in the repo, then `references/skill-style-guide.md` bundled here, then the inline rules of `skill-creator`.
- Treat each `SKILL.md` as the source of truth and keep its intent.
- Locate skills through the registry table or `lsh skill-registry list`.
- Move content into `references/` or `assets/` instead of deleting it, so nothing is lost silently.
- Leave a trigger you cannot justify unchanged and flag the ambiguity for a human; invented triggers misroute agents.

## Decision Gates

| Finding | Action |
|---|---|
| Frontmatter fails lint | Fix it first |
| Tutorial or background prose | Convert to rules, tables or a reference file |
| Body over budget | Trim by moving detail out |
| Branching hidden in prose | Surface it as a decision table |
| Two skills conflict | Report the conflict; do not rewrite either to resolve it |

## Execution Steps

1. Choose the guide as set under Hard Rules.
2. Locate the skills in scope.
3. Audit each skill against the gates above.
4. Write the report grouped by skill: each issue with its severity and the exact change you propose.
5. In apply mode only, make the approved edits and run `lsh skill-registry list` again to confirm the index.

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

- the skills audited and their paths;
- issues by severity;
- files changed (none in audit mode);
- whether to refresh the registry;
- ambiguities left for a human.

## References

- `docs/skill-style-guide.md`: the repo's normative style guide.
- `references/skill-style-guide.md`: bundled copy for installs where the repo guide is absent.
