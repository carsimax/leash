---
name: lsh-odd-feature-tracking
description: "Keeps the feature document of a large implementation. Use when a large implementation needs its feature document under lsh/tasks and its Engram mirror, before the first writer (edge probe, cold read, check that every spec has a task with a runnable check), when an accepted change updates intent, when an interrupted feature is resumed or stops with a Handoff in the Log, or when delivery is planned."
---

This skill keeps the feature document of a large implementation correct from creation to delivery, so any session or subagent can rebuild the work from it.

#### The feature document

A feature has one document, `lsh/tasks/<feature>.md`, and one mirror under the Engram topic `lsh/<feature>/tasks` in the current project, holding the whole current document and its repository-relative locator; keep no second plan file or topic, because two plans drift apart.<!-- b:G19 --> Give the feature a descriptive, filename-safe name, reuse it throughout, and never overwrite another feature's document.

The order is fixed, stable content first, so a subagent can stop reading at `## Log`:

```markdown
# <feature title>
Objective: <one line>. Branch: <name>. Delivery: ask-on-risk. Runner: <test command>.

## Specs
- S1: <scope, acceptance criteria, checks; the user's words quoted verbatim>

## Tasks
- T1 [S1] lsh-work — status: open — <commit, or RED/GREEN evidence>

## Log
- L1: <the user's original request, verbatim>
```

- `## Specs` numbers `S1` to `Sn`. Quote the user's strings, error messages, commands and examples verbatim in the user's language, add nothing the user did not ask for, and mark assumptions as such, because a paraphrased spec loses requirements.
- `## Tasks` has one line per `T#`: id, linked `S#`, route (the writer), `status:` and the status, then the commit or the RED and GREEN evidence. The session-start hook lists a feature as open from the first task whose `status:` is neither done nor dropped, so keep that word and the dash after the status.
- `## Log` comes last. `L1` is the original request verbatim; later user corrections are logged verbatim with their date, and analysis, reasons for accepted changes, evidence, progress and the next step are appended briefly.

A requirement change appends its verbatim log entry, rewrites only the affected `S#` and reopens only its linked task.<!-- b:R10 -->

#### Before the first writer

Run these checks before any writer starts, because a gap is cheaper to fix in the document than in a diff. They never stall authorized work: in one turn, send one batched clarification, launch the cold read and start writers for tasks no answer can change.

- Edge probe: from the eight edge categories (boundary, adjacency, empty, encoding, ordering, precision, idempotency, concurrency), keep those relevant to each spec's input and ask the open ones in that clarification. Never add them as requirements yourself, since edges are the user's decisions; log each answer verbatim in `## Log` before rewriting an `S#`, and log a dismissed edge with its reason.<!-- b:G24 -->
- Cold read: launch one fresh `lsh-explore` with the document path, to read it as a builder who cannot question its author, returning, ranked, only the questions where a wrong guess would matter, or say nothing important is left. Settle minor ones with a logged `L#` default; only a question whose wrong guess would block a task joins the clarification.<!-- b:G25 -->
- Plan check: every `S#` is linked by a task, every task names a runnable check (a test name or a command), and tasks planned in parallel declare disjoint edit surfaces and share no state (files, generated goldens, helpers). Fix gaps before the launch.<!-- b:G26 -->

Before implementing or resuming, read the file and the full mirror observation, reconcile them, and pass the writer the locator, the task ids and their linked `S#`, because the writer trusts what the handoff names.<!-- b:G23 -->

#### While implementing

An accepted change, from the user, a review or a verification, updates only what it affects: the log entry, the affected `S#` and its task, adding new tasks or reopening invalidated ones with a reason. Completed and unrelated work stays. A finding alone never widens the scope, so business scope changes go to the user, and a checked box grants no approval and no review receipt.<!-- b:G20 -->

Check a task off only after its outcome and checks were observed, recording failed, skipped or pending checks as they are. The file and the mirror are two writes, not atomic:<!-- b:G21 --><!-- b:R16 -->

- Read both back with the normal read tool, with no reconciliation script; after a partial sync, continue from whichever write applied without replaying it.
- The file wins: a differing mirror is refreshed from it and never blocks work.
- Refresh the mirror and the todo list at each task transition (started, finished, blocked, reopened, dropped), on a material plan change and at close; log entries in between go to the file only.
- With Engram unavailable, mark the mirror pending, claim no sync, keep working and resynchronize later; with the file unwritable, keep the existing state and report it.
- Edits that cannot be reconciled are both kept, and you ask the user only about the real conflict.

A tracked task may end a turn pending only while launched work is running or at a stop listed in Finishing of `lsh-orchestrator.md`. A failure with no permitted route is recorded on its task as incomplete, and independent tasks go on.<!-- b:R23 -->

About 400 authored changed lines per slice is a planning heuristic, not a cap, gate, stop or forced split. When the right solution is larger, say briefly why and continue; never save lines by stripping whitespace or comments, dropping tests, minifying, adding abstractions or splitting artificially, and forward the same wording to writers. The delivery budget reads the whole branch, not this per-slice figure, and existing pull-request size gates stay. A line limit from the user is a ceiling, not an exact count.<!-- b:G18 -->

#### Pausing and resuming

When a session stops with a tracked feature unfinished, append one log entry named `Handoff`: done (task ids and commits), pending (task ids), the next action as a runnable step, and gotchas (decisions with reasons, blockers, uncommitted state); then refresh the mirror. Task statuses stay as they are (no paused status): the next session starts from this entry.<!-- b:G27 -->

To resume, make the calls named in Resume of `lsh-odd.md`. Never take the active work from the newest memory, which is often another feature; reconcile requirements, code and proof before the next unfinished task, keep pending mirrors and conflicting edits, and start from the latest `Handoff` entry.<!-- b:G22 -->

#### Delivery

At creation, forecast the authored changed lines (additions plus deletions, generated files excluded) from the tasks, then keep a running count from the work-unit commits. A feature has one delivery strategy, in its header: `ask-on-risk` (default), `auto-chain`, `single-pr` or `exception-ok`. Past about 400 lines, apply it only when the user asks to publish, never before a local work-unit commit: `ask-on-risk` asks once for the chain strategy, `stacked-to-main` or `feature-branch-chain`, and `auto-chain` asks only for a missing one and slices on its own. Keep both choices and record the slice boundaries (which commits each pull request holds) in the document. Resolve the `work-unit-commits` and `chained-pr` skills by registry name, never by a fixed path.<!-- b:G28 -->
