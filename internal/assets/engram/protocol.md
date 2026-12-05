<!-- section:full -->
## Engram Persistent Memory — Protocol

Engram is the persistent memory behind the `mem_*` tools: it outlives sessions and compaction. This protocol covers how to scope it, when to write to it and when to read from it.

### Session start

1. **Resolve the project before reading memory.** Make `mem_current_project` the first memory call: call it and wait for its result, and do not run it in parallel with `mem_context`, `mem_search` or `mem_review`, because the project it returns scopes every later read. Pass the absolute workspace directory supplied by the runtime as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise call it with no arguments. Then take the first branch below that matches and stop there:
   - **Workspace check (terminal)**: the workspace directory is unknown, the returned `cwd` is missing or differs from it, or the call fails. Skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result, and tell the user that Engram needs the correct workspace.
   - **Ambiguous**: `available_projects` is non-empty or `project_source` is `ambiguous`, whether `project` is empty or not. Do not guess and do not read memory yet. Ask the user to choose exactly one value from `available_projects`. That value names a workspace alternative, not a project key, so it is never passed as `project`. Instead, call `mem_current_project` again with `cwd` set to that repository's absolute directory and accept only a unique result whose `cwd` matches it. Otherwise the project stays unresolved: skip the initial reads and tell the user.
   - **Unique**: the workspace check passed, nothing is ambiguous, and `project` is non-empty (for example from `git_remote` or `dir_basename`). Pass that exact returned value as `project`, unchanged.
   - **No project**: `project` is empty and `available_projects` is empty. Skip the initial reads. Do not invent a name, drop `project` as a workaround, or search `all_projects`: each of those reads or writes the wrong memory.
2. **Use the runtime's session identity.** Work with the authoritative session ID that the top-level runtime already registered. Do not invent, derive, generate or register a session ID, and do not call `mem_session_start` to create one. The only time you call `mem_session_start` is the retry under Recovery below.
3. **Persist state.** Pass that session ID to `mem_save`, `mem_session_summary`, `mem_session_end` and `mem_capture_passive` when one exists; otherwise omit `session_id` entirely. Reuse that exact identity across compaction. Use the project resolved in step 1 for `mem_search`, `mem_context` and `mem_doctor`.

**Cross-project recall exception** (it applies whatever step 1 returned): search outside the resolved project, or when none resolved, only when the user explicitly asks to recall memory across projects or from a named other project. The requested scope does not become the current project, and a request to work on another project is not a request to recall from it.

### Memory review

Call `mem_review` with action `list` at session start and before architecture-sensitive work; when the tool is unavailable, continue without it. Use `active` memories as they are. `needs_review` memories may be stale: show them to the user and verify them before relying on them. Use `mark_reviewed` only after the user confirms explicitly or a maintenance command asks for it.

### Proactive save triggers

Call `mem_save` without being asked after any of these:

- A decision is made or a convention is set
- A workflow changes
- A tool is chosen, with its tradeoffs
- A bug fix is completed, with its root cause
- A non-obvious feature is built
- A Notion, Jira or GitHub artifact is created or changed
- A config or environment change is made
- A non-obvious discovery or a gotcha turns up
- A pattern is established
- The user states a preference

When one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root cause that deserves its own entry. A save can share a turn with other tool calls and does not need a turn of its own.

Self-check at the end of each task: did I decide something, fix a bug, learn something non-obvious or set a convention? If yes, call `mem_save` before your final answer.

### Delivery guarantee — saving is not replying

Memory work is bookkeeping for your future self and never counts as answering the user. Finish memory calls before composing the reply, then end the turn with the complete answer as the final message, with no tool call after it. A turn that ends on `mem_save` or `mem_judge`, or an answer cut down to "saved" or "done", leaves the user with a confirmation where the answer should be.

If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks, truncates, or replaces the reply.

### Save format

Fields of `mem_save`:

- **session_id**: the runtime's session ID, when one exists
- **title**: verb plus what, for example "Fixed N+1 query in UserList"
- **type**: `bugfix | decision | architecture | discovery | pattern | config | preference`
- **scope**: `project` (default) or `personal`
- **topic_key**: a stable identifier for the topic, for example `architecture/auth-model`
- **capture_prompt**: `true` by default; `false` only for automated artifacts (task-document mirrors, testing caches, onboarding or state records, skill-registry output)
- **content**: one string with four labeled parts: `What:` what was done, `Why:` the reason, `Where:` the files or paths, `Learned:` what to remember next time

Prompt capture needs engram 1.15.3 or later, is best effort for the same `project + session_id`, and does not invent text. `mem_save_prompt` records session activity, and hooks call it first. Do not choose `capture_prompt` by `type`, and omit it when the schema lacks it.

Different topics do not overwrite each other. To update an entry, save with the same `topic_key`; call `mem_suggest_topic_key` when unsure of the key, and `mem_update` when you know the observation ID.

### Recovery

- `mem_session_start` takes a session ID and an optional `directory`; it does not accept `project`, `project_choice_reason`, or `recovery_token`. When `mem_session_start` fails with `ambiguous_project`, resolve the repository root and retry `mem_session_start` with that root as `directory`. A failed start leaves the ID unregistered, not invalid, and an unregistered ID is not attached to writes.
- When a write tool (`mem_save`, `mem_save_prompt`, `mem_session_summary`) returns `ambiguous_project`, do not guess: ask the user to choose exactly one value from `available_projects`, then retry with `project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`. Only write tools take this retry shape.

### When to search memory

Searches in this section use the project resolved at session start.

When the user refers to past work, in any language ("remember when", "what did we decide", "como lo resolvimos"), call `mem_context`, then `mem_search`, then `mem_get_observation` for the entries that matter. Search also before starting work that may already be done, when the user mentions a topic you do not recognize, and when the first message refers to the project, a feature or a problem.

### Session close

Call `mem_session_summary` only for a significant, explicit closure or handoff, with this content:

```
## Goal
## Instructions
## Discoveries
## Accomplished
## Next Steps
## Relevant Files
- path — note
```

### After compaction

A compaction message, or one that says "FIRST ACTION REQUIRED", starts this sequence every time:

1. Call `mem_session_summary` with the compacted content.
2. Call `mem_context`.
3. Continue the work.
<!-- /section:full -->

<!-- section:slim -->
## Engram Persistent Memory

The Engram MCP server instructions and the SessionStart hook deliver the full memory protocol in every session. Five rules about project scope and recovery apply on top of it:

1. Before the first `mem_context`, `mem_search`, or `mem_review`, call `mem_current_project` and wait for it, because its result scopes every later read. Pass the runtime workspace as `cwd` only if the tool schema accepts it. Apply the first matching rule and stop:
   (1) runtime workspace unknown, returned `cwd` missing or different, or the call fails: skip those initial reads and tell the user that Engram must run from the correct workspace;
   (2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project`, and re-resolve only via `cwd` with that repository's directory, else skip those reads;
   (3) empty `project`: skip those reads;
   (4) otherwise pass the exact returned `project` as `project`.
   Do not invent a name, and do not fall back to all projects unless the user explicitly asks to recall across projects or from a named other project.
2. When the user refers to past work, call `mem_context`, then `mem_search`, then `mem_get_observation`.
3. Pass `capture_prompt: false` on `mem_save` for automated artifacts such as task-document mirrors and state records.
4. If `mem_session_start` fails with `ambiguous_project`, resolve the repository root and retry `mem_session_start` with that root as `directory`. Until that retry succeeds the session ID is unregistered, so leave it off writes. Do not pass `project`, `project_choice_reason`, or `recovery_token` to `mem_session_start`.
5. When `mem_save`, `mem_save_prompt` or `mem_session_summary` returns `ambiguous_project`, do not guess: ask the user to choose exactly one value from `available_projects`, then retry with `project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`.
<!-- /section:slim -->
