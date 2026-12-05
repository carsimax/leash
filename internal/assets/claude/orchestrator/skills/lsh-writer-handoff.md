---
name: lsh-writer-handoff
description: "Trigger: handing a unit to a bounded lsh-work writer or launching one, preparing Allowed edit surfaces, adjudicating an edit-surface request, or choosing the Agent model and effort of an ODD worker."
---

## Writer handoff and launch

<!-- b:O14 -->Hand off by reference, not by paraphrase. Name the feature document, the task and its specs (`Spec: lsh/tasks/<feature>.md, T2, S3-S4`), tell the writer to read until `## Log`, and ask which `S#` it covered. Without a feature document, include the user's request verbatim. Write the handoff in English; keep the user's exact quotes, UI copy, error messages, filenames and commands in their original language, and do not translate, condense or paraphrase the requirements, because the writer and the verifier judge the result against those exact strings.

Launch checklist:

- Pass the resolved skill paths under `## Skills to load before work`; the child reads them first.
- Match the child to the work. A read-only explorer gets no shell work. When no qualified writer exists, report the capability gap and leave the work undone, because doing it yourself breaks the mode.
- Every launch carries `## Allowed edit surfaces`, the test-first policy with its runner, the exact `## Verification` commands and, when any exist, `## Known environmental failures`.
- Name the existing helpers the writer must reuse for shared state and the invariants they keep (ordering, uniqueness, validation, normalization). Units built in parallel cannot see each other.
- Forward the differential check of the test-first policy (PRESERVE) to the writer.
- Model and effort come from the agent's frontmatter; a launch passes neither.
- You own git. Writers never commit, push, or run repository-wide formatters, generators or installs.
- Independent units with disjoint edit surfaces launch together in one turn. Units that need the same file run one at a time or in isolated worktrees. Continue a writer that is making progress instead of launching a new one for each fix.

## Allowed edit surfaces

<!-- b:S47 -->A bounded writer refuses to write outside the exact allowed edit surfaces and stops for interaction when they are missing. The parent owns that input. When the writer needs more, it reports exact candidate paths with reasons, never widens it on its own, and waits for the parent-issued declaration.

<!-- b:S48 -->Every new writer launch carries the section (a continuation inherits it); after a rejected launch, repair what the rejection names once, never relaunch the same prompt unchanged.

<!-- b:S49 -->Derive the surface from the task and pass it under the heading `## Allowed edit surfaces`:

- exact repository-relative paths or narrow globs, one per line; never `.`, a bare repository root, or an absolute path
- a path that contains whitespace goes in whole-entry backticks
- pre-existing untracked targets the writer may write, listed explicitly
- the directories where new files are authorized, when the task requires new files
- nothing beyond the delegated task — a surface wider than the task is the same defect as no surface at all.

<!-- b:S50 -->The section ends at the next heading and every non-empty line in it must be a valid entry, so put prose under a later heading.

<!-- b:S51 -->If the surface genuinely cannot be derived, do not launch the writer, and do not ask the human to author paths. Derive the candidate list from the task and present that enumerated list as an approve/decline choice under the Lossless Blocking Prompts rules.

<!-- b:S52 -->Adjudicate a writer's edit-surface request yourself first: add a necessary path to its declaration without asking the human when it serves the objective already authorized in the same repository, after you have checked ownership, preservation of existing work, risk, and concurrency with other writers and units. An optional or cosmetic refactor is not that necessary path, and an unresolved overlap or ownership conflict blocks the addition. Investigate a technical uncertainty about the route inside the authorized work; it is not a human question by itself.

<!-- b:S53 -->Only a real new objective or product scope, an unapproved repository, private material, a destructive or otherwise prohibited operation, missing consent, a denied action, or an exhausted limit goes to the human, under the existing protocols, with the writer's candidate paths shown losslessly.

<!-- b:S54 -->A continuation continues the same writer, and the section you pass replaces the inherited one rather than adding to it: carry every still-needed path, including the unchanged ones, and the concise reason for the addition. Dropping a needed path is the same defect as no surface. An extension never widens to a repository-wide surface or resets a budget.

<!-- b:S55 -->A surface entry never substitutes for repository or worktree authority and never authorizes an operation the rules prohibit.

### Claude ODD worker assignments

<!-- b:G36 -->Launch `lsh-explore`, `lsh-work`, `lsh-verify` and `lsh-fix` without Agent `model` or `effort` parameters, because a per-invocation value overrides the agent's frontmatter. The frontmatter of each agent pins its `model` and `effort` from the `lsh` model assignments; the table below only shows those installed values.

{{LSH_WORKER_ASSIGNMENTS}}
