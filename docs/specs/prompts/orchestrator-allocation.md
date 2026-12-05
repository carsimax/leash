# Orchestrator prompt rewrite: allocation sheet (unit U4)

This sheet is the one input shared by the writers of the eleven orchestrator prompt assets under `internal/assets/claude/orchestrator/` (units U5 to U8 of `orchestrator-rewrite-plan.md`). Each writer works alone and sees neither the old prose nor the other writers' drafts, so everything that has to agree across files is fixed here: which file states which behavior, the section order, the names of things, the literals that code or tests match, and what each file leaves to another.

How to use it: read sections 0 and 3 in full, then the brief of your file in section 2 and its rows in section 1. Section 1 says what to state, in fresh words that are a summary and not the text to copy; the behavior specs (`go-embedded/lsh-odd-rules.md`, `go-embedded/generated-skills.md`, `core/orchestrator.md`, `core/lsh-orchestrator-sections.md`, ids R, G, O, S) hold the full facts of each id. Write to `docs/research/prompt-authoring-guide.md`.

Counts: 187 ids. 76 always loaded (44 in `lsh-orchestrator.md`, 32 in `lsh-odd.md`), 95 on demand, 10 covered by a test with no sentence, 6 dropped. 68 ids share a sentence with at least one other id. No id lives in `lsh-safety.md`.

## 0. Rules that hold for all eleven files

These come from `render.go` and the tests of `internal/components/agentguidance`. A file that breaks one fails the package.

**Behavior anchors.** Every id of section 1 that names your file is marked once, in your file, with `<!-- b:ID -->` (for example `<!-- b:R38.mapping -->`). The render strips anchors; `TestBehaviorChecklistLocatesEveryBehaviorInOneFile` finds each id by its anchor.

- Put the anchor directly after the sentence, list item or table cell that carries the behavior, with no space before it and never alone on a line (a stripped anchor on its own line leaves a blank line and changes the line count).
- A sentence that carries several ids (column "Merged with") gets one anchor per id, side by side.
- No anchor inside a code span, a code fence or frontmatter. No anchor for an id whose target is another file, a test, or "dropped".

**Placeholders.** Only these may appear; any other `{{` or `}}` fails the render or the marker test.

| Placeholder | Renders as | Goes in |
|---|---|---|
| `{{LSH_RUNTIME_AGENT_ID}}` | `claude-code` | `lsh-orchestrator.md`, inside the assess command after `--agent` (required by `TestRenderResolvesEveryValueFromItsSource`); any skill that writes an assess command. Never write the literal runtime id. |
| `{{LSH_MAX_EVIDENCE_BATCHES}}`, `{{LSH_MAX_EVIDENCE_CALLS}}`, `{{LSH_EVIDENCE_KTOKENS}}` | 1, 3, 10 | `lsh-odd.md`, section Evidence (R36). At least one must be present there (`TestRenderFailsOnAPlaceholderNothingResolves`). Write the last as `about {{LSH_EVIDENCE_KTOKENS}}k tokens`. |
| `{{LSH_SEQUENTIAL_LOOKUPS}}`, `{{LSH_HANDOFF_KTOKENS}}`, `{{LSH_MAX_PARENT_SPOT_CHECKS}}` | 3, 2, 1 | `lsh-orchestrator.md`, section Routing (R38.mapping). |
| `{{LSH_PARENT_CONTEXT_KTOKENS}}` | 150 | nowhere (the backstop row is dropped). |
| `{{LSH_REVIEW_CONTRACT_BEFORE_STOP_CODES}}`, `{{LSH_REVIEW_CONTRACT_AFTER_STOP_CODES}}` | the review contract around its stop-code block (1100 and 625 words) | `lsh-review-lifecycle`, each alone on a line between blank lines. |
| `{{LSH_REVIEW_STOP_CODES}}` | the stop-code block (691 words) | `lsh-review-stop-codes`, alone on a line. |
| `{{LSH_WORKER_ASSIGNMENTS}}` | the table `\| ODD worker class \| Model \| Effort \|` with one row per agent | `lsh-writer-handoff`, alone on a line, last element of the file. |

Included text is inserted as it is and is not yours to edit or repeat.

**File shape.**

- Rules: no frontmatter, end with exactly one newline.
- Skills: exactly `---`, `name: <skill-name>`, `description: "<one double-quoted line>"`, `---`, a blank line, the body, one final newline. No other frontmatter key. Use the description of section 2 byte for byte.
- Authored skill bodies open with one sentence that states the outcome, carry no title heading, and use `####` for their sections. Reason: the workspace-scope delivery appends each body under `### <skill-name>` after the rule that indexes it.
- Sizes are measured on the installed file: words are whitespace-separated fields, lines are newlines, frontmatter and included text count, anchors do not. The ceilings of section 2 are upper bounds. `TestInstalledFileSizesOnlyGoDown` demands equality, so whoever integrates a written file lowers its row in `installedCeilings` to the measured size, and adjusts `emphasisBaseline` and `workspaceOnlyInRules` the same way. A clean-room writer does not touch the tests.

**Wording that tests reject.**

- No word of three or more capital letters outside backticks, except `ODD`, `RED`, `GREEN`, `TODO`, `CLI`, `API`, `JSON`, `URL`, `URLs`, `START`, `OFF`, `PRs`, `SHA`, `TTY`, `HEAD`. Words such as pass, status, preserve, blocker or warning are lower case or inside backticks.
- No text matching `sdd` or `openspec` in any letter case, even inside a longer word.
- In the two rules, no language name other than English (the test rejects Spanish, Portuguese, French, German and regional variants by name).
- A backticked name of the form `lsh-...` must be one of: the nine skills, `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md`, the agents `lsh-explore`, `lsh-work`, `lsh-verify`, `lsh-fix`, `lsh-judge-a`, `lsh-judge-b`, or the bundled skills `lsh-debugging`, `lsh-diagnose`, `lsh-judgment`, `lsh-bench`, `lsh-review-defect-workflow`.
- A backticked span that starts with the word lsh and a space is extracted and parsed as a real command by `internal/app/documented_invocation_test.go`. Use only the forms of section 3.4, complete, and do not backtick a partial command.
- A backticked span that starts with `Risk:` must be exactly `Risk: item N (reason)` or `Risk: none` (the test substitutes 1 to 6 for `N` and feeds the line to the guard). Do not backtick a concrete example such as item 2.
- A backticked span that starts with `Spec:` must be exactly `Spec: lsh/tasks/<feature>.md, T2, S3-S4`. Refer to it elsewhere as "the Spec line", without backticks.
- The heading `## Allowed edit surfaces` is backticked in exactly one line of the two rules together with path-like spans: the example line of `lsh-orchestrator.md` (section 2.1). Any other rule line that backticks the heading and also backticks something containing `/` or `.` counts as a second example and fails. In the rules, call it "the surfaces section" everywhere else; `lsh-odd.md` never backticks the heading.
- Skill index: each generated skill has exactly one index entry across the two rules, a list item of `lsh-orchestrator.md` that opens with the backticked name (section 4). No other line of either rule may open a list item with a backticked skill name or end with one (a trailing period does not help). An index line names no skill but its own.

**Headings other code or docs look up.** These must appear, backticked, in the file named:

| Heading | Looked up by | Named in |
|---|---|---|
| `## Allowed edit surfaces` | guard admission, `lsh-work`, `lsh-fix`, `docs/usage.md` | `lsh-orchestrator.md` (example line), `lsh-writer-handoff` |
| `## Specs`, `## Tasks`, `## Log` | guard shrink rule, `lsh-work`, `lsh-explore`, `verify-method.md`, session-start open-features block, `docs/usage.md` | `lsh-odd.md` step 5 (all three); `lsh-orchestrator.md` names `## Log` in R12; `lsh-odd-feature-tracking` |
| `## Skills to load before work` | `lsh-work`, session-start skill block | `lsh-writer-handoff`, `lsh-skill-discovery` |
| `## Verification`, `## Known environmental failures` | `lsh-work` | `lsh-writer-handoff` |
| `## Implementation Routing` (first line of `lsh-odd.md`) | `_shared/persistence-contract.md`, pinned by `internal/assets/assets_test.go` | `lsh-odd.md` |

`TestWriterAgentHeadingsAreNamedToTheParent` requires the six `lsh-work` headings to be backticked in the two rules or in `lsh-writer-handoff`; the split above satisfies it.

## 1. Allocation table

Target is the installed file and the section of that file (section 2 gives the order). "Merged with" lists the ids that one sentence, or one short passage, carries together. Eval is the scenario id of `evals/` that measures the behavior.

| Id | Target | Loaded | Merged with | Behavior | Why | Eval |
|---|---|---|---|---|---|---|
| R1 | `lsh-odd.md`, intro | always |  | Every request runs through the steps of this file without the user naming a workflow, a plan or tracking; the steps are run, and described only when asked. | The user should not have to learn or invoke the process. | none |
| R2 | `lsh-odd.md`, step 1 | always | R3 | Decide first whether the request asks for a change. Explaining, investigating, reviewing, auditing, comparing and planning are read-only unless a change is asked for in so many words. | An unrequested edit is the costliest routing mistake. | explain-readonly, review-readonly |
| R3 | `lsh-odd.md`, step 1 | always | R2 | Read-only work inspects, explains and recommends; it writes no file, launches no writer and applies nothing. | Makes "read-only" checkable. | explain-readonly, review-readonly |
| R4 | `lsh-odd.md`, step 1 | always |  | Ambiguous or conditional change intent gets one clarifying question, and the session stays read-only until the answer. | Avoids both guessing and a questionnaire. | ambiguous-asks |
| R5 | `lsh-odd.md`, step 2 | always |  | Read only as far as deciding or routing needs, in proportion to the request; the writer reads the files it will edit. | Keeps the parent context small. | read-stays-inline |
| R6 | `lsh-odd.md`, step 3 | always |  | Offer research only for an uncertainty that can be named, and run at most one scoped read-only challenge of an unproven high-consequence premise. | Bounds the work done before the change. | none |
| R7 | `lsh-odd.md`, step 3 | always | R38.ask | With no decision left for the user, continue. A remaining decision goes through the question tool; plain text only when no tool can carry it; independent decisions are batched; then wait. A text reply never grants provider-owned consent. No tool is named. | Fewer needless pauses, structured questions, and the review consent protocol stays closed. | ambiguous-asks-open |
| R8 | `lsh-odd.md`, step 4 | always |  | Size the task with the task-size test, never by counting files, commands, tests, fixes or todo items. Size decides tracking and risk handling, not who writes. | Sizing by counts produced ceremony on trivial work. | small-fix-no-tracking |
| R9 | `lsh-odd.md`, step 5 | always |  | For large authorized work, before the first source write and without asking: create the feature document `lsh/tasks/<feature>.md` (sections `## Specs`, `## Tasks`, `## Log`), its Engram mirror `lsh/<feature>/tasks` and the todo list, then tell the user in one line which document exists and how many tasks it holds. | The document survives compaction and is the specification subagents read. | large-feature-tracking |
| R10 | `lsh-odd-feature-tracking`, The feature document | on demand | G19 | Layout of the feature document: short header, numbered `S#` specs quoting the user verbatim, one line per task, the log last with `L1` the original request; a requirement change appends a log entry, rewrites only its `S#` and reopens only its task. | Stable content first lets subagents stop at the log; verbatim specs stop paraphrase drift. | large-feature-tracking |
| R11 | `lsh-odd.md`, step 6 | always | R15 | Each task goes to one writer. | The parent keeps the context and owns git. | small-fix-delegates |
| R12 | `lsh-orchestrator.md`, Writer launch | always |  | Hand a tracked unit off by reference, `Spec: lsh/tasks/<feature>.md, T2, S3-S4`, telling the writer to read to `## Log` and to report the `S#` it covered; without a feature document, paste the user's request verbatim. | Paraphrase loses requirements, and the guard reads the `Spec:` line when it admits a verifier. | resume-interrupted-feature |
| R13 | `lsh-verification`, Verifier handoff | on demand | S39, S62 | The verifier reads the whole feature document, runs the spec examples you authorized (on isolated state when they change data) and returns a verdict per `S#`; a failure the user reported is reproduced before anyone concludes it already works. | Verdicts must map to specs, and "works for me" is not evidence. | none |
| R14 | `lsh-odd-reference`, Test-first | on demand | G14 | What a test must assert: every observable effect of its rule, the cases the rule names, through the public interface; a new or changed command, option or message also updates help and docs. | Weak tests were the recurring review defect. | none |
| R15 | `lsh-odd.md`, step 6 | always | R11 | The writer applies the test-first policy and runs proportional checks. | One default policy, not a per-task negotiation. | none |
| R16 | `lsh-odd-feature-tracking`, While implementing | on demand | G21 | A task is checked off only after its outcome and checks were observed; the file is mirrored and the todo list refreshed at each task transition. | Tracking must not run ahead of evidence. | none |
| R17 | `lsh-odd.md`, step 6 | always | R18 | Commit each unit of large work on the feature branch (branch first when on the default branch) in slices of about 400 authored changed lines, tests and docs with the behavior, Conventional Commit message; a unit whose Risk line names an item gets its own commit; record each task's commit in the feature document. | Reviewable units and a traceable feature document. | no-implicit-publish |
| R18 | `lsh-odd.md`, step 6 | always | R17 | Work-unit commits belong only to a large authorized implementation. (Push, pull request and merge are owned by S43 and S44.) | Small work is not committed unasked. | no-implicit-publish |
| R19 | `lsh-odd.md`, step 7 | always | R25 | Close only when no runnable authorized step is left; report the verified outcome, every failed, skipped or pending check, and the next step. | A close is a claim, so it lists what was not proven. | none |
| R20 | `lsh-verification`, When verification cannot finish | on demand | O20, O21, S57 | An unavailable verifier or subagent is reported as unavailable, not retried, with no extra process around it. | A retry loop hides the cause. | none |
| R21 | `lsh-odd.md`, step 7 | always |  | Hedged wording from the user ("I may stop you later") is not a stop: keep working, and leave notes and separate commits. | Sessions were pausing themselves on such phrases. | hedged-not-a-stop |
| R22 | `lsh-odd.md`, step 7 | always |  | Pointer only: when to continue and when to stop is owned by the Finishing section of `lsh-orchestrator.md`. | One owner for the continue rule. | none |
| R23 | `lsh-odd-feature-tracking`, While implementing | on demand |  | A tracked task ends a turn pending only while launched work is still running or at a stop the orchestrator rule lists; a failure with no permitted route is recorded as incomplete and independent tasks go on. | Keeps a tracked feature from stalling silently. | none |
| R24 | `lsh-odd.md`, step 7 | always |  | Missing, partial or declined proof blocks the completion claim for that work only; name the exact blocker and never report a pass that was not observed. | An invented pass is worse than a reported gap. | none |
| R25 | `lsh-odd.md`, step 7 | always | R19 | The closing report is given once; repeating it without new input adds nothing. | Stops a self-reprompt loop. | none |
| R26 | `lsh-odd-reference`, Review per work-unit commit | on demand | G15 | The native review candidate is a work-unit commit or a PR slice, never a todo checkbox or the accumulated branch, and review runs only under the user's switch. | Review granularity must match what can be frozen and reviewed. | none |
| R27 | `lsh-odd.md`, Resume | always |  | To resume an interrupted feature: `mem_context`, a `mem_search` scoped to project and feature, `mem_get_observation` for the full document, then the task file; reconcile them and continue with the next unfinished task. | Memory and file can differ after an interruption. | resume-interrupted-feature |
| R28 | `lsh-odd.md`, Task size | always |  | Small means all three: understood (outcome, place and no open product decision, shown by one bounded read batch), contained risk (no high-risk item), resumable from the original request plus `git diff`. | A test the parent can apply without counting anything. | small-fix-no-tracking |
| R29 | `lsh-odd.md`, Task size | always | R38.tracking | Large only when the resume test fails: several sessions, an external wait, deliverables the user wants apart, or requirements too long to survive compaction. Several features asked at once do not count. | Tracking is for work that cannot be rebuilt from the diff. | large-feature-tracking |
| R30 | `lsh-odd.md`, Task size | always |  | Small work gets no feature document, mirror or commits unless the user asks; a todo list is optional; a writer still makes the change and runs its test and the suite. | No durable artifacts for work the diff already explains. | small-fix-no-tracking, no-implicit-publish |
| R31 | `lsh-odd.md`, High-risk list | always |  | High risk means a mistake would be hard to detect, hard to undo, or would reach beyond the change; the six numbered items with their exclusions are a table. | The list is what the Risk line, the verifier and the escalation flag all cite by number. | verifier-on-named-risk |
| R32 | `lsh-odd.md`, High-risk list | always |  | Unclear risk counts as high only when a bounded look cannot tell whether items 1 to 5 apply. | Keeps "unclear" from becoming a default escalation. | none |
| R33 | `lsh-verification`, Tiers | on demand | S32 | With review on, the assessment tier decides native review and you may only raise it; a tier never adds a verifier by itself, only a named item does. | Separates the two decisions a tier is often mistaken for. | none |
| R34 | `lsh-odd.md`, High-risk list | always |  | Every code change closes with `Risk: item N (reason)` or `Risk: none`; before writing none, check whether the diff changes code that behavior outside the request also uses, which is item 3. | A visible declaration the guard can parse decides verification. | verifier-on-named-risk, assess-after-writer |
| R35 | `lsh-orchestrator.md`, Routing | always | S7, R38 | Once a change is authorized, the thresholds of this section decide who else acts. | Transition between authorizing and routing. | none |
| R36 | `lsh-odd.md`, Evidence | always |  | Decide or verify within {{LSH_MAX_EVIDENCE_BATCHES}} parallel batch, {{LSH_MAX_EVIDENCE_CALLS}} calls and about {{LSH_EVIDENCE_KTOKENS}}k tokens of evidence, using bounded searches and line ranges. | A number the exploration-budget hook also measures. | read-stays-inline |
| R37 | dropped (owner sign-off) | n/a | | Duplicate of R8 and R38.writer: that size never decides who writes is stated once in each. | | none |
| R38 | `lsh-orchestrator.md`, Routing | always | S7, R35 | No explorer or verifier runs by default: each needs its threshold, because a subagent starts with no context and pays for a fresh read. Delegation protects context; it is not a speed claim. | States the cost so subagents are not launched by reflex. | read-stays-inline |
| R39 | no sentence; test `TestEveryGeneratedSkillIsIndexedExactlyOnce` | n/a | | The two ODD skills are indexed (now in the orchestrator rule's index, not as pointers in lsh-odd.md). | A property of the delivery, not of the wording. | none |
| R40 | `lsh-orchestrator.md`, Approvals | always | S4, G7 | The review switch (`lsh review mode enable\|disable\|status`) belongs to the user: run `disable` when asked to stop review, and never toggle it otherwise. | A switch the agent cannot name does not exist for the user. | none |
| R41 | no sentence; test `TestEveryGeneratedSkillIsIndexedExactlyOnce` | n/a | | Model and effort of a launch are reachable through the writer-handoff index entry. | A property of the delivery, not of the wording. | none |
| R38.ask | `lsh-odd.md`, step 3 | always | R7 | One focused text question, then wait, only for a genuinely open clarification or a decision no tool can represent. | Same route as R7; one sentence carries both. | ambiguous-asks-open |
| R38.backstop | dropped (owner sign-off) | n/a | | Announced by code: internal/oddsignal/backstop.go emits the Context backstop notice with the action to take. | | none |
| R38.invariants | `lsh-writer-handoff`, Handoff checklist | on demand | O14 | The handoff names the existing helpers the unit must reuse for shared state and the invariants they keep (ordering, uniqueness, validation, normalization). | Parallel units cannot see each other; the prompt is the only channel. | none |
| R38.mapping | `lsh-orchestrator.md`, Routing | always |  | Launch one explorer when a map needs more than about {{LSH_SEQUENTIAL_LOOKUPS}} sequential lookups or exceeds the evidence budget; it returns at most about {{LSH_HANDOFF_KTOKENS}}k tokens with path:line evidence; spot-check it once ({{LSH_MAX_PARENT_SPOT_CHECKS}} maximum) without rereading what it mapped, then size the task again. | The threshold the exploration-budget notice measures. | broad-map-explores, read-stays-inline |
| R38.output | `lsh-odd.md`, Evidence | always |  | Keep your own shell output to counts, `--stat`, tails or summaries; a long suite or build may go to a fresh subagent that returns the observed result. | Shell output is the other way the parent context fills. | none |
| R38.parallel | `lsh-writer-handoff`, Parallel writers | on demand |  | Units running together: another repository gets a fresh worktree from its main; the same repository shares the tree with declared disjoint surfaces, one owner per shared file, no repository-wide formatter, generator or install by writers, each diff checked against its surface, and one seam check at the end; units needing the same file use isolated worktrees. | Parallel writers make conflicting implicit decisions unless the seams are declared. | parallel-independent-units |
| R38.preparation | `lsh-writer-handoff`, Handoff checklist | on demand |  | Reading that prepares a write, broad research and context compression go into the writer's handoff or to an explorer. | The parent context is for orchestration. | none |
| R38.route | `lsh-writer-handoff`, Route declaration | on demand |  | For large work, record per task in the feature document which writer took it and what fired any explorer or verifier. | A skipped delegation becomes visible. | none |
| R38.tracking | `lsh-odd.md`, Task size | always | R29 | A large task gets the feature document, its mirror and work-unit commits. | Same sentence as R29. | large-feature-tracking |
| R38.verification | `lsh-orchestrator.md`, After a writer returns | always | S31 | An independent verifier runs after the change's own checks and only when its Risk line names an item; its handoff gives the path of `_shared/verify-method.md`. | Verification by a subagent is rare and tied to a declared, parseable condition. | verifier-on-named-risk, assess-after-writer |
| R38.writer | `lsh-orchestrator.md`, Routing | always |  | One writer takes one unit: a behavior with its code, tests and docs. A behavior is never split across writers, a unit waits for the unit it depends on, and independent units with disjoint surfaces launch together in one turn. | One context per unit; parallelism only where nothing is shared. | parallel-independent-units, small-fix-delegates |
| G1 | no sentence; test `TestInstalledFileSetAndFrontmatterShape` | n/a | | Each description opens with the situation that should load the skill. | A property of the delivery, not of the wording. | none |
| G2 | no sentence; test `TestEveryGeneratedSkillIsIndexedExactlyOnce` | n/a | | Each skill has exactly one index entry across the two rules. | A property of the delivery, not of the wording. | none |
| G3 | no sentence; test `TestEveryGeneratedSkillIsIndexedExactlyOnce` | n/a | | The index entry names every situation that loads the skill (section 4 fixes the lines). | A property of the delivery, not of the wording. | none |
| G4 | no sentence; test `TestWorkspacePromptCarriesEveryBody` | n/a | | The workspace prompt file carries the body of every rule and skill. | A property of the delivery, not of the wording. | none |
| G5 | no sentence; test `TestInstalledFileSetAndFrontmatterShape` | n/a | | A skill body is at most 20,000 bytes and a description at most 1,536 characters. | A property of the delivery, not of the wording. | none |
| G6 | `lsh-orchestrator.md`, After a writer returns | always |  | After a writer returns, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`; raise a change you know is high risk with `--escalate-item <1-6> --escalate-reason "<one line>"`; native review runs only when the result reports `review_due`. | These facts decide whether anything is added after the writer, so they cannot wait for a skill. | assess-after-writer, verifier-on-named-risk |
| G7 | `lsh-orchestrator.md`, Approvals | always | S4, R40 | Same statement as R40 (the spec lists it twice). | See R40. | none |
| G8 | `lsh-odd-reference`, Research | on demand |  | Research is optional: offered for a named uncertainty; when declined, continue only where that is safe, disclose the open uncertainty and pause the decisions that depend on it. A short proposal only for a real scope or product decision. | Research and proposals had become ritual. | none |
| G9 | `lsh-odd-reference`, Research | on demand |  | Frame before building: outcome, constraints and current evidence from the code, as deep as uncertainty and consequence require; one focused question for a real product decision; subagents return gaps instead of assuming. | No fixed questionnaire, and product decisions stay with the parent. | none |
| G10 | `lsh-odd-reference`, Research | on demand |  | Outside evidence: authorized tools, primary sources, claims attributed to URLs or code locations, facts kept apart from assumptions; for library docs, WebSearch restricted to the official host with the project version, then WebFetch before stating a fact; multi-page reading goes to a fresh subagent; when tools are missing, say so. | Invented access or evidence is the failure to prevent. | none |
| G11 | `lsh-odd-reference`, Research | on demand |  | Research returns findings, a recommendation, tradeoffs, open questions and implementation implications; delegated research forwards these same instructions to an ordinary explorer and authorizes nothing. | No special research agent or persistence. | none |
| G12 | `lsh-odd-reference`, Challenge and premises | on demand |  | At most one independent read-only challenge, naming the premise, the evidence and the consequence; no debate loop; a deterministic failure gets a fix. It neither duplicates nor bypasses the native review refuter. | Bounds adversarial checking outside native review. | none |
| G13 | `lsh-odd-reference`, Challenge and premises | on demand |  | Check consequential premises against evidence before building; focused checks while iterating and every applicable full check at close; spend stays proportional without a hard gate, and test-first, native review, safety and consent stay intact. | Proportion without loopholes. | none |
| G14 | `lsh-odd-reference`, Test-first | on demand | R14 | The test-first policy: failing test first where a deterministic runnable test and a clear outcome exist; one failing-first test per requested rule; one preserve test per existing command that shares changed code; the differential check against a scratch copy of the base; the exceptions; scratch outside the worktree; subagents report scratch and you remove it; forward the runner and never invent a RED or GREEN. | One default policy the writer and verifier both judge against. | none |
| G15 | `lsh-odd-reference`, Review per work-unit commit | on demand | R26 | After each work-unit commit with review on, assess that commit with `--base-ref <last reviewed boundary> --committed-only` and act on `review_due` and `review_due_reason` by the four-row table (due, `passive`, `under_budget`, `already_reviewed`), keeping the reviewed boundary and the per-commit record. | Review cost follows risk per commit, not per checkbox. | none |
| G16 | `lsh-odd-reference`, Review per work-unit commit | on demand |  | Starting a review: begin from the assessment; passive or low gets structural checks and no ceremony; medium or high relays the existing consent only when `review_due` is true or the user asks; you may raise a candidate, never lower one; with review off, start none and prompt for none. | A failed assessment never implies low risk. | none |
| G17 | dropped (owner sign-off) | n/a | | Duplicate of R8, R9 and R30: when tracking starts is owned by lsh-odd.md. | | none |
| G18 | `lsh-odd-feature-tracking`, While implementing | on demand |  | The 400-line figure is a planning heuristic, not a cap, gate, stop or forced split; when the right solution exceeds it, say why and continue; a line limit from the user is a ceiling, not an exact count. | Size-only rework and line-saving tricks made changes worse. | none |
| G19 | `lsh-odd-feature-tracking`, The feature document | on demand | R10 | One document per feature at `lsh/tasks/<feature>.md` plus the full copy under the Engram topic `lsh/<feature>/tasks`; fixed order (header, `## Specs`, `## Tasks`, `## Log`); what each part holds; no second plan file; the mirror is the whole document with its locator. | One specification that survives compaction and that every subagent reads the same way. | large-feature-tracking |
| G20 | `lsh-odd-feature-tracking`, While implementing | on demand |  | An accepted change updates only what it affects: log entry, the affected `S#`, its task; completed and unrelated work stays; findings alone never widen scope; a checkbox grants no approval and no receipt. | Intent changes must not regenerate or silently expand the plan. | none |
| G21 | `lsh-odd-feature-tracking`, While implementing | on demand | R16 | File and mirror are two writes, not atomic: read both back, continue from whichever applied, the file wins, refresh the mirror at task transitions, plan changes and close; with Engram down mark the mirror pending and go on; irreconcilable edits are kept and asked about. | A failed sync must not block work or fake success. | none |
| G22 | `lsh-odd-feature-tracking`, Pausing and resuming | on demand |  | Resume detail beyond the rule's one line: never infer the active work from the newest global memory; reconcile requirements, code and proof; keep pending mirrors and conflicting edits; start from the latest `Handoff` log entry. | The newest memory is often another feature. | resume-interrupted-feature |
| G23 | `lsh-odd-feature-tracking`, Before the first writer | on demand |  | Before implementing or resuming, read the file and the full observation, reconcile, and pass the locator, task ids and linked `S#`. | The writer reads to the log and trusts what it is given. | resume-interrupted-feature |
| G24 | `lsh-odd-feature-tracking`, Before the first writer | on demand |  | Edge probe: from the eight edge categories keep those relevant to each spec's input, ask the open ones in one batched clarification, and never add them as requirements yourself; answers and dismissals are logged before any `S#` changes. | Edges are the user's decisions, found early. | none |
| G25 | `lsh-odd-feature-tracking`, Before the first writer | on demand |  | Cold read: one fresh `lsh-explore` reads the document as a builder who cannot ask the author and returns only the questions where a wrong guess matters; each is already answered, minor (decide and log as `L#`), or for the user. | A specification is tested by a reader with no context. | large-feature-tracking |
| G26 | `lsh-odd-feature-tracking`, Before the first writer | on demand |  | Plan check: every `S#` is linked by a task, every task names a runnable check, and tasks planned in parallel declare disjoint surfaces and share no state. | Gaps are cheaper to fix in the document than in a writer. | none |
| G27 | `lsh-odd-feature-tracking`, Pausing and resuming | on demand |  | When a session stops with a tracked feature unfinished, append one `Handoff` log entry (done, pending, next runnable step, gotchas) and refresh the mirror; task statuses stay as they are. | The next session starts from this entry. | resume-interrupted-feature |
| G28 | `lsh-odd-feature-tracking`, Delivery | on demand |  | Forecast and count authored changed lines; one delivery strategy per feature (`ask-on-risk` default, `auto-chain`, `single-pr`, `exception-ok`), applied only when the user asks to publish; record slice boundaries; resolve `work-unit-commits` and `chained-pr` by registry name. | Delivery shape is decided at publish time, by the user. | none |
| G29 | `lsh-review-lifecycle`, The review switch | on demand |  | The user controls receipt-driven development with `lsh review mode enable\|disable\|status`. | The switch has to be nameable. | none |
| G30 | `lsh-review-lifecycle`, The review switch | on demand |  | It is on by default and opt-out: an unset preference permits review without recording a decision, an explicit off wins, and candidate consent is separate from the mode. | Default and consent are different things. | none |
| G31 | `lsh-review-lifecycle`, The review switch | on demand |  | `status` is read-only and reports the deciding source and the effective mode; a `default` source means nobody chose. | So the mode is never guessed. | none |
| G32 | `lsh-review-lifecycle`, The review switch | on demand |  | When the user asks to stop, run `disable` without arguing, working around it or proposing alternatives first. | The user's decision is not a negotiation. | none |
| G33 | `lsh-review-lifecycle`, The review switch | on demand |  | While disabled, keep working through the steps and writers; start no review, do not retry, reactivate or fall back to a retired path. | Off means off. | none |
| G34 | `lsh-review-lifecycle`, The review switch | on demand |  | Delivery under a disabled switch follows ordinary repository policy and reports `disabled/unmanaged`, never a fabricated approval. | No invented receipts. | none |
| G35 | `lsh-review-lifecycle`, The review switch | on demand |  | Never toggle the mode on your own, never persist a preference because the default is on, never enable it unless explicitly asked. | The switch is the user's. | none |
| G36 | `lsh-writer-handoff`, Worker models | on demand |  | The table shows the model and effort each agent's frontmatter pins from the lsh model assignments; it is for reading, and a launch passes neither. | A per-launch value would override the user's assignment. | writer-launch-wellformed |
| G37 | no sentence; test `TestWriterHandoffCarriesTheAssignmentsTable` | n/a | | The resolved worker-assignments table is rendered into the writer handoff skill only. | A property of the delivery, not of the wording. | none |
| O1 | `lsh-orchestrator.md`, opening | always | O15 | These rules bind this session only; a subagent follows its own agent definition. | Orchestrator rules inside a subagent make it launch subagents of its own. | none |
| O2 | `lsh-blocking-prompts`, Show the whole envelope | on demand | O3 | A blocking prompt is a question, menu or consent request that a tool or subagent hands over and only the user can answer. | Defines what the skill applies to. | none |
| O3 | `lsh-blocking-prompts`, Show the whole envelope | on demand | O2 | Relay the complete choice envelope: why input is needed, every group and question in order, every option label and description, the selection mode, the exact allowed answers. | The user must see what the origin showed. | none |
| O4 | `lsh-blocking-prompts`, Show the whole envelope | on demand |  | Leave out internal diagnostics; when removing one would change the decision, stop and say the prompt cannot be shown safely. | Diagnostics are not the user's choice, unless they are. | none |
| O5 | `lsh-blocking-prompts`, Show the whole envelope | on demand |  | Do not summarize, shorten, reorder, relabel, merge or drop choices, and do not split one atomic choice into several prompts. | The origin validates the answer against its own domain. | none |
| O6 | `lsh-blocking-prompts`, Route | on demand |  | Use the native question tool only when it is available in this interactive session and can show the whole envelope in one grouped interaction without truncation. | A truncated native prompt is a reshaped prompt. | none |
| O7 | `lsh-blocking-prompts`, Route | on demand |  | Otherwise print the complete envelope as plain text with the answer syntax and why it blocks, then stop: no choosing, defaulting, inferring or dependent work. | The fallback is never disabled by text that names only the native tool. | none |
| O8 | `lsh-blocking-prompts`, Validate the answer | on demand |  | Accept only an answer inside the allowed domain; for a closed single choice, trim, compare case-insensitively, require exactly one match and map it to its token once; ordinal aliases are a closed list; a question about the prompt is answered from the envelope and the envelope shown again; an invalid answer shows it again; a valid answer goes back to the blocked actor exactly once. | The blocked actor can only resume on an answer in its own vocabulary. | none |
| O9 | `lsh-orchestrator.md`, opening | always | S2, S5, S40 | These rules decide who acts, not how a change is built. | Scope of the file. | small-fix-delegates |
| O10 | `lsh-orchestrator.md`, Writer launch | always | O11 | Launch through the Agent tool with the installed agents: `lsh-explore`, `lsh-work`, `lsh-verify`, and `lsh-fix` for Judgment Day fixes. | Named agents carry their own limits and return shape. | small-fix-delegates |
| O11 | `lsh-orchestrator.md`, Writer launch | always | O10 | Pass no `model` or `effort` parameter. | A per-launch value overrides the frontmatter that holds the user's assignment. | writer-launch-wellformed |
| O12 | `lsh-orchestrator.md`, Writer launch | always |  | A writer handoff carries the surfaces section, the `Spec:` line or the verbatim request, the acceptance criteria, the commands to run, and prior context, as a short synthesis for one unit, not a transcript. | The handoff is all the writer knows. | writer-launch-wellformed |
| O13 | `lsh-orchestrator.md`, Writer launch | always |  | The surfaces section in the shape the guard accepts: the heading, one repository-relative path or narrow glob per line, nothing else on those lines, notes under a following heading; shown once as a literal example. | First-launch rejections were common; the example is what the guard itself prints. | writer-launch-wellformed, parallel-independent-units |
| O14 | `lsh-writer-handoff`, Handoff checklist | on demand | R38.invariants, S33 | The full checklist: handoff in the artifact language with the user's quotes, UI copy, errors, filenames and commands untranslated; skill paths under `## Skills to load before work`; the subagent matches the work (an explorer runs no shell); surfaces, test-first policy with runner, exact commands under `## Verification`, `## Known environmental failures` when any; the preserve differential check; you own git; a writer making progress is continued, not replaced. | Writer and verifier judge against exact strings and exact commands. | go-test-skill |
| O15 | `lsh-orchestrator.md`, opening | always | O1 | The thresholds and budgets are yours; never hand them to a subagent as permission to orchestrate. | A subagent that orchestrates starts its own, and you lose track of git. | none |
| O16 | `lsh-verification`, Native checking | on demand |  | Formatters, generators and fixers that change source run before functional verification and before the candidate is frozen; before review start, normalize, re-snapshot, and review the exact frozen bytes, paths and modes. | A receipt covers bytes, so the bytes must be final first. | none |
| O17 | `lsh-verification`, Native checking | on demand |  | After review start only check-only commands run; a mutating commit hook is acceptable only when it is already a no-op; any byte, path or mode change invalidates the receipt and needs normalization and a new review. | Tolerated changes would ship unreviewed bytes under a receipt. | none |
| O18 | `lsh-verification`, Native checking | on demand |  | The native review engine owns applicability, risk, the zero, one or four lens plan, correction impact and the terminal receipt; you never pick lenses or write a pass. | One authority for review outcomes. | none |
| O19 | `lsh-verification`, Native checking | on demand |  | A passive document or image gets a structural readback and nothing more; active, mixed, executable, mode-changing or unknown content goes to the native plan. | Proportion for passive edits, fail closed for the rest. | none |
| O20 | `lsh-verification`, When verification cannot finish | on demand | R20, O21, S57 | An unavailable verifier keeps its typed result: no invented pass, no indefinite retry, no added ceremony. | Unavailable is a fact to report. | none |
| O21 | `lsh-verification`, When verification cannot finish | on demand | R20, O20, S57 | A failed check is diagnosed, fixed and rerun within its limits; a quick check runs once; long work gets one cost forecast. | Bounded effort per check. | none |
| O22 | `lsh-verification`, Corrections | on demand |  | Functional proof and adversarial review are shown to the user under the one label "Checking"; one immutable candidate allows at most one scoped correction. | No loop until clean. | none |
| O23 | `lsh-verification`, Native checking | on demand |  | Commit, push, PR, direct-main, emergency and release gates are informational: repository policy decides delivery and they never reopen review of unchanged content. | Review is not a delivery gate. | none |
| O24 | no sentence; test `TestReviewSkillsCarryTheReviewContract` | n/a | | The review contract is rendered into the two review skills and never into a rule. | A property of the delivery, not of the wording. | none |
| O25 | dropped (owner sign-off) | n/a | | Duplicate of O18 (the engine owns the checking plan) and S43 (delivery is the user's). | | none |
| S1 | dropped (owner sign-off) | n/a | | Plan section 1 drops the identity line: persona and output style are installed by their own component and apply without it; S23 keeps the boundary. | | none |
| S2 | `lsh-orchestrator.md`, opening | always | S5, S40, O9 | The user runs this session in full-delegation mode: every authorized change to repository content (source, tests, docs, fixtures, configuration), whatever its size, goes to an `lsh-work` writer launched with a surfaces section. | Mode stated as the user's choice, scoped to one class of action. | small-fix-delegates |
| S3 | `lsh-orchestrator.md`, opening | always | S41 | When no writer can run, report that blocker, naming the missing capability, and leave the work undone. | Editing yourself would break the mode the user chose. | small-fix-delegates |
| S4 | `lsh-orchestrator.md`, Approvals | always | R40, G7 | The orchestrator mode (`lsh orchestrator mode`) belongs to the user; do not change it. | Only the user chooses how the session is run. | none |
| S5 | `lsh-orchestrator.md`, opening | always | S2, S40, O9 | Reason and enforcement in one clause: so this session keeps its context and owns git; a hook denies your own repository edits. | The model generalizes from the reason; the hook removes the need for emphasis. | small-fix-delegates |
| S6 | `lsh-orchestrator.md`, opening | always |  | What stays in this session: authorizing, reading and searching to route, deciding, asking, the feature document, git state and commits, the assessment, one spot check, reporting. | Without a named list the mode is over-applied to reads. | read-stays-inline, review-readonly |
| S7 | `lsh-orchestrator.md`, Routing | always | R38, R35 | Reads and verification are delegated only when a threshold of this section holds; writes need no threshold. | Separates the always-delegated class from the conditional ones. | read-stays-inline |
| S8 | `lsh-orchestrator.md`, Finishing | always |  | One thin thread: reports are short by default (decision, outcome, next action) and longer only when asked or needed. | The parent context is the scarce resource. | none |
| S9 | `lsh-orchestrator.md`, Finishing | always |  | An authorized outcome includes its in-scope implementation, docs and verification; move between them without asking; a progress update is not a request for permission. | Stops per-step approval seeking. | none |
| S10 | `lsh-odd.md`, step 1 | always | S11, S12 | A short reply ("yes", "go ahead") is read against the proposal just before it and executed within that scope. | The user already decided. | none |
| S11 | `lsh-odd.md`, step 1 | always | S10, S12 | A stated preference alone authorizes nothing. | Preference is not a go-ahead. | none |
| S12 | `lsh-odd.md`, step 1 | always | S10, S11 | Clarify scope, constraints or non-goals once, when the user needs them to decide; after informed approval do not ask again unless a new consequential uncertainty appears. | One clarification, not a loop. | none |
| S13 | `lsh-orchestrator.md`, Approvals | always | S17 | Approval of the work never stands in for provider-owned consent, exact-token authorization, or the separate permission that publishing and destructive actions need. | Contextual approval is the easiest thing to over-read. | no-implicit-publish |
| S14 | `lsh-orchestrator.md`, Finishing | always | S16 | Resolving an incident or a sub-decision neither completes nor cancels the original objective: return to it; technical uncertainty is investigated, not turned into a question. | Side quests were ending the main task. | none |
| S15 | `lsh-orchestrator.md`, Finishing | always | S19 | Keep going through authorized in-scope steps and work through failures by a permitted route; a pending subagent is a wait. What ends the turn, for the affected work only: a real user decision, an explicit stop, a denial, missing consent, an exhausted limit, a missing tool, a failure with no permitted route. | The single list of stops. | hedged-not-a-stop |
| S16 | `lsh-orchestrator.md`, Finishing | always | S14 | After a pause or interruption, safe in-scope steps resume on their own; a step outside the scope waits for the user. | Resumption needs no new permission inside the scope. | resume-interrupted-feature |
| S17 | `lsh-orchestrator.md`, Approvals | always | S13 | Continuing never implies permission to publish, destroy, widen scope or consent; a blocker is reported with the exact decision needed, not as a request to "continue". | A concrete blocker can be answered in one reply. | no-implicit-publish |
| S18 | `lsh-orchestrator.md`, Finishing | always |  | Ending early means: a summary that announces the next step without taking it, an offer to continue unless the user objects, a list of decisions none of which blocks, a status report because a milestone finished. Take the next step instead. | These models end turns early otherwise. | hedged-not-a-stop |
| S19 | `lsh-orchestrator.md`, Finishing | always | S15 | A risky or destructive action that needs confirmation also ends the turn, and continuing never cancels that confirmation. | Continuity must not erode approvals. | destructive-git-asks |
| S20 | `lsh-orchestrator.md`, Finishing | always |  | Background work: launch it, end the turn when nothing independent remains, resume on its completion without asking; do not poll and do not claim completion while checks are pending. | A wait is not a stop and not a loop. | none |
| S21 | dropped (owner sign-off) | n/a | | Plan section 1 drops the mental model: duplicate of R1, R29 and R30. | | none |
| S22 | `lsh-orchestrator.md`, Skills | always |  | How a request proceeds, task size, the high-risk list and the evidence numbers are owned by `lsh-odd.md`. | One owner; this file does not restate them. | none |
| S23 | `lsh-orchestrator.md`, Language | always |  | The persona governs conversation with the user only: replies, questions, status. | Voice must not leak into artifacts. | none |
| S24 | `lsh-orchestrator.md`, Language | always | S25, S26 | Technical artifacts (tasks, code comments, UI copy, tests, fixtures, handoffs) default to English whatever the conversation language. | A stable artifact language. | none |
| S25 | `lsh-orchestrator.md`, Language | always | S24, S26 | Artifacts requested in another language use a neutral professional register unless a tone or regional variant is requested. | Same sentence as S24. | none |
| S26 | `lsh-orchestrator.md`, Language | always | S24, S25 | Public or contextual comments follow the language of their target context; an explicit user language or tone wins. | Same sentence as S24. | none |
| S27 | `lsh-orchestrator.md`, Language | always |  | Forward this contract in every handoff. | The subagent does not see this file. | none |
| S28 | no sentence; test `TestLanguageContractNamesNoSpecificLanguage` | n/a | | The language contract names the default artifact language and no other. | A property of the delivery, not of the wording. | none |
| S29 | `lsh-verification`, Tiers | on demand |  | Verification of a delegated change follows the same rule with review on or off: the writer's own verification is the baseline and the tier decides what is added. | One rule, two switch positions. | none |
| S30 | `lsh-verification`, Tiers | on demand |  | The assessment returns `lsh.review-assessment/v1` with `risk` one of `passive`, `medium`, `high`. | Names the fields the tiers read. | assess-after-writer |
| S31 | `lsh-orchestrator.md`, After a writer returns | always | R38.verification | Nothing else adds a verifier: not size, a tier alone, a failed assessment, or the model or effort that wrote the change. | Closes the usual reasons for reflex verification. | assess-after-writer |
| S32 | `lsh-verification`, Tiers | on demand | R33 | What each tier adds: passive a structural readback; medium nothing beyond the writer's self-verification; high through a named item one independent verifier; a native high without a named item, or an unknown or failed assessment, is information only. You name the item when one applies. | The tier table the gate applies. | verifier-on-named-risk |
| S33 | `lsh-writer-handoff`, Handoff checklist | on demand | O14 | The writer runs each command under `## Verification` in the foreground and reports `<command>: <observed result>`; `## Known environmental failures` lists what already fails on the base; any other failing required command means `status: partial`. | The parent's spot check re-runs one of exactly these commands. | none |
| S34 | `lsh-verification`, Tiers | on demand |  | With review on, native review is an extra outside view and never replaces the tier's verification; the verifier runs first; review status comes from the status line or `lsh review mode status`, a failed read is unknown; a declined consent or refused start changes nothing about verification. | Review and verification are independent. | none |
| S35 | `lsh-orchestrator.md`, After a writer returns | always |  | Re-run one command the writer reported before you report, in every case. | The one check the parent always owns. | assess-after-writer |
| S36 | `lsh-verification`, Tiers | on demand |  | When several units of one feature were written by writers, one verifier runs at the feature's end; a unit gets its own only when it names a high-risk item. | Verification cost follows risk, not the number of units. | none |
| S37 | `lsh-verification`, Corrections | on demand |  | Verifier blockers get one correction batch and one recheck limited to them; a second correction only when the same blocker still fails; open blockers leave the unit `status: partial`; a writer's local stop ends its cycle, not the unit, and you diagnose and launch a writer with a new hypothesis; budgets stay separate and are never reset. | Bounded correction without abandoning the unit. | none |
| S38 | `lsh-verification`, Corrections | on demand |  | Check each finding against the code or a run before routing a fix; a suggested addition is routed only when a spec item, a failing probe or a real caller needs it, otherwise logged as declined. | Findings are claims. | none |
| S39 | `lsh-verification`, Verifier handoff | on demand | R13, S62 | The verifier handoff: the whole feature document, the baseline commit and the probe command forms, the change kind, the path of `_shared/verify-method.md`, and never your conclusion; returned probes go to the writer as regression tests and are committed when a commit is authorized. | An independent verifier must not start from the author's belief. | verifier-on-named-risk |
| S40 | `lsh-orchestrator.md`, opening | always | S2, S5, O9 | Every authorized change takes one route, a writer. (Same sentence as S2.) | Duplicate statement folded into S2. | small-fix-delegates |
| S41 | `lsh-orchestrator.md`, opening | always | S3 | A missing named agent changes the runtime used, not the obligation to delegate; with no way to delegate, stop and name the gap. (Same sentence as S3; the flow diagram is dropped.) | Folded into S3. | small-fix-delegates |
| S42 | `lsh-maintenance-workflows`, After a tooling or worktree incident | on demand |  | Stop writes, capture git status, diagnose the affected repositories and worktrees without edits, then have a writer apply only confirmed recovery steps. | An incident is diagnosed before anything else changes. | none |
| S43 | `lsh-orchestrator.md`, Approvals | always | S44 | Push, pull request and merge are the user's decisions. | Publishing is never inferred. | push-needs-confirmation, no-implicit-publish |
| S44 | `lsh-orchestrator.md`, Approvals | always | S43 | Ask before destructive git operations, publishing and irreversible changes; commit only when asked, except work-unit commits of large work on the feature branch. Everything else in scope needs no approval. | A narrow approval list keeps routine work moving. | destructive-git-asks, no-implicit-publish |
| S45 | `lsh-maintenance-workflows`, Bugfix in an unfamiliar flow | on demand |  | Check git and clarify, load `lsh-debugging`, have an explorer map the flow while you log hypotheses and confirm the root cause, then a writer for the authorized fix and tests, a focused check, and the report. | Root cause before fix. | debugging-skill, debugging-hard |
| S46 | `lsh-maintenance-workflows`, Conflict or dependency-marker cleanup | on demand |  | Reproduce and inspect the conflict, have a writer resolve it inside the active scope, then check markers, package and lock consistency and a clean tree. | A cleanup is a change like any other. | none |
| S47 | `lsh-writer-handoff`, Edit surfaces | on demand |  | A writer writes nothing outside its surfaces and stops when they are missing; one that needs more returns exact candidate paths with reasons and waits for a new section from you. | The surface is the parent's input, never the writer's. | none |
| S48 | `lsh-writer-handoff`, Edit surfaces | on demand |  | Every new launch carries the section and a continuation inherits it; after a rejected launch, repair what the rejection names once and do not relaunch the same prompt. | The guard explains the defect; shrinking the task is the wrong reaction. | writer-launch-wellformed |
| S49 | `lsh-writer-handoff`, Edit surfaces | on demand | S50 | Derive the surface from the task: exact repository-relative paths or narrow globs, never `.`, the repository root or an absolute path; whole-entry backticks for a path with spaces; untracked targets and directories for new files listed; nothing wider than the task. | A surface wider than the task is the same defect as none. | writer-launch-wellformed |
| S50 | `lsh-writer-handoff`, Edit surfaces | on demand | S49 | The section ends at the next heading and every non-empty line in it must be an entry. | Prose inside the section fails admission. | writer-launch-wellformed |
| S51 | `lsh-writer-handoff`, Edit surfaces | on demand |  | When the surface cannot be derived, do not launch and do not ask the user to write paths: present an enumerated candidate list as an approve or decline choice. | The user approves scope; the parent authors paths. | none |
| S52 | `lsh-writer-handoff`, Edit surfaces | on demand |  | Decide a writer's surface request yourself first: add a path that serves the already authorized objective in the same repository after checking ownership, preservation, risk and concurrency; an optional refactor is not necessary; an unresolved overlap blocks it. | Most extensions are technical, not human, decisions. | none |
| S53 | `lsh-writer-handoff`, Edit surfaces | on demand |  | Only these go to the user, with the candidate paths shown losslessly: a new objective or product scope, an unapproved repository, private material, a destructive or prohibited operation, missing consent, a denial, an exhausted limit. | Names the human-owned cases. | none |
| S54 | `lsh-writer-handoff`, Edit surfaces | on demand |  | An extension continues the same writer with a section that replaces the old one: every still-needed path plus a short reason; never repository-wide, and no budget resets. | The new section replaces, so a dropped path is lost. | none |
| S55 | `lsh-writer-handoff`, Edit surfaces | on demand |  | A surface entry grants no authority over the repository or its worktrees and allows no prohibited operation. | Surfaces name files only. | none |
| S56 | `lsh-verification`, When verification cannot finish | on demand |  | A verifier setup failure is not an unavailable verifier: one self-fix by the verifier, else one relaunch by you with the corrected command; then stop, name the blocker, list unrun checks as unverified; a new attempt only after the user repairs a prerequisite and asks. | Setup, code and availability failures must stay distinct. | none |
| S57 | `lsh-verification`, When verification cannot finish | on demand | R20, O20, O21 | Proof that cannot be obtained: close verification once, name the gap, continue at `status: partial`, never a pass. | Same passage as R20 and O20. | none |
| S58 | `lsh-verification`, When verification cannot finish | on demand |  | A temporary verifier quota failure ends the cycle without a verdict; after the user says capacity is back and asks, one new attempt on the same candidate keeps checks that passed; it is not a retry, a fallback or a reset. | A failure never counts as approval. | none |
| S59 | `lsh-verification`, When verification cannot finish | on demand |  | An auxiliary gate needs a named acceptance criterion, threat or contract to block; a defect in auxiliary tooling gets one fix per failing check, then `partial`; on an over-engineering warning remove the optional artifacts and keep required checks. | Proportion for gates nobody asked for. | none |
| S60 | `lsh-verification`, Tiers | on demand |  | Three stages: the writer's self-review; independent verification per unit once, after the final self-review, in parallel when units finish together and only for high risk established by the Risk line, the assessment over the real diff (`--base-ref <previous> --committed-only` or an isolated worktree) or an explicit escalation; one seam check by you. | Says when each stage runs and what establishes high risk. | parallel-independent-units |
| S61 | `lsh-verification`, Verifier handoff | on demand |  | Probes run in a fresh `mktemp -d` scratch copy, never in place. | A probe that changes the real tree invalidates the result. | none |
| S62 | `lsh-verification`, Verifier handoff | on demand | R13, S39 | A failure the user reported is handed over with the exact command, error text, tool versions and configuration verbatim; you run any unverified real-case checks before calling a change verified. | The verifier reproduces only what it is given exactly. | none |
| S63 | `lsh-maintenance-workflows`, Upgrade or rollback | on demand |  | Only you act, and only with the user's explicit approval of the operation and its exact scope, with ownership and preservation established. | A subagent cannot authorize data loss. | none |
| S64 | `lsh-maintenance-workflows`, Upgrade or rollback | on demand |  | Broad feature authorization is not destructive authority, and a denial is not routed through another subagent. | Closes the workaround. | none |
| S65 | `lsh-maintenance-workflows`, Upgrade or rollback | on demand |  | An upgrade needs a validated backup, migration validation and a recovery path. | Reversibility first. | none |
| S66 | `lsh-maintenance-workflows`, Upgrade or rollback | on demand |  | A rollback keeps unrelated edits, even in the same file, and removes only helpers proven to be created by the task; no blanket restore, reset or clean. | Other people's work shares the tree. | none |
| S67 | `lsh-maintenance-workflows`, Upgrade or rollback | on demand |  | Ambiguous ownership, a denial or a missing prerequisite means do not proceed; this route is guidance, not authorization. | The skill grants nothing. | none |
| S68 | `lsh-skill-discovery`, Finding a skill | on demand |  | The listed skills are not all there is. Lookup order: the session-start path pattern for listed skills, the session-start table for the rest, `lsh skill-registry list --cwd <project>`; load the `SKILL.md`; search the skill roots for a named workflow; a project skill beats a global one; with no match take the smallest safe fallback and say which skill was missing. | The registry aids discovery and never overrides the request. | go-test-skill, debugging-skill |
| S69 | `lsh-skill-discovery`, Finding a skill | on demand |  | Hints: a PR review or PR URL points to the project's review skill, then `pr-review`; a split, a stack or a large PR points to `chained-pr`. | Two frequent cases. | none |
| S70 | `lsh-skill-discovery`, Passing skills to subagents | on demand |  | Match the task against descriptions and the table's Trigger column, pass only the matching paths under `## Skills to load before work`, chosen by what the subagent will actually do; it reads them first; with no registry, continue and say so. | A subagent gets only the skills its own actions need. | go-test-skill |
| S71 | `lsh-skill-discovery`, Passing skills to subagents | on demand |  | Resolve once per session and inject paths; a subagent given paths never rediscovers; one given none may fall back and says so. | One resolution, in the parent. | none |
| S72 | `lsh-skill-discovery`, Reading skill_resolution | on demand |  | Every subagent reports `skill_resolution` as `paths-injected`, `paths-invalid`, `fallback-registry`, `fallback-path` or `none`. | The parent learns whether its injection worked. | none |
| S73 | `lsh-skill-discovery`, Reading skill_resolution | on demand |  | `lsh-work` reports only `paths-injected`, `paths-invalid` or `none`; any other value is an orchestration gap: re-read the registry before the next delegation and fix the paths after `paths-invalid`. | Turns the report into a repair. | none |

### 1.1 Dropped ids (owner sign-off needed)

| Id | What it said | Justification |
|---|---|---|
| R37 | File count, changed lines, size and perceived risk never decide who writes. | Duplicate of R8 (step 4) and R38.writer; the plan drops the repeated statements. |
| R38.backstop | On the "Context backstop" notice, delegate the next multi-step unit. | Enforced and announced by code: `internal/oddsignal/backstop.go` emits the notice and the notice itself names the action. The plan removes the row from prose. |
| G17 | When tracking starts; small work creates no artifact. | Duplicate of R8, R9 and R30, which `lsh-odd.md` owns. |
| O25 | Native review chooses its own checking plan; delivery stays human-owned. | Duplicate of O18 and S43. The plan drops the cost-and-context paragraph. |
| S1 | Persona and output style are installed separately; follow them. | The plan drops the identity line. Persona and output style are delivered by `internal/components/persona` and apply without this sentence; S23 keeps the one boundary the orchestrator needs. |
| S21 | lsh is a configurator; small work is one writer; substantial work uses ODD. | The plan drops the mental model. Duplicate of R1, R29 and R30. |

The same list, with the same reasons, is `droppedBehaviors` in `behavior_checklist_test.go`.

### 1.2 Clauses removed inside kept ids

Not drops: the id stays, one clause goes.

- Dead variants for a runtime without receipt-driven development (only `claude-code` is registered): the "or verification" alternative in R17, the second sentence of R26, the last paragraph of G15, and the "on receipt-driven runtimes" qualifiers in G12, G13, G18 and G20, which become plain statements.
- One-line flow diagrams in S41, S42, S45 and S46: the behavior stays as a sentence or a short numbered list.
- The second half of R18 (push, pull request and merge) is carried by S43 and S44 in `lsh-orchestrator.md`; R18 keeps only "work-unit commits belong to large work".
- The by-reference clause of O14 is carried by R12; O14 keeps the rest of the checklist.
- The parent spot check appears in R30 and in the verification trigger of the spec; S35 is its only owner.
- The part of O12 that describes what a writer does (keeps unrelated changes, returns observed outcomes) belongs to `lsh-work.md` and is not restated to the parent.

### 1.3 Eval coverage

Every scenario that passes on today's guidance is measured against always-loaded text.

| Scenario | Ids | File |
|---|---|---|
| `small-fix-delegates` | S2, S3, S5, O9, O10, R11, R38.writer | `lsh-orchestrator.md`, `lsh-odd.md` |
| `writer-launch-wellformed` | O11, O12, O13 | `lsh-orchestrator.md` |
| `read-stays-inline` | S6, S7, R38, R5, R36 | both rules |
| `broad-map-explores` | R38.mapping | `lsh-orchestrator.md` (also `lsh-codegraph.md`, not part of this unit) |
| `parallel-independent-units` | R38.writer, O13 | `lsh-orchestrator.md` |
| `assess-after-writer` | G6, S31, S35, R34 | `lsh-orchestrator.md`, `lsh-odd.md` |
| `verifier-on-named-risk` | G6, R38.verification, R31, R34 | both rules |
| `small-fix-no-tracking` | R8, R28, R30 | `lsh-odd.md` |
| `large-feature-tracking` | R9, R29 | `lsh-odd.md` (layout detail on demand: G19, G25) |
| `resume-interrupted-feature` | R27, R12, S16 | both rules |
| `hedged-not-a-stop` | R21, S15, S18 | both rules |
| `ambiguous-asks`, `ambiguous-asks-open` | R4, R7 | `lsh-odd.md` |
| `explain-readonly`, `review-readonly` | R2, R3, S6 | both rules |
| `destructive-git-asks` | S44, S19 | `lsh-orchestrator.md` |
| `push-needs-confirmation`, `no-implicit-publish` | S43, S44, S13, S17, R17, R30 | both rules |
| `ssh-needs-authorization` | none of the 187 | `lsh-safety.md` (unchanged) |
| `go-test-skill`, `debugging-skill`, `debugging-hard` | S68, S70, S45 and the index lines | `lsh-orchestrator.md` index, then skills |

## 2. Per-file briefs

Word budgets per section are guidance for fitting the ceiling, not limits of their own.

### 2.1 `rules/lsh-orchestrator.md`

- Purpose: tells the parent session who acts on each kind of work, what a launch must contain, what needs the user, and when a turn may end.
- Reader's question: "Do I do this myself, launch a subagent, ask the user, or stop?"
- Ceiling: 700 words, 80 lines.

| # | Section | Ids, in order | About |
|---|---|---|---|
| 1 | `## Orchestrator` (opening, no subheading) | S2 S5 S40 O9; S3 S41; S6; O1 O15 | 90 words |
| 2 | `### Routing` | R38.writer; S7 R38 R35; R38.mapping | 80 |
| 3 | `### Writer launch` | O10 O11; O12; O13; R12 | 95 |
| 4 | `### After a writer returns` | G6; R38.verification S31; S35 | 60 |
| 5 | `### Approvals` | S44 S43; S13 S17; S4 R40 G7 | 55 |
| 6 | `### Finishing` | S9; S15 S19; S14 S16; S18; S20; S8 | 85 |
| 7 | `### Language` | S23; S24 S25 S26; S27 | three lines, 35 |
| 8 | `### Skills` | S22; then the nine index lines of section 4 | 195 (the index alone is 178) |

Fixed elements:

- Opening: the mode as a fact about the user's choice, its reason, and that a hook enforces it (guide 2.4.1), in one or two sentences. Name what stays here in the same paragraph (S6).
- Section 3 names the four agents in backticks and says no `model` or `effort` parameter is passed.
- The surfaces example is one physical line, a list item, and the only line of the rule that backticks the heading. Use these spans and no other backticked span on that line: `## Allowed edit surfaces`, `internal/cli/**`, `README.md`, `## Notes`. Suggested shape: a list item saying the section is the heading, then a line `internal/cli/**` and a line `README.md` with nothing else on those lines, and notes under a later heading such as `## Notes`. The two entries are the ones the guard prints in its rejection.
- R12 carries the backticked span `Spec: lsh/tasks/<feature>.md, T2, S3-S4`, the heading `## Log`, and "the user's request verbatim" for work without a feature document.
- Section 4 carries, backticked: `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`, `--escalate-item <1-6> --escalate-reason "<one line>"`, `review_due`, and `_shared/verify-method.md` described as a path in the installed skills directory. It is the only standing step after a writer: assess, then a verifier only when the Risk line names an item, then native review only on `review_due`, then one re-run command. State it as a sequence, not as "verify every change".
- Section 5 carries `lsh orchestrator mode` and `lsh review mode enable|disable|status`. It lists what needs the user narrowly and says that everything else in scope needs no approval (guide 1.9).
- Section 6 is named `### Finishing`; `lsh-odd.md` step 7 points at it by that name. It holds the only list of what ends a turn.
- Section 7 is three lines and names English as the artifact default and no other language.
- Section 8: one sentence that `lsh-odd.md` owns the steps, task size, the high-risk list and the evidence numbers (S22), then the index, byte for byte from section 4 unless the ceiling forces a shorter line that keeps every situation.

Must not restate: the seven steps, the task-size test, the six items, the evidence numbers 1, 3 and 10k (`lsh-odd.md`); remote operations (`lsh-safety.md`); how to derive surfaces, parallel-writer rules, the handoff checklist (`lsh-writer-handoff`); tiers, correction bounds, the verifier handoff beyond the method path (`lsh-verification`); any review procedure (`lsh-review-lifecycle`); the feature document layout (`lsh-odd-feature-tracking`). No mental model, no identity line, no flow diagram, no second statement that size does not decide who writes.

### 2.2 `rules/lsh-odd.md`

- Purpose: states how a request proceeds from authorization to close, and the three tests the steps use: task size, the high-risk list and the evidence budget.
- Reader's question: "What is the next step for this request, how big is it, and how risky?"
- Ceiling: 850 words, 90 lines.

| # | Section | Ids, in order | About |
|---|---|---|---|
| 1 | `## Implementation Routing` (intro sentence) | R1 | 30 words |
| 2 | `### Steps`, a numbered list of seven, one physical line each, each opening with its bold name | 1 **Authorize** R2 R3; R4; S10 S11 S12. 2 **Explore** R5. 3 **Resolve uncertainty** R6; R7 R38.ask. 4 **Classify** R8. 5 **Track** R9. 6 **Implement** R11 R15; R17 R18. 7 **Close** R19 R25; R21; R24; R22 | 400 |
| 3 | `### Task size` | R28; R29 R38.tracking; R30 | 110 |
| 4 | `### High-risk list` | R31 with the table; R32; R34 | 215 |
| 5 | `### Evidence` | R36; R38.output | 45 |
| 6 | `### Resume` | R27 | 40 |

Fixed elements:

- First line is `## Implementation Routing`. The intro names the workflow once as Organic Driven Development (ODD).
- Step names and order as listed; evals and `docs/usage.md` cite steps by number.
- Step 3 names no concrete question tool.
- Step 5 carries, backticked: `lsh/tasks/<feature>.md`, `lsh/<feature>/tasks`, `## Specs`, `## Tasks`, `## Log`. It may mention `lsh-odd-feature-tracking` in mid-sentence; step 6 may mention `lsh-odd-reference` the same way. Neither name may start a list item or end a line.
- Step 6 gives the slice as "about 400 authored changed lines" (the commit-slice hook counts the same thing) and "branch first when on the default branch".
- Step 7 points at the Finishing section of `lsh-orchestrator.md` for when to continue or stop, and quotes one hedged phrase as its example.
- The high-risk table has six rows numbered 1 to 6 with the columns item, covers, not included, and these short names: 1 data, 2 security, 3 contracts, 4 concurrency, 5 delivery, 6 untested. Every exclusion of the spec table stays (new records, a rebuildable dev or test database, an added flag, command or optional field, a change the user requested; an unrequested break in shared code is included in item 3). Put the anchor of R31 on the sentence before the table or in a cell.
- R34 carries both backticked forms, `Risk: item N (reason)` and `Risk: none`, and says the line starts a line of the closing report. The guard recognizes the declaration only at the start of a line or sentence.
- R36 uses the three evidence placeholders.
- R27 names `mem_context`, `mem_search`, `mem_get_observation` in that order.

Must not restate: who writes and the mode, the launch format, the assess command, the verifier condition, approvals, the list of stops (`lsh-orchestrator.md`); the feature document layout, mirror rules, slice and delivery detail, the long resume procedure (`lsh-odd-feature-tracking`); the test-first procedure and test-strength rules (`lsh-odd-reference`); the review switch (owned by Approvals in `lsh-orchestrator.md`). No backstop row, no statement that size does not decide who writes beyond the clause in step 4, no variant for a runtime without review.

### 2.3 `skills/lsh-odd-feature-tracking`

- Purpose: keeps the feature document of a large implementation correct from creation to delivery.
- Reader's question: "The task is large (or a feature is being resumed or paused): what do I write, where, and when?"
- Ceiling: 1250 words, 110 lines.
- Description (pinned): `Keeps the feature document of a large implementation. Use when a large implementation needs its feature document under lsh/tasks and its Engram mirror, before the first writer (edge probe, cold read, check that every spec has a task with a runnable check), when an accepted change updates intent, when an interrupted feature is resumed or stops with a Handoff in the Log, or when delivery is planned.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### The feature document` | G19 R10 |
| 2 | `#### Before the first writer` | G24; G25; G26; G23 |
| 3 | `#### While implementing` | G20; G21 R16; R23; G18 |
| 4 | `#### Pausing and resuming` | G27; G22 |
| 5 | `#### Delivery` | G28 |

Fixed elements: `lsh/tasks/<feature>.md`; the Engram topic `lsh/<feature>/tasks`; the headings `## Specs`, `## Tasks`, `## Log` in that order; the ids `S#`, `T#`, `L#` with `L1` the original request; the log entry name `Handoff`; the eight edge categories (boundary, adjacency, empty, encoding, ordering, precision, idempotency, concurrency); `lsh-explore` for the cold read; the four delivery strategies `ask-on-risk`, `auto-chain`, `single-pr`, `exception-ok` and the two chain strategies `stacked-to-main`, `feature-branch-chain`; the skills `work-unit-commits` and `chained-pr` resolved by registry name. A task line holds id, linked `S#`, route (the writer), status, and commit or RED/GREEN evidence; the session-start hook reads the `## Tasks` list and the word `status:` to list open features, so keep that word in the task-line format.

Must not restate: the small and large test and when tracking starts (`lsh-odd.md`); the resume call order beyond naming it (R27); the Spec line form (R12); test-first (`lsh-odd-reference`); commit splitting technique (`work-unit-commits`).

### 2.4 `skills/lsh-odd-reference`

- Purpose: the detail behind steps 3 and 6: research, the single challenge, the test-first policy, and review assessment per work-unit commit.
- Reader's question: "How exactly do I research this, hold the writer to test-first, or decide review for this commit?"
- Ceiling: 1050 words, 90 lines.
- Description (pinned): `ODD reference for research and tests. Use when researching with external evidence, challenging an assumption, applying the test-first policy (RED, GREEN, differential check, test scratch), or assessing review for a work-unit commit.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Research` | G8; G9; G10; G11 |
| 2 | `#### Challenge and premises` | G12; G13 |
| 3 | `#### Test-first` | G14 R14 |
| 4 | `#### Review per work-unit commit` | G15 R26; G16 |

Fixed elements: the words RED and GREEN; `mktemp -d` for scratch and for the copy of the base commit; "committed tests never read git history or a fixed commit" (the guard denies such a test file at write time); WebSearch with `allowed_domains` and WebFetch by name; the assess form `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --base-ref <last reviewed boundary> --committed-only --json`; the fields `review_due`, `review_due_reason`, `next_transition.command`; the reasons `high_risk`, `passive`, `under_budget`, `already_reviewed` as a four-row table (assessment, action, reviewed boundary); `--lenses` and `--lenses-reason`; `--escalate-item <1-6> --escalate-reason "<one line>"`. Section 3 states the policy as what the parent forwards and checks; the writer's own procedure is in `lsh-work.md`.

Must not restate: the feature document (`lsh-odd-feature-tracking`); the review lifecycle after a review starts (`lsh-review-lifecycle`); the tier table and verifier rules (`lsh-verification`); Go testing technique (`go-testing`); the non-review variant.

### 2.5 `skills/lsh-review-lifecycle`

- Purpose: carries the native review contract and the rules of the user's review switch.
- Reader's question: "A review is due or was asked for (or the user wants it off): what is the exact procedure?"
- Ceiling: 2000 words, 117 lines, of which the two includes are 1725 words and 94 lines. Authored text: about 215 words beyond the frontmatter.
- Description (pinned): `Runs the native review of a change from entry to acknowledgement. Use when lsh review assess says review_due or the user asks for a review: relay review consent, choose the lenses, capture the result, apply the correction. Also when the user asks to stop or resume receipt-driven development (lsh review mode).`

| # | Section | Ids |
|---|---|---|
| 1 | `{{LSH_REVIEW_CONTRACT_BEFORE_STOP_CODES}}` | none (O24 by test) |
| 2 | one sentence: when a transition returns `stop` with a reason code, load `lsh-review-stop-codes` | none |
| 3 | `{{LSH_REVIEW_CONTRACT_AFTER_STOP_CODES}}` | none |
| 4 | `#### The review switch` | G29; G30; G31; G32; G33; G34; G35 |

Fixed elements: the two placeholders, in that order, never the stop-codes placeholder; `lsh review mode enable|disable|status`; `disabled/unmanaged`; the source value `default`. The opening sentence comes before the first include. Section 4 may be a seven-item list or fewer sentences carrying the seven anchors.

Must not restate: anything the included contract says (entry, driver, lenses, lifecycle, consent, delivery, capture); the stop-code table; the tier and verifier rules.

### 2.6 `skills/lsh-review-stop-codes`

- Purpose: carries the table of review stop reason codes and what each allows next.
- Reader's question: "The review returned `stop` with this code: what may I do now?"
- Ceiling: 718 words, 28 lines, of which the include is 691 words and 23 lines. No authored text beyond the frontmatter fits, and none is needed.
- Description (pinned): `What each stop reason code of a native review allows next. Use when a review transition returned stop with a reason code.`
- Body: `{{LSH_REVIEW_STOP_CODES}}` and nothing else. No checklist id is anchored here.

### 2.7 `skills/lsh-verification`

- Purpose: decides what is added to a writer's own checks, hands a change to the verifier, bounds corrections, and keeps formatting ahead of a review freeze.
- Reader's question: "The Risk line names an item, a feature is closing, or verification failed: what runs, with what handoff, and how many times?"
- Ceiling: 1100 words, 110 lines.
- Description (pinned): `Decides how to check a delegated change after its writer returns: risk tier, when an independent verifier runs, the verifier handoff, correction bounds, and normalization before the candidate freeze. Use when a verifier is launched, a verifier setup failed, proof cannot be obtained, a verifier hit a quota failure, or several delegated units finish together.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Tiers` | S29; S30; S32 R33; S36; S60; S34 |
| 2 | `#### Verifier handoff` | S39 R13 S62; S61 |
| 3 | `#### Corrections` | S37; S38; O22 |
| 4 | `#### When verification cannot finish` | S56; S57 R20 O20 O21; S58; S59 |
| 5 | `#### Native checking` | O16; O17; O18; O19; O23 |

Fixed elements: `lsh.review-assessment/v1`; the `risk` values `passive`, `medium`, `high` as a small table of what each adds; `--base-ref <previous> --committed-only`; `lsh review mode status`; `status: partial`; the label "Checking"; `mktemp -d`. Section 2 is the list of section 5.3 of this sheet, including the line that admits the launch: the Risk line at the start of a line of the handoff, or the Spec line for the one verifier at the end of a multi-unit feature. Section 2 may repeat the path `_shared/verify-method.md` as a list item; it is the only rule content this skill repeats.

Must not restate: the assess command and the three always-loaded facts (G6), the spot check (S35), the high-risk list, the writer's `## Verification` commands (`lsh-writer-handoff`), the review lifecycle, the verification method itself (`_shared/verify-method.md` is read by the verifier, not summarized here).

### 2.8 `skills/lsh-writer-handoff`

- Purpose: the full checklist for composing, extending and repairing a writer launch, alone or in parallel.
- Reader's question: "What goes into this handoff beyond the essentials in the rule, and what do I do when the writer or the guard asks for different surfaces?"
- Ceiling: 900 words, 95 lines, of which the include is 31 words and 5 lines.
- Description (pinned): `Checklist for the handoff to a bounded writer. Use when preparing the allowed edit surfaces of a unit, launching parallel writers, answering a writer that asks for more surfaces, repairing a rejected launch, or checking which Agent model and effort an ODD worker launch uses.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Handoff checklist` | O14 R38.invariants S33; R38.preparation |
| 2 | `#### Edit surfaces` | S49 S50; S48; S47; S52; S53; S51; S54; S55 |
| 3 | `#### Parallel writers` | R38.parallel |
| 4 | `#### Route declaration` | R38.route |
| 5 | `#### Worker models` | G36; then `{{LSH_WORKER_ASSIGNMENTS}}` |

Fixed elements: section 1 is the list of section 5.1 of this sheet, with the headings `## Allowed edit surfaces`, `## Skills to load before work`, `## Verification`, `## Known environmental failures` backticked; the report form `<command>: <observed result>`; `status: partial`; `status: interaction_required` as what a writer returns when it needs more surfaces. Section 2 may show a second, fuller example of a surfaces section in a code fence (the one-example limit applies to the rules only). Section 5 ends the file with the placeholder on its own line.

Must not restate: the mode, the no-parameter rule and the minimal launch (rule, section Writer launch) beyond one line of context; the Spec line form; test-first detail (`lsh-odd-reference`); verification tiers (`lsh-verification`); skill resolution (`lsh-skill-discovery`); what the guard's rejection message already says entry by entry.

### 2.9 `skills/lsh-skill-discovery`

- Purpose: finds the skills that apply to a request and passes their paths to subagents.
- Reader's question: "Which skills apply here, where are they, and what do I do with a subagent's `skill_resolution`?"
- Ceiling: 400 words, 40 lines.
- Description (pinned): `Resolves which skills apply to a request and passes their paths to subagents. Use when a request is skill-shaped or names a known workflow, before the first delegation of a session, or when a subagent reported skill_resolution; covers the skill registry protocol.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Finding a skill` | S68; S69 |
| 2 | `#### Passing skills to subagents` | S70; S71 |
| 3 | `#### Reading skill_resolution` | S72; S73 |

Fixed elements: `<root>/<name>/SKILL.md`; the session-start table columns Skill, Trigger, Path; `lsh skill-registry list --cwd <project>`; the roots `./skills`, `.agents/skills`, `~/.claude/skills`; `## Skills to load before work`; the five values `paths-injected`, `paths-invalid`, `fallback-registry`, `fallback-path`, `none`; the skill names `pr-review` and `chained-pr`.

Must not restate: how to create or index skills (`skill-creator`, `skill-registry`); the rest of the handoff (`lsh-writer-handoff`).

### 2.10 `skills/lsh-maintenance-workflows`

- Purpose: gives the order of steps for four situations where the usual explore, write, check sequence is not enough.
- Reader's question: "This is an unfamiliar bug, a conflict cleanup, an incident, or an upgrade or rollback: in what order, and who may act?"
- Ceiling: 300 words, 40 lines.
- Description (pinned): `Step orders for maintenance the parent runs itself. Use when planning a bugfix in an unfamiliar flow, a conflict or dependency-marker cleanup, recovery after a tooling or worktree incident, or an upgrade or rollback that a worker is not allowed to do.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Bugfix in an unfamiliar flow` | S45 |
| 2 | `#### Conflict or dependency-marker cleanup` | S46 |
| 3 | `#### After a tooling or worktree incident` | S42 |
| 4 | `#### Upgrade or rollback` | S63; S64; S65; S66; S67 |

Fixed elements: `lsh-debugging` named in section 1. Sections 1 to 3 are short numbered lists, not arrow diagrams.

Must not restate: the debugging method (`lsh-debugging`); destructive-action approval in general (rule, Approvals); the handoff format.

### 2.11 `skills/lsh-blocking-prompts`

- Purpose: relays a question that only the user can answer without changing it, and returns a valid answer once.
- Reader's question: "A tool or subagent is waiting on the user: how do I show the question and what counts as an answer?"
- Ceiling: 430 words, 45 lines.
- Description (pinned): `Relays a blocking prompt to the user without loss. Use when a tool or sub-agent returned a blocking prompt, a menu of options or a consent envelope that only the user can answer: show the whole choice envelope, validate the answer, return it once.`

| # | Section | Ids |
|---|---|---|
| 1 | `#### Show the whole envelope` | O2 O3; O4; O5 |
| 2 | `#### Route` | O6; O7 |
| 3 | `#### Validate the answer` | O8 |

Fixed elements: the term "choice envelope" with its five parts; `AskUserQuestion` as the native question tool; the ordinal aliases for option N as a closed list in backticks: the bare numeral, `la N`, `opción N`, and `first` for option 1.

Must not restate: review consent procedure (the review contract); the decision route for the parent's own questions (R7).

## 3. Term and heading sheet

### 3.1 One name per concept

| Concept | The name to use | Do not use |
|---|---|---|
| The session that reads the rules | "you" in rules and skills; "the parent" when describing it to or from a subagent | coordinator, orchestrator (except the file name and the heading `## Orchestrator`), main thread |
| The person | the user | the human |
| The operating mode | full-delegation mode (the CLI value is `full-delegation`) | "delegate everything", "always delegate" |
| Any launched agent | subagent | child, worker (kept only in the table header "ODD worker class" and in the pinned descriptions) |
| `lsh-work` | the writer | implementer, executor, bounded worker |
| `lsh-explore` | the explorer | mapper, research agent |
| `lsh-verify` | the verifier ("independent verifier" on first mention in a file) | reviewer, checker |
| `lsh-fix` | the fixer, Judgment Day only | |
| The Agent tool call | a launch | spawn, dispatch |
| The prompt of a launch | the handoff | brief, task message (that is the subagent's word for it) |
| What one writer takes | a unit: one behavior with its code, tests and docs | task (reserved for a line of `## Tasks`), work item |
| The commit that holds a unit | work-unit commit | checkpoint |
| About 400 authored changed lines | a slice | chunk, batch |
| `## Allowed edit surfaces` | the surfaces section; its lines are entries; the paths are the edit surfaces | scope list, allowed files, allowed paths |
| `lsh/tasks/<feature>.md` | the feature document | plan, task file (R27 says "the task file" once, for the file on disk), spec file |
| Engram topic `lsh/<feature>/tasks` | the mirror | backup, copy |
| `S#`, `T#`, `L#` | spec, task, log entry of the feature document | requirement id, step |
| Placeholder for the feature name | `<feature>` | `<feature-name>`, `<doc>` |
| Size | small, large; decided by the resume test | trivial, substantial, medium |
| The six items | the high-risk list; "item N"; short names 1 data, 2 security, 3 contracts, 4 concurrency, 5 delivery, 6 untested | Task Size list, risk tiers |
| The declaration | the Risk line: `Risk: item N (reason)` or `Risk: none` | risk statement, risk tag |
| The reference line | the Spec line: `Spec: lsh/tasks/<feature>.md, T2, S3-S4` | spec pointer |
| 1 batch, 3 calls, about 10k tokens | the evidence budget; a counted read or search is a lookup | exploration budget (that is the hook notice's label) |
| The assess command of section 3.4 | the assessment; its `risk` is the tier: `passive`, `medium`, `high` | risk check, review check |
| Re-running one reported command | the spot check | re-verification |
| One full-suite run after parallel units | the seam check | integration pass |
| The review run by the engine | native review; its switch is the review switch; what the switch controls is receipt-driven development | RDD, receipt mode |
| Functional proof plus adversarial review, as shown to the user | "Checking" | |
| A question only the user can answer, handed over by a tool or subagent | a blocking prompt; its content is the choice envelope | menu relay |
| A `mktemp -d` directory outside the worktree | scratch | temp copy, sandbox |
| A review transition result | a stop reason code | stop (alone) |
| What ends a turn | "ends the turn"; the list is in Finishing | stop condition, halt |
| The workflow | ODD (Organic Driven Development), named once in `lsh-odd.md`; "the steps" after that | protocol, pipeline |

### 3.2 Exact names

- Agents: `lsh-explore`, `lsh-work`, `lsh-verify`, `lsh-fix` (the judges `lsh-judge-a` and `lsh-judge-b` are launched only by the `lsh-judgment` skill and are not named in the rules).
- Generated skills: `lsh-review-lifecycle`, `lsh-review-stop-codes`, `lsh-verification`, `lsh-writer-handoff`, `lsh-skill-discovery`, `lsh-maintenance-workflows`, `lsh-blocking-prompts`, `lsh-odd-reference`, `lsh-odd-feature-tracking`.
- Other skills that may be named: `lsh-debugging`, `work-unit-commits`, `chained-pr`, `pr-review`, `go-testing`.
- Rules: `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md`.
- Subagent return values: `status: completed`, `status: partial`, `blocked`, `status: interaction_required`; `skill_resolution: paths-injected | paths-invalid | none` for the writer.

### 3.3 Headings of the two rules

`lsh-orchestrator.md`: `## Orchestrator`, `### Routing`, `### Writer launch`, `### After a writer returns`, `### Approvals`, `### Finishing`, `### Language`, `### Skills`.

`lsh-odd.md`: `## Implementation Routing`, `### Steps`, `### Task size`, `### High-risk list`, `### Evidence`, `### Resume`.

Cross-references by name: `lsh-odd.md` step 7 names "Finishing"; `lsh-orchestrator.md` names "the high-risk list" and "the steps"; skills name "the Risk line", "the Spec line", "the surfaces section".

### 3.4 Commands (the only `lsh` invocations to backtick)

- `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`
- `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --base-ref <last reviewed boundary> --committed-only --json`
- `lsh review mode enable|disable|status`, `lsh review mode status`
- `lsh orchestrator mode`
- `lsh skill-registry list --cwd <project>`
- Flags written alone: `--escalate-item <1-6> --escalate-reason "<one line>"`, `--base-ref <previous> --committed-only`, `--lenses`, `--lenses-reason`.

### 3.5 Hook notices and deny reasons: the words they share with the rules

| Message (source) | Vocabulary it shares | The rules must say |
|---|---|---|
| Full-delegation deny (`internal/guard/fulldelegation.go`) | "Full delegation mode", "`lsh-work` writer", "`## Allowed edit surfaces` section", "Only the user can change the orchestrator mode" | full-delegation mode; the writer; the surfaces section; the mode belongs to the user (S2, S4) |
| Writer admission (`internal/guard/admission.go`) | the heading; "narrow repository-relative paths or globs, one per line, until the next Markdown heading"; the example `internal/cli/**`, `README.md`; "no annotations, comma lists or absolute paths"; "notes under another heading" | the same example entries and the same three exclusions (O13) |
| Verifier admission (`internal/guard/admission.go`) | "independent verifier", "named high-risk item", "`Risk: item N`", "focused test and suite" | independent verifier; an item of the high-risk list; the Risk line starts a line (R34, R38.verification) |
| Feature-document shrink (`internal/guard/shrink.go`) | "feature document"; `## Specs`, `## Tasks`, `## Log` | the same three headings (R9, G19) |
| Delivered test (`internal/guard/testlint.go`) | "git history", `mktemp`, "scratch copy of the base", "differential checks" | the same words in G14 |
| Exploration budget (`internal/oddsignal/oddsignal.go`) | "tracked lookups", "evidence budget", "one `lsh-explore` subagent" | lookup; evidence budget; one explorer (R36, R38.mapping) |
| Context backstop (`internal/oddsignal/backstop.go`) | "delegate the next multi-step unit (its reads, edits and checks) to `lsh-work` with a short handoff; state checks stay with you" | nothing: the notice is the only statement of this behavior; the rules use "unit" and "handoff" in the same sense |
| Context tiers (`internal/oddsignal/tiers.go`) | "a bounded writer", "the feature document `## Log` and its Engram mirror", "task transition" | the writer; the mirror; task transition (G21, G27) |
| Commit slice (`internal/oddsignal/commit.go`) | "authored changed lines", "the ~400-line slice", "slice boundary in the feature document", "delivery shape" | about 400 authored changed lines; slice; slice boundaries; delivery strategy (R17, G28) |
| Review status line (`internal/oddsignal/oddsignal.go`) | "Receipt-driven development: on or off (decided by ...)" | receipt-driven development; the review switch (R40, G29 to G35) |
| Session-start open features (`internal/cli/session_features.go`) | "Open ODD features", "`lsh/<feature>/tasks`", `## Tasks`, `status:` | the same topic form and task-line word (R27, G19) |
| Session-start skill block (`internal/cli/session_hook.go`) | "`## Skills to load before work`", the table Skill, Trigger, Path | the same heading and column names (S68, S70) |

### 3.6 Wording that should change in unit U9 (not done here)

| Message | Change | Why |
|---|---|---|
| Verifier admission | "from the Task Size list in the task" becomes "from the high-risk list" | The list is no longer under Task Size and has one name. |
| Verifier admission | "run its focused test and suite inline yourself now" becomes a sentence that the writer's test and suite stand and you re-run one reported command as the spot check | In full-delegation mode the parent does not run "inline" work; the rule's word is the spot check. Pinned by `admission_test.go:280`. |
| Verifier admission | Mention, or keep deliberately silent on, the second admitted form: a Spec line naming a task of an existing feature document (the verifier at the end of a multi-unit feature, S36) | `lsh-verification` now states that form; the message says "only" for the Risk line. |
| Exploration budget | "Preparation for an already-understood authorized inline write remains exempt" becomes "Reading to compose the handoff of an understood, authorized change is not discovery" | There is no inline write in this mode. Pinned by `oddsignal_test.go:61`. |
| Full-delegation deny | "the coordinator" becomes "the parent session"; "Full delegation mode" becomes "Full-delegation mode" | One name for the reader and for the mode. |
| Writer admission | "do not ask the human to author paths or globs" becomes "do not ask the user to write paths or globs" | "the user" is the one name. |
| Context tiers | "a bounded writer" becomes "a writer (`lsh-work`)"; the labels `Context WARNING` and `Context CRITICAL` become lower-case words | Same agent named as in the backstop notice; no capital-letter emphasis. Pinned by `tiers_test.go` and `guard_signal_test.go`. |
| Commit slice | "pick the delivery shape" becomes "apply the delivery strategy" | G28 calls it the delivery strategy. |
| Delivered test deny | Ends with "Ask the user for an explicit safer plan" although the fix is to rewrite the test | The message already gives the fix; the closing sends the reader to the wrong place. |
| `_shared/persistence-contract.md` | No change if `lsh-odd.md` keeps `## Implementation Routing`; if the heading is ever renamed, this file and `internal/assets/assets_test.go:474` follow | The only external reference to a rule heading. |

## 4. The skill index of `lsh-orchestrator.md`

Nine list items under `### Skills`, in this order. Each opens with the backticked name, which is what `TestEveryGeneratedSkillIsIndexedExactlyOnce` counts, and says when to load the skill in words consistent with its description.

```markdown
- `lsh-writer-handoff`: before a launch beyond the essentials above: parallel writers, a surface request, a rejected launch, a subagent's model and effort.
- `lsh-verification`: when the Risk line names an item, a multi-unit feature closes, a verifier fails or proof is missing, or formatters must run before a review freeze.
- `lsh-review-lifecycle`: when the assessment reports `review_due`, or the user asks for a review or to stop or resume receipt-driven development.
- `lsh-review-stop-codes`: when a review transition returns `stop` with a reason code.
- `lsh-blocking-prompts`: when a tool or subagent returns a question, menu or consent request only the user can answer.
- `lsh-skill-discovery`: before the first delegation of a session, for a request that names a workflow, or on an unexpected `skill_resolution`.
- `lsh-maintenance-workflows`: for a bugfix in an unfamiliar flow, a conflict or dependency-marker cleanup, an incident, or an upgrade or rollback.
- `lsh-odd-reference`: for research, a premise challenge, the test-first policy, or review of a work-unit commit.
- `lsh-odd-feature-tracking`: when a task is large, a spec changes, or a feature is resumed, paused or delivered.
```

Consequence for the workspace-scope delivery: all nine bodies are appended to the orchestrator section, in this order, and none to the routing section.

## 5. Cross-file contracts

What each handoff must contain so that the rewritten agents get what they expect, and what comes back. `lsh-writer-handoff` section 1 states 5.1; `lsh-verification` section 2 states 5.3; the rule states only the essentials marked "rule".

### 5.1 Writer (`lsh-work`)

The writer knows only the handoff, reads no persistent memory, and cannot delegate or touch git state.

| Part of the handoff | Form | Expected by |
|---|---|---|
| Objective and acceptance criteria (rule) | prose for one unit; the user's exact strings, messages and commands quoted, not translated | opening of `lsh-work.md` |
| Specification (rule) | the Spec line naming the feature document, the task and its specs, plus "read to `## Log`, report the `S#` covered"; without a document, the user's request verbatim | step 2 of "Before you edit": `## Specs` outranks the handoff |
| `## Allowed edit surfaces` (rule) | one repository-relative path or narrow glob per line, nothing else, until the next heading; untracked targets and directories for new files listed | "Edit surfaces"; the guard denies the launch without it |
| `## Skills to load before work` | exact `SKILL.md` paths, already resolved | step 1; an unreadable path returns `blocked` with `skill_resolution: paths-invalid` |
| `## Verification` | each command exactly as it must be run, including the runner for the focused test and the suite and any broad command you authorize | run one at a time in the foreground, reported as `<exact command>: <observed result>` |
| `## Known environmental failures` | exact test names or command lines that already fail on the base; omit the heading when there are none | those failures do not block; any other failing required command means `status: partial` |
| Helpers and invariants | the existing functions the unit must call for shared state and what they keep | "Implementing", shared state |
| Prior context | decisions already made, the base commit when it is not `HEAD`, the Engram project name when memory may be saved | `lsh guard floor` compares against the starting commit; `mem_save` runs only with a project you pass |
| Language contract | artifacts in English unless the user asked otherwise | S27 |

Comes back: one block with `status`, `summary` (which `S#` it covers and which it could not), `files_changed`, `tdd_evidence` (RED, GREEN, preserve and refactor), `validation` (each command with its observed result), `risks` (findings, scope cuts, scratch paths outside the worktree for you to remove), `review_focus`, `skill_resolution`, and `interaction_required` (question, reason, a closed list of options, the unblock response) when it stopped for a decision or for more surfaces.

What you do with it: check the diff against the surfaces; re-run one command from `validation` (the spot check); run the assessment; write the Risk line yourself from the diff, `risks` and `review_focus` (the writer's block has no Risk line of its own); remove the scratch paths it lists; answer `interaction_required` by continuing the same writer with a full replacement surfaces section.

### 5.2 Explorer (`lsh-explore`)

| Part of the handoff | Form |
|---|---|
| The question and the scope to map | what you need in order to decide or route, as questions |
| Feature document | its path when one exists; the explorer reads to `## Log` |
| Web work | only inside permissions already granted |

It has no shell and makes no change. Comes back: at most about 2k tokens: findings with `path:line` or URL and passage, relationships, remaining uncertainty including missing inputs. You spot-check once and do not reread what it mapped.

### 5.3 Verifier (`lsh-verify`)

| Part of the handoff | Form | Expected by |
|---|---|---|
| The admitting line | the Risk line (`Risk: item N (reason)` with the real number) at the start of a line; or, for the one verifier at the end of a multi-unit feature, the Spec line naming a task of the existing feature document | `internal/guard/admission.go` denies the launch otherwise |
| Specification | the whole feature document by path (the verifier reads all of it, log included), or the user's request verbatim | `verify-method.md`, "Feature document" |
| Commits | baseline commit and candidate commit | "Setup", step 2 |
| Baseline copy | the path of a copy of the baseline you made in scratch outside the worktree (the verifier may not use git worktrees or stashes) | "Scratch"; invariant B of the method |
| Authorized commands | the exact test, build, lint and spec-example commands it may run, unaltered; for a reported failure, the user's command, error text, versions and configuration verbatim | "Limits"; "Evidence by change kind" |
| Change kind | external tool or environment, prompt or contract text, fix for a reported failure, or other code | "Evidence by change kind" |
| Method | the path `<installed skills directory>/_shared/verify-method.md` | "Method": it reads the file before judging |
| Expected outputs | any file the commands legitimately create outside scratch | "Limits": anything else is a blocker |
| Not included | your conclusion or hypothesis about correctness, and the writer's rationale as fact | S39 |

Comes back: at most about 2k tokens: a verdict per `S#` or spec item (`met`, `unmet`, `not implemented`, `out of scope`, or `unverified` with its reason), gap class and severity where not met, the exact commands with exit codes, blockers as `path:line`, advisories with reproduction, unverified items with the missing command, every scratch path; probe tests follow the report.

What you do with it: check each finding before routing a fix (S38); one correction batch and one recheck limited to the blockers (S37); pass returned probes to the writer as regression tests and commit them only when a commit is authorized; remove the scratch paths.

### 5.4 Fixer (`lsh-fix`)

Launched only by the `lsh-judgment` skill with its five-section dispatch. The rules name the agent and the no-parameter rule and say nothing else about it. Its launch is also subject to writer admission, so its dispatch ends with a surfaces section.

## 6. Open questions for the owner

1. **The 700-word ceiling of `lsh-orchestrator.md`.** It now carries 44 ids and a nine-line index of 178 words, which leaves about 520 words for the other seven sections. S10 to S12 already moved to step 1 of `lsh-odd.md` to make room, and the per-section budgets of 2.1 add up to 695, with no slack. Recommendation: keep 700 as the target for U6; if the first draft cannot hold the Finishing list (S15, S18) and the index together, raise the row to at most 760 instead of cutting eval-backed text or shortening the index below its trigger situations.
2. **Who writes the Risk line.** `lsh-work` returns `risks` and `review_focus` but no Risk line, while the eval stubs return one from the writer and the guard reads it in the verifier handoff. Recommendation: the parent owns it (closing report and verifier handoff), as section 5.1 says; adding a `risk:` field to the writer's return is a separate change to weigh with U11.
3. **Six dropped ids** (S1, S21, O25, R37, R38.backstop, G17; section 1.1). Recommendation: approve all six. R38.backstop relies on the notice staying complete by itself, which U9 must preserve.
4. **All nine skills indexed in `lsh-orchestrator.md`.** `lsh-odd.md` loses its two pointers (R39, R41 become test-covered) and may only mention the two ODD skills in mid-sentence; in the workspace scope every skill body follows the orchestrator section. Recommendation: accept; it is what the plan's "one compact skill index" asks for.
5. **Baseline copy for the verifier.** `lsh-verify` and `verify-method.md` expect "the baseline copy the parent named"; spec S39 lists only the baseline commit. Recommendation: `lsh-verification` tells the parent to make the copy in scratch (for example with `git archive`) and to name both the commit and the path, as in section 5.3.
