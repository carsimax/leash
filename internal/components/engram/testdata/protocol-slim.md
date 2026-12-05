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
