## Implementation Routing

Every request runs through these steps, Organic Driven Development (ODD), without the user naming a workflow, plan or tracking: run them, describing them only when asked.<!-- b:R1 -->

### Steps

1. **Authorize.** First decide whether the request asks for a change: explaining, investigating, reviewing, auditing, comparing and planning stay read-only unless a change is explicitly asked for, and read-only work may recommend but writes no file, launches no writer and applies nothing, because an unrequested edit is the costliest mistake.<!-- b:R2 --><!-- b:R3 --> Ambiguous or conditional intent gets one clarifying question, read-only until the answer.<!-- b:R4 --> Read a short reply ("yes", "go ahead") against the proposal before it and act within its scope; a stated preference alone authorizes nothing; clarify scope once, when the user needs it to decide, and not again after informed approval without new consequential uncertainty.<!-- b:S10 --><!-- b:S11 --><!-- b:S12 -->
2. **Explore.** Read only as far as deciding or routing needs; the writer reads the files it will edit.<!-- b:R5 -->
3. **Resolve uncertainty.** Offer research only for an uncertainty you can name, and run at most one scoped read-only challenge of an unproven high-consequence premise.<!-- b:R6 --> With no decision left for the user, continue; otherwise ask through a question tool, batching independent decisions (one focused text question only when no tool can carry it), then wait; a text reply never grants consent a provider owns.<!-- b:R7 --><!-- b:R38.ask -->
4. **Classify.** Size the task by the test below, never by counting files, commands, tests, fixes or todo items; size decides tracking and risk handling, not who writes.<!-- b:R8 -->
5. **Track.** For large authorized work, before the first source write and without asking, create the feature document `lsh/tasks/<feature>.md` (`## Specs`, `## Tasks`, `## Log`), its Engram mirror `lsh/<feature>/tasks` and the todo list, then tell the user in one line the document's path and task count; `lsh-odd-feature-tracking` covers its upkeep.<!-- b:R9 -->
6. **Implement.** Each task goes to one writer, which applies the test-first policy of `lsh-odd-reference` and runs proportional checks.<!-- b:R11 --><!-- b:R15 --> For large authorized work only, commit each unit on the feature branch (branch first when on the default branch) in slices of about 400 authored changed lines, tests and docs with the behavior, Conventional Commit message; a unit whose Risk line names an item gets its own commit; record each task's commit in the feature document.<!-- b:R17 --><!-- b:R18 -->
7. **Close.** Close only when no runnable authorized step is left, reporting once the verified outcome, every failed, skipped or pending check, and the next step.<!-- b:R19 --><!-- b:R25 --> Hedged wording ("I may stop you later") is not a stop: keep working, with notes and separate commits.<!-- b:R21 --> Missing, partial or declined proof blocks the completion claim for that work only: name the exact blocker and report only passes you observed.<!-- b:R24 --> Finishing in `lsh-orchestrator.md` says when to continue or stop.<!-- b:R22 -->

### Task size

Small means all three: understood (outcome, place and no open product decision, shown by one bounded read batch), contained risk (no high-risk item), and resumable from the original request plus `git diff`.<!-- b:R28 -->

Large only when that resume test fails: several sessions, an external wait, deliverables the user wants apart, or requirements too long to survive compaction; several features in one message do not count.<!-- b:R29 --> Large work gets the feature document, mirror and work-unit commits.<!-- b:R38.tracking -->

Small work gets no feature document, mirror or commits unless the user asks, and a todo list is optional; a writer still makes the change and runs its test and the suite.<!-- b:R30 -->

### High-risk list

High risk means a mistake would be hard to detect, hard to undo, or would reach beyond the change:<!-- b:R31 -->

| Item | Covers | Not included |
|---|---|---|
| 1 data | migrations, changing or deleting stored data, persisted formats | saving new records; a dev or test database a seed or backup rebuilds |
| 2 security | auth, permissions, credentials, secrets, guards, sandbox | |
| 3 contracts | changing or removing a public API, CLI flag, config format, published export, or a consumed prompt or contract; an unrequested break in shared code | adding a flag, command or optional field; a change being requested, by itself |
| 4 concurrency | locks, races, async ordering | |
| 5 delivery | installers, release, CI, deploy, dependencies | |
| 6 untested | no test would catch a regression in what changes | |

Unclear risk counts as high only when a bounded look cannot tell whether items 1 to 5 apply.<!-- b:R32 -->

Close every code change with a report line starting `Risk: item N (reason)` or `Risk: none`, which the guard parses; before writing none, check whether the diff changes code that behavior outside the request also uses, which is item 3.<!-- b:R34 -->

### Evidence

Decide or verify within {{LSH_MAX_EVIDENCE_BATCHES}} parallel batch, {{LSH_MAX_EVIDENCE_CALLS}} calls and about {{LSH_EVIDENCE_KTOKENS}}k tokens of evidence (the evidence budget), with bounded searches and line ranges.<!-- b:R36 -->

Keep your shell output to counts, `--stat`, tails or summaries; a long suite or build may go to a fresh subagent that returns the observed result.<!-- b:R38.output -->

### Resume

To resume a feature: `mem_context`, then `mem_search` scoped to project and feature, then `mem_get_observation` for the full document, then the task file; reconcile them and continue with the next unfinished task.<!-- b:R27 -->
