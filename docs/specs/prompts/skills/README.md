# Skill behavior specifications

These files specify, in descriptive form, what each installed skill under `internal/assets/skills/` must make an agent do. They exist so that a writer who has never seen the current skill text can produce a new one. Each spec states behavior and facts, plus the literals that tests or Go code depend on. Everything outside the "Fixed elements" sections is free to be worded and ordered differently.

## Skills

There are 13 skill directories plus `_shared` (not specified here). `TestEmbeddedAssetCount` counts 14 directories because it includes `_shared`.

| Skill | Files | Default install | Root copy in `skills/` | Spec |
|---|---|---|---|---|
| `chained-pr` | `SKILL.md`, `references/chaining-details.md` | yes | no | `chained-pr.md` |
| `cognitive-doc-design` | `SKILL.md` | yes | yes | `cognitive-doc-design.md` |
| `go-testing` | `SKILL.md`, `references/examples.md` | yes | no | `go-testing.md` |
| `lsh-bench` | `SKILL.md` | no (contributor) | yes | `lsh-bench.md` |
| `lsh-debugging` | `SKILL.md` | yes | no | `lsh-debugging.md` |
| `lsh-diagnose` | `SKILL.md`, `references/recipes.md` | yes | no | `lsh-diagnose.md` |
| `lsh-judgment` | `SKILL.md`, `references/prompts-and-formats.md` | yes | no | `lsh-judgment.md` |
| `lsh-review-defect-workflow` | `SKILL.md` | no (contributor) | yes | `lsh-review-defect-workflow.md` |
| `skill-creator` | `SKILL.md`, `references/skill-style-guide.md` | yes | no | `skill-creator.md` |
| `skill-improver` | `SKILL.md`, `references/skill-style-guide.md` | yes | no | `skill-improver.md` |
| `skill-registry` | `SKILL.md` | yes | no | `skill-registry.md` |
| `tui-design` | `SKILL.md`, `NOTICE.md`, five files in `references/` | yes | no | `tui-design.md` |
| `work-unit-commits` | `SKILL.md` | yes | yes | `work-unit-commits.md` |

"Default install" follows `internal/components/skills/presets.go:6-31` and the preset golden `testdata/golden/skills-presets.json`. The two contributor skills are installed only through an explicit `--skills` selection.

Skill IDs are Go constants (`internal/model/types.go:65-77`) and catalog names (`internal/catalog/skills_test.go:39-52`). Renaming a directory means changing those, the routing fixture file name and the preset golden.

## Frontmatter rules (all skills)

Enforced by `internal/assets/skills_frontmatter_test.go:27-89` (structural check, every embedded `SKILL.md`):

1. The file starts with `---` on its own line and the frontmatter ends at the next line that begins with `---`. Nothing may precede the opening delimiter.
2. `name:` equals the directory name.
3. `description:` is a quoted scalar (single or double quotes) on one physical line. Block scalars (`>`, `|`) fail.
4. The description is at most 160 characters (runes, quotes excluded) and contains the substring `Trigger:`. The only exception is `lsh-bench`, with a budget of 194.
5. Top-level keys are limited to `name`, `description`, `license`, `metadata`, `version`, `user-invocable`, `disable-model-invocation`. A top-level line without a colon fails the parser.

Current convention, not test-enforced: `license: MIT`, and `metadata` holding `author: Maximiliano Carsi` and a quoted `version`. Every skill is at `"1.0"` except `lsh-judgment` at `"1.8"`.

Two other parsers read the same frontmatter and must keep working:

- `internal/skillregistry/registry.go:294-341` reads `name` and `description` with a line regex; it strips matching outer quotes and collapses whitespace.
- `internal/components/agentguidance/routing_eval_test.go:247-267` parses the frontmatter with a YAML library, so the description must be valid YAML when quoted (escape inner double quotes or use single quotes).

## Checks that apply to every file in every skill

| Constraint | Kind | Location |
|---|---|---|
| No line matches `(?i)sdd|openspec` (also catches those letters inside longer words and in file names) | substring ratchet | `internal/assets/retired_workflow_ratchet_test.go:21-63` |
| Each file is at least 50 bytes and not blank | structural | `internal/assets/assets_test.go:401-438` (check at line 426) |
| The phrase `launched together` must be followed directly by ` in one turn`; the phrase `in background when background mode is on` is banned | substring | `internal/assets/assets_test.go:224-250` |
| `--agent <id>` or `agent: <id>` must not name a real runtime identity such as `claude-code` | regex | `internal/assets/runtime_identity_test.go:15-60` |
| None of `do NOT invoke the dispatcher`, `do not invoke the dispatcher`, ``always emits `artifactStore: openspec` ``, `cannot observe Engram-backed` | substring | `internal/assets/store_branching_absence_test.go:18-44` |
| Every skill directory holds a `SKILL.md`; 14 directories under `skills/` including `_shared` | structural | `internal/assets/assets_test.go:645-684` |
| Retired directories `branch-pr`, `issue-creation`, `comment-writer`, `systemic-issue-triage` stay absent | structural | `internal/assets/assets_test.go:890-896` |

## Tests and regeneration commands that pin skill text

| Pin | What it holds | Command to regenerate |
|---|---|---|
| Byte-exact goldens `testdata/golden/skills-claude-go-testing.golden` and `testdata/golden/skills-claude-skill-creator.golden` | The installed `SKILL.md` of `go-testing` and `skill-creator`, which today equal the embedded files byte for byte | `go test ./internal/components -update`, then review the diff and run again without the flag (`internal/components/golden_test.go:134-149`) |
| Preset golden `testdata/golden/skills-presets.json` | Skill names and order of the default preset | same command |
| Routing evaluation `internal/components/agentguidance/testdata/routing/<skill>.json` | Two positive prompts and two negative prompts (with owner) per installed skill | fixtures are edited by hand |
| Routing baseline `internal/components/agentguidance/testdata/routing/_baseline.json` | Positive accuracy 1, negative accuracy 1, six accepted near-duplicate description pairs | `go test ./internal/components/agentguidance -run '^TestSkillRouting' -update`; the floors only rise |
| Root copies | See below | copy the embedded file over the root file |
| Substring contracts | Listed per skill in each spec | none; edit the text or the test |

### How the routing evaluation scores descriptions

`TestSkillRouting` (`routing_eval_test.go:358-423`) installs all embedded skills plus nine generated `lsh-*` on-demand skills (22 descriptions in total), then ranks each fixture prompt against the descriptions with BM25. No model is called.

- Tokens: lowercase, split on anything that is not a letter or digit, one-character tokens dropped, stopwords dropped (the list at `routing_eval_test.go:65-75` includes `trigger`, `use`, `help`, `how`, `after`, `all`), then a light stem that strips `ing`, `ed`, `es`, `s` when more than three characters remain.
- A positive prompt passes when its skill ranks in the top 3.
- A negative prompt passes when the skill under test is not ranked first and the named owner is in the top 3.
- Both accuracies are currently 1.0, so a single misroute fails the test.
- Two descriptions whose TF-IDF cosine reaches 0.30 fail unless the pair is in the baseline. The accepted pairs are the six combinations of `lsh-skill-discovery`, `skill-creator`, `skill-improver`, `skill-registry`. Any new pair has to be reworded away or accepted with `-update`.

Consequence for rewriters: a description must keep enough of the words its positive prompts use, and must not absorb the vocabulary of prompts another skill owns. Each spec quotes the fixture prompts. A renamed or new installed skill needs its own fixture with at least two positives and one negative whose owner is another installed skill (`routing_eval_test.go:271-318`).

### Root copies

Four skills also exist at the repository root under `skills/<name>/SKILL.md`. They are the maintainer skills listed in the repo `CLAUDE.md` table, and all four pairs are byte-identical today.

| Skill | Test | Strength |
|---|---|---|
| `lsh-bench` | `internal/assets/bundled_skills_test.go:10-27` | byte-identical |
| `lsh-review-defect-workflow` | `internal/assets/rdd_defect_workflow_skill_test.go:19-25` | byte-identical |
| `work-unit-commits` | `internal/assets/skill_text_parity_test.go:21-34` | the description line must match in both files; nothing else is compared |
| `cognitive-doc-design` | none | parity is convention only |

Treat all four as byte-identical: write the embedded file, then copy it to the root.

### Build state note

At the time these specs were written, `go test ./internal/assets` and `go test ./internal/components/agentguidance` did not build, because `internal/catalog` had no non-test Go files in the working tree (packages mid-rewrite). Every pin here was established by reading the tests, not by running them.

## Third-party notices that must be kept

| Where | What must survive |
|---|---|
| `tui-design/NOTICE.md` (installed with the skill; `internal/components/skills/inject_test.go:80` requires the file to exist and be non-empty) | Statement that the skill text is original; credit to impeccable by Paul Bakaus, Apache-2.0, `https://github.com/pbakaus/impeccable`; the list of ideas taken (named design commands, critique scored with P0 to P3 severities, operate-mode guidance, product and design context files, an anti-pattern catalog); statement that no impeccable files are redistributed and the name appears only as credit |
| `lsh-debugging/SKILL.md` | Credit line: method adapted from the MIT-licensed agent-skills (debugging-and-error-recovery), superpowers (systematic-debugging) and gsd-core (debug log and debugger philosophy), rewritten for leash |
| `lsh-diagnose/SKILL.md` | Credit line: method adapted from the MIT-licensed superpowers (diagnosing-superpowers), rewritten for leash |

The routing evaluation's design credit (agent-skills, MIT) lives in the Go test comment, not in a skill.

## Dependencies between skills and other assets

| Skill | Refers to | Referred to by |
|---|---|---|
| `chained-pr` | delivery-strategy tokens shared with `work-unit-commits`; remote-authorization rule (`lsh-safety`) | `work-unit-commits`; the orchestrator's skill-discovery hint in `_shared/lsh-orchestrator-sections.md:188`; ODD routing text in `internal/components/agentguidance/routing.go:207` |
| `work-unit-commits` | `chained-pr` | `chained-pr` routing negative; repo `CLAUDE.md` |
| `go-testing` | `lsh-debugging` (hand-off for failures) | `evals/scenarios.go:152-165`; many CLI install tests use it as the sample skill |
| `lsh-debugging` | agents `lsh-explore`, `lsh-work`; Engram `mem_save` | `go-testing`, `lsh-diagnose`, `_shared/lsh-orchestrator-sections.md:95`, `evals/scenarios.go:167-190` |
| `lsh-diagnose` | agent `lsh-explore`; `lsh-debugging`; leash state under `~/.lsh` | none |
| `lsh-judgment` | agents `lsh-judge-a`, `lsh-judge-b`, `lsh-fix`; `_shared/review-ledger-contract.md`; `_shared/skill-resolver.md` (skill resolution values) | the three agent files; `_shared/skill-resolver.md:60` |
| `lsh-review-defect-workflow` | review kill switch, bench journeys (`lsh-bench`), CodeGraph | repo `CLAUDE.md` |
| `lsh-bench` | none | repo `CLAUDE.md` |
| `skill-creator` | repo `docs/skill-style-guide.md`; own bundled guide; `skill-registry` (the CLI) | `skill-improver` (inline fallback rules) |
| `skill-improver` | `skill-creator`; repo and bundled style guide; `lsh skill-registry list` | the bundled style guide names it as the auditor |
| `skill-registry` | `lsh skill-registry` CLI; `docs/skill-style-guide.md`; `_shared/skill-resolver.md` | `skill-creator`, `skill-improver`, `_shared/skill-resolver.md:60` |
| `cognitive-doc-design` | none | repo `CLAUDE.md` |
| `tui-design` | own `NOTICE.md` and references | none |

`skill-creator/references/skill-style-guide.md` and `skill-improver/references/skill-style-guide.md` are byte-identical today. No test compares them, but they are meant to be one document shipped twice, and both differ in wording from the repo's `docs/skill-style-guide.md` (95 lines), which stays the normative source.

## Spec layout

Each spec has six sections: Role, Required behaviors, Fixed elements, Relations, Size today, Observations for the rewriter. Literal kinds used in section 3:

- **golden**: byte-exact file comparison.
- **parity**: byte-identical to another file.
- **substring**: a test asserts `strings.Contains` on the text.
- **forbidden**: a test asserts the text is absent.
- **routing**: a fixture prompt ranked against the description.
- **code**: Go code or another asset parses or matches the literal, without a direct test on this skill.
- **convention**: nothing enforces it; keep it unless there is a reason.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/bundled_skills_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/rdd_defect_workflow_skill_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/retired_workflow_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/runtime_identity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skill_text_parity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/store_branching_absence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
