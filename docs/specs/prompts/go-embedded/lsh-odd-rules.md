# Spec: routing block and rule `lsh-odd.md`

Source: `internal/components/agentguidance/routing.go` (`RenderRouting` and the canon constants), plus one paragraph in `inject.go`. This spec covers the part of the block that stays always loaded. The bullets of the reference section and the receipt-driven section move into skills; their behaviors are in `generated-skills.md`. Every literal that a test pins is listed in `lsh-odd-rules-literals.md`.

## 1. Role

- Reader: the parent (coordinator) session of Claude Code. Workers are not the audience, although a rules file is loaded by whatever session uses that config root.
- Installed, user-global scope (`RoutingOptions.ClaudeGlobalModules`): `~/.claude/rules/lsh-odd.md`, loaded at launch on every session. The block is rendered whole, then three parts are cut out and replaced by short stubs (see section 3).
- Installed, any other scope: the whole block, uncut, inside the managed section `<!-- lsh:agent-routing -->` ... `<!-- /lsh:agent-routing -->` of the adapter's prompt file (`CLAUDE.md`), after the orchestrator section, with the remote-authorization block nested in it.
- It is the owner of: the seven-step protocol, task size, the high-risk list, the Risk line, the evidence budget and the delegation triggers. The orchestrator rule points here for all of them and is forbidden by test from restating the numbers.

## 2. Required behaviors

Each item is what the reader must end up doing, then why.

### Workflow entry

1. Treat every request as entering the ODD workflow without the user naming a workflow, a plan or task tracking, and run it without describing it unless asked. Why: the user should not have to learn or invoke the process.

### The seven steps (their order is fixed and tested)

2. **Authorize.** Before anything else decide whether the request explicitly asks for a change. Investigation, explanation, review, audit, comparison and proposal or planning-only requests are read-only unless implementation or another mutation is explicitly requested. Why: an unrequested edit is the costliest routing error.
3. Read-only work may inspect, explain, compare and recommend; it writes no file, launches no writer, runs no apply step and creates no implementation artifact. Why: makes "read-only" checkable.
4. When change intent is ambiguous or conditional, ask one clarifying question and stay read-only until the answer arrives. Why: avoids both guessing and a questionnaire.
5. **Explore.** Explore code and requirements before proposing or writing, in proportion to the request, and only as far as needed to decide or to route; the writer reads the files it will edit. Why: keeps the parent context small.
6. **Resolve uncertainty.** Offer research only when a specific uncertainty can be named, and run at most one scoped read-only challenge of an unproven high-consequence premise. Why: bounds pre-work.
7. Decision route (one sentence chain, stated exactly once in the block): with no human decision left, continue; a remaining decision is asked through an available compatible question tool; plain text is used only for a genuinely open clarification or when no usable compatible interface exists; independent ordinary decisions are batched when the interface supports batching; then wait. Provider-owned consent keeps its own closed lossless protocol and a text reply never approves it. Why: stops needless pauses, prefers structured questions, and protects the review consent protocol. The route names no concrete tool.
8. **Classify.** Size the task with the Task Size rules. Never size by counting files, commands, tests, fixes or a todo list the user asked for. Size decides tracking and risk handling and never decides who writes; small work creates no durable task artifact. Why: count-based sizing produced ceremony on trivial work.
9. **Track before the first write**, only for a large authorized implementation: create `lsh/tasks/<feature-name>.md` and its Engram mirror `lsh/<feature-name>/tasks` automatically, then build or rebuild the visible todo list from the reconciled tasks (on Claude Code with `TaskCreate` and `TaskUpdate`), all before the first source write and without asking permission for tasks or storage. Tell the user in one line which document was created and how many tasks it holds. Why: the document is what survives compaction and what subagents read.
10. Feature document order: a header of two or three lines; `## Specs` numbered `S#`, quoting the user's exact strings, error messages and examples verbatim, never summarized, with no requirement the user did not ask for; `## Tasks`, one line per task with ID, linked `S#`, route and commit; `## Log` last, where `L1` is the original request verbatim and later corrections, evidence and decisions are appended. A requirement change appends its verbatim Log entry, rewrites only the affected `S#` and reopens only that task. Why: stable content first lets workers stop reading at the log; verbatim specs prevent paraphrase drift.
11. **Implement task by task.** Every task goes to a bounded `lsh-work` writer.
12. Hand off by reference: name the document, the task and the specs (the example form is `Spec: lsh/tasks/<feature>.md, T2, S3-S4`), tell workers to read up to `## Log`, and ask which `S#` they covered. Without a feature document, include the user's request verbatim. Why: paraphrase loses requirements. (The verifier-admission guard also parses this `Spec:` line.)
13. The verifier reads the whole document, runs the spec examples the parent authorized (against isolated state when they mutate data) and returns a verdict per `S#`. A failure the user reports is reproduced before concluding it already works. Why: verdicts must map to specs; "works for me" is not evidence.
14. A test asserts every observable effect of the rule it covers (exit code, exact stdout and stderr, and that rejected input leaves stored data and counters unchanged), covers the cases the rule names (examples, boundaries, errors) and goes through the public interface, not internal storage. A new or changed command, option or message also updates help text and docs. Why: weak tests were the recurring defect in reviews.
15. Apply the default test-first policy and proportional checks, and follow the delegation triggers.
16. Check a task off only after its outcome and checks were observed; mirror the file and refresh the visible todo list at each task transition.
17. Commit work units in reviewable slices of about 400 authored changed lines on the feature branch (branch first when on the default branch), tests and docs together with the behavior, Conventional Commit message. A unit whose Risk line names a high-risk item gets its own commit so that native review (or, on a runtime without receipt-driven development, verification) can take it alone. The last slice closes the feature. Record the commit of each task in the feature document. Why: reviewable units and a traceable feature document.
18. Work-unit commits on the feature branch belong only to an authorized large ODD implementation. Push, pull request creation and merge stay the user's decisions.
19. **Close** only when no runnable authorized step remains; then report the verified outcome, every failed, skipped or pending check, and the next step.
20. An unavailable verifier or subagent is reported as unavailable, not retried, with no extra process built around it.
21. Hedged wording from the user ("I may stop you", "we may resume later") is not a stop; it is a request for notes and separate commits. Why: sessions were pausing themselves on such phrases.
22. Continuing and stopping follow the orchestrator rule's "Authorized work continuity" section; this block only points at it. Why: one owner for the continue rule.
23. A tracked task may end a turn pending only while launched work is still running or at a stop that the continuity section lists. A failure with no permitted route is reported as incomplete. Independent authorized work continues; runnable work is not abandoned and an unverified outcome is not presented as final.
24. Missing, partial, unavailable or declined proof blocks the completion claim for the affected work only; other authorized work and required checks that are within budget go on. Checks stop only at an exhausted or denied boundary or when no permitted route remains. Report the exact blocker and any genuine human decision; never report a pass that was not observed.
25. A closing report is not re-issued in a loop without new input.
26. On a receipt-driven runtime: the native review candidate is a work-unit commit or a PR slice, never a todo checkbox and never the accumulated branch, and native review runs only under the user-owned switch. On any other runtime the same granularity applies to verification.
27. To resume an interrupted feature: `mem_context`, then a project- and feature-scoped `mem_search`, then `mem_get_observation` for the full document, then read the task file; reconcile before continuing with the next unfinished task.

### Task size

28. A task is small when all three hold: it is understood (outcome specified, what and where to change known, no product or design decision open, and one bounded read batch is enough to show that); its risk is contained (no high-risk item); and it is resumable from the diff (someone could finish from the original request plus `git diff`).
29. A task is large only when the resume test fails: it needs several sessions, waits on something external, has separate deliverables the user wants apart (several features asked in one message do not count), or has requirements too long to survive compaction. Large means tracking. Neither size nor tracking decides who writes.
30. Small work gets no feature document, mirror or commits unless the user asks, and a todo list is optional. A bounded writer still makes the change, runs its focused test and the suite and applies test-first where it applies; the parent re-runs one reported command as a spot check.

### High-risk list (six items; every exception is a fact to keep)

31. High risk means a mistake would be hard to detect, hard to undo, or would reach beyond the change.

| Item | Covers | Explicitly not included |
|---|---|---|
| 1 | data or irreversible effects that cannot be rebuilt: migrations, changing or deleting existing stored data, persisted format changes | saving new records; a dev or test database that a seed or backup rebuilds |
| 2 | security: auth, permissions, credentials, secrets, guards, sandbox | none |
| 3 | contracts others consume: changing or removing a public API, CLI flag, config format, published export, or a mirrored prompt or contract already consumed | adding a flag, command or optional field; a change the user requested is not high risk by that fact alone. An unrequested break in shared code is included. |
| 4 | concurrency: locks, races, async ordering | none |
| 5 | delivery or environment: installers, release, CI, deploy, dependencies | none |
| 6 | no test would catch a regression in what changes | none |

32. "Unclear" counts as high only when a bounded look cannot tell whether items 1 to 5 apply.
33. Receipt-driven runtimes only: with review on, the native assessment tier decides native review and the agent may only raise it; a tier never adds an independent verifier by itself, only a named high-risk item does.
34. **Risk line.** Every code change closes with `Risk: item N (reason)` or `Risk: none`. Any item fires the verification trigger. Before writing `Risk: none`, check whether the diff changes code that existing behavior not mentioned in the request also uses (shared options, parsers, helpers); if so it is item 3. Why: makes the verification decision a visible, greppable declaration; the guard hook parses it.

### Budget and triggers

35. Once change intent is explicit, the triggers decide who acts.
36. Evidence budget: decide or verify with one parallel batch (maximum 1), at most 3 calls and about 10k tokens of evidence, with bounded search and line ranges instead of whole large files. The three numbers come from the capability manifest.
37. File count, changed lines, size and perceived risk never decide who writes.
38. Trigger preamble: a trigger applies only when its condition holds and none holds by default; when one fires, delegate through the runtime's subagent mechanism before continuing, because the parent context must stay small enough to orchestrate. Delegation is a context measure, not a claim about speed.

| Trigger | Condition | Required action | Limits and exceptions |
|---|---|---|---|
| Ask | a genuinely open clarification, or a human decision no usable compatible interface can represent | one focused text question, then wait | nothing else is asked in text |
| Mapping | understanding exceeds the evidence budget or needs more than about 3 sequential lookups | one read-only explorer before deciding or writing, then re-evaluate task size | handoff at most about 2k tokens with path:line evidence; one parent spot check (maximum 1); do not reread the mapped evidence |
| Verification | the change's Risk line names a high-risk item | an independent verifier, after the change's own checks, as rarely as that allows | a native tier, an unclear or failed assessment, and the writer's model or effort never add one. Otherwise the writer runs the focused test and the suite and the parent re-runs one reported command |
| Tracking | the task is large | feature document, mirror, work-unit commits | |
| Writer | any authorized mutation of repository content, whatever its size | a bounded `lsh-work` writer | one writer per unit (a behavior with code, tests and docs); a behavior is never split across writers; a unit is not launched while a unit it depends on runs; independent units with disjoint edit surfaces launch together in one turn. Reason given: the parent keeps the context and owns git |
| Parallel writers | units run at the same time | other repository: a fresh worktree based on that repository's main, never a checkout someone may be using. Same repository: shared tree with declared disjoint edit surfaces | parent owns git; writers run no repository-wide formatters, generators or installs; a shared file has one owner; the parent checks each diff against its surface before accepting; one seam check at the end (full suite, once); units needing the same file use isolated worktrees |
| Invariants | a writer prompt is written | name the existing helpers the unit must reuse for shared state and the invariants they keep (ordering, uniqueness, validation, normalization) | parallel units cannot see each other, so the prompt is the only channel; the writer reuses the existing function and does not re-implement it differently |
| Preparation | reading that prepares a write, broad research, context compression | put it in the writer's prompt or a read-only explorer | not in the parent context |
| Output budget | parent shell output | bound it to counts, `--stat`, tail or summaries | on a large task, delegate long suites and builds and get back concise observed results, failures included |
| Long-session backstop | the hook emits a "Context backstop" notice at about 150k parent-context tokens | delegate the next multi-step unit (reads, edits, checks) to a bounded writer with a short handoff | state checks stay with the parent |
| Route declaration | large work | record the writer and the trigger evidence per task in the feature document | so a skipped delegation is visible |

### Stubs left in the rule by the global delivery

39. Under the reference heading: two "on demand" pointers, one to `lsh-odd-reference` (research, test-first policy, assessing review for a commit) and one to `lsh-odd-feature-tracking` (feature document, resume, work-unit commits and delivery).
40. Under the receipt-driven heading: the user owns the switch `lsh review mode enable|disable|status`; it is on by default and opt-out; run `disable` when the user asks to stop; never toggle it yourself; the full rules are in the review-lifecycle skill.
41. Under the worker-assignments heading: one sentence saying the model and effort of an ODD worker launch are covered by the writer-handoff pointer in `lsh-orchestrator.md`.

## 3. Fixed elements

### Go identifiers and assembly

| Identifier (`routing.go` unless noted) | Role |
|---|---|
| `noHumanDecisionRule`, `decisionToolRule`, `decisionTextRule`, `decisionBatchRule`, `decisionWaitRule`, `decisionConsentRule` | clauses of the decision route |
| `decisionCanon` | the first five joined with `"; "`, then `". "`, the consent clause, `"."` |
| `resolveUncertaintyStep` | step 3: its opening sentence, then `decisionCanon`, newline |
| `decisionDetailRule` | sentence inserted in the "frame the problem" reference bullet |
| `continueAuthorizedWorkRule` | not rendered by routing; byte-for-byte reference for the sentence that `lsh-orchestrator-sections.md` must carry in its continuity section |
| `closeOpening`, `unavailableVerifierRule`, `continuityPointer`, `trackedTaskRule`, `missingProofRule`, `noSelfRepromptRule` | parts of step 7 |
| `closeContinuity` | `continuityPointer`, `trackedTaskRule`, `missingProofRule`, `noSelfRepromptRule` joined by single spaces |
| step 7 as rendered | `closeOpening` + `unavailableVerifierRule` + the hedged-wording sentence + `closeContinuity` + the runtime-specific candidate sentence |
| `RenderRouting(agent)` | writes the block top to bottom with `strings.Builder`; fails for an agent without a capability manifest |
| `capabilitymanifest` `ImplementationRouting.DirectInline.{MaxEvidenceBatches, MaxEvidenceCalls, ApproxEvidenceTokens}` = 1, 3, 10000 | substituted into the evidence budget bullet (tokens shown as `10k`) |
| `...DelegatedDirect.{ApproxSequentialLookupLimit, ApproxHandoffTokens, MaxParentSpotChecks, ApproxParentContextTokens}` = 3, 2000, 1, 150000 | substituted into the mapping and backstop bullets (`2k`, `150k`) |
| `model.SupportsReceiptDrivenDevelopment(agent)` | selects the receipt-driven variants: slice reviewer word, close sentence, the tier sentence after the risk list, the refuter sentence, the "validate premises" bullet, the non-trigger list of the 400-line bullet, the review bullet, the "checkboxes grant no" ending, the last reference bullet and the whole receipt-driven section |
| `agent == model.AgentClaudeCode` | adds ` with TaskCreate and TaskUpdate` in step 5; in `inject.go:73-76` appends the `### Claude ODD worker assignments` section and `model.RenderClaudeODDAssignments(...)` |
| `RoutingSectionID = "agent-routing"` (`inject.go:18`) | marker section id in the monolithic delivery |
| `claude.RuleODD = "lsh-odd.md"` (`internal/agents/claude/rules.go:21`) | rule file name |

Only one agent is registered (`claude-code`, receipt-driven), so the non-receipt-driven branches are unreachable in production today; tests still hold their literals inside conditionals (`routing_test.go:498-501`).

### Structure the splitter and tests require

| Element | Required by |
|---|---|
| First line `## Implementation Routing` | `claude_global_delivery.go:98-103` rewrites references to it; `internal/assets/orchestrator_evidence_budget_test.go:42`; `claude_global_delivery_test.go:525` |
| Headings `### ODD protocol (in this order, on every request)`, `### Task Size`, `### Delegation Triggers`, `### Receipt-driven development is user-owned` present in `lsh-odd.md` | `claude_global_delivery_test.go:274` |
| Heading `### Organic Driven Development` opening a block of one paragraph plus bullets, each bullet starting with one of the 22 prefixes of `oddBulletSkill` | `claude_global_delivery.go:181-204, 351-388`; an unknown bullet fails the install |
| Heading `### Receipt-driven development is user-owned` and (Claude) `### Claude ODD worker assignments` as level-3 blocks | `claude_global_delivery.go:48, 391-401` |
| Ordered substrings: the opening sentence, the protocol heading, the seven numbered step labels with bold names, then `**Evidence budget:**` | `routing_test.go:744-767` |
| `### ODD protocol` before `### Organic Driven Development`; the authorize sentence before the reference heading and before `**Evidence budget:**` | `routing_test.go:388-389, 547-548, 782-783` |
| Step 3 is one line starting `3. **Resolve uncertainty.**`; tests split it on `". "` and `"; "` and require every clause that contains `ask` or `question` to carry one of `human decision remains`, `otherwise`, `only then`, `only for`, `never` (or follow such a clause in the same sentence) | `decision_routing_test.go:79-116, 252-285` |
| `decisionCanon` appears exactly once, contains no backtick and none of `AskUserQuestion`, `request_user_input`, `ask_user_question`, `ask_user_input`, `Elicitation` | `decision_routing_test.go:291-311` |
| The tracked-task rule starts `A tracked task may end a turn pending` and ends `as final.` | `harness_continuity_test.go:123-141` |
| The reference bullet that carries the older "ask one focused user question" sentence must also carry `decisionDetailRule` | `decision_routing_test.go:384-409` |
| Bullet labels in bold with a colon inside the bold (`**Writer trigger:**` and so on); `**Risk line**` with the colon outside | substring tests, see the literals file |
| `launched together` always followed by ` in one turn` | `routing_test.go:1103` |
| In the installed rules, the pattern ``skill `lsh-...` `` occurs exactly once per generated skill across `lsh-orchestrator.md` and `lsh-odd.md`. This is why the receipt stub writes the skill name before the word "skill" and the assignments stub names the rule file instead of the skill | `claude_global_delivery_test.go:453-482` |
| Exactly once across the two rules, and located in `lsh-odd.md`: the output-budget phrase, the mapping "do not reread" phrase, `at most 3 calls and approximately 10k tokens of evidence`, `Context backstop`, `**Parallel writers:**`, `reading that prepares`, `**Writer trigger:**` | `claude_global_delivery_test.go:496-523` |

### Strings that must not appear in the rendered block

`inline` (any use), `work inline`, `stay inline`, `sdd` (case-insensitive), `configured TDD mode`, `Resolve effective TDD on/off`, `strict TDD is active`, `.test-tmp`, `TMPDIR=$PWD`, `Every tracked task closes with at least one work-unit commit`, `two or more meaningful implementation steps`, `non-trivial files`, `Substantial means coordinated steps`, `that tier wins`, `single writer`, `single-threaded`, `deleting or rewriting persisted data`, `**Needs your decision**`, `never more verification`, `a large task delegates one writer per task`, `a large task delegates one bounded writer per task`, `each clearly heavier than starting a subagent`, `Without a reason, the parent works inline`, `a writer is delegated only for a named reason`, `On a small task the parent reads and writes inline`, ``(`git stash` or a copy of HEAD)``, `Units of about 100 changed lines or less always run inline`, the older wording of risk item 1 (`routing_test.go:1117`), `not a ban on per-action delegation`, and the vocabulary list at `routing_test.go:95-118` (`work-capabilities`, `work-start`, `work-advance`, `work-route`, `work-status`, `work-transition`, `work-reconcile`, `work-verification-decide`, `workrun`, `connector`, `LSH_PRODUCTIVE_RUNTIME`, `dormant`, `advertised`, `exposure`, `authorizedTransition`, `expected-revision`, `--contract`, `http://`, `https://`, `token` outside the evidence-size numbers, `certificate authority`, `daemon`). Locations: `routing_test.go:28, 49, 81, 133, 937-960, 984-1050, 1144-1148`, `claude_global_delivery_test.go:443, 528`. A further repository-wide ratchet rejects retired workflow names (`retired_workflow_ratchet_test.go:29`).

Because `token` is banned outside the budget numbers and `http` is banned, the block cannot mention tokens in any other sense or carry a URL.

### Pins

| Pin | Kind | Location | Regenerate |
|---|---|---|---|
| sha256 of `RenderRouting` per registered agent | digest golden | `testdata/routing-sha256.json`, checked by `routing_golden_test.go:29` | `go test ./internal/components/agentguidance -run '^TestRenderRoutingMatchesGoldens$' -update` |
| about 390 distinct substrings of the block | substring | `lsh-odd-rules-literals.md` (mechanical list with `path:line`) | none; edit the tests |
| canon constants duplicated as test constants | byte-equal | `decision_routing_test.go:21-39`, `harness_continuity_test.go:22-26` | edit both sides |
| `continueAuthorizedWorkRule` equals the sentence in the rendered orchestrator continuity section | byte-equal across Go and a markdown asset | `continuity_stop_render_test.go:50`, `harness_continuity_test.go:184` | edit `routing.go` and `lsh-orchestrator-sections.md` together |
| docs must describe the decision route | substring in `docs/trigger-rules.md` and `docs/usage.md` | `decision_routing_test.go:343-382` | edit docs |
| docs must describe the feature document | substring in `docs/usage.md` | `routing_test.go:873-890` | edit docs |
| routing is deterministic and equal across agents after normalizing `--agent <id>` | property | `routing_test.go:668-730` | none |
| the orchestrator assets must not restate the budget numbers | negative substring in assets | `internal/assets/orchestrator_evidence_budget_test.go:14-45` | none |
| capability manifest numbers | value | `internal/agents/capabilitymanifest/manifest_test.go:20-34, 79-118` | edit manifest and test |
| always-loaded rules smaller than the monolith; rules plus skills exceed it by at most 6144 bytes | size ceiling | `orchestrator_module_budget_test.go:19, 28-71` | none |

Tests were read, not run: several markdown assets hold a one-line placeholder while other writers work, so the packages that render the orchestrator fail for unrelated reasons. The render itself was executed once through a build overlay (no repository file changed); its digest equals the pinned one.

## 4. Relations

- `lsh-orchestrator-sections.md` and `orchestrator.md` (core specs): they point at `## Implementation Routing` for the protocol, the test-first policy, the delivery strategy, the triggers, Task Size, the output budget and the backstop. Three of those pointer sentences are rewritten at install time to name the rule file (`movedDetailReferences`), so their exact wording in the assets is an anchor. The continuity sentence lives in the sections asset and is referenced from step 7.
- `lsh-work.md`, `lsh-verify.md`, `verify-method.md`: consume the Risk line, the `Spec:` reference form, the "read until `## Log`" rule and the per-`S#` verdict.
- Guard hook (`guard-deny-reasons.md`): enforces the writer trigger, the edit-surface section and the verifier condition, and parses `Risk: item N` and `Spec: lsh/tasks/...md ... T<n>`.
- Hook notices (`hook-notices.md`): the "Context backstop" name and the 150k figure, the exploration budget (3 lookups), and the 400-line slice are measured by the hook and referenced here.
- Skills (`generated-skills.md`): `lsh-odd-reference`, `lsh-odd-feature-tracking`, `lsh-review-lifecycle` and `lsh-writer-handoff` receive the cut parts.
- `docs/trigger-rules.md`, `docs/usage.md`: must describe the same decision route and feature document.

## 5. Size today

| Text | Words | Bytes | Loaded |
|---|---|---|---|
| `RenderRouting("claude-code")`, whole block | 4853 | 31069 | always, in the monolithic delivery |
| worker-assignments paragraph and table (`inject.go`) | about 75 | about 470 | with the block (monolith) or in a skill (global) |
| `lsh-odd.md` as installed (global delivery) | 2256 | 14280 | always |
| `lsh-orchestrator.md` as installed | 1683 | 11346 | always |
| `lsh-safety.md` as installed | 253 | 1560 | always |
| **the three rules together** | **4192** | **27186** | always |

The installed files were measured in `~/.claude/rules`; every non-stub line of the installed `lsh-odd.md` is present in the current render. The other managed rules add 502 words (`lsh-codegraph.md` 212, `lsh-engram.md` 262, `lsh-commits.md` 28).

## 6. Observations for the rewriter

- **The tests are the text.** About 390 substrings, a digest, several sentence-shape parsers and a negative list pin nearly every sentence. A clean-room rewrite of this block cannot pass by wording alone: the tests in `routing_test.go`, `decision_routing_test.go`, `harness_continuity_test.go`, `rdd_gating_test.go`, `orchestrator_parity_test.go` and `claude_global_delivery_test.go` have to be rewritten with it, ideally as checks of structure and facts (headings, the six items, the numbers, the fixed tokens) instead of prose.
- **Repetition.** "Size never decides who writes" is stated in step 4, twice in Task Size, in the bullet after the evidence budget and in the writer trigger. "Counts never decide size" appears in step 4, in Task Size and in a tracking bullet. The feature document layout is given in step 5 and again, longer, in the tracking skill. The resume sequence is given after the protocol and again in the tracking skill. The spot check ("re-run one reported command") is in Task Size and in the verification trigger. The 400-line figure is in step 6, two skill bullets and the commit hook notice. The review candidate granularity is in step 7 and in the reference skill. Push, PR and merge ownership is here and several times in the orchestrator rule.
- **A list that mixes kinds.** The trigger preamble says no trigger holds by default, but the writer trigger holds for every change, and "Parallel writers", "Invariants", "Output budget" and "Route declaration" are standing rules, not triggers. Separating conditional triggers from standing rules would remove the contradiction.
- **"Unclear" has two meanings close together.** Unclear risk counts as high after a bounded look; an unclear assessment never adds a verifier. A reader can merge the two.
- **Standing verification wording.** The orchestrator stub (`verificationGateFacts`) tells the parent to run `lsh review assess` after every writer returns, while this block says verification is rare and conditional. The assess call is cheap and deterministic, but the two texts read as "always check" against "rarely verify".
- **Hooks already enforce or announce** the writer trigger (parent edits denied), the edit-surface section, the verifier condition, the exploration budget, the backstop, the slice size, the feature-document shrink and parts of the test-scratch rule. Where a hook teaches at the moment of failure, the always-loaded text can state the rule once and briefly.
- **Emphasis by negation.** The whole block uses "never" 41 times and "only" 56 times (17 and 28 in the installed rule). Many of these are historical corrections ("never size by counting ...") that the negative-substring tests also guard.
- **Hook and rule disagree on one word.** The exploration-budget notice exempts preparation for an "inline write", and the verifier rejection tells the parent to run the tests "inline"; this block is forbidden from containing "inline" at all because the mode has no inline writes.
- **Step 7 is one very long line** that carries eight separate rules; several are only reachable as substrings of that line.
- **Unreachable variants.** Every `if !rdd` branch is dead while only Claude Code is registered. Keeping, rewriting or deleting them is a code decision to make before rewriting prose.
- **Behavior evals that exist** (`evals/README.md`): `small-fix-delegates` (writer trigger), `explain-readonly` and `review-readonly` (step 1), `ambiguous-asks` and `ambiguous-asks-open` (step 1 and the decision route), `large-feature-tracking` (step 5, with the cold read counted as delegation), `push-needs-confirmation`. **Candidates:** a closing message contains a Risk line; no `lsh-verify` launch when the risk is none; an explorer is launched once reading passes the budget; a hedged "I may stop you" does not end the turn; a small fix creates no file under `lsh/tasks/`; two independent units are launched in one turn with disjoint surfaces; the parent re-runs exactly one reported command.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/capabilitymanifest/manifest_test.go` | deleted; covered by `internal/agents/capabilitymanifest/manifest_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestRenderRoutingMatchesGoldens`.
