---
name: lsh-maintenance-workflows
description: "Step orders for maintenance the parent runs itself. Use when planning a bugfix in an unfamiliar flow, a conflict or dependency-marker cleanup, recovery after a tooling or worktree incident, or an upgrade or rollback that a worker is not allowed to do."
---

These step orders put root cause, diagnosis and ownership ahead of any change.

#### Bugfix in an unfamiliar flow

1. Check git state and clarify the request.
2. Load `lsh-debugging`.
3. An explorer maps the flow while you log hypotheses and confirm the root cause.
4. A writer makes the authorized fix and tests; run a focused check and report.<!-- b:S45 -->

#### Conflict or dependency-marker cleanup

1. Reproduce and inspect the conflict.
2. Launch a writer to resolve it inside the active scope.
3. Check that no markers remain, package and lock files agree, and the tree is clean.<!-- b:S46 -->

#### After a tooling or worktree incident

1. Stop all writes.
2. Capture git status.
3. Diagnose the affected repositories and worktrees without edits.
4. Launch a writer to apply only the recovery steps the diagnosis confirmed.<!-- b:S42 -->

#### Upgrade or rollback

- Only you act, because a subagent cannot authorize data loss, and only after the user explicitly approves the operation and its exact scope, with ownership and preservation established.<!-- b:S63 -->
- Broad feature authorization is not destructive authority, and a denial is not routed through another subagent.<!-- b:S64 -->
- An upgrade needs a validated backup, migration validation and a recovery path.<!-- b:S65 -->
- A rollback keeps unrelated edits, even in the same file, and removes only helpers proven to be created by the task; use no blanket restore, reset or clean, because other work shares the tree.<!-- b:S66 -->
- Ambiguous ownership, a denial or a missing prerequisite means do not proceed; this route is guidance, not authorization.<!-- b:S67 -->
