# skill-registry

## 1. Role

Tells an agent how to rebuild the project's skill index: a generated file that lists the available skills by trigger text and path, so that the orchestrator and delegated agents can find the right skill. It holds no summaries or condensed rules; the skill body is always read from its own file. Loaded by the orchestrator, or invoked by the user, after skills were added, removed or edited, or on a direct request to update the registry.

Do not load it to write a skill (`skill-creator`), to audit one (`skill-improver`), or to pick a skill for a task (`lsh-skill-discovery`).

Should trigger:

- "I changed some skills, update the skill registry"
- "Index all available skills by trigger and path after the skill changes"
- "actualizar skills"
- "Rebuild the registry index of skills by trigger"

Near-misses:

- "Write a new skill for agent instructions" (skill-creator)
- "Find the right skill for this request before delegating" (lsh-skill-discovery)
- "Audit and improve the quality of our existing skills" (skill-improver)

## 2. Required behaviors

1. **Generate with the CLI.** The index is produced by `lsh skill-registry refresh --cwd <project>`. The command owns discovery, ordering, de-duplication and publication. Reason: the result then matches what the rest of the tooling expects, including skills the generator deliberately leaves out.
2. **Hand scanning is a fallback only.** The agent scans by hand only when the command is unavailable, and never publishes a hand-made index; it reports the gap.
3. **No other writers.** Hooks do not write the index, and a copy stored in Engram never stands in for the file.
4. **Keep the output out of commits.** `.atl/` is added to the project's `.gitignore`.
5. **Resolution rules to expect in the result.**

   | Situation | Outcome |
   |---|---|
   | A project skill and a global skill have the same name | the project skill wins |
   | The same skill is in several global locations | the first location in scan order wins |
   | No skills found | an empty index is valid |
   | A skill is handed to a child agent | pass the exact skill paths |

6. **Procedure.** Run the refresh command (`--force` requests a rewrite, but a file whose bytes would be identical is left untouched); read the command output for skills that were skipped or unreadable and report each.
7. **Report.** The project, the path `.atl/skill-registry.md`, the number of skills indexed, whether the index changed or was already current, and anything skipped or duplicated.
8. **References listed.** `docs/skill-style-guide.md` and `skills/_shared/skill-resolver.md`.

Facts from the CLI and generator that the skill may state (verified in code):

- Commands: `lsh skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <project>]` and `lsh skill-registry list [--json] [--cwd <project>]` (`internal/app/help.go:21-23`). `list` writes nothing.
- Output files: `.atl/skill-registry.md` and the cache `.atl/.skill-registry.cache.json` (`internal/skillregistry/registry.go:16-17`).
- Project scan order: `skills/`, `.claude/skills/`, `.pi/skills/`, `.agent/skills/`, `.agents/skills/`, `.atl/skills/`. Global scan order: `~/.pi/agent/skills`, `~/.config/agents/skills`, `~/.agents/skills`, `~/.claude/skills` (`registry.go:54-80`).
- Excluded silently: `_shared`, `skill-registry` itself, and names with one retired workflow prefix (`registry.go:34-35`). The skill text must not spell that prefix, because of the global ratchet described in the README.
- The refresh result reports `content-changed` or `unchanged` (`registry.go:122-126`).

No reference files of its own.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| File | `internal/assets/skills/skill-registry/SKILL.md` | structural; `internal/model/types.go:69`; `internal/catalog/skills_test.go:42` |
| `name` | `skill-registry` | frontmatter test |
| Must contain | `lsh skill-registry refresh --cwd <project>` | substring; `internal/assets/skill_registry_contract_test.go:17-19` |
| Must contain | `Scan by hand only when that command is unavailable` | substring; `skill_registry_contract_test.go:20-22` |
| Registry path | `.atl/skill-registry.md`; ignore entry `.atl/` | code; `internal/skillregistry/registry.go:16-19` |
| Description | free wording within the frontmatter rules | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "I changed some skills, update the skill registry"; "Index all available skills by trigger and path after the skill changes" | routing; `internal/components/agentguidance/testdata/routing/skill-registry.json` |
| Negative routing prompts | "Write a new skill for agent instructions" (owner `skill-creator`); "Find the right skill for this request before delegating" (owner `lsh-skill-discovery`) | routing; same file |
| Owner in other fixtures | top 3 for "Update the skill registry after I added a skill" (skill-creator) and "Rebuild the registry index of skills by trigger" (skill-improver) | routing |
| Accepted similarity | pairs with `lsh-skill-discovery`, `skill-creator`, `skill-improver` are accepted in the baseline; a pair with any other skill is not | routing baseline; `internal/components/agentguidance/testdata/routing/_baseline.json` |

Description tokens the routing prompts rely on: update, skill(s), registry, index, rebuild, changes, trigger, path. The stopword list removes "after", "all" and "trigger".

## 4. Relations

- Wraps the `lsh skill-registry` CLI (`internal/skillregistry`, `internal/app`).
- `_shared/skill-resolver.md:60` says this skill points to the resolver protocol; `skill-resolver.md:18` gives `lsh skill-registry list --cwd <project>` as the read-only way to see the full index.
- `skill-creator` runs the refresh command after creating a project skill; `skill-improver` runs `list` to locate skills and confirm the index.
- The registry excludes this skill from its own index (`registry.go:34`), so it is reached through Claude Code's native skill list, not through the registry table.

## 5. Size today

`SKILL.md`: 48 lines, 305 words.

## 6. Observations for the rewriter

- The second pinned substring begins with a capital letter and is an imperative fragment, so it has to open a sentence.
- "The first location in scan order wins" is not actionable without the order; the order is listed above and can be given, or the row can simply say the command decides.
- The reference `skills/_shared/skill-resolver.md` is written as a repository-style path; after install the file sits beside the skill directory as `../_shared/skill-resolver.md` (the form `lsh-judgment` uses). `docs/skill-style-guide.md` exists only in the leash repository and is unrelated to refreshing an index; consider dropping it.
- The `.gitignore` rule overlaps with the command's own behavior: the generator has an ignore helper and a `--no-gitignore` flag (`registry.go:155`). State that the command normally handles it and the agent only verifies.
- The table row about passing exact paths to a child is about using the index, not building it; it belongs to the resolver protocol.
- The fallback is thin: say what "report the gap" contains (that the command was unavailable, and that no index was written).
- Behavior evals: after "update the skill registry", a Bash call runs `lsh skill-registry refresh --cwd` with the project path; the agent does not write `.atl/skill-registry.md` with a file tool; with `lsh` missing from PATH, no index file is created and the report says so; the report gives the indexed count and changed/current status.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/skill_registry_contract_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/assets/skill_registry_contract_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
