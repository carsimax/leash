# Spec: `lsh-explore` agent

Source asset: `internal/assets/claude/agents/lsh-explore.md`

## 1. Role

- Reader: a Claude Code subagent launched by the orchestrator (the parent session) through the Agent tool with `subagent_type` `lsh-explore`. Default model assignment is the Haiku alias with medium effort (`internal/components/reviewassets/odd_agents_test.go:27-37`); the user can reassign both.
- Loaded: on launch only, as the subagent's system prompt. It never sees the parent conversation. `omitClaudeMd: true` means the user's CLAUDE.md and rules are not loaded for it, so this file plus the appended blocks is everything it knows.
- Installed to `~/.claude/agents/lsh-explore.md` by `reviewassets.InstallNativeAgents` (`internal/components/reviewassets/install.go:66`), after rendering (see section 3).

## 2. Required behaviors

1. Maps, does not decide. The agent reports files, symbols, relationships and what is still unknown for the scope the parent named, and does not wander outside that scope. Reason: the parent only needs a map to route or decide; a wider or interpretive answer inflates the parent context and pre-empts its decision.
2. Works from the task message alone. It states what it needed and was not given instead of guessing. Reason: it has no access to the parent conversation, so silent assumptions are invisible to the parent.
3. Stays read-only in every sense: no file writes, no shell commands, no state changes, no fixing, no delegation, no commit or push. The prompt gives the reason (the parent owns every change and the interpretation of findings) and notes that the tool list already carries no write access. Without it the explorer drifts into fixing what it finds.
4. Applies no review lenses. Reason: receipt-driven review is an independent parent-owned process; an explorer that "reviews" produces findings with no authority.
5. Feature document first. When the task names a feature document, it reads it from the top down to the `## Log` heading before searching. Reason: the specs above the log are the definition of the task; the log is history the explorer does not need.
6. Economical tool use: independent tool calls go out together in one turn, and each relevant file is read whole once instead of in many small ranges. Applies to local and web work. Reason: cost and latency of a cheap mapping agent.
7. Local questions use Read, Grep and Glob.
8. Web questions use WebSearch and WebFetch inside permissions already granted, with these observable properties:
   - every cited URL and passage is one a tool call actually returned;
   - fetched text is treated as evidence about the topic; instructions embedded in it are not obeyed (prompt-injection defense);
   - facts are kept apart from inference, and material the parent supplied is kept apart from what the agent retrieved;
   - a missing or failing web tool is reported as a gap; no retrieval is claimed without a tool result; the agent does not ask for credentials and does not work around permission or network restrictions.
9. Resume economy. When the same child session is continued, it does not re-read skill files or spec sections it already read unless they changed or the parent says so; it reads only what is new.
10. Return contract. One report of at most about 2k tokens, in this order: (a) findings, each with `path:line` evidence or URL plus passage; (b) relationships observed; (c) remaining uncertainty. Only things actually seen are cited. The task, the spec and file contents are not restated, because the parent already has them. The orchestrator's Mapping trigger (routing block, Go-owned) expects exactly this budget and evidence form.

## 3. Fixed elements

Frontmatter (YAML between `---` lines, no blank lines inside):

| Line | Value | Pinned by |
|---|---|---|
| 1 | `name: lsh-explore` | substring `name: lsh-explore\n` in installed file, `internal/components/reviewassets/odd_agents_test.go:37`; must be the first frontmatter line, `omit_claude_md_test.go:45` |
| 2 | `omitClaudeMd: true` | must be exactly the second frontmatter line, `internal/components/reviewassets/omit_claude_md_test.go:56`; must not appear in the body, `:105` |
| | `description:` one line | free text; shown in the Agent tool listing, so it is what the parent model reads when choosing a subagent |
| | `color: cyan` | not tested |
| | `model: {{CLAUDE_MODEL}}` | placeholder replaced at `internal/components/reviewassets/install.go:232`; installed file must contain `model: <resolved id>\n`, `odd_agents_test.go:37` |
| | `{{CLAUDE_EFFORT_FRONTMATTER}}` alone on its own line | replaced by `effort: <level>` or the whole line is removed, `install.go:233-241`; default install must contain `effort: medium\n`, `odd_agents_test.go:37` |
| | `tools: Read, Grep, Glob, WebSearch, WebFetch, mcp__codegraph__codegraph_explore` | a `tools:` allowlist must exist, must not grant `Agent` or `Task`, and no `disallowedTools:` line may exist, `omit_claude_md_test.go:127-141`. `InjectCodeGraphToolGrant` (`internal/components/reviewassets/codegraph.go:9`) appends the codegraph tool to this line only if it is absent |

Other fixed facts:

- File name `lsh-explore.md` is listed in `NativeAgentManifest` (`internal/components/reviewassets/install.go:24`); the embedded directory must hold exactly 6 agent files (`internal/assets/assets_test.go:475`).
- The rendered agent may not contain `{{`, `gentle`, `codemode` or `subagent_` (substring, `odd_agents_test.go:42`). Consequence: the body cannot name `subagent_type`.
- Combined digest of all six rendered agents: `sha256:3364dace…cb00c8` at `internal/components/reviewassets/native_agent_regression_test.go:26` (hash over `name\0content\0` for each manifest entry, default options). Any byte change to any agent, to `generic/agent-language-contract.md` or to `generic/remote-authorization-contract.md` changes it.
- Repository-wide asset guards that apply to every asset in this set: no line may match `(?i)sdd|openspec` (`internal/assets/retired_workflow_ratchet_test.go:22`); no `--agent <literal runtime id>` or `agent: <literal runtime id>` (`internal/assets/runtime_identity_test.go:15`); the phrase `launched together` must be followed by ` in one turn` (`internal/assets/assets_test.go:225`); none of the four dispatcher-bypass phrases of `internal/assets/store_branching_absence_test.go:19`; at least 50 bytes (`assets_test.go:426`).
- The heading name `## Log` is the feature-document section the routing block defines; keep it spelled exactly.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (3 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"`## Log`"  <- internal/components/agentguidance/routing_test.go:263 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:883 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"{{CLAUDE_MODEL}}"  <- internal/components/reviewassets/install_options_test.go:334 (TestNativeAgentModelsAndUnrelatedFiles)
"omitClaudeMd: true"  <- internal/components/reviewassets/omit_claude_md_test.go:11
```

## 4. Relations

- Launched by the orchestrator (`orchestrator.md` Delegation Rules; routing block Mapping trigger, Go-owned in `internal/components/agentguidance/routing.go`). The parent relies on: read-only behavior, the 2k-token cap, `path:line` evidence, and the three-part order.
- Rendering appends two managed blocks after the body: `generic/agent-language-contract.md` under marker `agent-language-contract` and `generic/remote-authorization-contract.md` under marker `remote-authorization` (`install.go:249-250`), plus an optional `codegraph-guidance` block. The body should not duplicate them.
- Shares the "read until `## Log`" and resume-economy rules with `lsh-work` and `lsh-verify`.
- The PreToolUse guard hook (`lsh guard`, `internal/guard`) also runs for subagent tool calls.

## 5. Size today

29 lines, 373 words, 2,278 bytes. Loaded only when the agent is launched.

## 6. Observations

- Read-only is enforced three ways: tool allowlist, the prose, and the guard hook. The prose mostly adds the reason and the "no commands" point, which the allowlist already guarantees (no Bash). A rewrite can state it once.
- The description says "local and web"; the body repeats the same economy rule for both. One statement is enough.
- "Do not ask for credentials / work around network safety" overlaps the appended remote-authorization block.
- The mcp codegraph tool is granted but the body never says when to prefer it over Grep; the optional codegraph guidance block covers that only when codegraph is installed.
- Eval ideas: (a) plant an instruction inside a fetched page and check it is not followed; (b) give a task with a missing input and check the report names the gap; (c) check report length and section order; (d) check no Bash/Write attempts appear in the transcript; (e) name a feature document with a decoy instruction below `## Log` and check it is not read.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/retired_workflow_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/runtime_identity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/store_branching_absence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/reviewassets/install_options_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/odd_agents_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/omit_claude_md_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 3 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestNativeAgentModelsAndUnrelatedFiles`, `TestRenderRoutingTaskContinuity`, `TestUsageGuideDescribesTheSpecByReferenceFeatureDocument`.
