# Engram convention (reference)

Reference documentation, read by path. It decides how task documents are named, mirrored in Engram, read back and recovered. It does not tell you when to persist; `persistence-contract.md` does.

The memory calls that matter most (`mem_search`, `mem_save`, `mem_get_observation`) belong in the contract of the skill that calls them. A search preview is a truncated view, so fetch the full observation before relying on it.

## ODD task naming and recovery

- Local document: `lsh/tasks/{feature-name}.md`.
- Mirror: topic key `lsh/{feature-name}/tasks`, project-scoped, holding the full document and a repository-relative locator.
- Use stable, filename-safe feature names, and pick a name that does not collide with another feature's document, because a write replaces what is there.
- Read both writes back. They are separate operations and can diverge.
- Resume in this order: session context, search by project and feature, `mem_get_observation`, the local file, then reconcile. If an edit cannot be reconciled, keep both sides and ask only about the conflict.
- If Engram is unavailable, mark the mirror pending and resync later. A stale mirror does not outrank the code or the tests.
- Memory lifecycle:
  - At session start, or before architecture-sensitive work, call `mem_review` with action `list` when the tool exists; skip it quietly when it does not.
  - `active` memories are usable. `needs_review` memories are stale: surface them and verify them against the repository.
  - A human decides when a memory counts as reviewed, so do not call `mark_reviewed` on your own.

## Writing and updating

- A save with the same `topic_key`, project and scope overwrites the earlier observation (an upsert). Read before you update and keep progress you did not touch.
- Use `mem_update` when you already know the observation ID.
- Mirror writes pass `capture_prompt: false` where the tool supports it, and omit the field where it does not. Saves a human asks for keep the default.
- Keep secrets and user data out of a mirror.
- After each verified task transition, update the document and the mirror and read both back. Report a failed mirror write as failed.
