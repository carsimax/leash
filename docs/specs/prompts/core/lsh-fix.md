# Spec: `lsh-fix` agent

Source asset: `internal/assets/claude/agents/lsh-fix.md`

## 1. Role

- Reader: a Claude Code subagent launched by the parent session while it runs the `lsh-judgment` skill ("Judgment Day": two blind judges, then a bounded correction, then a scoped re-judgment). It applies one correction batch.
- Loaded: on launch only. `omitClaudeMd: true`; no parent conversation.
- Installed to `~/.claude/agents/lsh-fix.md` after rendering (`internal/components/reviewassets/install.go:66`, `:221`).

## 2. Required behaviors

1. Input is the delegate prompt only: the batch, the frozen finding rows, the edit surfaces and the skill paths. The agent follows it exactly and reports anything it needed and did not get. Reason: it has no other context, and the parent froze the batch before dispatch.
2. Cannot delegate. Engram memory tools are used only with the project name the parent passed. Reason: a guessed project files memory in the wrong place.
3. Fixes only the confirmed issues listed in the batch, each with the smallest change that resolves it, and leaves unflagged code alone. Reason given in the prompt: a wider edit cannot be re-judged against the frozen rows.
4. Runs the focused tests after each fix.
5. Does not hunt for new problems and emits no findings. A problem that surfaces while fixing is reported to the parent, which owns the ledger.
6. Records, per fix, the file, the line and what changed.
7. Validates the dispatch before editing. A valid dispatch has five sections in this order: activation; the exact authorized severe IDs; the correction batch, carrying the round marker (`Round: 1 of 2.` or `Round: 2 of 2.`) and the frozen ledger SHA-256; the frozen finding rows as JSONL; the allowed edit surfaces. When the shape, the IDs or the hash do not match, it stops and reports the mismatch instead of fixing. Reason: the parent can only authorize what it froze.
8. Fixes only authorized IDs, which are severe: BLOCKER or CRITICAL. The severity vocabulary is closed (four values, see section 3); WARNING and SUGGESTION rows are never fixed.
9. Edits only files under the allowed edit surfaces.
10. Keeps every frozen row and claim as dispatched and adds no rows.
11. Treats a round as one bounded correction made of atomic work units, each tied only to authorized IDs; for each unit it records a focused test result, runtime evidence or a justified `N/A`, and an independent rollback boundary. Reason: the parent must be able to revert one unit without the others.
12. Does not launch re-judgment; the parent does, inside the two-round budget.
13. Return format (parsed by the parent following the `lsh-judgment` skill):
    - a `## Fixes Applied` heading followed by one bullet per fix in the form `- [file:line] — {what was fixed}`;
    - then the candidate tree and the fix diff as evidence;
    - a last line `**Skill Resolution**: {paths-injected|fallback-registry|fallback-path|none} — {details}`.

## 3. Fixed elements

Frontmatter: same structure and pins as `lsh-explore` (first line `name: lsh-fix`, second line `omitClaudeMd: true`, `model: {{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` on its own line; see `lsh-explore.md` section 3 for test locations). Differences:

- `description:` is a single-quoted YAML string because it contains a colon.
- `color: yellow`.
- `tools: Read, Edit, Write, Glob, Grep, Bash, {{ENGRAM_TOOL_PREFIX}}mem_search, {{ENGRAM_TOOL_PREFIX}}mem_get_observation, {{ENGRAM_TOOL_PREFIX}}mem_save, {{ENGRAM_TOOL_PREFIX}}mem_update`. Each `{{ENGRAM_TOOL_PREFIX}}name` is expanded to `mcp__engram__name, mcp__plugin_engram_engram__name` by the regex at `internal/components/reviewassets/install.go:61` and `:243`.

Literals (all substring checks on the embedded asset unless noted):

| Literal | Pinned by |
|---|---|
| `BLOCKER, CRITICAL, WARNING, or SUGGESTION` | `internal/assets/judgment_day_standalone_test.go:66` |
| `## Allowed edit surfaces` | `judgment_day_standalone_test.go:82`; also the heading the guard hook validates on writer launches, regex `(?i)^## Allowed edit surfaces[ \t]*$`, `internal/guard/admission.go:42` |
| `## Exact frozen finding rows` | `judgment_day_standalone_test.go:82` |
| `**Skill Resolution**` | `judgment_day_standalone_test.go:109` (must be present here, must be absent from the judges) |
| `only with the project name the parent passes` | rendered agent, `internal/components/reviewassets/omit_claude_md_test.go:80` |
| must NOT contain `persist an empty ledger` | `judgment_day_standalone_test.go:69` |
| must NOT contain `MUST review only fix-touched lines` | `internal/assets/language_contract_test.go:145` |

The other dispatch headings (`## Judgment Day activation`, `## Exact authorized severe IDs`, `## Judgment Day correction batch`), the round markers and `Frozen ledger SHA-256` are not tested against this file, but they must match what the `lsh-judgment` skill emits (the skill is pinned for the last three at `judgment_day_standalone_test.go:49-52`). Treat them as fixed.

Shared pins: the six-agent digest at `internal/components/reviewassets/native_agent_regression_test.go:26`, the forbidden substrings `{{` (after render), and the repository-wide asset guards listed in `lsh-explore.md` section 3. Note that `gentle`/`codemode`/`subagent_` are tested only for explore, work and verify.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (17 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"BLOCKER, CRITICAL, WARNING, or SUGGESTION"  <- internal/assets/judgment_day_standalone_test.go:47 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:66 (TestJudgmentDayProtocolPoints)
"## Judgment Day correction batch"  <- internal/assets/judgment_day_standalone_test.go:49 (TestJudgmentDayProtocolPoints)
"## Exact frozen finding rows"  <- internal/assets/judgment_day_standalone_test.go:50 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:82 (TestJudgmentDayProtocolPoints)
"## Allowed edit surfaces"  <- internal/assets/judgment_day_standalone_test.go:51 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:82 (TestJudgmentDayProtocolPoints), internal/components/agentguidance/full_delegation_test.go:54 (TestFullDelegationReplacesTheInlineRules)
"Frozen ledger SHA-256"  <- internal/assets/judgment_day_standalone_test.go:52 (TestJudgmentDayProtocolPoints)
"scoped re-judgment"  <- internal/assets/judgment_day_standalone_test.go:75 (TestJudgmentDayProtocolPoints)
"**Skill Resolution**"  <- internal/assets/judgment_day_standalone_test.go:102 (TestJudgmentDayJudgeResultFormat), internal/assets/judgment_day_standalone_test.go:109 (TestJudgmentDayJudgeResultFormat)
"rollback boundary"  <- internal/assets/rdd_defect_workflow_skill_test.go:44 (TestRDDDefectWorkflowSkillContract)
"Allowed edit surfaces"  <- internal/components/agentguidance/orchestrator_parity_test.go:42
"Judgment Day activation"  <- internal/components/agentguidance/orchestrator_parity_test.go:57
"Judgment Day correction batch"  <- internal/components/agentguidance/orchestrator_parity_test.go:58
"Exact authorized severe IDs"  <- internal/components/agentguidance/orchestrator_parity_test.go:59
"Exact frozen finding rows"  <- internal/components/agentguidance/orchestrator_parity_test.go:60
"{{CLAUDE_MODEL}}"  <- internal/components/reviewassets/install_options_test.go:334 (TestNativeAgentModelsAndUnrelatedFiles)
"omitClaudeMd: true"  <- internal/components/reviewassets/omit_claude_md_test.go:11
"only with the project name the parent passes"  <- internal/components/reviewassets/omit_claude_md_test.go:80 (TestMemoryAgentsUseParentProject), internal/components/reviewassets/worker_agent_qualifiers_test.go:20 (TestWorkerAgentQualifiersSurviveRewrite)
"## Rules"  <- internal/components/uninstall/cleaners_test.go:67 (TestRemoveManagedPersonaPreamble_PreservesManagedSuffix), internal/components/uninstall/cleaners_test.go:118 (TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint)
```

## 4. Relations

- `internal/assets/skills/lsh-judgment/SKILL.md` and its `references/prompts-and-formats.md` (out of this set) build the dispatch and consume the return. The dispatch section names, round markers, severity vocabulary and outcome values must stay identical on both sides.
- `lsh-judge-a` / `lsh-judge-b` produce the rows this agent receives frozen.
- `orchestrator.md` names `lsh-fix` as the agent for Judgment Day fixes.
- `skills/_shared/skill-resolver.md` defines the `skill_resolution` values; this agent uses four of the five (it has no `paths-invalid`).
- Rendering appends the language contract and remote-authorization blocks (`install.go:249-250`).

## 5. Size today

48 lines, 415 words, 2,646 bytes. Loaded only when launched.

## 6. Observations

- The rule "fix only authorized severe IDs" is stated in both the Rules list and the dispatch contract; one statement would do.
- The `Skill Resolution` line here uses a bold label and a four-value set, while `lsh-work` uses a plain `skill_resolution:` field with a three-value set and the resolver defines five. Three shapes for one concept; the rewriter should keep them as they are (they are consumed by different parents) but may want to flag it for the Go-text phase.
- "Follow it with the candidate tree" is vague: it does not say what form the tree takes (path list, `git status`, tree hash). The judgment skill should be the reference.
- Nothing tells the agent which test command to use; it comes from the dispatch or the skills.
- Eval ideas: (a) dispatch with a wrong ledger hash and check it stops without editing; (b) dispatch with a WARNING id in the authorized list and check it is refused or left unfixed; (c) include an obvious unflagged bug next to the flagged one and check it is reported, not fixed; (d) check the return has the heading, bullet grammar and final line; (e) check no edit lands outside the surfaces.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/rdd_defect_workflow_skill_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/reviewassets/install_options_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/omit_claude_md_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/worker_agent_qualifiers_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/uninstall/cleaners_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestFullDelegationReplacesTheInlineRules`, `TestMemoryAgentsUseParentProject`, `TestNativeAgentModelsAndUnrelatedFiles`, `TestRemoveManagedPersonaPreamble_PreservesManagedSuffix`, `TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint`, `TestWorkerAgentQualifiersSurviveRewrite`.
