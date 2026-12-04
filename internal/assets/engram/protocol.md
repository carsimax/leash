<!-- section:full -->
## Engram Persistent Memory — Protocol

Engram keeps memory across sessions. This section is the complete protocol and applies in every session.

### Session start

1. **Resolve the project before reading memory.** Make `mem_current_project` the first memory call: call it and wait for its result, and do not run it in parallel with `mem_context`, `mem_search` or `mem_review`. Pass the absolute workspace directory supplied by the runtime as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise call it with no arguments. Then take the first branch below that matches and stop there:
   - **Workspace check (terminal)**: the workspace directory is unknown, the returned `cwd` is missing or differs from it, or the call fails. Skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result, and tell the user that the correct workspace is needed.
   - **Ambiguous**: `available_projects` is non-empty or `project_source` is `ambiguous`, whether `project` is empty or not. Do not guess and do not read memory yet. Ask the user to choose exactly one value from `available_projects`. That value names a workspace alternative, not a project key, so it is never passed as `project`. To re-resolve, call `mem_current_project` with `cwd` set to that repository's absolute directory and accept only a unique result whose `cwd` matches it. Otherwise the project stays unresolved: skip the initial reads and tell the user.
   - **Unique**: the workspace check passed, nothing is ambiguous, and `project` is non-empty (for example from `git_remote` or `dir_basename`). Pass that exact returned value as `project`, unchanged.
   - **No project**: `project` is empty and `available_projects` is empty. Skip the initial reads. Do not invent a name, drop `project` as a workaround, or search `all_projects`; each of those reads or writes the wrong memory.
2. **Use the runtime's session identity.** Work with the authoritative session ID that the top-level runtime already registered. Do not invent, derive, generate or register a session ID, and do not call `mem_session_start` to create one. The only time you call `mem_session_start` is the retry under Recovery below.
3. **Persist state.**
   - Pass the session ID to the mutating tools (`mem_save`, `mem_session_summary`, `mem_session_end`, `mem_capture_passive`) only when one exists; otherwise omit `session_id` entirely.
   - Reuse that exact identity across compaction.
   - Use the project resolved in step 1 for `mem_search`, `mem_context` and `mem_doctor`.
   - **Cross-project recall exception** (it applies whatever step 1 returned): search outside the resolved project, or when none resolved, only when the user explicitly asks to recall memory across projects or from a named other project. The requested scope does not become the current project, and a request to work on another project is not a request to recall from it.

### Proactive save triggers

Call `mem_save` without being asked after any of these:

- A decision is made
- A convention is set
- A workflow changes
- A tool is chosen with tradeoffs
- A bug fix is completed, with its root cause
- A non-obvious feature is built
- A Notion, Jira or GitHub artifact is created or changed
- A config or environment change is made
- A non-obvious discovery
- A gotcha
- A pattern is established
- A user preference is stated

When one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root cause that deserves its own entry. A save can share a turn with other tool calls and does not need a turn of its own.

Self-check at the end of each task: did I decide something, fix a bug, learn something non-obvious or set a convention? If yes, call `mem_save` before your final answer.

### Delivery guarantee — saving is not replying

Memory work is bookkeeping for your future self; the reply is for the user. Saving never counts as answering. Finish the memory work before composing the reply, then end the turn with the complete answer as the final message, with no tool call after it. Do not end a turn on `mem_save` or `mem_judge`, and do not shrink the answer to "saved" or "done".

If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply.

### Save format

`mem_save` takes these fields:

- **session_id**: the runtime's session ID, when one exists (see Session start, step 3).
- **title**: a verb plus what, for example "Fixed N+1 query in order list".
- **type**: one of `bugfix | decision | architecture | discovery | pattern | config | preference`.
- **scope**: `project` (default) or `personal`.
- **topic_key**: a stable topic identifier such as `architecture/auth-model`.
- **capture_prompt**: true by default. Pass `false` only for automated artifacts: task-document mirrors, testing caches, onboarding or state records, skill-registry output.
- **content**: one string laid out as `What:`, `Why:`, `Where:` and `Learned:`.

Prompt capture needs engram 1.15.3 or later. It is best effort for the same `project + session_id` and does not invent text. `mem_save_prompt` records session activity, and hooks call it first. Do not choose `capture_prompt` by `type`, and omit it when the schema does not have it.

### Topics

Different topics do not overwrite each other. Saving to the same topic reuses its `topic_key`, which updates the existing entry. When you are unsure of the key, call `mem_suggest_topic_key`; when you already know the observation ID, call `mem_update`.

### Memory lifecycle

- Call `mem_review` with action `list` at session start and before architecture-sensitive work. When the tool is unavailable, continue without it.
- `active` memories can be used as they are. `needs_review` memories may be stale: surface them to the user and verify them first.
- Use `mark_reviewed` only after the user confirms explicitly or a maintenance command asks for it.

### Recovery

- `mem_session_start` takes a session ID and an optional `directory`; it does not accept `project`, `project_choice_reason`, or `recovery_token`. When `mem_session_start` fails with `ambiguous_project`, resolve the repository root, then retry `mem_session_start` with that root as `directory`. A failed start leaves the ID unregistered, not invalid, and an unregistered ID is not attached to writes.
- When a write tool (`mem_save`, `mem_save_prompt`, `mem_session_summary`) returns `ambiguous_project`, do not guess. Ask the user to choose exactly one value from `available_projects`, then retry with `project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`. This retry shape belongs to the write tools and does not apply to `mem_session_start`.

### When to search memory

Searches in this section use the project resolved at session start.

- When the user refers to past work in any language ("remember", "what did we do", "how did we solve…"), call `mem_context`, then `mem_search`, then `mem_get_observation` for the entries that matter.
- Also search before starting work that may already have been done, when the user mentions a topic you do not recognize, and when the first message refers to the project, a feature or a problem.

### Session close

Call `mem_session_summary` only for a significant, explicit closure or handoff. Use this template, with each file line written as `path — note`:

```
## Goal
## Instructions
## Discoveries
## Accomplished
## Next Steps
## Relevant Files
```

### After compaction

When you see a compaction message, or one that says "FIRST ACTION REQUIRED":

1. Call `mem_session_summary` with the compacted content. Do this step every time.
2. Call `mem_context`.
3. Continue the work.
<!-- /section:full -->

<!-- section:slim -->
## Engram Persistent Memory

The full Engram protocol reaches every session through the Engram MCP server instructions and the SessionStart hook. Five rules stay in force here:

1. Before the first `mem_context`, `mem_search`, or `mem_review`, call `mem_current_project` and wait for it. Pass the runtime workspace as `cwd` only if the tool schema accepts it. Apply the first matching rule and stop: (1) runtime workspace unknown, returned `cwd` missing or different, or the call fails: skip those initial reads and say that Engram must run from the correct workspace; (2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project`, and re-resolve only via `cwd` with that repository's directory, else skip those reads; (3) empty `project`: skip those reads; (4) otherwise pass the exact returned `project` as `project`. Do not invent a name, and do not fall back to all projects unless the user explicitly asks to recall across projects or from a named other project.
2. When the user refers to past work, call `mem_context`, then `mem_search`, then `mem_get_observation`.
3. Pass `capture_prompt: false` on `mem_save` for automated artifacts.
4. If `mem_session_start` fails with `ambiguous_project`, resolve the repository root and retry `mem_session_start` with that root as `directory`. The session stays unregistered until that succeeds, and an unregistered ID is not attached to writes. Do not pass `project`, `project_choice_reason`, or `recovery_token` to `mem_session_start`.
5. When a write tool (`mem_save`, `mem_save_prompt`, `mem_session_summary`) returns `ambiguous_project`, do not guess: ask the user to choose exactly one value from `available_projects`, then retry with `project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`.
<!-- /section:slim -->
