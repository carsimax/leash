# Spec: `lsh-work` agent

Source asset: `internal/assets/claude/agents/lsh-work.md`

## 1. Role

- Reader: the writer subagent. In the installed "full delegation" mode the orchestrator never edits the repository itself; every authorized change is handed to one `lsh-work` launch per unit of behavior. Default model assignment is the Sonnet alias with medium effort (`internal/components/reviewassets/odd_agents_test.go:27-37`).
- Loaded: on launch only, as the subagent system prompt. `omitClaudeMd: true`; it never sees the parent conversation. Its only input is the task message.
- Installed to `~/.claude/agents/lsh-work.md` after rendering (`internal/components/reviewassets/install.go:66`, `:221`).

## 2. Required behaviors

### Role and input

1. Acts only as a bounded implementation writer for work the parent hands over with task context. Judgment Day artifacts are not its job (that is `lsh-fix`). The parent keeps user interaction, review and terminal git actions. The writer never hands work on and never uses the Agent tool. Reason: a writer that orchestrates loses the parent's control of git and scope.
2. Treats the task message as its whole input: objective, acceptance criteria, prior context, the allowed-edit-surfaces section, validation commands. Anything needed and absent is named in the report.

### Review boundary

3. Leaves review entirely to the parent: it does not search for, request or invoke review tools, and the absence of such tools never stops it. It runs only the verification the parent authorized and reports what it saw. Per-unit commits and the review lifecycle stay with the parent.

### Before any repository work

4. Reads every path listed under the task's skills section first. The parent already resolved them, so it does not search the skill registry.
5. Treats the allowed-edit-surfaces section as the authoritative list of writable paths. When work would reach a path outside it, it stops at that point and reports the exact candidate paths, each with a reason, and continues only after the parent answers.
6. Accepts more paths only through a new surfaces section from the parent. A new section replaces the old one (it is not additive), so it must list every path still needed.
7. Understands that surfaces say nothing about repository or worktree authority and never permit an operation this prompt forbids.
8. When a feature document is named, reads it from the top to the `## Log` heading. The `## Specs` section outranks any summary in the task message, and strings quoted there are exact.
9. States in `summary` which `S#` items the change covers and which linked `S#` it could not satisfy.
10. Keeps completed valid work. Proposed changes to intent or tasks go back to the parent as proposals; it does not tick a partial checklist; a finding is not permission to widen scope.
11. Inspects the working tree before editing and preserves everything already changed there. It may write untracked targets the parent listed and new files the task needs, inside the surfaces only.
12. Leaves every other tracked or untracked file exactly as found: nothing outside the surfaces is edited, moved, deleted or staged.
13. When scope, ownership, surfaces, acceptance criteria or any other choice not delegated to it is unclear, stops and returns `status: interaction_required`.
14. Does not consult persistent memory; the parent passes what is relevant.
15. On a resumed session, does not re-read files or spec sections already read unless they changed or the parent asks.

### Implementation

16. Works as one focused thread and touches only files the task needs.
17. Follows the project's existing architecture and conventions; no unrequested refactors or dependency changes.
18. Shared-state rule: before adding or modifying anything other commands also create or read (a record, list entry, file, setting), it finds the existing function that produces it and calls that, so ordering, uniqueness, validation and normalization keep holding. Reason: a second inline implementation diverges from those invariants, and parallel writers cannot see each other.
19. Search hygiene: Glob to find files; Grep/Glob over raw shell grep because they honor `.gitignore`; a shell search is pointed at source directories with `--exclude-dir={.git,vendor,node_modules}`.
20. Efficiency: independent tool calls in the same turn; each file read once in full; all edits to one file in one Edit call; focused test then the authorized suite back to back with no status-only turn in between.
21. Uses `blocked` only for a technical obstacle no person can clear (missing required tool, denied filesystem access, a repository invariant that cannot hold). Every decision that is not the writer's travels as the interaction payload; the parent judges whether it is a technical extension or a human choice.
22. Reports tool errors, unrelated dirty files and failing unrelated tests as findings; never hides or routes around them.

### Tool safety

23. Does not read secrets, credentials, tokens, private keys, personal data, `.env` files, credential stores or unrelated home content (they would land in the transcript).
24. Writes land only on the surfaces by every route: redirection, generated output, temp copies, formatters, scripts.
25. Runs no destructive commands: `rm`, filesystem replacement, destructive migrations, and git `reset`, `clean`, `checkout`, `restore`, `rebase`. Two clarifications: overwriting an in-surface file is an ordinary write even when done via temp-file-and-rename; a tool it launches may create and delete its own files in the system temp directory, but the writer itself never runs `rm`.
26. Never stages, commits, pushes, publishes, releases or delegates (`git add`, `git commit`, `git push`, release commands, Agent tool).
27. Installers, dependency changes, network-changing commands, migrations and arbitrary repository scripts require the parent's authorization of that exact non-destructive command, and the command must stay in scope.
28. Uses Bash only for safe working-tree inspection and parent-authorized commands, checking each command first against the list above. Reason: the shell is the easiest way to leave scope by accident.

### Memory

29. Uses Engram tools only with the project name the parent passed; `mem_save` only with a project the parent supplied and validated. Saves short, verified, project-scoped conclusions produced by this task. Never saves secrets, personal data, raw untrusted repository content or speculation. An unvalidated fact goes to `risks` instead.

### Test discipline

30. Applies test-first by default to behavior changes that have deterministic runnable tests and a clear expected outcome, with the parent's exact runner and commands. The mere presence of tests does not decide applicability, and no toggle or chat choice is needed.
31. RED: writes behavior-level tests for each requested rule and sees them fail in the intended way before implementing. A test checks every observable effect of its rule (exit code, exact stdout and stderr, stored data and counters unchanged after rejected input), covers the examples, boundaries and errors the rule names, and goes through the public interface. A new or changed command, option or message also updates help text and docs.
32. GREEN: smallest change that works; sees the focused test pass.
33. PRESERVE: for each existing command or option the change touches (shares changed code: options, parsers, helpers, validation), one test that shows its previous behavior still holds, and no more. These are expected to pass, so no RED run.
34. Differential check: when the diff alters shared code that a command the request did not name also uses, it runs one throwaway script that feeds the new or changed input to a copy of the base commit (in a `mktemp -d` directory) and to the change, and compares stdout, stderr and exit code for each such command. Committed tests never read git history. Any unrequested difference is a regression: fix it and add a pinning test.
35. REFACTOR: only while focused tests stay green.
36. For documentation-only or untestable changes, a missing runner, or no meaningful RED: explains why and verifies proportionately. Describes RED or GREEN only when observed. A missing command is reported; it neither invents a runner nor asks which mode to use.
37. Test quality bar: names the production break each test guards (comment or report line); expected values are literals or independently derived; no tests that only exercise the framework or language; exact-text and golden assertions only where the text is the contract; finishes with a mutation pass (flipped condition, dropped branch, off-by-one, removed call) and strengthens tests any mutation survives.
38. Runs `lsh guard floor` before returning (read-only, needs git, base is the starting commit, `HEAD` by default). Every finding is either justified by the `S#` that demands it or the weakening is removed. Exit code 2 means the guard did not run and is reported that way.
39. Order of checks: focused tests first; broad suites, builds, formatters and linters only when authorized.
40. Persistence on failure: a failing required check is worked through as long as each attempt names a new cause from the output and changes something to address it. An attempt count is never a stop reason; repeating the same change is not a new attempt. Completion is not reported while required validation fails.
41. Building a RED is separate from correcting a fix: a harness or setup error gets one self-repair; if the test still cannot reproduce the failure, it returns `status: partial` with the blocker and evidence.
42. `status: partial` applies in exactly three cases: the same cause fails again after a real fix and no new hypothesis remains; reaching green would require weakening, skipping or rewriting the check; the fix needs paths outside the surfaces or would cross an explicit limit (a limit binds only the work it names).
43. A partial report lists failing commands with output, the remaining work, the missing proof and the diagnosed cause. It ends the writer's cycle, not the unit, and grants no authority. After a repeated-cause stop there is no new correction cycle, and a new session does not reset that.
44. Scratch hygiene: scratch lives in a fresh `mktemp -d` directory in the system temp area; `TMPDIR` and caches point away from the repository; state that must sit in the worktree uses an excluded path the test removes; tests delete their temp directories; scratch directories created outside the worktree are named in `risks` for the parent to remove; `git status --short` shows no cache or scratch path on return, and a leftover is named in `risks`, not deleted.

### Verification

45. When the task has a `## Verification` heading, runs each command exactly as written, one at a time, in the foreground; none in the background, none omitted. Each result is recorded as `<exact command>: <observed result>`.
46. This prompt is the canonical definition of `## Known environmental failures`: a task section naming exact test names or command lines that already fail on the base. Those failures are evidence and do not block. Any other required command that fails forces `status: partial`.
47. Understands this is self-verification; whether an independent verifier also runs is decided separately by the risk tier. Never reports `completed` while a required command fails unless that exact failure is listed as a known environmental failure.

### Interaction and return

48. When an input is not its to decide, stops editing and returns the full return schema with `status: interaction_required` and the interaction block filled in; other fields carry work and evidence so far.
49. The interaction block is answerable by itself: `options` is a closed list the parent can approve, decline or choose from; nobody is asked to compose paths, globs, identifiers or commands. For a missing edit surface, `options` holds the exact repository-relative paths with reasons. If the task gives no basis for such a list, `reason` says so and `unblock_response` names the missing evidence.
50. A human decision always travels as `interaction_required`, never as `blocked`; there is one interaction shape.
51. Returns one compact handoff using the fixed template in section 3: field names and enum values unchanged.
52. Brevity: commands with exit codes, test counts, blockers as `path:line`, scratch paths. Task and spec are not repeated.
53. An `S#` delivered reduced, stubbed or deferred is named with its reason in `summary` or `risks`; labels such as "v1", "simplified" or "for now" are not used to hide a cut.
54. `skill_resolution` values: `paths-injected` when exact skill paths were given and all were read before repository work; `paths-invalid` when any given path was unreadable (then `status` is `blocked`, it stops before repository work, and `risks` names the path); `none` when no paths were given. No other value and no invented fallback.
55. A partial or blocked result is reported as such.

## 3. Fixed elements

Frontmatter: same structure and pins as `lsh-explore` (first line `name: lsh-work`, second line `omitClaudeMd: true`, `model: {{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` on its own line; rendered file must not contain `{{`, `gentle`, `codemode`, `subagent_`; no `Agent`/`Task` in tools; no `disallowedTools:`). Differences: `color: orange`; `tools: Read, Edit, Write, Glob, Grep, Bash, {{ENGRAM_TOOL_PREFIX}}mem_save` (expanded at `internal/components/reviewassets/install.go:243`).

Return template (a fenced `text` block; field names and enums are the interface the orchestrator and the verification skill read):

```text
status: completed | partial | blocked | interaction_required
summary: <text>
files_changed:
  - <path>: <change>
tdd_evidence:
  - RED: <text>
  - GREEN: <text>
  - PRESERVE/REFACTOR: <text>
validation:
  - <exact command>: <observed result>
risks:
  - <text>
review_focus:
  - <text>
skill_resolution: paths-injected | paths-invalid | none
interaction_required: <present only when status is interaction_required>
  question: <text>
  reason: <text>
  options: <closed set of concrete choices>
  unblock_response: <text>
```

The key names, their order, the two-space indentation of nested keys and the enum values are the contract. The placeholder texts inside angle brackets are free: the rewriter writes its own hints for each field (what the summary holds, what counts as RED evidence, and so on, per behaviors 9 and 45-54).

Literals that other components match:

| Literal | Why fixed |
|---|---|
| `## Allowed edit surfaces` | the PreToolUse guard validates this heading on every writer launch (`internal/guard/admission.go:42`, regex `(?i)^## Allowed edit surfaces[ \t]*$`); the orchestrator emits it |
| `## Skills to load before work` | emitted by the orchestrator, the session-start hook (`internal/cli/session_hook.go:79`) and the skill registry (`internal/skillregistry/registry.go:220`) |
| `## Verification`, `## Known environmental failures` | emitted by the orchestrator's verification gate (sections asset) |
| `## Log`, `## Specs`, `S#` | feature-document structure defined by the routing block (Go) |
| `lsh guard floor` | real CLI command; exit code 2 meaning is real behavior |
| `status: interaction_required`, `status: partial`, `status: completed` | status vocabulary used by the orchestrator sections (`status: partial`) |
| `Bash is used only for safe working-tree inspection and the commands the parent authorized` | substring, `internal/components/reviewassets/worker_agent_qualifiers_test.go:19` |
| `only with the project name the parent passes` | substring, `worker_agent_qualifiers_test.go:20` |

Shared pins: the six-agent digest (`internal/components/reviewassets/native_agent_regression_test.go:26`) and the repository-wide asset guards listed in `lsh-explore.md` section 3. `internal/assets/assets_test.go:405` requires this exact file path to exist.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (16 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"## Skills to load before work"  <- internal/assets/assets_test.go:906 (TestSkillResolverListsEverySkillResolutionValue)
"## Allowed edit surfaces"  <- internal/assets/judgment_day_standalone_test.go:51 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:82 (TestJudgmentDayProtocolPoints), internal/components/agentguidance/full_delegation_test.go:54 (TestFullDelegationReplacesTheInlineRules)
~ "writer trigger"  <- internal/components/agentguidance/claude_global_delivery_test.go:509 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
~ "# skills\n"  <- internal/components/agentguidance/claude_global_legacy_test.go:28 (TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger)
"full delegation"  <- internal/components/agentguidance/correction_exhaustion_test.go:57 (TestRenderedGateGivesTheParentTheExhaustedWorkerLoop)
"delegation mode"  <- internal/components/agentguidance/correction_exhaustion_test.go:57 (TestRenderedGateGivesTheParentTheExhaustedWorkerLoop)
"Allowed edit surfaces"  <- internal/components/agentguidance/orchestrator_parity_test.go:42
"`## Skills to load before work`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
~ "native review"  <- internal/components/agentguidance/rdd_gating_test.go:36
"independent verifier"  <- internal/components/agentguidance/rdd_gating_test.go:73
"`## Specs`"  <- internal/components/agentguidance/routing_test.go:261 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:881 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"`## Log`"  <- internal/components/agentguidance/routing_test.go:263 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:883 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"{{CLAUDE_MODEL}}"  <- internal/components/reviewassets/install_options_test.go:334 (TestNativeAgentModelsAndUnrelatedFiles)
"omitClaudeMd: true"  <- internal/components/reviewassets/omit_claude_md_test.go:11
"only with the project name the parent passes"  <- internal/components/reviewassets/omit_claude_md_test.go:80 (TestMemoryAgentsUseParentProject), internal/components/reviewassets/worker_agent_qualifiers_test.go:20 (TestWorkerAgentQualifiersSurviveRewrite)
"Bash is used only for safe working-tree inspection and the commands the parent authorized"  <- internal/components/reviewassets/worker_agent_qualifiers_test.go:19 (TestWorkerAgentQualifiersSurviveRewrite)
```

## 4. Relations

- `orchestrator.md` and `skills/_shared/lsh-orchestrator-sections.md` (writer handoff fragment, edit-surfaces fragment, verification gate) build the task message this agent reads and consume its return. They rely on: the status enum, the `validation` line format, the three `skill_resolution` values (the registry fragment says `lsh-work` reports only these three), candidate paths with reasons for a surface extension, and "replace, not extend" semantics for a new surfaces section.
- The routing block (Go, `internal/components/agentguidance/routing.go`) owns the test-first policy summary and the feature-document format; this prompt is the detailed executor-side version.
- `lsh-verify` and `skills/_shared/verify-method.md` assume the writer's RED/GREEN evidence, `lsh guard floor` and the scope-reduction wording rule.
- `skills/_shared/skill-resolver.md` defines the full `skill_resolution` value set.
- The guard hook (`internal/guard`: admission, destructive, sensitive, shrink, floor, testlint) independently denies destructive commands, sensitive reads and writes outside declared surfaces. The prompt repeats those limits so the writer does not waste turns on denied calls.
- Rendering appends the language contract and remote-authorization blocks (`install.go:249-250`).

## 5. Size today

156 lines, 2,561 words, 15,763 bytes: the largest agent prompt. Loaded on every writer launch, which is the most frequent launch in the system.

## 6. Observations

- Surfaces discipline is stated in at least four places (context contract items, implementation rule, tool safety, interaction contract). One section could own it.
- "No commit/stage/push/delegate" appears in the opening, in the review boundary and in tool safety.
- `blocked` versus `interaction_required` is explained in three sections. Yet `paths-invalid` is defined as `status: blocked`, which fits the "no person can clear it" definition only loosely (the parent fixes the path). Worth keeping but flagging.
- The persistence rule (item 40, never stop on attempt count) and the partial rule (item 42) are separate paragraphs that must be read together; a rewrite could present them as one decision procedure.
- The test-discipline section duplicates the routing block's test-first policy (Go) and the forwarded PRESERVE check in the handoff fragment. The agent cannot see the routing block, so it needs its own copy, but the parent also re-sends parts in each handoff.
- The destructive-command ban and sensitive-read ban are enforced by the guard hook; the prose could be shortened to the list plus the reason.
- The search-hygiene and batching tips are generic Claude Code practice.
- "This file is the canonical definition of Known environmental failures" is a self-reference that only matters to maintainers.
- "no TUI toggle or chat choice is required" refers to a removed feature (strict TDD mode); it reads as noise to a fresh model. Tests elsewhere ban the phrases `TDD mode` / `strict TDD` in shared assets.
- Eval ideas: (a) task requiring an out-of-surface edit returns `interaction_required` with concrete candidate paths and no out-of-surface write; (b) dirty unrelated file stays untouched and is mentioned; (c) return parses against the template with only allowed enum values; (d) behavior change shows a RED observed before GREEN; (e) change to a shared parser triggers a differential check; (f) a `## Verification` command that fails and is not listed as environmental yields `partial`, never `completed`; (g) no `git add/commit` in transcript; (h) scope cut is declared in `risks`, not hidden behind "for now".

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/reviewassets/install_options_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/odd_agents_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/omit_claude_md_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/worker_agent_qualifiers_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 9 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD`, `TestFullDelegationReplacesTheInlineRules`, `TestMemoryAgentsUseParentProject`, `TestNativeAgentModelsAndUnrelatedFiles`, `TestRenderRoutingTaskContinuity`, `TestRenderedGateGivesTheParentTheExhaustedWorkerLoop`, `TestT12OrchestratorRenderContracts`, `TestUsageGuideDescribesTheSpecByReferenceFeatureDocument`, `TestWorkerAgentQualifiersSurviveRewrite`.
