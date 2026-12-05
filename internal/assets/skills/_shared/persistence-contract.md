# Persistence contract

Read this when work may have to survive a lost session, or when you hand a tracked unit to a worker. It says what is written and when. Paths, names and Engram call details are in `engram-convention.md`; the feature document format is in `## Implementation Routing`, which wins where the two differ.

## What gets written

- Small work leaves no durable artifact: the reply is the record. Read-only work creates no planning artifact.
- Substantial work gets a feature document before the first source write, and its mirror in Engram. The document records the objective, scope, constraints, task IDs, acceptance checks, progress and the next step.
- The document and the mirror are recovery copies. Neither approves anything, and a ticked task box records progress, not review authority.

## Writing safely

- Read the document, merge your change, then write the complete document. Claim that a write succeeded only after you read it back.
- Read each write back with the normal read tool, because the two writes are not atomic. Comparison or reconciliation scripts and gates add nothing the readback does not give, so do not author them.
- After a partial or failed sync, check which writes already applied and continue from that state. Replaying an applied write duplicates it.
- The document is the source of truth. A mirror that differs from the document you just wrote is refreshed from it; it never blocks work.
- Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close. Notes and evidence added in between go to the document only and reach the mirror at the next refresh. This keeps mirror writes cheap and the history readable.
- If Engram is unavailable, keep the local document, mark the mirror pending and carry on with any independent safe work.
- If a local write looks unsafe, keep what is already there and report the problem.
- On resume, fetch the full observation (search results are truncated), read the document, and reconcile the two before changing either. Keep conflicts and historical user data.

## Delegated work

- Hand the worker four things: the `## Allowed edit surfaces`, the document locator, the applicable test-first policy and runner from `## Implementation Routing`, and the exact verification commands.
- Skills reach the worker through the `## Skills to load before work` section; `skill-resolver.md` says how to fill it.
- The worker reads the document first, stays inside the surfaces it was given and reports the checks it ran. It may save a significant discovery to memory when the parent gave it a validated project.
- The worker leaves the parent's Engram session open; closing it belongs to the parent.
- The parent reconciles the document after each task transition.

## Boundaries

- End each turn with a text handoff. A memory tool result is bookkeeping, not a reply.
- Research stays in the conversation unless the user asks to persist it. Report a write that failed.
- Native review is a separate process: this contract neither starts it nor replaces it.
