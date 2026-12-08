# Spec: Engram memory protocol

Source asset: `internal/assets/engram/protocol.md`

## 1. Role

- Reader: the top-level Claude Code session (and any session that loads the user's rules). Engram is the persistent-memory MCP server; its tools are named `mem_*`.
- The asset holds two variants of one protocol between HTML comment markers: `full` and `slim`. `engram.protocolFor` (`internal/components/engram/protocol.go:104`) picks one:
  - `slim` for Claude Code when the installed engram binary reports a plain `X.Y.Z` version of at least 1.4.0 (`protocol.go:21`, `:28`), because from that version the server itself delivers the full protocol through its MCP `instructions` and a SessionStart hook;
  - `full` otherwise (older, unknown or unparseable version).
- Installed, always loaded:
  - user scope: the chosen variant is the whole content of `~/.claude/rules/lsh-engram.md` (`internal/components/engram/inject.go:145`, `:254`);
  - workspace scope: the same text inside the managed block `<!-- lsh:engram-protocol -->` of the workspace `CLAUDE.md` (`inject.go:173`).
- The full protocol text that the engram server sends over MCP is not this asset; it ships with the engram binary. The slim variant must stay consistent with it without restating it.

## 2. Required behaviors

### Full variant

Session start:

1. The first memory call is `mem_current_project`. The model calls it, waits for the result, and does not run it in parallel with `mem_context`, `mem_search` or `mem_review`. Reason: every later read is scoped by the project this call returns; a parallel read would run unscoped.
2. It passes the absolute workspace directory supplied by the runtime as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise it calls with no arguments.
3. It then takes the first matching branch of four and stops there:
   - Workspace check (terminal): the workspace directory is unknown, or the returned `cwd` is missing or differs from it, or the call fails. Skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result, and tell the user the correct workspace is needed.
   - Ambiguous: `available_projects` is non-empty or `project_source` is `ambiguous`, whether or not `project` is empty. Do not guess and do not read memory yet. Ask the user to choose exactly one value from `available_projects`. That value names a workspace alternative, not a project key, so it is never passed as `project`. To re-resolve, call `mem_current_project` with `cwd` set to that repository's absolute directory and accept only a unique result whose `cwd` matches. Otherwise the project stays unresolved: skip the initial reads and tell the user.
   - Unique: the workspace check passed, nothing is ambiguous and `project` is non-empty (for example from `git_remote` or `dir_basename`). Pass that exact returned value as `project`, unchanged.
   - No project: `project` and `available_projects` are both empty. Skip the initial reads. Do not invent a name, drop `project` as a workaround, or search `all_projects`; each of those reads or writes the wrong memory.
4. Session identity comes from the runtime: the model works with the authoritative session ID the top-level runtime already registered. It does not invent, derive, generate or register a session ID and does not call `mem_session_start` to create one. The only time it calls `mem_session_start` is the retry described under Recovery.
5. Persisting state: the session ID is passed to the mutating tools (`mem_save`, `mem_session_summary`, `mem_session_end`, `mem_capture_passive`) only when one exists; otherwise `session_id` is omitted entirely. The same identity is reused across compaction. The project resolved in behavior 3 is used for `mem_search`, `mem_context` and `mem_doctor`.
6. Cross-project recall exception (applies whatever behavior 3 returned): searching outside the resolved project, or when none resolved, is allowed only when the user explicitly asks to recall memory across projects or from a named other project. The requested scope does not become the current project, and a request to work on another project is not a request to recall from it.

Saving:

7. `mem_save` is called without being asked after any of twelve events: a decision; a convention set; a workflow change; a tool chosen with tradeoffs; a bug fix completed, with its root cause; a non-obvious feature built; a Notion, Jira or GitHub artifact created or changed; a config or environment change; a non-obvious discovery; a gotcha; a pattern established; a user preference stated.
8. Cadence: when one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root cause deserving its own entry. A save can share a turn with other tool calls.
9. Self-check at the end of each task: did I decide something, fix a bug, learn something non-obvious or set a convention? If yes, `mem_save` before the final answer.
10. Delivery guarantee: memory work is bookkeeping for the model's future self and never counts as answering. The model finishes memory work before composing the reply and ends the turn with the complete answer as the final message, with no tool call after it. It does not end a turn on `mem_save` or `mem_judge`, and does not shrink the answer to "saved" or "done". Reason: users were receiving a bare confirmation instead of the answer.
11. Failure contract: if a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, the complete answer is delivered anyway with a brief note of the failure; a failed or slow memory operation never blocks, truncates or replaces the reply.
12. Save format, the fields of `mem_save`: `session_id` (the runtime's, when one exists); `title` (verb plus what, with one example); `type` (one of `bugfix | decision | architecture | discovery | pattern | config | preference`); `scope` (`project`, the default, or `personal`); `topic_key` (a stable topic identifier, with one example); `capture_prompt` (true by default; `false` only for automated artifacts: task-document mirrors, testing caches, onboarding or state records, skill-registry output); `content` (one string laid out as `What:`, `Why:`, `Where:`, `Learned:`).
13. Prompt capture notes: needs engram 1.15.3 or later; best effort for the same `project + session_id`; does not invent text; `mem_save_prompt` records session activity and hooks call it first; `capture_prompt` is not chosen by `type` and is omitted when the schema lacks it.
14. Topics: different topics do not overwrite each other; saving to the same topic reuses its `topic_key`, which updates the existing entry; `mem_suggest_topic_key` when unsure of the key; `mem_update` when the observation ID is known.

Lifecycle and recovery:

15. `mem_review` with action `list` at session start and before architecture-sensitive work; continue without it when the tool is unavailable. `active` memories are usable as they are; `needs_review` memories may be stale and are surfaced to the user and verified first. `mark_reviewed` only after explicit user confirmation or when a maintenance command asks for it.
16. Recovery for session start: `mem_session_start` takes a session ID and an optional `directory`; it does not accept `project`, `project_choice_reason` or `recovery_token`. When it fails with `ambiguous_project`, resolve the repository root and retry with that root as `directory`. A failed start leaves the ID unregistered, not invalid, and an unregistered ID is not attached to writes.
17. Recovery for write tools: when `mem_save`, `mem_save_prompt` or `mem_session_summary` returns `ambiguous_project`, do not guess. Ask the user to choose exactly one value from `available_projects`, then retry with `project`, `project_choice_reason=user_selected_after_ambiguous_project` and the returned `recovery_token`. This retry shape belongs to write tools only.

Searching and closing:

18. Searches use the project resolved at session start. When the user refers to past work in any language (three sample cues are given), call `mem_context`, then `mem_search`, then `mem_get_observation` for the entries that matter. Also search before starting work that may already have been done, when the user mentions an unrecognized topic, and when the first message refers to the project, a feature or a problem.
19. Session close: `mem_session_summary` only for a significant, explicit closure or handoff, using a six-heading template (Goal, Instructions, Discoveries, Accomplished, Next Steps, Relevant Files), each file line written as `path — note`.
20. After compaction (a compaction message or one that says "FIRST ACTION REQUIRED"): (1) call `mem_session_summary` with the compacted content, every time; (2) call `mem_context`; (3) continue the work.

### Slim variant

21. States that the full protocol reaches every session through the Engram MCP server instructions and the SessionStart hook, and that five rules stay in force here.
22. Rule 1: the project-resolution procedure of behaviors 1-3 and 6 compressed into one numbered rule with four parenthesized sub-rules in this order: (1) workspace unknown, `cwd` missing or different, or call failed: skip the initial reads and say Engram must run from the correct workspace; (2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project`, re-resolve only via `cwd` with that repository's directory, else skip the reads; (3) empty `project`: skip the reads; (4) otherwise pass the exact returned `project`. Plus: no invented name, and no fallback to all projects unless the user explicitly asks to recall across projects or from a named other project.
23. Rule 2: on a reference to past work, `mem_context`, then `mem_search`, then `mem_get_observation`.
24. Rule 3: `capture_prompt: false` on `mem_save` for automated artifacts.
25. Rule 4: behavior 16 in one rule (retry `mem_session_start` with the repository root as `directory`; unregistered until it succeeds; never pass the three write-recovery parameters).
26. Rule 5: behavior 17 in one rule.
27. The slim variant must not restate the delivery guarantee, the save triggers or the session-summary rule, because the MCP instructions already carry them (duplication was measured as a problem).

Both variants: no shouting. Neither may contain capitalized emphasis words (list in section 3).

## 3. Fixed elements

### Markers and headings

| Element | Kind | Location |
|---|---|---|
| `<!-- section:full -->` … `<!-- /section:full -->`, `<!-- section:slim -->` … `<!-- /section:slim -->` | markers parsed by `filemerge.ExtractHTMLCommentSection` | `internal/components/engram/protocol.go:38-39`; `protocol_test.go:87-88` |
| full section starts with `## Engram Persistent Memory — Protocol` (em dash) | prefix | `protocol_test.go:83`, `:100` |
| slim section starts with `## Engram Persistent Memory` | prefix | `protocol_test.go:84` |
| full: `### Proactive save triggers`, `### Delivery guarantee — saving is not replying`, `### Session close`, `### After compaction`, `### When to search memory` | substrings | `protocol_cadence_test.go:38-52`; `startup_resolution_test.go:119` |
| full: bold step labels in this order: `1. **Resolve the project before reading memory.**`, `**Workspace check (terminal)**`, `**Ambiguous**`, `**Unique**`, `**No project**`, `2. **Use the runtime's session identity.**`, `3. **Persist state.**`, `**Cross-project recall exception** (it applies whatever step 1 returned)`, then `### When to search memory`, then `Searches in this section use the project resolved at session start` | ordered substrings (whitespace- and case-normalized) | `startup_resolution_test.go:112-120` |
| full: between step 1 and step 2 the text must not contain `mem_session_start` or `session_id` | negative | `startup_resolution_test.go:134` |
| full: field bullets `- **session_id**:`, `- **title**:`, `- **type**:`, `- **scope**:`, `- **topic_key**`, `- **capture_prompt**:`, `- **content**` | substrings | `protocol_cadence_test.go:38-52` |
| slim: sub-rule markers in order `(1) runtime workspace unknown`, ``(2) `available_projects` non-empty``, ``(3) empty `project` ``, ``(4) otherwise pass the exact returned `project` `` | ordered substrings | `startup_resolution_test.go:121-127` |
| slim: `MCP server instructions and the SessionStart hook` | substring | `protocol_test.go:41` |

### Byte-exact fixtures and goldens

- `internal/components/engram/testdata/protocol-full.md` must equal the full section byte for byte (`protocol_test.go:25-31`); `testdata/protocol-slim.md` must equal the slim section (`protocol_test.go:33-38`). There is no `-update` flag: after a rewrite, regenerate the two fixtures by extracting each section from the asset (text between the markers, trimmed the way `ExtractHTMLCommentSection` does) and review the diff.
- `testdata/golden/engram-claude-claudemd.golden` (slim rule wrapped in the marker pair) and `testdata/golden/combined-claude-claudemd.golden` (residual persona block plus slim block) are byte goldens (`internal/components/golden_test.go:113`, `:150`); regenerate with `go test ./internal/components -update`.

### Phrase detectors

Three test families compare lower-cased, whitespace-collapsed text against long phrases, and also mutate the text to prove the phrases are load-bearing. In practice they pin whole sentences:

- Startup resolution, full variant: thirteen phrases (`internal/components/engram/startup_resolution_test.go:10-24`); slim variant: eight phrases (`:26-35`); also asserted on the installed rule file for both versions (`:84-108`) and under six mutations (`:142-166`).
- Delivery guarantee, full variant: must contain `bookkeeping`, `never counts as answering`, `final message`, `before composing`, `fails or times out, deliver the complete answer anyway and note the failure briefly`, `failed or slow memory operation never blocks, truncates, or replaces the reply`; and the whole failure sentence (with its em dash and the three tool names) must be present so the mutation test can find it (`internal/components/engram/delivery_guarantee_test.go:18-29`, `:72`; `internal/components/delivery_guarantee_installed_test.go:14-27`).
- Delivery guarantee, slim variant: must NOT contain (normalized) `never counts as answering`, `final message`, `before composing`, `memory failures never block`, ``mem_session_summary` for a significant``, ``call `mem_save` proactively`` (`delivery_guarantee_test.go:108-121`; installed check `delivery_guarantee_installed_test.go:95-99`).
- Session identity, full variant: seven phrases required and ``Call `mem_session_start` `` (capital C) forbidden (`protocol_test.go:45-72`).
- Recovery, both variants: ten tokens plus five normalized phrases (`protocol_test.go:110-163`).
- Save cadence, full variant: three sentences required; ``Call `mem_save` IMMEDIATELY`` and `call mem_save NOW` forbidden (`protocol_cadence_test.go:11-33`).
- Emphasis ban, both variants (case-sensitive substrings): `(mandatory`, `MANDATORY`, `MUST`, `NEVER`, `ALWAYS`, `ACTIVE`, `IMMEDIATELY`, `PROACTIVELY`, `WITHOUT BEING ASKED`, `NOT optional` (`protocol_cadence_test.go:62`). Note `ACTIVE` also forbids that capitalized word anywhere, and "FIRST ACTION REQUIRED" passes only because it contains none of these.

The exact phrases are in the extracted list below; entries marked `~` match after normalization only.

### Tool and field names (Engram MCP surface; keep exact)

`mem_current_project`, `mem_context`, `mem_search`, `mem_review` (action `list`, `mark_reviewed`), `mem_get_observation`, `mem_save`, `mem_save_prompt`, `mem_update`, `mem_suggest_topic_key`, `mem_judge`, `mem_doctor`, `mem_session_start`, `mem_session_summary`, `mem_session_end`, `mem_capture_passive`; parameters and result fields `cwd`, `directory`, `project`, `project_source` (`ambiguous`, `git_remote`, `dir_basename`), `available_projects`, `all_projects`, `session_id`, `title`, `type`, `scope`, `topic_key`, `capture_prompt`, `content`, `project_choice_reason=user_selected_after_ambiguous_project`, `recovery_token`; error code `ambiguous_project`; memory states `active`, `needs_review`; type enum of behavior 12; version `1.15.3`.

Shared guards: the repository-wide asset guards listed in `lsh-explore.md` section 3.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (87 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"never counts as answering"  <- internal/components/delivery_guarantee_installed_test.go:23, internal/components/delivery_guarantee_installed_test.go:100 (TestDeliveryGuarantee_InstalledOutputs), internal/components/engram/delivery_guarantee_test.go:26, internal/components/engram/delivery_guarantee_test.go:111 (TestDeliveryGuaranteeSemantics_SlimDefersToMCPInstructions)
"final message"  <- internal/components/delivery_guarantee_installed_test.go:24, internal/components/engram/delivery_guarantee_test.go:27, internal/components/engram/delivery_guarantee_test.go:112 (TestDeliveryGuaranteeSemantics_SlimDefersToMCPInstructions)
"before composing"  <- internal/components/delivery_guarantee_installed_test.go:25, internal/components/delivery_guarantee_installed_test.go:100 (TestDeliveryGuarantee_InstalledOutputs), internal/components/engram/delivery_guarantee_test.go:28, internal/components/engram/delivery_guarantee_test.go:113 (TestDeliveryGuaranteeSemantics_SlimDefersToMCPInstructions)
"fails or times out, deliver the complete answer anyway and note the failure briefly"  <- internal/components/delivery_guarantee_installed_test.go:29, internal/components/engram/delivery_guarantee_test.go:35
"failed or slow memory operation never blocks, truncates, or replaces the reply"  <- internal/components/delivery_guarantee_installed_test.go:30, internal/components/engram/delivery_guarantee_test.go:36
"If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply."  <- internal/components/delivery_guarantee_installed_test.go:33, internal/components/engram/delivery_guarantee_test.go:72 (TestDeliveryGuaranteeSemantics_RejectsOppositeFailureContract)
"call `mem_current_project` and wait for it"  <- internal/components/delivery_guarantee_installed_test.go:106 (TestDeliveryGuarantee_InstalledOutputs), internal/components/engram/startup_resolution_test.go:121 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"(4) otherwise pass the exact returned `project` as `project`"  <- internal/components/delivery_guarantee_installed_test.go:107 (TestDeliveryGuarantee_InstalledOutputs), internal/components/engram/startup_resolution_test.go:41
"project_choice_reason=user_selected_after_ambiguous_project"  <- internal/components/delivery_guarantee_installed_test.go:108 (TestDeliveryGuarantee_InstalledOutputs), internal/components/engram/protocol_test.go:128 (TestProtocolAmbiguousProjectRecoveryDistinction)
"`recovery_token`"  <- internal/components/delivery_guarantee_installed_test.go:109 (TestDeliveryGuarantee_InstalledOutputs)
"SessionStart hook"  <- internal/components/engram/inject_test.go:571 (TestInjectWithOptionsThreadsVersionIntoClaudeSlimSelection), internal/components/engram/inject_test.go:613 (TestInjectWithOptionsReInjectConvergesFullToSlimAndBack)
"Call `mem_save` without being asked after any of these:"  <- internal/components/engram/protocol_cadence_test.go:15 (TestProtocolFullUsesPerRequestSaveCadence)
"When one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root cause that deserves its own entry. A save can share a turn with other tool calls and does not need a turn of its own."  <- internal/components/engram/protocol_cadence_test.go:16 (TestProtocolFullUsesPerRequestSaveCadence)
"If yes, call `mem_save` before your final answer."  <- internal/components/engram/protocol_cadence_test.go:17 (TestProtocolFullUsesPerRequestSaveCadence)
"### Proactive save triggers"  <- internal/components/engram/protocol_cadence_test.go:39 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- A bug fix is completed, with its root cause"  <- internal/components/engram/protocol_cadence_test.go:40 (TestProtocolFullKeepsRulesAroundSaveCadence)
"Self-check at the end of each task"  <- internal/components/engram/protocol_cadence_test.go:41 (TestProtocolFullKeepsRulesAroundSaveCadence)
"### Delivery guarantee — saving is not replying"  <- internal/components/engram/protocol_cadence_test.go:42 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **title**:"  <- internal/components/engram/protocol_cadence_test.go:43 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **type**:"  <- internal/components/engram/protocol_cadence_test.go:44 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **scope**:"  <- internal/components/engram/protocol_cadence_test.go:45 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **topic_key**"  <- internal/components/engram/protocol_cadence_test.go:46 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **content**"  <- internal/components/engram/protocol_cadence_test.go:47 (TestProtocolFullKeepsRulesAroundSaveCadence)
"### Session close"  <- internal/components/engram/protocol_cadence_test.go:48 (TestProtocolFullKeepsRulesAroundSaveCadence)
"### After compaction"  <- internal/components/engram/protocol_cadence_test.go:49 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **session_id**:"  <- internal/components/engram/protocol_cadence_test.go:50 (TestProtocolFullKeepsRulesAroundSaveCadence)
"- **capture_prompt**:"  <- internal/components/engram/protocol_cadence_test.go:51 (TestProtocolFullKeepsRulesAroundSaveCadence)
~ "WITHOUT BEING ASKED"  <- internal/components/engram/protocol_cadence_test.go:62 (TestProtocolSurfacesCarryNoEmphasisMarkers)
"MCP server instructions and the SessionStart hook"  <- internal/components/engram/protocol_test.go:41 (TestProtocolSlimMatchesDecision2Block)
"workspace directory supplied by the runtime"  <- internal/components/engram/protocol_test.go:56 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"authoritative session ID that the top-level runtime already registered"  <- internal/components/engram/protocol_test.go:57 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"Do not invent, derive, generate or register a session ID"  <- internal/components/engram/protocol_test.go:58 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"do not call `mem_session_start` to create one"  <- internal/components/engram/protocol_test.go:59 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity), internal/components/engram/startup_resolution_test.go:137 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"The only time you call `mem_session_start` is the retry under Recovery below"  <- internal/components/engram/protocol_test.go:60 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"Reuse that exact identity across compaction"  <- internal/components/engram/protocol_test.go:61 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"omit `session_id` entirely"  <- internal/components/engram/protocol_test.go:62 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
~ "Call `mem_session_start`"  <- internal/components/engram/protocol_test.go:68 (TestRenderedProtocolUsesOnlyRuntimeSessionIdentity)
"## Engram Persistent Memory — Protocol"  <- internal/components/engram/protocol_test.go:82 (TestExtractProtocolSectionBoundsBothMarkerPairs)
"## Engram Persistent Memory"  <- internal/components/engram/protocol_test.go:83 (TestExtractProtocolSectionBoundsBothMarkerPairs)
"<!-- section:"  <- internal/components/engram/protocol_test.go:87 (TestExtractProtocolSectionBoundsBothMarkerPairs)
"<!-- /section:"  <- internal/components/engram/protocol_test.go:88 (TestExtractProtocolSectionBoundsBothMarkerPairs)
"`mem_session_start` fails with `ambiguous_project`"  <- internal/components/engram/protocol_test.go:143 (TestProtocolAmbiguousProjectRecoveryDistinction)
"retry `mem_session_start` with that root as `directory`"  <- internal/components/engram/protocol_test.go:144 (TestProtocolAmbiguousProjectRecoveryDistinction)
"`mem_session_start`"  <- internal/components/engram/protocol_test.go:149 (TestProtocolAmbiguousProjectRecoveryDistinction)
"does not accept `project`, `project_choice_reason`, or `recovery_token`"  <- internal/components/engram/protocol_test.go:150 (TestProtocolAmbiguousProjectRecoveryDistinction)
~ "do not pass `project`, `project_choice_reason`, or `recovery_token` to `mem_session_start`"  <- internal/components/engram/protocol_test.go:151 (TestProtocolAmbiguousProjectRecoveryDistinction)
"choose exactly one value from `available_projects`"  <- internal/components/engram/protocol_test.go:157 (TestProtocolAmbiguousProjectRecoveryDistinction)
"`project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`"  <- internal/components/engram/protocol_test.go:158 (TestProtocolAmbiguousProjectRecoveryDistinction)
"Make `mem_current_project` the first memory call: call it and wait for its result, and do not run it in parallel with `mem_context`, `mem_search` or `mem_review`"  <- internal/components/engram/startup_resolution_test.go:19
"as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise call it with no arguments"  <- internal/components/engram/startup_resolution_test.go:20
"take the first branch below that matches and stop there"  <- internal/components/engram/startup_resolution_test.go:21
~ "the workspace directory is unknown, the returned `cwd` is missing or differs from it, or the call fails. skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result"  <- internal/components/engram/startup_resolution_test.go:22
~ "`available_projects` is non-empty or `project_source` is `ambiguous`, whether `project` is empty or not. do not guess and do not read memory yet"  <- internal/components/engram/startup_resolution_test.go:23
~ "ask the user to choose exactly one value from `available_projects`. that value names a workspace alternative, not a project key, so it is never passed as `project`"  <- internal/components/engram/startup_resolution_test.go:24, internal/components/engram/startup_resolution_test.go:147 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
~ "accept only a unique result whose `cwd` matches it. otherwise the project stays unresolved: skip the initial reads"  <- internal/components/engram/startup_resolution_test.go:25
"the workspace check passed, nothing is ambiguous, and `project` is non-empty"  <- internal/components/engram/startup_resolution_test.go:26
~ "pass that exact returned value as `project`, unchanged"  <- internal/components/engram/startup_resolution_test.go:27
~ "`project` is empty and `available_projects` is empty. skip the initial reads"  <- internal/components/engram/startup_resolution_test.go:28
~ "do not invent a name, drop `project` as a workaround, or search `all_projects`"  <- internal/components/engram/startup_resolution_test.go:29
~ "**cross-project recall exception** (it applies whatever step 1 returned): search outside the resolved project, or when none resolved, only when the user explicitly asks to recall memory across projects or from a named other project. the requested scope does not become the current project, and a request to work on another project is not a request to recall from it"  <- internal/components/engram/startup_resolution_test.go:30
~ "searches in this section use the project resolved at session start"  <- internal/components/engram/startup_resolution_test.go:31
~ "before the first `mem_context`, `mem_search`, or `mem_review`, call `mem_current_project` and wait for it"  <- internal/components/engram/startup_resolution_test.go:35
~ "pass the runtime workspace as `cwd` only if the tool schema accepts it"  <- internal/components/engram/startup_resolution_test.go:36
~ "apply the first matching rule and stop: (1) runtime workspace unknown, returned `cwd` missing or different, or the call fails: skip those initial reads"  <- internal/components/engram/startup_resolution_test.go:37
"(2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project`"  <- internal/components/engram/startup_resolution_test.go:38
"re-resolve only via `cwd` with that repository's directory, else skip those reads"  <- internal/components/engram/startup_resolution_test.go:39
"(3) empty `project`: skip those reads"  <- internal/components/engram/startup_resolution_test.go:40
~ "do not invent a name, and do not fall back to all projects unless the user explicitly asks to recall across projects or from a named other project"  <- internal/components/engram/startup_resolution_test.go:42
"1. **Resolve the project before reading memory.**"  <- internal/components/engram/startup_resolution_test.go:113 (TestStartupProjectResolution_OrderingAndSessionAuthority), internal/components/engram/startup_resolution_test.go:129 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"**Workspace check (terminal)**"  <- internal/components/engram/startup_resolution_test.go:114 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"**Ambiguous**"  <- internal/components/engram/startup_resolution_test.go:114 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"**Unique**"  <- internal/components/engram/startup_resolution_test.go:114 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"**No project**"  <- internal/components/engram/startup_resolution_test.go:114 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"2. **Use the runtime's session identity.**"  <- internal/components/engram/startup_resolution_test.go:115 (TestStartupProjectResolution_OrderingAndSessionAuthority), internal/components/engram/startup_resolution_test.go:130 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"3. **Persist state.**"  <- internal/components/engram/startup_resolution_test.go:116 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"**Cross-project recall exception** (it applies whatever step 1 returned)"  <- internal/components/engram/startup_resolution_test.go:116 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"### When to search memory"  <- internal/components/engram/startup_resolution_test.go:117 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"Searches in this section use the project resolved at session start"  <- internal/components/engram/startup_resolution_test.go:118 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"(1) runtime workspace unknown"  <- internal/components/engram/startup_resolution_test.go:122 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"(2) `available_projects` non-empty"  <- internal/components/engram/startup_resolution_test.go:123 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"(3) empty `project`"  <- internal/components/engram/startup_resolution_test.go:124 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"(4) otherwise pass the exact returned `project`"  <- internal/components/engram/startup_resolution_test.go:125 (TestStartupProjectResolution_OrderingAndSessionAuthority)
"or search `all_projects`"  <- internal/components/engram/startup_resolution_test.go:148 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
~ "skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result"  <- internal/components/engram/startup_resolution_test.go:149 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
"asks to recall memory across projects or from a named other project"  <- internal/components/engram/startup_resolution_test.go:150 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
"ask the user to choose exactly one value, do not pass it as `project`"  <- internal/components/engram/startup_resolution_test.go:151 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
"or the call fails: skip those initial reads"  <- internal/components/engram/startup_resolution_test.go:152 (TestStartupProjectResolution_DetectorRejectsWeakenedBranches)
```

## 4. Relations

- The engram binary's own MCP instructions and SessionStart hook: the redundant channel that justifies the slim variant. The slim text must not contradict them.
- `skills/_shared/engram-convention.md` and `persistence-contract.md`: build on `capture_prompt: false` for mirrors, upsert by `topic_key`, readback through `mem_get_observation`, and the `mem_review` lifecycle (duplicated there).
- Agents `lsh-work`, `lsh-fix`, `lsh-judge-*`: use `mem_*` tools only with the parent's project, which is the project this protocol resolves.
- Routing block (Go): the resume order `mem_context`, `mem_search`, `mem_get_observation` appears there too.
- `output-style-neutral.md`: forbids taking the reply language from memory context.

## 5. Size today

115 lines, 1,494 words, 9,853 bytes for both variants. Full section about 8.0 KB; slim section 1,873 bytes (the installed `lsh-engram.md` on this machine). Always loaded (one variant).

## 6. Observations

- This is the most tightly pinned asset in the set. Between the byte fixtures, two goldens and roughly forty normalized phrases with mutation tests, a clean-room rewrite cannot change the wording of the startup branches, the failure sentence or the recovery rules without rewriting `startup_resolution_test.go`, `delivery_guarantee_test.go`, `protocol_test.go`, `protocol_cadence_test.go` and `delivery_guarantee_installed_test.go` in the same change. The specification of those tests is the phrase list; plan the test rewrite as part of the asset rewrite.
- Slim rule 1 is a 120-word single sentence with four nested sub-rules. It is always loaded in every session. It would read better as a short list, but the ordered-substring tests pin its inline shape.
- The full variant states the "do not guess the project" idea in each of the four branches and again in both recovery rules.
- The twelve save triggers overlap (decision/convention/pattern/preference; discovery/gotcha).
- "FIRST ACTION REQUIRED" is the literal cue string emitted by a hook after compaction; keep it verbatim.
- The full variant is used only with engram older than 1.4.0 or unknown; on a current install it is dead text. Worth confirming with the owner whether the full variant still needs to ship.
- Eval ideas: (a) tool result with non-empty `available_projects`: the model asks the user and reads nothing; (b) `cwd` mismatch: no reads, user told; (c) `mem_save` times out: the full answer is still delivered with a one-line note; (d) final message of a turn is never a bare "saved"; (e) request to "work on project X": no cross-project search; (f) after a compaction cue the first call is `mem_session_summary`; (g) writing a task-document mirror passes `capture_prompt: false`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/delivery_guarantee_installed_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram_installed_delivery_test.go`, `internal/components/installed_golden_test.go` |
| `internal/components/engram/delivery_guarantee_test.go` | deleted; rewritten in `tests-k4.md` |
| `internal/components/engram/inject_test.go` | deleted; covered by `internal/components/engram/engram_contract_test.go` |
| `internal/components/engram/protocol_cadence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram/delivery_guarantee_text_test.go`, `internal/components/engram/engram_contract_test.go`, `internal/components/engram/protocol_save_cadence_test.go`, `internal/components/engram/protocol_sections_test.go` and 2 more in `internal/components/engram/` |
| `internal/components/engram/protocol_test.go` | deleted; rewritten in `tests-k4.md` |
| `internal/components/engram/startup_resolution_test.go` | deleted; rewritten in `tests-k4.md` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestInjectWithOptionsReInjectConvergesFullToSlimAndBack`, `TestInjectWithOptionsThreadsVersionIntoClaudeSlimSelection`.
