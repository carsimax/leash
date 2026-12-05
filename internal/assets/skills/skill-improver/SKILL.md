---
name: skill-improver
description: "Trigger: audit, improve, refactor or tighten existing skills, weak wording, LLM-first quality. Audits skills against the style guide and proposes fixes."
license: MIT
metadata:
  author: Maximiliano Carsi
  version: "1.0"
---

# Skill Improver

Produces an audit of existing skills against the style guide, with an exact fix per issue, and applies those fixes when asked to.

## Activation Contract

Applies to skills that already exist. Writing a skill from nothing belongs to `skill-creator`; rebuilding the index belongs to `skill-registry`.

Two modes:

- **Audit** (default): the deliverable is a report and no file changes, because rewriting a skill changes what agents do.
- **Apply**: only when the user explicitly asks for the edits (fix, apply, rewrite). Make the changes the user approved and no others.

## Hard Rules

- Apply the first style guide that exists, in this order: the repository's `docs/skill-style-guide.md`, the bundled `references/skill-style-guide.md`, the fallback rules in `skill-creator`.
- Treat each `SKILL.md` as the source of truth for its skill and preserve its intent: change how it says things, not what it is for.
- Move content, do not delete it: text taken out of a body goes to that skill's `references/` or `assets/`, so nothing disappears silently.
- Leave a trigger you cannot justify as it is and flag it for a human, because an invented trigger sends agents to the wrong skill.
- Check frontmatter by reading it against the style guide's frontmatter rules; outside the leash repository there is no lint command to run.

## Decision Gates

| Finding | Action |
|---|---|
| Frontmatter breaks the style guide's rules | fix it before anything else |
| Tutorial or background prose | convert it to rules, tables or a reference file |
| Body over budget | trim by moving detail out |
| Branching hidden in prose | present it as a decision table |
| Two skills conflict | report the conflict; rewrite neither to settle it |
| An instruction is in the wrong form, or two wordings compete | follow "Form and wording" in the style guide |

Severity scale for the report:

| Severity | Meaning |
|---|---|
| blocking | breaks loading or routing: invalid frontmatter, missing or misleading trigger, dead reference |
| misleading | misleads the agent: conflicting or ambiguous rules, hidden branching, an unscoped absolute |
| style | over budget, tutorial prose, section order |

## Execution Steps

1. Pick the style guide and read it.
2. Locate the skills in scope with `lsh skill-registry list --cwd <project>`, or from the skill table injected at session start when the command is unavailable.
3. Audit each skill against the rules and tables above.
4. Write the report, grouped by skill: each issue with its severity and the exact change proposed.
5. Apply mode only: make the approved edits, then run `lsh skill-registry list --cwd <project>` to confirm the skills are still discovered. `list` is read-only; when a name, description or path changed, the rebuild is `lsh skill-registry refresh --cwd <project>`.

## Output Contract

Report the skills audited with their paths, the style guide used, the issues by severity, the files changed (none in audit mode), whether the registry needs a refresh, and the ambiguities left for a human.

## References

- `references/skill-style-guide.md`: read when the repository has no `docs/skill-style-guide.md`, and for "Form and wording" when judging or testing an instruction's wording.
