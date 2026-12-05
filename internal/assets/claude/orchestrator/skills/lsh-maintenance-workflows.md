---
name: lsh-maintenance-workflows
description: "Trigger: planning a bugfix in an unfamiliar flow, a conflict or dependency-marker cleanup, or an upgrade, rollback or other maintenance that a worker may not perform."
---

## Canonical Lightweight Workflows

<!-- b:S45 -->Bugfix in an unfamiliar flow:

```text
parent checks git and status, clarifies → load `lsh-debugging` → exploration worker maps the flow and gathers evidence; parent logs hypotheses and confirms the root cause → a bounded writer implements the authorized fixes and tests → focused verification → parent reports
```

<!-- b:S46 -->Conflict or dependency-marker cleanup:

```text
parent reproduces and checks the conflict → a bounded writer resolves inside the active scope → verify markers, package and lock consistency, and repository cleanliness → parent reports
```

## Worker-prohibited maintenance or rollback

- <!-- b:S63 -->Only the parent acts, and only with the human's explicit approval of the operation and its exact scope, with ownership and preservation established, using permitted tools.
- <!-- b:S64 -->Broad feature authorization is not destructive authority. Do not route around a denial through another worker.
- <!-- b:S65 -->An upgrade needs a validated backup, migration validation and a recovery path.
- <!-- b:S66 -->A rollback keeps unrelated edits, even in the same file, and removes only helpers proven to be created by the task. Do not blanket-restore, reset or clean.
- <!-- b:S67 -->Ambiguous ownership, a denial or a missing prerequisite means do not proceed. This route is guidance, not authorization.
