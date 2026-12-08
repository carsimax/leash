# skill-improver

## 1. Role

Audits skills that already exist against the style guide and proposes precise fixes while preserving what each skill is for. Loaded by the orchestrator or a worker when the user asks to audit, improve, refactor or raise the quality of skills. Typical defects it looks for: frontmatter that fails the rules, tutorial-style prose, bodies over the size budget, branching buried in paragraphs.

Do not load it to create a skill from nothing (`skill-creator`) or to rebuild the index (`skill-registry`).

Should trigger:

- "Audit our existing skills and upgrade the ones with weak wording"
- "Improve the quality of this skill and refactor it to be LLM-first"
- "Audit and improve the quality of our existing skills"
- "This skill is too long, tighten it"

Near-misses:

- "Create a brand new skill from scratch with valid frontmatter" (skill-creator)
- "Rebuild the registry index of skills by trigger" (skill-registry)
- "Which skill should handle this request?" (lsh-skill-discovery)

## 2. Required behaviors

1. **Audit by default; edit only on explicit request.** The standard deliverable is a report. Reason: rewriting a skill changes what agents do.
2. **Choose the style guide by precedence.** The repository's `docs/skill-style-guide.md`; otherwise the bundled `references/skill-style-guide.md`; otherwise the inline rules of `skill-creator`.
3. **Each `SKILL.md` is the source of truth** and its intent is preserved.
4. **Locate skills through the registry.** Use the registry table or `lsh skill-registry list`.
5. **Move, do not delete.** Content taken out of a body goes to `references/` or `assets/`. Reason: nothing should disappear silently.
6. **Do not invent triggers.** A trigger that cannot be justified is left as it is and flagged for a human. Reason: made-up triggers send agents to the wrong skill.
7. **Finding-to-action rules.**

   | Finding | Action |
   |---|---|
   | Frontmatter fails the lint rules | fix it before anything else |
   | Tutorial or background prose | convert to rules, tables or a reference file |
   | Body over budget | trim by moving detail out |
   | Branching hidden in prose | present it as a decision table |
   | Two skills conflict | report the conflict; rewrite neither to settle it |

8. **Procedure.** Choose the guide; locate the skills in scope; audit each against the rules above; write a report grouped by skill, each issue with a severity and the exact change proposed; only in apply mode, make the approved edits and run `lsh skill-registry list` again to confirm the index.
9. **Form and wording guidance** (same content as in `skill-creator`): choose the instruction form from the failure being fixed (positive recipe for wrong-shaped output where the model has its own reason to add the unwanted part; short prohibition for a rare mistake with no competing incentive; required template slot for an element that keeps being omitted; conditional on an observable predicate for condition-dependent behavior); keep recipes free of "unless" clauses because each adds variance; test wording by running the failing case without guidance as the control and then each candidate at least five times with fresh subagents, keeping what reliably works and the shorter on a tie; a new or renamed installed skill adds its cases to the skill routing test cases.
10. **Report.** Skills audited with paths; issues by severity; files changed (none in audit mode); whether the registry needs a refresh; ambiguities left for a human.

### Reference file `references/skill-style-guide.md`

Identical to the file of the same name in `skill-creator`; see `skill-creator.md` for its content. Opened when the repository guide is unavailable. It is the standard audits are measured against, and it names this skill as the auditor.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/skill-improver/SKILL.md`, `references/skill-style-guide.md` | structural; `internal/model/types.go:67`; `internal/catalog/skills_test.go:47`; reference path asserted at `internal/components/skills/inject_test.go:301-302` |
| `name` | `skill-improver` | frontmatter test |
| Must contain | `docs/skill-style-guide.md` | substring; `inject_test.go:309-311` |
| Must contain | `references/skill-style-guide.md` | substring; `inject_test.go:312-314` |
| Bundled guide | byte-identical to `skill-creator`'s today | convention (no test) |
| Description | free wording within the frontmatter rules | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "Audit our existing skills and upgrade the ones with weak wording"; "Improve the quality of this skill and refactor it to be LLM-first" | routing; `internal/components/agentguidance/testdata/routing/skill-improver.json` |
| Negative routing prompts | "Create a brand new skill from scratch with valid frontmatter" (owner `skill-creator`); "Rebuild the registry index of skills by trigger" (owner `skill-registry`) | routing; same file |
| Owner in other fixtures | top 3 for "Audit and improve the quality of our existing skills" (skill-creator) | routing |
| Accepted similarity | pairs with `lsh-skill-discovery`, `skill-creator`, `skill-registry` only | routing baseline; `internal/components/agentguidance/testdata/routing/_baseline.json` |
| CLI | `lsh skill-registry list [--json] [--cwd <project>]` | code; `internal/app/help.go:23` |

Description tokens the routing prompts rely on: improve, audit, refactor, skills, quality, existing, style, guide. Keep "create", "new", "frontmatter", "registry", "index" out of it.

## 4. Relations

- Depends on `skill-creator` for the third-tier fallback rules and shares its style guide and wording section.
- Uses the `lsh skill-registry list` command.
- The bundled style guide's registry paragraph names this skill.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 69 | 520 |
| `references/skill-style-guide.md` | 75 | 523 |

## 6. Observations for the rewriter

- The "form and wording" section is duplicated word for word from `skill-creator`. Put it once in the shared style guide (both skills ship that file) and point to it from both bodies; that also brings both bodies inside their own budget.
- The last bullet of that section (routing cases for new or renamed skills) concerns creation, not auditing.
- The report asks for severities but defines no scale. Either define one (for example: breaks loading or routing; misleads the agent; style) or say that a short scale is to be stated in the report.
- "Apply mode" is used in the steps but introduced only implicitly by the audit-only rule; name the two modes once.
- The procedure re-runs `list` after edits, which confirms discovery but does not rebuild the index; the report separately asks whether a refresh is needed. Say that `lsh skill-registry refresh --cwd <project>` is the rebuild and `list` is the read-only check.
- "The registry table" refers to the table injected at session start or the file `.atl/skill-registry.md`; say which.
- The frontmatter "lint" has no command an agent can run outside the leash repository; the rules are those in the style guide. Say the check is done by reading against those rules.
- Behavior evals: asked to "audit" a flawed skill, the agent edits no file and returns a per-skill report with a proposed change per issue; asked to "fix" it, edits happen and removed text reappears under `references/`; a conflict planted between two skills is reported and neither is rewritten; an unjustified trigger is flagged, not replaced; the report states which guide was used.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
