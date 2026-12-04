# Persistence contract for organic work

Read this when work may need to survive a lost session, or when you hand a unit to a worker. It decides what is written, where, and when. Where the document and its mirror live is in `engram-convention.md`.

## Small and substantial work

- Small work leaves no durable artifact. The reply is the record.
- Substantial work gets a task document before the first source write, plus its mirror in Engram.
  - The document records the objective, scope, constraints, task IDs, acceptance checks, progress and the next step.
  - Read-only work creates no planning artifact.
  - The document and the mirror are recovery copies. Neither one approves anything.
- Read each write back with the normal read tool, because the two writes are not atomic. Comparison or reconciliation scripts and gates add nothing the readback does not give, so do not author them.
- After a partial or failed sync, check which writes already applied and continue from that state. Replaying an applied write duplicates it.
- The document is the source of truth. A mirror that differs from the document you just wrote is refreshed from it; it never blocks work.
- Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close. Notes and evidence added in between go to the document only and reach the mirror at the next refresh. This keeps the mirror cheap to write and its history readable.
- If Engram is unavailable, keep the local document, mark the mirror pending and carry on with any independent safe work.
- If a local write looks unsafe, keep what is already there and report the problem.
- On resume, fetch the full observation (search results are truncated), read the document, and reconcile the two before changing either. Keep conflicts and historical user data.

## Delegated work

- The parent hands the worker:
  - the allowed edit surfaces;
  - the document locator;
  - the applicable test-first policy and runner from `## Implementation Routing`;
  - the exact verification commands.
- The worker reads the document first and stays inside the surfaces it was given. It reports the checks it ran, and it may save a significant discovery to memory.
- The parent reconciles the document after each task transition. A ticked task box records progress; it is not review authority.
- Skills reach the worker through the `## Skills to load before work` section (see `skill-resolver.md`).

## Safe writes and response order

- Read the document, merge your change, then write the complete document. Say a write succeeded only after reading it back.
- End each turn with a text handoff. A memory tool result is bookkeeping and is not a reply.
- A worker leaves the parent's session open; closing it belongs to the parent.
- Research stays in the conversation unless the user asks to persist it. If a write fails, say so.
- Native review is a separate process from persistence; this contract neither starts nor replaces it.
