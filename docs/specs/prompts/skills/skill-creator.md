# skill-creator

## 1. Role

Guides an agent that writes a new skill: when a skill is warranted, how its file is structured, what the frontmatter must look like, how large it may be, and how to choose and test its wording. Loaded by the orchestrator or a writer agent when the user asks for a new skill or for agent instructions packaged as one.

Do not load it to audit or refactor existing skills (`skill-improver`), to rebuild the index (`skill-registry`), or to write documentation for people (`cognitive-doc-design`).

Should trigger:

- "Create a new skill for our agent with valid frontmatter"
- "I want to write agent instructions as an LLM-first skill, where do I start?"
- "Write a new skill for agent instructions"
- "Create a brand new skill from scratch with valid frontmatter"

Near-misses:

- "Audit and improve the quality of our existing skills" (skill-improver)
- "Update the skill registry after I added a skill" (skill-registry)
- "Find the right skill for this request before delegating" (lsh-skill-discovery)
- "Document how our deploy works" (ordinary documentation)

## 2. Required behaviors

1. **Decide whether a skill is warranted.** Create one for: a pattern agents repeat and need guidance on; project conventions that differ from generic practice; a complex workflow that needs steps; a decision tree, template or reference set that makes execution more reliable. Do not create one for a one-off task, generic documentation, a trivial pattern, or a rule better enforced in code or tests. If an existing skill covers the need, update that skill.
2. **Treat a skill as runtime instructions for a model**, not as documentation for people.
3. **Choose the style guide by precedence.** First the repository's `docs/skill-style-guide.md`; if absent, the copy bundled with this skill at `references/skill-style-guide.md`; if that is absent too, the inline fallback rules in the skill body. The report says which one was used.
4. **Triggers live in the description.** No separate keywords section.
5. **References point only to local files.**
6. **Body size.** Target 180 to 450 tokens; recommended maximum 700; hard maximum 1000.
7. **Imperative instructions with concrete gates.** No tutorials or background.
8. **Placement of supporting material.**

   | Need | Action |
   |---|---|
   | Code templates, schemas, fixtures | put them in `assets/` |
   | Concepts, edge cases, pointers to existing docs | link local files under `references/` |
   | A long explanation in the body | move it to a supporting file |
   | Several meaningful paths | add a compact decision table |
   | The skill must be found by delegation | put its trigger words in the description |

9. **Procedure.** Apply the chosen guide; confirm no such skill exists and the pattern is reusable; create `skills/{skill-name}/SKILL.md` with optional `assets/` and `references/` beside it; write the frontmatter (template below); write six sections in order (Activation Contract, Hard Rules, Decision Gates, Execution Steps, Output Contract, References); for a project skill, add it to the project's `CLAUDE.md` when that file lists skills, then run `lsh skill-registry refresh --cwd <project>` so the trigger is indexed.
10. **Frontmatter template.** Keys: `name` (the skill's directory name), `description` (a double-quoted single line of the form `Trigger: {words users or agents will say}. {What the skill does}.`), `license: MIT`, and `metadata` with `author` (a GitHub username placeholder, quoted) and `version: "1.0"`.
11. **Inline fallback rules.** The description is one physical quoted line that opens with the trigger words; at most 160 characters and never above 250; frontmatter carries `name`, `description`, `license`, `metadata.author`, `metadata.version`; supporting material goes in `assets/` or `references/`. One accepted example is shown (a Jira-task skill whose description starts with `Trigger:` and three trigger words, then one sentence). Rejected forms: a folded `>` description, a trailing `Keywords:` line, a description that begins with prose and puts the trigger last.
12. **Choose the form of an instruction from the failure it fixes.**

    | Failure being fixed | Form to use |
    |---|---|
    | Output has the wrong shape, and the model has its own reason to add the unwanted part | a positive recipe listing what the output contains, in order |
    | A rare mistake with no competing incentive | a short prohibition |
    | A required element keeps being omitted | a required slot in a template the model fills |
    | Behavior depends on a condition | a conditional on an observable predicate |

13. **Recipes carry no "unless" clauses.** Reason: each exception adds variance.
14. **Test wording empirically.** Run the failing case with no guidance first as the control; then run each candidate wording at least five times with fresh subagents; keep the wording that reliably produces the behavior; on a tie keep the shorter.
15. **Routing cases.** A new or renamed installed skill gets its cases added to the skill routing test cases.
16. **Report.** Files created or modified; which guide was applied (repo, bundled, inline); the `CLAUDE.md` or registry change; supporting files added.

### Reference file `references/skill-style-guide.md`

Opened when creating or auditing a skill and the repository's `docs/skill-style-guide.md` is not available. It is shipped identically inside `skill-improver`. Content:

- **Structure.** Seven parts in order: frontmatter; `## Activation Contract` (when it applies and when not); `## Hard Rules` (few, each with its scope); `## Decision Gates` (table or list mapping situation to action); `## Execution Steps` (numbered where order matters); `## Output Contract`; `## References` (local files only). A `## Compact Rules` section is not required, because the registry indexes triggers and the body is read in full when the skill loads.
- **Frontmatter.** `name` equals the directory; `description` is one quoted line beginning with `Trigger:`, then the words users or agents say, then one sentence on what the skill does, aiming for 160 characters or fewer; `license` and `metadata` with `author` and `version`; no other keys except `user-invocable` and `disable-model-invocation`.
- **Body size.** 180 to 450 tokens target, 700 recommended maximum, 1000 hard maximum; longer explanation moves to `references/`.
- **Do.** Imperative sentences a model can follow literally; scope and reason for each absolute rule; activation condition and the two or three most important rules at the top, because compaction keeps the top of a skill; tables for choices and checklists for multi-step flows; state whether a supporting script is run or only read; references one level deep from `SKILL.md`.
- **Do not.** A keywords section or trigger words repeated in the body; tutorials, history, background; large templates pasted in the body; links to files that do not exist locally; stacked emphasis words to raise priority (state the rule once, plainly).
- **Supporting files.** Templates, schemas, fixtures and generated examples in `assets/`; concepts, edge cases and pointers to repo docs in `references/`. A reference longer than 100 lines opens with a contents list.
- **Registry behavior.** `lsh skill-registry refresh` indexes name, trigger text, scope and path; a delegating agent passes exact skill paths to the child instead of pasting skill text; `skill-improver` audits against this guide.
- **Quality gates.** Frontmatter lints; body within budget and in order; every reference resolves locally; the description is distinct from neighbouring skills' descriptions.
- **Refactor checklist.** Frontmatter first; tutorial prose to rules, tables or a reference; trim by moving detail out, not deleting; expose hidden branching as a decision table; report conflicts between skills for a human to resolve.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| `SKILL.md` | whole file, byte for byte | golden; `testdata/golden/skills-claude-skill-creator.golden`, asserted at `internal/components/golden_test.go:147-148`. Regenerate with `go test ./internal/components -update` |
| Files | exactly two: `internal/assets/skills/skill-creator/SKILL.md` and `references/skill-style-guide.md` | structural; the file count of 2 is asserted at `internal/components/skills/inject_test.go:100,124,376`; the reference path at `inject_test.go:301-302` |
| `name` | `skill-creator` | frontmatter test; `internal/model/types.go:66`; `internal/catalog/skills_test.go:41` |
| Must contain | `docs/skill-style-guide.md` | substring; `inject_test.go:309-311` |
| Must contain | `references/skill-style-guide.md` | substring; `inject_test.go:312-314` |
| Minimum size | at least 100 bytes | structural; `inject_test.go:201-204` |
| Frontmatter boundary | the first line beginning with `---` after the opening delimiter ends the frontmatter in all three parsers, so the frontmatter template shown in the body must come after the real frontmatter is closed (it does today, inside a fenced block) | code; `internal/assets/skills_frontmatter_test.go:164-170` |
| Description | free wording within the frontmatter rules (regenerate the golden with it) | `skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "Create a new skill for our agent with valid frontmatter"; "I want to write agent instructions as an LLM-first skill, where do I start?" | routing; `internal/components/agentguidance/testdata/routing/skill-creator.json` |
| Negative routing prompts | "Audit and improve the quality of our existing skills" (owner `skill-improver`); "Update the skill registry after I added a skill" (owner `skill-registry`) | routing; same file |
| Owner in other fixtures | top 3 for "Create a new skill with valid frontmatter for our agent" (cognitive-doc-design), "Create a brand new skill from scratch with valid frontmatter" (skill-improver), "Write a new skill for agent instructions" (skill-registry) | routing |
| Accepted similarity | pairs with `lsh-skill-discovery`, `skill-improver`, `skill-registry` only | routing baseline; `testdata/routing/_baseline.json` |
| Preset position | fifth in the default preset | golden; `testdata/golden/skills-presets.json` |
| Thresholds stated to users | description 160 characters matches the test budget; 250 as the absolute ceiling is the skill's own statement, not a test | convention |

Description tokens the routing prompts rely on: create, new, skill, frontmatter, agent, instructions, LLM-first, write.

## 4. Relations

- `skill-improver` falls back to this skill's inline rules and ships the same style guide and the same "form and wording" section.
- Calls the `lsh skill-registry refresh` command; the routing-cases instruction refers to `internal/components/agentguidance/testdata/routing/`.
- The repository's `docs/skill-style-guide.md` (95 lines) is the normative source; the bundled reference is a separately worded edition of it, not a byte copy.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 103 | 673 |
| `references/skill-style-guide.md` | 75 | 523 |

## 6. Observations for the rewriter

- The skill exceeds the size it prescribes (roughly 900 or more tokens against a recommended 700). The "form and wording" section and the inline fallback rules are the natural candidates to move, but the reference file count is pinned at one, so they would have to go into the style-guide reference, which is shared with `skill-improver`. That is consistent, since both skills carry the same section today.
- The inline fallback rules repeat the frontmatter rules of the bundled guide. They exist for the case where both guides are missing; since the bundled guide is installed with the skill, that case is close to impossible. Ask the maintainer whether the third tier is still wanted; keep a minimal version if unsure, because `skill-improver` names it.
- The size budget appears in the skill body and in the reference.
- The style guide says the description must begin with `Trigger:`. The test only requires the substring anywhere, and two shipped skills (`chained-pr`, `work-unit-commits`) put the summary first; `work-unit-commits` is pinned that way. The rewritten guide should say "contains `Trigger:`, preferably first" or the shipped skills contradict it.
- The style guide prescribes six body sections; several shipped skills do not follow that exactly (`work-unit-commits` and `cognitive-doc-design` use other headings, `lsh-bench` omits two, `lsh-judgment`, `lsh-debugging`, `lsh-diagnose` and `chained-pr` add or rename sections). Either the guide allows deviation when a section would be empty, or it is stricter than practice. The repo guide's wording allows omitting a truly irrelevant section; the bundled edition dropped that allowance.
- The instruction to add routing cases applies to skills installed by leash, not to a user's project skill; say so, or a user's agent will look for a fixture directory that does not exist.
- Token counts are not measurable by the agent; give a rough word equivalent or a line count alongside.
- The `author` placeholder suggests a GitHub username while shipped skills use a full name; harmless, but pick one.
- Behavior evals: a created skill passes the five frontmatter rules; its body has the six headings in order; no keywords section; references resolve to files that exist; the report names the guide used; `lsh skill-registry refresh --cwd` was run for a project skill; asked to create a skill for a one-off task, the agent declines and says why; asked for a skill that duplicates an existing one, it proposes updating the existing skill.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
