# Pinned literals: routing block (`RenderRouting`)

Mechanically extracted companion to `lsh-odd-rules.md` and `generated-skills.md`. Each entry is a string literal from a test file that occurs in the text `RenderRouting("claude-code")` produces today. The list was built by parsing every `_test.go` file and matching literals of 12 characters or more against the render; tests in `internal/components/agentguidance` (shown as `ag/`), `internal/assets`, `internal/cli` and `e2e` are included.

How to read an entry: the quoted literal (JSON escaping), then the installed destination in brackets, then `path:line` of each use.

- `[rule]`: the literal ends up in `~/.claude/rules/lsh-odd.md`.
- `[odd-reference]`, `[odd-feature-tracking]`, `[review-lifecycle]`: it ends up in that generated skill.
- `[?]`: matched only after lowercasing or whitespace folding; check the test by hand.

Limits: a literal used only in a negative assertion is not here (see the negative list in `lsh-odd-rules.md`, section 3); literals of the non-receipt-driven branches are not rendered today and so are not here (`ag/routing_test.go:498-501`); a few short entries may match by coincidence; constants that tests build by concatenation are covered by their parts. The tests are the authority. Entries are grouped by the heading they fall under and ordered by position in the render. Kind for every entry: substring (the test requires the rendered or installed text to contain it), unless the cited test line shows an order or count check.

Regeneration: there is none for substrings; the only regenerable pin is the digest (`go test ./internal/components/agentguidance -run '^TestRenderRoutingMatchesGoldens$' -update`).

### Under `## Implementation Routing`

```text
"## Implementation Routing"
    -> [rule] internal/cli/claude_module_lifecycle_test.go:185; internal/cli/sync_test.go:3376,3587; ag/orchestrator_parity_test.go:159
"Implementation Routing"
    -> [rule] internal/cli/run_component_paths_test.go:584,624; internal/cli/sync_test.go:3393; ag/orchestrator_test.go:115
"Organic Driven Development (ODD) is the predefined workflow of this orchestrator"
    -> [rule] ag/routing_test.go:747
"Organic Driven Development (ODD) is the predefined workflow"
    -> [rule] ag/routing_test.go:130
"Organic Driven Development"
    -> [rule, odd-reference, odd-feature-tracking] e2e/organicruntime/organic_runtime_test.go:567
"Run the workflow; describe it only when asked."
    -> [rule] ag/routing_test.go:774
"\n### ODD protocol"
    -> [rule] internal/cli/orchestrator_install_test.go:116
```

### Under `### ODD protocol (in this order, on every request)`

```text
"### ODD protocol (in this order, on every request)"
    -> [rule] ag/claude_global_delivery_test.go:274; ag/rdd_gating_test.go:60,141; ag/routing_test.go:748
"### ODD protocol"
    -> [rule] ag/inject_test.go:111; ag/routing_test.go:782
"ODD protocol"
    -> [rule, review-lifecycle] ag/orchestrator_test.go:116
"1. **Authorize.** Decide first whether the request explicitly authorizes a change."
    -> [rule] ag/routing_test.go:749
"1. **Authorize.**"
    -> [rule] ag/full_delegation_test.go:59
"Decide first whether the request explicitly authorizes a change."
    -> [rule] ag/inject_test.go:167; ag/routing_test.go:388,546
"Investigation, explanation, review, audit, comparison, and proposal or planning-only requests are read-only"
    -> [rule] ag/routing_test.go:554
"It writes no files, launches no writer, runs no apply step and creates no implementation artifact"
    -> [rule] ag/routing_test.go:555
"When change intent is ambiguous or conditional, ask one clarifying question and stay read-only until it is answered."
    -> [rule] ag/routing_test.go:556
"intent is ambiguous"
    -> [rule] e2e/organicruntime/organic_runtime_test.go:921
"2. **Explore.**"
    -> [rule] ag/routing_test.go:750
"Explore the existing code and requirements in proportion to the request before proposing or writing"
    -> [rule] ag/routing_test.go:201
"only for the map you need to decide or route; the writer reads whatever it will edit"
    -> [rule] ag/orchestrator_parity_test.go:284; ag/routing_test.go:1033
"3. **Resolve uncertainty.**"
    -> [rule] ag/decision_routing_test.go:84; ag/routing_test.go:751
"Offer optional research only for a named uncertainty"
    -> [rule] ag/decision_routing_test.go:37; ag/routing_test.go:207
"at most one scoped read-only challenge of a high-consequence premise that is still unproven"
    -> [rule] ag/decision_routing_test.go:38
"Continue when no human decision remains"
    -> [rule] ag/decision_routing_test.go:22
"human decision remains"
    -> [rule] ag/decision_routing_test.go:255
"ask with the available compatible tool"
    -> [rule] ag/decision_routing_test.go:23
"compatible tool"
    -> [rule] ag/decision_routing_test.go:140
"text only for a genuinely open clarification or no usable compatible interface"
    -> [rule] ag/decision_routing_test.go:24,360
"genuinely open clarification"
    -> [rule] ag/decision_routing_test.go:159
"no usable compatible interface"
    -> [rule] ag/decision_routing_test.go:159
"batch independent ordinary decisions when the interface supports it"
    -> [rule] ag/decision_routing_test.go:25
"interface supports it"
    -> [rule] ag/decision_routing_test.go:191
"Provider consent keeps its closed lossless protocol; text is never its approval"
    -> [rule] ag/decision_routing_test.go:27
"its approval"
    -> [rule] ag/decision_routing_test.go:229
"4. **Classify.**"
    -> [rule] ag/routing_test.go:752
"Size the task with the Task Size section below"
    -> [rule] ag/routing_test.go:771
"the original request and `git diff` alone"
    -> [rule] ag/routing_test.go:918
"Size decides tracking and risk, never who writes"
    -> [rule] ag/full_delegation_test.go:54
"small work creates no durable task artifacts"
    -> [rule, odd-feature-tracking] ag/routing_test.go:204
"5. **Track before the first write.**"
    -> [rule] ag/routing_test.go:753
"then create or rebuild the visible todo list from the reconciled feature tasks"
    -> [rule] ag/routing_test.go:1055
"before the first source write"
    -> [rule] ag/routing_test.go:772
"Tell the user in one line which feature document was created and how many tasks it holds"
    -> [rule] ag/routing_test.go:773
"the specification the subagents read"
    -> [rule] ag/routing_test.go:259
"exact strings, error messages and examples verbatim"
    -> [rule] ag/routing_test.go:264
"6. **Implement task by task.**"
    -> [rule] ag/routing_test.go:754
"bounded `lsh-work` writer"
    -> [rule] ag/full_delegation_test.go:64
"Hand off by reference, not by paraphrase"
    -> [rule] ag/routing_test.go:269
"read until `## Log`"
    -> [rule] ag/routing_test.go:270
"Without a feature document, include the user's request verbatim"
    -> [rule] ag/routing_test.go:271
"runs the spec's examples that the parent authorized (against isolated state when they mutate data)"
    -> [rule] ag/routing_test.go:273
"a verdict per `S#`"
    -> [rule] ag/routing_test.go:272
"reproduce it before deciding that it already works"
    -> [rule] ag/routing_test.go:274
"A test asserts every observable effect of the rule it covers (exit code, exact stdout and stderr, and that rejected input leaves stored data and counters unchanged), covers the cases the rule itself names (its examples, boundaries and errors), and goes through the public interface, never internal storage"
    -> [rule] ag/routing_test.go:1046
"A new or changed command, option or message updates the help text and docs"
    -> [rule] ag/routing_test.go:1047
"default applicable test-first policy"
    -> [rule] ag/routing_test.go:276
"applicable test-first policy"
    -> [rule, odd-reference] ag/routing_small_work_probe_test.go:21
"applicable test-first"
    -> [rule, odd-reference] internal/cli/sync_test.go:2096
"follow the Delegation Triggers below"
    -> [rule] ag/routing_test.go:826
"Delegation Triggers"
    -> [rule] internal/assets/assets_test.go:296; ag/routing_test.go:164
"Check a task off only after its outcome and checks were observed, and "
    -> [rule] ag/delivery_b_contract_test.go:124
"mirror the file and project the visible todo list at each task transition"
    -> [rule] ag/delivery_b_contract_test.go:27; ag/routing_test.go:1056
"Commit work units in reviewable slices of about 400 authored changed lines on the feature branch (branch first when on the default branch), with tests and docs alongside the behavior and a Conventional Commit message. A unit whose Risk line names a high-risk item gets its own commit so native review can take it alone, and the last slice closes the feature. Record the commit that holds each task in the feature document as evidence."
    -> [rule] ag/routing_test.go:67
"Commit work units in reviewable slices of about 400 authored changed lines on the feature branch"
    -> [rule] ag/routing_test.go:430
"branch first when on the default branch"
    -> [rule] ag/routing_test.go:431
"tests and docs alongside the behavior"
    -> [rule] ag/routing_test.go:432
"a Conventional Commit message"
    -> [rule] ag/routing_test.go:433
"A unit whose Risk line names a high-risk item gets its own commit so"
    -> [rule] ag/routing_test.go:434
"so native review can take it alone"
    -> [rule] ag/routing_test.go:68
"native review"
    -> [rule, odd-reference, review-lifecycle] internal/cli/orchestrator_install_test.go:141; ag/rdd_gating_test.go:36
"Record the commit that holds each task in the feature document as evidence"
    -> [rule] ag/routing_test.go:435
"Work-unit commits on the feature branch belong to an authorized large ODD implementation"
    -> [rule] ag/routing_test.go:436
"Push, pull request creation and merge stay the user's decisions under ordinary repository policy"
    -> [rule] ag/routing_test.go:437
"7. **Close.** Close only when no runnable authorized step remains. Then report the verified outcome, every failed, skipped, or pending check, and the next step."
    -> [rule] ag/routing_test.go:755
"An unavailable verifier or subagent is reported as unavailable; it is not retried and no extra ceremony is built around it"
    -> [rule] ag/routing_test.go:1057
"Hedged wording is not a stop"
    -> [rule] ag/harness_continuity_test.go:223; ag/routing_test.go:1011
"follow the orchestrator rule's Authorized work continuity"
    -> [rule] ag/claude_global_delivery_test.go:539
"Authorized work continuity"
    -> [rule] ag/orchestrator_parity_test.go:36
"A tracked task may end a turn pending only in one of these states: launched work still running, or a stop that Authorized work continuity lists. A failure with no permitted route is reported as incomplete. Independent authorized work goes on, and runnable work is never abandoned or an unverified outcome presented as final."
    -> [rule] ag/harness_continuity_test.go:23
"A tracked task may end a turn pending only in one of these states: launched work still running"
    -> [rule] ag/routing_test.go:1017
"A tracked task may end a turn pending"
    -> [rule] ag/harness_continuity_test.go:123
"launched work still running"
    -> [rule] ag/harness_continuity_test.go:67,163
"a stop that Authorized work continuity lists"
    -> [rule] ag/harness_continuity_test.go:83; ag/routing_test.go:1020
"A failure with no permitted route is reported as incomplete."
    -> [rule] ag/harness_continuity_test.go:165
"Independent authorized work goes on"
    -> [rule] ag/harness_continuity_test.go:85,158,159,160,161,162; ag/routing_test.go:1021
"runnable work is never abandoned or an unverified outcome presented as final"
    -> [rule] ag/harness_continuity_test.go:74; ag/routing_test.go:1022
"runnable work is never abandoned"
    -> [rule] ag/harness_continuity_test.go:158,166
"an unverified outcome presented as final"
    -> [rule] ag/harness_continuity_test.go:166
"Missing, partial, unavailable, or declined proof blocks the completion claim for the affected work only; independent authorized work and required authorized checks within budget go on. Checks stop only at an exhausted or denied boundary or when no permitted route remains. Report the exact blocker and any genuine human decision, and never invent a pass."
    -> [rule] ag/harness_continuity_test.go:24
"independent authorized work and required authorized checks within budget go on"
    -> [rule] ag/routing_test.go:1026
"required authorized checks within budget go on"
    -> [rule] ag/harness_continuity_test.go:114
"Checks stop only at an exhausted or denied boundary or when no permitted route remains."
    -> [rule] ag/harness_continuity_test.go:115,266; ag/routing_test.go:1027
"never invent a pass"
    -> [rule] ag/harness_continuity_test.go:108,267
"A report does not become a blind self-reprompt loop: repeating it without new input adds nothing."
    -> [rule] ag/harness_continuity_test.go:26
"receipt-driven development"
    -> [rule, review-lifecycle] ag/rdd_gating_test.go:26
"To resume an interrupted feature, call `mem_context`"
    -> [rule] ag/routing_test.go:775
```

### Under `(matched after lowercasing and whitespace folding; position approximate)`

```text
"continue when no human decision remains"
    -> [?] ag/decision_routing_test.go:359
"provider consent"
    -> [?] ag/decision_routing_test.go:226
"parallel writers"
    -> [?] ag/claude_global_delivery_test.go:503
"context backstop"
    -> [?] ag/claude_global_delivery_test.go:501
"Delivery strategy"
    -> [?] ag/orchestrator_parity_test.go:43
```

### Under `### Task Size`

```text
"### Task Size"
    -> [rule] ag/claude_global_delivery_test.go:274; ag/full_delegation_test.go:59; ag/routing_test.go:913
"no product or design decision is open"
    -> [rule] ag/routing_test.go:915
"Evidence budget"
    -> [rule] ag/routing_test.go:163
"**Contained risk**"
    -> [rule] ag/routing_test.go:916
"**Resumable from the diff**"
    -> [rule] ag/routing_test.go:917
"The number of files, commands or tests, fixes, or a requested todo list never decides size"
    -> [rule] ag/routing_test.go:920
"A task is **large** only when the resume test fails"
    -> [rule] ag/routing_test.go:919
"separate deliverables the user wants apart (never several features asked at once)"
    -> [rule] ag/routing_test.go:1141
"A bounded writer still makes the change"
    -> [rule] ag/routing_test.go:922
"bounded writer"
    -> [rule, review-lifecycle] internal/assets/assets_test.go:261
"runs its focused test and the suite, applying the test-first policy where it applies"
    -> [rule] ag/routing_test.go:921
"**High risk**"
    -> [rule] ag/routing_test.go:923
"(1) data or irreversible effects that cannot be rebuilt: migrations, changing or deleting existing stored data, persisted format changes (saving new records is not included, nor is a dev or test database that a seed or backup rebuilds);"
    -> [rule] ag/routing_test.go:1116
"(1) data or irreversible effects"
    -> [rule] ag/routing_test.go:924
"(3) contracts others consume: changing or removing a public API, CLI flag, config format, published export, or a mirrored prompt or contract others already consume (adding a flag, command or optional field is not included, a change the user requested is not high risk by itself, and an unrequested break in shared code is)"
    -> [rule] ag/routing_test.go:1005
"(6) no test would catch a regression"
    -> [rule] ag/routing_test.go:925
"only when a bounded look cannot tell whether (1)-(5) apply"
    -> [rule] ag/routing_test.go:926
"With review on, the native assess tier decides native review and you may only raise it; it never adds an independent verifier by itself, and only a named high-risk item does."
    -> [rule] ag/routing_test.go:952
"independent verifier"
    -> [rule] ag/rdd_gating_test.go:73
"**Risk line**: every code change closes with `Risk: item N (reason)` or `Risk: none`"
    -> [rule] ag/routing_test.go:1004
"Before writing `Risk: none`, check whether the diff changes code that existing behavior the request did not mention also uses"
    -> [rule] ag/routing_test.go:1006
"After explicit change intent is established"
    -> [rule] ag/routing_test.go:557
"the Delegation Triggers below decide who acts"
    -> [rule] ag/routing_test.go:558
"**Evidence budget:**"
    -> [rule] ag/routing_test.go:548,756
"decide or verify with one parallel batch"
    -> [rule] ag/claude_global_delivery_test.go:526
"one parallel batch"
    -> [rule] ag/orchestrator_parity_test.go:188
"at most 3 calls and approximately 10k tokens of evidence"
    -> [rule] ag/claude_global_delivery_test.go:500
"at most 3 calls"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:20; ag/claude_global_delivery_test.go:526; ag/orchestrator_parity_test.go:188
"approximately 10k tokens of evidence"
    -> [rule] ag/inject_test.go:481
"approximately 10k tokens"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:20; ag/orchestrator_parity_test.go:188
"bounded search and line ranges"
    -> [rule] ag/orchestrator_parity_test.go:189
"instead of whole large files"
    -> [rule] ag/orchestrator_parity_test.go:189
"File count, changed lines, size and perceived risk never decide who writes"
    -> [rule] ag/orchestrator_parity_test.go:196; ag/routing_test.go:819,930,982
```

### Under `### Delegation Triggers`

```text
"### Delegation Triggers"
    -> [rule] ag/claude_global_delivery_test.go:274,529; ag/rdd_gating_test.go:68; ag/routing_test.go:813
"Each trigger applies only when its condition holds, and none holds by default."
    -> [rule] ag/routing_test.go:814
"delegate through the runtime's subagent mechanism before continuing"
    -> [rule] ag/routing_test.go:815
"the parent context has to stay thin enough to orchestrate"
    -> [rule] ag/routing_test.go:816
"**Ask trigger:**"
    -> [rule] ag/routing_test.go:927
"**Mapping trigger:** when understanding goes beyond the evidence budget"
    -> [rule] ag/routing_test.go:817
"needs more than approximately 3 sequential lookups, launch one read-only explorer"
    -> [rule] ag/parity_t11_test.go:22
"more than approximately 3 sequential lookups"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:20; ag/orchestrator_parity_test.go:190
"one read-only explorer"
    -> [rule] ag/orchestrator_parity_test.go:191
"re-evaluate task size"
    -> [rule] ag/orchestrator_parity_test.go:190; ag/routing_test.go:931
"at most approximately 2k tokens with path:line evidence"
    -> [rule] ag/inject_test.go:482
"at most approximately 2k tokens"
    -> [rule] ag/orchestrator_parity_test.go:191
"approximately 2k tokens"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:21
"one parent spot check"
    -> [rule] ag/orchestrator_parity_test.go:192
"do not reread the whole mapped evidence"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:21; ag/claude_global_delivery_test.go:499; ag/orchestrator_parity_test.go:192
"**Verification trigger:** an independent verifier runs after the change's own checks, and only for a change whose Risk line names a high-risk item, as rarely as that allows"
    -> [rule] ag/verify_by_risk_test.go:70
"**Verification trigger:**"
    -> [rule] ag/full_delegation_test.go:59; ag/routing_test.go:928
"**Tracking trigger:**"
    -> [rule] ag/routing_test.go:929
"**Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer, whatever its size"
    -> [rule] ag/orchestrator_parity_test.go:277; ag/routing_test.go:979
"**Writer trigger:** every authorized mutation of repository content goes to a bounded `lsh-work` writer"
    -> [rule] ag/routing_test.go:818
"**Writer trigger:**"
    -> [rule] ag/claude_global_delivery_test.go:509
"every authorized mutation of repository content goes to a bounded `lsh-work` writer"
    -> [rule] ag/orchestrator_parity_test.go:195
"One writer takes one unit: a piece of behavior with its code, tests and docs together. One behavior is never split across writers, and a unit is never launched while a unit it depends on still runs."
    -> [rule] ag/routing_test.go:980
"One writer takes one unit: a piece of behavior with its code, tests and docs together."
    -> [rule] ag/orchestrator_parity_test.go:278
"Independent units with disjoint edit surfaces launch together in one turn"
    -> [rule] ag/routing_test.go:981
" in one turn"
    -> [rule] internal/assets/assets_test.go:238
"- **Parallel writers:** work in another repository goes in a fresh worktree based on that repository's main"
    -> [rule] ag/orchestrator_parity_test.go:282
"**Parallel writers:** work in another repository goes in a fresh worktree based on that repository's main"
    -> [rule] ag/routing_test.go:991
"**Parallel writers:**"
    -> [rule] ag/claude_global_delivery_test.go:503; ag/full_delegation_test.go:59
"Parallel units in the same local repository share the tree, each with declared disjoint edit surfaces"
    -> [rule] ag/routing_test.go:992
"the parent owns git"
    -> [rule] ag/routing_test.go:993
"writers run no repository-wide formatters, generators or installs"
    -> [rule] ag/routing_test.go:994
"a shared file has one owner writer"
    -> [rule] ag/routing_test.go:995
"the parent checks each writer's diff against its surface before accepting it"
    -> [rule] ag/routing_test.go:996
"one seam check runs at the end"
    -> [rule] ag/routing_test.go:997
"Units that need the same file use isolated worktrees"
    -> [rule] ag/routing_test.go:998
"**Invariants:** each writer prompt names the existing helpers its unit must reuse for shared state (for example the function that adds an entry other commands also add) and the invariants they keep (ordering, uniqueness, validation, normalization)"
    -> [rule] ag/routing_test.go:1062
"The writer reuses the existing function for shared state and does not re-implement that step with a different shape."
    -> [rule] ag/routing_test.go:1063
"**Preparation trigger:**"
    -> [rule] ag/routing_test.go:820
"reading that prepares a write, and broad research or context compression, belongs in the writer's prompt or a read-only explorer"
    -> [rule] ag/routing_test.go:1034
"reading that prepares a write"
    -> [rule] ag/orchestrator_parity_test.go:195
"reading that prepares"
    -> [rule] ag/claude_global_delivery_test.go:504
"broad research"
    -> [rule] ag/orchestrator_parity_test.go:195
"keep parent bash output bounded to counts, --stat, tail or summaries"
    -> [rule] ag/claude_global_delivery_test.go:498
"counts, --stat, tail or summaries"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:22; ag/orchestrator_parity_test.go:193
"delegate long suites and builds"
    -> [rule] ag/orchestrator_parity_test.go:193
"**Long-session backstop:**"
    -> [rule] ag/routing_test.go:821
"emits a \"Context backstop\" notice when it crosses approximately 150k parent-context tokens. On that notice, delegate the next multi-step unit"
    -> [rule] ag/parity_t11_test.go:23
"Context backstop"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:22; ag/claude_global_delivery_test.go:501; ag/orchestrator_parity_test.go:194
"approximately 150k"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:22; ag/orchestrator_parity_test.go:194
"150k parent-context tokens"
    -> [rule] ag/inject_test.go:447
"delegate the next multi-step unit (its reads, edits and checks) to a bounded writer with a short handoff; state checks stay with you."
    -> [rule] ag/claude_global_delivery_test.go:446
"delegate the next multi-step unit"
    -> [rule] internal/assets/orchestrator_evidence_budget_test.go:23; ag/orchestrator_parity_test.go:194; ag/routing_test.go:822
"**Route declaration:**"
    -> [rule] ag/routing_test.go:823
"record the writer and the trigger evidence per task"
    -> [rule] ag/routing_test.go:824
"so a skipped delegation is observable instead of silent"
    -> [rule] ag/routing_test.go:825
```

### Under `### Organic Driven Development`

```text
"### Organic Driven Development"
    -> [rule, odd-reference, odd-feature-tracking] ag/routing_test.go:389,783
"When the user declines, continue within the authorized scope only where that is safe without the missing evidence"
    -> [odd-reference] ag/routing_test.go:208
"disclose the unresolved uncertainty, and pause the affected unsafe decisions"
    -> [odd-reference] ag/routing_test.go:209
"Neither research nor a proposal is mandatory"
    -> [odd-reference] ag/routing_test.go:210
"Frame the problem before building: the intended outcome, the constraints and the current evidence, reading the relevant code"
    -> [odd-reference] ag/routing_test.go:213
"Scale the depth to uncertainty and consequence; there is no fixed questionnaire and no mandatory number of rounds"
    -> [odd-reference] ag/routing_test.go:214
"The parent owns product decisions"
    -> [odd-reference] ag/routing_test.go:215
"ask one focused user question only for a real unresolved product decision, then stop and wait"
    -> [odd-reference] ag/routing_test.go:216
"ask one focused user question only for a real unresolved product decision"
    -> [odd-reference] ag/decision_routing_test.go:388
"then stop and wait"
    -> [odd-reference] internal/assets/language_contract_test.go:200
"stop and wait"
    -> [odd-reference] internal/assets/language_contract_test.go:162
"Step 3 decides whether that question goes through a tool or as text."
    -> [odd-reference] ag/decision_routing_test.go:33,389
"Workers return gaps to the parent instead of assuming a choice"
    -> [odd-reference] ag/routing_test.go:217
"use the authorized documentation or web tools that are available and prefer primary sources"
    -> [odd-reference] ag/routing_test.go:222
"Attribute material claims to source URLs or code locations"
    -> [odd-reference] ag/routing_test.go:223
"keep verified facts, assumptions, contradictions, freshness and gaps apart"
    -> [odd-reference] ag/routing_test.go:224
"If the tools are unavailable, state the limitation without inventing access or evidence"
    -> [odd-reference] ag/routing_test.go:226
"pause only the unsafe decisions that depend on the missing evidence"
    -> [odd-reference] ag/routing_test.go:227
"call WebSearch with `allowed_domains` set to the official docs host and the project's version in the query"
    -> [odd-reference] ag/routing_test.go:230
"WebSearch returns only titles and URLs, so read the page with WebFetch before stating a fact, and cite its URL"
    -> [odd-reference] ag/routing_test.go:231
"Send multi-page reading to a fresh worker so fetched pages stay out of the parent context"
    -> [odd-reference] ag/routing_test.go:232
"the per-session search budget is shared with subagents"
    -> [odd-reference] ag/routing_test.go:233
"Research returns concise findings, a recommendation, tradeoffs, open questions and implementation implications"
    -> [odd-reference] ag/routing_test.go:225
"forward these research instructions to a fresh general exploration or research worker through the existing delegation"
    -> [odd-reference] ag/routing_test.go:218
"no specialized research agent is created"
    -> [odd-reference] ag/routing_test.go:219
"Run at most one scoped, independent, read-only challenge of a high-consequence premise that is unproven, even in a small security-critical change. Name the premise, the evidence and the consequence, and start no debate loop; deterministic failures need fixes, not model debate."
    -> [odd-reference] ag/rdd_gating_test.go:142
"Run at most one scoped, independent, read-only challenge of a high-consequence premise that is unproven"
    -> [odd-reference] ag/rdd_gating_test.go:61
"Run at most one scoped, independent, read-only challenge"
    -> [odd-reference] internal/cli/orchestrator_install_test.go:122
"at most one scoped, independent, read-only challenge"
    -> [odd-reference] ag/routing_test.go:329
"high-consequence premise that is unproven, even in a small security-critical change"
    -> [odd-reference] ag/routing_test.go:330
"deterministic failures need fixes, not model debate."
    -> [odd-reference] ag/rdd_gating_test.go:62
"deterministic failures need fixes, not model debate"
    -> [odd-reference] ag/routing_test.go:331
"The native review refuter owns native review claims, so the challenge neither duplicates nor bypasses it."
    -> [odd-reference] ag/rdd_gating_test.go:112
"The native review refuter owns native review claims, so the challenge neither duplicates nor bypasses it"
    -> [odd-reference] ag/routing_test.go:357
"The native review refuter owns native review claims"
    -> [odd-reference] internal/cli/orchestrator_install_test.go:131
"refuter owns native review claims"
    -> [odd-reference] ag/routing_test.go:356
"Validate consequential premises against the available evidence before building"
    -> [odd-reference] ag/routing_test.go:334
"reuse relevant sibling investigation instead of repeating it"
    -> [odd-reference] ag/routing_test.go:335
"Run focused checks while iterating and all applicable full checks at task closure"
    -> [odd-reference] ag/routing_test.go:336
"with no hard spend or line gate"
    -> [odd-reference] ag/routing_test.go:337
"keep the applicable test-first policy, native review, safety and consent requirements intact"
    -> [odd-reference] ag/routing_test.go:358
"keep the applicable test-first policy"
    -> [odd-reference] ag/routing_test.go:338
"For a large authorized implementation, create the feature document automatically after exploration"
    -> [odd-feature-tracking] ag/routing_test.go:202
"with no permission prompt for tasks or storage"
    -> [odd-feature-tracking] ag/routing_test.go:203
"Treat about 400 authored changed lines per ODD task (additions plus deletions) only as a planning heuristic"
    -> [odd-feature-tracking] ag/routing_test.go:294
"smallest coherent behavior with its tests and docs"
    -> [odd-feature-tracking] ag/routing_test.go:295
"not a task acceptance criterion, hard cap, counter-trigger, automatic stop, forced split, or review trigger"
    -> [odd-feature-tracking] ag/routing_test.go:354
"not a task acceptance criterion, hard cap, counter-trigger, automatic stop"
    -> [odd-feature-tracking] ag/routing_test.go:296
"naturally exceeds it, say briefly why and continue without size-only rework loops"
    -> [odd-feature-tracking] ag/routing_test.go:297
"Do not delete spaces, blank lines or comments for cosmetic line savings"
    -> [odd-feature-tracking] ag/routing_test.go:298
"do not omit tests, minify, add gratuitous abstractions or split artificially to fit the heuristic"
    -> [odd-feature-tracking] ag/routing_test.go:299
"Forward this same advisory-only instruction when delegating tasks to subagents"
    -> [odd-feature-tracking] ag/routing_test.go:300
"existing PR size gates stay as they are"
    -> [odd-feature-tracking] ag/routing_test.go:301
"A user's line limit is a ceiling, never an exact-count gate, and no acceptance gate is invented that the user did not ask for"
    -> [odd-feature-tracking] ag/routing_test.go:303
"current project"
    -> [odd-feature-tracking] ag/routing_test.go:238
"reuse the same feature identity, and never overwrite another feature"
    -> [odd-feature-tracking] ag/routing_test.go:242
"There is one feature document, not a separate plan file or topic"
    -> [odd-feature-tracking] ag/routing_test.go:245
"stable content first and the growing log last"
    -> [odd-feature-tracking] ag/routing_test.go:260
"authorized scope, acceptance criteria and applicable checks"
    -> [odd-feature-tracking] ag/routing_test.go:241
"never summarize or reword those fragments"
    -> [odd-feature-tracking] ag/routing_test.go:265
"add no requirement the user never asked for"
    -> [odd-feature-tracking] ag/routing_test.go:266
"a stable task ID"
    -> [odd-feature-tracking] ag/routing_test.go:240
"`L1` holds the user's original request verbatim"
    -> [odd-feature-tracking] ag/routing_test.go:267
"the rationale for meaningful accepted changes"
    -> [odd-feature-tracking] ag/routing_test.go:247
"verification evidence, progress and the next step"
    -> [odd-feature-tracking] ag/routing_test.go:246
"Routine corrections stay brief; there is no exhaustive decision journal"
    -> [odd-feature-tracking] ag/routing_test.go:248
"the full current document and its repository-relative file locator"
    -> [odd-feature-tracking] ag/routing_test.go:239
"An accepted user, review or verification change"
    -> [odd-feature-tracking] ag/routing_test.go:249
"updates the affected intent and TODOs automatically"
    -> [odd-feature-tracking] ag/routing_test.go:285
"rewrites only the affected `S#` and reopens only its linked task"
    -> [odd-feature-tracking] ag/routing_test.go:268
"Valid completed and unrelated work stays"
    -> [odd-feature-tracking] ag/routing_test.go:286
"genuinely new tasks are added or invalidated items reopened with a reason"
    -> [odd-feature-tracking] ag/routing_test.go:250
"invalidated items reopened"
    -> [odd-feature-tracking] ag/routing_test.go:287
"Findings alone never authorize scope expansion or automatic acceptance"
    -> [odd-feature-tracking] ag/routing_test.go:251
"business scope changes still need user authorization"
    -> [odd-feature-tracking] ag/routing_test.go:288
"Check off only observed outcomes that have applicable proof"
    -> [odd-feature-tracking] ag/routing_test.go:289
"failed, unavailable, skipped or pending checks"
    -> [odd-feature-tracking] ag/routing_test.go:290
"Checkboxes grant no approval or receipt"
    -> [odd-feature-tracking] ag/routing_test.go:353
"Checkboxes grant no approval"
    -> [odd-feature-tracking] ag/routing_test.go:291
"Read both writes back with the normal read tool. They are not atomic, and no comparison or reconciliation script or gate is written for them"
    -> [odd-feature-tracking] ag/routing_test.go:315
"After a partial or failed sync, check which writes already applied and continue from that state; an applied write is never replayed"
    -> [odd-feature-tracking] ag/routing_test.go:317
"The file is the source: a mirror that differs from the file just written is refreshed from the file and never blocks."
    -> [odd-feature-tracking] ag/delivery_b_contract_test.go:114
"The file is the source: a mirror that differs from the file just written is refreshed from the file and never blocks"
    -> [odd-feature-tracking] ag/routing_test.go:318
"Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close; `## Log` entries and evidence added between those points go to the file only and reach the mirror at the next one"
    -> [odd-feature-tracking] ag/routing_test.go:320
"When Engram is unavailable, keep the local progress and mark the mirror pending explicitly"
    -> [odd-feature-tracking] ag/routing_test.go:322
"do not claim success and do not block unrelated safe work"
    -> [odd-feature-tracking] ag/routing_test.go:325
"Resynchronize when it is available"
    -> [odd-feature-tracking] ag/routing_test.go:323
"When a file write is unsafe or unavailable, keep the existing state and report the limitation"
    -> [odd-feature-tracking] ag/routing_test.go:324
"On irreconcilable edits, preserve both versions and ask only about the real conflict"
    -> [odd-feature-tracking] ag/routing_test.go:326
"read the actual task file"
    -> [odd-feature-tracking] ag/routing_test.go:309
"Do not infer active work from the newest global memory"
    -> [odd-feature-tracking] ag/routing_test.go:310
"Reconcile current requirements, code and proof before resuming"
    -> [odd-feature-tracking] ag/routing_test.go:311
"Start from the latest `Handoff` entry in `## Log`."
    -> [odd-feature-tracking] ag/plan_pause_test.go:27
"Before implementation or resume, the parent reads both the actual file and the full observation"
    -> [odd-feature-tracking] ag/routing_test.go:252
"passes the locator, task IDs and linked `S#`. Workers read the document until `## Log` before editing"
    -> [odd-feature-tracking] ag/routing_test.go:253
"boundary, adjacency, empty, encoding, ordering, precision, idempotency, concurrency"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:556
"a single batched clarification"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:557
"They are never added as requirements on your own"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:558
"logged verbatim in `## Log`"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:559
"an edge dismissed as irrelevant is logged with its reason"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:560
"fresh `lsh-explore`"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:561
"has no way to question its author"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:562
"nothing important left"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:563
"decide it and log the decision as an `L#` entry"
    -> [odd-feature-tracking] ag/claude_global_delivery_test.go:564
"- Plan check, for large tracked features only: before launching the first writer, verify that every `S#` is linked by at least one task, that each task names a runnable check (a test name or command), and that tasks planned in parallel declare disjoint edit surfaces and share no state (shared files, generated goldens, shared helpers). A gap is fixed in the feature document before launching, not after."
    -> [odd-feature-tracking] ag/plan_pause_test.go:25
"- Pause handoff: when a session stops with a tracked feature unfinished (user stop, limit or end of session), append one `## Log` entry named \"Handoff\" holding done (task IDs and commits), pending (task IDs), the next action as a runnable step, and gotchas (decisions with the reason, blockers, uncommitted state), then refresh the Engram mirror. Task statuses stay as they are; no \"paused\" status exists."
    -> [odd-feature-tracking] ag/plan_pause_test.go:26
"Apply one default test-first policy"
    -> [odd-reference] ag/claude_global_delivery_test.go:284
"relevant runnable deterministic test and a clear expected outcome"
    -> [odd-reference] ag/routing_test.go:277
"relevant runnable deterministic test"
    -> [odd-reference] ag/routing_test.go:23
"observe RED before implementation, implement GREEN, then refactor"
    -> [odd-reference] ag/routing_test.go:278
"observe RED before implementation"
    -> [odd-reference] ag/routing_test.go:23
"Write one RED test per requested rule"
    -> [odd-reference] ag/routing_test.go:1039
"For every existing command or option the change touches, add one test proving its previous behavior still holds"
    -> [odd-reference] ag/routing_test.go:1040
"and no other cases"
    -> [odd-reference] ag/routing_test.go:1041
"An existing behavior counts as touched when it shares the code you changed (options, parsers, helpers, validation)"
    -> [odd-reference] ag/routing_test.go:1042
"Before finishing, run a differential check: for each existing command that shares the code you changed, run it with the new or changed input (for example a new option passed to a sibling subcommand) against the previous code (a copy of the base commit in a `mktemp -d` scratch directory, never committed as a test; committed tests never read git history or a fixed commit) and against your change, and compare stdout, stderr and exit code. A difference nobody asked for is a regression to fix and pin with a test."
    -> [odd-reference] ag/routing_test.go:1045
"a copy of the base commit in a `mktemp -d` scratch directory, never committed as a test; committed tests never read git history or a fixed commit"
    -> [odd-reference] ag/routing_test.go:1142
"Tests or frameworks being present do not by themselves establish applicability"
    -> [odd-reference] ag/routing_test.go:23,279
"passive documentation, an unavailable runner, or no meaningful runnable RED"
    -> [odd-reference] ag/routing_test.go:280
"passive documentation"
    -> [odd-reference] ag/routing_test.go:23
"no meaningful runnable RED"
    -> [odd-reference] ag/routing_test.go:23
"explain the exception and run proportionate functional or structural checks"
    -> [odd-reference] ag/routing_test.go:281
"run proportionate functional or structural checks"
    -> [odd-reference] e2e/organicruntime/organic_runtime_test.go:573
"Keep test scratch state (temporary directories, `HOME`, `TMPDIR`, tool caches) outside the worktree in a `mktemp -d` directory; when it must live inside the worktree, use a path git excludes and remove it before finishing, so that no tool cache or scratch path remains in the change. Subagents never delete scratch: they report its exact paths, and the parent removes the scratch outside the worktree after use, including the paths a worker or verifier reports. Forward the applicable runner, this test discipline"
    -> [odd-reference] ag/routing_test.go:40
"never invent RED/GREEN evidence or a runner"
    -> [odd-reference] ag/routing_test.go:282
"Keep the existing native risk selection and the applicable functional verification"
    -> [odd-reference] ag/routing_test.go:361
"applicable functional verification"
    -> [odd-reference] ag/routing_test.go:341
"Run applicable functional checks per task, not a review cycle per TODO checkbox"
    -> [odd-reference] ag/routing_test.go:362,462
"Run applicable functional checks per task"
    -> [odd-reference] ag/rdd_gating_test.go:143; ag/routing_test.go:342
"The native review candidate is a work-unit commit or a PR slice, never a TODO checkbox and never the accumulated feature branch"
    -> [odd-reference] ag/routing_test.go:363,459
"lsh review assess --cwd <repo> --agent "
    -> [odd-reference, review-lifecycle] ag/rdd_gating_test.go:114
"lsh review assess"
    -> [odd-reference, review-lifecycle] internal/cli/review_assess_test.go:234
"review assess"
    -> [odd-reference, review-lifecycle] ag/rdd_gating_test.go:29
"--cwd <repo>"
    -> [odd-reference, review-lifecycle] internal/cli/review_narration_test.go:116
"--agent claude"
    -> [odd-reference, review-lifecycle] internal/cli/sync_test.go:305
" --committed-only"
    -> [odd-reference, review-lifecycle] internal/cli/review_start_evidence_test.go:415
"When `review_due` is true (`high_risk`), or when the user explicitly asks for a review, execute the returned `next_transition.command` verbatim with your `--lenses`/`--lenses-reason` selection appended"
    -> [odd-reference] ag/routing_test.go:466
"When `review_due` is true (`high_risk`), or when the user explicitly asks for a review"
    -> [odd-reference] ag/verifier_review_due_external_test.go:33
"it is the exact preflight STATUS for the same `--base-ref`/`--committed-only` selectors"
    -> [odd-reference] ag/routing_test.go:467
"the reviewed boundary advances to this commit once that review is acknowledged"
    -> [odd-reference] ag/routing_test.go:468
"When `review_due` is false, record `review_due_reason` and continue: `passive` needs no review and the boundary advances"
    -> [odd-reference] ag/routing_test.go:471
"When `review_due` is false, record `review_due_reason` and continue"
    -> [odd-reference] ag/verifier_review_due_external_test.go:34
"`under_budget` (medium risk, not a size cap) is not auto-reviewed and stays pending until a high-risk commit or the user asks"
    -> [odd-reference] ag/routing_test.go:472; ag/verifier_review_due_external_test.go:35
"`already_reviewed` means this exact range is already covered by terminal authority"
    -> [odd-reference] ag/routing_test.go:473
"When a high-risk unit follows pending `under_budget` commits, assess the open slice first. Review the pending slice only when `review_due` is true or the user explicitly asks; otherwise keep the pending boundary and proceed without starting a review. A task boundary neither authorizes review nor advances a reviewed boundary"
    -> [odd-reference] ag/routing_test.go:478
"assess the open slice first. Review the pending slice only when `review_due` is true or the user explicitly asks; otherwise keep the pending boundary and proceed without starting a review"
    -> [odd-reference] ag/verifier_review_due_external_test.go:36
"Review the pending slice only when `review_due` is true or the user explicitly asks"
    -> [odd-reference] ag/review_due_boundary_test.go:20
"otherwise keep the pending boundary and proceed without starting a review"
    -> [odd-reference] ag/review_due_boundary_test.go:21
"A task boundary neither authorizes review nor advances a reviewed boundary"
    -> [odd-reference] ag/verifier_review_due_external_test.go:37
"The first boundary is the branch point, and every reviewed boundary becomes the next base"
    -> [odd-reference] ag/routing_test.go:483
"Record per commit the assessed tier and outcome: granted, declined, passive, medium, already reviewed, or unavailable"
    -> [odd-reference] ag/routing_test.go:484
"An unavailable or failed assessment never lowers the tier: report the missing assessment proof, and never infer `review_due` or construct a preflight transition"
    -> [odd-reference] ag/routing_test.go:485
"report the missing assessment proof, and never infer `review_due` or construct a preflight transition"
    -> [odd-reference] ag/review_due_boundary_test.go:22; ag/verifier_review_due_external_test.go:38
"Existing risk, consent and authority stay unchanged"
    -> [odd-reference] ag/routing_test.go:364,486
"no existing delivery gate is skipped"
    -> [odd-reference] ag/rdd_gating_test.go:144; ag/review_due_boundary_test.go:25; ag/routing_test.go:343,365
"A task list or an assumption challenge never enables review"
    -> [odd-reference] ag/routing_test.go:366
"Delivery follows work units"
    -> [odd-feature-tracking] ag/rdd_gating_test.go:71; ag/routing_test.go:440
"forecast the authored changed lines (additions plus deletions, generated files excluded) from the task list"
    -> [odd-feature-tracking] ag/routing_test.go:441
"keep a running count from work-unit commits"
    -> [odd-feature-tracking] ag/routing_test.go:442
"`ask-on-risk` (default), `auto-chain`, `single-pr`, or `exception-ok`"
    -> [odd-feature-tracking] ag/routing_test.go:443
"apply the chosen strategy only when the user asks to publish (push or PR), never before a local work-unit commit"
    -> [odd-feature-tracking] ag/delivery_b_contract_test.go:26; ag/routing_test.go:445
"`ask-on-risk` asks once for the chain strategy, `stacked-to-main` or `feature-branch-chain`"
    -> [odd-feature-tracking] ag/routing_test.go:446
"`auto-chain` asks only for a missing chain strategy and slices automatically"
    -> [odd-feature-tracking] ag/routing_test.go:447
"record the slice boundaries, meaning which commits each pull request holds, in the feature document"
    -> [odd-feature-tracking] ag/delivery_b_contract_test.go:113; ag/routing_test.go:448
"Resolve the `work-unit-commits` and `chained-pr` skills by registry name before planning or creating any pull request, and never hardcode their paths"
    -> [odd-feature-tracking] ag/routing_test.go:449
"When review is enabled, start from the existing native candidate risk assessment"
    -> [odd-reference] ag/routing_test.go:370
"A passive or low result uses silent structural checks, with no reviewer and no consent ceremony"
    -> [odd-reference] ag/routing_test.go:372
"A medium or high result relays the existing candidate consent only when `review_due` is true or the user explicitly asks"
    -> [odd-reference] ag/review_due_boundary_test.go:23; ag/verifier_review_due_external_test.go:39
"A medium or high result relays the existing candidate consent"
    -> [odd-reference] ag/routing_test.go:373
"native review runs only on grant, and a decline continues under ordinary policy"
    -> [odd-reference] ag/review_due_boundary_test.go:24; ag/verifier_review_due_external_test.go:40
"native review runs only on grant"
    -> [odd-reference] ag/routing_test.go:374
"a decline continues under ordinary policy"
    -> [odd-reference] ag/routing_test.go:375
"Model judgment, task size and defect severity do not lower a prospective candidate's risk"
    -> [odd-reference] ag/routing_test.go:376
"a failed assessment never implies low risk"
    -> [odd-reference] ag/routing_test.go:377
"`--escalate-item <1-6> --escalate-reason \"<one line>\"`"
    -> [odd-reference, review-lifecycle] ag/orchestrator_t12_probe_test.go:65
"--escalate-item <1-6> --escalate-reason"
    -> [odd-reference, review-lifecycle] ag/routing_test.go:948
"never lower it"
    -> [odd-reference] ag/routing_test.go:949
"Follow the native continuations and authority without bypassing a gate"
    -> [odd-reference] ag/verifier_review_due_external_test.go:41
"When review is disabled, start no review and prompt for none; ordinary checks remain"
    -> [odd-reference] ag/routing_test.go:378; ag/verifier_review_due_external_test.go:42
```

### Under `### Receipt-driven development is user-owned`

```text
"### Receipt-driven development is user-owned"
    -> [rule, review-lifecycle] ag/claude_global_delivery_test.go:274,625
"Receipt-driven development is user-owned"
    -> [rule, review-lifecycle] internal/cli/orchestrator_install_test.go:129; ag/orchestrator_test.go:138; ag/rdd_gating_test.go:15,27,151
"lsh review mode enable|disable|status"
    -> [rule, review-lifecycle] e2e/organicruntime/organic_runtime_test.go:580; internal/cli/orchestrator_install_test.go:130; ag/rdd_gating_test.go:113; ag/routing_test.go:597
"lsh review mode"
    -> [rule, review-lifecycle] ag/routing_test.go:590; ag/verifier_review_due_external_test.go:25
"It is **on by default and opt-out**."
    -> [review-lifecycle] ag/routing_test.go:622
"on by default"
    -> [rule, review-lifecycle] internal/cli/review_mode_test.go:44
"candidate consent stays separate from the mode default"
    -> [review-lifecycle] ag/verifier_review_due_external_test.go:43
"`status` is read-only"
    -> [review-lifecycle] ag/routing_test.go:598
"deciding source and the effective mode"
    -> [review-lifecycle] ag/routing_test.go:599
"A `default` deciding source means nobody has chosen, so the effective mode is on."
    -> [review-lifecycle] ag/routing_test.go:623
"When the user asks to stop using receipt-driven development, run `disable`."
    -> [review-lifecycle] ag/routing_test.go:625
"Do not argue, do not work around it, and do not propose alternatives first."
    -> [review-lifecycle] ag/routing_test.go:626
"While it is disabled, keep working through the ODD protocol and bounded writers"
    -> [review-lifecycle] ag/claude_global_delivery_test.go:613,625
"do not start reviews, do not retry, do not reactivate it, and do not fall back to any retired path"
    -> [review-lifecycle] ag/routing_test.go:628
"reports `disabled/unmanaged`"
    -> [review-lifecycle] ag/routing_test.go:629
"never a fabricated approval"
    -> [review-lifecycle] ag/routing_test.go:630
"Never toggle the mode automatically or persist a preference"
    -> [review-lifecycle] ag/claude_global_delivery_test.go:614,625
"Never toggle the mode automatically"
    -> [review-lifecycle] ag/routing_test.go:624; ag/verifier_review_due_external_test.go:44
"never enable receipt-driven development on the user's behalf unless the user explicitly asks for it."
    -> [review-lifecycle] ag/routing_test.go:627
"never enable receipt-driven development on the user's behalf"
    -> [review-lifecycle] ag/routing_test.go:367
```

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `e2e/organicruntime/organic_runtime_test.go` | deleted; rewritten in `tests-k8.md` |
| `internal/cli/review_assess_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_narration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestRenderRoutingMatchesGoldens`.
