# Engram convention for feature documents

Read this when you create, update or recover a tracked feature document and its Engram mirror. It covers naming, mirroring, readback and recovery. When to persist is decided by `persistence-contract.md`, not here.

## Names

- Local document: `lsh/tasks/{feature-name}.md`.
- Mirror: Engram topic key `lsh/{feature-name}/tasks`, project-scoped, holding the full document and a repository-relative locator.
- Choose a stable, filename-safe feature name that no other feature's document uses, because a write replaces what is there.

## Writing

- A `mem_save` with the same `topic_key`, project and scope overwrites the earlier observation. Read before you update, and keep the progress you did not touch.
- Use `mem_update` when you already know the observation ID.
- Pass `capture_prompt: false` on a mirror write where the tool supports the field, and omit the field where it does not. A save the user asks for keeps the default.
- Keep secrets and user data out of a mirror.
- After each verified task transition, update the document and the mirror and read both back: they are separate writes and can diverge. Report a failed mirror write as failed.

## Recovery

- Resume in this order: session context, `mem_search` by project and feature, `mem_get_observation`, the local file, then reconcile. A search preview is truncated, so fetch the full observation before you rely on it. If an edit cannot be reconciled, keep both sides and ask the user about that conflict only.
- If Engram is unavailable, mark the mirror pending and sync it later. A stale mirror does not outrank the code or the tests.

## Memory review

At session start, or before architecture-sensitive work, call `mem_review` with action `list` when the tool exists; when it does not, skip this without comment. An `active` memory is usable. A `needs_review` memory may be stale: surface it and check it against the repository. Leave `mark_reviewed` to the user, who decides when a memory counts as reviewed.
