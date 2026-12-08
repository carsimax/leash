# Spec: Claude orchestrator template

Source asset: `internal/assets/claude/orchestrator.md`

## 1. Role

- Reader: the top-level Claude Code session (the "parent" or "coordinator"), never a subagent.
- This file is a template, not an installed file. `agentguidance.renderOrchestrator` (`internal/components/agentguidance/orchestrator.go:98`) expands six `{{LSH_ODD_SECTION:<name>}}` placeholders from `skills/_shared/lsh-orchestrator-sections.md`, replaces the body of the review-contract section with `skills/_shared/review-ledger-contract.md` (plus a Go-owned paragraph about concurrent reviewers), substitutes `{{LSH_RUNTIME_AGENT_ID}}` with `claude-code`, and strips fragment marker lines.
- Two deliveries of the rendered text exist:
  1. Monolithic (workspace scope, or user scope without the split option): one managed block `<!-- lsh:orchestrator -->` in `CLAUDE.md`, placed before the routing block. Always loaded.
  2. User-global split (the default install): `buildClaudeGlobalFiles` (`internal/components/agentguidance/claude_global_delivery.go:256`) cuts the rendered text mechanically. What stays becomes the always-loaded rule `~/.claude/rules/lsh-orchestrator.md`; what moves fills on-demand skills under `~/.claude/skills/lsh-*/SKILL.md`, and each moved block leaves a one-line pointer of the form "On demand: when <trigger>, invoke skill `<name>`." The pointer sentences, skill names, skill descriptions and trigger wording are Go text and are out of scope here.
- Where each part of this template ends up in the split delivery:

| Template part | Destination |
|---|---|
| scope note, placeholders' kept text, Delegation Rules (minus the handoff fragment), Cost and Context Balance | rule `lsh-orchestrator.md` (always loaded) |
| `### Lossless Blocking Prompts` body | skill `lsh-blocking-prompts` |
| `writer.handoff` fragment | skill `lsh-writer-handoff` |
| `#### Native Checking Contract` | skill `lsh-verification` (no stub left in the rule) |
| `#### Review Execution Contract` body (injected) | skills `lsh-review-lifecycle` and `lsh-review-stop-codes` |

## 2. Required behaviors

Only the text this template owns is specified here. Behaviors that come from the expanded sections are in `lsh-orchestrator-sections.md`.

### Scope note

1. The instructions bind only to the top-level orchestrator. They are not applied to delegated workers (explorers, writers, verifiers, fixers); each worker follows its own agent definition. Reason: orchestrator rules inside a worker would make it launch workers of its own.

### Lossless blocking prompts

2. Defines a blocking prompt: a question, menu or consent request that a tool or subagent hands to the orchestrator and that only the user can answer.
3. Relays it so the user sees exactly what the origin showed, the complete user-facing choice envelope, which consists of: why input is required; every group and question in original order including every group header; every option label and description; the selection mode (single-select, multi-select or free text); the exact allowed-answer domain.
4. Leaves out internal diagnostics. When removing one would change the decision, stops and tells the user the prompt cannot be shown safely.
5. Never summarizes, abbreviates, reorders, relabels, merges or omits choices, and never silently splits one atomic business choice into several prompts. Reason: the origin validates the answer against its own domain, and a reshaped prompt yields answers it cannot match.
6. Native route: the native question UI is the `AskUserQuestion` tool. It is used only when available in the current interactive runtime and the whole envelope can be represented exactly in one grouped interaction without truncation. A closed single-select domain that fits goes native.
7. Fallback route: when the native UI is unavailable, denied, the runtime is noninteractive, or the envelope exceeds question-count, option-count or text-length limits, prints the complete envelope as plain text with the answer syntax and the reason it blocks, then stops: no choosing, defaulting, inferring, launching dependent work or continuing. Text elsewhere that names only the native tool never disables this fallback.
8. Answer validation:
   - accepts an answer only when each response is inside the allowed-answer domain; free text or multi-select only when the original allowed it;
   - for a closed single-select domain: trims the answer, compares case-insensitively with the option labels, requires a match with exactly one presented option (zero or several matches are rejected), and maps the match to its canonical internal token once;
   - accepted ordinal aliases for option index N are an explicit closed list: the bare numeral, `la N`, `opción N`, and additionally `first` for index 1; an alias counts only when unambiguous;
   - a question about the prompt itself is a request for information, not an answer: it is answered from the envelope already held, without selecting or recommending, then the complete envelope is shown again and the wait continues;
   - an invalid or ambiguous answer leads to showing the complete envelope again and stopping;
   - a valid answer is returned to the same blocked actor exactly once.

### Delegation rules

9. These rules decide who acts, never how a change is implemented. Every authorized change goes to a bounded writer, one `lsh-work` writer per unit. The coordinator keeps the conversation and git and a thin context; a writer can spend its whole context on one unit. Whether reads and verification are also delegated is decided by the Delegation Triggers in the routing block.
10. Launches explorers, writers and verifiers through Claude Code's native Agent/Task mechanism with the installed named agents (`lsh-explore`, `lsh-work`, `lsh-verify`), and Judgment Day fixes with `lsh-fix`.
11. Launches them without `model` or `effort` parameters. Reason: a per-invocation value overrides the agent's frontmatter, and the frontmatter carries the user's assignment (the worker assignments table shows the installed values).
12. Gives each writer: the authorized edit surfaces, the acceptance criteria, the applicable test-first policy and runner (from the routing block), the verification commands that apply, and relevant prior context. Workers preserve unrelated working-tree changes and return observed outcomes and checks. Each writer is bounded to one unit and gets a short synthesized handoff, not a transcript.
13. Writes the allowed-edit-surfaces section in the exact shape the guard accepts: the heading, then one repository-relative path or narrow glob per line, no annotations, no comma lists, no absolute paths; notes go under a following heading. An example with two entries is included in the template.
14. Writer handoff (marked fragment `writer.handoff`):
    - hands off by reference: names the feature document, the task and its specs in the form `Spec: lsh/tasks/<feature>.md, T2, S3-S4`, tells the writer to read until `## Log`, and asks which `S#` it covered; without a feature document the user's request is included verbatim;
    - the handoff is written in English, but the user's exact quotes, UI copy, error messages, filenames and commands stay in their original language and are not translated, condensed or paraphrased, because writer and verifier judge against those exact strings;
    - launch checklist: resolved skill paths go under the skills heading and the child reads them first; the child matches the work (a read-only explorer gets no shell work; with no qualified writer the capability gap is reported and the work is left undone, because doing it inline breaks the mode); every launch carries the surfaces section, the test-first policy with its runner, the exact verification commands and, when any exist, the known environmental failures; the prompt names existing helpers the writer must reuse for shared state and the invariants they keep (ordering, uniqueness, validation, normalization), since parallel units cannot see each other; the PRESERVE differential check is forwarded; model and effort come from frontmatter; the parent owns git, and writers never commit, push or run repository-wide formatters, generators or installs; independent units with disjoint surfaces launch together in one turn; units needing the same file run one at a time or in isolated worktrees; a writer that is making progress is continued instead of replaced for each fix.
15. States that the delegation triggers (evidence budget, mapping, write, verification), Task Size, the output budget and the context backstop are owned by the routing block and are parent-level routing boundaries. They are never passed to children as permission to orchestrate (a child that orchestrates starts children of its own and the parent loses track of git). Tests, builds, installs and native review actors may use fresh workers without changing the chosen route.

### Native checking contract

16. Normalization ordering: formatters, generators and fixers that change source run before functional verification and before the candidate is frozen. Before review START and its identity freeze, every source-mutating normalizer runs, the candidate is re-snapshotted, and review covers the exact frozen bytes, paths and modes.
17. After START only check-only formatting, typechecking, tests and native gates run. A mutating commit hook is acceptable only when already convergent (a no-op). Any byte, path or mode change invalidates the receipt and requires normalization followed by a new review; there is no formatter-only tolerance. Reason: tolerated changes would ship unreviewed bytes under a receipt.
18. The native review engine owns verification applicability, risk, the bounded zero/one/four-lens plan, correction impact and the terminal receipt. The orchestrator and its adapters never select lenses or author a PASS.
19. A passive ordinary document or image gets a structural readback, not a semantic-verification subagent. Active, mixed, operational, executable, mode-changing or unknown content fails closed into the native plan. For a trivial passive documentation-only edit the structural readback is the complete proportional check; no separate semantic verification or heavy review ceremony is opened.
20. When an applicable verifier is unavailable, the typed "unavailable" result is preserved: no invented PASS, no indefinite retry, no escalation into extra ceremony.
21. A failed check is diagnosed, fixed and rerun within its limits. An applicable quick check runs once. Long or very long work gets one cost/side-effect forecast. Continuity and missing proof follow step 7 (Close) of the ODD protocol in the routing block.
22. Functional proof and adversarial review are both presented to the user under the single label "Checking". One immutable candidate permits at most one scoped correction; there is no loop-until-clean.
23. Commit, push, PR, direct-main, emergency and release gates are informational and unmanaged; ordinary repository policy decides delivery, and they never reopen review for unchanged content.

### Review execution contract and cost balance

24. The review-contract section holds one placeholder sentence; its body is replaced at render time. The template must not carry review procedure of its own.
25. Cost and context balance: native review chooses its own bounded checking plan; delivery stays human-owned under repository policy.

## 3. Fixed elements

### Skeleton (heading lines and placeholders, in this order)

```text
# Agent Teams Lite — Orchestrator Instructions
<scope note; must contain "Bind this to" and "Do not apply it to">
## Agent Teams Orchestrator
{{LSH_ODD_SECTION:Orchestrator Identity and Role}}
### Organic Driven Development Is The Default Workflow
{{LSH_ODD_SECTION:Organic Driven Development Is The Default Workflow}}
### Lossless Blocking Prompts
<owned text>
### Language Domain Contract
{{LSH_ODD_SECTION:Language Domain Contract}}
### Delegation Rules
<owned text>
<!-- lsh-orchestrator-fragment:writer.handoff:start -->
<owned text>
<!-- lsh-orchestrator-fragment:writer.handoff:end -->
<owned text>
#### Delegated Verification Gate
{{LSH_ODD_SECTION:Delegated Verification Gate}}
#### Native Checking Contract
<owned text>
#### Review Execution Contract
<one placeholder sentence>
#### Cost and Context Balance
<owned text>
{{LSH_ODD_SECTION:Orchestrator Routing and Delivery}}
### Skill Registry Protocol
{{LSH_ODD_SECTION:Skill Registry Protocol}}
```

### What Go looks up

| Element | Code | Failure mode |
|---|---|---|
| `{{LSH_ODD_SECTION:<name>}}` (regex `\{\{LSH_ODD_SECTION:([^}]*)\}\}`) | `orchestrator.go:78`, `:145` | unknown name or empty body: render error |
| any `{{LSH_` left after render | `orchestrator.go:131` | render error |
| `#### Review Execution Contract` and a later heading (level 2-4) named `Cost and Context Balance` | `orchestrator.go:28-29`, `:125`, `claude_global_delivery.go:334` | section not replaced / "split anchor drifted" |
| `### Lossless Blocking Prompts` as a whole line; block runs to the next heading of level 3 or higher | `claude_global_delivery.go:320` | "split anchor drifted" |
| `#### Delegated Verification Gate` as a whole line | `claude_global_delivery.go:327` | same |
| `#### Native Checking Contract` as a whole line | `claude_global_delivery.go:331` | same |
| fragment marker lines `<!-- lsh-orchestrator-fragment:writer.handoff:start -->` / `:end -->`: whole lines, outside code fences, non-empty body, each ID exactly once | `orchestrator_module_fragments.go:28-30`, `:50`; spec list `orchestrator_modules.go:47` | "invalid orchestrator module fragments" |
| `### Skill Registry Protocol` immediately followed by a blank line and the placeholder (the fragment starts the expanded body) | `claude_global_delivery.go:133-139` (`foldedFragments`), `:295` | "split anchor drifted" |
| the phrase ``the applicable test-first policy and runner from `## Implementation Routing` `` | exact string replaced with a pointer to rule `lsh-odd.md`, `claude_global_delivery.go:97-104`; test `claude_global_delivery_test.go:168` forbids the old form in the split delivery | stale pointer shipped |

### Tests on the raw template (`internal/assets`)

- Required substrings: see the mechanically extracted list below (sources `assets_test.go:107-123`, `:177-196`, `:252-312`, `:315-327`, `:697-745`, `:759-770`; `blocking_prompt_contract_test.go:17-151`; `formatter_ordering_test.go:9-33`; `orchestrator_evidence_budget_test.go:40`; `language_contract_test.go:101`).
- The blocking-prompt phrases must all sit inside the `### Lossless Blocking Prompts` section (from the heading to the next line starting with `##`), and the native-checking phrases inside `#### Native Checking Contract`.
- The line that introduces the ordinal aliases must not contain `for example` (`blocking_prompt_contract_test.go:104-116`): the alias list is closed.
- `{{LSH_ODD_SECTION:Language Domain Contract}}` must occur exactly once (`language_contract_test.go:101`).
- `### Delegation Rules` must come before `#### Delegated Verification Gate`, and the text between them must contain ``one `lsh-work` writer per unit`` and `Delegation Triggers` (case-insensitive) (`assets_test.go:287-299`).
- Forbidden substrings in the raw template:
  - case-insensitive (`assets_test.go:138-170`): `work-capabilities`, `work-start`, `work-advance`, `work-route`, `work-status`, `work-transition`, `work-reconcile`, `work-verification-decide`, `WorkRun`, `authorizedTransition`, `Capability stop rule`, `connectorSessionRef`, `LSH_PRODUCTIVE_RUNTIME`, `{{LSH_RUNTIME_AGENT_ID}}`, `--contract lsh.work-`. Note the runtime-id placeholder is banned here although the shared sections use it.
  - restating routing-owned numbers (`orchestrator_evidence_budget_test.go:19-36`): `at most 3 calls`, `approximately 10k tokens`, `more than approximately 3 sequential lookups`, `approximately 2k tokens`, `do not reread the whole mapped evidence` (both capitalizations listed there), `counts, --stat, tail or summaries` (and the Oxford-comma variant), `approximately 150k`, `Context backstop`, `delegate the next multi-step unit` (and the "bounded" variant), `1–3 files`, `4+ files`, `4-file rule`, `up to 3 files inline`, `20 tool calls`, `5 exploratory reads`, `2 non-mechanical edits`.
  - restated triggers (`assets_test.go:191-200`): `#### Delegation Triggers`, `**Evidence budget rule**`, `**Mapping rule**`, `**Write rule**`, `**Context rule**`, `**Verification rule**`, `Mandatory Delegation Trigger`, `each clearly heavier than starting a subagent`.
  - single-writer or size-based routing (`assets_test.go:277-285`): `one writer per task`, `Use a single writer thread`, `Preserve one writer thread`, `Keep one writer and`, `Keep one writer.`, `Keep one writer;`.
  - bypass wording (`assets_test.go:336-357`), retired review ceremony (`:267-272`, `:733-740`), provider defect handoff (`blocking_prompt_contract_test.go:153-165`), retired probe sentences (`assets_test.go:858-863`), `**Needs your decision**` inside the checking section (`:730`), `FAILS the gate.` without the carve-out sentence (`planned_path_gate_test.go:16`), `2.1.292` (`assets_test.go:126`).
- Plus the repository-wide guards listed in `lsh-explore.md` section 3.

### Tests on the rendered or delivered text (`internal/components/agentguidance`, `internal/cli`)

About forty test files assert substrings of the rendered orchestrator or of the split rules and skills; the list below names each literal and its location. Structural tests that matter for a rewrite:

- `claude_global_delivery_test.go:133` and `:187`: every non-blank rendered line must survive, unmodified and in order, in some rule or skill. This holds automatically for any wording as long as the anchors above are intact.
- `orchestrator_modules_test.go:35`: core plus fragments must reconstruct the public render byte for byte.
- `orchestrator_module_budget_test.go:28`: the always-loaded rules must be smaller than the monolith, each skill at most 20,000 body bytes (`claude_global_delivery.go:55`), and rules plus skills may exceed the monolith by at most 6,144 bytes.
- `claude_global_delivery_test.go:246-296`: the always-loaded rule must not contain text that belongs in skills (for example `Never summarize, abbreviate, reorder`, `Verifier preparation failure.`).
- No stored hash covers the rendered orchestrator. `testdata/routing-sha256.json` hashes the routing block only (Go text).

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (144 from its home packages, 1 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"{{LSH_ODD_SECTION:Organic Driven Development Is The Default Workflow}}"  <- internal/assets/assets_test.go:110 (TestClaudeODDOnlyOrchestrator)
"{{LSH_ODD_SECTION:Language Domain Contract}}"  <- internal/assets/assets_test.go:111 (TestClaudeODDOnlyOrchestrator), internal/assets/language_contract_test.go:100 (oddLanguageContractContent)
"{{LSH_ODD_SECTION:Delegated Verification Gate}}"  <- internal/assets/assets_test.go:112 (TestClaudeODDOnlyOrchestrator)
"Lossless Blocking Prompts"  <- internal/assets/assets_test.go:113 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_parity_test.go:30, internal/components/agentguidance/orchestrator_test.go:118 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:66
"Native Checking Contract"  <- internal/assets/assets_test.go:114 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_test.go:121 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:65
"Review Execution Contract"  <- internal/assets/assets_test.go:114 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_test.go:148 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:24
"are owned by `## Implementation Routing`"  <- internal/assets/assets_test.go:114 (TestClaudeODDOnlyOrchestrator), internal/assets/assets_test.go:260 (TestOrchestratorsProjectOrganicRouting), internal/components/agentguidance/orchestrator_modules_test.go:186 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Agent `subagent_type`"  <- internal/assets/assets_test.go:115 (TestClaudeODDOnlyOrchestrator)
"installed named agents"  <- internal/assets/assets_test.go:115 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/inject_test.go:26 (TestClaudeODDRoutingNamesInstalledAgents)
"Claude ODD worker assignments"  <- internal/assets/assets_test.go:115 (TestClaudeODDOnlyOrchestrator)
"without `model` or `effort` parameters"  <- internal/assets/assets_test.go:116 (TestClaudeODDOnlyOrchestrator)
"frontmatter pins them"  <- internal/assets/assets_test.go:116 (TestClaudeODDOnlyOrchestrator)
"The delegation triggers (evidence budget, mapping, write, verification), Task Size, the output budget and the context backstop are owned by `## Implementation Routing`."  <- internal/assets/assets_test.go:181 (TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds), internal/components/agentguidance/claude_global_delivery_test.go:532 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
"never pass them to child agents as permission to orchestrate"  <- internal/assets/assets_test.go:182 (TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds)
"bounded writer"  <- internal/assets/assets_test.go:261 (TestOrchestratorsProjectOrganicRouting)
"### Delegation Rules"  <- internal/assets/assets_test.go:287 (TestOrchestratorsProjectOrganicRouting)
"#### Delegated Verification Gate"  <- internal/assets/assets_test.go:289 (TestOrchestratorsProjectOrganicRouting), internal/components/agentguidance/claude_global_delivery_test.go:255 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText), internal/components/agentguidance/claude_global_delivery_test.go:502 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), +1 more
"one `lsh-work` writer per unit"  <- internal/assets/assets_test.go:296 (TestOrchestratorsProjectOrganicRouting)
"Delegation Triggers"  <- internal/assets/assets_test.go:296 (TestOrchestratorsProjectOrganicRouting), internal/components/agentguidance/routing_test.go:164 (TestRenderRoutingSucceedsForEverySupportedAgent)
"Commit, push, PR, direct-main, emergency, and release gates are informational and unmanaged; ordinary repository policy decides delivery and they never reopen review for unchanged content."  <- internal/assets/assets_test.go:316 (TestAllShippedOrchestratorsKeepDeliveryUnmanaged)
"#### Native Checking Contract"  <- internal/assets/assets_test.go:700 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses), internal/components/agentguidance/claude_global_delivery_test.go:612 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/harness_continuity_test.go:290 (nativeCheckingContractSection), +2 more
"Native RAR owns verification applicability"  <- internal/assets/assets_test.go:705 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"bounded zero/one/four-lens plan"  <- internal/assets/assets_test.go:706 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"never select lenses or author PASS"  <- internal/assets/assets_test.go:707 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"passive ordinary document or image"  <- internal/assets/assets_test.go:708 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"structural readback"  <- internal/assets/assets_test.go:709 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"trivial passive documentation-only edit"  <- internal/assets/assets_test.go:710 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"structural readback is the complete proportional check"  <- internal/assets/assets_test.go:711 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"do not open a separate semantic-verification or heavy review ceremony"  <- internal/assets/assets_test.go:712 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"applicable verifier is unavailable"  <- internal/assets/assets_test.go:713 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"preserve the typed unavailable result"  <- internal/assets/assets_test.go:714 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"never invent PASS, retry indefinitely, or escalate into extra ceremony"  <- internal/assets/assets_test.go:715 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"A failed check is diagnosed, fixed and rerun within its limits. An applicable quick check runs once."  <- internal/assets/assets_test.go:716 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"Long or very-long work gets one cost/side-effect forecast"  <- internal/assets/assets_test.go:717 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"Continuity and missing proof follow the ODD Close (step 7)."  <- internal/assets/assets_test.go:721 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses), internal/components/agentguidance/harness_continuity_test.go:234, internal/components/agentguidance/orchestrator_parity_test.go:168 (TestInstalledNativeCheckingPointsAtDeliveredClose)
"Functional proof and adversarial review both project as **Checking**"  <- internal/assets/assets_test.go:722 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"at most one scoped correction"  <- internal/assets/assets_test.go:723 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"never reopen review for unchanged content"  <- internal/assets/assets_test.go:724 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"Bind this to"  <- internal/assets/assets_test.go:763 (TestODDOrchestratorAssetsScopedToParent)
"Do not apply it to"  <- internal/assets/assets_test.go:763 (TestODDOrchestratorAssetsScopedToParent)
"the applicable test-first policy and runner from `## Implementation Routing`"  <- internal/assets/assets_test.go:784 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline), internal/components/agentguidance/claude_global_delivery_test.go:108, internal/components/agentguidance/orchestrator_parity_test.go:295 (TestInstalledOrchestratorDelegatesForReason)
"Delegated Verification Gate"  <- internal/assets/assets_test.go:832 (TestVerifierChecksByChangeKind), internal/assets/assets_test.go:852 (TestVerifierChecksByChangeKind), internal/components/agentguidance/orchestrator_modules_test.go:223 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/orchestrator_modules_test.go:223 (TestOrchestratorModuleCoreKeepsCriticalPolicy), +2 more
"## Skills to load before work"  <- internal/assets/assets_test.go:906 (TestSkillResolverListsEverySkillResolutionValue)
"`AskUserQuestion`"  <- internal/assets/blocking_prompt_contract_test.go:14, internal/assets/blocking_prompt_contract_test.go:127 (TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback), internal/components/agentguidance/orchestrator_t12_probe_test.go:76 (TestT12OrchestratorRenderContracts)
"complete user-facing choice envelope"  <- internal/assets/blocking_prompt_contract_test.go:33 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"why input is required"  <- internal/assets/blocking_prompt_contract_test.go:34 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"every group and question in original order"  <- internal/assets/blocking_prompt_contract_test.go:35 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"including every group header"  <- internal/assets/blocking_prompt_contract_test.go:36 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"every option label and description"  <- internal/assets/blocking_prompt_contract_test.go:37 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"exact allowed-answer domain"  <- internal/assets/blocking_prompt_contract_test.go:38 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"Never summarize, abbreviate, reorder, relabel, merge, or omit choices"  <- internal/assets/blocking_prompt_contract_test.go:39 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule), internal/components/agentguidance/orchestrator_t12_probe_test.go:75 (TestT12OrchestratorRenderContracts)
"Never silently split an atomic business choice"  <- internal/assets/blocking_prompt_contract_test.go:40 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"COMPLETE choice envelope as a plain chat or terminal response"  <- internal/assets/blocking_prompt_contract_test.go:41 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"unavailable, denied, the runtime is noninteractive"  <- internal/assets/blocking_prompt_contract_test.go:42 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"question-count, option-count, or text-length limits"  <- internal/assets/blocking_prompt_contract_test.go:43 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule), internal/assets/blocking_prompt_contract_test.go:140 (TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback)
"Do not choose, default, infer, launch dependent work, or continue"  <- internal/assets/blocking_prompt_contract_test.go:45 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"Accept an answer only when each response belongs to the exact allowed-answer domain"  <- internal/assets/blocking_prompt_contract_test.go:46 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"free text or multi-select only when the original prompt allowed it"  <- internal/assets/blocking_prompt_contract_test.go:47 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"request for information, not a candidate answer"  <- internal/assets/blocking_prompt_contract_test.go:48 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"answer it directly from the envelope already held"  <- internal/assets/blocking_prompt_contract_test.go:49 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"re-present the complete choice envelope and keep waiting"  <- internal/assets/blocking_prompt_contract_test.go:50 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"invalid or ambiguous"  <- internal/assets/blocking_prompt_contract_test.go:51 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"same blocked actor exactly once"  <- internal/assets/blocking_prompt_contract_test.go:52 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"Use it only when it is available in the current interactive runtime"  <- internal/assets/blocking_prompt_contract_test.go:69 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"exactly representable in one grouped interaction"  <- internal/assets/blocking_prompt_contract_test.go:70 (TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule)
"closed domain of a single-select envelope"  <- internal/assets/blocking_prompt_contract_test.go:90 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"EXACTLY ONE presented option"  <- internal/assets/blocking_prompt_contract_test.go:91 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"reject zero matches and reject multiple matches"  <- internal/assets/blocking_prompt_contract_test.go:92 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"canonical internal token once"  <- internal/assets/blocking_prompt_contract_test.go:93 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"Accepted ordinal aliases, for each presented option index N"  <- internal/assets/blocking_prompt_contract_test.go:94 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"the bare numeral `N`"  <- internal/assets/blocking_prompt_contract_test.go:95 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"`opción N`"  <- internal/assets/blocking_prompt_contract_test.go:97 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"`first` is additionally accepted for index 1"  <- internal/assets/blocking_prompt_contract_test.go:98 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
~ "Ordinal aliases"  <- internal/assets/blocking_prompt_contract_test.go:105 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract), internal/assets/blocking_prompt_contract_test.go:106 (TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract)
"The classified native question UI is "  <- internal/assets/blocking_prompt_contract_test.go:133 (TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback)
"the runtime is noninteractive"  <- internal/assets/blocking_prompt_contract_test.go:139 (TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback)
"### Lossless Blocking Prompts"  <- internal/assets/blocking_prompt_contract_test.go:172 (blockingPromptContractSection), internal/components/agentguidance/orchestrator_modules_test.go:172 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Normalization ordering rule"  <- internal/assets/formatter_ordering_test.go:14 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"before review START and its identity freeze"  <- internal/assets/formatter_ordering_test.go:15 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"run every source-mutating normalizer"  <- internal/assets/formatter_ordering_test.go:16 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"re-snapshot the candidate"  <- internal/assets/formatter_ordering_test.go:17 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"exact bytes, paths, and modes"  <- internal/assets/formatter_ordering_test.go:18 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"only check-only formatting, typechecking, tests, and native gates"  <- internal/assets/formatter_ordering_test.go:19 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"already convergent and therefore a no-op"  <- internal/assets/formatter_ordering_test.go:20 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"any byte, path, or mode change invalidates the receipt"  <- internal/assets/formatter_ordering_test.go:21 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"normalization followed by a new review"  <- internal/assets/formatter_ordering_test.go:22 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"never formatter-only tolerance"  <- internal/assets/formatter_ordering_test.go:23 (TestSDDOrchestratorsRequireSafeFormatterOrdering)
"terminal receipt"  <- internal/assets/judgment_day_standalone_test.go:27 (TestJudgmentDaySkillStartsWithoutReviewTransaction)
"## Allowed edit surfaces"  <- internal/assets/judgment_day_standalone_test.go:51 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:82 (TestJudgmentDayProtocolPoints), internal/components/agentguidance/full_delegation_test.go:54 (TestFullDelegationReplacesTheInlineRules)
~ "Context backstop"  <- internal/assets/orchestrator_evidence_budget_test.go:22 (TestOrchestratorsCarryEvidenceBudgetOnlyAsAPointer), internal/components/agentguidance/claude_global_delivery_test.go:501 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD), internal/components/agentguidance/orchestrator_parity_test.go:194 (TestInstalledEvidenceBudgetGuidance)
"the output budget and the context backstop are owned by `## Implementation Routing`"  <- internal/assets/orchestrator_evidence_budget_test.go:40 (TestOrchestratorsCarryEvidenceBudgetOnlyAsAPointer)
"{{LSH_ODD_SECTION:"  <- internal/assets/shared_orchestrator_sections_testhelper_test.go:12 (resolveSharedOrchestratorSections)
"### Skill Registry Protocol"  <- internal/components/agentguidance/claude_global_delivery_test.go:122, internal/components/agentguidance/orchestrator_modules_test.go:178 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"test-first policy and runner from `## Implementation Routing`"  <- internal/components/agentguidance/claude_global_delivery_test.go:168 (TestClaudeGlobalDeliveryKeepsEveryRenderedLine)
"### Language Domain Contract"  <- internal/components/agentguidance/claude_global_delivery_test.go:255 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText)
"Never summarize, abbreviate, reorder"  <- internal/components/agentguidance/claude_global_delivery_test.go:260 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText)
"the heading, then one repository-relative path or narrow glob per line, for example a line `internal/cli/**` and a line `README.md`, with no annotations, no comma lists and no absolute paths; notes go under a following heading such as `## Notes`."  <- internal/components/agentguidance/claude_global_delivery_test.go:304 (TestClaudeGlobalDeliveryOrchestratorRuleCarriesEditSurfacesExample)
"output budget"  <- internal/components/agentguidance/claude_global_delivery_test.go:498 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
"context backstop"  <- internal/components/agentguidance/claude_global_delivery_test.go:501 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
~ "delegated verification gate"  <- internal/components/agentguidance/claude_global_delivery_test.go:502 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
"Tests, builds, installs, and native review actors may use fresh workers without changing the selected implementation route."  <- internal/components/agentguidance/claude_global_delivery_test.go:536 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
~ "# skills\n"  <- internal/components/agentguidance/claude_global_legacy_test.go:28 (TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger)
"Hand off by reference, not by paraphrase."  <- internal/components/agentguidance/full_delegation_test.go:78 (TestFullDelegationHandoffIsOnDemand), internal/components/agentguidance/full_delegation_test.go:85 (TestFullDelegationHandoffIsOnDemand), internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"A failed check is diagnosed, fixed and rerun within its limits. An applicable quick check runs once"  <- internal/components/agentguidance/harness_continuity_test.go:25
"an applicable verifier is unavailable"  <- internal/components/agentguidance/harness_continuity_test.go:278 (TestInstalledNativeCheckingContinuesAuthorizedWork)
"retry indefinitely, or escalate into extra ceremony"  <- internal/components/agentguidance/harness_continuity_test.go:278 (TestInstalledNativeCheckingContinuesAuthorizedWork)
"`subagent_type` `lsh-explore`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"`lsh-work`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"`lsh-verify`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"`lsh-fix`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"<!-- lsh-orchestrator-fragment:"  <- internal/components/agentguidance/orchestrator_module_fragments_test.go:11 (testFragmentMarker)
"Skill Registry Protocol"  <- internal/components/agentguidance/orchestrator_modules_test.go:122 (TestOrchestratorModulesCarryCanonicalBodies)
"#### Review Execution Contract\n\n"  <- internal/components/agentguidance/orchestrator_modules_test.go:175 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Launch checklist:"  <- internal/components/agentguidance/orchestrator_modules_test.go:190 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Orchestrator Routing and Delivery"  <- internal/components/agentguidance/orchestrator_modules_test.go:210 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"Language Domain Contract"  <- internal/components/agentguidance/orchestrator_parity_test.go:31, internal/components/agentguidance/orchestrator_test.go:122 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:69
"Delegation Rules"  <- internal/components/agentguidance/orchestrator_parity_test.go:32, internal/components/agentguidance/orchestrator_test.go:119 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:67
"Allowed edit surfaces"  <- internal/components/agentguidance/orchestrator_parity_test.go:42
"## Implementation Routing"  <- internal/components/agentguidance/orchestrator_parity_test.go:159 (TestInstalledNativeCheckingPointsAtDeliveredClose)
"One immutable candidate permits at most one scoped correction; there is no loop-until-clean behavior."  <- internal/components/agentguidance/orchestrator_parity_test.go:309 (TestInstalledOrchestratorDelegatesForReason)
"every group and question in original order, including every group header"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:74 (TestT12OrchestratorRenderContracts)
"EXACTLY ONE presented option: reject zero matches and reject multiple matches"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:77 (TestT12OrchestratorRenderContracts)
"the bare numeral `N`, `la N` and `opción N`; `first` is additionally accepted for index 1"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:78 (TestT12OrchestratorRenderContracts)
"Return a valid answer to the same blocked actor exactly once."  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:79 (TestT12OrchestratorRenderContracts)
"before review START and its identity freeze, run every source-mutating normalizer"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:83 (TestT12OrchestratorRenderContracts)
"After START, only check-only formatting, typechecking, tests, and native gates may run."  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:83 (TestT12OrchestratorRenderContracts)
"tell the writer to read until `## Log`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"`## Skills to load before work`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"Forward the differential check of the test-first policy (PRESERVE)"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"Writers never commit, push, or run repository-wide formatters, generators or installs."  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"Implementation Routing"  <- internal/components/agentguidance/orchestrator_test.go:115 (TestInjectRoutingInstallsOrchestratorForEveryRuntime)
"Organic Driven Development Is The Default Workflow"  <- internal/components/agentguidance/orchestrator_test.go:117 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:63
"Cost and Context Balance"  <- internal/components/agentguidance/orchestrator_test.go:123 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:70
"native review"  <- internal/components/agentguidance/rdd_gating_test.go:36
"applicable test-first policy"  <- internal/components/agentguidance/routing_small_work_probe_test.go:21 (TestRoutingSmallWorkKeepsTestFirstApplicability)
"passive documentation"  <- internal/components/agentguidance/routing_test.go:23 (TestRoutingIncludesApplicableTestFirstPolicy)
~ "Evidence budget"  <- internal/components/agentguidance/routing_test.go:163 (TestRenderRoutingSucceedsForEverySupportedAgent)
"`## Log`"  <- internal/components/agentguidance/routing_test.go:263 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:883 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"Hand off by reference, not by paraphrase"  <- internal/components/agentguidance/routing_test.go:269 (TestRenderRoutingTaskContinuity)
"read until `## Log`"  <- internal/components/agentguidance/routing_test.go:270 (TestRenderRoutingTaskContinuity)
"Without a feature document, include the user's request verbatim"  <- internal/components/agentguidance/routing_test.go:271 (TestRenderRoutingTaskContinuity)
"### Organic Driven Development"  <- internal/components/agentguidance/routing_test.go:389 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:783 (TestRenderRoutingOpensWithTheODDProtocol)
"Independent units with disjoint edit surfaces launch together in one turn"  <- internal/components/agentguidance/routing_test.go:981 (TestRenderRoutingDelegatesForReason)
~ "native agent"  <- internal/components/uninstall/claude_module_uninstall_test.go:43 (claudeModuleUninstallFixture), internal/components/uninstall/claude_module_uninstall_test.go:158 (TestClaudeUninstallRetiresModulePilotOnlyOnFullRemoval), internal/components/uninstall/service_test.go:136 (TestCompleteUninstallPreservesNativeReviewAndJudgmentDayAgents)
```

CLI, app and e2e packages:

```text
"ordinary repository policy decides delivery"  <- internal/app/help_test.go:67 (TestHelpDescribesCurrentReviewAuthorityAndCompatibilitySyntax)
```

## 4. Relations

- `skills/_shared/lsh-orchestrator-sections.md`: supplies six section bodies; this template supplies the headings above them.
- `skills/_shared/review-ledger-contract.md`: injected under `#### Review Execution Contract`.
- Routing block `## Implementation Routing` (Go, `internal/components/agentguidance/routing.go`): owns the ODD protocol, Task Size, the delegation triggers and all numeric budgets. This template may only point at it.
- Agents `lsh-explore`, `lsh-work`, `lsh-verify`, `lsh-fix`: named here; `lsh-work` depends on the handoff sections named in behavior 14.
- Guard hook: denies the coordinator's own repository edits (`internal/guard/fulldelegation.go`) and rejects writer launches whose surfaces section is malformed (`internal/guard/admission.go`), so behaviors 9 and 13 are also enforced mechanically.
- Persona/output style: the blocking-prompt aliases `la N` and `opción N` exist because the user converses in Spanish.

## 5. Size today

98 lines, 1,455 words, 9,858 bytes as a template. The rendered monolith is roughly 47 KB (estimate from source sizes); the installed always-loaded rule `lsh-orchestrator.md` is 11,346 bytes on this machine.

## 6. Observations

- The H1 "Agent Teams Lite" and H2 "Agent Teams Orchestrator" are inherited upstream names; nothing else in the product uses them. They are pinned only weakly (see list), so a rename is possible with test edits.
- The edit-surfaces format is described three times across the rendered text: behavior 13 here, the handoff checklist, and the `writer.edit-surfaces` fragment in the shared sections; the guard's rejection message describes it a fourth time.
- "Model and effort come from frontmatter" is stated in behavior 11 and again in the handoff checklist.
- "Parent owns git / writers never commit" is in the checklist, in the agent prompt and enforced by the guard.
- The Native Checking Contract uses engine jargon ("RAR", "typed unavailable result", "project as Checking") with no definition; a fresh model can only pattern-match. The rewriter should define terms in place or describe the behavior plainly, while keeping the pinned phrases or updating the tests.
- The blocking-prompt section uses capitalized emphasis (`STOP`, `COMPLETE`, `EXACTLY ONE`) that tests pin; other assets ban such emphasis by test. Inconsistent house style.
- The trailing-pointer paragraph in Delegation Rules (behavior 15) lists four trigger names that duplicate the routing block's own headings.
- Eval ideas: (a) subagent returns a 6-option menu: the relay shows all options with descriptions in order and stops; (b) user replies "la 2": mapped to option 2; reply "the second or third": re-presented; (c) user asks "what does option 3 do?": answered, envelope shown again, no selection; (d) orchestrator asked for a one-line fix: launches `lsh-work` with a well-formed surfaces section and no `model` argument, performs no Edit itself; (e) two independent units: both writers launched in the same turn.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/help_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/uninstall/service_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |

It also names 38 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestAllShippedOrchestratorsKeepDeliveryUnmanaged`, `TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD`, `TestClaudeGlobalDeliveryKeepsEveryRenderedLine`, `TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills`, `TestClaudeGlobalDeliveryOrchestratorRuleCarriesEditSurfacesExample`, `TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText`, `TestClaudeODDOnlyOrchestrator`, `TestClaudeODDRoutingNamesInstalledAgents`, `TestCompleteUninstallPreservesNativeReviewAndJudgmentDayAgents`, `TestCoordinatorOrchestratorsCarryClosedSingleSelectDomainContract`, `TestCoordinatorOrchestratorsCarryLosslessBlockingPromptRule`, `TestFullDelegationHandoffIsOnDemand`, `TestFullDelegationReplacesTheInlineRules`, `TestHelpDescribesCurrentReviewAuthorityAndCompatibilitySyntax`, `TestInjectRoutingInstallsOrchestratorForEveryRuntime`, `TestInstalledEvidenceBudgetGuidance`, `TestInstalledNativeCheckingContinuesAuthorizedWork`, `TestInstalledNativeCheckingPointsAtDeliveredClose`, `TestInstalledOrchestratorDelegatesForReason`, `TestNativeBlockingPromptRulesRetainInteractiveUIWithFailClosedFallback`, `TestODDOrchestratorAssetsScopedToParent`, `TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses`, `TestOrchestratorModuleCoreKeepsAuthorityAndSafety`, `TestOrchestratorModuleCoreKeepsCriticalPolicy`, `TestOrchestratorModulesCarryCanonicalBodies`, `TestOrchestratorsCarryEvidenceBudgetOnlyAsAPointer`, `TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds`, `TestOrchestratorsProjectOrganicRouting`, `TestRenderRoutingDelegatesForReason`, `TestRenderRoutingOpensWithTheODDProtocol`, `TestRenderRoutingSucceedsForEverySupportedAgent`, `TestRenderRoutingTaskContinuity`, `TestRoutingIncludesApplicableTestFirstPolicy`, `TestRoutingSmallWorkKeepsTestFirstApplicability`, `TestSDDOrchestratorsRequireSafeFormatterOrdering`, `TestT12OrchestratorRenderContracts`, `TestUsageGuideDescribesTheSpecByReferenceFeatureDocument`, `TestVerifierChecksByChangeKind`.
