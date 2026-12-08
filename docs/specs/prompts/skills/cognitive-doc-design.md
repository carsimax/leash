# cognitive-doc-design

## 1. Role

Patterns for shaping documentation so a skimming reader gets what they need with little effort. Loaded by whichever agent writes or reviews a document: a guide, README, RFC, onboarding or architecture document, a workflow description, a PR description or a review note. Also shipped as a repository maintainer skill at the repo root.

Do not load it for writing a skill (`skill-creator`), for terminal UI design (`tui-design`), for code comments, or for short chat answers.

Should trigger:

- "Help me write an onboarding guide for new engineers so it is easy to read"
- "Draft an RFC for the new architecture that reviewers can follow without getting overloaded"
- "Write an onboarding README for the project"
- "Write the PR description for this change"

Near-misses:

- "Create a new skill with valid frontmatter for our agent" (skill-creator)
- "Redesign the sidebar of the terminal interface" (tui-design)
- "Fix the typo in the README" (no structure decision)

## 2. Required behaviors

1. **Design for skimming.** The document is organized around what the reader needs first.
2. **Six patterns**, each with a concrete way to apply it:

   | Pattern | How it shows in the output |
   |---|---|
   | Answer first | The opening paragraph gives the outcome, who it is for and why, before any background |
   | Progressive disclosure | The common path is at the top; edge cases and history come later |
   | Chunking | One idea per section; a section holding two decisions is split |
   | Signposting | Headings name their content (for example a heading that says it holds rollback steps), and the text points to what comes next |
   | Recognition over recall | Tables, checklists and templates let the reader choose instead of remember |
   | Reviewer empathy | The text says what to look at first and what is out of scope |

3. **Default document shape**, used when the repository offers no stronger template: an outcome-oriented title; one paragraph covering what, for whom and why; a `## Quick path` section with three numbered steps, the last being a verification; a `## Details` section built as a two-column table of topic and decision; a `## Checklist`; a `## Next step`.
4. **PR and review documents.** Open with what to review first and what is out of scope; link the previous and next PR when the change is part of a chain; give each decision its own section; end with an acceptance checklist the reviewer can tick.
5. **Helper commands.** `git diff --name-only -- '*.md'` lists the documents a change touched; `gh pr view <PR_NUMBER> --json additions,deletions,changedFiles` gives a PR's size for its scope statement.

No reference files. The skill has no output contract today.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/cognitive-doc-design/SKILL.md` and root `skills/cognitive-doc-design/SKILL.md` | structural; `internal/model/types.go:71`; `internal/catalog/skills_test.go:43`; install asserted at `internal/cli/sync_test.go:3551` |
| Root copy | byte-identical today; no test compares them | convention |
| `name` | `cognitive-doc-design` | frontmatter test |
| Description | free wording within the frontmatter rules | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "Help me write an onboarding guide for new engineers so it is easy to read"; "Draft an RFC for the new architecture that reviewers can follow without getting overloaded" | routing; `internal/components/agentguidance/testdata/routing/cognitive-doc-design.json` |
| Negative routing prompts | "Create a new skill with valid frontmatter for our agent" (owner `skill-creator`); "Redesign the sidebar of the terminal interface" (owner `tui-design`) | routing; same file |
| Owner in other fixtures | top 3 for "Write an onboarding README for the project" (tui-design) | routing |

No substring test targets the body. Section headings today are When to Use, Core Patterns, Documentation Shape, PR and Review Docs, Commands; none is pinned.

Description tokens the routing prompts rely on: write, guide, README, RFC, onboarding, architecture, doc(s), reader, PR description. Avoid "skill", "frontmatter", "terminal" and "sidebar".

## 4. Relations

- Listed in the repo `CLAUDE.md` skill table (root copy).
- `chained-pr` produces the Chain Context block that the PR guidance here would sit alongside; neither file names the other.
- No `_shared` references.

## 5. Size today

`SKILL.md`: 53 lines, 342 words (embedded and root identical).

## 6. Observations for the rewriter

- This is the least constrained skill: only frontmatter and routing pin it.
- It does not follow the six-section skill layout and has no statement of what the agent reports. A short output statement (the document, the template used, and what was left out of scope) would align it with the others.
- The trigger list in the description (guide, README, RFC, onboarding, architecture, PR description) is wider than the "when to use" list in the body, which omits README and RFC. Align them.
- The default shape prescribes exactly three quick-path steps; that is a rigid number with no reason. Either explain (a short path a reader can hold in mind) or relax to "a few".
- There is no guidance on when not to restructure (existing template, user-specified format). The fallback clause for templates covers part of it; a user-given format should also win.
- The `gh` command reads from a remote; the installed safety rule requires authorization for remote operations. Note that the command applies when access is already authorized.
- The pattern names come from general cognitive-load and technical-writing vocabulary; describe them freshly.
- Behavior evals: for "write an onboarding guide", the first paragraph of the output states outcome, audience and reason; headings are descriptive; at least one table or checklist is present; edge cases come after the main path; for a PR description, the first lines say what to review first and what is out of scope, and the text ends with a checklist.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
