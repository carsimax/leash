---
name: lsh-writer-handoff
description: "Checklist for the handoff to a bounded writer. Use when preparing the allowed edit surfaces of a unit, launching parallel writers, answering a writer that asks for more surfaces, repairing a rejected launch, or checking which Agent model and effort an ODD worker launch uses."
---

A writer knows only its handoff, so this checklist makes each launch complete enough for the guard to admit it and for the writer to finish without guessing.

#### Handoff checklist

Beyond the essentials of the rule's Writer launch section, a handoff carries:

- Language: English, with the user's quotes, UI copy, error messages, filenames and commands copied untranslated, because the writer and the verifier judge against those exact strings.
- Skills: the resolved `SKILL.md` paths under `## Skills to load before work`, which the writer reads first.
- Fit: the subagent that matches the work; the explorer has no shell.
- Surfaces: `## Allowed edit surfaces`, derived as under Edit surfaces.
- Test-first: the policy with the exact runner for the focused test and the suite, and the preserve differential check for existing commands that share changed code.
- Commands: under `## Verification`, each command exactly as it must run; the writer runs each in the foreground and reports `<command>: <observed result>`. Under `## Known environmental failures`, only when some exist, the tests or commands that already fail on the base; any other failing required command means `status: partial`.<!-- b:S33 -->
- Helpers and invariants: the existing functions the unit must call for shared state and the invariants they keep (ordering, uniqueness, validation, normalization), because parallel units cannot see each other.<!-- b:R38.invariants -->
- Prior context: decisions made, the base commit when it is not `HEAD`, the Engram project name when the writer may save memory.
- Git stays yours: the writer never commits, pushes, or runs a repository-wide formatter, generator or install. A writer making progress is continued for the next fix, not replaced.<!-- b:O14 -->

Reading that prepares a write, broad research and context compression go into the handoff or to an explorer, because your context is for orchestration.<!-- b:R38.preparation -->

The writer returns one block, in this order: `status`; `summary` (which `S#` it covers and which it could not); `files_changed`; `tdd_evidence` (RED, GREEN, preserve and refactor); `validation` (each command with its observed result); `risks` (findings, scope cuts, scratch paths outside the worktree); `review_focus`; `skill_resolution`; and, when it stopped for a decision or for more surfaces, `interaction_required` with the question, the reason, a closed list of options and the unblock response.

The block has no Risk line: write it yourself from the diff, `risks` and `review_focus`. Check the diff against the surfaces and remove the scratch paths it lists.

#### Edit surfaces

- Derive the surface from the task: exact repository-relative paths or narrow globs, never `.`, the repository root or an absolute path; a path with spaces in whole-entry backticks; pre-existing untracked targets, and directories for new files when the task needs them; nothing wider than the task, which is the same defect as no surface.<!-- b:S49 --> The section ends at the next heading and every non-empty line in it must be an entry, so notes go under a later heading.<!-- b:S50 -->
- Every new launch carries the section and a continuation inherits it. After a rejected launch, repair what the rejection names, once; never relaunch the same prompt unchanged or shrink the task instead.<!-- b:S48 -->
- A writer writes nothing outside its surfaces and stops when they are missing; one that needs more returns `status: interaction_required` with exact candidate paths and reasons and waits for a new section, because the surface is your input.<!-- b:S47 -->
- Decide a surface request yourself first: add a path that serves the already authorized objective in the same repository after checking ownership, preservation of existing work, risk and concurrency with other writers. An optional refactor is not necessary, and an unresolved overlap blocks the addition. Technical uncertainty about the route is investigated within the authorized work, not asked of the user.<!-- b:S52 -->
- Only these go to the user, with the candidate paths shown losslessly: a new objective or product scope, an unapproved repository, private material, a destructive or prohibited operation, missing consent, a denial, an exhausted limit.<!-- b:S53 -->
- When the surface cannot be derived, do not launch and do not ask the user to write paths: present an enumerated candidate list as an approve or decline choice.<!-- b:S51 -->
- An extension continues the same writer with a section that replaces the inherited one: every still-needed path plus a short reason for each addition; never repository-wide, and no budget resets.<!-- b:S54 -->
- A surface entry names files only: it grants no authority over the repository or its worktrees and allows no prohibited operation.<!-- b:S55 -->

#### Parallel writers

Declare the seams, because parallel writers otherwise make conflicting implicit decisions. A unit in another repository gets a fresh worktree from that repository's main, never a checkout someone may be using. Units in the same repository share the tree with declared disjoint surfaces and one owner per shared file; writers run no repository-wide formatter, generator or install; you check each diff against its surface, then run one seam check (the full suite, once). Units that need the same file use isolated worktrees.<!-- b:R38.parallel -->

#### Route declaration

For large work, record in the feature document, per task, which writer took it and what fired any explorer or verifier, so a skipped delegation stays visible.<!-- b:R38.route -->

#### Worker models

The table shows the model and effort that each agent's frontmatter pins from the lsh model assignments; it is for reading only, and a launch passes neither, because a per-launch value would override the user's assignment.<!-- b:G36 -->

{{LSH_WORKER_ASSIGNMENTS}}
