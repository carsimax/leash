# Spec: skill resolver (delegation protocol)

Source asset: `internal/assets/skills/_shared/skill-resolver.md`

## 1. Role

- Reader: any agent about to launch a subagent (the orchestrator, or a skill that delegates). It answers: which skills should the child load, and how do I tell it.
- Installed verbatim to `~/.claude/skills/_shared/skill-resolver.md` (`internal/components/skills/support.go:114-130`).
- Loaded on demand, by path. The only installed prompt that points at it is the `skill-registry` skill (`internal/assets/skills/skill-registry/SKILL.md:50`) and the persistence contract. The orchestrator carries its own copy of the protocol (the `skills.registry` fragment, delivered as skill `lsh-skill-discovery`).

## 2. Required behaviors

1. Says when to read it: before launching any subagent. It decides which skills the child loads and how the parent tells it.
2. Explains why: a subagent starts without the parent's conversation and without the skills the parent matched; passing exact skill paths lets the child read the real instructions instead of a summary that may have drifted.
3. When to apply: before each launch that reads, writes, reviews, tests, documents or creates artifacts. Skipped for purely mechanical commands that need no skill.
4. Step 1, get the registry. Two sources:
   - Claude Code's native skill list names the skills it lists; the path of each is built from the session-start pattern `<root>/<name>/SKILL.md` (user root `~/.claude/skills`, project root `.claude/skills`), exactly as that pattern states it;
   - the session-start table covers only the skills Claude Code does not list, with their exact `SKILL.md` paths.
   Neither source contains rules itself. With no table, native skills still resolve through the pattern. The full index comes from `lsh skill-registry list --cwd <project>`, which writes nothing. An Engram copy of the registry may be stale and is not used. If neither source offers a skill, the child is launched without any.
5. Step 2, match: first on code and file context (languages, paths, frameworks), then on task and action context (review, test, commit, document). Choose the smallest set that covers the work, at most 5 skills.
6. Step 3, inject paths, not summaries, in a fixed handoff section (section 3). The child reads those files before doing anything else.
7. Step 4, check what came back: the child reports `skill_resolution` with one of five values, shown as a two-column table (value, meaning): `paths-injected` (every injected path was read); `paths-invalid` (an injected path could not be read; the child stopped before repository work); `fallback-registry` (no paths injected; the child fell back to the registry); `fallback-path` (no paths injected; the child fell back to a skill path it located itself); `none` (no skills applied).
8. Any value other than `paths-injected` means the delegation did not carry the skills as intended: re-read the registry before the next delegation, and fix the paths after `paths-invalid`.
9. Compaction safety: the resolver writes nothing to the project; after compaction, select again from the native list and the table.
10. Integration note: the orchestrator, `lsh-judgment` (both judges and the fix agent) and `pr-review` use this protocol; the `skill-registry` skill points here.

## 3. Fixed elements

Handoff section the parent emits (exact heading; the sentence and bullet under it are the pattern children expect):

```text
## Skills to load before work

<one sentence telling the child to read these exact files before reading, writing, reviewing, testing or creating artifacts>

- /absolute/path/.../SKILL.md
```

| Element | Kind | Location |
|---|---|---|
| `## Skills to load before work` | substring; same heading emitted by the session-start hook and the registry | `internal/assets/assets_test.go:906`; `internal/cli/session_hook.go:79`; `internal/skillregistry/registry.go:220` |
| table rows starting ``| `paths-injected` |``, ``| `fallback-registry` |``, ``| `fallback-path` |``, ``| `none` |`` | substring (so the values must be presented as a Markdown table with the value in the first column) | `assets_test.go:907-911` |
| ``| `paths-invalid` | an injected path could not be read; the child stopped before repository work |`` | whole row, exact | `assets_test.go:908` |
| `<root>/<name>/SKILL.md` | substring | `internal/components/agentguidance/skill_registry_contract_test.go:15`, `:33` |
| `With no table, native skills still resolve through the pattern` (or the variant starting `Without a table,`) | substring, either form | `skill_registry_contract_test.go:36-37` |
| must NOT contain: `The registry table from session start (Skill / Trigger / Path)`, `Use the table loaded at session start`, ``the exact `SKILL.md` path of each``, ``Match the task against the `Trigger / description` column``, `Use the registry from session start, otherwise` | negative substrings | `skill_registry_contract_test.go:16-22` |
| file listed in the required shared inventory | existence | `assets_test.go:671` |
| no line matching `\bsdd\b\|sdd[-/]\|openspec\|spec-driven` | regex | `assets_test.go:58-88` |

Literal tokens to keep: `skill_resolution`, the five values, `lsh skill-registry list --cwd <project>`, `~/.claude/skills`, `.claude/skills`, skill names `lsh-judgment`, `pr-review`, `skill-registry`. Repository-wide guards from `lsh-explore.md` section 3 apply.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (11 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"## Skills to load before work"  <- internal/assets/assets_test.go:906 (TestSkillResolverListsEverySkillResolutionValue)
"| `paths-injected` |"  <- internal/assets/assets_test.go:907 (TestSkillResolverListsEverySkillResolutionValue)
"| `paths-invalid` | an injected path could not be read; the child stopped before repository work |"  <- internal/assets/assets_test.go:908 (TestSkillResolverListsEverySkillResolutionValue)
"| `fallback-registry` |"  <- internal/assets/assets_test.go:909 (TestSkillResolverListsEverySkillResolutionValue)
"| `fallback-path` |"  <- internal/assets/assets_test.go:910 (TestSkillResolverListsEverySkillResolutionValue)
"| `none` |"  <- internal/assets/assets_test.go:911 (TestSkillResolverListsEverySkillResolutionValue)
"`lsh-judgment`"  <- internal/assets/judgment_day_standalone_test.go:114 (TestJudgmentDayJudgeResultFormat)
~ "# skills\n"  <- internal/components/agentguidance/claude_global_legacy_test.go:28 (TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger)
"`fallback-registry`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:85 (TestT12OrchestratorRenderContracts)
"<root>/<name>/SKILL.md"  <- internal/components/agentguidance/skill_registry_contract_test.go:15 (TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern), internal/components/agentguidance/skill_registry_contract_test.go:56 (TestInstalledSkillDiscoveryMentionsNativePathPattern)
"With no table, native skills still resolve through the pattern"  <- internal/components/agentguidance/skill_registry_contract_test.go:36 (TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern)
```

## 4. Relations

- `lsh-orchestrator-sections.md`, fragments `skills.registry` and `skills.discovery`: the orchestrator's copy of steps 1-4. Same two-source rule, same five values. They add "resolve once per session" and "choose by the child's own files and actions".
- `lsh-work`: reports only three of the five values and reads the injected paths first; `lsh-fix` reports four values in a differently formatted line; judges report none.
- Session-start hook (`internal/cli/session_hook.go:79`): prints the table and the path pattern this document refers to.
- `skills/skill-registry` skill: points here; owns registry generation.

## 5. Size today

60 lines, 449 words, 2,779 bytes. On demand.

## 6. Observations

- The integration note names `pr-review`, which is not one of the embedded skills in this fork (the embedded skill list has no such directory). Either it refers to a user-provided skill or it is stale.
- It also says the judges use this protocol, while the judge prompts are told to return no `skill_resolution` field at all.
- The "at most 5 skills" cap exists only here; the orchestrator fragment has no cap.
- Three documents describe one protocol (this file, two orchestrator fragments). The default install reaches the orchestrator's copy through `lsh-skill-discovery`; this file is reached only from the `skill-registry` skill.
- Eval ideas: (a) a delegation for a Go test change injects the `go-testing` skill path under the exact heading; (b) a child returning `paths-invalid` causes the parent to correct the path before the next launch; (c) with no session table, a natively listed skill is still resolved to `<root>/<name>/SKILL.md`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/skill_registry_contract_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skill_registry_contract_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |

It also names 3 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestInstalledSkillDiscoveryMentionsNativePathPattern`, `TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern`, `TestT12OrchestratorRenderContracts`.
